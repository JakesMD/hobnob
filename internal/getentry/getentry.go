// Package getentry judges one get: entry: it turns the entry and its scope
// into the question a front end asks, and rules on a value from any source.
// Typed answers are judged by the question itself; preset and default values
// by the Judge, through the same ask.Question rules, so a refusal reads the
// same whatever the source. See docs/guide/prompts.md.
package getentry

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/config"
	"github.com/jakesmd/hobnob/internal/eval"
	"github.com/jakesmd/hobnob/internal/glob"
	"github.com/jakesmd/hobnob/internal/value"
)

// Scope is what the judge reads of the scope an entry is asked in; a
// *scope.Scope is one.
type Scope interface {
	Vars() map[string]value.Value
	Mask(text string) string
	InvocationDir() string
	FromInvocation(varName string) bool
}

// Judge is the judge of one get: entry.
type Judge struct {
	ctx   context.Context
	entry config.GetEntry
	scope Scope
	// dir is the absolute folder of the asking task, for relative paths.
	dir       string
	noPrompts bool
}

// New is the judge of entry as seen from scope, in a task whose folder is
// dir. noPrompts says the run shows no prompts.
func New(ctx context.Context, entry config.GetEntry, scope Scope, dir string, noPrompts bool) Judge {
	return Judge{ctx: ctx, entry: entry, scope: scope, dir: dir, noPrompts: noPrompts}
}

// Question is the entry's prompt. unasked reports an
// optional closed menu with nothing to offer, which takes no answer.
func (j Judge) Question() (question ask.Question, unasked bool, err error) {
	entry, vars := j.entry, j.scope.Vars()
	info, err := eval.EvalTemplate(entry.Info, vars)
	if err != nil {
		return ask.Question{}, false, fmt.Errorf("get %s info: %w", entry.VarName, err)
	}

	question = ask.Question{
		VarName: entry.VarName, Info: info,
		Multi: entry.Multi, Secret: entry.Secret, Optional: entry.Optional,
	}
	if entry.IsPath() {
		question.Layout = ask.LayoutPicker
		question, err = j.pathQuestion(question)
		return question, false, err
	}

	defaultVal := ""
	var defaults []string
	if !entry.DefaultTmpl.IsZero() {
		defaultVal, err = entry.DefaultTmpl.Text(vars)
		if err != nil {
			return ask.Question{}, false, fmt.Errorf("get %s default: %w", entry.VarName, err)
		}
		if entry.Multi {
			val, err := j.defaultValue()
			if err != nil {
				return ask.Question{}, false, err
			}
			defaults = defaultEntries(val)
		}
	}

	matcher, patterns, err := resolveMatch(entry, vars)
	if err != nil {
		return ask.Question{}, false, err
	}

	switch {
	case entry.HasOptions():
		options, hintTemplates, unasked, err := j.offered(matcher, patterns)
		if unasked || err != nil {
			return ask.Question{}, unasked, err
		}
		question.Options = options
		if question.Hints, err = j.renderHints(hintTemplates); err != nil {
			return ask.Question{}, false, fmt.Errorf("get %s options: %w", entry.VarName, err)
		}
		question.Freeform = entry.IsFreeform()
		if question.Freeform {
			defaultVal = ask.Trim(defaultVal, entry.Secret)
			defaults = ask.Entries(defaults, entry.Secret)
		}
		question.Layout = layoutOf(question)
		question.Start = menuStart(question, defaultVal, defaults)
	case entry.Multi:
		question.Layout = ask.LayoutMultiText
		question.Start.Entries = ask.Entries(defaults, entry.Secret)
	default:
		question.Layout = ask.LayoutTextBox
		question.Start.Text = ask.Trim(defaultVal, entry.Secret)
	}
	j.setRules(&question, matcher, patterns)
	return question, false, nil
}

// setRules gives question its match: and check: rules. An entry that takes
// typed text is judged by match: too: each typed entry of a multi list, or
// the one answer of any other. A closed menu's options are filtered already.
func (j Judge) setRules(question *ask.Question, matcher glob.Matcher, patterns string) {
	typed := j.entry.TakesText() && !matcher.Empty()
	if j.entry.Multi {
		if typed {
			question.Match = matcher.Text
			question.MatchDesc = matchDesc(patterns)
		}
		j.setCheck(question)
		return
	}
	if !typed {
		j.setCheck(question)
		return
	}
	var parts []string
	if j.entry.Check != "" {
		parts = append(parts, j.entry.Check)
	}
	question.Check = j.check(matcher)
	question.MatchCheck = matches(matcher)
	question.CheckDesc = strings.Join(append(parts, matchDesc(patterns)), "; ")
}

// setCheck gives question the entry's check: alone.
func (j Judge) setCheck(question *ask.Question) {
	if j.entry.Check != "" {
		question.Check = j.check(glob.Matcher{})
		question.CheckDesc = j.entry.Check
	}
}

func matchDesc(patterns string) string { return "must match " + patterns }

