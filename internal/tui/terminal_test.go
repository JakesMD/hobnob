package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jakesmd/hobnob/internal/ask"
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
		{"text box", newPromptModel(ask.Question{})},
		{"menu", newPromptModel(ask.Question{Options: []string{"a"}})},
		{"picker", newPathModel(ask.Question{Path: &ask.PathRules{Invoke: t.TempDir()}})},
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
