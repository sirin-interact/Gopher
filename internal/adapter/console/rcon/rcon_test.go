package rcon

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

type client struct {
	t *testing.T
	net.Conn
}

func serve(t *testing.T, execute func(context.Context, string) string) (dial func() client, stop func() error) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- (&Server{Password: "a secret", Execute: execute}).Serve(ctx, listener) }()
	stop = sync.OnceValue(func() error {
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(20 * time.Second):
			t.Error("the server does not stop")
			return nil
		}
	})
	t.Cleanup(func() { _ = stop() })
	return func() client {
		conn, err := net.Dial("tcp", listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		if err := conn.SetDeadline(time.Now().Add(20 * time.Second)); err != nil {
			t.Fatal(err)
		}
		return client{t, conn}
	}, stop
}

func (c client) send(id, kind int32, body string) {
	c.t.Helper()
	if err := write(c.Conn, id, kind, body); err != nil {
		c.t.Fatal(err)
	}
}

func (c client) expect(id, kind int32, body string) {
	c.t.Helper()
	var header [12]byte
	if _, err := io.ReadFull(c, header[:]); err != nil {
		c.t.Fatal(err)
	}
	rest := make([]byte, binary.LittleEndian.Uint32(header[:])-8)
	if _, err := io.ReadFull(c, rest); err != nil {
		c.t.Fatal(err)
	}
	gotID, gotKind := int32(binary.LittleEndian.Uint32(header[4:])), int32(binary.LittleEndian.Uint32(header[8:]))
	if gotID != id || gotKind != kind || string(rest) != body+"\x00\x00" {
		c.t.Errorf("got %d %d %.60q, want %d %d %.60q", gotID, gotKind, rest, id, kind, body)
	}
}

func (c client) expectEnd() {
	c.t.Helper()
	if n, err := c.Read(make([]byte, 1)); n != 0 || err == nil {
		c.t.Errorf("the connection stays open: %d, %v", n, err)
	}
}

func TestCommands(t *testing.T) {
	long := strings.Repeat("x", maxOutput-1) + "한" + strings.Repeat("y", 10)
	dial, stop := serve(t, func(_ context.Context, command string) string {
		if command == "long" {
			return long
		}
		return "ran " + command
	})
	c := dial()
	c.send(7, kindLogin, "a secret")
	c.expect(7, kindCommand, "")
	c.send(8, kindCommand, "say 한글")
	c.expect(8, kindOutput, "ran say 한글")
	c.send(9, kindCommand, "long")
	c.expect(9, kindOutput, long[:maxOutput-1])
	c.expect(9, kindOutput, long[maxOutput-1:])
	c.send(10, 5, "")
	c.expect(10, kindOutput, "Unknown request 5")
	if err := stop(); err != nil {
		t.Error(err)
	}
	c.expectEnd()
}

func TestStrangersAreRefused(t *testing.T) {
	dial, _ := serve(t, func(context.Context, string) string {
		t.Error("a command ran")
		return ""
	})
	c := dial()
	for range 2 {
		c.send(1, kindCommand, "op me")
		c.expect(refused, kindCommand, "")
		c.send(2, kindLogin, "a guess")
		c.expect(refused, kindCommand, "")
		c.send(3, -1, "op me")
		c.expect(3, kindOutput, "Unknown request ffffffff")
	}
	for _, size := range []uint32{0, overhead - 1, overhead + maxCommand + 1, 1 << 31, 1<<32 - 1} {
		c := dial()
		if _, err := c.Write(binary.LittleEndian.AppendUint32(nil, size)); err != nil {
			t.Fatal(err)
		}
		c.expectEnd()
	}
}

func TestNoPasswordNoServer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if err := (&Server{}).Serve(context.Background(), listener); err == nil {
		t.Error("started without a password")
	}
	if _, err := listener.Accept(); err == nil {
		t.Error("the listener is still open")
	}
}

func FuzzRead(f *testing.F) {
	f.Add([]byte{10, 0, 0, 0, 1, 0, 0, 0, 3, 0, 0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, packet []byte) {
		if _, _, body, err := read(strings.NewReader(string(packet))); err == nil && len(body) > maxCommand+2 {
			t.Fatalf("a body of %d bytes", len(body))
		}
	})
}

