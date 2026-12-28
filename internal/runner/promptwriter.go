package runner

import (
	"bytes"
	"io"

	"github.com/jakesmd/hobnob/internal/runevents"
)

// promptWriter keeps a --quiet step's output in held but shows a trailing
// partial line (a prompt with no newline) through shown as it arrives, so
// read, sudo and [y/N] don't look hung. Whole lines stay hidden.
type promptWriter struct {
	held  io.Writer
	shown runevents.OutputWriter

	open bool // a partial line is showing
}

func (w *promptWriter) Write(p []byte) (int, error) {
	n, err := w.held.Write(p)
	tail := p
	if end := bytes.LastIndexByte(p, '\n'); end >= 0 {
		if w.open {
			w.shown.Flush()
			w.open = false
		}
		tail = p[end+1:]
	}
	if len(tail) > 0 {
		w.shown.Write(tail)
		w.open = true
	}
	return n, err
}
