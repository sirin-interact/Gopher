package main

import (
	"context"
	"io"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/auth"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/login"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/tools/bots/capture"
	"github.com/sirin-interact/gopher/tools/bots/client"
	"github.com/sirin-interact/gopher/tools/bots/layout"
	"github.com/sirin-interact/gopher/tools/bots/mini"
)

const patience = 5 * time.Minute

// files finds the jars and the pack of a version. GOPHER_MOJANG holds <version>/server.jar, GOPHER_CLIENTS client-<version>.jar and
// GOPHER_PACK_DIR <version>.gvp.
func files(t *testing.T, version string) (game, *registry.Data) {
	t.Helper()
	mojang, clients, packs := os.Getenv("GOPHER_MOJANG"), os.Getenv("GOPHER_CLIENTS"), os.Getenv("GOPHER_PACK_DIR")
	if mojang == "" || clients == "" || packs == "" {
		t.Skip("GOPHER_MOJANG, GOPHER_CLIENTS or GOPHER_PACK_DIR is not set")
	}
	base := filepath.Join(packs, version)
	d, err := versionpack.Load(versionpack.Options{Pack: base + ".gvp", Bundle: base + ".gvpd"})
	if err != nil {
		t.Fatal(err)
	}
	const animations = "ClientboundAnimatePacket"
	if d.Enums[animations] == nil { // packs hold these numbers in a table that is not loaded yet
		d.Enums[animations] = []string{"WAKE_UP", "CRITICAL_HIT", "MAGIC_CRITICAL_HIT"}
	}
	g := game{version: version, server: filepath.Join(mojang, version, "server.jar"), client: filepath.Join(clients, "client-"+version+".jar"),
		cache: os.Getenv("GOPHER_CONFORMANCE_CACHE")}
	if version == "1.21.11" {
		g.mappings = filepath.Join(mojang, version, "server_mappings.txt")
	}
	return g, d
}

