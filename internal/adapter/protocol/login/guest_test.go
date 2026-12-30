package login

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// playCodec has the packets that the tests send, with the ids of the play state.
type playCodec struct{ port.Codec }

const (
	playPayload = 0x40 + iota
	playCookie
	playAskCookie
	playTransfer
	playClick
	playChat
)

func playFinder(find func(state, direction, name string) (int32, bool)) func(state, direction, name string) (int32, bool) {
	known := map[string]int32{"custom_payload": playPayload, "store_cookie": playCookie, "cookie_request": playAskCookie, "transfer": playTransfer,
		"custom_click_action": playClick}
	return func(state, direction, name string) (int32, bool) {
		if state != "play" {
			return find(state, direction, name)
		}
		if id, ok := known[name]; ok {
			return id, true
		}
		return int32(0x60 + len(name)), true
	}
}

func (playCodec) Append(dst []byte, m out.Message) ([]byte, error) {
	w := wire.Writer{B: dst}
	switch m := m.(type) {
	case *out.Payload:
		w.VarInt(playPayload)
		w.String(string(m.Channel))
		w.Raw(m.Data)
	case *out.AskCookie:
		w.VarInt(playAskCookie)
		w.String(string(m.Key))
	case *out.SystemChat:
		w.VarInt(playChat)
	default:
		return dst, fmt.Errorf("no packet for %T", m)
	}
	return w.B, nil
}

func (playCodec) Decode(packet []byte) (in.Message, error) {
	r := wire.NewReader(packet)
	switch r.VarInt() {
	case playClick:
		m := in.ClickAction{ID: key.Key(r.Identifier())}
		m.Data = r.NBT()
		return m, r.Close()
	case playPayload:
		return in.Payload{Channel: key.Key(r.Identifier()), Data: r.Rest()}, nil
	}
	return in.Ignored{}, nil
}

// talk is a visit that a test holds in its hands.
type talk struct {
	port.Guest
	again   bool
	prepare func(context.Context, *talk, port.Player) error
	rules   func(p port.Player, usual string) string // nil changes nothing
	heard   chan in.Message
	over    chan error
}

func (v *talk) Rules(_ context.Context, p port.Player, usual string) string {
	if v.rules == nil {
		return usual
	}
	return v.rules(p, usual)
}

func (v *talk) Prepare(ctx context.Context, p port.Player) error { return v.prepare(ctx, v, p) }
func (v *talk) Hear(m in.Message)                                { v.heard <- m }
func (v *talk) Over(err error)                                   { v.over <- err }

func talking(prepare func(context.Context, *talk, port.Player) error) (*door, *talk) {
	v := &talk{prepare: prepare, heard: make(chan in.Message, 100), over: make(chan error, 1)}
	return &door{visit: func(g port.Guest, again bool) port.Visit { v.Guest, v.again = g, again; return v }}, v
}

func guestOptions() Options {
	o := options(latest)
	o.Codec, o.Packets = playCodec{}, playFinder(o.Packets)
	o.Data.Reg["minecraft:dialog"] = &registry.Registry{Name: "minecraft:dialog", Synced: true, Keys: []key.Key{"example:rules"},
		Values: []*nbt.Compound{nbt.NewCompound().Put("type", "minecraft:notice")}}
	return o
}

func (c *client) ready() {
	c.t.Helper()
	c.configure()
	c.send("client_information", func(w *wire.Writer) { writeSettings(w) })
	c.send("select_known_packs", c.vanillaPack)
	for {
		if name, _, err := c.read(); err != nil {
			c.t.Fatal(err)
		} else if name == "update_tags" {
			return
		}
	}
}

func writeSettings(w *wire.Writer) {
	w.String("ko_kr")
	w.I8(7)
	w.VarInt(0)
	w.Bool(true)
	w.U8(0x7F)
	w.VarInt(1)
	w.Bool(false)
	w.Bool(true)
	w.VarInt(0)
}

// TestTalkBeforeTheGame: a plugin shows a dialog for minutes, and the client answers it and every keep-alive of the configuration.
func TestTalkBeforeTheGame(t *testing.T) { synctest.Test(t, testTalkBeforeTheGame) }

