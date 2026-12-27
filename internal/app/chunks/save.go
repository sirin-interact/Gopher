package chunks

import (
	"context"
	"fmt"
	"runtime/debug"
	"slices"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/world"
)

const repeatWarning = 1200 // ticks between two warnings about the same trouble

// Save writes in the background what is not on disk yet, then calls done once from any goroutine. It returns when all images are
// made, and waits for the disk when there are too many of them.
func (s *Service) Save(done func(error)) {
	f := newFlush(done)
	s.writes.hurry(true)
	defer s.writes.hurry(false)
	s.collect()
	s.settleLight()
	s.writes.join(f)
	s.requeue(f)
	for _, lv := range s.levels {
		for _, c := range lv.loaded {
			if s.writes.full() {
				_ = s.engine.Wait(context.Background(), s.writes.below(s.writes.most/2))
				s.collect()
			}
			if err := s.trySave(lv, c, f); err != nil {
				f.open.Add(1)
				f.finish(err)
			}
		}
	}
	f.finish(nil)
}

// trySave keeps one broken chunk from stopping the others, which matters after a crash.
func (s *Service) trySave(lv *level, c *chunk, f *flush) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("copy chunk %d %d of %s: %v\n%s", c.pos.X, c.pos.Z, lv.Dim.Key, v, debug.Stack())
		}
	}()
	if s.changed(lv, c) {
		s.save(lv, c, f)
	}
	return nil
}

func (s *Service) collect() {
	for w := s.inbox.nextWrite(); w != nil; w = s.inbox.nextWrite() {
		s.written(w)
	}
}

// changed reports whether a chunk may differ from its file. Entities move without a trace, so chunks with entities always may.
func (s *Service) changed(lv *level, c *chunk) bool {
	return c.column.Status == world.Full && (c.column.Dirty || c.mobs || len(lv.Ents.InChunk(c.pos)) > 0)
}

func (s *Service) save(lv *level, c *chunk, flushes ...*flush) {
	mobs := s.opt.Entities.Freeze(lv.Level, c.pos)
	w := &write{level: lv, chunk: c, image: s.opt.Store.Freeze(c.column, mobs), flushes: slices.Clip(flushes)}
	c.mobs = len(mobs) > 0
	c.column.Dirty = false
	c.last = w
	for _, f := range flushes {
		f.open.Add(1)
	}
	s.writes.add(w)
}

// written follows up on an image that has been handed to the disk. The tick goroutine may have done so before it came out of the inbox.
func (s *Service) written(w *write) {
	if w.settled {
		return
	}
	w.settled = true
	c, lv := w.chunk, w.level
	last := c.last == w
	if w.err != nil {
		s.trouble(w.err)
		switch {
		case last && c.state == leaving:
			s.stuck = append(s.stuck, w)
		case last:
			c.last, c.column.Dirty = nil, true
		}
		return
	}
	if s.failing {
		s.failing = false
		s.loads.frozen.Store(false)
		s.log.Infof("The world can be saved again")
		s.requeue()
	}
	if !last {
		return
	}
	c.last = nil
	if c.state != leaving {
		return
	}
	c.state = vacant
	if c.loads > 0 {
		s.start(lv, c, 0)
	} else {
		delete(lv.chunks, c.pos)
	}
}

// trouble stops everything that needs the disk until a write works again.
func (s *Service) trouble(err error) {
	if !s.failing || s.now >= s.reported+repeatWarning {
		s.reported = s.now
		s.log.Errorf("Chunks cannot be saved. They stay in memory, and no new ones are made until it works again: %v", err)
	}
	s.failing = true
	s.loads.frozen.Store(true)
	s.probeAt = s.now + retryAfter
}

// probe tries a write every ten seconds while the disk fails.
func (s *Service) probe() {
	if !s.failing || s.now < s.probeAt || s.writes.bytes.Load() > 0 {
		return
	}
	s.collect()
	s.probeAt = s.now + retryAfter
	if len(s.stuck) > 0 {
		s.requeue()
		return
	}
	for _, lv := range s.levels {
		for _, c := range lv.loaded {
			if s.changed(lv, c) {
				s.save(lv, c)
				return
			}
		}
	}
	s.failing = false // nothing is left to write
	s.loads.frozen.Store(false)
}

// mayWrite reports whether it makes sense to copy more chunks for the disk.
func (s *Service) mayWrite() bool { return !s.failing && !s.writes.full() }

// requeue tries the images of unloaded chunks again.
func (s *Service) requeue(flushes ...*flush) {
	stuck := s.stuck
	s.stuck = nil
	for _, w := range stuck {
		again := &write{level: w.level, chunk: w.chunk, image: w.image, flushes: slices.Clip(flushes)}
		for _, f := range flushes {
			f.open.Add(1)
		}
		w.chunk.last = again
		s.writes.add(again)
	}
}

// SaveAll copies all chunks for the disk within the next ticks and calls done on the tick goroutine when they are written.
// sync also makes the operating system write its caches.
func (s *Service) SaveAll(sync bool, done func(error)) {
	f := newFlush(func(err error) {
		if !sync || err != nil {
			s.post(func() { done(err) })
			return
		}
		s.opt.Background.Go(context.Background(), usual, func(ctx context.Context, _ func()) {
			var err error
			for _, lv := range s.levels {
				if e := s.opt.Store.Sync(ctx, lv.Dim); e != nil && err == nil {
					err = e
				}
			}
			s.post(func() { done(err) })
		})
	})
	s.writes.join(f)
	s.requeue(f)
	s.flushes = append(s.flushes, f)
	for _, lv := range s.levels {
		s.newRound(lv)
	}
}

func (s *Service) AutoSave() bool { return !s.manual }

func (s *Service) SetAutoSave(on bool) { s.manual = !on }

// newRound lists the chunks to look at. Those that come later were just read or made and can wait for the next round.
func (s *Service) newRound(lv *level) {
	lv.unsaved = lv.unsaved[:0]
	for _, c := range lv.loaded {
		lv.unsaved = append(lv.unsaved, c.pos)
	}
	lv.roundEnds = s.now + uint64(max(s.opt.AutoSave(lv.Dim), 1))
}

// saveSome spreads each round of automatic saving over its interval. After SaveAll it goes as fast as the tick allows.
func (s *Service) saveSome(until time.Duration) {
	if s.failing {
		s.endFlushes(ErrStorage)
		return
	}
	open := false
	for _, lv := range s.levels {
		if len(s.flushes) == 0 && (s.manual || s.opt.AutoSave(lv.Dim) <= 0) {
			continue
		}
		if len(lv.unsaved) == 0 && s.now >= lv.roundEnds && len(s.flushes) == 0 {
			s.newRound(lv)
		}
		n := len(lv.unsaved)
		if len(s.flushes) == 0 && lv.roundEnds > s.now {
			left := int(lv.roundEnds - s.now)
			n = (n + left - 1) / left
		}
		for ; n > 0 && s.mayWrite() && s.opt.Clock() < until; n-- {
			last := len(lv.unsaved) - 1
			p := lv.unsaved[last]
			lv.unsaved = lv.unsaved[:last]
			if c := lv.chunks[p]; c != nil && c.state == loaded && s.changed(lv, c) {
				s.save(lv, c, s.flushes...)
			}
		}
		open = open || len(lv.unsaved) > 0
	}
	if !open {
		s.endFlushes(nil)
	}
}

func (s *Service) endFlushes(err error) {
	for _, f := range s.flushes {
		f.finish(err)
	}
	s.flushes = nil
}
