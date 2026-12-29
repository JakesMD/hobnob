package e2e

import (
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jakesmd/hobnob/internal/browser"
)

const waitForGo = `while [ ! -e go ]; do :; done`

// Mutation: bind browser.Listen to all interfaces instead of 127.0.0.1
func TestE2E_Browser_TaskWithoutPromptsEndsOnDone(t *testing.T) {
	// given a task with no prompts, when it runs with --browser, then the page is
	// opened on 127.0.0.1 and ends on Done with the task and its duration,
	// the URL is printed and the exit code is 0 (why: browser mode is the
	// same run behind a page)
	// Arrange
	yml := `
		tasks:
		  deploy:
		    info: Deploy the app
		    steps:
		      - run: echo hello
	`
	var done browser.Snapshot
	var address string
	c := Case{Yml: yml, Args: []string{"--browser", "deploy"}, Browser: func(b *Browser) {
		address = b.Address()
		done = b.Open().Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "http://127.0.0.1:", "deploy │ hello")
	if res.URL != "http://"+address+"/?token="+strings.SplitN(res.URL, "token=", 2)[1] {
		t.Errorf("URL %q is not on %s", res.URL, address)
	}
	if done.Task.Name != "deploy" || done.Task.Info != "Deploy the app" || done.Result.Outcome != browser.OutcomeDone || done.Result.DurationMS < 0 {
		t.Errorf("done snapshot = %+v", done)
	}
}

// Mutation: drop the server.AwaitDelivery call from browserFrontEnd.Done (named task)
func TestE2E_Browser_PageOpenedAfterTheRunEndedStillGetsTheOutcome(t *testing.T) {
	// given a run that ended before any page connected, when a page opens
	// late, then it gets Done and the run only returns after that (why: a
	// slow browser must not miss how the run went)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: touch ran
	`
	var done browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		b.WaitLate("ran")
		done = b.Open().Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	if done.Result == nil || done.Result.Outcome != browser.OutcomeDone {
		t.Errorf("late page saw %+v", done)
	}
}

func TestE2E_Browser_FileFlagRunsTheNamedTaskfile(t *testing.T) {
	// given --file beside --browser, when run, then that taskfile's task runs
	// (why: --browser combines with --file)
	// Arrange
	c := Case{
		Files:    Files{"other.yml": "tasks:\n  t:\n    steps:\n      - run: echo from-other\n"},
		Args:     []string{"--file", "other.yml", "--browser", "t"},
		Discover: true,
		Browser:  func(b *Browser) { b.Open().Screen(browser.ScreenDone) },
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "t │ from-other")
}

// Mutation: label a task by its name even when it has an info: in browser.label
// Mutation: never mark a rail entry done in browser.state.TaskLeft
func TestE2E_Browser_ProgressShowsTheLabelTheLastLineAndTheRail(t *testing.T) {
	// given a task that calls another, when it runs, then the page shows the
	// innermost task's info (its name without one), the last output line and
	// a rail with a setup entry per task entered, ticked as each finishes
	// (why: the person watches setup progress, never the commands)
	// Arrange
	yml := `
		tasks:
		  top:
		    info: Set up the laptop
		    steps:
		      - call: inner
		      - run: echo after
		  inner:
		    steps:
		      - run: echo "working on it"; ` + waitForGo + `
	`
	var running, done browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser", "top"}, Browser: func(b *Browser) {
		tab := b.Open()
		running = tab.Until(func(s browser.Snapshot) bool {
			return s.Progress != nil && s.Progress.LastLine == "working on it"
		})
		b.Release("go")
		done = tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	wantRunning := []browser.RailEntry{{Label: "Set up the laptop", State: browser.StateRunning}, {Label: "inner", State: browser.StateRunning}}
	if running.Progress.Label != "inner" || !equalRail(running.Rail.Setup, wantRunning) {
		t.Errorf("running snapshot = %+v", running)
	}
	wantDone := []browser.RailEntry{{Label: "Set up the laptop", State: browser.StateDone}, {Label: "inner", State: browser.StateDone}}
	if !equalRail(done.Rail.Setup, wantDone) {
		t.Errorf("done rail = %+v", done.Rail)
	}
}

// Mutation: pass task.Info to events.Enter unfilled in runner.executeTask
func TestE2E_Browser_LabelFillsInTheVariablesItCan(t *testing.T) {
	// given tasks whose info: names variables, when they run, then the page's
	// labels fill in each variable that is set, mask a secret, and keep an
	// info: naming an unset variable as written
	// (why: a label reads "Configuring vim", not "Configuring {{.EDITOR}}")
	// Arrange
	yml := `
		tasks:
		  top:
		    info: Set up for {{.WHO}}
		    steps:
		      - set:
		          - EDITOR: vim
		          - TOKEN:
		              value: hunter2
		              secret: true
		      - call: configure
		      - call: login
		      - call: later
		  configure:
		    info: Configuring {{.EDITOR}}
		    steps:
		      - run: "true"
		  login:
		    info: Logging in with {{.TOKEN}}
		    steps:
		      - run: "true"
		  later:
		    info: Waiting for {{.NOPE}}
		    steps:
		      - run: "true"
	`
	var done browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser", "top", "WHO=Sam"}, Browser: func(b *Browser) {
		done = b.Open().Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	want := []browser.RailEntry{
		{Label: "Set up for Sam", State: browser.StateDone},
		{Label: "Configuring vim", State: browser.StateDone},
		{Label: "Logging in with ****", State: browser.StateDone},
		{Label: "Waiting for {{.NOPE}}", State: browser.StateDone},
	}
	if !equalRail(done.Rail.Setup, want) {
		t.Errorf("rail = %+v", done.Rail.Setup)
	}
}

func equalRail(got, want []browser.RailEntry) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// Mutation: show a held step's last line in browser.state.snapshot (drop the held check)
// Mutation: pass an identity mask instead of scope.Mask to runevents.Stream.Tap in runner.execRun
func TestE2E_Browser_HeldStepShowsNoLastLineAndASecretIsMasked(t *testing.T) {
	// given a quiet: step and a step printing a secret, when they run, then
	// the first shows an empty last line and the log shows the secret masked
	// (why: a held step's output stays out of sight, and a secret never
	// reaches the page)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - set:
		          - TOKEN:
		              value: hunter2
		              secret: true
		      - run: echo hidden; i=0; while [ $i -lt 50000 ]; do i=$((i+1)); done; touch printed; ` + waitForGo + `
		        quiet: true
		      - run: echo "token is {{.TOKEN}}"
	`
	var held, after browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		b.Wait("printed")
		tab := b.Open()
		held = tab.Until(func(s browser.Snapshot) bool { return s.Progress != nil })
		b.Release("go")
		after = tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	if held.Progress.LastLine != "" {
		t.Errorf("held step showed %q", held.Progress.LastLine)
	}
	if !strings.Contains(after.Result.Log, "token is ****") || strings.Contains(after.Result.Log, "hunter2") {
		t.Errorf("log = %q", after.Result.Log)
	}
}

// Mutation: drop the OutputLine report from runevents.Stream.Tap
func TestE2E_Browser_QuietChangesOnlyTheTerminal(t *testing.T) {
	// given a run with --quiet, when it ends, then the terminal holds only the
	// command line, while the page still saw the output line (why: --quiet is
	// for the terminal, the page is the person)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: echo chatter
	`
	var done browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser", "--quiet", "t"}, Browser: func(b *Browser) {
		done = b.Open().Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.NotOut(t, "t │ chatter")
	if !strings.Contains(done.Result.Log, "t │ chatter") {
		t.Errorf("log = %q", done.Result.Log)
	}
}

// Mutation: record the outermost running task instead of the step's task in runevents.Stream.recordFailure
// Mutation: never mark a task failed in runevents.Stream.TaskFailed
func TestE2E_Browser_FailedNamesTheStepAndExitsLikeTheTerminalRun(t *testing.T) {
	// given a task calling a task whose step fails, when it runs with --browser,
	// then the page ends on Failed naming the inner task of the step and its
	// last line, the rail marks it failed and the exit code is 1 (why: the
	// person must see what broke, and scripts must see the same exit code)
	// Arrange
	yml := `
		tasks:
		  t:
		    info: Do everything
		    steps:
		      - call: inner
		  inner:
		    info: Install tools
		    steps:
		      - run: echo "disk is full"; exit 3
	`
	var failed browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		failed = b.Open().Screen(browser.ScreenFailed)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.Fails(t)
	if failed.Result.Outcome != browser.OutcomeFailed || failed.Result.Label != "Install tools" || failed.Result.LastLine != "disk is full" {
		t.Errorf("failed result = %+v", failed.Result)
	}
	if len(failed.Rail.Setup) != 2 || failed.Rail.Setup[1].State != browser.StateFailed {
		t.Errorf("rail = %+v", failed.Rail)
	}
}

// Mutation: leave the task blank when a run fails outside a step in runevents.Stream.innermost
func TestE2E_Browser_FailedNamesTheTaskWhenTheRunFailsOutsideAStep(t *testing.T) {
	// given a task whose if: cannot be evaluated, when it runs with --browser,
	// then the page ends on Failed naming the task, never blank (why: Failed
	// names the innermost task running when the run failed, step or not)
	// Arrange
	yml := `
		tasks:
		  t:
		    info: Do everything
		    steps:
		      - call: inner
		  inner:
		    info: Install tools
		    steps:
		      - if: "{{ .NOPE.missing.deeper }}"
		        run: echo never
	`
	var failed browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		failed = b.Open().Screen(browser.ScreenFailed)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.Fails(t)
	if failed.Result.Label != "Install tools" {
		t.Errorf("failed result = %+v", failed.Result)
	}
}

// Mutation: drop the token compare in browser.Server.guard
func TestE2E_Browser_RequestsNeedTheToken(t *testing.T) {
	// given an open page, when a request has no token or a wrong one, then it
	// is refused, and with the right one it is served (why: other local
	// programs and web pages must not read the run or drive it)
	// Arrange
	var statuses []int
	c := Case{Yml: "tasks:\n  t:\n    steps:\n      - run: " + waitForGo + "\n", Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		for _, token := range []string{"", "wrong", b.Token()} {
			status, _ := b.Get("/", token)
			statuses = append(statuses, status)
			if token == b.Token() {
				continue
			}
			if status, _ = b.Get("/events", token); status != http.StatusForbidden {
				b.Fail("events answered %d without the right token", status)
			}
		}
		tab := b.Open()
		b.Release("go")
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	Run(t, c)

	// Assert
	if want := []int{403, 403, 200}; !equalInts(statuses, want) {
		t.Errorf("statuses = %v, want %v", statuses, want)
	}
}

func equalInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Mutation: accept --browser beside --no-input in app.checkBrowserFlag
// Mutation: call app.checkBrowserFlag before --quiet is stripped, in app.run
func TestE2E_Browser_FlagsThatCannotCombine(t *testing.T) {
	// given --browser beside --no-input, --list, --select or --help, when run,
	// then it is refused and no page opens (why: the page has nothing to do
	// there)
	// Arrange
	for name, args := range map[string][]string{
		"no-input": {"--browser", "t", "--no-input"},
		"list":     {"--browser", "--list"},
		"select":   {"--browser", "--select"},
		"help":     {"--browser", "--help"},
	} {
		t.Run(name, func(t *testing.T) {
			// Act
			res := Yml(t, "tasks:\n  t:\n    steps:\n      - run: echo hi\n", args...)

			// Assert
			res.Fails(t)
			res.Err(t, "--browser")
			if res.URL != "" {
				t.Errorf("opened %s", res.URL)
			}
		})
	}
}

// Mutation: drop the runner.CheckTask call from browserFrontEnd.Begin
func TestE2E_Browser_UnknownTaskFailsLikeTheTerminalRunWithoutOpeningAPage(t *testing.T) {
	// given a task name the taskfile lacks, when run with --browser, then it
	// fails as the terminal run does and no page opens (why: a page showing a
	// failed run of nothing is noise)
	// Arrange
	yml := "tasks:\n  t:\n    steps:\n      - run: echo hi\n"

	// Act
	res := Yml(t, yml, "--browser", "nosuch")

	// Assert
	res.Fails(t)
	res.Err(t, `no task "nosuch"`)
	if res.URL != "" {
		t.Errorf("opened %s", res.URL)
	}
}

// Mutation: drop the forgiven-failure reset from runevents.Stream.StepSoftFailed
func TestE2E_Browser_FailedNamesTheFailureThatEndedTheRunNotAForgivenOne(t *testing.T) {
	// given a soft call: that fails and a later step that fails hard, when it
	// runs, then Failed names the task of the later step and its last line
	// (why: a forgiven failure did not end the run)
	// Arrange
	yml := `
		tasks:
		  t:
		    info: Outer
		    steps:
		      - call: inner
		        soft: true
		      - run: echo "the real one"; exit 1
		  inner:
		    info: Inner
		    steps:
		      - run: echo "forgiven"; exit 2
	`
	var failed browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		failed = b.Open().Screen(browser.ScreenFailed)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.Fails(t)
	if failed.Result.Label != "Outer" || failed.Result.LastLine != "the real one" {
		t.Errorf("failed result = %+v", failed.Result)
	}
}

// Mutation: drop the Flush calls after the copiers finish in runner.execRun
func TestE2E_Browser_OutputWithoutATrailingNewlineIsTheLastLineAndInTheLog(t *testing.T) {
	// given a step whose final output has no trailing newline, when it fails,
	// then that text is the last line on the page and in the log (why: the
	// last thing a tool said is the clue, newline or not)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf "no newline at end"; exit 4
	`
	var failed browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		failed = b.Open().Screen(browser.ScreenFailed)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.Fails(t)
	if failed.Result.LastLine != "no newline at end" || !strings.Contains(failed.Result.Log, "t │ no newline at end") {
		t.Errorf("failed result = %+v", failed.Result)
	}
}

// Mutation: keep ANSI sequences in the line tui.TapWriter.Flush reports
func TestE2E_Browser_LastLineHasNoColourCodes(t *testing.T) {
	// given a step printing coloured output, when it runs, then the page's
	// last line and the log hold the text without escape sequences (why: the
	// page shows text, not terminal codes)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: printf '\033[31mred alert\033[0m\n'; ` + waitForGo + `
	`
	var running, done browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		running = tab.Until(func(s browser.Snapshot) bool {
			return s.Progress != nil && s.Progress.LastLine != ""
		})
		b.Release("go")
		done = tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	if running.Progress.LastLine != "red alert" || strings.Contains(done.Result.Log, "\x1b") {
		t.Errorf("last line = %q, log = %q", running.Progress.LastLine, done.Result.Log)
	}
}

// Mutation: leave elapsed time out of browser.state.snapshot
func TestE2E_Browser_ProgressSnapshotsCarryElapsedTime(t *testing.T) {
	// given a running step, when a page connects some time into the run, then
	// its snapshot carries the time elapsed since the run began (why: the
	// page's clock starts from it, also after a reconnect)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: echo started; ` + waitForGo + `
	`
	var later browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		b.Open().Until(func(s browser.Snapshot) bool {
			return s.Progress != nil && s.Progress.LastLine == "started"
		})
		time.Sleep(150 * time.Millisecond)
		tab := b.Open()
		later = tab.Until(func(s browser.Snapshot) bool { return s.Progress != nil })
		b.Release("go")
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	if later.Progress.ElapsedMS < 150 {
		t.Errorf("elapsed = %dms", later.Progress.ElapsedMS)
	}
}

// Mutation: drop the r.Host check in browser.Server.guard
// Mutation: drop the Origin check in browser.Server.guard
func TestE2E_Browser_RequestsNeedTheLoopbackHostAndAMatchingOrigin(t *testing.T) {
	// given an open page and the right token, when a request has another
	// Host or another Origin, then it is refused, and with the page's own
	// Host and Origin, or no Origin, it is served (why: a web page on
	// another site must not reach the run, by rebinding or cross-site)
	// Arrange
	statuses := map[string]int{}
	c := Case{Yml: "tasks:\n  t:\n    steps:\n      - run: " + waitForGo + "\n", Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		own := "http://" + b.Address()
		statuses["no origin"] = b.GetWith("/", nil)
		statuses["own origin"] = b.GetWith("/", map[string]string{"Origin": own})
		statuses["wrong host"] = b.GetWith("/", map[string]string{"Host": "example.com"})
		statuses["wrong port"] = b.GetWith("/", map[string]string{"Host": "127.0.0.1:1"})
		statuses["wrong origin"] = b.GetWith("/", map[string]string{"Origin": "http://example.com"})
		statuses["null origin"] = b.GetWith("/", map[string]string{"Origin": "null"})
		tab := b.Open()
		b.Release("go")
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	Run(t, c)

	// Assert
	want := map[string]int{"no origin": 200, "own origin": 200, "wrong host": 403, "wrong port": 403, "wrong origin": 403, "null origin": 403}
	for name, status := range want {
		if statuses[name] != status {
			t.Errorf("%s: status %d, want %d", name, statuses[name], status)
		}
	}
}

// Mutation: drop the stop call for the first press in browser.Server.Cancel
// Mutation: classify an interrupt as Failed in runner.ExecuteTask's Finish call
func TestE2E_Browser_CancelStopsAStepGracefullyAndTheResultIsCancelled(t *testing.T) {
	// given a running step that cleans up on SIGTERM, when the page POSTs
	// cancel, then the step gets the graceful stop, the page ends on
	// Cancelled and the exit code is an interrupted run's (why: Cancel is a
	// first CTRL+C)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: trap 'touch cleaned; exit 1' TERM; touch started; while :; do :; done
	`
	var result browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		b.Wait("started")
		b.Post("cancel", struct{}{})
		result = tab.Screen(browser.ScreenFailed)
		b.Wait("cleaned")
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.Fails(t)
	if result.Result.Outcome != browser.OutcomeCancelled {
		t.Errorf("result = %+v", result.Result)
	}
}

// Mutation: drop the kill call for a later press in browser.Server.Cancel
// Mutation: never set cancelling in browser.Server.Cancel
func TestE2E_Browser_SecondCancelForceStopsAStepThatIgnoresTheFirst(t *testing.T) {
	// given a running step that ignores SIGTERM, when the page POSTs cancel
	// twice, then after the first the snapshot says it is cancelling and
	// the step still runs, and the second kills it and ends on Cancelled
	// (why: Force stop is the second CTRL+C)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: trap '' TERM; touch started; while :; do :; done
	`
	var before, cancelling, result browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		b.Wait("started")
		before = tab.Until(func(s browser.Snapshot) bool { return s.Progress != nil })
		b.Post("cancel", struct{}{})
		cancelling = tab.Until(func(s browser.Snapshot) bool { return s.Progress != nil && s.Progress.Cancelling })
		b.Post("cancel", struct{}{})
		result = tab.Screen(browser.ScreenFailed)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.Fails(t)
	if before.Progress.Cancelling || !cancelling.Progress.Cancelling {
		t.Errorf("cancelling before = %v, after the first press = %v", before.Progress.Cancelling, cancelling.Progress.Cancelling)
	}
	if result.Result.Outcome != browser.OutcomeCancelled {
		t.Errorf("result = %+v", result.Result)
	}
}

// Mutation: let browser.Server.Cancel act without a live run (drop the stop != nil check)
func TestE2E_Browser_CancelAtTheTaskPickerChangesNothingAndTheNextRunStopsGracefully(t *testing.T) {
	// given a finished run and Home, when the page POSTs cancel at the task
	// picker and then runs a second task, then the POST is refused, the
	// second run does not start on "Stopping..." and its first cancel is a
	// graceful stop (why: Cancel acts only on a live run, so a spent run's
	// stop is never called)
	// Arrange
	yml := `
		tasks:
		  quick:
		    steps:
		      - run: "true"
		  slow:
		    steps:
		      - run: trap 'touch cleaned; exit 1' TERM; touch started; while :; do :; done
	`
	var atPicker int
	var before, result browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser"}, Browser: func(b *Browser) {
		tab := b.Open()
		tab.Screen(browser.ScreenTasks)
		b.Post("choose", map[string]string{"task": "quick"})
		tab.Screen(browser.ScreenDone)
		b.Post("home", nil)
		tab.Screen(browser.ScreenTasks)
		atPicker = b.Post("cancel", struct{}{})
		b.Post("choose", map[string]string{"task": "slow"})
		b.Wait("started")
		before = tab.Until(func(s browser.Snapshot) bool { return s.Progress != nil })
		b.Post("cancel", struct{}{})
		result = tab.Screen(browser.ScreenFailed)
		b.Wait("cleaned")
		b.Interrupt()
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.Fails(t)
	if atPicker < 400 {
		t.Errorf("cancel at the picker: status %d, want a refusal", atPicker)
	}
	if before.Progress.Cancelling {
		t.Error("the second run started on Stopping")
	}
	if result.Result.Outcome != browser.OutcomeCancelled {
		t.Errorf("result = %+v", result.Result)
	}
}

func TestE2E_Browser_TerminalInterruptExitsPromptlyWithAPageOpen(t *testing.T) {
	// given an open page and a running step, when CTRL+C reaches the
	// terminal, then hobnob exits as an interrupted run at once, without
	// waiting for the page (why: terminal CTRL+C behaves as it always does;
	// the page shows "hobnob has stopped")
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - run: touch started; while :; do :; done
	`
	var interruptedAt time.Time
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		b.Open()
		b.Wait("started")
		interruptedAt = time.Now()
		b.Interrupt()
	}}

	// Act
	res := Run(t, c)
	exited := time.Since(interruptedAt)

	// Assert
	res.Fails(t)
	if exited > 1500*time.Millisecond {
		t.Errorf("exited %v after CTRL+C, want at once", exited)
	}
}

const pickerYml = `
	tasks:
	  default:
	    info: The default
	    steps:
	      - run: echo ran-default
	  setup:
	    info: Set up the laptop
	    steps:
	      - run: echo ran-setup
	  _private:
	    steps:
	      - run: echo no
	  broken:
	    steps:
	      - run: exit 3
`

// Mutation: run a default task in app.run when --browser names no task
// Mutation: drop the AlwaysPicks check so a default task short-circuits --browser
func TestE2E_Browser_WithoutATaskThePickerListsTheVisibleTasksEvenWithADefault(t *testing.T) {
	// given a taskfile with a default task and a _-prefixed task, when run with --browser and no task, then the picker lists the visible
	// tasks with their info and name in the taskfile's order, and the default does not run, and the
	// exit code is 0 as nothing ran (why: one shortcut offers several wizards)
	// Arrange
	var picker browser.Snapshot
	c := Case{Yml: pickerYml, Args: []string{"--browser"}, Browser: func(b *Browser) {
		picker = b.Open().Screen(browser.ScreenTasks)
		b.Interrupt()
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.NotOut(t, "ran-default")
	want := []browser.Group{{Tasks: []browser.Task{{Name: "default", Info: "The default"}, {Name: "setup", Info: "Set up the laptop"}, {Name: "broken"}}}}
	if !equalGroups(picker.Groups, want) {
		t.Errorf("picker groups = %+v, want %+v", picker.Groups, want)
	}
}

func equalGroups(got, want []browser.Group) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i].Name != want[i].Name || !slices.Equal(got[i].Tasks, want[i].Tasks) {
			return false
		}
	}
	return true
}

// Mutation: split a task name at the last colon, not the first, in cli.GroupByPrefix
// Mutation: put the ungrouped tasks first, not last, in cli.GroupByPrefix
func TestE2E_Browser_PickerGroupsTasksByTheNameBeforeTheFirstColonUngroupedLast(t *testing.T) {
	// given grouped and ungrouped tasks, a name with several colons, a helper,
	// and a module task flattened to its bare name, whose prefixed alias is
	// hidden, when the picker opens, then the groups come in order of their
	// first task, each holds its tasks in taskfile order, a name with several
	// colons belongs to the group before its first colon, the helper and the
	// hidden alias are in no group, and the ungrouped tasks come last in a
	// group with no name (why: the page only draws groups, and --list's rule
	// decides what a group is)
	// Arrange
	yml := `
		modules:
		  - yard: yard.yml
		    flatten: true
		tasks:
		  setup:
		    info: Set up the laptop
		    steps:
		      - run: echo setup
		  go:build:
		    info: Build the Go application
		    steps:
		      - run: echo build
		  docs:build:
		    info: Build the docs site
		    steps:
		      - run: echo docs
		  _go:helper:
		    steps:
		      - run: echo helper
		  go:test:unit:
		    info: Run the unit tests
		    steps:
		      - run: echo unit
		  deploy:
		    steps:
		      - run: echo deploy
	`
	yard := `
		tasks:
		  clean:
		    info: Clean the yard
		    steps:
		      - run: echo clean
	`
	var picker browser.Snapshot
	c := Case{Files: Files{"hobnob.yml": yml, "yard.yml": yard}, Args: []string{"--browser"}, Browser: func(b *Browser) {
		picker = b.Open().Screen(browser.ScreenTasks)
		b.Interrupt()
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	want := []browser.Group{
		{Name: "go", Tasks: []browser.Task{{Name: "go:build", Info: "Build the Go application"}, {Name: "go:test:unit", Info: "Run the unit tests"}}},
		{Name: "docs", Tasks: []browser.Task{{Name: "docs:build", Info: "Build the docs site"}}},
		{Tasks: []browser.Task{{Name: "setup", Info: "Set up the laptop"}, {Name: "deploy"}, {Name: "clean", Info: "Clean the yard"}}},
	}
	if !equalGroups(picker.Groups, want) {
		t.Errorf("picker groups = %+v, want %+v", picker.Groups, want)
	}
}

func TestE2E_Browser_PickerWithNoGroupedNamesHasOneUnnamedGroup(t *testing.T) {
	// given a taskfile whose task names have no colon, when the picker opens,
	// then it holds a single group with no name (why: the page shows no menu
	// and no headings for it)
	// Arrange
	var picker browser.Snapshot
	c := Case{Yml: pickerYml, Args: []string{"--browser"}, Browser: func(b *Browser) {
		picker = b.Open().Screen(browser.ScreenTasks)
		b.Interrupt()
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	if len(picker.Groups) != 1 || picker.Groups[0].Name != "" {
		t.Errorf("picker groups = %+v, want one unnamed group", picker.Groups)
	}
}

// Mutation: skip the offered-task check across groups in browser.state.choose
func TestE2E_Browser_ChoosingAGroupedTaskByItsFullNameRunsItAndOneNotOfferedIsRefused(t *testing.T) {
	// given a picker with a grouped task, when the page chooses a task it was
	// not offered, then that is refused, and when it chooses the grouped task
	// by its full name, then that task runs (why: grouping changes what the
	// page draws, not what the server accepts)
	// Arrange
	yml := `
		tasks:
		  go:build:
		    info: Build the Go application
		    steps:
		      - run: echo ran-go-build
		  _go:helper:
		    steps:
		      - run: echo ran-helper
	`
	var refused int
	c := Case{Yml: yml, Args: []string{"--browser"}, Browser: func(b *Browser) {
		tab := b.Open()
		tab.Screen(browser.ScreenTasks)
		refused = b.Post("choose", map[string]string{"task": "_go:helper"})
		b.Post("choose", map[string]string{"task": "go:build"})
		tab.Screen(browser.ScreenDone)
		b.Interrupt()
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "ran-go-build")
	res.NotOut(t, "ran-helper")
	if refused != http.StatusBadRequest {
		t.Errorf("choosing a task that was not offered: status = %d", refused)
	}
}

// Mutation: keep the last run's setup entries in browser.state.startPick
// Mutation: keep the last run's log in browser.state.startPick
func TestE2E_Browser_ChoosingATaskRunsItAndHomeLeadsToAFreshSecondRun(t *testing.T) {
	// given the picker, when a task is chosen, then it runs and ends on Done
	// with Home, and Home returns to the picker, where a second task starts
	// with a fresh rail and log (why: one page runs several tasks in a row)
	// Arrange
	var first, second browser.Snapshot
	var tab *Tab
	c := Case{Yml: pickerYml, Args: []string{"--browser"}, Browser: func(b *Browser) {
		tab = b.Open()
		tab.Screen(browser.ScreenTasks)
		b.Post("choose", map[string]string{"task": "setup"})
		first = tab.Screen(browser.ScreenDone)
		b.Post("home", nil)
		tab.Screen(browser.ScreenTasks)
		b.Post("choose", map[string]string{"task": "default"})
		second = tab.Screen(browser.ScreenDone)
		b.Interrupt()
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "setup │ ran-setup", "default │ ran-default")
	if !first.Result.Home || first.Task.Name != "setup" || !strings.Contains(first.Result.Log, "ran-setup") {
		t.Errorf("first run = %+v", first)
	}
	wantRail := []browser.RailEntry{{Label: "The default", State: browser.StateDone}}
	if second.Task.Name != "default" || !equalRail(second.Rail.Setup, wantRail) || strings.Contains(second.Result.Log, "ran-setup") {
		t.Errorf("second run = %+v", second)
	}
}

func TestE2E_Browser_TheExitCodeIsTheLastRunsOutcome(t *testing.T) {
	// given a failed run followed by a successful one, and the reverse, when
	// the terminal is interrupted on the last Done or Failed page, then the
	// exit code is the last run's (why: it reports like hobnob <task> does)
	// Arrange
	for name, order := range map[string][]string{
		"ok last":     {"broken", "setup"},
		"failed last": {"setup", "broken"},
	} {
		t.Run(name, func(t *testing.T) {
			c := Case{Yml: pickerYml, Args: []string{"--browser"}, Browser: func(b *Browser) {
				tab := b.Open()
				for i, task := range order {
					tab.Screen(browser.ScreenTasks)
					b.Post("choose", map[string]string{"task": task})
					tab.Until(func(s browser.Snapshot) bool { return s.Result != nil })
					if i == 0 {
						b.Post("home", nil)
					}
				}
				b.Interrupt()
			}}

			// Act
			res := Run(t, c)

			// Assert
			if failed := order[len(order)-1] == "broken"; failed != (res.ExitCode != 0) {
				t.Errorf("exit code %d after %v", res.ExitCode, order)
			}
		})
	}
}

// Mutation: offer Home on every finished run in browser.state.snapshot
func TestE2E_Browser_HomeIsOnlyOfferedWhenHobnobHadNoTask(t *testing.T) {
	// given a task named on the command line, when it ends, then Done offers
	// no Home (why: a task-launched wizard ends at Done)
	// Arrange
	var done browser.Snapshot
	c := Case{Yml: pickerYml, Args: []string{"--browser", "setup"}, Browser: func(b *Browser) {
		done = b.Open().Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	if done.Result.Home {
		t.Error("Done offered Home")
	}
}

// Mutation: accept any task name in browser.state.choose
func TestE2E_Browser_PickerRefusesATaskItDidNotOffer(t *testing.T) {
	// given the picker, when a _-prefixed task is chosen, then the request is
	// refused and the picker still works (why: hidden tasks are not runnable
	// from the page)
	// Arrange
	var status int
	var after browser.Snapshot
	c := Case{Yml: pickerYml, Args: []string{"--browser"}, Browser: func(b *Browser) {
		tab := b.Open()
		tab.Screen(browser.ScreenTasks)
		status = b.Post("choose", map[string]string{"task": "_private"})
		b.Post("choose", map[string]string{"task": "setup"})
		after = tab.Screen(browser.ScreenDone)
		b.Interrupt()
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	if status != http.StatusBadRequest || after.Task.Name != "setup" {
		t.Errorf("status %d, then %+v", status, after)
	}
}

func TestE2E_Browser_DemoWithoutATaskOpensThePicker(t *testing.T) {
	// given --demo beside --browser and no task, when run, then the picker lists
	// the demo's tasks (why: --demo --browser works)
	// Arrange
	var picker browser.Snapshot
	c := Case{Args: []string{"--demo", "--browser"}, Discover: true, Browser: func(b *Browser) {
		picker = b.Open().Screen(browser.ScreenTasks)
		b.Interrupt()
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	if len(picker.Groups) == 0 || len(picker.Groups[0].Tasks) == 0 || picker.Groups[0].Tasks[0].Name != "ask-trivia" {
		t.Errorf("picker groups = %+v", picker.Groups)
	}
}

// Mutation: listen on port 0 whatever the port in browser.Listen
// Mutation: open the browser under --port in browserFrontEnd.page
// Mutation: check the token on a fixed server in browser.Server.guard
// Mutation: keep the token in a fixed server's browser.Server.URL
func TestE2E_Browser_PortServesThePageWithoutATokenAndOpensNoBrowser(t *testing.T) {
	// given --port with a free port and no task, when run with --browser,
	// then the picker is served on that port at an address with no token, the
	// address is printed and no browser opens (why: a service runs it, and the
	// person opens a bookmark of the address)
	// Arrange
	port := freePort(t)
	var address string
	var page int
	var hosts map[string]int
	c := Case{Yml: "tasks:\n  t:\n    steps:\n      - run: echo hi\n", Args: []string{"--browser", "--port", port}, Browser: func(b *Browser) {
		address = b.Address()
		page, _ = b.Get("/", "")
		hosts = map[string]int{
			"wrong host":   b.GetWith("/", map[string]string{"Host": "localhost:" + port}),
			"wrong origin": b.GetWith("/", map[string]string{"Origin": "https://example.com"}),
		}
		tab := b.Open()
		tab.Screen(browser.ScreenTasks)
		b.Post("choose", map[string]string{"task": "t"})
		tab.Screen(browser.ScreenDone)
		b.Interrupt()
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "Browser mode: http://127.0.0.1:"+port+"/\n")
	if res.URL != "" {
		t.Errorf("opened %s in the browser", res.URL)
	}
	if address != "127.0.0.1:"+port || page != http.StatusOK {
		t.Errorf("served on %s, page without a token got %d", address, page)
	}
	for name, status := range hosts {
		if status != http.StatusForbidden {
			t.Errorf("%s got %d, want 403", name, status)
		}
	}
}

// Mutation: start the grace timer on a fixed server in browser.Server.watchGrace
func TestE2E_Browser_PortWaitsForATabPastTheGrace(t *testing.T) {
	// given --port and the picker with no page open, when the grace passes,
	// then hobnob still waits and a page opening later runs a task and
	// answers its prompt (why: a service waits until someone opens the
	// bookmark)
	// Arrange
	defer browser.SetGrace(50 * time.Millisecond)()
	c := Case{Yml: promptYml, Args: []string{"--browser", "--port", freePort(t)}, Browser: func(b *Browser) {
		time.Sleep(300 * time.Millisecond)
		tab := b.Open()
		tab.Screen(browser.ScreenTasks)
		b.Post("choose", map[string]string{"task": "t"})
		asked := tab.Screen(browser.ScreenPrompt)
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": "Ada"})
		tab.Screen(browser.ScreenDone)
		b.Interrupt()
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "hello=Ada")
}

// Mutation: drop the --port needs --browser check in app.frontEnd
// Mutation: accept a port outside 1 to 65535 in app.extractPortFlag
// Mutation: run a named task under --port in browserFrontEnd.Begin
func TestE2E_Browser_PortRefusals(t *testing.T) {
	// given --port without --browser, with a task, with a value that isn't a
	// port, or with a port already taken, when run, then it fails saying why
	// and no page opens (why: a page on another port than asked for would be
	// lost, and a named task would run before anyone opens the bookmark)
	// Arrange
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = taken.Close() }()
	takenPort := strconv.Itoa(taken.Addr().(*net.TCPAddr).Port)
	for name, tc := range map[string]struct {
		args []string
		err  string
	}{
		"without browser": {[]string{"--port", "8080"}, "--port needs --browser"},
		"with a task":     {[]string{"--browser", "--port", freePort(t), "t"}, "--port can't be used with a task; leave the task out and choose it on the page"},
		"no value":        {[]string{"--browser", "--port"}, "--port requires an argument"},
		"not a port":      {[]string{"--browser", "--port", "http"}, `--port takes a port number from 1 to 65535, not "http"`},
		"zero":            {[]string{"--browser", "--port", "0"}, `from 1 to 65535, not "0"`},
		"too high":        {[]string{"--browser", "--port", "70000"}, "from 1 to 65535"},
		"taken":           {[]string{"--browser", "--port", takenPort}, "can't serve the page on port " + takenPort},
	} {
		t.Run(name, func(t *testing.T) {
			// Act
			res := Yml(t, "tasks:\n  t:\n    steps:\n      - run: echo hi\n", tc.args...)

			// Assert
			res.Fails(t)
			res.Err(t, tc.err)
			if res.URL != "" {
				t.Errorf("opened %s", res.URL)
			}
		})
	}
}

// freePort returns a port that was free a moment ago.
func freePort(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Close() }()
	return strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
}
