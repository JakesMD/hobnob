package e2e

import (
	"reflect"
	"strings"
	"testing"
)

const freeformBranchYml = `
	vars:
	  - BRANCHES: [main, develop]
	tasks:
	  t:
	    steps:
	      - get:
	          - BRANCH:
	              options: OPTIONS
	              freeform: true
	      - run: echo "branch=[{{.BRANCH}}]"
`

// Mutation: refuse typed text that isn't an option on a freeform menu in ask.Question.judgeMenu
func TestE2E_Get_FreeformMenuStoresAnOptionOrTypedText(t *testing.T) {
	// given a freeform menu written out and built from a variable, when the
	// person picks an option or types their own, then each is stored, typed
	// text trimmed and typed text equal to an option being that option
	// (why: freeform: opens the menu without changing what is stored)
	for _, options := range []string{"[main, develop]", ".BRANCHES"} {
		for answer, want := range map[string]string{"develop": "develop", "  fix/x ": "fix/x"} {
			t.Run(options+" "+answer, func(t *testing.T) {
				// Arrange
				c := Case{
					Yml:     freeformBranchTask(options),
					Args:    []string{"t"},
					Answers: map[string][]string{"BRANCH": {answer}},
					TTY:     true,
				}

				// Act
				res := Run(t, c)

				// Assert
				res.OK(t)
				res.Lines(t, "branch=["+want+"]")
				if !res.Prompts[0].Freeform {
					t.Errorf("Freeform = false, want the question to carry freeform")
				}
			})
		}
	}
}

