package getentry

import (
	"errors"
	"fmt"
	"slices"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/value"
)

// noInput leads a refusal that happens only because prompts are off.
const noInput = "--no-input: "

// Preset rules on a value that is already set, by a command-line argument or
// a higher layer. Under multi: the accepted value is it read as a list.
func (j Judge) Preset(val value.Value) (ask.Verdict, error) {
	if j.entry.Multi {
		list, refusal := j.List(val)
		if refusal != "" {
			return ask.Verdict{Refusal: refusal}, nil
		}
		val = list
	}
	refusal, notAnOption, err := j.rule(val)
	if err != nil || refusal == "" {
		return ask.Verdict{Value: val}, err
	}
	if notAnOption {
		refusal = noInput + refusal
	}
	return ask.Verdict{Refusal: refusal}, nil
}

// Default rules on a text or menu entry's answer when prompts are off: its
// default:, or none.
func (j Judge) Default() (ask.Verdict, error) {
	val := value.Str("")
	if !j.entry.DefaultTmpl.IsZero() {
		var err error
		if val, err = j.DefaultValue(); err != nil {
			return ask.Verdict{}, err
		}
	} else if !j.entry.DefaultWritten {
		return j.Unanswered(), nil
	}
	var offered []string
	if j.entry.HasOptions() {
		matcher, patterns, err := ResolveMatch(j.entry, j.scope.Vars())
		if err != nil {
			return ask.Verdict{}, err
		}
		var unasked bool
		if offered, _, unasked, err = j.offered(matcher, patterns); err != nil {
			return ask.Verdict{}, err
		}
		if unasked {
			return j.noAnswer(), nil
		}
	}
	if !j.entry.Multi && j.entry.TakesText() && val.Kind() == value.KindString {
		val = value.Str(ask.Trim(val.String(), j.entry.Secret))
	}
	if j.entry.Multi {
		var err error
		if val, err = j.defaultList(val); err != nil {
			return ask.Verdict{}, err
		}
	}
	if val.IsEmpty() || emptyList(val) {
		return j.blank(offered), nil
	}
	refusal, _, err := j.rule(val)
	if err != nil || refusal == "" {
		return ask.Verdict{Value: val}, err
	}
	return ask.Verdict{Refusal: noInput + refusal}, nil
}

// Unanswered rules on an entry that has nothing to answer it with while
// prompts are off.
func (j Judge) Unanswered() ask.Verdict {
	if j.entry.Optional {
		return j.noAnswer()
	}
	name := j.entry.VarName
	return ask.Verdict{Refusal: fmt.Sprintf("%s%s requires input; pass %s=VALUE on the command line (run 'hobnob --help' for details)", noInput, name, name)}
}

// noAnswer is the verdict that leaves an optional entry empty. There is no
// answer for match: or check: to judge.
func (j Judge) noAnswer() ask.Verdict {
	return ask.Question{Multi: j.entry.Multi, Optional: true}.Judge(ask.Answer{})
}

// blank rules on a blank default:, which is no default: the prompt takes no
// answer from it either, and refuses it as Continue would.
func (j Judge) blank(offered []string) ask.Verdict {
	verdict := ask.Question{
		Options: offered, Freeform: j.entry.IsFreeform(),
		Multi: j.entry.Multi, Secret: j.entry.Secret, Optional: j.entry.Optional,
	}.Judge(ask.Answer{})
	if verdict.Refusal != "" {
		verdict.Refusal = noInput + verdict.Refusal
	}
	return verdict
}

