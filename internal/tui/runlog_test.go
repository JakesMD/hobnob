package tui

import (
	"bytes"
	"github.com/jakesmd/hobnob/internal/runevents"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func TestRunLogWritesEachKindOfLineToItsStream(t *testing.T) {
	// given a run log over separate buffers, when each kind of line is
	// logged, then only the failure and command stderr reach stderr (why:
	// the stream split of every run line must stay as it was)
	tests := []struct {
		name       string
		log        func(l *RunLog)
		wantStdout string
		wantStderr string
	}{
		{"run", func(l *RunLog) { events(l).StepStarted("t", "echo hi") }, "echo hi", ""},
		{"call", func(l *RunLog) { events(l).Call("t", "other") }, "other", ""},
		{"done earlier", func(l *RunLog) { events(l).DoneEarlier("t") }, "earlier", ""},
		{"task skipped", func(l *RunLog) { events(l).TaskSkipped("t") }, "skipped", ""},
		{"run skipped", func(l *RunLog) { events(l).StepSkipped("t", "go vet") }, "go vet", ""},
		{"step done", func(l *RunLog) { events(l).StepDone("t", time.Second) }, "1.0s", ""},
		{"step soft failed", func(l *RunLog) { events(l).StepSoftFailed("t", time.Second, "go vet", "exit status 1") }, "exit status 1", ""},
		{"step failed", func(l *RunLog) { events(l).StepFailed("t", time.Second, "go vet", "exit status 1") }, "", "exit status 1"},
		{"task done", func(l *RunLog) { events(l).TaskDone("t", time.Second, 0) }, "done", ""},
		{"task failed", func(l *RunLog) { events(l).TaskFailed("t", time.Second, false) }, "", "failed"},
		{"command stdout", func(l *RunLog) { o, _ := l.Output("t"); o.Write([]byte("a\n")) }, "a\n", ""},
		{"command stderr", func(l *RunLog) { _, e := l.Output("t"); e.Write([]byte("b\n")) }, "", "b\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			var out, errOut bytes.Buffer
			log := NewRunLog(&out, &errOut)

			// Act
			tt.log(log)

			// Assert
			if tt.wantStdout == "" && out.Len() != 0 || !strings.Contains(out.String(), tt.wantStdout) {
				t.Errorf("stdout = %q, want %q", out.String(), tt.wantStdout)
			}
			if tt.wantStderr == "" && errOut.Len() != 0 || !strings.Contains(errOut.String(), tt.wantStderr) {
				t.Errorf("stderr = %q, want %q", errOut.String(), tt.wantStderr)
			}
		})
	}
}

func TestRunLogLines(t *testing.T) {
	// given a run log, when a run, call, skip, once: call or output line is
	// logged, then each reads "task SEP text" with no step word, bracket or
	// padding, and a multi-line command's continuation lines sit under its
	// first (why: every line of the log names its task and says what it is)
	tests := []struct {
		name string
		log  func(l *RunLog)
		want string
	}{
		{"run", func(l *RunLog) { events(l).StepStarted("deploy", "go build") }, "deploy $ go build\n"},
		{"run with notes", func(l *RunLog) { events(l).StepStarted("deploy", "rsync .", "in ./deploy/", "output hidden") }, "deploy $ rsync . # in ./deploy/ # output hidden\n"},
		{"multi-line run", func(l *RunLog) { events(l).StepStarted("deploy", "a \\\n  b\nc") }, "deploy $ a \\\n           b\n         c\n"},
		{"call", func(l *RunLog) { events(l).Call("deploy", "setup") }, "deploy → setup\n"},
		{"variable", func(l *RunLog) { events(l).Var("deploy", "ENV", "prod", "") }, "deploy » ENV=prod\n"},
		{"variable with a source", func(l *RunLog) { events(l).Var("deploy", "ENV", "prod", "from the environment") }, "deploy » ENV=prod # from the environment\n"},
		{"skipped variable", func(l *RunLog) { events(l).VarSkipped("deploy", "REPLICAS") }, "deploy ⊘ REPLICAS\n"},
		{"step skip", func(l *RunLog) { events(l).StepSkipped("deploy", "go vet ./...") }, "deploy ⊘ go vet ./...\n"},
		{"task skip", func(l *RunLog) { events(l).TaskSkipped("lint") }, "lint ⊘ skipped\n"},
		{"done earlier", func(l *RunLog) { events(l).DoneEarlier("setup") }, "setup ✓ done earlier\n"},
		{"output", func(l *RunLog) {
			o, _ := l.Output("deploy")
			o.Write([]byte("hi\n"))
		}, "deploy │ hi\n"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Arrange
			var out, errOut bytes.Buffer
			log := NewRunLog(&out, &errOut)

			// Act
			test.log(log)

			// Assert
			if out.String() != test.want {
				t.Errorf("got %q, want %q", out.String(), test.want)
			}
		})
	}
}

