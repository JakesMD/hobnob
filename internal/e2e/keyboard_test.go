package e2e

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/jakesmd/hobnob/internal/ask"
)

// startingAnswer is the answer of a person who presses Enter on a prompt as it
// opened.
const startingAnswer = "<starting answer>"

// keyboard is the person at one terminal prompt. It presses keys at the real
// prompt model and reads what that shows; q only says what it is looking for.
type keyboard struct {
	t      *testing.T
	q      ask.Question
	screen string
	press  func(tea.KeyMsg) string
	// added are the typed entries listed under a menu's options.
	added []string
	// picks are the paths a multi picker has ticked.
	picks    []string
	refusals []string
}

func newKeyboard(t *testing.T, q ask.Question, screen string, press func(tea.KeyMsg) string) *keyboard {
	k := &keyboard{t: t, q: q, screen: screen, press: press, added: slices.Clone(q.Start.Entries)}
	if q.Path != nil && q.Multi {
		_, k.picks = q.Path.Opening(true)
	}
	return k
}

func (k *keyboard) open() bool { return k.screen != "" }

func (k *keyboard) key(key tea.KeyType, times ...int) {
	n := 1
	if len(times) > 0 {
		n = times[0]
	}
	for range n {
		k.screen = k.press(tea.KeyMsg{Type: key})
	}
}

// write types text one key at a time.
func (k *keyboard) write(text string) {
	for _, r := range text {
		msg := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
		if r == ' ' {
			msg.Type = tea.KeySpace
		}
		k.screen = k.press(msg)
	}
}

// submit presses key and notes the refusal the prompt then shows.
func (k *keyboard) submit(key tea.KeyType) {
	k.key(key)
	if refusal := refusalOn(k.screen); refusal != "" {
		k.refusals = append(k.refusals, refusal)
	}
}

// answer gives one Case.Answers value. A menu's answer is an option's name and
// a picker's a path, relative ones from the invocation directory,
// comma-separated under multi:; on a freeform menu any other text is typed.
func (k *keyboard) answer(raw string) {
	switch {
	case raw == startingAnswer:
		k.submit(tea.KeyEnter)
	case k.q.Path != nil:
		k.pick(raw)
	case k.q.Layout == ask.LayoutTextBox:
		k.key(tea.KeyCtrlU)
		k.write(raw)
		k.submit(tea.KeyEnter)
	case k.q.Multi:
		k.tick(raw)
	default:
		k.choose(raw)
	}
}

// choose answers a single menu: an option by moving to it, other text by
// typing it on the typing row.
func (k *keyboard) choose(raw string) {
	i := slices.Index(k.q.Options, raw)
	switch {
	case i >= 0:
		k.key(tea.KeyUp, len(k.q.Options)+1)
		k.key(tea.KeyDown, i)
		k.submit(tea.KeyEnter)
	case k.q.Layout == ask.LayoutFreeformSingle:
		k.toTypingRow()
		k.write(raw)
		k.submit(tea.KeyEnter)
	case raw == "" && k.q.Optional:
		k.submit(tea.KeyEsc)
	case raw != "":
		// A closed menu only searches for what is typed, so nothing is sent.
		k.write(raw)
		k.submit(tea.KeyEnter)
		k.key(tea.KeyEsc)
	default:
		k.t.Fatalf("%s: a person can't answer %q on this menu:\n%s", k.q.VarName, raw, k.screen)
	}
}

// toTypingRow moves to a menu's typing row and empties it.
func (k *keyboard) toTypingRow() {
	k.key(tea.KeyDown, len(k.q.Options)+len(k.added)+1)
	k.key(tea.KeyCtrlU)
}

// tick answers a multi prompt: it ticks the listed rows raw names, unticks
// the others, types each part that isn't an option, and confirms.
func (k *keyboard) tick(raw string) {
	var parts []string
	for _, part := range strings.Split(raw, ",") {
		if part != "" {
			parts = append(parts, part)
		}
	}
	typing := k.q.Layout != ask.LayoutClosedMenu
	if typing && strings.HasPrefix(highlighted(k.screen), typingRow(k.q)) {
		k.key(tea.KeyCtrlU)
	}
	items := append(slices.Clone(k.q.Options), k.added...)
	if len(items) > 0 {
		k.key(tea.KeyUp, len(items)+1)
	}
	for _, item := range items {
		if strings.HasPrefix(highlighted(k.screen), "◉ ") != slices.Contains(parts, item) {
			k.key(tea.KeySpace)
		}
		k.key(tea.KeyDown)
	}
	for _, part := range parts {
		if slices.Contains(k.q.Options, part) {
			continue
		}
		if !typing {
			k.t.Fatalf("%s: a person can't type %q on a closed menu", k.q.VarName, part)
		}
		k.toTypingRow()
		k.write(part)
		refused := len(k.refusals)
		k.submit(tea.KeyEnter)
		if len(k.refusals) > refused {
			return
		}
		entry := ask.Trim(part, k.q.Secret)
		if !slices.Contains(k.q.Options, entry) && !slices.Contains(k.added, entry) {
			k.added = append(k.added, entry)
		}
	}
	k.submit(tea.KeyEnter)
}

