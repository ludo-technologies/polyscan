// Package analysis collects source files, dispatches each to its language
// and aggregates the per-function results into a report.
package analysis

import (
	"errors"
	"fmt"
	"math"
	"os"
	"sort"

	"github.com/ludo-technologies/polyscan/core/domain"
	"github.com/ludo-technologies/polyscan/polyscan/internal/clone"
	"github.com/ludo-technologies/polyscan/polyscan/internal/engine"
	"github.com/ludo-technologies/polyscan/polyscan/internal/godeps"
	"github.com/ludo-technologies/polyscan/polyscan/internal/javadeps"
	jsdomain "github.com/ludo-technologies/polyscan/polyscan/internal/js/domain"
	"github.com/ludo-technologies/polyscan/polyscan/internal/js/service"
	"github.com/ludo-technologies/polyscan/polyscan/internal/lang"
	"github.com/ludo-technologies/polyscan/polyscan/internal/lang/golang"
	"github.com/ludo-technologies/polyscan/polyscan/internal/lang/java"
	"github.com/ludo-technologies/polyscan/polyscan/internal/lang/rust"
	"github.com/ludo-technologies/polyscan/polyscan/internal/progress"
	"github.com/ludo-technologies/polyscan/polyscan/internal/rustdeps"
)

// Options selects the analyses to run and tunes them.
type Options struct {
	Complexity bool
	Clones     bool
	// Deps builds the dependency graph. Go, Java and Rust are the
	// languages of the generic engine with one so far.
	Deps bool
	// LCOM measures the cohesion of each type's methods, for the languages
	// whose definition declares how a method reaches its fields.
	LCOM bool
	// CBO counts, for each type, the other types of the tree it refers to,
	// for the languages whose definition declares types and references.
	CBO bool
	// IncludeTests keeps test files and test code in the analysis. By
	// default both are left out: the files a language names as test files
	// are not collected, and the functions its test-code query captures are
	// dropped from the complexity report as they are from every other
	// analysis.
	IncludeTests bool
	// IncludeGenerated keeps the files that declare themselves generated in
	// their leading comment. By default they are not collected.
	IncludeGenerated bool
	// ComplexityThresholds bands the risk level of each function. The
	// complexity analysis requires them.
	ComplexityThresholds ComplexityThresholds
	// CloneOverrides replaces settings of the clone detection.
	CloneOverrides clone.Overrides
	// Progress is told each stage of the run. Nil shows nothing.
	Progress *progress.Reporter
}

// Selected reports whether any analysis is selected.
func (o Options) Selected() bool {
	return o.Complexity || o.Clones || o.Deps || o.LCOM || o.CBO
}

// ComplexityThresholds are the highest complexities of the low and medium
// risk bands.
type ComplexityThresholds struct {
	Low    int
	Medium int
}

// RiskLevel classifies a complexity.
func (t ComplexityThresholds) RiskLevel(complexity int) domain.RiskLevel {
	switch {
	case complexity <= t.Low:
		return domain.RiskLevelLow
	case complexity <= t.Medium:
		return domain.RiskLevelMedium
	default:
		return domain.RiskLevelHigh
	}
}

// Function is the complexity result for one function.
type Function struct {
	Name        string `json:"name"`
	FilePath    string `json:"file_path"`
	Language    string `json:"language"`
	StartLine   int    `json:"start_line"`
	StartColumn int    `json:"start_column"`
	EndLine     int    `json:"end_line"`
	// Complexity is the McCabe cyclomatic complexity.
	Complexity int `json:"complexity"`
	// Decisions breaks the decision points down by kind. The kinds are
	// defined per language.
	Decisions map[string]int `json:"decisions"`
	// NestingDepth is the deepest chain of nested control structures, with
	// the function body at 0.
	NestingDepth int `json:"nesting_depth"`
	// RiskLevel classifies the function. It is derived from the complexity
	// with flat dispatch collapsed, not from Complexity itself: a switch
	// whose every arm is straight-line code is a lookup table, and its arm
	// count would otherwise carry a key handler or a state dispatcher over
	// the threshold on its width alone.
	RiskLevel domain.RiskLevel `json:"risk_level"`
}

