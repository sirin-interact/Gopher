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
