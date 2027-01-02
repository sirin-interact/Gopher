package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

// The settings of the machine must not decide about the words of plugins.
var hostOptions = []string{"-Xmx1500M", "-Duser.language=en", "-Duser.country=US"}

// gate are the plugins that every release runs. try uses what a plugin is there for.
var gate = []struct {
	jar, name string
	needs     []string
	try       func(*evening)
}{
	{"luckperms", "LuckPerms", nil, tryLuckPerms},
	{"vaultunlocked", "Vault", nil, tryVault},
	{"placeholderapi", "PlaceholderAPI", nil, tryPlaceholders},
	{"essentialsx", "Essentials", nil, tryEssentials},
	{"chunky", "Chunky", nil, tryChunky},
	{"minimotd", "MiniMOTD", nil, tryMiniMOTD},
	{"lpc-chat", "LPC", []string{"luckperms"}, tryChatFormat},
	{"playerpoints", "PlayerPoints", nil, tryPoints},
	{"huskhomes", "HuskHomes", nil, tryHuskHomes},
	{"plan", "Plan", nil, tryPlan},
	{"treefella", "TreeFella", nil, tryTreeFella},
	{"xcatch", "XCatch", nil, tryXCatch},
}

// knownComplaints are errors that these plugins report on every server like this one.
var knownComplaints = []string{
	"[Plan] Failed to enable geolocation.",           // until somebody agrees to the terms of the database in its configuration
	"[HuskHomes] Failed to set the offline position", // several of its tasks use one connection, which also fails without a server
	"[HuskHomes] Failed to query the database",
	"[HuskHomes] Failed to query the offline position", // Paper 26.4.1 says such things too
	"Use of Maven Central as a CDN is against the Maven Central Terms of Service",
	"UpdateNotification] Failed to check",
}

// gateFolder needs GOPHER_PLUGINS, a folder with the plugins of the gate, and the built plugin host. The plugins get
// libraries of their own from the network.
func gateFolder(t *testing.T, version string) (*kit, string) {
	t.Helper()
	jars := os.Getenv("GOPHER_PLUGINS")
	if jars == "" || hostProgram() == "" {
		t.Skip("GOPHER_PLUGINS is not set, or the plugin host is not built")
	}
	k := *endToEnd(t, version)
	k.args = hostOptions
	return &k, jars
}

func (k *kit) pluginFolder(t *testing.T, properties string, jars ...string) string {
	t.Helper()
	dir := k.folder(t, properties)
	k.share(t, dir, "server")
	// Plugins have their libraries downloaded at the first start, which takes minutes. A cache may have them already.
	if err := os.CopyFS(filepath.Join(dir, "libraries"), os.DirFS(filepath.Join(k.cache, "plugin-libraries"))); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
	for _, jar := range jars {
		content, err := os.ReadFile(jar)
		if err == nil {
			err = os.MkdirAll(filepath.Join(dir, "plugins"), 0o755)
		}
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, "plugins", filepath.Base(jar)), content, 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	// Plan opens a port of its own, which another server on this machine may have.
	port := freePort(t)
	if err := errors.Join(os.MkdirAll(filepath.Join(dir, "plugins", "Plan"), 0o755), os.MkdirAll(filepath.Join(dir, "plugins", "bStats"), 0o755),
		os.WriteFile(filepath.Join(dir, "plugins", "bStats", "config.yml"), []byte("enabled: false\n"), 0o644),
		os.WriteFile(filepath.Join(dir, "plugins", "Plan", "config.yml"), fmt.Appendf(nil, "Webserver:\n    Port: %d\n    Internal_IP: 127.0.0.1\n", port), 0o644)); err != nil {
		t.Fatal(err)
	}
	return dir
}

