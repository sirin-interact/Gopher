package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// walks takes a being half a block along the ground at a time, as if it had walked, and returns what is heard.
func (b *lab) walks(name, floor string, x float64, set func(m *Mob, extra *nbt.Compound)) (heard []out.Sound) {
	b.blocks.Fill(-2, 63, -2, 8, 63, 2, floor)
	e, m := b.put(name, 0.5, 64, 0.5)
	b.pass(1)
	if set != nil {
		set(m, e.Extra)
	}
	p, _ := b.join("Anna", x, 64, 0.5)
	th := b.shoreThought(e)
	b.audience.near, m.went = nil, 0
	for range 10 {
		e.Body.Pos.X, e.Next.Pos.X, e.Next.OnGround = 0.5, 1, true
		th.tramps()
	}
	b.carryOut(b.level, e.ID)
	for _, x := range b.audience.near {
		if x, ok := x.(*out.Sound); ok {
			heard = append(heard, *x)
		}
	}
	b.exit(e, entity.Discarded)
	b.Leave(p)
	return heard
}

func TestSteps(t *testing.T) {
	baby := func(m *Mob, _ *nbt.Compound) { m.Growth = -100 }
	kind := func(v string) func(*Mob, *nbt.Compound) {
		return func(_ *Mob, c *nbt.Compound) { c.Put("sound_variant", v) }
	}
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			name, floor, want string
			volume            float32
			set               func(*Mob, *nbt.Compound)
		}{
			{"zombie", "grass_block", "entity.zombie.step", 0.15, nil}, {"zombie", "stone", "entity.zombie.step", 0.15, baby}, {"zombified_piglin", "stone", "entity.zombie.step", 0.15, nil},
			{"husk", "sand", "entity.husk.step", 0.15, nil}, {"frostbite", "stone", "entity.frostbite.step", 0.15, nil}, {"drowned", "stone", "entity.drowned.step", 0.15, nil},
			{"wither_skeleton", "stone", "entity.wither_skeleton.step", 0.15, nil}, {"parched", "stone", "entity.parched.step", 0.15, nil}, {"cave_spider", "stone", "entity.spider.step", 0.15, nil},
			{"giant", "grass_block", "block.grass.step", 0.15, nil}, {"villager", "oak_planks", "block.wood.step", 0.15, nil}, {"axolotl", "stone", "block.stone.step", 0.15, nil},
			{"iron_golem", "stone", "entity.iron_golem.step", 1, nil}, {"warden", "stone", "entity.warden.step", 10, nil}, {"mooshroom", "stone", "entity.cow.step", 0.15, nil},
			{"camel", "stone", "entity.camel.step", 1, nil}, {"camel_husk", "sand", "entity.camel_husk.step_sand", 0.4, nil}, {"mule", "oak_planks", "entity.horse.step_wood", 0.15, nil},
			{"turtle", "sand", "entity.turtle.shamble", 0.15, nil}, {"turtle", "sand", "entity.turtle.shamble_baby", 0.15, baby}, {"strider", "stone", "entity.strider.step", 1, nil},
			{"pig", "stone", "entity.baby_pig.step", 0.15, baby}, {"cow", "stone", "entity.cow_moody.step", 0.15, kind("minecraft:moody")}, {"endermite", "stone", "", 0, nil},
		} {
			if !b.has(key.MC(c.name)) {
				continue
			}
			want := key.MC(c.want)
			if b.data.ID(sounds, want) < 0 && c.name != "endermite" { // babies and variants of old versions
				want = key.MC("entity." + c.name + ".step")
			}
			heard := b.walks(c.name, c.floor, 5.5, c.set)
			if c.want == "" {
				equal(t, c.name, len(heard), 0)
				continue
			}
			if len(heard) < 2 || heard[0].Name != want || heard[0].Volume != c.volume || heard[0].Pitch != 1 {
				t.Errorf("%s on %s: %+v, want %s", c.name, c.floor, heard, want)
			}
		}
		equal(t, "far away", len(b.walks("zombie", "stone", 40, nil)), 0)
		equal(t, "a warden far away", len(b.walks("warden", "stone", 40, nil)), 4)
	})
}

