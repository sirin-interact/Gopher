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
	"github.com/sirin-interact/gopher/internal/app/in"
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
	l, err := n.newLink(t.Context(), server, nil, s)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.finish)
	started(l)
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
				n.flushNow(links)
				worst = max(worst, time.Since(begin))
				for _, c := range clients {
					c.wantPayload(t, ticks, size)
				}
				ticks++
			}
			for stalled.Pending() < 1<<20 {
				tick()
			}
			hidden := int(ticks)*size - stalled.Pending()
			t.Logf("the system took %d KiB of the stalled link, the slowest tick took %v", hidden>>10, worst)
			if hidden > 1<<20 {
				t.Error("a slow client is noticed too late")
			}
			if perf && worst > 50*time.Millisecond {
				t.Error("a stalled reader held a tick up")
			}
			for number := range ticks {
				slow.wantPayload(t, number, size)
			}
			for range 5 {
				tick()
				slow.wantPayload(t, ticks-1, size)
			}
			// The client may have everything before the writer has noted that it is sent.
			eventually(t, "the end of the backlog", func() bool { return stalled.Pending() == 0 })
		})
	}
}

func TestAnswersToPingsDoNotWaitForTheTick(t *testing.T) {
	for name, online := range map[string]bool{"plain": false, "encrypted": true} {
		t.Run(name, func(t *testing.T) {
			n, d := newNetwork(t, options(t, online)), newDoor()
			d.join = func(_ context.Context, i *inbox) error {
				i.push = func(m in.Message) error {
					i.link.Inject(payload(n, uint32(m.(in.Ping).Time), 10))
					return nil
				}
				return nil
			}
			start(t, n, d)
			c, player := connect(t, n, d, online)
			const queued, before, tick = 1000, 1001, 1002
			player.link.QueueOwn(payload(n, tick, 10))
			player.link.Inject(payload(n, queued, 10))
			player.link.Inject(payload(n, before, 10))
			for i := range uint32(3) {
				time.Sleep(2 * hurryEvery)
				c.send(sentPing, func(w *wire.Writer) { w.I64(int64(i)) })
				if i == 0 {
					c.wantPayload(t, queued, 10)
					c.wantPayload(t, before, 10)
				}
				c.wantPayload(t, i, 10)
			}
			n.flushNow([]port.Link{player.link})
			c.wantPayload(t, tick, 10)
		})
	}
}

// TestNoAnswerBeforeTheLogin: a client understands nothing before the first tick of the play state, however early it asks.
func TestNoAnswerBeforeTheLogin(t *testing.T) {
	n, d := newNetwork(t, options(t, false)), newDoor()
	d.quiet = true
	answered := make(chan struct{}, 1)
	d.join = func(_ context.Context, i *inbox) error {
		i.push = func(m in.Message) error {
			i.link.Inject(payload(n, uint32(m.(in.Ping).Time), 10))
			answered <- struct{}{}
			return nil
		}
		return nil
	}
	start(t, n, d)
	c, player := connect(t, n, d, false)
	c.send(sentPing, func(w *wire.Writer) { w.I64(2) })
	receive(t, answered, "ping")
	time.Sleep(20 * time.Millisecond)
	player.link.QueueOwn(payload(n, 1, 10))
	n.flushNow([]port.Link{player.link})
	c.wantPayload(t, 1, 10)
	c.wantPayload(t, 2, 10)
}

func TestManyPingsShareTheirAnswers(t *testing.T) {
	const pings = 2000
	n := newNetwork(t, options(t, false))
	l, c := linked(t, n, false)
	var sends atomic.Int64
	l.raw = countedSends{l.raw, &sends}
	begin := time.Now()
	for i := range uint32(pings) {
		l.Inject(payload(n, i, 10))
		l.hurry()
	}
	most := int64(time.Since(begin)/hurryEvery) + 1
	if got := sends.Load(); got < 1 || got > most {
		t.Errorf("%d sends, want 1 to %d", got, most)
	}
	n.flushNow([]port.Link{l})
	for i := range uint32(pings) {
		c.wantPayload(t, i, 10)
	}
}

func TestLargeTicksAreNotHidden(t *testing.T) {
	n := newNetwork(t, options(t, false))
	n.maxBacklog = 64 << 20
	l, _ := linked(t, n, false)
	b := payload(n, 0, 1_900_000)
	const ticks = 3
	for range ticks {
		l.QueueOwn(b)
		n.flushNow([]port.Link{l})
	}
	if hidden := ticks*len(b) - l.Pending(); hidden > 1<<20 {
		t.Errorf("the system hides %d KiB", hidden>>10)
	}
}

