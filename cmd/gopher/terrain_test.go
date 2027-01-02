package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/anvil"
	"github.com/sirin-interact/gopher/internal/adapter/helper"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

const (
	landRules  = "level-type=normal\nlevel-seed=1234\ngamemode=creative\n"
	landLimit  = 5 * time.Minute // for the first land on a busy machine
	flyHeight  = 280             // above every mountain
	flySpeed   = 20              // blocks per second
	helperWord = "Starting Minecraft's own code"
	diaryName  = "land.txt"
)

// landFolder makes a server folder that can make land, with plugins if there are any. It needs the files of the official server in the cache.
func (k *kit) landFolder(t *testing.T, properties string, plugins ...string) string {
	t.Helper()
	servers, _ := filepath.Glob(filepath.Join(k.cache, "server", k.version+"*"))
	if len(servers) == 0 {
		t.Skip("the cache has no server of this version")
	}
	dir := k.pluginFolder(t, landRules+properties, plugins...)
	for _, from := range servers {
		if err := link(from, filepath.Join(dir, ".gopher", "cache", "server", filepath.Base(from))); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// oneByOne runs a test for every version, but not at the same time, because land takes all processors.
func oneByOne(t *testing.T, test func(*testing.T, *kit)) {
	for _, version := range provision.Versions() {
		t.Run(version, func(t *testing.T) { test(t, endToEnd(t, version)) })
	}
}

func (k *kit) startLand(t *testing.T, dir string, environment ...string) *running {
	t.Helper()
	r := k.launch(t, dir, append(environment, "GOPHER_LAND="+diaryName)...)
	r.expect(ready, landLimit)
	r.addr = place.FindStringSubmatch(r.output())[1]
	return r
}

// fly has a bot cross the land and returns how fast that went.
func (b bot) fly(to geom.Vec3, limit time.Duration) (speed float64) {
	b.t.Helper()
	ctx, cancel := context.WithTimeout(b.t.Context(), limit)
	defer cancel()
	from, start := b.Position(), time.Now()
	b.must(fmt.Sprintf("fly to %.0f %.0f", to.X, to.Z), b.FlyTo(ctx, to, flySpeed))
	return math.Hypot(to.X-from.X, to.Z-from.Z) / time.Since(start).Seconds()
}

func (b bot) above(x, z float64) geom.Vec3 { return geom.Vec3{X: x, Y: flyHeight, Z: z} }

// survey looks at the files of a server that has stopped.
type survey struct {
	t      *testing.T
	dir    string // of the server
	kit    *kit
	level  *store.Level
	info   *port.LevelInfo
	chunks *anvil.Store
}

func (k *kit) survey(t *testing.T, dir string) *survey {
	t.Helper()
	s := &survey{t: t, dir: dir, kit: k, level: store.NewLevel(store.Options{Dir: filepath.Join(dir, "world"), Data: k.data})}
	var err error
	if s.info, err = s.level.Open(t.Context()); err != nil {
		t.Fatal(err)
	}
	arena, err := offheap.New[world.Class, world.Ref](1<<30, nil)
	if err != nil {
		t.Fatal(err)
	}
	states, err := world.NewStates(k.data)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range s.info.Dimensions {
		if err := d.Bind(arena, states); err != nil {
			t.Fatal(err)
		}
	}
	if s.chunks, err = anvil.New(anvil.Options{Data: k.data, Folder: s.level.Folder}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := errors.Join(s.chunks.Close(), arena.Close()); err != nil {
			t.Error(err)
		}
	})
	return s
}

func (s *survey) close() {
	s.t.Helper()
	if err := s.level.Close(); err != nil {
		s.t.Error(err)
	}
}

// column returns a finished chunk, or nil.
func (s *survey) column(d *world.Dimension, p geom.ChunkPos) *world.Column {
	s.t.Helper()
	c, _, err := s.chunks.Load(s.t.Context(), d, p)
	if err != nil {
		s.t.Fatal(err)
	}
	if c != nil && c.Status != world.Full {
		c.Release()
		return nil
	}
	return c
}

// saved lists the chunks in the files of a dimension.
func saved(t *testing.T, folder string) (all []geom.ChunkPos) {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(folder, "region", "r.*.mca"))
	for _, name := range files {
		content, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var x, z int32
		if _, err := fmt.Sscanf(filepath.Base(name), "r.%d.%d.mca", &x, &z); err != nil {
			t.Fatal(err)
		}
		for i := range int32(min(len(content), 4096) / 4) {
			if binary.BigEndian.Uint32(content[4*i:]) != 0 {
				all = append(all, geom.ChunkPos{X: x<<5 + i&31, Z: z<<5 + i>>5})
			}
		}
	}
	return all
}

