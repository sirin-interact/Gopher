package network

import (
	"bytes"
	"context"
	"errors"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/login"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// countedSends counts the sends that do not wait.
type countedSends struct {
	syscall.RawConn
	sends *atomic.Int64
}

func (c countedSends) Write(f func(uintptr) bool) error {
	c.sends.Add(1)
	return c.RawConn.Write(f)
}

// linked skips the login. Nobody reads what the client sends.
func linked(t testing.TB, n *Network, encrypted bool) (*link, *client) {
	t.Helper()
	server, conn := tcpPair(t)
	s := &login.Session{}
	c := newClient(conn)
	c.threshold = n.Login.Threshold
	c.reader.SetCompression(c.threshold)
	if encrypted {
		secret := []byte("0123456789abcdef")
		s.Encrypt, _ = crypt.NewEncrypter(secret, secret)
		decrypt, _ := crypt.NewDecrypter(secret, secret)
		c.reader.SetDecrypter(decrypt)
	}
	l, err := n.newLink(t.Context(), server, s)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.finish)
	return l, c
}

func TestStalledReaderDelaysNobody(t *testing.T) {
	for name, encrypted := range map[string]bool{"plain": false, "encrypted": true} {
		t.Run(name, func(t *testing.T) {
			const size = 30_000
			n := newNetwork(t, options(t, false))
			n.maxBacklog = 64 << 20
			stalled, slow := linked(t, n, encrypted)
			var links []port.Link
			var clients []*client
			for range 9 {
				l, c := linked(t, n, encrypted)
				links, clients = append(links, l), append(clients, c)
			}
			links = append(links, stalled)
			ticks := uint32(0)
			var worst time.Duration
			tick := func() {
				b := payload(n, ticks, size)
				begin := time.Now()
				for _, l := range links {
					l.QueueOwn(b)
				}
				n.Flush(0, links)
				worst = max(worst, time.Since(begin))
				for _, c := range clients {
					c.wantPayload(t, ticks, size)
				}
				ticks++
			}
			for stalled.Pending() < 1<<20 {
				tick()
			}
			t.Logf("%d KiB sent before and %d KiB waiting after the stall, slowest tick took %v", int(ticks)*size>>10, stalled.Pending()>>10, worst)
			if worst > time.Second {
				t.Errorf("a stalled reader held a tick up for %v", worst)
			}
			for number := range ticks {
				slow.wantPayload(t, number, size)
			}
			for i := range 5 {
				tick()
				slow.wantPayload(t, ticks-1, size)
				if i == 4 && stalled.Pending() != 0 {
					t.Error("the backlog does not end")
				}
			}
		})
	}
}

func TestStallEndsConnection(t *testing.T) {
	n, d := newNetwork(t, options(t, false)), newDoor()
	n.stallLimit = 200 * time.Millisecond
	start(t, n, d)
	_, player := connect(t, n, d, false)
	b := payload(n, 0, 500_000)
	for len(player.closed) == 0 {
		if player.link.Pending() < maxBacklog {
			player.link.QueueOwn(b)
			n.Flush(0, []port.Link{player.link})
		}
		time.Sleep(time.Millisecond)
	}
	if err := receive(t, player.closed, "end"); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("connection ended with %v", err)
	}
}

func TestBacklogLimit(t *testing.T) {
	n, d := newNetwork(t, options(t, false)), newDoor()
	start(t, n, d)
	_, player := connect(t, n, d, false)
	b := payload(n, 0, 500_000)
	most := 0
	for len(player.closed) == 0 {
		player.link.QueueOwn(b)
		n.Flush(0, []port.Link{player.link})
		most = max(most, player.link.Pending())
	}
	wantReason(t, receive(t, player.closed, "end"), errSlow)
	if most > maxBacklog+2*len(b) {
		t.Errorf("backlog grew to %d bytes", most)
	}
}

func TestQueueWithoutFlushIsLimited(t *testing.T) {
	n := newNetwork(t, options(t, false))
	b := make([]byte, 1<<20)
	for name, add := range map[string]func(*link){"queue": func(l *link) { l.QueueOwn(b) }, "inject": func(l *link) { l.Inject(b) }} {
		l, _ := linked(t, n, false)
		for range maxBuffered/len(b) + 1 {
			add(l)
		}
		wantReason(t, l.reason(), errFlood)
		if l.tick != nil || l.side != nil {
			t.Errorf("%s: a closed link keeps its buffers", name)
		}
	}
}

func TestCloseReachesSlowClient(t *testing.T) {
	n := newNetwork(t, options(t, false))
	l, c := linked(t, n, true)
	ticks := uint32(0)
	for l.Pending() == 0 {
		l.QueueOwn(payload(n, ticks, 100_000))
		n.Flush(0, []port.Link{l})
		ticks++
	}
	l.Close(text.Plain("Bye"))
	go l.linger()
	for number := range ticks {
		c.wantPayload(t, number, 100_000)
	}
	c.wantDisconnect(t, "Bye")
	c.wantEnd(t)
}

func TestLastMessageDoesNotWaitForever(t *testing.T) {
	n, d := newNetwork(t, options(t, false)), newDoor()
	n.closeLimit = 100 * time.Millisecond
	stop := start(t, n, d)
	_, player := connect(t, n, d, false)
	for player.link.Pending() == 0 {
		player.link.QueueOwn(payload(n, 0, 500_000))
		n.Flush(0, []port.Link{player.link})
	}
	player.link.Close(text.Plain("Bye"))
	stop()
}

