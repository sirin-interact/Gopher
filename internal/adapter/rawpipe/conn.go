package rawpipe

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// way is what happens to the packets of a connection.
type way uint8

const (
	direct   way = iota
	diverted     // plugins see everything until they publish PLAY subscriptions
)

const (
	legacyWait   = 200 * time.Millisecond
	holdTime     = 25 * time.Millisecond // for plugins that work on a packet on another thread and send it again
	retireLimit  = time.Second
	statusIntent = 1
)

// legacyPing is how clients from before 1.7 begin, which know no frames. The oldest send only the first byte or two.
var legacyPing = [...]byte{0xFE, 1, 0xFA}

var past = time.Unix(1, 0)

// Socket is a net.TCPConn or a net.UnixConn.
type Socket interface {
	net.Conn
	CloseWrite() error
}

// Conn stands between the server and the socket of a client. The server uses it like a socket, but writes without encryption
// and may write whole frames only.
type Conn struct {
	hub  *Hub
	id   uint32
	tcp  Socket
	in   inbox
	out  outbox
	once sync.Once // for answered

	answered chan struct{}
	closing  sync.Once
	gone     chan struct{} // the socket is closed
	settled  chan struct{} // the plugins have nothing to do with the connection any more
	settling sync.Once

	// guarded by the mutex of the flow
	flying int  // bytes that are still with the plugins
	deaf   bool // nothing from the client matters any more

	reading sync.Mutex // guards frames, except while it waits for the client
	socket  socket
	frames  *frame.Reader

	mu                sync.Mutex // guards the rest
	way               way
	legacy            bool
	threshold         int  // of the frames between the server and here
	plain             bool // client framing differs from the server
	references        bool // the host understands chunk definitions
	tickets           bool // the host understands compressed frame offers
	sequence          uint32
	grant             [12]byte
	split             frame.Splitter // cuts what the server writes
	interest          *interest
	bundle, switching bool
	held              int    // direct bytes waiting for earlier plugin output
	marks             []mark // on their way through the plugins
	unmarked          int    // bytes for the plugins since the last mark
	note              [markSize]byte
	serial            uint32 // most recently issued mark; only the head may be acknowledged
	shownIn, shownOut uint32 // the marks behind what plugins got last
	ended             error  // why nothing comes from the client any more
	admitted          []byte
	begun             bool
	speaks            int32
	left              bool // the plugins know or were told that the connection is over
	kept              bool // the plugins must not hear that now
	leaves            bool // but have to afterwards

	// of the link, nil before the game
	inject func(frame []byte)
	pour   func(then func())
}

func newConn(h *Hub, id uint32, tcp Socket) *Conn {
	c := &Conn{hub: h, id: id, tcp: tcp, answered: make(chan struct{}), gone: make(chan struct{}), settled: make(chan struct{}), threshold: -1}
	c.in.init()
	c.out.init(c)
	c.socket.c = c
	c.frames = frame.NewReader(&c.socket, frame.MaxEarly)
	return c
}

func (c *Conn) start() {
	go c.read()
	go c.out.run()
}

// answer says whether plugins want to see the connection from its first packet. Only the first call counts.
func (c *Conn) answer(flags byte) {
	c.once.Do(func() {
		c.references = flags&ring.AnswerChunks != 0
		c.tickets = flags&ring.AnswerFrames != 0
		if flags&ring.AnswerDivert != 0 {
			c.way = diverted
		}
		close(c.answered)
	})
}

// divert lets the plugins join in. What the server has queued before goes past them, because they may send something themselves
// from now on, and that comes later.
func (c *Conn) divert() {
	c.mu.Lock()
	pour := c.pour
	c.mu.Unlock()
	if pour == nil {
		c.turn()
	} else {
		pour(c.turn)
	}
}

func (c *Conn) turn() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.legacy && !c.left && c.hub.send.Load() != nil {
		c.way = diverted
	}
}

// straighten leads the packets past plugins that are gone.
func (c *Conn) straighten() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.straight()
}

func (c *Conn) straight() {
	c.way = direct
	c.interest = nil
	c.unmarked = 0
	for _, m := range c.marks {
		c.apply(m)
	}
	c.marks = nil
}

