// Package ownland makes land of a datapack of our own, with a registry of our own, and compares it with its fingerprints. It needs no file of the game, so every run of the tests does it.
// It does not say that our land is like that of the game: the chunks package does that, on machines with files of the game. It says when noise, caves, water, surfaces, features or
// structures come out in another way than before.
package ownland

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"hash/fnv"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// write takes the land as it is now for right. Look at what changed before: TestSealed of the chunks package says whether it is still that of the game.
var write = flag.Bool("write", false, "write the fingerprints again")

//go:embed testdata/land.json
var landFile []byte

// pack is a datapack: its entries by kind and name, such as noise/own:wide.
type pack struct {
	files map[string]json.RawMessage
	rooms map[string][]byte
}

func (p pack) JSON(kind, id string) ([]byte, error) {
	if !strings.Contains(id, ":") {
		id = "minecraft:" + id
	}
	if raw, ok := p.files[kind+"/"+id]; ok {
		return raw, nil
	}
	return nil, fmt.Errorf("%s %s: %w", kind, id, fs.ErrNotExist)
}

func (p pack) Structure(id string) ([]byte, error) {
	if raw, ok := p.rooms[id]; ok {
		return raw, nil
	}
	return nil, fmt.Errorf("structure %s: %w", id, fs.ErrNotExist)
}

// names returns the sorted names of a kind.
func (p pack) names(kind string) (l []string) {
	for k := range p.files {
		if n, ok := strings.CutPrefix(k, kind+"/"); ok {
			l = append(l, n)
		}
	}
	slices.Sort(l)
	return l
}

func openPack(tb testing.TB) (p pack, d *registry.Data) {
	tb.Helper()
	if err := json.Unmarshal(landFile, &p.files); err != nil {
		tb.Fatal(err)
	}
	var biomes []string
	var climates [][4]json.RawMessage
	var rooms map[string]room
	for name, to := range map[string]any{"biomes": &biomes, "climates": &climates, "structures": &rooms} {
		if err := json.Unmarshal(p.files[name], to); err != nil {
			tb.Fatal(name, err)
		}
	}
	d, err := newRegistry(biomes, p.names("structure"), p.names("structure_set"))
	if err != nil {
		tb.Fatal(err)
	}
	for _, c := range climates {
		var one registry.Climate
		for i, to := range []any{&one.Biome, &one.Min, &one.Max, &one.Offset} {
			if err := json.Unmarshal(c[i], to); err != nil {
				tb.Fatal(err)
			}
		}
		if d.Climates == nil {
			d.Climates = map[string][]registry.Climate{}
		}
		d.Climates["overworld"] = append(d.Climates["overworld"], one)
	}
	p.rooms = map[string][]byte{}
	for name, r := range rooms {
		if p.rooms[name], err = r.file(d); err != nil {
			tb.Fatal(name, err)
		}
	}
	return p, d
}

// room is a structure as it is drawn in the pack: layers from below, each with rows from north to south.
type room struct {
	Keys   map[string]string
	Layers [][]string
	Joints [][8]any          // x, y, z, orientation, pool, name, target, what comes into its place
	Loot   map[string]string // by the place of what holds it
	Bodies map[string]string // mobs by where they stand
}

func (r room) file(d *registry.Data) ([]byte, error) {
	var palette, blocks, bodies nbt.List
	palette.Kind, blocks.Kind, bodies.Kind = nbt.CompoundKind, nbt.CompoundKind, nbt.CompoundKind
	kinds := map[string]int32{}
	put := func(x, y, z int, name string, data *nbt.Compound) error {
		i, ok := kinds[name]
		if !ok {
			s, err := d.ParseState("minecraft:" + name)
			if err != nil {
				return err
			}
			b := d.BlockOf(s)
			props := nbt.NewCompound()
			for _, p := range b.Props {
				v, _ := b.Value(s, p.Name)
				props.Put(p.Name, v)
			}
			i = int32(len(palette.Items))
			kinds[name] = i
			palette.Append(nbt.NewCompound().Put("Name", string(b.Key)).Put("Properties", props))
		}
		c := nbt.NewCompound().Put("pos", nbt.NewList(nbt.Int, int32(x), int32(y), int32(z))).Put("state", i)
		if data != nil {
			c.Put("nbt", data)
		}
		blocks.Append(c)
		return nil
	}
	joints := map[string][8]any{}
	for _, j := range r.Joints {
		joints[fmt.Sprint(j[0], " ", j[1], " ", j[2])] = j
	}
	var size [3]int
	for y, layer := range r.Layers {
		for z, row := range layer {
			for x, c := range row {
				size = [3]int{max(size[0], x+1), max(size[1], y+1), max(size[2], z+1)}
				at := fmt.Sprint(x, " ", y, " ", z)
				if j, ok := joints[at]; ok {
					data := nbt.NewCompound().Put("id", "minecraft:jigsaw").Put("pool", j[4]).Put("name", named(j[5])).Put("target", named(j[6])).
						Put("final_state", "minecraft:"+j[7].(string)).Put("joint", "aligned").Put("selection_priority", int32(0)).Put("placement_priority", int32(0))
					if err := put(x, y, z, fmt.Sprintf("jigsaw[orientation=%s]", j[3]), data); err != nil {
						return nil, err
					}
					continue
				}
				if c == ' ' {
					continue // what was there stays
				}
				name, ok := r.Keys[string(c)]
				if c == '.' {
					name = "air"
				} else if !ok {
					return nil, fmt.Errorf("nobody says what %c is", c)
				}
				var data *nbt.Compound
				if loot := r.Loot[at]; loot != "" {
					data = nbt.NewCompound().Put("id", "minecraft:chest").Put("LootTable", loot)
				}
				if err := put(x, y, z, name, data); err != nil {
					return nil, err
				}
			}
		}
	}
	for at, id := range r.Bodies {
		var x, y, z float64
		if _, err := fmt.Sscan(at, &x, &y, &z); err != nil {
			return nil, err
		}
		pos := nbt.NewList(nbt.Double, x, y, z)
		bodies.Append(nbt.NewCompound().Put("pos", pos).Put("blockPos", nbt.NewList(nbt.Int, int32(x), int32(y), int32(z))).
			Put("nbt", nbt.NewCompound().Put("id", id).Put("Pos", pos)))
	}
	c := nbt.NewCompound().Put("DataVersion", int32(1)).Put("size", nbt.NewList(nbt.Int, int32(size[0]), int32(size[1]), int32(size[2]))).
		Put("palette", &palette).Put("blocks", &blocks).Put("entities", &bodies)
	return nbt.Encode(nil, "", c), nil
}

