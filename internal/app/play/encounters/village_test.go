package encounters

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/places"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func TestVillageNeedsClaims(t *testing.T) {
	eachVersion(t, func(b *lab) {
		here := pos(3, 64, 3)
		is := func(what string, want bool) {
			b.t.Helper()
			b.pass(1)
			if b.s.inVillage(b.land, here, 1) != want || b.s.Village(b.land.Level, here, 1) != want {
				b.t.Errorf("%s: a village: %t", what, !want)
			}
		}
		is("nothing", false)
		b.set(8, 64, 8, "bell")
		b.set(9, 64, 9, "red_bed[part=head]")
		is("a bell without villagers", false)
		free := b.villager(at(5.5, 64, 5.5))
		is("a bell and a villager who has not claimed it", false)
		who := b.villager(at(120.5, 64, 5.5), pos(9, 64, 9), pos(8, 64, 8))
		is("a bell and a villager far away who has claimed it", true)
		b.set(9, 64, 9, "air")
		is("a bed that is gone", true)
		b.set(8, 64, 8, "air")
		is("a bell that is gone, too", false)
		b.set(8, 64, 8, "bell")
		claim := b.ents.Save(who)
		b.hit(nil, who, 1000)
		is("a dead villager", false)
		b.pass(30)
		brain, _ := claim.Compound("Brain")
		for _, name := range []string{"wandering_trader", "zombie_villager"} {
			b.summon(name, at(5.5, 64, 5.5), "{NoAI:1b,Brain:"+nbt.Format(brain)+"}")
		}
		is("others", false)
		if err := b.ents.Rewrite(free, b.ents.Save(free).Put("Brain", brain)); err != nil {
			b.t.Fatal(err)
		}
		is("the first villager has claimed it now", true)
		b.s.RemoveLevel(b.land.Level)
		if b.s.Village(b.land.Level, here, 1) {
			b.t.Error("a village in a level that nobody knows")
		}
		b.s.AddLevel(b.land.Level, Files{})
		b.land = b.in(overworld)
	})
}

// TestVillageBlocks asks for every block of the version.
func TestVillageBlocks(t *testing.T) {
	jobs := strings.Fields("barrel blast_furnace brewing_stand cartography_table cauldron composter fletching_table grindstone lectern loom smithing_table smoker stonecutter")
	eachVersion(t, func(b *lab) {
		homes := 0
		for i := range b.data.Blocks {
			x := &b.data.Blocks[i]
			name := string(x.Key)[len("minecraft:"):]
			want := name == "bell" || strings.HasSuffix(name, "_bed") && name != "straw_bed" || strings.HasSuffix(name, "_cauldron") || slices.Contains(jobs, name)
			state := x.Default
			if head, ok := x.With(state, "part", "head"); ok {
				state = head
			}
			b.blocks.Set(b.land.Level, pos(9, 65, 9), state, false)
			b.ents.Places(b.land.Level).Take(pos(9, 65, 9), ^places.Kinds(0))
			if b.s.inVillage(b.land, pos(3, 64, 3), 0) != want {
				b.t.Errorf("%s makes a village: %t", name, !want)
			}
			if want {
				homes++
			}
		}
		if homes != 16+1+3+len(jobs) {
			b.t.Errorf("%d kinds of blocks make a village", homes)
		}
	})
}

func TestVillageReach(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.set(8, 70, 8, "bell")
		b.villager(at(0.5, 64, 0.5), pos(8, 70, 8))
		for _, c := range []struct {
			at    geom.BlockPos
			reach int32
			want  bool
		}{
			{pos(0, 64, 0), 0, true}, {pos(15, 79, 15), 0, true}, {pos(16, 64, 0), 0, false}, {pos(0, 63, 0), 0, false},
			{pos(-16, 48, 31), 1, true}, {pos(31, 95, -16), 1, true}, {pos(-17, 64, 0), 1, false}, {pos(32, 64, 0), 1, false},
			{pos(0, 47, 0), 1, false}, {pos(0, 96, 0), 1, false}, {pos(0, 64, -17), 1, false}, {pos(0, 64, 32), 1, false},
			{pos(-32, 111, 47), 2, true}, {pos(48, 64, 0), 2, false},
		} {
			if b.s.inVillage(b.land, c.at, c.reach) != c.want {
				b.t.Errorf("at %v with reach %d: a village: %t", c.at, c.reach, !c.want)
			}
		}
	})
}

func TestVillageMiddle(t *testing.T) {
	eachVersion(t, func(b *lab) {
		here := pos(0, 64, -6)
		if got := b.s.villageMiddle(b.land, here); got != here {
			b.t.Errorf("without a village: %v", got)
		}
		b.villager(at(-60.5, 64, 0.5))
		for _, x := range []int32{-6, -3, 0, 3, 40, 70} { // the last one is too far away
			b.set(x, 64, 3, "red_bed[part=head]")
			b.villager(at(0.5, 64, 0.5), pos(x, 64, 3))
		}
		if got := b.s.villageMiddle(b.land, here); got != pos(6, 64, 3) {
			b.t.Errorf("the middle is at %v", got)
		}
		b.set(-10, 64, 3, "bell")
		for range 3 { // who share it
			b.villager(at(0.5, 64, 0.5), pos(-6, 64, 3), pos(-10, 64, 3))
		}
		if got := b.s.villageMiddle(b.land, here); got != pos(4, 64, 3) {
			b.t.Errorf("with a bell the middle is at %v", got)
		}
		b.set(-20, 10, 3, "lectern")
		b.villager(at(0.5, 64, 0.5), pos(-20, 10, 3))
		if got := b.s.villageMiddle(b.land, here); got != pos(0, 56, 3) {
			b.t.Errorf("with a lectern below the ground the middle is at %v", got)
		}
	})
}

func TestVillageInOtherLands(t *testing.T) {
	for _, dimension := range []key.Key{nether, theEnd} {
		eachVersionIn(t, dimension, func(b *lab) {
			b.village(8, 64, 8)
			if !b.s.Village(b.land.Level, pos(3, 64, 3), 1) || b.s.Village(b.in(overworld).Level, pos(3, 64, 3), 1) {
				b.t.Error("the village is in another land")
			}
		})
	}
}

// counted counts how often somebody asks for a block.
type counted struct {
	world.Blocks
	asked int
}

func (c *counted) Get(p geom.BlockPos) (registry.State, bool) {
	c.asked++
	return c.Blocks.Get(p)
}

// TestVillagesAreFoundWithoutALook has many players far away from a village, of whom each one asks for it in every tick of a night
// with a siege.
func TestVillagesAreFoundWithoutALook(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.set(8, 64, 8, "bell")
		for range 30 {
			b.villager(at(5.5, 64, 5.5), pos(8, 64, 8))
		}
		c := &counted{Blocks: b.land.Blocks}
		b.land.Level.Blocks = c
		for range 100 {
			if b.s.Village(b.land.Level, pos(90, 64, 90), 1) || !b.s.Village(b.land.Level, pos(3, 64, 3), 1) {
				b.t.Fatal("the village is elsewhere")
			}
		}
		b.land.Level.Blocks = c.Blocks
		if c.asked > 0 {
			b.t.Errorf("it looks at %d blocks", c.asked)
		}
	})
}