// ComplexitySummary aggregates every analyzed function. Report filters only
// limit which functions are listed; they never change these numbers.
type ComplexitySummary struct {
	TotalFunctions    int     `json:"total_functions"`
	AverageComplexity float64 `json:"average_complexity"`
	MaxComplexity     int     `json:"max_complexity"`
	MinComplexity     int     `json:"min_complexity"`

	LowRiskFunctions    int `json:"low_risk_functions"`
	MediumRiskFunctions int `json:"medium_risk_functions"`
	HighRiskFunctions   int `json:"high_risk_functions"`
}

// Complexity is the complexity analysis of a set of paths.
type Complexity struct {
	// Functions is sorted by descending complexity, then by location.
	Functions []Function        `json:"functions"`
	Summary   ComplexitySummary `json:"summary"`
	// Thresholds banded the functions' risk levels.
	Thresholds ComplexityThresholds `json:"-"`
}

// Files counts the files a run covered. Skipped files could not be read
// and are absent from every metric; partial files had a syntax error, and
// the functions containing it are absent. A consumer must read this before
// trusting the aggregates.
type Files struct {
	Total    int `json:"total"`
	Analyzed int `json:"analyzed"`
	Partial  int `json:"partial"`
	Skipped  int `json:"skipped"`
}

// Report is the complete analysis of a set of paths.
type Report struct {
	Files      Files         `json:"files"`
	Complexity *Complexity   `json:"complexity,omitempty"`
	Clones     *clone.Report `json:"clone,omitempty"`
	// Deps is the dependency graph of the Go and Java packages and the
	// Rust modules, in the shape the unified report renders, or nil when
	// the graph has no node.
	Deps *jsdomain.DependencyGraphResponse `json:"deps,omitempty"`
	// Cohesion is the LCOM4 analysis, or nil when no analyzed file belongs
	// to a language that has one.
	Cohesion *Cohesion `json:"cohesion,omitempty"`
	// Coupling is the CBO analysis, or nil when no analyzed file belongs to
	// a language that has one.
	Coupling *Coupling `json:"coupling,omitempty"`
	// FileLines is the source line count of every analyzed file, keyed by
	// its reported path. The unified report shows lines per hotspot file,
	// and this run is the only place the contents are in hand.
	FileLines map[string]int `json:"-"`
	// Warnings lists, per partial file, its syntax error.
	Warnings []string `json:"warnings,omitempty"`
	// Diagnostics say, per skipped file, why it was skipped.
	Diagnostics []jsdomain.AnalysisDiagnostic `json:"diagnostics,omitempty"`
	// Generated lists the files left out because their leading comment
	// declares them generated. They are not counted in Files.
	Generated []string `json:"generated,omitempty"`
}

// ErrNoFiles reports that the paths hold no file of any language the
// generic engine supports. The caller decides whether that is fatal: with
// JavaScript/TypeScript files dispatched elsewhere it is not.
var ErrNoFiles = errors.New("no supported source files found")

