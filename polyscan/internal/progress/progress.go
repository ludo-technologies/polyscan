// Package progress shows what a running analysis is doing on one line of an
// interactive terminal.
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
// A nil Reporter shows nothing, so a caller passes it on without checking.
type Reporter struct {
	w        io.Writer
	start    time.Time
	stop     chan struct{}
	finished chan struct{}

	mu    sync.Mutex
	stage string
	done  int
	total int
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
	r.stage, r.done, r.total = name, 0, total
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

// Stop erases the line and ends the redraws.
func (r *Reporter) Stop() {
	if r == nil {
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
