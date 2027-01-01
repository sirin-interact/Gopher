package helper

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/anvil"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

var _ anvil.EntityUpgrader = (*Helper)(nil)

// number reads a setting of the slow tests.
func number(tb testing.TB, name string, otherwise int) int {
	tb.Helper()
	text := os.Getenv(name)
	if text == "" {
		return otherwise
	}
	n, err := strconv.Atoi(text)
	must(tb, err)
	return n
}

// area is a part of a dimension that the game alone makes.
type area struct {
	dir    string // that blank has made
	dim    key.Key
	places []geom.ChunkPos
}

// blank makes a folder in which the game alone can make land.
func (e edition) blank(tb testing.TB) string {
	tb.Helper()
	dir := tb.TempDir()
	settings, _ := e.settings(tb, filepath.Join(tb.TempDir(), "world"))
	structures, _ := settings.Get("generate_structures")
	writeCompound(tb, filepath.Join(dir, "settings.nbt"), settings.Put("generate_features", structures))
	packs := nbt.NewCompound().Put("Enabled", nbt.NewList(nbt.String, "vanilla")).Put("Disabled", nbt.NewList(nbt.String))
	writeCompound(tb, filepath.Join(dir, "level.nbt"), nbt.NewCompound().Put("DataPacks", packs))
	return dir
}

func levelIn(dir string) string { return filepath.Join(dir, "terrain") }

// play has the game alone make land, as many chunks at once as it has threads. The levels hold it then and all that is begun.
func (e edition) play(tb testing.TB, threads int, all ...area) {
	tb.Helper()
	arguments := []string{strconv.Itoa(threads)}
	for _, l := range all {
		list := make([]string, len(l.places))
		for i, p := range l.places {
			list[i] = fmt.Sprintf("%d,%d", p.X, p.Z)
		}
		arguments = append(arguments, l.dir, string(l.dim), strings.Join(list, ";"))
	}
	e.java(tb, threads, all[0].dir, "Reference", arguments...)
}

// java runs a class of testdata with those of the helper and the game.
func (e edition) java(tb testing.TB, threads int, dir, class string, args ...string) {
	tb.Helper()
	out, err := classesOfTests()
	must(tb, err)
	h := New(Options{Heap: func() int64 { return 2 << 30 }, Threads: threads})
	arguments, err := h.arguments(e.runtime, dir, out)
	must(tb, err)
	arguments[len(arguments)-1] = "gopher.helper." + class
	command := exec.CommandContext(tb.Context(), e.runtime.Java, append(arguments, args...)...)
	command.Dir, command.WaitDelay = dir, time.Second
	if text, err := command.CombinedOutput(); err != nil {
		tb.Fatalf("%s: %v\n%s", class, err, text)
	}
}

// reference has the game alone make chunks and returns the folder of the level.
func (e edition) reference(tb testing.TB, threads int, dim key.Key, places []geom.ChunkPos) string {
	tb.Helper()
	dir := e.blank(tb)
	e.play(tb, threads, area{dir, dim, places})
	return levelIn(dir)
}

func (e edition) chunks(tb testing.TB, level string, upgrader port.Upgrader) *anvil.Store {
	tb.Helper()
	s := e.store(tb, level, upgrader)
	tb.Cleanup(func() { must(tb, s.Close()) })
	return s
}

// store has to be closed by the caller.
func (e edition) store(tb testing.TB, level string, upgrader port.Upgrader) *anvil.Store {
	tb.Helper()
	s, err := anvil.New(anvil.Options{Data: e.data, Folder: func(dim key.Key) string { return e.folder(level, dim) }, Upgrader: upgrader})
	must(tb, err)
	return s
}

func load(tb testing.TB, s *anvil.Store, d *world.Dimension, p geom.ChunkPos) *world.Column {
	tb.Helper()
	c, _, err := s.Load(tb.Context(), d, p)
	must(tb, err)
	if c == nil {
		tb.Fatalf("there is no chunk %v", p)
	}
	return c
}

// differences counts the blocks and biomes that two chunks do not share, and logs the first ones.
func (e edition) differences(t *testing.T, want, got *world.Column) (blocks, biomes int) {
	t.Helper()
	for i := 1; i <= int(want.Dim.Sections); i++ {
		for k := range world.Volume {
			a, b := want.StateAt(i, k), got.StateAt(i, k)
			if a == b {
				continue
			}
			if blocks++; blocks <= 5 {
				y := want.Dim.MinY + int32(i-1)*16 + int32(k>>8)
				t.Logf("block %d,%d,%d is %s instead of %s", int(want.Pos.X)*16+k&15, y, int(want.Pos.Z)*16+k>>4&15, e.data.AppendState(nil, b), e.data.AppendState(nil, a))
			}
		}
		for k := range int32(world.Volume) {
			x, y, z := k&15, want.Dim.MinY+int32(i-1)*16+k>>8, k>>4&15
			if want.Biome(x, y, z) != got.Biome(x, y, z) {
				biomes++
			}
		}
	}
	return blocks, biomes
}

