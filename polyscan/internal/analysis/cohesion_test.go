package analysis

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ludo-technologies/polyscan/core/domain"
)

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

func TestAnalyzeCohesionGroupsGoMethodsByPackage(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		// Server's methods span two files. Start/Stop share running and
		// Log calls a function-typed field that Stop also touches: one
		// component. Version has no receiver and Name touches nothing,
		// so both are excluded.
		"server.go": `package p

type Server struct {
	running bool
	logf    func(string)
}

func (s *Server) Start() { s.running = true }
func (s *Server) Stop()  { s.running = false; s.logf("bye") }
func (Server) Version() string { return "1" }
`,
		"log.go": `package p

func (s *Server) Log(msg string) { s.logf(msg) }
func (s *Server) Name() string  { return "srv" }
`,
		// A type declared in a test file is a fixture and stays out.
		"server_test.go": `package p

type fake struct{ n int }

func (f *fake) A() { f.n++ }
func (f *fake) B() {}
`,
		// A second package with a type of the same name is another class.
		"other/server.go": `package other

type Server struct{ a int }

func (s *Server) A() { s.a++ }
func (s *Server) B() {}
`,
	})

	report, err := Analyze([]string{dir}, Options{LCOM: true}, nil)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if report.Cohesion == nil {
		t.Fatal("cohesion is nil for a Go tree")
	}
	if report.Complexity != nil || report.Clones != nil {
		t.Error("only cohesion was selected")
	}
	classes := report.Cohesion.Classes
	if len(classes) != 2 {
		t.Fatalf("got %d classes, want 2: %+v", len(classes), classes)
	}

	server := classes[0]
	if server.Name != "Server" || server.Language != "Go" || filepath.Base(server.FilePath) != "log.go" {
		t.Errorf("first class = %+v, want Server placed in log.go", server)
	}
	if server.LCOM4 != 1 || server.TotalMethods != 5 || server.ExcludedMethods != 2 {
		t.Errorf("Server: LCOM4 %d, methods %d, excluded %d; want 1, 5, 2", server.LCOM4, server.TotalMethods, server.ExcludedMethods)
	}
	wantGroups := [][]string{{"Log", "Start", "Stop"}}
	if !reflect.DeepEqual(server.MethodGroups, wantGroups) {
		t.Errorf("Server groups = %v, want %v", server.MethodGroups, wantGroups)
	}
	if !reflect.DeepEqual(server.InstanceVariables, []string{"logf", "running"}) {
		t.Errorf("Server variables = %v", server.InstanceVariables)
	}
	if server.StartLine != 3 || server.EndLine != 4 {
		t.Errorf("Server spans %d-%d in log.go, want 3-4", server.StartLine, server.EndLine)
	}

	other := classes[1]
	if other.LCOM4 != 1 || other.ExcludedMethods != 1 || filepath.Base(filepath.Dir(other.FilePath)) != "other" {
		t.Errorf("second class = %+v, want other.Server with LCOM4 1 and the empty B excluded", other)
	}

	summary := report.Cohesion.Summary
	want := CohesionSummary{TotalClasses: 2, AverageLCOM: 1, MaxLCOM: 1, MinLCOM: 1, LowRiskClasses: 2}
	if summary != want {
		t.Errorf("summary = %+v, want %+v", summary, want)
	}
}

func TestAnalyzeCohesionRust(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		"lib.rs": `
pub struct Counter { n: u32, log: Vec<String>, a: u32, b: u32, c: u32, d: u32, e: u32 }

impl Counter {
    pub fn new() -> Self { Counter { n: 0, log: vec![], a: 0, b: 0, c: 0, d: 0, e: 0 } }
    pub fn inc(&mut self) { self.n += 1; self.record() }
    fn record(&mut self) { self.log.push(String::new()) }
    pub fn a(&self) -> u32 { self.a + 1 }
    pub fn b(&self) -> u32 { self.b + 1 }
    pub fn c(&self) -> u32 { self.c + 1 }
    pub fn d(&self) -> u32 { self.d + 1 }
    pub fn e(&self) -> u32 { self.e + 1 }
    pub fn kind(&self) -> &'static str { "counter" }
}

pub struct Builder;
impl Builder { pub fn new() -> Self { Builder } }

#[cfg(test)]
mod tests {
    struct Fixture;
    impl Fixture { fn x(&self) {} fn y(&self) {} }
}
`,
	})

	report, err := Analyze([]string{dir}, Options{LCOM: true}, nil)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	classes := report.Cohesion.Classes
	if len(classes) != 1 {
		t.Fatalf("got %d classes, want only Counter (Builder has no method with a receiver): %+v", len(classes), classes)
	}
	counter := classes[0]
	if counter.Name != "Counter" || counter.LCOM4 != 6 || counter.TotalMethods != 9 || counter.ExcludedMethods != 2 || counter.RiskLevel != domain.RiskLevelHigh {
		t.Errorf("Counter = %+v, want LCOM4 6 (high) with new and the stub kind excluded", counter)
	}
}