// freePort finds a port for a plugin that opens it much later. Those that the system hands out itself may have gone to others by then.
func freePort(t *testing.T) int {
	t.Helper()
	for range 100 {
		port := 10000 + rand.IntN(15000)
		tcp, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			continue
		}
		udp, err := net.ListenPacket("udp", fmt.Sprintf("127.0.0.1:%d", port))
		tcp.Close()
		if err == nil {
			udp.Close()
			return port
		}
	}
	t.Fatal("no port is free")
	return 0
}

const refusal = "command.unknown.command"

// evening is a server with plugins and two players, of whom Alice is an operator.
type evening struct {
	*running
	alice, bob bot
	together   bool // with other plugins, which may have commands of the same name
}

func (e *evening) named(plugin, command string) string {
	if e.together {
		return plugin + ":" + command
	}
	return command
}

func (e *evening) begin() {
	e.Helper()
	e.alice, e.bob = e.join(client.Options{Name: "Alice"}), e.join(client.Options{Name: "Bob"})
	e.alice.seesPlayer(e.bob.Position())
	e.command("op Alice")
	e.says("Made Alice a server operator")
	e.command("minecraft:gamerule minecraft:spawn_mobs false") // slimes would kill who waits for a teleport
}

// play is what everybody does on every server.
func (e *evening) play() {
	e.Helper()
	e.alice.must("chat", e.alice.Chat("Good evening"))
	e.bob.hears("Good evening")
	e.bob.runs("minecraft:op Bob")
	e.bob.hears(refusal)
	home := e.bob.feet()
	below := geom.BlockPos{X: home.X + 2, Y: home.Y - 1, Z: home.Z}
	e.bob.must("dig", e.bob.Dig(soon(e.T), below, geom.Up))
	e.alice.seesBlock(below, "minecraft:air")
	at := e.bob.Position()
	e.bob.Close()
	e.says("Bob left the game")
	e.bob = e.join(client.Options{Name: "Bob"})
	if d := distance(e.bob.Position(), at); d > 1e-3 {
		e.Errorf("Bob comes back %.3f blocks away", d)
	}
	e.bob.seesBlock(below, "minecraft:air")
}

func (e *evening) end() {
	e.Helper()
	e.command("stop")
	e.wantEnd(exitOK)
	e.quiet()
}

// quiet wants nothing in the log that plugins or operators would have to worry about.
func (r *running) quiet() {
	r.Helper()
	known := false
	for line := range strings.Lines(r.output()) {
		if strings.HasPrefix(line, "[") { // what follows belongs to the same message
			known = slices.ContainsFunc(knownComplaints, func(known string) bool { return strings.Contains(line, known) })
		}
		bad := strings.Contains(line, "[missing]") || strings.HasPrefix(line, "\tat ") || strings.Contains(line, " ERROR]: ") || strings.Contains(line, "plugin call failed") ||
			strings.Contains(line, "moved wrongly")
		if bad && !known {
			r.Errorf("the server said %s", line)
		}
	}
}

// withGate runs a test for one version after the other, because every server needs a JVM of its own.
func withGate(t *testing.T, test func(t *testing.T, k *kit, jars string)) {
	for _, version := range provision.Versions() {
		t.Run(version, func(t *testing.T) {
			k, jars := gateFolder(t, version)
			test(t, k, jars)
		})
	}
}

func TestPluginsAlone(t *testing.T) { withGate(t, testPluginsAlone) }

func testPluginsAlone(t *testing.T, k *kit, jars string) {
	for _, p := range gate {
		t.Run(p.name, func(t *testing.T) {
			var files []string
			for _, name := range append(slices.Clone(p.needs), p.jar) {
				files = append(files, filepath.Join(jars, name+".jar"))
			}
			dir := k.pluginFolder(t, "", files...)
			e := &evening{running: k.start(t, dir)}
			if line := regexp.MustCompile(`(?m)^.*\]: ` + p.name + ` \S.*: (compatible|may miss something).*$`); !line.MatchString(e.output()) {
				t.Error("the server does not say how well the plugin fits")
			}
			e.begin()
			e.play()
			p.try(e)
			e.end()
		})
	}
}

