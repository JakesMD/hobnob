// Package app holds hobnob's CLI body — everything cmd/hobnob's main() used
// to do beyond signal handling and os.Exit. It exists so tests (in
// internal/e2e) can drive a real, repeatable run via App.Run without an
// os/exec subprocess, and so the two seams that need faking in tests
// (terminal detection, the interactive task picker) are struct fields instead
// of package-level vars.
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/jakesmd/hobnob/internal/cli"
	"github.com/jakesmd/hobnob/internal/config"
	"github.com/jakesmd/hobnob/internal/runner"
	"github.com/jakesmd/hobnob/internal/scope"
	"github.com/jakesmd/hobnob/internal/tui"

	cterm "github.com/charmbracelet/x/term"
)

// ErrSilent signals the caller to exit 1 without printing — Run already
// printed the failure itself, as a "hobnob ✗" line when it came before any
// task ran.
var ErrSilent = errors.New("")

// App is the CLI body. Construct with New for real use; tests build one
// directly to substitute IsTerminal, SelectTask and TerminalPrompts.
type App struct {
	Version    string
	IsTerminal func() bool
	// Screen returns the terminal a run is watched on, or nil when stdout is
	// piped. A nil func means piped.
	Screen     func() *tui.Screen
	SelectTask func(ctx context.Context, tasks []tui.TaskItem) (string, error)
	// TerminalPrompts draws a terminal run's prompts.
	TerminalPrompts runner.Prompts
	// OpenBrowser opens url in the default browser for --browser.
	OpenBrowser func(url string) error
}

// New builds an App wired to the real terminal and the real interactive task
// picker.
func New(version string) *App {
	return &App{
		Version: version,
		IsTerminal: func() bool {
			return cterm.IsTerminal(os.Stdin.Fd())
		},
		Screen:          tui.StdoutScreen,
		SelectTask:      tui.PromptTaskSelect,
		TerminalPrompts: tui.Terminal{},
		OpenBrowser:     openBrowser,
	}
}

// loadConfig parses the taskfile at path and loads its scope — the root
// file's and every module's.
func loadConfig(ctx context.Context, path string, cliVars map[string]string, invDir string) (*config.ConfigFile, *scope.Scope, scope.FileScopes, error) {
	cfg, err := config.ParseConfig(path)
	if err != nil {
		return nil, nil, nil, err
	}
	rootScope, fileScopes, err := scope.Load(ctx, cfg, cliVars, invDir)
	if err != nil {
		return nil, nil, nil, err
	}
	return cfg, rootScope, fileScopes, nil
}

// failSilently prints a failure the run didn't already log, and turns any
// failure into ErrSilent.
func failSilently(err error) error {
	if err == nil {
		return nil
	}
	if !runner.Reported(err) {
		tui.HobnobError(os.Stderr, err.Error())
	}
	return ErrSilent
}

// Run is the CLI body: parse args, load the taskfile, dispatch. It never
// reads os.Args or calls os.Exit, so it's safe to call repeatedly from a
// single test process.
func (a *App) Run(ctx context.Context, args []string) error {
	err := a.run(ctx, args)
	if err != nil && !errors.Is(err, ErrSilent) {
		tui.HobnobError(os.Stderr, err.Error())
		return ErrSilent
	}
	return err
}

