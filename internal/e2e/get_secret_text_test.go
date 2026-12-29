package e2e

import (
	"strings"
	"testing"
)

// Mutation: quote a secret's text in a refusal in ask.Question.refusedEntry or the "is not one of the options" refusals
func TestE2E_Get_RefusalsAtThePromptNeverQuoteASecret(t *testing.T) {
	// given secret multi menus and text with match:, when typed text and a starting entry from default: are refused, then each refusal gives the patterns and none contains the text
	// (why: a refusal is shown on screen and sent to the page)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - KEYS: { multi: true, secret: true, freeform: true, options: [bb], match: "b*", default: [swordfish] }
		      - run: echo done
	`

	// Act
	typed := Run(t, Case{Yml: yml, Args: []string{"t"}, Answers: map[string][]string{"KEYS": {"hunter2", "bb"}}, TTY: true})
	started := Run(t, Case{Yml: yml, Args: []string{"t"}, Answers: map[string][]string{"KEYS": {startingAnswer, "bb"}}, TTY: true})

	// Assert
	for name, res := range map[string]*Result{"typed": typed, "starting": started} {
		res.OK(t)
		got := res.Prompts[0].Refusals
		if len(got) != 1 || got[0] != "**** must match b*" {
			t.Errorf("%s: refusals = %q", name, got)
		}
	}
}

// Mutation: quote a secret's text in getentry.Judge.menuValueMustBeAnOption or getentry.Judge.list
// Mutation: leave Secret off the rules in getentry.Judge.pathRules
func TestE2E_Get_ErrorsWithPromptsOffNeverQuoteASecret(t *testing.T) {
	// given secret get: entries whose value, from default: or from outside, fails match:, isn't an option or isn't a JSON list, when run --no-input, then each fails without the text in any output
	// (why: an error is printed to the terminal and to logs)
	for name, c := range map[string]struct {
		modifiers, arg, want string
	}{
		"default":      {`match: "b*", default: hunter2`, "", "get P: --no-input: validation failed: must match b*"},
		"outside":      {`match: "b*"`, "P=hunter2", "get P: validation failed: must match b*"},
		"not option":   {`options: [a, b]`, "P=hunter2", "get P: --no-input: **** is not one of the options"},
		"path preset":  {`type: file`, "P=hunter2", "get P: **** doesn't exist"},
		"path default": {`type: dir, default: hunter2`, "", "get P: --no-input: **** doesn't exist"},
		"not a list":   {`multi: true`, "P=hunter2", "got ****"},
		"list entry":   {`multi: true, match: "b*"`, `P=["hunter2"]`, "get P: **** must match b*"},
		"list option":  {`multi: true, options: [a]`, `P=["hunter2"]`, "get P: --no-input: **** is not one of the options"},
	} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			yml := `
				tasks:
				  t:
				    steps:
				      - get:
				          - P: { secret: true, ` + c.modifiers + ` }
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
			if strings.Contains(res.Combined, "hunter2") {
				t.Errorf("output leaks the secret:\n%s", res.Combined)
			}
		})
	}
}

// Mutation: compare a freeform default with the options before trimming it in getentry.Judge.Question
func TestE2E_Get_MultiFreeformDefaultEqualToAnOptionAfterTrimmingStartsTicked(t *testing.T) {
	// given a multi freeform menu whose default: is an option with spaces around it, written out and from a variable, when the prompt opens and when run --no-input, then the option starts ticked with no typed entry and both store the same list
	// (why: the prompt and --no-input give the same list)
	for name, def := range map[string]string{"text": `" x "`, "list": `[" x "]`, "variable": `.PRESET`} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			yml := `
				vars:
				  - PRESET: [" x ", b]
				tasks:
				  t:
				    steps:
				      - get:
				          - L: { options: [a, b, x], multi: true, freeform: true, default: ` + def + ` }
				      - run: echo "l={{.L | join "|"}}"
			`
			want := "x"
			opened := []string{"  ○ a", "  ○ b", "▶ ◉ x", "  other › type your own"}
			if name == "variable" {
				want = "b|x"
				opened = []string{"  ○ a", "▶ ◉ b", "  ◉ x", "  other › type your own"}
			}
			c := Case{Yml: yml, Args: []string{"t"}, Answers: map[string][]string{"L": {startingAnswer}}, TTY: true}

			// Act
			res := Run(t, c)
			off := Yml(t, yml, "t", "--no-input")

			// Assert
			res.OK(t)
			off.OK(t)
			res.Lines(t, "l="+want)
			off.Lines(t, "l="+want)
			res.Opened(t, 0, opened...)
		})
	}
}

