// Package engine runs declarative, per-language tree-sitter queries and turns
// their captures into per-function metrics. A language contributes no Go
// code beyond its Language value: which grammar to load, which query finds
// its functions, which query marks its decision points, and which node
// types matter for clone detection.
package engine

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/ludo-technologies/polyscan/core/apted"
	sitter "github.com/smacker/go-tree-sitter"
)

// Language describes how one language is analyzed.
type Language struct {
	// Name is the user-facing language name, such as "Go".
	Name string
	// Extensions lists the file extensions, with the leading dot, that
	// belong to this language.
	Extensions []string
	// Grammar is the tree-sitter grammar the queries are written against.
	Grammar *sitter.Language
	// Definitions is a tree-sitter query that matches every function once.
	// Its @definition.<kind> capture spans the whole function and @name its
	// name. An optional @receiver capture holds a receiver type declared on
	// the function itself, as Go methods do, and is prefixed to the name
	// with the ScopeSeparator. An optional @self capture holds the receiver
	// parameter of a method that has one. In a language with a Fields query,
	// whose methods have no receiver parameter, an optional @static capture
	// marks a function of a type that does not work on an instance of it: a
	// static method, or a constructor, which builds the instance and sets
	// the fields that the other methods share.
	Definitions string
	// Scopes is an optional tree-sitter query for the named scopes that
	// enclose functions, such as classes, impl blocks and namespaces:
	// @scope spans the scope and @receiver or @module holds its name. A
	// function is named after the scopes that contain it, outermost first,
	// so a member defined inside its class and one defined outside it with a
	// qualified name read the same. A @receiver scope is a type whose
	// functions are its methods; a @module scope only qualifies names.
	Scopes string
	// ScopeSeparator joins scope and receiver names to function names;
	// empty means ".".
	ScopeSeparator string
	// Decisions is a tree-sitter query in which every capture is one
	// decision point. The point is attributed to the innermost function
	// that contains it and counted under the capture's name, so the capture
	// names double as the breakdown reported next to the complexity. Two
	// names are reserved, so that a construct holding no decision point of
	// its own can be collapsed for Function.EffectiveComplexity: @case is
	// the arm of a switch-like construct, and must span the whole arm, body
	// included, with the arms of one construct as siblings; @logical_operator
	// is a short-circuit operator, and is collapsed per returned expression
	// the Returns query captures.
	Decisions string
	// Returns is an optional tree-sitter query whose @return captures an
	// expression a function hands back, be it a return statement or the
	// tail expression a language returns implicitly. The short-circuit
	// operators inside one such expression count as a single decision point
	// for Function.EffectiveComplexity: the operands of a boolean predicate
	// are not paths through the function, which the expression leaves by
	// its one exit whichever operand decides the value. An expression that
	// holds a decision point of another kind keeps every operator counted,
	// and so does a language without a Returns query. A @closure capture
	// marks the body of a function expression that is not a definition of
	// its own, such as a Go function literal or a C++ lambda: a returned
	// expression does not reach past one into the statements of the body it
	// holds, whose own returns the query captures separately.
	Returns string
	// Members is an optional tree-sitter query for what a method does with
	// its own type: @field captures the name of a field it reads or writes
	// and @call the name of a sibling method it calls. A match may also
	// capture @object, the variable the access goes through, and then only
	// counts when that variable is the method's receiver, as Go's named
	// receivers require; a language whose receiver is a keyword, as Rust's
	// self is, leaves @object out. A @call match may capture @arguments, the
	// token the call needs right after the name, and then only counts when
	// that token is the name's next sibling, punctuation included: a query
	// anchor skips anonymous nodes, so it cannot tell self.a(1) from
	// self.a, (1) in a macro's flat token tree. The Definitions query marks
	// the receiver with @self: a function with a receiver type but no @self,
	// such as a Rust associated function, is a method that cannot touch
	// instance state and is left out of cohesion. A @bare capture is a name
	// used without a receiver, which a language with a Fields query reads
	// as a field when no binding of the name is in scope there. In such a
	// language a @field or @bare capture counts only when it names a field
	// the method's type declares. A language without a Members query has
	// no cohesion analysis.
	Members string
	// Bindings is an optional tree-sitter query for the local declarations
	// that can shadow the receiver a Members match goes through, or the
	// field a @bare name would read: @binding is the declared name,
	// @declaration the node after whose end the name is in scope, as the
	// right-hand side of a short variable declaration still sees the outer
	// name, and @scope the node at whose end it goes out of scope. A match
	// without @scope is in scope to the end of the function that holds it,
	// which covers a name whose scope follows the flow of control, as that
	// of a Java pattern variable does. A Members match whose @object or
	// @bare name is shadowed at that point is not an access to the
	// receiver.
	Bindings string
	// Fields is an optional tree-sitter query for the instance fields of a
	// language whose methods reach their instance without a receiver
	// parameter, as Java's do through an implicit this. @field is the name
	// of a field and @receiver the name of the type that declares it, which
	// is qualified with its enclosing scopes as function names are. A match
	// that captures @static declares a field of the type rather than of its
	// instances and is left out. In such a language every method of a type
	// has a receiver unless its Definitions match captures @static.
	Fields string
	// Accessors is an optional tree-sitter query, paired with Members, for
	// the shape of a method that only gets or sets one field. @body is the
	// node whose children are the statements of a method, and @statement a
	// statement such a method may hold: one that assigns a field, one that
	// returns a field, the receiver or a constant, or a guard. A statement
	// that reads or writes a field captures its name as @field, on the node
	// the Members query captures. A @receiver capture is a mention of the
	// receiver and an @object capture a variable that is one when it names
	// the receiver, as in Members. Captured inside a @statement match, they
	// are the mentions the statement is allowed, and the match only counts
	// when its @object names the receiver. A statement that mentions the
	// receiver or accesses a field anywhere else is not an accessor
	// statement, so a setter's value and a guard's condition cannot depend
	// on the instance. A call without an object is not a mention; the
	// Members query reports it as a call. A method is an accessor when
	// every statement of its body is an accessor statement and the
	// statements name exactly one field between them.
	Accessors string
	// Types is an optional tree-sitter query for the named types a file
	// declares, which the coupling (CBO) analysis measures: @name is the
	// type's name and the capture that spans the match says what it is,
	// @type a concrete declaration, @abstract an interface, trait or
	// abstract class, @impl a block that adds to a type without declaring
	// it, as a Rust impl does,
	// @alias a name that denotes another type, as a Go type alias does. A
	// language without a Types query has no coupling analysis.
	Types string
	// References is an optional tree-sitter query, paired with Types, for
	// the places a type is referred to: @reference is the name node, and an
	// optional @package the qualifier it is reached through, as in Go's
	// pkg.T or Rust's a::b::T. A match may capture @qualifier instead of
	// @package for a qualifier whose names are only segments of the path,
	// as java and util are in Java's java.util.List, so that no reference
	// inside it counts on its own. A match may capture @embedded instead
	// of @reference for an embedded field or interface or an implemented
	// trait, which is inheritance rather than use. A match may capture
	// @label alone for a name that the other patterns match and that
	// refers to no type, as Item does in Rust's Iterator<Item = u8>. A
	// match may capture @token_reference for a name among the flat tokens of a macro argument,
	// where no node spans the path before it: its qualifier is read from
	// the segments and separators that precede it. A reference belongs to
	// the type whose method or declaration contains it.
	References string
	// Nesting is a tree-sitter query whose captures are the constructs that
	// open a nesting level: branches, loops, switches and try blocks. A
	// capture named @continuation marks a construct that continues the
	// level its parent opened rather than deepening it, as an if in the
	// else arm of another if does. A function's nesting depth is the
	// longest chain of these constructs inside it, with the function body
	// at depth 0. Code inside a function that is extracted on its own
	// belongs to that function; code inside a closure that is not counts
	// toward the enclosing function, as its decision points do.
	Nesting string
	// Clone names the node types clone detection prices and compares.
	Clone CloneSpec
	// TestFiles names test files: a glob matches the file name, and a
	// pattern ending in a slash names a directory anywhere on the path.
	// TestCode is an optional tree-sitter query whose captures span test
	// code inside a file, such as attribute-marked test functions or
	// modules. Both are left out of every analysis by default; when they
	// are included, they still stay out of clone detection, where the
	// shared skeleton of test functions swamps the report, and of cohesion,
	// coupling and dependency analysis, which describe the code under test.
	TestFiles []string
	TestCode  string
	// TypeSpansDirectory reports that the methods of one type may be
	// declared across the files of a directory, as Go's may be across the
	// files of a package, so cohesion is computed per directory and type
	// rather than per file and type.
	TypeSpansDirectory bool
	// MethodValues reports that a receiver selector without a call can name
	// a method, as a Go method value does, so a Members @field capture that
	// names a sibling method is a reference to that method. Such a language
	// must also forbid a field and a method of the same name, as Go does.
	// Rust's self.value is always a field, even beside a value() method.
	MethodValues bool

	compileOnce sync.Once
	compileErr  error
	definitions *sitter.Query
	decisions   *sitter.Query
	returns     *sitter.Query
	nesting     *sitter.Query
	scopes      *sitter.Query
	members     *sitter.Query
	bindings    *sitter.Query
	fields      *sitter.Query
	accessors   *sitter.Query
	types       *sitter.Query
	references  *sitter.Query
	testCode    *sitter.Query
	identifiers map[string]struct{}
	literals    map[string]struct{}
}

