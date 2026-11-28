package runner

import (
	"fmt"

	"github.com/jakesmd/hobnob/internal/config"
	"github.com/jakesmd/hobnob/internal/scope"
)

func execSet(step config.Step, scope *scope.Scope) error {
	for _, setEntry := range step.SetEntries {
		val, err := setEntry.Val.Value(scope.Vars())
		if err != nil {
			return fmt.Errorf("%s=%s: %w", setEntry.Key, setEntry.Val.String(), err)
		}
		scope.Set(setEntry.Key, val, setEntry.Secret)
	}
	return nil
}