// Mutation: trim a secret freeform menu's default in getentry.Judge.Question
func TestE2E_Get_SecretFreeformDefaultKeepsItsSpacesAtThePromptAndWithPromptsOff(t *testing.T) {
	// given secret freeform menus, single and multi, whose default: has spaces around it and isn't an option, when the prompt opens and when run --no-input, then the exact text starts on the row and is stored
	// (why: a secret's exact text is the answer)
	// Arrange
	single := `
		tasks:
		  t:
		    steps:
		      - get:
		          - K: { options: [a], freeform: true, secret: true, default: " x " }
		      - run: '[ "{{.K}}" = " x " ] && echo exact'
	`
	multi := `
		tasks:
		  t:
		    steps:
		      - get:
		          - K: { options: [a], multi: true, freeform: true, secret: true, default: [" x "] }
		      - run: '[ "{{.K | join "|"}}" = " x " ] && echo exact'
	`

	// Act
	on := Run(t, Case{Yml: single, Args: []string{"t"}, Answers: map[string][]string{"K": {startingAnswer}}, TTY: true})
	offSingle := Yml(t, single, "t", "--no-input")
	offMulti := Yml(t, multi, "t", "--no-input")

	// Assert
	for _, res := range []*Result{on, offSingle, offMulti} {
		res.OK(t)
		res.Out(t, "t │ exact")
	}
	on.Opened(t, 0, "  a", "▶ other › ••••")
}

// Mutation: drop the nested-info check in config.parseOption
func TestE2E_Get_OptionInfoThatIsAMapOrAListFailsAtLoadNamingTheVariable(t *testing.T) {
	// given an options: item whose info is a map or a list, when the file loads, then it fails naming the variable before anything runs
	// (why: the info is text, and a nested value is a mistake that would otherwise pass unnoticed)
	for _, item := range []string{"{a: {b: c}}", "{a: [1, 2]}"} {
		t.Run(item, func(t *testing.T) {
			// Arrange
			yml := `
				tasks:
				  t:
				    steps:
				      - run: echo ran
				      - get:
				          - PICK:
				              options:
				                - ` + item + `
				                - z
			`

			// Act
			res := Yml(t, yml, "t", "--no-input")

			// Assert
			res.Fails(t)
			res.Err(t, "PICK")
			res.NotOut(t, "ran")
		})
	}
}

// Mutation: drop the blank-default check in getentry.Judge.Default
// Mutation: treat a written default: "" as no default: in getentry.Judge.Default
func TestE2E_Get_BlankDefaultOnARequiredEntryIsRefusedAtThePromptAndFailsWithPromptsOff(t *testing.T) {
	// given required entries whose default: is only spaces, or with multi: a list with nothing left, when the prompt starts with it and when run --no-input, then the prompt refuses it and --no-input fails with the same refusal, naming the variable
	// (why: a blank default is no default, so both modes agree)
	for name, c := range map[string]struct{ modifiers, first, refusal string }{
		"text":       {`default: "  "`, "", "an answer is required"},
		"empty text": {`default: ""`, "", "an answer is required"},
		"multi text": {`multi: true, default: [""]`, startingAnswer, "add at least one entry"},
		"multi list": {`multi: true, default: ["  ", " "]`, startingAnswer, "add at least one entry"},
	} {
		t.Run(name, func(t *testing.T) {
			// Arrange
			yml := `
				tasks:
				  t:
				    steps:
				      - get:
				          - V: { ` + c.modifiers + ` }
				      - run: echo done
			`
			answers := map[string][]string{"V": {c.first, "ada"}}

			// Act
			on := Run(t, Case{Yml: yml, Args: []string{"t"}, Answers: answers, TTY: true})
			off := Yml(t, yml, "t", "--no-input")

			// Assert
			on.OK(t)
			if got := on.Prompts[0].Refusals; len(got) != 1 || got[0] != c.refusal {
				t.Errorf("refusals = %q, want %q", got, c.refusal)
			}
			off.Fails(t)
			off.Err(t, "get V: --no-input: "+c.refusal)
		})
	}
}

// Mutation: treat a secret's or optional entry's blank default as no default in getentry.Judge.blank
func TestE2E_Get_BlankDefaultLeavesAnOptionalEntryEmptyAndASecretKeepsItsExactText(t *testing.T) {
	// given an optional entry with a blank default: and a secret one whose default: is spaces, when run --no-input, then the optional one is empty and the secret one is stored exactly
	// (why: only a required entry has no answer to give, and a secret's spaces are its text)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - OPT: { optional: true, default: "  " }
		          - PW: { secret: true, default: "  " }
		      - run: '[ -z "{{.OPT}}" ] && [ "{{.PW}}" = "  " ] && echo ok'
	`

	// Act
	res := Yml(t, yml, "t", "--no-input")

	// Assert
	res.OK(t)
	res.Out(t, "t │ ok")
}