// CloneSpec names the node types clone detection needs to know about. Node
// types are the tree-sitter names, such as "if_statement". Anything not
// listed is handled with the default cost and no special feature.
type CloneSpec struct {
	// Identifiers are node types whose text is a name. Their tree label
	// carries the name, as in "identifier(count)", so an exact structural
	// match with different names is still told apart from an exact clone.
	Identifiers []string
	// Literals are node types whose text is a literal value, labeled the
	// same way. A literal node becomes a leaf of the tree.
	Literals []string
	// Patterns are node types whose presence in a fragment is a structural
	// feature for similarity hashing and the Jaccard pre-filter.
	Patterns []string
	// Structural, ControlFlow and Expressions are the cost tiers of the tree
	// edit distance: editing a structural or control-flow node is priced
	// above the default, editing an expression node below it.
	Structural  []string
	ControlFlow []string
	Expressions []string
	// Related pairs node types that express the same construct in different
	// syntactic forms, so renaming between them is cheaper than between
	// unrelated types.
	Related [][2]string
}

// Function is one function or method found in a source file.
type Function struct {
	// Name is the function name, prefixed with its receiver for methods.
	Name string
	// Kind is the suffix of the @definition capture that matched, such as
	// "function" or "method".
	Kind string
	// StartLine, StartColumn, EndLine and EndColumn are 1-based source
	// positions.
	StartLine   int
	StartColumn int
	EndLine     int
	EndColumn   int
	// Complexity is the McCabe cyclomatic complexity: one plus the number of
	// decision points, following the same conventions core/cfg applies to a
	// control flow graph. A two-way branch or loop counts one, a switch
	// counts one per case with the default excluded, and each short-circuit
	// operator counts one.
	Complexity int
	// EffectiveComplexity is the complexity with every flat construct
	// collapsed: a switch-like construct whose every arm holds no decision
	// point of its own counts one rather than one per arm, because such a
	// construct is a lookup table rather than branching logic, and the
	// short-circuit operators of a returned expression that holds nothing
	// else count one rather than one each, because such an expression is a
	// boolean predicate rather than a choice between paths. It is the value
	// the risk level is derived from; Complexity itself stays comparable
	// with gocyclo and the other cyclomatic complexity tools.
	EffectiveComplexity int
	// Decisions breaks the decision points down by the name of the capture
	// that produced them.
	Decisions map[string]int
	// NestingDepth is the deepest chain of nested control structures inside
	// the function, per the language's Nesting query. It is 0 for a
	// language without one.
	NestingDepth int
	// Tree is the function's syntax tree in the form the tree edit distance
	// consumes: named nodes only, comments dropped, labeled per CloneSpec.
	Tree *apted.TreeNode
	// Content is the function's source text with each comment replaced by
	// a space, for exact-match (Type-1) clone classification.
	Content string
	// CodeLines counts the lines of Content that are not blank, so that
	// comments and spacing do not change how large a function is.
	CodeLines int
	// IsTest reports that the function lies in a span the language's
	// TestCode query captured.
	IsTest bool
	// Receiver is the qualified name of the type the function is a method
	// of, or empty for a free function.
	Receiver string
	// HasSelf reports that the method has a receiver through which it can
	// reach instance state: a receiver parameter, or, in a language with a
	// Fields query, the implicit receiver of a method that is not static.
	// Fields and Calls are the names of the fields it accesses and the
	// sibling methods it calls, per the language's Members query.
	HasSelf bool
	Fields  map[string]bool
	Calls   map[string]bool
	// Accessor is the field a method only gets or sets, per the language's
	// Accessors query, or empty for any other method.
	Accessor string

	startByte uint32
	endByte   uint32
	hasError  bool
	self      string
	static    bool
	// points are the function's decision points, which
	// EffectiveComplexity needs beyond the per-capture counts.
	points []decisionPoint
}

// decisionPoint is one decision point of a function: the span of the node
// it was captured on, and the construct it is one counting of when it is a
// switch arm or a short-circuit operator.
type decisionPoint struct {
	at span
	// group spans the construct this point is counted as part of: the
	// switch-like construct a @case arm belongs to, which is the node
	// holding its arms, or the returned expression a @logical_operator sits
	// in. It identifies the construct, no two of which span the same bytes,
	// and bounds the code that decides whether the construct is flat. It is
	// the zero span for every other kind of decision point.
	group span
}

