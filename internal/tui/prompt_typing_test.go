package tui

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/config"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func withColors(t *testing.T) {
	t.Helper()
	previous := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(termenv.ANSI)
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })
}

// highlighted is the runes the view draws in the match highlight, in order.
func highlighted(view string) string {
	var b strings.Builder
	for _, m := range regexp.MustCompile(`\x1b\[1;93m(.)\x1b\[0m`).FindAllStringSubmatch(view, -1) {
		b.WriteString(m[1])
	}
	return strings.ReplaceAll(b.String(), "▏", "")
}

func branchesEntry() config.GetEntry {
	return config.GetEntry{VarName: "B", FromList: []string{"main", "dev", "docs"}, Freeform: true}
}

func branchesFreeform() ask.Question { return asked(branchesEntry()) }

// Mutation: let a paste skip the search by sending it to the text input alone in tui.promptModel.Update
func TestPromptModel_PastedTextActsLikeTypingIt(t *testing.T) {
	// given a freeform menu with the cursor on main, when text that matches nothing is pasted, then the options are searched, the cursor lands on the typing row and enter stores the pasted text
	// (why: a paste is the same as typing the same text)
	// Arrange
	model := newPromptModel(branchesFreeform())

	// Act
	model = pressMsg(model, pasted("zzz"))
	view := model.View()
	model = pressSel(model, key(tea.KeyEnter))

	// Assert
	if !strings.Contains(view, "▶ other › zzz") {
		t.Errorf("view %q, want the cursor on the row holding zzz", view)
	}
	if model.answer.String() != "zzz" {
		t.Errorf("answer %q, want the pasted text", model.answer.String())
	}
}

// Mutation: recompute writing from the text alone when the cursor moves down in tui.promptModel.updateMenuWithTyping
func TestPromptModel_TextWrittenOnTheRowStaysWrittenWhenTheCursorLeavesAndComesBack(t *testing.T) {
	// given a freeform menu where "d" was written on the typing row, when the cursor goes up and down again and "e" is typed, then every option is still listed and enter stores "de"
	// (why: written text is an answer, not a search)
	// Arrange
	model := newPromptModel(branchesFreeform())
	for range 3 {
		model = pressSel(model, key(tea.KeyDown))
	}
	model = typeInto(model, "d")

	// Act
	model = pressSel(pressSel(model, key(tea.KeyUp)), key(tea.KeyDown))
	model = typeInto(model, "e")
	view := model.View()
	model = pressSel(model, key(tea.KeyEnter))

	// Assert
	if !strings.Contains(view, "main") || strings.Contains(view, "▏") {
		t.Errorf("view %q, want every option listed and no search line", view)
	}
	if model.answer.String() != "de" {
		t.Errorf("answer %q, want de", model.answer.String())
	}
}

// Mutation: search written text when the cursor is off the row in tui.promptModel.updateMenuWithTyping
func TestPromptModel_TextWrittenOnTheRowIsNotASearchWhenBackspaceEmptiesItAfterTheCursorLeft(t *testing.T) {
	// given a freeform menu where "d" was written on the row and the cursor went up, when backspace empties the text and "m" is typed, then the options are still unfiltered and enter stores "m"
	// (why: emptying written text keeps the row for writing)
	// Arrange
	model := newPromptModel(branchesFreeform())
	for range 3 {
		model = pressSel(model, key(tea.KeyDown))
	}
	model = pressSel(typeInto(model, "d"), key(tea.KeyUp))

	// Act
	model = typeInto(pressSel(model, key(tea.KeyBackspace)), "m")
	view := model.View()
	model = pressSel(model, key(tea.KeyEnter))

	// Assert
	if !strings.Contains(view, "dev") || strings.Contains(view, "▏") {
		t.Errorf("view %q, want every option listed and no search line", view)
	}
	if model.answer.String() != "m" {
		t.Errorf("answer %q, want m", model.answer.String())
	}
}

