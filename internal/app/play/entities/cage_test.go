package entities

import (
	"errors"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

type cageWatch struct {
	Quiet
	s     *Entities
	level *tick.Level
}

func (w *cageWatch) Releasing(e *entity.Entity, _ *tick.Level, _ geom.BlockPos) bool {
	w.level = w.s.Level(e)
	return false
}

// Plugins ask in which world a mob is that a spawner is about to let out.
func TestCagedMobsHaveAWorld(t *testing.T) {
	b, _ := newRealLab(t, 12)
	w := &cageWatch{s: b.Entities}
	b.env.Sky, b.env.Listener = &testSky{}, w
	lit := nbt.NewCompound().Put("sky_light_limit", nbt.NewCompound().Put("max_inclusive", int32(15)).Put("min_inclusive", int32(0)))
	for range 50 {
		b.Uncage(b.level, geom.BlockPos{Y: 70}, &Caged{Being: nbt.NewCompound().Put("id", "minecraft:zombie"), Rules: lit, Reach: 4, Crowd: 6, Why: FromCage})
	}
	if w.level != b.level {
		t.Errorf("a zombie of a spawner is in %v", w.level)
	}
}

func TestSpawnersDressTheirMobs(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.rules.difficulty = hard
		let := func(being, gear *nbt.Compound, why Reason) (e *entity.Entity) {
			for range 300 {
				if e, _ = b.Uncage(b.level, geom.BlockPos{Y: 64}, &Caged{Being: being, Rules: anywhere(), Gear: gear, Reach: 4, Crowd: 1000, Why: why}); e != nil {
					b.Vanish(e)
					return e
				}
			}
			t.Fatal("nobody comes out")
			return nil
		}
		zombie := func() *nbt.Compound { return nbt.NewCompound().Put("id", "minecraft:zombie") }
		gear := nbt.NewCompound().Put("loot_table", "minecraft:equipment/trial_chamber_melee").Put("slot_drop_chances", 0.0)
		for _, why := range []Reason{FromTrial, FromCage} {
			swords, helmets := 0, 0
			for range 400 {
				e := let(zombie(), gear, why)
				m := e.Logic.(*Mob)
				if b.data.Items[m.Gear[MainHand].Item].Key == "minecraft:iron_sword" {
					swords++
				}
				if m.Gear[Head].Count > 0 {
					helmets++
				}
				if m.Gear[MainHand].Count == 0 || DropChance(e, MainHand) != 0 || DropChance(e, Feet) != usualDrop {
					t.Fatalf("a zombie wears %v and drops it with %v and %v (%s)", m.Gear, DropChance(e, MainHand), DropChance(e, Feet), why)
				}
			}
			if swords < 270 || swords > 390 || helmets < 150 || helmets > 280 { // the real server gives 343 and about 200
				t.Errorf("%d swords and %d helmets for 400 zombies (%s)", swords, helmets, why)
			}
		}
		some := nbt.NewCompound().Put("loot_table", "equipment/trial_chamber_melee").Put("slot_drop_chances", nbt.NewCompound().Put("mainhand", float32(1)))
		e := let(zombie().PutBool("IsBaby", true), some, FromTrial)
		if m := e.Logic.(*Mob); m.Gear[MainHand].Count == 0 || DropChance(e, MainHand) != 1 || DropChance(e, Head) != usualDrop || m.Value(b.known.attackDamage) <= 5 {
			t.Errorf("a small zombie holds %v, drops it with %v and hits with %v", m.Gear[MainHand], DropChance(e, MainHand), m.Value(b.known.attackDamage))
		}
		b.Outfitted(gear, func() {
			if m := let(zombie(), nil, FromTrial).Logic.(*Mob); m.Gear[MainHand].Count == 0 {
				t.Error("a zombie forgets to dress")
			}
		})
	})
}

