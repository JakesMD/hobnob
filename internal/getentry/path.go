package getentry

import (
	"os"
	"slices"

	"github.com/jakesmd/hobnob/internal/ask"
	"github.com/jakesmd/hobnob/internal/config"
	"github.com/jakesmd/hobnob/internal/value"
)

// pathQuestion completes question as a type: file|dir entry's picker.
func (j Judge) pathQuestion(question ask.Question) (ask.Question, error) {
	var defaults []string
	if !j.entry.DefaultTmpl.IsZero() {
		val, err := j.defaultValue()
		if err != nil {
			return ask.Question{}, err
		}
		defaults = j.writtenPaths(val)
	}
	rules, err := j.pathRules()
	if err != nil {
		return ask.Question{}, err
	}
	rules.Defaults = defaults
	question.Path = &rules
	j.setChecks(&question)
	return question, nil
}

// pathRules builds the rules a path is judged by, match: becoming their
// predicates.
func (j Judge) pathRules() (ask.PathRules, error) {
	matcher, patterns, err := resolveMatch(j.entry, j.scope.Vars())
	if err != nil {
		return ask.PathRules{}, err
	}
	rules := ask.PathRules{
		Dir:     j.entry.Type == config.GetTypeDir,
		Invoke:  j.scope.InvocationDir(),
		WorkDir: j.dir,
		Match:   patterns,
		Secret:  j.entry.Secret,
	}
	if !matcher.Empty() {
		home, _ := os.UserHomeDir()
		rules.Included = func(abs string, _ bool) bool { return matcher.Included(abs, j.dir, home) }
		rules.Excluded = func(abs string, _ bool) bool { return matcher.Excluded(abs, j.dir, home) }
	}
	return rules, nil
}

// writtenPaths is a set or default value as the paths it names.
func (j Judge) writtenPaths(val value.Value) []string {
	switch {
	case j.entry.Multi:
		return defaultEntries(val)
	case val.IsEmpty():
		return nil
	}
	return []string{val.String()}
}

// presetPath rules on a path that is already set. One from the command line or
// the shell is relative to where hobnob was run.
func (j Judge) presetPath(val value.Value) (ask.Verdict, error) {
	written := []string{val.String()}
	if j.entry.Multi {
		list, refusal := j.list(val)
		if refusal != "" {
			return ask.Verdict{Refusal: refusal}, nil
		}
		val, written = list, nil
		items, _ := list.Any().([]any)
		for _, item := range items {
			written = append(written, value.Of(item).String())
		}
	}
	// An empty value never becomes the working directory.
	if val.IsEmpty() || val.IsEmptyList() {
		if j.entry.Optional {
			return ask.Verdict{Value: val}, nil
		}
		return j.nothingPicked(), nil
	}
	base := j.dir
	if j.scope.FromInvocation(j.entry.VarName) {
		base = j.scope.InvocationDir()
	}
	paths, refusal, err := j.verifyPaths(written, base)
	if err != nil || refusal != "" {
		return ask.Verdict{Refusal: refusal}, err
	}
	return j.checkPaths(paths)
}

// defaultPath rules on a path's default: when prompts are off.
func (j Judge) defaultPath() (ask.Verdict, error) {
	val := value.Str("")
	if !j.entry.DefaultTmpl.IsZero() {
		var err error
		if val, err = j.defaultValue(); err != nil {
			return ask.Verdict{}, err
		}
	}
	written := j.writtenPaths(val)
	if len(written) == 0 || j.onlySaysWhereToStart(written) {
		verdict := j.nothingPicked()
		if verdict.Refusal != "" {
			verdict.Refusal = noInput + verdict.Refusal
		}
		return verdict, nil
	}
	paths, refusal, err := j.verifyPaths(written, j.dir)
	if err != nil {
		return ask.Verdict{}, err
	}
	var verdict ask.Verdict
	if refusal == "" {
		var unique []string
		for _, path := range paths {
			if !slices.Contains(unique, path) {
				unique = append(unique, path)
			}
		}
		if verdict, err = j.checkPaths(unique); err != nil {
			return ask.Verdict{}, err
		}
		refusal = verdict.Refusal
	}
	if refusal != "" {
		return ask.Verdict{Refusal: noInput + refusal}, nil
	}
	return verdict, nil
}

// onlySaysWhereToStart reports whether a type: file entry's default names one
// folder and nothing else, which is where to start browsing and not an answer.
func (j Judge) onlySaysWhereToStart(written []string) bool {
	if j.entry.Type != config.GetTypeFile || len(written) != 1 {
		return false
	}
	abs, err := ask.PathRules{}.Resolve(written[0], j.dir)
	if err != nil {
		return false
	}
	info, err := os.Stat(abs)
	return err == nil && info.IsDir()
}

// nothingPicked rules on a path entry with no path, as the picker does.
func (j Judge) nothingPicked() ask.Verdict {
	return ask.Question{Path: &ask.PathRules{}, Multi: j.entry.Multi, Optional: j.entry.Optional}.Judge(ask.Answer{})
}

// verifyPaths makes each written path absolute against base, or refuses the
// first that the path rules do.
func (j Judge) verifyPaths(written []string, base string) (paths []string, refusal string, err error) {
	rules, err := j.pathRules()
	if err != nil {
		return nil, "", err
	}
	for _, path := range written {
		abs, refusal := rules.Verify(path, base)
		if refusal != "" {
			return nil, refusal, nil
		}
		paths = append(paths, abs)
	}
	return paths, "", nil
}

// checkPaths runs check: on verified paths, as the one path or, under multi:,
// the list.
func (j Judge) checkPaths(paths []string) (ask.Verdict, error) {
	var val value.Value
	if j.entry.Multi {
		list := make([]any, len(paths))
		for i, path := range paths {
			list[i] = path
		}
		val = value.Of(list)
	} else {
		val = value.Str(paths[0])
	}
	question := ask.Question{Multi: j.entry.Multi, Secret: j.entry.Secret}
	j.setChecks(&question)
	if refusal := question.Rule(val); refusal != "" {
		return ask.Verdict{Refusal: refusal}, nil
	}
	return ask.Verdict{Value: val}, nil
}
