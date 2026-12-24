package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/ludo-technologies/polyscan/polyscan/internal/config"
	"github.com/ludo-technologies/polyscan/polyscan/internal/pathmatch"
	"github.com/spf13/cobra"
)

// fileFlags are the flags that choose the configuration file and the files
// analyzed.
type fileFlags struct {
	config           string
	exclude          []string
	includeTests     bool
	includeGenerated bool
}

func (f *fileFlags) add(cmd *cobra.Command) {
	cmd.Flags().StringVarP(&f.config, "config", "c", "",
		"Configuration file (default: the nearest "+config.FileName+" in the first\n"+
			"path or a directory above it)")
	cmd.Flags().StringSliceVar(&f.exclude, "exclude", nil,
		"Files and directories to leave out (comma-separated or repeated): a glob\n"+
			"without a slash matches a file name or a directory anywhere on the path,\n"+
			"one with a slash matches a path relative to the analyzed directory, with\n"+
			"** for any number of segments (e.g. 'fixtures', 'src/generated/**')")
	cmd.Flags().BoolVar(&f.includeTests, "include-tests", false,
		"Analyze test files and test code for complexity and dead code. They are\n"+
			"left out by default, and they stay out of the other analyses")
	cmd.Flags().BoolVar(&f.includeGenerated, "include-generated", false, "Analyze files with a generated-code header, which are left out by default")
}

// load loads the configuration for an analysis of target and lays the flags
// over it: --exclude adds to the file's patterns, and --include-tests and
// --include-generated, when given, replace their settings.
func (f *fileFlags) load(cmd *cobra.Command, target string) (*config.Config, error) {
	for _, pattern := range f.exclude {
		if err := pathmatch.Validate(pattern); err != nil {
			return nil, fmt.Errorf("--exclude: %w", err)
		}
	}
	cfg, err := config.Load(f.config, target)
	if err != nil {
		return nil, err
	}
	cfg.Analysis.Exclude = append(cfg.Analysis.Exclude, f.exclude...)
	override(cmd, "include-tests", &cfg.Analysis.IncludeTests, f.includeTests)
	override(cmd, "include-generated", &cfg.Analysis.IncludeGenerated, f.includeGenerated)
	return cfg, nil
}

// logConfig writes, for --verbose, the configuration file an analysis of
// target reads and the settings in effect once the flags are laid over it.
// The settings carry their names in the file. withCheck adds the [check]
// section.
func (f *fileFlags) logConfig(w io.Writer, target string, cfg *config.Config, withCheck bool) {
	// Load read the same path without an error, so there is none here.
	path, _ := config.Path(f.config, target)
	if path == "" {
		fmt.Fprintf(w, "Configuration: defaults (no %s found)\n", config.FileName)
	} else {
		fmt.Fprintf(w, "Configuration: %s\n", path)
	}
	exclude := "none"
	if len(cfg.Analysis.Exclude) > 0 {
		exclude = strings.Join(cfg.Analysis.Exclude, ", ")
	}
	fmt.Fprintf(w, "  analysis.exclude: %s\n", exclude)
	fmt.Fprintf(w, "  analysis.include_tests: %t\n", cfg.Analysis.IncludeTests)
	fmt.Fprintf(w, "  analysis.include_generated: %t\n", cfg.Analysis.IncludeGenerated)
	fmt.Fprintf(w, "  complexity.low_threshold: %d\n", cfg.Complexity.LowThreshold)
	fmt.Fprintf(w, "  complexity.medium_threshold: %d\n", cfg.Complexity.MediumThreshold)
	if !withCheck {
		return
	}
	fmt.Fprintf(w, "  check.max_complexity: %d\n", cfg.Check.MaxComplexity)
	fmt.Fprintf(w, "  check.max_cycles: %d\n", cfg.Check.MaxCycles)
	fmt.Fprintf(w, "  check.allow_dead_code: %t\n", cfg.Check.AllowDeadCode)
	fmt.Fprintf(w, "  check.allow_circular_deps: %t\n", cfg.Check.AllowCircularDeps)
	fmt.Fprintf(w, "  check.allow_parse_errors: %t\n", cfg.Check.AllowParseErrors)
}

// override replaces a setting with the value of its flag when the flag was
// given on the command line.
func override[T any](cmd *cobra.Command, flag string, setting *T, value T) {
	if cmd.Flags().Changed(flag) {
		*setting = value
	}
}
