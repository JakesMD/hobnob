package e2e

import (
	"net/http"
	"testing"

	"github.com/jakesmd/hobnob/internal/browser"
)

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
