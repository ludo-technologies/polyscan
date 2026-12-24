package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ludo-technologies/polyscan/core/util"
	"github.com/ludo-technologies/polyscan/polyscan/internal/analysis"
	"github.com/ludo-technologies/polyscan/polyscan/internal/clone"
	"github.com/ludo-technologies/polyscan/polyscan/internal/config"
	"github.com/ludo-technologies/polyscan/polyscan/internal/js"
	jsdomain "github.com/ludo-technologies/polyscan/polyscan/internal/js/domain"
	"github.com/ludo-technologies/polyscan/polyscan/internal/js/service"
	"github.com/ludo-technologies/polyscan/polyscan/internal/progress"
	"github.com/ludo-technologies/polyscan/polyscan/internal/report"
	"github.com/spf13/cobra"
)

const (
	selectComplexity = "complexity"
	selectDeadCode   = "deadcode"
	selectClone      = "clone"
	selectCBO        = "cbo"
	selectLCOM       = "lcom"
	selectDeps       = "deps"

	defaultReportPath = "polyscan-report.html"
)

// allAnalyses is the default selection: every analysis a language supports.
var allAnalyses = []string{selectComplexity, selectDeadCode, selectClone, selectCBO, selectLCOM, selectDeps}

func analyzeCmd() *cobra.Command {
	var (
		selected   []string
		format     string
		outputPath string
		noOpen     bool
		thresholds thresholdFlags
		files      fileFlags
	)

	cmd := &cobra.Command{
		Use:   "analyze [path...]",
		Short: "Analyze source files",
		Long: `Analyze source files and report one health score across languages.

The language of each file is detected from its extension. Supported: Go, Rust,
C++, Java and JavaScript/TypeScript.

Complexity and clone analysis cover every language; dependency analysis and
coupling (CBO) cover Go, Rust, Java and JavaScript/TypeScript; cohesion (LCOM4)
covers Go, Rust and Java; dead code exists for JavaScript/TypeScript only. The
health score is computed over the dimensions that ran: a dimension a language
does not have is left out, not scored as clean.

Test files and test code are left out of every analysis by default: Go
*_test.go; Rust #[test] functions, #[cfg(test)] items, tests.rs, *_tests.rs
and tests/; C++ *_test.*, *_tests.*, test_*.*, *Test.*, test/ and tests/; Java
*Test.java, *Tests.java, *TestCase.java, *IT.java, test/, tests/, javatests/
and androidTest/; JavaScript/TypeScript *.test.*, *.spec.* and __tests__/.
With --include-tests, test code is analyzed for complexity and dead code. It
still stays out of clone detection, cohesion, coupling and dependency
analysis.

A file that declares itself generated is left out as well unless
--include-generated is given: one whose leading comment holds the line
"// Code generated ... DO NOT EDIT." or the tag @generated. The report lists
the files left out this way.

Settings are read from the nearest ` + config.FileName + ` in the first path or a
directory above it, or from the file given with --config. A flag takes
precedence over the file, and --exclude adds to its patterns.

--low-threshold, --medium-threshold, --clone-threshold and --clone-group-mode
change what the analysis finds, so they can change the health score.
--min-complexity, --min-cbo and --min-severity only shorten the lists of the
report: the summaries and every score still cover everything analyzed.

By default, generates an HTML report and opens it in your browser.

Examples:
  polyscan analyze .                        # HTML report, opened in the browser
  polyscan analyze --no-open -o out.html .  # HTML report written to out.html
  polyscan analyze --format json src/       # JSON report to stdout
  polyscan analyze --format text src/       # Text report to stdout
  polyscan analyze --select clone .         # Clone detection only
  polyscan analyze --min-complexity 10 .    # List only functions at or above 10
  polyscan analyze --medium-threshold 15 .  # Count a function above 15 as high risk
  polyscan analyze --clone-threshold 0.9 .  # Report only clones at or above 90% similarity
  polyscan analyze --exclude 'src/generated/**' .  # Leave a directory out of every analysis
  polyscan analyze --include-tests .        # Complexity and dead code of test code too
  polyscan analyze --include-generated .    # Analyze files with a generated-code header too
  polyscan analyze -c ci.polyscan.toml .    # Read the settings from ci.polyscan.toml
  polyscan analyze --verbose .              # Log the configuration, the files and the time of each analysis`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			outputFormat := jsdomain.OutputFormat(format)
			switch outputFormat {
			case jsdomain.OutputFormatHTML, jsdomain.OutputFormatJSON, jsdomain.OutputFormatText:
			default:
				return fmt.Errorf("invalid format %q, must be one of: html, json, text", format)
			}
			if err := thresholds.validate(cmd); err != nil {
				return err
			}
			options, selection, err := parseSelection(selected)
			if err != nil {
				return err
			}
			cfg, err := files.load(cmd, args[0])
			if err != nil {
				return err
			}
			if err := thresholds.apply(cmd, cfg, &options); err != nil {
				return err
			}
			verbose := isVerbose(cmd)
			if verbose {
				files.logConfig(cmd.ErrOrStderr(), args[0], cfg, false)
			}

			start := time.Now()
			results, failures, err := runAnalyses(args, options, selection, cfg, cmd.ErrOrStderr(), verbose)
			if err != nil {
				return err
			}
			// A failed analysis is left out of the report, as in jscan.
			for _, failure := range failures {
				fmt.Fprintln(cmd.ErrOrStderr(), failure)
			}
			thresholds.filter(&results)
			duration := time.Since(start)

			formatter := service.NewOutputFormatter()
			write := func(w io.Writer, format jsdomain.OutputFormat) error {
				return formatter.WriteAnalyze(results, format, w, duration)
			}
			summary := service.BuildAnalyzeSummary(results)
			summarize := func(w io.Writer) {
				fmt.Fprint(w, service.FormatCLISummary(summary, duration, results.Files.Diagnostics))
			}
			// The badge goes to stderr in every format, so it never ends up in
			// a report that is written to stdout.
			printBadge := func() {
				fmt.Fprint(cmd.ErrOrStderr(), service.FormatBadgeSnippet(summary.Grade))
			}

			writeOutput := func() error {
				if outputPath != "" {
					return writeReportFile(outputPath, outputFormat, write)
				}
				return write(cmd.OutOrStdout(), outputFormat)
			}
			switch outputFormat {
			case jsdomain.OutputFormatJSON:
				if err := writeOutput(); err != nil {
					return err
				}
				// The summary goes to stderr so it cannot pollute the
				// machine-readable output.
				summarize(cmd.ErrOrStderr())
				printBadge()
				return nil
			case jsdomain.OutputFormatText:
				// The text report carries its own health score section.
				if err := writeOutput(); err != nil {
					return err
				}
				printBadge()
				return nil
			}

			if outputPath == "" {
				outputPath = defaultReportPath
			}
			if err := writeReportFile(outputPath, outputFormat, write); err != nil {
				return err
			}
			absPath, err := filepath.Abs(outputPath)
			if err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "HTML report written to %s\n", absPath)
			summarize(cmd.OutOrStdout())
			printBadge()
			if noOpen || util.IsSSH() {
				return nil
			}
			if err := util.OpenBrowser(fileURL(absPath)); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "Could not open the browser: %v\n", err)
			}
			return nil
		},
	}

	cmd.Flags().StringSliceVarP(&selected, "select", "s", allAnalyses,
		"Analyses to run (comma-separated): complexity,deadcode,clone,cbo,lcom,deps\n"+
			"deps and cbo apply to Go, Rust, Java and JavaScript/TypeScript; lcom to Go, Rust\n"+
			"and Java; deadcode to JavaScript/TypeScript only")
	cmd.Flags().StringVarP(&format, "format", "f", "html", "Output format: html, json, text")
	cmd.Flags().StringVarP(&outputPath, "output", "o", "", "Report path (HTML default: "+defaultReportPath+"; JSON/text default: stdout)")
	cmd.Flags().BoolVar(&noOpen, "no-open", false, "Don't open the HTML report in the browser")
	thresholds.add(cmd)
	files.add(cmd)
	return cmd
}