func TestKeepAliveWithoutTicks(t *testing.T) {
	n, d := newNetwork(t, options(t, true)), newDoor()
	n.beatInterval = 100 * time.Millisecond
	silence := 10 * n.beatInterval
	if long {
		n.beatInterval, silence = beatInterval, time.Minute
	}
	release := make(chan struct{})
	d.join = func(context.Context, *inbox) error { <-release; return nil }
	start(t, n, d)
	c, err := dial(n.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.conn.Close()
	if err := c.join("Steve", true); err != nil {
		t.Fatal(err)
	}
	beats := func(d time.Duration) (count int) {
		t.Helper()
		for end := time.Now().Add(d); time.Now().Before(end); count++ {
			id := c.want(t, gotKeepAlive).I64()
			c.send(sentKeepAlive, func(w *wire.Writer) { w.I64(id) })
		}
		return count
	}
	joining := beats(silence)
	close(release)
	player := receive(t, d.joined, "join")
	player.link.Inject(payload(n, 1, 10))
	if number := skipBeats(t, c, gotPayload).I32(); number != 1 {
		t.Errorf("got payload %d", number)
	}
	playing := beats(silence)
	if want := int(silence/n.beatInterval) / 2; joining < want || playing < want {
		t.Errorf("%d and %d keep-alives in %v", joining, playing, silence)
	}
	if len(player.messages) == 0 || len(player.closed) != 0 {
		t.Error("the session does not see the answers")
	}
	player.link.QueueOwn(payload(n, 2, 10))
	n.Flush(0, []port.Link{player.link})
	if number := skipBeats(t, c, gotPayload).I32(); number != 2 {
		t.Errorf("got payload %d", number)
	}

	c.want(t, gotKeepAlive)
	c.wantDisconnect(t, "disconnect.timeout")
	wantReason(t, receive(t, player.closed, "end"), errSilent)
}

func TestWritersShareOneStream(t *testing.T) {
	const writers, each, size = 4, 500, 700
	n := newNetwork(t, options(t, false))
	n.beatInterval = time.Millisecond
	l, c := linked(t, n, true)
	var wg sync.WaitGroup
	for writer := range uint32(writers) {
		wg.Go(func() {
			for number := range uint32(each) {
				l.Inject(payload(n, writer<<16|number, size))
				runtime.Gosched()
			}
		})
	}
	var stop atomic.Bool
	var flushing sync.WaitGroup
	flushing.Go(func() {
		for !stop.Load() {
			n.Flush(0, []port.Link{l})
		}
	})
	defer flushing.Wait()
	defer stop.Store(true)
	var next [writers]uint32
	beats := 0
	for left := writers * each; left > 0; {
		id, r, err := c.read()
		if err != nil {
			t.Fatal(err)
		}
		if id == gotKeepAlive {
			beats++
			continue
		}
		number := uint32(r.I32())
		writer := number >> 16
		if id != gotPayload || writer >= writers || number&0xFFFF != next[writer] || !bytes.Equal(r.Rest(), content(number, size)) {
			t.Fatalf("packet %#x with payload %#x is damaged or out of order", id, number)
		}
		next[writer]++
		left--
	}
	wg.Wait()
	if beats == 0 {
		t.Error("no keep-alive in between")
	}
}

func TestFlushDoesNotAllocate(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector empties pools at random")
	}
	for name, encrypted := range map[string]bool{"plain": false, "encrypted": true} {
		n := newNetwork(t, options(t, false))
		var links []port.Link
		var sends, arrived atomic.Int64
		for range 20 {
			l, c := linked(t, n, encrypted)
			l.raw = countedSends{l.raw, &sends}
			go func() {
				for b := make([]byte, 32<<10); ; {
					size, err := c.conn.Read(b)
					if err != nil {
						return
					}
					arrived.Add(int64(size))
				}
			}()
			links = append(links, l)
		}
		small, large, chat := buf.Get(0), buf.Get(0), buf.Get(0)
		small.B = append(small.B, payload(n, 0, 200)...)
		large.B = append(large.B, payload(n, 0, 5000)...)
		chat.B = append(chat.B, chatFrame(n, strings.Repeat("hello ", 100))...)
		own := payload(n, 1, 30)
		sent := int64(0)
		tick := func() {
			for _, l := range links {
				for range 10 {
					l.Queue(small)
				}
				l.Queue(large)
				l.QueueOwn(own)
				l.QueueChat(chat)
			}
			n.Flush(0, links)
			for _, l := range links {
				sent += int64(l.(*link).sent)
			}
			for arrived.Load() < sent {
				runtime.Gosched()
			}
		}
		for range 20 {
			tick()
		}
		runtime.GC()
		before := sends.Load()
		if allocs := testing.AllocsPerRun(100, tick); allocs != 0 {
			t.Errorf("%s: %v allocations per tick", name, allocs)
		}
		if got := sends.Load() - before; got != 101*int64(len(links)) {
			t.Errorf("%s: %d sends for 101 ticks of %d links", name, got, len(links))
		}
	}
}

func BenchmarkQueue(b *testing.B) {
	n := newNetwork(b, options(b, false))
	l, _ := linked(b, n, false)
	f := buf.Get(0)
	f.B = append(f.B, payload(n, 0, 230)...)
	b.ReportAllocs()
	for b.Loop() {
		if l.Queue(f); len(l.tick.B) > 12_000 {
			l.tick.B = l.tick.B[:0]
		}
	}
}

func BenchmarkQueueChat(b *testing.B) {
	n := newNetwork(b, options(b, false))
	l, _ := linked(b, n, false)
	f := buf.Get(0)
	f.B = append(f.B, chatFrame(n, strings.Repeat("hello ", 100))...)
	b.ReportAllocs()
	for b.Loop() {
		if l.QueueChat(f); len(l.tick.B) > 12_000 {
			l.tick.B = l.tick.B[:0]
		}
	}
}
