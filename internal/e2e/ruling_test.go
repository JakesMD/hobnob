package e2e

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jakesmd/hobnob/internal/browser"
)

const unusablePicks = `
	tasks:
	  t:
	    steps:
	      - get:
	          - CONF:
	              type: file
	              match: "*.txt"
	          - OUT:
	              type: dir
	              multi: true
	              match: build
	      - run: echo done
`

func unusableFiles() Files {
	return Files{"hobnob.yml": unusablePicks, "sub/f.txt": "x", "sub/g.md": "x", "build/a": "x", "other/b": "x"}
}

// Mutation: let enter open a directory in a file picker (tui.pathModel.Update)
// Mutation: tick a row the judge refuses in a multi picker (tui.pathModel.Update tab)
func TestE2E_GetPath_TerminalPickerRefusesAnUnusableChoiceInTheJudgesWords(t *testing.T) {
	// given a file and a folder picker, when a folder, a missing name, a
	// filtered file and a folder match: rules out are chosen, then each is
	// refused in the words the page shows (why: both pickers are one tool's)

	// Arrange
	c := Case{Files: unusableFiles(), Args: []string{"t"}, TTY: true, Answers: map[string][]string{
		"CONF": {"sub", "zzz", "sub/g.md", "sub/f.txt"},
		"OUT":  {"other,build"},
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	at := func(path string) string { return filepath.Join(res.Dir, filepath.FromSlash(path)) }
	want := []string{
		at("sub") + " is a directory, not a file",
		at("zzz") + " doesn't exist",
		at("sub/g.md") + " doesn't match *.txt",
	}
	for i, w := range want {
		if got := res.Prompts[0].Refusals; i >= len(got) || unwrapped(got[i]) != unwrapped(w) {
			t.Errorf("CONF refusals = %q, want %q", got, want)
			break
		}
	}
	if got := res.Prompts[1].Refusals; len(got) != 1 || unwrapped(got[0]) != unwrapped(at("other")+" doesn't match build") {
		t.Errorf("OUT refusals = %q", got)
	}
}

// unwrapped drops the spaces a card adds where it wraps a long line.
func unwrapped(text string) string { return strings.ReplaceAll(text, " ", "") }

func TestE2E_Browser_PickerRefusesAnUnusableChoiceInTheJudgesWords(t *testing.T) {
	// given the same pickers, when the page posts the same choices, then each
	// is refused in the same words (why: both pickers are one tool's)

	// Arrange
	var refusals []string
	c := Case{Files: unusableFiles(), Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		id := tab.Screen(browser.ScreenPrompt).Prompt.ID
		for _, path := range []string{"sub", "zzz", "sub/g.md"} {
			previous := ""
			if len(refusals) > 0 {
				previous = refusals[len(refusals)-1]
			}
			b.Post("answer", map[string]any{"id": id, "value": filepath.Join(b.dir, path)})
			refusals = append(refusals, tab.Until(func(s browser.Snapshot) bool {
				return s.Prompt != nil && s.Prompt.Refusal != previous
			}).Prompt.Refusal)
		}
		b.Post("answer", map[string]any{"id": id, "value": filepath.Join(b.dir, "sub", "f.txt")})
		id = tab.Until(func(s browser.Snapshot) bool { return s.Prompt != nil && s.Prompt.ID != id }).Prompt.ID
		b.Post("answer", map[string]any{"id": id, "value": []string{filepath.Join(b.dir, "other")}})
		refusals = append(refusals, tab.Until(func(s browser.Snapshot) bool {
			return s.Prompt != nil && s.Prompt.Refusal != ""
		}).Prompt.Refusal)
		b.Post("answer", map[string]any{"id": id, "value": []string{filepath.Join(b.dir, "build")}})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	want := []string{
		filepath.Join(res.Dir, "sub") + " is a directory, not a file",
		filepath.Join(res.Dir, "zzz") + " doesn't exist",
		filepath.Join(res.Dir, "sub", "g.md") + " doesn't match *.txt",
		filepath.Join(res.Dir, "other") + " doesn't match build",
	}
	if !slices.Equal(refusals, want) {
		t.Errorf("refusals = %q, want %q", refusals, want)
	}
}

const folderDefault = `
	tasks:
	  t:
	    steps:
	      - get:
	          - OUT:
	              type: dir
	              default: build
	      - run: echo out={{.OUT}}
`

// Mutation: open a folder default's parent in a folder picker in ask.PathRules.Opening
func TestE2E_GetPath_TerminalDirPickerOpensInItsFolderDefault(t *testing.T) {
	// given a dir get: with a folder default:, when the terminal picker opens
	// and enter is pressed, then it lists that folder, as the page does, and
	// takes it (why: a person starts where the task expects)

	// Arrange
	files := Files{"hobnob.yml": folderDefault, "build/inner/a": "x"}

	// Act
	res := Run(t, Case{Files: files, Args: []string{"t"}, TTY: true, Answers: map[string][]string{"OUT": {startingAnswer}}})

	// Assert
	res.OK(t)
	res.Out(t, "out="+filepath.Join(res.Dir, "build"))
	screen := strings.Join(res.Prompts[0].Opened, "\n")
	for _, want := range []string{"build/", "▶ ./ (this directory)", "inner/"} {
		if !strings.Contains(screen, want) {
			t.Errorf("opened without %q:\n%s", want, screen)
		}
	}
}

// Mutation: open a folder default's parent in a folder picker in ask.PathRules.Opening
func TestE2E_Browser_DirPickerOpensAFolderDefaultThatMatchRulesOut(t *testing.T) {
	// given a folder default: that fails match:, when the page opens the
	// picker, then it lists that folder with nothing picked (why: a person
	// still starts where the task expects)

	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - OUT:
		              type: dir
		              default: build
		              match: inner
		      - run: echo out={{.OUT}}
	`
	var asked browser.Snapshot
	c := Case{Files: Files{"hobnob.yml": yml, "build/inner/a": "x"}, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		asked = tab.Screen(browser.ScreenPrompt)
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": filepath.Join(b.dir, "build", "inner")})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	if p := asked.Prompt.Picker; p.Open != filepath.Join(res.Dir, "build") || len(p.Selected) != 0 {
		t.Errorf("open = %s, selected = %v", p.Open, p.Selected)
	}
}

const sendable = `
	tasks:
	  t:
	    steps:
	      - get:
	          - TAG:
	              match: "v*"
	          - KIND:
	              options: [a, b]
	              multi: true
	          - NAMES:
	              multi: true
	              match: "v*"
	          - FILE:
	              type: file
	      - run: echo done
`

// Mutation: ignore enter on a picker with no row listed in tui.pathModel.Update
func TestE2E_Get_TerminalRefusesWhatCannotBeSent(t *testing.T) {
	// given a text, menu, multi text and picker prompt, when an answer that
	// can't be sent is entered, then the judge's refusal shows (why: the same
	// ruling keeps the page's Continue off)

	// Arrange
	c := Case{Files: Files{"hobnob.yml": sendable, "f": "x"}, Args: []string{"t"}, TTY: true, Answers: map[string][]string{
		"TAG":   {"  ", "x", "v1"},
		"KIND":  {"", "a"},
		"NAMES": {"x", "v2"},
		"FILE":  {"zzz", "f"},
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	want := [][]string{
		{"an answer is required", "validation failed: must match v*"},
		{"pick at least one option"},
		{`"x" must match v*`},
		{filepath.Join(res.Dir, "zzz") + " doesn't exist"},
	}
	for i, prompt := range res.Prompts {
		got := prompt.Refusals
		if len(got) != len(want[i]) || unwrapped(strings.Join(got, "|")) != unwrapped(strings.Join(want[i], "|")) {
			t.Errorf("%s refusals = %q, want %q", prompt.VarName, got, want[i])
		}
	}
}

// Mutation: leave match: out of the ruling on a typed answer in getentry's setRules (no MatchCheck)
// Mutation: give the page's prompts no ruling in browser.state.PromptAsk
func TestE2E_Browser_ContinueRulingIsTheRefusalSendingWouldGive(t *testing.T) {
	// given the same prompts, when the page asks whether an answer can be
	// sent, then it gets the refusal sending it would, or none, and the
	// prompt is left as it was (why: the ruling enables Continue)

	// Arrange
	var rulings, want []string
	var refusedByRuling string
	c := Case{Files: Files{"hobnob.yml": sendable, "f": "x"}, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		id := 0
		next := func() {
			id = tab.Until(func(s browser.Snapshot) bool { return s.Prompt != nil && s.Prompt.ID != id }).Prompt.ID
		}
		rule := func(value any, refusal string) {
			rulings, want = append(rulings, b.Rule(id, value)), append(want, refusal)
		}
		send := func(value any) { b.Post("answer", map[string]any{"id": id, "value": value}) }

		next()
		rule("  ", "an answer is required")
		rule("x", "validation failed: must match v*")
		rule("v1", "")
		tab = b.Open()
		refusedByRuling = tab.Screen(browser.ScreenPrompt).Prompt.Refusal
		send("v1")
		next()
		rule([]string{}, "pick at least one option")
		rule([]string{"a"}, "")
		send([]string{"a"})
		next()
		rule(map[string]any{"text": "x"}, `"x" must match v*`)
		rule(map[string]any{"text": "v2"}, "")
		send(map[string]any{"text": "v2"})
		next()
		rule("", "an answer is required")
		rule(filepath.Join(b.dir, "zzz"), filepath.Join(b.dir, "zzz")+" doesn't exist")
		rule(filepath.Join(b.dir, "f"), "")
		send(filepath.Join(b.dir, "f"))
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	if !slices.Equal(rulings, want) {
		t.Errorf("rulings = %s", mustJSON(rulings))
		t.Errorf("want      %s", mustJSON(want))
	}
	if refusedByRuling != "" {
		t.Errorf("a ruling left the prompt refused: %q", refusedByRuling)
	}
}

func mustJSON(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

// Mutation: run check: while ruling on whether an answer can be sent in ask.Question.Unsendable
func TestE2E_Browser_ARulingRunsNoCheck(t *testing.T) {
	// given a check: that records each run, when the page asks whether
	// answers can be sent and then sends one, then check: runs once (why: it
	// is a shell command, not to be run on what is half typed)

	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - TAG:
		              check: "echo ran >> checks"
		      - run: cat checks
	`
	c := Case{Files: Files{"hobnob.yml": yml}, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		id := tab.Screen(browser.ScreenPrompt).Prompt.ID
		b.Rule(id, "v")
		b.Rule(id, "v1")
		b.Post("answer", map[string]any{"id": id, "value": "v1"})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	if got := strings.Count(res.Stdout, "ran"); got != 1 {
		t.Errorf("check: ran %d times:\n%s", got, res.Stdout)
	}
}