// runAnalyses runs the selected analyses over paths with the generic engine
// and the JavaScript/TypeScript pipeline, both configured by cfg, and
// combines them into one result set. failures lists the JavaScript/TypeScript
// analyses that failed, which the results leave out; the caller decides
// whether that is fatal. While it runs, a status line on stderr shows the
// progress when stderr is a terminal, and is erased before it returns. With
// verbose, stderr gets a log instead: each file collected or left out, and
// the time each stage and each analysis took.
func runAnalyses(paths []string, options analysis.Options, selection js.Selection, cfg *config.Config, stderr io.Writer, verbose bool) (jsdomain.AnalysisResults, []error, error) {
	var reporter *progress.Reporter
	if verbose {
		reporter = progress.Verbose(stderr)
	} else {
		reporter = progress.Start(stderr)
	}
	defer reporter.Stop()
	options.Progress = reporter
	options.IncludeTests = cfg.Analysis.IncludeTests
	options.IncludeGenerated = cfg.Analysis.IncludeGenerated
	options.ComplexityThresholds = analysis.ComplexityThresholds{
		Low:    cfg.Complexity.LowThreshold,
		Medium: cfg.Complexity.MediumThreshold,
	}
	var generic *analysis.Report
	var generatedFiles []string
	if options.Selected() {
		report, err := analysis.Analyze(paths, options, cfg.Analysis.Exclude)
		switch {
		case err == nil:
			generic = report
		case !errors.Is(err, analysis.ErrNoFiles):
			return jsdomain.AnalysisResults{}, nil, err
		}
		generatedFiles = report.Generated
	}
	var javascript *js.Result
	var failures []error
	if selection != (js.Selection{}) {
		var jsGenerated []string
		var err error
		javascript, jsGenerated, err = analyzeJavaScript(paths, selection, cfg, options.CloneOverrides, reporter)
		if err != nil {
			return jsdomain.AnalysisResults{}, nil, err
		}
		if javascript != nil {
			failures = javascript.Failures()
		}
		generatedFiles = append(generatedFiles, jsGenerated...)
	}
	if generic == nil && javascript == nil {
		if len(generatedFiles) > 0 {
			return jsdomain.AnalysisResults{}, nil, fmt.Errorf(
				"%w: %d with a generated-code header left out (--include-generated analyzes them)",
				analysis.ErrNoFiles, len(generatedFiles))
		}
		return jsdomain.AnalysisResults{}, nil, analysis.ErrNoFiles
	}
	results, err := report.Combine(generic, javascript)
	if err != nil {
		return jsdomain.AnalysisResults{}, nil, err
	}
	sort.Strings(generatedFiles)
	results.Files.GeneratedFiles = generatedFiles
	return results, failures, nil
}

