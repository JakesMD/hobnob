package browser

import (
	"encoding/json"
	"os"
	"os/exec"
	"testing"
)

func TestPageMenu_AnswersFollowWhatThePersonDidAtTheMenu(t *testing.T) {
	// given the page's own script run under Node against a fake DOM, when each scenario types, searches, clicks and presses keys at a menu, then every scenario posts the answer it names
	// (why: a search, a starting answer, enter and a slow add must leave the answer the person expects, and the page's real code must be the one tested)
	// Arrange
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("node is required to run the page's menu: %v", err)
	}
	for _, tracked := range []string{"page.html", "testdata/menu_runner.js"} {
		if _, err := os.ReadFile(tracked); err != nil { // reading them lets Go's test cache see a change to either
			t.Fatal(err)
		}
	}

	// Act
	out, err := exec.Command(node, "testdata/menu_runner.js", "page.html").Output()
	if err != nil {
		t.Fatalf("running the page's script under node: %v\n%s", err, out)
	}
	var results []struct {
		Name     string   `json:"name"`
		Failures []string `json:"failures"`
	}
	if err := json.Unmarshal(out, &results); err != nil {
		t.Fatalf("reading node's output %q: %v", out, err)
	}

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