// reference is another helper that makes the same world without a server.
func (s *survey) reference() *helper.Helper {
	s.t.Helper()
	t, k, own := s.t, s.kit, s.t.TempDir()
	h := helper.New(helper.Options{
		EULAAccepted: true, // on behalf of nobody: only for this test, which starts no server
		Data:         k.data, Dir: filepath.Join(own, "helper"),
		Runtime: func(ctx context.Context) (helper.Runtime, error) {
			files, err := provision.New(provision.Options{ServerDir: own, CacheDir: k.cache, Offline: true})
			if err != nil {
				return helper.Runtime{}, err
			}
			java, err := provision.FindJava(ctx, "")
			if err != nil {
				return helper.Runtime{}, err
			}
			jars, err := files.ServerJars(ctx, k.version)
			return helper.Runtime{Java: java.Path, Major: java.Major, ClassPath: jars}, err
		},
	})
	t.Cleanup(func() {
		if err := h.Close(); err != nil {
			t.Error(err)
		}
	})
	settings, err := s.level.Saved(nil, genSettings)
	if err == nil {
		folder := func(dim key.Key) string {
			return filepath.Join(own, "world", strings.ReplaceAll(string(dim), ":", "_"))
		}
		err = h.Open(helper.World{Dir: filepath.Join(own, "world"), Folder: folder, Settings: settings, Level: s.info.Raw})
	}
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// likeness is what a comparison of many chunks has found.
type likeness struct {
	chunks, same int
	blocks       int // that differ
	biomes       int // that differ
	springs      int // fluids that had room to flow
	flowing      int // and those that did
}

func (l likeness) String() string {
	return fmt.Sprintf("%d of %d chunks are the same, %d blocks and %d biomes differ, %d of %d springs flow", l.same, l.chunks, l.blocks, l.biomes, l.flowing, l.springs)
}

// isTheSameLand allows for trees and ores: they depend on the order in which threads get to neighbours, so that two worlds that Minecraft makes
// of the same seed differ in 0.2 % of their blocks when it makes the chunks in another order. What flows and falls while players are near comes on top of that.
func (l likeness) isTheSameLand() bool {
	return l.chunks > 0 && l.biomes == 0 && l.blocks <= l.chunks*world.Volume/25
}

const marks = "PostProcessing" // where chunks say what the game has to do when all around them are there

// diary lists the chunks of a dimension in the order in which a server that was started with landVariable has asked for them.
func (s *survey) diary(d *world.Dimension, most int) (all []geom.ChunkPos) {
	s.t.Helper()
	text, err := os.ReadFile(filepath.Join(s.dir, diaryName))
	if err != nil {
		s.t.Fatal(err)
	}
	for line := range strings.Lines(string(text)) {
		var name string
		var p geom.ChunkPos
		if _, err := fmt.Sscan(line, &name, &p.X, &p.Z); err != nil {
			s.t.Fatal(err)
		}
		if name == string(d.Key) && !slices.Contains(all, p) && len(all) < most {
			all = append(all, p)
		}
	}
	return all
}

// compare makes the first chunks of a dimension once more, in the same order, and looks at those that the server has saved.
func (s *survey) compare(d *world.Dimension, most int) (l likeness) {
	s.t.Helper()
	h, all := s.reference(), s.diary(d, most)
	var mu sync.Mutex
	var jobs sync.WaitGroup
	room := make(chan struct{}, h.Parallel())
	for _, p := range all {
		room <- struct{}{}
		jobs.Go(func() {
			defer func() { <-room }()
			want, _, err := h.Generate(s.t.Context(), d, p)
			if err != nil {
				s.t.Errorf("reference of %v: %v", p, err)
				return
			}
			defer want.Release()
			got := s.column(d, p)
			if got == nil {
				return // the server has stopped before
			}
			defer got.Release()
			blocks, biomes := differences(want, got)
			springs, flowing := s.springs(want, got)
			mu.Lock()
			defer mu.Unlock()
			if l.chunks++; blocks+biomes == 0 {
				l.same++
			}
			l.blocks, l.biomes = l.blocks+blocks, l.biomes+biomes
			l.springs, l.flowing = l.springs+springs, l.flowing+flowing
		})
	}
	jobs.Wait()
	return l
}

func differences(want, got *world.Column) (blocks, biomes int) {
	for i := 1; i <= int(want.Dim.Sections); i++ {
		for cell := range world.Volume {
			if want.StateAt(i, cell) != got.StateAt(i, cell) {
				blocks++
			}
		}
	}
	for y := want.Dim.MinY; y < want.Dim.MinY+want.Dim.Height(); y += 4 {
		for i := range int32(16) {
			if x, z := want.Pos.X<<4|i&3<<2, want.Pos.Z<<4|i>>2<<2; want.Biome(x, y, z) != got.Biome(x, y, z) {
				biomes++
			}
		}
	}
	return blocks, biomes
}

func springsOf(c *world.Column) (all []geom.BlockPos) {
	sections, _ := c.Extra.List(marks)
	if sections == nil {
		return nil
	}
	for i, v := range sections.Items {
		list, _ := v.(*nbt.List)
		for n := range list.Len() {
			at := list.Items[n].(int16)
			all = append(all, geom.BlockPos{X: c.Pos.X<<4 | int32(at&15), Y: c.Dim.MinY + int32(i)<<4 + int32(at>>4&15), Z: c.Pos.Z<<4 | int32(at>>8&15)})
		}
	}
	return all
}

// springs counts the marked fluids that had air beside or below them, and those that have got into it. In chunks at the edge of the land they
// still wait.
func (s *survey) springs(want, got *world.Column) (all, flowing int) {
	d := s.kit.data
	if got.Extra.Has(marks) {
		return 0, 0
	}
	wet := func(c *world.Column, p geom.BlockPos) bool {
		return d.Fluids[d.States[c.Get(p.X, p.Y, p.Z)].Fluid].Amount > 0
	}
	for _, p := range springsOf(want) {
		if !wet(want, p) || !wet(got, p) {
			continue
		}
		open, reached := false, false
		for _, by := range []geom.BlockPos{{X: 1}, {X: -1}, {Z: 1}, {Z: -1}, {Y: -1}} {
			at := geom.BlockPos{X: p.X + by.X, Y: p.Y + by.Y, Z: p.Z + by.Z}
			if at.Chunk() != want.Pos || at.Y < want.Dim.MinY || want.Get(at.X, at.Y, at.Z) != 0 {
				continue
			}
			open, reached = true, reached || wet(got, at)
		}
		if open {
			all++
		}
		if reached {
			flowing++
		}
	}
	return all, flowing
}

// TestNewLand makes a world, has a bot cross it, and compares it with what Minecraft's own code makes alone. Then the server starts again.
func TestNewLand(t *testing.T) { oneByOne(t, testNewLand) }

func testNewLand(t *testing.T, k *kit) {
	dir := k.landFolder(t, "simulation-distance=3\n")
	r := k.startLand(t, dir)
	r.command("gamerule random_tick_speed 0")
	r.command("gamerule spawn_mobs false")
	alice := r.join(client.Options{Name: "Alice", View: 6})
	start := alice.feet()
	if s, ok := alice.Block(beneath(start)); !ok || len(k.data.Shapes[k.data.States[s].Collision]) == 0 {
		t.Errorf("Alice stands at %v on %s", start, k.data.BlockOf(s).Key)
	}
	speed := alice.fly(alice.above(float64(start.X)+600, float64(start.Z)), landLimit)
	alice.settles()
	ground := geom.BlockPos{X: alice.feet().X, Y: 70, Z: alice.feet().Z}
	seen, _ := alice.Block(ground)
	r.stop()
	r.checkTicks(50*time.Millisecond, 20)
	if n := strings.Count(r.output(), helperWord); n != 1 {
		t.Errorf("the helper is announced %d times", n)
	}

	s := k.survey(t, dir)
	like := s.compare(s.info.Dimensions[0], 400)
	t.Logf("%d chunks at %.1f blocks/s: %v", len(saved(t, s.level.Folder(overworld))), speed, like)
	if !like.isTheSameLand() {
		t.Error("this is other land than that of Minecraft")
	}
	if like.springs == 0 || like.flowing < like.springs*9/10 {
		t.Error("springs do not flow")
	}
	force(t, s)
	s.close()

	r = k.start(t, dir, "GOPHER_LAND="+diaryName)
	alice = r.join(client.Options{Name: "Alice", View: 6})
	if now := alice.feet(); now.X != ground.X || now.Z != ground.Z {
		t.Errorf("Alice is at %v instead of %v", now, ground)
	}
	alice.settles()
	if again, _ := alice.Block(ground); again != seen {
		t.Errorf("Alice sees another block at %v", ground)
	}
	k.waitForForced(r, dir)
	r.stop()
	s = k.survey(t, dir)
	defer s.close()
	for _, d := range s.info.Dimensions[1:] {
		like := s.compare(d, 100)
		t.Logf("%s: %v", d.Key, like)
		if !like.isTheSameLand() {
			t.Errorf("%s is other land than that of Minecraft", d.Key)
		}
	}
}

// TestTypesOfLand starts a world of every type that the game offers, in the oldest and the newest version.
func TestTypesOfLand(t *testing.T) {
	for _, version := range []string{provision.Versions()[0], newest()} {
		for kind, below := range map[string]string{
			"flat": "minecraft:grass_block", "large_biomes": "", "amplified": "", "single_biome_surface": "", "debug_all_block_states": "minecraft:barrier",
		} {
			t.Run(version+"/"+kind, func(t *testing.T) { testTypeOfLand(t, endToEnd(t, version), kind, below) })
		}
	}
}

func testTypeOfLand(t *testing.T, k *kit, kind, below string) {
	dir := k.landFolder(t, "")
	properties := filepath.Join(dir, "server.properties")
	text, err := os.ReadFile(properties)
	if err == nil {
		err = os.WriteFile(properties, []byte(strings.Replace(string(text), "level-type=normal", "level-type="+kind, 1)), 0o644)
	}
	if err != nil {
		t.Fatal(err)
	}
	r := k.startLand(t, dir)
	alice := r.join(client.Options{Name: "Alice", View: 6})
	alice.settles()
	if s, ok := alice.Block(beneath(alice.feet())); !ok || below != "" && string(k.data.BlockOf(s).Key) != below {
		t.Errorf("Alice stands at %v on %s", alice.feet(), k.data.BlockOf(s).Key)
	}
	r.stop()
	if !strings.Contains(r.output(), helperWord) {
		t.Error("somebody else has made this land")
	}
}

// forced is a chunk of the nether and the end that stays loaded.
var forced = geom.ChunkPos{X: 3, Z: -2}

func force(t *testing.T, s *survey) {
	t.Helper()
	ticket := nbt.NewCompound().Put("type", "minecraft:forced").Put("level", int32(31)).Put("chunk_pos", []int32{forced.X, forced.Z}).Put("ticks_left", int64(0))
	for _, d := range s.info.Dimensions[1:] {
		if err := s.level.PutSaved(d, "minecraft:chunk_tickets", nbt.NewCompound().Put("tickets", nbt.NewList(nbt.CompoundKind, ticket))); err != nil {
			t.Fatal(err)
		}
	}
}

// waitForForced saves until the files of the nether and the end have the forced chunk.
func (k *kit) waitForForced(r *running, dir string) {
	r.Helper()
	l := store.NewLevel(store.Options{Dir: filepath.Join(dir, "world"), Data: k.data})
	for end := time.Now().Add(landLimit); ; time.Sleep(time.Second) {
		r.command("save-all flush")
		r.says("Saved the game")
		if slices.Contains(saved(r.T, l.Folder(nether)), forced) && slices.Contains(saved(r.T, l.Folder(theEnd)), forced) {
			return
		}
		if time.Now().After(end) {
			r.Fatal("the nether or the end is still empty")
		}
	}
}

// brokenJava makes something that looks like Java 25 but ends at once.
func brokenJava(t *testing.T) string {
	t.Helper()
	home := filepath.Join(t.TempDir(), "java")
	source := filepath.Join(home, "main.go")
	path := filepath.Join(home, "bin", "java")
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	err := errors.Join(os.MkdirAll(home, 0o755), os.WriteFile(filepath.Join(home, "release"), []byte("JAVA_VERSION=\"25.0.2\"\n"), 0o644),
		os.WriteFile(source, []byte("package main\n\nimport \"os\"\n\nfunc main() { println(\"There is not enough memory\"); os.Exit(1) }\n"), 0o644))
	if err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("go", "build", "-o", path, source).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return path
}

// settles waits for all chunks around a bot, which may have to be made first.
func (b bot) settles() {
	b.t.Helper()
	ctx, cancel := context.WithTimeout(b.t.Context(), landLimit)
	defer cancel()
	b.must("see everything", b.Settle(ctx))
}

// TestLandWaits: without a Java that works there is no new land, but what exists can be played, and the operator reads one line about it.
func TestLandWaits(t *testing.T) {
	k := *endToEnd(t, newest())
	good := k.args
	dir := k.landFolder(t, "")
	broken := brokenJava(t)
	k.args = append(slices.Clone(good), "--java", broken)
	r := k.launch(t, dir)
	r.wantEnd(exitFailed)
	if out := r.output(); !strings.Contains(out, "There is not enough memory") || strings.Contains(out, "Done (") {
		t.Error("a new world needs land to stand on, and the operator a reason")
	}

	k.args = good
	r = k.startLand(t, dir)
	alice := r.join(client.Options{Name: "Alice", View: 6})
	home := alice.Position()
	alice.settles()
	r.stop()

	k.args = append(slices.Clone(good), "--java", broken)
	r = k.start(t, dir)
	alice = r.join(client.Options{Name: "Alice", View: 6})
	alice.must("see the land around her", alice.Settle(soon(t)))
	alice.fly(alice.above(home.X+30, home.Z), patience)
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	if err := alice.FlyTo(ctx, alice.above(home.X+600, home.Z), flySpeed); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Alice crosses land that nobody has made: %v", err)
	}
	if gone := alice.Position().X - home.X; gone < 50 || gone > 200 {
		t.Errorf("Alice comes %.0f blocks far", gone)
	}
	alice.fly(alice.above(home.X, home.Z), patience)
	alice.must("chat", alice.Chat("back again"))
	alice.hears("back again")
	r.command("stop")
	r.wantEnd(exitOK)
	complaints := regexp.MustCompile(`(?m)^.* (WARN|ERROR)\]: .*(land|Java|memory|code).*$`).FindAllString(r.output(), -1)
	if len(complaints) != 1 || !strings.Contains(complaints[0], "New land and land from older versions has to wait") || !strings.Contains(complaints[0], "There is not enough memory") {
		t.Errorf("the operator reads %q", complaints)
	}

	k.args = good
	r = k.start(t, dir)
	alice = r.join(client.Options{Name: "Alice", View: 6})
	alice.fly(alice.above(home.X+300, home.Z), landLimit)
	r.stop()
}

