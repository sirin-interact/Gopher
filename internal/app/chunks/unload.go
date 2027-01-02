package chunks

import (
	"time"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const unloadDelay = 200 // ticks

// linger unloads a chunk later, unless somebody comes back for it.
func (s *Service) linger(lv *level, c *chunk) {
	stays := uint64(max(0, s.opt.Linger(lv.Dim)))
	if s.pressed {
		stays = 0 // others wait for its place
	}
	if leaves := s.now + stays; c.leaves != leaves {
		c.leaves = leaves
		lv.leaving.push(deadline{spot{lv, c.pos}, leaves})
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
	for i := range s.open {
		lv := s.open[(uint64(i)+s.now)%uint64(len(s.open))] // each has the first turn once
		for n := lv.leaving.len(); n > 0 && s.opt.Clock() < until; n-- {
			if d := lv.leaving.peek(); d.at > s.now && !s.pressed {
				break
			}
			d := lv.leaving.pop()
			if c := lv.chunks[d.pos]; c != nil && c.leaves == d.at {
				c.leaves = 0
				s.unload(d.spot)
			}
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
	if c.state != loaded || c.loads > 0 {
		return // a plugin has closed the world, or wants to keep the chunk
	}
	s.leaving = lv
	mobs := s.opt.Entities.Unload(lv.Level, c.pos)
	s.leaving = nil
	if !discard && c.column.Status == world.Full && (c.column.Dirty || c.mobs || len(mobs) > 0) { // also by a handler
		s.write(lv, c, mobs)
	}
	s.evict(lv, c)
	switch {
	case c.loads == 0:
	case c.state == leaving: // somebody has asked for it while its entities left
		s.writes.hasten(c.last, usual)
	default:
		lv.chunks[c.pos] = c
		s.start(lv, c, 0)
	}
}

// evict takes a chunk without entities out of the world. A newer image than the one on the disk keeps its place.
func (s *Service) evict(lv *level, c *chunk) {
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
