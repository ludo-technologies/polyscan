package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/ludo-technologies/polyscan/polyscan/internal/config"
	"github.com/spf13/cobra"
)

func initCmd() *cobra.Command {
	var (
		path  string
		force bool
	)
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Write a configuration file with every setting at its default",
		Long: "Write a " + config.FileName + ` in the current directory.

The file lists every setting with its default and a comment that says what
it does, so it changes nothing until you edit it. polyscan reads it for any
path analyzed in that directory or below it.

An existing file is left alone unless --force is given. A jscan
configuration file in the same directory is not read, and init warns about
it.

Examples:
  polyscan init                           # Write ` + config.FileName + `
  polyscan init --force                   # Replace the file that is there
  polyscan init --config ci.polyscan.toml # Write a file to pass with --config`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := writeConfigFile(path, force); err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "Wrote %s\n", path)
			if filepath.Base(path) == config.FileName {
				fmt.Fprintf(out, "polyscan reads it for any path analyzed in %s or below it.\n", describeDir(filepath.Dir(path)))
			} else {
				fmt.Fprintf(out, "Pass it with --config: polyscan analyze --config %s .\n", path)
			}
			// Without the new file a run fails on a jscan one. With it the run
			// passes, so this is the last chance to say that the old settings
			// do not apply.
			for _, legacy := range config.LegacyFiles(filepath.Dir(path)) {
				fmt.Fprintf(cmd.ErrOrStderr(), "warning: %s is no longer read: move its settings to %s (see %s)\n",
					legacy, path, config.DocsURL)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&path, "config", "c", config.FileName, "File to write")
	cmd.Flags().BoolVarP(&force, "force", "f", false, "Overwrite the file if it exists")
	return cmd
}

// writeConfigFile writes the configuration template to path, creating the
// directory when it is missing. An existing file is replaced only with force.
func writeConfigFile(path string, force bool) error {
	if path == "" {
		return errors.New("--config needs a file name")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("write configuration: %w", err)
	}
	flags := os.O_WRONLY | os.O_CREATE
	if force {
		flags |= os.O_TRUNC
	} else {
		// O_EXCL fails on a file that is there, so nothing is overwritten
		// between a check and the write.
		flags |= os.O_EXCL
	}
	file, err := os.OpenFile(path, flags, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s already exists: pass --force to overwrite it", path)
	}
	if err != nil {
		return fmt.Errorf("write configuration: %w", err)
	}
	if _, err := file.WriteString(config.Template()); err != nil {
		_ = file.Close()
		return fmt.Errorf("write configuration: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("write configuration: %w", err)
	}
	return nil
}

// describeDir names a directory in the message init prints.
func describeDir(dir string) string {
	if dir == "." {
		return "this directory"
	}
	return dir
}
