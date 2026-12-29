package login

import (
	"bytes"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/auth"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// replay is a connection whose client sent everything in advance, except for what it says once the server is done.
type replay struct {
	bytes.Reader
	sent bytes.Buffer
	then []byte
	woke chan struct{}
}

func replayed(first, then []byte) *replay {
	r := &replay{then: then, woke: make(chan struct{}, 1)}
	r.Reset(first)
	return r
}

func (r *replay) Read(b []byte) (int, error) {
	if r.Len() == 0 && r.then != nil {
		<-r.woke
		r.Reset(r.then)
		r.then = nil
		return 0, os.ErrDeadlineExceeded
	}
	return r.Reader.Read(b)
}

func (r *replay) SetReadDeadline(t time.Time) error {
	if t.Before(time.Now()) {
		select {
		case r.woke <- struct{}{}:
		default:
		}
	}
	return nil
}

func (r *replay) Write(b []byte) (int, error)    { return r.sent.Write(b) }
func (*replay) Close() error                     { return nil }
func (*replay) LocalAddr() net.Addr              { return nil }
func (*replay) RemoteAddr() net.Addr             { return nil }
func (*replay) SetDeadline(time.Time) error      { return nil }
func (*replay) SetWriteDeadline(time.Time) error { return nil }

// offlineInput is all that a client sends in an offline login, and what follows when the server is done: the answer and one play packet.
func offlineInput(t testing.TB, v registry.Version, threshold int) (first, then []byte) {
	c := &client{t: t, version: v, names: packetNames(v.Protocol), state: "login", threshold: -1}
	c.frames, _ = frame.NewEncoder(1)
	c.handshake("localhost", nextLogin)
	c.add("hello", func(w *wire.Writer) { w.String("Steve"); w.UUID([16]byte{}) })
	if v.Protocol < 779 {
		c.threshold = threshold
	}
	c.add("login_acknowledged", nil)
	c.threshold = threshold
	c.state = "configuration"
	c.add("custom_payload", func(w *wire.Writer) { w.String("minecraft:brand"); w.String(strings.Repeat("v", 250)) })
	c.add("client_information", func(w *wire.Writer) {
		w.String("en_us")
		w.Raw([]byte{12, 0, 1, 0x7F, 1, 0, 1, 0})
	})
	c.add("select_known_packs", c.vanillaPack)
	first, c.out = c.out, nil
	c.add("finish_configuration", nil)
	c.queue(0x0d, nil)
	return first, c.out
}

func TestFormatSwitchInsideOneRead(t *testing.T) {
	for _, v := range versions {
		for _, threshold := range []int{-1, 0, 200} {
			o := options(v)
			o.Threshold = threshold
			conn := replayed(offlineInput(t, v, threshold))
			s, err := newServer(t, o).Accept(t.Context(), conn, remote, &door{})
			if err != nil {
				t.Fatalf("%s, threshold %d: %v", v.Name, threshold, err)
			}
			if b, err := s.Reader.Next(); err != nil || !bytes.Equal(b, []byte{0x0d}) || len(s.Player.Brand) != 250 {
				t.Errorf("%s, threshold %d: %x, %v", v.Name, threshold, b, err)
			}
			if _, err := s.Reader.Next(); err != io.EOF {
				t.Error(err)
			}
		}
	}
}

func TestNewReportsMissingData(t *testing.T) {
	for want, change := range map[string]func(*Options){
		"protocol 778":                  func(o *Options) { o.Data.Version.Protocol = 778 },
		"neither Auth nor Proxy":        func(o *Options) { o.Auth = nil },
		"key in state login":            func(o *Options) { o.Packets = finder(777) },
		"overworld has no value":        func(o *Options) { o.Data.Reg["minecraft:world_clock"].Values = nil },
		"example:tides has no value":    func(o *Options) { o.Data.Reg["minecraft:timeline"].Values[2] = nil },
		"registry_data in state config": func(o *Options) { o.Packets = without(finder(779), "registry_data") },
	} {
		o := options(latest)
		change(&o)
		if _, err := New(o); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %s", err, want)
		}
	}
}

func without(find func(state, direction, name string) (int32, bool), missing string) func(state, direction, name string) (int32, bool) {
	return func(state, direction, name string) (int32, bool) {
		if name == missing {
			return 0, false
		}
		return find(state, direction, name)
	}
}

func FuzzAccept(f *testing.F) {
	var servers []*Server
	for _, v := range []registry.Version{versions[0], latest} {
		for _, proxy := range []Forwarder{nil, auth.Velocity{Secret: []byte("s")}, auth.Bungee{}} {
			for _, online := range []bool{false, true} {
				o := options(v)
				o.Online, o.Proxy, o.Threshold, o.Transfers = online, proxy, 64, func() bool { return true }
				servers = append(servers, newServer(f, o))
			}
		}
		first, _ := offlineInput(f, v, 64)
		f.Add(uint8(len(servers)-6), first)
	}
	f.Add(uint8(0), []byte("\xfe\x01\xfa\x00\x0b\x00M\x00C\x00|\x00P\x00i\x00n\x00g\x00H\x00o\x00s\x00t\x00\x19\x7f\x00\x09\x00l"))
	f.Add(uint8(0), []byte("\x10\x00\x8b\x06\x09localhost\x63\xdd\x01\x01\x00\x09\x01\x00\x00\x00\x00\x00\x00\x00\x01"))
	d := &door{status: func(port.StatusQuery) port.StatusReply { return fullStatus }}
	f.Fuzz(func(t *testing.T, server uint8, input []byte) {
		conn := &replay{}
		conn.Reset(input)
		s, err := servers[int(server)%len(servers)].Accept(t.Context(), conn, remote, d)
		if s != nil && err != nil {
			t.Error("session and error")
		}
	})
}

func BenchmarkOfflineLogin(b *testing.B) {
	s := newServer(b, options(latest))
	first, then := offlineInput(b, latest, 256)
	b.ReportAllocs()
	for b.Loop() {
		conn := replayed(first, then)
		if _, err := s.Accept(b.Context(), conn, remote, &door{}); err != nil {
			b.Fatal(err)
		}
	}
}
