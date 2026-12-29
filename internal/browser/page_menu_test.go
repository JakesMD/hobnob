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

// Mutation: make the search text a single choice's answer while options still match, in page.html menu() nothingMatches
// Mutation: let enter in a single choice's search box take the top match, not the choice, in page.html menu() keys
// Mutation: clear the field after an add whatever it holds by then, in page.html menu() add
// Mutation: lose a secret default once an option was picked and Other is clicked again, in page.html menu() answer
// Mutation: leave a single choice where it was while a search matches, in page.html menu() searched
// Mutation: keep the search's choice when the search is cleared, in page.html menu() searched
// Mutation: start the typed entries unticked in page.html menu() menuDraft
// Mutation: show multi text as a text box in page.html ask
// Mutation: give multi text no typing row in page.html menu() adding
// Mutation: answer with the input's own value in page.html typedText, losing a default's newlines
// Mutation: leave Continue enabled whatever the ruling says, in page.html rule
// Mutation: apply a ruling on an answer since changed, in page.html rule
// Mutation: leave Continue enabled before the first ruling, in page.html rule
// Mutation: ignore a failed ruling, leaving Continue off, in page.html rule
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
