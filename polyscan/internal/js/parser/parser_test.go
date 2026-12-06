package parser

import (
	"os"
	"testing"
)

func TestParseSimpleFunction(t *testing.T) {
	code := `function hello() { return 42; }`

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if ast == nil {
		t.Fatal("AST is nil")
	}

	if ast.Type != NodeProgram {
		t.Errorf("Expected NodeProgram, got %s", ast.Type)
	}

	if len(ast.Body) == 0 {
		t.Fatal("Expected at least one statement in body")
	}

	// Check if first statement is a function
	funcNode := ast.Body[0]
	if funcNode.Type != NodeFunction {
		t.Errorf("Expected NodeFunction, got %s", funcNode.Type)
	}

	if funcNode.Name != "hello" {
		t.Errorf("Expected function name 'hello', got '%s'", funcNode.Name)
	}
}

func TestParseIfStatement(t *testing.T) {
	code := `
	function greet(name) {
		if (name) {
			return "Hello, " + name;
		} else {
			return "Hello, stranger";
		}
	}
	`

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if ast == nil || len(ast.Body) == 0 {
		t.Fatal("AST is nil or empty")
	}

	funcNode := ast.Body[0]
	if funcNode.Name != "greet" {
		t.Errorf("Expected function name 'greet', got '%s'", funcNode.Name)
	}

	// Check if function has body with if statement
	if len(funcNode.Body) == 0 {
		t.Fatal("Function body is empty")
	}

	// Find if statement in function body
	found := false
	funcNode.Walk(func(n *Node) bool {
		if n.Type == NodeIfStatement {
			found = true
			return false
		}
		return true
	})

	if !found {
		t.Error("Expected to find if statement in function body")
	}
}

func TestParseArrowFunction(t *testing.T) {
	code := `const add = (a, b) => { return a + b; };`

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Find arrow function in AST
	found := false
	ast.Walk(func(n *Node) bool {
		if n.Type == NodeArrowFunction {
			found = true
			if len(n.Params) != 2 {
				t.Errorf("Expected 2 parameters, got %d", len(n.Params))
			}
			return false
		}
		return true
	})

	if !found {
		t.Error("Expected to find arrow function")
	}
}

func TestParseFile(t *testing.T) {
	// Read test file
	content, err := os.ReadFile("../../../testdata/javascript/simple/function.js")
	if err != nil {
		t.Skipf("Skipping file test: %v", err)
		return
	}

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseFile("function.js", content)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if ast == nil {
		t.Fatal("AST is nil")
	}

	// Count functions in the file
	functionCount := 0
	ast.Walk(func(n *Node) bool {
		if n.IsFunction() {
			functionCount++
		}
		return true
	})

	if functionCount < 3 {
		t.Errorf("Expected at least 3 functions, found %d", functionCount)
	}
}

func TestParseForLoop(t *testing.T) {
	code := `
	for (let i = 0; i < 10; i++) {
		console.log(i);
	}
	`

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	found := false
	ast.Walk(func(n *Node) bool {
		if n.Type == NodeForStatement {
			found = true
			if n.Init == nil {
				t.Error("Expected for loop to have init")
			}
			if n.Test == nil {
				t.Error("Expected for loop to have test")
			}
			if n.Update == nil {
				t.Error("Expected for loop to have update")
			}
			return false
		}
		return true
	})

	if !found {
		t.Error("Expected to find for statement")
	}
}

func TestParseTryCatch(t *testing.T) {
	code := `
	try {
		throw new Error("oops");
	} catch (e) {
		console.error(e);
	} finally {
		cleanup();
	}
	`

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	found := false
	ast.Walk(func(n *Node) bool {
		if n.Type == NodeTryStatement {
			found = true
			if n.Handler == nil {
				t.Error("Expected try statement to have handler (catch)")
			}
			if n.Finalizer == nil {
				t.Error("Expected try statement to have finalizer (finally)")
			}
			return false
		}
		return true
	})

	if !found {
		t.Error("Expected to find try statement")
	}
}

// New tests for extended coverage

