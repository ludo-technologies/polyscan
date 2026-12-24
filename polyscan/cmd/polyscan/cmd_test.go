package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
)

func run(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := rootCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

// analyzeJSON is the part of the unified JSON shape the tests read.
type analyzeJSON struct {
	Complexity *struct {
		Functions []struct {
			Name      string `json:"name"`
			Language  string `json:"language"`
			RiskLevel string `json:"risk_level"`
		} `json:"functions"`
		Summary struct {
			TotalFunctions int `json:"total_functions"`
			TotalFiles     int `json:"total_files"`
			SkippedFiles   int `json:"skipped_files"`
		} `json:"summary"`
	} `json:"complexity"`
	DeadCode    json.RawMessage `json:"dead_code"`
	Diagnostics []struct {
		FilePath string `json:"file_path"`
		Code     string `json:"code"`
		Message  string `json:"message"`
	} `json:"diagnostics"`
	CBO *struct {
		Classes []struct {
			Name     string `json:"name"`
			Language string `json:"language"`
			Metrics  struct {
				CouplingCount    int      `json:"coupling_count"`
				DependentClasses []string `json:"dependent_classes"`
			} `json:"metrics"`
		} `json:"classes"`
		Summary struct {
			TotalClasses int `json:"total_classes"`
		} `json:"summary"`
	} `json:"cbo"`
	Clone *struct {
		ClonePairs []struct {
			Clone1 struct {
				Language string `json:"language"`
			} `json:"clone1"`
		} `json:"clone_pairs"`
		Statistics struct {
			TotalClonePairs int `json:"total_clone_pairs"`
		} `json:"statistics"`
	} `json:"clone"`
	Deps *struct {
		Analysis struct {
			TotalModules int `json:"total_modules"`
			MaxDepth     int `json:"max_depth"`
		} `json:"analysis"`
		Warnings []string `json:"warnings"`
	} `json:"deps"`
	LCOM *struct {
		Classes []struct {
			Name     string `json:"name"`
			Language string `json:"language"`
			Metrics  struct {
				LCOM4 int `json:"lcom4"`
			} `json:"metrics"`
		} `json:"classes"`
		Summary struct {
			TotalClasses int `json:"total_classes"`
		} `json:"summary"`
	} `json:"lcom"`
	Summary *struct {
		HealthScore       int    `json:"health_score"`
		CohesionScore     int    `json:"cohesion_score"`
		LCOMEnabled       bool   `json:"lcom_enabled"`
		CBOEnabled        bool   `json:"cbo_enabled"`
		CBOClasses        int    `json:"cbo_classes"`
		DependencyScore   int    `json:"dependency_score"`
		DepsEnabled       bool   `json:"deps_enabled"`
		Grade             string `json:"grade"`
		TotalFiles        int    `json:"total_files"`
		SkippedFiles      int    `json:"skipped_files"`
		ComplexityEnabled bool   `json:"complexity_enabled"`
		DeadCodeEnabled   bool   `json:"dead_code_enabled"`
		CloneEnabled      bool   `json:"clone_enabled"`
	} `json:"summary"`
}

func TestRuntimeErrorDoesNotPrintUsage(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	out, err := run(t, "analyze", missing)
	if err == nil {
		t.Fatal("analyze returned nil error for a missing path")
	}
	if strings.Contains(out, "Usage:") {
		t.Fatalf("runtime error printed usage:\n%s", out)
	}
}

func TestInvalidAnalysisReturnsClearError(t *testing.T) {
	_, err := run(t, "analyze", "--select", "foo", "../../testdata/go")
	if err == nil {
		t.Fatal("invalid analysis returned nil error")
	}
	if !strings.Contains(err.Error(), "foo") {
		t.Fatalf("error %q does not identify the invalid analysis", err)
	}
}

func TestAnalyzeText(t *testing.T) {
	out, err := run(t, "analyze", "--format", "text", "../../testdata/go/sample.go")
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, out)
	}
	for _, want := range []string{"polyscan Analysis Report", "Server.Handle: 8", "Health Score"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestAnalyzeJSON(t *testing.T) {
	out, err := run(t, "analyze", "--format", "json", "--min-complexity", "5", "../../testdata/go")
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, out)
	}
	doc := decodeAnalyzeJSON(t, out)
	if len(doc.Complexity.Functions) != 2 || doc.Complexity.Summary.TotalFunctions != 9 {
		t.Errorf("listed %d functions of %d, want 2 of 9",
			len(doc.Complexity.Functions), doc.Complexity.Summary.TotalFunctions)
	}
	for _, fn := range doc.Complexity.Functions {
		if fn.Language != "Go" {
			t.Errorf("function %s has language %q, want Go", fn.Name, fn.Language)
		}
	}
	if doc.Clone == nil || doc.Clone.Statistics.TotalClonePairs != 3 {
		t.Errorf("clone = %+v, want 3 pairs", doc.Clone)
	}
	for _, pair := range doc.Clone.ClonePairs {
		if pair.Clone1.Language != "Go" {
			t.Errorf("clone fragment has language %q, want Go", pair.Clone1.Language)
		}
	}
	if doc.Summary == nil || doc.Summary.Grade == "" {
		t.Errorf("summary = %+v, want a health score", doc.Summary)
	}
}

// decodeAnalyzeJSON parses the analyze output, which carries the CLI summary
// after the JSON document on structured formats.
func decodeAnalyzeJSON(t *testing.T, out string) *analyzeJSON {
	t.Helper()
	doc := &analyzeJSON{}
	if err := json.NewDecoder(strings.NewReader(out)).Decode(doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, out)
	}
	return doc
}

func TestAnalyzeHTML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.html")
	out, err := run(t, "analyze", "--no-open", "-o", path, "../../testdata/go")
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, out)
	}
	if !strings.Contains(out, "HTML report written to ") || !strings.Contains(out, "Health Score:") {
		t.Errorf("unexpected output:\n%s", out)
	}
	html, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<title>polyscan Analysis Report", "sample.go", "Duplication"} {
		if !strings.Contains(string(html), want) {
			t.Errorf("HTML report lacks %q", want)
		}
	}
}

func TestAnalyzeSelect(t *testing.T) {
	out, err := run(t, "analyze", "--format", "text", "--select", "clone", "../../testdata/go/clones")
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, out)
	}
	if strings.Contains(out, "Complexity Analysis") || !strings.Contains(out, "Clone Detection") {
		t.Errorf("unexpected output:\n%s", out)
	}
	// Deselected dimensions are left out of the health score, so their
	// category lines must not appear as clean results.
	if strings.Contains(out, "Complexity: ") || !strings.Contains(out, "Code Duplication:") {
		t.Errorf("category scores should list only the selected analyses:\n%s", out)
	}
}