// socket is what the frame reader reads. It lets go of the lock meanwhile, so that the login can change the format.
type socket struct {
	c     *Conn
	first []byte
}

func (s *socket) Read(p []byte) (int, error) {
	if len(s.first) > 0 {
		n := copy(p, s.first)
		s.first = s.first[n:]
		return n, nil
	}
	s.c.reading.Unlock()
	defer s.c.reading.Lock()
	return s.c.tcp.Read(p)
}

func (c *Conn) read() {
	first, legacy, err := c.begin()
	if err != nil {
		c.in.fail(err)
		return
	}
	if legacy {
		c.in.fail(c.readLegacy(first))
		return
	}
	c.reading.Lock()
	defer c.reading.Unlock()
	c.socket.first = first
	packet, err := c.frames.Next()
	if _, login := announced(packet); err == nil && login {
		// Plugins that keep the handshake for a while may lose the name behind it unless both come together, as from a real client.
		greeting := bytes.Clone(packet)
		packet, err = c.frames.Next()
		if broken := c.pass(greeting, false); broken != nil {
			return
		}
	}
	for ; err == nil; packet, err = c.frames.Next() {
		if c.pass(packet, true) != nil {
			return
		}
	}
	c.end(err)
}

// pass lets go of the lock that the reader holds. Before the game, last says that no other packet follows at once.
func (c *Conn) pass(packet []byte, last bool) error {
	c.reading.Unlock()
	defer c.reading.Lock()
	err := c.arrive(packet, last)
	if last && err == nil {
		c.in.rest() // the server may change the format after any packet of the login
	}
	return err
}

// begin reads until it is clear whether the client is an old one. The length of a frame may start with the same bytes.
func (c *Conn) begin() (first []byte, legacy bool, err error) {
	first = make([]byte, len(legacyPing))
	if _, err := io.ReadFull(c.tcp, first[:1]); err != nil {
		return nil, false, err
	}
	n := 1
	for ; n < len(legacyPing) && first[n-1] == legacyPing[n-1]; n++ {
		c.tcp.SetReadDeadline(time.Now().Add(legacyWait))
		if _, err := io.ReadFull(c.tcp, first[n:n+1]); err != nil {
			break
		}
	}
	return first[:n], first[n-1] == legacyPing[n-1], c.tcp.SetReadDeadline(time.Time{})
}

// end tells the server that nothing more comes, but only after what the plugins still have.
func (c *Conn) end(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ended = err
	c.mark(mark{kind: inputEnd})
}

func (c *Conn) readLegacy(first []byte) error {
	c.mu.Lock()
	c.legacy, c.way = true, direct
	c.mu.Unlock()
	b := make([]byte, 512)
	n := copy(b, first)
	for {
		if err := c.in.put(true, func(to []byte) ([]byte, error) { return append(to, b[:n]...), nil }); err != nil {
			return err
		}
		var err error
		if n, err = c.tcp.Read(b); err != nil {
			return err
		}
	}
}

func (c *Conn) arrive(packet []byte, last bool) error {
	c.mu.Lock()
	reserved := 0
	if c.way != direct {
		if n := len(packet) + packetCost; n >= markEvery {
			reserved = n
		}
		if !c.hub.flow.wait(c, reserved) {
			c.mu.Unlock()
			return net.ErrClosed
		}
	}
	if !c.begun {
		c.begun = true
		c.speaks, _ = announced(packet)
	}
	if c.bypassIn(packet) {
		countBypass(true, false)
		if c.holdInput(packet, reserved) {
			c.mu.Unlock()
			return nil
		}
	} else if c.show(ring.PacketIn, packet, reserved) {
		if c.inject == nil && last {
			c.in.expect(1)
			c.mark(mark{kind: packetPassed})
		}
		c.pursue()
		c.mu.Unlock()
		return nil
	}
	threshold := c.threshold
	c.mu.Unlock()
	if reserved != 0 {
		c.hub.flow.add(c, -reserved)
	}
	return c.deliver(true, packet, threshold)
}

