package e2e

import (
	"reflect"
	"testing"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/browser"
)

func TestE2E_Browser_EveryLayoutReachesThePageWithItsStart(t *testing.T) {
	// given a get: entry of each layout with a default:, when the page is asked and continues without touching it, then the snapshot names that layout and the start the terminal prompt opens with, a secret's typed text withheld, and the run stores the start
	// (why: the page shows what the question says and never works a layout or a start out for itself)
	// Arrange
	cases := []struct {
		name   string
		entry  string
		layout ask.Layout
		start  ask.Start
		hidden bool
		stored string
	}{
		{name: "text box", entry: `{default: " ada "}`,
			layout: ask.LayoutTextBox, start: ask.Start{Text: "ada"}, stored: "ada"},
		{name: "secret text box", entry: `{secret: true, default: ada}`,
			layout: ask.LayoutTextBox, hidden: true, stored: "ada"},
		{name: "closed menu", entry: `{options: [a, b], default: b}`,
			layout: ask.LayoutClosedMenu, start: ask.Start{Picks: []string{"b"}}, stored: "b"},
		{name: "ticking closed menu", entry: `{options: [a, b, c], multi: true, default: [c, a]}`,
			layout: ask.LayoutClosedMenu, start: ask.Start{Picks: []string{"a", "c"}}, stored: "[a,c]"},
		{name: "freeform single on an option", entry: `{options: [a, b], freeform: true, default: b}`,
			layout: ask.LayoutFreeformSingle, start: ask.Start{Picks: []string{"b"}}, stored: "b"},
		{name: "freeform single on text", entry: `{options: [a, b], freeform: true, default: zed}`,
			layout: ask.LayoutFreeformSingle, start: ask.Start{Text: "zed", OnText: true}, stored: "zed"},
		{name: "secret freeform single on text", entry: `{options: [a, b], freeform: true, secret: true, default: zed}`,
			layout: ask.LayoutFreeformSingle, start: ask.Start{OnText: true}, hidden: true, stored: "zed"},
		{name: "freeform multi", entry: `{options: [a, b], freeform: true, multi: true, default: [zed, b]}`,
			layout: ask.LayoutFreeformMulti, start: ask.Start{Picks: []string{"b"}, Entries: []string{"zed"}}, stored: "[b,zed]"},
		{name: "multi text", entry: `{multi: true, default: [x, y]}`,
			layout: ask.LayoutMultiText, start: ask.Start{Entries: []string{"x", "y"}}, stored: "[x,y]"},
		{name: "secret multi text", entry: `{multi: true, secret: true, default: [x, y]}`,
			layout: ask.LayoutMultiText, start: ask.Start{Entries: []string{"", ""}}, stored: "[x,y]"},
		{name: "freeform single with every option filtered out", entry: `{options: [a, b], freeform: true, match: "z*", default: zed}`,
			layout: ask.LayoutTextBox, start: ask.Start{Text: "zed"}, stored: "zed"},
		{name: "freeform multi with every option filtered out", entry: `{options: [a, b], freeform: true, multi: true, match: "z*", default: [zed]}`,
			layout: ask.LayoutMultiText, start: ask.Start{Entries: []string{"zed"}}, stored: "[zed]"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			yml := `
				tasks:
				  t:
				    steps:
				      - get:
				          - V: ` + tc.entry + `
				      - run: echo v={{.V}}
			`
			var asked browser.Snapshot
			c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
				tab := b.Open()
				asked = tab.Screen(browser.ScreenPrompt)
				b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": nil})
				tab.Screen(browser.ScreenDone)
			}}

			// Act
			res := Run(t, c)

			// Assert
			res.OK(t)
			res.Out(t, "t │ v="+tc.stored+"\n")
			p := asked.Prompt
			if p.Layout != tc.layout || !reflect.DeepEqual(p.Start, tc.start) || p.TextHidden != tc.hidden {
				t.Errorf("layout = %q, start = %#v, hidden = %v", p.Layout, p.Start, p.TextHidden)
			}
		})
	}
}
