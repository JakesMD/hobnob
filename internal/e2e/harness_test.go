// Package e2e drives hobnob end-to-end: a hobnob.yml (or a small set of
// files) goes in, app.Run executes it for real, and assertions read what the
// user would actually see — printed output, exit code, prompts asked. See
// docs/ for the language this suite is a spec of.
//
// Mutation checklist: a mutation is a one-statement break that some test must
// catch, written as a "Mutation:" doc-comment line on each test that catches it.
// A new one goes on its new test. List them all with `hobnob go:mutations`, and
// run through them after any change to the harness itself, and in full before a
// release; it's a stronger signal than a coverage percentage because it tests
// the assertions, not just execution.
package e2e

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jakesmd/hobnob/internal/app"
	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/termsim"
	"github.com/jakesmd/hobnob/internal/tui"
	"github.com/jakesmd/hobnob/internal/value"
)

// envMu serializes every e2e test's use of process-global state: os.Environ,
// os.Stdout/Stderr, and the working directory. Tests in this package must
// never call t.Parallel() — see the note on Run below.
var envMu sync.Mutex

// interruptSay is the Case.Interrupt that stops the run at a say: message.
const interruptSay = "say:"

// Files maps a relative path to file content. "hobnob.yml" is the entry
// point app.Run is pointed at.
type Files map[string]string

// Case describes one end-to-end scenario.
type Case struct {
	Yml      string              // shorthand for Files{"hobnob.yml": Yml}
	Files    Files               // multi-file, inline; wins over Yml if both set
	Dir      string              // OR: copy this internal/e2e/testdata subdirectory in
	Args     []string            // as the user types, without --file
	Answers  map[string][]string // what is typed or picked at the prompts, by var name; consumed in order, the next after a refusal
	TaskPick string              // answer for the interactive task-select picker
	Env      map[string]string   // the ONLY env vars visible to the run (plus PATH/HOME/TMPDIR)
	TTY      bool                // App.IsTerminal (default false). Set true to reach get:'s interactive
	// path at all — like the real CLI, a non-terminal stdin skips straight to
	// getFromNoPrompts regardless of Answers, so any test asserting on a
	// prompt (Answers, TaskPick, .Prompted) needs TTY: true.
	Interrupt string      // var name, or interruptSay, whose prompt ends as if CTRL+C had stopped the run
	Probe     []string    // paths (relative to the temp root) a picker's Included/Excluded predicates are asked about; the answers land in PromptCall.Included/Excluded
	Cwd       string      // subdir of the temp root to chdir into (default: the root itself)
	Discover  bool        // omit --file, exercise findTaskfile's upward walk
	Screen    *tui.Screen // the terminal the run is watched on (default nil: stdout is piped)
	Stdin     string      // what hobnob's stdin holds, which a run: command inherits (default: nothing)

	// WhileRunning, with a Screen, runs alongside the run and gets a func
	// returning the rows of the terminal as they are right now. It must end
	// by letting the run finish (a command waiting for a file, say).
	WhileRunning func(rows func() []string)

	// Browser plays the page when a --browser run opens it. It runs alongside the
	// run; a failed check in it ends it, which cancels the run.
	Browser func(b *Browser)
}

// screenOf is a Screen of fixed size, resized by calling the returned func
// with the new size.
func screenOf(cols, rows int) (screen *tui.Screen, resize func(cols, rows int)) {
	var mu sync.Mutex
	var watchers []func()
	screen = &tui.Screen{
		Size: func() (int, int) {
			mu.Lock()
			defer mu.Unlock()
			return cols, rows
		},
		OnResize: func(fn func()) func() {
			mu.Lock()
			defer mu.Unlock()
			watchers = append(watchers, fn)
			return func() {}
		},
	}
	resize = func(c, r int) {
		mu.Lock()
		cols, rows = c, r
		fns := append([]func(){}, watchers...)
		mu.Unlock()
		for _, fn := range fns {
			fn()
		}
	}
	return screen, resize
}

