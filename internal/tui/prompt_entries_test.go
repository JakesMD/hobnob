package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/config"
	"github.com/jakesmd/hobnob/internal/value"

	tea "github.com/charmbracelet/bubbletea"
)

func labelMenu() ask.Question {
	return asked(config.GetEntry{
		VarName: "LABELS", FromList: []string{"bug", "docs", "chore"}, Multi: true, Freeform: true,
	})
}

func multiTextEntry() config.GetEntry { return config.GetEntry{VarName: "TAGS", Multi: true} }

func multiText() ask.Question { return asked(multiTextEntry()) }

func answerList(t *testing.T, model promptModel) []string {
	t.Helper()
	list, _ := model.answer.Any().([]any)
	out := []string{}
	for _, item := range list {
		out = append(out, value.Of(item).String())
	}
	return out
}

// Mutation: let the cursor leave the typing row after adding in tui.promptModel.addTyped
func TestPromptModel_MultiEnterOnTheTypingRowAddsATickedRowClearsTheTextAndKeepsTheCursorThere(t *testing.T) {
	// given a multi freeform menu with the cursor on its typing row, when text is typed and enter is pressed, then it joins the list as a ticked row, the text is cleared and the cursor stays on the row
	// (why: entries are added one after another without leaving the keyboard)
	// Arrange
	model := newPromptModel(labelMenu())
	for range 3 {
		model = pressSel(model, key(tea.KeyDown))
	}

	// Act
	model = pressSel(typeInto(model, "ux"), key(tea.KeyEnter))
	view := model.View()

	// Assert
	if !strings.Contains(view, "◉ ux") || !strings.Contains(view, "▶ other › ") || strings.Contains(view, "other › ux") {
		t.Errorf("view %q, want ux ticked, the row empty and the cursor on it", view)
	}
	if model.done {
		t.Errorf("the prompt ended, want it open for a second enter to confirm")
	}
}

func TestPromptModel_MultiSecondEnterConfirmsOptionsInTheirOrderThenEntriesInTheOrderAdded(t *testing.T) {
	// given a multi freeform menu where two entries were added before an option was ticked, when enter confirms, then the list holds the options in their own order and then the entries in the order added
	// (why: the answer order doesn't depend on when each was picked)
	// Arrange
	model := newPromptModel(labelMenu())
	model = pressSel(pressSel(pressSel(model, key(tea.KeyDown)), key(tea.KeyDown)), key(tea.KeyDown))
	model = pressSel(typeInto(model, "zed"), key(tea.KeyEnter))
	model = pressSel(typeInto(model, "alpha"), key(tea.KeyEnter))
	for range 4 {
		model = pressSel(model, key(tea.KeyUp))
	}
	model = pressSel(model, key(tea.KeySpace))

	// Act
	model = pressSel(model, key(tea.KeyEnter))

	// Assert
	if got, want := answerList(t, model), []string{"docs", "zed", "alpha"}; !model.done || !slices.Equal(got, want) {
		t.Errorf("done=%v answer %q, want %q", model.done, got, want)
	}
}

func TestPromptModel_MultiAnUntickedEntryStaysInTheListAndCanBeTickedAgain(t *testing.T) {
	// given a multi menu with an added entry, when the entry is unticked and then ticked again with space, then it stays listed throughout and the answer follows its tick
	// (why: people can change their mind about an entry)
	// Arrange
	model := newPromptModel(labelMenu())
	for range 3 {
		model = pressSel(model, key(tea.KeyDown))
	}
	model = pressSel(typeInto(model, "ux"), key(tea.KeyEnter))
	onEntry := pressSel(model, key(tea.KeyUp))

	// Act
	unticked := pressSel(onEntry, key(tea.KeySpace))
	ticked := pressSel(unticked, key(tea.KeySpace))
	confirmedUnticked := pressSel(pressSel(unticked, key(tea.KeyDown)), key(tea.KeyEnter))

	// Assert
	if view := unticked.View(); !strings.Contains(view, "○ ux") {
		t.Errorf("unticked view %q, want ux listed and unticked", view)
	}
	if view := ticked.View(); !strings.Contains(view, "◉ ux") {
		t.Errorf("ticked view %q, want ux ticked again", view)
	}
	if confirmedUnticked.done || !strings.Contains(confirmedUnticked.View(), "pick at least one option") {
		t.Errorf("done=%v view %q, want nothing ticked refused", confirmedUnticked.done, confirmedUnticked.View())
	}
}