// show gives a packet to the plugins if they want it. Some of its bytes may be counted already. mu is held.
func (c *Conn) show(method uint16, packet []byte, counted int) bool {
	if c.way == direct {
		return false
	}
	if !c.hub.tell(method, c.id, packet) {
		c.straight()
		return false
	}
	if method == ring.PacketIn {
		c.shownIn = c.serial + 1
	} else {
		c.shownOut = c.serial + 1
	}
	if c.unmarked += len(packet) + packetCost; c.unmarked >= markEvery {
		c.hub.flow.add(c, c.unmarked-counted)
		c.mark(mark{kind: bytesPassed, value: int32(c.unmarked)})
		c.unmarked = 0
	}
	return true
}

// deliver frames a packet for the server, which accepts one without compression whatever its size.
func (c *Conn) deliver(patient bool, packet []byte, threshold int) error {
	return c.in.put(patient, func(to []byte) ([]byte, error) {
		return appendInput(to, packet, threshold), nil
	})
}

func appendInput(to, packet []byte, threshold int) []byte {
	if threshold < 0 {
		to = wire.AppendVarInt(to, int32(len(packet)))
	} else {
		to = append(wire.AppendVarInt(to, int32(len(packet)+1)), 0)
	}
	return append(to, packet...)
}

func (c *Conn) toServer(packet []byte) {
	c.mu.Lock()
	threshold := c.threshold
	c.mu.Unlock()
	if err := c.deliver(false, packet, threshold); errors.Is(err, errFlood) {
		c.fail(err)
	}
}

// insert sends a packet of a plugin behind those that the server has queued already. When plugins look on, those were passed
// on to them, and this one has been past them.
func (c *Conn) insert(packet []byte) {
	c.mu.Lock()
	inject, threshold, way := c.inject, c.threshold, c.way
	c.mu.Unlock()
	if inject == nil || way == diverted {
		c.out.add(plainPacket, packet)
		return
	}
	if framed, err := c.hub.frames.Append(nil, packet, threshold); err == nil {
		inject(framed)
	}
}

// Queue takes whole frames and never waits.
func (c *Conn) Queue(frames []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.out.err(); err != nil {
		return err
	}
	if c.way == direct {
		c.out.add(wholeFrames, frames)
		return nil
	}
	defer c.split.Release()
	return c.queuePackets(frames)
}

func (c *Conn) queuePackets(frames []byte) error {
	// Keep a contiguous run of bypassed frames together, including their
	// original length prefixes and compression headers.
	run := frames
	for len(frames) > 0 {
		body, rest, err := frame.Cut(frames)
		var original, packet []byte
		compressed := err == nil && c.threshold >= 0 && body[0] != 0
		if err == nil {
			original = frames[:len(frames)-len(rest)]
			packet, err = c.forHost(original, body, compressed)
			if err == nil && packet == nil {
				frames = rest
				continue
			}
		}
		if len(run) > len(frames) {
			c.bypassFrames(run[:len(run)-len(frames)])
		}
		if err != nil {
			return err
		}
		frames, run = rest, rest
		if compressed && c.offerFrame(original, packet) {
			continue
		}
		if !c.show(ring.PacketOut, packet, 0) {
			c.out.add(plainPacket, packet)
		}
	}
	if len(run) > 0 {
		c.bypassFrames(run)
	}
	c.pursue()
	return nil
}

// forHost returns nil for a frame that can travel unchanged. Each ID
// advances the bundle state exactly once, including an index hit that
// still needs to be decoded for a listener.
func (c *Conn) forHost(original, body []byte, compressed bool) ([]byte, error) {
	id := int32(-1)
	if compressed && c.interest != nil {
		id = c.hub.index.Lookup(original, c.threshold)
	}
	var packet []byte
	if id < 0 {
		var err error
		packet, err = c.split.Decode(body, c.threshold)
		if err != nil {
			return nil, err
		}
		id = frame.PacketID(packet)
	}
	if c.bypassOut(id) {
		countBypass(false, packet == nil)
		return nil, nil
	}
	if packet == nil {
		return c.split.Decode(body, c.threshold)
	}
	return packet, nil
}