// PromptCall records one prompt the run actually made.
type PromptCall struct {
	VarName  string
	Info     string
	Items    []string
	Hints    map[string]string
	Multi    bool
	Freeform bool
	Secret   bool
	Optional bool
	Task     string
	Type     string   // "file" or "dir" for a picker, "say" for a say: step (Info is its message), empty for a text prompt or menu
	Opened   []string // the lines inside the prompt's card as it opened
	Refusals []string // the refusals the prompt showed, unwrapped, in order

	// What the picker's predicates reported for each Case.Probe path (keyed as
	// given). Nil when the picker got no predicate.
	Included map[string]bool
	Excluded map[string]bool
}

// Result is what the user would have seen.
type Result struct {
	Stdout, Stderr, Combined string

	// Raw is what was written to stdout, escape codes and all. With a Screen,
	// Stdout is what the terminal shows instead: the rows after every erase
	// and redraw of the status line.
	Raw      string
	ExitCode int
	Prompts  []PromptCall
	Dir      string
	URL      string // what --browser opened in the browser, empty if it didn't

	// runErr is unexported so it can't be compared directly (app.ErrSilent's
	// empty message makes that a footgun) — go through .OK/.Fails/.Err.
	runErr error
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// dedent strips the common leading whitespace from a raw-string YAML
// fixture, and its leading/trailing blank lines, so fixtures can be indented
// to match the surrounding Go code.
func dedent(s string) string {
	lines := strings.Split(s, "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	minIndent := -1
	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if minIndent == -1 || indent < minIndent {
			minIndent = indent
		}
	}
	if minIndent <= 0 {
		return strings.Join(lines, "\n") + "\n"
	}
	out := make([]string, len(lines))
	for i, line := range lines {
		if len(line) >= minIndent {
			out[i] = line[minIndent:]
		} else {
			out[i] = strings.TrimLeft(line, " \t")
		}
	}
	return strings.Join(out, "\n") + "\n"
}

// Yml is the 80% shorthand: a single-file fixture and the args to run it
// with.
func Yml(t *testing.T, yml string, args ...string) *Result {
	t.Helper()
	return Run(t, Case{Yml: yml, Args: args})
}

// Run writes c's files into a fresh temp dir, points a real app.Run at them
// with every seam (terminal, keyboard, task picker, environment, cwd)
// substituted, and captures exactly what got printed.
//
// Every seam Run touches — os.Stdout/os.Stderr, os.Environ, the process cwd
// — is process-global, so tests in this package must
// never run in parallel (no t.Parallel()). envMu enforces serialization
// against other e2e tests; it does nothing for non-e2e tests sharing the
// process, which is why this package owns its own dedicated test binary.
func Run(t *testing.T, c Case) *Result {
	t.Helper()
	envMu.Lock()
	defer envMu.Unlock()

	files := c.Files
	if files == nil {
		files = Files{"hobnob.yml": c.Yml}
	}
	for _, content := range files {
		if strings.Contains(content, "sleep ") {
			t.Fatal("fixture contains 'sleep ' — e2e tests must not sleep; see harness_test.go runtime rules")
		}
	}

	dir := t.TempDir()
	dir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("EvalSymlinks(%q): %v", dir, err)
	}

	if c.Dir != "" {
		copyTestdataDir(t, c.Dir, dir)
	}
	for relPath, content := range files {
		full := filepath.Join(dir, relPath)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("MkdirAll(%q): %v", filepath.Dir(full), err)
		}
		if err := os.WriteFile(full, []byte(dedent(content)), 0o644); err != nil {
			t.Fatalf("WriteFile(%q): %v", full, err)
		}
	}

	cwd := dir
	if c.Cwd != "" {
		cwd = filepath.Join(dir, c.Cwd)
		if err := os.MkdirAll(cwd, 0o755); err != nil {
			t.Fatalf("MkdirAll(%q): %v", cwd, err)
		}
	}
	t.Chdir(cwd)

	restoreEnv := isolateEnv(t, c.Env)
	defer restoreEnv()

	args := c.Args
	if !c.Discover {
		tfPath := filepath.Join(dir, "hobnob.yml")
		args = append([]string{"--file", tfPath}, args...)
	}

	state := newPromptState(t, c.Answers)
	state.dir, state.probe, state.interrupt = dir, c.Probe, c.Interrupt
	a := app.New("v0.0.0-test")
	a.IsTerminal = func() bool { return c.TTY }
	a.Screen = func() *tui.Screen { return c.Screen }
	a.TerminalPrompts = state
	restoreStdin := feedStdin(t, c.Stdin)
	defer restoreStdin()
	a.SelectTask = func(ctx context.Context, tasks []tui.TaskItem) (string, error) {
		if c.TaskPick == "" {
			t.Fatalf("unexpected task-select prompt (%d tasks offered) — Case.TaskPick not set", len(tasks))
		}
		state.record(PromptCall{VarName: "(task select)", Task: c.TaskPick})
		return c.TaskPick, nil
	}

	res := &Result{Dir: dir}
	runCtx, cancelRun := context.WithCancel(t.Context())
	defer cancelRun()
	var browsers sync.WaitGroup
	playBrowser := func(url string) {
		browsers.Add(1)
		go func() {
			defer browsers.Done()
			finished := false
			defer func() {
				if !finished {
					cancelRun()
				}
			}()
			browser := newBrowser(t, url, dir)
			browser.interrupt = cancelRun
			c.Browser(browser)
			finished = true
		}()
	}
	a.OpenBrowser = func(url string) error {
		res.URL = url
		if c.Browser == nil {
			t.Errorf("unexpected OpenBrowser(%s) — Case.Browser not set", url)
			cancelRun()
			return nil
		}
		playBrowser(url)
		return nil
	}
	ran := make(chan struct{})
	if port := portArg(args); port != "" && c.Browser != nil {
		// --port opens no browser, so the played browser goes to the port
		// once it answers.
		browsers.Add(1)
		go func() {
			defer browsers.Done()
			if awaitPort(port, ran) {
				playBrowser("http://127.0.0.1:" + port + "/")
			}
		}()
	}
	stdout, stderr, combined := captureOutput(t, func(stdoutNow func() string) {
		var watcher sync.WaitGroup
		if c.WhileRunning != nil {
			watcher.Add(1)
			go func() {
				defer watcher.Done()
				c.WhileRunning(func() []string { return termsim.Render(ansiRe.ReplaceAllString(stdoutNow(), "")) })
			}()
		}
		res.runErr = a.Run(runCtx, args)
		close(ran)
		watcher.Wait()
		browsers.Wait()
	})
	res.Raw = stdout
	if c.Screen != nil {
		stdout = strings.Join(termsim.Render(ansiRe.ReplaceAllString(stdout, "")), "\n")
	}
	res.Stdout = ansiRe.ReplaceAllString(stdout, "")
	res.Stderr = ansiRe.ReplaceAllString(stderr, "")
	res.Combined = ansiRe.ReplaceAllString(combined, "")
	res.Prompts = state.calls
	if res.runErr != nil {
		res.ExitCode = 1
	}
	return res
}

