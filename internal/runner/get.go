package runner

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/config"
	"github.com/jakesmd/hobnob/internal/eval"
	"github.com/jakesmd/hobnob/internal/glob"
	"github.com/jakesmd/hobnob/internal/scope"
	"github.com/jakesmd/hobnob/internal/tui"
	"github.com/jakesmd/hobnob/internal/value"
)

func execGet(execState execCtx, step config.Step, scope *scope.Scope) error {
	for _, getEntry := range step.GetEntries {
		if err := execGetEntry(execState, getEntry, scope); err != nil {
			if errors.Is(err, ErrInterrupted) || tui.IsInterrupted(err) {
				return err
			}
			return fmt.Errorf("get %s: %w", getEntry.VarName, err)
		}
	}
	return nil
}

func execGetEntry(execState execCtx, getEntry config.GetEntry, scope *scope.Scope) error {
	if existing, exists := scope.Vars()[getEntry.VarName]; exists {
		return acceptAnswer(execState, getEntry, scope, existing, scope.FromInvocation(getEntry.VarName))
	}
	if execState.noPrompts {
		return getFromNoPrompts(execState, getEntry, scope)
	}
	if getEntry.IsPath() {
		return getPathInteractive(execState, getEntry, scope)
	}
	return getInteractive(execState, getEntry, scope)
}

func getFromNoPrompts(execState execCtx, getEntry config.GetEntry, scope *scope.Scope) error {
	if getEntry.DefaultTmpl.IsZero() {
		if getEntry.Optional {
			setNoAnswer(execState, getEntry, scope)
			return nil
		}
		return noInputRequired(getEntry)
	}
	val, err := defaultValue(getEntry, scope.Vars())
	if err != nil {
		return err
	}
	if getEntry.HasOptions() {
		matcher, patterns, err := resolveMatch(getEntry, scope.Vars())
		if err != nil {
			return err
		}
		if _, _, settled, err := menuOptions(execState, getEntry, scope, matcher, patterns); settled || err != nil {
			return err
		}
	}
	if takesTypedText(getEntry) && val.Kind() == value.KindString {
		val = value.Str(ask.Trim(val.String(), getEntry.Secret))
	}
	if getEntry.Multi {
		entries, err := defaultEntries(getEntry, val, scope.Vars(), execState.dir)
		if err != nil {
			return err
		}
		val = value.Of(anyStrings(entries))
	}
	if val.IsEmpty() || emptyList(val) {
		// A blank default is no default: the prompt takes no answer from it either.
		if getEntry.Optional {
			setNoAnswer(execState, getEntry, scope)
			return nil
		}
		return noInputRequired(getEntry)
	}
	if isDirDefault(getEntry, val, execState.dir) {
		// A directory only says where a picker would start: with prompts
		// off there's no default.
		if getEntry.Optional {
			setNoAnswer(execState, getEntry, scope)
			return nil
		}
		return fmt.Errorf("--no-input: %s requires input; its default is a directory and %s needs a file; pass %s=VALUE on the command line (run 'hobnob --help' for details)", getEntry.VarName, getEntry.VarName, getEntry.VarName)
	}
	if err := takeAnswer(execState, getEntry, scope, val, false); err != nil {
		return err
	}
	logVar(execState, getEntry, scope, "default")
	return nil
}

func noInputRequired(getEntry config.GetEntry) error {
	return fmt.Errorf("--no-input: %s requires input; pass %s=VALUE on the command line (run 'hobnob --help' for details)", getEntry.VarName, getEntry.VarName)
}

// takesTypedText reports whether the entry's answer is one typed text: a text
// box, or a freeform menu.
func takesTypedText(getEntry config.GetEntry) bool {
	return getEntry.TakesText() && !getEntry.Multi && !getEntry.IsPath()
}

