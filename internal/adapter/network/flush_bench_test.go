package network

import (
	"runtime"
	"syscall"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

type discardSend struct{ syscall.RawConn }

func (discardSend) Write(attempt func(uintptr) bool) error {
	attempt(0)
	return nil
}

// BenchmarkEncryptedFlush measures a single writer with the publisher's groups
// of eight. Leave out socket costs and the client's decryption.
func BenchmarkEncryptedFlush(b *testing.B) {
	for _, tc := range []struct {
		name         string
		frames, size int
	}{
		{"broadcast", 49, 240},
		{"chunk", 1, 24 << 10},
		{"uneven", 0, 0},
	} {
		b.Run(tc.name, func(b *testing.B) {
			o := options(b, false)
			o.Writers = 1
			n := newNetwork(b, o)
			var frames []*buf.Frame
			for range tc.frames {
				f := buf.Get(tc.size)
				f.B = f.B[:tc.size]
				clear(f.B)
				frames = append(frames, f)
				defer f.Release()
			}
			var links [64]port.Link
			var own [len(links)][]byte
			total := 0
			for i := range links {
				key := [16]byte{byte(i)}
				c, _ := crypt.NewEncrypter(key[:], key[:])
				l := &link{Network: n, encrypt: c, raw: discardSend{}, begun: true}
				l.attempt = func(uintptr) bool {
					l.sent = len(l.output)
					return true
				}
				links[i] = l
				if tc.frames == 0 {
					size := 40 + i*179%1200
					if i%8 == 0 {
						size = 9000
					}
					own[i] = make([]byte, size)
				}
				total += tc.frames*tc.size + len(own[i])
			}
			tick := func() {
				for i, l := range links[:] {
					for _, f := range frames {
						port.QueueShared(l, f)
					}
					if own[i] != nil {
						l.QueueOwn(own[i])
					}
					if i%8 == 7 {
						n.Flush(0, links[i-7:i+1])
					}
				}
				n.Dispatch()
				for {
					runtime.Gosched()
					n.mail.mu.Lock()
					done := n.mail.writers == 0
					n.mail.mu.Unlock()
					if done {
						return
					}
				}
			}
			for range 4 {
				tick()
			}
			b.SetBytes(int64(total))
			b.ReportAllocs()
			for b.Loop() {
				tick()
			}
		})
	}
}
