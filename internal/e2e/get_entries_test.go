package e2e

import (
	"strings"
	"testing"
)

// labelsTask is a multi freeform menu of labels with the given default:,
// match: and check: lines, each left out when empty.
func labelsTask(def, match, check string) string {
	fields := []string{"options: [bug, docs, chore]", "multi: true", "freeform: true"}
	for key, text := range map[string]string{"default": def, "match": match, "check": check} {
		if text != "" {
			fields = append(fields, key+": "+text)
		}
	}
	return "tasks:\n  t:\n    steps:\n      - get:\n          - LABELS:\n              " +
		strings.Join(fields, "\n              ") + "\n      - run: echo \"labels={{.LABELS | join \"|\"}}\"\n"
}

// Mutation: skip the typed-entry duplicate check in ask.Question.judgeMenu
func TestE2E_Get_MultiFreeformStoresOptionsInTheirOrderThenTypedEntriesInTheOrderAddedEachOnce(t *testing.T) {
	// given a multi freeform menu, when the answer names options, new entries with spaces and repeats, then the list holds the options in their own order, then the trimmed entries as added, none twice
	// (why: the stored list doesn't depend on how it was built)
	// Arrange
	c := Case{
		Yml:     labelsTask("", "", ""),
		Args:    []string{"t"},
		Answers: map[string][]string{"LABELS": {"chore, zed ,bug,alpha,zed,chore"}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "labels=bug|chore|zed|alpha")
}

// Mutation: leave multi text out of the judge's menu path in ask.Question.Judge
// Mutation: keep the typed text after adding it in tui.promptModel.finishEntry
func TestE2E_Get_MultiTextBuildsAListFromTypedEntries(t *testing.T) {
	// given multi: without options:, with freeform: true or false, when entries are typed, then they are stored as a list in the order added, trimmed, none twice
	// (why: multi: without options: is multi text, whatever freeform: says)
	for _, freeform := range []string{"true", "false"} {
		t.Run(freeform, func(t *testing.T) {
			// Arrange
			c := Case{
				Yml: `
					tasks:
					  t:
					    steps:
					      - get:
					          - TAGS: { multi: true, freeform: ` + freeform + ` }
					      - run: echo "tags={{.TAGS | join "|"}}"
				`,
				Args:    []string{"t"},
				Answers: map[string][]string{"TAGS": {"b, a ,b,c"}},
				TTY:     true,
			}

			// Act
			res := Run(t, c)

			// Assert
			res.OK(t)
			res.Lines(t, "tags=b|a|c")
		})
	}
}

// Mutation: use the menu's empty-multi refusal for multi text in ask.Question.judgeMenu
func TestE2E_Get_MultiTextWithNothingAddedIsRefusedOrSkippedWhenOptional(t *testing.T) {
	// given required and optional multi text, when no entry is added, then the required prompt refuses and the optional one is skipped with an empty list
	// (why: an empty list is never an answer, unless the prompt may be skipped)
	// Arrange
	c := Case{
		Yml: `
			tasks:
			  t:
			    steps:
			      - get:
			          - NEED: { multi: true }
			          - MAYBE: { multi: true, optional: true }
			      - run: echo "need={{.NEED | join "|"}} maybe={{len .MAYBE}}"
		`,
		Args:    []string{"t"},
		Answers: map[string][]string{"NEED": {"", "  ", "a"}, "MAYBE": {""}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "need=a maybe=0")
	if got := res.Prompts[0].Refusals; len(got) != 2 || got[0] != "add at least one entry" {
		t.Errorf("refusals = %q, want the required one twice", got)
	}
}

func TestE2E_Get_MatchRefusesABadEntryWhenItIsAdded(t *testing.T) {
	// given a multi freeform menu with match:, when an answer adds a bad entry and the next adds good ones, then the first is refused naming the entry and the second is stored
	// (why: the person fixes an entry on the spot)
	// Arrange
	c := Case{
		Yml:     labelsTask("", `["bug", "fix/*"]`, ""),
		Args:    []string{"t"},
		Answers: map[string][]string{"LABELS": {"bug,docs/x", "bug,fix/a"}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "labels=bug|fix/a")
	if got := res.Prompts[0].Refusals; len(got) != 1 || got[0] != `"docs/x" must match bug, fix/*` {
		t.Errorf("refusals = %q", got)
	}
}

// Mutation: skip match: on typed entries when confirming in ask.Question.judgeMenu
func TestE2E_Get_MatchRefusesADefaultEntryOnConfirmAndWithPromptsOff(t *testing.T) {
	// given a multi freeform menu whose default: has an entry that fails match:, when its starting answer is confirmed and when run --no-input, then the confirm is refused naming the entry and the run fails the same way
	// (why: a default can't slip past match:)
	// Arrange
	yml := labelsTask(`[bug, "fix/ok", docs/x]`, `["bug", "fix/*"]`, "")
	c := Case{Yml: yml, Args: []string{"t"}, Answers: map[string][]string{"LABELS": {startingAnswer, "bug"}}, TTY: true}

	// Act
	res := Run(t, c)
	off := Yml(t, yml, "t", "--no-input")

	// Assert
	res.OK(t)
	res.Lines(t, "labels=bug")
	if got := res.Prompts[0].Refusals; len(got) != 1 || got[0] != `"docs/x" must match bug, fix/*` {
		t.Errorf("refusals = %q", got)
	}
	off.Fails(t)
	off.Err(t, `get LABELS: --no-input: "docs/x" must match bug, fix/*`)
}

func TestE2E_Get_CheckSeesTheWholeListOfOptionsAndTypedEntries(t *testing.T) {
	// given a multi freeform menu with check: limiting the list to two, when three are given and then two, then the first is refused and the second stored
	// (why: check: limits things like the number of entries)
	// Arrange
	c := Case{
		Yml:     labelsTask("", "", `'{{ le (len .LABELS) 2 }}'`),
		Args:    []string{"t"},
		Answers: map[string][]string{"LABELS": {"bug,zed,alpha", "bug,zed"}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "labels=bug|zed")
	if got := res.Prompts[0].Refusals; len(got) != 1 || !strings.HasPrefix(got[0], "validation failed") {
		t.Errorf("refusals = %q", got)
	}
}

// Mutation: keep default entries untrimmed in ask.Entries
// Mutation: skip ask.Entries on default entries under --no-input in getentry.Judge.defaultList
func TestE2E_Get_MultiDefaultEntriesThatAreNotOptionsStartAsTickedEntriesAndStoreTheSameWithPromptsOff(t *testing.T) {
	// given a multi freeform menu whose default: holds options and entries with spaces and repeats, when its starting answer is confirmed and when run --no-input, then the prompt starts with the options picked and the trimmed entries once, and both runs store the same list
	// (why: the prompt and --no-input give the same list)
	// Arrange
	yml := labelsTask(`[" zed ", docs, zed, "  ", bug, alpha]`, "", "")
	c := Case{Yml: yml, Args: []string{"t"}, Answers: map[string][]string{"LABELS": {startingAnswer}}, TTY: true}

	// Act
	res := Run(t, c)
	off := Yml(t, yml, "t", "--no-input")

	// Assert
	res.OK(t)
	off.OK(t)
	res.Lines(t, "labels=bug|docs|zed|alpha")
	off.Lines(t, "labels=bug|docs|zed|alpha")
	res.Opened(t, 0, "▶ ◉ bug", "  ◉ docs", "  ○ chore", "  ◉ zed", "  ◉ alpha", "  other › type your own")
}

// Mutation: drop the default entries of multi text in getentry.Judge.Question
func TestE2E_Get_MultiTextDefaultTakesAListAPlainValueOrJSONTextWithPromptsOnAndOff(t *testing.T) {
	// given multi text with default: as a list, a plain value and JSON text, when its starting answer is confirmed and when run --no-input, then each stores the same list both ways
	// (why: every spelling of the default gives the same answer everywhere)
	for name, def := range map[string]string{"list": "[b, a, b]", "plain": "bug", "json": `'["b","a"]'`} {
		want := map[string]string{"list": "b|a", "plain": "bug", "json": "b|a"}[name]
		t.Run(name, func(t *testing.T) {
			// Arrange
			yml := `
				tasks:
				  t:
				    steps:
				      - get:
				          - TAGS: { multi: true, default: ` + def + ` }
				      - run: echo "tags={{.TAGS | join "|"}}"
			`
			c := Case{Yml: yml, Args: []string{"t"}, Answers: map[string][]string{"TAGS": {startingAnswer}}, TTY: true}

			// Act
			res := Run(t, c)
			off := Yml(t, yml, "t", "--no-input")

			// Assert
			res.OK(t)
			off.OK(t)
			res.Lines(t, "tags="+want)
			off.Lines(t, "tags="+want)
		})
	}
}

func TestE2E_Get_ValuesFromOutsideForMultiFreeformNeedNotBeOptionsButMustPassMatch(t *testing.T) {
	// given a multi freeform menu, when a JSON list outside the options is passed on the command line, with prompts off, then it is stored if every item passes match: and refused if one doesn't
	// (why: a script can give what a person could type)
	// Arrange
	yml := labelsTask("", `["bug", "fix/*"]`, "")

	// Act
	ok := Yml(t, yml, "t", "--no-input", `LABELS=["bug","fix/z"]`)
	bad := Yml(t, yml, "t", "--no-input", `LABELS=["bug","docs/z"]`)

	// Assert
	ok.OK(t)
	ok.Lines(t, "labels=bug|fix/z")
	bad.Fails(t)
	bad.Err(t, `get LABELS: "docs/z" must match bug, fix/*`)
}

// Mutation: show a secret typed entry as typed in tui.promptModel.shownItem
func TestE2E_Get_SecretMultiTextKeepsEachEntryExactAndMasksTheList(t *testing.T) {
	// given secret multi text, when entries with spaces are added and the default: has one, then they are stored exactly and masked in the log
	// (why: a secret's exact text is the answer, and a secret typed entry never shows)
	// Arrange
	c := Case{
		Yml: `
			tasks:
			  t:
			    steps:
			      - get:
			          - KEYS: { multi: true, secret: true, default: [" one "] }
			      - run: '[ "{{.KEYS | join "|"}}" = " one | two " ] && echo exact'
		`,
		Args:    []string{"t"},
		Answers: map[string][]string{"KEYS": {" one , two "}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "t │ exact")
	res.Opened(t, 0, "  ◉ ••••", "▶ + type your own")
}

// Mutation: let a multi: default referring to a map count as an entry in getentry.Judge.defaultValue
func TestE2E_Get_MultiDefaultReferringToAMapFailsNamingTheVariable(t *testing.T) {
	// given multi: entries, a text one and a menu, whose default: refers to a map variable, when run with prompts on and off, then each fails as a map written in place does
	// (why: a map is never an entry, however the default spells it)
	// Arrange
	ymls := map[string]string{
		"multi text": `
			vars:
			  - L: {k: v}
			tasks:
			  t:
			    steps:
			      - get:
			          - B: { multi: true, default: .L }
		`,
		"multi menu": `
			vars:
			  - L: {k: v}
			tasks:
			  t:
			    steps:
			      - get:
			          - B: { multi: true, options: [a], freeform: true, default: .L }
		`,
	}
	for name, yml := range ymls {
		t.Run(name, func(t *testing.T) {
			// Act
			on := Yml(t, yml, "t")
			off := Yml(t, yml, "t", "--no-input")

			// Assert
			on.Fails(t)
			on.Err(t, "get B: default: can't be a map")
			off.Fails(t)
			off.Err(t, "get B: default: can't be a map")
		})
	}
}
