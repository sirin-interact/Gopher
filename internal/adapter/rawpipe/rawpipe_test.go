package rawpipe

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"os"
	"runtime"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
)

const (
	patience  = 10 * time.Second
	handshake = "\x00\x8b\x06\x09localhost\x63\xdd\x02" // of somebody who wants to join
)

type record struct {
	method     uint16
	connection uint32
	body       []byte
}

// plugins is a plugin host that passes everything on, with a letter behind each packet.
type plugins struct {
	hub        *Hub
	interested bool
	records    chan record
	wait       time.Duration // for each packet of a client
	mu         sync.Mutex
	seen       []record
}

func attach(t *testing.T, h *Hub, interested bool) *plugins {
	p := &plugins{hub: h, interested: interested, records: make(chan record, 1024)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for r := range p.records {
			if err := p.handle(r); err != nil {
				t.Error(err)
			}
		}
	}()
	h.Attach(func(method uint16, connection uint32, body []byte) bool {
		p.records <- record{method, connection, bytes.Clone(body)}
		return true
	})
	t.Cleanup(func() {
		h.Detach()
		close(p.records)
		<-done
	})
	return p
}

func (p *plugins) handle(r record) error {
	p.mu.Lock()
	p.seen = append(p.seen, r)
	p.mu.Unlock()
	switch r.method {
	case ring.PacketOpen:
		return p.hub.Receive(ring.PacketAnswer, r.connection, []byte{map[bool]byte{true: 1}[p.interested]})
	case ring.PacketIn, ring.PacketOut:
		if r.method == ring.PacketIn {
			time.Sleep(p.wait)
		}
		return p.hub.Receive(r.method, r.connection, append(r.body, '+'))
	case ring.PacketMark, ring.PacketClose:
		return p.hub.Receive(r.method, r.connection, r.body)
	}
	return nil
}

func (p *plugins) count(method uint16) (n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, r := range p.seen {
		if r.method == method {
			n++
		}
	}
	return n
}

// player is the client at the other end of the socket.
type player struct {
	*testing.T
	conn      *net.TCPConn
	reader    *frame.Reader
	frames    *frame.Encoder
	encrypt   *crypt.CFB8
	threshold int
}

func (p *player) send(packets ...string) {
	p.Helper()
	var b []byte
	for _, packet := range packets {
		b, _ = p.frames.Append(b, []byte(packet), p.threshold)
	}
	if p.encrypt != nil {
		p.encrypt.XORKeyStream(b, b)
	}
	if _, err := p.conn.Write(b); err != nil {
		p.Fatal(err)
	}
}

func (p *player) want(packets ...string) {
	p.Helper()
	for _, want := range packets {
		p.conn.SetReadDeadline(time.Now().Add(patience))
		if got, err := p.reader.Next(); err != nil || string(got) != want {
			p.Fatalf("the client got %.40q, %v, want %.40q", got, err, want)
		}
	}
}

// server is what the login and the link do with a connection.
type server struct {
	*testing.T
	*Conn
	reader    *frame.Reader
	threshold int
}

func (s *server) send(packets ...string) {
	s.Helper()
	var b []byte
	for _, packet := range packets {
		b, _ = s.hub.frames.Append(b, []byte(packet), s.threshold)
	}
	if err := s.Queue(b); err != nil {
		s.Fatal(err)
	}
}

func (s *server) want(packets ...string) {
	s.Helper()
	for _, want := range packets {
		s.SetReadDeadline(time.Now().Add(patience))
		if got, err := s.reader.Next(); err != nil || string(got) != want {
			s.Fatalf("the server got %.40q, %v, want %.40q", got, err, want)
		}
	}
}

func connected(t *testing.T) (*net.TCPConn, *net.TCPConn) {
	t.Helper()
	l, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	client, err := net.DialTCP("tcp", nil, l.Addr().(*net.TCPAddr))
	if err != nil {
		t.Fatal(err)
	}
	accepted, err := l.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close(); accepted.Close() })
	return client, accepted
}

