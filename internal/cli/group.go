package cli

import "strings"

// TaskGroup is the items whose task names share the part before their first
// colon. The group of tasks without a colon has an empty Name.
type TaskGroup[T any] struct {
	Name  string
	Items []T
}

// GroupByPrefix splits items by the part of their task name before the first
// colon, the rule --list and the browser picker share. Groups come in the
// order of their first item, items keep their order inside a group, and the
// items without a colon form one last group with an empty name.
func GroupByPrefix[T any](items []T, name func(T) string) []TaskGroup[T] {
	var groups []TaskGroup[T]
	var ungrouped []T
	index := map[string]int{}
	for _, item := range items {
		group, _, grouped := strings.Cut(name(item), ":")
		if !grouped || group == "" {
			ungrouped = append(ungrouped, item)
			continue
		}
		at, seen := index[group]
		if !seen {
			at = len(groups)
			index[group] = at
			groups = append(groups, TaskGroup[T]{Name: group})
		}
		groups[at].Items = append(groups[at].Items, item)
	}
	if len(ungrouped) > 0 {
		groups = append(groups, TaskGroup[T]{Items: ungrouped})
	}
	return groups
}