// Type is one named type of a source file, with every reference to another
// type that its declaration and its methods in the file make.
type Type struct {
	// Name is the type name, prefixed with its enclosing scopes the way
	// function names are.
	Name string
	// StartLine and EndLine span the declaration, or the first block that
	// adds to the type when the file declares it elsewhere or not at all.
	StartLine int
	EndLine   int
	// Declared reports that the file declares the type. A file may only add
	// methods to a type, as Go files of one package and Rust impl blocks do;
	// such a type is not Declared here.
	Declared bool
	// Abstract reports an interface, trait or abstract class.
	Abstract bool
	// IsTest reports that every part of the type lies in test code.
	IsTest bool
	// References lists the types referred to, in source order without
	// duplicates.
	References []Reference
	// Alias reports that the name is a type alias, not a type of its own.
	// AliasOf is the type it names, as written at the alias.
	Alias   bool
	AliasOf Reference
}

// Reference is one type named by another type's declaration or methods.
type Reference struct {
	// Name is the referenced type's name; Package the qualifier it is
	// reached through, or empty for an unqualified name.
	Name    string
	Package string
	// Embedded marks an embedded field or interface or an implemented trait.
	Embedded bool
}

const (
	definitionPrefix    = "definition."
	nameCapture         = "name"
	receiverCapture     = "receiver"
	selfCapture         = "self"
	staticCapture       = "static"
	scopeCapture        = "scope"
	moduleCapture       = "module"
	fieldCapture        = "field"
	callCapture         = "call"
	bareCapture         = "bare"
	bodyCapture         = "body"
	statementCapture    = "statement"
	objectCapture       = "object"
	argumentsCapture    = "arguments"
	bindingCapture      = "binding"
	declarationCapture  = "declaration"
	continuationCapture = "continuation"
	caseCapture         = "case"
	operatorCapture     = "logical_operator"
	returnCapture       = "return"
	typeCapture         = "type"
	abstractCapture     = "abstract"
	implCapture         = "impl"
	aliasCapture        = "alias"
	referenceCapture    = "reference"
	tokenRefCapture     = "token_reference"
	embeddedCapture     = "embedded"
	packageCapture      = "package"
	qualifierCapture    = "qualifier"
	labelCapture        = "label"
	operatorField       = "operator"
)

// HasCohesion reports whether the language declares what a method does
// with its type, which the cohesion (LCOM4) analysis needs.
func (l *Language) HasCohesion() bool {
	return l.Members != ""
}

// DeclaresFields reports whether the language has a Fields query, so that
// every field a method reaches is a declared one the Members query names.
func (l *Language) DeclaresFields() bool {
	return l.Fields != ""
}

// HasCoupling reports whether the language declares its types and their
// references, which the coupling (CBO) analysis needs.
func (l *Language) HasCoupling() bool {
	return l.Types != ""
}

// Separator is the ScopeSeparator, or "." when none is set.
func (l *Language) Separator() string {
	if l.ScopeSeparator == "" {
		return "."
	}
	return l.ScopeSeparator
}

// IsTestFile reports whether the path matches one of the language's
// TestFiles patterns.
func (l *Language) IsTestFile(path string) bool {
	components := strings.Split(filepath.ToSlash(filepath.Clean(path)), "/")
	base := components[len(components)-1]
	for _, pattern := range l.TestFiles {
		if dir, ok := strings.CutSuffix(pattern, "/"); ok {
			for _, component := range components[:len(components)-1] {
				if component == dir {
					return true
				}
			}
			continue
		}
		if matched, err := filepath.Match(pattern, base); err == nil && matched {
			return true
		}
	}
	return false
}

// Result is the analysis of one file.
type Result struct {
	Functions []Function
	// Types lists the file's named types with their references, per the
	// language's Types and References queries, in order of first appearance.
	// It is nil for a language without a Types query.
	Types []Type
	// SyntaxError is the first syntax error in the file, or nil when the
	// file parsed cleanly. A tree-sitter parse always yields a tree and
	// recovers around what it cannot parse, so the functions that contain
	// no error are still reported; the ones that do are left out, because
	// their metrics would describe only the fragments the grammar managed
	// to salvage. This matters most for C++, where a macro that opens a
	// namespace or declares an attribute is a syntax error to a parser
	// that does not run the preprocessor.
	SyntaxError error
}

// Analyze parses source and returns every function the language defines,
// with its complexity computed.
func (l *Language) Analyze(source []byte) (*Result, error) {
	if err := l.compile(); err != nil {
		return nil, err
	}

	parser := sitter.NewParser()
	defer parser.Close()
	parser.SetLanguage(l.Grammar)

	tree, err := parser.ParseCtx(context.Background(), nil, source)
	if err != nil {
		return nil, err
	}
	defer tree.Close()

	root := tree.RootNode()
	result := &Result{SyntaxError: checkSyntax(root)}

	functions := l.extractFunctions(root, source)
	scopes := l.collectScopes(root, source)
	applyScopes(scopes, functions, l.Separator())
	if l.fields != nil {
		for i := range functions {
			functions[i].HasSelf = functions[i].Receiver != "" && !functions[i].static
		}
	}
	l.countDecisions(root, source, functions)
	l.measureNesting(root, source, functions)
	bindings := l.collectBindings(root, source, functions)
	accesses := l.collectMembers(root, source, functions, scopes, bindings)
	l.collectAccessors(root, source, functions, bindings, accesses)
	tests := l.testSpans(root, source)
	markTests(tests, functions)
	result.Types = l.collectTypes(root, source, functions, scopes, tests)
	for i := range functions {
		functions[i].Complexity = 1
		for _, count := range functions[i].Decisions {
			functions[i].Complexity += count
		}
		functions[i].EffectiveComplexity = functions[i].effectiveComplexity()
	}
	for _, fn := range functions {
		if !fn.hasError {
			result.Functions = append(result.Functions, fn)
		}
	}
	return result, nil
}

