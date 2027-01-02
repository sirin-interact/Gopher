package network

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sync"
	"syscall"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/login"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/buf"
	"github.com/sirin-interact/gopher/internal/platform/clock"
)

const (
	maxFirstGuess = 64 << 10
	maxUnanswered = 2 // keep-alives, so a client has 30 seconds, as on Paper
	hurryEvery    = 5 * time.Millisecond
)

var past = time.Unix(1, 0)

type phase uint8

const (
	open    phase = iota
	closing       // the last message is on its way
	closed
)

// link is one connection in the play state. Its methods may be called from any goroutine.
type link struct {
	*Network
	id     uint32
	remote netip.AddrPort
	conn   socket
	raw    syscall.RawConn // nil with a tunnel
	tunnel Tunnel          // nil for most
	ctx    context.Context
	cancel context.CancelFunc
	forget func() bool // ends the wait for the server to stop

	mu        sync.Mutex
	phase     phase
	cause     error
	tick      buffers       // queued since the last flush
	side      *buf.Frame    // injected since the last flush
	ready     buffers       // complete ticks, waiting until the link is no longer busy
	unsent    int           // bytes of the buffer that is being written
	overdue   int           // what the network counts of them
	busy      bool          // one goroutine encrypts and writes, all others only add to ready
	usual     int           // size of the last tick
	chat      int32         // index of the next chat message
	known     *signed.Cache // the signatures that the client remembers, nil before the first one
	flushed   bool          // everything is sent, also the last message
	lingering bool
	hurried   time.Duration // until when nothing hurries again

	beats     *time.Timer
	due       time.Duration // when beats should fire
	asked     []int64       // keep-alives without an answer, oldest first
	begun     bool          // the first tick of the play state is on its way, before which a client understands nothing
	listening bool          // somebody reads the answers
	switching bool          // the client was told to leave the play state
	away      bool          // it did, and the login has the connection

	// only for the goroutine that made the link busy
	next    *link // in the queue of claimed links
	sending buffers
	encrypt *crypt.CFB8
	output  []byte
	sent    int
	fault   error
	attempt func(fd uintptr) bool
}

var (
	_ port.Link   = (*link)(nil)
	_ port.Steady = (*link)(nil)
	_ port.Detour = (*link)(nil)
)

