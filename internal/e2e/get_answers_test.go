package e2e

import (
	"net/http"
	"testing"

	"github.com/jakesmd/hobnob/internal/browser"
)

// Mutation: drop the trimming of typed text in ask.Question.trimmed
func TestE2E_Get_TextAnswerIsStoredWithoutTheSpacesAroundIt(t *testing.T) {
	// given a text get:, when the answer has spaces around it, then the
	// stored value has none (why: a stray space breaks a later step)
	// Arrange
	c := Case{
		Yml: `
			tasks:
			  t:
			    steps:
			      - get:
			          - NAME: {}
			      - run: echo "name=[{{.NAME}}]"
		`,
		Args:    []string{"t"},
		Answers: map[string][]string{"NAME": {"  ada lovelace "}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "name=[ada lovelace]")
}

// Mutation: trim a secret's text too in ask.Question.trimmed
func TestE2E_Get_SecretAnswerKeepsItsSpaces(t *testing.T) {
	// given a secret: true get:, when the answer ends in a space, then the
	// exact text is stored (why: a password may contain spaces)
	// Arrange
	c := Case{
		Yml: `
			tasks:
			  t:
			    steps:
			      - get:
			          - PW:
			              secret: true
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
	res.Lines(t, "exact")
}

// Mutation: drop the trimming of typed text in ask.Question.trimmed
func TestE2E_Get_OnlySpacesIsRefusedWhenRequiredAndNoAnswerWhenOptional(t *testing.T) {
	// given a required and an optional text get:, when each is answered with
	// only spaces, then the required one asks again and the optional one is
	// empty (why: only spaces counts as empty)
	// Arrange
	c := Case{
		Yml: `
			tasks:
			  t:
			    steps:
			      - get:
			          - NEED: {}
			          - MAYBE:
			              optional: true
			      - run: echo "need=[{{.NEED}}] maybe=[{{.MAYBE}}]"
		`,
		Args:    []string{"t"},
		Answers: map[string][]string{"NEED": {"   ", "ok"}, "MAYBE": {"  "}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "need=[ok] maybe=[]")
	if got := res.Prompts[0].Refusals; len(got) != 1 || got[0] != "an answer is required" {
		t.Errorf("refusals = %q", got)
	}
}

// Mutation: let an empty options: list fall through to a text box in getentry.Judge.Question
func TestE2E_Get_EmptyOptionsListStopsTheTask(t *testing.T) {
	// given options: [] and options: from an empty list variable, when run,
	// then each stops the task naming the variable without asking (why: an
	// empty list silently becoming a text box hides a failed lookup)
	for name, options := range map[string]string{"written out": "[]", "from a variable": "{{.NONE}}"} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			c := Case{
				Yml: `
					vars:
					  - NONE: []
					tasks:
					  t:
					    steps:
					      - get:
					          - TAG:
					              options: ` + options + `
					      - run: echo tag={{.TAG}}
				`,
				Args: []string{"t"},
				TTY:  true,
			}

			// Act
			res := Run(t, c)

			// Assert
			res.Fails(t)
			res.Err(t, "get TAG: no options to choose from")
			res.Prompted(t /* none */)
		})
	}
}

// Mutation: let an empty options: list fall through to a text box in getentry.Judge.Question
func TestE2E_Get_EmptyOptionsListOptionalIsEmptyWithoutAsking(t *testing.T) {
	// given an empty options: list with optional: true, with and without
	// multi:, when run, then the variable is empty ([] under multi:) and
	// nothing is asked (why: optional means no answer is fine)
	// Arrange
	c := Case{
		Yml: `
			tasks:
			  t:
			    steps:
			      - get:
			          - ONE:
			              options: []
			              optional: true
			          - MANY:
			              options: []
			              multi: true
			              optional: true
			      - run: echo "one=[{{.ONE}}] many={{.MANY}}"
		`,
		Args: []string{"t"},
		TTY:  true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "one=[] many=[]")
	res.Prompted(t /* none */)
}

// Mutation: drop the trimming of typed text in ask.Question.trimmed
func TestE2E_Browser_TextAnswerIsTrimmedAndASecretKeepsItsSpaces(t *testing.T) {
	// given a text and a secret get:, when the page answers both with spaces
	// around them, then the text is stored trimmed and the secret as typed
	// (why: the browser follows the same rules as the terminal)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - NAME: {}
		          - PW:
		              secret: true
		      - run: '[ "{{.NAME}}" = "Grace" ] && [ "{{.PW}}" = " pw " ] && echo exact'
	`
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		asked := tab.Screen(browser.ScreenPrompt)
		if status := b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": "  Grace "}); status != http.StatusNoContent {
			b.Fail("answer status = %d", status)
		}
		next := tab.Until(func(s browser.Snapshot) bool { return s.Prompt != nil && s.Prompt.ID != asked.Prompt.ID })
		b.Post("answer", map[string]any{"id": next.Prompt.ID, "value": " pw "})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "t │ exact")
}