// compile builds the queries once. A query that does not compile against
// the grammar is a language definition bug, and it is reported on first use
// rather than being silently skipped.
func (l *Language) compile() error {
	l.compileOnce.Do(func() {
		definitions, err := sitter.NewQuery([]byte(l.Definitions), l.Grammar)
		if err != nil {
			l.compileErr = fmt.Errorf("%s definitions query: %w", l.Name, err)
			return
		}
		decisions, err := sitter.NewQuery([]byte(l.Decisions), l.Grammar)
		if err != nil {
			l.compileErr = fmt.Errorf("%s decisions query: %w", l.Name, err)
			return
		}
		if l.Returns != "" {
			returns, err := sitter.NewQuery([]byte(l.Returns), l.Grammar)
			if err != nil {
				l.compileErr = fmt.Errorf("%s returns query: %w", l.Name, err)
				return
			}
			l.returns = returns
		}
		if l.Nesting != "" {
			nesting, err := sitter.NewQuery([]byte(l.Nesting), l.Grammar)
			if err != nil {
				l.compileErr = fmt.Errorf("%s nesting query: %w", l.Name, err)
				return
			}
			l.nesting = nesting
		}
		if l.Scopes != "" {
			scopes, err := sitter.NewQuery([]byte(l.Scopes), l.Grammar)
			if err != nil {
				l.compileErr = fmt.Errorf("%s scopes query: %w", l.Name, err)
				return
			}
			l.scopes = scopes
		}
		if l.Members != "" {
			members, err := sitter.NewQuery([]byte(l.Members), l.Grammar)
			if err != nil {
				l.compileErr = fmt.Errorf("%s members query: %w", l.Name, err)
				return
			}
			l.members = members
		}
		if l.Bindings != "" {
			bindings, err := sitter.NewQuery([]byte(l.Bindings), l.Grammar)
			if err != nil {
				l.compileErr = fmt.Errorf("%s bindings query: %w", l.Name, err)
				return
			}
			l.bindings = bindings
		}
		if l.Fields != "" {
			fields, err := sitter.NewQuery([]byte(l.Fields), l.Grammar)
			if err != nil {
				l.compileErr = fmt.Errorf("%s fields query: %w", l.Name, err)
				return
			}
			l.fields = fields
		}
		if l.Accessors != "" {
			accessors, err := sitter.NewQuery([]byte(l.Accessors), l.Grammar)
			if err != nil {
				l.compileErr = fmt.Errorf("%s accessors query: %w", l.Name, err)
				return
			}
			l.accessors = accessors
		}
		if l.Types != "" {
			types, err := sitter.NewQuery([]byte(l.Types), l.Grammar)
			if err != nil {
				l.compileErr = fmt.Errorf("%s types query: %w", l.Name, err)
				return
			}
			references, err := sitter.NewQuery([]byte(l.References), l.Grammar)
			if err != nil {
				l.compileErr = fmt.Errorf("%s references query: %w", l.Name, err)
				return
			}
			l.types, l.references = types, references
		}
		if l.TestCode != "" {
			testCode, err := sitter.NewQuery([]byte(l.TestCode), l.Grammar)
			if err != nil {
				l.compileErr = fmt.Errorf("%s test code query: %w", l.Name, err)
				return
			}
			l.testCode = testCode
		}
		l.definitions = definitions
		l.decisions = decisions
		l.identifiers = set(l.Clone.Identifiers)
		l.literals = set(l.Clone.Literals)
	})
	return l.compileErr
}

func set(names []string) map[string]struct{} {
	result := make(map[string]struct{}, len(names))
	for _, name := range names {
		result[name] = struct{}{}
	}
	return result
}

func (l *Language) extractFunctions(root *sitter.Node, source []byte) []Function {
	var functions []Function
	ForEachMatch(l.definitions, root, source, func(match *sitter.QueryMatch) {
		var fn Function
		var node *sitter.Node
		var receiver string
		for _, capture := range match.Captures {
			name := l.definitions.CaptureNameForId(capture.Index)
			switch {
			case strings.HasPrefix(name, definitionPrefix):
				node = capture.Node
				fn.Kind = strings.TrimPrefix(name, definitionPrefix)
			case name == nameCapture:
				fn.Name = capture.Node.Content(source)
			case name == receiverCapture:
				receiver = capture.Node.Content(source)
			case name == selfCapture:
				fn.self = capture.Node.Content(source)
			case name == staticCapture:
				fn.static = true
			}
		}
		if node == nil || fn.Name == "" {
			return
		}
		if receiver != "" {
			fn.Name = receiver + l.Separator() + fn.Name
			fn.Receiver = receiver
		}
		// A blank receiver name cannot be referred to, so the method has no
		// way to reach instance state.
		fn.HasSelf = fn.self != "" && fn.self != "_"
		fn.StartLine = int(node.StartPoint().Row) + 1
		fn.StartColumn = int(node.StartPoint().Column) + 1
		fn.EndLine = int(node.EndPoint().Row) + 1
		fn.EndColumn = int(node.EndPoint().Column) + 1
		fn.startByte = node.StartByte()
		fn.endByte = node.EndByte()
		fn.hasError = node.HasError()
		fn.Decisions = map[string]int{}

		converter := treeConverter{language: l, source: source}
		fn.Tree = converter.convert(node)
		fn.Content = converter.contentWithoutComments(node)
		fn.CodeLines = countCodeLines(fn.Content)
		functions = append(functions, fn)
	})
	sort.Slice(functions, func(i, j int) bool {
		return functions[i].startByte < functions[j].startByte
	})
	return functions
}

// treeConverter builds the tree edit distance tree of one function and
// remembers where its comments were.
type treeConverter struct {
	language *Language
	source   []byte
	nextID   int
	comments [][2]uint32
}

// convert turns a syntax node into a labeled tree of its named descendants.
// Comments, which tree-sitter marks as extra nodes, are left out and their
// byte ranges recorded. A literal becomes a leaf because its label already
// carries the value.
func (c *treeConverter) convert(node *sitter.Node) *apted.TreeNode {
	tree := apted.NewTreeNode(c.nextID, c.label(node))
	c.nextID++
	if _, isLiteral := c.language.literals[node.Type()]; isLiteral {
		return tree
	}
	for i := 0; i < int(node.NamedChildCount()); i++ {
		child := node.NamedChild(i)
		if child.IsExtra() {
			c.comments = append(c.comments, [2]uint32{child.StartByte(), child.EndByte()})
			continue
		}
		tree.AddChild(c.convert(child))
	}
	return tree
}

// label is the node type, carrying the text of identifiers and literals and
// the operator of any node that has one, as in "binary_expression(+)".
func (c *treeConverter) label(node *sitter.Node) string {
	nodeType := node.Type()
	if _, ok := c.language.identifiers[nodeType]; ok {
		return nodeType + "(" + node.Content(c.source) + ")"
	}
	if _, ok := c.language.literals[nodeType]; ok {
		return nodeType + "(" + node.Content(c.source) + ")"
	}
	if operator := node.ChildByFieldName(operatorField); operator != nil {
		return nodeType + "(" + operator.Type() + ")"
	}
	return nodeType
}

// contentWithoutComments returns the node's source text with each comment
// that convert recorded replaced by a space, so that the tokens around a
// comment stay apart. It must run after convert.
func (c *treeConverter) contentWithoutComments(node *sitter.Node) string {
	var b strings.Builder
	cursor := node.StartByte()
	for _, comment := range c.comments {
		b.Write(c.source[cursor:comment[0]])
		b.WriteByte(' ')
		cursor = comment[1]
	}
	b.Write(c.source[cursor:node.EndByte()])
	return b.String()
}

// countCodeLines counts the lines that hold something other than whitespace.
func countCodeLines(content string) int {
	lines := 0
	for _, line := range strings.Split(content, "\n") {
		if strings.TrimSpace(line) != "" {
			lines++
		}
	}
	return lines
}