// acceptAnswer takes an answer nobody typed at a prompt (a value already in
// scope, a default, or no answer to an optional entry), sets it and
// validates it. Setting a value already in scope claims it, so a later
// module vars: default can't swap it out from under the task. fromInvocation
// says val came from the command line or the shell, which decides what a
// relative path in it is relative to; it also puts the note on the variable
// line saying where the value came from.
func acceptAnswer(execState execCtx, getEntry config.GetEntry, scope *scope.Scope, val value.Value, fromInvocation bool) error {
	source := ""
	if fromInvocation {
		source = getSource(scope, getEntry.VarName)
	}
	if err := takeAnswer(execState, getEntry, scope, val, fromInvocation); err != nil {
		return err
	}
	logVar(execState, getEntry, scope, source)
	return nil
}

func takeAnswer(execState execCtx, getEntry config.GetEntry, scope *scope.Scope, val value.Value, fromInvocation bool) error {
	if getEntry.Multi {
		list, err := multiList(getEntry.VarName, val, getEntry.Secret)
		if err != nil {
			return err
		}
		val = list
	}
	if getEntry.IsPath() {
		base := execState.dir
		if fromInvocation {
			base = scope.InvocationDir()
		}
		return acceptPath(execState, getEntry, scope, val, base)
	}
	scope.Set(getEntry.VarName, val, getEntry.Secret)
	if getEntry.Optional && val.IsEmpty() {
		return nil
	}
	return validateGetValue(execState, getEntry, scope.Vars())
}

func getInteractive(execState execCtx, getEntry config.GetEntry, scope *scope.Scope) error {
	info, err := eval.EvalTemplate(getEntry.Info, scope.Vars())
	if err != nil {
		return fmt.Errorf("get %s info: %w", getEntry.VarName, err)
	}

	defaultVal := ""
	var defaults []string
	if !getEntry.DefaultTmpl.IsZero() {
		defaultVal, err = getEntry.DefaultTmpl.Text(scope.Vars())
		if err != nil {
			return fmt.Errorf("get %s default: %w", getEntry.VarName, err)
		}
		if getEntry.Multi {
			if defaults, err = defaultEntriesOf(getEntry, scope.Vars()); err != nil {
				return err
			}
		}
	}

	matcher, patterns, err := resolveMatch(getEntry, scope.Vars())
	if err != nil {
		return err
	}

	question := ask.Question{
		VarName: getEntry.VarName, Info: info, Task: execState.task,
		Multi: getEntry.Multi, Secret: getEntry.Secret, Optional: getEntry.Optional,
	}
	if getEntry.HasOptions() {
		fromItems, hintTemplates, settled, err := menuOptions(execState, getEntry, scope, matcher, patterns)
		if settled || err != nil {
			return err
		}
		question.Options = fromItems
		if question.Hints, err = renderHints(hintTemplates, scope); err != nil {
			return fmt.Errorf("get %s options: %w", getEntry.VarName, err)
		}
		question.Freeform = getEntry.IsFreeform()
		if question.Freeform {
			defaultVal = ask.Trim(defaultVal, getEntry.Secret)
			defaults = ask.Entries(defaults, getEntry.Secret)
		}
		question.Picks = menuPicks(fromItems, getEntry.Multi, defaultVal, defaults)
		switch {
		case question.Freeform && getEntry.Multi:
			question.Entries = typedDefaults(fromItems, defaults)
		case question.Freeform:
			question.Picks, question.Default = freeformStart(question.Picks, defaultVal)
		}
		switch {
		case getEntry.Multi:
			setEntryRules(&question, getEntry, execState.ctx, scope.Vars(), matcher, patterns, question.Freeform)
		case question.Freeform && (getEntry.Check != "" || !matcher.Empty()):
			question.Check = checkCandidate(execState.ctx, getEntry, scope.Vars(), matcher)
			question.CheckDesc = validatorDesc(getEntry, matcher, patterns)
		case getEntry.Check != "":
			question.Check = checkCandidate(execState.ctx, getEntry, scope.Vars(), glob.Matcher{})
			question.CheckDesc = getEntry.Check
		}
	} else if getEntry.Multi {
		question.Entries = ask.Entries(defaults, getEntry.Secret)
		setEntryRules(&question, getEntry, execState.ctx, scope.Vars(), matcher, patterns, true)
	} else {
		question.Default = ask.Trim(defaultVal, getEntry.Secret)
		if getEntry.Check != "" || !matcher.Empty() {
			question.Check = checkCandidate(execState.ctx, getEntry, scope.Vars(), matcher)
			question.CheckDesc = validatorDesc(getEntry, matcher, patterns)
		}
	}
	resume := execState.log.Pause()
	val, err := execState.prompts.Ask(execState.ctx, question)
	resume()
	if err != nil {
		return wrapPromptErr("get "+getEntry.VarName, err)
	}

	scope.Set(getEntry.VarName, val, getEntry.Secret)
	logVar(execState, getEntry, scope, "")
	return nil
}

