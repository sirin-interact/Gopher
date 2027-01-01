package auth

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

var home = netip.MustParseAddr("203.0.113.7")

func TestOffline(t *testing.T) {
	p, err := Offline{}.Verify(t.Context(), "Steve", "", home)
	if err != nil || p.Name != "Steve" || hex.EncodeToString(p.ID[:]) != "5627dd98e6be3c21b8a8e92344183641" {
		t.Errorf("%+v, %v", p, err)
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func answer(status int, body string) transport {
	return func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: status, Status: http.StatusText(status), Body: io.NopCloser(strings.NewReader(body))}, nil
	}
}

func messageOf(err error) string {
	var d *Denied
	if !errors.As(err, &d) {
		return ""
	}
	switch v := d.Reason().Value.(type) {
	case string:
		return v
	case *nbt.Compound:
		s, _ := v.String("translate")
		return s
	}
	return ""
}

func TestMojangAcceptsJoinedPlayer(t *testing.T) {
	var asked string
	m := &Mojang{CheckAddr: true, Client: &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		asked = r.URL.String()
		return answer(200, `{"id":"00112233445566778899aabbccddeeff","name":"Steve","properties":[
			{"name":"textures","value":"dGV4","signature":"c2ln"}],"profileActions":[]}`)(r)
	})}}
	p, err := m.Verify(t.Context(), "steve", "-7c9d", home)
	if err != nil {
		t.Fatal(err)
	}
	if asked != "https://sessionserver.mojang.com/session/minecraft/hasJoined?ip=203.0.113.7&serverId=-7c9d&username=steve" {
		t.Error(asked)
	}
	if p.Name != "Steve" || p.ID[15] != 0xFF || len(p.Properties) != 1 || p.Properties[0].Signature != "c2ln" {
		t.Errorf("%+v", p)
	}
}

func TestMojangRefusals(t *testing.T) {
	const down, unverified = "multiplayer.disconnect.authservers_down", "multiplayer.disconnect.unverified_username"
	for name, c := range map[string]struct {
		transport transport
		want      string
	}{
		"no session":    {answer(204, ""), unverified},
		"empty body":    {answer(200, ""), unverified},
		"no id":         {answer(200, "{}"), unverified},
		"bad id":        {answer(200, `{"id":"12"}`), unverified},
		"broken json":   {answer(200, "<html>"), down},
		"server error":  {answer(503, "busy"), down},
		"rate limit":    {answer(429, ""), down},
		"no connection": {func(*http.Request) (*http.Response, error) { return nil, errors.New("connection refused") }, down},
	} {
		m := &Mojang{Client: &http.Client{Transport: c.transport}}
		_, err := m.Verify(t.Context(), "Steve", "secret-session", home)
		if got := messageOf(err); got != c.want {
			t.Errorf("%s: %q, %v", name, got, err)
		}
		if err != nil && strings.Contains(err.Error(), "secret-session") {
			t.Errorf("%s: error repeats the session id: %v", name, err)
		}
	}
	m := &Mojang{Client: &http.Client{Transport: answer(500, "")}, Down: text.Plain("Come back later")}
	if _, err := m.Verify(t.Context(), "Steve", "", home); messageOf(err) != "Come back later" {
		t.Error(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	m.Client = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})}
	if _, err := m.Verify(ctx, "Steve", "", home); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}

// silent is a connection whose other end disappears without a word.
type silent struct {
	net.Conn
	gone   *atomic.Bool
	closed context.Context
	cancel func()
}

func (s silent) Read(b []byte) (int, error) {
	n, err := s.Conn.Read(b)
	if s.gone.Load() {
		<-s.closed.Done()
		return 0, net.ErrClosed
	}
	return n, err
}

func (s silent) Close() error {
	s.cancel()
	return s.Conn.Close()
}