func (l *Language) countDecisions(root *sitter.Node, source []byte, functions []Function) {
	returns := l.returnSpans(root, source)
	ForEachMatch(l.decisions, root, source, func(match *sitter.QueryMatch) {
		for _, capture := range match.Captures {
			node := capture.Node
			fn := innermost(functions, node.StartByte(), node.EndByte())
			if fn == nil {
				continue
			}
			name := l.decisions.CaptureNameForId(capture.Index)
			fn.Decisions[name]++
			at := span{node.StartByte(), node.EndByte()}
			point := decisionPoint{at: at}
			switch name {
			case caseCapture:
				// The arms of one switch are siblings, so their parent,
				// the switch itself or the block holding them, is the
				// construct.
				if parent := node.Parent(); parent != nil {
					point.group = span{parent.StartByte(), parent.EndByte()}
				}
			case operatorCapture:
				// The operators of one returned expression, including the
				// ones nested in its operands, share that expression. An
				// operator the query places in a closure body instead
				// belongs to a statement of that body, not to the
				// expression the body sits in.
				if enclosing := innermostSpanOf(returns, at); enclosing.returns {
					point.group = enclosing.span
				}
			}
			fn.points = append(fn.points, point)
		}
	})
}

// returnSpan is one span the Returns query captures: a returned expression
// or, when returns is false, the body of a closure a returned expression
// does not reach into.
type returnSpan struct {
	span
	returns bool
}

// returnSpans returns the spans the Returns query captures. A returned
// expression inside another one, as a closure's is, gives a span of its
// own, so the operators of each belong to the expression they are part of.
func (l *Language) returnSpans(root *sitter.Node, source []byte) []returnSpan {
	if l.returns == nil {
		return nil
	}
	var spans []returnSpan
	ForEachMatch(l.returns, root, source, func(match *sitter.QueryMatch) {
		for _, capture := range match.Captures {
			spans = append(spans, returnSpan{
				span:    span{capture.Node.StartByte(), capture.Node.EndByte()},
				returns: l.returns.CaptureNameForId(capture.Index) == returnCapture,
			})
		}
	})
	return spans
}

// innermostSpanOf returns the tightest span that contains at, or the zero
// span when none does. A closure body and the expression it sits in are
// told apart by which of them is the tighter fit, so an operator inside
// the body belongs to the body.
func innermostSpanOf(spans []returnSpan, at span) returnSpan {
	var found returnSpan
	for _, candidate := range spans {
		if !candidate.contains(at.start, at.end) {
			continue
		}
		if found.span == (span{}) || found.contains(candidate.start, candidate.end) {
			found = candidate
		}
	}
	return found
}

// effectiveComplexity is the function's complexity with every flat
// construct collapsed to a single decision point. A construct is flat when
// it holds no decision point beyond the ones it is counted by: the arms of
// a switch are then straight-line code and their count measures the width
// of a lookup table rather than branching, and the short-circuit operators
// of a returned expression are then a boolean predicate whose operands
// decide a value rather than a path. An arm that branches, loops or holds
// a nested switch, and a returned expression that holds a branch of any
// other kind, leave their construct counted point by point.
func (fn *Function) effectiveComplexity() int {
	complexity := 1
	groups := map[span]int{}
	for _, point := range fn.points {
		if point.group == (span{}) {
			complexity++
			continue
		}
		groups[point.group]++
	}
	for group, count := range groups {
		if fn.isFlat(group) {
			complexity++
			continue
		}
		complexity += count
	}
	return complexity
}

// isFlat reports that the construct holds no decision point other than the
// ones it is counted by. Testing the whole construct rather than each of
// those points covers what cyclomatic complexity leaves uncounted, the
// default of a Go or C++ switch and the last arm of a Rust match, whose
// branching says as much about the construct as any other arm's.
func (fn *Function) isFlat(group span) bool {
	for _, point := range fn.points {
		if point.group == group {
			continue
		}
		if group.contains(point.at.start, point.at.end) {
			return false
		}
	}
	return true
}

// measureNesting sets each function's NestingDepth to the deepest chain of
// nesting constructs inside it. Every construct the Nesting query captures
// is attributed to the innermost function that contains it, and its depth
// is the number of level-opening constructs on the path from it up to that
// function, itself included. A construct in a nested function belongs to
// the nested function alone, because that function is the innermost one
// containing it.
func (l *Language) measureNesting(root *sitter.Node, source []byte, functions []Function) {
	if l.nesting == nil {
		return
	}
	// levels maps each captured node to the levels it opens: one, or zero
	// for a continuation.
	levels := map[uintptr]int{}
	ForEachMatch(l.nesting, root, source, func(match *sitter.QueryMatch) {
		for _, capture := range match.Captures {
			id := capture.Node.ID()
			if l.nesting.CaptureNameForId(capture.Index) == continuationCapture {
				levels[id] = 0
			} else if _, seen := levels[id]; !seen {
				levels[id] = 1
			}
		}
	})
	ForEachMatch(l.nesting, root, source, func(match *sitter.QueryMatch) {
		for _, capture := range match.Captures {
			node := capture.Node
			fn := innermost(functions, node.StartByte(), node.EndByte())
			if fn == nil {
				continue
			}
			depth := 0
			for n := node; n != nil && (n.StartByte() != fn.startByte || n.EndByte() != fn.endByte); n = n.Parent() {
				depth += levels[n.ID()]
			}
			fn.NestingDepth = max(fn.NestingDepth, depth)
		}
	})
}

// scope is a named span from the Scopes query. isType marks a @receiver
// scope, whose functions are methods.
type scope struct {
	start, end uint32
	name       string
	isType     bool
}

// collectScopes gathers the file's named scopes in start order, or nothing
// for a language without a Scopes query.
func (l *Language) collectScopes(root *sitter.Node, source []byte) []scope {
	if l.scopes == nil {
		return nil
	}
	var scopes []scope
	ForEachMatch(l.scopes, root, source, func(match *sitter.QueryMatch) {
		var s scope
		for _, capture := range match.Captures {
			switch l.scopes.CaptureNameForId(capture.Index) {
			case scopeCapture:
				s.start, s.end = capture.Node.StartByte(), capture.Node.EndByte()
			case receiverCapture:
				s.name = capture.Node.Content(source)
				s.isType = true
			case moduleCapture:
				s.name = capture.Node.Content(source)
			}
		}
		if s.name != "" && s.end > s.start {
			scopes = append(scopes, s)
		}
	})
	sort.Slice(scopes, func(i, j int) bool { return scopes[i].start < scopes[j].start })
	return scopes
}

// enclosing returns the names of the scopes that contain the byte range,
// outermost first, and whether the innermost of them is a type.
func enclosing(scopes []scope, start, end uint32) (names []string, innermostIsType bool) {
	for _, s := range scopes {
		if s.start > start {
			break
		}
		if s.start <= start && s.end >= end {
			names = append(names, s.name)
			innermostIsType = s.isType
		}
	}
	return names, innermostIsType
}