// Mutation: skip ticking an option or earlier entry that the added text equals in tui.promptModel.addTyped
func TestPromptModel_MultiTextEqualToAnOptionOrAnEarlierEntryTicksThatOneInstead(t *testing.T) {
	// given a multi freeform menu with an option unticked and an entry unticked, when each is typed and added again, then each is ticked and no second row appears
	// (why: no duplicates)
	// Arrange
	model := newPromptModel(labelMenu())
	for range 3 {
		model = pressSel(model, key(tea.KeyDown))
	}
	model = pressSel(typeInto(model, "ux"), key(tea.KeyEnter))
	model = pressSel(pressSel(model, key(tea.KeyUp)), key(tea.KeySpace))
	model = pressSel(pressSel(model, key(tea.KeyDown)), key(tea.KeyDown))

	// Act
	model = pressSel(typeInto(model, " ux "), key(tea.KeyEnter))
	model = pressSel(typeInto(model, "docs"), key(tea.KeyEnter))
	view := model.View()
	model = pressSel(model, key(tea.KeyEnter))

	// Assert
	if strings.Count(view, "ux") != 1 || !strings.Contains(view, "◉ ux") || !strings.Contains(view, "◉ docs") {
		t.Errorf("view %q, want one ticked ux row and docs ticked", view)
	}
	if got, want := answerList(t, model), []string{"docs", "ux"}; !slices.Equal(got, want) {
		t.Errorf("answer %q, want %q", got, want)
	}
}

// Mutation: skip match: when adding an entry in ask.Question.Add
func TestPromptModel_MultiEntryRefusedByMatchShowsTheReasonAndKeepsTheText(t *testing.T) {
	// given a multi freeform menu whose match: refuses an entry, when it is added, then the reason shows, the text stays and no row is added
	// (why: the person fixes the text on the spot)
	// Arrange
	q := labelMenu()
	q.Match = func(entry string) bool { return strings.HasPrefix(entry, "ux/") }
	q.MatchDesc = "must match ux/*"
	model := newPromptModel(q)
	for range 3 {
		model = pressSel(model, key(tea.KeyDown))
	}

	// Act
	model = pressSel(typeInto(model, "ux"), key(tea.KeyEnter))
	view := model.View()

	// Assert
	if !strings.Contains(view, `✗ "ux" must match ux/*`) || !strings.Contains(view, "other › ux") || strings.Contains(view, "◉ ux") {
		t.Errorf("view %q, want the refusal, the text kept and no entry added", view)
	}
}

func TestPromptModel_MultiEnterWithSearchTextTicksTheMatchAndAddsTheTextWhenNothingMatches(t *testing.T) {
	// given a multi freeform menu, when a search matches an option and when it matches nothing, then enter ticks the match in the first case and adds the text in the second, each clearing the text
	// (why: search, tick and search again, or type and add, from one key)
	// Arrange
	base := newPromptModel(labelMenu())

	// Act
	ticked := pressSel(typeInto(base, "bu"), key(tea.KeyEnter))
	added := pressSel(typeInto(base, "qq"), key(tea.KeyEnter))

	// Assert
	if view := ticked.View(); !strings.Contains(view, "▶ ◉ bug") || strings.Contains(view, "other › bu") {
		t.Errorf("ticked view %q, want bug ticked with the cursor on it and the text cleared", view)
	}
	if view := added.View(); !strings.Contains(view, "◉ qq") || !strings.Contains(view, "▶ other › ") {
		t.Errorf("added view %q, want qq added and ticked with the cursor on the row", view)
	}
}

func TestPromptModel_MultiTextIsTheTypingRowAloneLabelledPlusThatBuildsAList(t *testing.T) {
	// given multi text, when it opens, text is typed and added twice, then the row is labelled + with the cursor on it, each entry joins the list ticked, and a second enter confirms the list
	// (why: a list nobody could have listed up front is built entry by entry)
	// Arrange
	model := newPromptModel(multiText())
	opened := model.View()

	// Act
	model = pressSel(typeInto(model, "a"), key(tea.KeyEnter))
	model = pressSel(typeInto(model, "b"), key(tea.KeyEnter))
	view := model.View()
	model = pressSel(model, key(tea.KeyEnter))

	// Assert
	if !strings.Contains(opened, "▶ + ") || strings.Contains(opened, "other") {
		t.Errorf("opened view %q, want the + row alone", opened)
	}
	if !strings.Contains(view, "◉ a") || !strings.Contains(view, "◉ b") || !strings.Contains(view, "▶ + ") {
		t.Errorf("view %q, want both entries ticked above the + row", view)
	}
	if got, want := answerList(t, model), []string{"a", "b"}; !slices.Equal(got, want) {
		t.Errorf("answer %q, want %q", got, want)
	}
}