// rule judges a set value: membership of a closed menu's options when prompts
// are off, then match: and check:. notAnOption says the first refused it.
func (j Judge) rule(val value.Value) (refusal string, notAnOption bool, err error) {
	if j.noPrompts {
		if refusal, err = j.menuValueMustBeAnOption(val); err != nil || refusal != "" {
			return refusal, true, err
		}
	}
	if j.entry.Optional && val.IsEmpty() {
		return "", false, nil
	}
	question := ask.Question{Multi: j.entry.Multi, Secret: j.entry.Secret}
	if j.entry.IsPath() { // match: is one of the path rules
		j.SetCheck(&question)
		return question.Rule(val), false, nil
	}
	matcher, patterns, err := ResolveMatch(j.entry, j.scope.Vars())
	if err != nil {
		return "", false, err
	}
	// A prompt never offers what a closed menu's match: excludes, so it has no
	// rule for it: a set value is held to one here.
	if !j.entry.TakesText() && !matcher.Empty() {
		if j.entry.Multi {
			question.Match = matcher.Text
			question.MatchDesc = matchDesc(patterns)
		} else {
			matching := ask.Question{Check: func(v value.Value) (bool, error) { return matcher.Text(v.String()), nil }, CheckDesc: matchDesc(patterns)}
			if refusal = matching.Rule(val); refusal != "" {
				return refusal, false, nil
			}
		}
	}
	j.setRules(&question, matcher, patterns)
	return question.Rule(val), false, nil
}

// menuValueMustBeAnOption is the one rule that differs between sources: with
// prompts off, a closed menu's value must be one of its options.
func (j Judge) menuValueMustBeAnOption(val value.Value) (refusal string, err error) {
	if j.entry.TakesText() {
		return "", nil
	}
	options, err := j.options()
	if err != nil {
		return "", err
	}
	chosen := []any{val.String()}
	if j.entry.Multi {
		chosen, _ = val.Any().([]any)
	}
	for _, item := range chosen {
		if text := value.Of(item).String(); !slices.Contains(options, text) {
			return ask.NotAnOption(text, j.entry.Secret), nil
		}
	}
	return "", nil
}

// List reads a multi: value that nobody picked at a prompt as a list. Text
// must parse strictly as a JSON list: env files and the shell's environment
// only give text, and multi: already declares a list, so this is no guess.
// Any other value is refused rather than quietly becoming a list of one.
func (j Judge) List(val value.Value) (list value.Value, refusal string) {
	if list, ok := listOf(val); ok {
		return list, ""
	}
	name := j.entry.VarName
	return value.Value{}, fmt.Sprintf("multi: %s must be a JSON list, like %s='[\"a\",\"b\"]', got %s", name, name, ask.Masked(val.String(), j.entry.Secret))
}

// DefaultValue renders the default:. Under multi: it can't be a map, which a
// reference only shows once rendered.
func (j Judge) DefaultValue() (value.Value, error) {
	val, err := j.entry.DefaultTmpl.Value(j.scope.Vars())
	if err != nil {
		return value.Value{}, fmt.Errorf("get %s default: %w", j.entry.VarName, err)
	}
	if j.entry.Multi && val.Kind() == value.KindObject {
		return value.Value{}, errors.New("default: can't be a map")
	}
	return val, nil
}

// DefaultEntries reads a multi: default the way an author may write it (a
// list, empty, JSON list text, or one entry) as text entries, none twice.
func DefaultEntries(val value.Value) []string {
	list, ok := listOf(val)
	if !ok {
		list = value.Of([]any{val.Any()})
	}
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

// defaultList is a menu's or multi text's default as a prompt would answer
// it: the options' own order with any other entries after them.
func (j Judge) defaultList(val value.Value) (value.Value, error) {
	entries := DefaultEntries(val)
	if j.entry.TakesText() {
		entries = ask.Entries(entries, j.entry.Secret)
	}
	var ordered []string
	if j.entry.HasOptions() {
		options, err := j.options()
		if err != nil {
			return value.Value{}, err
		}
		for _, option := range options {
			if slices.Contains(entries, option) && !slices.Contains(ordered, option) {
				ordered = append(ordered, option)
			}
		}
	}
	for _, entry := range entries {
		if !slices.Contains(ordered, entry) {
			ordered = append(ordered, entry)
		}
	}
	list := make([]any, len(ordered))
	for i, entry := range ordered {
		list[i] = entry
	}
	return value.Of(list), nil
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

func emptyList(val value.Value) bool {
	items, ok := val.Any().([]any)
	return ok && len(items) == 0
}
