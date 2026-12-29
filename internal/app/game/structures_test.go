package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/structure"
)

func TestStructuresOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		r.must("op Alice")
		r.must("gamemode creative Alice")
		o := block.At(a.at())
		spot := func(x, y, z int32) geom.BlockPos { return geom.BlockPos{X: o.X + x, Y: o.Y + y, Z: o.Z + z} }
		words := func(p geom.BlockPos) string { return fmt.Sprintf("%d %d %d", p.X, p.Y, p.Z) }
		is := func(p geom.BlockPos, what string) {
			t.Helper()
			if said := r.run("execute if block " + words(p) + " minecraft:" + what); !strings.Contains(said, "passed") {
				t.Errorf("there is no %s at %v", what, p)
			}
		}
		count := func(kind string) (n int) {
			r.do(func() {
				for e := range r.main().level.Ents.(*entity.Index).All() {
					if string(r.data.Entities[e.Type].Key) == "minecraft:"+kind {
						n++
					}
				}
			})
			return n
		}
		work := func(m in.StructureBlock, hears string) {
			t.Helper()
			a.push(m)
			r.until(hears, func() bool { a.settle(); return a.hears("structure_block." + hears) })
		}

		// A small house: stairs, a chest with something in it, a torch on a wall and a cow.
		r.must("setblock " + words(spot(2, 0, 2)) + " minecraft:oak_stairs[facing=north]")
		r.must("setblock " + words(spot(3, 0, 2)) + ` minecraft:chest[facing=north]{Items:[{Slot:3b,id:"minecraft:diamond",count:2}]}`)
		r.must("setblock " + words(spot(2, 1, 3)) + " minecraft:stone")
		r.must("setblock " + words(spot(3, 1, 3)) + " minecraft:wall_torch[facing=east]")
		r.must("setblock " + words(spot(3, 0, 3)) + " minecraft:structure_void")
		r.must("summon cow " + words(spot(4, 0, 3)) + " {NoAI:1b}")

		maker, corner := spot(1, 0, 1), spot(5, 2, 4)
		r.must("setblock " + words(maker) + " minecraft:structure_block")
		r.must("setblock " + words(corner) + ` minecraft:structure_block[mode=corner]{name:"test:house",mode:"CORNER"}`)
		save := in.StructureBlock{Pos: maker, Mode: 0, Name: "test:house", Beings: true, Integrity: 1}
		save.Deed = 1
		work(save, "save_failure")
		save.Deed = 3
		work(save, "size_success")
		save.Offset, save.Size, save.Deed = [3]int8{1, 1, 1}, [3]int8{3, 1, 2}, 0
		is(maker, "structure_block{sizeX:3,sizeY:1,sizeZ:2,posY:1}")
		r.must("setblock " + words(corner) + " minecraft:air")
		r.must("setblock " + words(spot(5, 3, 4)) + ` minecraft:structure_block[mode=corner]{name:"test:house",mode:"CORNER"}`)
		r.must("setblock " + words(spot(1, -1, 1)) + ` minecraft:structure_block[mode=corner]{name:"test:house",mode:"CORNER"}`)
		save.Deed = 3
		work(save, "size_success")
		is(maker, "structure_block{sizeX:3,sizeY:3,sizeZ:2,posY:0}")
		save.Offset, save.Size, save.Deed = [3]int8{1, 0, 1}, [3]int8{3, 3, 2}, 1
		work(save, "save_success")
		if file, _ := r.disk.levels.ReadStructure("test:house"); file == nil {
			t.Fatal("there is no file")
		}

		// Turned by a quarter, the corner of the house is in the north east.
		cows := count("cow")
		r.must("place template test:house " + words(spot(-3, 0, -6)) + " clockwise_90")
		is(spot(-3, 0, -6), "oak_stairs[facing=east]")
		is(spot(-3, 0, -5), `chest[facing=east]{Items:[{Slot:3b,id:"minecraft:diamond",count:2}]}`)
		is(spot(-4, 1, -5), "wall_torch[facing=south]")
		if now := count("cow"); now != cows+1 {
			t.Errorf("%d cows, want %d", now, cows+1)
		}
		if said := r.run("place template test:nothing"); !strings.Contains(said, "no template") {
			t.Errorf("a missing structure: %s", said)
		}
		if said := r.run("place template test:house 100000 0 0"); !strings.Contains(said, "not loaded") {
			t.Errorf("a place that is not loaded: %s", said)
		}

		// A structure block prepares its size first. With power it loads at once.
		loader := spot(-8, 0, 2)
		r.must("setblock " + words(loader) + " minecraft:structure_block")
		r.must("tp Alice " + words(spot(-6, 0, 2)))
		a.settle()
		load := in.StructureBlock{Pos: loader, Mode: 1, Name: "test:house", Offset: [3]int8{0, 3, 0}, Mirror: 2, Integrity: 1, Deed: 2}
		work(load, "load_prepare")
		is(loader, "structure_block{sizeX:3}")
		load.Size = [3]int8{3, 3, 2}
		work(load, "load_success")
		is(spot(-9, 3, 2), "chest[facing=north]")
		is(spot(-8, 3, 2), "oak_stairs[facing=north]")
		is(spot(-9, 4, 3), "wall_torch[facing=west]")
		r.must("fill " + words(spot(-10, 3, 2)) + " " + words(spot(-8, 5, 3)) + " minecraft:air")
		r.must("setblock " + words(spot(-8, 0, 3)) + " minecraft:redstone_block")
		is(spot(-9, 3, 2), "chest")

		// Water stays in what can hold it.
		r.must("setblock " + words(spot(6, 0, -6)) + " minecraft:water")
		r.must("place template test:house " + words(spot(6, 0, -6)))
		is(spot(6, 0, -6), "oak_stairs[waterlogged=true]")

		// The game has structures of its own, and chests in them get another seed each time.
		r.must("place template village/plains/houses/plains_small_house_1 " + words(spot(-12, 0, -14)))
		if said := r.run("place template igloo/top " + words(spot(4, 0, -14)) + " none none 0.0"); !strings.Contains(said, "Loaded template") {
			t.Error(said)
		}
		is(spot(6, 0, -12), "air")
	})
}

