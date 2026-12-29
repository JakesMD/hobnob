package browser

import (
	"encoding/json"
	"testing"
)

// Mutation: accept a relative path the page posts in browser.readPaths
func TestReadPaths_RefusesARelativePathFromThePage(t *testing.T) {
	// given a page answer holding a relative path, when it is read, then it is refused as not absolute
	// (why: the page shows absolute paths, so a relative one is not something it picked)

	// Arrange
	for _, multi := range []bool{false, true} {
		raw := json.RawMessage(`"sub/a.txt"`)
		if multi {
			raw = json.RawMessage(`["/abs/ok.txt","sub/a.txt"]`)
		}

		// Act
		_, refusal := readPaths(multi)(raw)

		// Assert
		if refusal != "sub/a.txt isn't an absolute path" {
			t.Errorf("multi=%v: refusal = %q", multi, refusal)
		}
	}
}
