package query

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
)

var sample = port.Census{
	MOTD: "\u00a7aHello \uac00", Version: "26.3", Map: "lobby", Online: 2, Max: 20, Host: "127.0.0.1", Port: 25971,
	Names: []string{"Alice", "Bob"}, Software: "Gopher on 26.3", Plugins: []string{"WorldEdit 7.3", "Chat 1"},
}

func ask(kind byte, token uint32, more int) []byte {
	b := []byte{0xFE, 0xFD, kind, 1, 2, 3, 4}
	if kind == kindStatus {
		b = binary.BigEndian.AppendUint32(b, token)
	}
	return append(b, make([]byte, more)...)
}

// TestAnswers compares with what Paper 26.3 sends for the same facts.
func TestAnswers(t *testing.T) {
	conn, err := net.ListenUDP("udp", net.UDPAddrFromAddrPort(netip.MustParseAddrPort("127.0.0.1:0")))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error)
	s := &Server{Answer: func(_ context.Context, from netip.AddrPort, _ bool) (port.Census, bool) {
		return sample, from.Addr().IsLoopback()
	}}
	go func() { done <- s.Serve(ctx, conn) }()
	client, err := net.Dial("udp", conn.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	send := func(b []byte) string {
		t.Helper()
		if _, err := client.Write(b); err != nil {
			t.Fatal(err)
		}
		if err := client.SetReadDeadline(time.Now().Add(20 * time.Second)); err != nil {
			t.Fatal(err)
		}
		answer := make([]byte, 1<<16)
		n, err := client.Read(answer)
		if err != nil {
			t.Fatal(err)
		}
		return string(answer[:n])
	}
	challenge := send(ask(kindChallenge, 0, 0))
	token, err := strconv.ParseInt(strings.TrimSuffix(strings.TrimPrefix(challenge, "\x09\x01\x02\x03\x04"), "\x00"), 10, 32)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := send(ask(kindStatus, uint32(token), 0)), "\x00\x01\x02\x03\x04\u00a7aHello \uac00\x00SMP\x00lobby\x002\x0020\x00se127.0.0.1\x00"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	want := "\x00\x01\x02\x03\x04splitnum\x00\x80\x00hostname\x00\u00a7aHello \uac00\x00gametype\x00SMP\x00game_id\x00MINECRAFT\x00version\x0026.3\x00" +
		"plugins\x00Gopher on 26.3: WorldEdit 7.3; Chat 1\x00map\x00lobby\x00numplayers\x002\x00maxplayers\x0020\x00hostport\x0025971\x00hostip\x00127.0.0.1\x00\x00" +
		"\x01player_\x00\x00Alice\x00Bob\x00\x00"
	if got := send(ask(kindStatus, uint32(token), 4)); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	cancel()
	if err := <-done; err != nil {
		t.Error(err)
	}
}

func started(now *time.Duration) *Server {
	s := &Server{now: func() time.Duration { return *now }}
	s.begin()
	return s
}

func TestOnlyTheAskedAddressGetsAnAnswer(t *testing.T) {
	var now time.Duration
	s := started(&now)
	here, there := netip.MustParseAddrPort("192.0.2.1:1000"), netip.MustParseAddrPort("192.0.2.1:1001")
	token := s.token(here, 0)
	if _, r := s.read(ask(kindStatus, token, 0), here); r == nil || r.full {
		t.Errorf("got %v", r)
	}
	if _, r := s.read(ask(kindStatus, token, 0), there); r != nil {
		t.Error("the token of another port counts")
	}
	now = tokenLife + time.Second
	if _, r := s.read(ask(kindStatus, token, 4), here); r == nil || !r.full {
		t.Errorf("got %v a moment later", r)
	}
	now = 2*tokenLife + time.Second
	if _, r := s.read(ask(kindStatus, token, 0), here); r != nil {
		t.Error("the token never ends")
	}
	for _, broken := range []string{"", "\xfe\xfd\x09\x00", "\xfe\xfd\x00\x01\x02\x03\x04\x05", "\xfe\xfd\x05\x01\x02\x03\x04", "GET / HTTP/1.1"} {
		if reply, r := s.read([]byte(broken), here); reply != nil || r != nil {
			t.Errorf("%q gets an answer", broken)
		}
	}
}

func TestFloods(t *testing.T) {
	var now time.Duration
	s := started(&now)
	count := func(from string, times int) (n int) {
		for range times {
			if reply, _ := s.read(ask(kindChallenge, 0, 0), netip.MustParseAddrPort(from)); reply != nil {
				if n++; len(reply) > 17 {
					t.Fatalf("%d bytes for a stranger", len(reply))
				}
			}
		}
		return n
	}
	if n := count("192.0.2.1:1", 10*most); n != most {
		t.Errorf("one address got %d answers", n)
	}
	if n := count("[2001:db8::1]:1", most) + count("[2001:db8::2]:1", most); n != most {
		t.Errorf("one IPv6 network got %d answers", n)
	}
	if n := count("192.0.2.2:1", 1); n != 1 {
		t.Error("another address gets none")
	}
	n := 0
	for i := range 3 * networks {
		n += count(fmt.Sprintf("10.%d.%d.%d:1", i>>16, i>>8&255, i&255), 1)
	}
	if n > networks+most || len(s.counts) > networks+1 {
		t.Errorf("%d answers for so many addresses, %d are remembered", n, len(s.counts))
	}
	now = minute
	if n := count("192.0.2.1:1", 1); n != 1 {
		t.Error("nothing any more after a minute")
	}
}

func TestLongAnswersEnd(t *testing.T) {
	a := sample
	a.MOTD, a.Names = strings.Repeat("\uac00", maxText), make([]string, 5000)
	for i := range a.Names {
		a.Names[i] = fmt.Sprintf("Player%d", i)
	}
	a.Names[3] = ""
	b := encode(&a, request{full: true})
	if len(b) > maxAnswer || !strings.HasSuffix(string(b), "\x00\x00") || !strings.Contains(string(b), "\x00Player2\x00Player4\x00") {
		t.Errorf("got %d bytes that end with %q", len(b), b[len(b)-20:])
	}
}

func FuzzRequests(f *testing.F) {
	f.Add(ask(kindChallenge, 0, 0))
	f.Add(ask(kindStatus, 5, 4))
	var now time.Duration
	s := started(&now)
	f.Fuzz(func(t *testing.T, packet []byte) {
		now += minute
		s.read(packet, netip.MustParseAddrPort("192.0.2.1:1"))
	})
}
