package mem

import (
	"runtime/debug"
	"testing"
)

func TestShares(t *testing.T) {
	percent, bytes := debug.SetGCPercent(100), debug.SetMemoryLimit(-1)
	defer debug.SetMemoryLimit(bytes)
	defer debug.SetGCPercent(percent)
	for _, c := range []struct {
		limit         int64
		plugins       bool
		helper, world int64 // MiB
		cramped       bool
	}{
		{gib, false, 384, 64, true},
		{2 * gib, false, 384, 835, false},
		{2 * gib, true, 384, 68, true},
		{4 * gib, true, 512, 1203, false},
		{8 * gib, true, 768, 3185, false},
		{64 * gib, false, 768, 46725, false},
	} {
		p := WithoutPlugins(c.limit)
		if c.plugins {
			p = WithPlugins(c.limit, nil, false)
		}
		s := p.Share(c.limit)
		if s.HelperHeap() != c.helper*mib || s.Cramped() != c.cramped {
			t.Errorf("limit %d, plugins %v: a helper with %d MiB, cramped: %v", c.limit>>30, c.plugins, s.HelperHeap()/mib, s.Cramped())
		}
		const arena = 50 * mib
		s.ArenaResized(arena)
		if s.WorldLimit() != p.ArenaLimit() || debug.SetMemoryLimit(-1) != p.HeapLimit(arena) {
			t.Error("the helper takes memory before it runs")
		}
		s.HelperRuns(true)
		if got := s.WorldLimit(); got/mib != c.world {
			t.Errorf("limit %d, plugins %v: %d MiB for worlds beside the helper, want %d", c.limit>>30, c.plugins, got/mib, c.world)
		}
		s.ArenaResized(s.WorldLimit())
		if core := s.WorldLimit() + debug.SetMemoryLimit(-1) + goSpare; !c.cramped && core+s.HelperSize() > p.Core {
			t.Errorf("limit %d, plugins %v: core and helper take %d of %d", c.limit>>30, c.plugins, core+s.HelperSize(), p.Core)
		}
		s.ArenaResized(arena)
		s.HelperRuns(true) // the next one, while the last one ends
		s.HelperRuns(false)
		if s.WorldLimit()/mib != c.world {
			t.Error("the memory of a running helper was given away")
		}
		s.HelperRuns(false)
		if s.WorldLimit() != p.ArenaLimit() || debug.SetMemoryLimit(-1) != p.HeapLimit(arena) {
			t.Error("the memory did not come back")
		}
	}
}