func (n *Network) newLink(ctx context.Context, conn Socket, tunnel Tunnel, session *login.Session) (*link, error) {
	l := &link{Network: n, id: n.lastID.Add(1), remote: session.Remote, conn: conn, tunnel: tunnel, encrypt: session.Encrypt}
	if tunnel != nil {
		l.conn = tunnel
	} else {
		raw, err := conn.SyscallConn()
		if err == nil {
			err = prepareSocket(raw)
		}
		if err != nil {
			return nil, fmt.Errorf("network: %w", err)
		}
		l.raw = raw
	}
	l.attempt = func(fd uintptr) bool {
		l.sent, l.fault = sendNow(fd, l.output)
		return true
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.ctx, l.cancel = context.WithCancel(context.WithoutCancel(ctx))
	l.due = clock.Now() + n.beatInterval
	l.beats = time.AfterFunc(n.beatInterval, l.beat)
	l.forget = context.AfterFunc(ctx, func() {
		l.end(because("multiplayer.disconnect.server_shutdown", errShutdown))
		l.cancel()
	})
	if tunnel != nil {
		tunnel.Playing(session.Player.Profile.ID, l.QueueOwn, l.pour)
	}
	return l, nil
}

// Watched reports whether plugins look at the frames on their way.
func (l *link) Watched() bool { return l.tunnel != nil }

// Keep is that of the tunnel. Without one no plugin has a handler.
func (l *link) Keep() (release func(), gone <-chan struct{}) {
	if l.tunnel == nil {
		return func() {}, nil
	}
	return l.tunnel.Keep()
}

// Trail is that of the tunnel. Without one nothing is held back.
func (l *link) Trail() (passed func() bool) {
	if l.tunnel == nil {
		return nil
	}
	return l.tunnel.Trail()
}

func (l *link) ID() uint32             { return l.id }
func (l *link) Remote() netip.AddrPort { return l.remote }

// Balancer makes it a port.Balanced.
func (l *link) Balancer() netip.AddrPort { return port.BalancerOf(l.ctx) }

// Queue copies the bytes. Some callers reuse the frame immediately.
func (l *link) Queue(f *buf.Frame) { l.QueueOwn(f.B) }

// QueueShared can retain the frame until the last byte has been encrypted.
func (l *link) QueueShared(f *buf.Frame) { l.queue(f.B, f) }

func (l *link) scatter() bool { return l.encrypt != nil && l.tunnel == nil }

// QueueChunk preserves the frame identity before the tick buffer flattens
// it. Only bypass gathering for an eager tunnel with no earlier work.
func (l *link) QueueChunk(f *buf.Frame, raw []byte) {
	if l.tunnel == nil {
		l.QueueShared(f)
		return
	}
	l.mu.Lock()
	if !l.takes(len(f.B)) {
		l.mu.Unlock()
		return
	}
	if l.begun && !l.busy && l.tick.size() == 0 && l.side == nil && l.ready.size() == 0 && l.tunnel.Eager() {
		if chunks, ok := l.tunnel.(interface {
			QueueChunk(*buf.Frame, []byte) error
		}); ok {
			if err := chunks.QueueChunk(f, raw); err != nil {
				l.drop(fmt.Errorf("network: %w", err))
			}
			l.mu.Unlock()
			return
		}
	}
	tail := l.reserve(len(f.B))
	tail.B = append(tail.B, f.B...)
	l.unlock()
}

func (l *link) QueueOwn(frame []byte) { l.queue(frame, nil) }

func (l *link) queue(frame []byte, f *buf.Frame) {
	l.mu.Lock()
	defer l.unlock()
	if !l.takes(len(frame)) {
		return
	}
	if bytes.Equal(frame, l.reconfigure) {
		l.switching = true
		l.schedule(maxUnanswered * l.beatInterval)
	}
	// Some callers wrap borrowed bytes in a frame without a reference.
	if f != nil && l.scatter() && l.tick.fits(1) && f.Refs.Load() > 0 {
		l.tick.share(f)
		return
	}
	tail := l.reserve(len(frame))
	tail.B = append(tail.B, frame...)
}

func (l *link) QueueChat(f *buf.Frame, proof *signed.Message) {
	message, err := l.chatOf(f, proof)
	if err != nil {
		l.Log.Errorf("A chat message was dropped: %v", err)
		return
	}
	l.mu.Lock()
	defer l.unlock()
	if !l.takes(message.size()) {
		return
	}
	tail := l.reserve(message.size())
	var space [64]byte
	var seen []byte
	if proof != nil {
		if l.known == nil {
			l.known = new(signed.Cache)
		}
		seen = appendSeen(space[:0], proof, l.known)
		l.known.Push(proof)
	}
	tail.B = message.append(tail.B, l.chat, seen, l.Login.Threshold)
	l.chat++
}

func (l *link) Inject(frame []byte) {
	l.mu.Lock()
	defer l.unlock()
	if l.takes(len(frame)) {
		l.side = room(l.side, len(frame))
		l.side.B = append(l.side.B, frame...)
	}
}

// hurry sends what was injected without waiting for the tick. Clients that ask all the time get the rest with the tick.
func (l *link) hurry() {
	l.mu.Lock()
	now := clock.Now()
	if l.phase != open || !l.begun || l.side == nil || now < l.hurried {
		l.mu.Unlock()
		return
	}
	l.hurried = now + hurryEvery
	l.takeSide()
	claimed := l.claim()
	l.mu.Unlock()
	if claimed {
		l.write()
	}
}

// unlock also passes on what was queued when somebody wants to see it before the tick goes on.
func (l *link) unlock() {
	if l.tunnel != nil && l.phase == open && l.tunnel.Eager() {
		l.gather()
	}
	l.mu.Unlock()
}

func (l *link) pour(then func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.phase == open {
		l.gather()
	}
	then()
}

func (l *link) Pending() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.tunnel != nil {
		return l.backlog() + l.tunnel.Pending()
	}
	return l.backlog()
}

// Close sends what is queued and then the reason. It does not wait for that.
func (l *link) Close(reason text.Text) { l.shut(&ending{reason, errKicked}, true) }

// backlog leaves out what a tunnel has, because only the tunnel knows whether the client is to blame.
func (l *link) backlog() int { return l.unsent + l.ready.size() }

func (l *link) takes(n int) bool {
	if n == 0 || l.phase != open || l.switching {
		return false
	}
	if l.backlog()+size(l.side)+l.tick.size()+n > maxBuffered {
		l.drop(because("disconnect.timeout", errFlood))
		return false
	}
	return true
}

func (l *link) reserve(n int) *buf.Frame {
	if l.tick.size() == 0 {
		n = max(n, min(l.usual, maxFirstGuess))
	}
	l.tick.tail = room(l.tick.tail, n)
	return l.tick.tail
}

