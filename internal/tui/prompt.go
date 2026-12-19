package tui

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/value"

	"github.com/atotto/clipboard"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

// PromptAsk shows q in the terminal: a picker when it has path rules, else the
// prompt model, which is a menu when q has options and a text box when it has
// none. It returns what q's judge accepted, or the empty value for a skipped
// optional question.
func PromptAsk(ctx context.Context, q ask.Question) (value.Value, error) {
	var model tea.Model = newPromptModel(q)
	if q.Path != nil {
		model = newPathModel(q)
	}
	result, err := tea.NewProgram(model, tea.WithContext(ctx)).Run()
	if err != nil {
		return value.Value{}, err
	}
	switch final := result.(type) {
	case promptModel:
		return final.answer, final.finished()
	case pathModel:
		return final.answer, final.finished()
	}
	return value.Value{}, fmt.Errorf("unexpected prompt model %T", result)
}

const secretDefaultMask = "••••"

// typingPlaceholder is what the typing row of a menu says while it is empty.
const typingPlaceholder = "type your own"

// promptModel is a list of options that may end in a typing row for the
// person's own answer. A menu is the options alone and a text box is the
// typing row alone.
type promptModel struct {
	question ask.Question
	// items are the options, then the typed entries of a multi prompt in the
	// order they were added.
	items []string
	listState
	selected map[int]bool
	// hasTyping says the prompt ends in a typing row. Its text is also the
	// search of a menu with options, until it is written there instead.
	hasTyping bool
	typed     textinput.Model
	// onRow says the cursor is on the typing row of a menu with options.
	onRow bool
	// writing says the typing row's text was started there, so it is an
	// answer being written and the options stay unfiltered.
	writing bool
	// maskedDefault is set for a secret default, which shows as a fixed
	// mask until edited so its length isn't revealed.
	maskedDefault bool
	answer        value.Value
	errMsg        string
	done          bool
	quit          bool
	termWidth     int
}

func newPromptModel(q ask.Question) promptModel {
	cursor := 0
	selected := make(map[int]bool)
	items := slices.Clone(q.Options)
	for i, item := range q.Options {
		if len(q.Picks) > 0 && item == q.Picks[0] {
			cursor = i
		}
		if q.Multi && slices.Contains(q.Picks, item) {
			selected[i] = true
		}
	}
	for _, entry := range q.Entries {
		selected[len(items)] = true
		items = append(items, entry)
	}
	model := promptModel{
		question:  q,
		items:     items,
		listState: listState{cursor: cursor, offset: scrollTo(cursor, 0, menuListHeight)},
		selected:  selected,
		hasTyping: q.TakesText(),
	}
	if model.hasTyping {
		model.typed = newTypingInput(q)
		model.maskedDefault = q.Secret && q.Default != ""
		model.onRow = q.IsMenu() && q.Default != "" || q.Multi && !q.IsMenu()
		model.writing = model.onRow
	}
	return model
}

func newTypingInput(q ask.Question) textinput.Model {
	input := textinput.New()
	input.Prompt = SArrow.Render("› ")
	if q.Secret {
		input.EchoMode = textinput.EchoPassword
		input.EchoCharacter = '•'
	}
	if q.IsMenu() || q.Multi {
		input.Prompt = ""
		input.Placeholder = typingPlaceholder
		input.PlaceholderStyle = SInfo
	}
	input.SetValue(q.Default)
	input.Focus()
	return input
}

func (model promptModel) finished() error {
	if model.quit {
		return fmt.Errorf("aborted")
	}
	return nil
}

func (model promptModel) Init() tea.Cmd {
	if model.hasTyping {
		return textinput.Blink
	}
	return nil
}

// hasOptions says the prompt lists rows above any typing row: options, or the
// typed entries of a multi prompt.
func (model promptModel) hasOptions() bool {
	return model.question.IsMenu() || len(model.items) > 0
}

// onTypingRow says the cursor is on the typing row, so keys edit its text.
func (model promptModel) onTypingRow() bool {
	return model.hasTyping && (!model.hasOptions() || model.onRow)
}

// shownItem is row i as it is drawn and searched: a secret's typed entry is
// dots, as its text is never shown.
func (model promptModel) shownItem(i int) string {
	if model.question.Secret && i >= len(model.question.Options) {
		return secretDefaultMask
	}
	return model.items[i]
}

// hasText says there is text to clear: the search on a menu, the typed answer
// in the typing row.
func (model promptModel) hasText() bool {
	if model.hasTyping {
		return model.typed.Value() != ""
	}
	return model.filter != ""
}