// setEntryRules gives a multi question its rules: check: on the whole list
// and, where typed entries are allowed, match: on each of them.
func setEntryRules(question *ask.Question, getEntry config.GetEntry, ctx context.Context, vars map[string]value.Value, matcher glob.Matcher, patterns string, typed bool) {
	if typed && !matcher.Empty() {
		question.Match = matcher.Text
		question.MatchDesc = "must match " + patterns
	}
	if getEntry.Check != "" {
		question.Check = checkCandidate(ctx, getEntry, vars, glob.Matcher{})
		question.CheckDesc = getEntry.Check
	}
}

// menuOptions is offeredOptions for a menu about to be answered. A closed one
// with nothing to offer takes no answer, not even a default: an optional entry
// is set empty, which settled reports, and a required one fails.
func menuOptions(execState execCtx, getEntry config.GetEntry, scope *scope.Scope, matcher glob.Matcher, patterns string) (items []string, hintTemplates map[string]string, settled bool, err error) {
	items, hintTemplates, noneOffered, err := offeredOptions(getEntry, scope.Vars(), matcher, patterns)
	if err != nil || len(items) > 0 || getEntry.IsFreeform() {
		return items, hintTemplates, false, err
	}
	if !getEntry.Optional {
		if execState.noPrompts {
			noneOffered = fmt.Errorf("--no-input: %w", noneOffered)
		}
		return nil, nil, false, noneOffered
	}
	setNoAnswer(execState, getEntry, scope)
	return nil, nil, true, nil
}

// setNoAnswer leaves an optional entry empty. There is no answer for match:
// or check: to judge.
func setNoAnswer(execState execCtx, getEntry config.GetEntry, scope *scope.Scope) {
	var empty value.Value
	if getEntry.Multi {
		empty = value.Of([]any{})
	}
	scope.Set(getEntry.VarName, empty, getEntry.Secret)
	logVar(execState, getEntry, scope, "")
}

// offeredOptions is the options a menu shows: its list, less what match:
// excludes, and the info template of each one that has one, by name. When
// that leaves no options, noneOffered says why.
func offeredOptions(getEntry config.GetEntry, vars map[string]value.Value, matcher glob.Matcher, patterns string) (items []string, hintTemplates map[string]string, noneOffered, err error) {
	all, err := eval.ResolveItemStrings(getEntry.FromList, getEntry.FromTmpl.Value, vars, "get "+getEntry.VarName)
	if err != nil {
		return nil, nil, nil, err
	}
	noneOffered = fmt.Errorf("get %s: no options to choose from", getEntry.VarName)
	if len(all) > 0 {
		items = filterMatching(all, matcher)
		noneOffered = fmt.Errorf("get %s: no options match %s", getEntry.VarName, patterns)
	}
	for i, name := range all {
		if i < len(getEntry.FromHints) && getEntry.FromHints[i] != "" && slices.Contains(items, name) {
			if hintTemplates == nil {
				hintTemplates = map[string]string{}
			}
			hintTemplates[name] = getEntry.FromHints[i]
		}
	}
	return items, hintTemplates, noneOffered, nil
}

