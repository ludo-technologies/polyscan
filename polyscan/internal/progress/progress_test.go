package progress

import (
	"bytes"
	"os"
	"path/filepath"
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
