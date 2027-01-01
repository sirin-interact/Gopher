package chunks

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

func bindTest(t testing.TB, d *registry.Data, dim *world.Dimension) *offheap.Arena[world.Class, world.Ref] {
	t.Helper()
	arena, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	must(t, err)
	t.Cleanup(func() { must(t, arena.Close()) })
	states, err := world.NewStates(d)
	must(t, err)
	must(t, dim.Bind(arena, states))
	return arena
}

func generate(t testing.TB, f *Flat, dim *world.Dimension, p geom.ChunkPos) *world.Column {
	t.Helper()
	c, mobs, err := f.Generate(t.Context(), dim, p)
	must(t, err)
	if len(mobs) != 0 || c.Pos != p || c.Status != world.Full {
		t.Fatalf("got chunk %v, status %d, %d entities", c.Pos, c.Status, len(mobs))
	}
	return c
}

func TestFlatLayers(t *testing.T) {
	d := testData()
	dim := &world.Dimension{Key: "minecraft:overworld", MinY: -64, Sections: 24, SkyLight: true}
	arena := bindTest(t, d, dim)
	for _, c := range []struct {
		name, settings string
		want           []registry.State // from the bottom
		biome          registry.ID
	}{
		{"default", "", []registry.State{bedrock, dirt, dirt, grass}, 1},
		{"empty object", " {} ", []registry.State{bedrock, dirt, dirt, grass}, 1},
		{"own layers", `{"biome":"desert","layers":[{"block":"stone","height":18},{"block":"minecraft:air","height":2},{"block":"minecraft:dirt","height":1}]}`,
			append(append(repeat(stone, 18), air, air), dirt), 0},
		{"air on top", `{"layers":[{"height":1,"block":"minecraft:stone"},{"height":300,"block":"minecraft:air"}]}`, []registry.State{stone}, 1},
		{"higher than the world", `{"layers":[{"height":4064,"block":"minecraft:stone"}],"structure_overrides":[]}`, repeat(stone, 384), 1},
		{"nothing", `{"layers":[],"biome":"minecraft:the_void"}`, nil, 2},
		{"features of a void without its biome", `{"layers":[{"block":"minecraft:air","height":1}],"features":true}`, nil, 1},
	} {
		f, err := ParseFlat(d, c.settings)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		col := generate(t, f, dim, at(-3, 5))
		for rel := range dim.Height() {
			want := registry.State(air)
			if int(rel) < len(c.want) {
				want = c.want[rel]
			}
			for _, xz := range [][2]int32{{0, 0}, {15, 15}, {7, 3}} {
				if got := col.Get(xz[0], dim.MinY+rel, xz[1]); got != want {
					t.Fatalf("%s: block %d above the bottom is %d, want %d", c.name, rel, got, want)
				}
			}
		}
		for _, kind := range []uint8{world.WorldSurface, world.OceanFloor, world.MotionBlocking, world.MotionBlockingNoLeaves} {
			if got := col.Height(kind, 4, 9); got != dim.MinY+int32(min(len(c.want), int(dim.Height()))) {
				t.Fatalf("%s: height map %d is %d", c.name, kind, got)
			}
		}
		if low, high := col.Biome(0, -64, 0), col.Biome(9, 319, 9); low != c.biome || high != c.biome {
			t.Fatalf("%s: biomes %d and %d, want %d", c.name, low, high, c.biome)
		}
		col.Release()
	}
	arena.Reclaim()
	if s := arena.Stats(); s.Used != 0 {
		t.Fatalf("%d bytes leaked", s.Used)
	}
}

func repeat(s registry.State, n int) (list []registry.State) {
	for range n {
		list = append(list, s)
	}
	return list
}

func TestVoidHasAPlatform(t *testing.T) {
	d := testData()
	dim := &world.Dimension{Key: "minecraft:overworld", MinY: -64, Sections: 4, SkyLight: true}
	bindTest(t, d, dim)
	f, err := NewVoid(d)
	must(t, err)
	if f.Structures() {
		t.Error("a void has no structures")
	}
	blocks := map[registry.State]int{}
	for x := int32(-3); x <= 3; x++ {
		for z := int32(-3); z <= 3; z++ {
			c := generate(t, f, dim, at(x, z))
			for y := dim.MinY; y < 0; y++ {
				for i := range int32(256) {
					bx, bz := x*16+i&15, z*16+i>>4
					s := c.Get(bx, y, bz)
					if s == air {
						continue
					}
					blocks[s]++
					if y != -61 || bx < -8 || bx > 24 || bz < -8 || bz > 24 {
						t.Fatalf("block %d at %d %d %d", s, bx, y, bz)
					}
					if (s == cobblestone) != (bx == 8 && bz == 8) {
						t.Fatalf("block %d at %d %d", s, bx, bz)
					}
				}
			}
		}
	}
	if blocks[stone] != 33*33-1 || blocks[cobblestone] != 1 {
		t.Fatalf("the platform has %v", blocks)
	}
}

