package helper

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestOldThingsAreUpgraded(t *testing.T) {
	eachEdition(t, func(t *testing.T, e edition) {
		h := e.helper(t, nil)
		for _, c := range []struct {
			kind      port.OldKind
			from      int32
			old, want string
		}{
			{port.OldBlock, 1631, "minecraft:grass_path", "minecraft:dirt_path"},
			{port.OldBlock, 1631, "minecraft:cobblestone_wall[east=true,north=false,south=false,up=true,waterlogged=false,west=false]", "minecraft:cobblestone_wall[east=low,north=none,south=none,up=true,waterlogged=false,west=none]"},
			{port.OldBlock, 1631, "minecraft:stone_slab[type=top,waterlogged=false]", "minecraft:smooth_stone_slab[type=top,waterlogged=false]"},
			{port.OldBlock, 3700, "minecraft:oak_log[axis=x]", "minecraft:oak_log[axis=x]"},
			{port.OldItem, 1631, "minecraft:sign", "minecraft:oak_sign"},
			{port.OldBiome, 1631, "minecraft:swampland", "minecraft:swamp"},
			{port.OldBiome, 2800, "minecraft:mountains", "minecraft:windswept_hills"},
		} {
			for range 2 {
				got, err := h.Fix(t.Context(), c.kind, c.from, []byte(c.old))
				if err != nil || string(got) != c.want {
					t.Errorf("%s of version %d became %s (%v), want %s", c.old, c.from, got, err, c.want)
				}
			}
		}
		chest := decoded(t, fixed(t, h, port.OldBlockEntity, 3465, `{id:"minecraft:chest",x:1,y:2,z:3,Items:[{Slot:4b,id:"minecraft:iron_sword",Count:1b,tag:{Damage:7}}]}`), nil)
		if v := at(t, chest, "Items", 0, "components", "minecraft:damage"); v != int32(7) {
			t.Errorf("the sword has the damage %v in %s", v, nbt.Format(chest))
		}
		horse := decoded(t, fixed(t, h, port.OldEntity, 3465, `{id:"minecraft:horse",Pos:[0d,0d,0d],Passengers:[{id:"minecraft:zombie",HandItems:[{id:"minecraft:iron_sword",Count:1b},{}]}]}`), nil)
		if v := at(t, horse, "Passengers", 0, "equipment", "mainhand", "id"); v != "minecraft:iron_sword" {
			t.Errorf("the rider holds %v in %s", v, nbt.Format(horse))
		}
		must(t, h.Close())

		// The names are known without the game from now on.
		again := e.helper(t, func(o *Options) { o.Dir, o.EULAAccepted = h.o.Dir, false })
		if got, err := again.Fix(t.Context(), port.OldBlock, 1631, []byte("minecraft:grass_path")); err != nil || string(got) != "minecraft:dirt_path" {
			t.Errorf("a known name became %s (%v)", got, err)
		}
	})
}

func fixed(tb testing.TB, h *Helper, kind port.OldKind, from int32, thing string) []byte {
	tb.Helper()
	data, err := h.Fix(tb.Context(), kind, from, nbt.Encode(nil, "", snbt(tb, thing)))
	must(tb, err)
	return data
}

func TestNamesOfAnotherVersionAreForgotten(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "deep")
	of := func(version int32) *names {
		return newNames(dir, &registry.Data{Version: registry.Version{Data: version}})
	}
	n := of(5)
	must(t, n.add(port.OldItem, 3, "a:b", "a:c"))
	must(t, n.add(port.OldBlock, 3, "a:b[c=d]", "a:e"))
	must(t, n.add(port.OldBlock, 3, "a:\n", "a:e"))
	for version, want := range map[int32]string{5: "a:e", 6: ""} {
		if got, _ := of(version).find(port.OldBlock, 3, "a:b[c=d]"); got != want {
			t.Errorf("version %d knows %q, want %q", version, got, want)
		}
	}
	must(t, of(6).add(port.OldItem, 3, "a:b", "a:d"))
	text, err := os.ReadFile(n.file)
	must(t, err)
	if strings.Count(string(text), "\n") != 2 {
		t.Errorf("the file is %q", text)
	}
}

// TestRemade has a chunk made once more after the world has been changed, with the seed of the world and with another one.
func TestRemade(t *testing.T) {
	const overworld = key.Key("minecraft:overworld")
	eachEdition(t, func(t *testing.T, e edition) {
		h := e.helper(t, nil)
		settings, level := e.settings(t, filepath.Join(t.TempDir(), "world"))
		root := t.TempDir()
		must(t, h.Open(World{Dir: root, Folder: func(name key.Key) string {
			return filepath.Join(root, filepath.Base(filepath.FromSlash(string(name[10:]))))
		}, Settings: settings, Level: level}))
		d := dimension(t, e.data, overworld)
		p := geom.ChunkPos{X: 3, Z: -2}
		first, _, err := h.Generate(t.Context(), d, p)
		must(t, err)
		defer first.Release()
		differs := func(seed *int64) (n int) {
			c, err := h.Remake(t.Context(), d, seed, p)
			must(t, err)
			defer c.Release()
			for i := range int(d.Sections) {
				for k := range 4096 {
					if c.StateAt(i+1, k) != first.StateAt(i+1, k) {
						n++
					}
				}
			}
			return n
		}
		if n := differs(nil); n > 200 { // features of neighbours depend on the order in which chunks are made
			t.Errorf("%d blocks are not as they were", n)
		}
		other := int64(987654321)
		if n := differs(&other); n < 200 {
			t.Errorf("with another seed only %d blocks differ", n)
		}
		if len(h.twins.known) != 2 {
			t.Errorf("there are %d twins", len(h.twins.known))
		}
	})
}
