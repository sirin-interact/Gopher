package clock

import (
	"testing"
	"time"
)

func TestScale(t *testing.T) {
	const day = 24 * 60 * 60
	for _, c := range []struct {
		ticks, frequency int64
		want             time.Duration
	}{
		{0, 10_000_000, 0},
		{1, 10_000_000, 100},
		{10_000_001, 10_000_000, time.Second + 100},
		{3, 3_579_545, 838},
		{3_579_545*400*day + 1, 3_579_545, 400*day*time.Second + 279},
		{3_000_000_000 * 400 * day, 3_000_000_000, 400 * day * time.Second},
	} {
		if got := scale(c.ticks, c.frequency); got != c.want {
			t.Errorf("scale(%d, %d) = %d, want %d", c.ticks, c.frequency, got, c.want)
		}
	}
}
