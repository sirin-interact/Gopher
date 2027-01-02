package chunks

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"runtime/debug"
	"slices"
	"time"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const repeatWarning = 1200 // ticks between two warnings about the same trouble

// Save writes in the background what is not on disk yet, then calls done once from any goroutine. It returns when all images are
// made, and waits for the disk when there are too many of them.
func (s *Service) Save(done func(error)) {
	s.writes.hurry(true)
	open, order := slices.Clone(s.open), s.order()
	f := newFlush(func(err error) {
		s.writes.hurry(false)
		s.returnAll(hasty, order, open, func(_ context.Context, failure error) { done(errors.Join(err, failure)) })
	})
	s.settleLight(s.open...)
	s.follow(f, nil)
	s.requeue(nil, f)
	for files := s.byFile(); len(files) > 0; {
		more := files[:0]
		for _, chunks := range files {
			if s.writes.full() {
				_ = s.engine.Wait(context.Background(), s.writes.below(s.writes.most*3/4))
				s.collect()
			}
			if chunks = s.saveLot(chunks, f); len(chunks) > 0 {
				more = append(more, chunks)
			}
		}
		files = more
	}
	f.finish(nil)
}

// byFile lists the loaded chunks of each region file.
func (s *Service) byFile() (files [][]spot) {
	places := map[fileKey]int{}
	for _, lv := range s.open {
		for _, c := range lv.loaded {
			key := fileOf(lv, c.pos)
			i, known := places[key]
			if !known {
				i = len(files)
				places[key], files = i, append(files, nil)
			}
			files[i] = append(files[i], spot{lv, c.pos})
		}
	}
	return files
}

// saveLot saves as many chunks of a region file as go there together, and returns those that are left.
func (s *Service) saveLot(chunks []spot, f *flush) []spot {
	var lot []*write
	room := s.writes.most - s.writes.bytes.Load()
	for len(chunks) > 0 && len(lot) < imagesInRush && (len(lot) == 0 || room > 0) {
		at := chunks[0]
		chunks = chunks[1:]
		c := at.level.chunks[at.pos]
		if c == nil || c.state != loaded {
			continue
		}
		switch w, err := s.tryImage(at.level, c, f); {
		case err != nil:
			f.fail(err)
		case w != nil:
			lot = append(lot, w)
			room -= w.size()
		}
	}
	s.writes.add(lot...)
	return chunks
}

// trySave is save for a chunk that may be as it was.
func (s *Service) trySave(lv *level, c *chunk, f *flush) error {
	w, err := s.tryImage(lv, c, f)
	if w != nil {
		s.writes.add(w)
	}
	return err
}

// tryImage keeps one broken chunk from stopping the others, which matters after a crash.
func (s *Service) tryImage(lv *level, c *chunk, f *flush) (w *write, err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("copy chunk %d %d of %s: %v\n%s", c.pos.X, c.pos.Z, lv.Dim.Key, v, debug.Stack())
		}
	}()
	if s.changed(lv, c) {
		w = s.image(lv, c, s.opt.Entities.Freeze(lv.Level, c.pos), f)
	}
	return w, nil
}

func (s *Service) collect() {
	for w := s.inbox.nextWrite(); w != nil; w = s.inbox.nextWrite() {
		s.written(w)
	}
}

// follow makes f wait for everything that is on its way to the disk, in one level or in all for nil. What has failed until then is known
// afterwards, so that f can follow another attempt.
func (s *Service) follow(f *flush, lv *level) {
	for s.collect(); !s.writes.join(f, lv, s.inbox.noWrites); s.collect() {
	}
}

// changed reports whether a chunk may differ from its file. Entities move without a trace, so chunks with entities always may, and only
// image finds out.
func (s *Service) changed(lv *level, c *chunk) bool {
	return c.column.Status == world.Full && (c.column.Dirty || c.mobs || len(lv.Ents.InChunk(c.pos)) > 0)
}

