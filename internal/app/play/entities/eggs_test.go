package entities

import (
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

func TestEggsInTheHandLookWhereToStand(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		hatches := func(what string, side geom.Face, click geom.BlockPos, want geom.Vec3) {
			t.Helper()
			b.hold(p, "cow_spawn_egg", 1)
			b.UseOn(p, false, click, side, [3]float32{0.5, 0.5, 0.5})
			for _, e := range b.of("cow") {
				if at := e.Body.Pos; math.Abs(at.X-want.X)+math.Abs(at.Y-want.Y)+math.Abs(at.Z-want.Z) > 1e-6 {
					t.Errorf("%s: at %v, want %v", what, at, want)
				}
				b.exit(e, entity.Discarded)
				return
			}
			t.Errorf("%s: no cow", what)
		}
		for block, y := range map[string]float64{
			"stone": 65, "smooth_stone_slab": 64.5, "soul_sand": 64.875, "oak_fence": 65.5, "white_carpet": 64.0625, "snow[layers=4]": 64.375, "snow[layers=1]": 64, "short_grass": 64, "powder_snow": 64,
		} {
			b.blocks.Put(3, 64, 3, block)
			hatches("on the top of "+block, geom.Up, geom.BlockPos{X: 3, Y: 64, Z: 3}, geom.Vec3{X: 3.5, Y: y, Z: 3.5})
		}
		b.blocks.Put(3, 64, 3, "smooth_stone_slab")
		b.blocks.Put(3, 65, 3, "short_grass")
		hatches("on grass above a slab", geom.Up, geom.BlockPos{X: 3, Y: 65, Z: 3}, geom.Vec3{X: 3.5, Y: 65, Z: 3.5})
		b.blocks.Put(3, 65, 3, "stone")
		for _, c := range []struct {
			in, below string
			y         float64
		}{{"air", "stone", 65}, {"air", "smooth_stone_slab", 65}, {"air", "oak_fence", 65.5}, {"smooth_stone_slab", "air", 65.5}, {"oak_fence", "stone", 65}, {"stone", "stone", 66}} {
			b.blocks.Put(4, 64, 3, c.below)
			b.blocks.Put(4, 65, 3, c.in)
			hatches("beside a block, in "+c.in+" above "+c.below, geom.East, geom.BlockPos{X: 3, Y: 65, Z: 3}, geom.Vec3{X: 4.5, Y: c.y, Z: 3.5})
		}
	})
}

func TestMobsOutOfEggsCall(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for name, sound := range map[string]string{"zombie": "entity.zombie.ambient", "villager": "entity.villager.ambient", "ghast": "entity.ghast.ambient", "creeper": "", "turtle": ""} {
			b.audience.near = nil
			b.hold(p, name+"_spawn_egg", 1)
			b.UseOn(p, false, geom.BlockPos{X: 5, Y: 63, Z: 5}, geom.Up, [3]float32{0.5, 1, 0.5})
			var heard []key.Key
			for _, m := range b.audience.near {
				if x, ok := m.(*out.Sound); ok {
					heard = append(heard, x.Name)
				}
			}
			if sound == "" && len(heard) > 0 || sound != "" && (len(heard) != 1 || heard[0] != key.MC(sound)) {
				t.Errorf("a %s makes the sounds %v, want %q", name, heard, sound)
			}
			for _, e := range b.of(name) {
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func TestEggsOnGrownOnes(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		later := map[bool]int32{true: -childhood}[b.locks[b.Types.ID("minecraft:horse")] != entity.NoSlot]
		ages := map[string]int32{"sniffer": -2 * childhood, "zombie_horse": later}
		for _, name := range strings.Fields("zombie husk drowned zombie_villager zombified_piglin piglin zoglin frostbite") {
			ages[name] = forever
		}
		for _, name := range strings.Fields(`armadillo axolotl bee camel cat chicken cow dolphin donkey fox glow_squid goat happy_ghast hoglin horse llama mooshroom mule nautilus ocelot panda pig polar_bear rabbit
			sheep skeleton_horse squid strider sulfur_cube trader_llama turtle villager wolf`) {
			ages[name] = -childhood
		}
		for _, name := range strings.Fields("allay camel_husk creeper frog magma_cube parrot piglin_brute skeleton slime tadpole wandering_trader zombie_nautilus") {
			ages[name] = 0
		}
		for name, age := range ages {
			if !b.has(key.MC(name)) {
				continue
			}
			e, m := b.put(name, 2.5, 64, 0.5)
			b.SetGrowth(e, 0)
			b.hold(p, name+"_spawn_egg", 1)
			b.Interact(p, e, Touch{})
			var young []int32
			for _, o := range b.of(name) {
				if o != e {
					young = append(young, o.Logic.(*Mob).Growth)
				}
				b.exit(o, entity.Discarded)
			}
			if age == 0 && len(young) > 0 || age != 0 && (len(young) != 1 || young[0] != age) || m.Baby() {
				t.Errorf("%s: ages of the new ones %v, want %d", name, young, age)
			}
			p.Vehicle = 0
		}
	})
}