// clearTextStayOnWrittenRow empties the text. The cursor stays on the typing row only if the
// text was written there, else it goes back to the first option.
func (model *promptModel) clearTextStayOnWrittenRow() {
	if !model.hasTyping {
		model.setFilter("")
		return
	}
	model.typed.SetValue("")
	model.setFilter("")
	model.onRow = model.writing
}

func (model promptModel) rows() []listRow {
	texts := make([]string, len(model.items))
	for i := range model.items {
		texts[i] = searchText(model.shownItem(i), model.question.Hints[model.items[i]])
	}
	return matchRows(texts, model.filter)
}

// searchText is what a search matches an option against: its name and hint
// joined by a space, as the page's search does.
func searchText(name, hint string) string {
	if hint == "" {
		return name
	}
	return name + " " + hint
}

// ticked is the answer so far of a multi prompt: the ticked options and the
// ticked typed entries.
func (model promptModel) ticked() ask.Answer {
	answer := ask.Answer{Picks: []string{}}
	for i, item := range model.items {
		switch {
		case !model.selected[i]:
		case i < len(model.question.Options):
			answer.Picks = append(answer.Picks, item)
		default:
			answer.Entries = append(answer.Entries, item)
		}
	}
	return answer
}

func (model promptModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		model.termWidth = size.Width
		return model, nil
	}
	if text, ok := msg.(pastedMsg); ok {
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text), Paste: true}
	}
	keyMsg, ok := msg.(tea.KeyMsg)
	if !ok {
		return model.editTyping(msg)
	}
	switch keyMsg.Type {
	case tea.KeyCtrlC:
		model.quit = true
		return model, tea.Quit
	case tea.KeyEsc:
		switch {
		case model.hasText():
			model.clearTextStayOnWrittenRow()
			model.errMsg = ""
		case model.question.Optional:
			return model.judge(ask.Answer{})
		}
		return model, nil
	case tea.KeyEnter:
		return model.confirm()
	case tea.KeyCtrlV:
		if model.hasTyping {
			return model, readClipboard
		}
	case tea.KeyTab:
		if model.hasOptions() {
			return model, nil
		}
	case tea.KeySpace:
		if model.hasOptions() && model.question.Multi && !model.hasText() && !model.onTypingRow() {
			return model.toggleHighlighted(), nil
		}
	}
	if model.hasTyping && model.hasOptions() {
		return model.updateMenuWithTyping(keyMsg)
	}
	if model.onTypingRow() {
		return model.editTyping(keyMsg)
	}
	if model.handleKey(keyMsg, func() int { return len(model.rows()) }) {
		model.errMsg = ""
	}
	return model, nil
}

// updateMenuWithTyping applies a key to a menu whose last row is a typing row:
// arrows walk the options and then the row, any other key edits the text,
// which searches the options unless it was started on the row.
func (model promptModel) updateMenuWithTyping(key tea.KeyMsg) (tea.Model, tea.Cmd) {
	rows := model.rows()
	switch key.Type {
	case tea.KeyUp:
		model.errMsg = ""
		if model.onRow && len(rows) > 0 {
			model.onRow = false
			model.writing = model.writing && model.typed.Value() != ""
			model.moveTo(len(rows)-1, len(rows))
		} else if !model.onRow {
			model.moveTo(model.cursor-1, len(rows))
		}
		return model, nil
	case tea.KeyDown:
		model.errMsg = ""
		switch {
		case model.onRow:
		case model.cursor >= len(rows)-1:
			model.onRow = true
			model.writing = model.writing || model.typed.Value() == ""
		default:
			model.moveTo(model.cursor+1, len(rows))
		}
		return model, nil
	}
	before := model.typed.Value()
	var cmd tea.Cmd
	model.typed, cmd = model.typed.Update(key)
	after := model.typed.Value()
	if after == before {
		return model, cmd
	}
	model.errMsg = ""
	if model.writing {
		model.onRow = true
		return model, cmd
	}
	model.writing = false
	model.setFilter(after)
	model.onRow = after != "" && len(model.rows()) == 0
	return model, cmd
}

func (model promptModel) editTyping(msg tea.Msg) (tea.Model, tea.Cmd) {
	if !model.hasTyping {
		return model, nil
	}
	var cmd tea.Cmd
	model.typed, cmd = model.typed.Update(msg)
	return model, cmd
}

func (model promptModel) toggleHighlighted() promptModel {
	if rows := model.rows(); model.question.Multi && len(rows) > 0 {
		idx := rows[model.cursor].index
		model.selected = maps.Clone(model.selected)
		model.selected[idx] = !model.selected[idx]
		model.errMsg = ""
	}
	return model
}

