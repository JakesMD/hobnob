package runner

import (
	"time"
)

// SetLeftoverGrace shortens how long a run: step's leftover processes get
// after SIGTERM before they're killed, and returns a func that restores it.
// Test-only seam.
func SetLeftoverGrace(d time.Duration) (restore func()) {
	orig := leftoverGrace
	leftoverGrace = d
	return func() { leftoverGrace = orig }
}
