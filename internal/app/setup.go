package app

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
)

// setupTaskfile is the taskfile `hobnob --setup` runs. The repo's own
// hobnob.yml imports the same file as a module, so a source install sets up
// the shell in-process rather than by starting a second hobnob.
//
//go:embed setup.yml
var setupTaskfile []byte

// setupFileName is what the built-in setup taskfile calls itself in error
// messages; like the demo's, no file on disk backs it.
const setupFileName = "<built-in setup>"

// runSetup runs setup.yml's setup task with BIN_DIR defaulting to the
// running binary's directory, so it works before hobnob is on PATH.
func (a *App) runSetup(ctx context.Context, fe frontEnd, args []string) error {
	noPrompts, cliVars, err := a.parseTaskArgs(args)
	if err != nil {
		return fmt.Errorf("invalid argument %w", err)
	}
	if _, ok := cliVars["BIN_DIR"]; !ok {
		exe, err := executablePath()
		if err != nil {
			return err
		}
		cliVars["BIN_DIR"] = filepath.Dir(exe)
	}
	invDir, err := os.Getwd()
	if err != nil {
		return err
	}
	cfg, scope, fileScopes, err := loadBuiltinConfig(ctx, setupTaskfile, setupFileName, cliVars, invDir)
	if err != nil {
		return err
	}
	return a.execTask(ctx, fe, "setup", taskfile{scope, fileScopes, cfg, noPrompts})
}