// Mutation: leave a closed menu open to typed text in ask.Question.judgeMenu
func TestE2E_Get_ClosedMenuStillRefusesTypedText(t *testing.T) {
	// given a menu without freeform:, when text that isn't an option is typed and then an option picked, then the text is only a search and the option is stored
	// (why: menus stay closed unless the author opens them)
	// Arrange
	c := Case{
		Yml:     closed(freeformBranchTask("[main, develop]")),
		Args:    []string{"t"},
		Answers: map[string][]string{"BRANCH": {"fix/x", "main"}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "branch=[main]")
}

// Mutation: drop the error line in tui.card.render
// Mutation: skip match: on typed entries when confirming in ask.Question.judgeMenu
func TestE2E_Get_FreeformTypedAnswerMustPassMatchAndCheck(t *testing.T) {
	// given a freeform menu with match: and check:, when typed answers break each in turn and then a good one follows, then each is refused with its reason and the good one is stored
	// (why: opening a menu doesn't drop the author's rules)
	// Arrange
	c := Case{
		Yml: `
			tasks:
			  t:
			    steps:
			      - get:
			          - BRANCH:
			              options: [fix/a, fix/b, docs/c]
			              freeform: true
			              match: ["fix/*"]
			              check: '{{ ne .BRANCH "fix/bad" }}'
			      - run: echo "branch=[{{.BRANCH}}]"
		`,
		Args:    []string{"t"},
		Answers: map[string][]string{"BRANCH": {"feat/x", "fix/bad", "fix/ok"}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "branch=[fix/ok]")
	want := []string{`"feat/x" must match fix/*`, `validation failed: {{ ne .BRANCH "fix/bad" }}`}
	if got := res.Prompts[0].Refusals; !reflect.DeepEqual(got, want) {
		t.Errorf("refusals = %q, want %q", got, want)
	}
}

// Mutation: keep checking a freeform default against the options under --no-input in getentry.Judge.menuValueMustBeAnOption
func TestE2E_Get_FreeformDefaultOutsideTheOptionsIsAcceptedWithPromptsOff(t *testing.T) {
	// given a freeform menu whose default: is not an option, padded with spaces, and a closed one, when run --no-input, then the freeform one stores the trimmed default and the closed one fails
	// (why: automation does what a person can, and closed menus keep their guarantee)
	// Arrange
	freeform := `
		tasks:
		  t:
		    steps:
		      - get:
		          - BRANCH: { options: [main], freeform: true, default: " fix/x " }
		      - run: echo "branch=[{{.BRANCH}}]"
	`

	// Act
	open := Yml(t, freeform, "t", "--no-input")
	shut := Yml(t, closed(freeform), "t", "--no-input")

	// Assert
	open.OK(t)
	open.Lines(t, "branch=[fix/x]")
	shut.Fails(t)
	shut.Err(t, `get BRANCH: --no-input: " fix/x " is not one of the options`)
}

// Mutation: fill a freeform default that isn't an option in as a pick, not typed text, in getentry.menuStart
func TestE2E_Get_FreeformDefaultOutsideTheOptionsStartsOnTheTypingRow(t *testing.T) {
	// given a freeform menu whose default: is not an option, and one whose default: is, when the prompt opens, then the first carries it as text and the second as a pick
	// (why: only a default that isn't an option is typed text)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - OUT: { options: [main, develop], freeform: true, default: fix/x }
		          - IN: { options: [main, develop], freeform: true, default: develop }
		      - run: echo "out=[{{.OUT}}] in=[{{.IN}}]"
	`
	c := Case{
		Yml:     yml,
		Args:    []string{"t"},
		Answers: map[string][]string{"OUT": {startingAnswer}, "IN": {startingAnswer}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "out=[fix/x] in=[develop]")
	res.Opened(t, 0, "  main", "  develop", "▶ other › fix/x")
	res.Opened(t, 1, "  main", "▶ develop", "  other › type your own")
}

func TestE2E_Get_SingleMenuWithoutADefaultStartsOnTheFirstOption(t *testing.T) {
	// given a closed menu and a freeform one, neither with a default:, when the prompt opens and Enter is pressed, then the cursor is on the first option and it is the answer
	// (why: the terminal starts where the page does)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - CLOSED: { options: [main, develop] }
		          - FREE: { options: [main, develop], freeform: true }
		      - run: echo "closed=[{{.CLOSED}}] free=[{{.FREE}}]"
	`
	c := Case{
		Yml:     yml,
		Args:    []string{"t"},
		Answers: map[string][]string{"CLOSED": {startingAnswer}, "FREE": {startingAnswer}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "closed=[main] free=[main]")
	res.Opened(t, 0, "▶ main", "  develop")
	res.Opened(t, 1, "▶ main", "  develop", "  other › type your own")
}

func TestE2E_Get_FreeformValueFromOutsideNeedNotBeAnOptionButMustPassMatch(t *testing.T) {
	// given a freeform menu and a closed one, when each is given a value on the command line that isn't an option, with prompts on and off, then the freeform one takes it if it passes match: and the closed one only with prompts on
	// (why: a script can give what a person could type)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - BRANCH: { options: [fix/a], freeform: true, match: ["fix/*"] }
		      - run: echo "branch=[{{.BRANCH}}]"
	`

	// Act
	prompts := Run(t, Case{Yml: yml, Args: []string{"t", "BRANCH=fix/z"}, TTY: true})
	off := Yml(t, yml, "t", "--no-input", "BRANCH=fix/z")
	refused := Yml(t, yml, "t", "--no-input", "BRANCH=docs/z")

	// Assert
	prompts.OK(t)
	prompts.Lines(t, "branch=[fix/z]")
	off.OK(t)
	off.Lines(t, "branch=[fix/z]")
	refused.Fails(t)
	refused.Err(t, `get BRANCH: "docs/z" must match fix/*`)
}

// Mutation: stop a freeform menu with no options falling back to the typing row in getentry.Judge.Question
func TestE2E_Get_FreeformWithNoOptionsIsTheTypingRowAlone(t *testing.T) {
	// given a freeform menu whose list is empty and one whose match: leaves nothing, when run, then each asks as a text box and a closed one stops
	// (why: people can still answer when a lookup finds nothing)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - EMPTY: { options: [], freeform: true }
		          - NO_MATCH: { options: [a, b], freeform: true, match: ["z*"] }
		      - run: echo "empty=[{{.EMPTY}}] none=[{{.NO_MATCH}}]"
	`
	c := Case{
		Yml:     yml,
		Args:    []string{"t"},
		Answers: map[string][]string{"EMPTY": {"x"}, "NO_MATCH": {"a", "zed"}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "empty=[x] none=[zed]")
	if len(res.Prompts[0].Items) != 0 || len(res.Prompts[1].Items) != 0 {
		t.Errorf("items = %q, %q, want no options", res.Prompts[0].Items, res.Prompts[1].Items)
	}
}

func TestE2E_Get_FreeformWithoutOptionsChangesNothing(t *testing.T) {
	// given a text box, a file picker and a directory picker with freeform: true or false, when run, then each behaves as without it
	// (why: an author can add or remove options: without touching freeform:)
	for _, freeform := range []string{"true", "false"} {
		t.Run(freeform, func(t *testing.T) {
			// Arrange
			yml := `
				tasks:
				  t:
				    steps:
				      - get:
				          - NAME: { freeform: ` + freeform + ` }
				          - F: { type: file, freeform: ` + freeform + ` }
				          - D: { type: dir, freeform: ` + freeform + ` }
				      - run: echo "name=[{{.NAME}}]"
			`
			c := Case{
				Yml:     yml,
				Files:   Files{"hobnob.yml": yml, "a.txt": "x"},
				Args:    []string{"t", "F=a.txt", "D=."},
				Answers: map[string][]string{"NAME": {" ada "}},
				TTY:     true,
			}

			// Act
			res := Run(t, c)

			// Assert
			res.OK(t)
			res.Lines(t, "name=[ada]")
		})
	}
}

func TestE2E_Get_FreeformMenuWithAPathTypeIsStillALoadError(t *testing.T) {
	// given freeform: true on options: with type: file, when the file loads, then it fails naming the variable
	// (why: menus of paths are a separate feature and freeform: doesn't open them)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - P: { type: file, options: [a], freeform: true }
	`

	// Act
	res := Yml(t, yml, "t", "--no-input")

	// Assert
	res.Fails(t)
	res.Err(t, `get entry "P": options: can't be used with type: file`)
}

func TestE2E_Get_FreeformWithMultiLoadsAndTakesTypedEntriesBesideTheOptions(t *testing.T) {
	// given freeform: true beside multi:, when run, then it loads and the list takes an option and a typed entry
	// (why: freeform: opens a multi menu too)
	// Arrange
	c := Case{
		Yml: `
			tasks:
			  t:
			    steps:
			      - get:
			          - TAGS: { options: [a, b], multi: true, freeform: true }
			      - run: echo "tags={{.TAGS}}"
		`,
		Args:    []string{"t"},
		Answers: map[string][]string{"TAGS": {"a,zed"}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "tags=[a,zed]")
}

func TestE2E_Get_SecretFreeformMenuStoresTypedTextAndKeepsItsSpaces(t *testing.T) {
	// given a secret freeform menu, when a typed answer has spaces around it, then it is stored as typed and masked in the log
	// (why: a secret's exact text is the answer)
	// Arrange
	c := Case{
		Yml: `
			tasks:
			  t:
			    steps:
			      - get:
			          - PW: { options: [a], freeform: true, secret: true }
			      - run: '[ "{{.PW}}" = " pw " ] && echo exact'
		`,
		Args:    []string{"t"},
		Answers: map[string][]string{"PW": {" pw "}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "t │ exact")
}

// freeformBranchTask is freeformBranchYml offering options.
func freeformBranchTask(options string) string {
	return strings.Replace(freeformBranchYml, "OPTIONS", options, 1)
}

// closed is yml with freeform: true turned off.
func closed(yml string) string {
	return strings.Replace(yml, "freeform: true", "freeform: false", 1)
}
