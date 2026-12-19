package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/value"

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

// promptModel is a list of options that may end in a typing row for the
// person's own answer. A menu is the options alone and a text box is the
// typing row alone.
type promptModel struct {
	question ask.Question
	items    []string
	listState
	selected map[int]bool
	// hasTyping says the prompt ends in a typing row.
	hasTyping bool
	typed     textinput.Model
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
	for i, item := range q.Options {
		if len(q.Picks) > 0 && item == q.Picks[0] {
			cursor = i
		}
		if q.Multi && slices.Contains(q.Picks, item) {
			selected[i] = true
		}
	}
	model := promptModel{
		question:  q,
		items:     q.Options,
		listState: listState{cursor: cursor, offset: scrollTo(cursor, 0, menuListHeight)},
		selected:  selected,
		hasTyping: !q.IsMenu(),
	}
	if model.hasTyping {
		model.typed = newTypingInput(q)
		model.maskedDefault = q.Secret && q.Default != ""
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

// hasOptions says the prompt lists options above any typing row.
func (model promptModel) hasOptions() bool { return model.question.IsMenu() }

// onTypingRow says the cursor is on the typing row, so keys edit its text.
func (model promptModel) onTypingRow() bool { return model.hasTyping && !model.hasOptions() }

// hasText says there is text to clear: the search on a menu, the typed answer
// in the typing row.
func (model promptModel) hasText() bool {
	if model.onTypingRow() {
		return model.typed.Value() != ""
	}
	return model.filter != ""
}

func (model *promptModel) clearText() {
	if model.onTypingRow() {
		model.typed.SetValue("")
		return
	}
	model.setFilter("")
}

func (model promptModel) rows() []listRow {
	texts := make([]string, len(model.items))
	for i, item := range model.items {
		texts[i] = searchText(item, model.question.Hints[item])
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

func (model promptModel) picks() []string {
	picked := []string{}
	for i, item := range model.items {
		if model.selected[i] {
			picked = append(picked, item)
		}
	}
	return picked
}

func (model promptModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		model.termWidth = size.Width
		return model, nil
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
			model.clearText()
			model.errMsg = ""
		case model.question.Optional:
			return model.judge(ask.Answer{})
		}
		return model, nil
	case tea.KeyEnter:
		return model.confirm()
	case tea.KeyTab:
		if model.hasOptions() {
			return model, nil
		}
	case tea.KeySpace:
		if model.hasOptions() && model.question.Multi && !model.hasText() {
			return model.toggleHighlighted(), nil
		}
	}
	if model.onTypingRow() {
		return model.editTyping(keyMsg)
	}
	if model.handleKey(keyMsg, func() int { return len(model.rows()) }) {
		model.errMsg = ""
	}
	return model, nil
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
	model.selected[idx] = true
	model.setFilter("")
	model.moveTo(idx, len(model.items))
	model.errMsg = ""
	return model
}

func (model promptModel) confirm() (tea.Model, tea.Cmd) {
	if model.onTypingRow() {
		return model.judge(ask.Answer{Text: model.typed.Value()})
	}
	if model.question.Multi && model.hasText() {
		return model.tickHighlighted(), nil
	}
	if model.question.Multi {
		return model.judge(ask.Answer{Picks: model.picks()})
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
		rows := model.rows()
		body = append(body, model.body(frame.innerWidth(), len(rows), model.renderRow(rows, frame.innerWidth())))
	}
	if model.hasTyping {
		body = append(body, model.typingView())
	}
	frame.body = strings.Join(body, "\n")
	return frame.render()
}

func (model promptModel) keyHints() []hint {
	var hints []hint
	switch {
	case model.hasOptions():
		hints = []hint{{"", "type to filter"}, {"↑↓", "move"}}
		if model.question.Multi && !model.hasText() {
			hints = append(hints, hint{"space", model.spaceVerb()})
		}
		hints = append(hints, hint{"enter", model.enterVerb()})
	default:
		hints = []hint{{"enter", "confirm"}}
	}
	switch {
	case model.hasText():
		hints = append(hints, hint{"esc", "clear"})
	case model.question.Optional:
		hints = append(hints, hint{"esc", "skip"})
	}
	return hints
}

func (model promptModel) enterVerb() string {
	switch {
	case !model.question.Multi:
		return "select"
	case model.hasText():
		return "tick"
	}
	return "confirm"
}

// spaceVerb names what space does on the highlighted row.
func (model promptModel) spaceVerb() string {
	if rows := model.rows(); len(rows) > 0 && model.selected[rows[model.cursor].index] {
		return "untick"
	}
	return "tick"
}

func (model promptModel) typingView() string {
	if model.maskedDefault && model.typed.Value() == model.question.Default {
		return model.typed.Prompt + secretDefaultMask
	}
	return model.typed.View()
}

// hintGap is the space between the names column and the hints column.
const hintGap = 2

func (model promptModel) renderRow(rows []listRow, innerWidth int) func(i int) string {
	namesWidth, hasHints := model.namesColumn(innerWidth)
	return func(i int) string {
		row := rows[i]
		name := model.items[row.index]
		var b strings.Builder
		b.WriteString(cursorPrefix(i == model.cursor))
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
		hint := model.question.Hints[name]
		if hintWidth := innerWidth - lipgloss.Width(b.String()) - hintGap; hint != "" && hintWidth > 0 {
			b.WriteString(strings.Repeat(" ", hintGap) + ansi.Truncate(dimHighlight(hint, hintPositions), hintWidth, "…"))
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
	for _, item := range model.items {
		width = max(width, len([]rune(item)))
	}
	prefix := 2
	if model.question.Multi {
		prefix += 2
	}
	return min(width, (innerWidth-prefix)*2/3), true
}

// dimHighlight is a hint in the dim style with its matched runes highlighted.
func dimHighlight(text string, positions []int) string {
	set := map[int]bool{}
	for _, p := range positions {
		set[p] = true
	}
	var b strings.Builder
	for i, r := range []rune(text) {
		if set[i] {
			b.WriteString(sPathMatch.Render(string(r)))
		} else {
			b.WriteString(SInfo.Render(string(r)))
		}
	}
	return b.String()
}