// Analyze collects every supported source file under paths and runs the
// selected analyses on it. A file that cannot be read is skipped and
// reported in Errors, a file with a syntax error is analyzed without the
// functions that contain it and reported in Warnings, and finding no
// supported file at all is ErrNoFiles, returned with a report that holds
// only Generated. Every file is read and parsed
// whichever analyses were selected, so the accounting, and with it the
// parse-error penalty, is the same for every selection; the dependency
// analysis reads its files again and reports the ones it leaves out in
// Warnings.
func Analyze(paths []string, options Options, exclude []string) (*Report, error) {
	thresholds := options.ComplexityThresholds
	if options.Complexity && (thresholds.Low < 1 || thresholds.Medium <= thresholds.Low) {
		return nil, fmt.Errorf("invalid complexity thresholds: low %d, medium %d", thresholds.Low, thresholds.Medium)
	}
	options.Progress.Stage("Finding source files", 0)
	files, generatedFiles, err := collectFiles(paths, exclude, options.IncludeTests, options.IncludeGenerated, options.Progress)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return &Report{Generated: generatedFiles}, ErrNoFiles
	}

	report := &Report{Files: Files{Total: len(files)}, Generated: generatedFiles, FileLines: map[string]int{}}
	if options.Deps {
		options.Progress.Stage("Building the dependency graph", 0)
		if err := analyzeDeps(report, files); err != nil {
			return nil, err
		}
	}
	if options.Complexity {
		report.Complexity = &Complexity{Functions: []Function{}, Thresholds: thresholds}
	}
	detectors := map[*engine.Language]*clone.Detector{}
	cloneLines, cloneFiles := 0, 0
	cohesion := newCohesionBuilder()
	cohesionFiles := 0
	coupling := newCouplingBuilder()

	options.Progress.Stage("Analyzing files", len(files))
	for _, file := range files {
		// The count includes the file being analyzed, so a slow file is not
		// taken for the one before it.
		options.Progress.Advance()
		language, ok := lang.ByPath(file.abs)
		if !ok {
			// collectFiles only returns registered extensions.
			panic(fmt.Sprintf("no language for %s", file.path))
		}
		display := file.path
		result, content, diagnostic := analyzeFile(language, file.abs, display)
		if diagnostic != nil {
			report.Files.Skipped++
			report.Diagnostics = append(report.Diagnostics, *diagnostic)
			continue
		}
		lines := countLines(content)
		report.Files.Analyzed++
		report.FileLines[display] = lines
		if result.SyntaxError != nil {
			report.Files.Partial++
			report.Warnings = append(report.Warnings, fmt.Sprintf("%s: %v; functions containing it were not analyzed", display, result.SyntaxError))
		}
		functions := result.Functions
		if !options.IncludeTests {
			functions = withoutTests(functions)
		}

		if options.Complexity {
			for _, fn := range functions {
				report.Complexity.Functions = append(report.Complexity.Functions, newFunction(fn, language, display, thresholds))
			}
		}
		if options.Clones && !language.IsTestFile(file.rel) {
			cloneLines += lines
			cloneFiles++
			detector, ok := detectors[language]
			if !ok {
				detector = clone.NewDetector(language.Clone, clone.DefaultConfig().With(options.CloneOverrides))
				detectors[language] = detector
			}
			for _, fn := range functions {
				if !fn.IsTest {
					detector.Add(fn, display)
				}
			}
		}
		// Test files stay out for the same reason as in clone detection: a
		// test's types are fixtures, and a test may add helper methods to
		// a type its package declares. Gate on the walk-relative path so a
		// root whose parent is named tests/ is not dropped.
		if options.LCOM && language.HasCohesion() && !language.IsTestFile(file.rel) {
			cohesionFiles++
			// Record the type declarations alongside the methods, so the
			// cohesion result can attribute a type to its declaring file
			// with or without the coupling analysis.
			cohesion.setDeclarations(language, display, result)
			for _, fn := range functions {
				if !fn.IsTest {
					cohesion.add(language, display, fn)
				}
			}
		}
		if options.CBO && language.HasCoupling() && !language.IsTestFile(file.rel) {
			if err := coupling.add(language, display, file.abs, content, result); err != nil {
				return nil, err
			}
		}
	}

	if options.Complexity {
		sortFunctions(report.Complexity.Functions)
		report.Complexity.Summary = summarize(report.Complexity.Functions)
	}
	if options.Clones {
		options.Progress.Stage("Detecting clones", 0)
		report.Clones = detectClones(detectors)
		report.Clones.Statistics.LinesAnalyzed = cloneLines
		report.Clones.Statistics.FilesAnalyzed = cloneFiles
	}
	if cohesionFiles > 0 || len(coupling.files) > 0 {
		options.Progress.Stage("Measuring cohesion and coupling", 0)
	}
	if cohesionFiles > 0 {
		report.Cohesion = cohesion.build()
	}
	if len(coupling.files) > 0 {
		report.Coupling = coupling.build()
	}
	return report, nil
}

