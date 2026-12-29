package tui

import (
	"strings"
	"testing"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/config"
	"github.com/jakesmd/hobnob/internal/value"

	tea "github.com/charmbracelet/bubbletea"
)

func freeformBranchesEntry() config.GetEntry {
	return config.GetEntry{
		VarName:   "BRANCH",
		FromList:  []string{"main", "fix/crash-on-start", "fix/empty-filter", "develop"},
		FromHints: []string{"", "last week", "2 weeks ago", ""},
		Freeform:  true,
	}
}

func freeformBranches() ask.Question { return asked(freeformBranchesEntry()) }

func key(kind tea.KeyType) tea.KeyMsg { return tea.KeyMsg{Type: kind} }

func TestPromptModel_FreeformMenuEndsInATypingRowThatIsDimUntilTheCursorIsOnIt(t *testing.T) {
	// given a freeform menu, when it opens and when the cursor moves down onto the typing row, then the row is always drawn below the options, first as a dim "other › type your own" and then with the cursor on it
	// (why: people must see their own answer is allowed)
	// Arrange
	model := newPromptModel(freeformBranches())

	// Act
	opened := model.View()
	onRow := pressSel(pressSel(pressSel(pressSel(model, key(tea.KeyDown)), key(tea.KeyDown)), key(tea.KeyDown)), key(tea.KeyDown))
	walked := onRow.View()

	// Assert
	if !strings.Contains(opened, "▶ main") || !strings.Contains(opened, "  other › type your own") {
		t.Errorf("opened view %q, want the cursor on main and the typing row below the options", opened)
	}
	if !strings.Contains(walked, "▶ other › ") || strings.Contains(walked, "▶ main") || strings.Contains(walked, "▶ develop") {
		t.Errorf("walked view %q, want the cursor on the typing row only", walked)
	}
	if !strings.Contains(walked, "develop") || !strings.Contains(walked, "fix/crash-on-start") {
		t.Errorf("walked view %q, want the options still listed", walked)
	}
}

// Mutation: let the cursor stay on an option when a search matches nothing on a freeform menu, in tui.promptModel.updateMenuWithTyping
func TestPromptModel_FreeformSearchFillsTheTypingRowAndTheCursorLandsOnItWhenNothingMatches(t *testing.T) {
	// given a freeform menu, when a search matches an option and then more letters match nothing, then the row shows the text throughout, enter takes the highlighted option while something matches, and the text once nothing does
	// (why: the person doesn't type the text twice)
	// Arrange
	model := newPromptModel(freeformBranches())

	// Act
	matching := typeInto(model, "fix")
	nothing := typeInto(matching, "zzz")
	taken := pressSel(nothing, key(tea.KeyEnter))
	option := pressSel(matching, key(tea.KeyEnter))

	// Assert
	if view := matching.View(); !strings.Contains(view, "▶ fix/crash-on-start  last week") || !strings.Contains(view, "other › fix") {
		t.Errorf("matching view %q, want the first match highlighted and the text in the row", view)
	}
	if view := nothing.View(); !strings.Contains(view, "▶ other › fixzzz") || strings.Contains(view, "nothing matches") {
		t.Errorf("nothing view %q, want the cursor on the row holding the text", view)
	}
	if !taken.done || taken.answer.String() != "fixzzz" {
		t.Errorf("answer %q done=%v, want fixzzz taken", taken.answer.String(), taken.done)
	}
	if option.answer.String() != "fix/crash-on-start" {
		t.Errorf("answer %q, want the highlighted match", option.answer.String())
	}
}

// Mutation: filter the options while writing on the typing row in tui.promptModel.updateMenuWithTyping
func TestPromptModel_FreeformWritingOnTheRowDoesNotFilterTheOptions(t *testing.T) {
	// given a freeform menu with the cursor moved down onto the typing row, when text is typed there, then every option stays listed and enter takes the text
	// (why: moving down first means writing an answer, not searching)
	// Arrange
	model := newPromptModel(asked(config.GetEntry{VarName: "B", FromList: []string{"main", "develop"}, Freeform: true}))
	model = pressSel(pressSel(pressSel(model, key(tea.KeyDown)), key(tea.KeyDown)), key(tea.KeyDown))

	// Act
	model = typeInto(model, "zed")
	view := model.View()
	model = pressSel(model, key(tea.KeyEnter))

	// Assert
	if !strings.Contains(view, "main") || !strings.Contains(view, "develop") || strings.Contains(view, "▏") {
		t.Errorf("view %q, want both options listed and no search line", view)
	}
	if model.answer.String() != "zed" {
		t.Errorf("answer %q, want zed", model.answer.String())
	}
}

