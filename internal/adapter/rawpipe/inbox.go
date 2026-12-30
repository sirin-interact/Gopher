package rawpipe

import (
	"os"
	"sync"
	"sync/atomic"
	"time"
)

const (
	inboxSlow  = 256 << 10 // the client has to wait beyond this
	inboxLimit = 16 << 20  // plugins cannot be made to wait
	keepBuffer = 64 << 10
)

// inbox holds what the server has not read yet. Like a socket it has a deadline.
type inbox struct {
	mu       sync.Mutex
	changed  sync.Cond
	b        []byte
	read     int
	err      error
	deadline time.Time
	timer    *time.Timer

	hungry  bool        // the server waits for more
	passing int         // packets that are still with the plugins
	open    atomic.Bool // no need to take turns any more
}

func (i *inbox) init() {
	i.changed.L = &i.mu
	i.timer = time.AfterFunc(time.Hour, func() {
		i.mu.Lock()
		defer i.mu.Unlock()
		i.changed.Broadcast()
	})
	i.timer.Stop()
}

func (i *inbox) Read(p []byte) (int, error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	for {
		if !i.deadline.IsZero() {
			wait := time.Until(i.deadline)
			if wait <= 0 {
				return 0, os.ErrDeadlineExceeded
			}
			i.timer.Reset(wait)
		}
		if n := copy(p, i.b[i.read:]); n > 0 {
			if i.read += n; i.read == len(i.b) {
				i.b, i.read = i.b[:0], 0
				if cap(i.b) > keepBuffer {
					i.b = nil
				}
				i.changed.Broadcast()
			}
			return n, nil
		}
		if i.err != nil {
			return 0, i.err
		}
		if !i.hungry {
			i.hungry = true
			i.changed.Broadcast()
		}
		i.changed.Wait()
	}
}

// rest waits until the server has dealt with everything so far and wants more.
func (i *inbox) rest() {
	if i.open.Load() {
		return
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	for i.err == nil && !i.open.Load() && (!i.hungry || i.passing > 0) {
		i.changed.Wait()
	}
}

func (i *inbox) expect(packets int) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.passing += packets
	i.changed.Broadcast()
}

func (i *inbox) hurry() {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.open.Store(true)
	i.changed.Broadcast()
}

func (i *inbox) setDeadline(t time.Time) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.deadline = t
	i.changed.Broadcast()
}

// put adds bytes with add. The client waits while the server is behind, plugins get an error.
func (i *inbox) put(patient bool, add func(b []byte) ([]byte, error)) error {
	i.mu.Lock()
	defer i.mu.Unlock()
	for patient && i.err == nil && len(i.b)-i.read > inboxSlow {
		i.changed.Wait()
	}
	if i.err != nil {
		return i.err
	}
	if len(i.b)-i.read > inboxLimit {
		return errFlood
	}
	if i.read >= keepBuffer && i.read >= len(i.b)/2 {
		i.b, i.read = i.b[:copy(i.b, i.b[i.read:])], 0
	}
	b, err := add(i.b)
	if err != nil {
		return err
	}
	i.b, i.hungry = b, false
	i.changed.Broadcast()
	return nil
}

// fail ends the inbox. What is in it can still be read. Only the first reason counts.
func (i *inbox) fail(err error) {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.err == nil {
		i.err = err
	}
	i.changed.Broadcast()
}

func (i *inbox) stop() { i.timer.Stop() }
