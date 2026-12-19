package browser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/value"
)

// Kinds of prompt a Snapshot can carry.
const (
	KindText = "text"
	// KindMenu offers options, one choice or several.
	KindMenu = "menu"
	// KindSay is a say: step's message: Info, with only Continue to answer it.
	KindSay = "say"
)

// maskedAnswer stands for a secret answer on the rail.
const maskedAnswer = "••••"

// Prompt is the question the page is asking. It is the part of the snapshot
// every prompt kind shares; a kind adds its own fields beside these.
type Prompt struct {
	// ID tells one asking from the next, so an answer to a prompt that has
	// since gone is refused rather than given to its successor.
	ID      int    `json:"id"`
	Kind    string `json:"kind"`
	VarName string `json:"varName"`
	Info    string `json:"info"`
	// Default is empty for a secret, which never reaches the page; HasDefault
	// says there is one.
	Default    string `json:"default,omitempty"`
	HasDefault bool   `json:"hasDefault,omitempty"`
	Secret     bool   `json:"secret,omitempty"`
	Optional   bool   `json:"optional,omitempty"`
	// Refusal is why the last answer was refused, empty when none was.
	Refusal string `json:"refusal,omitempty"`
	// Picker is the folder listing of a picker prompt.
	Picker *Picker `json:"picker,omitempty"`
	// Multi says several may be chosen, in a menu or a picker.
	Multi bool `json:"multi,omitempty"`
	// Freeform says a menu also takes typed answers. Its Default is then
	// the option the prompt starts on, or else the text it starts with.
	Freeform bool `json:"freeform,omitempty"`
	// Options and Defaults belong to a menu: what it offers and the options
	// ticked to start with.
	Options []string `json:"options,omitempty"`
	// Hints is each option's info, in Options' order, "" for none; absent
	// when no option has one.
	Hints    []string `json:"hints,omitempty"`
	Defaults []string `json:"defaults,omitempty"`
	// Entries are the typed entries a multi prompt starts with, ticked. A
	// secret's entries carry no text: the page names one by its ID.
	Entries []TypedEntry `json:"entries,omitempty"`
}

// TypedEntry is a typed entry of a multi prompt. ID is a handle hobnob gave it,
// which the page sends back to tick it; Text is empty for a secret.
type TypedEntry struct {
	ID   int    `json:"id"`
	Text string `json:"text,omitempty"`
}

// judge decides an answer's JSON value: a non-empty refusal keeps the prompt
// open and says why, otherwise the answer is taken and entry is its rail line.
// skip says the answer is no answer, for an optional prompt.
type judge func(raw json.RawMessage) (entry RailEntry, refusal string, skip bool)

// openPrompt is a prompt waiting for the person.
type openPrompt struct {
	Prompt
	judge judge
	// browse opens a folder in a picker prompt; nil for other kinds.
	browse func(path string) error
	// add rules on text added to a multi prompt's entries; nil for other
	// prompts. It runs under busy.
	add  func(text string) addReply
	busy sync.Mutex // one answer is judged at a time
	done chan promptOutcome
}

type promptOutcome struct{ skipped bool }

var errNoSuchPrompt = errors.New("no such prompt is open")

// ask shows p and blocks until it is answered, skipped or ctx ends. The
// answer itself reaches the caller through what judge captures. Menus and
// pickers call it with their own Kind, fields and judge.
func (s *state) ask(ctx context.Context, p Prompt, judge judge, configure ...func(*openPrompt)) (skipped bool, err error) {
	open := &openPrompt{Prompt: p, judge: judge, done: make(chan promptOutcome, 1)}
	for _, apply := range configure {
		apply(open)
	}
	s.update(func() {
		s.nextPrompt++
		open.ID = s.nextPrompt
		s.prompt = open
	})
	select {
	case outcome := <-open.done:
		return outcome.skipped, nil
	case <-ctx.Done():
		s.update(func() {
			if s.prompt == open {
				s.prompt = nil
			}
		})
		return false, ctx.Err()
	}
}

type answerRequest struct {
	ID    int             `json:"id"`
	Value json.RawMessage `json:"value"`
}

// answer is the POST /actions/answer handler.
func (s *state) answer(body json.RawMessage) error {
	var req answerRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return err
	}
	open, err := s.openPrompt(req.ID)
	if err != nil {
		return err
	}
	open.busy.Lock()
	defer open.busy.Unlock()
	if !s.isOpen(open) {
		return errNoSuchPrompt
	}
	entry, refusal, skip := open.judge(req.Value)
	return s.settle(open, func() {
		if refusal != "" {
			open.Refusal = refusal
			return
		}
		if !skip {
			s.answers = append(s.answers, entry)
		}
		s.prompt = nil
		open.done <- promptOutcome{skipped: skip}
	})
}

