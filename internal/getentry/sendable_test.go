package getentry

import (
	"testing"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/config"
)

func TestJudge_AnAnswerCanBeSentUnlessItWouldBeRefusedWithoutRunningCheck(t *testing.T) {
	// given an entry and an answer not yet sent, when the question rules on
	// whether it can be sent, then it gives the refusal sending it would, but
	// never for check: (why: the page enables Continue by this ruling, and
	// check: is a shell command that only a confirmed answer may run)

	match, options := []string{"v*"}, []string{"v1", "main"}
	fails := `[ 1 = 0 ]`
	tests := []struct {
		name   string
		entry  config.GetEntry
		answer ask.Answer
		want   string
	}{
		{"blank required text", config.GetEntry{}, ask.Answer{Text: "  "}, "an answer is required"},
		{"blank optional text", config.GetEntry{Optional: true}, ask.Answer{}, ""},
		{"text failing match:", config.GetEntry{MatchList: match}, ask.Answer{Text: "x"}, "validation failed: must match v*"},
		{"text failing match: under check:", config.GetEntry{MatchList: match, Check: fails}, ask.Answer{Text: "x"}, "validation failed: " + fails + "; must match v*"},
		{"text failing check: alone", config.GetEntry{Check: fails}, ask.Answer{Text: "x"}, ""},
		{"text passing match: and failing check:", config.GetEntry{MatchList: match, Check: fails}, ask.Answer{Text: "v1"}, ""},
		{"menu with nothing ticked", config.GetEntry{FromList: options, Multi: true}, ask.Answer{}, "pick at least one option"},
		{"menu pick failing check:", config.GetEntry{FromList: options, Check: fails}, ask.Answer{Picks: []string{"v1"}}, ""},
		{"typed entry failing match:", config.GetEntry{Multi: true, MatchList: match}, ask.Answer{Entries: []string{"x"}}, `"x" must match v*`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			tt.entry.VarName = "X"
			question := questionOf(t, tt.entry)

			// Act
			got := question.Unsendable(tt.answer)

			// Assert
			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}