func TestMojangReplacesDeadConnection(t *testing.T) {
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"id":"00112233445566778899aabbccddeeff"}`)
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	m := NewMojang()
	tr := m.Client.Transport.(*http.Transport)
	defer tr.CloseIdleConnections()
	tr.HTTP2.SendPingTimeout /= 10
	tr.HTTP2.PingTimeout /= 10
	tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	var gone atomic.Bool
	tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		c, err := new(net.Dialer).DialContext(ctx, network, srv.Listener.Addr().String())
		closed, cancel := context.WithCancel(context.Background())
		return silent{c, &gone, closed, cancel}, err
	}
	if _, err := m.Verify(t.Context(), "Steve", "", home); err != nil {
		t.Fatal(err)
	}
	gone.Store(true)
	if _, err := m.Verify(t.Context(), "Steve", "", home); err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Error(err)
	}
	gone.Store(false)
	if _, err := m.Verify(t.Context(), "Steve", "", home); err != nil {
		t.Error(err)
	}
}

func field(s string) []byte { return append(binary.AppendUvarint(nil, uint64(len(s))), s...) }

func forwarding(secret string, version byte, tail ...[]byte) []byte {
	id := bytes.Repeat([]byte{0xAB}, 16)
	body := append(append([]byte{version}, field("198.51.100.4")...), id...)
	body = append(body, field("Alex")...)
	body = append(body, bytes.Join(tail, nil)...)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return append(mac.Sum(nil), body...)
}

func TestVelocity(t *testing.T) {
	v := Velocity{Secret: []byte("hunter2")}
	if channel, payload := v.Query(); channel != "velocity:player_info" || !bytes.Equal(payload, []byte{4}) {
		t.Errorf("query %s %x", channel, payload)
	}
	props := [][]byte{{2}, field("textures"), field("dGV4"), {1}, field("c2ln"), field("plain"), field("x"), {0}}
	for _, version := range []byte{1, 4} {
		p, addr, err := v.Identify("ignored", forwarding("hunter2", version, props...))
		if err != nil {
			t.Fatal(err)
		}
		if p.Name != "Alex" || p.ID[0] != 0xAB || addr != netip.MustParseAddr("198.51.100.4") ||
			len(p.Properties) != 2 || p.Properties[0].Signature != "c2ln" || p.Properties[1].Value != "x" {
			t.Errorf("%+v from %v", p, addr)
		}
	}
	good := forwarding("hunter2", 4, props...)
	forged := bytes.Clone(good)
	forged[len(forged)-3] ^= 1
	for name, c := range map[string]struct {
		secret string
		data   []byte
		want   error
	}{
		"wrong secret":    {"hunter3", good, errSignature},
		"no secret":       {"", forwarding("", 4, props...), errSignature},
		"changed data":    {"hunter2", forged, errSignature},
		"short":           {"hunter2", good[:20], errSignature},
		"newer version":   {"hunter2", forwarding("hunter2", 5, props...), errVersion},
		"truncated":       {"hunter2", forwarding("hunter2", 4, []byte{2}, field("textures")), errData},
		"many properties": {"hunter2", forwarding("hunter2", 4, []byte{0xFF, 0xFF, 0x03}), errData},
		"direct":          {"hunter2", nil, nil},
	} {
		p, addr, err := Velocity{Secret: []byte(c.secret)}.Identify("Alex", c.data)
		if err == nil || c.want != nil && !errors.Is(err, c.want) || messageOf(err) == "" {
			t.Errorf("%s: %+v from %v, %v", name, p, addr, err)
		}
	}
}

func TestBungee(t *testing.T) {
	const id = "00112233445566778899aabbccddeeff"
	p, addr, err := Bungee{}.Identify("Steve", []byte("play.example.com\x00::ffff:198.51.100.4\x00"+id+
		"\x00[{\"name\":\"textures\",\"value\":\"dGV4\",\"signature\":\"c2ln\"}]"))
	if err != nil || p.Name != "Steve" || p.ID[1] != 0x11 || addr != netip.MustParseAddr("198.51.100.4") || len(p.Properties) != 1 {
		t.Errorf("%+v from %v, %v", p, addr, err)
	}
	if _, _, err := (Bungee{}).Identify("Steve", []byte("play.example.com\x00198.51.100.4\x00"+id)); err != nil {
		t.Error(err)
	}
	for _, host := range []string{
		"play.example.com",
		"play.example.com\x00FML3\x00",
		"play.example.com\x00nowhere\x00" + id,
		"play.example.com\x00198.51.100.4\x00" + id[1:],
		"play.example.com\x00198.51.100.4\x00" + id + "\x00{",
		"a\x00198.51.100.4\x00" + id + "\x00[]\x00more",
	} {
		if _, _, err := (Bungee{}).Identify("Steve", []byte(host)); messageOf(err) == "" {
			t.Errorf("%q: %v", host, err)
		}
	}
}

func FuzzVelocity(f *testing.F) {
	f.Add([]byte{2, 1, 'a', 1, 'b', 1, 1, 'c'})
	f.Fuzz(func(t *testing.T, tail []byte) {
		p, _, err := Velocity{Secret: []byte("s")}.Identify("", forwarding("s", 4, tail))
		if err == nil && len(p.Properties) > maxProperties {
			t.Error(len(p.Properties))
		}
	})
}

// FuzzBungee reads the host of a handshake. Anybody who reaches the port sends what he likes there.
func FuzzBungee(f *testing.F) {
	const id = "00112233445566778899aabbccddeeff"
	f.Add([]byte("a\x00198.51.100.4\x00" + id + "\x00[{\"name\":\"textures\",\"value\":\"dGVzdA==\",\"signature\":\"c2ln\"}]"))
	f.Add([]byte("a\x00::ffff:198.51.100.4%eth0\x00" + id))
	f.Add([]byte("a\x00198.51.100.4\x00" + id + "\x00[" + strings.Repeat("{},", 200) + "{}]"))
	f.Fuzz(func(t *testing.T, host []byte) {
		p, addr, err := Bungee{}.Identify("Steve", host)
		if err != nil {
			return
		}
		if !addr.IsValid() || p.Name != "Steve" || len(p.Properties) > maxProperties {
			t.Errorf("%v from %q with %d properties", p.Name, addr, len(p.Properties))
		}
	})
}
