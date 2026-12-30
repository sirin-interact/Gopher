package encounters

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func villageLives(b *lab, at geom.Vec3) *entity.Entity {
	return b.summon("villager", at, "{NoAI:1b,NoGravity:1b,PersistenceRequired:1b}")
}

func TestVillageNeedsVillagersAndHomes(t *testing.T) {
	eachVersion(t, func(b *lab) {
		here := pos(3, 64, 3)
		is := func(what string, want bool) {
			b.t.Helper()
			if b.s.inVillage(b.land, here, 1) != want || b.s.Village(b.land.Level, here, 1) != want {
				b.t.Errorf("%s: a village: %t", what, !want)
			}
		}
		is("nothing", false)
		b.set(8, 64, 8, "bell")
		is("a bell without villagers", false)
		who := villageLives(b, at(5.5, 64, 5.5))
		is("a bell and a villager", true)
		b.set(8, 64, 8, "air")
		packed := b.land.Blocks.Column(geom.ChunkPos{}).Blocks(int(64-b.land.Dim.MinY)>>4 + 1)
		if !slices.ContainsFunc(packed.Palette, func(s uint16) bool { return b.data.BlockOf(b.state("bell")) == &b.data.Blocks[b.data.States[s].Block] }) {
			b.t.Error("the palette has forgotten the bell already, so this tests nothing")
		}
		is("a bell that is gone", false)
		b.set(8, 64, 8, "bell")
		b.hit(nil, who, 1000)
		is("a dead villager", false)
		b.pass(30)
		b.summon("wandering_trader", at(5.5, 64, 5.5), "{NoAI:1b}")
		b.summon("zombie_villager", at(5.5, 64, 5.5), "{NoAI:1b}")
		is("others", false)
		villageLives(b, at(5.5, 64, 5.5))
		is("another villager", true)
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
		villageLives(b, at(5.5, 64, 5.5))
		homes := 0
		for i := range b.data.Blocks {
			x := &b.data.Blocks[i]
			name := string(x.Key)[len("minecraft:"):]
			want := name == "bell" || strings.HasSuffix(name, "_bed") && name != "straw_bed" || strings.HasSuffix(name, "_cauldron") || slices.Contains(jobs, name)
			b.blocks.Set(b.land.Level, pos(9, 65, 9), x.Default, false)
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

// TestVillageInFullSections has the two ways to store a section that do without a palette.
func TestVillageInFullSections(t *testing.T) {
	eachVersion(t, func(b *lab) {
		c := b.land.Dim.NewColumn(geom.ChunkPos{})
		defer c.Release()
		bell := uint16(b.state("bell"))
		wire := uint16(b.data.BlockOf(b.state("redstone_wire")).First)
		for name, of := range map[string]func(cell int) uint16{
			"one block":   func(int) uint16 { return bell },
			"many blocks": func(cell int) uint16 { return wire + uint16(cell%1000) },
		} {
			var cells [world.Volume]uint16
			for i := range cells {
				cells[i] = of(i)
			}
			for _, last := range []uint16{cells[world.Volume-1], bell} {
				cells[world.Volume-1] = last
				if err := c.Fill(1, &cells); err != nil {
					b.t.Fatal(err)
				}
				if c.Blocks(1).Palette != nil {
					b.t.Fatalf("%s: a section with a palette", name)
				}
				if b.s.villageIn(c, 1) != (last == bell) {
					b.t.Errorf("%s: a village: %t", name, last != bell)
				}
			}
		}
	})
}

// TestVillageReach compares with the sections of all homes.
func TestVillageReach(t *testing.T) {
	eachVersion(t, func(b *lab) {
		r := rand.New(rand.NewPCG(3, 1))
		low, high := b.land.Dim.MinY, b.land.Dim.MinY+int32(b.land.Dim.Sections)*16-1
		for i := range 40 { // so that nobody is ever missed
			villageLives(b, at(float64(i%5-2)*50, float64(low)+float64(i/5)*50, float64(i%4)*40-60))
		}
		homes := []geom.BlockPos{pos(-90, low, 70), pos(-60, high, -60)}
		for range 6 {
			homes = append(homes, pos(r.Int32N(240)-120, r.Int32N(high-low+1)+low, r.Int32N(240)-120))
		}
		for _, p := range homes {
			b.set(p.X, p.Y, p.Z, "lectern")
		}
		found := 0
		for range 3000 {
			p, reach := pos(r.Int32N(300)-150, r.Int32N(high-low+60)+low-30, r.Int32N(300)-150), r.Int32N(3)
			lives := len(b.s.near(b.land, block.Middle(p), villageReach, b.s.isVillager)) > 0
			want := lives && slices.ContainsFunc(homes, func(h geom.BlockPos) bool {
				return max(h.X>>4-p.X>>4, p.X>>4-h.X>>4, h.Y>>4-p.Y>>4, p.Y>>4-h.Y>>4, h.Z>>4-p.Z>>4, p.Z>>4-h.Z>>4) <= reach
			})
			if b.s.inVillage(b.land, p, reach) != want {
				b.t.Fatalf("at %v with reach %d: a village: %t, homes at %v", p, reach, !want, homes)
			}
			if want {
				found++
			}
		}
		if found < 50 {
			b.t.Errorf("only %d places in a village", found)
		}
	})
}

func TestVillageEndsWhereNobodyLives(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.set(0, 64, 0, "bell")
		who := villageLives(b, at(64.4, 64.5, 0.5))
		if !b.s.inVillage(b.land, pos(0, 64, 0), 1) {
			b.t.Error("no village with a villager at 63.9 blocks")
		}
		b.ents.Erase(who, entities.Erased)
		villageLives(b, at(64.6, 64.5, 0.5))
		villageLives(b, at(45.5, 64.5, 46.5)) // inside of the box, outside of the sphere
		if b.s.inVillage(b.land, pos(0, 64, 0), 1) {
			b.t.Error("a village with a villager at 64.1 blocks")
		}
	})
}

func TestVillageMiddle(t *testing.T) {
	eachVersion(t, func(b *lab) {
		here := pos(-3, 64, -3)
		if got := b.s.villageMiddle(b.land, here); got != here {
			b.t.Errorf("without a village: %v", got)
		}
		for _, x := range []geom.Vec3{at(-20.5, 64, -10.5), at(-10.5, 66, -20.5), at(-1.5, 65, -0.25)} {
			villageLives(b, x)
		}
		far := villageLives(b, at(100.5, 64, 100.5))
		if got := b.s.villageMiddle(b.land, here); got != here {
			b.t.Errorf("without a home: %v", got)
		}
		b.set(-3, 64, -4, "bell")
		if got := b.s.villageMiddle(b.land, here); got != pos(-11, 65, -11) {
			b.t.Errorf("the middle is at %v", got)
		}
		villageLives(b, at(0.5, 10, 0.5))
		b.set(0, 10, 0, "bell")
		if got := b.s.villageMiddle(b.land, pos(-120, 64, 120)); got != pos(-120, 64, 120) {
			b.t.Errorf("without villagers: %v", got)
		}
		b.ents.Erase(far, entities.Erased)
		for _, e := range b.all("villager") {
			b.ents.Erase(e, entities.Erased)
		}
		villageLives(b, at(-60.5, 64, -3))
		if got := b.s.villageMiddle(b.land, here); got != here {
			b.t.Errorf("far from every home: %v", got)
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
