package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto"
	crand "crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/auth"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/login"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/tools/bots/capture"
	"github.com/sirin-interact/gopher/tools/bots/client"
	"github.com/sirin-interact/gopher/tools/bots/mini"
	"github.com/sirin-interact/gopher/tools/bots/session"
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
	c, err := mini.NewCodec(d)
	if err != nil {
		t.Fatal(err)
	}
	options := mini.LoginOptions(d)
	options.Auth, options.Threshold, options.Codec = auth.Offline{}, -1, c
	s, err := login.New(options)
	if err != nil {
		t.Fatal(err)
	}
	join(t, d, hasPack, w, "", func(conn net.Conn) { s.Accept(t.Context(), conn, netip.AddrPort{}, talker{t: t, d: d}) })
}

// talker sends everything that a plugin may show to somebody who is not in the game yet.
type talker struct {
	mini.Door
	port.Visit
	port.Guest
	t *testing.T
	d *registry.Data
}

func (v talker) Receive(g port.Guest, again bool) port.Visit {
	v.Guest, v.Visit = g, v.Door.Receive(g, again)
	return v
}

func (v talker) Prepare(context.Context, port.Player) error {
	notice := nbt.NewCompound().Put("type", "minecraft:notice").Put("title", "Rules").
		Put("body", nbt.NewCompound().Put("type", "minecraft:plain_message").Put("contents", "Be nice")).
		Put("inputs", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("type", "minecraft:text").Put("key", "word").Put("label", "Password"))).
		Put("action", nbt.NewCompound().Put("label", "Go").Put("action", nbt.NewCompound().Put("type", "minecraft:dynamic/custom").Put("id", "a:b")))
	prompt := text.Plain("Please")
	list := []out.Message{&out.ClearChat{}, &out.Dialog{ID: registry.None, Body: notice}, &out.Dialog{ID: registry.None}, &out.Payload{Channel: "minecraft:brand", Data: []byte("\x01b")},
		&out.Pack{ID: [16]byte{1}, URL: "https://packs.example/a.zip", SHA1: strings.Repeat("0", 40), Prompt: &prompt}, &out.Pack{ID: [16]byte{1}}, &out.Pack{}}
	for i, name := range v.d.Reg["minecraft:dialog"].Keys {
		if m := (&out.Dialog{ID: registry.ID(i)}); name == "minecraft:server_links" {
			list = append(list, m)
		} else if v.Send(m) == nil {
			v.t.Errorf("%s lists other dialogs, which a client does not know yet", name)
		}
	}
	for _, k := range (hot{rand.New(rand.NewPCG(1, 2)), v.d}).away() {
		m, _ := k.sample()
		list = append(list, m)
	}
	for _, m := range list {
		if err := v.Send(m); err != nil {
			v.t.Errorf("%T: %v", m, err)
		}
	}
	return nil
}

// join records an offline login up to the play packet with the given name, or up to the end of the configuration when it is empty.
func join(t *testing.T, d *registry.Data, hasPack bool, w *capture.Writer, last string, serve func(net.Conn)) {
	t.Helper()
	here, there := net.Pipe()
	var serving sync.WaitGroup
	defer serving.Wait()
	defer here.Close()
	serving.Go(func() {
		defer there.Close()
		serve(there)
	})
	here.SetDeadline(time.Now().Add(patience))
	frames, err := frame.NewEncoder(1)
	if err != nil {
		t.Fatal(err)
	}
	pack := func(state string, id int, body func(*wire.Writer)) []byte {
		var p wire.Writer
		p.VarInt(int32(id))
		if body != nil {
			body(&p)
		}
		b, err := frames.Append(nil, p.B, -1)
		if err != nil {
			t.Fatal(err)
		}
		if state != "" {
			w.Record(state, false, p.B)
		}
		return b
	}
	send := func(state string, id int, body func(*wire.Writer)) {
		if _, err := here.Write(pack(state, id, body)); err != nil {
			t.Fatal(err)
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
			if last == "" {
				return
			}
			for name := receive("play"); name != last; name = receive("play") {
				if name == "login" {
					tick := pack("play", id("play", "client_tick_end"), nil)
					serving.Go(func() { here.Write(tick) }) // batches of chunks wait for it, and the server hears it when it has said the rest
				}
			}
			return
		}
	}
}

