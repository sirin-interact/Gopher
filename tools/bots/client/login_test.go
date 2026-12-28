package client_test

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/tools/bots/client"
	"github.com/sirin-interact/gopher/tools/bots/layout"
	"github.com/sirin-interact/gopher/tools/bots/mini"
)

// script is a server that says what a test tells it, without compression.
type script struct {
	t       *testing.T
	packets map[string][]string
	conn    net.Conn
	in      *frame.Reader
}

func (s *script) say(state layout.State, name string, body func(*wire.Writer)) {
	s.t.Helper()
	frames, err := frame.NewEncoder(1)
	if err != nil {
		s.t.Fatal(err)
	}
	var w wire.Writer
	w.VarInt(int32(slices.Index(s.packets[state.String()+".clientbound"], name)))
	if body != nil {
		body(&w)
	}
	b, err := frames.Append(nil, w.B, -1)
	if err != nil {
		s.t.Fatal(err)
	}
	s.conn.Write(b)
}

func (s *script) hear(state layout.State, name string) *wire.Reader {
	s.t.Helper()
	b, err := s.in.Next()
	if err != nil {
		s.t.Errorf("waiting for %s: %v", name, err)
		return wire.NewReader(nil)
	}
	r := wire.NewReader(b)
	if id := r.VarInt(); int(id) != slices.Index(s.packets[state.String()+".serverbound"], name) {
		s.t.Errorf("got packet %d instead of %s", id, name)
	}
	return r
}

// play joins a scripted server and returns how that ended.
func play(t *testing.T, protocol int32, act func(*script)) error {
	t.Helper()
	game := gameOf(t, protocol)
	here, there := net.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer there.Close()
		there.SetDeadline(time.Now().Add(patience))
		s := &script{t, layout.PacketNames(protocol), there, frame.NewReader(there, frame.MaxPacket)}
		s.in.Next()
		s.hear(layout.Login, "hello")
		act(s)
	}()
	ctx, cancel := context.WithTimeout(t.Context(), patience)
	defer cancel()
	_, err := game.Join(ctx, here, client.Options{Name: "Steve", Host: "localhost:25565"})
	<-done
	return err
}

func finished(flags uint8) func(*wire.Writer) {
	return func(w *wire.Writer) {
		w.UUID([16]byte{1})
		w.String("Steve")
		w.VarInt(0)
		w.UUID([16]byte{2})
		w.U8(flags)
	}
}