// withoutTests returns the functions that do not lie in test code.
func withoutTests(functions []engine.Function) []engine.Function {
	kept := functions[:0:0]
	for _, fn := range functions {
		if !fn.IsTest {
			kept = append(kept, fn)
		}
	}
	return kept
}

// analyzeDeps builds the dependency graph of the Go and Java packages and
// the Rust modules among files. Test files stay out of it: their imports
// describe the tests, not the package. The three languages share one graph,
// which no import crosses from one language to another. The ID of a Java or
// Rust node carries the NodePrefix of its language, so a Java package or a
// Rust crate named like a Go import path stays a node of its own.
func analyzeDeps(report *Report, files []collectedFile) error {
	paths := map[*engine.Language][]string{}
	for _, file := range files {
		if language, ok := lang.ByPath(file.abs); ok && !language.IsTestFile(file.rel) {
			paths[language] = append(paths[language], file.path)
		}
	}
	graph := jsdomain.NewDependencyGraph()
	var warnings []string
	add := func(built *jsdomain.DependencyGraph, builtWarnings []string) error {
		warnings = append(warnings, builtWarnings...)
		return graph.Merge(built)
	}
	if err := add(godeps.Build(paths[golang.Language])); err != nil {
		return err
	}
	if err := add(javadeps.Build(paths[java.Language])); err != nil {
		return err
	}
	if err := add(rustdeps.Build(paths[rust.Language])); err != nil {
		return err
	}
	if graph.NodeCount() == 0 {
		// Without a graph there is no dependency section to carry the
		// warnings, so they travel with the run's other warnings.
		report.Warnings = append(report.Warnings, warnings...)
		return nil
	}
	graph.UpdateNodeFlags()
	deps, err := service.AnalyzeDependencies(graph, warnings, nil)
	if err != nil {
		return err
	}
	report.Deps = deps
	return nil
}

// analyzeFile reads and analyzes one file, returning its contents as well
// for the analyses that read more of it than the engine extracts.
// analyzeFile reads and analyzes one file. A file that cannot be read or
// parsed yields a diagnostic naming it by display path instead of a result.
func analyzeFile(language *engine.Language, path, display string) (*engine.Result, []byte, *jsdomain.AnalysisDiagnostic) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, &jsdomain.AnalysisDiagnostic{FilePath: display, Code: jsdomain.DiagnosticCodeRead, Message: err.Error()}
	}
	result, err := language.Analyze(content)
	if err != nil {
		return nil, nil, &jsdomain.AnalysisDiagnostic{FilePath: display, Code: jsdomain.DiagnosticCodeParse, Message: err.Error()}
	}
	return result, content, nil
}

// countLines counts source lines the way the JavaScript analysis does, so
// per-file line counts mean the same thing in every language's rollup.
func countLines(content []byte) int {
	lines := 1
	for _, b := range content {
		if b == '\n' {
			lines++
		}
	}
	return lines
}

func newFunction(fn engine.Function, language *engine.Language, display string, thresholds ComplexityThresholds) Function {
	return Function{
		Name:         fn.Name,
		FilePath:     display,
		Language:     language.Name,
		StartLine:    fn.StartLine,
		StartColumn:  fn.StartColumn,
		EndLine:      fn.EndLine,
		Complexity:   fn.Complexity,
		Decisions:    fn.Decisions,
		NestingDepth: fn.NestingDepth,
		RiskLevel:    thresholds.RiskLevel(fn.EffectiveComplexity),
	}
}