// save writes a chunk, and returns false when its file has all of it.
func (s *Service) save(lv *level, c *chunk) bool {
	return s.write(lv, c, s.opt.Entities.Freeze(lv.Level, c.pos))
}

// write is save with the entities as they are to be saved.
func (s *Service) write(lv *level, c *chunk, mobs []*nbt.Compound) bool {
	w := s.image(lv, c, mobs)
	if w != nil {
		s.writes.add(w)
	}
	return w != nil
}

// image copies a chunk for the disk, or returns nil when that has all of it or is about to. All saving that is under way waits for the copy,
// because the chunk counts as unchanged from now on.
func (s *Service) image(lv *level, c *chunk, mobs []*nbt.Compound, flushes ...*flush) *write {
	herd := s.herd(c, mobs)
	c.stale = false
	if !c.column.Dirty && c.herd == herd {
		return nil
	}
	flushes = slices.Concat(s.flushes, flushes)
	w := &write{level: lv, chunk: c, image: s.opt.Store.Freeze(c.column, mobs), flushes: flushes}
	c.mobs, c.herd = len(mobs) > 0, herd
	c.column.Dirty = false
	c.last = w
	for _, f := range flushes {
		f.open.Add(1)
	}
	return w
}

// herd returns what stands for these entities, also when there are none, and for how long players have been near.
func (s *Service) herd(c *chunk, mobs []*nbt.Compound) [sha256.Size]byte {
	s.scratch = binary.BigEndian.AppendUint64(s.scratch[:0], uint64(c.column.Inhabited))
	for _, m := range mobs {
		s.scratch = nbt.AppendValue(s.scratch, m)
	}
	return sha256.Sum256(s.scratch)
}

