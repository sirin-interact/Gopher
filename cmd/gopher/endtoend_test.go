package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/anvil"
	"github.com/sirin-interact/gopher/internal/adapter/migrate"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/proc"
	"github.com/sirin-interact/gopher/internal/platform/race"
	"github.com/sirin-interact/gopher/tools/bots/capture"
	"github.com/sirin-interact/gopher/tools/bots/client"
	"github.com/sirin-interact/gopher/tools/bots/session"
)

const (
	patience   = 90 * time.Second // a process for new land takes half a minute to start on a busy machine
	startLimit = 3 * time.Minute  // some have to convert a world or download libraries
	testRules  = "server-ip=127.0.0.1\nserver-port=0\nwhite-list=false\nonline-mode=false\nview-distance=6\nsimulation-distance=5\nspawn-protection=0\n"
	flatRules  = "level-type=flat\ngenerate-structures=false\n" // unless a test wants other land
)

// kit is what the end-to-end tests of a version share: the real executable, the data of the version and a client.
type kit struct {
	version string
	program string
	cache   string // .gopher/cache with the prepared version
	data    *registry.Data
	game    *client.Game
	args    []string        // of every server
	apart   func(*exec.Cmd) // sets up the process of a server
}

var prepared struct {
	program func() (string, error)
	dir     string // of the program and the versions, removed at the end
	kits    map[string]func() (*kit, error)
}

func init() {
	prepared.program = sync.OnceValues(buildProgram)
	prepared.kits = map[string]func() (*kit, error){}
	for _, version := range provision.Versions() {
		prepared.kits[version] = sync.OnceValues(func() (*kit, error) { return prepareKit(version) })
	}
}

// endToEnd needs GOPHER_CACHE, a .gopher/cache folder with the prepared version. Without it, the version is prepared
// from <version>/server.jar below GOPHER_MOJANG, which takes Java 25.
func endToEnd(t *testing.T, version string) *kit {
	t.Helper()
	if os.Getenv("GOPHER_MOJANG") == "" && os.Getenv("GOPHER_CACHE") == "" {
		t.Skip("neither GOPHER_MOJANG nor GOPHER_CACHE is set")
	}
	k, err := prepared.kits[version]()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// eachVersion runs a test for every version at the same time.
func eachVersion(t *testing.T, test func(*testing.T, *kit)) {
	for _, version := range provision.Versions() {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			test(t, endToEnd(t, version))
		})
	}
}

func prepareKit(version string) (*kit, error) {
	k := &kit{version: version, cache: os.Getenv("GOPHER_CACHE"), apart: apart}
	var err error
	if k.program, err = prepared.program(); err != nil {
		return nil, err
	}
	if k.cache == "" {
		if err := k.provision(filepath.Join(prepared.dir, version), filepath.Join(os.Getenv("GOPHER_MOJANG"), version)); err != nil {
			return nil, err
		}
	}
	return k, k.load()
}

// buildProgram makes the server, and with the program of the plugin host one that runs plugins. With go test -race it looks for
// races as well.
func buildProgram() (program string, err error) {
	if prepared.dir, err = os.MkdirTemp("", "gopher-endtoend"); err != nil {
		return "", err
	}
	program = filepath.Join(prepared.dir, "gopher")
	if runtime.GOOS == "windows" {
		program += ".exe"
	}
	args, tags := []string{"build"}, "endtoend"
	if race.Enabled {
		args, tags = append(args, "-race"), tags+",arenaheap"
	}
	if jar := hostProgram(); jar != "" {
		here, err := os.Getwd()
		if err != nil {
			return "", err
		}
		overlay, err := json.Marshal(map[string]any{"Replace": map[string]string{filepath.Join(here, "gopher-host.jar"): jar}})
		if err == nil {
			err = os.WriteFile(program+".json", overlay, 0o644)
		}
		if err != nil {
			return "", err
		}
		args, tags = append(args, "-overlay", program+".json"), tags+",release"
	}
	if out, err := exec.Command("go", append(args, "-tags", tags, "-o", program, ".")...).CombinedOutput(); err != nil {
		return "", fmt.Errorf("build: %w\n%s", err, out)
	}
	return program, nil
}

// copyDownloads puts the files that Mojang published for a version where a server looks for them.
func copyDownloads(dir, from, version string) error {
	if err := os.MkdirAll(filepath.Join(dir, "cache"), 0o755); err != nil {
		return err
	}
	for name, suffix := range map[string]string{"server.jar": ".jar", "server_mappings.txt": "_mappings.txt"} {
		content, err := os.ReadFile(filepath.Join(from, name))
		if os.IsNotExist(err) && suffix != ".jar" {
			continue
		}
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, "cache", "mojang_"+version+suffix), content, 0o644)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// hostProgram returns the jar that the Gradle task :host:jar has built, or nothing. GOPHER_HOST_JAR names another one.
func hostProgram() string {
	path := cmp.Or(os.Getenv("GOPHER_HOST_JAR"), filepath.Join("..", "..", "bridge", "host", "build", "libs", "gopher-host.jar"))
	path, err := filepath.Abs(path)
	if err == nil {
		_, err = os.Stat(path)
	}
	if err != nil {
		return ""
	}
	return path
}

