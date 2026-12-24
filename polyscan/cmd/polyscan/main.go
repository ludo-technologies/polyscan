// Command polyscan is a code quality analyzer that detects the language of
// each file by its extension.
//
// It has three subcommands: analyze runs the analysis and writes a report,
// check gates CI on quality thresholds, and version prints build information.
package main

import (
	"fmt"
	"os"

	"github.com/ludo-technologies/polyscan/polyscan/internal/version"
	"github.com/spf13/cobra"
)

func main() {
	if err := rootCmd().Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(exitCodeFor(err))
	}
}

func rootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:          "polyscan",
		Short:        "polyscan - multi-language static analyzer",
		SilenceUsage: true,
		// main prints the error itself, once.
		SilenceErrors: true,
		Long: "polyscan is a static analyzer that measures code quality across Go, Rust, C++, " +
			"Java and JavaScript/TypeScript.\nIt analyzes cyclomatic complexity, code clones, " +
			"dependencies, dead code, coupling (CBO), and cohesion (LCOM4), with availability " +
			"depending on the language.",
		Version: version.Version,
	}
	// No -v shorthand: on this command -v is --version.
	cmd.PersistentFlags().Bool(verboseFlag, false,
		"Report on stderr the configuration that was loaded, the files collected\n"+
			"and left out, and the time each analysis took")
	cmd.AddCommand(analyzeCmd())
	cmd.AddCommand(checkCmd())
	cmd.AddCommand(versionCmd())
	return cmd
}

// verboseFlag is the global flag that turns on the log of a run.
const verboseFlag = "verbose"

// isVerbose reports whether the global --verbose flag was given.
func isVerbose(cmd *cobra.Command) bool {
	verbose, _ := cmd.Flags().GetBool(verboseFlag)
	return verbose
}

func versionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Run: func(cmd *cobra.Command, args []string) {
			if isVerbose(cmd) {
				fmt.Fprintln(cmd.OutOrStdout(), version.Full())
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "polyscan version %s\n", version.Version)
			}
		},
	}
	// The flag of this command takes the place of the global one.
	cmd.Flags().BoolP(verboseFlag, "v", false, "Show detailed version information")
	return cmd
}
