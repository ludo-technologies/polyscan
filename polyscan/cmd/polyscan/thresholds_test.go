package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"testing"
)

// thresholdJSON is the part of the JSON report the threshold flags change.
type thresholdJSON struct {
	Complexity struct {
		Functions []struct {
			Name      string `json:"name"`
			RiskLevel string `json:"risk_level"`
		} `json:"functions"`
	} `json:"complexity"`
	Clone struct {
		ClonePairs []struct {
			Similarity float64 `json:"similarity"`
		} `json:"clone_pairs"`
		CloneGroups []json.RawMessage `json:"clone_groups"`
	} `json:"clone"`
	CBO struct {
		Classes []struct {
			Name string `json:"name"`
		} `json:"classes"`
		Summary struct {
			TotalClasses int `json:"total_classes"`
		} `json:"summary"`
	} `json:"cbo"`
	DeadCode struct {
		Files []struct {
			Functions []struct {
				Findings []struct {
					Severity string `json:"severity"`
				} `json:"findings"`
			} `json:"functions"`
			FileLevelFindings []struct {
				Severity string `json:"severity"`
			} `json:"file_level_findings"`
		} `json:"files"`
		Summary struct {
			TotalFindings int `json:"total_findings"`
		} `json:"summary"`
	} `json:"dead_code"`
}

func analyzeThresholds(t *testing.T, args ...string) thresholdJSON {
	t.Helper()
	out, err := run(t, append([]string{"analyze", "--format", "json"}, args...)...)
	if err != nil {
		t.Fatalf("analyze %v: %v\n%s", args, err, out)
	}
	var report thresholdJSON
	// The summary on stderr follows the JSON document in the shared buffer.
	if err := json.NewDecoder(bytes.NewBufferString(out)).Decode(&report); err != nil {
		t.Fatalf("analyze %v: %v\n%s", args, err, out)
	}
	return report
}

func (r thresholdJSON) riskLevel(t *testing.T, name string) string {
	t.Helper()
	for _, fn := range r.Complexity.Functions {
		if fn.Name == name {
			return fn.RiskLevel
		}
	}
	t.Fatalf("function %s is not listed", name)
	return ""
}

func (r thresholdJSON) severities() []string {
	severities := []string{}
	for _, file := range r.DeadCode.Files {
		for _, fn := range file.Functions {
			for _, finding := range fn.Findings {
				severities = append(severities, finding.Severity)
			}
		}
		for _, finding := range file.FileLevelFindings {
			severities = append(severities, finding.Severity)
		}
	}
	sort.Strings(severities)
	return severities
}

// TestAnalyzeComplexityBandFlags covers --low-threshold and
// --medium-threshold: each replaces its key of the configuration file, and a
// key whose flag is not given keeps the value of the file.
func TestAnalyzeComplexityBandFlags(t *testing.T) {
	const sample = "../../testdata/go/sample.go"
	// Server.Handle has complexity 8 and Simple has 1.
	report := analyzeThresholds(t, sample)
	if got := report.riskLevel(t, "Server.Handle"); got != "low" {
		t.Errorf("default bands: Server.Handle is %s, want low", got)
	}

	report = analyzeThresholds(t, "--low-threshold", "1", "--medium-threshold", "2", sample)
	if got := report.riskLevel(t, "Server.Handle"); got != "high" {
		t.Errorf("flags: Server.Handle is %s, want high", got)
	}
	if got := report.riskLevel(t, "Simple"); got != "low" {
		t.Errorf("flags: Simple is %s, want low", got)
	}

	configDir := writeFiles(t, map[string]string{
		"ci.toml": "[complexity]\nlow_threshold = 1\nmedium_threshold = 2\n",
	})
	config := configDir + "/ci.toml"
	if got := analyzeThresholds(t, "--config", config, sample).riskLevel(t, "Server.Handle"); got != "high" {
		t.Errorf("file: Server.Handle is %s, want high", got)
	}
	// The flag replaces medium_threshold, and the file's low_threshold of 1
	// still applies.
	report = analyzeThresholds(t, "--config", config, "--medium-threshold", "19", sample)
	if got := report.riskLevel(t, "Server.Handle"); got != "medium" {
		t.Errorf("flag over file: Server.Handle is %s, want medium", got)
	}
}