// tickHighlighted ticks the highlighted match, clears the search and leaves
// the cursor on that row in the full list.
func (model promptModel) tickHighlighted() promptModel {
	rows := model.rows()
	if len(rows) == 0 {
		return model
	}
	idx := rows[model.cursor].index
	model.selected = maps.Clone(model.selected)
	model.selected[idx] = true
	model.clearTextAndLeaveRow()
	model.moveTo(idx, len(model.items))
	model.errMsg = ""
	return model
}

// clearTextAndLeaveRow empties the text and the search and takes the cursor off the
// typing row.
func (model *promptModel) clearTextAndLeaveRow() {
	if model.hasTyping {
		model.typed.SetValue("")
	}
	model.setFilter("")
	model.onRow, model.writing = false, false
}

// addTyped adds the typing row's text to a multi prompt's entries, as ruled
// by the question, and ticks it. The text is cleared and the cursor stays on
// the row; a refusal keeps the text.
func (model promptModel) addTyped() promptModel {
	options := len(model.question.Options)
	addition := model.question.Add(model.items[options:], model.typed.Value())
	if addition.Refusal != "" {
		model.errMsg = addition.Refusal
		return model
	}
	idx := slices.Index(model.items, addition.Entry)
	if idx < 0 {
		idx = len(model.items)
		model.items = append(model.items, addition.Entry)
	}
	model.selected = maps.Clone(model.selected)
	model.selected[idx] = true
	model.clearTextAndLeaveRow()
	model.onRow, model.writing = true, true
	model.errMsg = ""
	return model
}

func (model promptModel) confirm() (tea.Model, tea.Cmd) {
	if model.question.Multi && model.hasText() {
		if model.onTypingRow() {
			return model.addTyped(), nil
		}
		return model.tickHighlighted(), nil
	}
	if model.question.Multi {
		return model.judge(model.ticked())
	}
	if model.onTypingRow() {
		return model.judge(ask.Answer{Text: model.typed.Value()})
	}
	rows := model.rows()
	if len(rows) == 0 {
		return model, nil
	}
	return model.judge(ask.Answer{Picks: []string{model.items[rows[model.cursor].index]}})
}

// judge takes the verdict on answer: a refusal shows on the error line, an
// acceptance or a skip ends the prompt.
func (model promptModel) judge(answer ask.Answer) (tea.Model, tea.Cmd) {
	verdict := model.question.Judge(answer)
	if verdict.Refusal != "" {
		model.errMsg = verdict.Refusal
		return model, nil
	}
	model.answer = verdict.Value
	model.done = true
	return model, tea.Quit
}

func (model promptModel) View() string {
	if model.done {
		return ""
	}
	frame := card{
		task:      model.question.Task,
		varName:   model.question.VarName,
		optional:  model.question.Optional,
		info:      model.question.Info,
		errMsg:    model.errMsg,
		termWidth: model.termWidth,
		hints:     model.keyHints(),
	}
	var body []string
	if model.hasOptions() {
		body = append(body, model.optionsView(frame.innerWidth()))
	}
	if model.hasTyping {
		body = append(body, model.typingView(frame.innerWidth()))
	}
	frame.body = strings.Join(body, "\n")
	return frame.render()
}

// optionsView is the search line, once there is search text, above the
// scrolling window of options. A menu with a typing row has no
// "nothing matches" line, since the row takes what was typed.
func (model promptModel) optionsView(innerWidth int) string {
	var lines []string
	if model.filter != "" {
		lines = filterLine(model.shownText(model.filter), innerWidth)
	}
	if rows := model.rows(); len(rows) > 0 || !model.hasTyping {
		lines = append(lines, renderWindow(len(rows), model.offset, menuListHeight, model.renderRow(rows, innerWidth))...)
	}
	return strings.Join(lines, "\n")
}

// shownText is text the person typed as it is drawn: dots for a secret.
func (model promptModel) shownText(text string) string {
	if model.question.Secret {
		return strings.Repeat("•", len([]rune(text)))
	}
	return text
}

func (model promptModel) keyHints() []hint {
	var hints []hint
	switch {
	case model.hasOptions() && model.onTypingRow():
		if len(model.rows()) > 0 {
			hints = append(hints, hint{"↑↓", "move"})
		}
	case model.hasOptions():
		hints = []hint{{"", "type to filter"}, {"↑↓", "move"}}
		if model.question.Multi && !model.hasText() {
			hints = append(hints, hint{"space", model.spaceVerb()})
		}
	}
	if model.onTypingRow() || len(model.rows()) > 0 {
		hints = append(hints, hint{"enter", model.enterVerb()})
	}
	switch {
	case model.hasText():
		hints = append(hints, hint{"esc", "clear"})
	case model.question.Optional:
		hints = append(hints, hint{"esc", "skip"})
	}
	return hints
}

