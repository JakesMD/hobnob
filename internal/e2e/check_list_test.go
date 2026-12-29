package e2e

import (
	"reflect"
	"testing"

	"github.com/jakesmd/hobnob/internal/browser"
)

// Mutation: keep asking checks after one refused in ask.Question.checked
func TestE2E_Check_FirstRefusingCheckIsReportedAlone(t *testing.T) {
	// given two checks that record each run, when answers break both, then the second, then neither, then only the first that refuses is shown and nothing after it runs
	// (why: a person fixes one thing at a time, and a command isn't run on an answer already refused)
	// Arrange
	c := Case{
		Yml: `
			tasks:
			  t:
			    steps:
			      - get:
			          - TAG:
			              check:
			                - 'echo one-{{.TAG}} >> checks; [ {{.TAG}} != both ]'
			                - 'echo two-{{.TAG}} >> checks; [ {{.TAG}} = good ]'
			      - run: cat checks
		`,
		Args:    []string{"t"},
		Answers: map[string][]string{"TAG": {"both", "second", "good"}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "one-both", "one-second", "two-second", "one-good", "two-good")
	want := []string{
		`validation failed: echo one-{{.TAG}} >> checks; [ {{.TAG}} != both ]`,
		`validation failed: echo two-{{.TAG}} >> checks; [ {{.TAG}} = good ]`,
	}
	if got := res.Prompts[0].Refusals; !reflect.DeepEqual(got, want) {
		t.Errorf("refusals = %q, want %q", got, want)
	}
}

// Mutation: keep only the first item of a check: list in config.parseChecks
func TestE2E_Check_SetOrDefaultedValueFailsOnTheFirstRefusingCheck(t *testing.T) {
	// given two checks of which only the second refuses, when the value comes from the command line or a --no-input default, then the step fails with that check and the variable named
	// (why: a value nobody typed is held to the same list)
	for name, c := range map[string]struct{ modifiers, arg, want string }{
		"preset":  {``, "TAG=bad", `get TAG: validation failed: [ {{.TAG}} = good ]`},
		"default": {`default: bad,`, "", `get TAG: --no-input: validation failed: [ {{.TAG}} = good ]`},
	} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			yml := `
				tasks:
				  t:
				    steps:
				      - get:
				          - TAG: { ` + c.modifiers + ` check: ["true", "[ {{.TAG}} = good ]"] }
			`
			args := []string{"t", "--no-input"}
			if c.arg != "" {
				args = append(args, c.arg)
			}

			// Act
			res := Yml(t, yml, args...)

			// Assert
			res.Fails(t)
			res.Err(t, c.want)
		})
	}
}

// Mutation: read a blank check: key as an item in config.parseChecks
func TestE2E_Check_OneItemListIsTheLoneStringAndEmptyIsNoCheck(t *testing.T) {
	// given the same condition alone and in a one-item list, and an empty list, blank string and blank key, when answered, then the first two refuse alike and the rest accept anything
	// (why: the forms mean the same thing)
	for name, c := range map[string]struct {
		check    string
		refusals []string
	}{
		"lone string":   {`check: '[ {{.TAG}} = good ]'`, []string{"validation failed: [ {{.TAG}} = good ]"}},
		"one-item list": {`check: ['[ {{.TAG}} = good ]']`, []string{"validation failed: [ {{.TAG}} = good ]"}},
		"empty list":    {`check: []`, nil},
		"empty item":    {`check: [""]`, nil},
		"blank key":     {`check:`, nil},
	} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			cs := Case{
				Yml: `
					tasks:
					  t:
					    steps:
					      - get:
					          - TAG:
					              ` + c.check + `
					      - run: echo tag={{.TAG}}
				`,
				Args:    []string{"t"},
				Answers: map[string][]string{"TAG": {"bad", "good"}},
				TTY:     true,
			}

			// Act
			res := Run(t, cs)

			// Assert
			res.OK(t)
			if got := res.Prompts[0].Refusals; !reflect.DeepEqual(got, c.refusals) {
				t.Errorf("refusals = %q, want %q", got, c.refusals)
			}
		})
	}
}

