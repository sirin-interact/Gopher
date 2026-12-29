package login

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"net/netip"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/auth"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func TestVelocity(t *testing.T) {
	forward := func(secret string) func(*wire.Writer) {
		return func(w *wire.Writer) {
			var body wire.Writer
			body.VarInt(4)
			body.String("198.51.100.4")
			body.UUID(steve.ID)
			body.String("Steve")
			writeProperties(&body, steve.Properties)
			mac := hmac.New(sha256.New, []byte(secret))
			mac.Write(body.B)
			w.VarInt(1)
			w.Bool(true)
			w.Raw(mac.Sum(nil))
			w.Raw(body.B)
		}
	}
	for _, v := range versions {
		o := options(v)
		o.Online, o.Proxy = true, auth.Velocity{Secret: []byte("hunter2")}
		s := newServer(t, o)

		var seen port.LoginAttempt
		c, done := dial(t, s, &door{admit: func(_ context.Context, a port.LoginAttempt) (port.Admission, error) {
			seen = a
			return port.Admission{OK: true, Profile: a.Profile}, nil
		}})
		c.hello("steve")
		c.wantHex("custom_query", "04011476656c6f636974793a706c617965725f696e666f04")
		c.send("custom_query_answer", forward("hunter2"))
		c.login()
		c.want("custom_payload")
		c.want("update_enabled_features")
		c.want("select_known_packs")
		c.send("select_known_packs", c.vanillaPack)
		c.registries()
		c.want("finish_configuration")
		c.send("finish_configuration", nil)
		session, err := receive(t, done)
		if err != nil {
			t.Fatal(err)
		}
		address := netip.MustParseAddrPort("198.51.100.4:50123")
		if session.Remote != address || seen.Remote != address || !seen.Online || seen.Profile.ID != steve.ID ||
			seen.Profile.Name != "Steve" || len(seen.Profile.Properties) != 1 {
			t.Errorf("%s: %+v", v.Name, seen)
		}

		for name, reply := range map[string]func(*wire.Writer){
			"wrong secret": forward("hunter3"),
			"no proxy":     func(w *wire.Writer) { w.VarInt(1); w.Bool(false) },
		} {
			c, done := dial(t, s, &door{admit: func(context.Context, port.LoginAttempt) (port.Admission, error) {
				t.Error("admitted")
				return port.Admission{}, nil
			}})
			c.hello("Steve")
			c.want("custom_query")
			c.send("custom_query_answer", reply)
			c.want("login_disconnect")
			c.wantClosed()
			if session, err := receive(t, done); session != nil || err == nil {
				t.Errorf("%s %s: accepted", v.Name, name)
			}
		}

		c, done = dial(t, s, &door{})
		c.hello("Steve")
		c.want("custom_query")
		c.send("custom_query_answer", func(w *wire.Writer) { w.VarInt(9); w.Bool(false) })
		c.wantDisconnect("multiplayer.disconnect.unexpected_query_response")
		receive(t, done)
	}
}

func TestBungeeCord(t *testing.T) {
	o := options(latest)
	o.Proxy = auth.Bungee{}
	s := newServer(t, o)
	var seen port.LoginAttempt
	d := &door{admit: func(_ context.Context, a port.LoginAttempt) (port.Admission, error) {
		seen = a
		return port.Admission{OK: true, Profile: a.Profile}, nil
	}}
	c, _ := dial(t, s, d)
	c.handshake("play.example.com\x00198.51.100.4\x0000112233445566778899aabbccddeeff", nextLogin)
	c.send("hello", func(w *wire.Writer) { w.String("Steve"); w.UUID([16]byte{}) })
	c.login()
	if seen.Profile.ID != steve.ID || seen.Host != "play.example.com:25565" || seen.Remote.Addr() != netip.MustParseAddr("198.51.100.4") {
		t.Errorf("%+v", seen)
	}
	c, done := dial(t, s, d)
	c.hello("Steve")
	c.want("login_disconnect")
	if _, err := receive(t, done); err == nil {
		t.Error("direct connection accepted")
	}

	skin := "\x00198.51.100.4\x0000112233445566778899aabbccddeeff\x00[{\"name\":\"textures\",\"value\":\"" + strings.Repeat("A", 3000) + "\"}]"
	c, _ = dial(t, s, d)
	c.handshake("play.example.com"+skin, nextLogin)
	c.send("hello", func(w *wire.Writer) { w.String("Steve"); w.UUID([16]byte{}) })
	c.login()
	if len(seen.Profile.Properties) != 1 {
		t.Errorf("%+v", seen)
	}
	c, done = dial(t, newServer(t, options(latest)), d)
	c.handshake("play.example.com"+skin, nextLogin)
	c.flush()
	c.wantClosed()
	if _, err := receive(t, done); err == nil {
		t.Error("long host accepted without proxy")
	}
}