func newHub(t testing.TB) *Hub {
	t.Helper()
	h, err := New(1)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func pair(t *testing.T, h *Hub) (*server, *player) {
	t.Helper()
	client, accepted := connected(t)
	c, err := h.Accept(t.Context(), accepted, netip.MustParseAddrPort("10.0.0.1:2"))
	if err != nil || c == nil {
		t.Fatalf("accept: %v, %v", c, err)
	}
	t.Cleanup(func() { c.Close() })
	return &server{T: t, Conn: c, reader: frame.NewReader(c, frame.MaxPacket), threshold: -1},
		&player{T: t, conn: client, reader: frame.NewReader(client, frame.MaxPacket), frames: h.frames, threshold: -1}
}

func goroutines() int { return runtime.NumGoroutine() }

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(patience); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("%s did not happen", what)
		}
	}
}

func TestNobodyInterested(t *testing.T) {
	_, accepted := connected(t)
	if c, err := newHub(t).Accept(t.Context(), accepted, netip.AddrPort{}); c != nil || err != nil {
		t.Fatalf("got %v, %v without a plugin host", c, err)
	}
}

// TestLogin changes the format in both directions like a login does, with plugins and without.
func TestLogin(t *testing.T) {
	for _, interested := range []bool{false, true} {
		t.Run(fmt.Sprintf("interested=%v", interested), func(t *testing.T) {
			h, plus := newHub(t), ""
			plugins := attach(t, h, interested)
			if interested {
				plus = "+"
			}
			s, p := pair(t, h)
			p.send("hello")
			s.want("hello" + plus)
			s.send("key?")
			p.want("key?" + plus)
			p.send("key")
			s.want("key" + plus)

			secret := []byte("0123456789abcdef")
			keys := &crypt.Session{}
			keys.Encrypt, _ = crypt.NewEncrypter(secret, secret)
			keys.Decrypt, _ = crypt.NewDecrypter(secret, secret)
			s.Secure(keys)
			p.encrypt, _ = crypt.NewEncrypter(secret, secret)
			decrypt, _ := crypt.NewDecrypter(secret, secret)
			p.reader.SetDecrypter(decrypt)

			// The client compresses as soon as it has agreed, before the server knows.
			first, _ := p.frames.Append(nil, []byte("agreed"), -1)
			both, _ := p.frames.Append(first, []byte("already compressed"), 64)
			p.encrypt.XORKeyStream(both, both)
			p.conn.Write(both)
			s.want("agreed" + plus)
			s.send("compress")
			s.Compress(64, false)
			s.threshold = 64
			s.reader.SetCompression(64)
			p.want("compress" + plus)
			p.threshold = 64
			p.reader.SetCompression(64)
			s.want("already compressed" + plus)

			long := string(bytes.Repeat([]byte("long "), 20000))
			for range 20 {
				s.send("short", long, "end")
				p.want("short"+plus, long+plus, "end"+plus)
				p.send("short", long)
				s.want("short"+plus, long+plus)
			}
			if got := plugins.count(ring.PacketOut) > 0; got != interested {
				t.Errorf("plugins saw packets: %v", got)
			}
		})
	}
}

// TestLateInterest: a plugin joins in while the player plays. Nothing gets lost or changes places.
func TestProtocolOfTheClient(t *testing.T) {
	for first, want := range map[string]int32{handshake: 779, "\x00\x8b\x06\x09localhost\x63\xdd\x01": 779, "\x05\x01": -1, "\x00": -1} {
		h := newHub(t)
		attach(t, h, true)
		s, p := pair(t, h)
		p.send(first, "hello")
		s.want(first+"+", "hello+")
		if got := s.Speaks(); got != want {
			t.Errorf("%q: protocol %d instead of %d", first, got, want)
		}
	}
}

// TestNameBehindHandshake: a plugin may keep the handshake for a while, and counts on it that the name of the player is there by then.
func TestNameBehindHandshake(t *testing.T) {
	h := newHub(t)
	defer h.Detach()
	told := make(chan record, 16)
	h.Attach(func(method uint16, connection uint32, body []byte) bool {
		if told <- (record{method, connection, bytes.Clone(body)}); method == ring.PacketOpen {
			go h.Receive(ring.PacketAnswer, connection, []byte{1})
		}
		return true
	})
	_, p := pair(t, h)
	p.send(handshake, "hello")
	for _, want := range []string{handshake, "hello"} {
		for got := ""; got != want; {
			select {
			case r := <-told:
				if r.method == ring.PacketIn {
					got = string(r.body)
				}
			case <-time.After(patience):
				t.Fatalf("the plugin never sees %q", want)
			}
		}
	}
}

