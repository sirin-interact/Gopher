package rawpipe

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
)

// way is what happens to the packets of a connection.
type way uint8

const (
	direct   way = iota
	wanted       // plugins see everything after what the server writes next
	diverted     // plugins see everything
)

const legacyPing = 0xFE // the first byte of clients from before 1.7, which know no frames

var past = time.Unix(1, 0)

// Conn stands between the server and the socket of a client. The server uses it like a socket, but writes without encryption
// and may write whole frames only.
type Conn struct {
	hub  *Hub
	id   uint32
	tcp  *net.TCPConn
	in   inbox
	out  outbox
	once sync.Once // for answered

	answered chan struct{}
	closing  sync.Once
	gone     chan struct{} // the socket is closed

	reading sync.Mutex // guards frames, except while it waits for the client
	socket  socket
	frames  *frame.Reader

	mu        sync.Mutex // guards the rest
	way       way
	legacy    bool
	threshold int // of the frames between the server and here
	source    bytes.Reader
	split     *frame.Reader // cuts what the server writes
	marks     []mark        // on their way through the plugins
	inject    func(frame []byte)
}

func newConn(h *Hub, id uint32, tcp *net.TCPConn) *Conn {
	c := &Conn{hub: h, id: id, tcp: tcp, answered: make(chan struct{}), gone: make(chan struct{}), threshold: -1}
	c.in.init()
	c.out.init(c)
	c.socket.c = c
	c.frames = frame.NewReader(&c.socket, frame.MaxPacket)
	c.split = frame.NewReader(&c.source, frame.MaxPacket)
	return c
}

func (c *Conn) start() {
	go c.read()
	go c.out.run()
}

// answer says whether plugins want to see the connection from its first packet. Only the first call counts.
func (c *Conn) answer(interested bool) {
	c.once.Do(func() {
		if interested {
			c.way = diverted
		}
		close(c.answered)
	})
}

func (c *Conn) divert() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.way == direct && !c.legacy {
		c.way = wanted
	}
}

// straighten leads the packets past plugins that are gone.
func (c *Conn) straighten() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.way = direct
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
	first := make([]byte, 1)
	if _, err := io.ReadFull(c.tcp, first); err != nil {
		c.in.fail(err)
		return
	}
	if first[0] == legacyPing {
		c.in.fail(c.readLegacy(first))
		return
	}
	c.reading.Lock()
	defer c.reading.Unlock()
	c.socket.first = first
	for {
		packet, err := c.frames.Next()
		if err != nil {
			c.in.fail(err)
			return
		}
		c.reading.Unlock()
		if err = c.arrive(packet); err == nil {
			c.in.rest() // the server may change the format after any packet of the login
		}
		c.reading.Lock()
		if err != nil {
			return
		}
	}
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

func (c *Conn) arrive(packet []byte) error {
	c.mu.Lock()
	way, threshold, playing := c.way, c.threshold, c.inject != nil
	c.mu.Unlock()
	if way == direct {
		return c.deliver(true, packet, threshold)
	}
	if playing {
		c.hub.tell(ring.PacketIn, c.id, packet)
		return nil
	}
	c.in.expect(1)
	c.hub.tell(ring.PacketIn, c.id, packet)
	c.mark(mark{kind: packetPassed})
	return nil
}

// deliver frames a packet for the server, which accepts one without compression whatever its size.
func (c *Conn) deliver(patient bool, packet []byte, threshold int) error {
	return c.in.put(patient, func(to []byte) ([]byte, error) {
		if threshold < 0 {
			to = wire.AppendVarInt(to, int32(len(packet)))
		} else {
			to = append(wire.AppendVarInt(to, int32(len(packet)+1)), 0)
		}
		return append(to, packet...), nil
	})
}

func (c *Conn) toServer(packet []byte) {
	c.mu.Lock()
	threshold := c.threshold
	c.mu.Unlock()
	if err := c.deliver(false, packet, threshold); errors.Is(err, errFlood) {
		c.fail(err)
	}
}