// Who hears the handshake may say where a player comes from and who he is, but does not replace the check of accounts.
func TestHandshakeIsHeard(t *testing.T) {
	from := netip.MustParseAddrPort("198.51.100.4:25")
	known := &port.Profile{ID: steve.ID, Properties: steve.Properties}
	offline, _ := auth.Offline{}.Verify(t.Context(), "Steve", "", from.Addr())
	for name, c := range map[string]struct {
		online, proxy bool
		says          port.Greeting // the rest stays as it is
		deaf          bool
		forwarded     bool
		want          string // the next packet that is not about compression
		id            [16]byte
		skins         int
	}{
		"nothing":             {deaf: true, want: "login_finished", id: offline.ID},
		"where":               {says: port.Greeting{Remote: from}, want: "login_finished", id: offline.ID},
		"who":                 {says: port.Greeting{Remote: from, Known: known}, want: "login_finished", id: steve.ID, skins: 1},
		"who with an account": {online: true, says: port.Greeting{Remote: from, Known: known}, want: "key"},
		"refusal":             {says: port.Greeting{Refusal: text.Plain("Not this way")}, want: "login_disconnect"},
		"proxy":               {proxy: true, forwarded: true, deaf: true, want: "login_disconnect"},
		"instead of a proxy":  {proxy: true, forwarded: true, says: port.Greeting{Remote: from, Known: known}, want: "login_finished", id: steve.ID, skins: 1},
	} {
		t.Run(name, func(t *testing.T) {
			o := options(latest)
			if o.Online = c.online; c.proxy {
				o.Proxy = auth.Bungee{}
			}
			var seen port.LoginAttempt
			d := &door{
				greet: func(_ context.Context, g *port.Greeting) (bool, error) {
					if want := "example.com\x00" + strings.Repeat("A", 2000); g.Host != want || g.Remote != remote || g.Forwarded != c.forwarded {
						t.Errorf("greeted with %d bytes of host from %v, forwarded: %v", len(g.Host), g.Remote, g.Forwarded)
					}
					if !c.deaf {
						c.says.Host = "play.example.com"
						*g = c.says
						g.Forwarded = c.forwarded
					}
					return !c.deaf, nil
				},
				admit: func(_ context.Context, a port.LoginAttempt) (port.Admission, error) {
					seen = a
					return port.Admission{OK: true, Profile: a.Profile}, nil
				},
			}
			k, _ := dial(t, newServer(t, o), d)
			k.handshake("example.com\x00"+strings.Repeat("A", 2000), nextLogin)
			k.send("hello", func(w *wire.Writer) { w.String("Steve"); w.UUID([16]byte{}) })
			if c.want != "login_finished" {
				k.want(c.want)
				return
			}
			k.login()
			host, where := "play.example.com:25565", from
			if c.deaf {
				host, where = "example.com:25565", remote
			}
			if seen.Host != host || seen.Remote != where || seen.Profile.ID != c.id || len(seen.Profile.Properties) != c.skins || seen.Profile.Name != "Steve" {
				t.Errorf("%+v", seen)
			}
		})
	}
}
