package chunks

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestReadersDoNotStopLoading has many threads that read chunks all the time, as plugins that draw maps do.
func TestReadersDoNotStopLoading(t *testing.T) {
	f := open(t)
	f.disk.pace(func() time.Duration { return 200 * time.Microsecond })
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	const readers = 32
	var reads atomic.Int32
	var crowd sync.WaitGroup
	for i := range int32(readers) {
		crowd.Go(func() {
			for ctx.Err() == nil {
				if c, err := f.Peek(ctx, f.level(0), at(500+i, 0), true); err == nil {
					reads.Add(1)
					c.Release()
				}
			}
		})
	}
	f.until("the crowd", func() bool { f.engine.Serve(); return reads.Load() > readers })
	f.Ticket(f.level(0), at(0, 0), 2, -1)
	f.until("the chunks", func() bool { f.engine.Serve(); return f.allIn(at(0, 0), 2) })
	cancel()
	crowd.Wait()
	must(t, f.Close())
	f.loads.mu.Lock()
	defer f.loads.mu.Unlock()
	if n := len(f.loads.lights); n > 2*3+1 {
		t.Errorf("%d light workers were made", n)
	}
}

func TestPeekWhileTheLastImageFails(t *testing.T) {
	f := open(t)
	l := f.level(0)
	_, err := f.Load(t.Context(), l, at(0, 0), true)
	must(t, err)
	must(t, f.save())
	f.put(geom.BlockPos{X: 1, Y: 1, Z: 1}, stone)
	f.disk.pace(func() time.Duration { return 30 * time.Millisecond })
	f.disk.set(func() { f.disk.fail = errors.New("disk full") })
	f.Unload(l, at(0, 0))
	f.tick()
	done := make(chan struct{})
	go func() {
		defer close(done)
		c, err := f.Peek(t.Context(), l, at(0, 0), false)
		if err == nil {
			t.Errorf("got block %d of an old image", c.Get(1, 1, 1))
			c.Release()
		} else if !errors.Is(err, ErrStorage) {
			t.Errorf("got %v", err)
		}
	}()
	must(t, f.engine.Wait(t.Context(), done))
}

func TestCloseWithWaitingReaders(t *testing.T) {
	f := open(t)
	gate := make(chan struct{})
	f.disk.set(func() { f.disk.gate = gate })
	const readers = 20
	errs := make(chan error, readers)
	for i := range int32(readers) {
		go func() {
			c, err := f.Peek(context.Background(), f.level(0), at(i, 0), true)
			if err == nil {
				c.Release()
			}
			errs <- err
		}()
	}
	for len(f.disk.order()) < 3 {
		f.engine.Serve()
		time.Sleep(time.Millisecond)
	}
	time.AfterFunc(5*time.Millisecond, func() { close(gate) })
	must(t, f.Close())
	canceled := 0
	for left := readers; left > 0; {
		select {
		case err := <-errs:
			if left--; errors.Is(err, context.Canceled) {
				canceled++
			} else if err != nil {
				t.Errorf("got %v", err)
			}
		case <-time.After(time.Millisecond):
			f.engine.Serve() // one of them may ask only now
		}
	}
	if canceled < readers-6 {
		t.Errorf("only %d readers were sent away", canceled)
	}
}