func TestAnalyzeExcludesTestsByDefault(t *testing.T) {
	out, err := run(t, "analyze", "--format", "text", "--select", "complexity", "../../testdata/go/clones")
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, out)
	}
	if strings.Contains(out, "sum_test.go") || !strings.Contains(out, "sum.go") {
		t.Errorf("test file analyzed by default:\n%s", out)
	}
	out, err = run(t, "analyze", "--format", "text", "--select", "complexity", "--include-tests", "../../testdata/go/clones")
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, out)
	}
	if !strings.Contains(out, "sum_test.go") {
		t.Errorf("--include-tests should analyze the test file:\n%s", out)
	}

	// JavaScript follows the same conventions as its dead code analysis.
	dir := t.TempDir()
	for _, name := range []string{"app.ts", "app.test.ts", "app.spec.ts", "__tests__/helper.ts"} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("export function f(a: number) { return a > 0 ? a : -a }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		args []string
		want int
	}{
		{nil, 1},
		{[]string{"--include-tests"}, 4},
	} {
		out, err := run(t, append([]string{"analyze", "--format", "json", "--select", "complexity,deps"}, append(tc.args, dir)...)...)
		if err != nil {
			t.Fatalf("analyze %v: %v\n%s", tc.args, err, out)
		}
		report := decodeAnalyzeJSON(t, out)
		if got := len(report.Complexity.Functions); got != tc.want {
			t.Errorf("%v: %d functions analyzed, want %d\n%s", tc.args, got, tc.want, out)
		}
		// Test files count for complexity only; the dependency graph
		// describes the modules under test.
		if report.Deps == nil || report.Deps.Analysis.TotalModules != 1 {
			t.Errorf("%v: deps = %+v, want the one source module", tc.args, report.Deps)
		}
	}
	// A single analysis over test files alone has no module to analyze.
	out, err = run(t, "analyze", "--format", "json", "--select", "deps", "--include-tests", filepath.Join(dir, "app.test.ts"))
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, out)
	}
	if report := decodeAnalyzeJSON(t, out); report.Deps != nil && report.Deps.Analysis.TotalModules != 0 {
		t.Errorf("deps = %+v, want no modules", report.Deps)
	}

	// The JavaScript conventions do not reach the other languages.
	goDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(goDir, "__tests__"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(goDir, "__tests__", "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, "analyze", "--format", "text", "--select", "complexity", goDir); err != nil || !strings.Contains(out, "main") {
		t.Errorf("__tests__/main.go should be analyzed as Go: %v\n%s", err, out)
	}
}

func TestAnalyzeExclude(t *testing.T) {
	out, err := run(t, "analyze", "--format", "text", "--select", "complexity", "--exclude", "other", "../../testdata/go/clones")
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, out)
	}
	if strings.Contains(out, "other/") || !strings.Contains(out, "sum.go") {
		t.Errorf("excluded directory still analyzed:\n%s", out)
	}
	if _, err := run(t, "analyze", "--format", "text", "--exclude", "*.go", "../../testdata/go/clones"); err == nil {
		t.Error("excluding every file should report that there are none")
	}

	// JavaScript honors the same flag on top of jscan's configuration.
	out, err = run(t, "analyze", "--format", "text", "--select", "complexity", "--exclude", "simple", "../../testdata/javascript")
	if err == nil {
		t.Errorf("excluding the only JavaScript directory should report no files:\n%s", out)
	}
}

func TestAnalyzeRejectsBadArguments(t *testing.T) {
	for _, args := range [][]string{
		{"analyze"},
		{"analyze", "--select", "lint", "../../testdata/go"},
		{"analyze", "--select=", "../../testdata/go"},
		{"analyze", "--format", "yaml", "../../testdata/go"},
		{"analyze", "--min-complexity", "0", "../../testdata/go"},
		{"analyze", "does-not-exist"},
	} {
		if _, err := run(t, args...); err == nil {
			t.Errorf("%v: expected an error", args)
		}
	}
}

// TestAnalyzeJavaScriptOnlySelection covers a selection that leaves nothing
// for the generic engine: a Go-only tree then has no analysis at all.
func TestAnalyzeJavaScriptOnlySelection(t *testing.T) {
	if _, err := run(t, "analyze", "--select", "deadcode", "../../testdata/go"); err == nil {
		t.Error("a JavaScript-only selection over a Go tree should find no files")
	}
	out, err := run(t, "analyze", "--format", "text", "--select", "deadcode", "../../testdata/javascript")
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Dead Code Analysis") {
		t.Errorf("unexpected output:\n%s", out)
	}
}

func TestVersion(t *testing.T) {
	out, err := run(t, "version")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out, "polyscan version ") {
		t.Errorf("unexpected output %q", out)
	}
}

func TestAnalyzeJavaScriptOnly(t *testing.T) {
	out, err := run(t, "analyze", "--format", "text", "../../testdata/javascript")
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, out)
	}
	if !strings.Contains(out, "polyscan Analysis Report") || !strings.Contains(out, "Health Score") {
		t.Errorf("expected the unified text report, got:\n%s", out)
	}
}

func TestAnalyzeMixedTreeJSON(t *testing.T) {
	out, err := run(t, "analyze", "--format", "json", "../../testdata")
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, out)
	}
	doc := decodeAnalyzeJSON(t, out)
	languages := map[string]int{}
	for _, fn := range doc.Complexity.Functions {
		languages[fn.Language]++
	}
	for _, language := range []string{"Go", "Rust", "C++", "Java", "JavaScript"} {
		if languages[language] == 0 {
			t.Errorf("no %s function in the unified complexity report, got %v", language, languages)
		}
	}
	if len(doc.DeadCode) == 0 {
		t.Errorf("the unified report should carry the JavaScript dead code analysis")
	}
	if doc.Summary == nil || !doc.Summary.ComplexityEnabled || !doc.Summary.DeadCodeEnabled || !doc.Summary.CloneEnabled {
		t.Errorf("summary = %+v, want every run dimension enabled", doc.Summary)
	}
}

func TestAnalyzeMixedTreeHTML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "report.html")
	out, err := run(t, "analyze", "--no-open", "-o", path, "../../testdata")
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, out)
	}
	if !strings.Contains(out, "HTML report written to ") {
		t.Errorf("unexpected output:\n%s", out)
	}
	if strings.Contains(out, "JavaScript HTML report") {
		t.Errorf("the report is unified; there should be no separate JavaScript report:\n%s", out)
	}
	html, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<title>polyscan Analysis Report", "sample.go", "deadcode.js"} {
		if !strings.Contains(string(html), want) {
			t.Errorf("HTML report lacks %q", want)
		}
	}
}

func TestFileURL(t *testing.T) {
	for path, want := range map[string]string{
		"/tmp/report.html":        "file:///tmp/report.html",
		"/tmp/a b#1/report?.html": "file:///tmp/a%20b%231/report%3F.html",
	} {
		if got := fileURL(path); got != want {
			t.Errorf("fileURL(%q) = %q, want %q", path, got, want)
		}
	}
}

