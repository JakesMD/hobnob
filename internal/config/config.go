package config

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/jakesmd/hobnob/internal/eval"
	"github.com/jakesmd/hobnob/internal/literal"
)

func ParseConfig(path string) (*ConfigFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read taskfile: %w", err)
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve taskfile path: %w", err)
	}
	return ParseConfigData(data, absPath, filepath.Dir(absPath))
}

// ParseConfigData parses taskfile bytes that never came from disk — the
// built-in demo taskfile the CLI falls back to when auto-discovery finds
// nothing. filePath is used only in error messages and HOBNOB_FILE_DIR's
// sibling FilePath; dir is what relative dir:/env:/modules: paths resolve
// against, so a caller with no real file on disk passes the invocation dir.
func ParseConfigData(data []byte, filePath, dir string) (*ConfigFile, error) {
	path := filePath
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, plainYAMLError(path, err)
	}
	// An empty file (or one with only comments/whitespace) yields no document
	// node at all; a file containing just "null"/"~" yields a null root node.
	// Both mean "no tasks", same as an explicit empty root mapping.
	var root *yaml.Node
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		root = doc.Content[0]
	}
	if root != nil && !isEmptyNode(root) && root.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("root must be a mapping")
	}

	cfg := &ConfigFile{
		FilePath:    filePath,
		Tasks:       make(map[string]Task),
		TaskfileDir: dir,
	}

	var rootContent []*yaml.Node
	if root != nil && !isEmptyNode(root) {
		rootContent = root.Content
	}
	for _, entry := range mapEntries(rootContent) {
		key, val := entry.Key, entry.Val
		if isEmptyNode(val) {
			continue
		}
		switch key {
		case "env":
			paths, err := parseEnvNode(val)
			if err != nil {
				return nil, fmt.Errorf("env: %w", err)
			}
			cfg.EnvFileTmpls = paths
		case "const":
			entries, err := parseSetNode(val)
			if err != nil {
				return nil, fmt.Errorf("const: %w", err)
			}
			cfg.ConstEntries = entries
		case "vars":
			entries, err := parseSetNode(val)
			if err != nil {
				return nil, fmt.Errorf("vars: %w", err)
			}
			cfg.VarEntries = entries
		case "modules":
			mods, err := parseModulesNode(val)
			if err != nil {
				return nil, fmt.Errorf("modules: %w", err)
			}
			cfg.Modules = mods
		case "tasks":
			if val.Kind != yaml.MappingNode {
				return nil, fmt.Errorf("tasks must be a mapping")
			}
			for _, taskEntry := range mapEntries(val.Content) {
				taskName, taskNode := taskEntry.Key, taskEntry.Val
				task, err := parseTaskNode(taskNode)
				if err != nil {
					return nil, fmt.Errorf("task %q: %w", taskName, err)
				}
				cfg.Tasks[taskName] = task
				cfg.TaskNames = append(cfg.TaskNames, taskName)
			}
		default:
			return nil, fmt.Errorf("unknown top-level key %q", key)
		}
	}

	if err := checkConstNamesNotShadowed(cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

func parseTaskNode(node *yaml.Node) (Task, error) {
	if node.Kind != yaml.MappingNode {
		return Task{}, fmt.Errorf("task must be a mapping")
	}
	var task Task
	for _, entry := range mapEntries(node.Content) {
		switch entry.Key {
		case "info":
			task.Info = entry.Val.Value
		case "if":
			task.IfExpr = entry.Val.Value
		case "dir":
			dir, err := literal.Single(entry.Val.Value)
			if err != nil {
				return Task{}, fmt.Errorf("dir: %w", err)
			}
			task.Dir = dir
		case "once":
			task.Once = parseBool(entry.Val)
		case "results":
			results, err := parseResultsNode(entry.Val)
			if err != nil {
				return Task{}, fmt.Errorf("results: %w", err)
			}
			task.Results = results
		case "steps":
			steps, err := parseStepSequence(entry.Val)
			if err != nil {
				return Task{}, err
			}
			task.Steps = steps
		}
	}
	return task, nil
}

// parseResultsNode parses a task's results: list. Entries are plain names
// only: renaming and reshaping belong to the caller's into:. A _-prefixed
// name is private to the task, so it can never be a result.
func parseResultsNode(node *yaml.Node) ([]string, error) {
	if node.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("expected a list of variable names")
	}
	seen := make(map[string]bool, len(node.Content))
	results := make([]string, 0, len(node.Content))
	for _, item := range node.Content {
		if item.Kind != yaml.ScalarNode || !eval.IsVarName(item.Value) {
			return nil, fmt.Errorf("expected a list of variable names; reshape values with into: at the call site")
		}
		name := item.Value
		if IsPrivateVar(name) {
			return nil, fmt.Errorf("%q is private (a _ prefix keeps a variable inside its task), so it can't be a result", name)
		}
		if seen[name] {
			return nil, fmt.Errorf("%q is listed twice", name)
		}
		seen[name] = true
		results = append(results, name)
	}
	return results, nil
}

func parseStepSequence(node *yaml.Node) ([]Step, error) {
	if node.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("steps must be a sequence")
	}
	var steps []Step
	for _, item := range node.Content {
		step, err := parseStepNode(item)
		if err != nil {
			return nil, err
		}
		steps = append(steps, step)
	}
	return steps, nil
}

var yamlLine = regexp.MustCompile(`^yaml: line (\d+): `)

// plainYAMLError names the file by its base name and drops the "yaml:" the
// parser leads with: "hobnob.yml line 2: did not find expected ','".
func plainYAMLError(path string, err error) error {
	name := filepath.Base(path)
	if m := yamlLine.FindStringSubmatch(err.Error()); m != nil {
		return fmt.Errorf("%s line %s: %s", name, m[1], strings.TrimPrefix(err.Error(), m[0]))
	}
	return fmt.Errorf("%s: %s", name, strings.TrimPrefix(err.Error(), "yaml: "))
}
