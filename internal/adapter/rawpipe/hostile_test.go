package rawpipe

import (
	"bytes"
	"io"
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
	if other.Pending() == 0 {
		t.Error("nobody notices that the plugins are far behind")
	}
	h.Detach()
	until(t, "an empty queue", func() bool { return other.Pending() == 0 })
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