func TestPluginsTogether(t *testing.T) { withGate(t, testPluginsTogether) }

func testPluginsTogether(t *testing.T, k *kit, jars string) {
	var files []string
	for _, p := range gate {
		files = append(files, filepath.Join(jars, p.jar+".jar"))
	}
	dir := k.pluginFolder(t, "enable-rcon=true\nrcon.password="+secret+"\nrcon.port=0\n", files...)
	e := &evening{running: k.start(t, dir), together: true}
	e.begin()
	e.command("plugins")
	e.says(fmt.Sprintf("Plugins (%d):", len(gate)))
	e.play()
	for _, p := range gate {
		t.Run(p.name, func(t *testing.T) {
			here, server := *e, *e.running
			here.running, server.T = &server, t
			here.alice.t, here.bob.t = t, t
			p.try(&here)
		})
	}
	e.command("papi parse Bob %huskhomes_homes_count%-%playerpoints_points%")
	e.says("1-10")
	remote := e.remote()
	for _, x := range [...]struct{ command, answer string }{
		{"minecraft:list", "There are 2 of"}, {"points look Bob", "Bob has 10 Points"}, {"lp user Bob info", "vip"}, {"nonsense", "Unknown"},
	} {
		if said := remote(x.command); !strings.Contains(said, x.answer) {
			t.Errorf("%s answers %q over RCON", x.command, said)
		}
	}
	e.end()
	if t.Failed() {
		return
	}

	e.running = k.start(t, dir)
	e.alice, e.bob = e.join(client.Options{Name: "Alice"}), e.join(client.Options{Name: "Bob"})
	e.command("points look Bob")
	e.says("Bob has 10 Points")
	e.command("lp user Bob info")
	e.says("vip")
	e.command("essentials:balance Bob")
	e.says("$140")
	e.alice.runs("essentials:home base")
	e.alice.hears("Teleporting to base")
	e.end()
}

const secret = "sesame"

var remotePlace = regexp.MustCompile(`RCON listens on (\S+)`)

// remote logs in over RCON and returns what sends a command and reads the answer.
func (r *running) remote() func(command string) string {
	r.Helper()
	conn, err := net.Dial("tcp", remotePlace.FindStringSubmatch(r.output())[1])
	if err != nil {
		r.Fatal(err)
	}
	r.Cleanup(func() { conn.Close() })
	const logIn, run = 3, 2
	ask := func(kind int32, text string) string {
		r.Helper()
		packet := binary.LittleEndian.AppendUint32(nil, uint32(len(text)+10))
		packet = binary.LittleEndian.AppendUint32(packet, 1)
		packet = binary.LittleEndian.AppendUint32(packet, uint32(kind))
		_, err := conn.Write(append(append(packet, text...), 0, 0))
		var size [4]byte
		if err == nil {
			err = errors.Join(conn.SetReadDeadline(time.Now().Add(patience)), readAll(conn, size[:]))
		}
		answer := make([]byte, binary.LittleEndian.Uint32(size[:]))
		if err == nil {
			err = readAll(conn, answer)
		}
		if err != nil || len(answer) < 10 {
			r.Fatalf("RCON: %v, %q", err, answer)
		}
		return string(answer[8 : len(answer)-2])
	}
	ask(logIn, secret)
	return func(command string) string { return ask(run, command) }
}

func readAll(from io.Reader, to []byte) error {
	_, err := io.ReadFull(from, to)
	return err
}