// toClient sends what comes from the plugins. While they do not see the packets of the server, theirs go behind those that
// the server has queued already.
func (c *Conn) toClient(packet []byte) {
	c.mu.Lock()
	inject := c.inject
	if c.way == diverted || inject == nil {
		c.out.add(plainPacket, packet)
		c.mu.Unlock()
		return
	}
	threshold := c.threshold
	c.mu.Unlock()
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
	if c.way == wanted {
		c.way = diverted
	}
	if c.way == direct {
		c.out.add(wholeFrames, frames)
		return nil
	}
	c.source.Reset(frames)
	for {
		packet, err := c.split.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		c.hub.tell(ring.PacketOut, c.id, packet)
	}
}

// Eager reports whether frames should be queued at once, so that plugins see them before what happens next.
func (c *Conn) Eager() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.way != direct
}

// Playing says who has joined and where frames of plugins go.
func (c *Conn) Playing(player [16]byte, inject func(frame []byte)) {
	c.mu.Lock()
	c.inject = inject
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
	c.mark(mark{kind: startCipher})
}

// Compress changes the format from here on, for the client as well as for the server.
func (c *Conn) Compress(threshold int) {
	c.reading.Lock()
	c.frames.SetCompression(threshold)
	c.reading.Unlock()
	c.mu.Lock()
	c.threshold = threshold
	c.split.SetCompression(threshold)
	c.mu.Unlock()
	c.mark(mark{setThreshold, int32(threshold)})
}

const markSize = 5

// mark is something that has to happen between two packets.
type mark struct {
	kind  recordKind
	value int32
}

func (c *Conn) apply(m mark) {
	if m.kind == packetPassed {
		c.in.expect(-1)
		return
	}
	c.out.add(m.kind, binary.LittleEndian.AppendUint32(nil, uint32(m.value)))
}

func (c *Conn) mark(m mark) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.way != diverted {
		c.apply(m)
		return
	}
	c.marks = append(c.marks, m)
	c.hub.tell(ring.PacketMark, c.id, binary.LittleEndian.AppendUint32([]byte{byte(m.kind)}, uint32(m.value)))
}

func (c *Conn) passed(body []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.marks) == 0 {
		return
	}
	c.apply(c.marks[0])
	c.marks = c.marks[1:]
}

// hangUp is how plugins end a connection.
func (c *Conn) hangUp() {
	c.straighten()
	c.in.fail(io.EOF)
}

// Close waits until everything that is queued has been sent, but not for long.
func (c *Conn) Close() error {
	c.closing.Do(func() {
		c.in.fail(net.ErrClosed)
		c.tcp.SetReadDeadline(past)
		c.out.hurry()
		time.AfterFunc(closeLimit, func() { c.fail(net.ErrClosed) })
		c.mark(mark{kind: closeSocket})
		c.hub.tell(ring.PacketClose, c.id, nil)
	})
	<-c.gone
	return nil
}

func (c *Conn) fail(err error) {
	c.in.fail(err)
	c.out.fail(err)
	c.tcp.Close()
}

// finished runs once, when nothing will be written any more.
func (c *Conn) finished(err error) {
	c.fail(err)
	c.in.stop()
	c.hub.forget(c)
	close(c.gone)
}

func (c *Conn) CloseWrite() error {
	c.mark(mark{kind: closeWrite})
	return nil
}

func (c *Conn) Read(p []byte) (int, error)  { return c.in.Read(p) }
func (c *Conn) Write(p []byte) (int, error) { return len(p), c.Queue(p) }

// Pending is what the client has not taken yet, in bytes.
func (c *Conn) Pending() int { return c.out.pending() }

func (c *Conn) LocalAddr() net.Addr  { return c.tcp.LocalAddr() }
func (c *Conn) RemoteAddr() net.Addr { return c.tcp.RemoteAddr() }

func (c *Conn) SetDeadline(t time.Time) error     { return c.SetReadDeadline(t) }
func (c *Conn) SetReadDeadline(t time.Time) error { c.in.setDeadline(t); return nil }

// SetWriteDeadline changes nothing, because writes never wait here.
func (c *Conn) SetWriteDeadline(time.Time) error { return nil }