func (a *App) run(ctx context.Context, args []string) error {
	fileFlag, args, err := extractFileFlag(args)
	if err != nil {
		return err
	}
	useDemo, args := extractDemoFlag(args)
	flagQuiet, args := extractFlag(args, "--quiet", "-q")
	browserMode, args := extractFlag(args, "--browser")
	port, args, err := extractPortFlag(args)
	if err != nil {
		return err
	}
	fe, err := a.frontEnd(browserMode, port, flagQuiet || os.Getenv("HOBNOB_QUIET") == "1", args)
	if err != nil {
		return err
	}
	defer fe.Close()
	if useDemo && fileFlag != "" {
		return fmt.Errorf("--demo and --file are alternative taskfile sources; pass only one")
	}

	if len(args) > 0 {
		switch args[0] {
		case "--version":
			fmt.Fprintln(os.Stdout, "hobnob "+cli.DisplayVersion(a.Version))
			return nil
		case "--upgrade":
			return selfUpgrade(a.Version)
		case "--setup":
			return a.runSetup(ctx, fe, args[1:])
		case "completion":
			if len(args) < 2 {
				return fmt.Errorf("usage: hobnob completion [bash|zsh|fish]")
			}
			script, err := cli.CompletionScript(args[1])
			if err != nil {
				return err
			}
			fmt.Print(script)
			return nil
		}
		if args[0] != "--list" && strings.HasPrefix(args[0], "_") {
			return fmt.Errorf("task %q is internal and cannot be called directly", args[0])
		}
	}

	invDir, err := os.Getwd()
	if err != nil {
		return err
	}

	if len(args) < 1 {
		if useDemo {
			cfg, scope, fileScopes, err := loadDemoConfig(ctx, nil, invDir)
			if err != nil {
				return err
			}
			announceDemo()
			return a.selectAndRun(ctx, fe, taskfile{scope, fileScopes, cfg, a.defaultNoPrompts()}, false)
		}
		tfPath, _ := resolveTaskfile(fileFlag, invDir) // error = "not found"; tfPath=="" handles it below
		if tfPath != "" {
			cfg, scope, fileScopes, err := loadConfig(ctx, tfPath, nil, invDir)
			if err != nil {
				return err
			}
			tf := taskfile{scope, fileScopes, cfg, a.defaultNoPrompts()}
			if _, ok := cfg.Tasks["default"]; ok && !fe.AlwaysPicks() {
				return a.execTask(ctx, fe, "default", tf)
			}
			return a.selectAndRun(ctx, fe, tf, true)
		}
		cli.PrintUsage(os.Stdout, a.Version)
		return nil
	}

	if useDemo {
		noPrompts, cliVars, argErr := a.parseTaskArgs(args[1:])
		if argErr != nil {
			return fmt.Errorf("invalid argument %w", argErr)
		}
		cfg, scope, fileScopes, err := loadDemoConfig(ctx, cliVars, invDir)
		if err != nil {
			return err
		}
		announceDemo()
		if isListingFlag(args[0]) {
			return a.runListingFlag(ctx, fe, args, taskfile{scope, fileScopes, cfg, false})
		}
		return a.execTask(ctx, fe, args[0], taskfile{scope, fileScopes, cfg, noPrompts})
	}

	taskfilePath, err := resolveTaskfile(fileFlag, invDir)
	if err != nil {
		return err
	}

	if isListingFlag(args[0]) {
		cfg, scope, fileScopes, err := loadConfig(ctx, taskfilePath, nil, invDir)
		if err != nil {
			return err
		}
		return a.runListingFlag(ctx, fe, args, taskfile{scope, fileScopes, cfg, false})
	}

	taskName := args[0]
	noPrompts, cliVars, err := a.parseTaskArgs(args[1:])
	if err != nil {
		return fmt.Errorf("invalid argument %w", err)
	}

	cfg, scope, fileScopes, err := loadConfig(ctx, taskfilePath, cliVars, invDir)
	if err != nil {
		return err
	}

	return a.execTask(ctx, fe, taskName, taskfile{scope, fileScopes, cfg, noPrompts})
}

// isListingFlag reports whether arg is one of the flags that inspect a
// taskfile rather than run something out of it.
func isListingFlag(arg string) bool {
	return arg == "--list" || arg == "--help" || arg == "--select"
}

// runListingFlag dispatches the --list/--help/--select trio against an
// already-loaded taskfile, so the real and built-in-demo paths can't drift.
func (a *App) runListingFlag(ctx context.Context, fe frontEnd, args []string, tf taskfile) error {
	switch args[0] {
	case "--help":
		return cli.PrintHelp(tf.cfg, tf.scope, os.Stdout, a.Version)
	case "--select":
		tf.noPrompts = a.defaultNoPrompts() || hasNoInputFlag(args[1:])
		return a.selectAndRun(ctx, fe, tf, false)
	default:
		return cli.ListTasks(tf.cfg, tf.scope, os.Stdout)
	}
}
