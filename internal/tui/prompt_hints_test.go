package tui

import (
	"strings"
	"testing"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/config"

	tea "github.com/charmbracelet/bubbletea"
)

func branchesWithHints() ask.Question {
	return asked(config.GetEntry{
		VarName:   "BRANCH",
		FromList:  []string{"main", "fix/crash-on-start", "develop"},
		FromHints: []string{"2 hours ago", "last week", ""},
	})
}

func TestPromptModel_HintsLineUpInAColumnBesideTheNames(t *testing.T) {
	// given a menu where two options have hints, when it draws, then the hints start in one column after the longest name and an option without one is just its name
	// (why: hints are compared at a glance, so they must line up)
	// Arrange
	model := newPromptModel(branchesWithHints())

	// Act
	view := model.View()

	// Assert
	for _, line := range []string{
		"▶ main                2 hours ago",
		"  fix/crash-on-start  last week",
		"  develop ",
	} {
		if !strings.Contains(view, line) {
			t.Errorf("view %q, want it to contain %q", view, line)
		}
	}
}

// Mutation: stop cutting a hint off with … in tui.promptModel.renderRow
func TestPromptModel_LongHintIsCutOffWithAnEllipsisSoTheRowStaysOnOneLine(t *testing.T) {
	// given a narrow terminal and a hint longer than the room left, when the menu draws, then the hint ends in … and no row wraps
	// (why: each option must stay on one line)
	// Arrange
	q := branchesWithHints()
	q.Hints["main"] = "the tip of the default branch, pushed two hours ago"
	model := newPromptModel(q)
	next, _ := model.Update(tea.WindowSizeMsg{Width: 50, Height: 20})

	// Act
	view := next.(promptModel).View()

	// Assert
	if !strings.Contains(view, "▶ main                the tip of the defaul…") {
		t.Errorf("view %q, want the main hint cut off with …", view)
	}
	if strings.Contains(view, "two hours") {
		t.Errorf("view %q, want the long hint cut off", view)
	}
}

// Mutation: leave the hint out of the joined text in tui.promptModel.rows or the page's optionText
func TestPromptModel_SearchMatchesTheHintAndAcrossNameAndHint(t *testing.T) {
	// given a menu with hints, when typing letters found only in a hint, then that option is chosen, and when typing letters spread over a name and its hint, then it is found too
	// (why: search runs over the name and hint joined by a space)
	// Arrange
	hintOnly := newPromptModel(branchesWithHints())
	across := newPromptModel(branchesWithHints())

	// Act
	hintOnly = typeInto(hintOnly, "week")
	hintOnly = pressSel(hintOnly, tea.KeyMsg{Type: tea.KeyEnter})
	across = typeInto(across, "mnhours")
	across = pressSel(across, tea.KeyMsg{Type: tea.KeyEnter})

	// Assert
	if got := hintOnly.answer.String(); got != "fix/crash-on-start" {
		t.Errorf("hint-only search chose %q, want fix/crash-on-start", got)
	}
	if got := across.answer.String(); got != "main" {
		t.Errorf("across search chose %q, want main", got)
	}
}
