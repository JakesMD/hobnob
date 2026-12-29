package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jakesmd/hobnob/internal/config"
)

func TestTerminalFeedsAKeyScriptToTheRealPromptModel(t *testing.T) {
	// given a terminal with a key script in place of the keyboard, when the
	// script presses keys, then the prompt model shows and answers as it would
	// for a person, and shows nothing once closed (why: end-to-end tests are
	// only worth their keys if the real model reads them)
	// Arrange
	var opened, closed string
	terminal := Terminal{Keys: func(screen string, press func(tea.KeyMsg) string) {
		opened = screen
		press(tea.KeyMsg{Type: tea.KeyDown})
		closed = press(tea.KeyMsg{Type: tea.KeyEnter})
	}}

	// Act
	got, err := terminal.Ask(context.Background(), asked(config.GetEntry{VarName: "ENV", FromList: []string{"dev", "prod"}}))

	// Assert
	if err != nil || got.String() != "prod" {
		t.Errorf("Ask = %q, %v, want prod", got.String(), err)
	}
	if !strings.Contains(opened, "dev") || closed != "" {
		t.Errorf("opened %q, closed %q", opened, closed)
	}
}

func TestTerminalReadsCtrlCFromAKeyScriptAsAnInterruption(t *testing.T) {
	// given a key script that presses CTRL+C, when a prompt or a card is up,
	// then it ends as the keyboard's does (why: an interrupted run must stop
	// the same way however its keys arrive)
	// Arrange
	terminal := Terminal{Keys: func(_ string, press func(tea.KeyMsg) string) {
		press(tea.KeyMsg{Type: tea.KeyCtrlC})
	}}

	// Act
	_, askErr := terminal.Ask(context.Background(), asked(config.GetEntry{VarName: "NAME"}))
	sayErr := terminal.Say(context.Background(), "hello", "t")

	// Assert
	if !IsInterrupted(askErr) || !IsInterrupted(sayErr) {
		t.Errorf("errors %v, %v, want interruptions", askErr, sayErr)
	}
}

func TestTerminalFailsAPromptItsKeyScriptLeavesOpen(t *testing.T) {
	// given a key script that stops before the prompt closes, when it returns,
	// then the prompt fails instead of answering nothing (why: a test that
	// forgot a key must not pass with an empty answer)
	// Arrange
	terminal := Terminal{Keys: func(string, func(tea.KeyMsg) string) {}}

	// Act
	_, err := terminal.Ask(context.Background(), asked(config.GetEntry{VarName: "NAME"}))

	// Assert
	if !errors.Is(err, errScriptEnded) {
		t.Errorf("err = %v", err)
	}
}
