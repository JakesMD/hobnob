package e2e

import (
	"regexp"
	"testing"
)

// secs is how a time reads in an end line.
const secs = `[0-9]+\.[0-9]s`

func (r *Result) streamMatches(t *testing.T, stream, text, pattern string) {
	t.Helper()
	if !regexp.MustCompile(pattern).MatchString(text) {
		t.Errorf("expected %s to match %q\n%s:\n%s", stream, pattern, stream, text)
	}
}

// Mutation: skip the step end line in runner.endRunStep
func TestE2E_Log_StepAndTaskEndWithTheirOwnLines(t *testing.T) {
	// given a task with one run: step, when it succeeds, then the step ends
	// with "task ✓ time" and the task with "task ✓ done after time" (why: a
	// step's end and a task's end must not be confusable)
	// Arrange
	yml := `
		tasks:
		  setup:
		    steps:
		      - run: echo hi
	`

	// Act
	res := Yml(t, yml, "setup")

	// Assert
	res.OK(t)
	res.streamMatches(t, "stdout", res.Stdout, `(?m)^setup │ hi\nsetup ✓ `+secs+`\nsetup ✓ done after `+secs+`\n$`)
}

// Mutation: skip the task end line for a called task in runner.executeTask
func TestE2E_Log_FailureTwoCallsDeepEndsEveryTaskInnermostFirst(t *testing.T) {
	// given a failing step two calls deep, when the run fails, then the step
	// ends with ✗, its time and "cmd: reason", and every task in the chain
	// prints "failed after", innermost first (why: the chain shows how the
	// failure reached the top)
	// Arrange
	yml := `
		tasks:
		  top:
		    steps:
		      - call: mid
		  mid:
		    steps:
		      - call: leaf
		  leaf:
		    steps:
		      - run: exit 3
	`

	// Act
	res := Yml(t, yml, "top")

	// Assert
	res.Fails(t)
	res.streamMatches(t, "stderr", res.Stderr, `^leaf ✗ `+secs+` exit 3: exit status 3\nleaf ✗ failed after `+secs+`\nmid ✗ failed after `+secs+`\ntop ✗ failed after `+secs+`\n$`)
	res.NotOut(t, "done after")
}

// Mutation: log a soft failure with StepFailed in runner.endRunStep
// Mutation: drop the soft count increment in runner.executeSteps
func TestE2E_Log_SoftFailureEndsWithABangAndTheTaskCountsIt(t *testing.T) {
	// given a soft: true step that fails, when the task finishes, then the
	// step ends with "!" and no ✗, and the task's end counts the soft failure
	// (why: a soft failure must not read as a success or a failure)
	// Arrange
	yml := `
		tasks:
		  deploy:
		    steps:
		      - run: exit 1
		        soft: true
		      - run: exit 2
		        soft: true
		      - run: echo after
	`

	// Act
	res := Yml(t, yml, "deploy")

	// Assert
	res.OK(t)
	res.streamMatches(t, "stdout", res.Stdout, `deploy ! `+secs+` exit 1: exit status 1\ndeploy \$ exit 2\ndeploy ! `+secs+` exit 2: exit status 2\n`)
	res.streamMatches(t, "stdout", res.Stdout, `deploy ✓ done after `+secs+` • 2 soft failures\n$`)
	res.NotOut(t, "✗")
}

// Mutation: drop the StepError for an unreported error in runner.executeSteps
func TestE2E_Log_StepErrorWithoutARunEndsTheStepWithTheMessage(t *testing.T) {
	// given a call: to no task, when it runs, then the step ends with ✗ and
	// the message, no time, then the task's end (why: a failure the run
	// can't time must still say what went wrong)
	// Arrange
	yml := `
		tasks:
		  deploy:
		    steps:
		      - call: nope
	`

	// Act
	res := Yml(t, yml, "deploy")

	// Assert
	res.Fails(t)
	res.streamMatches(t, "stderr", res.Stderr, `^deploy ✗ .*nope.*\ndeploy ✗ failed after `+secs+`\n$`)
}

// Mutation: drop the Stopping call in runner.executeTask
// Mutation: print a stopped task's end as "failed" in runner.executeTask
// Mutation: pass a prompt's error on unread in app.terminalError
func TestE2E_Log_InterruptedRunSaysStoppingOnceThenEndsEveryTaskStopped(t *testing.T) {
	// given a called task that is interrupted at a prompt, when the run ends,
	// then the stopping line names the innermost task and every task in the
	// chain ends "stopped", innermost first (why: the log must say the run
	// was stopped, not that it failed)
	// Arrange
	yml := `
		tasks:
		  top:
		    steps:
		      - call: leaf
		  leaf:
		    steps:
		      - get:
		          - NAME:
		              info: Your name
	`

	// Act
	res := Run(t, Case{Yml: yml, Args: []string{"top"}, TTY: true, Interrupt: "NAME"})

	// Assert
	res.Fails(t)
	res.streamMatches(t, "stdout", res.Stdout, `(?m)^top → leaf\nleaf ! stopping, ctrl\+c again to force\n$`)
	res.streamMatches(t, "stderr", res.Stderr, `(?m)^leaf ✗ stopped after `+secs+`\ntop ✗ stopped after `+secs+`\n$`)
}

// Mutation: leave errAborted out of tui.IsInterrupted
func TestE2E_Log_InterruptAtASayMessageEndsTheTaskStopped(t *testing.T) {
	// given a say: step, when the person presses CTRL+C at it,
	// then the task ends "stopped" and nothing after it runs (why: stopping at
	// a message is stopping the run)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - say: Ready?
		      - run: echo after
	`

	// Act
	res := Run(t, Case{Yml: yml, Args: []string{"t"}, TTY: true, Interrupt: interruptSay})

	// Assert
	res.Fails(t)
	res.streamMatches(t, "stderr", res.Stderr, `(?m)^t ✗ stopped after `+secs+`\n$`)
	res.NotOut(t, "$ echo after")
}

// Mutation: skip the "!" line for a failed soft call: in runner.executeSteps
func TestE2E_Log_SoftCallThatFailsEndsTheCallingStepWithABang(t *testing.T) {
	// given a soft: true call: whose callee fails, when executed, then the
	// callee's end lines come first, then the caller's step ends with "!" and
	// the task counts it (why: a soft call failing must not pass silently)
	// Arrange
	yml := `
		tasks:
		  deploy:
		    steps:
		      - call: lint
		        soft: true
		      - run: echo after
		  lint:
		    steps:
		      - run: exit 1
	`

	// Act
	res := Yml(t, yml, "deploy")

	// Assert
	res.OK(t)
	res.streamMatches(t, "stderr", res.Stderr, `lint ✗ failed after `+secs+`\n`)
	res.streamMatches(t, "stdout", res.Stdout, `deploy ! `+secs+` → lint: failed\ndeploy \$ echo after\n`)
	res.streamMatches(t, "stdout", res.Stdout, `deploy ✓ done after `+secs+` • 1 soft failure\n$`)
}
