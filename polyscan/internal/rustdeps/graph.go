package rustdeps

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ludo-technologies/polyscan/polyscan/internal/js/domain"
)

// NodePrefix starts the ID of every Rust node, as in rust:proxy::config. A
// Go import path cannot contain a colon, so a crate named like a Go module
// stays a node of its own.
const NodePrefix = "rust:"

// sourceDir is the directory of a package that holds its library and its
// binaries.
const sourceDir = "src"

// module is one node: the root of a crate or one of its top-level modules.
type module struct {
	id   string
	name string
	// path is the file of the module, or its directory when the module's
	// files lie in one.
	path  string
	files []*sourceFile
	// imports counts, per node, the files of the module that name it.
	imports map[string]int
}

// sourceFile is a file whose paths are resolved once every crate and module
// of the tree is known.
type sourceFile struct {
	*File
	path string
	// module is the module path of the file inside its crate, empty for
	// the crate root.
	module []string
	// binary marks a file of a binary under src/bin. Such a file is the
	// root of a crate of its own, so crate, self and super lead to its own
	// modules there, not to the modules of the library.
	binary bool
}

// treeCrate is a crate of the tree with its nodes. The root node has the
// empty name.
type treeCrate struct {
	*Crate
	modules map[string]*module
	// files are the files of the crate with their paths, in path order.
	files []*sourceFile
	// testModules holds the module paths declared under #[cfg(test)],
	// joined by ::.
	testModules map[string]bool
}

// isTest reports whether a module path lies in a module that is declared
// under #[cfg(test)].
func (c *treeCrate) isTest(module []string) bool {
	for i := 1; i <= len(module); i++ {
		if c.testModules[strings.Join(module[:i], "::")] {
			return true
		}
	}
	return false
}

func (c *treeCrate) node(name string, path string) *module {
	m, ok := c.modules[name]
	if !ok {
		m = &module{id: NodePrefix + c.Name, name: c.Name, path: path, imports: map[string]int{}}
		if name != "" {
			m.id += "::" + name
			m.name += "::" + name
		}
		c.modules[name] = m
	}
	return m
}

// Build builds the module graph of files, which must be Rust sources. The
// nodes are the root of each crate and its top-level modules: a file under
// the src directory of the nearest Cargo.toml belongs to the module its path
// starts with, so src/config.rs, src/config/mod.rs and src/config/filter.rs
// are the module config. src/lib.rs, src/main.rs and a file under src that
// the Cargo.toml names as the path of the library or of a binary are the
// crate root. The other binaries under src/bin make one module, bin. A file outside src, such
// as an example, a benchmark or a build script, is left out, and so are the
// files of a module that is declared under #[cfg(test)]. A file with no
// package above it is left out with one warning per directory, and so are
// the crates that share one name.
//
// An edge is drawn for each use declaration and each qualified path that
// names another node: through crate, self or super, through the name of the
// file's own crate or of a dependency its Cargo.toml declares, or, in the
// crate root, through the name of a module. A path that leads to no
// top-level module of its crate leads to the crate root. A module reaches
// its own crate root as a child reaches its parent, so that edge is not
// drawn, and a path inside one top-level module adds none either. Each pair
// of nodes is joined by one edge whose weight is the number of files that
// name the target.
func Build(files []string) (*domain.DependencyGraph, []string) {
	var warnings []string
	warned := map[string]bool{}
	warn := func(format string, args ...any) {
		if message := fmt.Sprintf(format, args...); !warned[message] {
			warned[message] = true
			warnings = append(warnings, message)
		}
	}

	resolver := NewResolver()
	crates := map[string]*treeCrate{}
	for _, path := range slices.Sorted(slices.Values(files)) {
		absolute, err := filepath.Abs(path)
		if err != nil {
			warn("%s: %v", path, err)
			continue
		}
		manifest, err := resolver.Crate(filepath.Dir(absolute))
		if err != nil {
			warn("%v", err)
			continue
		}
		if manifest == nil {
			warn("%s: no Cargo.toml with a [package] above it; its modules are absent from the dependency graph", filepath.Dir(path))
			continue
		}
		relative, err := filepath.Rel(manifest.Dir, absolute)
		if err != nil {
			warn("%s: %v", path, err)
			continue
		}
		relative = filepath.ToSlash(relative)
		parts := strings.Split(relative, "/")
		if len(parts) < 2 || parts[0] != sourceDir {
			continue
		}
		parts = parts[1:]
		content, err := os.ReadFile(absolute)
		if err != nil {
			warn("%s: %v", path, err)
			continue
		}
		parsed, err := ParseFile(content)
		if err != nil {
			warn("%s: %v; excluded from the dependency graph", path, err)
			continue
		}

		crate, ok := crates[manifest.Dir]
		if !ok {
			crate = &treeCrate{Crate: manifest, modules: map[string]*module{}, testModules: map[string]bool{}}
			crates[manifest.Dir] = crate
			// The root is a node even when no file of it was given, since
			// the paths of other crates lead to it.
			crate.node("", ancestor(path, len(parts)))
		}
		file := &sourceFile{File: parsed, path: ancestor(path, len(parts)-1), module: modulePath(parts), binary: len(parts) > 1 && parts[0] == "bin"}
		if slices.Contains(manifest.Roots, relative) {
			file.module, file.binary = nil, false
		}
		crate.files = append(crate.files, file)
		for _, declared := range parsed.TestModules {
			crate.testModules[strings.Join(append(slices.Clone(file.module), declared...), "::")] = true
		}
	}
	// A module declared under #[cfg(test)] is test code wherever its files
	// lie, which is known only once the file that declares it was read.
	for _, crate := range crates {
		for _, file := range crate.files {
			if crate.isTest(file.module) {
				continue
			}
			name := ""
			if len(file.module) > 0 {
				name = file.module[0]
			}
			// The paths are sorted, so config.rs comes before the files
			// of the directory config and names the module that has both.
			m := crate.node(name, file.path)
			m.files = append(m.files, file)
		}
	}

	byName := map[string][]*treeCrate{}
	for _, dir := range slices.Sorted(maps.Keys(crates)) {
		byName[crates[dir].Name] = append(byName[crates[dir].Name], crates[dir])
	}
	byPackage := map[string]*treeCrate{}
	var kept []*treeCrate
	var nodes []*module
	for _, name := range slices.Sorted(maps.Keys(byName)) {
		if same := byName[name]; len(same) > 1 {
			warn("%d crates are named %s; they are left out of the dependency graph", len(same), name)
			continue
		}
		crate := byName[name][0]
		byPackage[crate.Package] = crate
		kept = append(kept, crate)
		for _, module := range slices.Sorted(maps.Keys(crate.modules)) {
			nodes = append(nodes, crate.modules[module])
		}
	}

	graph := domain.NewDependencyGraph()
	for _, node := range nodes {
		public, traits := 0, 0
		for _, file := range node.files {
			public += file.PublicTypes
			traits += file.PublicTraits
		}
		abstractness := 0.0
		if public > 0 {
			abstractness = float64(traits) / float64(public)
		}
		graph.AddNode(&domain.ModuleNode{
			ID:           node.id,
			Name:         node.name,
			FilePath:     node.path,
			ModuleType:   domain.ModuleTypePackage,
			Abstractness: abstractness,
			Exports:      []string{},
		})
	}
	for _, crate := range kept {
		for _, node := range crate.modules {
			for _, file := range node.files {
				seen := map[string]bool{}
				for _, path := range file.Paths {
					target := resolve(path, file, crate, byPackage)
					if target != nil && target != node && !seen[target.id] {
						seen[target.id] = true
						node.imports[target.id]++
					}
				}
			}
		}
	}
	for _, node := range nodes {
		for _, to := range slices.Sorted(maps.Keys(node.imports)) {
			graph.AddEdge(&domain.DependencyEdge{
				From:     node.id,
				To:       to,
				EdgeType: domain.EdgeTypeImport,
				Weight:   node.imports[to],
			})
		}
	}
	graph.UpdateNodeFlags()
	return graph, warnings
}