// named adds the namespace of the pack to a name without one.
func named(v any) string {
	if s := fmt.Sprint(v); strings.Contains(s, ":") {
		return s
	}
	return fmt.Sprint("own:", v)
}

// areas are squares of chunks that show every biome, feature and structure of the pack: the seed, the first chunk and how many there are on a side.
var areas = []area{{5, -12, 2, 6}, {1, 0, 0, 6}, {3, -12, 2, 6}, {1, 16, -9, 3}}

type area struct {
	seed int64
	x, z int32
	side int32
}

// stages are what a chunk has a fingerprint of, in the order in which it comes: what is wrong first is the reason for the rest.
var stages = [...]string{"biomes", "ground", "land", "things"}

// print is the fingerprint of a chunk.
type print struct {
	seed int64
	x, z int32
	of   [len(stages)]uint64
}

func (p print) String() string {
	return fmt.Sprintf("%d %d %d %x %x %x %x", p.seed, p.x, p.z, p.of[0], p.of[1], p.of[2], p.of[3])
}

func options(p pack, d *registry.Data, seed int64) chunks.Options {
	return chunks.Options{Seed: seed, Data: d, Files: p, Settings: "own:hills", Biomes: "overworld", Bottom: -64, Height: 256, Structures: p.names("structure_set"), Unfinished: true}
}

// make makes the chunks of an area, row after row, and gives each one to use when everything around it is decorated.
func (a area) make(t *testing.T, m *chunks.Maker, use func(c *feature.Chunk, ground uint64)) {
	t.Helper()
	type made struct {
		*feature.Chunk
		ground uint64
	}
	all := map[[2]int32]made{}
	nine := func(x, z int32) (around [9]*feature.Chunk) {
		for i := range around {
			at := [2]int32{x + int32(i%3) - 1, z + int32(i/3) - 1}
			c, ok := all[at]
			if !ok {
				c.Chunk = m.Ground(at[0], at[1])
				c.ground = oracle.Hash(c.States)
				all[at] = c
			}
			around[i] = c.Chunk
		}
		return around
	}
	for z := a.z - 1; z <= a.z+a.side; z++ {
		for x := a.x - 1; x <= a.x+a.side; x++ {
			m.Decorate(nine(x, z))
		}
	}
	for z := a.z; z < a.z+a.side; z++ {
		for x := a.x; x < a.x+a.side; x++ {
			c := all[[2]int32{x, z}]
			c.WakeOnce()
			use(c.Chunk, c.ground)
		}
	}
}

