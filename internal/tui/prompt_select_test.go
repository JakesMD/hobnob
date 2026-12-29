package tui

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/config"
	"github.com/jakesmd/hobnob/internal/value"

	tea "github.com/charmbracelet/bubbletea"
)

func menu(varName, info string, items []string, multi bool, picks ...string) promptModel {
	entry := config.GetEntry{VarName: varName, Info: info, FromList: items, Multi: multi}
	switch {
	case len(picks) > 0 && multi:
		entry.DefaultTmpl = defaultOf(picks)
	case len(picks) > 0:
		entry.DefaultTmpl = defaultOf(picks[0])
	}
	return newPromptModel(asked(entry))
}

func TestNewPromptModel_MultiWithDefault_PreSelectsDefault(t *testing.T) {
	// given multi-select whose picks hold the second item,
	// when model is initialized, then that item is pre-selected
	// (why: default must be toggled on at open, not just cursor-positioned)

	// Act
	model := menu("RELEASES", "", []string{"v0.1.0", "v0.2.0", "v0.3.0"}, true, "v0.2.0")

	// Assert
	if !model.selected[1] {
		t.Errorf("selected[1]: got false, want true (why: default item v0.2.0 at index 1 must be pre-checked)")
	}
	if model.cursor != 1 {
		t.Errorf("cursor: got %d, want 1", model.cursor)
	}
}

func TestNewPromptModel_SingleWithDefault_DoesNotPreSelect(t *testing.T) {
	// given single-select with a default value, when model initialized, then selected map is empty
	// (why: single-select uses cursor position, not selected map)

	// Act
	model := menu("ENV", "", []string{"staging", "production"}, false, "production")

	// Assert
	if len(model.selected) != 0 {
		t.Errorf("selected: got %v, want empty (why: single-select must not pre-populate selected map)", model.selected)
	}
	if model.cursor != 1 {
		t.Errorf("cursor: got %d, want 1", model.cursor)
	}
}

// Mutation: drop the empty-picks refusal in ask.Question.shaped
func TestPromptModel_MultiEnter_NoSelections(t *testing.T) {
	// given a required multi-select with no items toggled, when enter pressed, then the prompt stays open with the judge's refusal on its error line (why: without optional an empty list is no answer)
	// Arrange
	model := menu("TAGS", "", []string{"a", "b", "c"}, true)

	// Act
	model = pressSel(model, tea.KeyMsg{Type: tea.KeyEnter})

	// Assert
	if model.done || !strings.Contains(model.View(), "✗ pick at least one option") {
		t.Errorf("done=%v view %q, want the prompt open with the refusal", model.done, model.View())
	}
}

func pressSel(model promptModel, msg tea.KeyMsg) promptModel {
	next, _ := model.Update(msg)
	return next.(promptModel)
}

func typeInto(model promptModel, text string) promptModel {
	for _, r := range text {
		key := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
		if r == ' ' {
			key = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{r}}
		}
		model = pressSel(model, key)
	}
	return model
}

func numberedItems(count int) []string {
	items := make([]string, count)
	for i := range items {
		items[i] = fmt.Sprintf("item-%02d", i+1)
	}
	return items
}

func TestPromptModel_TypingFiltersAndPutsBestMatchFirst(t *testing.T) {
	// given a menu, when letters are typed and enter pressed, then the best fuzzy match is chosen, not the first item in the list
	// (why: ranking by match quality, not list order, is what makes typing worth it)
	// Arrange
	model := menu("ENV", "", []string{"staging", "pre-ordered-nodes", "production"}, false)

	// Act
	model = typeInto(model, "prod")
	model = pressSel(model, tea.KeyMsg{Type: tea.KeyEnter})

	// Assert
	if model.answer.String() != "production" {
		t.Errorf("value: got %q, want production (why: the contiguous match outranks the scattered one)", model.answer.String())
	}
}

func TestPromptModel_SpaceFirstDoesNotStartAFilter(t *testing.T) {
	// given a single menu with an empty filter, when space is pressed, then no filter line appears and every item still lists
	// (why: a leading space is not a filter, so a stray space cannot hide the menu)
	// Arrange
	model := menu("ENV", "", []string{"a", "b"}, false)

	// Act
	model = typeInto(model, " ")
	view := model.View()

	// Assert
	if strings.Contains(view, "▏") {
		t.Errorf("got %q, want no filter line", view)
	}
}

