package runner

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/jakesmd/hobnob/internal/config"
	"github.com/jakesmd/hobnob/internal/eval"
	"github.com/jakesmd/hobnob/internal/literal"
	"github.com/jakesmd/hobnob/internal/runevents"
	"github.com/jakesmd/hobnob/internal/scope"
	"github.com/jakesmd/hobnob/internal/tui"
	"github.com/jakesmd/hobnob/internal/value"
)

// ErrInterrupted is returned (wrapped) when a run: step's command is cut short
// by ctx cancellation (first CTRL+C), so callers can distinguish a graceful
// shutdown from an ordinary command failure.
var ErrInterrupted = errors.New("interrupted")

// reportedError marks an error whose failure has already been written to the
// log, so the caller prints nothing more for it: as a step's ✗ line, or, for
// an interrupt between steps, as the tasks' end lines alone.
type reportedError struct{ err error }

func (e reportedError) Error() string { return e.err.Error() }
func (e reportedError) Unwrap() error { return e.err }

// Reported reports whether err has already been logged by the run.
func Reported(err error) bool {
	var reported reportedError
	return errors.As(err, &reported)
}

// wrapPromptErr classifies the error of a prompt for what: one caused by
// ctx cancellation (the prompt was torn down mid-input, e.g. a SIGTERM
// arriving while a get: step is blocked waiting on the user) becomes
// ErrInterrupted so callers treat it like any other graceful-shutdown exit,
// rather than an ordinary "aborted" prompt failure.
func wrapPromptErr(what string, err error) error {
	if tui.IsInterrupted(err) {
		return fmt.Errorf("%w: %v", ErrInterrupted, err)
	}
	return fmt.Errorf("%s: %w", what, err)
}

// runningStepMu guards runningStepPID. execRun clears the PID before reaping
// the step's process, or right after where it can't hold it unreaped, and
// KillRunningStep reads and signals it under the same lock, so a 2nd CTRL+C
// can't act on a PID the OS has since reused (see setRunningPID /
// clearRunningPID / KillRunningStep in the platform-specific files).
var runningStepMu sync.Mutex
var runningStepPID int

func setRunningPID(pid int) {
	runningStepMu.Lock()
	runningStepPID = pid
	runningStepMu.Unlock()
}

func clearRunningPID() {
	runningStepMu.Lock()
	runningStepPID = 0
	runningStepMu.Unlock()
}

// resolveDirPath returns dir as-is if absolute, else joins it with taskfileDir.
func resolveDirPath(dir, taskfileDir string) string {
	return eval.ResolvePath(dir, taskfileDir)
}

// displayDirPath returns dir relative to invocationDir when dir is invocationDir
// itself or one of its subdirectories, else returns dir unchanged (full path).
func displayDirPath(dir, invocationDir string) string {
	rel, err := filepath.Rel(invocationDir, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return dir
	}
	if rel == "." {
		return "./"
	}
	return "./" + rel
}

// shellMetachars is the set of characters that would need shell quoting if
// argv were ever pasted back into a shell — displayArgv quotes an element
// only when it contains one of these (or is empty/whitespace), so the common
// case reads as a plain command line.
const shellMetachars = " \t\n\"'$`\\|&;<>()*?[]{}!#~"

// displayArgv renders argv as a shell-quoted string for the run: log line —
// display only, argv itself never touches a shell. An element is wrapped in
// value.ShellQuote only when it's empty or holds a character that would
// otherwise be ambiguous, keeping the common line copy-pasteable.
func displayArgv(argv []string) string {
	parts := make([]string, len(argv))
	for i, arg := range argv {
		if arg == "" || strings.ContainsAny(arg, shellMetachars) {
			parts[i] = value.ShellQuote(arg)
		} else {
			parts[i] = arg
		}
	}
	return strings.Join(parts, " ")
}

// writtenArgv is a run: argv as written, before its templates render, for the
// skip line and the error line alike.
func writtenArgv(argv literal.Argv) string {
	return displayArgv(argv.Raw())
}

