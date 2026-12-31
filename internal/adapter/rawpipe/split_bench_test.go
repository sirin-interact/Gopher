package rawpipe

import (
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
)

var queueSample byte

// Compare both revisions with the same synchronous, copying consumer.
// A batch contains less than markEvery in accounted traffic unless an
// individual packet alone crosses it. Settle the marks between batches.
func BenchmarkQueuedFrames(b *testing.B) {
	for _, tc := range []struct {
		name               string
		n, size, threshold int
	}{
		{"tiny", 96, 32, 256}, {"small", 64, 160, 256}, {"largePlain", 1, 65536, -1}, {"largeZlib", 1, 65536, 256},
	} {
		b.Run(tc.name, func(b *testing.B) {
			h, err := New(1)
			if err != nil {
				b.Fatal(err)
			}
			c := newConn(h, 17, nil)
			c.answer(1)
			c.Compress(tc.threshold, true)
			rng := rand.New(rand.NewPCG(865, 37))
			body := make([]byte, tc.size)
			dst := make([]byte, len(body))
			h.Attach(func(method uint16, _ uint32, body []byte) bool {
				if method == ring.PacketOut {
					copy(dst, body)
				}
				return true
			})
			var batch []byte
			for range tc.n {
				for i := range body {
					body[i] = byte(rng.IntN(8))
				}
				batch, err = h.frames.Append(batch, body, tc.threshold)
				if err != nil {
					b.Fatal(err)
				}
			}
			b.SetBytes(int64(len(batch)))
			b.ReportAllocs()
			for b.Loop() {
				if err := c.Queue(batch); err != nil {
					b.Fatal(err)
				}
				c.marks = c.marks[:0]
				c.flying, c.unmarked, h.flow.total = 0, 0, 0
			}
			queueSample = dst[0]
		})
	}
}
