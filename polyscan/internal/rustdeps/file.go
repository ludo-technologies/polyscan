// Package rustdeps reads the crates, the modules and the paths of a Rust
// tree. The coupling analysis uses the names a file's use declarations
// import and the crate a file belongs to, which tell the types of the tree
// from those of other crates. Build draws the module dependency graph.
package rustdeps

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/ludo-technologies/polyscan/polyscan/internal/engine"
	"github.com/ludo-technologies/polyscan/polyscan/internal/lang/rust"
	sitter "github.com/smacker/go-tree-sitter"
)

const query = `(use_declaration argument: (_) @argument)`

var (
	compileOnce sync.Once
	compiled    *sitter.Query
	compileErr  error
)

func compile() (*sitter.Query, error) {
	compileOnce.Do(func() {
		compiled, compileErr = sitter.NewQuery([]byte(query), rust.Language.Grammar)
		if compileErr != nil {
			compileErr = fmt.Errorf("Rust use query: %w", compileErr)
		}
	})
	return compiled, compileErr
}

// Uses are the use declarations of one Rust source.
type Uses struct {
	// Names maps each name the declarations bring into scope to the paths
	// it is imported from, written without whitespace.
	Names map[string][]string
	// Globs are the modules the glob imports outside test code draw on,
	// such as crate::net for use crate::net::*.
	Globs []string
}

// glob is the name bind gives a glob import.
const glob = "*"

// ParseUses reads the use declarations of a Rust source: use
// a::b::{C, D as E} binds C to a::b::C and E to a::b::D, and use a::{self}
// binds a. A glob import binds no name, and neither does an import renamed
// to _. The declarations of every scope of the file count, so a name
// imported in two scopes keeps both paths. A glob import in test code, such
// as the use super::* of a #[cfg(test)] module, is left out, because it
// brings no name into the code that is measured.
func ParseUses(source []byte) (*Uses, error) {
	q, err := compile()
	if err != nil {
		return nil, err
	}
	parser := sitter.NewParser()
	defer parser.Close()
	parser.SetLanguage(rust.Language.Grammar)
	tree, err := parser.ParseCtx(context.Background(), nil, source)
	if err != nil {
		return nil, err
	}
	defer tree.Close()

	inTest, err := rust.Language.TestCodeOf(tree.RootNode(), source)
	if err != nil {
		return nil, err
	}
	uses := &Uses{Names: map[string][]string{}}
	engine.ForEachMatch(q, tree.RootNode(), source, func(match *sitter.QueryMatch) {
		for _, capture := range match.Captures {
			bind(capture.Node, "", source, func(name, path string) {
				switch {
				case name == glob:
					if !inTest(capture.Node) {
						uses.Globs = append(uses.Globs, path)
					}
				case name != "":
					uses.Names[name] = append(uses.Names[name], path)
				}
			})
		}
	})
	return uses, nil
}

// bind calls add with each name one use tree imports below prefix and the
// path the name comes from. An import renamed to _ binds no name, so its
// name is empty. The name of a glob import is *, and its path is the module
// it draws on.
func bind(node *sitter.Node, prefix string, source []byte, add func(name, path string)) {
	switch node.Type() {
	case "identifier", "scoped_identifier":
		path := join(prefix, text(node, source))
		add(lastSegment(path), path)
	case "self":
		if prefix != "" {
			add(lastSegment(prefix), prefix)
		}
	case "use_as_clause":
		alias := text(node.ChildByFieldName("alias"), source)
		if alias == "_" {
			alias = ""
		}
		add(alias, join(prefix, text(node.ChildByFieldName("path"), source)))
	case "use_wildcard":
		if module := strings.TrimSuffix(strings.TrimSuffix(text(node, source), "*"), "::"); module != "" {
			prefix = join(prefix, module)
		}
		if prefix != "" {
			add(glob, prefix)
		}
	case "scoped_use_list":
		if path := node.ChildByFieldName("path"); path != nil {
			prefix = join(prefix, text(path, source))
		}
		bind(node.ChildByFieldName("list"), prefix, source, add)
	case "use_list":
		for i := 0; i < int(node.NamedChildCount()); i++ {
			bind(node.NamedChild(i), prefix, source, add)
		}
	}
}

func text(node *sitter.Node, source []byte) string {
	return strings.Join(strings.Fields(node.Content(source)), "")
}

func join(prefix, path string) string {
	if prefix == "" {
		return path
	}
	return prefix + "::" + path
}

func lastSegment(path string) string {
	if i := strings.LastIndex(path, "::"); i >= 0 {
		return path[i+len("::"):]
	}
	return path
}
