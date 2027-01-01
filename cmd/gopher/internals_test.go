package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// insiders are plugins that use server internals or look at packets. try uses what a plugin is there for.
var insiders = []struct {
	jar, name string
	needs     []string
	try       func(*insider)
}{
	{"fancyholograms", "FancyHolograms", nil, tryHolograms},
	{"tab", "TAB", nil, tryTabList},
	{"packetevents", "packetevents", nil, func(*insider) {}},
	{"grimac", "GrimAC", nil, tryAntiCheat},
	{"protocollib", "ProtocolLib", nil, tryPacketListener},
	{"orebfuscator", "Orebfuscator", []string{"protocollib"}, tryHiddenOres},
	{"viaversion", "ViaVersion", nil, func(*insider) {}},
	{"nbtapi", "NBTAPI", nil, tryItemData},
	{"simplescore", "SimpleScore", nil, tryScoreboard},
	{"fancynpcs", "FancyNpcs", nil, tryNPCs},
	{"axgraves", "AxGraves", nil, tryGraves},
	{"veinminer", "Veinminer", nil, tryVeins},
	{"gsit", "GSit", nil, trySeats},
	{"invsee-plus-plus", "InvSeePlusPlus", nil, tryPockets},
	{"floodgate", "floodgate", nil, tryConsoles},
	{"bedrockparity", "BedrockParity", []string{"floodgate"}, tryConsoles},
	{"fastasyncworldedit", "FastAsyncWorldEdit", nil, tryBigEdits},
	{"decentholograms", "DecentHolograms", nil, tryOldHolograms},
	{"interactivechat", "InteractiveChat", []string{"protocollib", "luckperms", "placeholderapi", "vaultunlocked"}, tryChatItems},
}

// spigotNamed use the names of Spigot on versions before 26.1.
var spigotNamed = []string{"AxGraves", "GSit", "ImageFrame", "InteractiveChat"}

// innerComplaints are errors that these plugins report on every server like this one, or without their own servers.
var innerComplaints = []string{"[missing] org.bukkit.OfflinePlayer#incrementStatistic", "ailed to check for update",
	"[GrimAC] Failed to register Brigadier native completions",  // its library looks for a class that 26.4 has no longer
	"Unable to read packet ServerboundChunkBatchReceivedPacket", // from somebody who has just left
	"[com.sk89q.worldedit.world.registry.LegacyMapper] Unknown",
	"Failed to parse packetevents version",               // when GitHub has had enough questions for an hour
	"InteractiveChat is disabled and cannot start tasks", // its settings are still on the way from the web when the server stops
}

// insider is a server with such a plugin and two players, of whom Alice is an operator.
type insider struct {
	*running
	alice, bob     bot
	toAlice, toBob *trace
}

// trace keeps the packets that a client got.
type trace struct {
	names   []string
	mu      sync.Mutex
	packets []packet
}

type packet struct {
	name string
	body []byte
}

func (t *trace) record(state string, clientbound bool, content []byte) {
	if state != "play" || !clientbound {
		return
	}
	r := wire.NewReader(content)
	if id := int(r.VarInt()); id >= 0 && id < len(t.names) {
		t.mu.Lock()
		defer t.mu.Unlock()
		t.packets = append(t.packets, packet{t.names[id], bytes.Clone(content)})
	}
}

// has reports whether a packet with one of the names and all texts has come.
func (t *trace) has(name string, texts ...string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.ContainsFunc(t.packets, func(p packet) bool {
		return p.name == name && !slices.ContainsFunc(texts, func(text string) bool { return !bytes.Contains(p.body, []byte(text)) })
	})
}

func (t *trace) forget() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.packets = nil
}

func (e *insider) gets(t *trace, name string, texts ...string) {
	e.Helper()
	for end := time.Now().Add(patience); !t.has(name, texts...); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			e.Fatalf("no %s with %q has come", name, texts)
		}
	}
}

// hasSaid also finds what the server said during its start.
func (e *insider) hasSaid(text string) {
	e.Helper()
	for end := time.Now().Add(patience); !strings.Contains(e.output(), text); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			e.Fatalf("the server did not say %q", text)
		}
	}
}

func (e *insider) enter(name string) (bot, *trace) {
	e.Helper()
	t := &trace{names: e.kit.data.Packets["play.clientbound"]}
	return e.join(client.Options{Name: name, Lenient: true, Record: t.record}), t
}

func (e *insider) begin() {
	e.Helper()
	e.alice, e.toAlice = e.enter("Alice")
	e.bob, e.toBob = e.enter("Bob")
	e.command("tp Bob Alice") // plugins show some things only to those who are near
	e.bob.until("Alice", func() bool { return distance(e.alice.Position(), e.bob.Position()) < 1 })
	e.alice.seesPlayer(e.bob.Position())
	e.command("op Alice")
	e.says("Made Alice a server operator")
	e.alice.must("chat", e.alice.Chat("Good evening"))
	e.bob.until("a chat message", func() bool {
		return e.toBob.has("player_chat", "Good evening") || e.toBob.has("system_chat", "Good evening")
	})
}