// matches is matcher as a check of a whole answer.
func matches(matcher glob.Matcher) func(value.Value) (bool, error) {
	return func(candidate value.Value) (bool, error) { return matcher.Text(candidate.String()), nil }
}

// check is a question's Check: match: on the text of a candidate, then
// check: with the candidate as the variable.
func (j Judge) check(matcher glob.Matcher) func(value.Value) (bool, error) {
	vars := j.scope.Vars()
	return func(candidate value.Value) (bool, error) {
		if !matcher.Empty() && !matcher.Text(candidate.String()) {
			return false, nil
		}
		if j.entry.Check == "" {
			return true, nil
		}
		return eval.EvalCheckWithOverride(j.ctx, j.entry.Check, vars, j.entry.VarName, candidate)
	}
}

// options is the entry's whole options: list, before match:.
func (j Judge) options() ([]string, error) {
	return eval.ResolveItemStrings(j.entry.FromList, j.entry.FromTmpl.Value, j.scope.Vars(), "get "+j.entry.VarName)
}

// offered is the options a menu shows: its list, less what match: excludes,
// and the info template of each one that has one, by name. A closed menu with
// nothing to offer takes no answer, not even a default: an optional entry is
// unasked and a required one fails.
func (j Judge) offered(matcher glob.Matcher, patterns string) (items []string, hintTemplates map[string]string, unasked bool, err error) {
	all, err := j.options()
	if err != nil {
		return nil, nil, false, err
	}
	for i, name := range all {
		if !matcher.Empty() && !matcher.Text(name) {
			continue
		}
		items = append(items, name)
		if i < len(j.entry.FromHints) && j.entry.FromHints[i] != "" {
			if hintTemplates == nil {
				hintTemplates = map[string]string{}
			}
			hintTemplates[name] = j.entry.FromHints[i]
		}
	}
	switch {
	case len(items) > 0 || j.entry.IsFreeform():
		return items, hintTemplates, false, nil
	case j.entry.Optional:
		return nil, nil, true, nil
	}
	err = fmt.Errorf("no options to choose from")
	if len(all) > 0 {
		err = fmt.Errorf("no options match %s", patterns)
	}
	if j.noPrompts {
		err = fmt.Errorf("%s%w", noInput, err)
	}
	return nil, nil, false, err
}

// renderHints renders each info template as it opens the prompt, with
// secrets masked as in say:.
func (j Judge) renderHints(templates map[string]string) (map[string]string, error) {
	var hints map[string]string
	for name, tmpl := range templates {
		text, err := eval.EvalTemplate(tmpl, j.scope.Vars())
		if err != nil {
			return nil, fmt.Errorf("hint of %q: %w", name, err)
		}
		if hints == nil {
			hints = map[string]string{}
		}
		hints[name] = j.scope.Mask(text)
	}
	return hints, nil
}

// resolveMatch renders entry's match: patterns and compiles them. patterns is
// their text, for error messages.
func resolveMatch(entry config.GetEntry, vars map[string]value.Value) (glob.Matcher, string, error) {
	ctxName := "get " + entry.VarName + " match"
	patterns, err := eval.ResolveItemStrings(entry.MatchList, entry.MatchTmpl.Value, vars, ctxName)
	if err != nil {
		return glob.Matcher{}, "", err
	}
	matcher, err := glob.New(patterns)
	if err != nil {
		return glob.Matcher{}, "", fmt.Errorf("%s: %w", ctxName, err)
	}
	return matcher, strings.Join(patterns, ", "), nil
}

// layoutOf names the layout of a question whose entry has options:, by what
// is left of them after match:. A freeform menu with none left is no menu.
func layoutOf(q ask.Question) ask.Layout {
	switch {
	case q.IsMenu() && !q.Freeform:
		return ask.LayoutClosedMenu
	case q.IsMenu() && q.Multi:
		return ask.LayoutFreeformMulti
	case q.IsMenu():
		return ask.LayoutFreeformSingle
	case q.Multi:
		return ask.LayoutMultiText
	}
	return ask.LayoutTextBox
}

// menuStart is where a question whose entry has options: opens, given a
// freeform one's defaults already trimmed. A default naming an option picks
// it. On a freeform question any other default is typed: an entry under
// multi:, else the text on the typing row. A single choice with neither picks
// the first option.
func menuStart(q ask.Question, defaultVal string, defaults []string) ask.Start {
	start := ask.Start{Picks: menuPicks(q.Options, q.Multi, defaultVal, defaults)}
	switch {
	case q.Freeform && q.Multi:
		start.Entries = typedDefaults(q.Options, defaults)
	case q.Freeform && len(start.Picks) == 0:
		start.Text = defaultVal
		start.OnText = q.Layout == ask.LayoutFreeformSingle && defaultVal != ""
	}
	if !q.Multi && q.IsMenu() && len(start.Picks) == 0 && !start.OnText {
		start.Picks = q.Options[:1]
	}
	return start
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
