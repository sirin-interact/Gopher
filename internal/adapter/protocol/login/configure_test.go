package login

import (
	"encoding/hex"
	"errors"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
)

// configuringClient brings a client to the first question of the configuration.
func configuringClient(t *testing.T, s *Server) (*client, <-chan outcome) {
	c, done := dial(t, s, &door{})
	c.hello("Steve")
	c.login()
	c.want("custom_payload")
	c.want("update_enabled_features")
	c.want("select_known_packs")
	return c, done
}

func TestConfigurationKeepAlive(t *testing.T) {
	s := newServer(t, options(latest))
	s.beatInterval = 40 * time.Millisecond
	c, done := configuringClient(t, s)
	for range 4 {
		id := c.want("keep_alive").I64()
		c.send("keep_alive", func(w *wire.Writer) { w.I64(id) })
	}
	c.want("keep_alive")
	c.wantDisconnect("disconnect.timeout")
	var r *Refusal
	if _, err := receive(t, done); !errors.As(err, &r) {
		t.Error(err)
	}

	c, done = configuringClient(t, s)
	id := c.want("keep_alive").I64()
	c.send("keep_alive", func(w *wire.Writer) { w.I64(id + 1) })
	c.wantDisconnect("disconnect.timeout")
	receive(t, done)
}

func TestKeepAliveInsideFrame(t *testing.T) {
	s := newServer(t, options(latest))
	s.beatInterval = 60 * time.Millisecond
	c, done := configuringClient(t, s)
	c.add("select_known_packs", c.vanillaPack)
	split := c.out
	c.conn.Write(split[:5])
	id := c.want("keep_alive").I64()
	c.conn.Write(split[5:])
	c.out = nil
	c.send("keep_alive", func(w *wire.Writer) { w.I64(id) })
	c.registries()
	c.want("finish_configuration")
	c.send("finish_configuration", nil)
	if _, err := receive(t, done); err != nil {
		t.Error(err)
	}
}

func TestResourcePackAnswers(t *testing.T) {
	const declined, failed = packDeclined, 2
	for _, c := range []struct {
		required bool
		status   int32
		kicked   bool
	}{{true, declined, true}, {true, failed, false}, {false, declined, false}, {false, 0, false}} {
		o := options(latest)
		o.Pack = &out.Pack{ID: steve.ID, URL: "https://example.com/p.zip", Required: c.required}
		client, done := configuringClient(t, newServer(t, o))
		client.send("select_known_packs", client.vanillaPack)
		client.registries()
		client.want("resource_pack_push")
		client.send("resource_pack", func(w *wire.Writer) { w.UUID([16]byte{1}); w.VarInt(declined) })
		client.send("resource_pack", func(w *wire.Writer) { w.UUID(steve.ID); w.VarInt(c.status) })
		if c.kicked {
			client.wantDisconnect("multiplayer.requiredTexturePrompt.disconnect")
		} else {
			client.want("finish_configuration")
			client.send("finish_configuration", nil)
		}
		if _, err := receive(t, done); (err != nil) != c.kicked {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

func TestConfigurationErrors(t *testing.T) {
	for name, c := range map[string]struct {
		act  func(*client)
		want string
	}{
		"early finish":     {func(c *client) { c.send("finish_configuration", nil) }, "disconnect.packetError"},
		"unknown packet":   {func(c *client) { c.queue(0x40, nil); c.flush() }, "disconnect.packetError"},
		"no code expected": {func(c *client) { c.send("accept_code_of_conduct", nil) }, "disconnect.packetError"},
		"trailing data": {func(c *client) {
			c.send("pong", nil)
			c.send("select_known_packs", func(w *wire.Writer) { w.VarInt(0); w.U8(0) })
		}, "disconnect.packetError"},
		"too many packs": {func(c *client) { c.send("select_known_packs", func(w *wire.Writer) { w.VarInt(65) }) }, "disconnect.packetError"},
		"unasked beat":   {func(c *client) { c.send("keep_alive", func(w *wire.Writer) { w.I64(1) }) }, "disconnect.timeout"},
		"unasked cookie": {func(c *client) { c.send("cookie_response", func(w *wire.Writer) { w.String("a:b"); w.Bool(false) }) },
			"multiplayer.disconnect.unexpected_query_response"},
		"packs twice": {func(c *client) {
			c.send("select_known_packs", c.vanillaPack)
			c.registries()
			c.want("finish_configuration")
			c.send("select_known_packs", c.vanillaPack)
		}, "disconnect.packetError"},
		"flood": {func(c *client) {
			for range maxPackets {
				c.add("pong", func(w *wire.Writer) { w.I32(0) })
			}
			c.flush()
		}, "disconnect.exceeded_packet_rate"},
	} {
		t.Run(name, func(t *testing.T) {
			client, done := configuringClient(t, newServer(t, options(latest)))
			c.act(client)
			client.wantDisconnect(c.want)
			if _, err := receive(t, done); err == nil {
				t.Error("no error")
			}
		})
	}
}

func TestSettings(t *testing.T) {
	for packet, want := range map[string]in.Settings{
		"05656e5f75730c00017f01000100": {Locale: "en_us", ViewDistance: 12, ChatColors: true, SkinParts: 0x7F, Listed: true},
		"05656e5f75730c09017f07000109": {Locale: "en_us", ViewDistance: 12, ChatColors: true, SkinParts: 0x7F, LeftHanded: true, Listed: true},
	} {
		b, _ := hex.DecodeString(packet)
		r := wire.NewReader(b)
		if got := readSettings(r); got != want || r.Close() != nil {
			t.Errorf("%s: %+v, %v", packet, got, r.Err())
		}
	}
}