// Mutation: show an unedited secret default as one dot per rune off the row in tui.promptModel.typingView
func TestPromptModel_AnUneditedSecretDefaultShowsAsFourDotsWhereverTheCursorIs(t *testing.T) {
	// given a secret freeform menu with a long default, when the cursor is on the row and when it moves up, then four dots show both times
	// (why: the dots must not give the secret's length away)
	// Arrange
	entry := branchesEntry()
	entry.Secret, entry.DefaultTmpl = true, defaultOf("hunter2hunter2")
	model := newPromptModel(asked(entry))

	// Act
	opened := model.View()
	away := pressSel(model, key(tea.KeyUp)).View()
	onRow := pressSel(pressSel(model, key(tea.KeyDown)), key(tea.KeyDown))
	onRow = pressSel(onRow, key(tea.KeyDown))
	onRowView := pressSel(onRow, key(tea.KeyDown)).View()

	// Assert
	for name, view := range map[string]string{"opened": opened, "away": away, "on the row": onRowView} {
		if !strings.Contains(view, "••••") || strings.Contains(view, "•••••") || strings.Contains(view, "hunter") {
			t.Errorf("%s view %q, want exactly four dots", name, view)
		}
	}
}

// Mutation: name enter in the hints of a closed menu that matches nothing in tui.promptModel.keyHints
func TestPromptModel_ClosedMenuWhoseSearchMatchesNothingLeavesEnterOutOfTheHints(t *testing.T) {
	// given single and multi closed menus, when a search matches nothing, then the key hints don't name enter
	// (why: enter does nothing there)
	// Arrange
	single := menu("B", "", []string{"main", "dev"}, false)
	multi := menu("B", "", []string{"main", "dev"}, true)

	// Act
	singleView := typeInto(single, "zzz").View()
	multiView := typeInto(multi, "zzz").View()

	// Assert
	for name, view := range map[string]string{"single": singleView, "multi": multiView} {
		if strings.Contains(view, "enter") {
			t.Errorf("%s view %q, want no enter hint", name, view)
		}
		if !strings.Contains(view, "esc clear") {
			t.Errorf("%s view %q, want the esc hint kept", name, view)
		}
	}
}

// Mutation: count runes, not cells, in tui.promptModel.namesColumn
func TestPromptModel_WideCharactersAreMeasuredInCellsSoNamesAreNotCutNeedlessly(t *testing.T) {
	// given an option named 日本語 beside a hint, when the menu draws, then the name is whole and the hint follows the column
	// (why: a terminal cell, not a character, is the unit of room)
	// Arrange
	model := newPromptModel(asked(config.GetEntry{VarName: "B", FromList: []string{"日本語", "dev"}, FromHints: []string{"nihongo"}}))

	// Act
	view := model.View()

	// Assert
	if !strings.Contains(view, "▶ 日本語  nihongo") {
		t.Errorf("view %q, want the whole name and its hint", view)
	}
}

// Mutation: leave line breaks in a hint in tui.promptModel.renderRow
func TestPromptModel_AHintWithALineBreakStaysOnItsOptionsRow(t *testing.T) {
	// given an option whose hint has a line break, when the menu draws, then the hint is on the option's own row
	// (why: each option stays on one line)
	// Arrange
	model := newPromptModel(asked(config.GetEntry{VarName: "B", FromList: []string{"main", "dev"}, FromHints: []string{"one\ntwo"}}))

	// Act
	view := model.View()

	// Assert
	if !strings.Contains(view, "▶ main  one two") {
		t.Errorf("view %q, want the hint on one row", view)
	}
}