// execCtx bundles the state threaded through every step-execution function.
// scope is kept separate — a call step swaps in a childScope while
// cfg/task/noPrompts/dir change together as a unit. memo is shared across the
// whole run (one ExecuteTask call), including through call:'s scope swap —
// that's what lets a once: true prologue replay into two sibling sandboxes.
// fileScopes is likewise fixed for the whole run: every module's file scope,
// looked up by Task.Cfg whenever a module task starts.
type execCtx struct {
	ctx        context.Context
	cfg        *config.ConfigFile
	fileScopes scope.FileScopes
	task       string
	noPrompts  bool
	dir        string
	memo       *callMemo
	events     *runevents.Stream
	log        *tui.RunLog
	prompts    Prompts
	softs      *int
}

func resolveTask(taskName string, cfg *config.ConfigFile) (config.Task, *config.ConfigFile, error) {
	task, ok := cfg.Tasks[taskName]
	if !ok {
		return config.Task{}, nil, fmt.Errorf("no task %q", taskName)
	}
	execCfg := cfg
	if task.Cfg != nil {
		execCfg = task.Cfg
	}
	return task, execCfg, nil
}

// CheckTask reports whether cfg has a task taskName, as ExecuteTask would.
func CheckTask(taskName string, cfg *config.ConfigFile) error {
	_, _, err := resolveTask(taskName, cfg)
	return err
}

// ExecuteTask runs taskName using parentDir as the inherited working directory.
// If the task defines a top-level dir:, that overrides parentDir (Priority B).
// For CLI invocations pass invocationDir; call: goes through executeTask.
// This is the entry point for one whole run: it owns the once: memo cache,
// which lives for the lifetime of this call (and everything it recursively
// executes) and no longer, and the jobs its run: steps leave running, which
// get SIGTERM as soon as ctx is cancelled and are stopped before it returns.
// Every event of the run goes to events, ending with its outcome; log is the
// terminal's side of it: output, PTY size and prompt pauses.
func ExecuteTask(ctx context.Context, taskName string, scope *scope.Scope, fileScopes scope.FileScopes, cfg *config.ConfigFile, noPrompts bool, parentDir string, events *runevents.Stream, log *tui.RunLog, prompts Prompts) (err error) {
	defer func() { events.Finish(err, errors.Is(err, ErrInterrupted)) }()
	if _, _, err := resolveTask(taskName, cfg); err != nil {
		return err
	}
	defer stopLeftovers()
	stopTerm := context.AfterFunc(ctx, termLeftovers)
	defer stopTerm()
	stopSay := context.AfterFunc(ctx, events.Stopping)
	defer stopSay()
	return executeTask(execCtx{ctx: ctx, cfg: cfg, fileScopes: fileScopes, noPrompts: noPrompts, dir: parentDir, memo: newCallMemo(), events: events, log: log, prompts: prompts}, taskName, literal.Expr{}, scope)
}

// executeTask is the one task-invocation path, shared by the CLI entry point
// and every call:. It owns the whole sequence — resolve the task and its
// owning file, apply that file's file scope, resolve the working directory,
// evaluate the task's own if:, then run its steps — so no caller can skip a
// part of it. callDirTmpl is a call: step's own dir: (zero for none), resolved
// against the caller's taskfile dir; the priority chain is call-site dir:
// (Priority A) > task dir: (B) > inherited execState.dir (C). It runs within
// an already-established execCtx, carrying its memo forward, so a once:
// task's memoized results survive the sandbox swap at a call: boundary.
func executeTask(execState execCtx, taskName string, callDirTmpl literal.Expr, scope *scope.Scope) error {
	task, execCfg, err := resolveTask(taskName, execState.cfg)
	if err != nil {
		return err
	}
	if task.Cfg != nil {
		execState.fileScopes.Apply(scope, task.Cfg)
	}
	defer execState.events.Enter(taskName, taskLabel(task.Info, scope))()
	began := time.Now()
	softs := 0
	skipped, err := runTask(execState, task, execCfg, taskName, callDirTmpl, scope, &softs)
	switch {
	case err == nil && !skipped:
		execState.events.TaskDone(taskName, time.Since(began), softs)
	case err != nil:
		if !Reported(err) {
			execState.events.StepError(taskName, false, err.Error())
		}
		stopped := errors.Is(err, ErrInterrupted)
		if stopped {
			execState.events.Stopping()
		}
		execState.events.TaskFailed(taskName, time.Since(began), stopped)
		return reportedError{err}
	}
	return nil
}