// TestAnalyzeChargesParseErrorsWithoutComplexity covers #92: a run that
// leaves complexity out still reports and charges the files it could not
// parse.
func TestAnalyzeChargesParseErrorsWithoutComplexity(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"ok.js":     "export function ok(a) { return a; }\n",
		"broken.js": "function broken( {\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	out, err := run(t, "analyze", "--format", "json", "--select", "deadcode", dir)
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, out)
	}
	doc := decodeAnalyzeJSON(t, out)
	if doc.Summary == nil || doc.Summary.TotalFiles != 2 || doc.Summary.SkippedFiles != 1 {
		t.Fatalf("summary = %+v, want 2 files with 1 skipped", doc.Summary)
	}
	if doc.Summary.HealthScore >= 100 {
		t.Errorf("health score = %d, want the parse-error penalty applied", doc.Summary.HealthScore)
	}
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != "parse_error" ||
		!strings.HasSuffix(doc.Diagnostics[0].FilePath, "broken.js") || !strings.HasPrefix(doc.Diagnostics[0].Message, "syntax error") {
		t.Errorf("diagnostics = %+v, want the broken file's parse error", doc.Diagnostics)
	}
	for _, want := range []string{"1 of 2 files skipped (parse errors)", "broken.js] parse_error: syntax error"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestAnalyzeGoDependencies(t *testing.T) {
	out, err := run(t, "analyze", "--format", "json", "--select", "deps", "../../testdata/godeps")
	if err != nil {
		t.Fatal(err)
	}
	doc := decodeAnalyzeJSON(t, out)
	if doc.Deps == nil {
		t.Fatal("expected a deps section for a Go module")
	}
	if doc.Deps.Analysis.TotalModules != 3 || doc.Deps.Analysis.MaxDepth != 2 {
		t.Errorf("deps analysis = %+v, want 3 packages at depth 2", doc.Deps.Analysis)
	}
	if doc.Summary == nil || !doc.Summary.DepsEnabled {
		t.Errorf("summary = %+v, want the dependency dimension enabled", doc.Summary)
	}

	out, err = run(t, "analyze", "--format", "text", "--select", "deps", "../../testdata/godeps")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Total modules: 3", "Max depth: 2", "Dependencies:"} {
		if !strings.Contains(out, want) {
			t.Errorf("text output lacks %q:\n%s", want, out)
		}
	}
}

func TestAnalyzeGoDependenciesWithoutModule(t *testing.T) {
	// The fixture lies inside polyscan's own module, so it has to move out
	// to lose its go.mod.
	dir := t.TempDir()
	content, err := os.ReadFile("../../testdata/go/sample.go")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sample.go"), content, 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, "analyze", "--format", "json", "--select", "deps,complexity", dir)
	if err != nil {
		t.Fatal(err)
	}
	doc := decodeAnalyzeJSON(t, out)
	if doc.Deps != nil {
		t.Errorf("deps = %+v, want none outside a module", doc.Deps)
	}
	if doc.Summary == nil || doc.Summary.DepsEnabled {
		t.Errorf("summary = %+v, want the dependency dimension left out", doc.Summary)
	}
	if !strings.Contains(out, "no go.mod above it") {
		t.Errorf("output lacks the go.mod warning:\n%s", out)
	}
}

func TestAnalyzeJavaDependencies(t *testing.T) {
	out, err := run(t, "analyze", "--format", "json", "--select", "deps", "../../testdata/javadeps")
	if err != nil {
		t.Fatal(err)
	}
	doc := decodeAnalyzeJSON(t, out)
	if doc.Deps == nil {
		t.Fatal("expected a deps section for Java packages")
	}
	if doc.Deps.Analysis.TotalModules != 3 {
		t.Errorf("deps analysis = %+v, want 3 packages", doc.Deps.Analysis)
	}
	if doc.Summary == nil || !doc.Summary.DepsEnabled {
		t.Errorf("summary = %+v, want the dependency dimension enabled", doc.Summary)
	}
}

func TestAnalyzeRustDependencies(t *testing.T) {
	out, err := run(t, "analyze", "--format", "json", "--select", "deps", "../../testdata/rustdeps")
	if err != nil {
		t.Fatal(err)
	}
	doc := decodeAnalyzeJSON(t, out)
	if doc.Deps == nil {
		t.Fatal("expected a deps section for Rust modules")
	}
	if doc.Deps.Analysis.TotalModules != 4 {
		t.Errorf("deps analysis = %+v, want 2 crate roots and 2 modules", doc.Deps.Analysis)
	}
	if doc.Summary == nil || !doc.Summary.DepsEnabled {
		t.Errorf("summary = %+v, want the dependency dimension enabled", doc.Summary)
	}
}

func TestAnalyzeGoDependenciesOnlyCountsSkippedFiles(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can read an unreadable file")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/skip\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.go"), []byte("package main\n"), 0o000); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, "analyze", "--format", "json", "--select", "deps", dir)
	if err != nil {
		t.Fatal(err)
	}
	doc := decodeAnalyzeJSON(t, out)
	if doc.Summary == nil || doc.Summary.TotalFiles != 2 || doc.Summary.SkippedFiles != 1 {
		t.Errorf("summary = %+v, want 2 files with 1 skipped whichever analyses ran", doc.Summary)
	}
}

func TestAnalyzeCohesion(t *testing.T) {
	dir := t.TempDir()
	// A Go type next to a JavaScript file: lcom alone must not start the
	// JavaScript pipeline with nothing selected.
	if err := os.WriteFile(filepath.Join(dir, "a.go"), []byte("package p\n\ntype T struct{ a, b int }\n\nfunc (t *T) A() { t.a++ }\nfunc (t *T) B() { t.b++ }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.js"), []byte("export function f() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, "analyze", "--format", "json", "--select", "lcom", dir)
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, out)
	}
	doc := decodeAnalyzeJSON(t, out)
	if doc.LCOM == nil || len(doc.LCOM.Classes) != 1 {
		t.Fatalf("lcom = %+v, want one class", doc.LCOM)
	}
	class := doc.LCOM.Classes[0]
	if class.Name != "T" || class.Language != "Go" || class.Metrics.LCOM4 != 2 {
		t.Errorf("class = %+v, want T (Go) with LCOM4 2", class)
	}
	if doc.Summary == nil || !doc.Summary.LCOMEnabled || doc.Summary.CohesionScore != 100 {
		t.Errorf("summary = %+v, want cohesion enabled at 100", doc.Summary)
	}

	out, err = run(t, "analyze", "--format", "text", "--select", "lcom", dir)
	if err != nil {
		t.Fatalf("analyze text: %v\n%s", err, out)
	}
	for _, want := range []string{"=== LCOM Analysis ===", "T: LCOM4=2 [low]", "Cohesion:         100/100"} {
		if !strings.Contains(out, want) {
			t.Errorf("text output lacks %q:\n%s", want, out)
		}
	}
}