// otherDifferences names what else two chunks do not share.
func otherDifferences(want, got *world.Column) (names []string) {
	differ := func(name string, same bool) {
		if !same {
			names = append(names, name)
		}
	}
	differ("heights", want.Heights == got.Heights)
	differ("number of block entities", len(want.Entities) == len(got.Entities))
	for at, a := range want.Entities {
		b := got.Entities[at]
		if b == nil {
			names = append(names, fmt.Sprintf("block entity at %v", at))
			continue
		}
		for _, e := range []*world.BlockEntity{a, b} {
			e.Extra.Delete("keepPacked") // the game notes in which form it has the block entity in memory
		}
		if a.Type != b.Type || !nbt.Equal(a.Extra, b.Extra) {
			names = append(names, fmt.Sprintf("block entity at %v, %s instead of %s", at, nbt.Format(b.Extra), nbt.Format(a.Extra)))
		}
	}
	differ("block ticks", slices.Equal(want.BlockTicks, got.BlockTicks))
	differ("fluid ticks", slices.Equal(want.FluidTicks, got.FluidTicks))
	differ("inhabited time", want.Inhabited == got.Inhabited)
	for name, v := range want.Extra.All() {
		other, _ := got.Extra.Get(name)
		differ(name, other != nil && nbt.Equal(v, other))
	}
	for name := range got.Extra.All() {
		differ(name, want.Extra.Has(name))
	}
	return names
}

// TestTerrainIsThatOfTheGame compares with chunks that only the game has touched. GOPHER_TERRAIN_SIDE makes the square larger.
func TestTerrainIsThatOfTheGame(t *testing.T) {
	places := square(number(t, "GOPHER_TERRAIN_SIDE", 6))
	for i := range places {
		places[i].X, places[i].Z = places[i].X-300, places[i].Z+100
	}
	eachEdition(t, func(t *testing.T, e edition) {
		var all []area
		dir := e.blank(t)
		for _, dim := range allDimensions {
			all = append(all, area{dir, dim, places})
		}
		e.play(t, alone, all...)
		saved := e.chunks(t, levelIn(dir), nil)
		h := e.helper(t, func(o *Options) { o.Threads = alone })
		e.open(t, h, t.TempDir())
		for _, l := range all {
			t.Run(string(l.dim[len("minecraft:"):]), func(t *testing.T) {
				if d := e.compare(t, saved, h, l); !d.tolerable() {
					t.Error("not the same")
				}
			})
		}
	})
}

var allDimensions = []key.Key{"minecraft:overworld", "minecraft:the_nether", "minecraft:the_end"}

type difference struct{ chunks, equal, blocks, biomes, others, entities int }

// places tells which entities are where, in order.
func places(entities []*nbt.Compound) (all []string) {
	for _, e := range entities {
		id, _ := e.Get("id")
		at, _ := e.Get("Pos")
		all = append(all, nbt.Format(nbt.NewCompound().Put("id", id).Put("Pos", at)))
	}
	slices.Sort(all)
	return all
}

// tolerable allows for the few blocks in which two runs of the game itself can differ, even with one thread: where the trees and ores of
// neighbours meet, those that come last win, and the ticks of the game may change who is last.
func (d difference) tolerable() bool {
	return d.equal*4+8 >= d.chunks*3 && d.blocks <= d.chunks*50 && d.biomes == 0
}

// compare generates land with the helper that the game alone has made too.
func (e edition) compare(t *testing.T, saved *anvil.Store, h *Helper, l area) (sum difference) {
	d := dimension(t, e.data, l.dim)
	start := time.Now()
	e.generate(t, h, d, l.places, alone, func(got *world.Column, entities []*nbt.Compound) {
		want, others, err := saved.Load(t.Context(), d, got.Pos)
		must(t, err)
		sum.add(t, e, want, got)
		sum.entities += len(others)
		if a, b := places(others), places(entities); !slices.Equal(a, b) {
			sum.others++
			t.Logf("chunk %v has the entities %v instead of %v", got.Pos, b, a)
		}
		want.Release()
		got.Release()
	})
	t.Logf("%+v in %v", sum, time.Since(start))
	return sum
}

func (d *difference) add(t *testing.T, e edition, want, got *world.Column) {
	t.Helper()
	blocks, biomes := e.differences(t, want, got)
	others := otherDifferences(want, got)
	d.chunks, d.blocks, d.biomes = d.chunks+1, d.blocks+blocks, d.biomes+biomes
	switch {
	case len(others) > 0:
		d.others++
		t.Logf("chunk %v differs in %v", got.Pos, others)
	case blocks+biomes == 0:
		d.equal++
	}
}

func square(side int) (all []geom.ChunkPos) {
	for x := range int32(side) {
		for z := range int32(side) {
			all = append(all, geom.ChunkPos{X: x, Z: z})
		}
	}
	return all
}

