package login

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/auth"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

type verifier func(name, serverID string, addr netip.Addr) (port.Profile, error)

func (f verifier) Verify(_ context.Context, name, serverID string, addr netip.Addr) (port.Profile, error) {
	return f(name, serverID, addr)
}

var steve = port.Profile{
	ID: [16]byte{0x00, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff}, Name: "Steve",
	Properties: []out.Property{{Name: "textures", Value: "dGVzdA==", Signature: "c2ln"}},
}

var clientSettings = in.Settings{Locale: "ko_kr", ViewDistance: 12, ChatMode: 1, ChatColors: true, SkinParts: 0x7F, LeftHanded: true, Listed: true, Particles: 2}

func TestJoin(t *testing.T) {
	for _, v := range versions {
		for name, c := range map[string]struct {
			online    bool
			threshold int
		}{
			"offline":              {false, 256},
			"offline uncompressed": {false, -1},
			"offline compress all": {false, 0},
			"online":               {true, 256},
			"online uncompressed":  {true, -1},
		} {
			t.Run(v.Name+" "+name, func(t *testing.T) {
				o := options(v)
				o.Online, o.Threshold = c.online, c.threshold
				var asked string
				if c.online {
					o.Auth = verifier(func(name, serverID string, addr netip.Addr) (port.Profile, error) {
						asked = serverID
						return steve, nil
					})
				}
				client, done := dial(t, newServer(t, o), &door{})
				client.join("Steve", c.online)
				client.add("finish_configuration", nil)
				client.queue(0x0d, nil)
				client.queue(0x1c, func(w *wire.Writer) { w.I64(7) })
				client.flush()
				s, err := receive(t, done)
				if err != nil {
					t.Fatal(err)
				}
				if asked != client.serverID {
					t.Errorf("session id %q, client has %q", asked, client.serverID)
				}
				if s.Player.Settings != clientSettings || s.Player.Brand != "vanilla" || s.Player.Profile.Name != "Steve" {
					t.Errorf("player %+v", s.Player)
				}
				if s.Threshold != c.threshold || (s.Encrypt != nil) != c.online || s.Remote != remote || s.Host != "localhost:25565" {
					t.Errorf("session %+v", s)
				}
				for _, want := range []string{"0d", "1c0000000000000007"} {
					if b, err := s.Reader.Next(); err != nil || hex.EncodeToString(b) != want {
						t.Errorf("play packet %x, %v", b, err)
					}
				}
			})
		}
	}
}

// TestModsOfClients: clients say which mods they have since 26.4. Before, the same channel belonged to plugins.
func TestModsOfClients(t *testing.T) {
	for _, v := range versions {
		client, done := dial(t, newServer(t, options(v)), &door{})
		client.join("Steve", false)
		client.send("custom_payload", func(w *wire.Writer) {
			w.String("minecraft:mod_list")
			w.VarInt(2)
			w.String("loader:api")
			w.VarInt(1)
			w.String("loader:version")
			w.String("1.2")
			w.String("other")
			w.VarInt(0)
		})
		client.send("finish_configuration", nil)
		s, err := receive(t, done)
		if err != nil {
			t.Fatal(v.Name, err)
		}
		var want []port.Mod
		if v.Protocol >= firstWithMods {
			want = []port.Mod{{Name: "loader:api", Properties: []port.ModProperty{{Name: "loader:version", Value: "1.2"}}}, {Name: "minecraft:other", Properties: []port.ModProperty{}}}
		}
		if !reflect.DeepEqual(s.Player.Mods, want) {
			t.Errorf("%s: mods %+v, want %+v", v.Name, s.Player.Mods, want)
		}
		if v.Protocol < firstWithMods {
			continue
		}
		client, done = dial(t, newServer(t, options(v)), &door{})
		client.join("Steve", false)
		client.send("custom_payload", func(w *wire.Writer) {
			w.String("minecraft:mod_list")
			w.VarInt(1)
			w.String("No Name")
			w.VarInt(0)
		})
		if _, err := receive(t, done); err == nil || !strings.Contains(err.Error(), errName.Error()) {
			t.Errorf("%s: a mod without a proper name: %v", v.Name, err)
		}
	}
}