func TestAnalyzeCoupling(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"go.mod":        "module example.com/app\n",
		"app.go":        "package app\n\nimport \"example.com/app/model\"\n\ntype Server struct {\n\tusers []model.User\n\tcfg   Config\n}\n\ntype Config struct{}\n",
		"model/user.go": "package model\n\ntype User struct{}\n",
		"a.js":          "import { z } from 'zod';\nexport function f() { return z; }\n",
	}
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	out, err := run(t, "analyze", "--format", "json", "--select", "cbo", dir)
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, out)
	}
	doc := decodeAnalyzeJSON(t, out)
	// Config and User count toward the population, but only Server and the
	// JavaScript module have nonzero coupling and appear in the listing.
	if doc.CBO == nil || len(doc.CBO.Classes) != 2 || doc.CBO.Summary.TotalClasses != 4 {
		t.Fatalf("cbo = %+v, want two listed classes and four analyzed classes", doc.CBO)
	}
	server := doc.CBO.Classes[0]
	if server.Name != "Server" || server.Language != "Go" || server.Metrics.CouplingCount != 2 ||
		!reflect.DeepEqual(server.Metrics.DependentClasses, []string{"Config", "model.User"}) {
		t.Errorf("class = %+v, want Server (Go) coupled to Config and model.User", server)
	}
	if module := doc.CBO.Classes[1]; module.Name != "a" || module.Language != "" {
		t.Errorf("class = %+v, want the JavaScript module a", module)
	}
	if doc.Summary == nil || !doc.Summary.CBOEnabled || doc.Summary.CBOClasses != 4 {
		t.Errorf("summary = %+v, want coupling enabled over 4 classes", doc.Summary)
	}

	out, err = run(t, "analyze", "--format", "text", "--select", "cbo", dir)
	if err != nil {
		t.Fatalf("analyze text: %v\n%s", err, out)
	}
	for _, want := range []string{"=== CBO Analysis ===", "Server: CBO=2 [low]", "Coupling:         100/100"} {
		if !strings.Contains(out, want) {
			t.Errorf("text output lacks %q:\n%s", want, out)
		}
	}
}

func TestAnalyzeOutputPath(t *testing.T) {
	for _, format := range []string{"json", "text"} {
		t.Run(format, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "report."+format)
			if err := os.WriteFile(path, bytes.Repeat([]byte("stale"), 10000), 0600); err != nil {
				t.Fatal(err)
			}
			cmd := rootCmd()
			var stdout, stderr bytes.Buffer
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)
			cmd.SetArgs([]string{"analyze", "--select", "complexity", "--format", format, "--output", path, "../../testdata/go/sample.go"})
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if stdout.Len() != 0 {
				t.Errorf("report leaked to stdout: %s", stdout.String())
			}
			if bytes.Contains(data, []byte("stale")) {
				t.Fatal("output retained stale file contents")
			}
			if format == "json" {
				var doc analyzeJSON
				if err := json.Unmarshal(data, &doc); err != nil {
					t.Fatal(err)
				}
				if doc.Complexity == nil || doc.Summary == nil {
					t.Fatal("missing analysis or summary")
				}
				if !strings.Contains(stderr.String(), "Health Score:") {
					t.Error("missing stderr summary")
				}
			} else if !bytes.Contains(data, []byte("polyscan Analysis Report")) || !bytes.Contains(data, []byte("Server.Handle: 8")) {
				t.Errorf("missing text report: %s", data)
			}
		})
	}
}

// TestAnalyzePrintsBadge checks that the badge follows the report on stderr and
// stays out of stdout, where a JSON or text report can go.
func TestAnalyzePrintsBadge(t *testing.T) {
	const badge = "[![polyscan quality](https://img.shields.io/badge/polyscan-A-brightgreen)](https://github.com/ludo-technologies/polyscan)\n"
	for _, tc := range []struct {
		format string
		args   []string
	}{
		{"html", []string{"--no-open", "--output", filepath.Join(t.TempDir(), "report.html")}},
		{"json", nil},
		{"text", nil},
	} {
		t.Run(tc.format, func(t *testing.T) {
			cmd := rootCmd()
			var stdout, stderr bytes.Buffer
			cmd.SetOut(&stdout)
			cmd.SetErr(&stderr)
			cmd.SetArgs(append([]string{"analyze", "--select", "complexity", "--format", tc.format, "../../testdata/go/sample.go"}, tc.args...))
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(stderr.String(), badge) {
				t.Errorf("stderr lacks the badge:\n%s", stderr.String())
			}
			if strings.Contains(stdout.String(), "img.shields.io") {
				t.Errorf("badge leaked to stdout:\n%s", stdout.String())
			}
		})
	}
}

func TestAnalyzeOutputPathError(t *testing.T) {
	for _, format := range []string{"json", "text", "html"} {
		t.Run(format, func(t *testing.T) {
			out, err := run(t, "analyze", "--select", "complexity", "--format", format, "--no-open", "--output", t.TempDir(), "../../testdata/go/sample.go")
			if err == nil {
				t.Fatal("directory output path returned no error")
			}
			if strings.Contains(out, "Health Score:") || strings.Contains(out, "[Badge]") {
				t.Errorf("reported success after write failure: %s", out)
			}
		})
	}
}