// TestPlainClient: the server compresses its frames, but the client has not been told.
func TestPlainClient(t *testing.T) {
	h := newHub(t)
	attach(t, h, true)
	s, p := pair(t, h)
	p.send("hello")
	s.want("hello+")
	s.Compress(64, true)
	s.threshold = 64
	s.reader.SetCompression(64)
	long := string(bytes.Repeat([]byte("long "), 2000))
	s.send("short", long)
	p.want("short+", long+"+")
	p.send("short", long)
	s.want("short+", long+"+")
}

func TestLateInterest(t *testing.T) {
	h := newHub(t)
	plugins := attach(t, h, false)
	s, p := pair(t, h)
	s.Playing([16]byte{1}, func(frame []byte) { s.Queue(frame) }, func(then func()) { then() })
	const packets = 2000
	go func() {
		for i := range packets {
			s.send(fmt.Sprint(i))
			if i == packets/2 {
				if err := h.Receive(ring.PacketDivert, s.id, nil); err != nil {
					t.Error(err)
				}
			}
		}
	}()
	diverted := false
	for i := range packets {
		p.conn.SetReadDeadline(time.Now().Add(patience))
		got, err := p.reader.Next()
		if err != nil {
			t.Fatal(err)
		}
		body, plus := bytes.CutSuffix(got, []byte("+"))
		if diverted = diverted || plus; plus != diverted || string(body) != fmt.Sprint(i) {
			t.Fatalf("got %q at %d, diverted %v", got, i, diverted)
		}
	}
	if !diverted || !s.Eager() {
		t.Error("the plugins never saw anything")
	}
	p.send("answer")
	s.want("answer+")
	if n := plugins.count(ring.PacketPlaying); n != 1 {
		t.Errorf("the plugins heard of %d players", n)
	}
}

// TestPluginsSend: packets of plugins go behind what the server has queued, without a detour as well as with one.
func TestPluginsSend(t *testing.T) {
	h := newHub(t)
	attach(t, h, false)
	s, p := pair(t, h)
	var injected [][]byte
	s.Playing([16]byte{1}, func(frame []byte) { injected = append(injected, frame) }, func(then func()) { then() })
	if err := h.Receive(ring.PacketInject, s.id, []byte("hologram")); err != nil {
		t.Fatal(err)
	}
	if len(injected) != 1 || string(injected[0]) != "\x08hologram" {
		t.Fatalf("injected %q", injected)
	}
	h.Receive(ring.PacketDivert, s.id, nil)
	s.send("first")
	p.want("first+")
	h.Receive(ring.PacketInject, s.id, []byte("early"))
	p.want("early")
	if len(injected) != 1 {
		t.Fatal("a packet that has passed the plugins would pass them again")
	}
	h.Receive(ring.PacketOut, s.id, []byte("hologram"))
	p.want("hologram")
	h.Receive(ring.PacketIn, s.id, []byte("forged"))
	s.want("forged")
}

// TestTrail: the plugins get some time after the last packet, and nobody waits for plugins that are gone.
func TestTrail(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHub(t)
		var marks [][]byte
		h.Attach(func(method uint16, _ uint32, body []byte) bool {
			if method == ring.PacketMark {
				marks = append(marks, bytes.Clone(body))
			}
			return true
		})
		c := newConn(h, 1, nil)
		h.conns[c.id] = c
		if c.Trail() != nil {
			t.Error("a trail without plugins")
		}
		c.answer(ring.AnswerDivert)
		passed := c.Trail()
		time.Sleep(time.Minute)
		if passed() || len(marks) != 1 {
			t.Fatalf("passed %v with %d marks at the plugins", passed(), len(marks))
		}
		if err := h.Receive(ring.PacketMark, c.id, marks[0]); err != nil {
			t.Fatal(err)
		}
		time.Sleep(holdTime - time.Nanosecond)
		if passed() {
			t.Error("no time for other threads of the plugins")
		}
		time.Sleep(time.Nanosecond)
		synctest.Wait()
		if !passed() {
			t.Error("still waits")
		}
		passed = c.Trail()
		h.Detach()
		time.Sleep(holdTime)
		synctest.Wait()
		if !passed() || c.Trail() != nil {
			t.Error("waits for plugins that are gone")
		}
	})
}

