//go:build linux && (amd64 || arm64)

package network

import (
	"errors"
	"fmt"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func TestReceiveLayout(t *testing.T) {
	if unsafe.Sizeof(ringParams{}) != 120 || unsafe.Sizeof(submission{}) != 64 || unsafe.Sizeof(completion{}) != 16 ||
		unsafe.Offsetof(submission{}.tag) != 32 || unsafe.Offsetof(submission{}.group) != 40 {
		t.Fatal("receive structures differ from linux/io_uring.h")
	}
}

func requireMultishot(t testing.TB) {
	t.Helper()
	r, err := newReceiveRing()
	if err != nil {
		for _, unavailable := range []error{unix.EACCES, unix.EPERM, unix.ENOSYS, unix.EINVAL, unix.EOPNOTSUPP, unix.ENOMEM} {
			if errors.Is(err, unavailable) {
				t.Skipf("io_uring or provided buffers unavailable: %v", err)
			}
		}
		t.Fatal(err)
	}
	r.close()
}

func TestMultishotPlay(t *testing.T) {
	requireMultishot(t)
	for _, secure := range []bool{false, true} {
		t.Run(fmt.Sprintf("encrypted=%v", secure), func(t *testing.T) {
			o := options(t, secure)
			o.Uring, o.Workers = true, 2
			n, d := newNetwork(t, o), newDoor()
			n.lastID.Store(connectionsPerGroup - 4) // four clients on each shard
			stop := start(t, n, d)
			var clients []*client
			var players []*inbox
			for i := range 8 {
				c, p := connect(t, n, d, secure)
				clients = append(clients, c)
				players = append(players, p)
				for seq := range 100 {
					c.add(sentChat, func(w *wire.Writer) { w.String(fmt.Sprint(i, "/", seq)) })
				}
				for len(c.out) > 0 {
					part := c.out[:min(len(c.out), 37)]
					if _, err := c.conn.Write(part); err != nil {
						t.Fatal(err)
					}
					c.out = c.out[len(part):]
				}
			}
			for i, p := range players {
				for seq := range 100 {
					if got := receive(t, p.messages, "chat"); got != (in.Chat{Text: fmt.Sprint(i, "/", seq)}) {
						t.Fatalf("client %d, packet %d: %+v", i, seq, got)
					}
				}
				l := p.link.(*link)
				l.mu.Lock()
				active := l.interrupt != nil
				l.mu.Unlock()
				if !active {
					t.Fatal("socket fell back to ordinary reads")
				}
			}
			// Exercise cancellation while another socket in the same shard stays up.
			players[0].link.Close(text.Plain("done"))
			clients[0].wantDisconnect(t, "done")
			clients[0].conn.Close()
			wantReason(t, receive(t, players[0].closed, "end"), errKicked)
			if err := clients[2].send(sentTickEnd, nil); err != nil {
				t.Fatal(err)
			}
			if got := receive(t, players[2].messages, "tick end"); got != (in.TickEnd{}) {
				t.Fatalf("got %+v", got)
			}
			for _, c := range clients[1:] {
				c.conn.Close()
			}
			stop()
			if n.open.Load() != 0 {
				t.Fatal("connections after shutdown")
			}
		})
	}
}

func TestMultishotReconfiguration(t *testing.T) {
	requireMultishot(t)
	o := options(t, true)
	o.Uring = true
	reconfigureClient(t, o)
}

func TestStoppedShardFallsBack(t *testing.T) {
	requireMultishot(t)
	o := options(t, false)
	o.Uring = true
	n, d := newNetwork(t, o), newDoor()
	start(t, n, d)
	first, p := connect(t, n, d, false)
	if n.readers == nil {
		t.Fatal("no reader")
	}
	if err := first.send(sentTickEnd, nil); err != nil {
		t.Fatal(err)
	}
	receive(t, p.messages, "a packet through the shard")
	n.readers.stop()
	if err := receive(t, p.closed, "first connection to close"); err == nil {
		t.Fatal("missing reason for a stopped reader")
	}
	eventually(t, "an empty network", func() bool { return n.open.Load() == 0 })
	for _, s := range n.readers.(readShards) {
		if s.active != nil || s.queue != nil || s.ring != nil {
			t.Fatal("stopped shard retained its connections")
		}
	}
	c, p := connect(t, n, d, false)
	if err := c.send(sentTickEnd, nil); err != nil {
		t.Fatal(err)
	}
	if got := receive(t, p.messages, "tick end"); got != (in.TickEnd{}) {
		t.Fatal("the fallback lost a message")
	}
}

func TestReceiveRingAbortsActiveRead(t *testing.T) {
	requireMultishot(t)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	r, err := newReceiveRing()
	if err != nil {
		t.Fatal(err)
	}
	defer r.close()
	if err := r.enable(); err != nil {
		t.Fatal(err)
	}
	fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fds[0])
	defer unix.Close(fds[1])
	if err := r.submit(submission{op: opRecv, fd: int32(fds[0]), flags: selectBuffer, priority: recvMultishot, group: bufferGroup, tag: 2}); err != nil {
		t.Fatal(err)
	}
	if err := r.abort(); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadUint32(r.cqTail) != 1 || r.cq[0].result != -int32(unix.ECANCELED) || r.cq[0].flags&cqeMore != 0 {
		t.Fatalf("no terminal cancellation: %+v", r.cq[0])
	}
}

// BenchmarkReceiveCrowd times one burst from all clients through the
// frame reader, decoder and inbox. Both ends are in the same process.
func BenchmarkReceiveCrowd(b *testing.B) {
	for _, clients := range []int{1000, 4096} {
		b.Run(fmt.Sprint(clients), func(b *testing.B) { benchmarkReceiveCrowd(b, clients) })
	}
}

func benchmarkReceiveCrowd(b *testing.B, clients int) {
	if maxConnections() < 2*int64(clients) {
		b.Skip("need room for both ends of the TCP connections")
	}
	for _, native := range []bool{false, true} {
		b.Run(fmt.Sprintf("uring=%v", native), func(b *testing.B) {
			if native {
				requireMultishot(b)
			}
			o := options(b, false)
			o.Uring, o.Workers = native, 4
			n, d := newNetwork(b, o), newDoor()
			n.beatInterval = time.Hour
			start(b, n, d)
			peers := make([]*client, clients)
			recipients := make([]*inbox, clients)
			for i := range peers {
				c, p := connect(b, n, d, false)
				c.add(sentIgnored, func(w *wire.Writer) { w.B = append(w.B, make([]byte, 25)...) })
				c.add(sentTickEnd, nil)
				peers[i], recipients[i] = c, p
			}
			b.ReportAllocs()
			for b.Loop() {
				for _, c := range peers {
					if _, err := c.conn.Write(c.out); err != nil {
						b.Fatal(err)
					}
				}
				for _, p := range recipients {
					select {
					case got := <-p.messages:
						if got != (in.TickEnd{}) {
							b.Fatalf("got %T", got)
						}
					case err := <-p.closed:
						b.Fatal(err)
					}
				}
			}
			b.ReportMetric(float64(runtime.NumGoroutine()), "goroutines")
			for _, p := range recipients {
				l := p.link.(*link)
				l.mu.Lock()
				active := l.interrupt != nil
				l.mu.Unlock()
				if active != native {
					b.Fatalf("multishot active=%v, want %v", active, native)
				}
			}
		})
	}
}
