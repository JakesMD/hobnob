package e2e

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// setupCase runs --setup for $SHELL in a home of its own, as though hobnob
// were installed in home/.local/bin. It returns the case and the home.
func setupCase(t *testing.T, shell string, tty bool, args ...string) (Case, string) {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	return Case{
		Files:    Files{},
		Args:     append([]string{"--setup"}, args...),
		Env:      map[string]string{"SHELL": shell, "HOBNOB_EXE": filepath.Join(home, ".local", "bin", "hobnob")},
		TTY:      tty,
		Discover: true,
	}, home
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// bashRC is the file a bash login shell reads on this platform.
func bashRC(home string) string {
	if runtime.GOOS == "darwin" {
		return filepath.Join(home, ".bash_profile")
	}
	return filepath.Join(home, ".bashrc")
}

func TestE2E_Setup_AsksForTheShellAndCompletion(t *testing.T) {
	// given a terminal, when --setup runs, then it asks for the shell and
	// about completion and ends on a message (why: setup is a hobnob task,
	// so a new user's first contact is a hobnob prompt)
	// Arrange
	c, _ := setupCase(t, "/usr/bin/fish", true)
	c.Answers = map[string][]string{"SHELL_NAME": {"fish"}, "COMPLETION": {"yes"}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Prompted(t, "SHELL_NAME", "COMPLETION", "")
	if p := res.Prompts[0]; strings.Join(p.Items, ",") != "zsh,bash,fish" {
		t.Errorf("shell prompt options %q", p.Items)
	}
	if p := res.Prompts[2]; p.Type != "say" {
		t.Errorf("setup should end on a say:, got %+v", p)
	}
}

func TestE2E_Setup_WritesPATHAndCompletionToItsOwnFile(t *testing.T) {
	// given $SHELL is zsh, when --setup takes its defaults, then PATH and
	// completion go to ~/.config/hobnob/init.zsh and .zshrc sources it (why:
	// the defaults are the detected shell with completion on, and the rc file
	// only ever gains one line)
	// Arrange
	c, home := setupCase(t, "/bin/zsh", false, "--no-input")

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	init := readFile(t, filepath.Join(home, ".config", "hobnob", "init.zsh"))
	wantPath := `export PATH="` + filepath.Join(home, ".local", "bin") + `:$PATH"`
	if !strings.Contains(init, wantPath) || !strings.Contains(init, `eval "$(hobnob completion zsh)"`) {
		t.Errorf("init.zsh:\n%s", init)
	}
	if got := readFile(t, filepath.Join(home, ".zshrc")); !strings.Contains(got, `source "$HOME/.config/hobnob/init.zsh"`) {
		t.Errorf(".zshrc:\n%s", got)
	}
}

// Mutation: drop the `if:` grep guard from setup.yml's rc step
func TestE2E_Setup_RerunKeepsTheUsersLinesAndAddsTheSourceLineOnce(t *testing.T) {
	// given an rc file with the user's own lines, when --setup runs twice,
	// then their lines stay and the source line appears once (why: setup
	// can be run as often as you like)
	// Arrange
	c, home := setupCase(t, "/bin/zsh", false, "--no-input")
	rc := filepath.Join(home, ".zshrc")
	if err := os.WriteFile(rc, []byte("alias ll='ls -l'"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Act
	Run(t, c).OK(t)
	res := Run(t, c)

	// Assert
	res.OK(t)
	want := "alias ll='ls -l'\n" + `source "$HOME/.config/hobnob/init.zsh"` + "\n"
	if got := readFile(t, rc); got != want {
		t.Errorf(".zshrc = %q, want %q", got, want)
	}
}

// Mutation: drop the `if:` from setup.yml's completion-lines set:
func TestE2E_Setup_CompletionNoLeavesOnlyPATH(t *testing.T) {
	// given completion was on, when --setup runs with COMPLETION=no, then
	// the init file holds only the PATH line (why: the init file is rewritten
	// whole, so turning completion off really turns it off)
	// Arrange
	c, home := setupCase(t, "/bin/zsh", false, "--no-input")
	Run(t, c).OK(t)
	c.Args = append(c.Args, "COMPLETION=no")

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	if init := readFile(t, filepath.Join(home, ".config", "hobnob", "init.zsh")); strings.Contains(init, "completion") {
		t.Errorf("init.zsh still loads completion:\n%s", init)
	}
}

// Mutation: drop the unknown-shell fallback set: from setup.yml
func TestE2E_Setup_AnUnknownShellIsOfferedBash(t *testing.T) {
	// given a $SHELL hobnob can't set up, when --setup takes its defaults,
	// then it sets up bash, in the rc file a bash login shell reads here
	// (why: an install must never fail at its last step over the shell)
	// Arrange
	c, home := setupCase(t, "/bin/tcsh", false, "--no-input")

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	if got := readFile(t, bashRC(home)); !strings.Contains(got, `source "$HOME/.config/hobnob/init.bash"`) {
		t.Errorf("%s:\n%s", bashRC(home), got)
	}
}

func TestE2E_Setup_EndsBySayingHowToReload(t *testing.T) {
	// given a finished setup, when it ends, then it names the rc file to
	// source (why: the current terminal doesn't have hobnob on its PATH yet)
	// Arrange
	c, home := setupCase(t, "/bin/zsh", false, "--no-input")

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "source "+filepath.Join(home, ".zshrc"))
}
