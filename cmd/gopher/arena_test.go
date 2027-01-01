//go:build (linux || darwin) && !arenaheap

package main

import (
	"runtime/debug"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/helper"
	"github.com/sirin-interact/gopher/internal/platform/mem"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

// Nobody but plugins needs to see the memory of the worlds.
func TestOnlyPluginsSeeTheWorlds(t *testing.T) {
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(-1))
	logger, lines := collect(t)
	for _, plugins := range []bool{false, true} {
		s := &site{log: logger, helper: &helper.Helper{}, shares: mem.WithoutPlugins(1 << 30).Share(1 << 30)}
		if err := s.openArena(64<<20, plugins); err != nil {
			t.Fatal(err)
		}
		if f, _ := s.arena.File(); (f != nil) != plugins || (s.listed != nil) != plugins {
			t.Errorf("plugins %v: the memory has the file %v, and its chunks are listed: %v", plugins, f, s.listed != nil)
		}
		if plugins {
			debug.FreeOSMemory() // or the heap of Go may give something back in between
			before := s.usage().Memory
			s.arena.Alloc(0)
			if more := s.usage().Memory - before; more < offheap.SlabSize/2 {
				t.Errorf("the server takes %d bytes more for a slab of worlds", more)
			}
		}
		if err := s.arena.Close(); err != nil {
			t.Error(err)
		}
	}
	if out := lines(); out != "" {
		t.Errorf("the log says %s", out)
	}
}