// generate asks for chunks in order, so many at once, and hands them over one by one.
func (e edition) generate(tb testing.TB, h *Helper, d *world.Dimension, all []geom.ChunkPos, most int, take func(*world.Column, []*nbt.Compound)) {
	tb.Helper()
	var mu sync.Mutex
	var group sync.WaitGroup
	room := make(chan struct{}, most)
	for _, p := range all {
		room <- struct{}{}
		group.Go(func() {
			defer func() { <-room }()
			c, entities, err := h.Generate(tb.Context(), d, p)
			if err != nil {
				tb.Errorf("chunk %v: %v", p, err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			take(c, entities)
		})
	}
	group.Wait()
}

// apart counts the blocks and biomes below a height that two chunks do not share.
func apart(a, b *world.Column, below int32) (blocks, biomes int) {
	for y := a.Dim.MinY; y < below; y++ {
		for i := range int32(256) {
			x, z := a.Pos.X*16+i&15, a.Pos.Z*16+i>>4
			if a.Get(x, y, z) != b.Get(x, y, z) {
				blocks++
			}
			if a.Biome(x, y, z) != b.Biome(x, y, z) {
				biomes++
			}
		}
	}
	return blocks, biomes
}

// TestTerrainIsThatOfRunWorlds compares with worlds that a ticking game has made with the same seed, below GOPHER_REFERENCE. They have changed
// since then, and the game does not make the same ones again either, so the measure is how far it is from them itself.
func TestTerrainIsThatOfRunWorlds(t *testing.T) {
	root := os.Getenv("GOPHER_REFERENCE")
	if root == "" {
		t.Skip("GOPHER_REFERENCE is not set")
	}
	eachEdition(t, func(t *testing.T, e edition) {
		const dim, builtFrom = key.Key("minecraft:overworld"), 190
		level := filepath.Join(root, "world", e.version, "universe", "world")
		saved, d := e.chunks(t, level, nil), dimension(t, e.data, dim)
		var land []geom.ChunkPos
		for p := range keptIn(t, e.folder(level, dim)) {
			c := load(t, saved, d, p)
			if c.Status == world.Full {
				land = append(land, p)
			}
			c.Release()
		}
		inOrder(land)
		again := e.chunks(t, e.reference(t, threads, dim, land), nil)
		for try := 1; ; try++ { // it is not the same land each time, and on a busy machine it may be farther off once
			h := e.helper(t, nil)
			e.open(t, h, t.TempDir())
			ours, itself, biomes := 0, 0, 0
			e.generate(t, h, d, land, threads, func(c *world.Column, _ []*nbt.Compound) {
				first, second := load(t, saved, d, c.Pos), load(t, again, d, c.Pos)
				b, n := apart(first, c, builtFrom)
				ours, biomes = ours+b, biomes+n
				b, _ = apart(first, second, builtFrom)
				itself += b
				first.Release()
				second.Release()
				c.Release()
			})
			t.Logf("%d chunks, %d blocks and %d biomes differ, and %d blocks of the game alone", len(land), ours, biomes, itself)
			if len(land) > 0 && biomes == 0 && ours <= 2*itself+100 {
				return
			}
			if try == 3 || len(land) == 0 || biomes > 0 {
				t.Fatal("not the same")
			}
		}
	})
}

// digest covers the names and the content of all files in a folder.
func digest(tb testing.TB, dir string) [sha256.Size]byte {
	tb.Helper()
	sum := sha256.New()
	must(tb, filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := os.ReadFile(path)
		fmt.Fprintf(sum, "%s %d\n", path, len(content))
		sum.Write(content)
		return err
	}))
	return [sha256.Size]byte(sum.Sum(nil))
}

// TestBegunChunksAreFinishedLikeByTheGame explores a world with the game, goes on with the helper in two runs, and compares with what the
// game alone makes when it goes the same way and is restarted as often.
func TestBegunChunksAreFinishedLikeByTheGame(t *testing.T) {
	eachEdition(t, func(t *testing.T, e edition) {
		const dim = key.Key("minecraft:overworld")
		explored := square(4)
		first := []geom.ChunkPos{{X: 4, Z: 0}, {X: 4, Z: 1}, {X: 4, Z: 2}, {X: 5, Z: 1}}
		second := []geom.ChunkPos{{X: 4, Z: 3}, {X: 5, Z: 2}, {X: 3, Z: 4}, {X: 6, Z: 0}}
		dir := e.blank(t)
		e.play(t, alone, area{dir, dim, explored})
		folder := filepath.Join(t.TempDir(), "explored")
		must(t, os.CopyFS(folder, os.DirFS(levelIn(dir))))
		e.play(t, alone, area{dir, dim, first}) // the game ends and starts again before the second ones
		e.play(t, alone, area{dir, dim, second})
		want, saved := e.chunks(t, levelIn(dir), nil), e.chunks(t, folder, nil)
		d, own := dimension(t, e.data, dim), t.TempDir()
		for _, places := range [][]geom.ChunkPos{first, second} {
			h := e.helper(t, func(o *Options) { o.Threads, o.Dir = alone, own })
			e.open(t, h, folder)
			before := digest(t, folder)
			var sum difference
			var images []*world.Image
			for _, p := range places {
				if c := load(t, saved, d, p); c.Status != world.Partial || !c.Extra.Has("status") {
					t.Fatalf("chunk %v is not only begun", p)
				}
				c, _, err := h.Generate(t.Context(), d, p)
				must(t, err)
				sum.add(t, e, load(t, want, d, p), c)
				images = append(images, saved.Freeze(c, nil))
			}
			t.Logf("%+v", sum)
			if !sum.tolerable() {
				t.Error("not the same")
			}
			must(t, h.Close())
			if digest(t, folder) != before {
				t.Error("the helper has changed files of the world")
			}
			must(t, saved.Save(t.Context(), images))
		}
	})
}

// TestOriginIsNearTheSpawnOfTheGame uses worlds that the game has made with the same seed, below GOPHER_REFERENCE.
func TestOriginIsNearTheSpawnOfTheGame(t *testing.T) {
	root := os.Getenv("GOPHER_REFERENCE")
	if root == "" {
		t.Skip("GOPHER_REFERENCE is not set")
	}
	eachEdition(t, func(t *testing.T, e edition) {
		h := e.helper(t, nil)
		e.open(t, h, t.TempDir())
		origin, err := h.Origin(t.Context(), dimension(t, e.data, "minecraft:overworld"))
		must(t, err)
		data, _ := readSaved(t, filepath.Join(root, "world", e.version, "universe", "world", "level.dat")).Compound("Data")
		spawn, _ := at(t, data, "spawn", "pos").([]int32)
		if len(spawn) != 3 {
			t.Fatalf("no spawn in %s", nbt.Format(data))
		}
		chosen := geom.BlockPos{X: spawn[0], Z: spawn[2]}.Chunk()
		t.Logf("the game looks around %v and has chosen %v", origin, chosen)
		if max(origin.X-chosen.X, chosen.X-origin.X, origin.Z-chosen.Z, chosen.Z-origin.Z) > 5 {
			t.Error("too far away")
		}
	})
}

