package getentry

import (
	"context"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/config"
	"github.com/jakesmd/hobnob/internal/literal"
	"github.com/jakesmd/hobnob/internal/scope"
	"github.com/jakesmd/hobnob/internal/value"
)

func defaultOf(t *testing.T, raw string) literal.Expr {
	t.Helper()
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatal(err)
	}
	expr, err := literal.Parse("X default", doc.Content[0])
	if err != nil {
		t.Fatal(err)
	}
	return expr
}

// ruled is a verdict as one line, so a table can state it.
func ruled(verdict ask.Verdict) string {
	switch {
	case verdict.Refusal != "":
		return "refused: " + verdict.Refusal
	case verdict.Skipped:
		return "skipped: " + verdict.Value.String()
	}
	return "value: " + verdict.Value.String()
}

func typedVerdict(t *testing.T, entry config.GetEntry, answer ask.Answer) string {
	t.Helper()
	return ruled(questionOf(t, entry).Judge(answer))
}

func presetVerdict(t *testing.T, entry config.GetEntry, noPrompts bool, preset value.Value) string {
	t.Helper()
	verdict, err := New(context.Background(), entry, scope.New(), "", noPrompts).Preset(preset)
	if err != nil {
		t.Fatal(err)
	}
	return ruled(verdict)
}

func defaultVerdict(t *testing.T, entry config.GetEntry) string {
	t.Helper()
	verdict, err := New(context.Background(), entry, scope.New(), "", true).Default()
	if err != nil {
		t.Fatal(err)
	}
	return ruled(verdict)
}

func list(items ...string) value.Value {
	out := make([]any, len(items))
	for i, item := range items {
		out[i] = item
	}
	return value.Of(out)
}