// Mutation: hand a multi: check only the first pick in getentry.Judge.check
func TestE2E_Check_EveryCheckOnAMultiEntrySeesTheWholeList(t *testing.T) {
	// given a multi: menu with two checks on the list, when lists break each in turn, then each is refused by that check
	// (why: a check rules on the answer, not on one pick of it)
	// Arrange
	c := Case{
		Yml: `
			tasks:
			  t:
			    steps:
			      - get:
			          - TAGS:
			              options: [a, b, c]
			              multi: true
			              check:
			                - '[ {{ len .TAGS }} -le 2 ]'
			                - '[ {{ join "," .TAGS }} != a,b ]'
			      - run: echo tags={{ join "," .TAGS }}
		`,
		Args:    []string{"t"},
		Answers: map[string][]string{"TAGS": {"a,b,c", "a,b", "b,c"}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "tags=b,c")
	want := []string{`validation failed: [ {{ len .TAGS }} -le 2 ]`, `validation failed: [ {{ join "," .TAGS }} != a,b ]`}
	if got := res.Prompts[0].Refusals; !reflect.DeepEqual(got, want) {
		t.Errorf("refusals = %q, want %q", got, want)
	}
}

// Mutation: accept a list as a check: item in config.parseCheck
// Mutation: accept a blank check: item in config.parseCheck
func TestE2E_Check_AnItemThatIsNotTextFailsAtLoad(t *testing.T) {
	// given a check: item that is a list, a mapping or nothing, or a check: that is a mapping, when loaded, then it fails naming the entry
	// (why: a typo doesn't silently disable a check)
	for name, check := range map[string]string{
		"nested list":  `[["true"]]`,
		"mapping item": `[{ when: "true" }]`,
		"null item":    `["true", null]`,
		"lone mapping": `{ when: "true" }`,
	} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			yml := `
				tasks:
				  t:
				    steps:
				      - get:
				          - TAG: { check: ` + check + ` }
			`

			// Act
			res := Yml(t, yml, "t", "TAG=x")

			// Assert
			res.Fails(t)
			res.Err(t, `get entry "TAG" check: an item must be text`)
		})
	}
}

// Mutation: resolve no alias on check: in config.parseChecks
func TestE2E_Check_AnAliasedListIsTheList(t *testing.T) {
	// given two entries sharing one check: list by anchor, when the second gets a value the list refuses, then the step fails with that check
	// (why: an anchored list isn't silently dropped)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - A: { check: &rules ['true', 'false'], optional: true }
		          - B: { check: *rules }
	`

	// Act
	res := Yml(t, yml, "t", "--no-input", "B=x")

	// Assert
	res.Fails(t)
	res.Err(t, "get B: validation failed: false")
}

// Mutation: stop judging after the first check in ask.Question.checked
func TestE2E_Browser_ALaterCheckRefusesInTheTerminalsWords(t *testing.T) {
	// given two checks of which only the second refuses, when the page sends a bad answer, then it shows the refusal a terminal would
	// (why: both front ends share one judge)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - TAG:
		              check: ["true", "[ {{.TAG}} = good ]"]
		      - run: echo tag={{.TAG}}
	`
	var refusal string
	c := Case{Files: Files{"hobnob.yml": yml}, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		id := tab.Screen(browser.ScreenPrompt).Prompt.ID
		b.Post("answer", map[string]any{"id": id, "value": "bad"})
		refusal = tab.Until(func(s browser.Snapshot) bool { return s.Prompt != nil && s.Prompt.Refusal != "" }).Prompt.Refusal
		b.Post("answer", map[string]any{"id": id, "value": "good"})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	if want := "validation failed: [ {{.TAG}} = good ]"; refusal != want {
		t.Errorf("refusal = %q, want %q", refusal, want)
	}
}