// TestOwnLand compares every chunk of the areas with its fingerprint.
func TestOwnLand(t *testing.T) {
	p, d := openPack(t)
	var mu sync.Mutex
	got := make([][]print, len(areas))
	blocks, begun := make([]bool, len(d.Blocks)), map[string]bool{}
	t.Run("areas", func(t *testing.T) {
		for i, a := range areas {
			t.Run(fmt.Sprint(a), func(t *testing.T) {
				t.Parallel()
				g, err := chunks.New(options(p, d, a.seed))
				if err != nil {
					t.Fatal(err)
				}
				m, err := g.NewMaker()
				if err != nil {
					t.Fatal(err)
				}
				a.make(t, m, func(c *feature.Chunk, ground uint64) {
					got[i] = append(got[i], print{a.seed, c.X, c.Z, [...]uint64{oracle.Hash(c.Biomes), ground, oracle.Hash(c.States), thingsOf(c)}})
					mu.Lock()
					defer mu.Unlock()
					for _, s := range c.States {
						blocks[d.States[s].Block] = true
					}
					for _, s := range m.Structures(c.X, c.Z) {
						begun[s.ID] = true
					}
				})
			})
		}
	})
	if t.Failed() {
		return
	}
	compare(t, slices.Concat(got...))
	// An area that does not show something would not notice when it changes.
	for _, id := range p.names("structure") {
		if !begun[id] {
			t.Errorf("none of the areas has %s", id)
		}
	}
	var shows []string
	if err := json.Unmarshal(p.files["shows"], &shows); err != nil {
		t.Fatal(err)
	}
	for _, name := range shows {
		if !blocks[d.ID("minecraft:block", key.MC(name))] {
			t.Errorf("none of the areas has %s", name)
		}
	}
	if testing.Verbose() {
		var l []string
		for i, is := range blocks {
			if is {
				l = append(l, strings.TrimPrefix(string(d.Blocks[i].Key), "minecraft:"))
			}
		}
		t.Log(l)
	}
}

// thingsOf is the fingerprint of what blocks hold, of the mobs, and of the blocks that are looked at again.
func thingsOf(c *feature.Chunk) uint64 {
	var l []string
	for _, k := range c.Tiles {
		l = append(l, fmt.Sprint(k.X, k.Y, k.Z, nbt.Format(k.Data)))
	}
	for _, b := range c.Beings {
		l = append(l, nbt.Format(b))
	}
	for _, k := range c.Ticks {
		l = append(l, fmt.Sprint(k))
	}
	slices.Sort(l)
	h := fnv.New64a()
	for _, one := range l {
		fmt.Fprintln(h, one)
	}
	return h.Sum64()
}

// compare reads the fingerprints that are kept, or writes them with the flag.
func compare(t *testing.T, got []print) {
	t.Helper()
	name := filepath.Join("testdata", "prints.txt")
	if *write {
		var b bytes.Buffer
		fmt.Fprintln(&b, "# seed, chunk, and the fingerprints of", strings.Join(stages[:], ", "))
		for _, p := range got {
			fmt.Fprintln(&b, p)
		}
		if err := os.WriteFile(name, b.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(raw), "\r", "")), "\n")[1:]
	if len(want) != len(got) {
		t.Fatalf("%d chunks have a fingerprint, want %d", len(want), len(got))
	}
	wrong := [len(stages)]int{}
	for i, line := range want {
		var w print
		if _, err := fmt.Sscanf(line, "%d %d %d %x %x %x %x", &w.seed, &w.x, &w.z, &w.of[0], &w.of[1], &w.of[2], &w.of[3]); err != nil {
			t.Fatalf("line %d: %v", i+2, err)
		}
		if w.seed != got[i].seed || w.x != got[i].x || w.z != got[i].z {
			t.Fatalf("line %d is of another chunk than %v", i+2, got[i])
		}
		for k := range stages {
			if w.of[k] != got[i].of[k] {
				if wrong[k]++; wrong[k] == 1 {
					t.Errorf("seed %d, chunk %d %d: the %s changed", w.seed, w.x, w.z, stages[k])
				}
				break // the rest follows from that
			}
		}
	}
	for k, n := range wrong {
		if n > 0 {
			t.Errorf("the %s of %d of %d chunks changed first. If that is meant to be, look whether the land is still that of the game (TestSealed and TestStandard of the chunks package) and write the fingerprints again: go test ./internal/domain/worldgen/ownland -write", stages[k], n, len(want))
		}
	}
}

// TestOwnGroundForMany lets many goroutines make the ground of the same chunks at once, as the server does. They get the same as one that works alone. What grows is left out, as it depends
// on which chunk comes first, so finished chunks are only asked for.
func TestOwnGroundForMany(t *testing.T) {
	p, d := openPack(t)
	g, err := chunks.New(options(p, d, 2))
	if err != nil {
		t.Fatal(err)
	}
	const side = 4
	var want [side * side]uint64
	var wg sync.WaitGroup
	for round := range 2 {
		for range 1 + 3*round { // first alone
			wg.Go(func() {
				m, err := g.NewMaker()
				if err != nil {
					t.Error(err)
					return
				}
				for i := range want {
					hash := oracle.Hash(m.Ground(int32(i%side), int32(i/side)).States)
					if round == 0 {
						want[i] = hash
					} else if hash != want[i] {
						t.Errorf("the ground of the chunk %d %d is another one", i%side, i/side)
					}
				}
			})
		}
		wg.Wait()
	}
	land := g.NewLand(100)
	for i := range int32(side * side) {
		wg.Go(func() {
			err := land.Chunk(t.Context(), i%side, i/side, func(c *feature.Chunk) error {
				if c.X != i%side || c.Z != i/side {
					t.Errorf("the chunk %d %d came for %d %d", c.X, c.Z, i%side, i/side)
				}
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
}
