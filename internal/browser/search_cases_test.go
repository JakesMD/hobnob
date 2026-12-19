package browser

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestPageSearch_SharedSearchCases(t *testing.T) {
	// given the search cases the terminal's search also runs, when the page's own script searches each one under Node, then it returns the expected options in the expected order
	// (why: the terminal and the browser must find and rank the same options, and the page's real code must be the one tested)
	// Arrange
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("node is required to run the page's search: %v", err)
	}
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

	for _, tracked := range []string{"page.html", "testdata/search_runner.js"} {
		if _, err := os.ReadFile(tracked); err != nil { // reading them lets Go's test cache see a change to either
			t.Fatal(err)
		}
	}

	// Act
	out, err := exec.Command(node, "testdata/search_runner.js", "page.html", casesPath).Output()
	if err != nil {
		t.Fatalf("running the page's script under node: %v\n%s", err, out)
	}
	var got [][]string
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("reading node's output %q: %v", out, err)
	}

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