// renderHints renders each info template as it opens the prompt, with
// secrets masked as in say:.
func renderHints(templates map[string]string, scope *scope.Scope) (map[string]string, error) {
	var hints map[string]string
	for name, tmpl := range templates {
		text, err := eval.EvalTemplate(tmpl, scope.Vars())
		if err != nil {
			return nil, fmt.Errorf("hint of %q: %w", name, err)
		}
		if hints == nil {
			hints = map[string]string{}
		}
		hints[name] = scope.Mask(text)
	}
	return hints, nil
}

// getSource says where a value already in scope came from, for the note on
// its variable line.
func getSource(scope *scope.Scope, name string) string {
	switch {
	case scope.FromCLI(name):
		return "from the command line"
	case scope.FromEnv(name):
		return "from the environment"
	}
	return ""
}

// logVar logs the value a get: entry ended up with, or that an optional
// entry got none.
func logVar(execState execCtx, getEntry config.GetEntry, scope *scope.Scope, source string) {
	val := scope.Vars()[getEntry.VarName]
	if getEntry.Optional && (val.IsEmpty() || emptyList(val)) {
		execState.events.VarSkipped(execState.task, getEntry.VarName)
		return
	}
	execState.events.Var(execState.task, getEntry.VarName, scope.Display(getEntry.VarName), source)
}

// resolveMatch renders getEntry's match: patterns and compiles them. patterns
// is their text, for error messages.
func resolveMatch(getEntry config.GetEntry, vars map[string]value.Value) (glob.Matcher, string, error) {
	ctxName := "get " + getEntry.VarName + " match"
	patterns, err := eval.ResolveItemStrings(getEntry.MatchList, getEntry.MatchTmpl.Value, vars, ctxName)
	if err != nil {
		return glob.Matcher{}, "", err
	}
	matcher, err := glob.New(patterns)
	if err != nil {
		return glob.Matcher{}, "", fmt.Errorf("%s: %w", ctxName, err)
	}
	return matcher, strings.Join(patterns, ", "), nil
}

func filterMatching(items []string, matcher glob.Matcher) []string {
	if matcher.Empty() {
		return items
	}
	kept := make([]string, 0, len(items))
	for _, item := range items {
		if matcher.Text(item) {
			kept = append(kept, item)
		}
	}
	return kept
}

// validatorDesc is what a refusal of a text answer says it failed: the check:
// expression, the match: patterns, or both.
func validatorDesc(getEntry config.GetEntry, matcher glob.Matcher, patterns string) string {
	var parts []string
	if getEntry.Check != "" {
		parts = append(parts, getEntry.Check)
	}
	if !matcher.Empty() {
		parts = append(parts, "must match "+patterns)
	}
	return strings.Join(parts, "; ")
}

// checkCandidate is the question's Check: match: on the text of a candidate
// (a menu's options are filtered by it already, so it passes the empty
// matcher), then check: with the candidate as the variable.
func checkCandidate(ctx context.Context, getEntry config.GetEntry, vars map[string]value.Value, matcher glob.Matcher) func(value.Value) (bool, error) {
	return func(candidate value.Value) (bool, error) {
		if !matcher.Empty() && !matcher.Text(candidate.String()) {
			return false, nil
		}
		if getEntry.Check == "" {
			return true, nil
		}
		return eval.EvalCheckWithOverride(ctx, getEntry.Check, vars, getEntry.VarName, candidate)
	}
}

