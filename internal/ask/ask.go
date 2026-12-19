// Package ask is the question a get: entry puts to a front end (the
// terminal, the page) and the judge that decides what the person's answer
// means. A front end presents the question and hands back what the person
// did; defaults, required refusal, check: and the wording of every refusal
// live in Judge, so no front end repeats them.
package ask

import (
	"fmt"
	"slices"
	"strings"

	"github.com/jakesmd/hobnob/internal/value"
)

// Question is one get: entry's prompt. It is a text prompt unless it has
// Options.
type Question struct {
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
	// Default is the text a text prompt, or a freeform menu's typing row,
	// starts filled with.
	Default string
	// Picks are the options a menu starts chosen or ticked, in option
	// order, with the default already resolved.
	Picks []string
	// Check, when set, judges a candidate (match: and check:); CheckDesc is
	// what a refusal says it was.
	Check     func(candidate value.Value) (bool, error)
	CheckDesc string
	// Path makes the question a file or directory picker.
	Path *PathRules
}

// Answer is what the person did at the prompt.
type Answer struct {
	// Text is a text prompt's answer, or what was typed on a freeform menu.
	Text string
	// Picks are a menu's chosen options.
	Picks []string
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
	if q.IsMenu() {
		return q.judgeMenu(answer)
	}
	return q.judgeText(answer)
}

func (q Question) judgeText(answer Answer) Verdict {
	text := q.trimmed(answer.Text)
	if answer.Untouched {
		text = q.Default
	}
	if text == "" && q.Optional {
		return q.skipped()
	}
	if text == "" {
		text = q.Default
	}
	if text == "" {
		return Verdict{Refusal: "an answer is required"}
	}
	return q.checked(value.Str(text))
}

// trimmed is typed text as an answer: without the white space around it, unless
// the question is a secret, whose exact text is kept.
func (q Question) trimmed(typed string) string {
	if q.Secret {
		return typed
	}
	return strings.TrimSpace(typed)
}

func (q Question) judgeMenu(answer Answer) Verdict {
	chosen, typed := answer.Picks, q.trimmed(answer.Text)
	if answer.Untouched {
		chosen, typed = q.Picks, q.Default
	}
	if typed != "" && slices.Contains(q.Options, typed) {
		chosen, typed = append(slices.Clone(chosen), typed), ""
	}
	for _, pick := range chosen {
		if !slices.Contains(q.Options, pick) {
			return Verdict{Refusal: fmt.Sprintf("%q is not one of the options", pick)}
		}
	}
	if typed != "" && !q.Freeform {
		return Verdict{Refusal: fmt.Sprintf("%q is not one of the options", typed)}
	}
	var picks []string
	for _, option := range q.Options {
		if slices.Contains(chosen, option) {
			picks = append(picks, option)
		}
	}
	if typed != "" {
		picks = append(picks, typed)
	}
	return q.shaped(picks, "pick at least one option", "the answer must be one of the options")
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
	if q.Check != nil {
		ok, err := q.Check(candidate)
		if err != nil {
			return Verdict{Refusal: fmt.Sprintf("check failed: %v", err)}
		}
		if !ok {
			return Verdict{Refusal: "validation failed: " + q.CheckDesc}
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
