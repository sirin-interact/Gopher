package mem

import (
	"runtime"
	"runtime/metrics"
	"sync"
	"time"
)

// heap tells how much of the Go heap is alive. That is known after each round of the collector. What has gone since then counts as alive until the next round, which may take minutes when nobody makes garbage.
type heap struct {
	mu      sync.Mutex
	samples []metrics.Sample
	rounds  uint64
	last    time.Time // when the number of rounds was seen to change
	early   bool      // a round is under way that somebody has asked for
}

var living = heap{samples: []metrics.Sample{{Name: "/gc/heap/live:bytes"}, {Name: "/gc/cycles/total:gc-cycles"}}}

func (h *heap) alive() int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	metrics.Read(h.samples)
	for _, s := range h.samples {
		if s.Value.Kind() != metrics.KindUint64 {
			return 0 // a Go that does not know this any more
		}
	}
	if n := h.samples[1].Value.Uint64(); n != h.rounds || h.last.IsZero() {
		h.rounds, h.last = n, time.Now()
	}
	return int64(h.samples[0].Value.Uint64())
}

// refresh begins a round when the last one was some seconds ago.
func (h *heap) refresh() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.early || time.Since(h.last) < 3*time.Second {
		return
	}
	h.early = true
	go func() {
		runtime.GC()
		h.mu.Lock()
		defer h.mu.Unlock()
		h.early = false
	}()
}