func TestGuessersDoNotLockOthersOut(t *testing.T) {
	dial, _ := serve(t, func(_ context.Context, command string) string { return command })
	known := dial()
	known.send(1, kindLogin, "a secret")
	known.expect(1, kindCommand, "")
	for range 2 * maxClients {
		dial() // says nothing
	}
	known.send(2, kindCommand, "list")
	known.expect(2, kindOutput, "list")
	d := door{guests: map[netip.Prefix]int{}}
	guesser, other := netip.MustParseAddr("2001:db8::1"), netip.MustParseAddr("2001:db8:0:1::1")
	entered := 0
	for d.enter(guesser) {
		entered++
		guesser = guesser.Next()
	}
	if entered != maxGuests || !d.enter(other) {
		t.Errorf("%d connections of one network, then another one is refused", entered)
	}
	d.leave(guesser)
	if !d.enter(guesser) || d.enter(guesser) {
		t.Error("a free place is not given again")
	}
}

func TestClientsMayLogInAgain(t *testing.T) {
	dial, _ := serve(t, func(_ context.Context, command string) string { return command })
	c := dial()
	for id := range int32(3) {
		c.send(id, kindLogin, "a secret")
		c.expect(id, kindCommand, "")
		c.send(id, kindCommand, "say \xff")
		c.expect(id, kindOutput, "say \ufffd")
	}
	c.send(4, kindLogin, "another")
	c.expect(refused, kindCommand, "")
	c.send(5, kindCommand, "say hi")
	c.expect(refused, kindCommand, "")
	c.send(6, kindLogin, "a secret")
	c.expect(6, kindCommand, "")
	c.send(7, kindCommand, "say hi")
	c.expect(7, kindOutput, "say hi")
}

func TestStrangersHaveLittleTime(t *testing.T) { synctest.Test(t, testStrangersHaveLittleTime) }

func testStrangersHaveLittleTime(t *testing.T) {
	s := &Server{Password: "a secret", Execute: func(context.Context, string) string { return "" }}
	for _, words := range [][]string{nil, {"a guess"}, {"a secret", "a guess"}} {
		server, conn := net.Pipe()
		go s.serve(t.Context(), server, func() {})
		c := client{t, conn}
		for _, word := range words {
			c.send(1, kindLogin, word)
			c.expect(map[bool]int32{true: 1, false: refused}[word == s.Password], kindCommand, "")
			time.Sleep(loginTimeout / 2)
		}
		began := time.Now()
		if c.expectEnd(); time.Since(began) > loginTimeout {
			t.Errorf("%q: the connection stayed for %v", words, time.Since(began))
		}
	}
}

// failing is a listener that has no file descriptor left for a while.
type failing struct {
	net.Listener
	times int
}

func (f *failing) Accept() (net.Conn, error) {
	if f.times > 0 {
		f.times--
		return nil, &net.OpError{Op: "accept", Err: syscall.EMFILE}
	}
	return f.Listener.Accept()
}

func TestTroubleWithAcceptPasses(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	var warnings atomic.Int32
	s := Server{Password: "x", Execute: func(context.Context, string) string { return "" }, Warnf: func(string, ...any) { warnings.Add(1) }}
	go func() { done <- s.Serve(ctx, &failing{listener, 2}) }()
	conn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	c := client{t, conn}
	c.send(1, kindLogin, "x")
	c.expect(1, kindCommand, "")
	if warnings.Load() != 1 {
		t.Errorf("%d warnings", warnings.Load())
	}
	cancel()
	if err := <-done; err != nil {
		t.Error(err)
	}
}

func TestWrongPasswordsAreReportedWithoutThem(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	lines := make(chan string, 1)
	s := Server{Password: "the secret", Warnf: func(format string, args ...any) { lines <- fmt.Sprintf(format, args...) }}
	go func() { _ = s.Serve(t.Context(), listener) }()
	conn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	client{t, conn}.send(1, kindLogin, "a guess")
	if line := <-lines; !strings.Contains(line, "127.0.0.1") || strings.Contains(line, "guess") || strings.Contains(line, "secret") {
		t.Errorf("got %q", line)
	}
}