func tryLuckPerms(e *evening) {
	e.bob.runs("minecraft:time set 1000")
	e.bob.hears(refusal)
	e.command("lp creategroup vip")
	e.says("vip was successfully created")
	e.command("lp group vip permission set minecraft.command.time true")
	e.says("Set minecraft.command.time to true for vip")
	e.command("lp user Bob parent add vip")
	e.says("bob now inherits permissions from vip")
	e.bob.until("the new command", func() bool {
		words, err := e.bob.Complete(soon(e.T), "/minecraft:tim")
		return err == nil && slices.Contains(words, "/minecraft:time")
	})
	e.bob.runs("minecraft:time set 1000")
	e.bob.hears("commands.time.set")
	e.alice.runs("lp user Bob info")
	e.alice.hears("vip")
}

func tryVault(e *evening) {
	e.command("vault-info")
	if e.together {
		e.says("Economy Legacy: Essentials")
		e.says("Permission Legacy: LuckPerms")
	} else {
		e.says("Economy Legacy: None")
	}
}

func tryPlaceholders(e *evening) {
	e.command("papi version")
	e.says("PlaceholderAPI")
	e.command("papi parse Bob plain-%nobody_knows%")
	e.says("plain-%nobody_knows%")
}

func tryEssentials(e *evening) {
	named := func(command string) string { return e.named("essentials", command) }
	e.command("eco give Alice 100")
	e.says("$100 added to Alice account. New balance: $100")
	e.command("eco give Bob 100")
	e.alice.runs("pay Bob 40")
	e.bob.hears("$40 has been received from Alice")
	e.alice.runs("balance")
	e.alice.hears("Balance: $60")

	at := e.alice.Position()
	e.alice.runs(named("sethome base"))
	e.alice.hears("Home set to current location")
	e.alice.walk(at.X+4, at.Z)
	e.alice.runs(named("home base"))
	e.alice.hears("Teleporting to base")
	e.alice.arrives(at)
	e.alice.runs("i minecraft:stone 16")
	e.alice.until("her stone", func() bool { return e.alice.carries("minecraft:stone") == 16 })
	e.alice.runs("kit tools")
	e.alice.until("her tools", func() bool { return e.alice.carries("minecraft:stone_pickaxe") == 1 })
	for command, answer := range map[string]string{"heal": "You have been healed", "feed": "Your appetite was sated", "gc": "Current TPS", "whois Bob": "Money: $140", "vanish": "Vanish for Alice: enabled"} {
		e.alice.runs(command)
		e.alice.hears(answer)
	}
	e.alice.runs("vanish")
	e.alice.hears("Vanish for Alice: disabled")
	e.alice.runs(named("msg Bob a secret"))
	e.bob.hears("a secret")
}

func tryChunky(e *evening) {
	e.command("chunky radius 200")
	e.command("chunky start")
	e.expect(regexp.MustCompile(`Task finished for minecraft:overworld\. Processed: \d+ chunks \(100\.00%\)`), startLimit)
}

func tryMiniMOTD(e *evening) {
	s := e.status()
	if motd := string(s.Description); !strings.Contains(motd, "M") || strings.Contains(motd, "A Minecraft Server") || s.Players.Max != 69 {
		e.Errorf("the server list shows %s and %d places", motd, s.Players.Max)
	}
}

func tryChatFormat(e *evening) {
	e.alice.must("chat", e.alice.Chat("in style"))
	e.bob.hears("Alice » in style")
}

func tryPoints(e *evening) {
	e.command("points give Bob 10")
	e.bob.hears("You have received 10 Points")
	e.alice.runs("points look Bob")
	e.alice.hears("Bob has 10 Points")
}

func tryHuskHomes(e *evening) {
	named := func(command string) string { return e.named("huskhomes", command) }
	arrive := func(to geom.Vec3) {
		e.Helper()
		e.bob.hears("Teleportation complete!")
		e.bob.arrives(to)
	}
	at := e.bob.Position()
	e.bob.runs(named("sethome base"))
	e.bob.hears("Successfully set a new home called base")
	e.bob.walk(at.X+4, at.Z)
	e.bob.runs(named("home base"))
	arrive(at)
	e.bob.runs(named("tpa Alice"))
	e.alice.hears("Bob has requested to teleport to you")
	e.alice.runs(named("tpaccept"))
	arrive(e.alice.Position())
	e.alice.runs(named("setspawn"))
	e.alice.hears("Moved the spawn position")
	e.bob.walk(at.X, at.Z+4)
	e.bob.runs(named("spawn"))
	arrive(e.alice.Position())
}

