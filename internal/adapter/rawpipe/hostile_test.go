package rawpipe

import (
	"bytes"
	"io"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
)

// stuck is a plugin host that takes every connection and then does nothing any more.
func stuck(h *Hub) *atomic.Int64 {
	var taken atomic.Int64
	h.Attach(func(method uint16, connection uint32, body []byte) bool {
		if method == ring.PacketOpen {
			go h.Receive(ring.PacketAnswer, connection, []byte{1})
		}
		taken.Add(int64(len(body)))
		return true
	})
	return &taken
}

func (s *server) play() { s.Playing([16]byte{1}, func([]byte) {}, func(then func()) { then() }) }

// TestFloodOfClients: what is too much for the plugins has to wait in the sockets, or their host is lost.
func TestFloodOfClients(t *testing.T) {
	const most = 20 << 20
	h := newHub(t)
	taken := stuck(h)
	defer h.Detach()
	flood := bytes.Repeat([]byte{1}, 1<<20)
	for range 40 {
		s, p := pair(t, h)
		s.play()
		b, _ := p.frames.Append(nil, flood, -1)
		go func() {
			for range 4 {
				if _, err := p.conn.Write(b); err != nil {
					return
				}
			}
		}()
	}
	for before := int64(-1); before != taken.Load(); time.Sleep(300 * time.Millisecond) {
		before = taken.Load()
	}
	if n := taken.Load(); n > most {
		t.Errorf("plugins that do nothing got %d MiB from clients", n>>20)
	}
}

// TestBehindWithTheServer: the server sees what the plugins still have, so that it can wait with chunks.
func TestBehindWithTheServer(t *testing.T) {
	h := newHub(t)
	stuck(h)
	defer h.Detach()
	s, _ := pair(t, h)
	other, _ := pair(t, h)
	packet := string(bytes.Repeat([]byte{1}, 1<<20))
	s.send(packet)
	if n := s.Pending(); n < 1<<20 || n > 2<<20 {
		t.Errorf("%d bytes are on their way", n)
	}
	if n := other.Pending(); n != 0 {
		t.Errorf("%d bytes are on their way to somebody else", n)
	}
	for range 40 {
		s.send(packet)
	}
	if n := other.Pending(); n != 0 {
		t.Errorf("%d bytes of others hold up somebody who has nothing with the plugins", n)
	}
	other.send(packet)
	if n := other.Pending(); n < 2<<20 {
		t.Errorf("only %d bytes are on their way, although the plugins are far behind", n)
	}
	h.Detach()
	until(t, "an empty queue", func() bool { return other.Pending() == 0 })
}

// TestOthersGoOn: a plugin hangs with the packets of one player, and more piles up for him than for all others.
func TestOthersGoOn(t *testing.T) {
	h := newHub(t)
	attach(t, h, true)
	next := h.send.Load().tell
	h.Attach(func(method uint16, connection uint32, body []byte) bool {
		return connection == 1 && method != ring.PacketOpen || next(method, connection, body)
	})
	hung, _ := pair(t, h)
	s, p := pair(t, h)
	s.play()
	packet := string(bytes.Repeat([]byte{1}, 1<<20))
	for range 20 {
		hung.send(packet)
	}
	p.send("hello")
	s.want("hello+")
}

// TestLastWords: the plugins are still busy with a packet when the client leaves.
func TestLastWords(t *testing.T) {
	h := newHub(t)
	p := attach(t, h, true)
	p.wait = 20 * time.Millisecond
	s, c := pair(t, h)
	s.play()
	c.send("one", "two", "three")
	c.conn.Close()
	s.want("one+", "two+", "three+")
	if _, err := s.reader.Next(); err != io.EOF {
		t.Errorf("the server got %v", err)
	}
}

// TestLengthLikeLegacyPing: a handshake of 254 bytes starts like the ping of an old client.
func TestLengthLikeLegacyPing(t *testing.T) {
	h := newHub(t)
	attach(t, h, true)
	s, p := pair(t, h)
	handshake := strings.Repeat("h", 254)
	p.send(handshake, "hello")
	s.want(handshake+"+", "hello+")

	secret := []byte("0123456789abcdef")
	keys := &crypt.Session{}
	keys.Encrypt, _ = crypt.NewEncrypter(secret, secret)
	keys.Decrypt, _ = crypt.NewDecrypter(secret, secret)
	s.Secure(keys)
	p.encrypt, _ = crypt.NewEncrypter(secret, secret)
	p.send("secret")
	s.want("secret+")
}

