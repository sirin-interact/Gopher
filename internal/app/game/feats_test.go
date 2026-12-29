package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestFeatsOfEveryVersion(t *testing.T) {
	haste = 4
	defer func() { haste = 1 }()
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		at := block.At(a.at())
		place := func(dx, dy, dz int32) string { return fmt.Sprintf("%d %d %d", at.X+dx, at.Y+dy, at.Z+dz) }
		earned := func(name key.Key) {
			t.Helper()
			said := ""
			for range 15 {
				a.wait(8)
				if said = r.run(fmt.Sprintf("execute if entity @a[name=Alice,advancements={minecraft:%s=true}]", name)); strings.Contains(said, "passed") {
					return
				}
			}
			t.Errorf("%s is not earned: %s", name, said)
		}
		r.must("difficulty peaceful")

		r.must("setblock " + place(0, -1, 3) + " minecraft:iron_block")
		r.must("fill " + place(-1, -2, 5) + " " + place(1, -2, 7) + " minecraft:iron_block")
		r.must("setblock " + place(0, -1, 6) + " minecraft:beacon")
		earned("nether/create_beacon")

		r.must("fill " + place(3, 1, -1) + " " + place(3, 1, 1) + " minecraft:iron_block")
		r.must("setblock " + place(3, 0, 0) + " minecraft:iron_block")
		r.must("setblock " + place(3, 2, 0) + " minecraft:carved_pumpkin")
		earned("adventure/summon_iron_golem")
		r.must("kill @e[type=iron_golem]")

		r.must("setblock " + place(1, 0, 0) + ` minecraft:chest{LootTable:"minecraft:chests/bastion_other"}`)
		a.push(in.UseOn{Pos: geom.BlockPos{X: at.X + 1, Y: at.Y, Z: at.Z}, Face: geom.Up, Cursor: [3]float32{0.5, 0.8, 0.5}})
		earned("nether/loot_bastion")
		a.push(in.CloseContainer{Container: 1})
		r.must("setblock " + place(1, 0, 0) + " minecraft:air")

		r.must("summon minecraft:villager " + place(4, 0, 4) + " {NoAI:1b}")
		r.must("setblock " + place(-6, 0, 4) + " minecraft:iron_bars") // where no fire burns
		r.must("summon minecraft:lightning_bolt " + place(-6, 0, 4))
		earned("adventure/lightning_rod_with_villager_no_fire")

		r.must("setblock " + place(-3, 0, 0) + " minecraft:sculk_catalyst")
		r.must("summon minecraft:pig " + place(-3, 0, 2) + " {NoAI:1b}")
		r.must("damage @e[type=pig,limit=1] 100 minecraft:player_attack by Alice")
		earned("adventure/kill_mob_near_sculk_catalyst")

		r.must("setblock " + place(-2, 0, 0) + " minecraft:sculk_sensor")
		a.push(in.Input{Flags: 32})
		a.settle()
		for i := range 8 {
			a.walk(0, 0, 0.2-0.4*float64(i%2))
			a.walk(0, 0, 0.2-0.4*float64(i%2))
		}
		earned("adventure/avoid_vibration")
		a.push(in.Input{})

		a.fill(map[int]string{0: "totem_of_undying"})
		r.must("damage Alice 1000")
		earned("adventure/totem_of_undying")
	})
}

func TestEditorsOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		at := block.At(a.at())
		at.X++
		saved := func(kind string) (s string) {
			t.Helper()
			r.do(func() { s = nbt.Format(r.blocks.Saved(r.main().level, at)) })
			if said := r.run(fmt.Sprintf("execute if block %d %d %d minecraft:%s", at.X, at.Y, at.Z, kind)); !strings.Contains(said, "passed") {
				t.Errorf("there is no %s: %s", kind, said)
			}
			return s
		}
		set := func(name string) { r.must(fmt.Sprintf("setblock %d %d %d minecraft:%s", at.X, at.Y, at.Z, name)) }
		order := in.StructureBlock{Pos: at, Mode: 1, Name: "test:house", Size: [3]int8{3, 4, 5}, Offset: [3]int8{0, 1, 0}, Integrity: 1, Turn: 1}
		set("structure_block")
		a.push(order)
		if a.settle(); strings.Contains(saved("structure_block"), "test:house") {
			t.Error("everybody may change a structure block")
		}
		r.must("op Alice")
		r.must("gamemode creative Alice")
		a.push(order)
		if a.settle(); !strings.Contains(saved("structure_block[mode=load]"), "test:house") || !strings.Contains(saved("structure_block"), "CLOCKWISE_90") {
			t.Errorf("the structure block has %s", saved("structure_block"))
		}
		if !has(a, func(m *out.BlockEntityData) bool {
			return m.Pos == at && strings.Contains(nbt.Format(m.Data), "test:house")
		}) {
			t.Error("the client is not told")
		}
		set("jigsaw")
		a.push(in.Jigsaw{Pos: at, Name: "test:one", Target: "test:two", Pool: "test:pool", Final: "minecraft:stone", Joint: "rollable", Placed: 3})
		if a.settle(); !strings.Contains(saved("jigsaw"), "test:pool") || !strings.Contains(saved("jigsaw"), "rollable") {
			t.Errorf("the jigsaw has %s", saved("jigsaw"))
		}
		set("test_block")
		a.push(in.TestBlock{Pos: at, Mode: 2, Text: "wrong"})
		if a.settle(); !strings.Contains(saved("test_block[mode=fail]"), "wrong") {
			t.Errorf("the test block has %s", saved("test_block"))
		}
	})
}