// TestKilledHelper ends Minecraft's own code while players need it.
func TestKilledHelper(t *testing.T) {
	k := endToEnd(t, newest())
	r := k.startLand(t, k.landFolder(t, ""))
	alice := r.join(client.Options{Name: "Alice", View: 6})
	home := alice.Position()
	for i := range 2 {
		alice.fly(alice.above(home.X, home.Z+float64(200*i+100)), landLimit)
		all := javasBelow(r.cmd.Process.Pid)
		if len(all) != 1 {
			t.Fatalf("%d helpers", len(all))
		}
		p, err := os.FindProcess(all[0])
		if err == nil {
			err = p.Kill()
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	alice.fly(alice.above(home.X, home.Z+700), landLimit)
	alice.settles()
	r.stop()
	if n := strings.Count(r.output(), "ended unexpectedly"); n != 2 {
		t.Errorf("%d remarks", n)
	}
}

// TestHelperComesWithPlayers starts Minecraft's own code when somebody joins, but only if the last run of the server has needed it for land.
func TestHelperComesWithPlayers(t *testing.T) {
	k := endToEnd(t, newest())
	dir := k.landFolder(t, "view-distance=10\n")
	r := k.startLand(t, dir)
	alice := r.join(client.Options{Name: "Alice", View: 10})
	alice.settles()
	r.stop()
	for i, comes := range []bool{true, false} {
		r := k.start(t, dir)
		if all := javasBelow(r.cmd.Process.Pid); len(all) != 0 {
			t.Errorf("there are %d helpers before anybody has joined", len(all))
		}
		alice := r.join(client.Options{Name: "Alice", View: 4}) // a stop leaves the land at the edge for later, which she must not need now
		alice.settles()
		came := len(javasBelow(r.cmd.Process.Pid)) > 0
		for end := time.Now().Add(5 * time.Second); !came && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			came = len(javasBelow(r.cmd.Process.Pid)) > 0
		}
		if came != comes {
			t.Errorf("in start %d after new land, there is a helper: %v", i+1, came)
		}
		r.stop()
	}
}

// TestStopInFlight stops the server while land is made. What was begun has to be there again, or trees would be cut at the edge.
func TestStopInFlight(t *testing.T) {
	k := endToEnd(t, newest())
	dir := k.landFolder(t, "")
	r := k.startLand(t, dir)
	alice := r.join(client.Options{Name: "Alice", View: 6})
	home := alice.Position()
	r.command("gamerule random_tick_speed 0")
	gone := make(chan error, 1)
	go func() { gone <- alice.FlyTo(t.Context(), alice.above(home.X+500, home.Z), flySpeed) }()
	time.Sleep(10 * time.Second)
	begun := time.Now()
	r.stop()
	t.Logf("the server stops in %v", time.Since(begun).Round(time.Millisecond))
	if err := <-gone; !errors.As(err, new(*client.Kicked)) {
		t.Errorf("Alice ends with %v", err)
	}
	inTheWorld := func() {
		t.Helper()
		if left, _ := filepath.Glob(filepath.Join(dir, helperDir, "terrain-*", "terrain", "dimensions", "minecraft", "overworld", "region", "*")); len(left) > 0 {
			t.Errorf("another server would not find the begun land in %v", left)
		}
	}
	inTheWorld()

	r = k.startLand(t, dir)
	alice = r.join(client.Options{Name: "Alice", View: 6})
	alice.fly(alice.above(home.X+500, home.Z), landLimit)
	alice.settles()
	r.stop()
	inTheWorld()
	s := k.survey(t, dir)
	defer s.close()
	like := s.compare(s.info.Dimensions[0], 400)
	t.Log(like)
	if !like.isTheSameLand() {
		t.Error("this is other land than that of Minecraft")
	}
}

// TestPluginsReadTheLand has one plugin look into every world while it starts, and another one make land in the nether and the end.
func TestPluginsReadTheLand(t *testing.T) {
	k, jars := gateFolder(t, newest())
	worlds := filepath.Join(jars, "multiverse-core.jar")
	if _, err := os.Stat(worlds); err != nil {
		t.Skip("GOPHER_PLUGINS has no multiverse-core.jar")
	}
	r := k.startLand(t, k.landFolder(t, "", worlds, filepath.Join(jars, "chunky.jar")))
	r.command("mv list")
	r.says("world_nether - NETHER")
	r.says("world_the_end - THE_END")
	for _, name := range []string{"the_nether", "the_end"} {
		r.command("chunky world minecraft:" + name)
		r.says("World changed to")
		r.command("chunky radius 60")
		r.command("chunky start")
		r.expect(regexp.MustCompile(`Task finished for minecraft:`+name+`\. Processed: \d+ chunks \(100\.00%\)`), landLimit)
	}
	r.command("stop")
	r.wantEnd(exitOK)
	r.quiet()
}

// oldWorlds returns the region files <version>/r.X.Z.mca below GOPHER_OLD_WORLDS.
func oldWorlds(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(os.Getenv("GOPHER_OLD_WORLDS"), "*", "r.*.mca"))
	if err != nil || len(files) == 0 {
		t.Skip("GOPHER_OLD_WORLDS is not set")
	}
	return files
}