// TestAnalyzeJSONHasNoNull locks the empty-collection contract: a section with
// nothing to report serializes as [] or {}, never null, so consumers need no
// null guards. The declaration-only TypeScript directory also covers a parsed
// population without a single function.
func TestAnalyzeJSONHasNoNull(t *testing.T) {
	declarations := t.TempDir()
	if err := os.WriteFile(filepath.Join(declarations, "types.ts"), []byte("export const x: number = 1;\nexport type T = { a: string };\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"../../testdata/go", "../../testdata/godeps", "../../testdata/javascript/simple", declarations} {
		out, err := run(t, "analyze", "--format", "json", target)
		if err != nil {
			t.Fatalf("analyze %s: %v\n%s", target, err, out)
		}
		var doc any
		if err := json.NewDecoder(strings.NewReader(out)).Decode(&doc); err != nil {
			t.Fatalf("invalid JSON for %s: %v\n%s", target, err, out)
		}
		if nulls := nullPaths(doc, "$"); len(nulls) > 0 {
			t.Errorf("%s: null values at %s", target, strings.Join(nulls, ", "))
		}
	}
}

func nullPaths(value any, path string) []string {
	switch v := value.(type) {
	case nil:
		return []string{path}
	case map[string]any:
		var paths []string
		for key, child := range v {
			paths = append(paths, nullPaths(child, path+"."+key)...)
		}
		return paths
	case []any:
		var paths []string
		for i, child := range v {
			paths = append(paths, nullPaths(child, path+"["+strconv.Itoa(i)+"]")...)
		}
		return paths
	}
	return nil
}

// writeFiles writes each named file into a new temporary directory and
// returns the directory.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestCheckExitCodes(t *testing.T) {
	deadCode := writeFiles(t, map[string]string{
		"dead.js": "export function f(a) {\n  return a;\n  console.log(a);\n}\n",
	})
	broken := writeFiles(t, map[string]string{
		"ok.js":     "export function ok(a) { return a; }\n",
		"broken.js": "function broken( {\n",
	})
	cycle := writeFiles(t, map[string]string{
		"a.js": "import { b } from './b.js';\nexport function a() { return b(); }\n",
		"b.js": "import { a } from './a.js';\nexport function b() { return a(); }\n",
	})

	for _, tc := range []struct {
		name string
		args []string
		want int
	}{
		{"clean", []string{"../../testdata/go"}, 0},
		{"complexity above the limit", []string{"--max-complexity", "2", "../../testdata/go"}, exitCodeQualityIssues},
		{"dead code", []string{deadCode}, exitCodeQualityIssues},
		{"allowed dead code", []string{"--allow-dead-code", deadCode}, 0},
		{"parse error", []string{broken}, exitCodeAnalysisError},
		{"allowed parse error", []string{"--allow-parse-errors", broken}, 0},
		{"cycle", []string{cycle}, exitCodeQualityIssues},
		{"cycles within the limit", []string{"--max-cycles", "1", cycle}, 0},
		{"allowed cycle", []string{"--allow-circular-deps", cycle}, 0},
		{"cycle not selected", []string{"--select", "complexity,clone", cycle}, 0},
		{"Java package cycle", []string{"--select", "deps", "../../testdata/javadeps"}, exitCodeQualityIssues},
		{"Rust module cycle", []string{"--select", "deps", "../../testdata/rustdeps"}, exitCodeQualityIssues},
		{"missing path", []string{filepath.Join(t.TempDir(), "missing")}, exitCodeAnalysisError},
		{"no source files", []string{t.TempDir()}, exitCodeAnalysisError},
		{"unknown flag", []string{"--bogus", "../../testdata/go"}, exitCodeAnalysisError},
		{"analysis without a verdict", []string{"--select", "cbo", "../../testdata/go"}, exitCodeAnalysisError},
		{"invalid complexity limit", []string{"--max-complexity", "0", "../../testdata/go"}, exitCodeAnalysisError},
		{"negative cycle limit", []string{"--max-cycles", "-1", "../../testdata/go"}, exitCodeAnalysisError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := run(t, append([]string{"check"}, tc.args...)...)
			got := 0
			if err != nil {
				got = exitCodeFor(err)
			}
			if got != tc.want {
				t.Fatalf("exit code = %d, want %d (err: %v)\n%s", got, tc.want, err, out)
			}
		})
	}
}

func TestCheckReportsFindings(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"dead.js": "export function f(a) {\n  return a;\n  console.log(a);\n}\n",
	})
	out, err := run(t, "check", dir)
	if err == nil || err.Error() != "found 1 quality issue(s)" {
		t.Fatalf("err = %v, want one quality issue\n%s", err, out)
	}
	if want := "dead.js:3: Code after return statement is unreachable"; !strings.Contains(out, want) {
		t.Errorf("output lacks %q:\n%s", want, out)
	}

	out, err = run(t, "check", "--select", "complexity", "--max-complexity", "4", "../../testdata/go")
	if err == nil {
		t.Fatalf("check passed a function above the complexity limit\n%s", out)
	}
	if want := "sample.go:11: Branches is too complex (5 > 4)"; !strings.Contains(out, want) {
		t.Errorf("output lacks %q:\n%s", want, out)
	}
}

func TestCheckQuiet(t *testing.T) {
	out, err := run(t, "check", "--quiet", "../../testdata/go")
	if err != nil {
		t.Fatal(err)
	}
	if out != "" {
		t.Errorf("a passing quiet check printed:\n%s", out)
	}

	out, err = run(t, "check", "--quiet", "--select", "complexity,clone", "--max-complexity", "4", "../../testdata/go")
	if err == nil {
		t.Fatal("check passed a function above the complexity limit")
	}
	if !strings.Contains(out, "Branches is too complex") {
		t.Errorf("a failing quiet check left out the issue:\n%s", out)
	}
	for _, unwanted := range []string{"Running quality check", "clone of"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("a failing quiet check printed %q:\n%s", unwanted, out)
		}
	}
}

func TestAnalyzeErrorExitCode(t *testing.T) {
	_, err := run(t, "analyze", filepath.Join(t.TempDir(), "missing"))
	if err == nil {
		t.Fatal("analyze returned nil error for a missing path")
	}
	if got := exitCodeFor(err); got != 1 {
		t.Errorf("analyze exit code = %d, want 1", got)
	}
}

// branchesJS has cyclomatic complexity 4.
const branchesJS = "export function branches(a) {\n" +
	"  if (a > 1) { return 1; }\n" +
	"  if (a > 2) { return 2; }\n" +
	"  if (a > 3) { return 3; }\n" +
	"  return 0;\n" +
	"}\n"

func TestCheckReadsConfigFile(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".polyscan.toml":        "[analysis]\nexclude = [\"gen\"]\n\n[check]\nmax_complexity = 2\n",
		"src/branches.js":       branchesJS,
		"src/gen/generated.js":  branchesJS,
		"src/gen/generated2.js": branchesJS,
	})
	target := filepath.Join(dir, "src")

	out, err := run(t, "check", "--select", "complexity", target)
	if err == nil || exitCodeFor(err) != exitCodeQualityIssues || err.Error() != "found 1 quality issue(s)" {
		t.Fatalf("err = %v, want one quality issue from [check] max_complexity\n%s", err, out)
	}
	if want := "branches is too complex (4 > 2)"; !strings.Contains(out, want) {
		t.Errorf("output lacks %q:\n%s", want, out)
	}

	// A flag takes precedence over the file.
	if out, err := run(t, "check", "--select", "complexity", "--max-complexity", "4", target); err != nil {
		t.Errorf("--max-complexity 4 did not override the file: %v\n%s", err, out)
	}
	// --exclude adds to the file's patterns.
	if out, err := run(t, "check", "--select", "complexity", "--exclude", "branches.js", target); err == nil || exitCodeFor(err) != exitCodeAnalysisError {
		t.Errorf("err = %v, want no files left to check\n%s", err, out)
	}
}

func TestConfigFlag(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".polyscan.toml": "[check]\nmax_complexity = 2\n",
		"ci.toml":        "[check]\nmax_complexity = 4\n",
		"branches.js":    branchesJS,
	})
	out, err := run(t, "check", "--select", "complexity", "-c", filepath.Join(dir, "ci.toml"), dir)
	if err != nil {
		t.Errorf("the --config file did not replace the discovered one: %v\n%s", err, out)
	}
}

func TestConfigComplexityThresholds(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".polyscan.toml": "[complexity]\nlow_threshold = 2\nmedium_threshold = 3\n",
		"branches.js":    branchesJS,
	})
	src, err := os.ReadFile("../../testdata/go/sample.go")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sample.go"), src, 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := run(t, "analyze", "--format", "json", "--select", "complexity", dir)
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, out)
	}
	doc := decodeAnalyzeJSON(t, out)
	// Both complexity 4, above medium_threshold 3, in either language.
	want := map[string]bool{"branches": true, "Branches": true}
	for _, fn := range doc.Complexity.Functions {
		if want[fn.Name] {
			if fn.RiskLevel != "high" {
				t.Errorf("%s risk = %s, want high", fn.Name, fn.RiskLevel)
			}
			delete(want, fn.Name)
		}
	}
	if len(want) > 0 {
		t.Errorf("functions missing from the report: %v\n%s", want, out)
	}
}