// covered is a connection with plugins in between, which translate for a client of another version.
type covered struct {
	net.Conn
	speaks int32
}

func (c covered) Cover() Cover        { return c }
func (covered) Secure(*crypt.Session) {}
func (covered) Compress(int, bool)    {}
func (covered) Admitted() []byte      { return nil }
func (c covered) Speaks() int32       { return c.speaks }

// TestClientsWithAnotherWayToCompress: they agree on it in packets that no older version has, so they are not told of it.
func TestClientsWithAnotherWayToCompress(t *testing.T) {
	v := versions[0]
	if v.Protocol >= firstAcknowledged {
		t.Fatalf("%s is too new", v.Name)
	}
	for speaks, want := range map[int32]string{v.Protocol: "login_compression", firstAcknowledged: "login_finished"} {
		o := options(v)
		o.Threshold = 256
		server, conn := pipe(t)
		c, _ := connect(t, newServer(t, o), &door{}, covered{server, speaks}, conn)
		c.hello("Steve")
		if speaks >= firstAcknowledged {
			c.compress(256) // nobody takes it off in this test
		}
		if got, _, err := c.read(); got != want {
			t.Errorf("a client with protocol %d gets %q first, not %q: %v", speaks, got, want, err)
		}
	}
}

func TestPacketsOfEachVersion(t *testing.T) {
	const profile = "02" + "00112233445566778899aabbccddeeff" + "055374657665" + "01" + "087465787475726573" + "08" + "6447567a64413d3d" + "01" + "0463326c6e"
	const session = "00112233445566778899aabbccddeeff"
	for _, v := range versions {
		t.Run(v.Name, func(t *testing.T) {
			finished, compression, shift := profile, "login_compression", byte(0)
			if v.Protocol >= 776 {
				finished += session
			}
			if v.Protocol >= 777 {
				shift = 1
			}
			if v.Protocol >= 779 {
				finished, compression = finished+"02", "setup_compression"
			}
			o := options(v)
			o.Pack = &out.Pack{ID: steve.ID, URL: "https://example.com/p.zip", SHA1: "0123456789abcdef0123456789abcdef01234567", Required: true, Prompt: &text.Text{Value: "please"}}
			srv := newServer(t, o)
			srv.session = steve.ID
			c, done := dial(t, srv, &door{admit: func(context.Context, port.LoginAttempt) (port.Admission, error) {
				return port.Admission{OK: true, Profile: steve}, nil
			}})
			c.hello("Steve")
			c.wantHex(compression, "038002")
			if v.Protocol < 779 {
				c.compress(256)
			}
			c.wantHex("login_finished", finished)
			c.add("login_acknowledged", nil)
			c.compress(256)
			c.flush()
			c.state = "configuration"
			c.wantHex("custom_payload", "010f6d696e6563726166743a6272616e6406676f70686572")
			c.wantHex("update_enabled_features", hex.EncodeToString([]byte{0x0c + shift})+"01116d696e6563726166743a76616e696c6c61")
			packs := []string{v.Name}
			if v.Protocol == 775 {
				packs = []string{"26.1", "26.1.1", "26.1.2"}
			}
			known := []byte{0x0e + shift, byte(len(packs))}
			for _, name := range packs {
				known = append(append(append(known, "\tminecraft\x04core"...), byte(len(name))), name...)
			}
			c.wantHex("select_known_packs", hex.EncodeToString(known))
			c.send("select_known_packs", c.vanillaPack)
			c.wantHex("registry_data", "07126d696e6563726166743a74696d656c696e65"+"03"+
				"0d6d696e6563726166743a64617900"+"0e6d696e6563726166743a6d6f6f6e00"+"0d6578616d706c653a7469646573010a00")
			c.wantHex("registry_data", "07156d696e6563726166743a776f726c645f636c6f636b01136d696e6563726166743a6f766572776f726c6400")
			c.wantHex("update_tags", hex.EncodeToString([]byte{0x0d + shift})+"02"+
				"0e6d696e6563726166743a6974656d"+"02"+"0e6d696e6563726166743a6e6f6e6500"+"106d696e6563726166743a73746f6e65730101"+
				"126d696e6563726166743a74696d656c696e65"+"01"+"166d696e6563726166743a696e5f6f766572776f726c64020002")
			c.wantHex("resource_pack_push", "0900112233445566778899aabbccddeeff1968747470733a2f2f6578616d706c652e636f6d2f702e7a6970"+
				"2830313233343536373839616263646566303132333435363738396162636465663031323334353637"+"01"+"01080006706c65617365")
			for _, status := range []int32{packAccepted, packDownloaded, 0} {
				c.send("resource_pack", func(w *wire.Writer) { w.UUID(steve.ID); w.VarInt(status) })
			}
			c.wantHex("finish_configuration", "03")
			c.send("finish_configuration", nil)
			if _, err := receive(t, done); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestClientWithoutVanillaPack(t *testing.T) {
	for name, answer := range map[string]func(*wire.Writer){
		"none":          func(w *wire.Writer) { w.VarInt(0) },
		"other version": func(w *wire.Writer) { w.VarInt(1); w.String("minecraft"); w.String("core"); w.String("26.3") },
	} {
		t.Run(name, func(t *testing.T) {
			c, done := dial(t, newServer(t, options(latest)), &door{})
			c.hello("Steve")
			c.login()
			c.want("custom_payload")
			c.want("update_enabled_features")
			c.want("select_known_packs")
			c.send("select_known_packs", answer)
			c.want("registry_data")
			c.wantHex("registry_data", "07156d696e6563726166743a776f726c645f636c6f636b01136d696e6563726166743a6f766572776f726c64010a00")
			c.want("update_tags")
			c.want("finish_configuration")
			c.send("finish_configuration", nil)
			if _, err := receive(t, done); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestReleasesWithTheSamePack(t *testing.T) {
	for _, name := range []string{"26.1", "26.1.1", "26.1.2"} {
		c, _ := dial(t, newServer(t, options(versions[1])), &door{})
		c.hello("Steve")
		c.login()
		c.want("custom_payload")
		c.want("update_enabled_features")
		c.want("select_known_packs")
		c.version.Name = name
		c.send("select_known_packs", c.vanillaPack)
		c.want("registry_data")
		c.wantHex("registry_data", "07156d696e6563726166743a776f726c645f636c6f636b01136d696e6563726166743a6f766572776f726c6400")
	}
}

func TestCustomEntriesAreSentInline(t *testing.T) {
	o := options(latest)
	o.Custom = func(r, entry key.Key) bool { return r == "minecraft:world_clock" && entry == "minecraft:overworld" }
	c, _ := dial(t, newServer(t, o), &door{})
	c.hello("Steve")
	c.login()
	c.want("custom_payload")
	c.want("update_enabled_features")
	c.want("select_known_packs")
	c.send("select_known_packs", c.vanillaPack)
	c.want("registry_data")
	c.wantHex("registry_data", "07156d696e6563726166743a776f726c645f636c6f636b01136d696e6563726166743a6f766572776f726c64010a00")
}

func TestReconfigure(t *testing.T) {
	for _, online := range []bool{false, true} {
		o := options(latest)
		o.Online = online
		c, done := dial(t, newServer(t, o), &door{})
		c.join("Steve", online)
		c.send("finish_configuration", nil)
		s, err := receive(t, done)
		if err != nil {
			t.Fatal(err)
		}
		again := make(chan error, 1)
		go func() { again <- s.Reconfigure(t.Context(), &door{}) }()
		c.want("custom_payload")
		c.want("update_enabled_features")
		c.want("select_known_packs")
		c.send("select_known_packs", c.vanillaPack)
		c.registries()
		c.want("finish_configuration")
		c.add("finish_configuration", nil)
		c.queue(0x0d, nil)
		c.flush()
		if err := <-again; err != nil {
			t.Fatal(err)
		}
		if b, err := s.Reader.Next(); err != nil || len(b) != 1 {
			t.Errorf("play packet %x, %v", b, err)
		}
		if s.Player.Settings != clientSettings {
			t.Errorf("settings %+v", s.Player.Settings)
		}
	}
}

func TestAuthenticationFailures(t *testing.T) {
	outage := &auth.Mojang{Client: &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
		return nil, errors.New("connection refused")
	})}}
	unknown := &auth.Mojang{Client: &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
	})}}
	broken := new(verifier)
	*broken = func(string, string, netip.Addr) (port.Profile, error) { return port.Profile{}, errors.New("broken") }
	for _, v := range []registry.Version{versions[3], latest} {
		for a, want := range map[port.Auth]string{
			outage:  "multiplayer.disconnect.authservers_down",
			unknown: "multiplayer.disconnect.unverified_username",
			broken:  "multiplayer.disconnect.authservers_down",
		} {
			o := options(v)
			o.Online, o.Auth = true, a
			c, done := dial(t, newServer(t, o), &door{})
			c.hello("Steve")
			if v.Protocol >= 779 {
				c.offerX25519("Steve")
			} else {
				c.offerRSA()
			}
			c.wantDisconnect(want)
			c.wantClosed()
			_, err := receive(t, done)
			var r *Refusal
			if !errors.As(err, &r) || r.Player != "Steve" || r.Err == nil {
				t.Errorf("%s: %v", want, err)
			}
		}
	}
}

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestForgedKeyReply(t *testing.T) {
	for _, v := range []registry.Version{versions[0], latest} {
		o := options(v)
		o.Online = true
		c, done := dial(t, newServer(t, o), &door{})
		c.hello("Steve")
		c.read()
		c.send("key", func(w *wire.Writer) {
			if v.Protocol >= 779 {
				w.Bytes(append([]byte{0x30, 0x2a, 0x30, 0x05, 0x06, 0x03, 0x2b, 0x65, 0x6e, 0x03, 0x21, 0x00}, make([]byte, 32)...))
				w.Raw(make([]byte, 32))
			} else {
				w.Bytes(make([]byte, 128))
				w.Bytes(make([]byte, 128))
			}
		})
		c.wantDisconnect("disconnect.packetError")
		if _, err := receive(t, done); err == nil {
			t.Error("forged reply accepted")
		}
	}
}

func TestRefusals(t *testing.T) {
	hello := func(name string) func(*client) { return func(c *client) { c.hello(name) } }
	withVersion := func(protocol int32) func(*client) {
		return func(c *client) { c.version.Protocol = protocol; c.hello("Steve") }
	}
	for name, c := range map[string]struct {
		change func(*Options)
		act    func(*client)
		want   string
	}{
		"older":             {nil, withVersion(777), `{"translate":"multiplayer.disconnect.incompatible","with":["26.4.1"]}`},
		"newer":             {nil, withVersion(780), `{"translate":"multiplayer.disconnect.incompatible","with":["26.4.1"]}`},
		"very old":          {nil, withVersion(753), `{"translate":"multiplayer.disconnect.outdated_client","with":["26.4.1"]}`},
		"older, own text":   {func(o *Options) { o.OutdatedClient = text.Plain("too old") }, withVersion(777), `"too old"`},
		"newer, own text":   {func(o *Options) { o.OutdatedServer = text.Plain("too new") }, withVersion(780), `"too new"`},
		"empty name":        {nil, hello(""), "multiplayer.disconnect.unverified_username"},
		"space in name":     {func(o *Options) { o.AnyName = true }, hello("a b"), "multiplayer.disconnect.unverified_username"},
		"non-ascii name":    {func(o *Options) { o.AnyName = true }, hello("고퍼"), "multiplayer.disconnect.unverified_username"},
		"unusual name":      {nil, hello("a-b"), "multiplayer.disconnect.unverified_username"},
		"long name":         {nil, hello(strings.Repeat("a", 17)), "disconnect.packetError"},
		"transfer disabled": {nil, func(c *client) { c.handshake("localhost", nextTransfer); c.flush() }, "multiplayer.disconnect.transfers_disabled"},
		"unasked answer": {nil, func(c *client) {
			c.handshake("localhost", nextLogin)
			c.send("custom_query_answer", func(w *wire.Writer) { w.VarInt(1); w.Bool(false) })
		}, "multiplayer.disconnect.unexpected_query_response"},
		"wrong packet": {nil, func(c *client) { c.handshake("localhost", nextLogin); c.send("login_acknowledged", nil) }, "disconnect.packetError"},
		"trailing data": {nil, func(c *client) {
			c.handshake("localhost", nextLogin)
			c.send("hello", func(w *wire.Writer) { w.String("Steve"); w.UUID([16]byte{}); w.U8(1) })
		}, "disconnect.packetError"},
	} {
		t.Run(name, func(t *testing.T) {
			o := options(latest)
			if c.change != nil {
				c.change(&o)
			}
			client, done := dial(t, newServer(t, o), &door{})
			c.act(client)
			client.wantDisconnect(c.want)
			client.wantClosed()
			var r *Refusal
			if _, err := receive(t, done); !errors.As(err, &r) {
				t.Errorf("error %v", err)
			}
		})
	}
}

func TestMessageOutrunsLateInput(t *testing.T) {
	s := newServer(t, options(latest))
	s.lingerTime = 10 * time.Second
	c, done := dial(t, s, &door{})
	c.version.Protocol = 777
	c.handshake("localhost", nextLogin)
	c.flush()
	time.Sleep(30 * time.Millisecond)
	c.send("hello", func(w *wire.Writer) { w.String("Steve"); w.UUID([16]byte{}) })
	time.Sleep(30 * time.Millisecond)
	c.wantDisconnect("multiplayer.disconnect.incompatible")
	c.wantClosed()
	c.conn.Close()
	receive(t, done)
}

func TestAdmission(t *testing.T) {
	var seen port.LoginAttempt
	o := options(latest)
	o.Transfers, o.AnyName = func() bool { return true }, true
	s := newServer(t, o)
	deny := func(_ context.Context, a port.LoginAttempt) (port.Admission, error) {
		seen = a
		return port.Admission{Reason: text.Plain("banned")}, nil
	}
	c, done := dial(t, s, &door{admit: deny})
	c.handshake("node1.example.com?_o=play.example.com%3A25565", nextTransfer)
	c.send("hello", func(w *wire.Writer) { w.String("a-b"); w.UUID([16]byte{}) })
	c.wantDisconnect(`"banned"`)
	_, err := receive(t, done)
	var r *Refusal
	if !errors.As(err, &r) || r.Err != nil || r.Player != "a-b" || !strings.Contains(err.Error(), "banned") {
		t.Errorf("%#v", err)
	}
	if seen.Profile.Name != "a-b" || !seen.Transferred || seen.Online || seen.Host != "play.example.com:25565" || seen.Remote != remote {
		t.Errorf("%+v", seen)
	}

	c, done = dial(t, s, &door{admit: func(context.Context, port.LoginAttempt) (port.Admission, error) {
		return port.Admission{}, errors.New("plugin host is gone")
	}})
	c.hello("Steve")
	c.wantDisconnect("multiplayer.disconnect.generic")
	if _, err := receive(t, done); err == nil || !strings.Contains(err.Error(), "plugin host is gone") {
		t.Error(err)
	}
}

// TestCookiesBeforeTheGame: a plugin may ask the client for what it keeps, while it decides who may come.
func TestCookiesBeforeTheGame(t *testing.T) {
	for _, version := range versions {
		s := newServer(t, options(version))
		var ask func(key.Key) ([]byte, error)
		c, done := dial(t, s, &door{admit: func(_ context.Context, a port.LoginAttempt) (port.Admission, error) {
			ask = a.Cookie
			found := make(chan string, 2)
			for _, name := range []key.Key{"my:ticket", "my:other"} {
				data, err := a.Cookie(name)
				found <- fmt.Sprintf("%s %t %t", data, data == nil, err == nil)
			}
			return port.Admission{Reason: text.Plain(<-found + ", " + <-found)}, nil
		}})
		c.hello("Steve")
		for _, value := range []string{"42", ""} {
			name := c.want("cookie_request").String(wire.MaxString)
			c.send("cookie_response", func(w *wire.Writer) {
				w.String(name)
				if w.Bool(value != ""); value != "" {
					w.VarInt(int32(len(value)))
					w.Raw([]byte(value))
				}
			})
		}
		c.wantDisconnect(`"42 false true,  true true"`)
		receive(t, done)
		if _, err := ask("my:ticket"); !errors.Is(err, port.ErrOver) {
			t.Errorf("a cookie after the login: %v", err)
		}
	}
	s := newServer(t, options(latest))
	s.loginTimeout = 100 * time.Millisecond
	c, done := dial(t, s, &door{admit: func(ctx context.Context, a port.LoginAttempt) (port.Admission, error) {
		go a.Cookie("my:ticket")
		<-ctx.Done()
		return port.Admission{}, ctx.Err()
	}})
	c.hello("Steve")
	c.want("cookie_request")
	c.wantDisconnect("multiplayer.disconnect.slow_login")
	receive(t, done)

	c, done = dial(t, newServer(t, options(latest)), &door{admit: func(_ context.Context, a port.LoginAttempt) (port.Admission, error) {
		a.Cookie("my:ticket")
		return port.Admission{OK: true, Profile: a.Profile}, nil
	}})
	c.hello("Steve")
	c.want("cookie_request")
	c.send("cookie_response", func(w *wire.Writer) { w.String("my:other"); w.Bool(false) })
	c.wantDisconnect("multiplayer.disconnect.unexpected_query_response")
	receive(t, done)
}

func TestSlowLogin(t *testing.T) {
	s := newServer(t, options(latest))
	s.loginTimeout = 50 * time.Millisecond
	c, done := dial(t, s, &door{})
	c.handshake("localhost", nextLogin)
	c.flush()
	c.wantDisconnect("multiplayer.disconnect.slow_login")
	receive(t, done)

	c, done = dial(t, s, &door{admit: func(ctx context.Context, _ port.LoginAttempt) (port.Admission, error) {
		<-ctx.Done()
		return port.Admission{}, ctx.Err()
	}})
	c.hello("Steve")
	c.wantDisconnect("multiplayer.disconnect.slow_login")
	receive(t, done)
}

// TestPatientLogin: plugins get as long as on Paper, almost until the client gives up.
func TestPatientLogin(t *testing.T) { synctest.Test(t, testPatientLogin) }

func testPatientLogin(t *testing.T) {
	takes := func(wait time.Duration) *door {
		return &door{admit: func(ctx context.Context, a port.LoginAttempt) (port.Admission, error) {
			select {
			case <-time.After(wait):
				return port.Admission{OK: true, Profile: a.Profile}, nil
			case <-ctx.Done():
				return port.Admission{}, ctx.Err()
			}
		}}
	}
	o := options(latest)
	o.Threshold = -1
	c, done := dialPipe(t, newServer(t, o), takes(29*time.Second))
	c.hello("Steve")
	c.want("login_finished")
	time.Sleep(2 * time.Second) // the way to the client and back
	c.send("login_acknowledged", nil)
	c.state = "configuration"
	c.want("custom_payload")
	c.conn.Close()
	receive(t, done)

	for name, begin := range map[string]func(){"a slow plugin": func() { c.hello("Steve") }, "no name": func() { c.handshake("localhost", nextLogin); c.flush() }} {
		start := time.Now()
		c, done = dialPipe(t, newServer(t, options(latest)), takes(time.Minute))
		begin()
		c.wantDisconnect("multiplayer.disconnect.slow_login")
		if took := time.Since(start); took >= 30*time.Second {
			t.Errorf("%s: the client learns after %v why it cannot join", name, took)
		}
		receive(t, done)
	}
}

func TestCancelledServer(t *testing.T) {
	s := newServer(t, options(latest))
	a, b := pipe(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		_, err := s.Accept(ctx, a, remote, &door{})
		done <- err
	}()
	b.Write([]byte{16})
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
}
