package e2e

import (
	"testing"

	"github.com/jakesmd/hobnob/internal/browser"
)

func TestE2E_Browser_AcceptedTextDefaultKeepsItsTabsAndNewlines(t *testing.T) {
	// given text defaults holding a tab and a newline, secret and on a freeform typing row too, when the page continues each prompt as it opened or prompts are off, then the variable is the same exact text
	// (why: an input on the page cannot hold a newline, but must not rewrite the answer)
	// Arrange
	const yml = `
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
	`
	// What page.html posts for an untouched prompt: the start it was sent, or
	// null for one withheld from it.
	accept := func(b *Browser) {
		tab := b.Open()
		last := 0
		for _, answer := range []func(*browser.Prompt) any{
			func(p *browser.Prompt) any { return p.Start.Text },
			func(*browser.Prompt) any { return nil },
			func(p *browser.Prompt) any { return map[string]any{"text": p.Start.Text} },
		} {
			asked := tab.Until(func(s browser.Snapshot) bool { return s.Prompt != nil && s.Prompt.ID > last })
			last = asked.Prompt.ID
			b.Post("answer", map[string]any{"id": last, "value": answer(asked.Prompt)})
		}
		tab.Screen(browser.ScreenDone)
	}
	for mode, c := range map[string]Case{
		"prompts on":  {Yml: yml, Args: []string{"--browser", "t"}, Browser: accept},
		"prompts off": {Yml: yml, Args: []string{"t", "--no-input"}},
	} {
		t.Run(mode, func(t *testing.T) {
			// Act
			res := Run(t, c)

			// Assert
			res.OK(t)
			res.Lines(t, "name exact", "secret exact", "freeform exact")
		})
	}
}