func eachVersion(t *testing.T, test func(*testing.T, game, *registry.Data)) {
	oneByOne(t, func(t *testing.T, g game, d *registry.Data) {
		t.Parallel()
		test(t, g, d)
	})
}

// oneByOne is for tests that change the environment.
func oneByOne(t *testing.T, test func(*testing.T, game, *registry.Data)) {
	for _, version := range []string{"1.21.11", "26.1.2", "26.2", "26.3", "26.4.1"} {
		t.Run(version, func(t *testing.T) {
			g, d := files(t, version)
			test(t, g, d)
		})
	}
}

func TestRegistries(t *testing.T) {
	eachVersion(t, func(t *testing.T, g game, d *registry.Data) {
		results := record(t, g, d.Version.Protocol, func(w *capture.Writer) {
			configure(t, d, true, w)
			configure(t, d, false, w)
		})
		if err := summarize(t.Output(), "registries", results); err != nil {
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

// TestJoin shows the first packets of a small world to the game.
func TestJoin(t *testing.T) {
	eachVersion(t, func(t *testing.T, g game, d *registry.Data) {
		server, err := mini.New(mini.Options{Data: d, Auth: auth.Offline{}, Threshold: -1})
		if err != nil {
			t.Fatal(err)
		}
		defer server.Close()
		results := record(t, g, d.Version.Protocol, func(w *capture.Writer) {
			join(t, d, true, w, "chunk_batch_finished", func(conn net.Conn) {
				if err := server.Handle(t.Context(), conn); err != nil {
					t.Error(err)
				}
			})
		})
		if err := summarize(t.Output(), "join", results); err != nil {
			t.Error(err)
		}
		chunks := 0
		for i := range results {
			if results[i].Sections != nil {
				chunks++
			}
		}
		if want := (2*mini.View + 1) * (2*mini.View + 1); chunks != want {
			t.Errorf("the client reads %d chunks, want %d", chunks, want)
		}
	})
}

// TestSession lets a bot play and shows both sides of the connection to the game.
func TestSession(t *testing.T) { eachVersion(t, testSession) }

func testSession(t *testing.T, g game, d *registry.Data) {
	accounts, err := session.Start("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer accounts.Close()
	mojang := auth.NewMojang()
	mojang.Client = accounts.Client()
	server, err := mini.New(mini.Options{Data: d, Auth: mojang, Online: true, Threshold: 256})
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
	results := record(t, g, d.Version.Protocol, func(w *capture.Writer) {
		conn, err := net.Dial("tcp", l.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
		defer cancel()
		b, err := bots.Join(ctx, conn, client.Options{Name: "Steve", Host: "localhost:25565", Account: accounts.Account("Steve"), Record: w.Record})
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
			func() error { return b.SignedCommand("say", "hello") },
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

// TestSignedChat shows signed messages to the game, which signs the same words with a key of its own and answers like a client.
func TestSignedChat(t *testing.T) { oneByOne(t, testSignedChat) }

func testSignedChat(t *testing.T, g game, d *registry.Data) {
	newKey := func() *rsa.PrivateKey {
		key, err := rsa.GenerateKey(crand.Reader, 2048)
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	public := func(key *rsa.PrivateKey) []byte {
		b, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	account := newKey()
	t.Setenv("CONFORMANCE_ACCOUNT_KEY", base64.StdEncoding.EncodeToString(public(account)))
	type speaker struct {
		key     *rsa.PrivateKey
		id      [16]byte
		session signed.Session
	}
	speakers := []*speaker{{key: newKey(), id: [16]byte{1}}, {key: newKey(), id: [16]byte{2}}}
	var entries []out.InfoEntry
	for i, s := range speakers {
		s.session = signed.Session{ID: [16]byte{9, byte(i)}, Expires: time.Now().Add(time.Hour).UnixMilli(), Key: public(s.key)}
		sum := sha1.Sum(s.session.Claim(s.id))
		var err error
		if s.session.Voucher, err = rsa.SignPKCS1v15(nil, account, crypto.SHA1, sum[:]); err != nil {
			t.Fatal(err)
		}
		entries = append(entries, out.InfoEntry{ID: s.id, Name: fmt.Sprint("Speaker", i), Session: &s.session})
	}
	packets, err := mini.NewCodec(d)
	if err != nil {
		t.Fatal(err)
	}
	server, err := mini.New(mini.Options{Data: d, Auth: auth.Offline{}, Threshold: -1})
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	var list []*signed.Message
	var seen []*signed.Signature
	results := record(t, g, d.Version.Protocol, func(w *capture.Writer) {
		join(t, d, true, w, "login", func(conn net.Conn) { server.Handle(t.Context(), conn) })
		play := func(m out.Message, index int32) {
			b, err := packets.Append(nil, m)
			if err != nil {
				t.Fatal(err)
			}
			w.Record("play", true, counted(b, index))
		}
		play(&out.PlayerInfo{Mask: 0xff, Entries: entries}, 0)
		say := func(m *signed.Message) {
			play(&out.PlayerChat{Proof: m, Sender: m.Sender, Name: text.Plain("x")}, int32(len(list)))
			list = append(list, m)
		}
		dice := rand.New(rand.NewPCG(1, 2))
		var next [2]int32
		for i := range int32(300) {
			who := dice.IntN(len(speakers))
			s := speakers[who]
			content := strings.Repeat("Größe ", dice.IntN(30)) + strconv.Itoa(int(i))
			if dice.IntN(8) == 0 {
				content += "?"
			}
			m := &signed.Message{Sender: s.id, Session: s.session.ID, Index: next[who], Content: content, Time: time.Now().UnixMilli(), Salt: dice.Int64(), Seen: seen}
			if err := m.Sign(s.key); err != nil {
				t.Fatal(err)
			}
			next[who]++
			say(m)
			if dice.IntN(8) == 0 { // whoever whispers to several people hears itself as often
				say(m)
			}
			if seen = append(slices.Clip(seen), m.Signature); len(seen) > signed.Width || dice.IntN(30) == 0 {
				seen = slices.Delete(slices.Clone(seen), 0, 1)
			}
		}
	})
	if err := summarize(t.Output(), "chat", results); err != nil {
		t.Fatal(err)
	}
	var window signed.Window
	next, answers := map[[16]byte]int32{}, 0
	for i, r := range results[len(results)-len(list):] {
		if r.Chat == nil {
			t.Fatalf("message %d: the game has not signed it", i)
		}
		again := *list[i]
		key, err := x509.ParsePKIXPublicKey(r.Chat.Key)
		if err != nil || len(r.Chat.Signature) != signed.Size {
			t.Fatalf("message %d: a signature of %d bytes, %v", i, len(r.Chat.Signature), err)
		}
		again.Index, again.Signature = next[again.Sender], (*signed.Signature)(r.Chat.Signature)
		if next[again.Sender]++; !again.Verify(key.(*rsa.PublicKey)) {
			t.Fatalf("message %d: the signature of the game is wrong", i)
		}
		window.Add(list[i].Signature)
		if !strings.HasSuffix(again.Content, "?") {
			continue
		}
		answers++
		got, ok := window.Take(signed.Seen{Passed: int32(r.Chat.Passed), Shown: r.Chat.Shown, Sum: int8(r.Chat.Sum)})
		if !ok || got[len(got)-1] != list[i].Signature || i > 2*signed.Width && len(got) != signed.Width {
			t.Fatalf("message %d: the client has seen %d messages; possible: %v", i, len(got), ok)
		}
	}
	if answers < 10 {
		t.Errorf("the client has answered %d times", answers)
	}
}

// counted puts the index into a chat message, which the network does for each connection.
func counted(packet []byte, index int32) []byte {
	if index == 0 {
		return packet
	}
	r := wire.NewReader(packet)
	r.VarInt()
	id := len(packet) - r.Remaining()
	return append(wire.AppendVarInt(bytes.Clone(packet[:id]), index), packet[id+1:]...)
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

// TestWrongConfigurations changes one packet of a configuration. The client must not build registries from it.
func TestWrongConfigurations(t *testing.T) {
	g, d := files(t, "26.4.1")
	names := d.Packets["configuration.clientbound"]
	var emptied wire.Writer
	emptied.VarInt(int32(slices.Index(names, "registry_data")))
	emptied.String("minecraft:dimension_type")
	emptied.VarInt(1)
	emptied.String("minecraft:overworld")
	emptied.Bool(true)
	emptied.NBT(nbt.NewCompound())
	faults := []struct {
		name, packet string
		changed      []byte // nil to leave the packet out
	}{
		{"no biomes", "registry_data minecraft:worldgen/biome", nil},
		{"dimension without data", "registry_data minecraft:dimension_type", emptied.B},
		{"no tags", "update_tags", nil},
	}
	path := filepath.Join(t.TempDir(), "good.capture")
	w, err := capture.Create(path, d.Version.Protocol)
	if err != nil {
		t.Fatal(err)
	}
	configure(t, d, true, w)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	_, packets, err := capture.Read(path)
	if err != nil {
		t.Fatal(err)
	}
	results := record(t, g, d.Version.Protocol, func(w *capture.Writer) {
		for _, fault := range faults {
			found := false
			for _, p := range packets {
				if p.State == "configuration" && p.Clientbound {
					r := wire.NewReader(p.Data)
					name := names[r.VarInt()]
					if name == "registry_data" {
						name += " " + r.Identifier()
					}
					if name == fault.packet {
						if found = true; fault.changed == nil {
							continue
						}
						p.Data = fault.changed
					}
				}
				w.Record(p.State, p.Clientbound, p.Data)
			}
			if !found {
				t.Fatalf("%s: no packet %s", fault.name, fault.packet)
			}
		}
	})
	pass := 0
	for i := range results {
		r := &results[i]
		if r.name() != "configuration, to client: finish_configuration" {
			continue
		}
		if r.problem() == "" {
			t.Errorf("%s: the client loads %d registries", faults[pass].name, len(r.Registries))
		}
		pass++
	}
	if pass != len(faults) {
		t.Errorf("the client saw %d configurations, want %d", pass, len(faults))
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
	if err := compile(t.Context(), p.java, p.classPath, "-Xlint:all", "-Werror"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(p.dir, "run"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := p.check(t.Context(), "missing"); err == nil || !strings.Contains(err.Error(), "the jars have no class net.minecraft.SharedConstants") {
		t.Errorf("without the game: %v", err)
	}
}

func TestMissingFiles(t *testing.T) {
	dir := t.TempDir()
	file := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	jar := func(name, entry string) string {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		if _, err := w.Create(entry); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return file(name, b.String())
	}
	packets := func(name string, count int) string {
		path := filepath.Join(dir, name)
		w, err := capture.Create(path, mini.Newest)
		if err != nil {
			t.Fatal(err)
		}
		for range count {
			w.Record("handshake", false, []byte{0})
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return path
	}
	good, empty, server := packets("good", 1), packets("empty", 0), file("server.jar", "not Mojang's")
	client, other := jar("client.jar", "net/minecraft/client/multiplayer/KnownPacksManager.class"), jar("other.jar", "x")
	for _, c := range []struct{ name, server, client, capture, want string }{
		{"no capture", server, client, "nowhere.capture", "nowhere.capture"},
		{"empty capture", server, client, empty, "holds no packets"},
		{"no server", "nowhere.jar", client, good, "-server: "},
		{"no client", server, "nowhere.jar", good, "-client: "},
		{"client is a directory", server, dir, good, "is a directory"},
		{"client is not a jar", server, server, good, "not a valid zip file"},
		{"client is another jar", server, other, good, "is not the client of the game"},
		{"server is not Mojang's", server, client, good, "not those that Mojang published for Minecraft 26.4.1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			temporary := t.TempDir()
			t.Setenv("TMP", temporary)
			t.Setenv("TMPDIR", temporary)
			err := run(t.Context(), []string{"-server", c.server, "-client", c.client, c.capture}, io.Discard)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				if err != nil && os.Getenv("CI") == "" && strings.Contains(err.Error(), "Java 25") {
					t.Skip(err)
				}
				t.Errorf("got %v, want %q", err, c.want)
			}
			if left, _ := filepath.Glob(filepath.Join(temporary, "conformance-*")); len(left) > 0 {
				t.Errorf("%s is left behind", left[0])
			}
		})
	}
}

func TestArguments(t *testing.T) {
	for _, arguments := range [][]string{{}, {"-server", "a.jar", "-client", "b.jar"}, {"-client", "b.jar", "x"}, {"-server", "a.jar", "x"}, {"-colour"}} {
		if err := run(t.Context(), arguments, io.Discard); err == nil {
			t.Errorf("%q was accepted", arguments)
		}
	}
}