// applyScopes prefixes each function with the names of the scopes that
// contain it, outermost first, and makes a function whose innermost scope
// is a type a method of that type, named with the same prefix.
func applyScopes(scopes []scope, functions []Function, separator string) {
	for i := range functions {
		fn := &functions[i]
		names, innermostIsType := enclosing(scopes, fn.startByte, fn.endByte)
		if len(names) == 0 {
			continue
		}
		prefix := strings.Join(names, separator)
		fn.Name = prefix + separator + fn.Name
		switch {
		case fn.Receiver != "":
			fn.Receiver = prefix + separator + fn.Receiver
		case innermostIsType:
			fn.Receiver = prefix
		}
	}
}

// collectMembers records, for each method with a receiver, the fields it
// accesses and the sibling methods it calls; a free function or a method
// without one keeps nil maps. A name captured as both, as the callee of a
// method call is by a field pattern that also matches it, is a call. It
// returns the span of the name of every field access it recorded.
func (l *Language) collectMembers(root *sitter.Node, source []byte, functions []Function, scopes []scope, bindings bindings) []span {
	if l.members == nil {
		return nil
	}
	for i := range functions {
		if functions[i].Receiver != "" && functions[i].HasSelf {
			functions[i].Fields = map[string]bool{}
			functions[i].Calls = map[string]bool{}
		}
	}
	type member struct {
		fn   *Function
		name string
		at   span
	}
	fields := map[uintptr]member{}
	calls := map[uintptr]struct{}{}
	declared := l.collectFields(root, source, scopes)
	ForEachMatch(l.members, root, source, func(match *sitter.QueryMatch) {
		var fn *Function
		var node, object, arguments *sitter.Node
		var kind string
		for _, capture := range match.Captures {
			switch l.members.CaptureNameForId(capture.Index) {
			case fieldCapture, callCapture, bareCapture:
				kind = l.members.CaptureNameForId(capture.Index)
				node = capture.Node
				fn = innermost(functions, node.StartByte(), node.EndByte())
			case objectCapture:
				object = capture.Node
			case argumentsCapture:
				arguments = capture.Node
			}
		}
		if fn == nil || fn.Fields == nil {
			return
		}
		if arguments != nil && !arguments.Equal(node.NextSibling()) {
			return
		}
		if object != nil {
			name := object.Content(source)
			if name != fn.self || bindings.shadows(name, object.StartByte()) {
				return
			}
		}
		name := node.Content(source)
		if l.fields != nil && kind != callCapture && !declared[fn.Receiver][name] {
			return
		}
		if kind == bareCapture && bindings.shadows(name, node.StartByte()) {
			return
		}
		if kind == callCapture {
			fn.Calls[name] = true
			calls[node.ID()] = struct{}{}
			return
		}
		fields[node.ID()] = member{fn, name, span{node.StartByte(), node.EndByte()}}
	})
	var accesses []span
	for id, field := range fields {
		if _, isCall := calls[id]; !isCall {
			field.fn.Fields[field.name] = true
			accesses = append(accesses, field.at)
		}
	}
	return accesses
}

// accessorStatement is one @statement match of the Accessors query: the
// field it reads or writes, if any, and the spans at which it may mention
// the receiver.
type accessorStatement struct {
	field     string
	permitted []span
}

// collectAccessors sets Accessor on every method whose body is made only of
// accessor statements that name one field between them. accesses are the
// field accesses the Members query recorded.
func (l *Language) collectAccessors(root *sitter.Node, source []byte, functions []Function, bindings bindings, accesses []span) {
	if l.accessors == nil {
		return
	}
	isAccess := make(map[span]bool, len(accesses))
	for _, access := range accesses {
		isAccess[access] = true
	}
	// names reports whether the node is the receiver variable of the method
	// that holds it.
	names := func(object *sitter.Node) bool {
		fn := innermost(functions, object.StartByte(), object.EndByte())
		name := object.Content(source)
		return fn != nil && name == fn.self && !bindings.shadows(name, object.StartByte())
	}
	mentions := accesses
	bodies := map[*Function]*sitter.Node{}
	statements := map[uintptr][]accessorStatement{}
	ForEachMatch(l.accessors, root, source, func(match *sitter.QueryMatch) {
		var statement, field, object *sitter.Node
		var captured []span
		for _, capture := range match.Captures {
			node := capture.Node
			at := span{node.StartByte(), node.EndByte()}
			switch l.accessors.CaptureNameForId(capture.Index) {
			case bodyCapture:
				if fn := innermost(functions, at.start, at.end); fn != nil && fn.Fields != nil {
					bodies[fn] = node
				}
			case statementCapture:
				statement = node
			case fieldCapture:
				field = node
				captured = append(captured, at)
			case receiverCapture:
				captured = append(captured, at)
			case objectCapture:
				object = node
				captured = append(captured, at)
			}
		}
		if statement == nil {
			if object == nil || names(object) {
				mentions = append(mentions, captured...)
			}
			return
		}
		if object != nil && !names(object) {
			return
		}
		found := accessorStatement{permitted: captured}
		if field != nil {
			if !isAccess[span{field.StartByte(), field.EndByte()}] {
				return
			}
			found.field = field.Content(source)
		}
		statements[statement.ID()] = append(statements[statement.ID()], found)
	})
	sort.Slice(mentions, func(i, j int) bool { return mentions[i].start < mentions[j].start })
	// allowed reports whether the statement mentions the receiver only where
	// the match permits it.
	allowed := func(node *sitter.Node, found accessorStatement) bool {
		first := sort.Search(len(mentions), func(i int) bool { return mentions[i].start >= node.StartByte() })
		for _, mention := range mentions[first:] {
			if mention.start >= node.EndByte() {
				break
			}
			permitted := false
			for _, at := range found.permitted {
				permitted = permitted || at == mention
			}
			if !permitted {
				return false
			}
		}
		return true
	}
	for fn, body := range bodies {
		fn.Accessor = accessorField(body, statements, allowed)
	}
}

// accessorField returns the one field the statements of the body get or
// set, or the empty string when a statement is not an accessor statement or
// the statements name no field or more than one.
func accessorField(body *sitter.Node, statements map[uintptr][]accessorStatement, allowed func(*sitter.Node, accessorStatement) bool) string {
	field := ""
	for i := 0; i < int(body.NamedChildCount()); i++ {
		child := body.NamedChild(i)
		if child.IsExtra() {
			continue
		}
		matched := false
		for _, found := range statements[child.ID()] {
			if !allowed(child, found) || (found.field != "" && field != "" && found.field != field) {
				continue
			}
			matched = true
			if found.field != "" {
				field = found.field
			}
			break
		}
		if !matched {
			return ""
		}
	}
	return field
}

