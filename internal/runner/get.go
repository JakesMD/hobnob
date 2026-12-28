package runner

import (
	"errors"
	"fmt"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/config"
	"github.com/jakesmd/hobnob/internal/getentry"
	"github.com/jakesmd/hobnob/internal/scope"
	"github.com/jakesmd/hobnob/internal/tui"
	"github.com/jakesmd/hobnob/internal/value"
)

func execGet(execState execCtx, step config.Step, scope *scope.Scope) error {
	for _, getEntry := range step.GetEntries {
		if err := execGetEntry(execState, getEntry, scope); err != nil {
			if errors.Is(err, ErrInterrupted) || tui.IsInterrupted(err) {
				return err
			}
			return fmt.Errorf("get %s: %w", getEntry.VarName, err)
		}
	}
	return nil
}

func execGetEntry(execState execCtx, getEntry config.GetEntry, scope *scope.Scope) error {
	judge := getentry.New(execState.ctx, getEntry, scope, execState.noPrompts)
	if existing, exists := scope.Vars()[getEntry.VarName]; exists {
		return acceptPreset(execState, judge, getEntry, scope, existing)
	}
	if getEntry.IsPath() {
		if execState.noPrompts {
			return getPathFromNoPrompts(execState, judge, getEntry, scope)
		}
		return getPathInteractive(execState, judge, getEntry, scope)
	}
	if execState.noPrompts {
		verdict, err := judge.Default()
		if err != nil {
			return err
		}
		return takeVerdict(execState, getEntry, scope, verdict, "default")
	}
	question, unasked, err := judge.Question()
	if err != nil {
		return err
	}
	if unasked {
		setNoAnswer(execState, getEntry, scope)
		return nil
	}
	return askQuestion(execState, getEntry, scope, question)
}

func askQuestion(execState execCtx, getEntry config.GetEntry, scope *scope.Scope, question ask.Question) error {
	question.Task = execState.task
	resume := execState.log.Pause()
	val, err := execState.prompts.Ask(execState.ctx, question)
	resume()
	if err != nil {
		return wrapPromptErr("get "+getEntry.VarName, err)
	}
	scope.Set(getEntry.VarName, val, getEntry.Secret)
	logVar(execState, getEntry, scope, "")
	return nil
}

// acceptPreset takes a value already in scope. Setting it claims it, so a
// later module vars: default can't swap it out from under the task. A
// relative path from the command line or the shell is relative to where
// hobnob was run, and the variable line says where such a value came from.
func acceptPreset(execState execCtx, judge getentry.Judge, getEntry config.GetEntry, scope *scope.Scope, val value.Value) error {
	source := ""
	base := execState.dir
	if scope.FromInvocation(getEntry.VarName) {
		source = getSource(scope, getEntry.VarName)
		base = scope.InvocationDir()
	}
	if getEntry.IsPath() {
		return acceptPath(execState, judge, getEntry, scope, val, base, source)
	}
	verdict, err := judge.Preset(val)
	if err != nil {
		return err
	}
	return takeVerdict(execState, getEntry, scope, verdict, source)
}

// takeVerdict sets and logs a value nobody typed at a prompt, or fails with
// the judge's refusal of it.
func takeVerdict(execState execCtx, getEntry config.GetEntry, scope *scope.Scope, verdict ask.Verdict, source string) error {
	switch {
	case verdict.Refusal != "":
		return errors.New(verdict.Refusal)
	case verdict.Skipped:
		source = ""
	}
	scope.Set(getEntry.VarName, verdict.Value, getEntry.Secret)
	logVar(execState, getEntry, scope, source)
	return nil
}

// setNoAnswer leaves an optional entry empty.
func setNoAnswer(execState execCtx, getEntry config.GetEntry, scope *scope.Scope) {
	empty := value.Str("")
	if getEntry.Multi {
		empty = value.Of([]any{})
	}
	scope.Set(getEntry.VarName, empty, getEntry.Secret)
	logVar(execState, getEntry, scope, "")
}

// getSource says where a value already in scope came from, for the note on
// its variable line.
func getSource(scope *scope.Scope, name string) string {
	switch {
	case scope.FromCLI(name):
		return "from the command line"
	case scope.FromEnv(name):
		return "from the environment"
	}
	return ""
}

// logVar logs the value a get: entry ended up with, or that an optional
// entry got none.
func logVar(execState execCtx, getEntry config.GetEntry, scope *scope.Scope, source string) {
	val := scope.Vars()[getEntry.VarName]
	if getEntry.Optional && (val.IsEmpty() || emptyList(val)) {
		execState.events.VarSkipped(execState.task, getEntry.VarName)
		return
	}
	execState.events.Var(execState.task, getEntry.VarName, scope.Display(getEntry.VarName), source)
}
