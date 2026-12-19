package e2e

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jakesmd/hobnob/internal/browser"
)

// picked is a multi prompt's answer as the page posts it: the options ticked,
// the handles of the ticked entries, and text typed but not added.
func picked(options []string, entries []int, text string) map[string]any {
	return map[string]any{"picks": options, "entries": entries, "text": text}
}

func TestE2E_Browser_MultiFreeformStartsWithItsEntriesAndTakesAddedOnesInTheOrderAdded(t *testing.T) {
	// given a multi freeform menu with a default: holding an option and an entry, when the page adds two entries, one with spaces and one repeated, and confirms with some ticked, then the snapshot listed the starting entry and the run stores the options in their own order, then the entries in the order added
	// (why: hobnob rules on every addition, and the stored list doesn't depend on how it was built)
	// Arrange
	yml := labelsTask("[docs, wip]", "", "")
	var asked browser.Snapshot
	var first, second, again Added
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		asked = tab.Screen(browser.ScreenPrompt)
		first = b.Add(asked.Prompt.ID, "  zed ")
		second = b.Add(asked.Prompt.ID, "alpha")
		again = b.Add(asked.Prompt.ID, "zed")
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": picked([]string{"chore", "bug"}, []int{0, *first.ID, *second.ID}, "")})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "t │ labels=bug|chore|wip|zed|alpha")
	p := asked.Prompt
	if len(p.Entries) != 1 || p.Entries[0].Text != "wip" || len(p.Defaults) != 1 || p.Defaults[0] != "docs" {
		t.Errorf("starting prompt = %+v", p)
	}
	if first.Text != "zed" || second.Text != "alpha" || again.ID == nil || *again.ID != *first.ID {
		t.Errorf("replies = %+v %+v %+v", first, second, again)
	}
}

func TestE2E_Browser_AddingTextThatNamesAnOptionTicksThatOption(t *testing.T) {
	// given a multi freeform menu, when the page adds text equal to an option, then the reply names the option and no entry is made
	// (why: text equal to an option is that option)
	// Arrange
	var reply Added
	c := Case{Yml: labelsTask("", "", ""), Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		asked := tab.Screen(browser.ScreenPrompt)
		reply = b.Add(asked.Prompt.ID, " docs ")
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": picked([]string{reply.Option}, nil, "")})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "t │ labels=docs")
	if reply.Option != "docs" || reply.ID != nil {
		t.Errorf("reply = %+v", reply)
	}
}

func TestE2E_Browser_AddingAnEntryThatFailsMatchIsRefusedWithTheReasonAndThePromptStaysOpen(t *testing.T) {
	// given a multi text prompt with match:, when the page adds text that fails it, then the snapshot carries the refusal, and a later good entry is added and stored
	// (why: the page never judges; hobnob's reason is what the person sees)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - HOSTS: { multi: true, match: ["*.*"] }
		      - run: echo "hosts={{.HOSTS | join "|"}}"
	`
	var asked, refused browser.Snapshot
	var bad, good Added
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		asked = tab.Screen(browser.ScreenPrompt)
		bad = b.Add(asked.Prompt.ID, "localhost")
		refused = tab.Until(func(s browser.Snapshot) bool { return s.Prompt != nil && s.Prompt.Refusal != "" })
		good = b.Add(asked.Prompt.ID, "a.example")
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": picked(nil, []int{*good.ID}, "")})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "t │ hosts=a.example")
	if !strings.Contains(refused.Prompt.Refusal, `"localhost" must match`) || !strings.Contains(bad.Refusal, "localhost") || bad.ID != nil {
		t.Errorf("refusal = %q, reply = %+v", refused.Prompt.Refusal, bad)
	}
	if asked.Prompt.Kind != browser.KindMenu || !asked.Prompt.Multi || !asked.Prompt.Freeform || len(asked.Prompt.Options) != 0 {
		t.Errorf("multi text prompt = %+v", asked.Prompt)
	}
}

func TestE2E_Browser_ContinueAddsTextNotAddedYetOrRefusesItAndKeepsThePromptOpen(t *testing.T) {
	// given a multi text prompt with match:, when the page continues with text that fails it and then with text that passes, then the first keeps the prompt open with the reason and the second is stored with the ticked entries
	// (why: text typed but not added is judged on Continue, not lost)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - HOSTS: { multi: true, match: ["*.*"], default: [a.test] }
		      - run: echo "hosts={{.HOSTS | join "|"}}"
	`
	var refused browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		asked := tab.Screen(browser.ScreenPrompt)
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": picked(nil, []int{0}, "nodots")})
		refused = tab.Until(func(s browser.Snapshot) bool { return s.Prompt != nil && s.Prompt.Refusal != "" })
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": picked(nil, []int{0}, " b.test ")})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "t │ hosts=a.test|b.test")
	if !strings.Contains(refused.Prompt.Refusal, `"nodots"`) {
		t.Errorf("refusal = %q", refused.Prompt.Refusal)
	}
}

func TestE2E_Browser_UntickingAStartingEntryDropsIt(t *testing.T) {
	// given a multi text prompt with two default entries, when the page confirms with only the second's handle, then only it is stored
	// (why: the person can untick what the prompt started with)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - TAGS: { multi: true, default: [x, y] }
		      - run: echo "tags={{.TAGS | join "|"}}"
	`
	var asked browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		asked = tab.Screen(browser.ScreenPrompt)
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": picked(nil, []int{asked.Prompt.Entries[1].ID}, "")})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "t │ tags=y")
	if len(asked.Prompt.Entries) != 2 || asked.Prompt.Entries[0].Text != "x" {
		t.Errorf("entries = %+v", asked.Prompt.Entries)
	}
}

func TestE2E_Browser_SecretMultiFreeformNeverSendsTheTextOrLengthOfDefaultsOrAddedEntriesAndTheyCanBeKeptOrUnticked(t *testing.T) {
	// given a secret multi freeform menu whose default: holds an option and typed text, when the page adds an entry, keeps one default and unticks the other, then no snapshot or reply carries a secret's text or length and the run stores what was kept and added
	// (why: a secret must not reach the page, yet its starting answer is still the person's to change)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - KEYS:
		              options: [dev, staging]
		              multi: true
		              freeform: true
		              secret: true
		              default: [staging, hunter2default]
		      - run: test "{{.KEYS | join "|"}}" = "dev|hunter2default| added-secret "
	`
	var asked browser.Snapshot
	var reply Added
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		asked = tab.Screen(browser.ScreenPrompt)
		reply = b.Add(asked.Prompt.ID, " added-secret ")
		keep := []int{asked.Prompt.Entries[1].ID, *reply.ID}
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": picked([]string{"dev"}, keep, "")})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	raw, _ := json.Marshal(asked)
	if strings.Contains(string(raw), "hunter2") || len(asked.Prompt.Defaults) > 0 {
		t.Errorf("snapshot = %s", raw)
	}
	if len(asked.Prompt.Entries) != 2 || asked.Prompt.Entries[0].Text != "" || asked.Prompt.Entries[1].Text != "" {
		t.Errorf("entries = %+v", asked.Prompt.Entries)
	}
	if strings.Contains(reply.Raw, "secret") || reply.Text != "" || strings.Contains(reply.Raw, "13") {
		t.Errorf("reply = %s", reply.Raw)
	}
}
