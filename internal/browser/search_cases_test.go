package browser

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Mutation: drop the trimming of the search text in tui.matchRows or the page's matchAll
// Mutation: lowercase a whole word in the page's search, or count bytes or UTF-16 units in either search
// Mutation: leave the hint out of the joined text in tui.promptModel.rows or the page's optionText
func TestPageSearch_SharedSearchCases(t *testing.T) {
	// given the search cases the terminal's search also runs, when the page's own script searches each one under Node, then it returns the expected options in the expected order
	// (why: the terminal and the browser must find and rank the same options, and the page's real code must be the one tested)
	// Arrange
	casesPath, err := filepath.Abs("../testdata/search_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(casesPath)
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name  string   `json:"name"`
		Query string   `json:"query"`
		Want  []string `json:"want"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}

	var got [][]string

	// Act
	runPage(t, "testdata/search_runner.js", &got, casesPath)

	// Assert
	if len(got) != len(cases) {
		t.Fatalf("results: got %d, want %d", len(got), len(cases))
	}
	for i, c := range cases {
		if !reflect.DeepEqual(got[i], c.Want) {
			t.Errorf("%s: searching %q: got %v, want %v", c.Name, c.Query, got[i], c.Want)
		}
	}
}
