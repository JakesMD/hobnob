package e2e

import (
	"net/http"
	"path/filepath"
	"testing"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/browser"
)

// lastColumn is the open folder's listing, the picker's final column.
func lastColumn(p *browser.Prompt) browser.Column {
	return p.Picker.Columns[len(p.Picker.Columns)-1]
}

func entryNames(column browser.Column) []string {
	names := make([]string, len(column.Entries))
	for i, entry := range column.Entries {
		names[i] = entry.Name
	}
	return names
}

func equalStrings(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

// Mutation: show what match: excludes in ask.PathRules.List (drop the Excluded check)
// Mutation: list files that match: doesn't include in ask.PathRules.List
// Mutation: open a file's folder instead of the default folder in ask.PathRules.Opening
func TestE2E_Browser_PickerStartsAtTheDefaultFolderAndHidesWhatMatchExcludes(t *testing.T) {
	// given a file get: whose default: is a folder and whose match: allows
	// only .txt and excludes secret.txt, when the page opens it, then the
	// snapshot opens that folder and lists the folders and the allowed files
	// only (why: the same Included/Excluded predicates as the terminal picker,
	// which hides, not greys out)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - CONF:
		              type: file
		              default: sub
		              match: ["*.txt", "!secret.txt"]
		      - run: echo conf={{.CONF}}
	`
	files := Files{"hobnob.yml": yml, "sub/f.txt": "x", "sub/g.md": "x", "sub/secret.txt": "x", "sub/inner/h.txt": "x"}
	var asked browser.Snapshot
	c := Case{Files: files, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		asked = tab.Screen(browser.ScreenPrompt)
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": filepath.Join(b.dir, "sub", "f.txt")})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	p := asked.Prompt
	if p.Layout != ask.LayoutPicker || p.Picker.Type != "file" || p.Picker.Open != filepath.Join(res.Dir, "sub") {
		t.Errorf("layout = %s, type = %s, open = %s", p.Layout, p.Picker.Type, p.Picker.Open)
	}
	if got := entryNames(lastColumn(p)); !equalStrings(got, []string{"inner", "f.txt"}) {
		t.Errorf("listing = %v", got)
	}
	res.Out(t, "conf="+filepath.Join(res.Dir, "sub", "f.txt"))
}

// Mutation: open a path that is not a folder in browser.state.showPicker
func TestE2E_Browser_OpeningAFolderByPostChangesTheListing(t *testing.T) {
	// given a file picker open at the working folder, when the page opens a
	// subfolder, then the next snapshot has a column more, listing that
	// folder, and a path that isn't a folder is refused (why: the page
	// browses through the server, which filters)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - CONF:
		              type: file
		      - run: echo conf={{.CONF}}
	`
	files := Files{"hobnob.yml": yml, "sub/f.txt": "x", "sub/deep/g.txt": "x"}
	var before, after browser.Snapshot
	var refused int
	c := Case{Files: files, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		before = tab.Screen(browser.ScreenPrompt)
		id := before.Prompt.ID
		refused = b.Post("open", map[string]any{"id": id, "path": filepath.Join(b.dir, "sub", "f.txt")})
		if status := b.Post("open", map[string]any{"id": id, "path": filepath.Join(b.dir, "sub")}); status != http.StatusNoContent {
			b.Fail("open status = %d", status)
		}
		after = tab.Until(func(s browser.Snapshot) bool {
			return s.Prompt != nil && s.Prompt.Picker.Open == filepath.Join(b.dir, "sub")
		})
		b.Post("answer", map[string]any{"id": id, "value": filepath.Join(b.dir, "sub", "f.txt")})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	if refused != http.StatusBadRequest {
		t.Errorf("opening a file: status = %d", refused)
	}
	if len(after.Prompt.Picker.Columns) != len(before.Prompt.Picker.Columns)+1 {
		t.Errorf("columns: %d before, %d after", len(before.Prompt.Picker.Columns), len(after.Prompt.Picker.Columns))
	}
	if got := entryNames(lastColumn(after.Prompt)); !equalStrings(got, []string{"deep", "f.txt"}) {
		t.Errorf("listing = %v", got)
	}
}

// Mutation: open a file's folder instead of the default folder in ask.PathRules.Opening
// Mutation: leave a folder picker's default unselected in ask.PathRules.Opening
func TestE2E_Browser_FolderPickerStartsWithItsDefaultSelectedAndAnswersAtOnce(t *testing.T) {
	// given a dir get: with a folder default:, when the page answers with
	// the folder the snapshot started with, then the run gets it (why: a
	// folder picker's answer starts as its default)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - OUT:
		              type: dir
		              default: build
		      - run: echo out={{.OUT}}
	`
	files := Files{"hobnob.yml": yml, "build/a.txt": "x", "other/b.txt": "x"}
	var asked browser.Snapshot
	c := Case{Files: files, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		asked = tab.Screen(browser.ScreenPrompt)
		if len(asked.Prompt.Picker.Selected) != 1 {
			b.Fail("selected = %v", asked.Prompt.Picker.Selected)
		}
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": asked.Prompt.Picker.Selected[0]})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	want := filepath.Join(res.Dir, "build")
	if got := asked.Prompt.Picker.Selected; !equalStrings(got, []string{want}) || asked.Prompt.Picker.Open != want {
		t.Errorf("selected = %v, open = %s", got, asked.Prompt.Picker.Open)
	}
	res.Out(t, "out="+want)
}

// Mutation: accept a path match: excludes in ask.PathRules.Verify
func TestE2E_Browser_MultiPickerAnswersWithSeveralPathsAndRefusesBadOnes(t *testing.T) {
	// given a multi: file get: with match:, when the page answers with a file
	// match: excludes and then with two good files, then the first is refused
	// with a reason and the second becomes the list (why: the same rules as
	// the terminal, several picks)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - FILES:
		              type: file
		              multi: true
		              default: sub
		              match: "*.txt"
		      - run: echo files={{.FILES | join ","}}
	`
	files := Files{"hobnob.yml": yml, "sub/a.txt": "x", "sub/b.txt": "x", "sub/c.md": "x"}
	var refusal string
	var done browser.Snapshot
	c := Case{Files: files, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		asked := tab.Screen(browser.ScreenPrompt)
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": []string{filepath.Join(b.dir, "sub", "c.md")}})
		refusal = tab.Until(func(s browser.Snapshot) bool { return s.Prompt != nil && s.Prompt.Refusal != "" }).Prompt.Refusal
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": []string{filepath.Join(b.dir, "sub", "a.txt"), filepath.Join(b.dir, "sub", "b.txt")}})
		done = tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "files="+filepath.Join(res.Dir, "sub", "a.txt")+","+filepath.Join(res.Dir, "sub", "b.txt"))
	if refusal == "" {
		t.Error("the excluded file was accepted")
	}
	if len(done.Rail.Answers) != 1 {
		t.Errorf("answers = %+v", done.Rail.Answers)
	}
}

// Mutation: let a required picker go through with no pick in ask.Question.shaped
func TestE2E_Browser_OptionalPickerCanBeSkippedAndARequiredOneRefusesAnEmptyAnswer(t *testing.T) {
	// given an optional file get: and a required one, when the page skips the
	// first and answers the second with nothing, then the run goes on without
	// the first and the second is refused (why: required and optional work as
	// they do in the text prompt)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - A:
		              type: file
		              optional: true
		          - B:
		              type: file
		      - run: echo a=[{{.A}}] b={{.B}}
	`
	files := Files{"hobnob.yml": yml, "f.txt": "x"}
	var refusal string
	c := Case{Files: files, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		first := tab.Screen(browser.ScreenPrompt)
		b.Post("skip", map[string]any{"id": first.Prompt.ID})
		second := tab.Until(func(s browser.Snapshot) bool { return s.Prompt != nil && s.Prompt.VarName == "B" })
		b.Post("answer", map[string]any{"id": second.Prompt.ID, "value": ""})
		refusal = tab.Until(func(s browser.Snapshot) bool { return s.Prompt != nil && s.Prompt.Refusal != "" }).Prompt.Refusal
		b.Post("answer", map[string]any{"id": second.Prompt.ID, "value": filepath.Join(b.dir, "f.txt")})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	res.Out(t, "a=[] b="+filepath.Join(res.Dir, "f.txt"))
	if refusal == "" {
		t.Error("an empty answer to a required picker was accepted")
	}
}

// Mutation: let ask.PathRules.Verify accept a junk-named path (or leave out its junk-name check)
func TestE2E_Browser_JunkNamedPathPostedToAFilePickerIsRefused(t *testing.T) {
	// given a file get:, when the page answers with a junk-named file, then
	// it is refused and the picker stays open (why: the same rules as the
	// terminal, which never lists or picks junk)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - CONF:
		              type: file
		      - run: echo conf={{.CONF}}
	`
	files := Files{"hobnob.yml": yml, ".DS_Store": "x", "f.txt": "x"}
	var refusal string
	c := Case{Files: files, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		asked := tab.Screen(browser.ScreenPrompt)
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": filepath.Join(b.dir, ".DS_Store")})
		refusal = tab.Until(func(s browser.Snapshot) bool { return s.Prompt != nil && s.Prompt.Refusal != "" }).Prompt.Refusal
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": filepath.Join(b.dir, "f.txt")})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	if refusal == "" {
		t.Error("a junk-named file was accepted")
	}
	res.Out(t, "conf="+filepath.Join(res.Dir, "f.txt"))
}

// Mutation: pre-select the nearest existing folder when a folder picker's default is missing in ask.PathRules.Opening
func TestE2E_Browser_FolderPickerWhoseDefaultDoesNotExistStartsWithNothingSelected(t *testing.T) {
	// given a dir get: whose default: folder is missing, when the picker
	// opens, then it shows the nearest existing folder with nothing selected
	// (why: Continue must not answer an ancestor the person never chose)
	// Arrange
	yml := `
		tasks:
		  t:
		    steps:
		      - get:
		          - OUT:
		              type: dir
		              default: nope/deeper
		      - run: echo out={{.OUT}}
	`
	files := Files{"hobnob.yml": yml}
	var asked browser.Snapshot
	c := Case{Files: files, Args: []string{"--browser", "t"}, Browser: func(b *Browser) {
		tab := b.Open()
		asked = tab.Screen(browser.ScreenPrompt)
		b.Post("answer", map[string]any{"id": asked.Prompt.ID, "value": filepath.Join(b.dir)})
		tab.Screen(browser.ScreenDone)
	}}

	// Act
	res := Run(t, c)

	// Assert
	res.OK(t)
	if got := asked.Prompt.Picker.Selected; len(got) != 0 {
		t.Errorf("selected = %v, want nothing", got)
	}
	if got := asked.Prompt.Picker.Open; got != res.Dir {
		t.Errorf("open = %s, want %s", got, res.Dir)
	}
}