func (l *link) schedule(wait time.Duration) {
	l.due = clock.Now() + wait
	l.beats.Reset(wait)
}

// beat runs on a timer, so it also works while the tick goroutine is stuck.
func (l *link) beat() {
	id := clock.Now().Milliseconds()
	frame, err := l.encode(&out.KeepAlive{ID: id})
	if err != nil {
		l.end(err)
		return
	}
	l.mu.Lock()
	if l.phase != open {
		l.mu.Unlock()
		return
	}
	if early := l.due - clock.Now(); early > 0 { // the timer had fired already when it got more time
		l.beats.Reset(early)
		l.mu.Unlock()
		return
	}
	if l.switching || l.listening && len(l.asked) >= maxUnanswered {
		l.mu.Unlock()
		l.end(because("disconnect.timeout", errSilent))
		return
	}
	l.schedule(l.beatInterval)
	if !l.begun {
		l.mu.Unlock()
		return
	}
	l.asked = append(l.asked, id)
	l.takeSide()
	l.ready.tail = room(l.ready.tail, len(frame))
	l.ready.tail.B = append(l.ready.tail.B, frame...)
	claimed := l.claim()
	l.mu.Unlock()
	if claimed {
		l.write()
	}
	l.Dispatch() // the tick may be stuck between Flush and this
}

// answered reports whether id is the answer to the oldest open keep-alive.
func (l *link) answered(id int64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.asked) == 0 || l.asked[0] != id {
		return false
	}
	l.asked = append(l.asked[:0], l.asked[1:]...)
	return true
}

// listen starts the time limit for answers.
func (l *link) listen() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.phase == open && !l.switching {
		l.listening = true
		l.schedule(l.beatInterval)
	}
}

// leaving reports whether the client was told to leave the play state.
func (l *link) leaving() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.switching
}

// release waits until nobody writes any more, so that the login can use the connection again.
func (l *link) release() error {
	for range 100 {
		l.mu.Lock()
		l.beats.Stop()
		quiet := !l.busy && l.tick.size() == 0
		l.away = quiet
		l.mu.Unlock()
		if quiet {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return errTooEarly
}

// regain ends the time of the login.
func (l *link) regain() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.away = false
}

// resume begins a new play state.
func (l *link) resume() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.phase == open {
		l.switching, l.begun, l.listening, l.asked, l.chat, l.known = false, false, false, l.asked[:0], 0, nil
		l.schedule(l.beatInterval)
	}
}

// end closes the connection from inside. Only the first cause counts.
func (l *link) end(cause error) { l.shut(cause, false) }

// shut sends the reason that cause has. Half a tick may end inside a bundle, where a client would not see the message.
func (l *link) shut(cause error, withTick bool) {
	var known reasoned
	if !errors.As(cause, &known) {
		l.lose(cause)
		return
	}
	reason := known.Reason()
	if reason.Value == nil {
		reason = command.Translate("multiplayer.disconnect.generic")
	}
	last, err := l.encode(&out.Disconnect{Reason: reason})
	if err != nil {
		l.fail(errors.Join(cause, err))
		return
	}
	l.mu.Lock()
	if l.away { // the login tells the client why
		l.cancel()
		l.mu.Unlock()
		return
	}
	if l.phase == open && l.switching {
		l.drop(cause)
	}
	if l.phase != open {
		l.mu.Unlock()
		return
	}
	l.phase, l.cause = closing, cause
	l.owe(0)
	l.beats.Stop()
	l.takeSide()
	if withTick {
		l.takeTick()
	} else {
		l.tick.release()
	}
	l.ready.tail = room(l.ready.tail, len(last))
	l.ready.tail.B = append(l.ready.tail.B, last...)
	claimed := l.claim()
	l.conn.SetReadDeadline(past)
	l.mu.Unlock()
	if claimed {
		l.write()
	}
	l.Dispatch()
}

// lose ends a link whose client is gone. A last message that is on its way may still arrive.
func (l *link) lose(cause error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.phase == open {
		l.drop(cause)
	}
}

// fail gives the connection up at once.
func (l *link) fail(cause error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.drop(cause)
}

func (l *link) drop(cause error) {
	if l.phase == closed {
		return
	}
	if l.phase == open {
		l.cause = cause
	}
	l.phase = closed
	l.owe(0)
	l.beats.Stop()
	l.tick.release()
	l.ready.release()
	if l.side != nil {
		l.side.Release()
		l.side = nil
	}
	l.cancel()
	l.conn.SetDeadline(past)
}
