package e2e

import (
	"reflect"
	"testing"

	"github.com/jakesmd/hobnob/internal/browser"
)

// Mutation: refuse a rule in the rule's own words in getentry.Judge.check
func TestE2E_Check_ARefusingRuleShowsItsErrorAlone(t *testing.T) {
	// given a rule with an error, when a bad answer is typed and then a good one, then the refusal is the error with nothing in front of it
	// (why: a shell condition means nothing to someone who didn't write it)
	// Arrange
	c := Case{
		Yml: `
			tasks:
			  t:
			    steps:
			      - get:
			          - TAG:
			              check:
			                - rule: "[ {{.TAG}} = good ]"
			                  error: the only tag is good
			      - run: echo tag={{.TAG}}
		`,
		Args:    []string{"t"},
		Answers: map[string][]string{"TAG": {"bad", "good"}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "tag=good")
	want := []string{"the only tag is good"}
	if got := res.Prompts[0].Refusals; !reflect.DeepEqual(got, want) {
		t.Errorf("refusals = %q, want %q", got, want)
	}
}

// Mutation: accept an unknown key in a check: item in config.parseRule
// Mutation: accept a rule: with no error: in config.parseRule
// Mutation: accept a non-text value in config.parseRule
// Mutation: accept a blank value in config.parseRule
// Mutation: accept a key written twice in config.parseRule
// Mutation: accept a lone mapping as check: in config.parseChecks
func TestE2E_Check_AMalformedRuleFailsAtLoad(t *testing.T) {
	// given a check: mapping that isn't a list item of exactly rule: and error: as text, when loaded, then it fails naming the entry
	// (why: a typo doesn't silently disable a check)
	for name, c := range map[string]struct{ check, want string }{
		"rule with no error": {`[{ rule: "true" }]`, `an item with a rule: needs an error:`},
		"error with no rule": {`[{ error: nope }]`, `an item with a rule: needs an error:`},
		"empty mapping":      {`[{}]`, `an item with a rule: needs an error:`},
		"unknown key":        {`[{ rule: "true", error: nope, hint: x }]`, `unknown key "hint"`},
		"key written twice":  {`[{ rule: "false", rule: "true", error: nope }]`, `rule: is written twice`},
		"error is a list":    {`[{ rule: "true", error: [nope] }]`, `error: must be text`},
		"rule is a mapping":  {`[{ rule: { a: b }, error: nope }]`, `rule: must be text`},
		"blank error":        {`[{ rule: "true", error: "" }]`, `error: must not be empty`},
		"blank rule":         {`[{ rule: "", error: nope }]`, `rule: must not be empty`},
		"null rule":          {`[{ rule: null, error: nope }]`, `rule: must be text`},
		"lone mapping":       {`{ rule: "true", error: nope }`, `a rule: with its error: goes in a list`},
	} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			yml := `
				tasks:
				  t:
				    steps:
				      - get:
				          - TAG: { check: ` + c.check + ` }
			`

			// Act
			res := Yml(t, yml, "t", "TAG=x")

			// Assert
			res.Fails(t)
			res.Err(t, `get entry "TAG" check: `+c.want)
		})
	}
}

// Mutation: render error: without the candidate as the entry's variable in getentry.Judge.renderError
// Mutation: show error: as written in getentry.Judge.check
func TestE2E_Check_AnErrorQuotesTheAnswerAndOtherVariables(t *testing.T) {
	// given an error naming the prompt's variable and another one, when an answer is refused, then both are filled in
	// (why: a message can say what was wrong with this answer)
	// Arrange
	c := Case{
		Yml: `
			tasks:
			  t:
			    steps:
			      - set: [{ HOST: db }]
			      - get:
			          - PORT:
			              check:
			                - rule: "[ {{.PORT}} != 80 ]"
			                  error: "{{ .PORT }} is taken on {{ .HOST }}"
		`,
		Args:    []string{"t"},
		Answers: map[string][]string{"PORT": {"80", "81"}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	want := []string{"80 is taken on db"}
	if got := res.Prompts[0].Refusals; !reflect.DeepEqual(got, want) {
		t.Errorf("refusals = %q, want %q", got, want)
	}
}

// Mutation: mask nothing of the candidate in getentry.Judge.masked
// Mutation: mask only the whole list of a secret multi: answer in getentry.Judge.masked
// Mutation: mask no other secret in getentry.Judge.masked
func TestE2E_Check_AnErrorMasksSecrets(t *testing.T) {
	// given an error quoting a secret answer, or another secret, when the answer is refused, then the secret reads ****
	// (why: a refused secret isn't printed in the clear)
	for name, c := range map[string]struct{ modifiers, rule, error, bad, want string }{
		"typed secret":     {`secret: true,`, `"[ {{.TOKEN}} = good ]"`, `"{{ .TOKEN }} is wrong"`, "abc", "**** is wrong"},
		"secret list":      {`secret: true, multi: true,`, `"[ {{ len .TOKEN }} -le 1 ]"`, `'{{ join " and " .TOKEN }} are too many'`, "abc,def", "**** and **** are too many"},
		"another variable": {``, `"[ {{.TOKEN}} = good ]"`, `"not the same as {{ .PASSWORD }}"`, "abc", "not the same as ****"},
	} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			cs := Case{
				Yml: `
					tasks:
					  t:
					    steps:
					      - set: [{ PASSWORD: { value: hunter2, secret: true } }]
					      - get:
					          - TOKEN: { ` + c.modifiers + ` check: [{ rule: ` + c.rule + `, error: ` + c.error + ` }] }
				`,
				Args:    []string{"t"},
				Answers: map[string][]string{"TOKEN": {c.bad, "good"}},
				TTY:     true,
			}

			// Act
			res := Run(t, cs)

			// Assert
			res.OK(t)
			want := []string{c.want}
			if got := res.Prompts[0].Refusals; !reflect.DeepEqual(got, want) {
				t.Errorf("refusals = %q, want %q", got, want)
			}
		})
	}
}