func TestConfigRejectsJscanFile(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"jscan.config.json": "{}",
		"branches.js":       branchesJS,
	})
	out, err := run(t, "check", dir)
	if err == nil || exitCodeFor(err) != exitCodeAnalysisError || !strings.Contains(err.Error(), "jscan.config.json is no longer read") {
		t.Errorf("err = %v, want an analysis error naming jscan.config.json\n%s", err, out)
	}
	if _, err := run(t, "analyze", "--format", "text", dir); err == nil {
		t.Error("analyze ignored jscan.config.json")
	}
}

func TestCheckRejectsMalformedExclude(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".polyscan.toml": "[analysis]\nexclude = [\"src/[\"]\n",
		"branches.js":    branchesJS,
	})
	out, err := run(t, "check", "--select", "complexity", "--max-complexity", "100", dir)
	if err == nil || exitCodeFor(err) != exitCodeAnalysisError || !strings.Contains(err.Error(), `analysis.exclude: invalid pattern "src/["`) {
		t.Errorf("err = %v, want an analysis error naming the pattern\n%s", err, out)
	}

	dir = writeFiles(t, map[string]string{"branches.js": branchesJS})
	if _, err := run(t, "check", "--exclude", "src/[", dir); err == nil || !strings.Contains(err.Error(), `--exclude: invalid pattern "src/["`) {
		t.Errorf("err = %v, want the --exclude pattern named", err)
	}
}

func TestAnalyzeLeavesOutGeneratedFiles(t *testing.T) {
	files := map[string]string{
		"go.mod":       "module demo\n\ngo 1.22\n",
		"status.pb.go": "// Code generated by protoc-gen-go. DO NOT EDIT.\n\npackage demo\n\nfunc Generated(x int) int {\n\tif x > 0 {\n\t\treturn 1\n\t}\n\treturn 0\n}\n",
		"hand.go":      "package demo\n\nfunc Hand(x int) int {\n\tif x > 0 {\n\t\treturn 1\n\t}\n\treturn 0\n}\n",
		"proto/v3.rs":  "// This file is @generated by prost-build.\npub fn generated_rust() -> i32 {\n    1\n}\n",
		// The generated module is the only importer of home.
		"src/routes.gen.ts": "// @generated by router-codegen.\nimport { home } from './home';\nexport const generatedRoutes = [home];\n",
		"src/home.ts":       "export function home(): string {\n  return 'home';\n}\nexport function unusedThing(): number {\n  return 1;\n}\n",
		"src/main.ts":       "import { generatedRoutes } from './routes.gen';\nconsole.log(generatedRoutes);\n",
	}
	dir := writeFiles(t, files)
	generatedFiles := []string{
		filepath.Join(dir, "proto", "v3.rs"),
		filepath.Join(dir, "src", "routes.gen.ts"),
		filepath.Join(dir, "status.pb.go"),
	}

	type report struct {
		Complexity struct {
			Functions []struct {
				Name string `json:"name"`
			} `json:"functions"`
		} `json:"complexity"`
		DeadCode struct {
			Files []struct {
				FilePath          string `json:"file_path"`
				FileLevelFindings []struct {
					Description string `json:"description"`
				} `json:"file_level_findings"`
			} `json:"files"`
			Summary struct {
				TotalFiles int `json:"total_files"`
			} `json:"summary"`
		} `json:"dead_code"`
		GeneratedFiles []string `json:"generated_files"`
		Summary        struct {
			TotalFiles     int `json:"total_files"`
			GeneratedFiles int `json:"generated_files"`
		} `json:"summary"`
	}
	analyze := func(t *testing.T, args ...string) (report, string) {
		t.Helper()
		out, err := run(t, append([]string{"analyze", "--format", "json"}, args...)...)
		if err != nil {
			t.Fatalf("analyze %v: %v\n%s", args, err, out)
		}
		var doc report
		if err := json.NewDecoder(strings.NewReader(out)).Decode(&doc); err != nil {
			t.Fatalf("invalid JSON: %v\n%s", err, out)
		}
		return doc, out
	}
	names := func(doc report) []string {
		var names []string
		for _, fn := range doc.Complexity.Functions {
			names = append(names, fn.Name)
		}
		sort.Strings(names)
		return names
	}

	doc, out := analyze(t, dir)
	if got, want := names(doc), []string{"Hand", "home", "unusedThing"}; !reflect.DeepEqual(got, want) {
		t.Errorf("functions = %v, want %v", got, want)
	}
	if !reflect.DeepEqual(doc.GeneratedFiles, generatedFiles) || doc.Summary.GeneratedFiles != 3 || doc.Summary.TotalFiles != 3 {
		t.Errorf("generated_files = %v, summary = %+v, want %v beside 3 analyzed files", doc.GeneratedFiles, doc.Summary, generatedFiles)
	}
	if want := "3 generated files left out of every analysis"; !strings.Contains(out, want) {
		t.Errorf("CLI summary lacks %q:\n%s", want, out)
	}
	// The generated module still counts as an importer: home is in use,
	// unusedThing is not, and nothing is reported in the generated file.
	var findings []string
	for _, file := range doc.DeadCode.Files {
		if file.FilePath != filepath.Join(dir, "src", "home.ts") {
			t.Errorf("dead code reported in %s", file.FilePath)
		}
		for _, finding := range file.FileLevelFindings {
			findings = append(findings, finding.Description)
		}
	}
	if len(findings) != 1 || !strings.Contains(findings[0], "'unusedThing'") {
		t.Errorf("dead code findings = %v, want unusedThing alone", findings)
	}
	if doc.DeadCode.Summary.TotalFiles != 2 {
		t.Errorf("dead code covered %d files, want 2", doc.DeadCode.Summary.TotalFiles)
	}

	all := []string{"Generated", "Hand", "generated_rust", "home", "unusedThing"}
	doc, _ = analyze(t, "--include-generated", dir)
	if got := names(doc); !reflect.DeepEqual(got, all) || doc.GeneratedFiles != nil || doc.Summary.GeneratedFiles != 0 {
		t.Errorf("--include-generated: functions = %v, generated_files = %v", got, doc.GeneratedFiles)
	}
	files[".polyscan.toml"] = "[analysis]\ninclude_generated = true\n"
	configured := writeFiles(t, files)
	if doc, _ = analyze(t, configured); !reflect.DeepEqual(names(doc), all) {
		t.Errorf("include_generated = true: functions = %v, want %v", names(doc), all)
	}
	// The flag replaces the file's value.
	if doc, _ = analyze(t, "--include-generated=false", configured); len(doc.GeneratedFiles) != 3 {
		t.Errorf("--include-generated=false: generated_files = %v, want 3", doc.GeneratedFiles)
	}

	out, err := run(t, "analyze", "--format", "text", dir)
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, out)
	}
	if !strings.Contains(out, "3 generated files left out of every analysis:\n  "+generatedFiles[0]+"\n") {
		t.Errorf("text report does not list the generated files:\n%s", out)
	}
	htmlPath := filepath.Join(t.TempDir(), "report.html")
	if out, err := run(t, "analyze", "--no-open", "-o", htmlPath, dir); err != nil {
		t.Fatalf("analyze: %v\n%s", err, out)
	}
	page, err := os.ReadFile(htmlPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), "<h2>Generated files</h2>") || !strings.Contains(string(page), generatedFiles[2]) {
		t.Errorf("HTML report does not list the generated files")
	}

	out, err = run(t, "check", "--allow-dead-code", dir)
	if err != nil || !strings.Contains(out, "3 generated file(s) left out") {
		t.Errorf("check: err = %v\n%s", err, out)
	}

	// A tree of generated files alone says why nothing was analyzed.
	out, err = run(t, "analyze", "--format", "json", filepath.Join(dir, "proto"))
	if err == nil || !strings.Contains(err.Error(), "--include-generated") {
		t.Errorf("err = %v, want a pointer to --include-generated\n%s", err, out)
	}
}