// TestHostLost: what a lost host still had is gone, but everything after that arrives.
func TestHostLost(t *testing.T) {
	h := newHub(t)
	attach(t, h, true)
	s, p := pair(t, h)
	s.send("before")
	p.want("before+")
	h.Detach()
	s.send("you have to leave")
	p.want("you have to leave")
	p.send("ok")
	s.want("ok")
	_, accepted := connected(t)
	if c, _ := h.Accept(t.Context(), accepted, netip.AddrPort{}); c != nil {
		t.Error("a new connection still waits for plugins")
	}
}

func TestLostWhileAccepting(t *testing.T) {
	h := newHub(t)
	h.Attach(func(uint16, uint32, []byte) bool { go h.Detach(); return true })
	_, accepted := connected(t)
	c, err := h.Accept(t.Context(), accepted, netip.AddrPort{})
	if err != nil || c == nil || c.Eager() {
		t.Fatalf("got %v, %v", c, err)
	}
	c.Close()
}

// TestClose: what was queued last still arrives, whoever ends the connection.
func TestClose(t *testing.T) {
	for _, interested := range []bool{false, true} {
		h := newHub(t)
		attach(t, h, interested)
		s, p := pair(t, h)
		s.send("goodbye")
		s.CloseWrite()
		p.conn.SetReadDeadline(time.Now().Add(patience))
		if rest, err := io.ReadAll(p.conn); err != nil || !bytes.Contains(rest, []byte("goodbye")) {
			t.Fatalf("the client got %q, %v", rest, err)
		}
		p.conn.Close()
		if _, err := s.reader.Next(); err != io.EOF {
			t.Errorf("the server got %v", err)
		}
		s.Close()

		s, p = pair(t, h)
		s.send("goodbye")
		s.Close()
		if rest, err := io.ReadAll(p.conn); err != nil || !bytes.Contains(rest, []byte("goodbye")) {
			t.Fatalf("the client got %q, %v", rest, err)
		}
		if h.find(s.id) != nil {
			t.Error("the connection is still known")
		}
	}
}

func TestPluginsHangUp(t *testing.T) {
	h := newHub(t)
	attach(t, h, true)
	s, p := pair(t, h)
	h.Receive(ring.PacketOut, s.id, []byte("banned"))
	h.Receive(ring.PacketClose, s.id, nil)
	if _, err := s.reader.Next(); err != io.EOF {
		t.Fatalf("the server got %v", err)
	}
	s.Close()
	p.want("banned")
	if _, err := p.reader.Next(); err != io.EOF {
		t.Errorf("the client got %v", err)
	}
}

type pipe struct{ net.Conn }

func (p pipe) CloseWrite() error { return p.Close() }

// TestSlowAnswer: plugins may take almost as long for a new connection as its client waits.
func TestSlowAnswer(t *testing.T) {
	for _, slow := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			h, begin := newHub(t), time.Now()
			h.Attach(func(method uint16, connection uint32, _ []byte) bool {
				if method == ring.PacketOpen && !slow {
					time.AfterFunc(20*time.Second, func() { h.Receive(ring.PacketAnswer, connection, []byte{0}) })
				}
				return true
			})
			client, accepted := net.Pipe()
			c, err := h.Accept(t.Context(), pipe{accepted}, netip.AddrPort{})
			client.Close()
			if slow != errors.Is(err, errNoAnswer) || slow != (c == nil) {
				t.Errorf("slow %v: got %v, %v", slow, c, err)
			}
			if took := time.Since(begin); took >= 30*time.Second {
				t.Errorf("waited %v, longer than a client", took)
			}
			h.Detach()
			if c != nil {
				c.Close()
			}
		})
	}
}

