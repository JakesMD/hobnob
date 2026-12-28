package browser

import (
	"encoding/json"
	"fmt"

	"github.com/jakesmd/hobnob/internal/ask"
)

// rulingReply is why the answer the page holds can't be sent, empty when it
// can.
type rulingReply struct {
	Refusal string `json:"refusal,omitempty"`
}

// ruling lets the page ask about an answer to q before sending it, which read
// makes of the page's JSON as it does for a sent one.
func ruling(q ask.Question, read func(json.RawMessage) (ask.Answer, string)) func(*openPrompt) {
	return func(open *openPrompt) {
		open.rule = func(raw json.RawMessage) string {
			given, refusal := read(raw)
			if refusal != "" {
				return refusal
			}
			return q.Unsendable(given)
		}
	}
}

// ruleOnAnswer is the POST /actions/rule handler: it rules on an open
// prompt's answer and leaves the prompt as it is.
func (s *state) ruleOnAnswer(body json.RawMessage) (any, error) {
	var req answerRequest
	if err := json.Unmarshal(body, &req); err != nil {
		return nil, err
	}
	open, err := s.openPrompt(req.ID)
	if err != nil {
		return nil, err
	}
	if open.rule == nil {
		return nil, fmt.Errorf("%s has no answer to rule on", open.VarName)
	}
	open.busy.Lock()
	defer open.busy.Unlock()
	if !s.isOpen(open) {
		return nil, errNoSuchPrompt
	}
	return rulingReply{Refusal: open.rule(req.Value)}, nil
}
