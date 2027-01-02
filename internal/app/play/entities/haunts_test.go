package entities

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// builds lets a structure of some pieces start in the chunk at -1 -1 and be known in all others around, the way saved chunks tell it.
func (b *lab) builds(name string, pieces ...[]int32) {
	children := nbt.NewList(nbt.CompoundKind)
	for _, box := range pieces {
		children.Append(nbt.NewCompound().Put("BB", box))
	}
	for x := int32(-4); x < 4; x++ {
		for z := int32(-4); z < 4; z++ {
			saved := nbt.NewCompound().Put("References", nbt.NewCompound().Put("minecraft:mineshaft", []int64{5}).Put(name, []int64{-1}))
			b.level.Blocks.Column(geom.ChunkPos{X: x, Z: z}).Extra = nbt.NewCompound().Put("structures", saved)
		}
	}
	saved, _ := b.level.Blocks.Column(geom.ChunkPos{X: -1, Z: -1}).Extra.Compound("structures")
	saved.Put("starts", nbt.NewCompound().Put(name, nbt.NewCompound().Put("id", name).Put("Children", children)))
}

func TestSpawnListsOfStructures(t *testing.T) {
	biome := "minecraft:zombie"
	halls := []string{"minecraft:blaze", "minecraft:zombified_piglin", "minecraft:wither_skeleton", "minecraft:skeleton", "minecraft:magma_cube"}
	for _, x := range []struct {
		structure, group string
		at               geom.BlockPos
		ground           string
		want             []string
	}{
		{"fortress", "monster", geom.BlockPos{X: 2, Y: 64, Z: 2}, "grass_block", halls},
		{"fortress", "monster", geom.BlockPos{X: 10, Y: 64, Z: 2}, "nether_bricks", halls},
		{"fortress", "monster", geom.BlockPos{X: 10, Y: 64, Z: 2}, "grass_block", []string{biome}},
		{"fortress", "monster", geom.BlockPos{X: 21, Y: 64, Z: 2}, "nether_bricks", []string{biome}},
		{"fortress", "creature", geom.BlockPos{X: 2, Y: 64, Z: 2}, "grass_block", []string{"minecraft:cow"}},
		{"swamp_hut", "monster", geom.BlockPos{X: 2, Y: 64, Z: 2}, "grass_block", []string{"minecraft:witch"}},
		{"swamp_hut", "monster", geom.BlockPos{X: 10, Y: 64, Z: 2}, "grass_block", []string{biome}},
		{"monument", "monster", geom.BlockPos{X: 10, Y: 64, Z: 2}, "grass_block", []string{"minecraft:guardian"}},
		{"monument", "monster", geom.BlockPos{X: 21, Y: 64, Z: 2}, "grass_block", []string{biome}},
		{"pillager_outpost", "monster", geom.BlockPos{X: 32, Y: 64, Z: 2}, "grass_block", []string{"minecraft:pillager"}}, // 12 blocks around it
		{"pillager_outpost", "monster", geom.BlockPos{X: 33, Y: 64, Z: 2}, "grass_block", []string{biome}},
		{"ancient_city", "monster", geom.BlockPos{X: 10, Y: 64, Z: 2}, "grass_block", nil},
		{"trial_chambers", "monster", geom.BlockPos{X: 2, Y: 64, Z: 2}, "grass_block", nil},
		{"trial_chambers", "monster", geom.BlockPos{X: 10, Y: 64, Z: 2}, "grass_block", []string{biome}},
		{"village_plains", "monster", geom.BlockPos{X: 2, Y: 64, Z: 2}, "grass_block", []string{biome}},
	} {
		inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
			b.builds("minecraft:"+x.structure, []int32{0, 60, 0, 4, 70, 4}, []int32{16, 60, 0, 20, 70, 4})
			b.blocks.Put(x.at.X, x.at.Y-1, x.at.Z, x.ground)
			group := uint8(slices.IndexFunc(b.data.Categories, func(c registry.Category) bool { return c.Name == x.group }))
			own := b.habitatOf(map[string][]spawnEntry{"monster": {{Type: biome, Weight: 1}}, "creature": {{Type: "minecraft:cow", Weight: 1}}})
			var got []string
			for _, y := range b.haunted(b.rooms[0], &own, group, x.at).spawns[group] {
				if y.kind != registry.None {
					got = append(got, string(b.data.Entities[y.kind].Key))
				}
			}
			slices.Sort(got)
			want := slices.Sorted(slices.Values(x.want))
			if !slices.Equal(got, want) {
				t.Errorf("%s in and around %s at %d on %s: %v, not %v", x.group, x.structure, x.at.X, x.ground, got, want)
			}
		})
	}
}