func TestAnalyzeCohesionExcludesStubMethods(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		// itemDelegate implements an interface whose Height, Spacing and
		// Update are constant returns; only Render reads focus. Placeholder
		// panics and calls of free functions touch no state either, and
		// neither does a call of a sibling without a receiver, such as
		// Label's. A stub that a sibling calls stays in the graph, since
		// the call connects them.
		"delegate.go": `package p

type itemDelegate struct{ focus bool }

func (d itemDelegate) Height() int                 { return 1 }
func (d itemDelegate) Spacing() int                { return 0 }
func (d itemDelegate) Update(msg any) any          { return nil }
func (d itemDelegate) Render() string              { if d.focus { return "*" }; return "" }
func (d itemDelegate) Reset()                      { panic("not implemented") }
func (d itemDelegate) Log(s string)                { println(s) }

type walker struct{ depth int }

func (w *walker) Enter() { w.depth++; w.hook() }
func (w *walker) Leave() { w.depth--; w.hook() }
func (w *walker) hook()  {}
func (walker) label() string { return "walker" }
func (w *walker) Label() string { return w.label() }

type empty struct{}

func (empty) A() {}
func (e empty) B() {}
`,
	})

	report, err := Analyze([]string{dir}, Options{LCOM: true}, nil)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	classes := report.Cohesion.Classes
	if len(classes) != 2 {
		t.Fatalf("got %d classes, want itemDelegate and walker (empty has only stubs): %+v", len(classes), classes)
	}
	var delegate, walker Class
	for _, class := range classes {
		switch class.Name {
		case "itemDelegate":
			delegate = class
		case "walker":
			walker = class
		}
	}
	if delegate.LCOM4 != 1 || delegate.TotalMethods != 6 || delegate.ExcludedMethods != 5 {
		t.Errorf("itemDelegate: LCOM4 %d, methods %d, excluded %d; want 1, 6, 5", delegate.LCOM4, delegate.TotalMethods, delegate.ExcludedMethods)
	}
	if !reflect.DeepEqual(delegate.MethodGroups, [][]string{{"Render"}}) {
		t.Errorf("itemDelegate groups = %v, want only Render", delegate.MethodGroups)
	}
	if walker.LCOM4 != 1 || walker.TotalMethods != 5 || walker.ExcludedMethods != 2 {
		t.Errorf("walker: LCOM4 %d, methods %d, excluded %d; want 1, 5, 2", walker.LCOM4, walker.TotalMethods, walker.ExcludedMethods)
	}
	if !reflect.DeepEqual(walker.MethodGroups, [][]string{{"Enter", "Leave", "hook"}}) {
		t.Errorf("walker groups = %v, want Enter, Leave and hook connected", walker.MethodGroups)
	}
}