// Mutation: test len(FromList) instead of HasOptions in config.parseGetNode's options-with-a-path-type check
func TestE2E_Get_EmptyOptionsWithAPathTypeFailsAtLoadNamingTheVariable(t *testing.T) {
	// given options: [] on a type: file and a type: dir entry, when the file
	// loads, then each fails naming the variable (why: options: with a path
	// type is an error, however empty the list)
	for _, kind := range []string{"file", "dir"} {
		t.Run(kind, func(t *testing.T) {
			// Arrange
			yml := `
				tasks:
				  t:
				    steps:
				      - get:
				          - PATH_VAR:
				              type: ` + kind + `
				              options: []
				              default: a.txt
			`

			// Act
			res := Yml(t, yml, "t", "--no-input")

			// Assert
			res.Fails(t)
			res.Err(t, `get entry "PATH_VAR": options: can't be used with type: `+kind)
		})
	}
}

// Mutation: trim only the space character in ask.Question.trimmed
func TestE2E_Get_TabsAroundATextAnswerAreRemovedAndALoneTabIsEmpty(t *testing.T) {
	// given a required text get: and an optional one, when the answers have
	// tabs around them or are only a tab, then the text is stored without
	// them and the lone tab is refused or skips (why: the browser posts tabs
	// the terminal turns into spaces)
	// Arrange
	c := Case{
		Yml: `
			tasks:
			  t:
			    steps:
			      - get:
			          - NAME: {}
			          - NOTE: { optional: true }
			      - run: echo "name=[{{.NAME}}] note=[{{.NOTE}}]"
		`,
		Args:    []string{"t"},
		Answers: map[string][]string{"NAME": {"\t", "\tada\t"}, "NOTE": {"\t"}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "name=[ada] note=[]")
	if got := res.Prompts[0].Refusals; len(got) != 1 {
		t.Errorf("refusals = %q, want one for the lone tab", got)
	}
}

// Mutation: trim a secret's tabs too in ask.Question.trimmed
func TestE2E_Browser_SecretAnswerKeepsItsTabs(t *testing.T) {
	// given a secret get:, when the page's answer has tabs around it, then
	// they are kept (why: a secret's exact text is the answer; the terminal's
	// text box can't hold a tab, so only the page can send one)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - PW: { secret: true }
		      - run: '[ "{{.PW}}" = "$(printf "\tpw\t")" ] && echo exact'
	`
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		asked := tab.Screen(browser.ScreenPrompt)
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": "\tpw\t"})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "t │ exact")
}

// Mutation: trim only the space character in ask.Question.trimmed
func TestE2E_Browser_TabsAroundATextAnswerAreRemovedAndALoneTabIsRefused(t *testing.T) {
	// given a required text get:, when the page posts a lone tab and then an
	// answer with tabs around it, then the tab is refused and the answer is
	// stored without them (why: the browser follows the terminal's rules)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - NAME: {}
		      - run: '[ "{{.NAME}}" = "Grace" ] && echo trimmed'
	`
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		asked := tab.Screen(browser.ScreenPrompt)
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": "\t"})
		refused := tab.Until(func(s browser.Snapshot) bool { return s.Prompt != nil && s.Prompt.Refusal != "" })
		b.Post("answer", map[string]any{"id": refused.Prompt.ID, "value": "\tGrace\t"})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "t │ trimmed")
}