// Mutation: let tui.promptModel.namesColumn, tui.filterLine or tui.card.render go negative at a narrow width
func TestPromptModel_NeverPanicsAtAnyWidth(t *testing.T) {
	// given menus with and without hints, multi, freeform, secret and text boxes, when drawn at every width from 0 to 40, then none panics
	// (why: a prompt must survive a tiny terminal)
	// Arrange
	items, hints := []string{"main", "dev"}, []string{"the default branch", "x"}
	questions := map[string]ask.Question{
		"hints":    asked(config.GetEntry{VarName: "B", FromList: items, FromHints: hints}),
		"multi":    asked(config.GetEntry{VarName: "B", FromList: items, FromHints: hints, Multi: true, Freeform: true, DefaultTmpl: defaultOf([]string{"zed"})}),
		"freeform": asked(config.GetEntry{VarName: "B", FromList: items, FromHints: hints, Freeform: true, DefaultTmpl: defaultOf("fix")}),
		"secret":   asked(config.GetEntry{VarName: "B", FromList: []string{"main"}, Freeform: true, Secret: true, DefaultTmpl: defaultOf("hunter2")}),
		"plain":    asked(config.GetEntry{VarName: "B", FromList: items}),
		"text":     asked(config.GetEntry{VarName: "B", DefaultTmpl: defaultOf("abc")}),
	}

	for name, q := range questions {
		t.Run(name, func(t *testing.T) {
			for width := 0; width <= 40; width++ {
				// Act
				next, _ := newPromptModel(q).Update(tea.WindowSizeMsg{Width: width, Height: 20})
				model := typeInto(next.(promptModel), "m")

				// Assert
				_ = model.View()
			}
		})
	}
}

// Mutation: drop the hint's highlight, shift it by one or mark it with the name's positions in tui.promptModel.renderRow
func TestPromptModel_HintHighlightMarksTheMatchedRunesOfTheHintAlone(t *testing.T) {
	// given a menu whose hint holds the search, and another whose name and hint share letters, when the search is typed, then the hint's matched runes are highlighted in the hint and the name's in the name
	// (why: the person sees what matched where)
	withColors(t)
	// Arrange
	hintOnly := newPromptModel(asked(config.GetEntry{VarName: "B", FromList: []string{"main", "dev"}, FromHints: []string{"last week"}}))
	both := newPromptModel(asked(config.GetEntry{VarName: "B", FromList: []string{"main", "dev"}, FromHints: []string{"an old week"}}))

	// Act
	hintView := typeInto(hintOnly, "week").View()
	bothView := typeInto(both, "mawe").View()

	// Assert
	if got := highlighted(hintView); got != "week" {
		t.Errorf("highlighted %q, want week", got)
	}
	if got := highlighted(bothView); got != "mawe" {
		t.Errorf("highlighted %q, want m a w e", got)
	}
	if !strings.Contains(hintView, "\x1b[1;93mw\x1b[0m") || strings.Index(hintView, "main") > strings.Index(hintView, "\x1b[1;93mw") {
		t.Errorf("view %q, want the highlight after the name", hintView)
	}
}

// Mutation: search a secret typed entry by its text in tui.promptModel.rows
func TestPromptModel_SearchingASecretTypedEntryUsesItsDotsNotItsText(t *testing.T) {
	// given a secret multi freeform menu with an entry hunter2, when "hun" is typed and enter pressed twice, then "hun" is added as a second entry instead of ticking the first
	// (why: searching by the real text would reveal it)
	// Arrange
	model := newPromptModel(asked(config.GetEntry{VarName: "K", FromList: []string{"bug"}, Multi: true, Freeform: true, Secret: true, DefaultTmpl: defaultOf([]string{"hunter2"})}))

	// Act
	model = pressSel(pressSel(typeInto(model, "hun"), key(tea.KeyEnter)), key(tea.KeyEnter))

	// Assert
	if got := answerList(t, model); !slices.Equal(got, []string{"hunter2", "hun"}) {
		t.Errorf("answer %q, want both entries", got)
	}
}