func TestPromptModel_SpaceAfterFirstCharacterIsAFilterCharacter(t *testing.T) {
	// given a filter that already has a letter, when space then more letters are typed, then the filter holds the space
	// (why: space is only a key while there is no text, so a filter can contain spaces)
	// Arrange
	model := menu("ENV", "", []string{"ab", "a b"}, false)

	// Act
	model = typeInto(model, "a b")
	model = pressSel(model, tea.KeyMsg{Type: tea.KeyEnter})

	// Assert
	if model.answer.String() != "a b" {
		t.Errorf("value: got %q, want %q", model.answer.String(), "a b")
	}
}

func TestPromptModel_QDoesNotQuit(t *testing.T) {
	// given a menu, when q is typed, then it filters and the menu stays open
	// (why: q is a filter letter now; ctrl+c is the only abort)
	// Arrange
	model := menu("ENV", "", []string{"queue", "other"}, false)

	// Act
	model = typeInto(model, "q")

	// Assert
	if model.quit {
		t.Errorf("quit: got true, want false")
	}
	if !strings.Contains(model.View(), "› q") {
		t.Errorf("got %q, want the filter line to show q", model.View())
	}
}

func TestPromptModel_CtrlCAborts(t *testing.T) {
	// given a menu, when ctrl+c is pressed, then it aborts
	// (why: ctrl+c is the only abort key)
	// Arrange
	model := menu("ENV", "", []string{"a"}, false)

	// Act
	model = pressSel(model, tea.KeyMsg{Type: tea.KeyCtrlC})

	// Assert
	if !model.quit {
		t.Errorf("quit: got false, want true")
	}
}

func TestPromptModel_EscClearsFilterThenSkipsWhenOptional(t *testing.T) {
	// given an optional menu with filter text, when esc is pressed twice, then the first clears the filter and the second skips
	// (why: esc backs out one level at a time, so a skip never throws away typing by surprise)
	// Arrange
	model := menu("ENV", "", []string{"alpha", "beta"}, false)
	model.question.Optional = true
	model = typeInto(model, "al")

	// Act
	model = pressSel(model, tea.KeyMsg{Type: tea.KeyEsc})
	afterFirst := model

	model = pressSel(model, tea.KeyMsg{Type: tea.KeyEsc})

	// Assert
	if afterFirst.filter != "" || afterFirst.done {
		t.Errorf("after first esc: filter %q done %v, want cleared and still open", afterFirst.filter, afterFirst.done)
	}
	if !model.done || !model.answer.IsEmpty() {
		t.Errorf("after second esc: done %v answer %v, want done with no answer", model.done, model.answer.Any())
	}
}

func TestPromptModel_EscDoesNothingWhenRequired(t *testing.T) {
	// given a required menu, when esc is pressed, then it stays open
	// (why: only optional prompts can be skipped)
	// Arrange
	model := menu("ENV", "", []string{"a"}, false)

	// Act
	model = pressSel(model, tea.KeyMsg{Type: tea.KeyEsc})

	// Assert
	if model.done {
		t.Errorf("done: got true, want false")
	}
}

func TestPromptModel_MultiEnterWithTextTicksAndSelectionSurvivesFiltering(t *testing.T) {
	// given a multi menu, when a match is ticked with enter, the search changed and another match ticked, then enter returns both in list order
	// (why: a pick made under one search must not vanish when the search changes)
	// Arrange
	model := menu("TAGS", "", []string{"alpha", "beta", "gamma"}, true)
	model = typeInto(model, "gam")
	model = pressSel(model, tea.KeyMsg{Type: tea.KeyEnter})
	model = typeInto(model, "alp")
	model = pressSel(model, tea.KeyMsg{Type: tea.KeyEnter})

	// Act
	model = pressSel(model, tea.KeyMsg{Type: tea.KeyEnter})

	// Assert
	want := []any{"alpha", "gamma"}
	if !reflect.DeepEqual(model.answer.Any(), want) {
		t.Errorf("answer: got %v, want %v", model.answer.Any(), want)
	}
}

func TestPromptModel_FailingCheckStaysInPromptAndShowsError(t *testing.T) {
	// given a menu whose check rejects the choice, when enter is pressed, then the prompt stays open with the validation error shown, and a passing choice then completes it
	// (why: the menu must not close and reopen silently when a check fails)
	// Arrange
	model := menu("ENV", "", []string{"bad", "good"}, false)
	model.question.Checks = []ask.Check{func(v value.Value) (string, error) {
		if v.String() == "good" {
			return "", nil
		}
		return `validation failed: ENV == "good"`, nil
	}}

	// Act
	model = pressSel(model, tea.KeyMsg{Type: tea.KeyEnter})
	afterBad := model
	model = pressSel(model, tea.KeyMsg{Type: tea.KeyDown})
	model = pressSel(model, tea.KeyMsg{Type: tea.KeyEnter})

	// Assert
	if afterBad.done || !strings.Contains(afterBad.View(), `✗ validation failed: ENV == "good"`) {
		t.Errorf("after bad: done %v view %q, want open with the error line", afterBad.done, afterBad.View())
	}
	if !model.done || model.answer.String() != "good" {
		t.Errorf("after good: done %v value %q, want done with good", model.done, model.answer.String())
	}
}