// Mutation: judge every plain string before the rules in getentry.Judge.setChecks
func TestE2E_Check_TheFirstRefusingRuleOrStringWins(t *testing.T) {
	// given a plain string between two rules, when answers break all three, then the last two, then the last, then each shows only the first one broken
	// (why: the author controls which problem is reported first, and writes an error only where it's worth it)
	// Arrange
	c := Case{
		Yml: `
			tasks:
			  t:
			    steps:
			      - get:
			          - N:
			              check:
			                - { rule: "[ {{.N}} -gt 1 ]", error: too small }
			                - "[ {{.N}} -gt 2 ]"
			                - { rule: "[ {{.N}} -gt 3 ]", error: still too small }
		`,
		Args:    []string{"t"},
		Answers: map[string][]string{"N": {"1", "2", "3", "4"}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	want := []string{"too small", "validation failed: [ {{.N}} -gt 2 ]", "still too small"}
	if got := res.Prompts[0].Refusals; !reflect.DeepEqual(got, want) {
		t.Errorf("refusals = %q, want %q", got, want)
	}
}

// Mutation: hand error: only the first pick of a multi: answer in getentry.Judge.renderError
func TestE2E_Check_ARuleAndItsErrorSeeTheWholeList(t *testing.T) {
	// given a multi: menu with a rule capping the count, when too many are picked, then the error counts the whole list
	// (why: a rule rules on the answer, not on one pick of it)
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
			                - rule: "{{ le (len .TAGS) 2 }}"
			                  error: 'pick at most 2 tags, not {{ join " " .TAGS }}'
			      - run: echo tags={{ join "," .TAGS }}
		`,
		Args:    []string{"t"},
		Answers: map[string][]string{"TAGS": {"a,b,c", "b,c"}},
		TTY:     true,
	}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Lines(t, "tags=b,c")
	want := []string{"pick at most 2 tags, not a b c"}
	if got := res.Prompts[0].Refusals; !reflect.DeepEqual(got, want) {
		t.Errorf("refusals = %q, want %q", got, want)
	}
}

// Mutation: drop the noInput marker from a defaulted refusal in getentry.Judge.Default
// Mutation: drop the setChecks call in getentry.Judge.rule
func TestE2E_Check_SetOrDefaultedValueFailsWithTheError(t *testing.T) {
	// given a rule with an error, when a command-line value or a --no-input default breaks it, then the step fails with the error and the variable named
	// (why: a value nobody typed is explained the same way)
	for name, c := range map[string]struct{ modifiers, arg, want string }{
		"preset":  {``, "TAG=bad", `get TAG: bad is not a tag`},
		"default": {`default: bad,`, "", `get TAG: --no-input: bad is not a tag`},
	} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			yml := `
				tasks:
				  t:
				    steps:
				      - get:
				          - TAG: { ` + c.modifiers + ` check: [{ rule: "[ {{.TAG}} = good ]", error: "{{.TAG}} is not a tag" }] }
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

// Mutation: show the error: of a rule that couldn't run in getentry.Judge.check
// Mutation: swallow an error: template's failure in getentry.Judge.renderError
// Mutation: accept an answer whose error: renders empty in getentry.Judge.renderError
// Mutation: trim nothing before testing an error: for empty in getentry.Judge.renderError
// Mutation: mask nothing in an error: template's failure in getentry.Judge.renderError
func TestE2E_Check_ABrokenRuleOrErrorSaysCheckFailed(t *testing.T) {
	// given a rule that can't run, or an error that can't render or renders nothing but white space, when a value is judged, then the step fails with check failed: and the cause, secrets masked
	// (why: a bug in the taskfile isn't hidden behind a message about the answer)
	for name, c := range map[string]struct{ rule, error, want string }{
		"rule can't run":      {`"{{ .NOPE.a }}"`, `nope`, `get TAG: check failed: `},
		"error can't render":  {`"false"`, `"{{ .NOPE.a }}"`, `get TAG: check failed: `},
		"error renders empty": {`"false"`, `"{{ if false }}x{{ end }}"`, `get TAG: check failed: error: rendered empty`},
		"error renders blank": {`"false"`, `"  {{ if false }}x{{ end }} "`, `get TAG: check failed: error: rendered empty`},
		"cause quotes secret": {`"false"`, `"{{ .LIST[.TAG] }}"`, `"****" is not a valid array index`},
	} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			yml := `
				tasks:
				  t:
				    steps:
				      - set: [{ LIST: [a] }]
				      - get:
				          - TAG: { secret: true, check: [{ rule: ` + c.rule + `, error: ` + c.error + ` }] }
			`

			// Act
			res := Yml(t, yml, "t", "TAG=hunter2")

			// Assert
			res.Fails(t)
			res.Err(t, c.want)
		})
	}
}

// Mutation: show a rule's own words on the page in getentry.Judge.check
func TestE2E_Browser_ARefusingRuleShowsItsError(t *testing.T) {
	// given a rule with an error, when the page sends a bad answer, then it shows the error a terminal would
	// (why: both front ends say the same thing)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - TAG:
		              check: [{ rule: "[ {{.TAG}} = good ]", error: "{{.TAG}} is not a tag" }]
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
	if want := "bad is not a tag"; refusal != want {
		t.Errorf("refusal = %q, want %q", refusal, want)
	}
}