// binding is one local declaration from the Bindings query: the name is in
// scope from the end of its declaration to the end of its scope.
type binding struct {
	declarationEnd, scopeStart, scopeEnd uint32
}

type bindings map[string][]binding

// collectBindings gathers the file's local declarations by name.
func (l *Language) collectBindings(root *sitter.Node, source []byte, functions []Function) bindings {
	result := bindings{}
	if l.bindings == nil {
		return result
	}
	ForEachMatch(l.bindings, root, source, func(match *sitter.QueryMatch) {
		var name *sitter.Node
		var b binding
		var scope *sitter.Node
		for _, capture := range match.Captures {
			switch l.bindings.CaptureNameForId(capture.Index) {
			case bindingCapture:
				name = capture.Node
			case declarationCapture:
				b.declarationEnd = capture.Node.EndByte()
			case scopeCapture:
				scope = capture.Node
				b.scopeStart, b.scopeEnd = scope.StartByte(), scope.EndByte()
			}
		}
		if name == nil {
			return
		}
		if scope == nil {
			fn := innermost(functions, name.StartByte(), name.EndByte())
			if fn == nil {
				return
			}
			b.scopeStart, b.scopeEnd = fn.startByte, fn.endByte
		} else if scope.Parent() == nil {
			// A declaration whose scope is the whole file is a
			// package-level one, which a receiver shadows rather than the
			// other way around.
			return
		}
		declared := name.Content(source)
		result[declared] = append(result[declared], b)
	})
	return result
}

// collectFields gathers, by qualified type name, the instance fields each
// type of the file declares, or nothing for a language without a Fields
// query.
func (l *Language) collectFields(root *sitter.Node, source []byte, scopes []scope) map[string]map[string]bool {
	result := map[string]map[string]bool{}
	if l.fields == nil {
		return result
	}
	separator := l.Separator()
	ForEachMatch(l.fields, root, source, func(match *sitter.QueryMatch) {
		var field, receiver *sitter.Node
		for _, capture := range match.Captures {
			switch l.fields.CaptureNameForId(capture.Index) {
			case fieldCapture:
				field = capture.Node
			case receiverCapture:
				receiver = capture.Node
			case staticCapture:
				return
			}
		}
		if field == nil || receiver == nil {
			return
		}
		names, _ := enclosing(scopes, receiver.StartByte(), receiver.EndByte())
		owner := strings.Join(append(names, receiver.Content(source)), separator)
		if result[owner] == nil {
			result[owner] = map[string]bool{}
		}
		result[owner][field.Content(source)] = true
	})
	return result
}

// shadows reports whether a local declaration of name is in scope at the
// byte position.
func (b bindings) shadows(name string, position uint32) bool {
	for _, binding := range b[name] {
		if position >= binding.declarationEnd && position >= binding.scopeStart && position < binding.scopeEnd {
			return true
		}
	}
	return false
}

// span is a byte range of the source.
type span struct {
	start, end uint32
}

func (s span) contains(start, end uint32) bool {
	return s.start <= start && s.end >= end
}

// testSpans returns the spans the TestCode query captures.
func (l *Language) testSpans(root *sitter.Node, source []byte) []span {
	if l.testCode == nil {
		return nil
	}
	var spans []span
	ForEachMatch(l.testCode, root, source, func(match *sitter.QueryMatch) {
		for _, capture := range match.Captures {
			spans = append(spans, span{capture.Node.StartByte(), capture.Node.EndByte()})
		}
	})
	return spans
}

// TestCodeOf returns a function that reports whether a node of the tree
// below root lies in the code the TestCode query marks as tests.
func (l *Language) TestCodeOf(root *sitter.Node, source []byte) (func(*sitter.Node) bool, error) {
	if err := l.compile(); err != nil {
		return nil, err
	}
	tests := l.testSpans(root, source)
	return func(node *sitter.Node) bool {
		return within(tests, node.StartByte(), node.EndByte())
	}, nil
}

// within reports whether one of the spans contains the byte range.
func within(spans []span, start, end uint32) bool {
	for _, s := range spans {
		if s.contains(start, end) {
			return true
		}
	}
	return false
}

// markTests flags every function inside a test span.
func markTests(tests []span, functions []Function) {
	for i := range functions {
		if within(tests, functions[i].startByte, functions[i].endByte) {
			functions[i].IsTest = true
		}
	}
}

// typeSpan is one match of the Types query: a declaration or a block that
// adds to a type.
type typeSpan struct {
	span
	startLine, endLine int
	name               string
	declared           bool
	abstract           bool
	alias              bool
}