func TestUncage(t *testing.T) {
	count := func(b *lab, kind string, rules *nbt.Compound) (n int) {
		cage := geom.BlockPos{Y: 70}
		for range 400 {
			e, crowded := b.Uncage(b.level, cage, &Caged{Being: nbt.NewCompound().Put("id", kind), Rules: rules, Reach: 4, Crowd: 6, Why: FromCage})
			if e != nil {
				n++
				if d := e.Body.Pos.X - 0.5; d < -4 || d > 4 {
					t.Errorf("%s appears at %v", kind, e.Body.Pos)
				}
			} else if crowded {
				break
			}
		}
		return n
	}
	b, _ := newRealLab(t, 12)
	b.env.Sky = &testSky{}
	b.light(60)
	if n := count(b, "minecraft:zombie", nil); n != 0 {
		t.Errorf("%d zombies in the sun", n)
	}
	lit := nbt.NewCompound().Put("sky_light_limit", nbt.NewCompound().Put("max_inclusive", int32(15)).Put("min_inclusive", int32(0)))
	if n := count(b, "minecraft:zombie", lit); n != 6 {
		t.Errorf("%d zombies by rules of their own, want 6", n)
	}
	if n := count(b, "minecraft:cow", nil); n != 0 {
		t.Errorf("%d cows in the air", n)
	}
	b.rules.difficulty = peaceful
	if n := count(b, "minecraft:skeleton", lit); n != 0 {
		t.Errorf("%d skeletons in a peaceful world", n)
	}
	if n := count(b, "minecraft:item", nil); n != 0 {
		t.Errorf("%d items without a stack", n)
	}
}

// comes reports whether a spawner lets a kind out in many tries. Nobody stays.
func (b *lab) comes(cage geom.BlockPos, being, rules *nbt.Compound, why Reason) bool {
	for range 300 {
		if e, _ := b.Uncage(b.level, cage, &Caged{Being: being, Rules: rules, Reach: 4, Crowd: 1000, Why: why}); e != nil {
			b.Vanish(e)
			return true
		}
	}
	return false
}

func TestSpawnersReleaseEachKindWhereItFits(t *testing.T) {
	// By night on grass and on stone, on stone in the light of lamps, on grass where neither the sky nor a lamp shines, and in water.
	places := []struct {
		name, floor, in string
		sky, lamps      bool
	}{{"grass", "grass_block", "air", true, false}, {"stone", "stone", "air", true, false}, {"lamps", "stone", "air", true, true}, {"box", "grass_block", "air", false, false}, {"water", "stone", "water", true, false}}
	all, dark, meadow := "grass stone lamps box", "grass stone box", "grass box"
	kinds := map[string][2]string{ // out of trial spawners and out of others
		"zombie": {all, dark}, "creeper": {all, dark}, "drowned": {all + " water", dark + " water"}, "ravager": {all, dark}, "enderman": {all, dark}, "pillager": {dark, dark},
		"slime": {all, all}, "breeze": {all, all}, "piglin": {all, all}, "piglin_brute": {all, all}, "zombified_piglin": {all, all}, "zoglin": {all, all}, "phantom": {all, all},
		"shulker": {all, all}, "hoglin": {all, all}, "strider": {all, all}, "bee": {all, all}, "zombie_nautilus": {all + " water", all + " water"}, "villager": {all, all}, "allay": {all, all}, "tadpole": {all + " water", all + " water"},
		"tnt": {all + " water", all + " water"}, "armor_stand": {all + " water", all + " water"}, "minecart": {all + " water", all + " water"}, "skeleton_horse": {all, "grass lamps"}, "zombie_horse": {all, meadow}, "camel_husk": {all, meadow}, "sniffer": {all, "grass lamps box"},
		"cow": {meadow, "grass"}, "sheep": {meadow, "grass"}, "panda": {meadow, "grass"}, "horse": {meadow, "grass"}, "ocelot": {meadow, meadow},
		"goat": {"grass stone lamps", "grass lamps"}, "parrot": {"grass stone lamps", "grass lamps"}, "fox": {"grass", "grass"}, "frog": {"grass", "grass"}, "armadillo": {"grass", "grass"},
		"wolf": {"grass", "grass"}, "rabbit": {"grass", "grass"}, "mooshroom": {"", ""}, "guardian": {"water", "water"}, "elder_guardian": {"water", "water"}, "squid": {"", ""}, "glow_squid": {"", ""}, "turtle": {"", ""}, "camel": {"", ""},
	}
	ruled := map[string][2]string{ // the same with rules that allow any light
		"zombie": {all, all}, "cow": {meadow, all}, "mooshroom": {"", all}, "pillager": {dark, all}, "guardian": {"water", all + " water"}, "squid": {"", all + " water"}, "goat": {"grass stone lamps", all}, "turtle": {"", all},
	}
	inEveryPack(t, testSky{darkness: 11}, func(t *testing.T, b *lab) {
		trial, usual, trialRuled, usualRuled := map[string][]string{}, map[string][]string{}, map[string][]string{}, map[string][]string{}
		for _, at := range places {
			b.blocks.Fill(-6, 68, -6, 6, 68, 6, at.floor)
			b.blocks.Fill(-6, 69, -6, 6, 73, 6, at.in)
			for x := range int32(2) {
				for z := range int32(2) {
					c := b.level.Blocks.Column(geom.ChunkPos{X: x - 1, Z: z - 1})
					for i := range c.Sec {
						if err := errors.Join(c.SetLevels(world.Sky, i, world.Uniform(at.sky)), c.SetLevels(world.Glow, i, world.Uniform(at.lamps))); err != nil {
							t.Fatal(err)
						}
					}
				}
			}
			b.pass(1)
			note := func(kinds map[string][2]string, rules *nbt.Compound, into map[string][]string, which Reason) {
				for kind := range kinds {
					if b.comes(geom.BlockPos{Y: 69}, nbt.NewCompound().Put("id", "minecraft:"+kind), rules, which) {
						into[kind] = append(into[kind], at.name)
					}
				}
			}
			note(kinds, nil, trial, FromTrial)
			note(kinds, nil, usual, FromCage)
			note(ruled, anywhere(), trialRuled, FromTrial)
			note(ruled, anywhere(), usualRuled, FromCage)
		}
		b.blocks.Fill(-6, 70, -6, 6, 73, 6, "stone")
		for _, why := range []Reason{FromTrial, FromCage} { // in a single layer of water
			equal(t, "a guardian without water below it", b.comes(geom.BlockPos{Y: 69}, nbt.NewCompound().Put("id", "minecraft:guardian"), nil, why), false)
			equal(t, "a zombie nautilus without water below it", b.comes(geom.BlockPos{Y: 69}, nbt.NewCompound().Put("id", "minecraft:zombie_nautilus"), nil, why), true)
		}
		for kind, want := range ruled {
			equal(t, "places for a "+kind+" of a trial spawner with rules", strings.Join(trialRuled[kind], " "), want[0])
			equal(t, "places for a "+kind+" of a spawner with rules", strings.Join(usualRuled[kind], " "), want[1])
		}
		for kind, want := range kinds {
			equal(t, "places for a "+kind+" of a trial spawner", strings.Join(trial[kind], " "), want[0])
			equal(t, "places for a "+kind+" of a spawner", strings.Join(usual[kind], " "), want[1])
		}
	})
}

