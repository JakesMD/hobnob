package getentry

import (
	"reflect"
	"testing"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/config"
)

func TestJudge_Question_NamesTheLayoutAndStartState(t *testing.T) {
	// given a get: entry of each shape, when asked, then the question names
	// its layout and where it starts (why: front ends switch on these and
	// never work them out from the flags)

	// Arrange
	branches := []string{"main", "dev"}
	tests := []struct {
		name       string
		entry      config.GetEntry
		wantLayout ask.Layout
		wantStart  ask.Start
	}{
		{
			name:       "given type: file, when asked, then it is a picker (why: paths are browsed)",
			entry:      config.GetEntry{VarName: "X", Type: config.GetTypeFile},
			wantLayout: ask.LayoutPicker,
		},
		{
			name:       "given no options:, when asked with a default, then it is a text box starting on the text",
			entry:      config.GetEntry{VarName: "X", DefaultTmpl: defaultOf(t, "  ada  ")},
			wantLayout: ask.LayoutTextBox,
			wantStart:  ask.Start{Text: "ada"},
		},
		{
			name:       "given options:, when the default names one, then it is a closed menu with it picked",
			entry:      config.GetEntry{VarName: "X", FromList: branches, DefaultTmpl: defaultOf(t, "dev")},
			wantLayout: ask.LayoutClosedMenu,
			wantStart:  ask.Start{Picks: []string{"dev"}},
		},
		{
			name:       "given a multi: menu, when asked, then it is a closed menu with the default ticked",
			entry:      config.GetEntry{VarName: "X", Multi: true, FromList: branches, DefaultTmpl: defaultOf(t, "[dev, main]")},
			wantLayout: ask.LayoutClosedMenu,
			wantStart:  ask.Start{Picks: []string{"main", "dev"}},
		},
		{
			name:       "given freeform:, when the default names an option, then it starts on that option",
			entry:      config.GetEntry{VarName: "X", Freeform: true, FromList: branches, DefaultTmpl: defaultOf(t, "dev")},
			wantLayout: ask.LayoutFreeformSingle,
			wantStart:  ask.Start{Picks: []string{"dev"}},
		},
		{
			name:       "given freeform:, when the default is not an option, then it starts on the typed default",
			entry:      config.GetEntry{VarName: "X", Freeform: true, FromList: branches, DefaultTmpl: defaultOf(t, "fix")},
			wantLayout: ask.LayoutFreeformSingle,
			wantStart:  ask.Start{Text: "fix", OnText: true},
		},
		{
			name:       "given freeform: with no default, when asked, then it starts on the first option",
			entry:      config.GetEntry{VarName: "X", Freeform: true, FromList: branches},
			wantLayout: ask.LayoutFreeformSingle,
			wantStart:  ask.Start{Picks: []string{"main"}},
		},
		{
			name:       "given a single closed menu with no default, when asked, then it starts on the first option match: leaves",
			entry:      config.GetEntry{VarName: "X", FromList: branches, MatchList: []string{"d*"}},
			wantLayout: ask.LayoutClosedMenu,
			wantStart:  ask.Start{Picks: []string{"dev"}},
		},
		{
			name:       "given a multi: menu with no default, when asked, then nothing starts ticked",
			entry:      config.GetEntry{VarName: "X", Multi: true, FromList: branches},
			wantLayout: ask.LayoutClosedMenu,
		},
		{
			name:       "given multi: freeform:, when asked, then options are ticked and other defaults are typed entries",
			entry:      config.GetEntry{VarName: "X", Freeform: true, Multi: true, FromList: branches, DefaultTmpl: defaultOf(t, "[fix, dev]")},
			wantLayout: ask.LayoutFreeformMulti,
			wantStart:  ask.Start{Picks: []string{"dev"}, Entries: []string{"fix"}},
		},
		{
			name:       "given multi: with no options:, when asked, then it is multi text holding the default",
			entry:      config.GetEntry{VarName: "X", Multi: true, DefaultTmpl: defaultOf(t, "[a, b]")},
			wantLayout: ask.LayoutMultiText,
			wantStart:  ask.Start{Entries: []string{"a", "b"}},
		},
		{
			name:       "given freeform: with every option filtered out, when asked, then it is a text box on the default (why: no options left means no menu)",
			entry:      config.GetEntry{VarName: "X", Freeform: true, FromList: branches, MatchList: []string{"fix*"}, DefaultTmpl: defaultOf(t, "fix1")},
			wantLayout: ask.LayoutTextBox,
			wantStart:  ask.Start{Text: "fix1"},
		},
		{
			name:       "given multi: freeform: with every option filtered out, when asked, then it is multi text",
			entry:      config.GetEntry{VarName: "X", Freeform: true, Multi: true, FromList: branches, MatchList: []string{"fix*"}, DefaultTmpl: defaultOf(t, "fix1")},
			wantLayout: ask.LayoutMultiText,
			wantStart:  ask.Start{Entries: []string{"fix1"}},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Arrange (test fields are the arrangement)

			// Act
			q := questionOf(t, test.entry)

			// Assert
			if q.Layout != test.wantLayout || !reflect.DeepEqual(q.Start, test.wantStart) {
				t.Errorf("got layout %q start %+v, want %q %+v", q.Layout, q.Start, test.wantLayout, test.wantStart)
			}
		})
	}
}