// isolateEnv clears the process environment down to PATH/HOME/TMPDIR plus
// exactly what env specifies, and returns a func restoring the original
// environment. scope.Load reads os.Environ() wholesale, so anything left
// over from the host (CI, USER, a stray VERSION) would otherwise leak into
// scope and silently change a test's result.
// CI is deliberately not restored: defaultNoPrompts() must be driven solely
// by Case.TTY.
func isolateEnv(t *testing.T, env map[string]string) (restore func()) {
	t.Helper()
	setenv := func(key, val string) {
		if err := os.Setenv(key, val); err != nil {
			t.Fatalf("setenv %s: %v", key, err)
		}
	}
	for _, forbidden := range []string{"PATH", "HOME"} {
		if _, ok := env[forbidden]; ok {
			t.Fatalf("Case.Env must not set %s — every scope var is exported into the child shell (see envWithScopeOverrides), so overriding it breaks sh -c itself, not hobnob", forbidden)
		}
	}

	orig := os.Environ()
	origPath, origHome, origTmp := os.Getenv("PATH"), os.Getenv("HOME"), os.Getenv("TMPDIR")

	os.Clearenv()
	setenv("PATH", origPath)
	setenv("HOME", origHome)
	if origTmp != "" {
		setenv("TMPDIR", origTmp)
	}
	for k, v := range env {
		setenv(k, v)
	}

	return func() {
		os.Clearenv()
		for _, kv := range orig {
			if key, val, ok := strings.Cut(kv, "="); ok {
				setenv(key, val)
			}
		}
	}
}