func TestAnalyzeCohesionRustUsesDeclaringFile(t *testing.T) {
	// A Rust type whose declaration and impl blocks live in different
	// files should use the declaring file in both coupling and cohesion,
	// so countClasses counts it once.
	dir := writeFiles(t, map[string]string{
		"unit.rs": `pub struct Unit;
`,
		"types.rs": `use crate::unit::Unit;

pub struct Foo { n: u32, u: Unit }

impl Foo {
    pub fn new() -> Self { Foo { n: 0, u: Unit } }
}
`,
		"ops.rs": `use crate::types::Foo;

impl Foo {
    pub fn inc(&mut self) { self.n += 1; }
    pub fn get(&self) -> u32 { self.n }
}
`,
	})

	report, err := Analyze([]string{dir}, Options{LCOM: true, CBO: true}, nil)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if report.Cohesion == nil {
		t.Fatal("cohesion is nil for a Rust tree")
	}
	classes := report.Cohesion.Classes
	if len(classes) != 1 {
		t.Fatalf("got %d classes, want 1 (Foo): %+v", len(classes), classes)
	}
	foo := classes[0]
	if foo.Name != "Foo" || foo.Language != "Rust" {
		t.Errorf("class = %+v, want Rust Foo", foo)
	}
	// The declaring file is types.rs; without the fix the methods would be
	// reported under ops.rs. All three methods are measured together (new
	// has no receiver and stays out of the graph), and the line span is
	// the declaration's.
	if filepath.Base(foo.FilePath) != "types.rs" {
		t.Errorf("FilePath = %q, want types.rs (the declaring file)", foo.FilePath)
	}
	if foo.TotalMethods != 3 || foo.ExcludedMethods != 1 {
		t.Errorf("methods = %d total, %d excluded; want 3 and 1 (new, inc, get)", foo.TotalMethods, foo.ExcludedMethods)
	}
	if foo.StartLine != 3 || foo.EndLine != 3 {
		t.Errorf("span = %d-%d, want the declaration's 3-3 in types.rs, not the methods' lines in ops.rs", foo.StartLine, foo.EndLine)
	}

	// Coupling should also use the declaring file.
	if report.Coupling == nil {
		t.Fatal("coupling is nil for a Rust tree")
	}
	if len(report.Coupling.Classes) != 1 {
		t.Fatalf("coupling classes = %d, want 1", len(report.Coupling.Classes))
	}
	couplingFoo := report.Coupling.Classes[0]
	if filepath.Base(couplingFoo.FilePath) != "types.rs" {
		t.Errorf("coupling FilePath = %q, want types.rs", couplingFoo.FilePath)
	}

	// Both analyses must agree on the declaring file so that
	// countClasses merges them into one type instead of counting two.
	if couplingFoo.FilePath != foo.FilePath {
		t.Errorf("FilePath mismatch: coupling=%q, cohesion=%q, want both types.rs",
			couplingFoo.FilePath, foo.FilePath)
	}
}

func TestAnalyzeCohesionRustLCOMAloneUsesDeclaringFile(t *testing.T) {
	// The declaring file must be used even without the coupling analysis:
	// --select lcom alone collects the declarations itself.
	dir := writeFiles(t, map[string]string{
		"types.rs": `pub struct Foo { n: u32 }

impl Foo {
    pub fn new() -> Self { Foo { n: 0 } }
}
`,
		"ops.rs": `use crate::types::Foo;

impl Foo {
    pub fn inc(&mut self) { self.n += 1; }
    pub fn get(&self) -> u32 { self.n }
}
`,
	})

	report, err := Analyze([]string{dir}, Options{LCOM: true}, nil)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if report.Coupling != nil {
		t.Fatal("coupling was not selected but is present")
	}
	classes := report.Cohesion.Classes
	if len(classes) != 1 {
		t.Fatalf("got %d classes, want 1 (Foo): %+v", len(classes), classes)
	}
	foo := classes[0]
	if filepath.Base(foo.FilePath) != "types.rs" {
		t.Errorf("FilePath = %q, want types.rs (the declaring file)", foo.FilePath)
	}
	if foo.StartLine != 1 || foo.EndLine != 1 {
		t.Errorf("span = %d-%d, want the declaration's 1-1", foo.StartLine, foo.EndLine)
	}
}

