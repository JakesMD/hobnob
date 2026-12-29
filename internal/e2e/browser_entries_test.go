package e2e

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/browser"
)

// picked is a multi prompt's answer as the page posts it: the options ticked,
// the handles of the ticked entries, and text typed but not added.
func picked(options []string, entries []int, text string) map[string]any {
	return map[string]any{"picks": options, "entries": entries, "text": text}
}

// Mutation: make added text equal to an earlier entry a second entry in browser.adder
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
	if !slices.Equal(p.Start.Entries, []string{"wip"}) || !slices.Equal(p.Start.Picks, []string{"docs"}) {
		t.Errorf("starting prompt = %+v", p)
	}
	if first.Text != "zed" || second.Text != "alpha" || again.ID == nil || *again.ID != *first.ID {
		t.Errorf("replies = %+v %+v %+v", first, second, again)
	}
}

// Mutation: make added text equal to an option an entry instead of naming the option in browser.adder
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

// Mutation: rule on added text in the page without asking ask.Question.Add, in browser.adder
// Mutation: read a multi text prompt's answer as a text box's (add ask.LayoutMultiText to that case in browser.state.PromptAsk)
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
	if asked.Prompt.Layout != ask.LayoutMultiText || !asked.Prompt.Multi || len(asked.Prompt.Options) != 0 {
		t.Errorf("multi text prompt = %+v", asked.Prompt)
	}
}

// Mutation: drop the text from the answer in browser.readMulti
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

// Mutation: drop the starting entries from the browser's answer in browser.PromptAsk
// Mutation: read an entry's handle as a position in the answer, not in the entries kept, in browser.readMulti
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
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": picked(nil, []int{1}, "")})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "t │ tags=y")
	if len(asked.Prompt.Start.Entries) != 2 || asked.Prompt.Start.Entries[0] != "x" {
		t.Errorf("entries = %q", asked.Prompt.Start.Entries)
	}
}

// Mutation: send a secret multi prompt's starting typed entries or the text or length of an added one to the page in browser.shownStart or browser.adder
// Mutation: clear a secret multi menu's starting picks, or send them as typed entries, in browser.shownStart
func TestE2E_Browser_SecretMultiFreeformNeverSendsTheTextOrLengthOfDefaultsOrAddedEntriesAndTheyCanBeKeptOrUnticked(t *testing.T) {
	// given a secret multi freeform menu whose default: holds an option and typed text, when the page adds an entry, unticks the option and keeps the typed default, then the option shows as a default, no snapshot or reply carries a typed secret's text or length and the run stores what was kept and added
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
		keep := []int{0, *reply.ID}
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": picked([]string{"dev"}, keep, "")})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	raw, _ := json.Marshal(asked)
	if strings.Contains(string(raw), "hunter2") {
		t.Errorf("snapshot = %s", raw)
	}
	if !slices.Equal(asked.Prompt.Start.Entries, []string{""}) || !slices.Equal(asked.Prompt.Start.Picks, []string{"staging"}) {
		t.Errorf("start = %#v", asked.Prompt.Start)
	}
	if strings.Contains(reply.Raw, "secret") || reply.Text != "" || strings.Contains(reply.Raw, "14") {
		t.Errorf("reply = %s", reply.Raw)
	}
}

// Mutation: drop the bounds check on entry handles in browser.readMulti
func TestE2E_Browser_AnAnswerNamingAnEntryThatDoesNotExistIsRefusedAndThePromptStaysOpen(t *testing.T) {
	// given a multi text prompt with one default entry, when the page answers with a handle below zero and one past the last entry, then each is refused with a reason and a valid answer is still taken
	// (why: a forged handle must never reach the list of entries)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - TAGS: { multi: true, default: [x] }
		      - run: echo "tags={{.TAGS | join "|"}}"
	`
	var below, past browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		asked := tab.Screen(browser.ScreenPrompt)
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": picked(nil, []int{-1}, "")})
		below = tab.Until(func(s browser.Snapshot) bool { return s.Prompt != nil && s.Prompt.Refusal != "" })
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": picked(nil, []int{1}, "")})
		past = tab.Until(func(s browser.Snapshot) bool { return s.Prompt != nil && s.Prompt.Refusal != "" })
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": picked(nil, []int{0}, "")})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "t │ tags=x")
	if !strings.Contains(below.Prompt.Refusal, "doesn't exist") || !strings.Contains(past.Prompt.Refusal, "doesn't exist") {
		t.Errorf("refusals = %q, %q", below.Prompt.Refusal, past.Prompt.Refusal)
	}
}

// Mutation: drop the open.add == nil guard in browser.state.addEntry
func TestE2E_Browser_AddToAPromptThatTakesNoEntriesIsRefusedAndThePromptStaysOpen(t *testing.T) {
	// given a closed multi menu and then a text prompt, when the page posts an add to each, then each POST is refused and the prompts are still answered
	// (why: only a multi menu that takes typed answers has entries to add to)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - A: { options: [x, y], multi: true }
		          - B: {}
		      - run: echo "a={{.A | join "|"}} b={{.B}}"
	`
	var closedMenu, textPrompt int
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		first := tab.Screen(browser.ScreenPrompt)
		closedMenu = b.Post("add", map[string]any{"id": first.Prompt.ID, "text": "z"})
		b.Post("answer", map[string]any{"id": first.Prompt.ID, "value": []string{"x"}})
		second := tab.Until(func(s browser.Snapshot) bool { return s.Prompt != nil && s.Prompt.VarName == "B" })
		textPrompt = b.Post("add", map[string]any{"id": second.Prompt.ID, "text": "z"})
		b.Post("answer", map[string]any{"id": second.Prompt.ID, "value": "ok"})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "t │ a=x b=ok")
	if closedMenu != http.StatusBadRequest || textPrompt != http.StatusBadRequest {
		t.Errorf("add statuses = %d, %d", closedMenu, textPrompt)
	}
}

// Mutation: keep the old Refusal after an add that succeeds in browser.state.addEntry
func TestE2E_Browser_AnAddThatSucceedsClearsTheEarlierRefusal(t *testing.T) {
	// given a multi text prompt with match:, when the page adds text that is refused and then text that passes, then the snapshot after the second carries no refusal
	// (why: a reason for a refusal that is gone would stay on the page)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - HOSTS: { multi: true, match: ["*.*"] }
		      - run: echo "hosts={{.HOSTS | join "|"}}"
	`
	var after browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		asked := tab.Screen(browser.ScreenPrompt)
		b.Add(asked.Prompt.ID, "localhost")
		tab.Until(func(s browser.Snapshot) bool { return s.Prompt != nil && s.Prompt.Refusal != "" })
		good := b.Add(asked.Prompt.ID, "a.example")
		after = tab.Until(func(s browser.Snapshot) bool { return s.Prompt != nil })
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": picked(nil, []int{*good.ID}, "")})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "t │ hosts=a.example")
	if after.Prompt.Refusal != "" {
		t.Errorf("refusal after a good add = %q", after.Prompt.Refusal)
	}
}