func (k *kit) provision(dir, downloads string) error {
	k.cache = filepath.Join(dir, ".gopher", "cache")
	if err := copyDownloads(dir, downloads, k.version); err != nil {
		return err
	}
	for range 2 {
		prepare := exec.Command(k.program, "provision", "--offline", k.version)
		prepare.Dir = dir
		if out, err := prepare.CombinedOutput(); err != nil || !strings.HasSuffix(string(out), " INFO]: The data of Minecraft "+k.version+" is ready\n") {
			return fmt.Errorf("provision: %w\n%s", err, out)
		}
	}
	return nil
}

func (k *kit) pack() string {
	packs, _ := filepath.Glob(filepath.Join(k.cache, "packs", k.version+"-*.gvp"))
	if len(packs) == 0 {
		return ""
	}
	return packs[0]
}

func (k *kit) load() (err error) {
	pack := k.pack()
	if k.data, err = versionpack.Load(versionpack.Options{Pack: pack, Bundle: pack + "d"}); err != nil {
		return fmt.Errorf("data of %s in %s: %w", k.version, k.cache, err)
	}
	k.game, err = client.NewGame(k.data)
	return err
}

// copyPack prepares the version in a server folder.
func (k *kit) copyPack(t *testing.T, dir string) {
	t.Helper()
	packs := filepath.Join(dir, ".gopher", "cache", "packs")
	if err := os.MkdirAll(packs, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "d", "d.sha256"} {
		content, err := os.ReadFile(k.pack() + suffix)
		if err == nil {
			err = os.WriteFile(filepath.Join(packs, filepath.Base(k.pack())+suffix), content, 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// folder makes a server folder that needs nothing from outside.
func (k *kit) folder(t *testing.T, properties string) string {
	t.Helper()
	dir := t.TempDir()
	k.copyPack(t, dir)
	k.share(t, dir, "libraries")
	if !strings.Contains(properties, "level-type=") {
		properties += flatRules
	}
	if err := os.WriteFile(filepath.Join(dir, "server.properties"), []byte(testRules+properties), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// share gives a server folder a part of the cache, if there is one.
func (k *kit) share(t *testing.T, dir, part string) {
	t.Helper()
	if err := link(filepath.Join(k.cache, part), filepath.Join(dir, ".gopher", "cache", part)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
}

// link gives a folder the files of another one. They are big, so it copies them only where links are not possible.
func link(from, to string) error {
	return filepath.WalkDir(from, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		target := filepath.Join(to, name)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if err := os.Link(path, target); err == nil || errors.Is(err, fs.ErrExist) {
			return nil // writing to a link would change the files of everybody else
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, content, 0o644)
	})
}

// running is a server process.
type running struct {
	*testing.T
	kit   *kit
	cmd   *exec.Cmd
	input io.WriteCloser
	addr  string
	ended chan struct{}
	*transcript
}

// transcript is what a server has said.
type transcript struct {
	mu   sync.Mutex
	said bytes.Buffer
	more chan struct{} // closed with every output
	read int           // how much earlier calls of expect have passed
}

func (r *transcript) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.said.Write(p)
	close(r.more)
	r.more = make(chan struct{})
	return len(p), nil
}

func (r *transcript) output() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.said.String()
}

var (
	ready = regexp.MustCompile(`(?m)^\[\d\d:\d\d:\d\d INFO\]: Done \(\d+\.\d{3}s\)! For help, type "help"$`)
	place = regexp.MustCompile(`(?m)^\[\d\d:\d\d:\d\d INFO\]: Players can connect to (\S+)$`)
)

func (k *kit) start(t *testing.T, dir string, environment ...string) *running {
	t.Helper()
	r := k.launch(t, dir, environment...)
	r.expect(ready, startLimit)
	r.addr = place.FindStringSubmatch(r.output())[1]
	return r
}

// launch does not wait until the server is ready. The version is only given when the world does not decide for it.
func (k *kit) launch(t *testing.T, dir string, environment ...string) *running {
	t.Helper()
	cmd := exec.Command(k.program, append([]string{"nogui"}, k.args...)...)
	if saved, _, err := migrate.SavedBy(filepath.Join(dir, "world")); err != nil || saved != k.version {
		cmd.Args = append(cmd.Args, "--minecraft", k.version)
	}
	cmd.Dir, cmd.Env = dir, append(os.Environ(), environment...)
	return k.run(t, cmd)
}

func (k *kit) run(t *testing.T, cmd *exec.Cmd) *running {
	t.Helper()
	r := &running{T: t, kit: k, cmd: cmd, ended: make(chan struct{}), transcript: &transcript{more: make(chan struct{})}}
	r.cmd.Stdout, r.cmd.Stderr = r, r
	k.apart(r.cmd)
	var err error
	if r.input, err = r.cmd.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	if err := r.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = r.cmd.Wait()
		close(r.ended)
	}()
	t.Cleanup(func() {
		_ = r.cmd.Process.Kill()
		<-r.ended
		if strings.Contains(r.output(), "WARNING: DATA RACE") {
			t.Error("the server has a data race")
		}
		if t.Failed() {
			t.Logf("the server said:\n%s", r.output())
		}
	})
	return r
}

// expect waits for a line that no earlier call has passed.
func (r *running) expect(line *regexp.Regexp, limit time.Duration) string {
	r.Helper()
	timeout := time.After(limit)
	for {
		r.mu.Lock()
		at := line.FindIndex(r.said.Bytes()[r.read:])
		var found string
		if at != nil {
			found = string(r.said.Bytes()[r.read+at[0] : r.read+at[1]])
			r.read += at[1]
		}
		more := r.more
		r.mu.Unlock()
		if at != nil {
			return found
		}
		select {
		case <-more:
		case <-r.ended:
			r.Fatalf("the server ended before it said %s", line)
		case <-timeout:
			r.Fatalf("the server did not say %s", line)
		}
	}
}

func (r *running) says(text string) string {
	r.Helper()
	return r.expect(regexp.MustCompile(`(?m)^.*`+regexp.QuoteMeta(text)+`.*$`), patience)
}

func (r *running) command(line string) {
	r.Helper()
	if _, err := io.WriteString(r.input, line+"\n"); err != nil {
		r.Fatal(err)
	}
}

// loads waits for a chunk that something holds.
func (r *running) loads(x, z int, limit time.Duration) {
	r.Helper()
	answer := regexp.MustCompile(`Test (passed|failed)`)
	for end := time.Now().Add(limit); ; time.Sleep(100 * time.Millisecond) {
		r.command(fmt.Sprintf("minecraft:execute if loaded %d 64 %d", x, z))
		if r.expect(answer, patience) == "Test passed" {
			return
		}
		if time.Now().After(end) {
			r.Fatalf("the chunk with block %d %d does not come", x, z)
		}
	}
}

// wantEnd waits for the end of the process.
func (r *running) wantEnd(code int) {
	r.Helper()
	select {
	case <-r.ended:
	case <-time.After(startLimit):
		r.Fatal("the server does not end")
	}
	if got := r.cmd.ProcessState.ExitCode(); got != code {
		r.Errorf("exit code %d, want %d", got, code)
	}
}

func (r *running) stop() {
	r.Helper()
	r.command("stop")
	r.wantEnd(exitOK)
	r.clean()
}

// clean looks for trouble that nobody else would notice.
func (r *running) clean() {
	r.Helper()
	for line := range strings.Lines(r.output()) {
		if strings.Contains(line, " ERROR]: ") || strings.Contains(line, "Exception") || strings.Contains(line, "moved wrongly") {
			r.Errorf("the server said %s", line)
		}
	}
}

// bot is a client that ends the test when something goes wrong.
type bot struct {
	*client.Bot
	t *testing.T
	k *kit
}

func (r *running) dial(o client.Options) (*client.Bot, error) {
	conn, err := net.Dial("tcp", r.addr)
	if err != nil {
		return nil, err
	}
	o.Host = r.addr
	ctx, cancel := context.WithTimeout(r.Context(), patience)
	defer cancel()
	return r.kit.game.Join(ctx, conn, o)
}

func (r *running) join(o client.Options) bot {
	r.Helper()
	b, err := r.dial(o)
	if err != nil {
		r.Fatalf("%s cannot join: %v", o.Name, err)
	}
	r.Cleanup(func() {
		if err := b.Err(); err != nil && r.Failed() {
			r.Logf("%s was gone: %v", o.Name, err)
		}
		b.Close()
	})
	return bot{b, r.T, r.kit}
}

func soon(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(t.Context(), patience)
	t.Cleanup(cancel)
	return ctx
}

func (b bot) must(what string, err error) {
	b.t.Helper()
	if err != nil {
		b.t.Fatalf("%s cannot %s: %v", b.Name(), what, err)
	}
}

func (b bot) until(what string, ok func() bool) {
	b.t.Helper()
	b.within(patience, what, ok)
}

func (b bot) within(limit time.Duration, what string, ok func() bool) {
	b.t.Helper()
	for end := time.Now().Add(limit); !ok(); time.Sleep(20 * time.Millisecond) {
		if err := b.Err(); err != nil || time.Now().After(end) {
			b.t.Fatalf("%s does not see %s: %v", b.Name(), what, err)
		}
	}
}

func (b bot) hears(text string) {
	b.t.Helper()
	var others []string
	_, err := b.Hear(soon(b.t), func(m client.Message) bool {
		others = append(others, m.Text)
		return strings.Contains(m.Text, text)
	})
	b.must(fmt.Sprintf("hear %s among %q", text, others), err)
}

func (b bot) runs(line string) {
	b.t.Helper()
	b.must("run "+line, b.Command(line))
}

func (b bot) walk(x, z float64) {
	b.t.Helper()
	b.must("walk", b.WalkTo(soon(b.t), x, z))
}

func (b bot) feet() geom.BlockPos {
	p := b.Position()
	return p.Block()
}

func (b bot) block(p geom.BlockPos) key.Key {
	s, ok := b.Block(p)
	if !ok {
		return ""
	}
	return b.k.data.BlockOf(s).Key
}

func (b bot) seesBlock(p geom.BlockPos, name key.Key) {
	b.t.Helper()
	b.until(fmt.Sprintf("%s at %v", name, p), func() bool { return b.block(p) == name })
}

func (b bot) seesPlayer(at geom.Vec3) {
	b.t.Helper()
	b.until(fmt.Sprintf("a player at %v", at), func() bool {
		return slices.ContainsFunc(b.Entities(), func(e client.Entity) bool { return e.Type == "minecraft:player" && distance(e.Pos, at) < 0.1 })
	})
}

func distance(a, b geom.Vec3) float64 { return math.Hypot(math.Hypot(a.X-b.X, a.Y-b.Y), a.Z-b.Z) }

// carries counts an item in the inventory.
func (b bot) carries(name key.Key) (count int32) {
	id := int32(b.k.data.ID("minecraft:item", name))
	for _, s := range b.Slots() {
		if s.Count > 0 && s.Item == id {
			count += s.Count
		}
	}
	return count
}

// collects walks to what lies around until the bot has enough.
func (b bot) collects(name key.Key, count int32) {
	b.t.Helper()
	// Bots stop a little early, so the goal is behind the middle of the block. Only there they fall into a hole.
	behind := func(item, bot float64) float64 {
		middle := math.Floor(item) + 0.5
		return middle + min(max(middle-bot, -0.25), 0.25)
	}
	const far = 24 // blocks, what died farther away is no concern of the bot
	b.until(fmt.Sprintf("%d of %s", count, name), func() bool {
		all, at := b.Entities(), b.Position()
		if i := slices.IndexFunc(all, func(e client.Entity) bool { return e.Type == "minecraft:item" && distance(e.Pos, at) < far }); i >= 0 {
			b.walk(behind(all[i].Pos.X, at.X), behind(all[i].Pos.Z, at.Z))
		}
		return b.carries(name) == count
	})
}

const (
	firstMain   = 9 // slots of the window every player has
	firstHotbar = 36
)

func beneath(p geom.BlockPos) geom.BlockPos { return geom.BlockPos{X: p.X, Y: p.Y - 1, Z: p.Z} }

// TestPlay is an evening on a new server.
func TestPlay(t *testing.T) { eachVersion(t, testPlay) }

func testPlay(t *testing.T, k *kit) {
	dir := k.folder(t, "")
	r := k.start(t, dir)

	if s := r.status(); s.Version.Protocol != k.data.Version.Protocol || !strings.HasSuffix(s.Version.Name, " "+k.version) {
		t.Errorf("the list of servers shows %+v", s)
	}

	recording := filepath.Join(t.TempDir(), "alice.capture")
	tape, err := capture.Create(recording, k.data.Version.Protocol)
	if err != nil {
		t.Fatal(err)
	}
	closeTape := sync.OnceValue(tape.Close)
	t.Cleanup(func() { closeTape() })
	arms := newArms(k)
	alice, bob := r.join(client.Options{Name: "Alice", Record: tape.Record}), r.join(client.Options{Name: "Bob", Record: arms.record})
	r.says("Alice joined the game")
	r.command("gamerule random_tick_speed 0") // or grass grows over the dirt that Alice places
	alice.seesPlayer(bob.Position())
	home := alice.feet()
	away := int32(1) // from Bob, who would pick up what Alice digs
	if bob.feet().X > home.X {
		away = -1
	}
	site := func() { alice.walk(float64(home.X+3*away)+0.5, float64(home.Z)+0.5) }
	site()
	bob.seesPlayer(alice.Position())

	alice.must("chat", alice.Chat("Good evening"))
	bob.hears("Good evening")
	r.says("<Alice> Good evening")

	first := geom.BlockPos{X: home.X + 5*away, Y: home.Y - 1, Z: home.Z}
	second := geom.BlockPos{X: first.X, Y: first.Y, Z: first.Z + 1}
	if got := alice.block(first); got != "minecraft:grass_block" {
		t.Fatalf("Alice stands on %q", got)
	}
	for _, p := range []geom.BlockPos{first, second} {
		alice.must("dig", alice.Dig(soon(t), p, geom.Up))
		bob.seesBlock(p, "minecraft:air")
	}
	alice.collects("minecraft:dirt", 2)
	site()
	swings := arms.seen.Load()
	_, err = alice.Place(soon(t), beneath(first), geom.Up)
	alice.must("place", err)
	bob.seesBlock(first, "minecraft:dirt")
	bob.until("the arm of Alice", func() bool { return arms.seen.Load() > swings })
	for _, b := range []bot{alice, bob} {
		_, err = b.Ping(soon(t))
		b.must("ping", err)
	}
	if n := arms.seen.Load() - swings; n != 1 {
		t.Errorf("Bob sees the arm of Alice swing %d times while she places a block", n)
	}

	const pouch = firstMain + 4
	alice.must("take", alice.Click(firstHotbar, 0, client.Pickup))
	alice.must("put", alice.Click(pouch, 0, client.Pickup))
	_, err = alice.Ping(soon(t))
	alice.must("ping", err)
	dirt := int32(k.data.ID("minecraft:item", "minecraft:dirt"))
	if s := alice.Slots()[pouch]; s.Item != dirt || s.Count != 1 {
		t.Errorf("Alice put %+v into her inventory", s)
	}

	t.Run("commands", func(t *testing.T) { testCommands(t, r, alice, bob) })

	r.command("minecraft:kill @e[type=minecraft:item]") // or she may pick up what Bob has lost
	alice.until("no items", func() bool { return len(alice.near("minecraft:item")) == 0 })
	at, belongings := alice.Position(), alice.Slots()
	alice.Close()
	r.says("Alice left the game")
	bob.until("nobody", func() bool {
		return !slices.ContainsFunc(bob.Entities(), func(e client.Entity) bool { return e.Type == "minecraft:player" })
	})
	alice = r.join(client.Options{Name: "Alice"})
	same := func() {
		t.Helper()
		if d := distance(alice.Position(), at); d > 1e-3 {
			t.Errorf("Alice comes back %.3f blocks away", d)
		}
		alice.until("what she had", func() bool { return slices.Equal(alice.Slots(), belongings) })
		alice.seesBlock(first, "minecraft:dirt")
		alice.seesBlock(second, "minecraft:air")
	}
	same()
	r.stop()
	r.says("Everything is saved")
	k.checkFolders(t, dir)
	if err := bob.Err(); !errors.As(err, new(*client.Kicked)) {
		t.Errorf("Bob lost the connection with %v", err)
	}

	r = k.start(t, dir)
	alice = r.join(client.Options{Name: "Alice"})
	same()
	noon := "time query time"
	if k.version == "1.21.11" {
		noon = "time query daytime"
	}
	r.command(noon) // when testCommands has stopped the clocks
	r.expect(regexp.MustCompile(`\b60\d\d\b`), patience)
	r.command("gamerule advance_time")
	r.expect(regexp.MustCompile(`advance_time.*false`), patience)
	r.stop()

	if err := closeTape(); err != nil {
		t.Fatal(err)
	}
	k.showToGame(t, recording)
}

type status struct {
	Description json.RawMessage
	Players     struct {
		Max, Online int
		Sample      []struct{ Name string }
	}
	Version struct {
		Name     string
		Protocol int32
	}
	EnforcesSecureChat bool
}

// status asks for what players see before they join.
func (r *running) status() (s status) {
	r.Helper()
	conn, err := net.Dial("tcp", r.addr)
	if err != nil {
		r.Fatal(err)
	}
	defer conn.Close()
	const wantStatus = 1
	var hello wire.Writer
	hello.VarInt(0)
	hello.VarInt(r.kit.data.Version.Protocol)
	hello.String("localhost")
	hello.U16(25565)
	hello.VarInt(wantStatus)
	frames, err := frame.NewEncoder(1)
	if err != nil {
		r.Fatal(err)
	}
	for _, packet := range [][]byte{hello.B, {0}} {
		b, err := frames.Append(nil, packet, -1)
		if err == nil {
			_, err = conn.Write(b)
		}
		if err != nil {
			r.Fatal(err)
		}
	}
	answer, err := frame.NewReader(conn, frame.MaxPacket).Next()
	if err != nil {
		r.Fatal(err)
	}
	reader := wire.NewReader(answer)
	reader.VarInt()
	if err := json.Unmarshal([]byte(reader.String(wire.MaxString)), &s); err != nil {
		r.Error(err)
	}
	return s
}

// checkFolders wants the files where Paper has them in this version.
func (k *kit) checkFolders(t *testing.T, dir string) {
	t.Helper()
	nether, end := "world/dimensions/minecraft/the_nether", "world/dimensions/minecraft/the_end"
	want := []string{"world/dimensions/minecraft/overworld/region/*.mca", "world/dimensions/minecraft/overworld/data/minecraft/game_rules.dat", "world/players/data/*.dat",
		nether + "/data/paper/metadata.dat", end + "/data/paper/metadata.dat"}
	if k.version == "1.21.11" {
		want = []string{"world/region/*.mca", "world/playerdata/*.dat", "world/uid.dat", "world_nether/level.dat", "world_nether/uid.dat", "world_the_end/level.dat"}
	}
	for _, name := range append(want, "world/level.dat") {
		if found, err := filepath.Glob(filepath.Join(dir, filepath.FromSlash(name))); err != nil || len(found) == 0 {
			t.Errorf("no file %s, %v", name, err)
		}
	}
	if saved, _, err := migrate.SavedBy(filepath.Join(dir, "world")); err != nil || saved != k.version {
		t.Errorf("the world says that Minecraft %s saved it, %v", saved, err)
	}
}

// arms counts how often a bot sees somebody swing an arm.
type arms struct {
	packets []string
	swing   string
	seen    atomic.Int32
}

func newArms(k *kit) *arms {
	a := &arms{packets: k.data.Packets["play.clientbound"], swing: "swing_animation"}
	if !slices.Contains(a.packets, a.swing) {
		a.swing = "animate"
	}
	return a
}

func (a *arms) record(state string, clientbound bool, packet []byte) {
	if clientbound && state == "play" && a.packets[wire.NewReader(packet).VarInt()] == a.swing {
		a.seen.Add(1)
	}
}

// showToGame lets Mojang's own classes read a recorded session, when the jars are there that the tests of conformance need.
func (k *kit) showToGame(t *testing.T, recording string, environment ...string) {
	t.Helper()
	jars, clients := os.Getenv("GOPHER_MOJANG"), os.Getenv("GOPHER_CLIENTS")
	if jars == "" || clients == "" {
		return
	}
	arguments := []string{"run", "../../conformance", "-version", k.version, "-server", filepath.Join(jars, k.version, "server.jar"),
		"-client", filepath.Join(clients, "client-"+k.version+".jar"), "-cache", os.Getenv("GOPHER_CONFORMANCE_CACHE")}
	if mappings := filepath.Join(jars, k.version, "server_mappings.txt"); k.version == "1.21.11" {
		arguments = append(arguments, "-mappings", mappings)
	}
	command := exec.CommandContext(t.Context(), "go", append(arguments, recording)...)
	command.Env = append(command.Environ(), environment...)
	page, err := command.CombinedOutput()
	if t.Logf("%s", page); err != nil {
		t.Errorf("the game does not read what a bot and the server said: %v", err)
	}
}

func testCommands(t *testing.T, r *running, alice, bob bot) {
	r.command("list")
	r.says("There are 2 of a max of 20 players online: Alice, Bob")
	words, err := alice.Complete(soon(t), "/gamem")
	alice.must("complete", err)
	if len(words) != 0 {
		t.Errorf("Alice may use %q", words)
	}
	r.command("/op Alice")
	r.says("Made Alice a server operator")
	alice.until("the commands of operators", func() bool {
		words, err := alice.Complete(soon(t), "/gamem")
		return err == nil && slices.Contains(words, "gamemode")
	})
	alice.runs("gamemode creative")
	alice.until("creative mode", alice.Creative)
	alice.runs("time set noon")
	alice.hears("commands.time.set")
	alice.runs("gamerule advance_time false")
	alice.hears("commands.gamerule.set")
	above := alice.feet()
	above.Y += 5
	alice.runs(fmt.Sprintf("setblock %d %d %d minecraft:stone", above.X, above.Y, above.Z))
	bob.seesBlock(above, "minecraft:stone")
	before := alice.Position()
	alice.runs("tp Alice 40.5 ~ 40.5")
	alice.until("another place", func() bool { return distance(alice.Position(), geom.Vec3{X: 40.5, Y: before.Y, Z: 40.5}) < 0.01 })
	alice.must("arrive", alice.Ready(soon(t)))
	alice.runs(fmt.Sprintf("tp Alice %f ~ %f", before.X, before.Z))
	alice.until("the old place", func() bool { return distance(alice.Position(), before) < 0.01 })
	alice.runs("give Bob minecraft:cobblestone 70")
	bob.until("cobblestone", func() bool { return bob.carries("minecraft:cobblestone") == 70 })
	alice.must("whisper", alice.SignedCommand("tell Bob", "a secret"))
	bob.hears("a secret")
	r.command("say to everybody")
	bob.hears("chat.type.announcement")
	r.says("[Server] to everybody")
	alice.runs("weather rain")
	alice.hears("commands.weather.set.rain")
	alice.runs("summon minecraft:cow ~2 ~ ~2")
	bob.until("a cow", func() bool {
		return slices.ContainsFunc(bob.Entities(), func(e client.Entity) bool { return e.Type == "minecraft:cow" })
	})
	lives := bob.Stats().Spawns
	r.command("kill Bob")
	r.says("Killed Bob")
	bob.must("come back to life", waitForDeath(t, bob, lives))
	alice.runs("gamemode survival")
	alice.until("survival mode", func() bool { return !alice.Creative() })
	for _, item := range oddItems {
		name, _, _ := strings.Cut(item, "[")
		r.command("give Alice minecraft:" + item)
		alice.until(item, func() bool { return alice.carries(key.MC(name)) == 1 })
	}
}

// oddItems have components that not all versions write in the same way.
var oddItems = []string{
	`bundle[bundle_contents=[{id:"minecraft:stone",count:1},{id:"minecraft:dirt",count:3}]]`,
	`shulker_box[container=[{slot:0,item:{id:"minecraft:stone",count:1}},{slot:5,item:{id:"minecraft:diamond_sword",count:1,components:{damage:3}}}]]`,
	`crossbow[charged_projectiles=[{id:"minecraft:arrow",count:1}]]`,
	`goat_horn[instrument="minecraft:ponder_goat_horn"]`,
	`diamond_chestplate[trim={material:"minecraft:gold",pattern:"minecraft:coast"},enchantments={protection:4}]`,
	`cooked_beef[consumable={consume_seconds:2,sound:"minecraft:entity.generic.eat",on_consume_effects:[{type:"minecraft:teleport_randomly"}]}]`,
	`netherite_helmet[equippable={slot:head,equip_sound:"minecraft:item.armor.equip_iron"},damage_resistant={types:"#minecraft:is_explosion"}]`,
	`music_disc_13[jukebox_playable="minecraft:cat",tooltip_display={hide_tooltip:true}]`,
	`potion[potion_contents={potion:"minecraft:swiftness",custom_color:255}]`,
	`written_book[written_book_content={title:"Tales",author:"Alice",pages:["one","two"]}]`,
	`player_head[profile={name:"Bob"}]`,
	`firework_rocket[fireworks={flight_duration:2,explosions:[{shape:star,colors:[I;255],has_trail:true}]}]`,
}

// waitForDeath waits until the bot, which has come into the world a number of times, stands in it once more.
func waitForDeath(t *testing.T, b bot, lives int64) error {
	for end := time.Now().Add(patience); b.Stats().Spawns == lives; time.Sleep(20 * time.Millisecond) {
		if b.Err() != nil || time.Now().After(end) {
			return errors.Join(errors.New("it did not die"), b.Err())
		}
	}
	return b.Ready(soon(t))
}

// TestKilledServer ends the process without a warning and wants everything back that was saved.
func TestKilledServer(t *testing.T) { eachVersion(t, testKilledServer) }

func testKilledServer(t *testing.T, k *kit) {
	dir := k.folder(t, "gamemode=creative\n")
	var built []geom.BlockPos
	for round := range 3 {
		r := k.start(t, dir)
		alice := r.join(client.Options{Name: "Alice"})
		for _, p := range built {
			alice.seesBlock(p, "minecraft:stone")
		}
		if len(built) > 0 && alice.carries("minecraft:stone") == 0 {
			t.Error("Alice lost what she held")
		}
		alice.must("take stone", alice.Give(0, "minecraft:stone", 64))
		alice.must("hold it", alice.Hold(0))
		on := beneath(alice.feet())
		on.X, on.Z = on.X+int32(round), on.Z+2
		_, err := alice.Place(soon(t), on, geom.Up)
		alice.must("place", err)
		on.Y++
		built = append(built, on)
		r.command("save-all flush")
		r.says("Saved the game")
		alice.must("take dirt", alice.Give(1, "minecraft:dirt", 64)) // somewhere in the next save
		time.Sleep(time.Duration(round*37) * time.Millisecond)
		if err := r.cmd.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		<-r.ended
		r.clean()
	}
	r := k.start(t, dir)
	r.stop()
}

// TestCrash wants everything back after a panic on the tick goroutine and on one of its workers.
func TestCrash(t *testing.T) {
	k := endToEnd(t, newest())
	for _, where := range []string{"tick", "worker"} {
		t.Run(where, func(t *testing.T) {
			dir := k.folder(t, "gamemode=creative\n")
			script, came := withComeback(t, dir)
			spigot := fmt.Appendf(nil, "settings:\n  restart-script: %s\n  restart-on-crash: %v\n", script, where == "tick")
			if err := os.WriteFile(filepath.Join(dir, "spigot.yml"), spigot, 0o644); err != nil {
				t.Fatal(err)
			}
			r := k.start(t, dir, "GOPHER_CRASH="+where)
			alice := r.join(client.Options{Name: "Alice"})
			gone := beneath(alice.feet())
			gone.X += 2
			alice.must("dig", alice.Dig(soon(t), gone, geom.Up))
			alice.must("take stone", alice.Give(0, "minecraft:stone", 64))
			_, err := alice.Ping(soon(t))
			alice.must("ping", err)
			if err := os.WriteFile(filepath.Join(dir, "crash"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			r.wantEnd(server.ExitCrashed)
			r.says("The server has crashed in crashing: ")
			if where == "tick" && proc.TakesAllAlong() {
				r.says("it would end together with this service or container")
			} else if where == "tick" && !came() || where != "tick" && strings.Contains(r.output(), "Started ") {
				t.Error("the script for a restart does not follow the settings")
			}
			if n := strings.Count(r.output(), " ERROR]: "); n != 2 {
				t.Errorf("%d errors instead of the crash and its report", n)
			}
			if reports, _ := filepath.Glob(filepath.Join(dir, ".gopher", "crash", "*.txt")); len(reports) != 1 {
				t.Errorf("%d crash reports", len(reports))
			}
			if err := alice.Err(); !errors.As(err, new(*client.Kicked)) {
				t.Errorf("Alice lost the connection with %v", err)
			}
			if err := os.Remove(filepath.Join(dir, "crash")); err != nil {
				t.Fatal(err)
			}
			r = k.start(t, dir)
			alice = r.join(client.Options{Name: "Alice"})
			alice.seesBlock(gone, "minecraft:air")
			alice.until("her stone", func() bool { return alice.carries("minecraft:stone") == 64 })
			r.stop()
		})
	}
}

func TestSignals(t *testing.T) {
	k := endToEnd(t, newest())
	for _, name := range signalNames {
		t.Run(name, func(t *testing.T) {
			dir := k.folder(t, "gamemode=creative\n")
			r := k.start(t, dir)
			alice := r.join(client.Options{Name: "Alice"})
			gone := beneath(alice.feet())
			gone.X += 2
			alice.must("dig", alice.Dig(soon(t), gone, geom.Up))
			if err := send(r.cmd.Process, name); err != nil {
				t.Skipf("cannot send %s here: %v", name, err)
			}
			r.wantEnd(exitOK)
			r.says("Everything is saved")
			r.clean()
			r = k.start(t, dir)
			r.join(client.Options{Name: "Alice"}).seesBlock(gone, "minecraft:air")
			r.stop()
		})
	}
}

func TestOnlineMode(t *testing.T) { eachVersion(t, testOnlineMode) }

func testOnlineMode(t *testing.T, k *kit) {
	service, err := session.Start("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	r := k.start(t, k.folder(t, "online-mode=true\n"), "GOPHER_SESSION_SERVICE="+service.URL())
	alice := r.join(client.Options{Name: "Alice", Account: service.Account("Alice")})
	bob := r.join(client.Options{Name: "Bob", Account: service.Account("Bob")})
	alice.seesPlayer(bob.Position())
	alice.must("chat", alice.Chat("signed and sealed"))
	bob.hears("signed and sealed")
	if _, err := r.dial(client.Options{Name: "Eve", Account: &client.Account{Join: func(context.Context, string) error { return nil }}}); !errors.As(err, new(*client.Kicked)) {
		t.Errorf("Eve has no account and ended with %v", err)
	}
	r.stop()
}

// TestStopWhilePreparing types stop while Java still reads the version. It needs GOPHER_MOJANG.
func TestStopWhilePreparing(t *testing.T) {
	k := endToEnd(t, newest())
	jars := os.Getenv("GOPHER_MOJANG")
	if jars == "" {
		t.Skip("GOPHER_MOJANG is not set")
	}
	dir := t.TempDir()
	if err := copyDownloads(dir, filepath.Join(jars, k.version), k.version); err != nil {
		t.Fatal(err)
	}
	r := k.launch(t, dir)
	r.says("Reading game data")
	r.command("help")
	r.stop()
	if strings.Contains(r.output(), "Done (") || strings.Contains(r.output(), "could not start") {
		t.Error("the server went on")
	}
}

// TestPluginsKeepTheServerClosed: a build that cannot run plugins must not open without those that protect it.
func TestPluginsKeepTheServerClosed(t *testing.T) {
	k := endToEnd(t, newest())
	dir := k.folder(t, "")
	if err := os.Mkdir(filepath.Join(dir, "plugins"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugins", "guard.jar"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(t.TempDir(), "plain.exe")
	if out, err := exec.Command("go", "build", "-tags", "endtoend", "-o", plain, ".").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	cmd := exec.Command(plain)
	cmd.Dir = dir
	out, err := cmd.Output()
	if cmd.ProcessState.ExitCode() != exitFailed || !strings.Contains(string(out), "has no plugin host") {
		t.Errorf("got %v and %s", err, out)
	}
}

// TestExistingWorld opens a world that Minecraft's own code has written. It needs world/<version> below GOPHER_REFERENCE.
func TestExistingWorld(t *testing.T) { oneByOne(t, testExistingWorld) }

func testExistingWorld(t *testing.T, k *kit) {
	dir, saved := k.existing(t, false)
	r := k.startLand(t, dir)
	alice := r.join(client.Options{Name: "Alice"})
	at := alice.feet()
	kinds, changed := map[key.Key]bool{}, 0
	for p, state := range saved {
		if got, ok := alice.Block(p); !ok || got != state {
			changed++
		}
		kinds[k.data.BlockOf(state).Key] = true
	}
	if len(kinds) < 10 || changed > len(saved)/100 {
		t.Errorf("Alice sees other blocks in %d of %d places with %d kinds", changed, len(saved), len(kinds))
	}
	r.stop()
	r = k.startLand(t, dir)
	r.join(client.Options{Name: "Alice"}).seesPlace(at)
	r.stop()
}

func (b bot) seesPlace(p geom.BlockPos) {
	b.t.Helper()
	if b.feet() != p {
		b.t.Errorf("%s is at %v instead of %v", b.Name(), b.feet(), p)
	}
}

// repair puts the spawn where the few chunks of the reference world are, and writes the height maps anew that its maker spoiled.
// It returns the blocks in the chunk of the spawn.
func repair(t *testing.T, k *kit, dir string, spawn geom.BlockPos) map[geom.BlockPos]registry.State {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	l := store.NewLevel(store.Options{Dir: dir, Data: k.data})
	info, err := l.Open(t.Context())
	must(err)
	info.Spawn = spawn
	arena, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	must(err)
	defer arena.Close()
	states, err := world.NewStates(k.data)
	must(err)
	chunks, err := anvil.New(anvil.Options{Data: k.data, Folder: l.Folder})
	must(err)
	d := info.Dimensions[0]
	must(d.Bind(arena, states))
	var images []*world.Image
	saved := map[geom.BlockPos]registry.State{}
	for x := int32(-2); x <= 3; x++ {
		for z := int32(-2); z <= 3; z++ {
			c, mobs, err := chunks.Load(t.Context(), d, geom.ChunkPos{X: x, Z: z})
			must(err)
			if c.Status == world.Full {
				c.BuildHeights()
				images = append(images, chunks.Freeze(c, mobs))
			}
			for y := d.MinY; c.Pos == spawn.Chunk() && y < d.MinY+d.Height(); y++ {
				for cell := range int32(256) {
					at := geom.BlockPos{X: c.Pos.X<<4 | cell&15, Y: y, Z: c.Pos.Z<<4 | cell>>4}
					saved[at] = c.Get(at.X, at.Y, at.Z)
				}
			}
			c.Release()
		}
	}
	must(errors.Join(chunks.Save(t.Context(), images), chunks.Close(), l.Save(info), l.Close()))
	return saved
}

// TestCrowd takes a minute or the seconds in GOPHER_PERF for each version.
func TestCrowd(t *testing.T) {
	seconds, err := strconv.Atoi(os.Getenv("GOPHER_PERF"))
	if err != nil {
		t.Skip("GOPHER_PERF is not set")
	}
	length := max(time.Duration(seconds)*time.Second, time.Minute)
	for _, version := range provision.Versions() {
		players := 50
		if version == newest() {
			players = 100
		}
		t.Run(version, func(t *testing.T) { testCrowd(t, endToEnd(t, version), players, length) })
	}
}

func testCrowd(t *testing.T, k *kit, players int, length time.Duration) {
	dir := k.folder(t, "max-players=200\nview-distance=10\n")
	r := k.start(t, dir)
	recording := filepath.Join(t.TempDir(), "first.capture")
	ctx, cancel := context.WithTimeout(t.Context(), length+5*time.Minute)
	defer cancel()
	bots := exec.CommandContext(ctx, "go", "run", "../../tools/bots", "-pack", k.pack(), "-addr", r.addr,
		"-count", strconv.Itoa(players), "-radius", "30", "-time", length.String(), "-record", recording)
	page, err := bots.CombinedOutput()
	t.Logf("%s", page)
	if err != nil {
		t.Error(err)
	}
	r.stop()
	r.checkTicks(15*time.Millisecond, 0)
	k.showToGame(t, recording)
}

// checkTicks wants no more than so many ticks over 50 ms in a report. It compares the 99th percentile with a limit unless there are
// too few ticks for one, as in the report at the end.
func (r *running) checkTicks(limit time.Duration, most int) {
	r.Helper()
	measured := regexp.MustCompile(`Measured (\d+) ticks: p50 (\S+), p99 (\S+), max (\S+), over 50 ms (\d+)\..*`)
	for _, m := range measured.FindAllStringSubmatch(r.output(), -1) {
		r.Log(m[0])
		p99, err := time.ParseDuration(m[3])
		ticks, _ := strconv.Atoi(m[1])
		if late, _ := strconv.Atoi(m[5]); err != nil || p99 > limit && ticks >= 1000 || late > most {
			r.Errorf("too slow: p99 %v, %d ticks over 50 ms, %v", p99, late, err)
		}
	}
}