func tryPlan(e *evening) {
	e.command("plan info")
	e.says("Current Database: SQLite (OPEN)")
	e.command("plan ingame Bob")
	e.says("Join Address")
}

func tryTreeFella(e *evening) {
	at := e.bob.feet()
	foot := geom.BlockPos{X: at.X + 2, Y: at.Y, Z: at.Z}
	top := foot
	for ; top.Y < foot.Y+5; top.Y++ {
		e.command(fmt.Sprintf("setblock %d %d %d minecraft:oak_log", top.X, top.Y, top.Z))
	}
	top.Y--
	e.command("minecraft:give Bob minecraft:iron_axe")
	e.bob.until("his axe", func() bool { return e.bob.carries("minecraft:iron_axe") == 1 })
	slot := slices.IndexFunc(e.bob.Slots()[firstHotbar:], func(s layout.Stack) bool {
		return s.Item == int32(e.kit.data.ID("minecraft:item", "minecraft:iron_axe"))
	})
	e.bob.must("hold the axe", e.bob.Hold(slot))
	e.bob.seesBlock(top, "minecraft:oak_log")
	e.bob.Sneak(true)
	defer e.bob.Sneak(false)
	_, err := e.bob.Ping(soon(e.T))
	e.bob.must("sneak", err)
	time.Sleep(100 * time.Millisecond)
	e.bob.must("dig", e.bob.Dig(soon(e.T), foot, geom.West))
	for p := foot; p.Y <= top.Y; p.Y++ {
		e.alice.seesBlock(p, "minecraft:air")
	}
}

func tryXCatch(e *evening) {
	e.command("xcatch test Bob")
	e.alice.hears("Bob")
	e.command("xcatch info")
	e.says("Total X-Ray Flags: 1")
}

func (b bot) arrives(at geom.Vec3) {
	b.t.Helper()
	b.until(fmt.Sprintf("the place %v", at), func() bool { return distance(b.Position(), at) < 0.6 })
	b.must("arrive", b.Ready(soon(b.t)))
}

// TestLostPlugins ends the process of the plugins during play, lets a plugin hang, and loses it once too often.
func TestLostPlugins(t *testing.T) {
	k, jars := gateFolder(t, newest())
	rude := filepath.Join(filepath.Dir(hostProgram()), "..", "testPlugins", "rude.jar")
	if _, err := os.Stat(rude); err != nil {
		t.Skip("the plugin that misbehaves is not built")
	}
	// With the janitor every line of the log waits for the plugins, and none may get lost with them.
	janitor := filepath.Join(filepath.Dir(rude), "janitor.jar")
	dir := k.pluginFolder(t, "gamemode=creative\n", filepath.Join(jars, "luckperms.jar"), rude, janitor)
	e := &evening{running: k.start(t, dir, "GOPHER_WATCHDOG=12s")}
	e.begin()
	built := beneath(e.alice.feet())
	built.X += 2
	at := e.alice.Position()

	lose := func(how func(), complaint string) {
		t.Helper()
		how()
		e.expect(regexp.MustCompile(complaint), startLimit)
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
		e.alice, e.bob = e.join(client.Options{Name: "Alice"}), e.join(client.Options{Name: "Bob"})
		if d := distance(e.alice.Position(), at); d > 1e-3 {
			t.Errorf("Alice comes back %.3f blocks away", d)
		}
		e.alice.seesBlock(built, "minecraft:air")
		e.alice.until("her stone", func() bool { return e.alice.carries("minecraft:stone") == 64 })
		e.alice.runs("lp user Bob info")
		e.alice.hears("vip")
	}
	e.command("lp creategroup vip")
	e.command("lp user Bob parent add vip")
	e.says("bob now inherits permissions from vip")
	e.alice.must("dig", e.alice.Dig(soon(t), built, geom.Up))
	e.alice.must("take stone", e.alice.Give(0, "minecraft:stone", 64))
	_, err := e.alice.Ping(soon(t))
	e.alice.must("ping", err)
	time.Sleep(2 * time.Second) // the database of LuckPerms writes once in a second
	lose(e.endPlugins, `The plugin host is gone\. Saving the world`)
	lose(func() { e.alice.runs("hang") }, `RudePlugin in command has not returned for \d+ seconds\. Ending the plugin host`)

	e.command("collapse")
	e.says("The plugin host was lost 3 times")
	e.wantEnd(server.ExitCrashed)
	e.says("Everything is saved")
}

