package getentry

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/config"
	"github.com/jakesmd/hobnob/internal/scope"
	"github.com/jakesmd/hobnob/internal/value"
)

// pathTree is a folder holding a.txt, b.md and the folder sub.
func pathTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"a.txt", "b.md"} {
		if err := os.WriteFile(filepath.Join(root, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	return root
}

func pathJudge(entry config.GetEntry, root string, noPrompts bool) Judge {
	return New(context.Background(), entry, scope.New(), root, noPrompts)
}

// pickerVerdict rules on picks at the entry's picker, or with no picks given
// on the ones it starts with.
func pickerVerdict(t *testing.T, judge Judge, picks ...string) string {
	t.Helper()
	question, _, err := judge.Question()
	if err != nil {
		t.Fatal(err)
	}
	if picks == nil {
		_, picks = question.Path.Opening(question.Multi)
	}
	return ruled(question.Judge(ask.Answer{Picks: picks}))
}

func setVerdict(t *testing.T, judge Judge, preset value.Value) string {
	t.Helper()
	verdict, err := judge.Preset(preset)
	if err != nil {
		t.Fatal(err)
	}
	return ruled(verdict)
}

func offVerdict(t *testing.T, judge Judge) string {
	t.Helper()
	verdict, err := judge.Default()
	if err != nil {
		t.Fatal(err)
	}
	return ruled(verdict)
}

// Mutation: leave --no-input: off a path default's refusal in getentry.Judge.defaultPath
func TestJudge_APathRefusalReadsTheSameWhateverTheSource(t *testing.T) {
	// given each path entry shape and a path it refuses, when the path is
	// picked, preset or defaulted, then the refusal is the picker's and only
	// the --no-input context differs (why: one rule has one message)

	file, dir := config.GetTypeFile, config.GetTypeDir
	tests := []struct {
		name  string
		entry config.GetEntry
		path  string
		// want is the refusal; a %s in it is the path, made absolute.
		want string
	}{
		{"missing file", config.GetEntry{Type: file}, "nope", "%s doesn't exist"},
		{"missing folder", config.GetEntry{Type: dir}, "nope", "%s doesn't exist"},
		{"file for a folder", config.GetEntry{Type: dir}, "a.txt", "%s is a file, not a directory"},
		{"match:", config.GetEntry{Type: file, MatchList: []string{"*.txt"}}, "b.md", "%s doesn't match *.txt"},
		{"check:", config.GetEntry{Type: file, Checks: rules("false")}, "a.txt", "validation failed: false"},
		{"multi, missing", config.GetEntry{Type: file, Multi: true}, "nope", "%s doesn't exist"},
		{"multi, match:", config.GetEntry{Type: file, Multi: true, MatchList: []string{"*.txt"}}, "b.md", "%s doesn't match *.txt"},
		{"multi, check:", config.GetEntry{Type: dir, Multi: true, Checks: rules("false")}, "sub", "validation failed: false"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Arrange
			root := pathTree(t)
			abs := filepath.Join(root, test.path)
			want := strings.Replace(test.want, "%s", abs, 1)
			test.entry.VarName = "X"
			defaulted := test.entry
			written, preset := test.path, value.Str(test.path)
			if test.entry.Multi {
				written, preset = "["+test.path+"]", list(test.path)
			}
			defaulted.DefaultTmpl = defaultOf(t, written)

			// Act
			typed := pickerVerdict(t, pathJudge(test.entry, root, false), abs)
			on := setVerdict(t, pathJudge(test.entry, root, false), preset)
			off := setVerdict(t, pathJudge(test.entry, root, true), preset)
			byDefault := offVerdict(t, pathJudge(defaulted, root, true))

			// Assert
			for source, got := range map[string]string{"typed": typed, "preset, prompts on": on, "preset, prompts off": off} {
				if got != "refused: "+want {
					t.Errorf("%s: got %q, want %q", source, got, "refused: "+want)
				}
			}
			if byDefault != "refused: --no-input: "+want {
				t.Errorf("default: got %q, want %q", byDefault, "refused: --no-input: "+want)
			}
		})
	}
}

func TestJudge_ADefaultThatPicksNothingIsJudgedTheSameWithPromptsOnAndOff(t *testing.T) {
	// given a default: that answers nothing (a folder for a file, or blank),
	// when the picker is confirmed untouched and with prompts off, then both
	// give one result (why: a folder only says where to start browsing)

	tests := []struct {
		name            string
		multi, optional bool
		written         string
		want            string
	}{
		{"folder", false, false, `sub`, "an answer is required"},
		{"folder, optional", false, true, `sub`, ""},
		{"folder under multi:", true, false, `sub`, "an answer is required"},
		{"folder in a list", true, false, `[sub]`, "an answer is required"},
		{"folder in JSON text", true, false, `'["sub"]'`, "an answer is required"},
		{"folder under multi:, optional", true, true, `[sub]`, ""},
		{"blank", false, false, `""`, "an answer is required"},
		{"blank, optional", false, true, `""`, ""},
		{"empty list", true, false, `[]`, "an answer is required"},
		{"empty list, optional", true, true, `[]`, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Arrange
			entry := config.GetEntry{VarName: "X", Type: config.GetTypeFile, Multi: test.multi, Optional: test.optional}
			entry.DefaultTmpl = defaultOf(t, test.written)
			entry.DefaultWritten = true
			root := pathTree(t)
			on, off := "refused: "+test.want, "refused: --no-input: "+test.want
			if test.optional {
				on, off = "skipped: ", "skipped: "
				if test.multi {
					on, off = "skipped: []", "skipped: []"
				}
			}

			// Act
			gotOn := pickerVerdict(t, pathJudge(entry, root, false))
			gotOff := offVerdict(t, pathJudge(entry, root, true))

			// Assert
			if gotOn != on || gotOff != off {
				t.Errorf("prompts on %q, off %q, want %q and %q", gotOn, gotOff, on, off)
			}
		})
	}
}