// TestTerrainGoesOnAfterACrash kills the process while it works.
func TestTerrainGoesOnAfterACrash(t *testing.T) {
	eachEdition(t, func(t *testing.T, e edition) {
		h := e.helper(t, nil)
		e.open(t, h, t.TempDir())
		d := dimension(t, e.data, "minecraft:overworld")
		done := 0
		e.generate(t, h, d, square(8), h.Parallel(), func(c *world.Column, _ []*nbt.Compound) {
			if done++; done == 20 {
				h.mu.Lock()
				s := h.session
				h.mu.Unlock()
				must(t, s.child.Kill())
			}
			if c.Get(c.Pos.X*16, d.MinY, c.Pos.Z*16) == 0 {
				t.Errorf("chunk %v is empty", c.Pos)
			}
			c.Release()
		})
		if done != 64 {
			t.Errorf("%d chunks", done)
		}
	})
}

// TestLandForAScatteredCrowd asks for land in many places at once, which needs many more chunks around it than land in one place.
func TestLandForAScatteredCrowd(t *testing.T) {
	oldestAndNewest(t, func(t *testing.T, e edition) {
		var starts atomic.Int32
		h := e.helper(t, func(o *Options) {
			o.Threads, o.Heap, o.Log = 8, func() int64 { return 512 << 20 }, slog.New(slog.NewTextHandler(logTo{t}, nil))
			o.Running = func(on bool) {
				if on {
					starts.Add(1)
				}
			}
		})
		e.open(t, h, t.TempDir())
		places := square(8)
		for i := range places {
			places[i].X, places[i].Z = places[i].X*200, places[i].Z*200
		}
		e.generate(t, h, dimension(t, e.data, "minecraft:overworld"), places, h.Parallel(), func(c *world.Column, _ []*nbt.Compound) { c.Release() })
		if starts.Load() != 1 {
			t.Errorf("the helper ran %d times", starts.Load())
		}
	})
}

// TestLandInHolesOfFinishedLand asks for chunks in places that are far from each other and have finished land all around, which the game reads
// with all its blocks.
func TestLandInHolesOfFinishedLand(t *testing.T) {
	oldestAndNewest(t, func(t *testing.T, e edition) {
		const side, hole, holes = 24, 12, 24
		dir, d := t.TempDir(), dimension(t, e.data, "minecraft:overworld")
		saved := e.store(t, dir, nil)
		h := e.helper(t, func(o *Options) { o.Heap = func() int64 { return 1 << 30 } })
		e.open(t, h, dir)
		around := slices.DeleteFunc(square(side), func(p geom.ChunkPos) bool { return p == geom.ChunkPos{X: hole, Z: hole} })
		var images []*world.Image
		e.generate(t, h, d, around, h.Parallel(), func(c *world.Column, _ []*nbt.Compound) { images = append(images, saved.Freeze(c, nil)) })
		must(t, h.Close())
		must(t, saved.Save(t.Context(), images))
		must(t, saved.Close())
		region := filepath.Join(e.folder(dir, d.Key), "region")
		land, err := os.ReadFile(filepath.Join(region, "r.0.0.mca"))
		must(t, err)
		places := []geom.ChunkPos{{X: hole, Z: hole}}
		for i := int32(2); len(places) < holes; i += 2 {
			must(t, os.WriteFile(filepath.Join(region, fmt.Sprintf("r.%d.0.mca", i)), land, 0o644))
			places = append(places, geom.ChunkPos{X: 32*i + hole, Z: hole})
		}

		var starts atomic.Int32
		h = e.helper(t, func(o *Options) {
			o.Threads, o.Heap, o.Log = 2, func() int64 { return 512 << 20 }, slog.New(slog.NewTextHandler(logTo{t}, nil))
			o.Running = func(on bool) {
				if on {
					starts.Add(1)
				}
			}
		})
		e.open(t, h, dir)
		e.generate(t, h, d, places, holes, func(c *world.Column, _ []*nbt.Compound) { c.Release() })
		if starts.Load() != 1 {
			t.Errorf("the helper ran %d times", starts.Load())
		}
	})
}

// keptIn lists the chunks of all region files below a folder.
func keptIn(tb testing.TB, root string) map[geom.ChunkPos]bool {
	tb.Helper()
	kept := map[geom.ChunkPos]bool{}
	must(tb, filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		var x, z int32
		if n, _ := fmt.Sscanf(filepath.Base(path), "r.%d.%d.mca", &x, &z); err != nil || entry.IsDir() || n < 2 || filepath.Base(filepath.Dir(path)) != "region" {
			return err
		}
		b, err := os.ReadFile(path)
		for i := range int32(min(1024, len(b)/4)) {
			if binary.BigEndian.Uint32(b[4*i:]) != 0 {
				kept[geom.ChunkPos{X: x<<5 + i&31, Z: z<<5 + i>>5}] = true
			}
		}
		return err
	}))
	return kept
}

