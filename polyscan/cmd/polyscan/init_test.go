package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ludo-technologies/polyscan/polyscan/internal/config"
)

func TestInitWritesTheDefaultConfiguration(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"main.go": "package main\n\nfunc main() {}\n",
	})
	t.Chdir(dir)

	out, err := run(t, "init")
	if err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Wrote "+config.FileName+"\n") || !strings.Contains(out, "this directory or below it") {
		t.Errorf("init output = %q, want the file and where it applies", out)
	}

	content, err := os.ReadFile(filepath.Join(dir, config.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != config.Template() {
		t.Errorf("init wrote:\n%s\nwant the template", content)
	}

	// The file is one polyscan reads, and it leaves the defaults in place.
	cfg, err := config.Load("", dir)
	if err != nil {
		t.Fatalf("Load of the written file: %v", err)
	}
	cfg.Analysis.Exclude = nil
	if want := config.Default(); !reflect.DeepEqual(cfg, want) {
		t.Errorf("the written file gives %+v, want the defaults %+v", cfg, want)
	}
	if out, err := run(t, "check", "--quiet", "."); err != nil {
		t.Errorf("check with the written file: %v\n%s", err, out)
	}
}

func TestInitLeavesAnExistingFileAlone(t *testing.T) {
	const existing = "[complexity]\nlow_threshold = 4\n"
	dir := writeFiles(t, map[string]string{config.FileName: existing})
	t.Chdir(dir)

	out, err := run(t, "init")
	if err == nil {
		t.Fatalf("init over an existing file succeeded:\n%s", out)
	}
	if !strings.Contains(err.Error(), config.FileName+" already exists") || !strings.Contains(err.Error(), "--force") {
		t.Errorf("error = %q, want it to name the file and --force", err)
	}
	if content, _ := os.ReadFile(config.FileName); string(content) != existing {
		t.Errorf("init without --force changed the file to:\n%s", content)
	}

	if out, err := run(t, "init", "--force"); err != nil {
		t.Fatalf("init --force: %v\n%s", err, out)
	}
	if content, _ := os.ReadFile(config.FileName); string(content) != config.Template() {
		t.Errorf("init --force wrote:\n%s\nwant the template", content)
	}
}

func TestInitWritesTheFileNamedByConfig(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	path := filepath.Join("config", "ci.polyscan.toml")

	out, err := run(t, "init", "--config", path)
	if err != nil {
		t.Fatalf("init --config: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Wrote "+path+"\n") || !strings.Contains(out, "polyscan analyze --config "+path) {
		t.Errorf("init output = %q, want the file and how to pass it", out)
	}
	if _, err := os.Stat(config.FileName); err == nil {
		t.Errorf("init --config also wrote %s", config.FileName)
	}
	if _, err := config.Load(path, dir); err != nil {
		t.Errorf("Load of %s: %v", path, err)
	}

	// A file named .polyscan.toml in another directory is found by discovery
	// from that directory, so the message says where.
	nested := filepath.Join("packages", "api", config.FileName)
	out, err = run(t, "init", "-c", nested)
	if err != nil {
		t.Fatalf("init -c: %v\n%s", err, out)
	}
	if want := "analyzed in " + filepath.Join("packages", "api") + " or below it"; !strings.Contains(out, want) {
		t.Errorf("init output = %q, want %q", out, want)
	}
}

func TestInitRejectsArgumentsAndAnEmptyName(t *testing.T) {
	t.Chdir(t.TempDir())
	if out, err := run(t, "init", "src"); err == nil {
		t.Errorf("init with an argument succeeded:\n%s", out)
	}
	if out, err := run(t, "init", "--config", ""); err == nil {
		t.Errorf("init with an empty --config succeeded:\n%s", out)
	}
	if entries, _ := os.ReadDir("."); len(entries) != 0 {
		t.Errorf("a rejected init left %d entries behind", len(entries))
	}
}