// Mutation: skip match: on a text answer in ask.Question.judgeText
func TestJudge_ARefusalReadsTheSameWhateverTheSource(t *testing.T) {
	// given each entry shape and a value it refuses, when the value is typed,
	// preset or defaulted, then the refusal is one text and only the
	// --no-input context differs (why: an author recognises the rule written)

	match := []string{"v*"}
	check := `[ "{{.X}}" != v0 ]`
	options := []string{"v0", "v1", "main"}
	tests := []struct {
		name  string
		entry config.GetEntry
		// typed is nil where the prompt can't offer the value at all.
		typed   *ask.Answer
		preset  value.Value
		written string
		// secretly is the refusal itself, without context.
		want string
		// onlyOff marks the rule that applies only with prompts off.
		onlyOff bool
	}{
		{
			name:  "text, match:",
			entry: config.GetEntry{MatchList: match},
			typed: &ask.Answer{Text: "main"}, preset: value.Str("main"), written: "main",
			want: `"main" must match v*`,
		},
		{
			name:  "text, check:",
			entry: config.GetEntry{Checks: rules(check)},
			typed: &ask.Answer{Text: "v0"}, preset: value.Str("v0"), written: "v0",
			want: "validation failed: " + check,
		},
		{
			name:  "text, match: and check:",
			entry: config.GetEntry{MatchList: match, Checks: rules(check)},
			typed: &ask.Answer{Text: "main"}, preset: value.Str("main"), written: "main",
			want: `"main" must match v*`,
		},
		{
			name:   "closed menu, match:",
			entry:  config.GetEntry{FromList: options, MatchList: match},
			preset: value.Str("main"), written: "main",
			want: `"main" must match v*`,
		},
		{
			name:  "closed menu, check:",
			entry: config.GetEntry{FromList: options, MatchList: match, Checks: rules(check)},
			typed: &ask.Answer{Picks: []string{"v0"}}, preset: value.Str("v0"), written: "v0",
			want: "validation failed: " + check,
		},
		{
			name:  "closed menu, not an option",
			entry: config.GetEntry{FromList: options},
			typed: &ask.Answer{Picks: []string{"v9"}}, preset: value.Str("v9"), written: "v9",
			want: `"v9" is not one of the options`, onlyOff: true,
		},
		{
			name:  "freeform, match:",
			entry: config.GetEntry{FromList: options, Freeform: true, MatchList: match},
			typed: &ask.Answer{Text: "dev"}, preset: value.Str("dev"), written: "dev",
			want: `"dev" must match v*`,
		},
		{
			name:   "closed multi menu, match:",
			entry:  config.GetEntry{Multi: true, FromList: options, MatchList: match},
			preset: list("main"), written: "[main]",
			want: `"main" must match v*`,
		},
		{
			name:  "closed multi menu, not an option",
			entry: config.GetEntry{Multi: true, FromList: options},
			typed: &ask.Answer{Picks: []string{"v9"}}, preset: list("v9"), written: "[v9]",
			want: `"v9" is not one of the options`, onlyOff: true,
		},
		{
			name:  "freeform multi, match:",
			entry: config.GetEntry{Multi: true, Freeform: true, FromList: options, MatchList: match},
			typed: &ask.Answer{Entries: []string{"dev"}}, preset: list("dev"), written: "[dev]",
			want: `"dev" must match v*`,
		},
		{
			name:  "multi text, match:",
			entry: config.GetEntry{Multi: true, MatchList: match},
			typed: &ask.Answer{Entries: []string{"dev"}}, preset: list("dev"), written: "[dev]",
			want: `"dev" must match v*`,
		},
		{
			name:  "multi text, check:",
			entry: config.GetEntry{Multi: true, Checks: rules("false")},
			typed: &ask.Answer{Entries: []string{"v1"}}, preset: list("v1"), written: "[v1]",
			want: "validation failed: false",
		},
		{
			name:  "text, erroring check:",
			entry: config.GetEntry{Checks: rules("{{ .NOPE.a }}")},
			typed: &ask.Answer{Text: "v1"}, preset: value.Str("v1"), written: "v1",
			want: "check failed: ",
		},
		{
			name:  "secret, not an option",
			entry: config.GetEntry{Secret: true, FromList: options},
			typed: &ask.Answer{Picks: []string{"hunter2"}}, preset: value.Str("hunter2"), written: "hunter2",
			want: `**** is not one of the options`, onlyOff: true,
		},
		{
			name:  "secret multi text, match:",
			entry: config.GetEntry{Secret: true, Multi: true, MatchList: match},
			typed: &ask.Answer{Entries: []string{"hunter2"}}, preset: list("hunter2"), written: "[hunter2]",
			want: `**** must match v*`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Arrange
			test.entry.VarName = "X"
			defaulted := test.entry
			defaulted.DefaultTmpl = defaultOf(t, test.written)
			refused := "refused: " + test.want
			off, on := refused, refused
			if test.onlyOff {
				off = "refused: --no-input: " + test.want
				on = ruled(ask.Verdict{Value: test.preset})
			}

			// Act
			got := map[string]string{
				"preset, prompts on":  presetVerdict(t, test.entry, false, test.preset),
				"preset, prompts off": presetVerdict(t, test.entry, true, test.preset),
				"default":             defaultVerdict(t, defaulted),
			}
			want := map[string]string{
				"preset, prompts on":  on,
				"preset, prompts off": off,
				"default":             "refused: --no-input: " + test.want,
			}
			if test.typed != nil {
				got["typed"], want["typed"] = typedVerdict(t, test.entry, *test.typed), refused
			}

			// Assert
			for source, verdict := range got {
				// An erroring check: ends in the shell's own words.
				erred := strings.HasSuffix(want[source], "check failed: ") && strings.HasPrefix(verdict, want[source])
				if verdict != want[source] && !erred {
					t.Errorf("%s: got %q, want %q", source, verdict, want[source])
				}
			}
		})
	}
}

func TestJudge_ADefaultGivesTheSameAnswerWithPromptsOnAndOff(t *testing.T) {
	// given a default:, when it is taken untouched at the prompt and with
	// prompts off, then both give one result (why: --no-input runs what was
	// tested by hand)

	tests := []struct {
		name    string
		entry   config.GetEntry
		written string
		want    string
	}{
		{"text is trimmed", config.GetEntry{}, `" a "`, "value: a"},
		{"a secret keeps its exact text", config.GetEntry{Secret: true}, `" a "`, "value:  a "},
		{"freeform is trimmed", config.GetEntry{FromList: []string{"a"}, Freeform: true}, `" b "`, "value: b"},
		{"multi menu takes options order and drops repeats", config.GetEntry{Multi: true, FromList: []string{"a", "b"}}, `[b, a, b]`, `value: ["a","b"]`},
		{"freeform multi trims and drops repeats", config.GetEntry{Multi: true, Freeform: true, FromList: []string{"a"}}, `[" z ", a, z]`, `value: ["a","z"]`},
		{"multi text takes a plain value as one entry", config.GetEntry{Multi: true}, `z`, `value: ["z"]`},
		{"multi text takes JSON text as a list", config.GetEntry{Multi: true}, `'["z","y"]'`, `value: ["z","y"]`},
		{"blank required text", config.GetEntry{}, `"  "`, "refused: an answer is required"},
		{"empty required multi menu", config.GetEntry{Multi: true, FromList: []string{"a"}}, `[]`, "refused: pick at least one option"},
		{"empty required multi text", config.GetEntry{Multi: true}, `[]`, "refused: add at least one entry"},
		{"blank optional text", config.GetEntry{Optional: true}, `""`, "skipped: "},
		{"empty optional multi skips check:", config.GetEntry{Optional: true, Multi: true, Checks: rules("false")}, `[]`, "skipped: []"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Arrange
			test.entry.VarName = "X"
			test.entry.DefaultTmpl = defaultOf(t, test.written)
			test.entry.DefaultWritten = true

			// Act
			on := typedVerdict(t, test.entry, ask.Answer{Untouched: true})
			off := defaultVerdict(t, test.entry)

			// Assert
			wantOff := test.want
			if refusal, ok := strings.CutPrefix(test.want, "refused: "); ok {
				wantOff = "refused: --no-input: " + refusal
			}
			if on != test.want || off != wantOff {
				t.Errorf("prompts on %q, off %q, want %q", on, off, test.want)
			}
		})
	}
}