// TestFortressHasItsOwnMonsters lets time pass around a fortress that lies in a biome of cows and zombies.
func TestFortressHasItsOwnMonsters(t *testing.T) {
	b := newWild(t, `{"spawners": {"monster": [{"type": "minecraft:zombie", "weight": 1, "minCount": 4, "maxCount": 4}]}}`, &testSky{darkness: night})
	b.haunts = map[string]*haunt{fortress: {habitat: b.habitatOf(map[string][]spawnEntry{"monster": {{Type: "minecraft:spider", Weight: 1, MinCount: 4, MaxCount: 4}}}), parts: 1}}
	b.place(-192, 60, -192, 191, 63, 191, "stone")
	b.light(64)
	b.builds(fortress, []int32{-60, 60, -60, 60, 70, -30})
	b.join("Anna", 0.5, 64, 0.5)
	b.appearFor(1600)
	spiders, zombies := b.of("spider"), b.of("zombie")
	if len(spiders) == 0 || len(zombies) == 0 {
		t.Fatalf("%d spiders and %d zombies", len(spiders), len(zombies))
	}
	inside := func(e *entity.Entity) bool {
		return e.Body.Pos.X > -60 && e.Body.Pos.X < 61 && e.Body.Pos.Z > -60 && e.Body.Pos.Z < -29
	}
	if slices.ContainsFunc(zombies, inside) || slices.ContainsFunc(spiders, func(e *entity.Entity) bool { return !inside(e) }) {
		t.Error("the biome and the fortress mix their monsters")
	}
}

// TestFortressInBarrenLand has a fortress where the biomes around know no monsters.
func TestFortressInBarrenLand(t *testing.T) {
	b := newWild(t, `{"spawners": {"monster": []}}`, &testSky{darkness: night})
	b.haunts = map[string]*haunt{fortress: {habitat: b.habitatOf(map[string][]spawnEntry{"monster": {{Type: "minecraft:spider", Weight: 1, MinCount: 4, MaxCount: 4}}}), parts: 1}}
	b.place(-192, 60, -192, 191, 63, 191, "stone")
	b.light(64)
	b.builds(fortress, []int32{-60, 60, -60, 60, 70, -30})
	b.join("Anna", 0.5, 64, 0.5)
	if b.appearFor(1600); len(b.of("spider")) == 0 {
		t.Error("nobody lives there")
	}
}