// TestSavedChunksLeaveOurFiles looks at what is left when the core has saved every finished chunk.
func TestSavedChunksLeaveOurFiles(t *testing.T) {
	eachEdition(t, func(t *testing.T, e edition) {
		dir, own := t.TempDir(), t.TempDir()
		saved := e.chunks(t, dir, nil)
		d := dimension(t, e.data, "minecraft:overworld")
		h := e.helper(t, func(o *Options) { o.Dir = own })
		e.open(t, h, dir)
		var images []*world.Image
		e.generate(t, h, d, square(3), 4, func(c *world.Column, _ []*nbt.Compound) { images = append(images, saved.Freeze(c, nil)) })
		must(t, h.Close())
		if kept := keptIn(t, own); !kept[geom.ChunkPos{X: 1, Z: 1}] || !kept[geom.ChunkPos{X: 3, Z: 1}] || kept[geom.ChunkPos{X: 8, Z: 1}] {
			t.Errorf("%d chunks are kept, but not those that are needed", len(kept))
		}
		must(t, saved.Save(t.Context(), images))
		h = e.helper(t, func(o *Options) { o.Dir = own })
		e.open(t, h, dir)
		e.generate(t, h, d, []geom.ChunkPos{{X: 100}}, 1, func(c *world.Column, _ []*nbt.Compound) { c.Release() }) // or it would end at once
		must(t, h.Close())
		if kept := keptIn(t, own); kept[geom.ChunkPos{X: 1, Z: 1}] || !kept[geom.ChunkPos{X: 3, Z: 1}] {
			t.Errorf("%d chunks are left, but not those that are needed", len(kept))
		}
	})
}

// TestBegunChunksGoOnInTheWorld makes the land beside begun chunks from the files of the world, and the same land from our own files.
func TestBegunChunksGoOnInTheWorld(t *testing.T) {
	eachEdition(t, func(t *testing.T, e edition) {
		d, first, next := dimension(t, e.data, "minecraft:overworld"), square(3), []geom.ChunkPos{{X: 3, Z: 0}, {X: 3, Z: 1}, {X: 3, Z: 2}, {X: 1, Z: 3}}
		grow := func(server string, places []geom.ChunkPos) (made []*world.Column, h *Helper, saved *anvil.Store) {
			t.Helper()
			level := filepath.Join(server, "world")
			must(t, os.MkdirAll(level, 0o755))
			saved = e.store(t, level, nil)
			h = e.helper(t, func(o *Options) { o.Threads, o.Dir = alone, filepath.Join(server, "helper") })
			e.open(t, h, level)
			for _, p := range places {
				c, _, err := h.Generate(t.Context(), d, p)
				must(t, err)
				t.Cleanup(c.Release)
				must(t, saved.Save(t.Context(), []*world.Image{saved.Freeze(c, nil)}))
				made = append(made, c)
			}
			must(t, h.Close())
			must(t, saved.Close())
			return made, h, saved
		}
		one, other := t.TempDir(), t.TempDir()
		_, h, saved := grow(one, first)
		must(t, os.CopyFS(other, os.DirFS(one)))
		moved := 0
		for name, from := range h.Begun() {
			n, err := saved.Adopt(t.Context(), name, from)
			must(t, err)
			moved += n
		}
		if left := keptIn(t, filepath.Join(one, "helper")); moved == 0 || len(left) > 0 {
			t.Errorf("%d chunks have moved, and %v are left", moved, left)
		}
		now := e.store(t, filepath.Join(one, "world"), nil)
		for _, p := range next {
			if c := load(t, now, d, p); c.Status != world.Partial || !c.Extra.Has("status") {
				t.Errorf("chunk %v is not begun in the world", p)
			}
		}
		must(t, now.Close())
		got, _, _ := grow(one, next)
		want, _, _ := grow(other, next)
		var sum difference
		for i := range want {
			sum.add(t, e, want[i], got[i])
		}
		if t.Logf("%+v", sum); !sum.tolerable() {
			t.Error("not the same")
		}
	})
}

// TestWorldFromABackup puts an older copy of the world in the place of one that has more land, and keeps our own files.
func TestWorldFromABackup(t *testing.T) {
	oldestAndNewest(t, func(t *testing.T, e edition) {
		dir, own := t.TempDir(), t.TempDir()
		d := dimension(t, e.data, "minecraft:overworld")
		make := func(places []geom.ChunkPos) {
			t.Helper()
			saved := e.store(t, dir, nil)
			h := e.helper(t, func(o *Options) { o.Dir = own })
			e.open(t, h, dir)
			var images []*world.Image
			e.generate(t, h, d, places, 4, func(c *world.Column, _ []*nbt.Compound) { images = append(images, saved.Freeze(c, nil)) })
			must(t, saved.Save(t.Context(), images))
			must(t, saved.Close())
			must(t, h.Close())
		}
		at := func(x int32) (list []geom.ChunkPos) {
			for i := range int32(16) {
				list = append(list, geom.ChunkPos{X: x + i%4, Z: i / 4})
			}
			return list
		}
		make(at(0))
		backup := t.TempDir()
		must(t, os.CopyFS(backup, os.DirFS(dir)))
		make(at(4))
		make(at(8))
		must(t, os.RemoveAll(dir))
		must(t, os.CopyFS(dir, os.DirFS(backup)))
		make(at(4))
		make(at(8))
	})
}

