package runner

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/config"
	"github.com/jakesmd/hobnob/internal/eval"
	"github.com/jakesmd/hobnob/internal/getentry"
	"github.com/jakesmd/hobnob/internal/scope"
	"github.com/jakesmd/hobnob/internal/value"
)

// pathKind names what a type: file|dir entry needs, for error messages.
func pathKind(getEntry config.GetEntry) string {
	if getEntry.Type == config.GetTypeDir {
		return "directory"
	}
	return "file"
}

// pathRules builds the rules a type: file|dir entry's answer is judged by,
// match: becoming the rules' predicates.
func pathRules(execState execCtx, getEntry config.GetEntry, scope *scope.Scope, defaults []string) (ask.PathRules, error) {
	matcher, patterns, err := getentry.ResolveMatch(getEntry, scope.Vars())
	if err != nil {
		return ask.PathRules{}, err
	}
	rules := ask.PathRules{
		Dir:      getEntry.Type == config.GetTypeDir,
		Invoke:   scope.InvocationDir(),
		WorkDir:  execState.dir,
		Defaults: defaults,
		Match:    patterns,
	}
	if !matcher.Empty() {
		home, _ := os.UserHomeDir()
		rules.Included = func(abs string, _ bool) bool { return matcher.Included(abs, execState.dir, home) }
		rules.Excluded = func(abs string, _ bool) bool { return matcher.Excluded(abs, execState.dir, home) }
	}
	return rules, nil
}

// acceptPath is acceptPreset for a type: file|dir entry. val is a path
// nobody picked; relative paths resolve against base. It rewrites the value
// in place as absolute path(s), then runs check:.
func acceptPath(execState execCtx, judge getentry.Judge, getEntry config.GetEntry, scope *scope.Scope, val value.Value, base, source string) error {
	name := getEntry.VarName
	if getEntry.Multi {
		list, refusal := judge.List(val)
		if refusal != "" {
			return errors.New(refusal)
		}
		val = list
	}
	if val.IsEmpty() || (getEntry.Multi && emptyList(val)) {
		if getEntry.Optional {
			scope.Set(name, val, getEntry.Secret)
			logVar(execState, getEntry, scope, source)
			return nil
		}
		return fmt.Errorf("no %s given; %s needs a %s", pathKind(getEntry), name, pathKind(getEntry))
	}
	rules, err := pathRules(execState, getEntry, scope, nil)
	if err != nil {
		return err
	}
	rules.VarName = name
	written := []any{val.String()}
	if getEntry.Multi {
		written, _ = val.Any().([]any)
	}
	abs := make([]any, 0, len(written))
	for _, item := range written {
		path, refusal := rules.Verify(value.Of(item).String(), base)
		if refusal != "" {
			return errors.New(refusal)
		}
		abs = append(abs, path)
	}
	val = value.Of(abs[0])
	if getEntry.Multi {
		val = value.Of(abs)
	}
	verdict, err := judge.Preset(val)
	if err != nil {
		return err
	}
	return takeVerdict(execState, getEntry, scope, verdict, source)
}

// getPathFromNoPrompts takes a type: file|dir entry's default: when prompts
// are off.
func getPathFromNoPrompts(execState execCtx, judge getentry.Judge, getEntry config.GetEntry, scope *scope.Scope) error {
	var val value.Value
	if !getEntry.DefaultTmpl.IsZero() {
		var err error
		if val, err = judge.DefaultValue(); err != nil {
			return err
		}
		if getEntry.Multi {
			val = value.Of(uniquePaths(getentry.DefaultEntries(val), execState.dir))
		}
	}
	if val.IsEmpty() || emptyList(val) {
		return takeVerdict(execState, getEntry, scope, judge.Unanswered(), "")
	}
	if isDirDefault(getEntry, val, execState.dir) {
		// A directory only says where a picker would start: with prompts
		// off there's no default.
		if getEntry.Optional {
			setNoAnswer(execState, getEntry, scope)
			return nil
		}
		name := getEntry.VarName
		return fmt.Errorf("--no-input: %s requires input; its default is a directory and %s needs a file; pass %s=VALUE on the command line (run 'hobnob --help' for details)", name, name, name)
	}
	return acceptPath(execState, judge, getEntry, scope, val, execState.dir, "default")
}

// uniquePaths drops each path that resolves to the same place as an earlier
// one.
func uniquePaths(paths []string, base string) []any {
	unique := []any{}
	var seen []string
	for _, path := range paths {
		abs, err := ask.PathRules{}.Resolve(path, base)
		if err != nil {
			abs = path
		}
		if !slices.Contains(seen, abs) {
			seen = append(seen, abs)
			unique = append(unique, path)
		}
	}
	return unique
}

// isDirDefault reports whether a type: file entry's default names a
// directory, alone or as the only entry of a multi: list, which means "start
// browsing here" and not an answer.
func isDirDefault(getEntry config.GetEntry, val value.Value, base string) bool {
	if getEntry.Type != config.GetTypeFile || val.IsEmpty() {
		return false
	}
	named := val.String()
	if items, ok := val.Any().([]any); ok {
		if len(items) != 1 {
			return false
		}
		named = value.Of(items[0]).String()
	}
	abs, err := ask.PathRules{}.Resolve(named, base)
	if err != nil {
		return false
	}
	info, err := os.Stat(abs)
	return err == nil && info.IsDir()
}

// getPathInteractive puts a type: file|dir entry to the picker as a question
// whose judge verifies each picked path and runs check:.
func getPathInteractive(execState execCtx, judge getentry.Judge, getEntry config.GetEntry, scope *scope.Scope) error {
	name := getEntry.VarName
	info, err := eval.EvalTemplate(getEntry.Info, scope.Vars())
	if err != nil {
		return fmt.Errorf("get %s info: %w", name, err)
	}
	var defaults []string
	if !getEntry.DefaultTmpl.IsZero() {
		val, err := judge.DefaultValue()
		if err != nil {
			return err
		}
		if getEntry.Multi {
			defaults = getentry.DefaultEntries(val)
		} else if !val.IsEmpty() {
			defaults = []string{val.String()}
		}
	}
	rules, err := pathRules(execState, getEntry, scope, defaults)
	if err != nil {
		return err
	}
	question := ask.Question{
		VarName: name, Info: info,
		Multi: getEntry.Multi, Secret: getEntry.Secret, Optional: getEntry.Optional,
		Path: &rules,
	}
	judge.SetCheck(&question)
	return askQuestion(execState, getEntry, scope, question)
}

// emptyList reports whether val is a list with nothing in it.
func emptyList(val value.Value) bool {
	items, ok := val.Any().([]any)
	return ok && len(items) == 0
}
