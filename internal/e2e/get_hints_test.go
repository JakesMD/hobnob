package e2e

import (
	"maps"
	"slices"
	"testing"

	"github.com/jakesmd/hobnob/internal/browser"
)

// Mutation: store the hint with the name instead of the name alone in config.parseOption
func TestE2E_Get_OptionsMixHintsAndPlainStringsAndTheAnswerIsTheName(t *testing.T) {
	// given a menu mixing `name: info` items and plain strings, when it is
	// answered with an option that has a hint, then the stored value is the
	// name alone and the prompt carried the hints (why: the info only helps
	// the person choose)
	// Arrange
	c := Case{
		Yml: `
			tasks:
			  t:
			    steps:
			      - get:
			          - BRANCH:
			              options:
			                - main: 2 hours ago
			                - fix/crash-on-start: last week
			                - develop
			      - run: echo branch={{.BRANCH}}
		`,
		Args:    []string{"t"},
		Answers: map[string][]string{"BRANCH": {"fix/crash-on-start"}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "branch=fix/crash-on-start")
	want := map[string]string{"main": "2 hours ago", "fix/crash-on-start": "last week"}
	if got := res.Prompts[0]; !slices.Equal(got.Items, []string{"main", "fix/crash-on-start", "develop"}) || !maps.Equal(got.Hints, want) {
		t.Errorf("prompt = %+v", got)
	}
}

// Mutation: skip scope.Mask on a hint in getentry.Judge.renderHints
func TestE2E_Get_HintUsesAnEarlierValueAndMasksASecret(t *testing.T) {
	// given a hint written with an earlier step's value and an earlier
	// secret, when the menu opens, then the hint shows the value and masks
	// the secret as ****, as in say: (why: a hint must never leak a secret)
	// Arrange
	c := Case{
		Yml: `
			tasks:
			  t:
			    steps:
			      - set:
			          - ENV: staging
			      - get:
			          - TOKEN:
			              secret: true
			      - get:
			          - TARGET:
			              options:
			                - app: "{{.ENV}} with {{.TOKEN}}"
		`,
		Args:    []string{"t"},
		Answers: map[string][]string{"TOKEN": {"s3cret"}, "TARGET": {"app"}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	if got := res.Prompts[1].Hints["app"]; got != "staging with ****" {
		t.Errorf("hint = %q", got)
	}
}

// Mutation: drop the one-pair check on an options: item in config.parseOption
func TestE2E_Get_OptionItemWithNoPairOrSeveralFailsAtLoadNamingTheVariable(t *testing.T) {
	// given an options: item that is a map with no pair or with two, when the
	// file loads, then it fails naming the variable before anything runs
	// (why: two pairs are an indentation mistake)
	// Arrange
	for _, item := range []string{"{}", "{a: one, b: two}"} {
		yml := `
			tasks:
			  t:
			    steps:
			      - run: echo ran
			      - get:
			          - PICK:
			              options:
			                - ` + item + `
		`

		// Act
		res := Yml(t, yml, "t", "--no-input")

		// Assert
		res.Fails(t)
		res.Err(t, "PICK")
		res.NotOut(t, "ran")
	}
}

// Mutation: store the hint with the name instead of the name alone in config.parseOption
func TestE2E_Get_MatchDefaultAndPresetSeeTheNameAlone(t *testing.T) {
	// given menus with hints, when match: filters, a default: names an
	// option and a value is passed in, then each works by name and the hint
	// plays no part (why: only the name is a value)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - BY_MATCH:
		              options:
		                - main: 2 hours ago
		                - fix/a: last week
		              match: fix/*
		          - BY_DEFAULT:
		              options:
		                - main: 2 hours ago
		                - develop: yesterday
		              default: develop
		          - BY_PRESET:
		              options:
		                - main: 2 hours ago
		                - develop: yesterday
		      - run: echo "{{.BY_MATCH}} {{.BY_DEFAULT}} {{.BY_PRESET}}"
	`

	// Act
	res := Yml(t, yml, "t", "--no-input", "BY_MATCH=fix/a", "BY_PRESET=main")

	// Assert
	res.OK(t)
	res.Lines(t, "fix/a develop main")
}

// Mutation: skip scope.Mask on a hint in getentry.Judge.renderHints
func TestE2E_Browser_MenuSnapshotCarriesHintsMaskedAndTheAnswerIsTheName(t *testing.T) {
	// given a menu with hints, one holding an earlier secret, when the page
	// answers with a hinted option, then the snapshot lists the hints beside
	// the options with the secret masked and the answer is the name (why: no
	// secret reaches the page)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - TOKEN:
		              secret: true
		      - get:
		          - BRANCH:
		              options:
		                - main: "key {{.TOKEN}}"
		                - develop
		      - run: echo branch={{.BRANCH}}
	`
	var first, asked, done browser.Snapshot
	c := Case{Yml: yml, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		first = tab.Screen(browser.ScreenPrompt)
		b.Post("answer", map[string]any{"id": first.Prompt.ID, "value": "s3cretvalue"})
		asked = tab.Screen(browser.ScreenPrompt)
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": "main"})
		done = tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "t │ branch=main")
	if p := asked.Prompt; !slices.Equal(p.Options, []string{"main", "develop"}) || !slices.Equal(p.Hints, []string{"key ****", ""}) {
		t.Errorf("prompt = %+v", p)
	}
	if len(done.Rail.Answers) != 2 || done.Rail.Answers[1].Value != "main" {
		t.Errorf("answers = %+v", done.Rail.Answers)
	}
}