// TestRetire: the server goes on when the handlers of the plugins are gone, or when they take too long.
func TestRetire(t *testing.T) {
	for _, interested := range []bool{false, true} {
		h := newHub(t)
		plugins := attach(t, h, interested)
		s, p := pair(t, h)
		s.send("goodbye")
		s.CloseWrite()
		s.Retire()
		s.Retire()
		if n := plugins.count(ring.PacketClose); n != 1 {
			t.Errorf("the plugins heard %d times that the connection ends", n)
		}
		h.Receive(ring.PacketDivert, s.id, nil)
		if s.Eager() {
			t.Error("plugins that are gone want to see packets")
		}
		p.want("goodbye" + map[bool]string{true: "+"}[interested])
		p.conn.Close()
		if _, err := s.reader.Next(); err != io.EOF {
			t.Errorf("the server got %v", err)
		}
		s.Close()
	}

	h := newHub(t)
	h.Attach(func(method uint16, connection uint32, _ []byte) bool {
		if method == ring.PacketOpen {
			go h.Receive(ring.PacketAnswer, connection, []byte{0})
		}
		return true
	})
	s, _ := pair(t, h)
	begin := time.Now()
	s.Retire()
	if took := time.Since(begin); took < retireLimit || took > patience {
		t.Errorf("waited %v for plugins that do not answer", took)
	}
	s.Close()
	if h.find(s.id) != nil {
		t.Error("the connection is still known")
	}
	h.Receive(ring.PacketClose, s.id, nil)

	s, _ = pair(t, h)
	time.AfterFunc(10*time.Millisecond, h.Detach)
	begin = time.Now()
	s.Retire()
	if took := time.Since(begin); took >= retireLimit {
		t.Errorf("waited %v for plugins that are lost", took)
	}
}

func TestDeadline(t *testing.T) {
	h := newHub(t)
	attach(t, h, false)
	s, _ := pair(t, h)
	begin := time.Now()
	s.SetReadDeadline(begin.Add(30 * time.Millisecond))
	if _, err := s.Read(make([]byte, 1)); !errors.Is(err, os.ErrDeadlineExceeded) || time.Since(begin) < 30*time.Millisecond {
		t.Fatalf("got %v after %v", err, time.Since(begin))
	}
	go func() {
		time.Sleep(10 * time.Millisecond)
		s.SetReadDeadline(past)
	}()
	s.SetReadDeadline(time.Now().Add(patience))
	if _, err := s.Read(make([]byte, 1)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("got %v", err)
	}
}

func TestLegacyPing(t *testing.T) {
	h := newHub(t)
	attach(t, h, true)
	s, p := pair(t, h)
	p.conn.Write([]byte{0xFE, 1, 0xFA})
	b := make([]byte, 3)
	if _, err := io.ReadFull(s, b); err != nil || b[2] != 0xFA {
		t.Fatalf("got %x, %v", b, err)
	}
	s.Queue([]byte{0xFF, 0, 1})
	p.conn.SetReadDeadline(time.Now().Add(patience))
	if _, err := io.ReadFull(p.conn, b); err != nil || b[0] != 0xFF {
		t.Fatalf("got %x, %v", b, err)
	}
}

// TestSlowClient: somebody who does not read must not fill the memory.
func TestSlowClient(t *testing.T) {
	h := newHub(t)
	attach(t, h, false)
	s, _ := pair(t, h)
	piece := bytes.Repeat([]byte{1}, 1<<20)
	for range 2 * maxQueued >> 20 {
		if s.Queue(piece) != nil {
			break
		}
	}
	until(t, "the end", func() bool { return s.Queue(piece) != nil })
	s.Close()
}

func TestStrangeRecords(t *testing.T) {
	h := newHub(t)
	attach(t, h, true)
	s, _ := pair(t, h)
	for _, r := range []record{
		{ring.PacketAnswer, s.id, nil}, {ring.PacketMark, s.id, []byte{1}}, {ring.PacketIn, s.id, nil}, {ring.PacketOut, s.id, nil}, {ring.PacketInject, s.id, nil}, {ring.PacketAdmit, s.id, nil}, {99, s.id, nil},
	} {
		if h.Receive(r.method, r.connection, r.body) == nil {
			t.Errorf("record %d with %d bytes was taken", r.method, len(r.body))
		}
	}
	if err := h.Receive(ring.PacketMark, s.id, make([]byte, markSize)); err != nil {
		t.Errorf("a mark nobody waits for: %v", err)
	}
	if err := h.Receive(ring.PacketOut, 12345, []byte("x")); err != nil {
		t.Errorf("a connection that is gone: %v", err)
	}
}

func TestDetourAllocations(t *testing.T) {
	h := newHub(t)
	h.Attach(func(method uint16, connection uint32, _ []byte) bool {
		if method == ring.PacketOpen {
			h.Receive(ring.PacketAnswer, connection, []byte{1})
		}
		return true
	})
	defer h.Detach()
	s, _ := pair(t, h)
	frames, _ := h.frames.Append(nil, []byte("a small packet"), -1)
	if n := testing.AllocsPerRun(1000, func() { s.Queue(frames) }); n != 0 {
		t.Errorf("a packet for the plugins costs %.1f allocations", n)
	}
}
