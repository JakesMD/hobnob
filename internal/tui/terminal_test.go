package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jakesmd/hobnob/internal/config"
)

func TestCtrlCAtAPromptIsAnInterruption(t *testing.T) {
	// given a prompt on the terminal, when CTRL+C is pressed, then its error is
	// an interruption (why: the terminal is in raw mode, so no signal arrives
	// and the key press is all there is)
	// Arrange
	tests := []struct {
		name  string
		model tea.Model
	}{
		{"text box", newPromptModel(asked(config.GetEntry{VarName: "X"}))},
		{"closed menu", newPromptModel(asked(config.GetEntry{VarName: "X", FromList: []string{"a"}}))},
		{"freeform menu", newPromptModel(asked(config.GetEntry{VarName: "X", FromList: []string{"a"}, Freeform: true}))},
		{"multi text", newPromptModel(asked(config.GetEntry{VarName: "X", Multi: true}))},
		{"picker", newPathModel(asked(config.GetEntry{VarName: "X", Type: config.GetTypeFile}))},
		{"say", newSayModel(card{})},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Act
			pressed, _ := test.model.Update(tea.KeyMsg{Type: tea.KeyCtrlC})

			// Assert
			if err := pressed.(interface{ finished() error }).finished(); !IsInterrupted(err) {
				t.Errorf("finished() = %v, want an interruption", err)
			}
		})
	}
}
