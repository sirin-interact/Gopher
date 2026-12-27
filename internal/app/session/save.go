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
	"github.com/sirin-interact/gopher/internal/platform/work"
)

const (
	savePriority = 1
	retryAfter   = 10 * time.Second
)

// saver writes player data one file after the other. What is not on the disk yet stays in memory, and somebody who comes back gets that.
type saver struct {
	store      port.PlayerStore
	background work.Background
	log        tick.Logger
	retryAfter time.Duration

	mu      sync.Mutex
	pending map[[16]byte]*nbt.Compound
	queue   [][16]byte // to be written now
	failed  [][16]byte // to be tried again later
	busy    bool
	flushes []*flush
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
	if !slices.Contains(s.queue, id) {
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
	if !s.busy && len(s.queue) > 0 {
		s.busy = true
		s.background.Go(context.Background(), savePriority, s.work)
	}
}

func (s *saver) work(_ context.Context, slice func()) {
	for {
		s.mu.Lock()
		if len(s.queue) == 0 {
			s.busy = false
			s.mu.Unlock()
			return
		}
		id := s.queue[0]
		s.queue = s.queue[1:]
		data, waits := s.pending[id]
		s.mu.Unlock()
		if !waits {
			continue
		}
		err := protected(func() error { return s.store.Save(context.Background(), id, data) })
		if err != nil {
			err = saveError(id, err)
			s.log.Errorf("Cannot %v. The data stays in memory for another try", err)
		}
		s.tried(id, data, err)
		slice()
	}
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

func (s *saver) tried(id [16]byte, data *nbt.Compound, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending[id] != data {
		return // newer data is in the queue
	}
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