func TestPromptModel_View(t *testing.T) {
	// given menus in various states, when rendered, then the card shows the right body, window and hints
	// (why: the filter line, more-lines and nothing-matches states are what people navigate by)
	long := numberedItems(15)
	scrolled := menu("PICK", "", long, false, "item-15")
	tests := []struct {
		name     string
		model    promptModel
		wantHas  []string
		wantLack []string
	}{
		{
			name:     "given a short menu with no filter text, when rendered, then there is no filter line and the hints offer filtering",
			model:    menu("ENV", "Where to?", []string{"staging", "production"}, false),
			wantHas:  []string{"╭─ ", "ENV", "│  Where to?", "▶ staging", "  production", "type to filter • ↑↓ move • enter select"},
			wantLack: []string{"▏", "more", "esc skip", "space"},
		},
		{
			name:     "given a long menu, when rendered, then ten rows show with a down-more line",
			model:    menu("PICK", "", long, false),
			wantHas:  []string{"item-10", "↓ 5 more"},
			wantLack: []string{"item-11", "↑ 5"},
		},
		{
			name:     "given the cursor at the end of a long menu, when rendered, then the window follows it with an up-more line",
			model:    scrolled,
			wantHas:  []string{"↑ 5 more", "item-15"},
			wantLack: []string{"item-05", "↓ 5"},
		},
		{
			name:     "given a filter matching nothing, when rendered, then nothing matches shows under the filter line",
			model:    typeInto(menu("PICK", "", long, false), "zzz"),
			wantHas:  []string{"› zzz▏", "───", "nothing matches"},
			wantLack: []string{"item-01"},
		},
		{
			name:    "given a multi menu with no text, when rendered, then the hints name space tick and enter confirm",
			model:   menu("TAGS", "", []string{"a", "b"}, true),
			wantHas: []string{"type to filter • ↑↓ move • space tick • enter confirm", "○ a"},
		},
		{
			name:    "given a multi menu with the highlighted row ticked, when rendered, then the hints name space untick",
			model:   pressSel(menu("TAGS", "", []string{"a", "b"}, true), tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}),
			wantHas: []string{"space untick • enter confirm", "◉ a"},
		},
		{
			name:     "given a multi menu with search text, when rendered, then enter ticks and esc clears",
			model:    typeInto(menu("TAGS", "", []string{"a", "b"}, true), "b"),
			wantHas:  []string{"type to filter • ↑↓ move • enter tick • esc clear"},
			wantLack: []string{"space", "confirm"},
		},
		{
			name:    "given a single menu with search text, when rendered, then enter selects and esc clears",
			model:   typeInto(menu("TAGS", "", []string{"a", "b"}, false), "b"),
			wantHas: []string{"enter select • esc clear"},
		},
		{
			name: "given an optional menu, when rendered, then the title and hints say it can be skipped",
			model: func() promptModel {
				m := menu("ENV", "", []string{"a"}, false)
				m.question.Optional = true
				return m
			}(),
			wantHas: []string{"(optional)", "esc skip"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Arrange
			model := test.model

			// Act
			got := model.View()

			// Assert
			for _, want := range test.wantHas {
				if !strings.Contains(got, want) {
					t.Errorf("got %q, want it to contain %q", got, want)
				}
			}
			for _, lack := range test.wantLack {
				if strings.Contains(got, lack) {
					t.Errorf("got %q, want it to NOT contain %q", got, lack)
				}
			}
		})
	}
}

// Mutation: drop the "check failed:" prefix from a check's error in ask.Question.checked
func TestPromptModel_ErroringCheckShowsItsError(t *testing.T) {
	// given a menu whose check errors, when enter is pressed, then the prompt stays open and the error line shows the evaluation error
	// (why: a broken check must explain itself instead of rejecting every answer silently)
	// Arrange
	model := menu("ENV", "", []string{"a", "b"}, false)
	model.question.Checks = []ask.Check{func(value.Value) (string, error) { return "", errors.New("boom") }}

	// Act
	model = pressSel(model, tea.KeyMsg{Type: tea.KeyEnter})

	// Assert
	if model.done || !strings.Contains(model.View(), "✗ check failed: boom") || strings.Contains(model.View(), "validation failed") {
		t.Errorf("done %v view %q, want open with the check's error", model.done, model.View())
	}
}

