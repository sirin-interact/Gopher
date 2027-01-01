package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/auth"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/login"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/tools/bots/capture"
	"github.com/sirin-interact/gopher/tools/bots/mini"
)

const proxySecret = "hunter2"

// host asks everything that it can ask somebody who is not in the game yet.
type host struct {
	mini.Door
	port.Visit
	port.Guest
	heard  chan in.Message
	refuse bool
}

func (*host) Status(context.Context, port.StatusQuery) port.StatusReply {
	return port.StatusReply{MOTD: text.Plain("Hi"), Max: 20, Online: 1, Sample: []port.Profile{{Name: "Steve", ID: somebody}}, Icon: []byte{1, 2}, EnforcesSecure: true}
}

func (h *host) Admit(ctx context.Context, a port.LoginAttempt) (port.Admission, error) {
	if _, err := a.Cookie("a:b"); err != nil {
		return port.Admission{}, err
	}
	return h.Door.Admit(ctx, a)
}

func (h *host) Receive(g port.Guest, again bool) port.Visit {
	h.Guest, h.Visit = g, h.Door.Receive(g, again)
	return h
}

func (*host) Rules(context.Context, port.Player, string) string { return "Be nice" }

func (h *host) Hear(m in.Message) { h.heard <- m }

func (h *host) Prepare(ctx context.Context, _ port.Player) error {
	if h.refuse {
		h.Guest.Close(text.Plain("Not today"))
		<-ctx.Done()
		return nil
	}
	for _, m := range []out.Message{&out.AskCookie{Key: "a:b"}, &out.Dialog{ID: registry.None, Body: compound("type", "minecraft:notice", "title", "Hi")}} {
		if err := h.Guest.Send(m); err != nil {
			return err
		}
	}
	var cookie, click, alive bool
	for !cookie || !click || !alive { // the server asks every 15 seconds whether somebody is still there
		select {
		case m := <-h.heard:
			switch m.(type) {
			case in.CookieReply:
				cookie = true
			case in.ClickAction:
				click = true
			case nil:
				alive = true
			}
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// arrive connects like the game and answers whatever the server asks, until it is over.
func arrive(t *testing.T, d *registry.Data, h *host, w *capture.Writer, protocol, next int32) {
	t.Helper()
	options := mini.LoginOptions(d)
	codec, err := mini.NewCodec(d)
	if err != nil {
		t.Fatal(err)
	}
	options.Codec, options.Online, options.Proxy, options.Threshold = codec, true, auth.Velocity{Secret: []byte(proxySecret)}, -1
	prompt := text.Plain("Please")
	options.Pack = &out.Pack{ID: somebody, URL: "https://packs.example/a.zip", SHA1: strings.Repeat("0", 40), Prompt: &prompt}
	s, err := login.New(options)
	if err != nil {
		t.Fatal(err)
	}
	here, there := net.Pipe()
	defer here.Close()
	here.SetDeadline(time.Now().Add(patience))
	over := make(chan struct{})
	go func() {
		defer close(over)
		defer there.Close()
		s.Accept(t.Context(), there, netip.AddrPort{}, h)
	}()
	defer func() { here.Close(); <-over }()
	sending := make(chan []byte, 16) // because the server may say something first, and then hears nothing more
	defer close(sending)
	go func() {
		for b := range sending {
			here.Write(b)
		}
	}()
	frames, err := frame.NewEncoder(1)
	if err != nil {
		t.Fatal(err)
	}
	send := func(state, name string, body func(*wire.Writer)) {
		var p wire.Writer
		p.VarInt(int32(max(slices.Index(d.Packets[state+".serverbound"], name), 0)))
		body(&p)
		b, err := frames.Append(nil, p.B, -1)
		if err != nil {
			t.Fatal(err)
		}
		w.Record(state, false, p.B)
		sending <- b
	}
	nothing := func(*wire.Writer) {}
	cookie := func(w *wire.Writer) { w.String("a:b"); w.Bool(true); w.Bytes([]byte{1, 2}) }
	send("handshake", "intention", func(w *wire.Writer) { w.VarInt(protocol); w.String("localhost"); w.U16(25565); w.VarInt(next) })
	state := "status"
	if next == 1 {
		send(state, "status_request", nothing)
	} else {
		state = "login"
		send(state, "hello", func(w *wire.Writer) { w.String("Steve"); w.UUID(somebody) })
	}
	in := frame.NewReader(here, frame.MaxPacket)
	for {
		b, err := in.Next()
		if err != nil {
			t.Fatalf("%s: %v", state, err)
		}
		w.Record(state, true, b)
		r := wire.NewReader(b)
		switch name := d.Packets[state+".clientbound"][r.VarInt()]; state + " " + name {
		case "status status_response":
			send(state, "ping_request", func(w *wire.Writer) { w.I64(99) })
		case "status pong_response", "login login_disconnect", "configuration disconnect":
			return
		case "login custom_query":
			send(state, "custom_query_answer", func(w *wire.Writer) {
				var who wire.Writer
				who.VarInt(4)
				who.String("198.51.100.4")
				who.UUID(somebody)
				who.String("Steve")
				who.VarInt(1)
				who.String("textures")
				who.String("dmFsdWU=")
				who.Bool(true)
				who.String("c2ln")
				mac := hmac.New(sha256.New, []byte(proxySecret))
				mac.Write(who.B)
				w.VarInt(r.VarInt())
				w.Bool(true)
				w.Raw(mac.Sum(nil))
				w.Raw(who.B)
			})
		case "login cookie_request", "configuration cookie_request":
			send(state, "cookie_response", cookie)
		case "login login_finished":
			send(state, "login_acknowledged", nothing)
			state = "configuration"
			send(state, "custom_payload", func(w *wire.Writer) { w.String("minecraft:brand"); w.String("vanilla") })
			send(state, "client_information", func(w *wire.Writer) { w.String("en_us"); w.Raw([]byte{12, 0, 1, 0x7f, 1, 0, 1, 0}) })
		case "configuration select_known_packs":
			send(state, "select_known_packs", func(w *wire.Writer) {
				w.VarInt(1)
				w.String("minecraft")
				w.String("core")
				w.String(d.Version.Name)
			})
		case "configuration code_of_conduct":
			send(state, "accept_code_of_conduct", nothing)
		case "configuration resource_pack_push":
			for _, status := range []int32{3, 4, 0} {
				send(state, "resource_pack", func(w *wire.Writer) { w.UUID(somebody); w.VarInt(status) })
			}
		case "configuration show_dialog":
			send(state, "custom_click_action", func(w *wire.Writer) { w.String("a:b"); w.Bytes([]byte{0}) })
		case "configuration keep_alive":
			stamp := r.I64()
			send(state, "keep_alive", func(w *wire.Writer) { w.I64(stamp) })
			h.heard <- nil
		case "configuration finish_configuration":
			send(state, "finish_configuration", nothing)
			return
		}
	}
}

// TestArrivals shows the game what is said before somebody is in the game. TestSession has the encryption and the compression.
func TestArrivals(t *testing.T) {
	eachVersion(t, func(t *testing.T, g game, d *registry.Data) {
		results := record(t, g, d.Version.Protocol, func(w *capture.Writer) {
			at := func(refuse bool) *host { return &host{heard: make(chan in.Message, 64), refuse: refuse} }
			arrive(t, d, at(false), w, d.Version.Protocol, 1)
			arrive(t, d, at(false), w, 1, 2)
			arrive(t, d, at(false), w, d.Version.Protocol, 2)
			arrive(t, d, at(true), w, d.Version.Protocol, 2)
		})
		if err := summarize(t.Output(), "arrivals", results); err != nil {
			t.Error(err)
		}
		seen := map[string]bool{
			"login.clientbound hello": true, "login.clientbound key": true, "login.serverbound key": true, "login.clientbound login_compression": true,
			"login.clientbound setup_compression": true, "login.clientbound apply_options": true, "login.serverbound options_applied": true,
			// The talker of TestRegistries says these.
			"configuration.clientbound resource_pack_pop": true, "configuration.clientbound store_cookie": true, "configuration.clientbound transfer": true,
			"configuration.clientbound reset_chat": true, "configuration.clientbound custom_report_details": true, "configuration.clientbound server_links": true,
			"configuration.clientbound clear_dialog": true,
			// The server never sends the first three and no client answers the first of them.
			"configuration.clientbound ping": true, "configuration.serverbound pong": true, "configuration.clientbound post_effects": true, "configuration.clientbound commands": true,
		}
		for i := range results {
			r := &results[i]
			direction := ".serverbound "
			if r.Clientbound {
				direction = ".clientbound "
			}
			seen[r.State+direction+strings.TrimPrefix(r.Packet, "minecraft:")] = true
		}
		for _, state := range []string{"handshake", "status", "login", "configuration"} {
			for _, direction := range []string{".serverbound", ".clientbound"} {
				for _, name := range d.Packets[state+direction] {
					if !seen[state+direction+" "+name] {
						t.Errorf("nothing shows %s%s %s to the game", state, direction, name)
					}
				}
			}
		}
	})
}
