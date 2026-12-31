package frame

import (
	"bytes"
	"encoding/binary"
	"hash/maphash"
	"math/rand/v2"
	"sync"
	"testing"
)

// The reference has no admission policy, hash table or pool.
func reference(d *deflater, dst, p []byte, threshold int) ([]byte, error) {
	if threshold < 0 || len(p) < threshold {
		return appendPlain(dst, p, threshold)
	}
	return d.append(dst, p)
}

func TestReuseAgainstDeflater(t *testing.T) {
	rng := rand.New(rand.NewPCG(8, 19))
	for _, level := range []int{0, 1, 6} {
		e, err := NewEncoder(level)
		if err != nil {
			t.Fatal(err)
		}
		d, _ := newDeflater(level)
		for _, size := range []int{0, 1, 127, 128, 255, 256, 4096, 4097, 32768, 65536, 65537} {
			p := make([]byte, size)
			for i := range p {
				p[i] = byte(rng.IntN(16))
			}
			for _, threshold := range []int{0, size, size + 1, -1, 0, 1, 256, 0} {
				got, err := e.Append([]byte("prefix"), p, threshold)
				want, expected := reference(d, []byte("prefix"), p, threshold)
				if err != expected || !bytes.Equal(got, want) {
					t.Fatalf("level %d size %d threshold %d: %v, expected %v", level, size, threshold, err, expected)
				}
				clear(got) // writers encrypt in place
			}
		}
	}
}

func TestAdmissionAndCollision(t *testing.T) {
	e, _ := NewEncoder(1)
	p := bytes.Repeat([]byte{7}, 512)
	original := bytes.Clone(p)
	if hit, slot := e.reuse.lookup(p); hit != nil || slot != nil {
		t.Fatal("saved a first sighting")
	}
	// The second sighting can overwrite its own input while emitting a frame.
	got, err := e.Append(p[:0], p, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := bytes.Clone(got)
	clear(p)
	if hit, _ := e.reuse.lookup(original); !bytes.Equal(hit, want) {
		t.Fatal("cached data still aliases the caller")
	}
	// Force even the full admission fingerprint to match a different body.
	p = bytes.Clone(original)
	p[len(p)-1]++
	key := maphash.Bytes(e.reuse.seed, p)
	slot := &e.reuse.small[key%uint64(len(e.reuse.small))]
	slot.candidate.Store(key)
	slot.ready.Store(&compressedFrame{original, want})
	if hit, replace := e.reuse.lookup(p); hit != nil || replace != slot {
		t.Fatal("collision returned a different player's frame")
	}
	if hit, slot := e.reuse.lookup(make([]byte, 65537)); hit != nil || slot != nil {
		t.Fatal("oversized entry")
	}
}

func TestConcurrentReuse(t *testing.T) {
	e, _ := NewEncoder(1)
	var wg sync.WaitGroup
	for id := range 8 {
		wg.Go(func() {
			d, _ := newDeflater(1)
			p := make([]byte, 1024)
			for i := range 400 {
				// A mixture of repeated broadcast packets and private mutations.
				binary.LittleEndian.PutUint32(p, uint32(i%5))
				if i%3 == 0 {
					p[777] = byte(id)
				} else {
					p[777] = 0
				}
				got, err := e.Append(nil, p, 256)
				want, expected := d.append(nil, p)
				if err != expected || !bytes.Equal(got, want) {
					t.Errorf("different packet for writer %d at step %d", id, i)
					return
				}
				clear(got)
			}
		})
	}
	wg.Wait()
}

func FuzzCompressedReuse(f *testing.F) {
	f.Add([]byte("same body"), uint16(1))
	f.Add(bytes.Repeat([]byte{1, 2, 3}, 200), uint16(256))
	e, _ := NewEncoder(1)
	d, _ := newDeflater(1)
	f.Fuzz(func(t *testing.T, p []byte, threshold uint16) {
		if len(p) > 65537 {
			t.Skip()
		}
		body := bytes.Clone(p)
		for _, limit := range []int{0, 0, 0, int(threshold), -1, 0, 0, 0} {
			if limit == -1 && len(body) != 0 {
				body[len(body)/2] ^= 1
			}
			got, err := e.Append(nil, body, limit)
			want, expected := reference(d, nil, body, limit)
			if err != expected || !bytes.Equal(got, want) {
				t.Fatalf("size %d threshold %d: %v, expected %v", len(body), limit, err, expected)
			}
			clear(got)
		}
	})
}