// written follows up on an image that has been handed to the disk. The tick goroutine may have done so before it came out of the inbox.
func (s *Service) written(w *write) {
	if w.settled {
		return
	}
	w.settled = true
	c, lv := w.chunk, w.level
	last, file := c.last == w, fileOf(lv, c.pos)
	if w.err != nil {
		s.trouble(file, w.err)
		switch {
		case last && c.state == leaving:
			s.stuck = append(s.stuck, w)
		case last:
			c.last, c.column.Dirty = nil, true
		}
		return
	}
	if s.failing[file] {
		delete(s.failing, file)
		if len(s.failing) == 0 {
			s.loads.frozen.Store(false)
			s.healed = s.now
		}
		s.requeue(nil)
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

// trouble stops everything that needs a region file until it can be written again. The other files are still saved.
func (s *Service) trouble(file fileKey, err error) {
	if s.reported == 0 || s.now >= s.reported+repeatWarning {
		s.reported = max(s.now, 1)
		s.log.Errorf("Chunks cannot be saved. They stay in memory, and no new ones are made until it works again: %v", err)
	}
	if len(s.failing) == 0 {
		s.probeAt = s.now + retryAfter
	}
	s.failing[file] = true
	s.loads.frozen.Store(true)
}

func (s *Service) fails(lv *level, p geom.ChunkPos) bool {
	return len(s.failing) > 0 && s.failing[fileOf(lv, p)]
}

// probe tries a write to every broken file every ten seconds. On a full disk some may still succeed, so that nothing has failed for as long
// before anybody hears that it is over.
func (s *Service) probe() {
	if s.reported != 0 && len(s.failing) == 0 && s.now >= s.healed+retryAfter {
		s.reported = 0
		s.log.Infof("The world can be saved again")
	}
	if len(s.failing) == 0 || s.now < s.probeAt {
		return
	}
	idle := s.writes.bytes.Load() == 0
	s.collect()
	s.probeAt = s.now + retryAfter
	tried := map[fileKey]bool{}
	for _, w := range s.stuck {
		tried[fileOf(w.level, w.chunk.pos)] = true
	}
	s.requeue(nil)
	for _, lv := range s.open {
		for _, c := range lv.loaded {
			if f := fileOf(lv, c.pos); s.failing[f] && !tried[f] && s.changed(lv, c) {
				tried[f] = s.save(lv, c)
			}
		}
	}
	for f := range s.failing {
		if !tried[f] && idle { // nothing is left to write there
			delete(s.failing, f)
			s.healed = s.now
		}
	}
	s.loads.frozen.Store(len(s.failing) > 0)
}

// requeue tries the images of unloaded chunks again, those of one level or all for nil.
func (s *Service) requeue(lv *level, flushes ...*flush) {
	stuck := s.stuck
	s.stuck = nil
	flushes = slices.Concat(s.flushes, flushes)
	for _, w := range stuck {
		if lv != nil && w.level != lv {
			s.stuck = append(s.stuck, w)
			continue
		}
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
func (s *Service) SaveAll(sync bool, done func(error)) { s.saveAll(sync, true, done) }

// SaveOwn is SaveAll for the levels that are saved by themselves.
func (s *Service) SaveOwn(done func(error)) { s.saveAll(false, false, done) }

func (s *Service) saveAll(sync, manual bool, done func(error)) {
	open, order := slices.Clone(s.open), s.order()
	f := newFlush(func(err error) {
		if !manual {
			s.post(func() { done(err) })
			return
		}
		s.returnAll(usual, order, open, func(ctx context.Context, failure error) {
			err := errors.Join(err, failure)
			if sync && err == nil {
				for _, lv := range open {
					err = errors.Join(err, s.opt.Store.Sync(ctx, lv.Dim))
				}
			}
			s.post(func() { done(err) })
		})
	})
	s.follow(f, nil)
	first := len(s.flushes) == 0
	s.flushes = append(s.flushes, f)
	s.requeue(nil)
	for _, lv := range s.open {
		switch {
		case manual || !lv.manual:
			s.newRound(lv)
		case first:
			lv.unsaved = lv.unsaved[:0]
		}
	}
}

// order returns the number for somebody who wants everything in the files, whether levels are saved by themselves or not.
func (s *Service) order() uint64 {
	s.orders++
	return s.orders
}

// returnAll puts what was kept aside while levels were not saved by themselves into their files. That can take minutes, and small machines
// have only one worker for everything in the background, so each region file waits for its turn. Any goroutine may call it, and done comes
// from another one.
func (s *Service) returnAll(prio int, order uint64, levels []*level, done func(context.Context, error)) {
	var errs []error
	var next func(context.Context, func())
	next = func(ctx context.Context, _ func()) {
		for ; len(levels) > 0; levels = levels[1:] {
			if levels[0].closed.Load() {
				continue
			}
			d := levels[0].Dim
			switch more, err := s.opt.Store.Return(ctx, d, order); {
			case err != nil:
				errs = append(errs, fmt.Errorf("put what was kept aside of %s into its files: %w", d.Key, err))
			case more:
				s.opt.Background.Go(context.Background(), prio, next)
				return
			}
		}
		done(ctx, errors.Join(errs...))
	}
	s.opt.Background.Go(context.Background(), prio, next)
}

// SaveLevel returns when the device has everything in a level. Plugin threads are served meanwhile.
func (s *Service) SaveLevel(ctx context.Context, l *tick.Level) error {
	if err := s.WriteLevel(ctx, l); err != nil {
		return err
	}
	return s.offTick(ctx, func() error { return s.opt.Store.Sync(ctx, l.Dim) })
}

// WriteLevel is SaveLevel without the device: whoever reads the files finds everything in them.
func (s *Service) WriteLevel(ctx context.Context, l *tick.Level) error {
	lv := s.of(l)
	if lv.closed.Load() {
		return ErrClosed
	}
	if err := s.settleLevel(ctx, lv, true); err != nil {
		return fmt.Errorf("save %s: %w", lv.Dim.Key, err)
	}
	return nil
}

func (s *Service) AutoSave() bool { return !s.manual }

// SetAutoSave says whether levels are saved by themselves, those that are open and all that come. The files of those that are not stay as
// they are, also when chunks leave the memory, until somebody asks for a save.
func (s *Service) SetAutoSave(on bool) {
	s.manual = !on
	for _, lv := range s.open {
		s.setSaves(lv, on)
	}
}

// Saves reports whether a level is saved by itself, and SetSaves changes that for it alone.
func (s *Service) Saves(l *tick.Level) bool        { return !s.of(l).manual }
func (s *Service) SetSaves(l *tick.Level, on bool) { s.setSaves(s.of(l), on) }

func (s *Service) setSaves(lv *level, on bool) {
	if lv.closed.Load() || lv.manual != on {
		return
	}
	lv.manual = !on
	if s.opt.Store.Hold(lv.Dim, !on); on {
		s.giveBack(lv)
	}
}

// giveBack puts what was kept aside of a level into its files again, and comes back later when that fails.
func (s *Service) giveBack(lv *level) {
	lv.owes = 0
	s.returnAll(usual, 0, []*level{lv}, func(_ context.Context, err error) {
		if err == nil {
			return
		}
		s.post(func() {
			if lv.closed.Load() {
				return
			}
			s.log.Errorf("The files of %s do not have everything yet since save-off: %v", lv.Dim.Key, err)
			lv.owes = s.now + repeatWarning
		})
	})
}

func (s *Service) giveBackLate() {
	for _, lv := range s.open {
		if lv.owes > 0 && s.now >= lv.owes {
			s.giveBack(lv)
		}
	}
}

// newRound lists the chunks to look at. Those that come later were just read or made and can wait for the next round.
func (s *Service) newRound(lv *level) {
	lv.unsaved = lv.unsaved[:0]
	for _, c := range lv.loaded {
		lv.unsaved = append(lv.unsaved, c.pos)
	}
	lv.roundEnds = s.now + uint64(max(s.opt.AutoSave(lv.Dim), 1))
}

// ages notes a chunk that belongs to another one which is on the disk already.
func (s *Service) ages(level int16, p geom.ChunkPos) {
	lv := s.levels[level]
	if c := lv.chunks[p]; c != nil && !c.stale && !lv.closed.Load() && !lv.manual {
		c.stale = true
		s.stale.push(spot{lv, p})
	}
}

// saveStale saves the chunks that follow others.
func (s *Service) saveStale(until time.Duration) {
	s.opt.Entities.Stale(s.aged)
	for n := s.stale.len(); n > 0 && !s.writes.full() && s.opt.Clock() < until; n-- {
		at := s.stale.pop()
		c := at.level.chunks[at.pos]
		if c == nil || !c.stale {
			continue
		}
		if c.stale = false; c.state == loaded && !at.level.closed.Load() && !s.fails(at.level, at.pos) && s.changed(at.level, c) {
			s.save(at.level, c)
		}
	}
}

// saveSome spreads each round of automatic saving over its interval. After SaveAll it goes as fast as the tick allows.
func (s *Service) saveSome(until time.Duration) {
	s.saveStale(until)
	open := false
	for _, lv := range s.open {
		if len(s.flushes) == 0 && (lv.manual || s.opt.AutoSave(lv.Dim) <= 0) {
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
		for ; n > 0 && !s.writes.full() && s.opt.Clock() < until; n-- {
			last := len(lv.unsaved) - 1
			p := lv.unsaved[last]
			lv.unsaved = lv.unsaved[:last]
			switch c := lv.chunks[p]; {
			case c == nil || c.state != loaded || !s.changed(lv, c):
			case len(s.flushes) == 0 && s.fails(lv, p): // until somebody asks for it
			default:
				s.save(lv, c)
			}
		}
		open = open || len(lv.unsaved) > 0
	}
	if !open {
		for _, f := range s.flushes {
			f.finish(nil)
		}
		s.flushes = nil
	}
}
