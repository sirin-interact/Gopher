// Package clock provides a monotonic clock that is precise on every system.
package clock

import "time"

// Now returns the time since the program started. It never goes backwards.
func Now() time.Duration { return now() }
