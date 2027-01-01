package login

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
)

// malformed marks input that breaks the protocol.
type malformed struct{ err error }

func (m *malformed) Error() string { return m.err.Error() }
func (m *malformed) Unwrap() error { return m.err }

func invalid(format string, args ...any) error { return &malformed{fmt.Errorf(format, args...)} }

// writer collects packets as frames. The first error sticks.
type writer struct {
	frames    *frame.Encoder
	threshold int
	packet    wire.Writer
	out       []byte
	err       error
}

func (w *writer) begin(id int32) *wire.Writer {
	w.packet.Reset()
	w.packet.VarInt(id)
	return &w.packet
}

func (w *writer) end() {
	if w.err == nil {
		w.out, w.err = w.frames.Append(w.out, w.packet.B, w.threshold)
	}
}

// Cover is what lies between the login and the socket when others look at the packets. It encrypts and compresses instead.
type Cover interface {
	Secure(*crypt.Session)
	// Compress changes the format of the server. That of the client stays when it is plain.
	Compress(threshold int, plain bool)
	// Admitted is what somebody there knows of a player for whom he vouches, empty when nobody does: the profile in the form of
	// the packet that ends a login, and then the address if it is another one than usual.
	Admitted() []byte
	// Speaks returns the protocol that the client has announced, which plugins may translate to the one of the server.
	Speaks() int32
}

// stream reads and writes the packets of one connection on one goroutine.
type stream struct {
	writer
	raw     net.Conn
	cover   Cover // usually nil
	in      *frame.Reader
	body    wire.Reader
	ahead   []byte       // read while looking for a legacy ping
	idle    func() error // called when the read deadline passes; nil ends the connection instead
	encrypt *crypt.CFB8
	guest   atomic.Pointer[guest] // while the client is being configured, also when that has failed

	registryFrames []byte // shared, never encrypted in place
	beforeRegistry int    // bytes of out that precede these frames
}

func newStream(raw net.Conn, frames *frame.Encoder) *stream {
	c := &stream{writer: writer{frames: frames, threshold: -1}, raw: raw}
	c.in = frame.NewReader(c, frame.MaxEarly)
	if covered, ok := raw.(interface{ Cover() Cover }); ok {
		c.cover = covered.Cover()
	}
	return c
}

// leash ends the connection together with ctx. Somebody whose client is being configured gets a moment to learn why.
func (c *stream) leash(ctx context.Context, moment time.Duration) (stop func() bool) {
	return context.AfterFunc(ctx, func() {
		if g := c.guest.Load(); g != nil {
			g.end(context.Cause(ctx))
			time.Sleep(moment)
		}
		c.raw.Close()
	})
}

// Read feeds the frame reader. Deadlines end here, because a frame reader cannot resume inside a frame.
func (c *stream) Read(p []byte) (int, error) {
	if len(c.ahead) > 0 {
		n := copy(p, c.ahead)
		c.ahead = c.ahead[n:]
		return n, nil
	}
	for {
		n, err := c.raw.Read(p)
		if n > 0 || c.idle == nil || !errors.Is(err, os.ErrDeadlineExceeded) {
			return n, err
		}
		if err := c.idle(); err != nil {
			return 0, err
		}
	}
}

// next sends what is waiting, then reads a packet that stays valid until the following call.
func (c *stream) next() (int32, *wire.Reader, error) {
	if err := c.flush(); err != nil {
		return 0, nil, err
	}
	b, err := c.in.Next()
	if err != nil {
		if errors.Is(err, frame.ErrLength) || errors.Is(err, frame.ErrCompression) {
			err = &malformed{err}
		}
		return 0, nil, err
	}
	c.body.Reset(b)
	id := c.body.VarInt()
	if err := c.body.Err(); err != nil {
		return 0, nil, &malformed{err}
	}
	return id, &c.body, nil
}

func (c *stream) flush() error {
	if c.err != nil || len(c.out) == 0 && len(c.registryFrames) == 0 {
		return c.err
	}
	if c.err = c.raw.SetWriteDeadline(time.Now().Add(writeTimeout)); c.err == nil {
		rest := c.out
		if len(c.registryFrames) > 0 {
			c.writeOwned(c.out[:c.beforeRegistry])
			c.writeRegistries(c.registryFrames)
			rest = rest[c.beforeRegistry:]
		}
		c.writeOwned(rest)
	}
	c.out, c.registryFrames, c.beforeRegistry = c.out[:0], nil, 0
	return c.err
}

func (c *stream) writeOwned(p []byte) {
	if c.err != nil || len(p) == 0 {
		return
	}
	if c.encrypt != nil {
		c.encrypt.XORKeyStream(p, p)
	}
	c.writeBytes(p)
}

type registryBuffer [32 << 10]byte

var registryBuffers = sync.Pool{New: func() any { return new(registryBuffer) }}

func (c *stream) writeRegistries(frames []byte) {
	if c.err != nil {
		return
	}
	if c.encrypt == nil {
		// A cover splits the packets itself and needs whole frames.
		c.writeBytes(frames)
		return
	}
	buf := registryBuffers.Get().(*registryBuffer)
	defer registryBuffers.Put(buf)
	for len(frames) > 0 && c.err == nil {
		n := min(len(frames), len(buf))
		c.encrypt.XORKeyStream(buf[:n], frames[:n])
		c.writeBytes(buf[:n])
		frames = frames[n:]
	}
}

func (c *stream) writeBytes(p []byte) {
	n, err := c.raw.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	c.err = err
}

// linger waits for the client to leave. Closing with unread input resets the connection, and then the last message can get lost.
func (c *stream) linger(limit time.Duration) {
	if c.raw.SetReadDeadline(time.Now().Add(limit)) != nil {
		return
	}
	if half, ok := c.raw.(interface{ CloseWrite() error }); ok {
		half.CloseWrite()
	}
	io.Copy(io.Discard, c.raw)
}

// release drops the buffers that only login and configuration need.
func (c *stream) release() error {
	c.idle, c.out, c.packet.B = nil, nil, nil
	c.in.SetLimit(frame.MaxPacket)
	return c.raw.SetDeadline(time.Time{})
}

func (c *stream) secure(keys *crypt.Session) {
	if c.cover != nil {
		c.cover.Secure(keys)
		return
	}
	c.encrypt = keys.Encrypt
	c.in.SetDecrypter(keys.Decrypt)
}

func (c *stream) compress(threshold int, plain bool) {
	if c.cover != nil && c.flush() == nil {
		c.cover.Compress(threshold, plain)
	}
	c.threshold = threshold
	c.in.SetCompression(threshold)
}