func TestEmptyFramesAreNotSent(t *testing.T) {
	n := newNetwork(t, options(t, false))
	l, c := linked(t, n, false)
	var sends atomic.Int64
	l.raw = countedSends{l.raw, &sends}
	l.QueueOwn(nil)
	l.Inject(nil)
	n.flushNow([]port.Link{l})
	l.QueueOwn(payload(n, 1, 10))
	n.flushNow([]port.Link{l})
	c.wantPayload(t, 1, 10)
	if sends.Load() != 1 {
		t.Error("the system was called for nothing")
	}
}

// halted holds every send up until the gate opens.
type halted struct {
	syscall.RawConn
	gate chan struct{}
}

func (h halted) Write(f func(uintptr) bool) error {
	<-h.gate
	return h.RawConn.Write(f)
}

func TestFlushDoesNotWaitForTheSystem(t *testing.T) {
	const ticks, size = 50, 1000
	n := newNetwork(t, options(t, false))
	gate := make(chan struct{})
	var links []port.Link
	var clients []*client
	for i := range 40 {
		l, c := linked(t, n, i%2 == 0)
		l.raw = halted{l.raw, gate}
		links, clients = append(links, l), append(clients, c)
	}
	for tick := range uint32(ticks) {
		for _, l := range links {
			l.QueueOwn(payload(n, tick, size))
		}
		n.flushNow(links)
	}
	for _, l := range links {
		if l.Pending() < ticks*size {
			t.Fatalf("only %d bytes are waiting", l.Pending())
		}
	}
	if n.mail.writers > n.Writers {
		t.Errorf("%d writers", n.mail.writers)
	}
	close(gate)
	for _, c := range clients {
		for tick := range uint32(ticks) {
			c.wantPayload(t, tick, size)
		}
	}
	eventually(t, "end of the writers", func() bool {
		n.mail.mu.Lock()
		defer n.mail.mu.Unlock()
		return n.mail.writers == 0 && n.mail.first == nil && n.mail.last == nil
	})
}

func TestFramesWaitForDispatch(t *testing.T) {
	n := newNetwork(t, options(t, false))
	send := func() (port.Link, *client) {
		l, c := linked(t, n, true)
		l.QueueOwn(payload(n, 1, 100))
		n.Flush(0, []port.Link{l})
		return l, c
	}
	_, calm := send()
	if n.mail.writers != 0 || n.mail.waiting != 1 {
		t.Fatalf("%d writers for %d groups before the end of the phase", n.mail.writers, n.mail.waiting)
	}
	n.Dispatch()
	calm.wantPayload(t, 1, 100)

	// The tick may never get to the end of the phase.
	l, kicked := send()
	l.Close(text.Plain("bye"))
	kicked.wantPayload(t, 1, 100)
	stuck, waiting := send()
	stuck.(*link).beat()
	waiting.wantPayload(t, 1, 100)
}

func TestWritersAfterAnotherListen(t *testing.T) {
	n := newNetwork(t, options(t, false))
	for round := range uint32(2) {
		d := newDoor()
		stop := start(t, n, d)
		c, player := connect(t, n, d, false)
		player.link.QueueOwn(payload(n, round, 100))
		n.flushNow([]port.Link{player.link})
		c.wantPayload(t, round, 100)
		c.conn.Close()
		stop()
	}
}

func TestWritersParkBetweenTicks(t *testing.T) {
	o := options(t, false)
	o.Writers = 1
	n := newNetwork(t, o)
	l, c := linked(t, n, true)
	// Leave the encrypted suffix to the slow path on every tick.
	l.attempt = func(fd uintptr) bool {
		l.sent, l.fault = sendNow(fd, l.output[:1])
		return true
	}
	var pool chan delivery
	for tick := range uint32(10) {
		l.QueueOwn(payload(n, tick, 500))
		n.Flush(0, []port.Link{l})
		n.mail.mu.Lock()
		waiting := n.mail.waiting
		n.mail.mu.Unlock()
		if waiting != 1 {
			t.Fatalf("tick %d was sent before Dispatch", tick)
		}
		n.Dispatch()
		c.wantPayload(t, tick, 500)
		eventually(t, "both writers parked", func() bool {
			n.mail.mu.Lock()
			defer n.mail.mu.Unlock()
			if n.mail.writers != 0 || n.mail.slow != 0 {
				return false
			}
			if tick == 0 {
				pool = n.mail.jobs
			}
			if pool == nil || n.mail.jobs != pool {
				t.Fatalf("tick %d did not reuse the pool", tick)
			}
			return true
		})
	}
	n.mail.stop()
	if _, ok := <-pool; ok {
		t.Fatal("writer survived shutdown")
	}
}

type delayedWrite struct {
	socket
	entered chan<- struct{}
	wait    <-chan struct{}
}

