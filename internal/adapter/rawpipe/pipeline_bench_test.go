package rawpipe

import (
	"encoding/binary"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
)

// Run this unchanged against the parent revision. Mutating the first eight
// bytes models a stream in which every packet has a different sequence ID.
func BenchmarkFrameReuse(b *testing.B) {
	for _, tc := range []struct {
		name   string
		size   int
		change bool
	}{
		{"plain", 64, false}, {"repeat", 1024, false}, {"unique", 1024, true},
		{"repeat16k", 16384, false}, {"unique16k", 16384, true},
	} {
		b.Run(tc.name, func(b *testing.B) {
			h, err := New(1)
			if err != nil {
				b.Fatal(err)
			}
			rng := rand.New(rand.NewPCG(1, 4))
			p := make([]byte, tc.size)
			for i := range p {
				p[i] = byte(rng.IntN(16))
			}
			out := make([]byte, 0, 2*len(p))
			var step uint64
			b.ReportAllocs()
			for b.Loop() {
				if tc.change {
					step++
					binary.LittleEndian.PutUint64(p, step)
				}
				out, err = h.frames.Append(out[:0], p, 256)
				if err != nil {
					b.Fatal(err)
				}
			}
			queueSample = out[0]
		})
	}
}

func BenchmarkArrival(b *testing.B) {
	for _, tc := range []struct {
		name  string
		flags byte
	}{{"direct", 0}, {"diverted", ring.AnswerDivert}} {
		b.Run(tc.name, func(b *testing.B) {
			h, err := New(1)
			if err != nil {
				b.Fatal(err)
			}
			c := newConn(h, 1, nil)
			defer c.in.stop()
			c.answer(tc.flags)
			c.inject = func([]byte) {}
			c.in.hurry()
			p := make([]byte, 48)
			var seen byte
			h.Attach(func(_ uint16, _ uint32, body []byte) bool {
				seen ^= body[0]
				return true
			})
			b.ReportAllocs()
			for b.Loop() {
				if err := c.arrive(p, true); err != nil {
					b.Fatal(err)
				}
				c.in.rest()
				c.in.b = c.in.b[:0]
				if len(c.marks) > 0 {
					c.passed(c.note[:])
				}
			}
			queueSample = seen
		})
	}
}