// TestAnalyzeCloneFlags covers --clone-threshold and --clone-group-mode. The
// fixture holds one identical pair and two pairs just below 0.85.
func TestAnalyzeCloneFlags(t *testing.T) {
	const clones = "../../testdata/go/clones"
	if got := len(analyzeThresholds(t, clones).Clone.ClonePairs); got != 3 {
		t.Fatalf("default threshold: %d pairs, want 3", got)
	}
	if got := len(analyzeThresholds(t, "--clone-threshold", "0.84", clones).Clone.ClonePairs); got != 3 {
		t.Errorf("--clone-threshold 0.84: %d pairs, want 3", got)
	}
	report := analyzeThresholds(t, "--clone-threshold", "0.9", clones)
	if len(report.Clone.ClonePairs) != 1 || report.Clone.ClonePairs[0].Similarity != 1 {
		t.Errorf("--clone-threshold 0.9: pairs %+v, want only the identical pair", report.Clone.ClonePairs)
	}

	for _, mode := range []string{"connected", "k_core", "star_medoid", "complete_linkage", "centroid"} {
		report := analyzeThresholds(t, "--clone-group-mode", mode, clones)
		if len(report.Clone.ClonePairs) != 3 {
			t.Errorf("--clone-group-mode %s: %d pairs, want 3", mode, len(report.Clone.ClonePairs))
		}
	}
}

// TestAnalyzeCloneFlagsJavaScript checks that the clone flags reach the
// JavaScript/TypeScript detector as well.
func TestAnalyzeCloneFlagsJavaScript(t *testing.T) {
	body := func(name string) string {
		return "export function " + name + "(items) {\n" +
			"  const out = [];\n" +
			"  for (const item of items) {\n" +
			"    if (item.active) {\n" +
			"      out.push(item.id);\n" +
			"    } else if (item.pending) {\n" +
			"      out.push(-item.id);\n" +
			"    }\n" +
			"  }\n" +
			"  out.sort();\n" +
			"  out.reverse();\n" +
			"  return out;\n" +
			"}\n"
	}
	dir := writeFiles(t, map[string]string{
		"a.js": body("first"),
		"b.js": body("second"),
		// The third copy differs, so its pairs score below the identical one.
		"c.js": "export function third(items) {\n" +
			"  const out = [];\n" +
			"  for (const item of items) {\n" +
			"    if (item.active) {\n" +
			"      out.push(item.id);\n" +
			"    }\n" +
			"  }\n" +
			"  while (out.length > 3) {\n" +
			"    out.pop();\n" +
			"  }\n" +
			"  out.sort();\n" +
			"  return out;\n" +
			"}\n",
	})
	all := analyzeThresholds(t, "--select", "clone", dir)
	// The renamed pair scores just below 0.85 and the other two pairs 0.67.
	if len(all.Clone.ClonePairs) != 3 {
		t.Fatalf("default threshold: %d pairs, want 3", len(all.Clone.ClonePairs))
	}
	strict := analyzeThresholds(t, "--select", "clone", "--clone-threshold", "0.8", dir)
	if len(strict.Clone.ClonePairs) != 1 {
		t.Errorf("--clone-threshold 0.8: %d pairs, want only the renamed pair", len(strict.Clone.ClonePairs))
	}

	// The three functions are one connected group.
	connected := analyzeThresholds(t, "--select", "clone", "--clone-group-mode", "connected", dir)
	if len(connected.Clone.CloneGroups) != 1 {
		t.Errorf("connected: %d groups, want 1", len(connected.Clone.CloneGroups))
	}
	kCore := analyzeThresholds(t, "--select", "clone", "--clone-group-mode", "k_core", dir)
	if len(kCore.Clone.ClonePairs) != 3 {
		t.Errorf("k_core: %d pairs, want 3", len(kCore.Clone.ClonePairs))
	}
}

