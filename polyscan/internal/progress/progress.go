// Package progress shows what a running analysis is doing: on one line of an
// interactive terminal, or in verbose mode as a log of its stages.
package progress

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"
)

// interval is the time between two redraws of the line.
const interval = 100 * time.Millisecond

// Reporter keeps one status line up to date: the current stage, the number
// of finished steps when the stage counts them, and the time since the start.
// A verbose Reporter writes lines instead: one for each stage as it ends,
// with the time it took, and the ones given to Logf.
// A nil Reporter shows nothing, so a caller passes it on without checking.
type Reporter struct {
	w        io.Writer
	start    time.Time
	stop     chan struct{}
	finished chan struct{}
	// verbose is set once, before the Reporter is shared.
	verbose bool

	mu         sync.Mutex
	stage      string
	stageStart time.Time
	done       int
	total      int
	// leftOut holds the paths given to LeftOut.
	leftOut map[string]bool
	// shown is the line on screen. Only the redraw goroutine reads it.
	shown string
}

// Start returns a Reporter that redraws its line on w until Stop, or nil
// when w is not a terminal. Nothing else may write to w in between.
func Start(w io.Writer) *Reporter {
	if !isTerminal(w) {
		return nil
	}
	r := newReporter(w)
	go r.run()
	return r
}

// Verbose returns a Reporter that logs to w: the time each stage took when
// the stage ends, and every line given to Logf. It redraws nothing, so w
// does not have to be a terminal.
func Verbose(w io.Writer) *Reporter {
	return &Reporter{w: w, start: time.Now(), verbose: true, leftOut: map[string]bool{}}
}

func newReporter(w io.Writer) *Reporter {
	return &Reporter{w: w, start: time.Now(), stop: make(chan struct{}), finished: make(chan struct{})}
}

// isTerminal reports whether w is a character device. A pipe and a regular
// file are not. The null device is one, and discards the line.
func isTerminal(w io.Writer) bool {
	file, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// Stage names what the run does from now on. A total above zero makes the
// line count the steps that Advance reports.
func (r *Reporter) Stage(name string, total int) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.endStage()
	r.stage, r.done, r.total = name, 0, total
	r.stageStart = time.Now()
}

// endStage logs the time the current stage took, in verbose mode. The
// caller holds mu.
func (r *Reporter) endStage() {
	if r.verbose && r.stage != "" {
		fmt.Fprintf(r.w, "%s: %s\n", r.stage, elapsed(r.stageStart))
	}
	r.stage = ""
}

// elapsed is the time since start as the log prints it.
func elapsed(start time.Time) time.Duration {
	return time.Since(start).Round(time.Millisecond)
}

// IsVerbose reports whether the Reporter logs lines, so a caller can skip
// work that only serves the log.
func (r *Reporter) IsVerbose() bool {
	return r != nil && r.verbose
}

// Logf writes one line in verbose mode, and nothing otherwise.
func (r *Reporter) Logf(format string, args ...any) {
	if !r.IsVerbose() {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	fmt.Fprintf(r.w, format+"\n", args...)
}

// LeftOut logs, in verbose mode, that the run leaves out the file or
// directory at path, and why. Only the first reason for a path is logged:
// JavaScript/TypeScript files are collected in a walk of their own, which
// can skip the same directories as the walk for the other languages.
func (r *Reporter) LeftOut(path, reason string) {
	if !r.IsVerbose() {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.leftOut[path] {
		return
	}
	r.leftOut[path] = true
	fmt.Fprintf(r.w, "left out %s: %s\n", path, reason)
}

// Time starts timing a step that runs beside others, such as one of several
// analyses of a stage. The function it returns ends the step and, in verbose
// mode, logs the time it took under name.
func (r *Reporter) Time(name string) func() {
	if !r.IsVerbose() {
		return func() {}
	}
	start := time.Now()
	return func() { r.Logf("%s: %s", name, elapsed(start)) }
}

// Advance reports one finished step of the current stage.
func (r *Reporter) Advance() {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.done++
}

// Stop erases the line and ends the redraws. A verbose Reporter logs the
// time of its last stage.
func (r *Reporter) Stop() {
	if r == nil {
		return
	}
	if r.verbose {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.endStage()
		return
	}
	close(r.stop)
	<-r.finished
}

func (r *Reporter) run() {
	defer close(r.finished)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-r.stop:
			r.draw("")
			return
		case now := <-ticker.C:
			r.draw(r.line(now.Sub(r.start)))
		}
	}
}

// line returns the status line after elapsed, or nothing before the first
// stage.
func (r *Reporter) line(elapsed time.Duration) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.stage == "" {
		return ""
	}
	line := r.stage
	if r.total > 0 {
		line += fmt.Sprintf(" %d/%d", r.done, r.total)
	}
	return fmt.Sprintf("%s (%ds)", line, int(elapsed.Seconds()))
}

// draw replaces the line on screen with line. It pads with spaces instead of
// sending an erase sequence, which not every terminal understands.
func (r *Reporter) draw(line string) {
	if line == r.shown {
		return
	}
	padding := strings.Repeat(" ", max(len(r.shown)-len(line), 0))
	if line == "" {
		// Leave the cursor at the start of the erased line.
		padding += "\r"
	}
	fmt.Fprintf(r.w, "\r%s%s", line, padding)
	r.shown = line
}
