package tui

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

type searchCase struct {
	Name    string `json:"name"`
	Query   string `json:"query"`
	Options []struct {
		Name string `json:"name"`
		Hint string `json:"hint"`
	} `json:"options"`
	Want []string `json:"want"`
}

// Mutation: drop the trimming of the search text in tui.matchRows or the page's matchAll
// Mutation: lowercase a whole word in the page's search, or count bytes or UTF-16 units in either search
// Mutation: leave the hint out of the joined text in tui.promptModel.rows or the page's optionText
func TestMatchRows_SharedSearchCases(t *testing.T) {
	// given the search cases the page's search also runs, when the terminal searches each one, then it returns the expected options in the expected order
	// (why: the terminal and the browser must find and rank the same options)
	// Arrange
	raw, err := os.ReadFile("../testdata/search_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []searchCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}

	for _, c := range cases {
		// Act
		texts := make([]string, len(c.Options))
		for i, o := range c.Options {
			texts[i] = o.Name
			if o.Hint != "" {
				texts[i] += " " + o.Hint
			}
		}
		got := []string{}
		for _, row := range matchRows(texts, c.Query) {
			got = append(got, c.Options[row.index].Name)
		}

		// Assert
		if !reflect.DeepEqual(got, c.Want) {
			t.Errorf("%s: searching %q: got %v, want %v", c.Name, c.Query, got, c.Want)
		}
	}
}