// taskLabel is info with its variables filled in from scope and secrets
// masked, or info as written when a variable it names is unset.
func taskLabel(info string, scope *scope.Scope) string {
	filled, err := eval.EvalTemplate(info, scope.Vars())
	// text/template renders an unset variable as "<no value>" rather than failing.
	if err != nil || strings.Count(filled, "<no value>") > strings.Count(info, "<no value>") {
		return info
	}
	return scope.Mask(filled)
}

// runTask does everything executeTask does after applying the file scope,
// except end the task in the log;
// skipped is true when the task's own if: was false.
func runTask(execState execCtx, task config.Task, execCfg *config.ConfigFile, taskName string, callDirTmpl literal.Expr, scope *scope.Scope, softs *int) (skipped bool, err error) {
	currentDir := execState.dir
	switch {
	case !callDirTmpl.IsZero():
		resolved, err := callDirTmpl.Text(scope.Vars())
		if err != nil {
			return false, fmt.Errorf("dir: %w", err)
		}
		currentDir = resolveDirPath(resolved, execState.cfg.TaskfileDir)
	case !task.Dir.IsZero():
		resolved, err := task.Dir.Text(scope.Vars())
		if err != nil {
			return false, fmt.Errorf("dir: %w", err)
		}
		currentDir = resolveDirPath(resolved, execCfg.TaskfileDir)
	}
	if task.IfExpr != "" {
		ok, err := eval.EvalCondition(execState.ctx, task.IfExpr, scope.Vars(), currentDir)
		if err != nil {
			return false, fmt.Errorf("if %s: %w", task.IfExpr, err)
		}
		if !ok {
			execState.events.TaskSkipped(taskName)
			return true, nil
		}
	}
	return false, executeSteps(execCtx{ctx: execState.ctx, cfg: execCfg, fileScopes: execState.fileScopes, task: taskName, noPrompts: execState.noPrompts, dir: currentDir, memo: execState.memo, events: execState.events, log: execState.log, prompts: execState.prompts, softs: softs}, task.Steps, scope)
}

// stepMessage is what a step that can't start reports: the step as written,
// then why.
func stepMessage(step config.Step, err error) string {
	var written string
	switch step.Kind {
	case config.KindRun:
		written = step.Command.String()
		if !step.Argv.IsZero() {
			written = writtenArgv(step.Argv)
		}
	case config.KindCall:
		written = step.CallTarget
	}
	if written == "" {
		return err.Error()
	}
	return written + ": " + err.Error()
}

func execStep(execState execCtx, step config.Step, scope *scope.Scope) error {
	switch step.Kind {
	case config.KindRun:
		return execRun(execState, step, scope)
	case config.KindSet:
		return execSet(step, scope)
	case config.KindCall:
		return execCall(execState, step, scope)
	case config.KindFor:
		return execFor(execState, step, scope)
	case config.KindGet:
		return execGet(execState, step, scope)
	case config.KindSay:
		return execSay(execState, step, scope)
	}
	return nil
}

func executeSteps(execState execCtx, steps []config.Step, scope *scope.Scope) error {
	for _, step := range steps {
		if execState.ctx.Err() != nil {
			return reportedError{fmt.Errorf("%w: %v", ErrInterrupted, execState.ctx.Err())}
		}
		var err error
		if step.IfExpr != "" {
			var ok bool
			ok, err = eval.EvalCondition(execState.ctx, step.IfExpr, scope.Vars(), execState.dir)
			if err != nil {
				err = fmt.Errorf("if %s: %w", step.IfExpr, err)
			} else if !ok {
				switch step.Kind {
				case config.KindRun:
					execState.events.StepSkipped(execState.task, skippedRunText(step, scope))
				case config.KindCall:
					execState.events.StepSkipped(execState.task, step.CallTarget)
				}
				continue
			}
		}

		began := time.Now()
		if err == nil {
			err = execStep(execState, step, scope)
		}
		if err == nil {
			continue
		}
		soft := step.Soft && !errors.Is(err, ErrInterrupted)
		if soft && step.Kind == config.KindCall && Reported(err) {
			execState.events.StepSoftFailed(execState.task, time.Since(began), "→ "+step.CallTarget, "failed")
		}
		if !Reported(err) {
			execState.events.StepError(execState.task, soft, stepMessage(step, err))
			err = reportedError{err}
		}
		// Only the kinds that take soft: can have it set (config.stepKinds).
		if !soft {
			return err
		}
		*execState.softs++
	}
	return nil
}