// pick answers a picker. An empty answer skips an optional one.
func (k *keyboard) pick(raw string) {
	k.key(tea.KeyCtrlU)
	if raw == "" && k.q.Optional {
		k.submit(tea.KeyEsc)
		return
	}
	var paths []string
	for _, path := range strings.Split(raw, ",") {
		if !filepath.IsAbs(path) {
			path = filepath.Join(k.q.Path.Invoke, path)
		}
		paths = append(paths, filepath.Clean(path))
	}
	if !k.q.Multi {
		if k.goTo(paths[0]) {
			k.submit(tea.KeyEnter)
		}
		return
	}
	for _, path := range slices.Clone(k.picks) {
		if !slices.Contains(paths, path) {
			k.toggle(path)
		}
	}
	for _, path := range paths {
		if !slices.Contains(k.picks, path) {
			k.toggle(path)
		}
	}
	k.submit(tea.KeyEnter)
}

func (k *keyboard) toggle(path string) {
	if !k.goTo(path) {
		return
	}
	k.submit(tea.KeyTab)
	if i := slices.Index(k.picks, path); i >= 0 {
		k.picks = slices.Delete(k.picks, i, i+1)
	} else {
		k.picks = append(k.picks, path)
	}
}

// goTo types path on the picker's line and moves to its row. A path the
// picker doesn't list is entered all the same, to be refused, and goTo says no.
func (k *keyboard) goTo(path string) bool {
	k.key(tea.KeyLeft, 40)
	k.key(tea.KeyCtrlU)
	k.write(strings.TrimPrefix(filepath.ToSlash(path), "/"))
	name := filepath.Base(path)
	for {
		row := strings.TrimPrefix(strings.TrimPrefix(highlighted(k.screen), "◉ "), "○ ")
		if strings.TrimSpace(strings.TrimSuffix(row, "/")) == name {
			return true
		}
		before := k.screen
		k.key(tea.KeyDown)
		if k.screen != before {
			continue
		}
		if row != "" {
			k.t.Fatalf("%s: the picker doesn't list %q:\n%s", k.q.VarName, path, k.screen)
		}
		k.submit(tea.KeyEnter)
		return false
	}
}

// typingRow leads the highlighted typing row of q's menu.
func typingRow(q ask.Question) string {
	if q.Layout == ask.LayoutMultiText {
		return "+ "
	}
	return "other › "
}

// cardLines are the lines inside a prompt's card, without its border and
// padding.
func cardLines(screen string) []string {
	var lines []string
	for _, line := range strings.Split(ansiRe.ReplaceAllString(screen, ""), "\n") {
		inner, ok := strings.CutPrefix(line, "│")
		if !ok {
			continue
		}
		inner = strings.TrimSuffix(inner, "│")
		lines = append(lines, strings.TrimRight(strings.TrimPrefix(inner, "  "), " "))
	}
	return lines
}

// shownOn is a card's lines without the blank ones around them.
func shownOn(screen string) []string {
	lines := cardLines(screen)
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// refusalOn is the refusal a card shows on its error line, unwrapped, or "".
func refusalOn(screen string) string {
	lines := shownOn(screen)
	for i, line := range lines {
		// A word too long for the card starts on the line below the marker.
		if first, ok := strings.CutPrefix(line, "✗"); ok {
			return strings.TrimSpace(strings.Join(append([]string{first}, lines[i+1:]...), " "))
		}
	}
	return ""
}

// highlighted is the row the cursor is on, without its marker, or "".
func highlighted(screen string) string {
	for _, line := range cardLines(screen) {
		if row, ok := strings.CutPrefix(line, "▶ "); ok {
			return row
		}
	}
	return ""
}
