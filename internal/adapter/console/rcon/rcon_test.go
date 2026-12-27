package rcon

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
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
	wrong := dial()
	wrong.send(1, kindLogin, "a guess")
	wrong.expect(refused, kindCommand, "")
	wrong.expectEnd()
	early := dial()
	early.send(1, kindCommand, "op me")
	early.expectEnd()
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