// TestOldLand has a bot cross chunks of older versions, which are upgraded on the way.
func TestOldLand(t *testing.T) {
	files := oldWorlds(t)
	oneByOne(t, func(t *testing.T, k *kit) {
		for _, file := range files {
			t.Run(filepath.Base(filepath.Dir(file)), func(t *testing.T) { testOldLand(t, k, file) })
		}
	})
}

func testOldLand(t *testing.T, k *kit, file string) {
	dir := k.landFolder(t, "")
	old := k.settle(t, dir, file)
	if len(old) == 0 {
		t.Skip("no chunk of this file was finished")
	}
	r := k.startLand(t, dir)
	alice := r.join(client.Options{Name: "Alice", View: 6})
	last := old[len(old)-1].at
	r.command(fmt.Sprintf("minecraft:execute at Alice run tp Alice ~ %d ~", flyHeight)) // she may have come below a tree
	alice.until("the sky", func() bool { return alice.Position().Y > flyHeight/2 })
	speed := alice.fly(alice.above(float64(last.X*16+8), float64(last.Z*16+8)), landLimit)
	alice.settles()
	r.stop()
	r.checkTicks(50*time.Millisecond, 20)

	s := k.survey(t, dir)
	defer s.close()
	upgraded, lost := 0, 0
	for _, o := range old {
		p := o.at
		c := s.column(s.info.Dimensions[0], p)
		if c == nil {
			continue // nobody has come near it
		}
		upgraded++
		if o.solid && isVoid(c) {
			lost++
		}
		c.Release()
	}
	t.Logf("%d of %d old chunks are saved in their new form after a flight at %.1f blocks/s", upgraded, len(old), speed)
	if upgraded < len(old)/2 || lost > 0 { // some are far away from the way of Alice
		t.Errorf("%d chunks were upgraded, %d of them have lost their blocks", upgraded, lost)
	}
}