// TestFinishedChunksInOurFilesAreMadeAgain has what the first alpha could leave there. Their place stayed empty for ever.
func TestFinishedChunksInOurFilesAreMadeAgain(t *testing.T) {
	eachEdition(t, func(t *testing.T, e edition) {
		dir, own, d, p := t.TempDir(), t.TempDir(), dimension(t, e.data, "minecraft:overworld"), geom.ChunkPos{X: 1, Z: 1}
		h := e.helper(t, func(o *Options) { o.Dir = own })
		e.open(t, h, dir)
		first, _, err := h.Generate(t.Context(), d, p)
		must(t, err)
		must(t, h.Close())
		begun, err := filepath.Glob(filepath.Join(own, "terrain-*"))
		must(t, err)
		ours := e.store(t, levelIn(begun[0]), nil)
		must(t, ours.Save(t.Context(), []*world.Image{ours.Freeze(first, nil)}))
		must(t, ours.Close())

		h = e.helper(t, func(o *Options) { o.Dir = own })
		e.open(t, h, dir)
		again, _, err := h.Generate(t.Context(), d, p)
		must(t, err)
		if blocks, biomes := e.differences(t, first, again); blocks+biomes > 0 {
			t.Errorf("%d blocks and %d biomes are others", blocks, biomes)
		}
		first.Release()
		again.Release()
	})
}

// TestNeighboursAreKeptWhenTheEndComesAtOnce closes a world before the game has let go of its last chunk.
func TestNeighboursAreKeptWhenTheEndComesAtOnce(t *testing.T) {
	eachEdition(t, func(t *testing.T, e edition) {
		dir, own := e.blank(t), t.TempDir()
		e.java(t, alone, dir, "Farewell", dir, own)
		if kept := keptIn(t, own); !kept[geom.ChunkPos{X: 1, Z: 1}] || !kept[geom.ChunkPos{X: 2, Z: 1}] || !kept[geom.ChunkPos{X: 0, Z: 0}] {
			t.Errorf("%d chunks are kept, but not those that are needed", len(kept))
		}
	})
}

// TestDamagedNeighboursStopNobody has a chunk in the world that nobody can read.
func TestDamagedNeighboursStopNobody(t *testing.T) {
	eachEdition(t, func(t *testing.T, e edition) {
		const dim = key.Key("minecraft:overworld")
		folder := e.reference(t, threads, dim, square(3))
		name := filepath.Join(e.folder(folder, dim), "region", "r.0.0.mca")
		content, err := os.ReadFile(name)
		must(t, err)
		start := int(binary.BigEndian.Uint32(content[4*(2+32):])>>8) * 4096
		for i := range 512 {
			content[start+100+i] ^= 0x5A
		}
		must(t, os.WriteFile(name, content, 0o644))
		starts := 0
		h := e.helper(t, func(o *Options) {
			run := o.Runtime
			o.Runtime = func(ctx context.Context) (Runtime, error) {
				starts++
				return run(ctx)
			}
		})
		e.open(t, h, folder)
		c, _, err := h.Generate(t.Context(), dimension(t, e.data, dim), geom.ChunkPos{X: 3, Z: 1})
		if err != nil || starts != 1 {
			t.Fatalf("%v after %d starts", err, starts)
		}
		c.Release()
		if after, err := os.ReadFile(name); err != nil || !bytes.Equal(after, content) {
			t.Error("the damaged file has changed")
		}
	})
}

// oddChunk makes land with a chunk at 2 1 that is well-formed and yet none that the game would write.
type oddChunk struct {
	t       *testing.T
	e       edition
	folder  string
	name    string
	content []byte
	raw     []byte
}

func (e edition) oddChunk(t *testing.T) *oddChunk {
	t.Helper()
	const dim = key.Key("minecraft:overworld")
	o := &oddChunk{t: t, e: e, folder: e.reference(t, threads, dim, square(3))}
	saved, d := e.store(t, o.folder, nil), dimension(t, e.data, dim)
	must(t, saved.Save(t.Context(), []*world.Image{saved.Freeze(load(t, saved, d, geom.ChunkPos{X: 2, Z: 1}), nil)})) // with the usual compression
	must(t, saved.Close())
	o.name = filepath.Join(e.folder(o.folder, dim), "region", "r.0.0.mca")
	var err error
	o.content, err = os.ReadFile(o.name)
	must(t, err)
	at, n := int(binary.BigEndian.Uint32(o.content[4*(2+32):])>>8)*4096, int(o.content[4*(2+32)+3])
	r, err := zlib.NewReader(bytes.NewReader(o.content[at+5 : at+n*4096]))
	must(t, err)
	o.raw, err = io.ReadAll(r)
	must(t, err)
	return o
}

// change writes the chunk with other data.
func (o *oddChunk) change(change func(c *nbt.Compound)) {
	o.t.Helper()
	_, c, err := nbt.Decode(o.raw)
	must(o.t, err)
	change(c)
	var packed bytes.Buffer
	w := zlib.NewWriter(&packed)
	_, _ = w.Write(nbt.Encode(nil, "", c))
	must(o.t, w.Close())
	fill := func(b []byte) []byte { return append(b, make([]byte, (4096-len(b)%4096)%4096)...) }
	b := fill(bytes.Clone(o.content))
	binary.BigEndian.PutUint32(b[4*(2+32):], uint32(len(b)/4096<<8|(packed.Len()+5+4095)/4096))
	b = append(append(binary.BigEndian.AppendUint32(b, uint32(packed.Len()+1)), 2), packed.Bytes()...)
	must(o.t, os.WriteFile(o.name, fill(b), 0o644))
}

