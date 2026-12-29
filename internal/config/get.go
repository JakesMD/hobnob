package config

import (
	"fmt"

	"gopkg.in/yaml.v3"

	"github.com/jakesmd/hobnob/internal/literal"
)

func parseGetNode(node *yaml.Node) ([]GetEntry, error) {
	if node.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("get must be a sequence")
	}
	var entries []GetEntry
	for _, item := range node.Content {
		if item.Kind == yaml.ScalarNode {
			if err := validateVarName(item.Value); err != nil {
				return nil, err
			}
			entries = append(entries, GetEntry{VarName: item.Value})
			continue
		}
		if item.Kind != yaml.MappingNode || len(item.Content) < 2 {
			return nil, fmt.Errorf("each get entry must be a single key: modifiers pair")
		}
		varName := item.Content[0].Value
		if err := validateVarName(varName); err != nil {
			return nil, err
		}
		entry := GetEntry{VarName: varName}
		modifiers := item.Content[1]
		defaultIsList := false
		if modifiers.Kind != yaml.MappingNode {
			return nil, fmt.Errorf("get entry %q modifiers must be a mapping", entry.VarName)
		}
		for _, modifier := range mapEntries(modifiers.Content) {
			fieldKey, fieldVal := modifier.Key, modifier.Val
			switch fieldKey {
			case "info":
				entry.Info = fieldVal.Value
			case "type":
				switch fieldVal.Value {
				case GetTypeText, GetTypeFile, GetTypeDir:
					entry.Type = fieldVal.Value
				default:
					return nil, fmt.Errorf("get entry %q: type: must be text, file or dir, got %q", entry.VarName, fieldVal.Value)
				}
			case "options":
				entry.OptionsGiven = true
				if fieldVal.Kind == yaml.SequenceNode {
					for _, option := range fieldVal.Content {
						name, hint, err := parseOption(option)
						if err != nil {
							return nil, fmt.Errorf("get entry %q options: %w", entry.VarName, err)
						}
						entry.FromList = append(entry.FromList, name)
						entry.FromHints = append(entry.FromHints, hint)
					}
				} else {
					tmpl, err := literal.Single(fieldVal.Value)
					if err != nil {
						return nil, fmt.Errorf("get entry %q options: %w", entry.VarName, err)
					}
					entry.FromTmpl = tmpl
				}
			case "match":
				if fieldVal.Kind == yaml.SequenceNode {
					for _, pattern := range fieldVal.Content {
						entry.MatchList = append(entry.MatchList, pattern.Value)
					}
				} else {
					tmpl, err := literal.Single(fieldVal.Value)
					if err != nil {
						return nil, fmt.Errorf("get entry %q match: %w", entry.VarName, err)
					}
					entry.MatchTmpl = tmpl
				}
			case "multi":
				entry.Multi = parseBool(fieldVal)
			case "freeform":
				entry.Freeform = parseBool(fieldVal)
			case "check":
				checks, err := parseChecks(fieldVal)
				if err != nil {
					return nil, fmt.Errorf("get entry %q check: %w", entry.VarName, err)
				}
				entry.Checks = checks
			case "default":
				if fieldVal.Kind == yaml.MappingNode {
					return nil, fmt.Errorf("get entry %q: default: can't be a map", entry.VarName)
				}
				tmpl, err := literal.Parse(entry.VarName+" default", fieldVal)
				if err != nil {
					return nil, fmt.Errorf("get entry %q default: %w", entry.VarName, err)
				}
				entry.DefaultTmpl = tmpl
				entry.DefaultWritten = true
				defaultIsList = fieldVal.Kind == yaml.SequenceNode
			case "secret":
				entry.Secret = parseBool(fieldVal)
			case "optional":
				entry.Optional = parseBool(fieldVal)
			}
		}
		if defaultIsList && !entry.Multi {
			return nil, fmt.Errorf("get entry %q: default: is a list but the entry has no multi: true", entry.VarName)
		}
		if entry.IsPath() && entry.HasOptions() {
			return nil, fmt.Errorf("get entry %q: options: can't be used with type: %s; leave out type: for a menu of paths", entry.VarName, entry.Type)
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// parseOption reads one options: item: a plain string, or a single
// name: info pair.
func parseOption(item *yaml.Node) (name, hint string, err error) {
	if item.Kind != yaml.MappingNode {
		return item.Value, "", nil
	}
	if len(item.Content) != 2 {
		return "", "", fmt.Errorf("an item written name: info must have exactly one pair, got %d", len(item.Content)/2)
	}
	if item.Content[1].Kind != yaml.ScalarNode {
		return "", "", fmt.Errorf("the info of option %q must be text", item.Content[0].Value)
	}
	return item.Content[0].Value, item.Content[1].Value, nil
}

// parseChecks reads check:, one item or a list of them.
func parseChecks(node *yaml.Node) ([]Check, error) {
	node = unaliased(node)
	// A check: left blank is no check, unlike a blank item of a list.
	if node.Kind == yaml.ScalarNode && node.Value == "" {
		return nil, nil
	}
	if node.Kind == yaml.MappingNode {
		return nil, fmt.Errorf("a rule: with its error: goes in a list")
	}
	items := []*yaml.Node{node}
	if node.Kind == yaml.SequenceNode {
		items = node.Content
	}
	var checks []Check
	for _, item := range items {
		check, err := parseCheck(unaliased(item))
		if err != nil {
			return nil, err
		}
		checks = append(checks, check)
	}
	return checks, nil
}

// parseCheck reads one check: item: a shell condition as text, or a rule:
// with its error:.
func parseCheck(item *yaml.Node) (Check, error) {
	if item.Kind == yaml.MappingNode {
		return parseRule(item)
	}
	rule, ok := checkText(item)
	if !ok {
		return Check{}, fmt.Errorf("an item must be text or a rule with its error")
	}
	return Check{Rule: rule}, nil
}

// parseRule reads a check: item written as a mapping.
func parseRule(item *yaml.Node) (Check, error) {
	texts := map[string]string{}
	for _, pair := range mapEntries(item.Content) {
		if pair.Key != "rule" && pair.Key != "error" {
			return Check{}, fmt.Errorf("unknown key %q: an item takes only rule and error", pair.Key)
		}
		if _, twice := texts[pair.Key]; twice {
			return Check{}, fmt.Errorf("%s: is written twice", pair.Key)
		}
		text, ok := checkText(unaliased(pair.Val))
		if !ok {
			return Check{}, fmt.Errorf("%s: must be text", pair.Key)
		}
		if text == "" {
			return Check{}, fmt.Errorf("%s: must not be empty", pair.Key)
		}
		texts[pair.Key] = text
	}
	if len(texts) != 2 {
		return Check{}, fmt.Errorf("an item with a rule: needs an error:, and the other way round")
	}
	return Check{Rule: texts["rule"], Error: texts["error"]}, nil
}

// checkText is node's text, if it is text.
func checkText(node *yaml.Node) (string, bool) {
	return node.Value, node.Kind == yaml.ScalarNode && node.ShortTag() != "!!null"
}

func unaliased(node *yaml.Node) *yaml.Node {
	if node.Kind == yaml.AliasNode {
		return node.Alias
	}
	return node
}
