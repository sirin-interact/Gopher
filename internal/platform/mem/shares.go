package mem

import (
	"runtime/debug"
	"sync"
)

const (
	smallestHelper = 384 * mib // makes the terrain of Minecraft, but at half the speed
	usualHelper    = 768 * mib // enough for eight threads and land in a few places
	largestHelper  = 3 * gib   // keeps the surroundings of 20 players who are far from each other

	usualHeight = 1024 // blocks, up to which that is enough
	mostTimes   = 3    // for the highest worlds
)

// Shares divides what is left for the core between worlds, the Go heap and a helper, a JVM that lives only while it is needed.
type Shares struct {
	plan  Plan
	limit int64

	mu      sync.Mutex
	helper  int64 // heap
	arena   int64
	helpers int // one ends while the next one starts
}

// Share returns the shares of a server that may use limit bytes in total.
func (p Plan) Share(limit int64) *Shares {
	s := &Shares{plan: p, limit: limit}
	s.helper = s.quarter(usualHelper)
	if s.Cramped() {
		s.helper = smallestHelper
	}
	s.helper = max(s.helper, min(heapWithin(p.Core/4)/heapStep*heapStep, largestHelper))
	return s
}

// Core is what everything but the plugin host may take.
func (s *Shares) Core() int64 { return s.plan.Core }

func (s *Shares) quarter(most int64) int64 {
	return min(max(s.limit/4/heapStep*heapStep, smallestHelper), most)
}

// Tall gives the helper more memory for a world of this height, if there is enough.
func (s *Shares) Tall(blocks int32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	heap := s.quarter(usualHelper * int64(min(max(blocks, usualHeight), mostTimes*usualHeight)) / usualHeight / heapStep * heapStep)
	if heap > s.helper && s.plan.Core-whole(heap) >= smallestCore {
		s.helper = heap
		s.adjust()
	}
}

// HelperHeap is the -Xmx of the helper.
func (s *Shares) HelperHeap() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.helper
}

func whole(heap int64) int64 { return heap + overhead(heap) }

// HelperSize is what the helper takes as a whole.
func (s *Shares) HelperSize() int64 { return whole(s.HelperHeap()) }

// Cramped reports whether the core has less than it needs while the helper lives.
func (s *Shares) Cramped() bool { return s.plan.Core-s.HelperSize() < smallestCore }

// ArenaResized adjusts the garbage collector, which cannot see the arena.
func (s *Shares) ArenaResized(arena int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.arena = arena
	s.adjust()
}

// HelperRuns takes the memory of the helper from the core, or gives it back.
func (s *Shares) HelperRuns(on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if on {
		s.helpers++
	} else {
		s.helpers--
	}
	s.adjust()
}

// WorldLimit is how much the arena should take at the moment. It may hold more when the helper has just started.
func (s *Shares) WorldLimit() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.left().ArenaLimit()
}

func (s *Shares) left() Plan {
	p := s.plan
	if s.helpers > 0 {
		p.Core -= whole(s.helper)
	}
	return p
}

func (s *Shares) adjust() { debug.SetMemoryLimit(s.left().HeapLimit(s.arena)) }