func TestAnalyzeCohesionRustMergesCrossFileMethods(t *testing.T) {
	// When the declaring file holds its own impl block and another file
	// adds more methods, the type must be measured once and reported once
	// under the declaring file, not once per file.
	dir := writeFiles(t, map[string]string{
		"a.rs": `pub struct Foo { n: u32 }

impl Foo {
    pub fn inc(&mut self) { self.n += 1; }
    pub fn get(&self) -> u32 { self.n }
}
`,
		"b.rs": `use crate::a::Foo;

impl Foo {
    pub fn double(&mut self) { self.n *= 2; }
}
`,
	})

	report, err := Analyze([]string{dir}, Options{LCOM: true}, nil)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	classes := report.Cohesion.Classes
	if len(classes) != 1 {
		t.Fatalf("got %d classes, want 1 (Foo measured once): %+v", len(classes), classes)
	}
	foo := classes[0]
	if foo.Name != "Foo" || foo.Language != "Rust" {
		t.Errorf("class = %+v, want Rust Foo", foo)
	}
	if filepath.Base(foo.FilePath) != "a.rs" {
		t.Errorf("FilePath = %q, want a.rs (the declaring file)", foo.FilePath)
	}
	if foo.TotalMethods != 3 {
		t.Errorf("TotalMethods = %d, want 3 (inc, get, double)", foo.TotalMethods)
	}
}

func TestAnalyzeCohesionRustSameNamedTypesStayDistinct(t *testing.T) {
	// Two unrelated Foo types in different files must each keep their own
	// file: an ambiguous bare name is never attributed to the file seen
	// first.
	dir := writeFiles(t, map[string]string{
		"a.rs": `pub struct Foo { n: u32 }

impl Foo {
    pub fn inc(&mut self) { self.n += 1; }
    pub fn get(&self) -> u32 { self.n }
}
`,
		"b.rs": `pub struct Foo { s: String }

impl Foo {
    pub fn push(&mut self, v: String) { self.s.push_str(&v); }
    pub fn len(&self) -> usize { self.s.len() }
}
`,
	})

	report, err := Analyze([]string{dir}, Options{LCOM: true}, nil)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	byFile := map[string]int{}
	for _, class := range report.Cohesion.Classes {
		if class.Language == "Rust" && class.Name == "Foo" {
			byFile[filepath.Base(class.FilePath)]++
		}
	}
	want := map[string]int{"a.rs": 1, "b.rs": 1}
	if !reflect.DeepEqual(byFile, want) {
		t.Errorf("Foo classes by file = %v, want %v", byFile, want)
	}
}

func TestAnalyzeCohesionRustLinksSameNamedForwarder(t *testing.T) {
	// The trait method is_client forwards to the inherent is_client, which
	// describe also calls, so every method is one component (#216).
	dir := writeFiles(t, map[string]string{
		"lib.rs": `
pub struct Conn { client: bool, buf: Vec<u8> }

impl Conn {
    pub fn is_client(&self) -> bool { self.client }
    pub fn len(&self) -> usize { self.buf.len() }
    pub fn describe(&self) -> String { format!("{} {}", self.is_client(), self.len()) }
}

pub trait Transport { fn is_client(&self) -> bool; fn size(&self) -> usize; }

impl Transport for Conn {
    fn is_client(&self) -> bool { self.is_client() }
    fn size(&self) -> usize { self.len() }
}
`,
	})

	report, err := Analyze([]string{dir}, Options{LCOM: true}, nil)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	classes := report.Cohesion.Classes
	if len(classes) != 1 {
		t.Fatalf("got %d classes, want Conn: %+v", len(classes), classes)
	}
	want := [][]string{{"describe", "is_client", "is_client", "len", "size"}}
	if conn := classes[0]; conn.LCOM4 != 1 || !reflect.DeepEqual(conn.MethodGroups, want) {
		t.Errorf("Conn: LCOM4 %d, groups %v; want 1, %v", conn.LCOM4, conn.MethodGroups, want)
	}
}