// collectTypes gathers the file's types and attributes every reference to
// the type whose declaration or method contains it. A reference inside a
// method belongs to the method's receiver type; inside a function without a
// receiver, such as a trait's default method, to the innermost type span
// around that function; outside any function, to the innermost type span
// around it; and a reference in none of these, as in a free function or a
// package-level variable, belongs to no type. A type declared inside a
// function is local to it and is not a type of the file. References in test
// code are dropped, and a type is a test type when every span of it is.
func (l *Language) collectTypes(root *sitter.Node, source []byte, functions []Function, scopes []scope, tests []span) []Type {
	if l.types == nil {
		return nil
	}
	separator := l.Separator()

	// A declaration that two patterns match, as an interface does when one
	// pattern matches every type and another only interfaces, is one span.
	byNode := map[uintptr]int{}
	names := map[uintptr]struct{}{}
	var spans []typeSpan
	ForEachMatch(l.types, root, source, func(match *sitter.QueryMatch) {
		var node, name *sitter.Node
		var kind string
		for _, capture := range match.Captures {
			switch captureName := l.types.CaptureNameForId(capture.Index); captureName {
			case nameCapture:
				name = capture.Node
			case typeCapture, abstractCapture, implCapture, aliasCapture:
				node = capture.Node
				kind = captureName
			}
		}
		if node == nil || name == nil {
			return
		}
		names[name.ID()] = struct{}{}
		if i, ok := byNode[node.ID()]; ok {
			spans[i].abstract = spans[i].abstract || kind == abstractCapture
			return
		}
		if innermost(functions, node.StartByte(), node.EndByte()) != nil {
			return
		}
		s := typeSpan{
			span:      span{node.StartByte(), node.EndByte()},
			startLine: int(node.StartPoint().Row) + 1,
			endLine:   int(node.EndPoint().Row) + 1,
			name:      name.Content(source),
			declared:  kind != implCapture && kind != aliasCapture,
			abstract:  kind == abstractCapture,
			alias:     kind == aliasCapture,
		}
		if prefix, _ := enclosing(scopes, s.start, s.end); len(prefix) > 0 {
			s.name = strings.Join(prefix, separator) + separator + s.name
		}
		byNode[node.ID()] = len(spans)
		spans = append(spans, s)
	})
	sort.SliceStable(spans, func(i, j int) bool { return spans[i].start < spans[j].start })

	var types []Type
	index := map[string]int{}
	typeOf := func(name string) *Type {
		if i, ok := index[name]; ok {
			return &types[i]
		}
		index[name] = len(types)
		types = append(types, Type{Name: name, IsTest: true})
		return &types[len(types)-1]
	}
	for _, s := range spans {
		t := typeOf(s.name)
		t.IsTest = t.IsTest && within(tests, s.start, s.end)
		if s.declared && !t.Declared || t.StartLine == 0 {
			t.StartLine, t.EndLine = s.startLine, s.endLine
		}
		t.Declared = t.Declared || s.declared
		t.Abstract = t.Abstract || s.abstract
		t.Alias = t.Alias || s.alias
	}
	for i := range functions {
		if fn := &functions[i]; fn.Receiver != "" && !fn.IsTest {
			t := typeOf(fn.Receiver)
			t.IsTest = false
			if t.StartLine == 0 {
				t.StartLine, t.EndLine = fn.StartLine, fn.EndLine
			}
		}
	}

	// owner returns the type a reference at the byte range belongs to.
	owner := func(start, end uint32) *Type {
		if fn := innermost(functions, start, end); fn != nil {
			if fn.IsTest {
				return nil
			}
			if fn.Receiver != "" {
				return typeOf(fn.Receiver)
			}
			start, end = fn.startByte, fn.endByte
		}
		found := innermostSpan(spans, start, end)
		if found == nil || within(tests, found.start, found.end) {
			return nil
		}
		return typeOf(found.name)
	}

	type reference struct {
		node     *sitter.Node
		pkg      string
		embedded bool
	}
	refs := map[uintptr]reference{}
	var order []uintptr
	var skipped []span
	ForEachMatch(l.references, root, source, func(match *sitter.QueryMatch) {
		var ref reference
		for _, capture := range match.Captures {
			switch l.references.CaptureNameForId(capture.Index) {
			case referenceCapture:
				ref.node = capture.Node
			case tokenRefCapture:
				ref.node = capture.Node
				ref.pkg = l.tokenQualifier(capture.Node, source)
			case embeddedCapture:
				ref.node = capture.Node
				ref.embedded = true
			case packageCapture:
				ref.pkg = capture.Node.Content(source)
			case qualifierCapture:
				ref.pkg = capture.Node.Content(source)
				skipped = append(skipped, span{capture.Node.StartByte(), capture.Node.EndByte()})
			case labelCapture:
				skipped = append(skipped, span{capture.Node.StartByte(), capture.Node.EndByte()})
			}
		}
		if ref.node == nil {
			return
		}
		if _, isName := names[ref.node.ID()]; isName {
			return
		}
		// The plain pattern also matches the name inside a qualified or
		// embedded form; the more specific match wins.
		if existing, ok := refs[ref.node.ID()]; ok {
			if existing.embedded || (existing.pkg != "" && ref.pkg == "") {
				return
			}
		} else {
			order = append(order, ref.node.ID())
		}
		refs[ref.node.ID()] = ref
	})
	seen := map[string]map[Reference]bool{}
	for _, id := range order {
		ref := refs[id]
		if within(skipped, ref.node.StartByte(), ref.node.EndByte()) {
			continue
		}
		// A reference inside an alias declaration is the aliased type, not
		// a use of that type by the alias name.
		if s := innermostSpan(spans, ref.node.StartByte(), ref.node.EndByte()); s != nil && s.alias {
			t := typeOf(s.name)
			if t.AliasOf.Name == "" {
				t.AliasOf = Reference{Name: ref.node.Content(source), Package: ref.pkg}
			}
			continue
		}
		t := owner(ref.node.StartByte(), ref.node.EndByte())
		if t == nil {
			continue
		}
		r := Reference{Name: ref.node.Content(source), Package: ref.pkg, Embedded: ref.embedded}
		if seen[t.Name] == nil {
			seen[t.Name] = map[Reference]bool{}
		}
		if !seen[t.Name][r] {
			seen[t.Name][r] = true
			t.References = append(t.References, r)
		}
	}
	return types
}

// tokenQualifier returns the path written before a name among flat tokens,
// which is a::b for the T of a::b::T and ::a for that of ::a::T. A name with
// no named segment directly before its separator has no qualifier.
func (l *Language) tokenQualifier(name *sitter.Node, source []byte) string {
	separator := l.Separator()
	before := name.PrevSibling()
	if before == nil || before.Type() != separator {
		return ""
	}
	end := before.StartByte()
	start := end
	for before != nil && before.Type() == separator {
		start = before.StartByte()
		segment := before.PrevSibling()
		if segment == nil || !segment.IsNamed() {
			break
		}
		start = segment.StartByte()
		before = segment.PrevSibling()
	}
	return string(source[start:end])
}

// innermost returns the function whose span most tightly contains the byte
// range, or nil when the range lies outside every function. Functions are
// sorted by start, so among the containing spans the last one is the
// innermost.
func innermost(functions []Function, start, end uint32) *Function {
	var found *Function
	for i := range functions {
		fn := &functions[i]
		if fn.startByte > start {
			break
		}
		if fn.endByte >= end {
			found = fn
		}
	}
	return found
}

// innermostSpan returns the tightest type span that contains the byte
// range. Spans are sorted by start, so among the containing spans the last
// one is the innermost.
func innermostSpan(spans []typeSpan, start, end uint32) *typeSpan {
	var found *typeSpan
	for i := range spans {
		if spans[i].start > start {
			break
		}
		if spans[i].contains(start, end) {
			found = &spans[i]
		}
	}
	return found
}

// ForEachMatch runs query over the tree under root and calls visit with each
// match, its predicates already applied.
func ForEachMatch(query *sitter.Query, root *sitter.Node, source []byte, visit func(*sitter.QueryMatch)) {
	cursor := sitter.NewQueryCursor()
	defer cursor.Close()
	cursor.Exec(query, root)
	for {
		match, ok := cursor.NextMatch()
		if !ok {
			return
		}
		visit(cursor.FilterPredicates(match, source))
	}
}

// checkSyntax reports the first syntax problem in the tree, or nil when the
// source is valid.
func checkSyntax(root *sitter.Node) error {
	if !root.HasError() {
		return nil
	}
	if node := firstErrorNode(root); node != nil {
		return fmt.Errorf("syntax error at line %d", int(node.StartPoint().Row)+1)
	}
	return fmt.Errorf("syntax errors found in source code")
}

// firstErrorNode returns the first ERROR or MISSING node in source order,
// descending only into subtrees that carry an error.
func firstErrorNode(node *sitter.Node) *sitter.Node {
	if node.IsError() || node.IsMissing() {
		return node
	}
	for i := 0; i < int(node.ChildCount()); i++ {
		child := node.Child(i)
		if child == nil || !child.HasError() {
			continue
		}
		if found := firstErrorNode(child); found != nil {
			return found
		}
	}
	return nil
}