// The progress line is for a terminal only: stderr redirected to a file must
// hold the summary and nothing of the line.
func TestAnalyzeShowsNoProgressOffATerminal(t *testing.T) {
	stderr, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	defer stderr.Close()
	cmd := rootCmd()
	cmd.SetOut(io.Discard)
	cmd.SetErr(stderr)
	cmd.SetArgs([]string{"analyze", "--format", "json", "../../testdata/go/sample.go"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(stderr.Name())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(written, []byte("Health Score:")) {
		t.Errorf("missing stderr summary: %q", written)
	}
	if bytes.ContainsAny(written, "\r") || bytes.Contains(written, []byte("Analyzing files")) {
		t.Errorf("progress line written to a file: %q", written)
	}
}

func TestAnalyzeReadsAstroComponents(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		// The component script returns and awaits at the top level, as Astro allows.
		"site/src/components/Card.astro": "---\r\nimport { CARD, label } from '../lib/styles';\r\nif (!Astro.props.id) return Astro.redirect('/');\r\nconst data = await fetch('/x');\r\n---\r\n<p class={CARD}>{label()}</p>\n",
		"site/src/layouts/Plain.astro":   "<slot />\n",
		// Astro bundles the first script element and leaves the second as written.
		"site/src/components/Nav.astro": "---\n---\n<nav></nav>\n<script>\n  import { initMenu } from \"../lib/menu\";\n  initMenu();\n</script>\n<script is:inline>\n  import { inlineOnly } from \"../lib/menu\";\n</script>\n",
		"site/src/lib/menu.ts":          "export function initMenu() {}\nexport function inlineOnly() {}\n",
		"site/src/lib/styles.ts":        "export const CARD = 'card';\nexport function label() { return 'card'; }\nexport const genuinelyUnused = '';\n",
		"site/src/pages/api/ping.ts":    "export const prerender = false;\nexport const GET = () => new Response('ok');\nexport const endpointExtra = '';\n",
		"site/src/middleware.ts":        "export const onRequest = (ctx, next) => next();\n",
		"site/src/content.config.ts":    "export const collections = {};\n",
		"other/src/middleware.ts":       "export const onRequest = () => 'not Astro';\n",
	})
	out, err := run(t, "analyze", "--select", "deadcode", "--format", "json", dir)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	for _, used := range []string{"CARD", "label", "initMenu", "prerender", "GET", "collections"} {
		if strings.Contains(out, "'"+used+"' is not imported") {
			t.Errorf("%s is reported as unused", used)
		}
	}
	// onRequest is read by Astro in site and by nothing in other.
	for _, unused := range []string{"genuinelyUnused", "inlineOnly", "endpointExtra", "onRequest"} {
		if got := strings.Count(out, "'"+unused+"' is not imported"); got != 1 {
			t.Errorf("%s is reported %d times, want 1", unused, got)
		}
	}
	if strings.Contains(out, ".astro") {
		t.Errorf("the report names an Astro component:\n%s", out)
	}

	excluded, err := run(t, "analyze", "--select", "deadcode", "--format", "json", "--exclude", "site/src/components", dir)
	if err != nil {
		t.Fatalf("%v\n%s", err, excluded)
	}
	if !strings.Contains(excluded, "'CARD' is not imported") {
		t.Error("an excluded component still counts as a use of CARD")
	}

	// A component script that cannot be read as one leaves its imports
	// unknown, so the cross-file checks do not run.
	if err := os.WriteFile(filepath.Join(dir, "site/src/components/Broken.astro"), []byte("---\nimport { x } from './x';\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	broken, err := run(t, "analyze", "--select", "deadcode", "--format", "json", dir)
	if err != nil {
		t.Fatalf("%v\n%s", err, broken)
	}
	if strings.Contains(broken, "is not imported") || !strings.Contains(broken, `"cross_file_checks_skipped": true`) {
		t.Errorf("the cross-file checks ran with an unreadable component:\n%s", broken)
	}
}

// runSplit runs the command with stdout and stderr kept apart.
func runSplit(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	cmd := rootCmd()
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs(args)
	err = cmd.Execute()
	return out.String(), errOut.String(), err
}

func verboseFixture(t *testing.T) string {
	t.Helper()
	return writeFiles(t, map[string]string{
		".polyscan.toml":  "[analysis]\nexclude = [\"skipped\"]\n\n[complexity]\nlow_threshold = 4\n",
		"go.mod":          "module demo\n\ngo 1.22\n",
		"hand.go":         "package demo\n\nfunc Hand(x int) int {\n\tif x > 0 {\n\t\treturn 1\n\t}\n\treturn 0\n}\n",
		"hand_test.go":    "package demo\n\nimport \"testing\"\n\nfunc TestHand(t *testing.T) {}\n",
		"status.pb.go":    "// Code generated by protoc-gen-go. DO NOT EDIT.\n\npackage demo\n\nfunc Generated() int {\n\treturn 1\n}\n",
		"skipped/old.go":  "package skipped\n\nfunc Old() int {\n\treturn 1\n}\n",
		"vendor/dep.go":   "package dep\n\nfunc Dep() int {\n\treturn 1\n}\n",
		"web/app.ts":      "export function app(): string {\n  return 'app';\n}\n",
		"web/app.test.ts": "import { app } from './app';\napp();\n",
		"web/legacy.ts":   "export function legacy(): number {\n  return 1;\n}\n",
		"web/ignored.ts":  "export function ignored(): number {\n  return 1;\n}\n",
		".gitignore":      "ignored.ts\n",
	})
}

func TestVerboseReportsConfigurationFilesAndTimes(t *testing.T) {
	dir := verboseFixture(t)
	in := func(parts ...string) string { return filepath.Join(append([]string{dir}, parts...)...) }

	stdout, stderr, err := runSplit(t, "analyze", "--verbose", "--format", "json", "--medium-threshold", "12", "--exclude", "legacy.ts", dir)
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, stderr)
	}
	// The log stays off stdout, so the report is still one JSON document.
	decodeAnalyzeJSON(t, stdout)

	for _, want := range []string{
		"Configuration: " + in(".polyscan.toml") + "\n",
		// --exclude adds to the patterns of the file.
		"  analysis.exclude: skipped, legacy.ts\n",
		"  analysis.include_tests: false\n",
		"  analysis.include_generated: false\n",
		"  complexity.low_threshold: 4\n",
		// The flag is laid over the file before the settings are logged.
		"  complexity.medium_threshold: 12\n",
		"collected " + in("hand.go") + "\n",
		"left out " + in("hand_test.go") + ": test file\n",
		"left out " + in("status.pb.go") + ": generated file\n",
		"left out " + in("skipped") + ": matches an exclude pattern\n",
		"left out " + in("vendor") + ": directory skipped by default\n",
		"collected " + in("web", "app.ts") + "\n",
		"left out " + in("web", "app.test.ts") + ": test file\n",
		"left out " + in("web", "legacy.ts") + ": matches an exclude pattern\n",
		"left out " + in("web", "ignored.ts") + ": ignored by .gitignore\n",
		"Finding source files: ",
		"Building the dependency graph: ",
		"Analyzing files: ",
		"Detecting clones: ",
		"JavaScript/TypeScript complexity: ",
		"JavaScript/TypeScript dead code: ",
		"Analyzing JavaScript/TypeScript: ",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("verbose log lacks %q:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, "check.") || strings.Contains(stderr, "\r") {
		t.Errorf("verbose log of analyze holds check settings or a status line:\n%s", stderr)
	}

	// Without the flag none of it is written.
	_, stderr, err = runSplit(t, "analyze", "--format", "json", dir)
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, stderr)
	}
	for _, unwanted := range []string{"Configuration:", "collected ", ": test file", "Analyzing files"} {
		if strings.Contains(stderr, unwanted) {
			t.Errorf("without --verbose stderr holds %q:\n%s", unwanted, stderr)
		}
	}
}

