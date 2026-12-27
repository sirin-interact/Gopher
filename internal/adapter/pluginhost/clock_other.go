//go:build !windows

package pluginhost

import "time"

var origin = time.Now()

func now() time.Duration { return time.Since(origin) }
