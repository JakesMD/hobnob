package tui

import (
	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/value"

	tea "github.com/charmbracelet/bubbletea"
)

// verdictModel is what the prompt models that ask a question share: the
// question, the judge's ruling on an answer to it, and how the prompt ends.
type verdictModel struct {
	question  ask.Question
	answer    value.Value
	errMsg    string
	done      bool
	quit      bool
	termWidth int
}

// take takes the verdict on answer: a refusal shows on the error line, an
// acceptance or a skip ends the prompt.
func (model *verdictModel) take(answer ask.Answer) tea.Cmd {
	verdict := model.question.Judge(answer)
	if verdict.Refusal != "" {
		model.errMsg = verdict.Refusal
		return nil
	}
	model.answer = verdict.Value
	model.done = true
	return tea.Quit
}

func (model verdictModel) closed() bool { return model.done || model.quit }

func (model verdictModel) finished() error {
	if model.quit {
		return errAborted
	}
	return nil
}

func (model verdictModel) result() (value.Value, error) { return model.answer, model.finished() }

// card is the frame around the question, less its hints and body.
func (model verdictModel) card() card {
	return card{
		task:      model.question.Task,
		varName:   model.question.VarName,
		optional:  model.question.Optional,
		info:      model.question.Info,
		errMsg:    model.errMsg,
		termWidth: model.termWidth,
	}
}
