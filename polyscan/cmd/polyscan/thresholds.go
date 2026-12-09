package main

import (
	"fmt"
	"slices"
	"strings"

	coreclone "github.com/ludo-technologies/polyscan/core/clone"
	"github.com/ludo-technologies/polyscan/polyscan/internal/analysis"
	"github.com/ludo-technologies/polyscan/polyscan/internal/clone"
	"github.com/ludo-technologies/polyscan/polyscan/internal/config"
	jsdomain "github.com/ludo-technologies/polyscan/polyscan/internal/js/domain"
	"github.com/spf13/cobra"
)

// deadCodeSeverities are the values of --min-severity, lowest first.
var deadCodeSeverities = []jsdomain.DeadCodeSeverity{
	jsdomain.DeadCodeSeverityInfo,
	jsdomain.DeadCodeSeverityWarning,
	jsdomain.DeadCodeSeverityCritical,
}

// thresholdFlags are the threshold flags of polyscan analyze. The first four
// change what the analysis finds. The min flags only limit which findings
// the report lists: the summaries and every score still cover the complete
// analyzed population.
type thresholdFlags struct {
	lowThreshold    int
	mediumThreshold int
	cloneThreshold  float64
	cloneGroupMode  string

	minComplexity int
	minCBO        int
	minSeverity   string
}

func (f *thresholdFlags) add(cmd *cobra.Command) {
	defaults := config.Default().Complexity
	cmd.Flags().IntVar(&f.lowThreshold, "low-threshold", defaults.LowThreshold, "Highest complexity of the low risk band")
	cmd.Flags().IntVar(&f.mediumThreshold, "medium-threshold", defaults.MediumThreshold, "Highest complexity of the medium risk band")
	cmd.Flags().Float64Var(&f.cloneThreshold, "clone-threshold", 0,
		"Lowest similarity of a reported clone, above 0 and at most 1 (default: the\n"+
			"lowest clone type threshold of each language)")
	cmd.Flags().StringVar(&f.cloneGroupMode, "clone-group-mode", string(coreclone.ModeConnected),
		"Algorithm that merges clone pairs into groups: "+joinValues(clone.GroupingModes))
	cmd.Flags().IntVar(&f.minComplexity, "min-complexity", 1, "List only functions with at least this complexity")
	cmd.Flags().IntVar(&f.minCBO, "min-cbo", 0, "List only types with at least this coupling")
	cmd.Flags().StringVar(&f.minSeverity, "min-severity", string(jsdomain.DeadCodeSeverityInfo),
		"List only dead code findings of at least this severity: "+joinValues(deadCodeSeverities))
}

// validate reports the first flag whose value is out of range. The
// complexity bands are checked by apply, together with the configuration
// they are laid over.
func (f *thresholdFlags) validate(cmd *cobra.Command) error {
	if cmd.Flags().Changed("clone-threshold") && (f.cloneThreshold <= 0 || f.cloneThreshold > 1) {
		return fmt.Errorf("--clone-threshold must be above 0 and at most 1")
	}
	if !slices.Contains(clone.GroupingModes, coreclone.GroupingMode(f.cloneGroupMode)) {
		return fmt.Errorf("invalid --clone-group-mode %q, must be one of: %s", f.cloneGroupMode, joinValues(clone.GroupingModes))
	}
	if f.minComplexity < 1 {
		return fmt.Errorf("--min-complexity must be at least 1")
	}
	if f.minCBO < 0 {
		return fmt.Errorf("--min-cbo must not be negative")
	}
	if !slices.Contains(deadCodeSeverities, jsdomain.DeadCodeSeverity(f.minSeverity)) {
		return fmt.Errorf("invalid --min-severity %q, must be one of: %s", f.minSeverity, joinValues(deadCodeSeverities))
	}
	return nil
}

// apply lays the flags that change the analysis over the configuration and
// the options: --low-threshold and --medium-threshold, when given, replace
// the complexity bands of the file.
func (f *thresholdFlags) apply(cmd *cobra.Command, cfg *config.Config, options *analysis.Options) error {
	override(cmd, "low-threshold", &cfg.Complexity.LowThreshold, f.lowThreshold)
	override(cmd, "medium-threshold", &cfg.Complexity.MediumThreshold, f.mediumThreshold)
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("--low-threshold and --medium-threshold over the configuration: %w", err)
	}
	options.CloneOverrides = clone.Overrides{
		SimilarityThreshold: f.cloneThreshold,
		GroupingMode:        coreclone.GroupingMode(f.cloneGroupMode),
	}
	return nil
}

// filter drops the listed findings below the min flags.
func (f *thresholdFlags) filter(results *jsdomain.AnalysisResults) {
	filterFunctions(results.Complexity, f.minComplexity)
	filterClasses(results.CBO, f.minCBO)
	filterDeadCode(results.DeadCode, jsdomain.DeadCodeSeverity(f.minSeverity))
}

// filterFunctions drops the listed functions below minComplexity. The summary
// and every score still cover the complete analyzed population; the filter
// only limits which functions the report lists.
func filterFunctions(complexity *jsdomain.ComplexityResponse, minComplexity int) {
	if complexity == nil || minComplexity <= 1 {
		return
	}
	// A new slice, because Functions can share its backing array with
	// AnalyzedFunctions.
	listed := make([]jsdomain.FunctionComplexity, 0, len(complexity.Functions))
	for _, fn := range complexity.Functions {
		if fn.Metrics.Complexity >= minComplexity {
			listed = append(listed, fn)
		}
	}
	complexity.Functions = listed
}

// filterClasses drops the listed types coupled to fewer than minCBO others.
// AnalyzedClasses keeps them for the figures of the report.
func filterClasses(coupling *jsdomain.CBOResponse, minCBO int) {
	if coupling == nil {
		return
	}
	coupling.Classes = slices.DeleteFunc(slices.Clone(coupling.Classes), func(class jsdomain.ClassCoupling) bool {
		return class.Metrics.CouplingCount < minCBO
	})
}

// filterDeadCode drops the listed findings below minSeverity, and with them
// the functions and files left without a finding.
func filterDeadCode(deadCode *jsdomain.DeadCodeResponse, minSeverity jsdomain.DeadCodeSeverity) {
	if deadCode == nil || minSeverity == deadCodeSeverities[0] {
		return
	}
	below := func(finding jsdomain.DeadCodeFinding) bool {
		return !finding.Severity.IsAtLeast(minSeverity)
	}
	files := make([]jsdomain.FileDeadCode, 0, len(deadCode.Files))
	for _, file := range deadCode.Files {
		functions := make([]jsdomain.FunctionDeadCode, 0, len(file.Functions))
		for _, fn := range file.Functions {
			fn.Findings = slices.DeleteFunc(slices.Clone(fn.Findings), below)
			if len(fn.Findings) > 0 {
				functions = append(functions, fn)
			}
		}
		file.Functions = functions
		file.FileLevelFindings = slices.DeleteFunc(slices.Clone(file.FileLevelFindings), below)
		if len(file.Functions)+len(file.FileLevelFindings) > 0 {
			files = append(files, file)
		}
	}
	deadCode.Files = files
}

// joinValues lists the accepted values of a flag.
func joinValues[T ~string](values []T) string {
	names := make([]string, len(values))
	for i, value := range values {
		names[i] = string(value)
	}
	return strings.Join(names, ", ")
}