// Mutation: let the names column pass two thirds of the row in tui.promptModel.namesColumn
func TestPromptModel_NamesColumnTakesAtMostTwoThirdsOfTheRow(t *testing.T) {
	// given an option with a name far longer than the row and a hint, when it draws in a 60-column terminal, then the name is cut with … and the hint starts after two thirds of the room
	// (why: a hint keeps some room)
	// Arrange
	long := strings.Repeat("n", 60)
	model := newPromptModel(asked(config.GetEntry{VarName: "B", FromList: []string{long, "dev"}, FromHints: []string{"hint"}}))
	next, _ := model.Update(tea.WindowSizeMsg{Width: 60, Height: 20})

	// Act
	view := next.(promptModel).View()

	// Assert
	if want := "▶ " + strings.Repeat("n", 33) + "…  hint"; !strings.Contains(view, want) {
		t.Errorf("view %q, want it to contain %q", view, want)
	}
}

// Mutation: keep the refusal when esc clears the text in tui.promptModel.Update
func TestPromptModel_EscClearsARefusalAlongWithTheText(t *testing.T) {
	// given a multi text prompt whose last add was refused, when esc is pressed, then the text and the refusal are gone
	// (why: a refusal is about text that is no longer there)
	// Arrange
	model := newPromptModel(asked(config.GetEntry{VarName: "K", Multi: true, MatchList: []string{"b*"}}))
	model = pressSel(typeInto(model, "zz"), key(tea.KeyEnter))
	refused := model.View()

	// Act
	model = pressSel(model, key(tea.KeyEsc))

	// Assert
	if !strings.Contains(refused, "must match b*") {
		t.Fatalf("view %q, want the refusal first", refused)
	}
	if view := model.View(); strings.Contains(view, "must match b*") || strings.Contains(view, "zz") {
		t.Errorf("view %q, want the refusal and the text gone", view)
	}
}

// pasted is the message a paste of text sends.
func pasted(text string) tea.Msg { return pastedMsg(text) }

func pressMsg(model promptModel, msg tea.Msg) promptModel {
	next, _ := model.Update(msg)
	return next.(promptModel)
}

// Mutation: keep the options filtered by the text when the cursor moves down onto the row after a search in tui.promptModel.updateMenuWithTyping
func TestPromptModel_MovingDownToTheRowAfterASearchMeansWritingAnAnswer(t *testing.T) {
	// given a freeform menu searched for "fix" and the cursor moved down onto the row, when "/e" is typed and enter pressed, then the options stay unfiltered, the cursor stays on the row and the text is the answer
	// (why: moving to the row is choosing to write)
	// Arrange
	model := newPromptModel(freeformBranches())
	model = typeInto(model, "fix")
	for range 2 {
		model = pressSel(model, key(tea.KeyDown))
	}

	// Act
	model = typeInto(model, "/e")
	view := model.View()
	model = pressSel(model, key(tea.KeyEnter))

	// Assert
	if !strings.Contains(view, "▶ other › fix/e") || !strings.Contains(view, "main") {
		t.Errorf("view %q, want the cursor on the row and every option listed", view)
	}
	if model.answer.String() != "fix/e" {
		t.Errorf("answer %q, want fix/e", model.answer.String())
	}
}

// Mutation: treat text that landed on the row because nothing matched as written in tui.promptModel.updateMenuWithTyping
func TestPromptModel_TextThatLandedOnTheRowBecauseNothingMatchedKeepsSearching(t *testing.T) {
	// given a freeform menu where "zz" matched nothing and the cursor landed on the row, when backspace removes a letter, then the options are searched again
	// (why: the person never chose to write)
	// Arrange
	model := typeInto(newPromptModel(branchesFreeform()), "mz")

	// Act
	model = pressSel(model, key(tea.KeyBackspace))
	view := model.View()

	// Assert
	if !strings.Contains(view, "▶ main") || !strings.Contains(view, "▏") {
		t.Errorf("view %q, want the search on m with the cursor on main", view)
	}
}
