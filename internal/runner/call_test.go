package runner

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jakesmd/hobnob/internal/config"
	"github.com/jakesmd/hobnob/internal/runevents"
	"github.com/jakesmd/hobnob/internal/scope"
	"github.com/jakesmd/hobnob/internal/tui"
)

func TestExecCall_Soft_DoesNotSwallowInterrupt(t *testing.T) {
	// given a soft: true call step whose child task is interrupted by ctx
	// cancellation, when executed, then the interrupt still propagates (why:
	// soft: true is meant to tolerate ordinary command failures, not mask a
	// user-requested shutdown as false success)

	// Arrange
	cfg := &config.ConfigFile{
		Tasks: map[string]config.Task{
			"t": {Steps: []config.Step{
				{Kind: config.KindCall, CallTarget: "child", Soft: true},
			}},
			"child": {Steps: []config.Step{
				{Kind: config.KindRun, Command: shellCommand(t, "sleep 5")},
			}},
		},
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	// Act
	err := ExecuteTask(ctx, "t", scope.New(), nil, cfg, true, t.TempDir(), runevents.New(), tui.NewRunLog(os.Stdout, os.Stderr), TerminalPrompts())

	// Assert
	if !errors.Is(err, ErrInterrupted) {
		t.Fatalf("expected ErrInterrupted to survive soft:true, got: %v", err)
	}
}