// feedStdin swaps os.Stdin for a pipe holding text, closed at its end, and
// returns a func restoring the original.
func feedStdin(t *testing.T, text string) (restore func()) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	if _, err := w.WriteString(text); err != nil {
		t.Fatalf("write stdin: %v", err)
	}
	w.Close()
	orig := os.Stdin
	os.Stdin = r
	return func() { os.Stdin = orig; r.Close() }
}

// captureOutput swaps os.Stdout/os.Stderr for the duration of f, draining
// both concurrently so output past the ~64KB pipe buffer can't deadlock.
func captureOutput(t *testing.T, f func(stdoutNow func() string)) (stdout, stderr, combined string) {
	t.Helper()
	rOut, wOut, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	rErr, wErr, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	origOut, origErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = wOut, wErr

	var mu sync.Mutex
	var outBuf, errBuf, combinedBuf bytes.Buffer
	var wg sync.WaitGroup
	wg.Add(2)
	drain := func(r *os.File, dst *bytes.Buffer) {
		defer wg.Done()
		buf := make([]byte, 4096)
		for {
			n, readErr := r.Read(buf)
			if n > 0 {
				mu.Lock()
				dst.Write(buf[:n])
				combinedBuf.Write(buf[:n])
				mu.Unlock()
			}
			if readErr != nil {
				return
			}
		}
	}
	go drain(rOut, &outBuf)
	go drain(rErr, &errBuf)

	f(func() string {
		mu.Lock()
		defer mu.Unlock()
		return outBuf.String()
	})

	os.Stdout, os.Stderr = origOut, origErr
	wOut.Close()
	wErr.Close()
	wg.Wait()
	rOut.Close()
	rErr.Close()

	return outBuf.String(), errBuf.String(), combinedBuf.String()
}

func copyTestdataDir(t *testing.T, name, destRoot string) {
	t.Helper()
	src := filepath.Join("testdata", name)
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatalf("read testdata dir %q: %v", src, err)
	}
	var walk func(rel string)
	walk = func(rel string) {
		full := filepath.Join(src, rel)
		info, err := os.Stat(full)
		if err != nil {
			t.Fatalf("stat %q: %v", full, err)
		}
		if info.IsDir() {
			children, err := os.ReadDir(full)
			if err != nil {
				t.Fatalf("read dir %q: %v", full, err)
			}
			for _, child := range children {
				walk(filepath.Join(rel, child.Name()))
			}
			return
		}
		content, err := os.ReadFile(full)
		if err != nil {
			t.Fatalf("read %q: %v", full, err)
		}
		destPath := filepath.Join(destRoot, rel)
		if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
			t.Fatalf("MkdirAll(%q): %v", filepath.Dir(destPath), err)
		}
		if err := os.WriteFile(destPath, content, 0o644); err != nil {
			t.Fatalf("write %q: %v", destPath, err)
		}
	}
	for _, entry := range entries {
		walk(entry.Name())
	}
}