func TestFlatSettingsThatCannotWork(t *testing.T) {
	d := testData()
	for settings, want := range map[string]string{
		`{`:                            "generator-settings",
		`{"layers":"stone"}`:           "generator-settings",
		`{"biome":"minecraft:plains"}`: "no layers",
		`{"layers":[{"block":"minecraft:cheese","height":1}]}`:                                    "minecraft:cheese",
		`{"layers":[{"height":1}]}`:                                                               "layer 1",
		`{"layers":[{"block":"stone","height":-1}]}`:                                              "4064",
		`{"layers":[{"block":"stone","height":4000},{"block":"dirt","height":65}]}`:               "4064",
		`{"layers":[{"block":"dirt","height":1},{"block":"stone","height":9223372036854775807}]}`: "4064",
		`{"layers":[{"block":"stone","height":1}],"biome":"minecraft:cheese"}`:                    "minecraft:cheese",
		`{"layers":[{"block":"stone","height":1}],"lakes":true}`:                                  "lakes",
		`{"layers":[{"block":"stone","height":1}],"features":true,"biome":"desert"}`:              "minecraft:desert",
	} {
		if _, err := ParseFlat(d, settings); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: got error %v, want one about %s", settings, err, want)
		}
	}
}

func TestReadFlatEqualsParseFlat(t *testing.T) {
	d := testData()
	saved, err := nbt.Parse(`{biome:"minecraft:desert",features:0b,lakes:0b,layers:[{block:"minecraft:stone",height:3},{block:"minecraft:dirt",height:1}],structure_overrides:[]}`)
	must(t, err)
	f, err := ReadFlat(d, saved.(*nbt.Compound))
	must(t, err)
	if len(f.layers) != 4 || f.layers[3] != dirt || f.biome != 0 || f.Structures() {
		t.Fatalf("read %+v", f)
	}
	for text, structures := range map[string]bool{
		`{layers:[],structure_overrides:"#minecraft:village"}`:   true,
		`{layers:[],structure_overrides:["minecraft:villages"]}`: true,
		`{layers:[]}`: true,
	} {
		saved, err := nbt.Parse(text)
		must(t, err)
		if f, err = ReadFlat(d, saved.(*nbt.Compound)); err != nil || f.Structures() != structures {
			t.Errorf("%s: %+v, %v", text, f, err)
		}
	}
	if _, err := ReadFlat(d, nbt.NewCompound()); err == nil {
		t.Error("settings without layers were accepted")
	}
}

// TestStructuresOfFlatSettings: nobody loses what he has asked for, or what the game gives to those who say nothing.
func TestStructuresOfFlatSettings(t *testing.T) {
	d := testData()
	for settings, want := range map[string]string{
		``: `["minecraft:strongholds","minecraft:villages"]`,
		`{"layers":[{"block":"stone","height":1}]}`:                                            ``,
		`{"layers":[{"block":"stone","height":1}],"structure_overrides":"minecraft:villages"}`: `"minecraft:villages"`,
		`{"layers":[{"block":"stone","height":1}],"structure_overrides":["villages"]}`:         `["minecraft:villages"]`,
		`{"layers":[{"block":"stone","height":1}],"structure_overrides":[]}`:                   `[]`,
	} {
		saved, err := FlatSettings(settings)
		must(t, err)
		got := ""
		if v, ok := saved.Get("structure_overrides"); ok {
			got = nbt.Format(v)
		}
		if got != want {
			t.Errorf("%s: saved %s", settings, got)
		}
		if f, err := ReadFlat(d, saved); err != nil || f.Structures() != (want != "[]") {
			t.Errorf("%s: %+v, %v", settings, f, err)
		}
	}
	saved, err := FlatSettings(`{"layers":[{"block":"air","height":1}],"biome":"the_void"}`)
	must(t, err)
	if f, err := ReadFlat(d, saved); err != nil || f.Structures() {
		t.Errorf("the void: %+v, %v", f, err)
	}
}

