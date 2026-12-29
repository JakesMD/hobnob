// Package ask is the question a get: entry puts to a front end (the
// terminal, the page) and the judge that decides what the person's answer
// means. A front end presents the question and hands back what the person
// did; defaults, required refusal, match: and check: are applied by Judge, so
// no front end repeats them.
package ask

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jakesmd/hobnob/internal/value"
)

// Layout names the shape of a prompt. A front end decides what to show by it.
type Layout string

const (
	LayoutPicker         Layout = "picker"
	LayoutTextBox        Layout = "text-box"
	LayoutClosedMenu     Layout = "closed-menu"
	LayoutFreeformSingle Layout = "freeform-single"
	LayoutFreeformMulti  Layout = "freeform-multi"
	LayoutMultiText      Layout = "multi-text"
)

// ListsOptions reports whether the prompt is a menu: it lists options.
func (l Layout) ListsOptions() bool {
	return l == LayoutClosedMenu || l == LayoutFreeformSingle || l == LayoutFreeformMulti
}

// Start is the answer a prompt opens with, the default already resolved. A
// picker's is in its PathRules.
type Start struct {
	// Picks are the options a menu starts chosen or ticked, in option order.
	Picks []string `json:"picks,omitempty"`
	// Entries are the typed entries a multi prompt starts with, ticked, in
	// order and trimmed without duplicates already (a secret's keep their
	// exact text).
	Entries []string `json:"entries,omitempty"`
	// Text is the text a text box, or a freeform single's typing row, starts
	// filled with.
	Text string `json:"text,omitempty"`
	// OnText says a freeform single starts on Text and not on an option.
	OnText bool `json:"onText,omitempty"`
}

// Check judges a candidate answer. A refusal that isn't empty says why it
// can't stand, an error that the check couldn't run, and neither that it
// passes.
type Check func(candidate value.Value) (refusal string, err error)

// Question is one get: entry's prompt.
type Question struct {
	Layout  Layout
	Start   Start
	VarName string
	// Info is rendered already.
	Info string
	Task string
	// Options makes the question a menu: what it offers, after match:.
	Options []string
	// Hints is the info shown beside an option, by option name, rendered
	// and masked already. Options without one are absent.
	Hints map[string]string
	// Freeform lets the person answer with text that isn't an option.
	Freeform bool
	Multi    bool
	Secret   bool
	Optional bool
	// Match, when set, is match:, ruling on one answer, or on one typed entry
	// of a multi prompt; MatchDesc is what a refusal says it needed. It is
	// judged before Checks.
	Match     func(text string) bool
	MatchDesc string
	// Checks are check:, judged in order on a whole answer until one refuses.
	Checks []Check
	// Path makes the question a file or directory picker.
	Path *PathRules
}

// Answer is what the person did at the prompt.
type Answer struct {
	// Text is a text prompt's answer, or what was typed on a freeform menu.
	Text string
	// Picks are a menu's chosen options.
	Picks []string
	// Entries are a multi prompt's ticked typed entries, in the order they
	// were added.
	Entries []string
	// Untouched says the person continued without changing the starting
	// answer, which a front end that can't see it (a secret's default)
	// can't send.
	Untouched bool
}

// Verdict is the judge's ruling: Refusal keeps the prompt open and says why,
// Skipped says there is no answer (Value is then the empty one), otherwise
// Value is the accepted answer.
type Verdict struct {
	Value   value.Value
	Refusal string
	Skipped bool
}

// IsMenu reports whether q offers options.
func (q Question) IsMenu() bool { return len(q.Options) > 0 }

// TakesText reports whether the person may type an answer: a text prompt, or
// a freeform menu.
func (q Question) TakesText() bool { return !q.IsMenu() || q.Freeform }

// Judge rules on an answer.
func (q Question) Judge(answer Answer) Verdict {
	if q.Path != nil {
		return q.judgePath(answer)
	}
	if q.IsMenu() || q.Multi {
		return q.judgeMenu(answer)
	}
	return q.judgeText(answer)
}

func (q Question) judgeText(answer Answer) Verdict {
	text := q.trimmed(answer.Text)
	if answer.Untouched {
		text = q.Start.Text
	}
	if text == "" && q.Optional {
		return q.skipped()
	}
	if text == "" {
		text = q.Start.Text
	}
	if text == "" {
		return Verdict{Refusal: "an answer is required"}
	}
	if refusal := q.unmatched(text); refusal != "" {
		return Verdict{Refusal: refusal}
	}
	return q.checked(value.Str(text))
}

// Unsendable rules on whether answer can be sent yet: it is the refusal Judge
// would give, or "". It leaves out check:, shell commands that only a
// confirmed answer may run.
func (q Question) Unsendable(answer Answer) string {
	q.Checks = nil
	return q.Judge(answer).Refusal
}

// Trim is typed text as an answer: without the white space around it, unless
// secret, whose exact text is kept.
func Trim(typed string, secret bool) string {
	if secret {
		return typed
	}
	return strings.TrimSpace(typed)
}

// Entries is typed entries as they count: each trimmed as Trim does, the
// empty ones dropped and none twice, in the order given.
func Entries(entries []string, secret bool) []string {
	var counted []string
	for _, entry := range entries {
		entry = Trim(entry, secret)
		if entry != "" && !slices.Contains(counted, entry) {
			counted = append(counted, entry)
		}
	}
	return counted
}

func (q Question) trimmed(typed string) string { return Trim(typed, q.Secret) }

// Masked is what a refusal or error quotes of text the person gave: the text,
// or **** for a secret.
func Masked(text string, secret bool) string {
	if secret {
		return "****"
	}
	return fmt.Sprintf("%q", text)
}

func (q Question) quoted(text string) string { return Masked(text, q.Secret) }