func TestJudge_AnAcceptedPathIsStoredAbsolute(t *testing.T) {
	// given a path entry, when a relative path is preset or defaulted, then it
	// is stored absolute, a multi: default naming one path twice once (why:
	// later steps see one form, and a picker never gives a path twice)

	// Arrange
	root := pathTree(t)
	abs := filepath.Join(root, "a.txt")
	entry := config.GetEntry{VarName: "X", Type: config.GetTypeFile, Multi: true}
	defaulted := entry
	defaulted.DefaultTmpl = defaultOf(t, `[a.txt, ./a.txt]`)

	// Act
	preset := setVerdict(t, pathJudge(entry, root, true), list("a.txt", "./a.txt"))
	byDefault := offVerdict(t, pathJudge(defaulted, root, true))

	// Assert
	if want := "value: " + list(abs, abs).String(); preset != want {
		t.Errorf("preset: got %q, want %q", preset, want)
	}
	if want := "value: " + list(abs).String(); byDefault != want {
		t.Errorf("default: got %q, want %q", byDefault, want)
	}
}

func TestJudge_AnEmptyPathPresetIsNoAnswer(t *testing.T) {
	// given a path entry preset empty, when judged, then an optional one stays
	// empty and a required one is refused as the picker refuses nothing picked
	// (why: empty never becomes the working directory)

	tests := []struct {
		name            string
		multi, optional bool
		preset          value.Value
		want            string
	}{
		{"empty text", false, false, value.Str(""), "refused: an answer is required"},
		{"empty list", true, false, list(), "refused: an answer is required"},
		{"empty text, optional", false, true, value.Str(""), "value: "},
		{"empty list, optional", true, true, list(), "value: []"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Arrange
			entry := config.GetEntry{VarName: "X", Type: config.GetTypeDir, Multi: test.multi, Optional: test.optional, Checks: rules("false")}

			// Act
			got := setVerdict(t, pathJudge(entry, pathTree(t), false), test.preset)

			// Assert
			if got != test.want {
				t.Errorf("got %q, want %q", got, test.want)
			}
		})
	}
}

func TestJudge_ASecretPathIsMaskedInEveryRefusal(t *testing.T) {
	// given a secret path entry and a path it refuses, when the path is picked,
	// preset or defaulted, then the refusal shows **** for it (why: a secret's
	// value never reaches a log)

	file, dir := config.GetTypeFile, config.GetTypeDir
	tests := []struct {
		name  string
		entry config.GetEntry
		path  string
		want  string
	}{
		{"missing", config.GetEntry{Type: file}, "hunter2", "**** doesn't exist"},
		{"file for a folder", config.GetEntry{Type: dir}, "a.txt", "**** is a file, not a directory"},
		{"system file name", config.GetEntry{Type: file}, ".DS_Store", "**** is a system file name"},
		{"match:", config.GetEntry{Type: file, MatchList: []string{"*.txt"}}, "b.md", "**** doesn't match *.txt"},
		{"multi, missing", config.GetEntry{Type: file, Multi: true}, "hunter2", "**** doesn't exist"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Arrange
			root := pathTree(t)
			if err := os.WriteFile(filepath.Join(root, ".DS_Store"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			test.entry.VarName, test.entry.Secret = "X", true
			defaulted := test.entry
			written, preset := test.path, value.Str(test.path)
			if test.entry.Multi {
				written, preset = "["+test.path+"]", list(test.path)
			}
			defaulted.DefaultTmpl = defaultOf(t, written)

			// Act
			typed := pickerVerdict(t, pathJudge(test.entry, root, false), filepath.Join(root, test.path))
			on := setVerdict(t, pathJudge(test.entry, root, false), preset)
			off := setVerdict(t, pathJudge(test.entry, root, true), preset)
			byDefault := offVerdict(t, pathJudge(defaulted, root, true))

			// Assert
			for source, got := range map[string]string{"typed": typed, "preset, prompts on": on, "preset, prompts off": off} {
				if got != "refused: "+test.want {
					t.Errorf("%s: got %q, want %q", source, got, "refused: "+test.want)
				}
			}
			if byDefault != "refused: --no-input: "+test.want {
				t.Errorf("default: got %q, want %q", byDefault, "refused: --no-input: "+test.want)
			}
		})
	}
}