// menuPicks is the options a menu starts ticked or chosen: under multi the
// options among defaults, otherwise the one option defaultVal names. Anything
// that isn't an option is dropped.
func menuPicks(items []string, multi bool, defaultVal string, defaults []string) []string {
	wanted := defaults
	if !multi {
		wanted = []string{defaultVal}
	}
	var picks []string
	for _, item := range items {
		if item != "" && slices.Contains(wanted, item) {
			picks = append(picks, item)
		}
	}
	if !multi && len(picks) > 1 {
		picks = picks[:1]
	}
	return picks
}

// freeformStart is where a freeform menu opens, given its default already
// trimmed: a default naming an option picked it, and any other default is
// text on the typing row.
func freeformStart(picks []string, defaultVal string) (start []string, typed string) {
	if len(picks) > 0 {
		return picks, ""
	}
	return nil, defaultVal
}

// typedDefaults is the entries of a multi default, already counted by
// ask.Entries, that aren't options: the typed entries a prompt starts with.
func typedDefaults(options, defaults []string) []string {
	var typed []string
	for _, entry := range defaults {
		if !slices.Contains(options, entry) {
			typed = append(typed, entry)
		}
	}
	return typed
}

// validateGetValue validates check and (in noPrompts mode) options for a var already in scope.
func validateGetValue(execState execCtx, getEntry config.GetEntry, vars map[string]value.Value) error {
	if execState.noPrompts && !getEntry.TakesText() {
		items, err := eval.ResolveItemStrings(getEntry.FromList, getEntry.FromTmpl.Value, vars, "get "+getEntry.VarName)
		if err != nil {
			return err
		}
		optSet := make(map[string]bool, len(items))
		for _, opt := range items {
			optSet[opt] = true
		}
		if getEntry.Multi {
			selected, _ := vars[getEntry.VarName].Any().([]any) // a list after multiList
			for _, sel := range selected {
				sel := value.Of(sel).String()
				if !optSet[sel] {
					return fmt.Errorf("--no-input: %s value %s not in options", getEntry.VarName, ask.Masked(sel, getEntry.Secret))
				}
			}
		} else {
			val := vars[getEntry.VarName].String()
			if !optSet[val] {
				return fmt.Errorf("--no-input: %s value %s not in options", getEntry.VarName, ask.Masked(val, getEntry.Secret))
			}
		}
	}
	if getEntry.Optional && vars[getEntry.VarName].IsEmpty() {
		return nil
	}
	if !getEntry.IsPath() { // a path's match: ran with its other checks
		if err := validateMatch(getEntry, vars); err != nil {
			return err
		}
	}
	if getEntry.Check != "" {
		ok, err := eval.EvalCondition(execState.ctx, getEntry.Check, vars, "")
		if err != nil {
			return fmt.Errorf("get %s check: %w", getEntry.VarName, err)
		}
		if !ok {
			return fmt.Errorf("get %s: validation failed: %s", getEntry.VarName, getEntry.Check)
		}
	}
	return nil
}

// validateMatch checks a value nobody typed at a prompt against match:, each
// item on its own under multi:.
func validateMatch(getEntry config.GetEntry, vars map[string]value.Value) error {
	matcher, patterns, err := resolveMatch(getEntry, vars)
	if err != nil || matcher.Empty() {
		return err
	}
	items := []string{vars[getEntry.VarName].String()}
	if getEntry.Multi {
		items = items[:0]
		selected, _ := vars[getEntry.VarName].Any().([]any) // a list after multiList
		for _, sel := range selected {
			items = append(items, value.Of(sel).String())
		}
	}
	for _, item := range items {
		if !matcher.Text(item) {
			return fmt.Errorf("get %s: %s doesn't match %s", getEntry.VarName, ask.Masked(item, getEntry.Secret), patterns)
		}
	}
	return nil
}

// listOf reads v as a list when it can be one without guessing: a list as
// is, empty as no entries, and text that is a JSON list as that list.
func listOf(v value.Value) (value.Value, bool) {
	switch {
	case v.Kind() == value.KindArray:
		return v, true
	case v.IsEmpty():
		return value.Of([]any{}), true
	case v.Kind() == value.KindString:
		if parsed, err := value.Parse(v.String()); err == nil && parsed.Kind() == value.KindArray {
			return parsed, true
		}
	}
	return value.Value{}, false
}

