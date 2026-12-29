package getentry

import (
	"context"
	"strings"
	"testing"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/config"
	"github.com/jakesmd/hobnob/internal/scope"
)

func questionOf(t *testing.T, entry config.GetEntry) ask.Question {
	t.Helper()
	question, _, err := New(context.Background(), entry, scope.New(), "", false).Question()
	if err != nil {
		t.Fatal(err)
	}
	return question
}

func TestJudge_TextQuestion_CarriesWhatTheFrontEndPresents(t *testing.T) {
	// given a secret optional text entry with a default and info, when asked,
	// then the question holds the rendered info, the default and the flags
	// (why: front ends only present the question, so it must be complete)

	// Arrange
	entry := config.GetEntry{VarName: "NAME", Info: "Who?", Secret: true, Optional: true, DefaultTmpl: defaultOf(t, "ada")}

	// Act
	q := questionOf(t, entry)

	// Assert
	if q.VarName != "NAME" || q.Info != "Who?" || q.Start.Text != "ada" || !q.Secret || !q.Optional || q.IsMenu() {
		t.Errorf("unexpected question: %+v", q)
	}
}

// Mutation: drop the required-answer refusal in ask.Question.judgeText
// Mutation: skip the default fallback for an empty text answer in ask.Question.judgeText
func TestJudge_TextJudge_AppliesDefaultRequiredAndSkipRules(t *testing.T) {
	// given text entries, when the judge gets an empty answer, then a
	// required one falls back to the default or is refused and an optional
	// one is skipped (why: these rules were copied per front end and drifted)

	// Arrange
	tests := []struct {
		name        string
		entry       config.GetEntry
		answer      ask.Answer
		wantRefusal string
		wantSkipped bool
		wantValue   string
	}{
		{
			name:      "given a default, when the answer is empty, then the default is taken (why: enter keeps the starting text)",
			entry:     config.GetEntry{VarName: "X", DefaultTmpl: defaultOf(t, "d")},
			answer:    ask.Answer{},
			wantValue: "d",
		},
		{
			name:        "given no default, when the answer is empty, then it is refused (why: a required answer is needed)",
			entry:       config.GetEntry{VarName: "X"},
			answer:      ask.Answer{},
			wantRefusal: "an answer is required",
		},
		{
			name:        "given optional, when the answer is empty, then it is skipped (why: optional allows no answer)",
			entry:       config.GetEntry{VarName: "X", Optional: true},
			answer:      ask.Answer{},
			wantSkipped: true,
		},
		{
			name:      "given optional with a default, when the answer is untouched, then the default is taken (why: continue on a secret's masked default keeps it)",
			entry:     config.GetEntry{VarName: "X", Optional: true, DefaultTmpl: defaultOf(t, "d")},
			answer:    ask.Answer{Untouched: true},
			wantValue: "d",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Arrange (test fields are the arrangement)

			// Act
			verdict := questionOf(t, test.entry).Judge(test.answer)

			// Assert
			if verdict.Refusal != test.wantRefusal || verdict.Skipped != test.wantSkipped {
				t.Fatalf("got %+v", verdict)
			}
			if test.wantValue != "" && verdict.Value.String() != test.wantValue {
				t.Errorf("value %q, want %q", verdict.Value.String(), test.wantValue)
			}
		})
	}
}

// Mutation: read a multi menu's JSON-list default as one option's text in getentry.menuPicks
func TestJudge_MenuQuestion_ResolvesDefaultsIntoPicks(t *testing.T) {
	// given a multi menu whose default is a JSON list, when asked, then the
	// question's picks tick those options (why: the terminal once compared
	// each option with the whole JSON text and ticked nothing)

	// Arrange
	entry := config.GetEntry{
		VarName: "TOOLS", Multi: true, FromList: []string{"Meet", "Zoom", "Teams"},
		DefaultTmpl: defaultOf(t, `'["Zoom"]'`),
	}

	// Act
	q := questionOf(t, entry)
	verdict := q.Judge(ask.Answer{Untouched: true})

	// Assert
	if !q.IsMenu() || len(q.Start.Picks) != 1 || q.Start.Picks[0] != "Zoom" || !q.Multi {
		t.Errorf("unexpected question: %+v", q)
	}
	if got := verdict.Value.String(); got != `["Zoom"]` {
		t.Errorf("value = %s", got)
	}
}

// Mutation: take menu picks in the order given, not the options', in ask.Question.judgeMenu
func TestJudge_MenuJudge_AppliesPickRules(t *testing.T) {
	// given menus, when the judge gets picks, then it orders them like the
	// options, refuses strangers and empties, and skips an optional empty
	// (why: the page and the terminal must refuse alike)

	// Arrange
	multi := config.GetEntry{VarName: "X", Multi: true, FromList: []string{"a", "b", "c"}}
	single := config.GetEntry{VarName: "X", FromList: []string{"a", "b", "c"}}
	optional := config.GetEntry{VarName: "X", Multi: true, Optional: true, FromList: []string{"a", "b"}}
	tests := []struct {
		name        string
		entry       config.GetEntry
		answer      ask.Answer
		wantRefusal string
		wantSkipped bool
		wantPicks   string
	}{
		{"given a multi menu, when picks come unordered, then they follow the option order (why: stable lists)", multi, ask.Answer{Picks: []string{"c", "a"}}, "", false, "a,c"},
		{"given a menu, when a pick is no option, then it is refused (why: only offered options are valid)", multi, ask.Answer{Picks: []string{"z"}}, `"z" is not one of the options`, false, ""},
		{"given a required multi menu, when nothing is picked, then it is refused (why: an answer is required)", multi, ask.Answer{}, "pick at least one option", false, ""},
		{"given a required single menu, when nothing is picked, then it is refused (why: an answer is required)", single, ask.Answer{}, "an answer is required", false, ""},
		{"given an optional menu, when nothing is picked, then it is skipped with an empty list (why: optional allows no answer)", optional, ask.Answer{}, "", true, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Arrange (test fields are the arrangement)

			// Act
			verdict := questionOf(t, test.entry).Judge(test.answer)

			// Assert
			if verdict.Refusal != test.wantRefusal || verdict.Skipped != test.wantSkipped {
				t.Fatalf("got %+v", verdict)
			}
			if test.wantPicks != "" {
				var picks []string
				for _, pick := range verdict.Value.Any().([]any) {
					picks = append(picks, pick.(string))
				}
				if strings.Join(picks, ",") != test.wantPicks {
					t.Errorf("picks %v, want %s", picks, test.wantPicks)
				}
			}
		})
	}
}