func TestOnlyRavagersAppearInsideOfOthers(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		cage := geom.BlockPos{Y: 70}
		for i := range 9 { // side by side, over every place of the spawner
			b.put("ghast", float64(i%3*4)-3.5, 68.5, float64(i/3*4)-3.5)
		}
		for _, why := range []Reason{FromCage, FromTrial} {
			for kind, want := range map[string]bool{"ravager": true, "zombie": false, "hoglin": false} {
				if got := b.comes(cage, nbt.NewCompound().Put("id", "minecraft:"+kind), anywhere(), why); got != want {
					t.Errorf("a %s of a %v appears inside of a ghast: %v", kind, why, got)
				}
			}
		}
	})
}

func TestTrialSpawnersSeeWhereTheirMobsAppear(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		cage, zombie := geom.BlockPos{Y: 64}, nbt.NewCompound().Put("id", "minecraft:zombie")
		b.blocks.Fill(-1, 64, -1, 1, 67, 1, "stone")
		if b.comes(cage, zombie, nil, FromTrial) {
			t.Error("a zombie appears behind the walls around a trial spawner")
		}
		b.rules.difficulty, b.env.Sky.(*testSky).darkness = hard, 15
		if !b.comes(cage, nbt.NewCompound().Put("id", "minecraft:slime"), nil, FromCage) {
			t.Error("a usual spawner has to see where a slime appears")
		}
		b.blocks.Fill(-1, 64, -1, 1, 67, 1, "glass")
		for range 100 {
			e, _ := b.Uncage(b.level, cage, &Caged{Being: zombie, Reach: 4, Crowd: 1000, Why: FromTrial})
			if e == nil {
				continue
			}
			if m := e.Logic.(*Mob); !m.Stays {
				t.Error("a zombie of a trial goes away by itself")
			}
			b.level.Ents.InBox(e.Body.Box(), func(o *entity.Entity) bool {
				if o != e {
					t.Errorf("a zombie appears inside of another at %v", e.Body.Pos)
				}
				return true
			})
		}
		if len(b.of("zombie")) < 5 {
			t.Errorf("only %d zombies appear behind glass", len(b.of("zombie")))
		}
	})
}