// enterVerb names what enter does now.
func (model promptModel) enterVerb() string {
	switch {
	case model.question.Multi && model.hasText() && model.onTypingRow():
		return "add"
	case model.question.Multi && model.hasText():
		return "tick"
	case model.question.Multi || model.onTypingRow():
		return "confirm"
	}
	return "select"
}

// spaceVerb names what space does on the highlighted row.
func (model promptModel) spaceVerb() string {
	if rows := model.rows(); len(rows) > 0 && model.selected[rows[model.cursor].index] {
		return "untick"
	}
	return "tick"
}

func (model promptModel) typingView(innerWidth int) string {
	maskedDefault := model.maskedDefault && model.typed.Value() == model.question.Default
	label := model.typingLabel()
	if !model.hasOptions() {
		if model.question.Multi {
			return cursorPrefix(true) + SArrow.Render(label) + model.typed.View()
		}
		if maskedDefault {
			return model.typed.Prompt + secretDefaultMask
		}
		return model.typed.View()
	}
	lead := cursorPrefix(model.onRow) + SInfo.Render(label)
	if model.onRow {
		lead = cursorPrefix(true) + SArrow.Render(label)
	}
	room := innerWidth - lipgloss.Width(lead)
	input := model.typed
	input.Width = room - 1
	switch {
	case maskedDefault:
		return lead + secretDefaultMask
	case model.onRow:
		return lead + input.View()
	case model.typed.Value() != "":
		return lead + SInfo.Render(ansi.Truncate(model.shownText(model.typed.Value()), room, "…"))
	}
	return lead + SInfo.Render(typingPlaceholder)
}

// typingLabel leads the typing row of a prompt that lists rows: "other ›"
// beside options, "+" for multi text.
func (model promptModel) typingLabel() string {
	if model.question.IsMenu() {
		return "other › "
	}
	return "+ "
}

// oneLine is text with each line break and tab as one space, so a row stays
// on one line and the match positions still line up.
func oneLine(text string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		return r
	}, text)
}

// hintGap is the space between the names column and the hints column.
const hintGap = 2

func (model promptModel) renderRow(rows []listRow, innerWidth int) func(i int) string {
	namesWidth, hasHints := model.namesColumn(innerWidth)
	return func(i int) string {
		row := rows[i]
		name := model.shownItem(row.index)
		var b strings.Builder
		b.WriteString(cursorPrefix(i == model.cursor && !model.onRow))
		if model.question.Multi {
			if model.selected[row.index] {
				b.WriteString(SChecked.Render("◉ "))
			} else {
				b.WriteString(SInfo.Render("○ "))
			}
		}
		nameLen := len([]rune(name))
		var namePositions, hintPositions []int
		for _, p := range row.positions {
			if p < nameLen {
				namePositions = append(namePositions, p)
			} else if p > nameLen {
				hintPositions = append(hintPositions, p-nameLen-1)
			}
		}
		shown := highlightMatch(name, namePositions)
		if !hasHints {
			b.WriteString(shown)
			return b.String()
		}
		shown = ansi.Truncate(shown, namesWidth, "…")
		b.WriteString(shown + strings.Repeat(" ", namesWidth-lipgloss.Width(shown)))
		hint := oneLine(model.question.Hints[model.items[row.index]])
		if hintWidth := innerWidth - lipgloss.Width(b.String()) - hintGap; hint != "" && hintWidth > 0 {
			b.WriteString(strings.Repeat(" ", hintGap) + ansi.Truncate(highlightWith(hint, hintPositions, func(r string) string { return SInfo.Render(r) }), hintWidth, "…"))
		}
		return strings.TrimRight(b.String(), " ")
	}
}

// namesColumn is how wide the names column is when any option has a hint:
// the longest name, held to two thirds of the row so a hint keeps some room.
func (model promptModel) namesColumn(innerWidth int) (width int, hasHints bool) {
	if len(model.question.Hints) == 0 {
		return 0, false
	}
	for i := range model.items {
		width = max(width, lipgloss.Width(model.shownItem(i)))
	}
	prefix := 2
	if model.question.Multi {
		prefix += 2
	}
	return max(0, min(width, (innerWidth-prefix)*2/3)), true
}

// pastedMsg is the clipboard's text, read after ctrl+v. The prompt reads it
// itself so that it takes the same path as typing the text.
type pastedMsg string

func readClipboard() tea.Msg {
	text, err := clipboard.ReadAll()
	if err != nil {
		return nil
	}
	return pastedMsg(text)
}