func (s delayedWrite) Write(b []byte) (int, error) {
	s.entered <- struct{}{}
	<-s.wait
	return s.socket.Write(b)
}

func TestSlowWritesLeaveRoomForDispatch(t *testing.T) {
	o := options(t, false)
	o.Writers = 1
	n := newNetwork(t, o)
	entered, gate := make(chan struct{}, 2), make(chan struct{})
	release := sync.OnceFunc(func() { close(gate) })
	defer release()
	var slow []*client
	for i := range uint32(2) {
		l, c := linked(t, n, false)
		l.conn = delayedWrite{l.conn, entered, gate}
		l.attempt = func(uintptr) bool { return true } // nothing fit
		l.QueueOwn(payload(n, i, 100))
		n.flushNow([]port.Link{l})
		receive(t, entered, "a slow write")
		slow = append(slow, c)
	}
	// Both slow clients are blocked, including one beyond the pool's limit.
	l, c := linked(t, n, false)
	l.QueueOwn(payload(n, 2, 100))
	n.flushNow([]port.Link{l})
	c.wantPayload(t, 2, 100)
	release()
	for i, c := range slow {
		c.wantPayload(t, uint32(i), 100)
	}
}

func TestStopReleasesUndispatchedFrame(t *testing.T) {
	n := newNetwork(t, options(t, false))
	l, _ := linked(t, n, false)
	l.QueueOwn(payload(n, 0, 100))
	n.Flush(0, []port.Link{l})
	l.fail(errSlow)
	n.mail.stop()
	if l.Pending() != 0 || l.busy {
		t.Fatal("writer left the link claimed")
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
			n.flushNow([]port.Link{player.link})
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
		n.flushNow([]port.Link{player.link})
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
		n.flushNow([]port.Link{l})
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
		n.flushNow([]port.Link{player.link})
	}
	player.link.Close(text.Plain("Bye"))
	stop()
}

// TestKeepAliveWithoutTicks: a client hears nothing before the login packet, and always something afterwards.
func TestKeepAliveWithoutTicks(t *testing.T) {
	const beats = 4
	n, d := newNetwork(t, options(t, true)), newDoor()
	if d.quiet = true; !perf {
		n.beatInterval = time.Second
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
	stay := func() {
		t.Helper()
		for range beats {
			id := c.want(t, gotKeepAlive).I64()
			c.send(sentKeepAlive, func(w *wire.Writer) { w.I64(id) })
		}
	}
	time.Sleep(n.beatInterval * 3 / 2)
	close(release)
	player := receive(t, d.joined, "join")
	player.link.Inject(payload(n, 1, 10))
	player.link.QueueOwn(payload(n, 0, 10))
	time.Sleep(n.beatInterval * 3 / 2)
	n.flushNow([]port.Link{player.link})
	if number := c.want(t, gotPayload).I32(); number != 0 {
		t.Errorf("got payload %d before the login", number)
	}
	if number := skipBeats(t, c, gotPayload).I32(); number != 1 {
		t.Errorf("got payload %d", number)
	}
	stay()
	if len(player.closed) != 0 {
		t.Error("the connection did not survive")
	}
	for range beats {
		if m, ok := receive(t, player.messages, "answer").(in.KeepAlive); !ok || m.ID == 0 {
			t.Errorf("the session got %+v", m)
		}
	}
	player.link.QueueOwn(payload(n, 2, 10))
	n.flushNow([]port.Link{player.link})
	if number := skipBeats(t, c, gotPayload).I32(); number != 2 {
		t.Errorf("got payload %d", number)
	}

	for range maxUnanswered {
		c.want(t, gotKeepAlive)
	}
	c.wantDisconnect(t, "disconnect.timeout")
	wantReason(t, receive(t, player.closed, "end"), errSilent)
}

func TestLateAnswersAreAccepted(t *testing.T) {
	const beats = 4
	n, d := newNetwork(t, options(t, false)), newDoor()
	n.beatInterval = 500 * time.Millisecond
	start(t, n, d)
	c, player := connect(t, n, d, false)
	late := c.want(t, gotKeepAlive).I64()
	for range beats {
		next := c.want(t, gotKeepAlive).I64()
		c.send(sentKeepAlive, func(w *wire.Writer) { w.I64(late) })
		late = next
	}
	if len(player.closed) != 0 {
		t.Error(<-player.closed)
	}
}

// A timer may fire just before it gets more time and run only afterwards.
func TestBeatThatComesTooEarly(t *testing.T) {
	n := newNetwork(t, options(t, false))
	for name, give := range map[string]func(*link){
		"after a long join": func(l *link) { l.asked = []int64{1, 2}; l.listen() },
		"leaving play":      func(l *link) { l.QueueOwn(n.reconfigure) },
	} {
		l, _ := linked(t, n, false)
		give(l)
		l.beat()
		if err := l.reason(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestWritersShareOneStream(t *testing.T) {
	const writers, each, size = 4, 500, 5000 // more than the system takes at once
	n := newNetwork(t, options(t, false))
	n.beatInterval, n.maxBacklog = time.Millisecond, 64<<20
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
			n.flushNow([]port.Link{l})
		}
	})
	defer flushing.Wait()
	defer stop.Store(true)
	eventually(t, "backlog", func() bool { return l.Pending() > 0 })
	var next [writers]uint32
	beats := 0
	for left := writers * each; left > 0 || beats == 0; {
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
}

func TestFlushDoesNotAllocate(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector empties pools at random")
	}
	for name, how := range map[string]struct {
		encrypted bool
		writers   int
	}{"plain": {false, 2}, "encrypted": {true, 2}, "plain at once": {false, 0}, "encrypted at once": {true, 0}} {
		encrypted, o := how.encrypted, options(t, false)
		o.Writers = how.writers
		n := newNetwork(t, o)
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
				l.QueueChat(chat, nil)
				sent += int64(len(l.(*link).tick.B))
			}
			n.flushNow(links)
			for arrived.Load() < sent {
				runtime.Gosched()
			}
		}
		for range 20 {
			tick()
		}
		runtime.GC()
		before := sends.Load()
		allocs, runs := 1.0, int64(0)
		for ; allocs != 0 && runs < 3; runs++ { // the rest of the process counts too, and macOS allocates now and then
			allocs = testing.AllocsPerRun(100, tick)
		}
		if allocs != 0 {
			t.Errorf("%s: %v allocations per tick", name, allocs)
		}
		if got := sends.Load() - before; got != runs*101*int64(len(links)) {
			t.Errorf("%s: %d sends for %d ticks of %d links", name, got, runs*101, len(links))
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
		if l.QueueChat(f, nil); len(l.tick.B) > 12_000 {
			l.tick.B = l.tick.B[:0]
		}
	}
}

