package pluginhost

import (
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
)

func TestHangCountsOnlyTheTimeOfTheHost(t *testing.T) {
	const host, core = 5<<1 | 1, 5 << 1
	var h hang
	at := time.Duration(0)
	for i, c := range []struct {
		after       time.Duration
		turn, since uint64
		want        time.Duration
	}{
		{time.Second, host, 1, 0},
		{time.Second, host, 1, time.Second},
		{2 * time.Second, core, 1, time.Second}, // the core works on an op
		{time.Second, host, 1, 2 * time.Second},
		{time.Hour, host, 1, 2 * time.Second}, // the machine was suspended
		{time.Second, host, 2, 0},             // another handler
		{time.Second, host, 2, time.Second},
		{time.Second, host + 2, 2, 0}, // another call
	} {
		at += c.after
		stuck, fresh := h.look(at, c.turn, ring.Status{Event: 6, Since: c.since, Heartbeat: uint64(at)})
		if stuck != c.want || fresh != (c.want == 0) {
			t.Errorf("look %d: %v %v, expected %v", i, stuck, fresh, c.want)
		}
	}
}