// TestPresetsOfRealVersions reads the presets of the create world screen from extracted packs.
func TestPresetsOfRealVersions(t *testing.T) {
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	packs, err := filepath.Glob(filepath.Join(dir, "*.gvp"))
	must(t, err)
	if len(packs) == 0 {
		t.Fatalf("no packs in %s", dir)
	}
	for _, pack := range packs {
		d, err := versionpack.Load(versionpack.Options{Pack: pack, Bundle: pack + "d"})
		must(t, err)
		dim := &world.Dimension{Key: "minecraft:overworld", MinY: -64, Sections: 24, SkyLight: true}
		bindTest(t, d, dim)
		f, err := ParseFlat(d, "")
		must(t, err)
		c := generate(t, f, dim, at(0, 0))
		var got []key.Key
		for y := int32(-64); y < -59; y++ {
			got = append(got, d.BlockOf(c.Get(0, y, 0)).Key)
		}
		if strings.Join(names(got), " ") != "minecraft:bedrock minecraft:dirt minecraft:dirt minecraft:grass_block minecraft:air" {
			t.Errorf("%s: the default has %v", d.Version.Name, got)
		}
		if biome := d.Reg["minecraft:worldgen/biome"].Key(c.Biome(0, 0, 0)); biome != "minecraft:plains" {
			t.Errorf("%s: the default has biome %s", d.Version.Name, biome)
		}
		if _, err := NewVoid(d); err != nil {
			t.Errorf("%s: %v", d.Version.Name, err)
		}
		presets, refused := 0, 0
		for _, path := range d.Dir("data/minecraft/worldgen/flat_level_generator_preset/") {
			text, _ := d.Files(path)
			set, err := presetSettings(text)
			must(t, err)
			presets++
			if _, err := ParseFlat(d, set); err != nil {
				if !strings.Contains(err.Error(), "Minecraft's own generator") {
					t.Errorf("%s %s: %v", d.Version.Name, path, err)
				}
				refused++
			}
		}
		if presets < 9 || refused >= presets {
			t.Errorf("%s: %d of %d presets are refused", d.Version.Name, refused, presets)
		}
		t.Logf("%s: %d presets, %d need features", d.Version.Name, presets, refused)
	}
}

func presetSettings(preset []byte) (string, error) {
	var file struct{ Settings json.RawMessage }
	err := json.Unmarshal(preset, &file)
	return string(file.Settings), err
}

func names(keys []key.Key) (list []string) {
	for _, k := range keys {
		list = append(list, string(k))
	}
	return list
}

func BenchmarkFlat(b *testing.B) {
	d := testData()
	dim := &world.Dimension{Key: "minecraft:overworld", MinY: -64, Sections: 24, SkyLight: true}
	arena := bindTest(b, d, dim)
	f, err := ParseFlat(d, "")
	must(b, err)
	for b.Loop() {
		c := generate(b, f, dim, at(0, 0))
		c.Release()
		arena.Reclaim()
	}
}

// FuzzFlat reads generator-settings as somebody has written them, and once more from the world that was made with them.
func FuzzFlat(f *testing.F) {
	d := testData()
	dim := &world.Dimension{Key: "minecraft:overworld", MinY: -64, Sections: 24, SkyLight: true}
	arena := bindTest(f, d, dim)
	f.Add(`{"biome":"desert","layers":[{"block":"stone","height":18},{"block":"minecraft:air","height":2}],"structure_overrides":["a","minecraft:b"],"lakes":false}`)
	f.Add(`{"layers":[{"height":2147483648,"block":"minecraft:stone"},{"height":-1}],"features":true,"structure_overrides":{}}`)
	f.Fuzz(func(t *testing.T, settings string) {
		first, err := ParseFlat(d, settings)
		saved, broken := FlatSettings(settings)
		if broken != nil {
			if err == nil {
				t.Errorf("cannot be saved: %v", broken)
			}
			return
		}
		if layers, _ := saved.List("layers"); layers.Len() == 0 {
			return // without any, only one of the two complains
		}
		again, errAgain := ReadFlat(d, saved)
		if (err == nil) != (errAgain == nil) {
			t.Fatalf("%q: %v, and from the saved world: %v", settings, err, errAgain)
		}
		if err != nil {
			return
		}
		a, b := generate(t, first, dim, geom.ChunkPos{}), generate(t, again, dim, geom.ChunkPos{})
		for y := range int32(24 * 16) {
			if a.Get(0, y-64, 0) != b.Get(0, y-64, 0) {
				t.Fatalf("%q: another block at height %d", settings, y)
			}
		}
		a.Release()
		b.Release()
		arena.Reclaim()
	})
}