func TestLoginRules(t *testing.T) {
	threshold := func(w *wire.Writer) { w.VarInt(256) }
	for _, c := range []struct {
		name, want string
		act        func(*script)
	}{
		{"encryption without keys", "without keys", func(s *script) { s.say(layout.Login, "apply_options", func(w *wire.Writer) { w.U8(1) }) }},
		{"compression without threshold", "without a new threshold", func(s *script) { s.say(layout.Login, "login_finished", finished(2)) }},
		{"threshold twice", "twice", func(s *script) {
			s.say(layout.Login, "setup_compression", threshold)
			s.say(layout.Login, "setup_compression", threshold)
		}},
		{"threshold without switch", "without the announced compression", func(s *script) {
			s.say(layout.Login, "setup_compression", threshold)
			s.say(layout.Login, "login_finished", finished(0))
			s.hear(layout.Login, "login_acknowledged")
		}},
		{"another player", `logged in as "Alex" instead of "Steve"`, func(s *script) {
			s.say(layout.Login, "login_finished", func(w *wire.Writer) {
				w.UUID([16]byte{1})
				w.String("Alex")
				w.VarInt(0)
				w.UUID([16]byte{2})
				w.U8(0)
			})
		}},
		{"broken key", "not an X25519 key", func(s *script) {
			s.say(layout.Login, "key", func(w *wire.Writer) {
				w.I64(1)
				w.String("server")
				w.Bytes(make([]byte, 44))
				w.Bool(false)
			})
		}},
		{"refused", "kicked: full", func(s *script) {
			s.say(layout.Login, "login_disconnect", func(w *wire.Writer) { w.String(`{"text":"full"}`) })
		}},
		{"wrong state", "no packet 40 in the login state", func(s *script) {
			b, _ := (&frame.Encoder{}).Append(nil, []byte{40}, -1)
			s.conn.Write(b)
		}},
		{"no registries", "before any registry", func(s *script) {
			enterConfiguration(s)
			s.say(layout.Configuration, "finish_configuration", nil)
		}},
		{"entry without pack", "no pack to take it from", func(s *script) {
			enterConfiguration(s)
			s.say(layout.Configuration, "registry_data", func(w *wire.Writer) {
				w.String("minecraft:world_clock")
				w.VarInt(1)
				w.String("minecraft:overworld")
				w.Bool(false)
			})
		}},
		{"tags of a server registry", "unknown or repeated registry", func(s *script) {
			enterConfiguration(s)
			s.say(layout.Configuration, "update_tags", func(w *wire.Writer) {
				w.VarInt(1)
				w.String("minecraft:worldgen/structure")
				w.VarInt(0)
			})
		}},
		{"transfer", "transferred to example.com:25566", func(s *script) {
			enterConfiguration(s)
			s.say(layout.Configuration, "transfer", func(w *wire.Writer) {
				w.String("example.com")
				w.VarInt(25566)
				w.VarInt(0)
			})
		}},
		{"post effects", "before the first login", func(s *script) {
			enterConfiguration(s)
			s.say(layout.Configuration, "post_effects", func(w *wire.Writer) { w.VarInt(0) })
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := play(t, mini.Newest, c.act); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("ended with %v, want %q", err, c.want)
			}
		})
	}
}

// TestOlderLoginRules is about the login before 26.4, in which every step takes effect at once.
func TestOlderLoginRules(t *testing.T) {
	threshold := func(w *wire.Writer) { w.VarInt(256) }
	for _, c := range []struct {
		name, want string
		act        func(*script)
	}{
		{"threshold twice", "login_compression twice", func(s *script) {
			s.say(layout.Login, "login_compression", threshold)
			s.conn.Write([]byte{4, 0, 3, 0x80, 2})
		}},
		{"broken key", "not an RSA key", func(s *script) {
			s.say(layout.Login, "hello", func(w *wire.Writer) {
				w.String("")
				w.Bytes(make([]byte, 162))
				w.Bytes(make([]byte, 4))
				w.Bool(false)
			})
		}},
		{"account wanted", "the bot has none", func(s *script) {
			exchange, err := crypt.NewRSA()
			if err != nil {
				s.t.Error(err)
			}
			s.say(layout.Login, "hello", func(w *wire.Writer) {
				w.String("")
				w.Bytes(exchange.PublicKey())
				w.Bytes(make([]byte, 4))
				w.Bool(true)
			})
		}},
		{"end of a later version", "trailing data", func(s *script) { s.say(layout.Login, "login_finished", finished(0)) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := play(t, 775, c.act); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("ended with %v, want %q", err, c.want)
			}
		})
	}
}

func enterConfiguration(s *script) {
	s.say(layout.Login, "login_finished", finished(0))
	s.hear(layout.Login, "login_acknowledged")
	s.hear(layout.Configuration, "custom_payload")
	s.hear(layout.Configuration, "custom_payload")
	s.hear(layout.Configuration, "client_information")
}

