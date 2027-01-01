package mem

import (
	"runtime/debug"
	"testing"
)

func TestTallWorlds(t *testing.T) {
	percent, bytes := debug.SetGCPercent(100), debug.SetMemoryLimit(-1)
	defer debug.SetMemoryLimit(bytes)
	defer debug.SetGCPercent(percent)
	for _, c := range []struct {
		limit  int64
		height int32
		helper int64 // MiB
	}{{64 * gib, 384, 3072}, {64 * gib, 4064, 3072}, {8 * gib, 384, 1600}, {8 * gib, 2032, 1600}, {8 * gib, 4064, 2048}, {4 * gib, 384, 768}, {gib, 4064, 384}} {
		s := WithoutPlugins(c.limit).Share(c.limit)
		s.Tall(c.height)
		s.Tall(256)
		if got := s.HelperHeap() / mib; got != c.helper || got > 384 && s.Cramped() {
			t.Errorf("%d GiB and %d blocks: a helper with %d MiB, want %d", c.limit>>30, c.height, got, c.helper)
		}
	}
}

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
		{2 * gib, false, 512, 735, false},
		{2 * gib, true, 384, 68, true},
		{4 * gib, true, 768, 1004, false},
		{8 * gib, true, 1024, 2985, false},
		{14 * gib, true, 2048, 5458, false},
		{14 * gib, false, 3008, 7730, false},
		{64 * gib, false, 3072, 44928, false},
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
