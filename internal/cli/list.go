package cli

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/jakesmd/hobnob/internal/config"
	"github.com/jakesmd/hobnob/internal/eval"
	"github.com/jakesmd/hobnob/internal/scope"
	"github.com/jakesmd/hobnob/internal/tui"
	"github.com/jakesmd/hobnob/internal/value"

	"github.com/charmbracelet/lipgloss"
	cterm "github.com/charmbracelet/x/term"
)

// visibleTaskNames returns cfg's non-internal, non-hidden task names in the
// order the taskfile declares them.
func visibleTaskNames(cfg *config.ConfigFile) []string {
	var names []string
	for _, name := range cfg.TaskNames {
		if strings.HasPrefix(name, "_") {
			continue
		}
		if cfg.Tasks[name].Hidden {
			continue
		}
		names = append(names, name)
	}
	return names
}

// sortedTaskNames is visibleTaskNames sorted by name, as --list shows them.
func sortedTaskNames(cfg *config.ConfigFile) []string {
	names := visibleTaskNames(cfg)
	sort.Strings(names)
	return names
}

// CollectSelectableTasks returns the tasks a picker offers, in the order the
// taskfile declares them; a front end that lists them by name sorts them.
func CollectSelectableTasks(cfg *config.ConfigFile, scope *scope.Scope) []tui.TaskItem {
	var tasks []tui.TaskItem
	for _, name := range visibleTaskNames(cfg) {
		info := listRenderInfo(cfg.Tasks[name].Info, scope.Vars())
		tasks = append(tasks, tui.TaskItem{Name: name, Info: info})
	}
	return tasks
}

// groupIndent is how far a grouped task sits right of the group heading.
const groupIndent = 2

// taskRow is one --list/--help row: a task plus its rendered info line.
type taskRow struct {
	name string
	info string
}

// buildTaskRows returns the visible (non-internal, non-hidden) tasks in
// sorted order, alongside the longest task name — callers need that width to
// align the info column before any rendering happens.
func buildTaskRows(cfg *config.ConfigFile, scope *scope.Scope) (rows []taskRow, maxNameLen int) {
	for _, name := range sortedTaskNames(cfg) {
		info := listRenderInfo(cfg.Tasks[name].Info, scope.Vars())
		rows = append(rows, taskRow{name, info})
		if width := lipgloss.Width(name); width > maxNameLen {
			maxNameLen = width
		}
	}
	return rows, maxNameLen
}

// ListTasks prints the visible tasks grouped by the part of their name before
// the first colon; tasks without a colon come last, ungrouped.
func ListTasks(cfg *config.ConfigFile, scope *scope.Scope, out io.Writer) error {
	return listTasks(cfg, scope, out, "")
}

// listTasks is ListTasks with every line indented, for --help's Tasks section.
func listTasks(cfg *config.ConfigFile, scope *scope.Scope, out io.Writer, indent string) error {
	rows, maxTaskLen := buildTaskRows(cfg, scope)

	if len(rows) == 0 {
		fmt.Fprintln(out, "No tasks found. To get started, create tasks in a hobnob.yml file.")
		fmt.Fprintln(out, "See the guide at: "+GuideURL)
		return nil
	}

	groups := GroupByPrefix(rows, func(row taskRow) string { return row.name })
	termWidth := listTermWidth()
	heading := tui.SBold

	named := groups
	var ungrouped []taskRow
	if last := len(groups) - 1; groups[last].Name == "" {
		named, ungrouped = groups[:last], groups[last].Items
	}

	wroteBlock := false
	for _, group := range named {
		if wroteBlock {
			fmt.Fprintln(out)
		}
		wroteBlock = true
		fmt.Fprintln(out, indent+heading.Render(group.Name))
		for _, row := range group.Items {
			printListRow(out, indent+strings.Repeat(" ", groupIndent), row, maxTaskLen, termWidth, tui.TaskStyle(group.Name))
		}
	}
	if len(ungrouped) > 0 && wroteBlock {
		fmt.Fprintln(out)
	}
	ungroupedWidth := maxTaskLen
	if len(named) > 0 {
		ungroupedWidth += groupIndent
	}
	for _, row := range ungrouped {
		printListRow(out, indent, row, ungroupedWidth, termWidth, tui.TaskStyle(row.name))
	}
	return nil
}

// TaskGroup is the items whose task names share the part before their first
// colon. The group of tasks without a colon has an empty Name.
type TaskGroup[T any] struct {
	Name  string
	Items []T
}

// GroupByPrefix splits items by the part of their task name before the first
// colon, the rule --list and the browser picker share. Groups come in the
// order of their first item, items keep their order inside a group, and the
// items without a colon form one last group with an empty name.
func GroupByPrefix[T any](items []T, name func(T) string) []TaskGroup[T] {
	var groups []TaskGroup[T]
	var ungrouped []T
	index := map[string]int{}
	for _, item := range items {
		group, _, grouped := strings.Cut(name(item), ":")
		if !grouped || group == "" {
			ungrouped = append(ungrouped, item)
			continue
		}
		at, seen := index[group]
		if !seen {
			at = len(groups)
			index[group] = at
			groups = append(groups, TaskGroup[T]{Name: group})
		}
		groups[at].Items = append(groups[at].Items, item)
	}
	if len(ungrouped) > 0 {
		groups = append(groups, TaskGroup[T]{Items: ungrouped})
	}
	return groups
}

// printListRow writes one "<indent><name><pad>  <info>" row to out in nameStyle,
// word-wrapping the grey info to fit termWidth and indenting continuation
// lines under the info column.
func printListRow(out io.Writer, indent string, row taskRow, nameWidth, termWidth int, nameStyle lipgloss.Style) {
	name := nameStyle.Render(row.name)
	if row.info == "" {
		fmt.Fprintf(out, "%s%s\n", indent, name)
		return
	}
	pad := strings.Repeat(" ", nameWidth-lipgloss.Width(row.name))
	infoCol := lipgloss.Width(indent) + nameWidth + 2
	continuation := strings.Repeat(" ", infoCol)
	infoLines := listWordWrap(row.info, termWidth-infoCol)
	fmt.Fprintf(out, "%s%s%s  %s\n", indent, name, pad, tui.SInfo.Render(infoLines[0]))
	for _, cont := range infoLines[1:] {
		fmt.Fprintf(out, "%s%s\n", continuation, tui.SInfo.Render(cont))
	}
}

func listRenderInfo(tmpl string, scope map[string]value.Value) string {
	if tmpl == "" {
		return ""
	}
	rendered, err := eval.EvalTemplate(tmpl, scope)
	// At --list time, runtime vars aren't in scope yet, so any {{.VAR}} ref
	// produces <no value>. Hiding the info line is better than showing that.
	if err != nil || strings.Contains(rendered, "<no value>") {
		return ""
	}
	return rendered
}

func listTermWidth() int {
	if w, _, err := cterm.GetSize(os.Stdout.Fd()); err == nil && w > 0 {
		return w
	}
	return 80
}

func listWordWrap(text string, width int) []string {
	if width <= 0 {
		width = 40
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return []string{""}
	}
	var lines []string
	line := words[0]
	for _, word := range words[1:] {
		if lipgloss.Width(line)+1+lipgloss.Width(word) <= width {
			line += " " + word
		} else {
			lines = append(lines, line)
			line = word
		}
	}
	return append(lines, line)
}