func isVoid(c *world.Column) bool {
	for i := range int32(256) {
		if c.Height(world.WorldSurface, i&15, i>>4) > c.Dim.MinY {
			return false
		}
	}
	return true
}

// settle makes a world of this version around a region file of an older one, and returns the finished chunks of that file from corner to
// corner. The conversion of the other files of a world is not part of this test.
func (k *kit) settle(t *testing.T, dir, file string) []oldChunk {
	t.Helper()
	l := store.NewLevel(store.Options{Dir: filepath.Join(dir, "world"), Data: k.data, New: &store.NewWorld{Seed: 1234, GameType: 1, Structures: true}})
	info, err := l.Open(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(file)
	region := filepath.Join(l.Folder(overworld), "region")
	if err = errors.Join(err, os.MkdirAll(region, 0o755), os.WriteFile(filepath.Join(region, filepath.Base(file)), content, 0o644)); err != nil {
		t.Fatal(err)
	}
	old := finishedIn(t, file)
	if len(old) > 0 {
		first := old[0].at
		info.Spawn = geom.BlockPos{X: first.X<<4 + 8, Y: 200, Z: first.Z<<4 + 8}
	}
	info.Raw.PutBool("initialized", true)
	if err := errors.Join(l.Save(info), l.Close()); err != nil {
		t.Fatal(err)
	}
	return old
}

type oldChunk struct {
	at    geom.ChunkPos
	solid bool // there are blocks in it
}

// finishedIn lists the chunks of a file that players of the older version have seen.
func finishedIn(t *testing.T, file string) (all []oldChunk) {
	t.Helper()
	copied := filepath.Join(t.TempDir(), "region", filepath.Base(file))
	content, err := os.ReadFile(file)
	if err = errors.Join(err, os.MkdirAll(filepath.Dir(copied), 0o755), os.WriteFile(copied, content, 0o644)); err != nil {
		t.Fatal(err)
	}
	reader := &statusReader{}
	d := endToEnd(t, newest()).data
	chunks, err := anvil.New(anvil.Options{Data: d, Folder: func(key.Key) string { return filepath.Dir(filepath.Dir(copied)) }, Upgrader: reader})
	if err != nil {
		t.Fatal(err)
	}
	defer chunks.Close()
	for _, p := range saved(t, filepath.Dir(filepath.Dir(copied))) {
		reader.finished, reader.solid = false, false
		_, _, _ = chunks.Load(t.Context(), &world.Dimension{Key: overworld}, p) // the reader stops it
		if reader.finished {
			all = append(all, oldChunk{p, reader.solid})
		}
	}
	return all
}

// statusReader is an upgrader that only looks at a chunk.
type statusReader struct {
	port.Upgrader
	finished, solid bool
}

func (s *statusReader) Chunk(_ context.Context, _ key.Key, _ int32, data []byte) ([]byte, error) {
	_, c, err := nbt.Decode(data)
	if err != nil {
		return nil, err
	}
	if inner, ok := c.Compound("Level"); ok {
		c = inner
	}
	for _, name := range []string{"sections", "Sections"} {
		sections, _ := c.List(name)
		for i := range sections.Len() {
			section, _ := sections.Items[i].(*nbt.Compound)
			s.solid = s.solid || section.Has("Blocks") || section.Has("BlockStates") || section.Has("block_states")
		}
	}
	status, named := c.String("Status")
	populated, _ := c.Bool("TerrainPopulated") // up to 1.12
	s.finished = named && slices.Contains([]string{"full", "minecraft:full", "postprocessed", "fullchunk"}, status) || !named && populated
	return nil, errors.New("this is all")
}

// TestLongFlight has bots fly apart for the seconds in GOPHER_PERF and logs what that costs.
func TestLongFlight(t *testing.T) {
	seconds, err := strconv.Atoi(os.Getenv("GOPHER_PERF"))
	if err != nil {
		t.Skip("GOPHER_PERF is not set")
	}
	oneByOne(t, func(t *testing.T, k *kit) { testLongFlight(t, k, time.Duration(seconds)*time.Second) })
}

func testLongFlight(t *testing.T, k *kit, length time.Duration) {
	const players = 2
	dir := k.landFolder(t, "view-distance=10\nsimulation-distance=5\n")
	r := k.startLand(t, dir)
	folder := store.NewLevel(store.Options{Dir: filepath.Join(dir, "world"), Data: k.data}).Folder(overworld)
	var bots []bot
	for i := range players {
		bots = append(bots, r.join(client.Options{Name: fmt.Sprint("Pilot", i), View: 10}))
	}
	for _, b := range bots {
		b.settles()
	}
	r.command("save-all flush")
	r.says("Saved the game")
	before := len(saved(t, folder))

	over := make(chan struct{})
	memory := watchMemory(r.cmd.Process.Pid, over)
	speeds := make([]float64, players)
	var flights sync.WaitGroup
	begun := time.Now()
	for i, b := range bots {
		way := 2 * math.Pi * float64(i) / players
		from, far := b.Position(), flySpeed*length.Seconds()
		flights.Go(func() {
			ctx, cancel := context.WithTimeout(t.Context(), 2*length+time.Minute)
			defer cancel()
			if err := b.FlyTo(ctx, b.above(from.X+far*math.Cos(way), from.Z+far*math.Sin(way)), flySpeed); err != nil {
				t.Errorf("%s: %v", b.Name(), err)
			}
			speeds[i] = far / time.Since(begun).Seconds()
		})
	}
	flights.Wait()
	took := time.Since(begun)
	for _, b := range bots {
		b.settles()
	}
	close(over)
	most := <-memory
	r.command("save-all flush")
	r.says("Saved the game")
	made := len(saved(t, folder)) - before // the stop adds chunks that are only begun
	r.stop()
	t.Logf("%d bots flew %v at %.1f blocks/s. %d new chunks, %.0f chunks/s. Largest memory: server %d MiB, helper %d MiB", players,
		took.Round(time.Second), speeds, made, float64(made)/took.Seconds(), most[0], most[1])
	r.checkTicks(50*time.Millisecond, 20)
}

// watchMemory returns the largest memory of a server and of its largest Java when over is closed.
func watchMemory(pid int, over <-chan struct{}) <-chan [2]int {
	result := make(chan [2]int, 1)
	go func() {
		var most [2]int
		for {
			most[0] = max(most[0], memoryOf(pid))
			for _, java := range javasBelow(pid) {
				most[1] = max(most[1], memoryOf(java))
			}
			select {
			case <-time.After(2 * time.Second):
			case <-over:
				result <- most
				return
			}
		}
	}()
	return result
}

// TestLandOfGuests has Multiverse make worlds with Minecraft's own land beside the level, throw them away and make them again.
func TestLandOfGuests(t *testing.T) {
	jar := filepath.Join(os.Getenv("GOPHER_PLUGINS"), "multiverse-core.jar")
	if _, err := os.Stat(jar); err != nil || hostProgram() == "" {
		t.Skip("there is no Multiverse or no plugin host")
	}
	for _, version := range []string{provision.Versions()[0], newest()} {
		t.Run(version, func(t *testing.T) { testLandOfGuests(t, endToEnd(t, version), jar) })
	}
}

func testLandOfGuests(t *testing.T, k *kit, jar string) {
	run := *k
	k = &run
	k.args = hostOptions
	dir := k.landFolder(t, "simulation-distance=3\n", jar)
	r := k.startLand(t, dir)
	alice := r.join(client.Options{Name: "Alice", View: 3})
	r.command("op Alice")
	r.says("Made Alice a server operator")
	visit := func(world string) (ground geom.BlockPos, kind string) {
		t.Helper()
		alice.runs("mv tp " + world)
		alice.until(world, func() bool { return alice.World() == "minecraft:"+world })
		ctx, cancel := context.WithTimeout(t.Context(), landLimit)
		defer cancel()
		alice.must("arrive in "+world, alice.Settle(ctx))
		ground = beneath(alice.feet())
		s, ok := alice.Block(ground)
		if !ok || len(k.data.Shapes[k.data.States[s].Collision]) == 0 {
			t.Errorf("in %s Alice stands at %v on %s", world, ground, k.data.BlockOf(s).Key)
		}
		return ground, string(k.data.BlockOf(s).Key)
	}
	home := func() {
		t.Helper()
		alice.runs("mv tp world")
		alice.until("the level", func() bool { return alice.World() == string(overworld) })
		alice.must("arrive", alice.Ready(soon(t)))
	}
	create := func(world, kind string) {
		t.Helper()
		r.command("mv create " + world + " " + kind + " -s 77")
		r.expect(regexp.MustCompile(`World '`+world+`' created!`), landLimit)
	}
	places := map[string]geom.BlockPos{}
	for world, kind := range map[string]string{"hills": "normal", "fire": "nether", "islands": "the_end"} {
		create(world, kind)
		at, on := visit(world)
		t.Logf("%s begins at %v on %s", world, at, on)
		places[world] = at
	}
	home()
	for world := range places {
		r.command("mv unload " + world)
		r.says("World '" + world + "' unloaded!")
		r.command("mv load " + world)
		r.expect(regexp.MustCompile(`World '`+world+`' loaded!`), landLimit)
	}
	if at, _ := visit("hills"); at != places["hills"] {
		t.Errorf("the hills begin at %v after they were loaded again, not at %v", at, places["hills"])
	}
	home()
	r.command("mv delete hills")
	r.command(regexp.MustCompile(`mv confirm \d+`).FindString(r.expect(regexp.MustCompile(`Run /mv confirm \d+ to continue`), patience)))
	r.says("World 'hills' deleted!")
	create("hills", "normal")
	if at, _ := visit("hills"); at != places["hills"] {
		t.Errorf("the new hills begin at %v, not at %v", at, places["hills"])
	}
	home()
	r.stop()
	for line := range strings.Lines(r.output()) {
		if strings.Contains(line, " ERROR]") || strings.Contains(line, "cannot make land") || strings.Contains(line, "is in the air") {
			t.Errorf("the server said %s", line)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(dir, helperDir, "worlds", "*", "place")); len(left) != len(places) {
		t.Errorf("begun chunks are kept for %v", left)
	}
}
