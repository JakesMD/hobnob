package ask

import (
	"strings"
	"testing"
)

// Mutation: leave a closed menu open to typed text in ask.Question.judgeMenu
func TestQuestion_Judge_TypedTextOnAMenu(t *testing.T) {
	// given a closed and a freeform menu, when typed text that isn't an option, with spaces around it, is judged, then the closed one refuses it and the freeform one takes it trimmed
	// (why: only freeform: opens a menu to typed answers)
	// Arrange
	closed := Question{Options: []string{"main", "develop"}}
	open := closed
	open.Freeform = true

	// Act
	refused := closed.Judge(Answer{Text: " fix/x "})
	taken := open.Judge(Answer{Text: " fix/x "})

	// Assert
	if refused.Refusal != `"fix/x" is not one of the options` {
		t.Errorf("closed refusal = %q", refused.Refusal)
	}
	if taken.Refusal != "" || taken.Value.String() != "fix/x" {
		t.Errorf("freeform verdict = %+v, want fix/x", taken)
	}
}

func TestQuestion_Judge_TypedTextEqualToAnOptionIsThatOption(t *testing.T) {
	// given a closed menu, when typed text equal to an option is judged, then that option is the answer
	// (why: text equal to an option is that option)
	// Arrange
	q := Question{Options: []string{"main", "develop"}}

	// Act
	verdict := q.Judge(Answer{Text: " main "})

	// Assert
	if verdict.Refusal != "" || verdict.Value.String() != "main" {
		t.Errorf("verdict = %+v, want main", verdict)
	}
}

// Mutation: skip the typed-entry duplicate check in ask.Question.judgeMenu
func TestQuestion_Judge_MultiListsOptionsInTheirOrderThenEntriesAsAddedEachOnce(t *testing.T) {
	// given a multi freeform question, when entries are given with spaces, repeats and an option's name, then the answer lists the options in their own order, then the trimmed entries in order, none twice
	// (why: the order and the absence of duplicates don't depend on how the answer was built)
	// Arrange
	q := Question{Options: []string{"bug", "docs", "chore"}, Multi: true, Freeform: true}

	// Act
	verdict := q.Judge(Answer{Picks: []string{"chore"}, Entries: []string{" zed ", "alpha", "zed", "bug", "  "}})

	// Assert
	if got := verdict.Value.String(); verdict.Refusal != "" || got != `["bug","chore","zed","alpha"]` {
		t.Errorf("verdict = %+v, want bug, chore, zed, alpha", verdict)
	}
}

// Mutation: skip match: on typed entries when confirming in ask.Question.judgeMenu
func TestQuestion_Judge_MultiAppliesMatchToEveryTypedEntryOnConfirm(t *testing.T) {
	// given a multi freeform question with match: whose starting entries include one that fails it, when the starting answer is confirmed, then it is refused naming that entry
	// (why: a default can't slip past match:)
	// Arrange
	q := Question{
		Options: []string{"fix/a"}, Multi: true, Freeform: true, Start: Start{Picks: []string{"fix/a"}, Entries: []string{"fix/b", "docs/c"}},
		Match: func(entry string) bool { return strings.HasPrefix(entry, "fix/") }, MatchDesc: "must match fix/*",
	}

	// Act
	verdict := q.Judge(Answer{Untouched: true})

	// Assert
	if verdict.Refusal != `"docs/c" must match fix/*` {
		t.Errorf("refusal = %q", verdict.Refusal)
	}
}

// Mutation: skip match: when adding an entry in ask.Question.Add
func TestQuestion_Add_RulesOnTextBeforeItJoinsTheEntries(t *testing.T) {
	// given a multi freeform question with match:, when text is added that is empty, bad, new, an option or an earlier entry, then each is ruled on in turn
	// (why: adding is its own ruling, separate from confirming)
	// Arrange
	q := Question{
		Options: []string{"fix/a"}, Multi: true, Freeform: true,
		Match: func(entry string) bool { return strings.HasPrefix(entry, "fix/") }, MatchDesc: "must match fix/*",
	}
	entries := []string{"fix/b"}

	// Act
	empty := q.Add(entries, "   ")
	bad := q.Add(entries, " docs/x ")
	fresh := q.Add(entries, " fix/c ")
	option := q.Add(entries, "fix/a")
	earlier := q.Add(entries, "fix/b")

	// Assert
	if empty.Refusal == "" {
		t.Errorf("empty text was not refused")
	}
	if bad.Refusal != `"docs/x" must match fix/*` {
		t.Errorf("bad refusal = %q", bad.Refusal)
	}
	if fresh != (Addition{Entry: "fix/c"}) {
		t.Errorf("fresh = %+v, want the trimmed entry", fresh)
	}
	if !option.Option || option.Refusal != "" || !earlier.Existing || earlier.Refusal != "" {
		t.Errorf("option = %+v, earlier = %+v, want each ticking the one it names", option, earlier)
	}
}

func TestQuestion_Judge_MultiTextKeepsASecretsEntriesExactly(t *testing.T) {
	// given secret multi text, when entries with spaces around them are judged, then they are kept exactly
	// (why: a secret's exact text is the answer)
	// Arrange
	q := Question{Multi: true, Secret: true}

	// Act
	verdict := q.Judge(Answer{Entries: []string{" pw ", "x"}})
	add := q.Add(nil, " pw ")

	// Assert
	if verdict.Refusal != "" || !strings.Contains(verdict.Value.String(), " pw ") {
		t.Errorf("verdict = %+v, want ' pw ' kept", verdict)
	}
	if add.Entry != " pw " {
		t.Errorf("added %q, want the exact text", add.Entry)
	}
}