// Mutation: let enter with nothing toggled on an optional multi menu go through the check (ask.Question.shaped)
func TestPromptModel_OptionalMultiEnterWithNothingToggledSkips(t *testing.T) {
	// given an optional multi menu with nothing toggled, when enter is pressed, then it ends with no answer
	// (why: [] is no answer, like esc)
	// Arrange
	model := menu("TAGS", "", []string{"a", "b"}, true)
	model.question.Optional = true

	// Act
	model = pressSel(model, tea.KeyMsg{Type: tea.KeyEnter})

	// Assert
	if !model.done || !reflect.DeepEqual(model.answer.Any(), []any{}) {
		t.Errorf("done %v answer %v, want done with no answer", model.done, model.answer.Any())
	}
}

func TestPromptModel_MultiSpaceWithNoTextTicksAndUnticksTheHighlightedRow(t *testing.T) {
	// given a multi menu, when space is pressed twice on a row, then the first ticks it and the second unticks it
	// (why: space is the key for a row while there is no text)
	// Arrange
	model := menu("TAGS", "", []string{"a", "b"}, true)
	space := tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}

	// Act
	ticked := pressSel(model, space)
	tickedView := ticked.View()
	unticked := pressSel(ticked, space)

	// Assert
	if !strings.Contains(tickedView, "◉ a") || strings.Contains(tickedView, "▏") || strings.Contains(unticked.View(), "◉") {
		t.Errorf("ticked %q unticked %q, want a ticked then unticked with no search", tickedView, unticked.View())
	}
}

// Mutation: confirm instead of ticking when a multi menu has search text in tui.promptModel.confirm
func TestPromptModel_MultiEnterWithTextTicksClearsTheSearchAndLandsOnTheRow(t *testing.T) {
	// given a multi menu, when a match is typed and enter pressed, then the row is ticked, the search is gone and the cursor is on it in the full list, so a second enter confirms
	// (why: the person sees what they ticked and can confirm straight away)
	// Arrange
	model := menu("TAGS", "", []string{"alpha", "beta", "gamma"}, true)
	model = typeInto(model, "gam")

	// Act
	model = pressSel(model, tea.KeyMsg{Type: tea.KeyEnter})
	view := model.View()
	model = pressSel(model, tea.KeyMsg{Type: tea.KeyEnter})

	// Assert
	if !strings.Contains(view, "▶ ◉ gamma") || !strings.Contains(view, "○ alpha") || strings.Contains(view, "▏") {
		t.Errorf("view %q, want the full list with the cursor on a ticked gamma and no search", view)
	}
	if want := []any{"gamma"}; !reflect.DeepEqual(model.answer.Any(), want) {
		t.Errorf("answer: got %v, want %v", model.answer.Any(), want)
	}
}

// Mutation: let tab tick a row in tui.promptModel.Update
func TestPromptModel_TabDoesNothingInAMenu(t *testing.T) {
	// given a multi menu, when tab is pressed, then nothing is ticked
	// (why: tab belongs to the pickers; menus use space and enter)
	// Arrange
	model := menu("TAGS", "", []string{"a", "b"}, true)

	// Act
	model = pressSel(model, tea.KeyMsg{Type: tea.KeyTab})

	// Assert
	if strings.Contains(model.View(), "◉") {
		t.Errorf("got %q, want nothing ticked", model.View())
	}
}

func TestPromptModel_EscOrBackspaceClearingASearchMovesTheCursorToTheFirstOption(t *testing.T) {
	// given a menu searched down to its last option, when the search is cleared by backspace or esc, then the cursor is on the first option
	// (why: the list is whole again, so the person starts from its top)
	tests := map[string]tea.KeyMsg{
		"backspace": {Type: tea.KeyBackspace},
		"esc":       {Type: tea.KeyEsc},
	}
	for name, key := range tests {
		t.Run(name, func(t *testing.T) {
			// Arrange
			model := typeInto(menu("ENV", "", []string{"alpha", "beta"}, false), "b")

			// Act
			model = pressSel(model, key)

			// Assert
			if !strings.Contains(model.View(), "▶ alpha") {
				t.Errorf("got %q, want the cursor on alpha", model.View())
			}
		})
	}
}
