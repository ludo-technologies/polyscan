package progress

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestStartShowsNothingOffATerminal(t *testing.T) {
	file, err := os.Create(filepath.Join(t.TempDir(), "stderr"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if r := Start(file); r != nil {
		t.Error("Start on a regular file returned a Reporter")
	}
	var buffer bytes.Buffer
	r := Start(&buffer)
	if r != nil {
		t.Fatal("Start on a buffer returned a Reporter")
	}
	// A nil Reporter accepts every call.
	r.Stage("Analyzing files", 3)
	r.Advance()
	r.Stop()
	if buffer.Len() != 0 {
		t.Errorf("wrote %q", buffer.String())
	}
}

func TestLine(t *testing.T) {
	r := newReporter(&bytes.Buffer{})
	if got := r.line(time.Second); got != "" {
		t.Errorf("line before the first stage = %q", got)
	}
	r.Stage("Analyzing files", 3)
	r.Advance()
	r.Advance()
	if got, want := r.line(12*time.Second), "Analyzing files 2/3 (12s)"; got != want {
		t.Errorf("line = %q, want %q", got, want)
	}
	// A new stage starts its own count, and a stage without a total has none.
	r.Stage("Detecting clones", 0)
	r.Advance()
	if got, want := r.line(90*time.Second), "Detecting clones (90s)"; got != want {
		t.Errorf("line = %q, want %q", got, want)
	}
}

func TestDrawReplacesTheLine(t *testing.T) {
	var buffer bytes.Buffer
	r := newReporter(&buffer)
	r.draw("")
	if buffer.Len() != 0 {
		t.Errorf("erasing an empty screen wrote %q", buffer.String())
	}
	r.draw("Analyzing files")
	r.draw("Clones")
	r.draw("")
	want := "\rAnalyzing files" + "\rClones         " + "\r      \r"
	if got := buffer.String(); got != want {
		t.Errorf("drew %q, want %q", got, want)
	}
}

func TestStopErasesTheLine(t *testing.T) {
	var buffer bytes.Buffer
	r := newReporter(&buffer)
	go r.run()
	r.Stage("Analyzing files", 0)
	time.Sleep(3 * interval)
	r.Stop()
	got := buffer.String()
	if !bytes.HasPrefix(buffer.Bytes(), []byte("\rAnalyzing files (0s)")) {
		t.Errorf("drew %q", got)
	}
	if want := "\r                    \r"; !bytes.HasSuffix(buffer.Bytes(), []byte(want)) {
		t.Errorf("drew %q, want it to end with %q", got, want)
	}
}

func TestVerboseLogsStagesAndLines(t *testing.T) {
	var buffer bytes.Buffer
	r := Verbose(&buffer)
	if !r.IsVerbose() {
		t.Fatal("Verbose returned a Reporter that is not verbose")
	}
	r.Stage("Finding source files", 0)
	r.Logf("collected %s", "main.go")
	r.Stage("Analyzing files", 2)
	r.Advance()
	r.Time("complexity")()
	r.Advance()
	r.Stop()
	// Stopping twice does not log the last stage again.
	r.Stop()

	lines := strings.Split(strings.TrimSuffix(buffer.String(), "\n"), "\n")
	want := []string{"collected main.go", "Finding source files: ", "complexity: ", "Analyzing files: "}
	if len(lines) != len(want) {
		t.Fatalf("logged %q, want %d lines", buffer.String(), len(want))
	}
	for i, prefix := range want {
		if !strings.HasPrefix(lines[i], prefix) {
			t.Errorf("line %d is %q, want it to start with %q", i, lines[i], prefix)
		}
	}
	// A stage is logged with the time it took.
	if _, err := time.ParseDuration(strings.TrimPrefix(lines[1], "Finding source files: ")); err != nil {
		t.Errorf("stage line %q does not end in a duration: %v", lines[1], err)
	}
	if strings.Contains(buffer.String(), "\r") {
		t.Errorf("verbose log redraws a line: %q", buffer.String())
	}
}

func TestLeftOutLogsAPathOnce(t *testing.T) {
	var buffer bytes.Buffer
	r := Verbose(&buffer)
	r.LeftOut("node_modules", "directory skipped by default")
	r.LeftOut("app.test.ts", "test file")
	r.LeftOut("node_modules", "matches an exclude pattern")
	want := "left out node_modules: directory skipped by default\nleft out app.test.ts: test file\n"
	if got := buffer.String(); got != want {
		t.Errorf("log = %q, want %q", got, want)
	}
}

func TestOnlyAVerboseReporterLogs(t *testing.T) {
	var buffer bytes.Buffer
	for _, r := range []*Reporter{nil, newReporter(&buffer)} {
		if r.IsVerbose() {
			t.Error("a Reporter that was not made verbose reports that it is")
		}
		r.Logf("collected %s", "main.go")
		r.LeftOut("vendor", "directory skipped by default")
		r.Time("complexity")()
	}
	if buffer.Len() != 0 {
		t.Errorf("wrote %q", buffer.String())
	}
}