func TestAnalyzeCohesionJava(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		// The overloads of deposit are linked by the call between them, and
		// describe reads owner by its bare name. The constructor, the
		// static format and the stubs toString and label stay out: label
		// calls only a static method, and hashCode is inherited, not a
		// field.
		"src/main/java/p/Account.java": `package p;

class Account {
  private long balance;
  private final List<String> log = new ArrayList<>();
  private String owner;
  private static int opened;

  Account(String owner) { this.owner = owner; opened++; }

  void deposit(long amount) { deposit(amount, "deposit"); }
  void deposit(long amount, String note) { balance += amount; record(note); }
  private void record(String note) { log.add(note); }
  long balance() { return balance; }

  String owner() { return owner; }
  String describe() { return format(owner) + hashCode(); }

  static String format(String s) { return s.trim(); }
  String label() { return format("account"); }
  public String toString() { return "Account"; }
}
`,
		// A test class is a fixture and stays out.
		"src/test/java/p/AccountTest.java": `package p;

class AccountTest {
  int a, b;
  void x() { a++; }
  void y() { b++; }
}
`,
	})

	report, err := Analyze([]string{dir}, Options{LCOM: true}, nil)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if report.Cohesion == nil {
		t.Fatal("cohesion is nil for a Java tree")
	}
	classes := report.Cohesion.Classes
	if len(classes) != 1 {
		t.Fatalf("got %d classes, want Account: %+v", len(classes), classes)
	}
	account := classes[0]
	if account.Name != "Account" || account.Language != "Java" || account.LCOM4 != 2 || account.TotalMethods != 10 || account.ExcludedMethods != 4 {
		t.Errorf("Account = %+v, want LCOM4 2 over 10 methods with 4 excluded", account)
	}
	wantGroups := [][]string{{"balance", "deposit", "deposit", "record"}, {"describe", "owner"}}
	if !reflect.DeepEqual(account.MethodGroups, wantGroups) {
		t.Errorf("Account groups = %v, want %v", account.MethodGroups, wantGroups)
	}
	if !reflect.DeepEqual(account.InstanceVariables, []string{"balance", "log", "owner"}) {
		t.Errorf("Account instance variables = %v, want balance, log and owner", account.InstanceVariables)
	}
}

func TestAnalyzeCohesionAbsentWithoutSupportedLanguage(t *testing.T) {
	dir := writeFiles(t, map[string]string{"a.cpp": "struct S { int a; void m() { a = 1; } };\n"})
	report, err := Analyze([]string{dir}, Options{LCOM: true, Complexity: true, ComplexityThresholds: testThresholds}, nil)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if report.Cohesion != nil {
		t.Errorf("cohesion = %+v, want none for a C++ tree", report.Cohesion)
	}
	dir = writeFiles(t, map[string]string{"a.go": "package p\n\nfunc F() {}\n"})
	report, err = Analyze([]string{dir}, Options{LCOM: true}, nil)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	if report.Cohesion == nil || report.Cohesion.Summary.TotalClasses != 0 {
		t.Errorf("cohesion = %+v, want an empty result for a Go tree without types", report.Cohesion)
	}
}

func TestAnalyzeCohesionMethodReferenceLinksLikeACall(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		// Setup passes handle as a callback without calling it. The
		// reference connects Setup to handle, and handle is not a field.
		"server.go": `package p

type server struct {
	count int
	name  string
}

func (s *server) Setup()  { register(s.handle) }
func (s *server) handle() { s.count++ }
func (s *server) Name() string { return s.name + "!" }

func register(f func()) {}
`,
	})

	report, err := Analyze([]string{dir}, Options{LCOM: true}, nil)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	classes := report.Cohesion.Classes
	if len(classes) != 1 {
		t.Fatalf("got %d classes, want server: %+v", len(classes), classes)
	}
	server := classes[0]
	if server.LCOM4 != 2 || server.ExcludedMethods != 0 {
		t.Errorf("server: LCOM4 %d, excluded %d; want 2, 0", server.LCOM4, server.ExcludedMethods)
	}
	if !reflect.DeepEqual(server.MethodGroups, [][]string{{"Name"}, {"Setup", "handle"}}) {
		t.Errorf("server groups = %v, want Setup+handle and Name", server.MethodGroups)
	}
	if !reflect.DeepEqual(server.InstanceVariables, []string{"count", "name"}) {
		t.Errorf("server instance variables = %v, want count and name", server.InstanceVariables)
	}
}

