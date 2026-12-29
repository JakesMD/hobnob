package tui

import (
	"context"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/config"
	"github.com/jakesmd/hobnob/internal/getentry"
	"github.com/jakesmd/hobnob/internal/literal"
	"github.com/jakesmd/hobnob/internal/value"

	"gopkg.in/yaml.v3"
)

// noScope is a scope that holds nothing. The real one can't be imported here,
// as it imports this package.
type noScope struct{}

func (noScope) Vars() map[string]value.Value { return nil }
func (noScope) Mask(text string) string      { return text }
func (noScope) MaskWith(text string, _ ...value.Value) string {
	return text
}
func (noScope) InvocationDir() string      { return "" }
func (noScope) FromInvocation(string) bool { return false }

// asked is the question the runner would put for entry.
func asked(entry config.GetEntry) ask.Question {
	question, _, err := getentry.New(context.Background(), entry, noScope{}, "", false).Question()
	if err != nil {
		panic(err)
	}
	return question
}

// askedIn is asked for a task, which the runner names on the question.
func askedIn(task string, entry config.GetEntry) ask.Question {
	question := asked(entry)
	question.Task = task
	return question
}

// defaultOf is value written as an entry's default:.
func defaultOf(value any) literal.Expr {
	var node yaml.Node
	if err := node.Encode(value); err != nil {
		panic(err)
	}
	expr, err := literal.Parse("default", &node)
	if err != nil {
		panic(err)
	}
	return expr
}
