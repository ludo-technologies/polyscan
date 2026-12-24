// Command polyscan is a code quality analyzer that detects the language of
// each file by its extension.
//
// It has four subcommands: analyze runs the analysis and writes a report,
// check gates CI on quality thresholds, init writes a configuration file,
// and version prints build information.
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
	cmd.AddCommand(analyzeCmd())
	cmd.AddCommand(checkCmd())
	cmd.AddCommand(initCmd())
	cmd.AddCommand(versionCmd())
	return cmd
}

func versionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Run: func(cmd *cobra.Command, args []string) {
			verbose, _ := cmd.Flags().GetBool("verbose")
			if verbose {
				fmt.Fprintln(cmd.OutOrStdout(), version.Full())
			} else {
				fmt.Fprintf(cmd.OutOrStdout(), "polyscan version %s\n", version.Version)
			}
		},
	}
	cmd.Flags().BoolP("verbose", "v", false, "Show detailed version information")
	return cmd
}
