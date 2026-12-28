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

// Terminal asks on the terminal the run is on.
type Terminal struct{}

// Ask shows q: a picker when it has path rules, else the prompt model, which is
// a menu when q has options and a text box when it has none. It returns what
// q's judge accepted, or the empty value for a skipped optional question.
func (t Terminal) Ask(ctx context.Context, q ask.Question) (value.Value, error) {
	var model tea.Model = newPromptModel(q)
	if q.Path != nil {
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
func (Terminal) run(ctx context.Context, model tea.Model) (tea.Model, error) {
	return tea.NewProgram(model, tea.WithContext(ctx)).Run()
}
