package app

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/browser"
	"github.com/jakesmd/hobnob/internal/runevents"
	"github.com/jakesmd/hobnob/internal/runner"
	"github.com/jakesmd/hobnob/internal/termsim"
	"github.com/jakesmd/hobnob/internal/tui"
	"github.com/jakesmd/hobnob/internal/value"
)

// failingPrompts ends every prompt with err.
type failingPrompts struct{ err error }

func (f failingPrompts) Ask(context.Context, ask.Question) (value.Value, error) {
	return value.Value{}, f.err
}

func (f failingPrompts) Say(context.Context, string, string) error { return f.err }

func TestTerminalAdapterReadsAKilledPromptAsAnInterruption(t *testing.T) {
	// given a terminal prompt that bubbletea killed or one that failed some
	// other way, when the adapter asks or says, then only the killed one is the
	// runner's interruption (why: the runner knows nothing of bubbletea)
	broken := errors.New("no terminal")
	tests := []struct {
		name        string
		err         error
		interrupted bool
	}{
		{"killed", tea.ErrProgramKilled, true},
		{"context cancelled", context.Canceled, true},
		{"another failure", broken, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Arrange
			adapter := terminalAdapter{tui.NewRunLog(nil, nil), failingPrompts{test.err}}

			// Act
			_, askErr := adapter.Ask(context.Background(), ask.Question{})
			sayErr := adapter.Say(context.Background(), "hello", "t")

			// Assert
			for _, err := range []error{askErr, sayErr} {
				if errors.Is(err, runner.ErrInterrupted) != test.interrupted {
					t.Errorf("err = %v, want interrupted %v", err, test.interrupted)
				}
			}
		})
	}
}

func TestBrowserAdapterReadsACancelledPromptAsAnInterruption(t *testing.T) {
	// given a page prompt, when the run is cancelled while it is up, then the
	// adapter asks and says with the runner's interruption (why: cancelling
	// must end the run the same way in both front ends)
	// Arrange
	server, err := browser.Listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	adapter := browserAdapter{server}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// Act
	_, askErr := adapter.Ask(ctx, ask.Question{Layout: ask.LayoutTextBox})
	sayErr := adapter.Say(ctx, "hello", "t")

	// Assert
	for _, err := range []error{askErr, sayErr} {
		if !errors.Is(err, runner.ErrInterrupted) {
			t.Errorf("err = %v, want interrupted", err)
		}
	}
}

// peekingPrompts looks at the terminal while each prompt is up.
type peekingPrompts struct{ peek func() }

func (p peekingPrompts) Ask(context.Context, ask.Question) (value.Value, error) {
	p.peek()
	return value.Value{}, nil
}

func (p peekingPrompts) Say(context.Context, string, string) error {
	p.peek()
	return nil
}

// Mutation: leave the status line up while a prompt is open (drop the Pause in app.terminalAdapter.Ask)
func TestTerminalAdapterTakesTheStatusLineDownWhileAPromptIsUp(t *testing.T) {
	// given a watched run with its status line drawn, when a prompt is up, then
	// the line is gone, and it is back afterwards (why: the prompt owns the
	// bottom of the terminal)
	// Arrange
	var out bytes.Buffer
	log := tui.NewRunLog(&out, &out)
	log.Watch(&tui.Screen{
		Size:     func() (int, int) { return 40, 24 },
		OnResize: func(func()) func() { return func() {} },
	})
	events := runevents.New(log)
	events.Enter("t", "")
	defer events.Finish(nil, false)
	shown := func() string { return strings.Join(termsim.Render(out.String()), "\n") }
	var during []string
	adapter := terminalAdapter{log, peekingPrompts{func() { during = append(during, shown()) }}}

	// Act
	_, askErr := adapter.Ask(context.Background(), ask.Question{})
	sayErr := adapter.Say(context.Background(), "hello", "t")

	// Assert
	if askErr != nil || sayErr != nil {
		t.Fatalf("errors: %v, %v", askErr, sayErr)
	}
	for _, screen := range during {
		if strings.Contains(screen, "total") {
			t.Errorf("status line under an open prompt:\n%s", screen)
		}
	}
	if len(during) != 2 || !strings.Contains(shown(), "total") {
		t.Errorf("prompts seen %d, screen after:\n%s", len(during), shown())
	}
}