// Mutation: send the cursor to the first option after clearing written text in tui.promptModel.eraseText
func TestPromptModel_FreeformEscAndBackspaceClearASearchBackToTheFirstOptionButKeepTheCursorOnWrittenText(t *testing.T) {
	// given a freeform menu with a search that matched nothing and with text written on the row, when esc clears the first and backspace empties the second, then the cursor returns to the first option after the search and stays on the row after the written text
	// (why: clearing a search starts over, clearing an answer keeps writing it)
	// Arrange
	base := newPromptModel(asked(config.GetEntry{VarName: "B", FromList: []string{"main", "develop"}, Freeform: true}))
	searched := typeInto(base, "zz")
	written := typeInto(pressSel(pressSel(pressSel(base, key(tea.KeyDown)), key(tea.KeyDown)), key(tea.KeyDown)), "a")

	// Act
	searched = pressSel(searched, key(tea.KeyEsc))
	written = pressSel(written, key(tea.KeyBackspace))
	escaped := pressSel(typeInto(written, "b"), key(tea.KeyEsc))

	// Assert
	if view := searched.View(); !strings.Contains(view, "▶ main") || !strings.Contains(view, "type your own") {
		t.Errorf("searched view %q, want the cursor on the first option and an empty row", view)
	}
	if view := written.View(); !strings.Contains(view, "▶ other › ") || strings.Contains(view, "▶ main") {
		t.Errorf("written view %q, want the cursor still on the row", view)
	}
	if view := escaped.View(); !strings.Contains(view, "▶ other › ") || strings.Contains(view, "▶ main") {
		t.Errorf("escaped view %q, want the cursor still on the row", view)
	}
}

func TestPromptModel_FreeformEscClearsTextBeforeItSkips(t *testing.T) {
	// given an optional freeform menu with a search, when esc is pressed twice, then the first clears the text and the second skips
	// (why: esc must not skip a question by accident)
	// Arrange
	q := freeformBranches()
	q.Optional = true
	model := typeInto(newPromptModel(q), "zzz")

	// Act
	cleared := pressSel(model, key(tea.KeyEsc))
	skipped := pressSel(cleared, key(tea.KeyEsc))

	// Assert
	if cleared.done || !strings.Contains(cleared.View(), "esc skip") {
		t.Errorf("after the first esc: done=%v view %q, want it open and offering skip", cleared.done, cleared.View())
	}
	if !skipped.done || skipped.answer.String() != "" {
		t.Errorf("after the second esc: done=%v answer %q, want it skipped", skipped.done, skipped.answer.String())
	}
}

func TestPromptModel_FreeformRefusalShowsTheReasonAndKeepsTheText(t *testing.T) {
	// given a freeform menu whose check refuses text, when enter takes typed text, then the reason shows and the text stays on the row
	// (why: the person fixes the text instead of typing it again)
	// Arrange
	q := freeformBranches()
	q.Checks = []ask.Check{func(value.Value) (string, error) { return "validation failed: must start with fix/", nil }}
	model := typeInto(newPromptModel(q), "zzz")

	// Act
	model = pressSel(model, key(tea.KeyEnter))

	// Assert
	view := model.View()
	if model.done || !strings.Contains(view, "✗ validation failed: must start with fix/") || !strings.Contains(view, "other › zzz") {
		t.Errorf("done=%v view %q, want the refusal and the text kept", model.done, view)
	}
}

func TestPromptModel_FreeformDefaultOutsideTheOptionsStartsOnTheRowWithTheOptionsListed(t *testing.T) {
	// given a freeform menu whose default is not an option, when it opens, then the row holds it with the cursor on it, every option is listed and enter takes it
	// (why: a suggested value is accepted with one key)
	// Arrange
	entry := freeformBranchesEntry()
	entry.DefaultTmpl = defaultOf("fix/other")
	q := asked(entry)

	// Act
	model := newPromptModel(q)
	view := model.View()
	model = pressSel(model, key(tea.KeyEnter))

	// Assert
	if !strings.Contains(view, "▶ other › fix/other") || !strings.Contains(view, "develop") {
		t.Errorf("view %q, want the default on the row and all options listed", view)
	}
	if model.answer.String() != "fix/other" {
		t.Errorf("answer %q, want fix/other", model.answer.String())
	}
}