// skip is the POST /actions/skip handler: an optional prompt goes on without
// an answer.
func (s *state) skip(body json.RawMessage) error {
	var req answerRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return err
	}
	open, err := s.openPrompt(req.ID)
	if err != nil {
		return err
	}
	if !open.Optional {
		return fmt.Errorf("%s is required", open.VarName)
	}
	open.busy.Lock()
	defer open.busy.Unlock()
	return s.settle(open, func() {
		s.prompt = nil
		open.done <- promptOutcome{skipped: true}
	})
}

// addReply is hobnob's ruling on text the page asked to add. ID is the
// entry's handle when the text is an entry, Option the option it names, and
// Refusal why it can't be added. Text is the entry as it counts, absent for a
// secret.
type addReply struct {
	ID      *int   `json:"id,omitempty"`
	Text    string `json:"text,omitempty"`
	Option  string `json:"option,omitempty"`
	Refusal string `json:"refusal,omitempty"`
}

// addEntry is the POST /actions/add handler: it rules on text typed into an
// open multi prompt, so the page never judges.
func (s *state) addEntry(body json.RawMessage) (any, error) {
	var req struct {
		ID   int    `json:"id"`
		Text string `json:"text"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, err
	}
	open, err := s.openPrompt(req.ID)
	if err != nil {
		return nil, err
	}
	if open.add == nil {
		return nil, fmt.Errorf("%s takes no entries", open.VarName)
	}
	open.busy.Lock()
	defer open.busy.Unlock()
	if !s.isOpen(open) {
		return nil, errNoSuchPrompt
	}
	reply := open.add(req.Text)
	err = s.settle(open, func() { open.Refusal = reply.Refusal })
	return reply, err
}

func (s *state) openPrompt(id int) (*openPrompt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.prompt == nil || s.prompt.ID != id {
		return nil, errNoSuchPrompt
	}
	return s.prompt, nil
}

// isOpen says open is still the prompt waiting for the person. A POST that
// waited for open.busy checks it again, since the answer ahead of it may have
// settled the prompt.
func (s *state) isOpen(open *openPrompt) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.prompt == open
}

// settle applies change if open is still the open prompt.
func (s *state) settle(open *openPrompt, change func()) error {
	var err error
	s.update(func() {
		if s.prompt != open {
			err = errNoSuchPrompt
			return
		}
		change()
	})
	return err
}

// PromptAsk puts q to the person in the page: a menu when it has options,
// else a text field. Its signature is runner.AskFunc's. The page only reads
// what the person did into an ask.Answer; q's judge rules on it. A secret
// is masked on the rail, and its default never reaches the page.
func (s *state) PromptAsk(ctx context.Context, q ask.Question) (value.Value, error) {
	if q.Path != nil {
		return s.promptPath(ctx, q)
	}
	prompt := Prompt{VarName: q.VarName, Info: q.Info, Secret: q.Secret, Optional: q.Optional, Multi: q.Multi}
	read := readText
	var typed []string
	var configure []func(*openPrompt)
	if q.IsMenu() || q.Multi {
		prompt.Kind, prompt.Options, prompt.Freeform = KindMenu, q.Options, q.TakesText() && (q.Freeform || !q.IsMenu())
		if len(q.Hints) > 0 {
			for _, option := range q.Options {
				prompt.Hints = append(prompt.Hints, q.Hints[option])
			}
		}
		typed = startMenu(&prompt, q)
		read = readPicks(q.Multi, &typed)
		if q.Multi && prompt.Freeform {
			configure = append(configure, func(open *openPrompt) { open.add = adder(q, &typed) })
		}
	} else {
		prompt.Kind, prompt.HasDefault = KindText, q.Default != ""
		if !q.Secret {
			prompt.Default = q.Default
		}
	}
	var answer value.Value
	skipped, err := s.ask(ctx, prompt, func(raw json.RawMessage) (RailEntry, string, bool) {
		given, refusal := read(raw)
		if refusal != "" {
			return RailEntry{}, refusal, false
		}
		verdict := q.Judge(given)
		if verdict.Refusal != "" {
			return RailEntry{}, verdict.Refusal, false
		}
		if verdict.Skipped {
			return RailEntry{}, "", true
		}
		answer = verdict.Value
		entry := RailEntry{Label: label(q.Info, q.VarName), Value: shown(answer)}
		if q.Secret {
			entry.Value = maskedAnswer
		}
		return entry, "", false
	}, configure...)
	if err != nil {
		return value.Value{}, err
	}
	if skipped {
		return q.Judge(ask.Answer{}).Value, nil
	}
	return answer, nil
}

// startMenu says where a menu opens, and returns the typed entries the
// server keeps for the page to name by handle. A freeform menu's secret
// default stays off the page: a single choice shows only that there is one,
// since whether it is an option would give its text away, and a multi prompt
// shows each starting pick or entry as a handle without text.
func startMenu(prompt *Prompt, q ask.Question) []string {
	hidden := q.Secret && (q.Freeform || !q.IsMenu())
	switch {
	case q.Multi && hidden:
		typed := append(slices.Clone(q.Picks), q.Entries...)
		for i := range typed {
			prompt.Entries = append(prompt.Entries, TypedEntry{ID: i})
		}
		return typed
	case q.Multi:
		prompt.Defaults = q.Picks
		for i, entry := range q.Entries {
			prompt.Entries = append(prompt.Entries, TypedEntry{ID: i, Text: entry})
		}
		return slices.Clone(q.Entries)
	case hidden:
		prompt.HasDefault = len(q.Picks) > 0 || len(q.Entries) > 0 || q.Default != ""
	case len(q.Picks) > 0:
		prompt.Default, prompt.HasDefault = q.Picks[0], true
	case q.Freeform && q.Default != "":
		prompt.Default, prompt.HasDefault = q.Default, true
	}
	return nil
}

// adder rules on text added to a multi prompt, keeping each new entry in
// typed so the page can name it by handle.
func adder(q ask.Question, typed *[]string) func(string) addReply {
	return func(text string) addReply {
		addition := q.Add(*typed, text)
		switch {
		case addition.Refusal != "":
			return addReply{Refusal: addition.Refusal}
		case addition.Option:
			return addReply{Option: addition.Entry}
		}
		id := slices.Index(*typed, addition.Entry)
		if id < 0 {
			*typed = append(*typed, addition.Entry)
			id = len(*typed) - 1
		}
		reply := addReply{ID: &id}
		if !q.Secret {
			reply.Text = addition.Entry
		}
		return reply
	}
}

// readText reads a text answer. null is Continue on a field left as its
// starting text, which a secret's masked default is the page never has.
func readText(raw json.RawMessage) (ask.Answer, string) {
	if string(raw) == "null" {
		return ask.Answer{Untouched: true}, ""
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return ask.Answer{}, "the answer must be text"
	}
	return ask.Answer{Text: text}, ""
}

// readPicks reads a menu answer: null is Continue on an untouched menu. A
// multi answer is its options as a list, or {"picks": options, "entries":
// handles of the ticked typed entries, "text": what was typed but not added}.
// A single choice is an option's name, or {"text": …} for what was typed.
func readPicks(multi bool, typed *[]string) func(json.RawMessage) (ask.Answer, string) {
	return func(raw json.RawMessage) (ask.Answer, string) {
		if string(raw) == "null" {
			return ask.Answer{Untouched: true}, ""
		}
		if multi {
			return readMulti(raw, *typed)
		}
		var typedText struct {
			Text *string `json:"text"`
		}
		if json.Unmarshal(raw, &typedText) == nil && typedText.Text != nil {
			return ask.Answer{Text: *typedText.Text}, ""
		}
		var one string
		if err := json.Unmarshal(raw, &one); err != nil {
			return ask.Answer{}, "the answer must be one of the options"
		}
		if one == "" {
			return ask.Answer{}, ""
		}
		return ask.Answer{Picks: []string{one}}, ""
	}
}

func readMulti(raw json.RawMessage, typed []string) (ask.Answer, string) {
	var picks []string
	if json.Unmarshal(raw, &picks) == nil {
		return ask.Answer{Picks: picks}, ""
	}
	var given struct {
		Picks   []string `json:"picks"`
		Entries []int    `json:"entries"`
		Text    string   `json:"text"`
	}
	if err := json.Unmarshal(raw, &given); err != nil {
		return ask.Answer{}, "the answer must be a list of options"
	}
	answer := ask.Answer{Picks: given.Picks, Text: given.Text}
	for _, id := range given.Entries {
		if id < 0 || id >= len(typed) {
			return ask.Answer{}, "the answer names an entry that doesn't exist"
		}
		answer.Entries = append(answer.Entries, typed[id])
	}
	return answer, ""
}

// shown is an answer as the rail reads it.
func shown(answer value.Value) string {
	list, ok := answer.Any().([]any)
	if !ok {
		return answer.String()
	}
	parts := make([]string, len(list))
	for i, item := range list {
		parts[i] = value.Of(item).String()
	}
	return strings.Join(parts, ", ")
}

// PromptSay shows message in the page until the person continues. Its
// signature is runner.SayPromptFunc's.
func (s *state) PromptSay(ctx context.Context, message, _ string) error {
	_, err := s.ask(ctx, Prompt{Kind: KindSay, Info: message}, func(json.RawMessage) (RailEntry, string, bool) {
		return RailEntry{}, "", true
	})
	return err
}
