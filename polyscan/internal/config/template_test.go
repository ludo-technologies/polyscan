package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The template is a valid file, and reading it gives the defaults.
func TestTemplateHoldsTheDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	if err := os.WriteFile(path, []byte(Template()), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path, "")
	if err != nil {
		t.Fatalf("Load of the template: %v", err)
	}
	// The template writes the empty exclude list out, which reads as an
	// empty slice rather than a nil one.
	if len(got.Analysis.Exclude) != 0 {
		t.Errorf("analysis.exclude = %v, want none", got.Analysis.Exclude)
	}
	got.Analysis.Exclude = nil
	if want := Default(); !reflect.DeepEqual(got, want) {
		t.Errorf("Load of the template = %+v, want the defaults %+v", got, want)
	}
}

// Every key of Config is in the template under its section, with a comment
// above it, so a setting added later cannot be left out.
func TestTemplateListsEverySetting(t *testing.T) {
	sections := map[string][]string{}
	var current string
	lines := strings.Split(Template(), "\n")
	commented := map[string]bool{}
	for i, line := range lines {
		switch {
		case strings.HasPrefix(line, "["):
			current = strings.Trim(line, "[]")
		case strings.Contains(line, " = ") && !strings.HasPrefix(line, "#"):
			key := current + "." + strings.SplitN(line, " = ", 2)[0]
			sections[current] = append(sections[current], key)
			commented[key] = i > 0 && strings.HasPrefix(lines[i-1], "# ")
		}
	}

	root := reflect.TypeOf(Config{})
	settings := 0
	for i := 0; i < root.NumField(); i++ {
		section := root.Field(i).Tag.Get("toml")
		fields := root.Field(i).Type
		for j := 0; j < fields.NumField(); j++ {
			key := section + "." + fields.Field(j).Tag.Get("toml")
			settings++
			explained, listed := commented[key]
			if !listed {
				t.Errorf("the template has no %s", key)
			} else if !explained {
				t.Errorf("%s has no comment above it", key)
			}
		}
	}
	if len(commented) != settings {
		t.Errorf("the template lists %d settings, Config has %d: %v", len(commented), settings, sections)
	}
}

func TestTemplateQuotesExcludePatterns(t *testing.T) {
	if got, want := stringArray([]string{"fixtures", `a"b`}), `["fixtures", "a\"b"]`; got != want {
		t.Errorf("stringArray = %s, want %s", got, want)
	}
}
