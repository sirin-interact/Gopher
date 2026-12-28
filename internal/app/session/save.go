package session

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"
	"slices"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	savesAtOnce = 8 // most of the time goes into waiting for the disk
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
}

func newSaver(store port.PlayerStore, log tick.Logger) *saver {
	return &saver{store: store, log: log, retryAfter: retryAfter, pending: map[[16]byte]*nbt.Compound{}, writing: map[[16]byte]struct{}{}}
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
	for len(s.queue) > 0 && len(s.writing) < savesAtOnce {
		id := s.queue[0]
		s.queue = s.queue[1:]
		if data, waits := s.pending[id]; waits {
			s.writing[id] = struct{}{}
			go s.write(id, data)
		}
	}
}

func (s *saver) write(id [16]byte, data *nbt.Compound) {
	err := protected(func() error { return s.store.Save(context.Background(), id, data) })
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
	return fmt.Errorf("save player %s: %w", dashed(id), err)
}

// protected turns a panic into an error.
func protected(f func() error) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("panic: %v\n%s", v, debug.Stack())
		}
	}()
	return f()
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