// multiList returns a multi: answer that nobody picked at a prompt as a
// list. Text must parse strictly as a JSON list: env files and the shell's
// environment only give text, and multi: already declares a list, so this is
// no guess. Any other value is an error rather than quietly becoming a list
// of one.
func multiList(name string, v value.Value, secret bool) (value.Value, error) {
	if list, ok := listOf(v); ok {
		return list, nil
	}
	return value.Value{}, fmt.Errorf("get %s: multi: %s must be a JSON list, like %s='[\"a\",\"b\"]', got %s", name, name, name, ask.Masked(v.String(), secret))
}

// defaultList reads a multi: default the way an author may write it: as
// listOf does, and any other value as one entry. The stricter rule is for
// values that are already set (see multiList).
func defaultList(v value.Value) value.Value {
	if list, ok := listOf(v); ok {
		return list
	}
	return value.Of([]any{v.Any()})
}

func anyStrings(items []string) []any {
	out := make([]any, len(items))
	for i, item := range items {
		out[i] = item
	}
	return out
}

// defaultValue renders a default:. Under multi: it can't be a map, which a
// reference only shows once rendered.
func defaultValue(getEntry config.GetEntry, vars map[string]value.Value) (value.Value, error) {
	val, err := getEntry.DefaultTmpl.Value(vars)
	if err != nil {
		return value.Value{}, fmt.Errorf("get %s default: %w", getEntry.VarName, err)
	}
	if getEntry.Multi && val.Kind() == value.KindObject {
		return value.Value{}, errors.New("default: can't be a map")
	}
	return val, nil
}

// defaultEntriesOf is a multi: entry's default as the entries the prompt
// would start with: each as text, none twice.
func defaultEntriesOf(getEntry config.GetEntry, vars map[string]value.Value) ([]string, error) {
	val, err := defaultValue(getEntry, vars)
	if err != nil {
		return nil, err
	}
	return entriesOf(defaultList(val)), nil
}

func entriesOf(list value.Value) []string {
	var entries []string
	items, _ := list.Any().([]any)
	for _, item := range items {
		entry := value.Of(item).String()
		if !slices.Contains(entries, entry) {
			entries = append(entries, entry)
		}
	}
	return entries
}

// defaultEntries is defaultEntriesOf for prompts off, where val is the
// rendered default: a menu's entries sit in the options' own order with any
// others after them, and a path's entries are the same only once resolved.
func defaultEntries(getEntry config.GetEntry, val value.Value, vars map[string]value.Value, base string) ([]string, error) {
	entries := entriesOf(defaultList(val))
	if !getEntry.IsPath() && getEntry.TakesText() {
		entries = ask.Entries(entries, getEntry.Secret)
	}
	if getEntry.IsPath() {
		var unique []string
		var seen []string
		for _, entry := range entries {
			abs, err := ask.PathRules{}.Resolve(entry, base)
			if err != nil {
				abs = entry
			}
			if !slices.Contains(seen, abs) {
				seen = append(seen, abs)
				unique = append(unique, entry)
			}
		}
		return unique, nil
	}
	if !getEntry.HasOptions() {
		return entries, nil
	}
	options, err := eval.ResolveItemStrings(getEntry.FromList, getEntry.FromTmpl.Value, vars, "get "+getEntry.VarName)
	if err != nil {
		return nil, err
	}
	var ordered []string
	for _, option := range options {
		if slices.Contains(entries, option) && !slices.Contains(ordered, option) {
			ordered = append(ordered, option)
		}
	}
	for _, entry := range entries {
		if !slices.Contains(ordered, entry) {
			ordered = append(ordered, entry)
		}
	}
	return ordered, nil
}