// javaBelow returns the process of the plugin host of a server with a flat world, or 0.
// endPlugins ends the host of the plugins from outside: its process, or what is in its place in that of the server.
func (r *running) endPlugins() {
	r.Helper()
	if os.Getenv("GOPHER_ROMA") != "" {
		if err := os.WriteFile(filepath.Join(r.cmd.Dir, "end-the-plugins"), nil, 0o644); err != nil {
			r.Fatal(err)
		}
		return
	}
	pid := javaBelow(r.cmd.Process.Pid)
	if pid == 0 {
		r.Fatal("there is no process for the plugins")
	}
	p, err := os.FindProcess(pid)
	if err == nil {
		err = p.Kill()
	}
	if err != nil {
		r.Fatal(err)
	}
}

func javaBelow(pid int) int {
	if all := javasBelow(pid); len(all) > 0 {
		return all[0]
	}
	return 0
}

// TestCrowdWithPlugins takes a minute or the seconds in GOPHER_PERF.
func TestCrowdWithPlugins(t *testing.T) {
	seconds, err := strconv.Atoi(os.Getenv("GOPHER_PERF"))
	if err != nil {
		t.Skip("GOPHER_PERF is not set")
	}
	k, jars := gateFolder(t, newest())
	length := max(time.Duration(seconds)*time.Second, time.Minute)
	var files []string
	for _, p := range gate {
		files = append(files, filepath.Join(jars, p.jar+".jar"))
	}
	r := k.start(t, k.pluginFolder(t, "max-players=200\nview-distance=10\n", files...))
	ctx, cancel := context.WithTimeout(t.Context(), length+5*time.Minute)
	defer cancel()
	over, most := make(chan struct{}), make(chan [2]int)
	go func() {
		var m [2]int
		for {
			for i, pid := range [...]int{r.cmd.Process.Pid, javaBelow(r.cmd.Process.Pid)} {
				m[i] = max(m[i], memoryOf(pid))
			}
			select {
			case <-time.After(5 * time.Second):
			case <-over:
				most <- m
				return
			}
		}
	}()
	const players = 100
	bots := exec.CommandContext(ctx, "go", "run", "../../tools/bots", "-pack", k.pack(), "-addr", r.addr, "-count", strconv.Itoa(players), "-radius", "30",
		"-time", length.String())
	page, err := bots.CombinedOutput()
	t.Logf("%s", page)
	if err != nil {
		t.Error(err)
	}
	left := time.Now() // all of them at once
	for strings.Count(r.output(), " left the game") < players && time.Since(left) < patience {
		time.Sleep(10 * time.Millisecond)
	}
	t.Logf("the last of %d players left after %v", players, time.Since(left).Round(time.Millisecond))
	close(over)
	memory := <-most
	r.command("stop")
	r.wantEnd(exitOK)
	r.quiet()
	t.Logf("largest memory: server %d MiB, plugin host %d MiB", memory[0], memory[1])
	r.checkTicks(15*time.Millisecond, 3) // plugins read and write files on the thread of the server
}