func testTalkBeforeTheGame(t *testing.T) {
	d, v := talking(func(_ context.Context, v *talk, p port.Player) error {
		if p.Settings.Locale != "ko_kr" || p.Profile.Name != "Steve" || v.again || v.Remote() != remote {
			t.Errorf("%+v", p)
		}
		ask := nbt.NewCompound().Put("type", "minecraft:confirmation")
		if err := errors.Join(v.Send(&out.Dialog{ID: registry.None, Body: ask}), v.Send(&out.Payload{Channel: "a:b", Data: []byte{7}})); err != nil {
			t.Error(err)
		}
		for m := range v.heard {
			if click, ok := m.(in.ClickAction); ok {
				if click.ID != "a:login" || click.Data != "secret" {
					t.Errorf("%+v", click)
				}
				break
			}
		}
		if err := errors.Join(v.Send(&out.Dialog{ID: 0}), v.Send(&out.ClearChat{})); err != nil {
			t.Error(err)
		}
		if v.Send(&out.SystemChat{}) == nil || v.Send(&out.Dialog{ID: 1}) == nil {
			t.Error("something that this state does not know was sent")
		}
		return nil
	})
	c, done := dialPipe(t, newServer(t, guestOptions()), d)
	c.ready()
	if got, _ := c.want("show_dialog").NBT().(*nbt.Compound).String("type"); got != "minecraft:confirmation" {
		t.Error(got)
	}
	if r := c.want("custom_payload"); r.String(10) != "a:b" || r.U8() != 7 || r.Close() != nil {
		t.Error("wrong payload")
	}
	for range 20 { // five minutes
		id := c.want("keep_alive").I64()
		c.send("keep_alive", func(w *wire.Writer) { w.I64(id) })
	}
	c.send("custom_click_action", func(w *wire.Writer) { w.String("a:login"); w.NBT("secret") })
	if got, _ := c.want("show_dialog").NBT().(*nbt.Compound).String("type"); got != "minecraft:notice" {
		t.Error(got)
	}
	c.want("reset_chat")
	c.want("finish_configuration")
	synctest.Wait()
	if v.Send(&out.ClearChat{}) == nil {
		t.Error("something was sent after the end")
	}
	c.send("finish_configuration", nil)
	if o := <-done; o.err != nil {
		t.Error(o.err)
	}
	if err := <-v.over; err != nil {
		t.Error(err)
	}
	v.Close(text.Plain("too late"))
}

func TestSilentClientDuringTalk(t *testing.T) { synctest.Test(t, testSilentClientDuringTalk) }

func testSilentClientDuringTalk(t *testing.T) {
	d, v := talking(func(ctx context.Context, _ *talk, _ port.Player) error { <-ctx.Done(); return ctx.Err() })
	c, done := dialPipe(t, newServer(t, guestOptions()), d)
	start := time.Now()
	c.ready()
	c.want("keep_alive")
	c.wantDisconnect("disconnect.timeout")
	if o := <-done; o.err == nil || time.Since(start) > 31*time.Second {
		t.Error(o.err, time.Since(start))
	}
	if err := <-v.over; err == nil {
		t.Error("the visit ended well")
	}
}

func TestSentAwayDuringTalk(t *testing.T) {
	for name, c := range map[string]struct {
		prepare func(context.Context, *talk, port.Player) error
		want    string
	}{
		"closed": {func(ctx context.Context, v *talk, _ port.Player) error {
			v.Send(&out.AskCookie{Key: "a:b"})
			v.Close(text.Plain("wrong password"))
			<-ctx.Done()
			return ctx.Err()
		}, "wrong password"},
		"refused": {func(_ context.Context, v *talk, _ port.Player) error {
			v.Send(&out.AskCookie{Key: "a:b"})
			return &Refusal{Message: text.Plain("no")}
		}, "no"},
		"panic": {func(_ context.Context, v *talk, _ port.Player) error {
			v.Send(&out.AskCookie{Key: "a:b"})
			panic("bomb")
		}, "multiplayer.disconnect.generic"},
	} {
		t.Run(name, func(t *testing.T) {
			d, v := talking(c.prepare)
			client, done := dial(t, newServer(t, guestOptions()), d)
			client.ready()
			client.want("cookie_request")
			client.wantDisconnect(c.want)
			if _, err := receive(t, done); err == nil {
				t.Error("no error")
			}
			if err := <-v.over; err == nil {
				t.Error("the visit ended well")
			}
		})
	}
}

