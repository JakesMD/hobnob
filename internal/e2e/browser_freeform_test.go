package e2e

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/browser"
)

// Mutation: drop the typed-text branch from browser.readPicks
// Mutation: leave Freeform out of the browser.Prompt a menu sends
func TestE2E_Browser_FreeformMenuSaysItTakesTypedAnswersAndStartsOnATypedDefault(t *testing.T) {
	// given a freeform: menu whose default: isn't an option, when the page types a different answer with spaces around it, then the snapshot said typed answers are taken and carried the default, and the run stores the trimmed text
	// (why: the page needs to know to show the typing row and what it starts with, and hobnob rules on the answer)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - BRANCH:
		              options: [main, develop]
		              freeform: true
		              default: fix/empty
		      - run: echo branch={{.BRANCH}}
	`
	var asked, done browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		asked = tab.Screen(browser.ScreenPrompt)
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": map[string]any{"text": " fix/other "}})
		done = tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "t │ branch=fix/other")
	if p := asked.Prompt; p.Layout != ask.LayoutFreeformSingle || p.Start.Text != "fix/empty" || !p.Start.OnText || !slices.Equal(p.Options, []string{"main", "develop"}) {
		t.Errorf("prompt = %+v", p)
	}
	if len(done.Rail.Answers) != 1 || done.Rail.Answers[0].Value != "fix/other" {
		t.Errorf("answers = %+v", done.Rail.Answers)
	}
}

func TestE2E_Browser_TypedAnswerThatFailsMatchIsRefusedWithTheReasonAndAClosedMenuRefusesIt(t *testing.T) {
	// given a freeform: menu with a match: and a closed menu, when the page types text that fails the match and text that isn't an option, then each is refused with its reason and the prompt stays open
	// (why: hobnob rules on typed answers, never the page, and only freeform: opens a menu to them)
	// Arrange
	freeform := `
		tasks:
		  t:
		    steps:
		      - get:
		          - BRANCH:
		              options: [fix/a, docs/b]
		              freeform: true
		              match: ["fix/*"]
		      - run: echo branch={{.BRANCH}}
	`
	closed := `
		tasks:
		  t:
		    steps:
		      - get:
		          - BRANCH:
		              options: [main, develop]
		      - run: echo branch={{.BRANCH}}
	`
	var refusedMatch, refusedClosed browser.Snapshot
	play := func(yml string, refused *browser.Snapshot, answer map[string]any, then any) *Result {
		return Run(t, Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
			tab := b.Open()
			asked := tab.Screen(browser.ScreenPrompt)
			b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": answer})
			*refused = tab.Until(func(s browser.Snapshot) bool { return s.Prompt != nil && s.Prompt.Refusal != "" })
			b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": then})
			tab.Screen(browser.ScreenDone)
		}})
	}

	// Act
	matched := play(freeform, &refusedMatch, map[string]any{"text": "bad"}, map[string]any{"text": "fix/x"})
	notOffered := play(closed, &refusedClosed, map[string]any{"text": "fix/x"}, "develop")

	// Assert
	matched.OK(t)
	matched.Out(t, "t │ branch=fix/x")
	notOffered.OK(t)
	notOffered.Out(t, "t │ branch=develop")
	if !strings.Contains(refusedMatch.Prompt.Refusal, "must match fix/*") || !strings.Contains(refusedClosed.Prompt.Refusal, "not one of the options") {
		t.Errorf("match refusal = %q, closed refusal = %q", refusedMatch.Prompt.Refusal, refusedClosed.Prompt.Refusal)
	}
}

// Mutation: send a secret freeform menu's typed default to the page from browser.shownStart
// Mutation: clear a secret single choice's option default in browser.shownStart
// Mutation: say a secret option default has hidden text in browser.shownStart
func TestE2E_Browser_SecretFreeformDefaultReachesThePageOnlyAsTheOptionItNames(t *testing.T) {
	// given a secret freeform: menu whose default: is typed text and another whose default: is an option, when each page continues without touching it, then the typed default is absent from its snapshot, the option default is the chosen option and each run stores it
	// (why: a secret default's text must not reach the page, while an option is already on screen and starts chosen as in the terminal)
	// Arrange
	menu := func(def string) string {
		return `
		tasks:
		  t:
		    steps:
		      - get:
		          - KEY:
		              options: [dev, staging]
		              freeform: true
		              secret: true
		              default: ` + def + `
		      - run: echo key={{.KEY}}
	`
	}
	var typedAsked, optionAsked browser.Snapshot
	play := func(def string, asked *browser.Snapshot, continued any) *Result {
		return Run(t, Case{Yml: menu(def), Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
			tab := b.Open()
			*asked = tab.Screen(browser.ScreenPrompt)
			b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": continued})
			tab.Screen(browser.ScreenDone)
		}})
	}

	// Act
	typed := play("hunter2default", &typedAsked, nil)
	option := play("staging", &optionAsked, "staging")

	// Assert
	typed.OK(t)
	typed.Out(t, "key=hunter2default")
	option.OK(t)
	option.Out(t, "key=staging")
	raw, _ := json.Marshal(typedAsked)
	if strings.Contains(string(raw), "hunter2") || !typedAsked.Prompt.TextHidden {
		t.Errorf("typed default's snapshot = %s", raw)
	}
	if p := optionAsked.Prompt; !slices.Equal(p.Start.Picks, []string{"staging"}) || p.Start.OnText || p.TextHidden {
		t.Errorf("option default's prompt = %+v", p)
	}
}
