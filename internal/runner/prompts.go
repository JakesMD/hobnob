package runner

import (
	"context"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/runevents"
	"github.com/jakesmd/hobnob/internal/value"
)

// Prompts puts a run's questions to the person. Both methods return
// ErrInterrupted (wrapped) when the person stops the run at the prompt.
type Prompts interface {
	// Ask puts a text, menu or path question and returns the value its judge
	// accepted, or the empty value for a skipped optional entry.
	Ask(ctx context.Context, question ask.Question) (value.Value, error)
	// Say shows a say: step's message and waits for the person to go on.
	Say(ctx context.Context, message, task string) error
}

// Log is the front end's side of a run's commands: where their output goes,
// and the screen it is watched on.
type Log interface {
	// Output returns the writers for one command of task.
	Output(task string) (stdout, stderr runevents.OutputWriter)
	// Quiet reports whether a command's output is held back.
	Quiet() bool
	// PTYSize is the size of the PTY for a command of task; ok is false when
	// nobody watches.
	PTYSize(task string) (cols, rows int, ok bool)
	// OnResize calls fn whenever the watched screen is resized, until stop.
	OnResize(fn func()) (stop func())
}
