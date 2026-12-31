package frame

import (
	"bytes"
	"errors"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

func framer(tb testing.TB, workers, threshold int) *Framer {
	tb.Helper()
	f, err := NewFramer(workers, 1, threshold, func(size int) *buf.Frame { return &buf.Frame{B: make([]byte, 0, size)} })
	if err != nil {
		tb.Fatal(err)
	}
	return f
}

func batch(packets ...[]byte) []byte {
	b := wire.BeginBatch(nil)
	for _, p := range packets {
		var at int
		b, at = wire.BeginPart(b)
		b = wire.EndPart(append(b, p...), at)
	}
	return b
}

func readAll(t *testing.T, stream []byte, threshold int) (out [][]byte) {
	t.Helper()
	r := NewReader(bytes.NewReader(stream), MaxPacket)
	r.SetCompression(threshold)
	for {
		p, err := r.Next()
		if err != nil {
			return out
		}
		out = append(out, bytes.Clone(p))
	}
}

func TestFramer(t *testing.T) {
	small, large := []byte{1, 2, 3}, bytes.Repeat([]byte{4, 5}, 5000)
	for _, threshold := range []int{-1, 0, 256} {
		f := framer(t, 2, threshold)
		b, err := f.Append(1, []byte("x"), batch(small, large, small))
		if err != nil {
			t.Fatal(err)
		}
		shared, err := f.Shared(0, batch(small, large, small))
		if err != nil || b[0] != 'x' || !bytes.Equal(shared.B, b[1:]) {
			t.Fatalf("threshold %d: shared and appended frames differ, %v", threshold, err)
		}
		got := readAll(t, b[1:], threshold)
		if len(got) != 3 || !bytes.Equal(got[0], small) || !bytes.Equal(got[1], large) || !bytes.Equal(got[2], small) {
			t.Errorf("threshold %d: %d packets came back", threshold, len(got))
		}
		if shared, err := f.Shared(0, nil); err != nil || len(shared.B) != 0 {
			t.Errorf("threshold %d: an empty packet gave %v, %v", threshold, shared, err)
		}
		if b, err := f.Append(0, []byte("x"), nil); err != nil || string(b) != "x" {
			t.Errorf("threshold %d: an empty packet gave %x, %v", threshold, b, err)
		}
	}
	f := framer(t, 1, 256)
	if b, err := f.Append(0, []byte("x"), batch(small, make([]byte, MaxPacket+1))); !errors.Is(err, ErrLength) || string(b) != "x" {
		t.Errorf("oversized packet: %d bytes, %v", len(b), err)
	}
	if _, err := f.Shared(0, make([]byte, MaxPacket+1)); !errors.Is(err, ErrLength) {
		t.Errorf("oversized shared packet: %v", err)
	}
	if _, err := NewFramer(1, 99, 256, nil); err == nil {
		t.Error("level 99 was accepted")
	}
}

func TestFramerWorkers(t *testing.T) {
	f := framer(t, 4, 64)
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Go(func() {
			var b []byte
			for i := range 200 {
				packet := bytes.Repeat([]byte{byte(w), byte(i)}, 100)
				var err error
				if b, err = f.Append(w, b[:0], packet); err != nil {
					t.Error(err)
					return
				}
				if got := readAll(t, b, 64); len(got) != 1 || !bytes.Equal(got[0], packet) {
					t.Errorf("worker %d packet %d is damaged", w, i)
					return
				}
			}
		})
	}
	wg.Wait()
}

func TestPlainFrameSharesStorageWithPacket(t *testing.T) {
	e, err := NewEncoder(1)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{1, 126, 127, 128, 16382, 16383, 16384} {
		want := bytes.Repeat([]byte{42}, n)
		for _, limit := range []int{-1, n + 1} {
			for offset := range 4 {
				b := make([]byte, n+10)
				copy(b, "abc")
				packet := b[3+offset : 3+offset+n]
				copy(packet, want)
				framed, err := e.Append(b[:3], packet, limit)
				if err != nil || !bytes.HasPrefix(framed, []byte("abc")) {
					t.Fatalf("size %d, threshold %d: lost the prefix, %v", n, limit, err)
				}
				got := readAll(t, framed[3:], limit)
				if len(got) != 1 || !bytes.Equal(got[0], want) {
					t.Errorf("size %d, threshold %d, offset %d: damaged packet", n, limit, offset)
				}
			}
		}
	}
}

func TestPlainFrameAllocatesOnlyTheResult(t *testing.T) {
	e, err := NewEncoder(1)
	if err != nil {
		t.Fatal(err)
	}
	packet := make([]byte, 160)
	var b []byte
	if n := testing.AllocsPerRun(100, func() { b, err = e.Append(nil, packet, 256) }); n > 1 || err != nil || len(b) != 163 {
		t.Fatalf("%v allocations for %d bytes, %v", n, len(b), err)
	}
}

func TestFramerDoesNotAllocate(t *testing.T) {
	f := framer(t, 1, 256)
	b := make([]byte, 0, 8192)
	for name, packet := range map[string][]byte{"plain": make([]byte, 40), "compressed": make([]byte, 4000), "batch": batch([]byte{1}, []byte{2, 3})} {
		if n := testing.AllocsPerRun(100, func() { b, _ = f.Append(0, b[:0], packet) }); n != 0 {
			t.Errorf("%s: %v allocations", name, n)
		}
	}
}