// Mutation: drop the no-options check from getentry.Judge.Default
func TestE2E_Get_OptionalMenuWithNoOptionsAndADefaultIsEmptyWithPromptsOff(t *testing.T) {
	// given optional menus with a default: and no options, from an empty
	// list and from a match: that leaves none, single and multi, when run
	// --no-input, then each is empty ([] under multi:) like at the prompt
	// (why: the same task must behave the same either way)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - EMPTY: { options: [], optional: true, default: a }
		          - EMPTY_MANY: { options: [], optional: true, multi: true, default: [a] }
		          - NONE_MATCH: { options: [a, b], match: ["z*"], optional: true, default: a }
		          - NONE_MATCH_MANY: { options: [a, b], match: ["z*"], optional: true, multi: true, default: [a] }
		      - run: echo "[{{.EMPTY}}] {{.EMPTY_MANY}} [{{.NONE_MATCH}}] {{.NONE_MATCH_MANY}}"
	`

	// Act
	res := Yml(t, yml, "t", "--no-input")

	// Assert
	res.OK(t)
	res.Lines(t, "[] [] [] []")
}

// Mutation: drop the no-options check from getentry.Judge.Default
func TestE2E_Get_RequiredMenuWithNoOptionsAndADefaultStopsNamingTheVariableWithPromptsOff(t *testing.T) {
	// given required menus with a default: and no options, from an empty list
	// and from a match: that leaves none, when run --no-input, then each
	// stops naming the variable (why: a failed lookup is not a wrong default)
	for name, lists := range map[string][2]string{
		"empty list":      {"[]", "[]"},
		"match left none": {"[a, b]", "['z*']"},
	} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			yml := `
				tasks:
				  t:
				    steps:
				      - get:
				          - TAG:
				              options: ` + lists[0] + `
				              match: ` + lists[1] + `
				              default: a
			`

			// Act
			res := Yml(t, yml, "t", "--no-input")

			// Assert
			res.Fails(t)
			res.Err(t, "get TAG: --no-input: no options")
		})
	}
}

// Mutation: leave a text prompt's default untrimmed in getentry.Judge.Question
// Mutation: leave a text default untrimmed in getentry.Judge.Default, or trim a secret's
func TestE2E_Get_TextDefaultIsTrimmedWithPromptsOnAndOffUnlessSecret(t *testing.T) {
	// given a text get: whose default: has spaces around it, and a secret one,
	// when run with prompts off and when enter keeps the default, then the
	// text default is stored trimmed both ways and the secret's exact (why:
	// a default is judged like a typed answer)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - NAME: { default: "  ada " }
		          - PW: { secret: true, default: " pw " }
		      - run: '[ "{{.NAME}}" = "ada" ] && [ "{{.PW}}" = " pw " ] && echo ok'
	`

	// Act
	off := Yml(t, yml, "t", "--no-input")
	on := Run(t, Case{Yml: yml, Args: []string{"t"}, TTY: true, Answers: map[string][]string{"NAME": {startingAnswer}, "PW": {startingAnswer}}})

	// Assert
	off.OK(t)
	off.Out(t, "t │ ok")
	on.OK(t)
	on.Out(t, "t │ ok")
	on.Opened(t, 0, "› ada")
	on.Opened(t, 1, "› ••••")
}

// Mutation: drop the map check on default: in config.parseGetNode
func TestE2E_Get_MapDefaultFailsAtLoadNamingTheVariable(t *testing.T) {
	// given a default: written as a map, with and without multi:, when the
	// file loads, then it fails naming the variable (why: a map was silently
	// ignored before, and a prompt can't start from one)
	for name, modifiers := range map[string]string{"single": "default: {k: v}", "multi": "multi: true, default: {k: v}"} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			yml := `
				tasks:
				  t:
				    steps:
				      - get:
				          - OPTS: { ` + modifiers + ` }
			`

			// Act
			res := Yml(t, yml, "t", "--no-input")

			// Assert
			res.Fails(t)
			res.Err(t, `get entry "OPTS": default: can't be a map`)
		})
	}
}