func TestAnalyzeCohesionRustFieldNamedLikeAMethod(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		// self.value is the field, not the value() method: read and write
		// share it, while value() reads only cache.
		"lib.rs": `
pub struct Slot { value: u32, cache: u32 }

impl Slot {
    pub fn value(&self) -> u32 { self.cache + 1 }
    pub fn read(&self) -> u32 { self.value + 1 }
    pub fn write(&mut self) { self.value = 1 }
}
`,
	})

	report, err := Analyze([]string{dir}, Options{LCOM: true}, nil)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	classes := report.Cohesion.Classes
	if len(classes) != 1 {
		t.Fatalf("got %d classes, want Slot: %+v", len(classes), classes)
	}
	slot := classes[0]
	if slot.LCOM4 != 2 {
		t.Errorf("Slot LCOM4 = %d, want 2", slot.LCOM4)
	}
	if !reflect.DeepEqual(slot.MethodGroups, [][]string{{"read", "write"}, {"value"}}) {
		t.Errorf("Slot groups = %v, want read+write and value", slot.MethodGroups)
	}
	if !reflect.DeepEqual(slot.InstanceVariables, []string{"cache", "value"}) {
		t.Errorf("Slot instance variables = %v, want cache and value", slot.InstanceVariables)
	}
}

func TestAnalyzeCohesionExcludesAccessors(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		// Toggle and Stop share running. The get and set pair of name and the
		// builder setter of port touch a field no other method uses, so
		// they stay out. Limit is a getter too, but Check also reads limit,
		// and Count calls a sibling, so both stay in.
		"server.go": `package p

type Server struct {
	running bool
	name    string
	port    int
	limit   int
	count   int
}

func (s *Server) Toggle() { s.running = !s.running }
func (s *Server) Stop()   { s.running = false }

func (s *Server) Name() string        { return s.name }
func (s *Server) SetName(name string) { s.name = name }
func (s *Server) WithPort(port int) *Server {
	if port < 0 {
		panic("negative port")
	}
	s.port = port
	return s
}

func (s *Server) Limit() int        { return s.limit }
func (s *Server) Check(n int) bool  { return n < s.limit }
func (s *Server) Count() int        { return s.count }
func (s *Server) Total() int        { return s.Count() * 2 }
`,
		// Every method of a data class is a getter or setter, so it has no
		// cohesion to measure.
		"Point.java": `class Point {
  private int x, y;
  int getX() { return x; }
  void setX(int x) { this.x = x; }
  int getY() { return y; }
}
`,
		"lib.rs": `
pub struct Config { depth: u32, seen: u32, hits: u32 }

impl Config {
    pub fn depth(&self) -> u32 { self.depth }
    pub fn set_depth(&mut self, depth: u32) { self.depth = depth }
    pub fn visit(&mut self) { self.seen += 1; self.hits += 1 }
    pub fn ratio(&self) -> u32 { self.hits / self.seen }
}
`,
	})

	report, err := Analyze([]string{dir}, Options{LCOM: true}, nil)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	byName := map[string]Class{}
	for _, class := range report.Cohesion.Classes {
		byName[class.Name] = class
	}
	if len(byName) != 2 {
		t.Fatalf("got %d classes, want Server and Config: %+v", len(byName), report.Cohesion.Classes)
	}

	server := byName["Server"]
	if server.LCOM4 != 3 || server.TotalMethods != 9 || server.ExcludedMethods != 3 {
		t.Errorf("Server: LCOM4 %d, %d methods, %d excluded; want 3, 9, 3", server.LCOM4, server.TotalMethods, server.ExcludedMethods)
	}
	wantGroups := [][]string{{"Check", "Limit"}, {"Count", "Total"}, {"Stop", "Toggle"}}
	if !reflect.DeepEqual(server.MethodGroups, wantGroups) {
		t.Errorf("Server groups = %v, want %v", server.MethodGroups, wantGroups)
	}
	if want := []string{"count", "limit", "name", "port", "running"}; !reflect.DeepEqual(server.InstanceVariables, want) {
		t.Errorf("Server instance variables = %v, want %v", server.InstanceVariables, want)
	}

	config := byName["Config"]
	if config.LCOM4 != 1 || config.ExcludedMethods != 2 {
		t.Errorf("Config: LCOM4 %d, %d excluded; want 1, 2", config.LCOM4, config.ExcludedMethods)
	}
	if want := []string{"depth", "hits", "seen"}; !reflect.DeepEqual(config.InstanceVariables, want) {
		t.Errorf("Config instance variables = %v, want %v", config.InstanceVariables, want)
	}
}