// A structure with more blocks than a tick has time for comes in several ticks, and the next one waits for it.
func TestLargeStructures(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		r.join("Alice")
		const side = 48
		low := geom.BlockPos{X: -24, Y: 4, Z: -24}
		r.do(func() {
			l := r.main().level
			stone, _ := r.blocks.Table().Find("minecraft:stone")
			dirt, _ := r.blocks.Table().Find("minecraft:dirt")
			cube := &structure.Structure{Size: geom.BlockPos{X: side, Y: side, Z: side}, Palettes: [][]registry.State{{stone}}}
			for i := range int32(side * side * side) {
				cube.Cells = append(cube.Cells, structure.Cell{At: geom.BlockPos{X: i % side, Y: i / side / side, Z: i / side % side}})
			}
			small := &structure.Structure{Size: geom.BlockPos{X: 1, Y: 1, Z: 1}, Palettes: [][]registry.State{{dirt}}, Cells: []structure.Cell{{}}}
			ends := 0
			r.blocks.Lay(l, cube, structure.Order{At: low, Integrity: 1}, func() { ends++ })
			r.blocks.Lay(l, small, structure.Order{At: low, Integrity: 1}, func() { ends++ })
			if first, _ := l.Blocks.Get(low); first != stone || ends != 0 {
				t.Errorf("%d structures ended at once, and the first block is %d", ends, first)
			}
			if last, _ := l.Blocks.Get(geom.BlockPos{X: low.X, Y: low.Y + side - 1, Z: low.Z}); last == stone {
				t.Error("everything came in one tick")
			}
		})
		r.until("both structures", func() bool { return r.data.BlockOf(r.block(low)).Key == "minecraft:dirt" })
		r.do(func() {
			s := r.capture(r.main().level, low, geom.BlockPos{X: side, Y: side, Z: side}, true)
			if len(s.Cells) != side*side*side || len(s.Palettes[0]) != 2 {
				t.Errorf("%d blocks of %d kinds", len(s.Cells), len(s.Palettes[0]))
			}
		})
	})
}