// Mutation: use the menu's empty-multi refusal for multi text in ask.Question.judgeMenu
func TestPromptModel_MultiTextStartsWithItsDefaultEntriesTickedAndRefusesNothingTicked(t *testing.T) {
	// given multi text with default entries, when it opens and each is unticked, then they show ticked, enter confirms them as they are, and with none ticked enter is refused
	// (why: defaults are one key away and an empty list is never an answer)
	// Arrange
	entry := multiTextEntry()
	entry.DefaultTmpl = defaultOf([]string{"x", "y"})
	q := asked(entry)
	opened := newPromptModel(q)
	model := pressSel(pressSel(opened, key(tea.KeyUp)), key(tea.KeyUp))
	model = pressSel(pressSel(pressSel(pressSel(model, key(tea.KeySpace)), key(tea.KeyDown)), key(tea.KeySpace)), key(tea.KeyDown))

	// Act
	confirmed := pressSel(opened, key(tea.KeyEnter))
	refused := pressSel(model, key(tea.KeyEnter))

	// Assert
	if view := opened.View(); !strings.Contains(view, "◉ x") || !strings.Contains(view, "◉ y") {
		t.Errorf("opened view %q, want both default entries ticked", view)
	}
	if got, want := answerList(t, confirmed), []string{"x", "y"}; !slices.Equal(got, want) {
		t.Errorf("answer %q, want %q", got, want)
	}
	if refused.done || !strings.Contains(refused.View(), "✗ add at least one entry") {
		t.Errorf("done=%v view %q, want nothing ticked refused", refused.done, refused.View())
	}
}

func TestPromptModel_MultiTypedEntriesOfASecretShowAsDotsWhateverTheirLengthAndAreStoredExactly(t *testing.T) {
	// given secret multi text with a default entry, when another is typed with spaces around it and added, then both rows show as •••• and the answer holds the exact texts
	// (why: nobody behind the person can read the secrets)
	// Arrange
	entry := multiTextEntry()
	entry.Secret = true
	entry.DefaultTmpl = defaultOf([]string{"hunter2"})
	q := asked(entry)
	model := newPromptModel(q)

	// Act
	model = pressSel(typeInto(model, " pw "), key(tea.KeyEnter))
	view := model.View()
	model = pressSel(model, key(tea.KeyEnter))

	// Assert
	if strings.Contains(view, "hunter2") || strings.Contains(view, "pw") || strings.Count(view, "◉ ••••") != 2 {
		t.Errorf("view %q, want two masked ticked rows", view)
	}
	if got, want := answerList(t, model), []string{"hunter2", " pw "}; !slices.Equal(got, want) {
		t.Errorf("answer %q, want %q", got, want)
	}
}

// Mutation: name enter "tick" instead of "add" on the typing row in tui.promptModel.enterVerb
func TestPromptModel_MultiKeyHintsNameWhatEnterDoesNow(t *testing.T) {
	// given a multi freeform menu, when the cursor is on an option with no text, with search text, and on the typing row with text, then enter is confirm, tick and add
	// (why: the hints always name what enter does now)
	// Arrange
	model := newPromptModel(labelMenu())
	onRow := model
	for range 3 {
		onRow = pressSel(onRow, key(tea.KeyDown))
	}

	// Act
	plain, searching, adding := model.View(), typeInto(model, "bu").View(), typeInto(onRow, "x").View()

	// Assert
	if !strings.Contains(plain, "enter confirm") || !strings.Contains(plain, "space tick") {
		t.Errorf("plain view %q, want enter confirm and space tick", plain)
	}
	if !strings.Contains(searching, "enter tick") || strings.Contains(searching, "space") {
		t.Errorf("searching view %q, want enter tick", searching)
	}
	if !strings.Contains(adding, "enter add") {
		t.Errorf("adding view %q, want enter add", adding)
	}
}
