package chunks

import (
	"time"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const unloadDelay = 200 // ticks a chunk stays after its last ticket

// linger unloads a chunk later, unless somebody comes back for it.
func (s *Service) linger(lv *level, c *chunk) {
	if leaves := s.now + unloadDelay; c.leaves != leaves {
		c.leaves = leaves
		s.leaving.push(deadline{spot{lv, c.pos}, leaves})
	}
}

// Unload takes a chunk that no ticket holds out of the world at the end of a tick. It returns false when a ticket holds it.
func (s *Service) Unload(l *tick.Level, p geom.ChunkPos) bool {
	lv := s.of(l)
	c := lv.chunks[p]
	if c == nil {
		return true
	}
	if c.loads > 0 {
		return false
	}
	if c.state == loaded {
		s.unloads.push(spot{lv, p})
	}
	return true
}

func (s *Service) unloadSome(until time.Duration) {
	for n := s.unloads.len(); n > 0 && s.opt.Clock() < until; n-- {
		s.unload(s.unloads.pop())
	}
	for n := s.leaving.len(); n > 0 && s.opt.Clock() < until; n-- {
		if d := s.leaving.peek(); d.at > s.now && !s.pressed {
			return
		}
		d := s.leaving.pop()
		if c := d.level.chunks[d.pos]; c != nil && c.leaves == d.at {
			c.leaves = 0
			s.unload(d.spot)
		}
	}
}

func (s *Service) unload(at spot) {
	lv := at.level
	c := lv.chunks[at.pos]
	if c == nil || c.state != loaded || c.loads > 0 {
		return
	}
	changed := s.changed(lv, c)
	if fails := s.fails(lv, c.pos); changed && (fails || s.writes.full()) || c.last != nil && fails {
		s.linger(lv, c)
		return
	}
	discard := c.column.Status == world.Full && !s.opt.Listener.ChunkUnloading(lv.Level, c.pos, changed) && changed
	if c.loads > 0 {
		return // a plugin wants to keep it
	}
	if !discard && s.changed(lv, c) { // also by a handler
		s.save(lv, c, s.flushes...)
	}
	s.evict(lv, c)
}

// evict takes a chunk out of the world. A newer image than the one on the disk keeps its place.
func (s *Service) evict(lv *level, c *chunk) {
	s.opt.Entities.Unload(lv.Level, c.pos)
	lv.settle(c, false)
	last := lv.loaded[len(lv.loaded)-1]
	lv.loaded[c.index], last.index = last, c.index
	lv.loaded[len(lv.loaded)-1] = nil
	lv.loaded = lv.loaded[:len(lv.loaded)-1]
	c.column = nil
	lv.world.Remove(c.pos)
	if c.last != nil {
		c.state = leaving
		return
	}
	c.state = vacant
	delete(lv.chunks, c.pos)
}