func TestOddNeighboursStopNobody(t *testing.T) {
	oddities := map[string]func(c *nbt.Compound){
		"no version": func(c *nbt.Compound) { c.Delete("DataVersion") },
		"unknown status": func(c *nbt.Compound) {
			if c.Has("status") {
				c.Put("status", "minecraft:stone")
			} else {
				c.Put("Status", "minecraft:stone") // before 26.4
			}
		},
		"broken sections": func(c *nbt.Compound) {
			c.Put("sections", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("Y", int8(1)).Put("block_states", "x")))
		},
		"empty": func(c *nbt.Compound) { *c = *nbt.NewCompound() },
	}
	oldestAndNewest(t, func(t *testing.T, e edition) {
		odd := e.oddChunk(t)
		for what, change := range oddities {
			odd.change(change)
			starts := 0
			h := e.helper(t, func(o *Options) {
				run := o.Runtime
				o.Runtime = func(ctx context.Context) (Runtime, error) {
					starts++
					return run(ctx)
				}
			})
			e.open(t, h, odd.folder)
			for x := range int32(2) { // a process that is stuck is started again
				made, _, err := h.Generate(t.Context(), dimension(t, e.data, "minecraft:overworld"), geom.ChunkPos{X: 3 - x, Z: 1})
				if starts != 1 || err != nil && (x == 0 || !strings.Contains(err.Error(), "finished already")) {
					t.Errorf("%s: %d: %v after %d starts", what, 3-x, err, starts)
				} else if made != nil {
					made.Release()
				}
			}
			must(t, h.Close())
		}
	})
}

// TestBadNeighboursCostNothing makes land next to a chunk from a file that somebody has renamed, and next to one that nobody can read.
// The game itself would write a report about the whole machine whenever it reads one, which takes seconds.
func TestBadNeighboursCostNothing(t *testing.T) {
	oldestAndNewest(t, func(t *testing.T, e edition) {
		odd := e.oddChunk(t)
		for what, spoil := range map[string]func(){
			"misplaced": func() { odd.change(func(c *nbt.Compound) { c.Put("xPos", int32(77)) }) },
			"damaged": func() {
				b, at := bytes.Clone(odd.content), int(binary.BigEndian.Uint32(odd.content[4*(2+32):])>>8)*4096
				copy(b[at+100:], make([]byte, 512))
				must(t, os.WriteFile(odd.name, b, 0o644))
			},
		} {
			spoil()
			dir := t.TempDir()
			h := e.helper(t, func(o *Options) { o.Dir = dir })
			e.open(t, h, odd.folder)
			c, _, err := h.Generate(t.Context(), dimension(t, e.data, "minecraft:overworld"), geom.ChunkPos{X: 3, Z: 1})
			must(t, err)
			c.Release()
			must(t, h.Close())
			must(t, filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
				if err == nil && strings.HasSuffix(path, ".txt") {
					t.Errorf("%s: there is a report %s", what, path)
				}
				return err
			}))
		}
	})
}

// TestOddChunksAreUpgraded has chunks of today that say they are older.
func TestOddChunksAreUpgraded(t *testing.T) {
	oldestAndNewest(t, func(t *testing.T, e edition) {
		odd := e.oddChunk(t)
		h := e.helper(t, nil)
		e.open(t, h, odd.folder)
		for _, version := range []any{nil, int32(0), int32(1000), int32(1343), int32(1500), int32(2000), int32(2842), int32(3000), "x"} {
			odd.change(func(c *nbt.Compound) {
				if c.Delete("DataVersion"); version != nil {
					c.Put("DataVersion", version)
				}
			})
			s := e.store(t, odd.folder, h)
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Minute)
			begun := time.Now()
			c, _, err := s.Load(ctx, dimension(t, e.data, "minecraft:overworld"), geom.ChunkPos{X: 2, Z: 1})
			if c == nil || err != nil {
				t.Errorf("version %v: %v after %v", version, err, time.Since(begun))
			}
			cancel()
			if c != nil {
				c.Release()
			}
			must(t, s.Close())
		}
	})
}

// TestDatapacksAndSettingsAreHeard builds the end of diamonds with a datapack, and a flat overworld with the settings of the world.
func TestDatapacksAndSettingsAreHeard(t *testing.T) {
	eachEdition(t, func(t *testing.T, e edition) {
		dir := t.TempDir()
		pack := filepath.Join(dir, "datapacks", "gems")
		for _, kind := range []string{"noise_settings", "material_rule"} { // the blocks moved to the second one in 26.3
			name := "data/minecraft/worldgen/" + kind + "/end.json"
			if content, ok := e.data.Files(name); ok {
				must(t, os.MkdirAll(filepath.Dir(filepath.Join(pack, name)), 0o755))
				must(t, os.WriteFile(filepath.Join(pack, name), bytes.ReplaceAll(content, []byte("minecraft:end_stone"), []byte("minecraft:diamond_block")), 0o644))
			}
		}
		must(t, os.WriteFile(filepath.Join(pack, "pack.mcmeta"), []byte(`{"pack":{"description":"gems","min_format":94,"max_format":9999}}`), 0o644))
		generation, level := e.settings(t, filepath.Join(t.TempDir(), "world"))
		level.Put("DataPacks", snbt(t, `{Enabled:["vanilla","file/gems"],Disabled:[]}`))
		flat := `{type:"minecraft:overworld",generator:{type:"minecraft:flat",settings:{biome:"minecraft:desert",features:0b,lakes:0b,structure_overrides:[],
			layers:[{block:"minecraft:bedrock",height:1},{block:"minecraft:sponge",height:3}]}}}`
		dimensions, _ := generation.Compound("dimensions")
		dimensions.Put("minecraft:overworld", snbt(t, flat))

		h := e.helper(t, nil)
		must(t, h.Open(World{Dir: dir, Folder: func(dim key.Key) string { return e.folder(dir, dim) }, Settings: generation, Level: level}))
		block := func(dim key.Key, x, y, z int32) string {
			c, _, err := h.Generate(t.Context(), dimension(t, e.data, dim), geom.ChunkPos{X: x >> 4, Z: z >> 4})
			must(t, err)
			defer c.Release()
			return string(e.data.BlockOf(c.Get(x, y, z)).Key)
		}
		if got := block("minecraft:the_end", 40, 50, 40); got != "minecraft:diamond_block" {
			t.Errorf("the end is made of %s", got)
		}
		if got := block("minecraft:overworld", 40, -61, 40); got != "minecraft:sponge" {
			t.Errorf("the overworld is made of %s", got)
		}
	})
}