// detectClones runs every language's detector and merges the results into
// one report. Fragments of different languages are never compared.
func detectClones(detectors map[*engine.Language]*clone.Detector) *clone.Report {
	merged := &clone.Report{
		Pairs:      []clone.Pair{},
		Groups:     []clone.Group{},
		Statistics: clone.Statistics{ClonesByType: map[string]int{}},
	}
	languages := make([]*engine.Language, 0, len(detectors))
	for language := range detectors {
		languages = append(languages, language)
	}
	sort.Slice(languages, func(i, j int) bool { return languages[i].Name < languages[j].Name })

	totalSimilarity := 0.0
	for _, language := range languages {
		report := detectors[language].Detect()
		// Each detector numbers its fragments from zero, so they are
		// rebased to stay unique across languages.
		offset := merged.Statistics.TotalFragments
		rebase := func(fragment *clone.Fragment) {
			fragment.ID += offset
			fragment.Language = language.Name
		}
		for _, pair := range report.Pairs {
			rebase(&pair.Fragment1)
			rebase(&pair.Fragment2)
			merged.Pairs = append(merged.Pairs, pair)
			totalSimilarity += pair.Similarity
		}
		for _, group := range report.Groups {
			for i := range group.Fragments {
				rebase(&group.Fragments[i])
			}
			merged.Groups = append(merged.Groups, group)
		}
		merged.Statistics.TotalFragments += report.Statistics.TotalFragments
		merged.Statistics.TotalClones += report.Statistics.TotalClones
		for cloneType, count := range report.Statistics.ClonesByType {
			merged.Statistics.ClonesByType[cloneType] += count
		}
	}

	rank(merged)
	merged.Statistics.TotalClonePairs = len(merged.Pairs)
	merged.Statistics.TotalCloneGroups = len(merged.Groups)
	if len(merged.Pairs) > 0 {
		merged.Statistics.AverageSimilarity = totalSimilarity / float64(len(merged.Pairs))
	}
	return merged
}

// rank orders pairs and groups across languages the way core/clone orders
// them within one: by similarity, then larger groups first, then by
// location. IDs follow the order.
func rank(report *clone.Report) {
	sort.SliceStable(report.Pairs, func(i, j int) bool {
		a, b := report.Pairs[i], report.Pairs[j]
		if !almostEqual(a.Similarity, b.Similarity) {
			return a.Similarity > b.Similarity
		}
		if a.Fragment1.FilePath != b.Fragment1.FilePath || a.Fragment1.StartLine != b.Fragment1.StartLine {
			return fragmentPrecedes(a.Fragment1, b.Fragment1)
		}
		return fragmentPrecedes(a.Fragment2, b.Fragment2)
	})
	sort.SliceStable(report.Groups, func(i, j int) bool {
		a, b := report.Groups[i], report.Groups[j]
		if !almostEqual(a.Similarity, b.Similarity) {
			return a.Similarity > b.Similarity
		}
		if len(a.Fragments) != len(b.Fragments) {
			return len(a.Fragments) > len(b.Fragments)
		}
		return fragmentPrecedes(a.Fragments[0], b.Fragments[0])
	})
	for i := range report.Pairs {
		report.Pairs[i].ID = i
	}
	for i := range report.Groups {
		report.Groups[i].ID = i
	}
}

func almostEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func fragmentPrecedes(a, b clone.Fragment) bool {
	if a.FilePath != b.FilePath {
		return a.FilePath < b.FilePath
	}
	return a.StartLine < b.StartLine
}

func sortFunctions(functions []Function) {
	sort.SliceStable(functions, func(i, j int) bool {
		a, b := functions[i], functions[j]
		if a.Complexity != b.Complexity {
			return a.Complexity > b.Complexity
		}
		if a.FilePath != b.FilePath {
			return a.FilePath < b.FilePath
		}
		return a.StartLine < b.StartLine
	})
}

func summarize(functions []Function) ComplexitySummary {
	summary := ComplexitySummary{TotalFunctions: len(functions)}
	if len(functions) == 0 {
		return summary
	}
	total := 0
	summary.MinComplexity = functions[0].Complexity
	for _, fn := range functions {
		total += fn.Complexity
		summary.MaxComplexity = max(summary.MaxComplexity, fn.Complexity)
		summary.MinComplexity = min(summary.MinComplexity, fn.Complexity)
		switch fn.RiskLevel {
		case domain.RiskLevelLow:
			summary.LowRiskFunctions++
		case domain.RiskLevelMedium:
			summary.MediumRiskFunctions++
		case domain.RiskLevelHigh:
			summary.HighRiskFunctions++
		}
	}
	summary.AverageComplexity = float64(total) / float64(len(functions))
	return summary
}
