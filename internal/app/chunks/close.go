package chunks

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// ErrClosed means that the level is not open any more.
var ErrClosed = errors.New("the world is closed")

// Levels returns how many levels have ever been opened. The next one gets this number.
func (s *Service) Levels() int { return len(s.levels) }

// Add opens another dimension while the server runs. Nothing of it is loaded yet.
func (s *Service) Add(ctx context.Context, d *world.Dimension) (*tick.Level, error) {
	if s.info == nil {
		return nil, errors.New("the level is not open yet")
	}
	if len(s.levels) > math.MaxInt16 {
		return nil, errors.New("so many worlds have been opened that the server has to restart before the next one")
	}
	lv, err := s.addLevel(d)
	if err != nil {
		return nil, err
	}
	if err := s.restoreForced(ctx, lv); err != nil {
		s.log.Warnf("The forced chunks of %s stay unloaded: %v", d.Key, err)
	}
	return lv.Level, nil
}

const settlesMost = 5 // or a plugin that never stops would keep the world open

// CloseLevel takes a level with everything in it out of the world, whoever holds it, and gives its files free. With save it first
// writes what has changed, and leaves the level open when that fails. Plugin threads are served meanwhile.
func (s *Service) CloseLevel(ctx context.Context, l *tick.Level, save bool) error {
	lv := s.of(l)
	if lv.closed.Load() {
		return ErrClosed
	}
	if lv == s.main {
		return errors.New("the main world stays open")
	}
	if lv == s.leaving {
		return errors.New("a chunk of the world is just being unloaded")
	}
	if lv.filling > 0 {
		return errors.New("a chunk of the world is just being loaded")
	}
	s.opt.Entities.Hold(l, save)
	// Threads of plugins may still change what is in a chest while the disk is busy, and that has to be written, too.
	late := func(c *chunk) bool { return c.column.Dirty && c.column.Status == world.Full }
	for again := 0; again == 0 || save && again < settlesMost && slices.ContainsFunc(lv.loaded, late); again++ {
		if err := s.settleLevel(ctx, lv, save); err != nil {
			s.opt.Entities.Hold(l, false)
			return fmt.Errorf("save %s: %w", lv.Dim.Key, err)
		}
	}
	lv.closed.Store(true)
	lv.cancel()
	if err := s.stopLoads(ctx, lv); err != nil {
		s.log.Warnf("Something still loads chunks of %s: %v", lv.Dim.Key, err)
	}
	for _, c := range slices.Clone(lv.loaded) { // before the first chunk goes, because whoever hears of it may look around there
		s.opt.Entities.Unload(l, c.pos)
	}
	for len(lv.loaded) > 0 {
		s.evict(lv, lv.loaded[len(lv.loaded)-1])
	}
	s.open = slices.DeleteFunc(s.open, func(o *level) bool { return o == lv })
	s.stuck = slices.DeleteFunc(s.stuck, func(w *write) bool { return w.level == lv })
	for f := range s.failing {
		if f.level == lv {
			delete(s.failing, f)
		}
	}
	s.loads.frozen.Store(len(s.failing) > 0)
	s.opt.Store.Hold(lv.Dim, false)
	if err := s.takeBack(ctx, lv); err != nil {
		s.log.Errorf("%s is closed, but its files do not have yet what was kept aside since save-off. They get it when somebody opens it again: %v", lv.Dim.Key, err)
	}
	if err := s.offTick(ctx, func() error { s.opt.Store.Abandon(lv.Dim); return s.opt.Store.Sync(ctx, lv.Dim) }); err != nil { // the level is gone all the same
		s.log.Errorf("%s is closed, but a power loss may take the last changes away: %v", lv.Dim.Key, err)
	}
	return nil
}

// Forget drops a closed level for good. Nobody may use it any more, except through tickets.
func (s *Service) Forget(l *tick.Level) {
	if lv := s.of(l); lv.closed.Load() {
		s.levels[l.Index] = s.gone
	}
}

// settleLevel waits until the disk has all images of a level. With save it makes new ones of what has changed since then, and its files get
// everything.
func (s *Service) settleLevel(ctx context.Context, lv *level, save bool) error {
	var failure error
	done := make(chan struct{})
	f := newFlush(func(err error) { failure = err; close(done) })
	s.follow(f, lv)
	if save {
		s.requeue(lv, f)
		s.settleLight(lv)
		for _, c := range lv.loaded {
			if err := s.trySave(lv, c, f); err != nil {
				f.fail(err)
			}
		}
	}
	f.finish(nil)
	if err := s.engine.Wait(ctx, done); err != nil {
		return err
	}
	s.collect()
	switch {
	case !save:
		return nil
	case failure != nil:
		return failure
	}
	return s.takeBack(ctx, lv)
}

// takeBack returns when the files of a level have what was kept aside of it. Plugin threads are served meanwhile, and after each region file
// also get what they wait for.
func (s *Service) takeBack(ctx context.Context, lv *level) error {
	order := s.order()
	for more := true; more; {
		if err := s.offTick(ctx, func() (err error) { more, err = s.opt.Store.Return(ctx, lv.Dim, order); return err }); err != nil {
			return err
		}
	}
	return nil
}

// stopLoads waits for the jobs that work on chunks of a closed level, whose results are dropped.
func (s *Service) stopLoads(ctx context.Context, lv *level) error {
	var busy []*request
	for p, c := range lv.chunks {
		waiting := c.waiting
		c.waiting = nil
		switch c.state {
		case loading:
			if s.loads.drop(c.request) {
				s.loading--
				c.request = nil
				delete(lv.chunks, p)
			} else {
				busy = append(busy, c.request)
			}
		case loaded, leaving:
		default:
			delete(lv.chunks, p)
		}
		for _, w := range waiting {
			w.done(ErrClosed)
		}
	}
	for _, r := range busy {
		if err := s.engine.Wait(ctx, s.loads.hurry(r)); err != nil {
			return err
		}
		s.arrive(r)
	}
	return nil
}