// TestAnalyzeMinCBO covers --min-cbo for both pipelines: the list is
// shortened and the summary still counts every type. The unit of the
// JavaScript/TypeScript analysis is the module, named after its file.
func TestAnalyzeMinCBO(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"go.mod":    "module example.com/app\n",
		"app.go":    "package app\n\ntype Server struct {\n\tcfg Config\n\tlog Logger\n}\n\ntype Client struct {\n\tcfg Config\n}\n\ntype Config struct{}\n\ntype Logger struct{}\n",
		"svc.ts":    "import { Repo } from './repo';\nimport { Mailer } from './mailer';\nexport class Service {\n  constructor(private repo: Repo, private mailer: Mailer) {}\n}\n",
		"repo.ts":   "export class Repo {}\n",
		"mailer.ts": "export class Mailer {}\n",
	})
	names := func(report thresholdJSON) []string {
		names := []string{}
		for _, class := range report.CBO.Classes {
			names = append(names, class.Name)
		}
		sort.Strings(names)
		return names
	}
	all := analyzeThresholds(t, "--select", "cbo", dir)
	for _, want := range []string{"Client", "Server", "svc"} {
		found := false
		for _, name := range names(all) {
			found = found || name == want
		}
		if !found {
			t.Fatalf("default: %s is not listed among %v", want, names(all))
		}
	}

	filtered := analyzeThresholds(t, "--select", "cbo", "--min-cbo", "2", dir)
	if got, want := names(filtered), []string{"Server", "svc"}; !reflect.DeepEqual(got, want) {
		t.Errorf("--min-cbo 2 lists %v, want %v", got, want)
	}
	if filtered.CBO.Summary.TotalClasses != all.CBO.Summary.TotalClasses {
		t.Errorf("--min-cbo changed the summary: %d types, want %d",
			filtered.CBO.Summary.TotalClasses, all.CBO.Summary.TotalClasses)
	}

	// The HTML report counts the types from the list, so the count must not
	// follow the filter either.
	classCount := func(args ...string) string {
		path := filepath.Join(t.TempDir(), "report.html")
		args = append([]string{"analyze", "--no-open", "--select", "cbo", "-o", path}, append(args, dir)...)
		if out, err := run(t, args...); err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		html, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		count := regexp.MustCompile(`[0-9,]+<small>classes</small>`).Find(html)
		if count == nil {
			t.Fatalf("%v: the report has no class count", args)
		}
		return string(count)
	}
	if got, want := classCount("--min-cbo", "99"), classCount(); got != want {
		t.Errorf("--min-cbo 99: the HTML report counts %s, want %s", got, want)
	}
}

// TestAnalyzeMinSeverity covers --min-severity: the findings below it are
// not listed, and the summary still counts them.
func TestAnalyzeMinSeverity(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"a.ts": "import { used, gone } from './b';\nexport function run(x: number) {\n  return used(x);\n  console.log('dead');\n}\nexport const leftover = 1;\n",
		"b.ts": "export function used(x: number) {\n  return x + 1;\n}\nexport function gone() {\n  return 2;\n}\n",
	})
	all := analyzeThresholds(t, "--select", "deadcode", dir)
	if got, want := all.severities(), []string{"critical", "info", "warning", "warning"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("default lists %v, want %v", got, want)
	}

	warning := analyzeThresholds(t, "--select", "deadcode", "--min-severity", "warning", dir)
	if got, want := warning.severities(), []string{"critical", "warning", "warning"}; !reflect.DeepEqual(got, want) {
		t.Errorf("--min-severity warning lists %v, want %v", got, want)
	}

	critical := analyzeThresholds(t, "--select", "deadcode", "--min-severity", "critical", dir)
	if got, want := critical.severities(), []string{"critical"}; !reflect.DeepEqual(got, want) {
		t.Errorf("--min-severity critical lists %v, want %v", got, want)
	}
	if len(critical.DeadCode.Files) != 1 {
		t.Errorf("--min-severity critical lists %d files, want only the one with the critical finding", len(critical.DeadCode.Files))
	}
	if critical.DeadCode.Summary.TotalFindings != all.DeadCode.Summary.TotalFindings {
		t.Errorf("--min-severity changed the summary: %d findings, want %d",
			critical.DeadCode.Summary.TotalFindings, all.DeadCode.Summary.TotalFindings)
	}
}

func TestAnalyzeRejectsBadThresholds(t *testing.T) {
	for _, args := range [][]string{
		{"--low-threshold", "0"},
		{"--low-threshold", "19"},
		{"--medium-threshold", "9"},
		{"--clone-threshold", "0"},
		{"--clone-threshold", "1.5"},
		{"--clone-group-mode", "star"},
		{"--min-cbo", "-1"},
		{"--min-severity", "high"},
	} {
		args = append([]string{"analyze", "--format", "json"}, append(args, "../../testdata/go")...)
		if _, err := run(t, args...); err == nil {
			t.Errorf("%v: expected an error", args)
		}
	}
}
