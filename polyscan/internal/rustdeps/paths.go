package rustdeps

import (
	"context"
	"strings"

	"github.com/ludo-technologies/polyscan/polyscan/internal/lang/rust"
	sitter "github.com/smacker/go-tree-sitter"
)

// Path is one path a Rust source names outside its test code.
type Path struct {
	// Segments are the segments as written, such as crate, config and
	// Config for crate::config::Config. A path with a leading :: starts
	// with an empty segment.
	Segments []string
	// Scope names the inline modules that enclose the path, outermost
	// first.
	Scope []string
}

// File is what the dependency graph reads from one Rust source.
type File struct {
	// Paths are the paths of the use declarations and the qualified paths
	// of the code, in source order.
	Paths []Path
	// TestModules are the modules declared without a body under
	// #[cfg(test)], such as mod fixtures;, each with the inline modules
	// that enclose it. Their code lies in files of their own.
	TestModules [][]string
	// PublicTypes counts the structs, enums, unions and traits declared
	// with a visibility, and PublicTraits the traits among them.
	PublicTypes  int
	PublicTraits int
}

// ParseFile reads the paths and the public types of a Rust source. Test
// code is left out: a #[test] function and a function, impl, trait, module
// or use declaration under #[cfg(test)]. The arguments of a macro are a flat
// token tree, where a path is a run of names joined by ::.
func ParseFile(source []byte) (*File, error) {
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
	w := &walker{source: source, inTest: inTest, file: &File{}}
	w.walk(tree.RootNode(), nil)
	return w.file, nil
}

type walker struct {
	source []byte
	inTest func(*sitter.Node) bool
	file   *File
}

// add records a path. A raw identifier names what it names without r#, so
// crate::r#type leads to the module of type.rs.
func (w *walker) add(segments, scope []string) {
	for i, segment := range segments {
		segments[i] = strings.TrimPrefix(segment, "r#")
	}
	w.file.Paths = append(w.file.Paths, Path{Segments: segments, Scope: scope})
}

func (w *walker) walk(node *sitter.Node, scope []string) {
	switch node.Type() {
	case "visibility_modifier", "attribute_item", "inner_attribute_item":
		// pub(in crate::a) restricts an item to a module and an attribute
		// configures one. Neither uses what its path names.
		return
	case "function_item", "impl_item":
		if w.inTest(node) {
			return
		}
	case "use_declaration":
		if !w.inTest(node) {
			bind(node.ChildByFieldName("argument"), "", w.source, func(_, path string) {
				w.add(strings.Split(path, "::"), scope)
			})
		}
		return
	case "mod_item":
		inner := append(scope[:len(scope):len(scope)], strings.TrimPrefix(text(node.ChildByFieldName("name"), w.source), "r#"))
		body := node.ChildByFieldName("body")
		switch {
		case !w.inTest(node) && body != nil:
			w.walk(body, inner)
		case w.inTest(node) && body == nil:
			w.file.TestModules = append(w.file.TestModules, inner)
		}
		return
	case "trait_item":
		if w.inTest(node) {
			return
		}
		w.countType(node, true)
	case "struct_item", "enum_item", "union_item":
		w.countType(node, false)
	case "scoped_identifier", "scoped_type_identifier":
		if segments, ok := w.segments(node); ok {
			w.add(segments, scope)
			return
		}
	case "token_tree":
		w.tokens(node, scope)
		return
	}
	for i := 0; i < int(node.NamedChildCount()); i++ {
		w.walk(node.NamedChild(i), scope)
	}
}

func (w *walker) countType(node *sitter.Node, trait bool) {
	for i := 0; i < int(node.NamedChildCount()); i++ {
		if node.NamedChild(i).Type() == "visibility_modifier" {
			w.file.PublicTypes++
			if trait {
				w.file.PublicTraits++
			}
			return
		}
	}
}

// segments returns the segments of a path made of plain names only. A path
// through generic arguments or a qualified type, such as Foo::<T>::new or
// <T as Tr>::Item, is not one, and the paths inside it are read on their
// own.
func (w *walker) segments(node *sitter.Node) ([]string, bool) {
	switch node.Type() {
	case "identifier", "type_identifier", "crate", "self", "super":
		return []string{text(node, w.source)}, true
	case "scoped_identifier", "scoped_type_identifier":
		segments := []string{""}
		if path := node.ChildByFieldName("path"); path != nil {
			var ok bool
			if segments, ok = w.segments(path); !ok {
				return nil, false
			}
		}
		return append(segments, text(node.ChildByFieldName("name"), w.source)), true
	}
	return nil, false
}

// tokens reads the paths of a macro's token tree: each run of names joined
// by :: that has more than one segment. $crate stands for crate there.
func (w *walker) tokens(tree *sitter.Node, scope []string) {
	var run []string
	joined := false
	flush := func() {
		if len(run) > 1 {
			w.add(run, scope)
		}
		run, joined = nil, false
	}
	for i := 0; i < int(tree.ChildCount()); i++ {
		child := tree.Child(i)
		name := ""
		switch child.Type() {
		case "identifier", "crate", "self", "super":
			name = text(child, w.source)
		case "metavariable":
			if text(child, w.source) == "$crate" {
				name = "crate"
			}
		case "::":
			if run != nil && !joined {
				joined = true
				continue
			}
		case "token_tree":
			flush()
			w.tokens(child, scope)
			continue
		}
		if name == "" || (run != nil && !joined) {
			flush()
		}
		if name != "" {
			run, joined = append(run, name), false
		}
	}
	flush()
}
