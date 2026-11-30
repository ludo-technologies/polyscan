package rustdeps

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ludo-technologies/polyscan/polyscan/internal/js/domain"
)

const proxyManifest = "[package]\nname = \"proxy\"\nversion = \"0.1.0\"\n"

// build writes files below a new directory and builds the graph of its Rust
// sources. It returns the edges as "from -> to" without the node prefix.
func build(t *testing.T, files map[string]string) (*domain.DependencyGraph, []string, []string) {
	t.Helper()
	dir := t.TempDir()
	var sources []string
	for name, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(name, ".rs") {
			sources = append(sources, path)
		}
	}
	graph, warnings := Build(sources)
	edges := []string{}
	for _, from := range graph.NodeIDs() {
		for _, to := range graph.Successors(from) {
			edges = append(edges, strings.TrimPrefix(from, NodePrefix)+" -> "+strings.TrimPrefix(to, NodePrefix))
		}
	}
	slices.Sort(edges)
	for i, warning := range warnings {
		warnings[i] = strings.ReplaceAll(warning, dir+string(filepath.Separator), "")
	}
	return graph, edges, warnings
}

func TestBuildFixture(t *testing.T) {
	const fixture = "../../testdata/rustdeps"
	var files []string
	err := filepath.WalkDir(fixture, func(path string, entry os.DirEntry, err error) error {
		if err == nil && strings.HasSuffix(path, ".rs") {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	graph, warnings := Build(files)
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %v", warnings)
	}
	want := []string{"rust:fixture_app", "rust:fixture_core", "rust:fixture_core::model", "rust:fixture_core::store"}
	if got := graph.NodeIDs(); !reflect.DeepEqual(got, want) {
		t.Fatalf("nodes = %v, want %v", got, want)
	}
	edges := map[string][]string{}
	for _, from := range graph.NodeIDs() {
		edges[from] = graph.Successors(from)
	}
	// The app reaches the library through the name its Cargo.toml gives
	// the dependency. disk.rs names crate::Item, which leads to the root
	// of its own crate, and the test module of model.rs names store::disk.
	wantEdges := map[string][]string{
		"rust:fixture_app":         {"rust:fixture_core", "rust:fixture_core::store"},
		"rust:fixture_core":        {"rust:fixture_core::model"},
		"rust:fixture_core::model": {"rust:fixture_core::store"},
		"rust:fixture_core::store": {"rust:fixture_core::model"},
	}
	if !reflect.DeepEqual(edges, wantEdges) {
		t.Errorf("edges = %v, want %v", edges, wantEdges)
	}

	model := graph.GetNode("rust:fixture_core::model")
	if model.Name != "fixture_core::model" || model.FilePath != filepath.Join(fixture, "core", "src", "model.rs") || model.Abstractness != 0.5 {
		t.Errorf("model = %+v, want the file model.rs and one trait among two public types", model)
	}
	if root := graph.GetNode("rust:fixture_core"); root.FilePath != filepath.Join(fixture, "core", "src") {
		t.Errorf("root file path = %s, want the src directory", root.FilePath)
	}
	store := graph.GetOutgoingEdges("rust:fixture_core::store")
	if len(store) != 1 || store[0].Weight != 1 || store[0].EdgeType != domain.EdgeTypeImport {
		t.Errorf("store edges = %+v, want one import edge of weight 1", store)
	}
}

func TestBuildResolvesPaths(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"crate path from a nested file", map[string]string{
			"src/a/deep/x.rs": "use crate::b::T;",
			"src/b.rs":        "",
		}, []string{"proxy::a -> proxy::b"}},
		{"weight counts files, not paths", map[string]string{
			"src/a.rs":   "use crate::b::T; use crate::b::U;",
			"src/a/x.rs": "fn f() { crate::b::run(); }",
			"src/b.rs":   "",
		}, []string{"proxy::a -> proxy::b"}},
		{"super reaches a sibling module", map[string]string{
			"src/a.rs":   "use super::b::T;",
			"src/a/x.rs": "use super::super::b::T;",
			"src/b.rs":   "",
		}, []string{"proxy::a -> proxy::b"}},
		{"paths inside one module", map[string]string{
			"src/a.rs":     "use self::x::T; use x::U; mod inner { use super::V; }",
			"src/a/x.rs":   "use super::W; use crate::a::y::Z;",
			"src/a/y.rs":   "",
			"src/a/mod.rs": "",
		}, []string{}},
		{"a child and its crate root", map[string]string{
			"src/lib.rs": "pub mod a; pub use a::T; pub struct Shared;",
			"src/a.rs":   "use super::Shared; use crate::Shared as S; pub struct T;",
		}, []string{"proxy -> proxy::a"}},
		{"super inside an inline module", map[string]string{
			"src/a.rs": "mod inner { use super::b::T; }",
			"src/b.rs": "",
		}, []string{}},
		{"inline module of the root", map[string]string{
			"src/lib.rs": "mod inner { use super::b::T; }",
			"src/b.rs":   "",
		}, []string{"proxy -> proxy::b"}},
		{"mod.rs and main.rs", map[string]string{
			"src/main.rs":  "mod a; fn main() { a::run(); proxy::b::run(); }",
			"src/a/mod.rs": "",
			"src/b.rs":     "",
		}, []string{"proxy -> proxy::a", "proxy -> proxy::b"}},
		{"other crates", map[string]string{
			"src/a.rs": "use std::b::T; use b::U; use ::b::V; fn f() { serde::b::run(); }",
			"src/b.rs": "",
		}, []string{}},
		{"macro argument", map[string]string{
			"src/a.rs": "fn f() { let v = vec![crate::b::T::new()]; }",
			"src/b.rs": "",
		}, []string{"proxy::a -> proxy::b"}},
		{"test code", map[string]string{
			"src/a.rs": "#[cfg(test)]\nmod tests { use crate::b::T; }\n#[test]\nfn t() { crate::b::run(); }",
			"src/b.rs": "",
		}, []string{}},
		{"modules declared under cfg(test)", map[string]string{
			"src/lib.rs":        "#[cfg(test)]\nmod fixtures;\nmod a;\nmod b;",
			"src/fixtures.rs":   "use crate::a::T;",
			"src/fixtures/x.rs": "use crate::b::T;",
			"src/a.rs":          "#[cfg(test)]\nmod helpers;\nuse crate::fixtures::F;",
			"src/a/helpers.rs":  "use crate::b::T;",
			"src/b.rs":          "",
		}, []string{}},
		{"raw identifiers", map[string]string{
			"src/lib.rs":  "mod r#type; mod a;",
			"src/type.rs": "",
			"src/a.rs":    "fn f() { crate::r#type::run(); }",
		}, []string{"proxy::a -> proxy::type"}},
		{"binaries under src/bin", map[string]string{
			"src/lib.rs":         "pub mod a;",
			"src/a.rs":           "",
			"src/bin/tool.rs":    "use proxy::a::T; use crate::helper::U;",
			"src/bin/helper.rs":  "use crate::a::T;",
			"src/helper.rs":      "",
			"examples/sample.rs": "use proxy::helper::U;",
			"build.rs":           "use proxy::helper::U;",
		}, []string{"proxy::bin -> proxy::a"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.files["Cargo.toml"] = proxyManifest
			_, edges, warnings := build(t, tc.files)
			if !reflect.DeepEqual(edges, tc.want) {
				t.Errorf("edges = %v, want %v", edges, tc.want)
			}
			if len(warnings) != 0 {
				t.Errorf("unexpected warnings: %v", warnings)
			}
		})
	}
}