// Eager reports whether frames should be queued at once, so that plugins see them before what happens next.
func (c *Conn) Eager() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.way != direct
}

// Trail returns nil while the packets pass no plugin. Otherwise passed reports whether the plugins have got everything so far and had
// the time to send what they hold back.
func (c *Conn) Trail() (passed func() bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.way == direct {
		return nil
	}
	done := new(atomic.Bool)
	c.mark(mark{kind: trailEnd, done: done})
	return done.Load
}

// Playing says who has joined and where frames of plugins go. pour writes all that is queued and then calls its argument.
func (c *Conn) Playing(player [16]byte, inject func(frame []byte), pour func(then func())) {
	c.reading.Lock()
	c.frames.SetLimit(frame.MaxFrame - 1)
	c.reading.Unlock()
	c.mu.Lock()
	c.inject, c.pour = inject, pour
	c.mu.Unlock()
	c.in.hurry()
	c.hub.tell(ring.PacketPlaying, c.id, player[:])
}

// Secure encrypts everything that is queued from now on, and expects the same of the client.
func (c *Conn) Secure(keys *crypt.Session) {
	c.reading.Lock()
	c.frames.SetDecrypter(keys.Decrypt)
	c.reading.Unlock()
	c.out.setCipher(keys.Encrypt)
	c.follow(mark{kind: startCipher})
}

// Compress changes the format from here on, for the server and also for the client unless that one is plain.
func (c *Conn) Compress(threshold int, plain bool) {
	if !plain {
		c.reading.Lock()
		c.frames.SetCompression(threshold)
		c.reading.Unlock()
	}
	c.mu.Lock()
	c.threshold, c.plain = threshold, plain
	c.mu.Unlock()
	if !plain {
		c.follow(mark{kind: setThreshold, value: int32(threshold)})
	}
}

func (c *Conn) admit(profile []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.admitted = bytes.Clone(profile)
}

// Admitted returns what a plugin has written about a player for whom it vouches, or nothing.
func (c *Conn) Admitted() []byte {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.admitted
}

// announced reads the protocol in the first packet of a client, -1 when there is none, and whether it wants to join.
func announced(packet []byte) (protocol int32, login bool) {
	r := wire.NewReader(packet)
	if r.VarInt() != 0 {
		return -1, false
	}
	if protocol = r.VarInt(); r.Err() != nil {
		return -1, false
	}
	r.String(wire.MaxString)
	r.U16()
	return protocol, r.VarInt() != statusIntent && r.Err() == nil
}

// Speaks returns the protocol that the client has announced.
func (c *Conn) Speaks() int32 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.speaks
}

const markSize = 5

// mark is something that has to happen between two packets.
type mark struct {
	kind    recordKind
	value   int32
	ticket  uint64 // until this mark the host may echo this frame
	frame   *buf.Frame
	done    *atomic.Bool // of a trail
	in, out []byte       // bypassed packets, after everything before this mark
}

func (c *Conn) apply(m mark) {
	switch m.kind {
	case packetPassed:
		c.in.expect(-1)
	case bytesPassed:
		if m.frame != nil {
			c.hub.chunks.release(m.frame, int(m.value))
		}
		c.hub.flow.add(c, -int(m.value))
	case inputEnd:
		c.in.fail(c.ended)
	case trailEnd:
		time.AfterFunc(holdTime, func() { m.done.Store(true) })
	default:
		c.out.add(m.kind, binary.LittleEndian.AppendUint32(nil, uint32(m.value)))
	}
	c.releaseHeld(m)
}

func (c *Conn) follow(m mark) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.mark(m)
}

// mark lets m happen after everything that the plugins have got so far. mu is held.
func (c *Conn) mark(m mark) {
	if c.way == direct {
		c.apply(m)
		return
	}
	c.marks = append(c.marks, m)
	c.note[0] = byte(m.kind)
	c.serial++
	if m.frame != nil {
		c.shownOut = c.serial
	}
	binary.LittleEndian.PutUint32(c.note[1:], c.serial)
	if !c.hub.tell(ring.PacketMark, c.id, c.note[:]) {
		c.straight()
	}
}