// writeOrder records calls to the socket, including the second write of a busy link.
type writeOrder struct {
	syscall.RawConn
	calls chan int
	id    int
}

func (w writeOrder) Write(f func(uintptr) bool) error {
	w.calls <- w.id
	return w.RawConn.Write(f)
}

func TestBacklogTakesTurns(t *testing.T) {
	o := options(t, false)
	o.Writers = 1
	n := newNetwork(t, o)
	const count = 9
	calls := make(chan int, 2*count)
	var links []port.Link
	var clients []*client
	for i := range count {
		l, c := linked(t, n, i%3 != 0)
		l.raw = writeOrder{l.raw, calls, i}
		links, clients = append(links, l), append(clients, c)
		l.QueueOwn(payload(n, 1, 100+i))
	}
	// Two groups already waiting, with more ready for the first one.
	n.Flush(0, links[:count-1])
	n.Flush(0, links[count-1:])
	for i, l := range links[:count-1] {
		l.QueueOwn(payload(n, 2, 140+i))
	}
	n.Flush(0, links[:count-1])
	n.Dispatch()
	for i, c := range clients {
		c.wantPayload(t, 1, 100+i)
		if i < count-1 {
			c.wantPayload(t, 2, 140+i)
		}
	}
	for want := range count*2 - 1 {
		if got := receive(t, calls, "a send"); got != want%count {
			t.Fatalf("write %d was for link %d, want %d", want, got, want%count)
		}
	}
}

type failedSend struct{ syscall.RawConn }

func (failedSend) Write(func(uintptr) bool) error { return os.ErrClosed }

func TestFailedSendReleasesClaim(t *testing.T) {
	for _, tc := range []struct{ partial, dropped bool }{{}, {true, false}, {false, true}, {true, true}} {
		n := newNetwork(t, options(t, false))
		l, _ := linked(t, n, false)
		l.raw = failedSend{l.raw}
		l.QueueOwn(payload(n, 1, 140))
		f := l.collect()
		l.QueueOwn(payload(n, 2, 100))
		if l.collect() != nil {
			t.Fatal("two writers")
		}
		if tc.dropped {
			l.fail(errSlow)
		}
		if tc.partial {
			l.conn.Close()
			l.catchUp(f, 1)
		} else {
			l.write(f)
		}
		if tc.dropped && l.cause != errSlow {
			t.Fatalf("original failure replaced by %v", l.cause)
		}
		if l.Pending() != 0 || l.busy || l.phase != closed || l.cause == nil {
			t.Fatalf("after failed write (%+v): pending=%d busy=%t phase=%d cause=%v", tc, l.Pending(), l.busy, l.phase, l.cause)
		}
	}
}