func TestJudge_ABlankDefaultOnASingleMenuIsRefusedOnlyWithPromptsOff(t *testing.T) {
	// given a required single menu with a blank default:, when it is taken
	// untouched at the prompt and with prompts off, then the prompt takes the
	// option it starts on and prompts off refuses (why: only a person can
	// accept a pick the taskfile didn't name)

	// Arrange
	entry := config.GetEntry{VarName: "X", FromList: []string{"a"}, DefaultTmpl: defaultOf(t, `""`), DefaultWritten: true}

	// Act
	on := typedVerdict(t, entry, ask.Answer{Untouched: true})
	off := defaultVerdict(t, entry)

	// Assert
	if on != "value: a" || off != "refused: --no-input: an answer is required" {
		t.Errorf("prompts on %q, off %q", on, off)
	}
}

func TestJudge_APromptTakesAFreeformAnswerThatIsNoOption(t *testing.T) {
	// given a freeform menu, when text that isn't an option is typed or preset
	// with prompts off, then it is accepted (why: only a closed menu's value
	// must be one of its options)

	// Arrange
	entry := config.GetEntry{VarName: "X", FromList: []string{"a"}, Freeform: true}

	// Act
	typed := typedVerdict(t, entry, ask.Answer{Text: "zzz"})
	preset := presetVerdict(t, entry, true, value.Str("zzz"))

	// Assert
	if typed != "value: zzz" || preset != "value: zzz" {
		t.Errorf("typed %q, preset %q", typed, preset)
	}
}

func TestJudge_AMultiPresetMustBeAList(t *testing.T) {
	// given a multi: entry, when it is preset, then a list, empty text and
	// JSON list text are lists and other text is refused (why: ADR-0005)

	tests := []struct {
		name   string
		secret bool
		preset value.Value
		want   string
	}{
		{"a list", false, list("a"), `value: ["a"]`},
		{"empty text", false, value.Str(""), "value: []"},
		{"JSON list text", false, value.Str(`["a"]`), `value: ["a"]`},
		{"other text", false, value.Str("a"), `refused: multi: X must be a JSON list, like X='["a","b"]', got "a"`},
		{"other secret text", true, value.Str("a"), `refused: multi: X must be a JSON list, like X='["a","b"]', got ****`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Arrange
			entry := config.GetEntry{VarName: "X", Multi: true, Secret: test.secret}

			// Act
			got := presetVerdict(t, entry, false, test.preset)

			// Assert
			if got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestJudge_WithPromptsOffAnUnansweredEntryIsSkippedOrAsksForTheArgument(t *testing.T) {
	// given no default:, when prompts are off, then an optional entry is
	// skipped and a required one says how to pass it (why: there is no value
	// to judge)

	// Arrange
	required := config.GetEntry{VarName: "X"}
	optional := config.GetEntry{VarName: "X", Optional: true}

	// Act
	refused := defaultVerdict(t, required)
	skipped := defaultVerdict(t, optional)

	// Assert
	if want := "refused: --no-input: X requires input; pass X=VALUE on the command line (run 'hobnob --help' for details)"; refused != want {
		t.Errorf("got %q, want %q", refused, want)
	}
	if skipped != "skipped: " {
		t.Errorf("got %q", skipped)
	}
}

// rules is rule as an entry's whole check:, none when empty.
func rules(rule string) []config.Check {
	if rule == "" {
		return nil
	}
	return []config.Check{{Rule: rule}}
}
