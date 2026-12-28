package tui

import (
	"context"
	"errors"
	"fmt"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/value"

	tea "github.com/charmbracelet/bubbletea"
)

// errAborted is a prompt closed by CTRL+C, which the terminal hands over as a
// key press, not a signal, while a prompt is up.
var errAborted = errors.New("aborted")

// errScriptEnded is a key script that returned with its prompt still open.
var errScriptEnded = errors.New("the key script ended with the prompt still open")

// IsInterrupted reports whether err came from the person stopping at a terminal
// prompt with CTRL+C, or from the prompt being torn down by ctx cancellation.
func IsInterrupted(err error) bool {
	return errors.Is(err, errAborted) || errors.Is(err, tea.ErrProgramKilled) || errors.Is(err, context.Canceled)
}

// Terminal asks on the terminal the run is on.
type Terminal struct {
	// Keys, when set, is where prompts get their key presses instead of the
	// keyboard.
	Keys KeyScript
}

// KeyScript presses the keys of one prompt. screen is what the prompt opens
// showing, and press hands it one key and returns what it then shows: "" once
// it has closed.
type KeyScript func(screen string, press func(tea.KeyMsg) string)

// promptedModel is a prompt's model, which knows when it has closed.
type promptedModel interface {
	tea.Model
	closed() bool
}

// Ask shows q: a picker, or else the prompt model in q's layout. It returns
// what q's judge accepted, or the empty value for a skipped optional question.
func (t Terminal) Ask(ctx context.Context, q ask.Question) (value.Value, error) {
	var model promptedModel = newPromptModel(q)
	if q.Layout == ask.LayoutPicker {
		model = newPathModel(q)
	}
	result, err := t.run(ctx, model)
	if err != nil {
		return value.Value{}, err
	}
	switch final := result.(type) {
	case promptModel:
		return final.answer, final.finished()
	case pathModel:
		return final.answer, final.finished()
	}
	return value.Value{}, fmt.Errorf("unexpected prompt model %T", result)
}

// Say shows message in a card and waits for Enter.
func (t Terminal) Say(ctx context.Context, message, task string) error {
	result, err := t.run(ctx, newSayModel(card{task: task, body: message}))
	if err != nil {
		return err
	}
	return result.(sayModel).finished()
}

// run is where a prompt model gets its key presses.
func (t Terminal) run(ctx context.Context, model promptedModel) (tea.Model, error) {
	if t.Keys == nil {
		return tea.NewProgram(model, tea.WithContext(ctx)).Run()
	}
	return t.Keys.drive(ctx, model)
}

// drive feeds model the script's key presses in-process. The model's commands
// are dropped: they only blink the cursor, read the clipboard and quit.
func (script KeyScript) drive(ctx context.Context, model promptedModel) (tea.Model, error) {
	screen := func() string {
		if model.closed() {
			return ""
		}
		return model.View()
	}
	script(screen(), func(key tea.KeyMsg) string {
		if !model.closed() {
			next, _ := model.Update(key)
			model = next.(promptedModel)
		}
		return screen()
	})
	switch {
	case ctx.Err() != nil:
		return nil, tea.ErrProgramKilled
	case !model.closed():
		return nil, errScriptEnded
	}
	return model, nil
}