// Mutation: leave a multi: entry empty text, not an empty list, in runner.setNoAnswer
func TestE2E_Get_OptionalMultiMenuWithNothingOfferedIsAnUncheckedEmptyListWithPromptsOnOrOff(t *testing.T) {
	// given an optional multi menu with no options and a check: an empty list would fail, when run with prompts on and off, then both store [] without judging it
	// (why: nothing was asked, so there is no answer for check: to judge, however the run was started)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - OPTS: { multi: true, optional: true, options: [], default: a, check: '{{ .OPTS | len }} > 0' }
		      - run: echo 'opts={{.OPTS}}'
	`

	// Act
	on := Run(t, Case{Yml: yml, Args: []string{"t"}, TTY: true})
	off := Yml(t, yml, "t", "--no-input")

	// Assert
	on.OK(t)
	on.Out(t, "opts=[]")
	off.OK(t)
	off.Out(t, "opts=[]")
}

// Mutation: leave Multi off the question in getentry.Judge.noAnswer
func TestE2E_Get_OptionalMultiWithNoAnswerIsAnUncheckedEmptyListWithPromptsOnOrOff(t *testing.T) {
	// given optional multi: entries, a menu, a text one and one with default: [], each with a check: that always fails, when nothing is ticked at the prompt or prompts are off, then each stores [] without judging it
	// (why: check: judges an answer, and there is none, however the run was started)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - MENU: { multi: true, optional: true, options: [a], check: 'false' }
		          - TEXTS: { multi: true, optional: true, check: 'false' }
		          - BLANK: { multi: true, optional: true, options: [a], default: [], check: 'false' }
		      - run: echo 'got={{.MENU}}{{.TEXTS}}{{.BLANK}}'
	`

	// Act
	on := Run(t, Case{Yml: yml, Args: []string{"t"}, TTY: true, Answers: map[string][]string{"MENU": {""}, "TEXTS": {""}, "BLANK": {""}}})
	off := Yml(t, yml, "t", "--no-input")

	// Assert
	on.OK(t)
	on.Out(t, "got=[][][]")
	off.OK(t)
	off.Out(t, "got=[][][]")
}

// Mutation: answer with the drawn text in tui.promptModel.typedText, losing a default's tabs
func TestE2E_Get_AcceptedTextDefaultKeepsItsTabsAndNewlines(t *testing.T) {
	// given text defaults holding a tab and a newline, secret and on a
	// freeform typing row too, when each prompt is accepted as it opened or
	// prompts are off, then the variable is the same exact text (why: a
	// terminal line cannot draw those, but must not rewrite the answer)
	for mode, args := range map[string][]string{"prompts on": {"t"}, "prompts off": {"t", "--no-input"}} {
		t.Run(mode, func(t *testing.T) {
			// Arrange
			c := Case{
				Yml: `
					tasks:
					  t:
					    steps:
					      - get:
					          - NAME:
					              default: "a\tb\nc"
					          - PW:
					              secret: true
					              default: " d\te\nf "
					          - ENV:
					              options: [dev]
					              freeform: true
					              default: "g\th\ni"
					      - run: '[ "{{.NAME}}" = "$(printf "a\tb\nc")" ] && echo name exact'
					      - run: '[ "{{.PW}}" = "$(printf " d\te\nf ")" ] && echo secret exact'
					      - run: '[ "{{.ENV}}" = "$(printf "g\th\ni")" ] && echo freeform exact'
				`,
				Args: args,
				TTY:  true,
			}
			if mode == "prompts on" {
				c.Answers = map[string][]string{"NAME": {startingAnswer}, "PW": {startingAnswer}, "ENV": {startingAnswer}}
			}

			// Act
			res := Run(t, c)

			// Assert
			res.OK(t)
			res.Lines(t, "name exact", "secret exact", "freeform exact")
			if mode == "prompts on" {
				res.Opened(t, 1, "› ••••")
			}
		})
	}
}