// ancestor returns path with its last levels path elements removed.
func ancestor(path string, levels int) string {
	for ; levels > 0; levels-- {
		path = filepath.Dir(path)
	}
	return path
}

// modulePath returns the module path of the file at parts below src:
// config/filter.rs is config::filter, config/mod.rs is config, and lib.rs
// and main.rs are the crate root.
func modulePath(parts []string) []string {
	path := slices.Clone(parts)
	last := len(path) - 1
	path[last] = strings.TrimSuffix(path[last], ".rs")
	if path[last] == "mod" || (last == 0 && (path[0] == "lib" || path[0] == "main")) {
		path = path[:last]
	}
	return path
}

// resolve returns the node a path of file leads to, or nil when the path
// leads out of the tree or to the root of the file's own crate.
func resolve(path Path, file *sourceFile, own *treeCrate, byPackage map[string]*treeCrate) *module {
	current := append(slices.Clone(file.module), path.Scope...)
	segments := path.Segments
	crate := own
	// A path through the name of a crate is absolute. Any other path
	// starts at the crate or the module of the file.
	byName := true
	var absolute []string
	switch segments[0] {
	case "":
		if len(segments) < 2 {
			return nil
		}
		if crate = named(segments[1], own, byPackage); crate == nil {
			return nil
		}
		absolute = segments[2:]
	case "crate":
		byName = false
		absolute = segments[1:]
	case "self", "super":
		byName = false
		absolute = current
		for ; len(segments) > 0 && (segments[0] == "self" || segments[0] == "super"); segments = segments[1:] {
			if segments[0] == "super" {
				if len(absolute) == 0 {
					return nil
				}
				absolute = absolute[:len(absolute)-1]
			}
		}
		absolute = append(absolute, segments...)
	default:
		if crate = named(segments[0], own, byPackage); crate != nil {
			absolute = segments[1:]
		} else {
			byName = false
			crate, absolute = own, append(current, segments...)
		}
	}
	// The crate of a binary under src/bin is the binary itself, so only a
	// path through the name of the library leaves it.
	if file.binary && !byName {
		return nil
	}
	if len(absolute) > 0 && crate.modules[absolute[0]] != nil {
		return crate.modules[absolute[0]]
	}
	if crate == own {
		return nil
	}
	return crate.modules[""]
}

// named returns the crate of the tree that a file of own reaches by name:
// own itself by its library name, or a dependency its Cargo.toml declares.
// The code names a dependency by its key when the key renames the package,
// and otherwise by the library name of the dependency.
func named(name string, own *treeCrate, byPackage map[string]*treeCrate) *treeCrate {
	if name == own.Name {
		return own
	}
	for key, pkg := range own.Dependencies {
		crate := byPackage[pkg]
		if crate == nil {
			continue
		}
		used := crate.Name
		if key != strings.ReplaceAll(pkg, "-", "_") {
			used = key
		}
		if used == name {
			return crate
		}
	}
	return nil
}