// TestStructuresCountFarFromTheirStart: who is at the far end of a fortress may never come near to the chunk in which it begins.
func TestStructuresCountFarFromTheirStart(t *testing.T) {
	b := newWild(t, `{"spawners": {"monster": [{"type": "minecraft:zombie", "weight": 1, "minCount": 4, "maxCount": 4}]}}`, &testSky{darkness: night})
	b.haunts = map[string]*haunt{fortress: {habitat: b.habitatOf(map[string][]spawnEntry{"monster": {{Type: "minecraft:spider", Weight: 1, MinCount: 4, MaxCount: 4}}}), parts: 1}}
	b.builds(fortress, []int32{-16, 60, -16, -1, 70, -1}, []int32{32, 60, 32, 47, 70, 47})
	w, start, far := b.level.Blocks.(*world.World), geom.ChunkPos{X: -1, Z: -1}, geom.ChunkPos{X: 2, Z: 2}
	c := w.Dim.NewColumn(far)
	c.Extra = w.Column(far).Extra
	w.Remove(far)
	if err := w.Add(c); err != nil {
		t.Fatal(err)
	}
	biome := &b.habitats[0]
	for _, loaded := range []bool{true, false} {
		if !loaded {
			w.Remove(start)
		}
		for _, x := range []struct {
			at   geom.BlockPos
			want *habitat
		}{{geom.BlockPos{X: 40, Y: 64, Z: 40}, &b.haunts[fortress].habitat}, {geom.BlockPos{X: 40, Y: 71, Z: 40}, biome}} {
			if b.haunted(b.rooms[0], biome, 0, x.at) != x.want {
				t.Errorf("the wrong beings at %v, start loaded: %v", x.at, loaded)
			}
		}
	}
}

func TestBeingsOfStructuresAppear(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		w := &b.workers[0]
		w.enter(b.Entities, b.rooms[0])
		b.look(b.rooms[0])
		b.blocks.Fill(-20, 56, -20, 20, 62, 20, "water")
		b.blocks.Fill(-20, 63, -20, 20, 63, 20, "air")
		c := b.level.Blocks.Column(geom.ChunkPos{})
		c.LightValid = true
		often := func(name string, at geom.BlockPos) (n int) {
			kind := b.Types.ID(key.MC(name))
			for i := range 1000 {
				d := dice(i * 7919)
				if d.next(); w.suits(&d, kind, at, 30*30) {
					n++
				}
			}
			return n
		}
		if n := often("guardian", geom.BlockPos{X: 2, Y: 58, Z: 2}); n < 20 || n > 90 {
			t.Errorf("%d of 1000 guardians appear in the open sea, not one of 20", n)
		}
		b.blocks.Put(2, 61, 2, "stone")
		equal(t, "guardians below a roof", often("guardian", geom.BlockPos{X: 2, Y: 58, Z: 2}), 1000)
		equal(t, "guardians right above the ground", often("guardian", geom.BlockPos{X: 2, Y: 56, Z: 2}), 0)
		b.blocks.Fill(0, 70, 0, 15, 70, 15, "stone")
		equal(t, "pillagers", often("pillager", geom.BlockPos{X: 8, Y: 71, Z: 8}), 1000)
		equal(t, "wither skeletons", often("wither_skeleton", geom.BlockPos{X: 8, Y: 71, Z: 8}) > 0, true)
		b.blocks.Put(8, 73, 8, "stone")
		equal(t, "wither skeletons in a room of two blocks", often("wither_skeleton", geom.BlockPos{X: 8, Y: 71, Z: 8}), 0)
	})
}

// TestStructuresThatNobodyUnderstands has a datapack with numbers of monsters that no version knows.
func TestStructuresThatNobodyUnderstands(t *testing.T) {
	d := loadPack(t, "26.4.1")
	files, dir := d.Files, d.Dir
	const odd = "data/a/worldgen/structure/odd.json"
	d.Files = func(path string) ([]byte, bool) {
		if path == odd {
			return []byte(`{"spawn_overrides": {"monster": {"bounding_box": "piece", "spawns": [{"type": "zombie", "weight": 1, "count": "many"}]}}}`), true
		}
		return files(path)
	}
	d.Dir = func(prefix string) []string { return append([]string{odd}, dir(prefix)...) }
	var warned []string
	b := newLabWith(t, d, func(e *Env) { e.Warn = func(err error) { warned = append(warned, err.Error()) } })
	equal(t, "warnings", len(warned) == 1 && strings.Contains(warned[0], odd), true)
	equal(t, "others are known", b.haunts["a:odd"] == nil && b.haunts[fortress] != nil, true)
}