// A directory can be left out for JavaScript/TypeScript alone, by the walk
// for the other languages, or by both. Each one is in the log once.
func TestVerboseReportsDirectoriesLeftOutForJavaScript(t *testing.T) {
	const js = "export function f(): number {\n  return 1;\n}\n"
	dir := writeFiles(t, map[string]string{
		"hand.go":                   "package demo\n\nfunc Hand() int {\n\treturn 1\n}\n",
		"web/app.ts":                js,
		"web/lib.min.js":            "function f(){return 1}\n",
		"assets/app.ts":             js,
		"node_modules/dep/index.js": "module.exports = 1;\n",
		"legacy/old.ts":             js,
		"local/draft.ts":            js,
		".gitignore":                "local\n",
	})
	in := func(parts ...string) string { return filepath.Join(append([]string{dir}, parts...)...) }
	const builtIn = ": matches a built-in exclude pattern for JavaScript/TypeScript\n"

	for _, tc := range []struct {
		name        string
		args        []string
		nodeModules string
	}{
		{"every analysis", nil, ": directory skipped by default\n"},
		// deadcode exists only for JavaScript/TypeScript, so the walk for the
		// other languages does not run.
		{"deadcode alone", []string{"--select", "deadcode"}, builtIn},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"analyze", "--verbose", "--format", "json", "--exclude", "legacy", dir}, tc.args...)
			_, stderr, err := runSplit(t, args...)
			if err != nil {
				t.Fatalf("analyze: %v\n%s", err, stderr)
			}
			for _, want := range []string{
				"collected " + in("web", "app.ts") + "\n",
				"left out " + in("web", "lib.min.js") + builtIn,
				"left out " + in("assets") + builtIn,
				"left out " + in("node_modules") + tc.nodeModules,
				"left out " + in("legacy") + ": matches an exclude pattern\n",
				"left out " + in("local") + ": ignored by .gitignore\n",
			} {
				if !strings.Contains(stderr, want) {
					t.Errorf("verbose log lacks %q:\n%s", want, stderr)
				}
			}
			for _, name := range []string{"assets", "node_modules", "legacy", "local"} {
				if n := strings.Count(stderr, "left out "+in(name)); n != 1 {
					t.Errorf("%s is left out %d times in the log, want once:\n%s", name, n, stderr)
				}
			}
		})
	}
}

func TestVerboseWithoutConfigurationFile(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"hand.go": "package demo\n\nfunc Hand() int {\n\treturn 1\n}\n",
	})
	_, stderr, err := runSplit(t, "--verbose", "analyze", "--format", "text", "--select", "complexity", "--exclude", "a,b", dir)
	if err != nil {
		t.Fatalf("analyze: %v\n%s", err, stderr)
	}
	for _, want := range []string{
		"Configuration: defaults (no .polyscan.toml found)\n",
		"  analysis.exclude: a, b\n",
		"  complexity.low_threshold: 9\n",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("verbose log lacks %q:\n%s", want, stderr)
		}
	}
	// Only the selected analysis is timed.
	if strings.Contains(stderr, "Detecting clones") || strings.Contains(stderr, "dependency graph") {
		t.Errorf("verbose log times an analysis that did not run:\n%s", stderr)
	}
}

func TestCheckVerbose(t *testing.T) {
	dir := verboseFixture(t)
	// Quiet mode leaves out what informs without being asked for; the log
	// of --verbose was asked for.
	out, err := run(t, "check", "--quiet", "--verbose", "--max-cycles", "2", dir)
	if err != nil {
		t.Fatalf("check: %v\n%s", err, out)
	}
	for _, want := range []string{
		"Configuration: " + filepath.Join(dir, ".polyscan.toml") + "\n",
		"  check.max_complexity: 10\n",
		"  check.max_cycles: 2\n",
		"  check.allow_parse_errors: false\n",
		"collected " + filepath.Join(dir, "hand.go") + "\n",
		"Analyzing files: ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("verbose log lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Running quality check") {
		t.Errorf("quiet check printed its banner:\n%s", out)
	}
}

func TestVersionKeepsItsOwnVerboseFlag(t *testing.T) {
	short, err := run(t, "version")
	if err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{"--verbose", "-v"} {
		out, err := run(t, "version", flag)
		if err != nil {
			t.Fatalf("version %s: %v", flag, err)
		}
		if out == short || !strings.Contains(out, "commit:") {
			t.Errorf("version %s printed %q, want the build information", flag, out)
		}
	}
	// On the root command -v is still --version.
	for _, flag := range []string{"--version", "-v"} {
		out, err := run(t, flag)
		if err != nil {
			t.Fatalf("%s: %v", flag, err)
		}
		if out != short {
			t.Errorf("%s printed %q, want %q", flag, out, short)
		}
	}
}