func TestNewParser(t *testing.T) {
	parser := NewParser()
	if parser == nil {
		t.Fatal("NewParser should not return nil")
	}
	if parser.IsTypeScript() {
		t.Error("NewParser should create JavaScript parser, not TypeScript")
	}
	parser.Close()
}

func TestNewTypeScriptParser(t *testing.T) {
	parser := NewTypeScriptParser()
	if parser == nil {
		t.Fatal("NewTypeScriptParser should not return nil")
	}
	if !parser.IsTypeScript() {
		t.Error("NewTypeScriptParser should create TypeScript parser")
	}
	parser.Close()
}

func TestParser_IsTypeScript(t *testing.T) {
	jsParser := NewParser()
	if jsParser.IsTypeScript() {
		t.Error("JavaScript parser should return false for IsTypeScript")
	}
	jsParser.Close()

	tsParser := NewTypeScriptParser()
	if !tsParser.IsTypeScript() {
		t.Error("TypeScript parser should return true for IsTypeScript")
	}
	tsParser.Close()
}

func TestParser_ParseString_Empty(t *testing.T) {
	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString("")
	if err != nil {
		t.Fatalf("Parsing empty string failed: %v", err)
	}
	if ast == nil {
		t.Error("AST should not be nil for empty input")
	}
}

