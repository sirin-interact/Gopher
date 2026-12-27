package main

import (
	"context"
	"io"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/auth"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/tools/bots/capture"
	"github.com/sirin-interact/gopher/tools/bots/client"
	"github.com/sirin-interact/gopher/tools/bots/layout"
	"github.com/sirin-interact/gopher/tools/bots/mini"
	"github.com/sirin-interact/gopher/tools/bots/session"
)

// against starts a small server and returns a swarm that is about to join it.
func against(t *testing.T, o mini.Options) *swarm {
	t.Helper()
	data := mini.Data()
	game, err := client.NewGame(data)
	if err != nil {
		t.Fatal(err)
	}
	service, err := session.Start("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	mojang := auth.NewMojang()
	mojang.Client = service.Client()
	o.Data, o.Auth, o.Online, o.Threshold = data, mojang, true, 256
	server, err := mini.New(o)
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan struct{})
	go func() {
		defer close(served)
		server.Serve(ctx, l)
	}()
	t.Cleanup(func() {
		l.Close()
		cancel()
		<-served
		server.Close()
		service.Close()
	})
	return &swarm{address: l.Addr().String(), prefix: "Bot", count: 8, rate: 50, radius: 12, view: 10, length: 6 * time.Second, data: data, game: game,
		actions: allActions(), account: service.Account}
}

func TestSwarm(t *testing.T) {
	s := against(t, mini.Options{})
	file := filepath.Join(t.TempDir(), "first.capture")
	w, err := capture.Create(file, layout.Protocol)
	if err != nil {
		t.Fatal(err)
	}
	s.record = w.Record
	r := s.run(t.Context())
	if err := w.Close(); err != nil {
		t.Error(err)
	}
	var page strings.Builder
	r.print(&page)
	t.Logf("\n%s", &page)
	if err := r.err(); err != nil {
		t.Error(err)
	}
	if len(r.joins) != s.count || len(r.answers) == 0 || r.total.Chunks < int64(49*s.count) || r.total.EntityMoves == 0 {
		t.Error("the bots did not play")
	}
	protocol, packets, err := capture.Read(file)
	if err != nil || protocol != layout.Protocol {
		t.Fatal(protocol, err)
	}
	seen := map[string]int{}
	for _, p := range packets {
		direction := " to the server"
		if p.Clientbound {
			direction = " to the client"
		}
		seen[p.State+direction]++
	}
	for _, kind := range []string{"handshake to the server", "login to the server", "login to the client", "configuration to the server",
		"configuration to the client", "play to the server", "play to the client"} {
		if seen[kind] == 0 {
			t.Errorf("the capture has no packets %q", kind)
		}
	}
}

func TestSwarmNoticesFaults(t *testing.T) {
	s := against(t, mini.Options{Seen: nil, Command: func(p *mini.Player, _ string) { p.Send(&out.Disconnect{Reason: text.Plain("go away")}) }})
	s.count, s.length = 2, time.Second
	s.actions = []action{{"leave", func(_ context.Context, p *player) error { return p.Command("leave") }}}
	r := s.run(t.Context())
	var page strings.Builder
	r.print(&page)
	if err := r.err(); err == nil || !strings.Contains(page.String(), "go away") {
		t.Errorf("err is %v, the report says\n%s", err, &page)
	}
}

func TestArguments(t *testing.T) {
	for _, arguments := range [][]string{
		{}, {"-pack", "x.zip"}, {"-pack", "missing.gvp"}, {"-pack", "x.gvp", "-do", "fly"}, {"-pack", "x.gvp", "-count", "0"}, {"-pack", "x.gvp", "-view", "1"},
	} {
		if err := run(t.Context(), arguments, io.Discard); err == nil {
			t.Errorf("%q was accepted", arguments)
		}
	}
}