func TestBuildJoinsTheCratesOfAWorkspace(t *testing.T) {
	graph, edges, warnings := build(t, map[string]string{
		"Cargo.toml":      "[workspace]\nmembers = [\"app\", \"lib\", \"other\"]\n",
		"app/Cargo.toml":  "[package]\nname = \"app\"\n[dependencies]\nmy-lib = { path = \"../lib\" }\nnamed-lib = { path = \"../named\" }\nrenamed = { package = \"other\", path = \"../other\" }\n",
		"app/src/main.rs": "use my_lib::net::Socket; use my_lib::Config; use ::renamed::run; use other::run as plain; use engine::run as go; use named_lib::run as wrong;",
		// The library of named-lib is called engine.
		"named/Cargo.toml": "[package]\nname = \"named-lib\"\n[lib]\nname = \"engine\"\n",
		"named/src/lib.rs": "pub fn run() {}",
		"lib/Cargo.toml":   "[package]\nname = \"my-lib\"\n",
		"lib/src/lib.rs":   "pub mod net; pub struct Config;",
		"lib/src/net.rs":   "use app::main; pub struct Socket;",
		// A custom library path makes core.rs the crate root.
		"other/Cargo.toml":  "[package]\nname = \"other\"\n[lib]\npath = \"src/core.rs\"\n",
		"other/src/core.rs": "pub fn run() {}",
	})
	if len(warnings) != 0 {
		t.Errorf("unexpected warnings: %v", warnings)
	}
	if got, want := graph.NodeIDs(), []string{"rust:app", "rust:engine", "rust:my_lib", "rust:my_lib::net", "rust:other"}; !reflect.DeepEqual(got, want) {
		t.Errorf("nodes = %v, want %v", got, want)
	}
	// other::run names a crate the app does not declare under that name,
	// and my-lib does not declare app at all.
	want := []string{"app -> engine", "app -> my_lib", "app -> my_lib::net", "app -> other"}
	if !reflect.DeepEqual(edges, want) {
		t.Errorf("edges = %v, want %v", edges, want)
	}
}

func TestBuildWarnings(t *testing.T) {
	graph, _, warnings := build(t, map[string]string{
		"loose/a.rs":       "use crate::b::T;",
		"ws/Cargo.toml":    "[workspace]\n",
		"ws/src/a.rs":      "",
		"one/Cargo.toml":   proxyManifest,
		"one/src/lib.rs":   "",
		"two/Cargo.toml":   proxyManifest,
		"two/src/lib.rs":   "",
		"two/src/extra.rs": "",
		"bad/Cargo.toml":   "[package",
		"bad/src/lib.rs":   "",
		"bad/src/a.rs":     "",
	})
	if graph.NodeCount() != 0 {
		t.Errorf("nodes = %v, want none", graph.NodeIDs())
	}
	want := []string{
		"bad/Cargo.toml: ",
		"loose: no Cargo.toml with a [package] above it; its modules are absent from the dependency graph",
		"ws/src: no Cargo.toml with a [package] above it; its modules are absent from the dependency graph",
		"2 crates are named proxy; they are left out of the dependency graph",
	}
	if len(warnings) != len(want) {
		t.Fatalf("warnings = %q, want %d", warnings, len(want))
	}
	for i, prefix := range want {
		if !strings.HasPrefix(filepath.ToSlash(warnings[i]), prefix) {
			t.Errorf("warning %d = %q, want it to start with %q", i, warnings[i], prefix)
		}
	}
}