// NotAnOption is the refusal of a value that isn't one of the options.
func NotAnOption(text string, secret bool) string {
	return Masked(text, secret) + " is not one of the options"
}

// Rule judges a value nobody answered the prompt with: it, or each entry of a
// multi list, against Match, then the whole against Checks. It returns the
// refusal, or "" when the value stands.
func (q Question) Rule(v value.Value) string {
	texts := []string{v.String()}
	if q.Multi {
		entries, _ := v.Any().([]any)
		texts = nil
		for _, entry := range entries {
			texts = append(texts, value.Of(entry).String())
		}
	}
	for _, text := range texts {
		if refusal := q.unmatched(text); refusal != "" {
			return refusal
		}
	}
	return q.checked(v).Refusal
}

// judgeMenu rules on a menu's answer, and on multi text, which is a menu with
// no options.
func (q Question) judgeMenu(answer Answer) Verdict {
	chosen, entries, typed := answer.Picks, answer.Entries, answer.Text
	if answer.Untouched {
		chosen, entries, typed = q.Start.Picks, q.Start.Entries, q.Start.Text
	}
	if q.Multi && typed != "" {
		entries, typed = append(slices.Clone(entries), typed), ""
	}
	typed = q.trimmed(typed)
	if typed != "" && slices.Contains(q.Options, typed) {
		chosen, typed = append(slices.Clone(chosen), typed), ""
	}
	if typed != "" {
		entries = []string{typed}
	}
	var typedEntries []string
	for _, entry := range Entries(entries, q.Secret) {
		if slices.Contains(q.Options, entry) {
			chosen = append(slices.Clone(chosen), entry)
		} else {
			typedEntries = append(typedEntries, entry)
		}
	}
	for _, pick := range chosen {
		if !slices.Contains(q.Options, pick) {
			return Verdict{Refusal: NotAnOption(pick, q.Secret)}
		}
	}
	for _, entry := range typedEntries {
		if !q.TakesText() {
			return Verdict{Refusal: NotAnOption(entry, q.Secret)}
		}
		if refusal := q.unmatched(entry); refusal != "" {
			return Verdict{Refusal: refusal}
		}
	}
	var picks []string
	for _, option := range q.Options {
		if slices.Contains(chosen, option) {
			picks = append(picks, option)
		}
	}
	picks = append(picks, typedEntries...)
	if !q.IsMenu() {
		return q.shaped(picks, "add at least one entry", "")
	}
	return q.shaped(picks, "pick at least one option", "the answer must be one of the options")
}

// Addition is the ruling on text added to a multi prompt's typed entries.
type Addition struct {
	// Entry is the text as it counts: trimmed, unless the question is a
	// secret.
	Entry string
	// Option says Entry names an option, which is ticked instead of adding
	// an entry. Existing says it equals an earlier entry, ticked the same way.
	Option, Existing bool
	// Refusal is why the text can't be added; empty when it can.
	Refusal string
}

// Add rules on adding text to the typed entries so far, before the answer is
// confirmed: it trims, finds duplicates and applies match: to that entry.
func (q Question) Add(entries []string, text string) Addition {
	entry := q.trimmed(text)
	switch {
	case entry == "":
		return Addition{Refusal: "type something to add"}
	case slices.Contains(q.Options, entry):
		return Addition{Entry: entry, Option: true}
	case !q.TakesText():
		return Addition{Entry: entry, Refusal: NotAnOption(entry, q.Secret)}
	case slices.Contains(entries, entry):
		return Addition{Entry: entry, Existing: true}
	}
	return Addition{Entry: entry, Refusal: q.unmatched(entry)}
}

// unmatched is the refusal of text Match excludes, or "".
func (q Question) unmatched(text string) string {
	if q.Match == nil || q.Match(text) {
		return ""
	}
	return q.quoted(text) + " " + q.MatchDesc
}

// judgePath rules on a picker's answer: the picked paths, each verified by
// Path, in the order picked and each once.
func (q Question) judgePath(answer Answer) Verdict {
	var paths []string
	for _, pick := range answer.Picks {
		abs, refusal := q.Path.Verify(pick, q.Path.Invoke)
		if refusal != "" {
			return Verdict{Refusal: refusal}
		}
		if !slices.Contains(paths, abs) {
			paths = append(paths, abs)
		}
	}
	return q.shaped(paths, "", "pick one path")
}

// shaped turns the accepted picks into the answer: nothing is skipped or
// refused, one is a string, and several (only under Multi) are a list. A
// refusal for nothing picked under Multi is emptyMulti, else the required one.
func (q Question) shaped(picks []string, emptyMulti, tooMany string) Verdict {
	switch {
	case len(picks) == 0 && q.Optional:
		return q.skipped()
	case len(picks) == 0 && q.Multi && emptyMulti != "":
		return Verdict{Refusal: emptyMulti}
	case len(picks) == 0:
		return Verdict{Refusal: "an answer is required"}
	case len(picks) > 1 && !q.Multi:
		return Verdict{Refusal: tooMany}
	}
	if !q.Multi {
		return q.checked(value.Str(picks[0]))
	}
	list := make([]any, len(picks))
	for i, pick := range picks {
		list[i] = pick
	}
	return q.checked(value.Of(list))
}

func (q Question) checked(candidate value.Value) Verdict {
	for _, check := range q.Checks {
		refusal, err := check(candidate)
		if err != nil {
			refusal = fmt.Sprintf("check failed: %v", err)
		}
		if refusal != "" {
			return Verdict{Refusal: refusal}
		}
	}
	return Verdict{Value: candidate}
}

func (q Question) skipped() Verdict {
	if q.Multi {
		return Verdict{Value: value.Of([]any{}), Skipped: true}
	}
	return Verdict{Value: value.Str(""), Skipped: true}
}