// TestCookies: only somebody who was asked for a cookie may answer.
func TestCookies(t *testing.T) {
	answer := func(w *wire.Writer) { w.String("a:b"); w.Bool(false) }
	d, _ := talking(func(ctx context.Context, v *talk, _ port.Player) error {
		v.Send(&out.AskCookie{Key: "a:b"})
		<-ctx.Done()
		return ctx.Err()
	})
	c, done := dial(t, newServer(t, guestOptions()), d)
	c.ready()
	c.want("cookie_request")
	c.send("cookie_response", answer)
	c.send("cookie_response", answer)
	c.wantDisconnect("multiplayer.disconnect.unexpected_query_response")
	receive(t, done)
}

// TestCrammedClient: a plugin cannot fill the memory with what a client does not read.
func TestCrammedClient(t *testing.T) { synctest.Test(t, testCrammedClient) }

func testCrammedClient(t *testing.T) {
	d, v := talking(func(ctx context.Context, v *talk, _ port.Player) error {
		data := make([]byte, 1<<20)
		for i := range data {
			data[i] = byte(i * i >> 7)
		}
		for n := 0; ; n++ {
			if err := v.Send(&out.Payload{Channel: "a:b", Data: data}); err != nil {
				return err
			}
			if n > 1000 {
				t.Error("everything was taken")
				return nil
			}
		}
	})
	o := guestOptions()
	o.Threshold = -1
	c, done := dialPipe(t, newServer(t, o), d)
	c.ready()
	if o := <-done; o.err == nil {
		t.Error("no error")
	}
	<-v.over
}

// TestRulesOfOthers has somebody who names rules where the owner has none, and leaves out those of the owner.
func TestRulesOfOthers(t *testing.T) {
	for own, other := range map[string]string{"": "be kind", "be nice": ""} {
		o := guestOptions()
		if own != "" {
			o.Conduct = func(string) string { return own }
		}
		d, v := talking(func(context.Context, *talk, port.Player) error { return nil })
		v.rules = func(p port.Player, usual string) string {
			if usual != own || p.Profile.Name == "" {
				t.Errorf("asked about %q for %q", usual, p.Profile.Name)
			}
			return other
		}
		c, done := dial(t, newServer(t, o), d)
		c.ready()
		if other != "" {
			if got := c.want("code_of_conduct").String(100); got != other {
				t.Errorf("the rules are %q", got)
			}
			c.send("accept_code_of_conduct", nil)
		}
		c.want("finish_configuration")
		c.send("finish_configuration", nil)
		if _, err := receive(t, done); err != nil {
			t.Error(err)
		}
	}
}

// TestAgreement: the rules come in the language of the client, and nobody gets further without accepting them.
func TestAgreement(t *testing.T) {
	o := guestOptions()
	o.Conduct = func(locale string) string { return map[string]string{"ko_kr": "be nice"}[locale] }
	prepared := make(chan struct{}, 2)
	d, _ := talking(func(context.Context, *talk, port.Player) error { prepared <- struct{}{}; return nil })
	c, done := dial(t, newServer(t, o), d)
	c.ready()
	if got := c.want("code_of_conduct").String(100); got != "be nice" {
		t.Errorf("the rules are %q", got)
	}
	if len(prepared) != 0 {
		t.Error("the door did not wait")
	}
	c.send("accept_code_of_conduct", nil)
	c.want("finish_configuration")
	c.send("finish_configuration", nil)
	if _, err := receive(t, done); err != nil {
		t.Error(err)
	}
}