// TestStepsOnCarpets: what lies on a block is not heard, and what mobs stand on is.
func TestStepsOnCarpets(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.place(-2, 63, -2, 2, 63, 2, "grass_block")
		for _, x := range []struct {
			cover string
			high  float64
			want  key.Key
		}{
			{"moss_carpet", 0.0625, "minecraft:block.grass.step"}, {"white_carpet", 0.0625, "minecraft:block.grass.step"}, {"snow[layers=1]", 0, "minecraft:block.grass.step"},
			{"pink_petals", 0, "minecraft:block.grass.step"}, {"leaf_litter", 0, "minecraft:block.grass.step"}, {"snow[layers=4]", 0.375, "minecraft:block.snow.step"}, {"oak_slab", 0.5, "minecraft:block.wood.step"},
		} {
			b.place(-2, 64, -2, 2, 64, 2, x.cover)
			e, m := b.put("creeper", 0.5, 64+x.high, 0.5)
			equal(t, x.cover, b.data.Reg[sounds].Key(b.soundOf(b.floorOf(e, m)).Step), x.want)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestStrides counts the steps on a way of 9.6 blocks. What a being goes in the air counts, too, but its steps are heard on the ground.
func TestStrides(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 5.5, 64, 0.5)
		for _, x := range []struct {
			name string
			air  int // so many of ten ticks
			want int
		}{{"creeper", 0, 5}, {"rabbit", 0, 5}, {"rabbit", 6, 5}, {"slime", 9, 5}, {"creeper", 10, 0}, {"strider", 0, 8}, {"turtle", 0, 27}, {"warden", 0, 9}} {
			e, m := b.put(x.name, 0.5, 64, 0.5)
			th := b.shoreThought(e)
			m.went, m.deeds = 0, nil
			for n := range 160 {
				e.Body.Pos.X, e.Next.Pos.X, e.Next.OnGround = 0.5, 0.56, n%10 >= x.air
				was := len(m.deeds)
				if th.tramps(); len(m.deeds) > was && !e.Next.OnGround {
					t.Errorf("%s steps in the air", x.name)
				}
			}
			equal(t, x.name, len(m.deeds), x.want)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestHoofs has the steps of the official server under a mob: five on wood, then a gallop with each third one.
func TestHoofs(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 5.5, 64, 0.5)
		b.place(-2, 63, -2, 8, 63, 2, "grass_block")
		for _, x := range []struct {
			name                    string
			rider                   bool
			usual, wood, run, sighs int // of 305 steps
		}{{"horse", true, 0, 5, 100, 1}, {"zombie_horse", true, 0, 5, 100, 0}, {"skeleton_horse", true, 0, 5, 100, 0}, {"horse", false, 305, 0, 0, 0}, {"donkey", true, 305, 0, 0, 0}, {"mule", true, 305, 0, 0, 0}} {
			e, m := b.put(x.name, 0.5, 64, 0.5)
			if x.rider {
				rider, _ := b.put("zombie", 0.5, 65, 0.5)
				equal(t, "rides", b.Seat(rider, e), true)
			}
			b.quiet()
			for range 305 {
				isHeard(b.Entities, e, m, nil)
			}
			equal(t, x.name, [3]int{b.heard("minecraft:entity.horse.step"), b.heard("minecraft:entity.horse.step_wood"), b.heard("minecraft:entity.horse.gallop")}, [3]int{x.usual, x.wood, x.run})
			equal(t, x.name+" breathes", min(b.heard("minecraft:entity.horse.breathe"), 1), x.sighs)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestStepsAtAnEdge has a cat whose middle is beside of the bed that carries it.
func TestStepsAtAnEdge(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.place(-2, 63, -2, 2, 63, 2, "stone")
		b.place(0, 64, 0, 0, 64, 0, "red_bed[part=foot,facing=east]")
		b.join("Anna", 5.5, 64, 0.5)
		b.teach("cat", &species{voice: "cat"})
		e, m := b.put("cat", 0.5, 64.5625, -0.1)
		b.pass(3)
		equal(t, "it stands on the bed", e.Body.Pos.Y > 64.5, true)
		equal(t, "sound", b.data.Reg[sounds].Key(b.soundOf(b.floorOf(e, m)).Step), key.Key("minecraft:block.wood.step"))
	})
}

func TestStepsOfWalkers(t *testing.T) {
	inUndeadLabs(t, "zombie", func(t *testing.T, b *lab) {
		b.join("Anna", 12.5, 64, 0.5)
		e, _ := b.put("zombie", 0.5, 64, 0.5)
		b.audience.near = nil
		from := e.Body.Pos
		b.pass(80)
		way, n := between(from, e.Body.Pos), 0
		for _, x := range b.audience.near {
			if x, ok := x.(*out.Sound); ok && x.Name == "minecraft:entity.zombie.step" {
				n++
			}
		}
		if way < 9 || n < 3 {
			t.Errorf("%d steps on a way of %v", n, way)
		}
	})
}