func (e *insider) end() {
	e.Helper()
	at := e.bob.Position()
	e.bob.Close()
	e.says("Bob left the game")
	e.bob, e.toBob = e.enter("Bob")
	if d := distance(e.bob.Position(), at); d > 1 {
		e.Errorf("Bob comes back %.3f blocks away", d)
	}
	e.command("stop")
	e.wantEnd(exitOK)
	known, failed := false, false
	for line := range strings.Lines(e.output()) {
		if strings.HasPrefix(line, "[") && !strings.HasSuffix(line, " WARN]: \n") { // the text of an empty one follows
			known = false
		}
		if !strings.HasPrefix(line, "\t") { // the name of an error also stands below a line without text
			known = known || slices.ContainsFunc(slices.Concat(innerComplaints, knownComplaints), func(c string) bool { return strings.Contains(line, c) })
		}
		named := failed && !strings.HasPrefix(line, "[") // the name of the error
		failed = strings.Contains(line, " ERROR]: ")
		bad := named || failed || strings.HasPrefix(line, "\tat ") || strings.Contains(line, "[missing]")
		if bad && !known {
			e.Errorf("the server said %s", line)
		}
	}
}

// insiderFolder needs GOPHER_INSIDERS, a folder with the plugins above and those they need. A folder in it that is called like a
// version holds those that differ there.
func insiderFolder(t *testing.T, version string) (*kit, func(names ...string) []string) {
	t.Helper()
	jars := os.Getenv("GOPHER_INSIDERS")
	if jars == "" || hostProgram() == "" {
		t.Skip("GOPHER_INSIDERS is not set, or the plugin host is not built")
	}
	t.Setenv("LUCKPERMS_AUTO_INSTALL_TRANSLATIONS", "false") // it does not stop before the download has ended
	k := *endToEnd(t, version)
	k.args = hostOptions
	return &k, func(names ...string) []string {
		files := make([]string, len(names))
		for i, name := range names {
			files[i] = filepath.Join(jars, version, name+".jar")
			if _, err := os.Stat(files[i]); err != nil {
				files[i] = filepath.Join(jars, name+".jar")
			}
		}
		return files
	}
}

// endVersions are the ones that differ the most.
func endVersions() []string { return []string{provision.Versions()[0], newest()} }

func TestInsidersAlone(t *testing.T) {
	for _, version := range provision.Versions() {
		t.Run(version, func(t *testing.T) {
			k, jars := insiderFolder(t, version)
			for _, p := range insiders {
				t.Run(p.name, func(t *testing.T) {
					if version != provision.Versions()[0] && p.name == "DecentHolograms" {
						t.Skip("it has no release for this version")
					}
					if v := provision.Versions(); p.name == "Veinminer" && version != v[0] && version != v[len(v)-1] {
						t.Skip("its file is for the internals of another version")
					}
					dir := k.pluginFolder(t, "", jars(append(slices.Clone(p.needs), p.jar)...)...)
					if version == provision.Versions()[0] && !leaveNames(t, dir, version) && slices.Contains(spigotNamed, p.name) {
						t.Skip("GOPHER_PAPER is not set, so nobody knows the names of Spigot")
					}
					e := &insider{running: k.start(t, dir)}
					if p.name != "FastAsyncWorldEdit" { // it has an adapter of its own
						e.hasSaid("Prepared server internals for plugins")
					}
					e.begin()
					p.try(e)
					e.end()
					if p.name == "ProtocolLib" || p.name == "ViaVersion" || p.name == "TAB" {
						e.checkPacketPaths(p.name)
					}
					if p.name == "ProtocolLib" {
						e.checkChunkReuse()
					}
				})
			}
		})
	}
}

// leaveNames puts the server jar of Paper into a folder, where Paper leaves it too. It needs GOPHER_PAPER, a folder in which Paper
// of the oldest version has run.
func leaveNames(t *testing.T, dir, version string) bool {
	t.Helper()
	paper := os.Getenv("GOPHER_PAPER")
	if paper == "" {
		return false
	}
	name := filepath.Join("versions", version, "paper-"+version+".jar")
	content, err := os.ReadFile(filepath.Join(paper, name))
	if err == nil {
		err = os.MkdirAll(filepath.Join(dir, filepath.Dir(name)), 0o755)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, name), content, 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	return true
}

// TestNamesOfSpigot: without the names, only the plugins that need them fail. Once they were here, they stay.
func TestNamesOfSpigot(t *testing.T) {
	version := provision.Versions()[0]
	k, jars := insiderFolder(t, version)
	dir := k.pluginFolder(t, "", jars("axgraves", "gsit", "tab")...)
	e := &insider{running: k.start(t, dir)}
	e.says("names of Spigot for server internals: axgraves.jar, gsit.jar. To have them translated, copy")
	e.enter("Alice")
	e.command("stop")
	e.wantEnd(exitOK)
	if n := strings.Count(e.output(), "names of Spigot"); n != 1 {
		t.Errorf("the server spoke %d times about the names", n)
	}
	if !leaveNames(t, dir, version) {
		return
	}
	e = &insider{running: k.start(t, dir)}
	e.enter("Alice")
	e.command("stop")
	e.wantEnd(exitOK)
	if err := os.RemoveAll(filepath.Join(dir, "versions")); err != nil {
		t.Fatal(err)
	}
	e = &insider{running: k.start(t, dir)}
	e.begin()
	tryGraves(e)
	e.end()
}