// promptState is the person at a case's terminal: it puts each question to
// the real terminal prompt with scripted keys, and records it. It also stands
// in for the task-select. It is not itself concurrency
// -safe against Run() calls in other tests — Run's envMu lock already
// prevents that — but the drain goroutines in captureOutput never touch it,
// so no locking is needed for those.
type promptState struct {
	t         *testing.T
	answers   map[string][]string
	askIdx    map[string]int
	calls     []PromptCall
	dir       string   // the temp root, for resolving probe paths
	probe     []string // see Case.Probe
	interrupt string   // see Case.Interrupt
}

func newPromptState(t *testing.T, answers map[string][]string) *promptState {
	return &promptState{
		t:       t,
		answers: answers,
		askIdx:  map[string]int{},
	}
}

func (s *promptState) record(c PromptCall) {
	s.calls = append(s.calls, c)
}

// Ask puts q to the real terminal prompt, with a keyboard giving the answers
// for q.VarName in turn, as a person retyping after a refusal would, until the
// prompt closes. It fails loudly rather than hanging if every answer is
// exhausted without success.
func (s *promptState) Ask(ctx context.Context, q ask.Question) (value.Value, error) {
	s.t.Helper()
	var opened []string
	var refusals []string
	terminal := tui.Terminal{Keys: func(screen string, press func(tea.KeyMsg) string) {
		if q.VarName == s.interrupt {
			press(tea.KeyMsg{Type: tea.KeyCtrlC})
			return
		}
		opened = shownOn(screen)
		k := newKeyboard(s.t, q, screen, press)
		answers := s.answers[q.VarName]
		for k.open() {
			i := s.askIdx[q.VarName]
			if i >= len(answers) {
				s.t.Fatalf("unexpected prompt for %q (task %q): no answer was accepted (refusals: %q), or none were provided", q.VarName, q.Task, k.refusals)
			}
			s.askIdx[q.VarName] = i + 1
			k.answer(answers[i])
		}
		refusals = k.refusals
	}}
	answer, err := terminal.Ask(ctx, q)
	if err != nil {
		return value.Value{}, err
	}
	call := PromptCall{VarName: q.VarName, Info: q.Info, Items: q.Options, Hints: q.Hints, Multi: q.Multi, Freeform: q.Freeform, Secret: q.Secret, Optional: q.Optional, Task: q.Task, Opened: opened, Refusals: refusals}
	if q.Path != nil {
		s.describePicker(&call, q.Path)
	}
	s.record(call)
	return answer, nil
}

// describePicker records what a picker question carried: its kind, defaults
// and what its predicates report for each Case.Probe path.
func (s *promptState) describePicker(call *PromptCall, rules *ask.PathRules) {
	call.Type = "file"
	if rules.Dir {
		call.Type = "dir"
	}
	for _, p := range s.probe {
		full := filepath.Join(s.dir, p)
		info, err := os.Stat(full)
		if err != nil {
			s.t.Fatalf("probe path %q: %v", p, err)
		}
		if rules.Included != nil {
			if call.Included == nil {
				call.Included = map[string]bool{}
			}
			call.Included[p] = rules.Included(full, info.IsDir())
		}
		if rules.Excluded != nil {
			if call.Excluded == nil {
				call.Excluded = map[string]bool{}
			}
			call.Excluded[p] = rules.Excluded(full, info.IsDir())
		}
	}
}

// Say shows the real terminal card and presses Enter, or CTRL+C when the case
// interrupts its say: message.
func (s *promptState) Say(ctx context.Context, message, task string) error {
	key := tea.KeyEnter
	if s.interrupt == interruptSay {
		key = tea.KeyCtrlC
	}
	terminal := tui.Terminal{Keys: func(_ string, press func(tea.KeyMsg) string) {
		press(tea.KeyMsg{Type: key})
	}}
	if err := terminal.Say(ctx, message, task); err != nil {
		return err
	}
	s.record(PromptCall{Type: "say", Info: message, Task: task})
	return nil
}
