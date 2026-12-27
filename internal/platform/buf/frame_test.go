package buf

import (
	"bytes"
	"math/rand/v2"
	"sync"
	"testing"
)

func mustPanic(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Error("no panic")
		}
	}()
	f()
}

func TestGetHasRoom(t *testing.T) {
	for _, n := range []int{0, 1, 255, 256, 257, 5000, 12<<10 + 1, 1 << 20, 1<<20 + 1, 8 << 20} {
		f := Get(n)
		if len(f.B) != 0 || cap(f.B) < n || f.Refs.Load() != 1 {
			t.Errorf("Get(%d): len %d cap %d refs %d", n, len(f.B), cap(f.B), f.Refs.Load())
		}
		if f.Size != 0 && cap(f.B) > 4*max(n, 64) {
			t.Errorf("Get(%d) wastes memory: cap %d", n, cap(f.B))
		}
		f.B = append(f.B, make([]byte, n)...)
		f.Release()
	}
}

func TestReleaseKeepsOnlyMatchingBuffers(t *testing.T) {
	for _, change := range []func(*Frame){
		func(f *Frame) { f.B = append(f.B, make([]byte, 3000)...) },
		func(f *Frame) { f.B = append(f.B, 1, 2, 3)[2:] },
		func(f *Frame) { f.B = nil },
	} {
		for range 100 {
			f := Get(256)
			change(f)
			f.Release()
			g := Get(256)
			if len(g.B) != 0 || cap(g.B) != 256 {
				t.Fatalf("got len %d cap %d", len(g.B), cap(g.B))
			}
			g.Release()
		}
	}
}

func TestMisuseIsCaught(t *testing.T) {
	big := 2 << 20
	f := Get(big)
	f.Release()
	mustPanic(t, f.Release)
	f = Get(big)
	f.Release()
	mustPanic(t, func() { f.Retain(1) })
}

func TestSharedFramesAreNotReusedEarly(t *testing.T) {
	rounds := 20_000
	if raceEnabled {
		rounds = 2_000
	}
	const readers = 4
	var queues [readers]chan *Frame
	var wg sync.WaitGroup
	for i := range queues {
		queues[i] = make(chan *Frame, 64)
		wg.Go(func() {
			for f := range queues[i] {
				if bytes.Count(f.B, f.B[:1]) != len(f.B) {
					t.Error("a frame changed while it was shared")
				}
				f.Release()
			}
		})
	}
	for round := range rounds {
		f := Get(1 + rand.IntN(700))
		f.B = append(f.B, bytes.Repeat([]byte{byte(round)}, 1+rand.IntN(cap(f.B)))...)
		f.Retain(readers)
		for _, q := range queues {
			q <- f
		}
		f.Release()
	}
	for _, q := range queues {
		close(q)
	}
	wg.Wait()
}

func TestFramesDoNotAllocate(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector empties pools at random")
	}
	packet := make([]byte, 5000)
	if n := testing.AllocsPerRun(1000, func() {
		f := Get(len(packet))
		f.B = append(f.B, packet...)
		f.Retain(1)
		f.Release()
		f.Release()
	}); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

func BenchmarkGetRelease(b *testing.B) {
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			Get(6000).Release()
		}
	})
}