func (c *Conn) passed(body []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.marks) == 0 {
		return nil // detach can settle a final reply
	}
	next := c.serial - uint32(len(c.marks)) + 1
	if recordKind(body[0]) != c.marks[0].kind || binary.LittleEndian.Uint32(body[1:]) != next {
		return errors.New("rawpipe: out-of-order packet mark")
	}
	c.apply(c.marks[0])
	c.marks[0] = mark{}
	if len(c.marks) == 1 {
		c.marks = c.marks[:0]
	} else {
		c.marks = c.marks[1:]
	}
	c.pursue()
	return nil
}

// Retire ends the connection for the plugins behind everything so far, and waits a little until their handlers are gone. On a real
// server that has happened when somebody hears that the player has left.
func (c *Conn) Retire() {
	c.leave()
	patience := time.NewTimer(retireLimit)
	defer patience.Stop()
	select {
	case <-c.settled:
	case <-patience.C:
	}
}

func (c *Conn) leave() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.leaves = true
	c.part()
}

// part tells the plugins that the connection is over. mu is held.
func (c *Conn) part() {
	if c.left || c.kept || !c.leaves {
		return
	}
	c.left = true
	if !c.hub.tell(ring.PacketClose, c.id, nil) {
		c.settle()
	}
}

// Keep lets the handlers of the plugins be until release is called. Only a plugin can still end the connection. When they are on
// their way out already, it returns what closes behind the last one.
func (c *Conn) Keep() (release func(), gone <-chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.left {
		return nil, c.settled
	}
	c.kept = true
	return func() {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.kept = false
		c.part()
	}, nil
}

func (c *Conn) settle() { c.settling.Do(func() { close(c.settled) }) }

// closed comes when the handlers of the plugins are gone. Unless the server wanted that, a plugin has ended the connection.
func (c *Conn) closed() {
	c.mu.Lock()
	wanted := c.left
	c.left = true
	c.mu.Unlock()
	if !wanted {
		c.stopInput(io.EOF)
	}
	c.straighten()
	c.settle()
}

func (c *Conn) stopInput(err error) {
	c.in.fail(err)
	c.hub.flow.deafen(c)
}

// Close waits until everything that is queued has been sent, but not for long.
func (c *Conn) Close() error {
	c.closing.Do(func() {
		c.stopInput(net.ErrClosed)
		c.tcp.SetReadDeadline(past)
		c.out.hurry()
		limit := time.AfterFunc(closeLimit, func() { c.fail(net.ErrClosed) })
		c.follow(mark{kind: closeSocket})
		c.leave()
		<-c.gone
		limit.Stop()
		c.hub.forget(c)
	})
	return nil
}

func (c *Conn) fail(err error) {
	c.stopInput(err)
	c.out.fail(err)
	c.tcp.Close()
}

// finished runs once, when nothing will be written any more.
func (c *Conn) finished(err error) {
	c.fail(err)
	c.in.stop()
	c.straighten()
	close(c.gone)
}

func (c *Conn) CloseWrite() error {
	c.follow(mark{kind: closeWrite})
	return nil
}

func (c *Conn) Read(p []byte) (int, error)  { return c.in.Read(p) }
func (c *Conn) Write(p []byte) (int, error) { return len(p), c.Queue(p) }

// Pending is what the plugins and the client have not taken yet, in bytes.
func (c *Conn) Pending() int {
	n := c.out.pending()
	if c.Eager() {
		n += c.hub.flow.behind(c)
	}
	return n
}

func (c *Conn) LocalAddr() net.Addr  { return c.tcp.LocalAddr() }
func (c *Conn) RemoteAddr() net.Addr { return c.tcp.RemoteAddr() }

func (c *Conn) SetDeadline(t time.Time) error     { return c.SetReadDeadline(t) }
func (c *Conn) SetReadDeadline(t time.Time) error { c.in.setDeadline(t); return nil }

// SetWriteDeadline changes nothing, because writes never wait here.
func (c *Conn) SetWriteDeadline(time.Time) error { return nil }