func TestConfigurationAnswers(t *testing.T) {
	err := play(t, mini.Newest, func(s *script) {
		s.say(layout.Login, "custom_query", func(w *wire.Writer) {
			w.VarInt(7)
			w.String("velocity:player_info")
			w.U8(4)
		})
		if r := s.hear(layout.Login, "custom_query_answer"); r.VarInt() != 7 || r.Bool() || r.Close() != nil {
			t.Error("wrong answer to a query")
		}
		enterConfiguration(s)
		s.say(layout.Configuration, "store_cookie", func(w *wire.Writer) {
			w.String("test:cookie")
			w.Bytes([]byte("crumbs"))
		})
		s.say(layout.Configuration, "cookie_request", func(w *wire.Writer) { w.String("test:cookie") })
		if r := s.hear(layout.Configuration, "cookie_response"); r.Identifier() != "test:cookie" || !r.Bool() || string(r.Bytes(100)) != "crumbs" {
			t.Error("the cookie is gone")
		}
		s.say(layout.Configuration, "ping", func(w *wire.Writer) { w.I32(9) })
		if r := s.hear(layout.Configuration, "pong"); r.I32() != 9 {
			t.Error("wrong pong")
		}
		s.say(layout.Configuration, "code_of_conduct", func(w *wire.Writer) { w.String("be nice") })
		s.hear(layout.Configuration, "accept_code_of_conduct")
		s.say(layout.Configuration, "resource_pack_push", func(w *wire.Writer) {
			w.UUID([16]byte{3})
			w.String("http://localhost/pack.zip")
			w.String("")
			w.Bool(true)
			w.Bool(false)
		})
		for _, want := range []int32{3, 4, 0} {
			if r := s.hear(layout.Configuration, "resource_pack"); r.UUID() != [16]byte{3} || r.VarInt() != want {
				t.Error("wrong answer to a resource pack")
			}
		}
		s.say(layout.Configuration, "select_known_packs", func(w *wire.Writer) {
			w.VarInt(2)
			for _, version := range []string{"26.3", "26.4.1"} {
				w.String("minecraft")
				w.String("core")
				w.String(version)
			}
		})
		if r := s.hear(layout.Configuration, "select_known_packs"); r.VarInt() != 1 || r.String(99)+r.String(99)+r.String(99) != "minecraftcore26.4.1" {
			t.Error("wrong choice of packs")
		}
		s.say(layout.Configuration, "disconnect", func(w *wire.Writer) { w.NBT("enough") })
	})
	if kicked := new(client.Kicked); !errors.As(err, &kicked) || kicked.Reason != "enough" {
		t.Error(err)
	}
}

func TestIncompleteRegistries(t *testing.T) {
	for _, c := range []struct {
		name, want string
		change     func(*registry.Data)
	}{
		{"registry left out", "registry minecraft:timeline is missing", func(d *registry.Data) {
			delete(d.Reg, "minecraft:timeline")
			delete(d.Tags, "minecraft:timeline")
		}},
		{"tag left out", "tag minecraft:mineable/shovel of minecraft:block is missing", func(d *registry.Data) {
			delete(d.Tags["minecraft:block"], "minecraft:mineable/shovel")
		}},
		{"tag of another version", "holds entry 90 of minecraft:block", func(d *registry.Data) {
			d.Tags["minecraft:block"]["minecraft:mineable/shovel"] = []registry.ID{90}
		}},
		{"entry that clients lack", "which the client does not know", func(d *registry.Data) {
			r := d.Reg["minecraft:pig_variant"]
			r.Keys = append(r.Keys, key.MC("pink"))
			r.ByKey["minecraft:pink"], r.Values = 2, append(r.Values, nbt.NewCompound())
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			d := mini.Data(mini.Newest)
			c.change(d)
			_, err := serve(t, mini.Options{Data: d, Threshold: 256})(client.Options{Name: "Steve"})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("ended with %v, want %q", err, c.want)
			}
		})
	}
}

func TestNames(t *testing.T) {
	join := serve(t, mini.Options{Threshold: 256})
	for _, o := range []client.Options{{Name: ""}, {Name: "seventeen_letters"}, {Name: "Steve", Host: "nowhere"}} {
		if _, err := join(o); err == nil {
			t.Errorf("joined as %+v", o)
		}
	}
}
