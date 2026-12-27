//go:build !windows

package tick

import "time"

var started = time.Now()

func preciseNow() time.Duration { return time.Since(started) }