// record writes a capture and returns what the client makes of it.
func record(t *testing.T, g game, protocol int32, write func(w *capture.Writer)) []result {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.capture")
	w, err := capture.Create(path, protocol)
	if err != nil {
		t.Fatal(err)
	}
	write(w)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), patience)
	defer cancel()
	p, err := newProbe(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	defer p.close()
	results, err := p.check(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	return results
}

// configure records the configuration that the login package sends to a client, with or without data that the client has itself.
func configure(t *testing.T, d *registry.Data, hasPack bool, w *capture.Writer) {
	t.Helper()
	options := mini.LoginOptions(d)
	options.Auth, options.Threshold = auth.Offline{}, -1
	s, err := login.New(options)
	if err != nil {
		t.Fatal(err)
	}
	here, there := net.Pipe()
	defer here.Close()
	go func() {
		defer there.Close()
		s.Accept(t.Context(), there, netip.AddrPort{}, mini.Door{})
	}()
	here.SetDeadline(time.Now().Add(patience))
	frames, err := frame.NewEncoder(1)
	if err != nil {
		t.Fatal(err)
	}
	send := func(state string, id int, body func(*wire.Writer)) {
		var p wire.Writer
		p.VarInt(int32(id))
		if body != nil {
			body(&p)
		}
		b, err := frames.Append(nil, p.B, -1)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := here.Write(b); err != nil {
			t.Fatal(err)
		}
		if state != "" {
			w.Record(state, false, p.B)
		}
	}
	id := func(state, name string) int { return slices.Index(d.Packets[state+".serverbound"], name) }
	in := frame.NewReader(here, frame.MaxPacket)
	receive := func(state string) string {
		b, err := in.Next()
		if err != nil {
			t.Fatal(err)
		}
		w.Record(state, true, b)
		return d.Packets[state+".clientbound"][wire.NewReader(b).VarInt()]
	}
	send("handshake", 0, func(p *wire.Writer) {
		p.VarInt(d.Version.Protocol)
		p.String("localhost")
		p.U16(25565)
		p.VarInt(2)
	})
	send("login", id("login", "hello"), func(p *wire.Writer) {
		p.String("Steve")
		p.UUID([16]byte{})
	})
	if got := receive("login"); got != "login_finished" {
		t.Fatalf("got %s", got)
	}
	send("login", id("login", "login_acknowledged"), nil)
	for {
		switch receive("configuration") {
		case "select_known_packs":
			answer := id("configuration", "select_known_packs")
			if !hasPack { // not what a vanilla client would say, so it is not recorded
				send("", answer, func(p *wire.Writer) { p.VarInt(0) })
				break
			}
			send("configuration", answer, func(p *wire.Writer) {
				p.VarInt(1)
				p.String("minecraft")
				p.String("core")
				p.String(d.Version.Name)
			})
		case "finish_configuration":
			send("configuration", id("configuration", "finish_configuration"), nil)
			return
		}
	}
}

func TestRegistries(t *testing.T) {
	for _, version := range []string{"1.21.11", "26.1.2", "26.2", "26.3", "26.4.1"} {
		t.Run(version, func(t *testing.T) {
			g, d := files(t, version)
			results := record(t, g, d.Version.Protocol, func(w *capture.Writer) {
				configure(t, d, true, w)
				configure(t, d, false, w)
			})
			if err := summarize(t.Output(), version, results); err != nil {
				t.Error(err)
			}
			loaded := 0
			for i := range results {
				if results[i].Registries == nil {
					continue
				}
				loaded++
				for name, r := range d.Reg {
					if got := results[i].Registries[string(name)]; r.Synced && got != len(r.Keys) {
						t.Errorf("the client has %d entries of %s, want %d", got, name, len(r.Keys))
					}
				}
			}
			if loaded != 2 {
				t.Errorf("the client loaded its registries %d times, want 2", loaded)
			}
		})
	}
}

// TestSession lets a bot play and shows both sides of the connection to the game.
func TestSession(t *testing.T) {
	g, d := files(t, "26.4.1")
	server, err := mini.New(mini.Options{Data: d, Auth: auth.Offline{}, Threshold: 256})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan struct{})
	go func() {
		defer close(served)
		server.Serve(t.Context(), l)
	}()
	defer func() { l.Close(); <-served }()
	bots, err := client.NewGame(d)
	if err != nil {
		t.Fatal(err)
	}
	results := record(t, g, layout.Protocol, func(w *capture.Writer) {
		conn, err := net.Dial("tcp", l.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		b, err := bots.Join(ctx, conn, client.Options{Name: "Steve", Host: "localhost:25565", Record: w.Record})
		if err != nil {
			t.Fatal(err)
		}
		defer b.Close()
		floor := geom.BlockPos{X: 1, Y: mini.Ground - 1, Z: 1}
		for _, step := range []func() error{
			func() error { return b.WalkTo(ctx, 2, 2) },
			func() error { return b.Give(3, "minecraft:dirt", 5) },
			func() error { return b.Hold(3) },
			func() error { _, err := b.Place(ctx, floor, geom.Up); return err },
			func() error { return b.Dig(ctx, geom.BlockPos{X: 1, Y: mini.Ground, Z: 1}, geom.Up) },
			func() error { return b.Open(ctx, mini.ChestAt, geom.West) },
			func() error { return b.Click(0, 1, client.Pickup) },
			func() error { return b.Click(3, 0, client.Pickup) },
			b.CloseWindow,
			func() error { return b.Chat("hello") },
			func() error { return b.Command("help") },
			func() error { return b.SignedCommand("say hello") },
			func() error { _, err := b.Complete(ctx, "/he"); return err },
			func() error { _, err := b.Ping(ctx); return err },
		} {
			if err := step(); err != nil {
				t.Error(err)
			}
		}
	})
	if err := summarize(t.Output(), "session", results); err != nil {
		t.Error(err)
	}
}

func TestFaultsAreNoticed(t *testing.T) {
	g, d := files(t, "26.4.1")
	play := func(name string) []byte {
		return wire.AppendVarInt(nil, int32(slices.Index(d.Packets["play.clientbound"], name)))
	}
	results := record(t, g, d.Version.Protocol, func(w *capture.Writer) {
		configure(t, d, true, w)
		w.Record("play", true, append(play("keep_alive"), 0, 0, 0, 0, 0, 0, 0, 1))
		w.Record("play", true, append(play("keep_alive"), 1, 2, 3))
		w.Record("play", true, append(play("set_held_slot"), 1, 1))
	})
	last := results[len(results)-3:]
	if last[0].problem() != "" {
		t.Errorf("a valid packet: %s", last[0].problem())
	}
	if last[1].problem() == "" || !strings.Contains(last[2].problem(), "1 bytes are left over") {
		t.Errorf("a short packet: %q, a long one: %q", last[1].problem(), last[2].problem())
	}
	if err := summarize(io.Discard, "faults", results); err == nil {
		t.Error("the summary hides the faults")
	}
}

// TestProbeWithoutGame compiles the Java program, which must work without any jar, and starts it.
func TestProbeWithoutGame(t *testing.T) {
	java, err := provision.FindJava(t.Context(), "")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal(err)
		}
		t.Skip(err)
	}
	p := &probe{dir: t.TempDir(), java: java.Path}
	p.classPath = filepath.Join(p.dir, "classes")
	if err := compile(t.Context(), p.java, p.classPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(p.dir, "run"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := p.check(t.Context(), "missing"); err == nil || !strings.Contains(err.Error(), "the jars have no class net.minecraft.SharedConstants") {
		t.Errorf("without the game: %v", err)
	}
}

func TestArguments(t *testing.T) {
	for _, arguments := range [][]string{{}, {"-server", "a.jar", "-client", "b.jar"}, {"-client", "b.jar", "x"}, {"-server", "a.jar", "x"}, {"-colour"}} {
		if err := run(t.Context(), arguments, io.Discard); err == nil {
			t.Errorf("%q was accepted", arguments)
		}
	}
}