// TestInsidersTogether runs several of them with the plugins of the gate, which must not notice.
func TestInsidersTogether(t *testing.T) {
	for _, version := range endVersions() {
		t.Run(version, func(t *testing.T) { testInsidersTogether(t, version) })
	}
}

func testInsidersTogether(t *testing.T, version string) {
	k, jars := insiderFolder(t, version)
	_, others := gateFolder(t, version)
	files := jars("fancyholograms", "tab", "packetevents", "protocollib", "viaversion", "nbtapi", "fancynpcs")
	for _, p := range gate {
		files = append(files, filepath.Join(others, p.jar+".jar"))
	}
	dir := k.pluginFolder(t, "", files...)
	if version == provision.Versions()[0] {
		leaveNames(t, dir, version)
	}
	e := &insider{running: k.start(t, dir)}
	e.begin()
	tryTabList(e)
	tryHolograms(e)
	tryPacketListener(e)
	tryNPCs(e)
	e.end()
}

// TestLostInsiders: players whose packets pass the plugins are told why they have to leave when the plugins are gone.
func TestLostInsiders(t *testing.T) {
	k, jars := insiderFolder(t, newest())
	e := &insider{running: k.start(t, k.pluginFolder(t, "", jars("packetevents")...))}
	e.begin()
	host, err := os.FindProcess(javaBelow(e.cmd.Process.Pid))
	if err == nil {
		err = host.Kill()
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range []bot{e.alice, e.bob} {
		select {
		case <-b.Done():
		case <-time.After(startLimit):
			t.Fatalf("%s is still there", b.Name())
		}
		var kicked *client.Kicked
		if err := b.Err(); !errors.As(err, &kicked) || !strings.Contains(kicked.Reason, "restarting its plugins") {
			t.Errorf("%s lost the connection with %v", b.Name(), err)
		}
	}
	e.expect(regexp.MustCompile(`The plugins are back after \d+\.\d+ seconds`), startLimit)
	e.alice, e.toAlice = e.enter("Alice")
	e.bob, e.toBob = e.enter("Bob")
	e.command("stop")
	e.wantEnd(exitOK)
}

// snooping is a server with a plugin of this repository that reaches around the API.
func snooping(t *testing.T, version, global, properties string, environment ...string) *insider {
	if hostProgram() == "" {
		t.Skip("the plugin host is not built")
	}
	snoop := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "snoop.jar")
	if _, err := os.Stat(snoop); err != nil {
		t.Skip("the test plugins are not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	dir := k.pluginFolder(t, "difficulty=peaceful\n"+properties, snoop)
	if err := os.MkdirAll(filepath.Join(dir, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config", "paper-global.yml"), []byte("_version: 32\n"+global), 0o644); err != nil {
		t.Fatal(err)
	}
	return &insider{running: k.start(t, dir, environment...)}
}

// TestSnooping: what plugins do with server internals must not disturb anybody else.
func TestSnooping(t *testing.T) {
	for _, version := range provision.Versions() {
		t.Run(version, func(t *testing.T) { testSnooping(t, version) })
	}
}

func testSnooping(t *testing.T, version string) {
	e := snooping(t, version, "", "")
	e.begin()
	e.alice.must("register", e.alice.Message("minecraft:register", []byte("snoop:data")))
	e.alice.must("send a message", e.alice.Message("snoop:data", []byte("a secret")))
	e.says("Heard a secret from Alice")
	e.gets(e.toAlice, "custom_payload", "snoop:data", "a secret")
	e.command("snoop later Alice")
	e.says("Others did not wait")
	e.says("The later task ran after 3")
	e.command("snoop pretend Alice")
	e.says("Heard the command of Alice")
	e.command("snoop detour Alice")
	e.alice.hears("The first of two")
	e.alice.hears("The second of two")
	e.alice.runs("whoami")
	e.alice.hears("The game answers")
	e.says("The source is what it should be")
	e.command("snoop fail")
	e.says("The next task runs")
	e.command("snoop beasts")
	e.says("Looked behind all beasts")
	e.says("The statue has come down")
	e.command("snoop tame Alice")
	e.says("The cow has one goal left")
	e.says("The cow has come")
	e.says("The cow has fled")
	e.says("The cow was a pet")
	e.command("snoop rummage Alice")
	e.says("Rummaged through everything")
	e.gets(e.toAlice, "level_particles")
	e.gets(e.toAlice, "custom_payload", "snoop:note", "a note")
	e.command("snoop retitle Alice")
	e.gets(e.toAlice, "open_screen", "Second")
	e.alice.until("the window under its new title", func() bool {
		slots := e.alice.Slots()
		return e.alice.Window() > 0 && len(slots) > 3 && slots[3].Count == 1
	})
	e.alice.must("close the window", e.alice.CloseWindow())
	for stars := range 5 {
		e.command("snoop treasure Alice")
		e.alice.until("a treasure", func() bool {
			slots := e.alice.Slots()
			return e.alice.Window() > 0 && len(slots) == 27+36 && slots[0].Count == 1
		})
		e.alice.must("take the star", e.alice.Click(0, 0, client.Pickup))
		e.alice.must("keep the star", e.alice.Click(27+9+stars, 0, client.Pickup))
		e.alice.must("close the window", e.alice.CloseWindow())
		e.alice.runs("snoop count")
		e.says(fmt.Sprintf("Alice has %d stars", stars+1))
	}
	e.bob.Close()
	e.says("Remembers")
	e.command("snoop trip Alice")
	e.says("The next bundle gets a handler")
	e.bob, e.toBob = e.enter("Bob")
	e.toAlice.forget()
	e.command("say Still here")
	for end := time.Now().Add(5 * time.Second); !e.toAlice.has("system_chat", "Still here"); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("Alice waits for the end of a bundle")
		}
	}
	e.bob.Close()
	e.command("snoop crowd 6000")
	for range 8 {
		b, _ := e.enter("Bob")
		b.Close()
	}
	e.says("Nobody is stuck")
	first, _ := e.enter("Carl")
	carl, _ := e.enter("Carl") // instead of the first
	<-first.Done()
	e.command("kick Carl")
	<-carl.Done()
	e.says("Remembers Carl")
	if complaint := regexp.MustCompile(`(?:WARN|ERROR)\]: \[SnoopPlugin\].*`).FindString(e.output()); complaint != "" {
		t.Error(complaint)
	}
	e.command("snoop grumble")
	e.says("Grumbles from now on")
	e.bob, e.toBob = e.enter("Bob")
	e.says("Could not pass event PlayerLoginEvent to SnoopPlugin")
	e.command("stop")
	e.wantEnd(exitOK)
}

// TestSnoopingBehindProxies: what proxies tell the server about a player passes the plugins unharmed.
func TestSnoopingBehindProxies(t *testing.T) {
	for _, version := range endVersions() {
		t.Run(version, func(t *testing.T) { testSnoopingBehindProxies(t, version) })
	}
}

func testSnoopingBehindProxies(t *testing.T, version string) {
	t.Run("Velocity", func(t *testing.T) {
		e := snooping(t, version, "proxies:\n  velocity:\n    enabled: true\n    online-mode: false\n    secret: hunter2\n", "")
		b := e.join(client.Options{Name: "Alice", Answer: func(channel string, question []byte) []byte {
			if channel != "velocity:player_info" || len(question) != 1 {
				t.Errorf("the server asks %s %x", channel, question)
			}
			body := slices.Concat([]byte{1, 12}, []byte("198.51.100.4"), bytes.Repeat([]byte{0xAB}, 16), []byte("\x05Alice\x00"))
			mac := hmac.New(sha256.New, []byte("hunter2"))
			mac.Write(body)
			return append(mac.Sum(nil), body...)
		}})
		b.must("chat", b.Chat("Hello"))
		b.hears("Hello")
		e.command("snoop proxy")
		e.says("Velocity true, BungeeCord false, any true")
	})
	t.Run("BungeeCord", func(t *testing.T) {
		e := snooping(t, version, "proxies:\n  bungee-cord:\n    enabled: true\n    online-mode: false\n", "")
		skin, signature := strings.Repeat("dGV4", 400), strings.Repeat("c2ln", 170)
		b := e.join(client.Options{Name: "Alice", Forwarded: "play.example.com\x00198.51.100.4\x0000112233445566778899aabbccddeeff\x00" +
			`[{"name":"textures","value":"` + skin + `","signature":"` + signature + `"}]`})
		b.must("chat", b.Chat("Hello"))
		b.hears("Hello")
		e.command("snoop proxy")
		e.says("Velocity false, BungeeCord true, any true")
	})
}

func tryHolograms(e *insider) {
	e.alice.runs("hologram create text greeting")
	e.alice.hears("Created the hologram")
	e.alice.runs("hologram edit greeting setLine 1 Hello_everybody")
	e.gets(e.toBob, "set_entity_data", "Hello_everybody")
	e.toBob.forget()
	e.alice.runs("hologram remove greeting")
	e.gets(e.toBob, "remove_entities")
}

func tryOldHolograms(e *insider) {
	e.alice.runs("dh create greeting Hello_everybody")
	e.gets(e.toBob, "add_entity")
	e.gets(e.toBob, "set_entity_data", "Hello_everybody")
	e.toBob.forget()
	e.alice.runs("dh delete greeting")
	e.gets(e.toBob, "remove_entities")
}

func tryTabList(e *insider) {
	e.gets(e.toBob, "tab_list")
	e.gets(e.toBob, "set_player_team")
	e.command("tab player Bob tabprefix [VIP]")
	e.gets(e.toAlice, "player_info_update", "[VIP]")
	e.command("tab player Bob tagprefix [TAG]")
	e.gets(e.toAlice, "set_player_team", "[TAG]")
}

// tryAntiCheat: the plugin follows the answers to its own pings, and a bot digs as no real client does.
func tryAntiCheat(e *insider) {
	e.alice.runs("grim alerts")
	e.alice.hears("Alerts enabled")
	e.alice.runs("grim verbose")
	e.alice.hears("Verbose enabled")
	e.gets(e.toBob, "ping")
	home := e.bob.feet()
	_ = e.bob.Dig(soon(e.T), geom.BlockPos{X: home.X + 1, Y: home.Y - 1, Z: home.Z}, geom.North)
	e.alice.hears("Bob failed")
}

func tryPacketListener(e *insider) {
	e.command("packet add PLAY server SYSTEM_CHAT")
	e.says("Added listener")
	e.command("say What a day")
	e.says("Sent SYSTEM_CHAT[class=ClientboundSystemChatPacket")
	e.gets(e.toBob, "system_chat", "What a day")

	// Repeat a compressible packet, change only the last byte and send the
	// original again. The final marker lets both clients check the full prefix.
	text := strings.Repeat("반복", 64) // 128 UTF-16 units for the command, 384 bytes on the wire
	const sequence = "AAABAZ"
	for _, suffix := range sequence {
		e.command("say " + text + string(suffix))
		e.says("Sent SYSTEM_CHAT[class=ClientboundSystemChatPacket")
	}
	for name, client := range map[string]*trace{"Alice": e.toAlice, "Bob": e.toBob} {
		e.gets(client, "system_chat", text+"Z")
		got, digest := e.markers(client, text)
		if got != sequence {
			e.Errorf("%s received %q, want %q", name, got, sequence)
		}
		e.Logf("packetcheck %s=%s", name, digest)
	}

	e.command("packet add PLAY server MAP_CHUNK") // on the server thread, from where they must not come too late
	e.says("Added listener")
	carl, _ := e.enter("Carl")
	e.says("Sent MAP_CHUNK[class=")
	carl.Close()
}

// tryHiddenOres: who comes near sees other blocks in place of ores until somebody digs next to them.
func tryHiddenOres(e *insider) {
	at := e.alice.feet()
	from, to := geom.BlockPos{X: at.X + 2, Y: at.Y, Z: at.Z - 4}, geom.BlockPos{X: at.X + 10, Y: at.Y + 8, Z: at.Z + 4}
	inside := [2]geom.BlockPos{{X: from.X + 1, Y: from.Y + 1, Z: from.Z + 1}, {X: to.X - 1, Y: to.Y - 1, Z: to.Z - 1}}
	fill := func(from, to geom.BlockPos, block string) {
		e.command(fmt.Sprintf("fill %d %d %d %d %d %d %s", from.X, from.Y, from.Z, to.X, to.Y, to.Z, block))
	}
	fill(from, to, "stone")
	fill(inside[0], inside[1], "diamond_ore")
	e.says("Successfully filled 343")
	carl, _ := e.enter("Carl")
	e.command("tp Carl Alice")
	const ore = "minecraft:diamond_ore"
	real := func() int {
		return len(slices.DeleteFunc(carl.box(inside[0], inside[1]), func(k key.Key) bool { return k != ore }))
	}
	carl.seesBlock(from, "minecraft:stone")
	if n := real(); n > 200 {
		e.Errorf("Carl sees %d of 343 hidden ores", n)
	}
	hole := geom.BlockPos{X: from.X, Y: from.Y + 4, Z: from.Z + 4}
	e.command("gamemode creative Alice")
	e.says("Creative Mode")
	e.alice.seesBlock(hole, "minecraft:stone")                                              // the plugin takes a while for what she gets
	if err := e.alice.Dig(soon(e.T), hole, geom.West); !errors.Is(err, client.ErrRefused) { // the plugin holds up changes, but not the answer
		e.alice.must("dig", err)
	}
	e.alice.seesBlock(hole, "minecraft:air")
	hole.X++
	carl.seesBlock(hole, ore)
	carl.Close()
}

func tryItemData(e *insider) {
	e.hasSaid("Success! This version of NBT-API is compatible with your server.")
}

func tryScoreboard(e *insider) {
	e.gets(e.toBob, "set_objective")
	e.gets(e.toBob, "set_display_objective")
	e.gets(e.toBob, "set_score")
}

// tryNPCs waits because the plugin loads its characters ten seconds after the start and forgets those made before.
func tryNPCs(e *insider) {
	time.Sleep(11 * time.Second)
	e.toBob.forget()
	e.alice.runs("npc create Steve")
	e.alice.hears("NPC Steve has been created")
	e.gets(e.toBob, "player_info_update")
	e.gets(e.toBob, "add_entity")
	e.alice.runs("npc displayname Steve The_Guide")
	e.gets(e.toBob, "set_player_team", "The_Guide")
	e.alice.runs("npc action Steve RIGHT_CLICK add message A_hand")
	e.alice.runs("npc action Steve LEFT_CLICK add message A_fist")
	e.alice.hears("Action has been added")
	for _, seen := range e.bob.Entities() {
		if seen.Type == "minecraft:player" && seen.Name != "Alice" && seen.Name != "Carl" {
			e.bob.must("greet", e.bob.Meet(seen.ID))
			e.bob.hears("A_hand")
			e.bob.must("hit", e.bob.Attack(seen.ID))
			e.bob.hears("A_fist")
		}
	}
	e.alice.runs("npc remove Steve")
	e.gets(e.toBob, "remove_entities")
}

func tryGraves(e *insider) {
	time.Sleep(3 * time.Second) // the plugin prepares itself in a task
	e.command("give Bob minecraft:diamond 5")
	e.says("Gave 5 [Diamond] to Bob")
	e.toAlice.forget()
	e.command("kill Bob")
	e.gets(e.toAlice, "set_entity_data", "Bob ", "00:0") // how long the grave stays
}

func tryVeins(e *insider) {
	e.command("gamemode survival Bob")
	e.command("scoreboard objectives add xp dummy")
	e.command("scoreboard objectives add levels dummy")
	e.command("execute at Alice run tp Alice ~ ~ ~30") // or she takes some of it
	at := e.bob.feet()
	e.command(fmt.Sprintf("tp Alice %d %d %d", at.X+30, at.Y, at.Z)) // she would take some of the experience
	first, second := geom.BlockPos{X: at.X + 1, Y: at.Y, Z: at.Z}, geom.BlockPos{X: at.X + 1, Y: at.Y + 1, Z: at.Z}
	for i := range int32(4) {
		e.command(fmt.Sprintf("setblock %d %d %d minecraft:emerald_ore", first.X, first.Y+i, first.Z))
		e.bob.seesBlock(geom.BlockPos{X: first.X, Y: first.Y + i, Z: first.Z}, "minecraft:emerald_ore")
	}
	e.command("give Bob minecraft:diamond_pickaxe")
	e.bob.until("a pickaxe", func() bool { return e.bob.carries("minecraft:diamond_pickaxe") == 1 })
	e.bob.must("hold", e.bob.Hold(0))
	e.bob.must("dig", e.bob.Dig(soon(e.T), first, geom.North))
	e.bob.seesBlock(second, "minecraft:air")
	for end := time.Now().Add(patience); ; time.Sleep(100 * time.Millisecond) {
		e.command("tp @e[type=experience_orb] Bob")
		e.command("execute store result score Bob xp run xp query Bob points")
		e.command("execute store result score Bob levels run xp query Bob levels")
		e.command("execute if score Bob levels matches 2.. run say the whole vein had something")
		e.command("execute if score Bob levels matches 1 if score Bob xp matches 1.. run say the whole vein had something") // one block gives at most 7 points
		if strings.Contains(e.output(), "the whole vein had something") {
			break
		}
		if time.Now().After(end) {
			e.Fatal("only one block of the vein had experience")
		}
	}
}

func tryChatItems(e *insider) {
	e.command("give Alice minecraft:diamond_sword")
	e.alice.until("a sword", func() bool { return e.alice.carries("minecraft:diamond_sword") == 1 })
	e.alice.must("hold", e.alice.Hold(0))
	e.alice.must("chat", e.alice.Chat("look at [item]"))
	e.gets(e.toBob, "player_chat", "diamond_sword")
}

// trySeats: the plugin has entities of its own to sit on, one of them on the head of somebody else.
func trySeats(e *insider) {
	stand := key.Key("minecraft:armor_stand")
	sits := func(b bot, on bool) {
		e.Helper()
		b.until("a seat", func() bool { return (b.Riding() != 0) == on })
	}
	e.command("gamemode survival @a")
	e.alice.runs("gsit:sit")
	sits(e.alice, true)
	e.bob.seesCount(stand, 1)
	e.alice.must("get off", e.alice.GetOff())
	sits(e.alice, false)
	e.bob.seesCount(stand, 0)

	step := e.bob.feet()
	step.X += 2
	e.command(fmt.Sprintf("setblock %d %d %d minecraft:snow[layers=8]", step.X, step.Y, step.Z))
	e.bob.seesBlock(step, "minecraft:snow")
	e.bob.must("click the snow", e.bob.Press(soon(e.T), step, geom.Up))
	sits(e.bob, true)
	e.command("gamemode creative Alice")
	e.alice.must("break the snow", e.alice.Dig(soon(e.T), step, geom.Up))
	sits(e.bob, false)

	e.command("tp Bob Alice")
	e.bob.until("Alice", func() bool { return distance(e.alice.Position(), e.bob.Position()) < 1 })
	for _, seen := range e.bob.Entities() {
		if seen.Type == "minecraft:player" {
			e.bob.must("sit on Alice", e.bob.Meet(seen.ID))
		}
	}
	sits(e.bob, true)
	e.bob.must("get off", e.bob.GetOff())
	sits(e.bob, false)

	e.toBob.forget()
	e.alice.runs("lay")
	e.gets(e.toBob, "player_info_update")
	e.gets(e.toBob, "add_entity")
	sits(e.alice, true)
	e.alice.must("get up", e.alice.GetOff())
	sits(e.alice, false)
	e.toAlice.forget()
	e.alice.runs("crawl")
	e.gets(e.toAlice, "add_entity") // what keeps her down, which it also opens and closes
	e.alice.must("get up", e.alice.GetOff())
	e.command("kill @e[type=armor_stand]")
	e.says("No entity was found")
}

// tryPockets: Alice looks into the inventory of Bob and takes things, also while he is away.
func tryPockets(e *insider) {
	const diamond, apple, pearl = key.Key("minecraft:diamond"), key.Key("minecraft:apple"), key.Key("minecraft:ender_pearl")
	where := func(name key.Key) (at []int) {
		id := int32(e.kit.data.ID("minecraft:item", name))
		for i, s := range e.alice.Slots() {
			if s.Count > 0 && s.Item == id {
				at = append(at, i)
			}
		}
		return at
	}
	moves := func(name key.Key) {
		e.Helper()
		_, err := e.alice.Ping(soon(e.T)) // the content of the window comes after the window
		e.alice.must("ping", err)
		e.alice.until(string(name), func() bool { return len(where(name)) == 1 })
		slots := len(e.alice.Slots())
		e.alice.must("take it", e.alice.Click(where(name)[0], 0, client.Pickup))
		e.alice.must("put it down", e.alice.Click(slots-1, 0, client.Pickup))
		_, err = e.alice.Ping(soon(e.T))
		e.alice.must("ping", err)
		e.alice.until("it in the last slot", func() bool { at := where(name); return len(at) == 1 && at[0] == slots-1 })
		e.alice.must("close the window", e.alice.CloseWindow())
		e.alice.until("it in the inventory", func() bool { return e.alice.carries(name) > 0 })
	}
	carl, _ := e.enter("Carl") // nobody has looked at his things before he leaves
	e.command("give Carl minecraft:emerald 4")
	carl.until("emeralds", func() bool { return carl.carries("minecraft:emerald") == 4 })
	carl.Close()
	e.says("Carl left the game")
	e.alice.runs("invsee Carl")
	moves("minecraft:emerald")

	e.command("give Bob minecraft:diamond 5")
	e.command("give Bob minecraft:apple 3")
	e.bob.until("his things", func() bool { return e.bob.carries(diamond) == 5 && e.bob.carries(apple) == 3 })
	e.alice.runs("invsee Bob")
	moves(diamond)
	e.bob.until("fewer things", func() bool { return e.bob.carries(diamond) == 0 && e.bob.carries(apple) == 3 })

	e.command("give Alice minecraft:ender_pearl 2")
	e.alice.until("pearls", func() bool { return e.alice.carries(pearl) == 2 })
	e.alice.runs("endersee Bob")
	e.alice.until("the ender chest", func() bool { return len(e.alice.Slots()) == 27+36 && len(where(pearl)) == 1 })
	e.alice.must("take the pearls", e.alice.Click(where(pearl)[0], 0, client.Pickup))
	e.alice.must("give the pearls", e.alice.Click(4, 0, client.Pickup))
	e.alice.must("close the ender chest", e.alice.CloseWindow())
	e.alice.until("no pearls", func() bool { return e.alice.carries(pearl) == 0 })
	e.alice.runs("endersee Bob")
	moves(pearl)

	e.bob.Close()
	e.says("Bob left the game")
	e.command("clear Alice")
	e.alice.runs("invsee Bob")
	moves(apple)
	time.Sleep(2 * time.Second) // the plugin saves in the background
	e.bob, e.toBob = e.enter("Bob")
	_, err := e.bob.Ping(soon(e.T))
	e.bob.must("ping", err)
	if n := e.bob.carries(apple); n != 0 || e.alice.carries(apple) != 3 {
		e.Errorf("Bob has %d apples and Alice %d", n, e.alice.carries(apple))
	}
}

// tryBigEdits: the plugin computes whole chunks on threads of its own.
func tryBigEdits(e *insider) {
	e.command("gamemode creative Alice")
	home := e.alice.feet()
	at := func(x, y, z int32) geom.BlockPos { return geom.BlockPos{X: home.X + x, Y: home.Y + y, Z: home.Z + z} }
	edit := func(command, answer string) {
		e.Helper()
		e.alice.runs(command)
		e.alice.hears(answer)
	}
	e.alice.selects(at(3, 0, 3), at(22, 20, 22))
	e.alice.runs("/set minecraft:stone")
	e.alice.seesBox(at(3, 0, 3), at(22, 20, 22), "minecraft:stone")
	e.bob.seesBox(at(3, 0, 3), at(22, 20, 22), "minecraft:stone")
	for done := false; !done; { // the first time after a start the plugin may overlook everything
		e.alice.runs("/replace stone oak_stairs[facing=east,half=top]")
		_, err := e.alice.Hear(soon(e.T), func(m client.Message) bool {
			done = strings.Contains(m.Text, "8400 blocks have been replaced")
			return done || strings.Contains(m.Text, ") 0 blocks have been replaced")
		})
		e.alice.must("replace blocks", err)
	}
	e.alice.seesState(at(3, 0, 3), "oak_stairs[facing=east,half=top,shape=straight,waterlogged=false]")
	edit("/undo", "Undid 1")
	e.alice.seesBox(at(3, 0, 3), at(22, 20, 22), "minecraft:stone")
	edit("/undo", "Undid 1")
	e.alice.seesBox(at(3, 0, 3), at(22, 20, 22), "minecraft:air")

	chest := at(3, 0, 0)
	e.command(fmt.Sprintf("setblock %d %d %d chest{Items:[{Slot:0b,id:\"minecraft:diamond\",count:5}]}", chest.X, chest.Y, chest.Z))
	e.alice.seesBlock(chest, "minecraft:chest")
	e.alice.selects(chest, chest)
	edit("/copy", "1 blocks affected")
	e.running.takes(e.alice, at(0, 0, 2))
	edit("/paste", "pasted")
	e.alice.seesBlock(at(3, 0, 2), "minecraft:chest")
	e.alice.wantChest(at(3, 0, 2), "5 minecraft:diamond")
	edit("/undo", "Undid 1")
	e.alice.seesBlock(at(3, 0, 2), "minecraft:air")

	e.command(fmt.Sprintf("minecraft:summon armor_stand %.1f %d %.1f", float64(chest.X)+0.5, chest.Y+1, float64(chest.Z)+0.5))
	e.alice.seesCount("minecraft:armor_stand", 1)
	e.alice.selects(at(3, 2, 0), at(4, 0, 0))
	e.running.takes(e.alice, home)
	edit("/copy -e", "entities")
	e.running.takes(e.alice, at(0, 0, 2))
	edit("/paste -e", "pasted")
	e.alice.seesCount("minecraft:armor_stand", 2)
	edit("/undo", "Undid 1")
	e.alice.seesCount("minecraft:armor_stand", 1)

	turns := func(answer string) { // the plugin answers early, and at an edge the biome beside it may count
		e.Helper()
		for end := time.Now().Add(patience); ; {
			known := strings.Count(e.output(), answer)
			e.command(fmt.Sprintf("execute if biome %d %d %d minecraft:desert", chest.X, chest.Y+4, chest.Z))
			time.Sleep(200 * time.Millisecond)
			if strings.Count(e.output(), answer) > known {
				return
			}
			if time.Now().After(end) {
				e.Fatalf("the server does not say %q about the biome", answer)
			}
		}
	}
	e.alice.selects(at(0, 0, -8), at(8, 8, 8))
	edit("/setbiome minecraft:desert", "Biomes were changed")
	turns("Test passed")
	edit("/undo", "Undid 1")
	turns("Test failed")
}

// TestBothEditions runs Floodgate, which gets server internals, with Geyser, which must not see them, neither through the plugin with a
// paper-plugin.yml beside it. Otherwise it puts players into the server in a way that leads nowhere.
func TestBothEditions(t *testing.T) {
	for _, version := range endVersions() {
		t.Run(version, func(t *testing.T) {
			k, jars := insiderFolder(t, version)
			e := &outsider{dir: k.pluginFolder(t, "", append(jars("floodgate", "geyser"), testPlugin(t, "plain"), testPlugin(t, "paper"))...)}
			for _, p := range outsiders {
				if p.jar == "geyser" {
					e.prepare(t, p.files)
					e.running = k.start(t, e.dir)
					p.try(e)
				}
			}
			tryConsoles(&e.insider)
			e.command("stop")
			e.wantEnd(exitOK)
			if line := regexp.MustCompile(`.*Failed to initialize a channel.*`).FindString(e.output()); line != "" {
				t.Errorf("Geyser has taken the shorter way: %s", line)
			}
		})
	}
}

// tryConsoles: Geyser hands over players of the Bedrock edition with data that is sealed with the key of Floodgate.
func tryConsoles(e *insider) {
	secret, err := os.ReadFile(filepath.Join(e.cmd.Dir, "plugins", "floodgate", "key.pem"))
	if err != nil {
		e.Fatal(err)
	}
	sealed := func(secret []byte) string {
		block, err := aes.NewCipher(secret)
		if err != nil {
			e.Fatal(err)
		}
		seal, err := cipher.NewGCM(block)
		if err != nil {
			e.Fatal(err)
		}
		nonce := bytes.Repeat([]byte{7}, seal.NonceSize())
		data := strings.Join([]string{"2.2.3", "Steve", "2535400000000001", "7", "en_US", "0", "1", "198.51.100.7", "null", "0", "0", "none"}, "\x00")
		text := base64.StdEncoding.EncodeToString
		return "play.example.com\x00^Floodgate^\x3E" + text(nonce) + "!" + text(seal.Seal(nil, nonce, []byte(data), nil))
	}
	steve := e.join(client.Options{Name: "Steve", Lenient: true, Forwarded: sealed(secret)})
	e.hasSaid("UUID of player .Steve is 00000000-0000-0000-0009-01eed05d1001")
	e.hasSaid(".Steve[/198.51.100.7:")
	steve.must("chat", steve.Chat("Hello from a console"))
	e.gets(e.toBob, "player_chat", "Hello from a console")
	steve.Close()
	e.says(".Steve left the game")
	secret[0]++
	if _, err := e.dial(client.Options{Name: "Steve", Forwarded: sealed(secret)}); err == nil || !strings.Contains(err.Error(), "official Geyser") {
		e.Errorf("with a wrong key he got %v", err)
	}
	b := e.join(client.Options{Name: "Carol"})
	b.must("chat", b.Chat("Hello from Java"))
	b.Close()
}
