package browser

import (
	"encoding/json"
	"os"
	"os/exec"
	"testing"
)

// runPage runs the page's own script under Node through runner, which gets
// page.html and then args, and decodes the JSON it prints into result.
func runPage(t *testing.T, runner string, result any, args ...string) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("node is required to run the page's script: %v", err)
	}
	for _, tracked := range []string{"page.html", runner} {
		if _, err := os.ReadFile(tracked); err != nil { // reading them lets Go's test cache see a change to either
			t.Fatal(err)
		}
	}
	out, err := exec.Command(node, append([]string{runner, "page.html"}, args...)...).Output()
	if err != nil {
		t.Fatalf("running the page's script under node: %v\n%s", err, out)
	}
	if err := json.Unmarshal(out, result); err != nil {
		t.Fatalf("reading node's output %q: %v", out, err)
	}
}

func TestPageMenu_AnswersFollowWhatThePersonDidAtTheMenu(t *testing.T) {
	// given the page's own script run under Node against a fake DOM, when each scenario types, searches, clicks and presses keys at a menu, then every scenario posts the answer it names
	// (why: a search, a starting answer, enter and a slow add must leave the answer the person expects, and the page's real code must be the one tested)
	// Arrange
	var results []struct {
		Name     string   `json:"name"`
		Failures []string `json:"failures"`
	}

	// Act
	runPage(t, "testdata/menu_runner.js", &results)

	// Assert
	if len(results) == 0 {
		t.Fatal("no scenarios ran")
	}
	for _, r := range results {
		for _, failure := range r.Failures {
			t.Errorf("%s: %s", r.Name, failure)
		}
	}
}