func TestOldPings(t *testing.T) {
	h := newHub(t)
	attach(t, h, true)
	for _, ping := range [][]byte{{0xFE}, {0xFE, 1}} {
		s, p := pair(t, h)
		p.conn.Write(ping)
		b := make([]byte, len(ping))
		s.SetReadDeadline(time.Now().Add(patience))
		if _, err := io.ReadFull(s, b); err != nil || !bytes.Equal(b, ping) {
			t.Errorf("got %x, %v, want %x", b, err, ping)
		}
	}
}

// TestLargeBeforePlay: nobody may send megabytes before he has logged in.
func TestLargeBeforePlay(t *testing.T) {
	h := newHub(t)
	attach(t, h, true)
	s, p := pair(t, h)
	large := strings.Repeat("l", 200<<10)
	framed, _ := h.frames.Append(nil, []byte(large), -1)
	go p.conn.Write(framed)
	s.SetReadDeadline(time.Now().Add(patience))
	if _, err := s.reader.Next(); err != frame.ErrLength {
		t.Errorf("before the login: %v", err)
	}
	s, p = pair(t, h)
	s.play()
	go p.conn.Write(framed)
	s.want(large + "+")
}

// TestInterestAfterLoss: the last record of a lost host may still be on its way when everybody has been led past it.
func TestInterestAfterLoss(t *testing.T) {
	h := newHub(t)
	attach(t, h, false)
	s, p := pair(t, h)
	h.Detach()
	h.Receive(ring.PacketDivert, s.id, nil)
	s.send("you have to leave")
	p.want("you have to leave")
}

// TestManyConnections: nothing stays behind of connections that end in all kinds of ways.
func TestManyConnections(t *testing.T) {
	h := newHub(t)
	attach(t, h, true)
	before := goroutines()
	for i := range 300 {
		s, p := pair(t, h)
		p.send("hello")
		switch i % 4 {
		case 0:
			s.want("hello+")
		case 1:
			p.conn.SetLinger(0)
			p.conn.Close()
		case 2:
			h.Receive(ring.PacketClose, s.id, nil)
		}
		s.send("goodbye")
		s.Close()
	}
	until(t, "the end of all goroutines", func() bool { return goroutines() <= before+2 })
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.conns) > 0 {
		t.Errorf("%d connections are still known", len(h.conns))
	}
}

// TestInboxNeverEmpty: the server keeps up, but there is always something left to read.
func TestInboxNeverEmpty(t *testing.T) {
	var i inbox
	i.init()
	defer i.stop()
	piece := make([]byte, 1000)
	add := func(b []byte) ([]byte, error) { return append(b, piece...), nil }
	i.put(false, add)
	for range 10000 {
		i.put(false, add)
		if n, err := i.Read(piece); n != len(piece) || err != nil {
			t.Fatal(n, err)
		}
	}
	if cap(i.b) > 1<<20 {
		t.Errorf("%d bytes for one packet", cap(i.b))
	}
}

// FuzzDetour mixes what a client sends with whatever plugins say. Nothing may panic, and the connection has to end when it is closed.
func FuzzDetour(f *testing.F) {
	f.Add(true, []byte{0, 3, 2, 1, 7, 1, 4, ring.PacketIn, 1, 2, 3, 2, 3, 5, 5, 5, 3, 1, 4, 0})
	f.Add(false, []byte{0, 3, 0xFE, 1, 0xFA, 4, 0, 1, 2, ring.PacketDivert, 9, 0, 4, 1, 1, 2, 3})
	f.Add(true, []byte{0, 5, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 1, 5, ring.PacketMark, 1, 2, 3, 4, 5})
	f.Fuzz(func(t *testing.T, interested bool, steps []byte) {
		if len(steps) > 4096 {
			return
		}
		defer time.AfterFunc(4*patience, func() { panic("the connection hangs") }).Stop()
		h := newHub(t)
		attach(t, h, interested)
		s, p := pair(t, h)
		for _, end := range []*net.TCPConn{s.tcp.(*net.TCPConn), p.conn} {
			end.SetLinger(0) // or the system runs out of ports
		}
		go io.Copy(io.Discard, s)
		go io.Copy(io.Discard, p.conn)
		for len(steps) >= 2 {
			what, n := steps[0], int(steps[1])
			body := steps[2:min(2+n, len(steps))]
			steps = steps[2+len(body):]
			switch what % 6 {
			case 0:
				p.conn.Write(body)
			case 1:
				if len(body) > 0 {
					_ = h.Receive(uint16(body[0]), s.id, body[1:])
				}
			case 2:
				if framed, err := h.frames.Append(nil, append([]byte{1}, body...), s.threshold); err == nil {
					_ = s.Queue(framed)
				}
			case 3:
				if s.threshold < 0 {
					s.threshold = n
					s.Compress(n, false)
				}
			case 4:
				s.Playing([16]byte{1}, func([]byte) {}, func(then func()) { then() })
			case 5:
				h.Detach()
			}
		}
		s.Close()
	})
}
