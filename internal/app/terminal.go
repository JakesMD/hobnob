package app

import (
	"cmp"
	"context"
	"os"
	"slices"

	"github.com/jakesmd/hobnob/internal/cli"
	"github.com/jakesmd/hobnob/internal/config"
	"github.com/jakesmd/hobnob/internal/runevents"
	"github.com/jakesmd/hobnob/internal/runner"
	"github.com/jakesmd/hobnob/internal/tui"
)

// terminalFrontEnd prints the run on the terminal and asks on the keyboard.
type terminalFrontEnd struct {
	app   *App
	quiet bool
}

func (t *terminalFrontEnd) AlwaysPicks() bool { return false }

func (t *terminalFrontEnd) CanPick(noPrompts bool) bool {
	return !noPrompts && t.app.IsTerminal()
}

func (t *terminalFrontEnd) Pick(ctx context.Context, tasks []tui.TaskItem, showUsage bool) (string, bool, error) {
	if showUsage {
		cli.PrintUsage(os.Stdout, t.app.Version)
	}
	tasks = slices.SortedFunc(slices.Values(tasks), func(a, b tui.TaskItem) int { return cmp.Compare(a.Name, b.Name) })
	name, err := t.app.SelectTask(ctx, tasks)
	return name, err == nil, err
}

func (t *terminalFrontEnd) Begin(ctx context.Context, _ *config.ConfigFile, _ string, _ bool) (frontRun, error) {
	log := t.app.newRunLog(t.quiet)
	return frontRun{
		Ctx:     ctx,
		Events:  runevents.New(log),
		Log:     log,
		Prompts: runner.TerminalPrompts(),
		Done:    func(context.Context) bool { return false },
	}, nil
}

func (t *terminalFrontEnd) Close() {}

// newRunLog is the run's log on this terminal, quiet if asked.
func (a *App) newRunLog(quiet bool) *tui.RunLog {
	log := tui.NewRunLog(os.Stdout, os.Stderr)
	log.SetQuiet(quiet)
	if a.Screen != nil {
		log.Watch(a.Screen())
	}
	return log
}