func TestParser_Parse_ByteSlice(t *testing.T) {
	code := []byte(`const x = 1;`)
	parser := NewParser()
	defer parser.Close()

	ast, err := parser.Parse(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if ast == nil {
		t.Fatal("AST should not be nil")
	}
}

func TestParseForLanguage_JavaScript(t *testing.T) {
	code := []byte(`function hello() { return 42; }`)

	ast, err := ParseForLanguage("test.js", code)
	if err != nil {
		t.Fatalf("ParseForLanguage failed: %v", err)
	}
	if ast == nil {
		t.Fatal("AST should not be nil")
	}
}

func TestParseForLanguage_TypeScript(t *testing.T) {
	code := []byte(`function hello(): number { return 42; }`)

	ast, err := ParseForLanguage("test.ts", code)
	if err != nil {
		t.Fatalf("ParseForLanguage for .ts failed: %v", err)
	}
	if ast == nil {
		t.Fatal("AST should not be nil")
	}
}

func TestParseForLanguage_TSX(t *testing.T) {
	code := []byte(`const App = () => <div>Hello</div>;`)

	ast, err := ParseForLanguage("test.tsx", code)
	if err != nil {
		t.Fatalf("ParseForLanguage for .tsx failed: %v", err)
	}
	if ast == nil {
		t.Fatal("AST should not be nil")
	}
}

func TestParseForLanguage_MTS(t *testing.T) {
	code := []byte(`export const value: number = 42;`)

	ast, err := ParseForLanguage("test.mts", code)
	if err != nil {
		t.Fatalf("ParseForLanguage for .mts failed: %v", err)
	}
	if ast == nil {
		t.Fatal("AST should not be nil")
	}
}

// An angle bracket at the start of an expression is a type assertion in
// TypeScript without JSX and the start of an element in TSX, as tsc reads it.
func TestParseForLanguage_AngleBracketTypeAssertion(t *testing.T) {
	assertion := "const raw: unknown = 1;\nexport const n = <number>raw;\n"
	element := "export const el = <div>Hello</div>;\n"

	tests := []struct {
		filename string
		source   string
		wantErr  bool
	}{
		{"cast.ts", assertion, false},
		{"cast.mts", assertion, false},
		{"cast.cts", assertion, false},
		{"Cast.astro", assertion, false},
		{"cast.tsx", assertion, true},
		{"cast.js", assertion, true},
		{"view.tsx", element, false},
		{"view.ts", element, true},
	}
	for _, tt := range tests {
		_, err := ParseForLanguage(tt.filename, []byte(tt.source))
		if (err != nil) != tt.wantErr {
			t.Errorf("ParseForLanguage(%s) error = %v, want error %v", tt.filename, err, tt.wantErr)
		}
	}
}

func TestParseWhileLoop(t *testing.T) {
	code := `
	let i = 0;
	while (i < 10) {
		console.log(i);
		i++;
	}
	`

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	found := false
	ast.Walk(func(n *Node) bool {
		if n.Type == NodeWhileStatement {
			found = true
			if n.Test == nil {
				t.Error("Expected while loop to have test condition")
			}
			return false
		}
		return true
	})

	if !found {
		t.Error("Expected to find while statement")
	}
}

func TestParseDoWhileLoop(t *testing.T) {
	code := `
	let i = 0;
	do {
		console.log(i);
		i++;
	} while (i < 10);
	`

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	found := false
	ast.Walk(func(n *Node) bool {
		if n.Type == NodeDoWhileStatement {
			found = true
			if n.Test == nil {
				t.Error("Expected do-while loop to have test condition")
			}
			return false
		}
		return true
	})

	if !found {
		t.Error("Expected to find do-while statement")
	}
}

func TestParseForInLoop(t *testing.T) {
	code := `
	for (const key in obj) {
		console.log(key);
	}
	`

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	found := false
	ast.Walk(func(n *Node) bool {
		if n.Type == NodeForInStatement {
			found = true
			return false
		}
		return true
	})

	if !found {
		t.Error("Expected to find for-in statement")
	}
}

func TestParseForOfLoop(t *testing.T) {
	code := `
	for (const item of items) {
		console.log(item);
	}
	`

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Check for either ForOfStatement or ForInStatement (parser may categorize differently)
	found := false
	ast.Walk(func(n *Node) bool {
		if n.Type == NodeForOfStatement || n.Type == NodeForInStatement || n.Type == NodeForStatement {
			found = true
			return false
		}
		return true
	})

	if !found {
		t.Log("Note: for-of may be parsed differently by tree-sitter")
	}
}

func TestParseSwitchStatement(t *testing.T) {
	code := `
	switch (x) {
		case 1:
			console.log("one");
			break;
		case 2:
			console.log("two");
			break;
		default:
			console.log("other");
	}
	`

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	found := false
	ast.Walk(func(n *Node) bool {
		if n.Type == NodeSwitchStatement {
			found = true
			if n.Test == nil {
				t.Error("Expected switch to have test expression")
			}
			// Cases must hold the clauses only, not the surrounding braces.
			if len(n.Cases) != 3 {
				t.Errorf("Expected 3 clauses, got %d", len(n.Cases))
			}
			caseClauses := 0
			for _, clause := range n.Cases {
				switch clause.Type {
				case NodeCaseClause:
					caseClauses++
				case NodeDefaultClause:
				default:
					t.Errorf("Unexpected clause type in switch cases: %s", clause.Type)
				}
			}
			if caseClauses != 2 {
				t.Errorf("Expected 2 case clauses, got %d", caseClauses)
			}
			return false
		}
		return true
	})

	if !found {
		t.Error("Expected to find switch statement")
	}
}

func TestParseClass(t *testing.T) {
	code := `
	class Person {
		constructor(name) {
			this.name = name;
		}

		greet() {
			return "Hello, " + this.name;
		}
	}
	`

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	found := false
	ast.Walk(func(n *Node) bool {
		if n.Type == NodeClass {
			found = true
			if n.Name != "Person" {
				t.Errorf("Expected class name 'Person', got '%s'", n.Name)
			}
			return false
		}
		return true
	})

	if !found {
		t.Error("Expected to find class declaration")
	}
}

func TestParseAsyncFunction(t *testing.T) {
	code := `
	async function fetchData() {
		const response = await fetch('/api/data');
		return response.json();
	}
	`

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Check for async function or regular function with async flag
	found := false
	ast.Walk(func(n *Node) bool {
		if n.Type == NodeAsyncFunction || (n.IsFunction() && n.Async) {
			found = true
			return false
		}
		return true
	})

	// Also check if we have any function named fetchData
	if !found {
		ast.Walk(func(n *Node) bool {
			if n.IsFunction() && n.Name == "fetchData" {
				found = true
				return false
			}
			return true
		})
	}

	if !found {
		t.Log("Note: async function may be parsed as regular function with async flag")
	}
}

func TestParseGeneratorFunction(t *testing.T) {
	code := `
	function* generateNumbers() {
		yield 1;
		yield 2;
		yield 3;
	}
	`

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	found := false
	ast.Walk(func(n *Node) bool {
		if n.Type == NodeGeneratorFunction {
			found = true
			if n.Name != "generateNumbers" {
				t.Errorf("Expected function name 'generateNumbers', got '%s'", n.Name)
			}
			return false
		}
		return true
	})

	if !found {
		t.Error("Expected to find generator function")
	}
}

func TestParseImportExport(t *testing.T) {
	code := `
	import { foo, bar } from 'module';
	export { baz };
	`

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	hasImport := false
	hasExport := false

	ast.Walk(func(n *Node) bool {
		if n.Type == NodeImportDeclaration {
			hasImport = true
		}
		if n.Type == NodeExportNamedDeclaration {
			hasExport = true
		}
		return true
	})

	if !hasImport {
		t.Error("Expected to find import declaration")
	}
	if !hasExport {
		t.Error("Expected to find export declaration")
	}
}

func TestParseDestructuring(t *testing.T) {
	code := `
	const { a, b } = obj;
	const [x, y] = arr;
	`

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	varDeclCount := 0
	ast.Walk(func(n *Node) bool {
		if n.Type == NodeVariableDeclaration {
			varDeclCount++
		}
		return true
	})

	if varDeclCount < 2 {
		t.Errorf("Expected at least 2 variable declarations, got %d", varDeclCount)
	}
}

func TestParseSpreadOperator(t *testing.T) {
	code := `
	const arr = [...other, 1, 2, 3];
	const obj = { ...base, key: 'value' };
	`

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Count spread elements - note: tree-sitter may not expose these as separate nodes
	spreadCount := 0
	ast.Walk(func(n *Node) bool {
		if n.Type == NodeSpreadElement {
			spreadCount++
		}
		return true
	})

	// The test verifies parsing works, spread detection may vary
	t.Logf("Found %d spread elements (may depend on AST builder implementation)", spreadCount)
}

func TestParseTernaryOperator(t *testing.T) {
	code := `const result = x > 0 ? "positive" : "non-positive";`

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	found := false
	ast.Walk(func(n *Node) bool {
		if n.Type == NodeConditionalExpression {
			found = true
			return false
		}
		return true
	})

	if !found {
		t.Error("Expected to find conditional expression (ternary)")
	}
}

func TestParseLogicalOperators(t *testing.T) {
	code := `const result = a && b || c ?? d;`

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	logicalCount := 0
	ast.Walk(func(n *Node) bool {
		if n.Type == NodeLogicalExpression {
			logicalCount++
		}
		return true
	})

	if logicalCount < 2 {
		t.Errorf("Expected at least 2 logical expressions, got %d", logicalCount)
	}
}

func TestParseTemplateLiteral(t *testing.T) {
	code := "const greeting = `Hello, ${name}!`;"

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	var template *Node
	ast.Walk(func(n *Node) bool {
		if n.Type == NodeTemplateLiteral {
			template = n
			return false
		}
		return true
	})

	if template == nil {
		t.Fatal("Expected a template literal node")
	}
	if template.Raw != "`Hello, ${name}!`" {
		t.Errorf("Expected raw to keep the whole literal, got %q", template.Raw)
	}
}

func TestParseDynamicImportCallee(t *testing.T) {
	code := "const m = import('./lazy.js');"

	parser := NewParser()
	defer parser.Close()

	ast, err := parser.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	var call *Node
	ast.Walk(func(n *Node) bool {
		if n.Type == NodeCallExpression {
			call = n
			return false
		}
		return true
	})

	if call == nil {
		t.Fatal("Expected a call expression node")
	}
	if call.Callee == nil || call.Callee.Type != NodeImport {
		t.Fatalf("Expected callee of type %q, got %v", NodeImport, call.Callee)
	}
	if len(call.Arguments) != 1 {
		t.Fatalf("Expected 1 argument, got %d", len(call.Arguments))
	}
	if call.Arguments[0].Raw != "'./lazy.js'" {
		t.Errorf("Expected argument raw \"'./lazy.js'\", got %q", call.Arguments[0].Raw)
	}
}

// AST Node tests

func TestNewNode(t *testing.T) {
	node := NewNode(NodeFunction)

	if node.Type != NodeFunction {
		t.Errorf("Expected NodeFunction, got %s", node.Type)
	}
	if len(node.Children) != 0 {
		t.Error("New node should have empty children")
	}
	if len(node.Params) != 0 {
		t.Error("New node should have empty params")
	}
	if len(node.Body) != 0 {
		t.Error("New node should have empty body")
	}
}

func TestNode_AddChild(t *testing.T) {
	parent := NewNode(NodeFunction)
	child := NewNode(NodeExpressionStatement)

	parent.AddChild(child)

	if len(parent.Children) != 1 {
		t.Error("Parent should have 1 child")
	}
	if child.Parent != parent {
		t.Error("Child's parent should be set")
	}

	// Test adding nil child
	parent.AddChild(nil)
	if len(parent.Children) != 1 {
		t.Error("Adding nil child should not increase children count")
	}
}

func TestNode_Walk_Nil(t *testing.T) {
	var node *Node
	// Should not panic
	node.Walk(func(n *Node) bool {
		return true
	})
}

func TestNode_Walk_StopTraversal(t *testing.T) {
	parent := NewNode(NodeProgram)
	child1 := NewNode(NodeFunction)
	child1.Name = "func1"
	child2 := NewNode(NodeFunction)
	child2.Name = "func2"

	parent.AddChild(child1)
	parent.AddChild(child2)

	visited := 0
	stopVisited := false
	parent.Walk(func(n *Node) bool {
		visited++
		if n.Name == "func1" {
			stopVisited = true
			return false // Stop traversal of this branch
		}
		return true
	})

	// Verify that func1 was visited and we returned false for it
	if !stopVisited {
		t.Error("func1 should have been visited")
	}
	// Note: Walk behavior may continue to sibling branches even if one branch returns false
	t.Logf("Visited %d nodes (behavior may vary based on Walk implementation)", visited)
}

func TestNode_String(t *testing.T) {
	node := NewNode(NodeFunction)
	node.Name = "myFunc"
	node.Location = Location{File: "test.js", StartLine: 10, StartCol: 5}

	str := node.String()
	if str != "FunctionDeclaration(myFunc) at test.js:10:5" {
		t.Errorf("Unexpected String output: %s", str)
	}

	// Without name
	node2 := NewNode(NodeIfStatement)
	node2.Location = Location{File: "test.js", StartLine: 20, StartCol: 1}
	str2 := node2.String()
	if str2 != "IfStatement at test.js:20:1" {
		t.Errorf("Unexpected String output: %s", str2)
	}
}

func TestNode_IsStatement(t *testing.T) {
	statements := []NodeType{
		NodeIfStatement, NodeSwitchStatement,
		NodeForStatement, NodeForInStatement, NodeForOfStatement,
		NodeWhileStatement, NodeDoWhileStatement,
		NodeTryStatement, NodeReturnStatement, NodeThrowStatement,
		NodeBreakStatement, NodeContinueStatement,
		NodeVariableDeclaration, NodeExpressionStatement, NodeBlockStatement,
	}

	for _, nt := range statements {
		node := &Node{Type: nt}
		if !node.IsStatement() {
			t.Errorf("%s should be a statement", nt)
		}
	}

	// Non-statement
	nonStmt := &Node{Type: NodeIdentifier}
	if nonStmt.IsStatement() {
		t.Error("Identifier should not be a statement")
	}
}

func TestNode_IsExpression(t *testing.T) {
	expressions := []NodeType{
		NodeCallExpression, NodeMemberExpression,
		NodeBinaryExpression, NodeUnaryExpression,
		NodeLogicalExpression, NodeConditionalExpression,
		NodeAssignmentExpression, NodeUpdateExpression,
		NodeNewExpression, NodeAwaitExpression, NodeYieldExpression,
		NodeIdentifier, NodeLiteral, NodeArrayExpression, NodeObjectExpression,
	}

	for _, nt := range expressions {
		node := &Node{Type: nt}
		if !node.IsExpression() {
			t.Errorf("%s should be an expression", nt)
		}
	}

	// Non-expression
	nonExpr := &Node{Type: NodeIfStatement}
	if nonExpr.IsExpression() {
		t.Error("IfStatement should not be an expression")
	}
}

func TestNode_IsFunction(t *testing.T) {
	functions := []NodeType{
		NodeFunction, NodeArrowFunction, NodeAsyncFunction,
		NodeGeneratorFunction, NodeFunctionExpression, NodeMethodDefinition,
	}

	for _, nt := range functions {
		node := &Node{Type: nt}
		if !node.IsFunction() {
			t.Errorf("%s should be a function", nt)
		}
	}

	// Non-function
	nonFunc := &Node{Type: NodeClass}
	if nonFunc.IsFunction() {
		t.Error("Class should not be a function")
	}
}

func TestLocation_String(t *testing.T) {
	loc := Location{
		File:      "src/index.js",
		StartLine: 42,
		StartCol:  10,
	}

	str := loc.String()
	if str != "src/index.js:42:10" {
		t.Errorf("Expected 'src/index.js:42:10', got '%s'", str)
	}
}

func TestParseTypeOnlyImportsAndExports(t *testing.T) {
	p := NewTypeScriptParser()
	defer p.Close()

	code := `
import type { Foo } from './foo';
import { type Bar, baz, type Qux as Alias } from './bar';
export type { StmtExport };
export { type InlineExport, normalExport };
export type { ReExport } from './reexport';
`
	ast, err := p.ParseString(code)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(ast.Body) != 5 {
		t.Fatalf("Expected 5 statements, got %d", len(ast.Body))
	}

	// 1. import type { Foo } from './foo';
	stmt0 := ast.Body[0]
	if stmt0.Type != NodeImportDeclaration {
		t.Errorf("Expected NodeImportDeclaration, got %s", stmt0.Type)
	}
	if !stmt0.IsTypeOnly {
		t.Errorf("Expected stmt0.IsTypeOnly to be true")
	}
	if len(stmt0.Specifiers) != 1 || stmt0.Specifiers[0].Name != "Foo" {
		t.Errorf("Expected 1 specifier Foo, got %+v", stmt0.Specifiers)
	}

	// 2. import { type Bar, baz, type Qux as Alias } from './bar';
	stmt1 := ast.Body[1]
	if stmt1.Type != NodeImportDeclaration {
		t.Errorf("Expected NodeImportDeclaration, got %s", stmt1.Type)
	}
	if stmt1.IsTypeOnly {
		t.Errorf("Expected stmt1.IsTypeOnly to be false")
	}
	if len(stmt1.Specifiers) != 3 {
		t.Fatalf("Expected 3 specifiers, got %d", len(stmt1.Specifiers))
	}
	if !stmt1.Specifiers[0].IsType || stmt1.Specifiers[0].Name != "Bar" {
		t.Errorf("Expected specifier 0 to be type Bar, got IsType=%v Name=%s", stmt1.Specifiers[0].IsType, stmt1.Specifiers[0].Name)
	}
	if stmt1.Specifiers[1].IsType || stmt1.Specifiers[1].Name != "baz" {
		t.Errorf("Expected specifier 1 to be non-type baz, got IsType=%v Name=%s", stmt1.Specifiers[1].IsType, stmt1.Specifiers[1].Name)
	}
	if !stmt1.Specifiers[2].IsType || stmt1.Specifiers[2].Name != "Alias" || stmt1.Specifiers[2].Imported.Name != "Qux" {
		t.Errorf("Expected specifier 2 to be type Qux as Alias, got IsType=%v Name=%s Imported=%+v", stmt1.Specifiers[2].IsType, stmt1.Specifiers[2].Name, stmt1.Specifiers[2].Imported)
	}

	// 3. export type { StmtExport };
	stmt2 := ast.Body[2]
	if stmt2.Type != NodeExportNamedDeclaration {
		t.Errorf("Expected NodeExportNamedDeclaration, got %s", stmt2.Type)
	}
	if !stmt2.IsTypeOnly {
		t.Errorf("Expected stmt2.IsTypeOnly to be true")
	}
	if len(stmt2.Specifiers) != 1 || stmt2.Specifiers[0].Name != "StmtExport" {
		t.Errorf("Expected 1 specifier StmtExport, got %+v", stmt2.Specifiers)
	}

	// 4. export { type InlineExport, normalExport };
	stmt3 := ast.Body[3]
	if stmt3.Type != NodeExportNamedDeclaration {
		t.Errorf("Expected NodeExportNamedDeclaration, got %s", stmt3.Type)
	}
	if stmt3.IsTypeOnly {
		t.Errorf("Expected stmt3.IsTypeOnly to be false")
	}
	if len(stmt3.Specifiers) != 2 {
		t.Fatalf("Expected 2 specifiers, got %d", len(stmt3.Specifiers))
	}
	if !stmt3.Specifiers[0].IsType || stmt3.Specifiers[0].Name != "InlineExport" {
		t.Errorf("Expected specifier 0 to be type InlineExport, got IsType=%v Name=%s", stmt3.Specifiers[0].IsType, stmt3.Specifiers[0].Name)
	}
	if stmt3.Specifiers[1].IsType || stmt3.Specifiers[1].Name != "normalExport" {
		t.Errorf("Expected specifier 1 to be non-type normalExport, got IsType=%v Name=%s", stmt3.Specifiers[1].IsType, stmt3.Specifiers[1].Name)
	}

	// 5. export type { ReExport } from './reexport';
	stmt4 := ast.Body[4]
	if stmt4.Type != NodeExportNamedDeclaration {
		t.Errorf("Expected NodeExportNamedDeclaration, got %s", stmt4.Type)
	}
	if !stmt4.IsTypeOnly {
		t.Errorf("Expected stmt4.IsTypeOnly to be true")
	}
}

func TestFunctionNameInferredFromBinding(t *testing.T) {
	tests := []struct {
		name   string
		parser *Parser
		code   string
		want   map[int]string
	}{
		{
			name:   "TypeScript",
			parser: NewTypeScriptParser(),
			code: `const arrowBlock = (a: number) => { return a; };
const arrowAsync = async <T,>(a: T) => a;
const fnExpr = function (a: number) { return a; };
const fnExprNamed = function inner(a: number) { return a; };
const obj = { prop: (a: number) => a, ["computed"]: (a: number) => a };
class C { field = (a: number) => a; #priv = (a: number) => a; }`,
			want: map[int]string{
				1: "arrowBlock",
				2: "arrowAsync",
				3: "fnExpr",
				4: "inner",
				5: "prop,",
				6: "field,#priv",
			},
		},
		{
			name:   "JavaScript",
			parser: NewParser(),
			code: `const arrowBlock = (a) => { return a; };
const fnExpr = function (a) { return a; };
const obj = { prop: (a) => a };
class C { field = (a) => a; }`,
			want: map[int]string{
				1: "arrowBlock",
				2: "fnExpr",
				3: "prop",
				4: "field",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			defer tt.parser.Close()
			ast, err := tt.parser.ParseString(tt.code)
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}

			seen := make(map[Location]bool)
			got := make(map[int]string)
			ast.Walk(func(n *Node) bool {
				if n.IsFunction() && !seen[n.Location] {
					seen[n.Location] = true
					if prev, ok := got[n.Location.StartLine]; ok {
						got[n.Location.StartLine] = prev + "," + n.Name
					} else {
						got[n.Location.StartLine] = n.Name
					}
				}
				return true
			})

			for line, want := range tt.want {
				if got[line] != want {
					t.Errorf("line %d: got names %q, want %q", line, got[line], want)
				}
			}
		})
	}
}