func TestPromptModel_FreeformEmptyRowIsNeverAnAnswer(t *testing.T) {
	// given a freeform menu with the cursor on its empty row, when enter is pressed, then the prompt stays open with the required refusal
	// (why: empty text is never an answer)
	// Arrange
	model := newPromptModel(freeformBranches())
	for range 5 {
		model = pressSel(model, key(tea.KeyDown))
	}

	// Act
	model = pressSel(model, key(tea.KeyEnter))

	// Assert
	if model.done || !strings.Contains(model.View(), "✗ an answer is required") {
		t.Errorf("done=%v view %q, want the prompt open with the refusal", model.done, model.View())
	}
}

func TestPromptModel_FreeformWithEveryOptionFilteredOutIsTheTypingRowAlone(t *testing.T) {
	// given a freeform menu whose match: leaves no option, when it draws and text is typed, then it is a text box with the plain "›" row
	// (why: an empty list leaves people able to answer)
	// Arrange
	model := newPromptModel(asked(config.GetEntry{VarName: "B", Freeform: true, FromList: []string{"main"}, MatchList: []string{"x*"}}))

	// Act
	model = typeInto(model, "x")
	view := model.View()
	model = pressSel(model, key(tea.KeyEnter))

	// Assert
	if !strings.Contains(view, "› x") || strings.Contains(view, "other") {
		t.Errorf("view %q, want just the › row", view)
	}
	if model.answer.String() != "x" {
		t.Errorf("answer %q, want x", model.answer.String())
	}
}

// Mutation: show a freeform secret's search text in tui.promptModel.shownText
func TestPromptModel_FreeformSecretKeepsOptionsReadableAndHidesTypedTextAlsoWhileSearching(t *testing.T) {
	// given a secret freeform menu, when text is searched and when it is written on the row, then the options stay readable and the text shows only as dots
	// (why: someone behind the person can read the choices but not the secret)
	// Arrange
	q := asked(config.GetEntry{VarName: "PW", FromList: []string{"alpha", "beta"}, Freeform: true, Secret: true})
	searching := typeInto(newPromptModel(q), "alp")
	nothing := typeInto(newPromptModel(q), "qq")

	// Act
	searchView, nothingView := searching.View(), nothing.View()

	// Assert
	if !strings.Contains(searchView, "alpha") || strings.Contains(searchView, "alp▏") || !strings.Contains(searchView, "other › •••") {
		t.Errorf("search view %q, want alpha readable and the search and row as dots", searchView)
	}
	if strings.Contains(nothingView, "qq") || !strings.Contains(nothingView, "▶ other › ••") {
		t.Errorf("nothing view %q, want the typed text as dots on the row", nothingView)
	}
}

func TestPromptModel_FreeformSecretDefaultOutsideTheOptionsShowsAsAMask(t *testing.T) {
	// given a secret freeform menu whose default is not an option, when it opens, then the row shows a fixed mask and never the text
	// (why: the default's length and text stay hidden)
	// Arrange
	q := asked(config.GetEntry{VarName: "PW", FromList: []string{"alpha"}, Freeform: true, Secret: true, DefaultTmpl: defaultOf("hunter2")})

	// Act
	view := newPromptModel(q).View()

	// Assert
	if !strings.Contains(view, "▶ other › ••••") || strings.Contains(view, "hunter2") {
		t.Errorf("view %q, want a mask on the row", view)
	}
}

func TestPromptModel_KeyHintsNameWhatEnterDoesOnTheTypingRow(t *testing.T) {
	// given a freeform menu, when the cursor is on an option and when it is on the typing row, then the hints say enter selects and then confirms
	// (why: the hints always name what enter does now)
	// Arrange
	model := newPromptModel(freeformBranches())
	onRow := model
	for range 5 {
		onRow = pressSel(onRow, key(tea.KeyDown))
	}

	// Act
	optionHints, rowHints := model.View(), onRow.View()

	// Assert
	if !strings.Contains(optionHints, "enter select") {
		t.Errorf("view %q, want enter select", optionHints)
	}
	if !strings.Contains(rowHints, "enter confirm") || strings.Contains(rowHints, "enter select") {
		t.Errorf("view %q, want enter confirm", rowHints)
	}
}

func TestPromptModel_FreeformDefaultNamingAnOptionStartsOnThatOption(t *testing.T) {
	// given a freeform menu whose default is an option, when it opens, then the cursor is on that option and the typing row is empty
	// (why: an option is chosen, not typed out)
	// Arrange
	entry := freeformBranchesEntry()
	entry.DefaultTmpl = defaultOf("develop")

	// Act
	view := newPromptModel(asked(entry)).View()

	// Assert
	if !strings.Contains(view, "▶ develop") || !strings.Contains(view, "  other › type your own") {
		t.Errorf("view %q, want the cursor on develop and the typing row empty", view)
	}
}
