package session

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

const (
	savesAtOnce = 8  // most of the time goes into waiting for the disk
	savesInRush = 32 // while somebody waits for all
	retryAfter  = 10 * time.Second
)

// saver writes player data, several files at once. What is not on the disk yet stays in memory, and somebody who comes back gets that.
type saver struct {
	store      port.PlayerStore
	log        tick.Logger
	retryAfter time.Duration

	mu      sync.Mutex
	pending map[[16]byte]*nbt.Compound
	queue   [][16]byte            // to be written now
	writing map[[16]byte]struct{} // not in the queue, so that an old file never replaces a newer one
	failed  [][16]byte            // to be tried again later
	flushes []*flush
	loans   map[[16]byte][]*loan
}

// loan is the data of a player as somebody has read it. There is newer data when it is stale.
type loan struct {
	id    [16]byte
	data  *nbt.Compound
	stale bool
}

func newSaver(store port.PlayerStore, log tick.Logger) *saver {
	return &saver{store: store, log: log, retryAfter: retryAfter, pending: map[[16]byte]*nbt.Compound{}, writing: map[[16]byte]struct{}{},
		loans: map[[16]byte][]*loan{}}
}

// flush waits until all data that was pending when it began has been tried.
type flush struct {
	left map[[16]byte]struct{}
	errs []error
	done func(error)
}

func (s *saver) put(id [16]byte, data *nbt.Compound) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending[id] = data
	for _, l := range s.loans[id] {
		l.stale, l.data = true, nil
	}
	s.enqueue(id)
	s.start()
}

func (s *saver) enqueue(id [16]byte) {
	if _, busy := s.writing[id]; !busy && !slices.Contains(s.queue, id) {
		s.queue = append(s.queue, id)
	}
}

// flush calls done, from any goroutine, with the errors of what could not be written.
func (s *saver) flush(done func(error)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.pending) == 0 {
		go done(nil)
		return
	}
	f := &flush{left: map[[16]byte]struct{}{}, done: done}
	for id := range s.pending {
		f.left[id] = struct{}{}
		s.enqueue(id)
	}
	s.failed = nil
	s.flushes = append(s.flushes, f)
	s.start()
}

func (s *saver) start() {
	most := savesAtOnce
	if len(s.flushes) > 0 {
		most = savesInRush
	}
	for len(s.queue) > 0 && len(s.writing) < most {
		id := s.queue[0]
		s.queue = s.queue[1:]
		if data, waits := s.pending[id]; waits {
			s.writing[id] = struct{}{}
			go s.write(id, data)
		}
	}
}

func (s *saver) write(id [16]byte, data *nbt.Compound) {
	err := work.Protected(func() error { return s.store.Save(context.Background(), id, data) })
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.writing, id)
	if err != nil {
		err = saveError(id, err)
		if len(s.failed) == 0 { // a full disk fails everybody
			s.log.Errorf("Cannot %v. The data of all who are not saved stays in memory for another try", err)
		}
	}
	if s.pending[id] == data {
		s.tried(id, err)
	} else {
		s.enqueue(id)
	}
	s.start()
}

func saveError(id [16]byte, err error) error {
	return fmt.Errorf("save player %s: %w", entity.UUID(id).String(), err)
}

func (s *saver) tried(id [16]byte, err error) {
	if err == nil {
		delete(s.pending, id)
	} else {
		if len(s.failed) == 0 {
			time.AfterFunc(s.retryAfter, s.again)
		}
		s.failed = append(s.failed, id)
	}
	s.flushes = slices.DeleteFunc(s.flushes, func(f *flush) bool {
		if _, waits := f.left[id]; !waits {
			return false
		}
		delete(f.left, id)
		f.errs = append(f.errs, err)
		if len(f.left) > 0 {
			return false
		}
		go f.done(errors.Join(f.errs...))
		return true
	})
}

func (s *saver) again() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, id := range s.failed {
		s.enqueue(id)
	}
	s.failed = nil
	s.start()
}

// load returns the newest data of a player, nil for somebody new.
func (s *saver) load(ctx context.Context, id [16]byte) (*nbt.Compound, error) {
	s.mu.Lock()
	data := s.pending[id]
	s.mu.Unlock()
	if data != nil {
		return data.Clone(), nil
	}
	return s.store.Load(ctx, id)
}

// lend is load for somebody who needs the data only later. What comes back has to be given back.
func (s *saver) lend(ctx context.Context, id [16]byte) (l *loan, data *nbt.Compound, err error) {
	l = &loan{id: id}
	s.mu.Lock()
	s.loans[id] = append(s.loans[id], l)
	s.mu.Unlock()
	data, err = s.load(ctx, id)
	s.mu.Lock()
	defer s.mu.Unlock()
	if !l.stale {
		l.data = data
	}
	return l, data, err
}

// giveBack forgets the data. It may be called again.
func (s *saver) giveBack(l *loan) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l.stale, l.data = true, nil
	if left := slices.DeleteFunc(s.loans[l.id], func(o *loan) bool { return o == l }); len(left) > 0 {
		s.loans[l.id] = left
	} else {
		delete(s.loans, l.id)
	}
}

// renew lends the same to somebody else, who gives it back alone. It is false when there is something newer by now.
func (s *saver) renew(l *loan) (*loan, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if l.stale {
		return nil, false
	}
	next := &loan{id: l.id, data: l.data}
	s.loans[l.id] = append(s.loans[l.id], next)
	return next, true
}

// use returns what was lent, unless there is something newer by now.
func (s *saver) use(l *loan) (data *nbt.Compound, ok bool) {
	s.mu.Lock()
	data, ok = l.data, !l.stale
	s.mu.Unlock()
	s.giveBack(l)
	return data, ok
}
