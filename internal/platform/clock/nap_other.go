//go:build !linux

package clock

import "time"

// Nap is nil, because short sleeps are not exact here.
var Nap func(time.Duration)
