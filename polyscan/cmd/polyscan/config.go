package main

import (
	"fmt"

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

// override replaces a setting with the value of its flag when the flag was
// given on the command line.
func override[T any](cmd *cobra.Command, flag string, setting *T, value T) {
	if cmd.Flags().Changed(flag) {
		*setting = value
	}
}