// analyzeJavaScript runs the selected jscan analyses over the JavaScript/
// TypeScript files under paths, or returns a nil result when there are none.
// The files are collected with jscan's own exclusion rules, with the
// configured exclude patterns added. The second result lists the files left
// out because they declare themselves generated; dead code detection still
// reads their imports.
func analyzeJavaScript(paths []string, selection js.Selection, cfg *config.Config, cloneOverrides clone.Overrides, reporter *progress.Reporter) (*js.Result, []string, error) {
	reporter.Stage("Finding JavaScript/TypeScript files", 0)
	hasJS, err := js.ContainsFiles(paths)
	if err != nil {
		return nil, nil, err
	}
	if !hasJS {
		return nil, nil, nil
	}
	jsConfig := js.Config(cfg.Complexity.LowThreshold, cfg.Complexity.MediumThreshold, cfg.Analysis.Exclude)
	files, generatedFiles, err := js.CollectFiles(paths, jsConfig, cfg.Analysis.IncludeTests, cfg.Analysis.IncludeGenerated, reporter)
	if err != nil {
		return nil, nil, err
	}
	if len(files) == 0 {
		return nil, generatedFiles, nil
	}

	astroFiles, err := js.CollectAstroFiles(paths, jsConfig)
	if err != nil {
		return nil, nil, err
	}
	referenceOnly := append(astroFiles, generatedFiles...)
	return js.Run(context.Background(), files, referenceOnly, jsConfig, cloneOverrides, selection, reporter), generatedFiles, nil
}

// fileURL turns an absolute path into a file URL, escaping characters such
// as # and ? that would otherwise be read as a fragment or query, and
// giving Windows drive paths the leading slash the scheme requires.
func fileURL(absPath string) string {
	path := filepath.ToSlash(absPath)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

func writeReportFile(path string, format jsdomain.OutputFormat, write func(io.Writer, jsdomain.OutputFormat) error) error {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s report: %w", format, err)
	}
	if err := write(file, format); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// parseSelection maps the selected analysis names onto the generic engine's
// options and the JavaScript/TypeScript selection. deadcode exists only for
// JavaScript/TypeScript, lcom only for the generic engine.
func parseSelection(selected []string) (analysis.Options, js.Selection, error) {
	var options analysis.Options
	var selection js.Selection
	for _, name := range selected {
		switch name {
		case selectComplexity:
			options.Complexity = true
			selection.Complexity = true
		case selectClone:
			options.Clones = true
			selection.Clones = true
		case selectDeadCode:
			selection.DeadCode = true
		case selectCBO:
			options.CBO = true
			selection.CBO = true
		case selectLCOM:
			options.LCOM = true
		case selectDeps:
			options.Deps = true
			selection.Deps = true
		default:
			return options, selection, fmt.Errorf(
				"invalid analysis %q, must be one of: %s", name, strings.Join(allAnalyses, ", "))
		}
	}
	if selection == (js.Selection{}) && options == (analysis.Options{}) {
		return options, selection, fmt.Errorf("no analysis selected")
	}
	return options, selection, nil
}