// barren makes a datapack without anything that grows or lies in the ground. Trees, ores and the like cross the borders of chunks, and
// where those of two chunks meet, the later one wins. All the rest depends on the seed alone.
func (e edition) barren(t *testing.T, dir string) (enabled *nbt.Compound) {
	t.Helper()
	for _, biome := range e.data.Reg["minecraft:worldgen/biome"].Keys {
		name := "data/minecraft/worldgen/biome/" + string(biome)[len("minecraft:"):] + ".json"
		content, _ := e.data.Files(name)
		var parts map[string]json.RawMessage
		must(t, json.Unmarshal(content, &parts))
		parts["features"] = json.RawMessage("[]")
		content, err := json.Marshal(parts)
		must(t, err)
		file := filepath.Join(dir, "datapacks", "barren", name)
		must(t, os.MkdirAll(filepath.Dir(file), 0o755))
		must(t, os.WriteFile(file, content, 0o644))
	}
	must(t, os.WriteFile(filepath.Join(dir, "datapacks", "barren", "pack.mcmeta"), []byte(`{"pack":{"description":"barren","min_format":94,"max_format":9999}}`), 0o644))
	return snbt(t, `{Enabled:["vanilla","file/barren"],Disabled:[]}`)
}

// TestLandOfAddedWorlds has worlds with seeds and names of their own beside the level, which come and go while the process runs.
func TestLandOfAddedWorlds(t *testing.T) {
	const overworld, nether = key.Key("minecraft:overworld"), key.Key("minecraft:the_nether")
	eachEdition(t, func(t *testing.T, e edition) {
		few := []geom.ChunkPos{{X: 3, Z: -2}, {X: 4, Z: -2}}
		root, plain, barren := t.TempDir(), t.TempDir(), t.TempDir()
		folder := func(name key.Key) string {
			return filepath.Join(root, filepath.Base(filepath.FromSlash(strings.ReplaceAll(string(name), ":", "/"))))
		}
		settings, level := e.settings(t, filepath.Join(t.TempDir(), "world"))
		levels := map[string]*nbt.Compound{plain: level, barren: level.Clone().Put("DataPacks", e.barren(t, barren))}
		seeded := func(dir string, seed int64) World {
			return World{Dir: dir, Folder: folder, Settings: settings.Clone().Put("seed", seed), Level: levels[dir]}
		}
		land := func(h *Helper, d *world.Dimension) (all []*world.Column) {
			t.Helper()
			for _, p := range few {
				c, _, err := h.Generate(t.Context(), d, p)
				must(t, err)
				t.Cleanup(c.Release)
				all = append(all, c)
			}
			return all
		}
		want := map[string]map[key.Key][]*world.Column{plain: {}, barren: {}}
		for dir, lands := range want {
			alike, elsewhere := e.helper(t, nil), seeded(dir, 77)
			elsewhere.Folder = func(name key.Key) string { return filepath.Join(dir, filepath.Base(string(name[10:]))) }
			must(t, alike.Open(elsewhere))
			for _, kind := range []key.Key{overworld, nether} {
				lands[kind] = land(alike, dimension(t, e.data, kind))
			}
			must(t, alike.Close())
		}
		same := func(what, dir string, want, bare, got []*world.Column) {
			t.Helper()
			for i, c := range got {
				most := 0
				if dir == plain { // the seed also decides where things grow, and only a part of them is contested
					grown, _ := apart(bare[i], want[i], c.Dim.MinY+c.Dim.Sections*16)
					most = grown / 3
				}
				if blocks, biomes := e.differences(t, want[i], c); blocks > most || biomes > 0 {
					t.Errorf("%s: %d blocks and %d biomes of chunk %v are others, at most %d may be", what, blocks, biomes, c.Pos, most)
				}
			}
		}

		h := e.helper(t, func(o *Options) { o.Heap = func() int64 { return 1 << 30 } })
		must(t, h.Open(seeded(barren, 1234)))
		main := land(h, dimension(t, e.data, overworld))
		names := map[key.Key]key.Key{"minecraft:first": overworld, "other:second": nether}
		for round, dir := range []string{barren, plain, barren} {
			for name, kind := range names {
				added := seeded(dir, 77)
				added.Name, added.Kind = name, kind
				must(t, h.Open(added))
				d := dimension(t, e.data, kind)
				d.Key = name
				if _, err := h.Origin(t.Context(), d); err != nil {
					t.Error(err)
				}
				same(fmt.Sprintf("round %d: %s and a level with its seed", round, name), dir, want[dir][kind], want[barren][kind], land(h, d))
			}
			for name := range names {
				h.Drop(name)
				must(t, os.RemoveAll(folder(name)))
			}
		}
		same("the level", barren, main, nil, land(h, dimension(t, e.data, overworld)))
		if blocks, _ := e.differences(t, want[barren][overworld][0], main[0]); blocks < 2000 {
			t.Errorf("another seed only changes %d blocks", blocks)
		}
	})
}