func TestRunLogEndLines(t *testing.T) {
	// given a run log, when a step or task ends, then a step's line carries
	// its mark and time, a task's says "done after" or "failed after", and a
	// soft failure is a "!" with no ✗ (why: a step's end and a task's end
	// must not be confusable)
	tests := []struct {
		name    string
		log     func(l *RunLog)
		wantOut string
		wantErr string
	}{
		{"step done", func(l *RunLog) { events(l).StepDone("deploy", 1600*time.Millisecond) }, "deploy ✓ 1.6s\n", ""},
		{"step failed", func(l *RunLog) {
			events(l).StepFailed("deploy", 500*time.Millisecond, "go test -v ./...", "exit status 1")
		}, "", "deploy ✗ 0.5s go test -v ./...: exit status 1\n"},
		{"step soft failed", func(l *RunLog) {
			events(l).StepSoftFailed("deploy", 600*time.Millisecond, "golangci-lint run", "exit status 1")
		}, "deploy ! 0.6s golangci-lint run: exit status 1\n", ""},
		{"step error without a time", func(l *RunLog) { events(l).StepError("deploy", false, "no task \"nope\"") }, "", "deploy ✗ no task \"nope\"\n"},
		{"task done", func(l *RunLog) { events(l).TaskDone("setup", 1600*time.Millisecond, 0) }, "setup ✓ done after 1.6s\n", ""},
		{"task done with one soft failure", func(l *RunLog) { events(l).TaskDone("deploy", 8200*time.Millisecond, 1) }, "deploy ✓ done after 8.2s • 1 soft failure\n", ""},
		{"task done with soft failures", func(l *RunLog) { events(l).TaskDone("deploy", 8200*time.Millisecond, 2) }, "deploy ✓ done after 8.2s • 2 soft failures\n", ""},
		{"task failed", func(l *RunLog) { events(l).TaskFailed("test", 1900*time.Millisecond, false) }, "", "test ✗ failed after 1.9s\n"},
		{"task stopped", func(l *RunLog) { events(l).TaskFailed("test", 1900*time.Millisecond, true) }, "", "test ✗ stopped after 1.9s\n"},
		{"minutes", func(l *RunLog) { events(l).TaskDone("t", 75*time.Second, 0) }, "t ✓ done after 1m15s\n", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Arrange
			var out, errOut bytes.Buffer
			log := NewRunLog(&out, &errOut)

			// Act
			test.log(log)

			// Assert
			if out.String() != test.wantOut || errOut.String() != test.wantErr {
				t.Errorf("got out %q err %q, want out %q err %q", out.String(), errOut.String(), test.wantOut, test.wantErr)
			}
		})
	}
}

func TestRunLog_RunWithTrailingNewlineEndsWithoutAnEmptyContinuationLine(t *testing.T) {
	// given a block-scalar command ending in a newline, when logged, then no
	// empty continuation line follows it (why: a run: | command would
	// otherwise print a blank indented line)
	// Arrange
	var out bytes.Buffer
	log := NewRunLog(&out, &out)
	events := runevents.New(log)

	// Act
	events.StepStarted("t", "echo one\necho two\n")

	// Assert
	if got := out.String(); strings.HasSuffix(got, "\n\n") || strings.Count(got, "\n") != 2 {
		t.Errorf("got %q, want two lines", got)
	}
}

func TestRunLog_FailureLinesColourOnlyTheMark(t *testing.T) {
	// given colour on, when a hard and a soft failure are logged, then the
	// command and reason follow the time as plain text (why: only the mark
	// is red or yellow)
	// Arrange
	lipgloss.SetColorProfile(termenv.ANSI)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	var stdout, stderr bytes.Buffer
	log := NewRunLog(&stdout, &stderr)
	events := runevents.New(log)

	// Act
	events.StepFailed("t", time.Second, "go vet", "exit status 1")
	events.StepSoftFailed("t", time.Second, "go vet", "exit status 1")

	// Assert
	for name, got := range map[string]string{"failed": stderr.String(), "soft failed": stdout.String()} {
		if !strings.HasSuffix(got, " go vet: exit status 1\n") {
			t.Errorf("%s: got %q, want the command and reason uncoloured", name, got)
		}
	}
}

// Mutation: emit Stopping on every call, not just the first, in runevents.Stream.Stopping
func TestRunLog_Stopping_NamesTheInnermostTaskAndPrintsOnce(t *testing.T) {
	// given a log inside a called task, when stopping is logged twice, then
	// one yellow line names the innermost task (why: the first CTRL+C is
	// reported once, on the task that was running)
	// Arrange
	var out, errOut bytes.Buffer
	log := NewRunLog(&out, &errOut)
	events := runevents.New(log)
	defer events.Enter("deploy", "")()
	defer events.Enter("test", "")()

	// Act
	events.Stopping()
	events.Stopping()

	// Assert
	want := "test ! stopping, ctrl+c again to force\n"
	if out.String() != want || errOut.String() != "" {
		t.Errorf("got out %q err %q, want out %q", out.String(), errOut.String(), want)
	}
}

func events(l *RunLog) *runevents.Stream { return runevents.New(l) }
