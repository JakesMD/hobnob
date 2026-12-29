package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/browser"
	"github.com/jakesmd/hobnob/internal/runner"
	"github.com/jakesmd/hobnob/internal/tui"
	"github.com/jakesmd/hobnob/internal/value"
)

// terminalAdapter is a terminal run's prompts: it takes the run log's status
// line down while one is up.
type terminalAdapter struct {
	log     *tui.RunLog
	prompts runner.Prompts
}

func (a terminalAdapter) Ask(ctx context.Context, q ask.Question) (value.Value, error) {
	defer a.log.Pause()()
	answer, err := a.prompts.Ask(ctx, q)
	return answer, terminalError(err)
}

func (a terminalAdapter) Say(ctx context.Context, message, task string) error {
	defer a.log.Pause()()
	return terminalError(a.prompts.Say(ctx, message, task))
}

// browserAdapter is a --browser run's prompts, which the page shows.
type browserAdapter struct{ server *browser.Server }

func (a browserAdapter) Ask(ctx context.Context, q ask.Question) (value.Value, error) {
	answer, err := a.server.PromptAsk(ctx, q)
	return answer, browserError(err)
}

func (a browserAdapter) Say(ctx context.Context, message, task string) error {
	return browserError(a.server.PromptSay(ctx, message, task))
}

// terminalError is a terminal prompt's error as the runner reads it.
func terminalError(err error) error {
	if tui.IsInterrupted(err) {
		return interrupted(err)
	}
	return err
}

// browserError is a page prompt's error as the runner reads it: the page has no
// keys of its own to stop a run with, only the run's context.
func browserError(err error) error {
	if errors.Is(err, context.Canceled) {
		return interrupted(err)
	}
	return err
}

func interrupted(err error) error { return fmt.Errorf("%w: %v", runner.ErrInterrupted, err) }
