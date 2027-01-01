package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/auth"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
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
	data := o.Data
	if data == nil {
		data = mini.Data(mini.Newest)
	}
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
	return &swarm{address: l.Addr().String(), prefix: "Bot", count: 8, rate: 50, radius: 12, view: 10, length: 6 * time.Second, limit: 30 * time.Second, data: data, game: game,
		actions: usualActions(), account: service.Account}
}

func TestSwarm(t *testing.T) {
	for _, protocol := range layout.Protocols() {
		d := mini.Data(protocol)
		t.Run(d.Version.Name, func(t *testing.T) { testSwarm(t, against(t, mini.Options{Data: d})) })
	}
}

func testSwarm(t *testing.T, s *swarm) {
	file := filepath.Join(t.TempDir(), "first.capture")
	w, err := capture.Create(file, s.data.Version.Protocol)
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
	if len(r.joins) != s.count || len(r.answers) == 0 || r.total.Chunks < int64(49*s.count) || r.total.EntityMoves == 0 || r.total.EntityWay == 0 || r.total.Blocks == 0 || r.total.Walked == 0 {
		t.Error("the bots did not play")
	}
	for _, a := range s.actions {
		if done := r.actions[a.name]; done == nil || done.done == 0 {
			t.Errorf("no bot did %s", a.name)
		}
	}
	protocol, packets, err := capture.Read(file)
	if err != nil || protocol != s.data.Version.Protocol {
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

func TestRoaming(t *testing.T) {
	for _, a := range rareActions() {
		t.Run(a.name, func(t *testing.T) {
			t.Parallel()
			var lines bytes.Buffer
			s := against(t, mini.Options{Command: func(p *mini.Player, line string) {
				if _, err := fmt.Sscanf(line, "tp @s %f %f %f", &p.Pos.X, &p.Pos.Y, &p.Pos.Z); err != nil {
					t.Error(line, err)
				}
				p.Send(&out.Position{ID: 2, Pos: p.Pos})
			}})
			s.count, s.length, s.actions, s.samples, s.far, s.speed = 2, 3*time.Second, []action{a}, &lines, 2, 4
			r := s.run(t.Context())
			if err := r.err(); err != nil {
				t.Error(err)
			}
			var last sample
			grounds, views := 0, 0
			for d := json.NewDecoder(&lines); d.More(); {
				last = sample{}
				if err := d.Decode(&last); err != nil {
					t.Fatal(err)
				}
				grounds, views = grounds+len(last.Ground), views+len(last.View)
			}
			if last.Joined != 2 || last.Bots != 0 || last.Chunks != r.total.Chunks || last.Done[a.name] == 0 {
				t.Errorf("the last sample is %+v, the report says %+v", last, r.total)
			}
			if leaps := last.Done["leap"]; grounds != leaps || views != leaps {
				t.Errorf("%d and %d times for %d leaps", grounds, views, leaps)
			}
			if way := last.Walked; a.lasting && (way < 8 || way > 2*4*4) {
				t.Errorf("the bots have flown %.1f blocks", way)
			}
		})
	}
}

func TestSwarmNoticesFaults(t *testing.T) {
	drop := func(want out.Message) mini.Options {
		return mini.Options{Drop: func(m out.Message) bool { return reflect.TypeOf(m) == reflect.TypeOf(want) }}
	}
	roam := func(ctx context.Context, p *player) error { return errors.Join(walk(ctx, p), watch(ctx, p)) }
	leave := action{name: "leave", do: func(_ context.Context, p *player) error { return p.Command("leave") }}
	for _, c := range []struct {
		name, want string
		do         action
		options    mini.Options
	}{
		{"kick", "lost 2 of 2 bots", leave, mini.Options{Command: func(p *mini.Player, _ string) { p.Send(&out.Disconnect{Reason: text.Plain("go away")}) }}},
		{"blocks do not change", "attempts to dig", action{name: "dig", do: dig}, drop(&out.BlockChange{})},
		{"nothing is placed", "attempts to place", action{name: "place", do: place}, drop(&out.BlockChange{})},
		{"no acknowledgement", "attempts to dig failed", action{name: "dig", do: dig}, drop(&out.BlockAck{})},
		{"others do not move", "attempts to watch failed", action{name: "watch", do: roam}, drop(&out.EntitySync{})},
		{"no chat", "attempts to chat failed", action{name: "chat", do: chat}, drop(&out.PlayerChat{})},
		{"no answer to pings", "attempts to ping failed", action{name: "walk", do: walk}, drop(&out.Pong{})},
		{"batch without end", "attempts to settle failed", action{name: "walk", do: walk}, drop(&out.BatchEnd{})},
		{"no inventory", "attempts to settle failed", action{name: "walk", do: walk}, drop(&out.Contents{})},
		{"missing chunk", "attempts to settle failed", action{name: "walk", do: walk}, mini.Options{Lose: func(at geom.ChunkPos) bool { return at == geom.ChunkPos{X: 2, Z: -2} }}},
		{"missing outer chunks", "attempts to settle failed", action{name: "walk", do: walk}, mini.Options{Lose: func(at geom.ChunkPos) bool {
			return at.X == mini.View && (at.Z == -2 || at.Z == -1 || at.Z == 1 || at.Z == 2)
		}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := against(t, c.options)
			s.count, s.length, s.radius, s.limit, s.actions = 2, 4*time.Second, 4, 4*time.Second, []action{c.do}
			r := s.run(t.Context())
			var page strings.Builder
			r.print(&page)
			if err := r.err(); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err is %v, want %q; the report says\n%s", err, c.want, &page)
			}
		})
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
