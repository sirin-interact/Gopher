package encounters

import (
	"errors"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// TestFlocks compares the lists with all entities while some come and go in every way.
func TestFlocks(t *testing.T) {
	eachVersion(t, func(b *lab) {
		r := rand.New(rand.NewPCG(1, 1))
		f := &flock[int]{kind: b.types.ID("minecraft:armor_stand")}
		known := map[entity.ID]int{}
		for i := range 300 {
			list := b.all("armor_stand")
			switch n := r.IntN(7); {
			case n < 2 || len(list) == 0:
				b.summon("armor_stand", at(r.Float64()*100-50, 64, r.Float64()*100-50), "")
			case n == 2:
				f.add(b.summon("armor_stand", at(0, 64, 0), ""))
			case n == 3:
				b.ents.Erase(list[r.IntN(len(list))], entities.Erased)
			case n == 4:
				b.ents.Erase(list[0], entities.Erased)
				b.summon("armor_stand", at(9, 64, 9), "") // as many as before
			case n == 6: // it is gone before anybody has listed it
				e := b.summon("armor_stand", at(9, 64, 9), "")
				*f.mind(e) = i
				b.ents.Erase(e, entities.Erased)
			case n == 5:
				e := list[r.IntN(len(list))]
				if err := b.ents.Rewrite(e, b.ents.Save(e).Put("Tags", nbt.NewList(nbt.String, "again"))); err != nil {
					b.t.Fatal(err)
				}
			}
			f.refresh(b.land.ents)
			got := slices.Clone(f.list)
			slices.SortFunc(got, func(x, y *entity.Entity) int { return int(x.ID - y.ID) })
			if !slices.Equal(got, b.all("armor_stand")) {
				b.t.Fatalf("round %d: %d members, there are %d", i, len(got), len(b.all("armor_stand")))
			}
			for _, e := range got {
				if m := f.mind(e); *m != known[e.ID] {
					b.t.Fatalf("round %d: a member remembers %d instead of %d", i, *m, known[e.ID])
				}
			}
			if len(f.minds) != len(got) {
				b.t.Fatalf("round %d: %d minds for %d members", i, len(f.minds), len(got))
			}
			if len(got) > 0 {
				e := got[r.IntN(len(got))]
				*f.mind(e), known[e.ID] = i, i
			}
		}
	})
}

func TestReadAndFiles(t *testing.T) {
	eachVersion(t, func(b *lab) {
		for dimension, want := range map[key.Key][]key.Key{overworld: {raidsFile}, nether: {raidsFile}, theEnd: {raidsFile, fightFile}} {
			l := b.in(dimension)
			var asked []key.Key
			b.s.Read(l.Dim, func(name key.Key) (*nbt.Compound, error) {
				asked = append(asked, name)
				return nil, nil
			})
			if !slices.Equal(asked, want) || l.end != (dimension == theEnd) || (l.fight != nil) != l.end || l.quiet != (dimension == nether) {
				b.t.Errorf("%s is asked for %v, end: %t, without raids: %t", dimension, asked, l.end, l.quiet)
			}
		}
		if len(b.warnings) > 0 {
			b.t.Errorf("warnings %v", b.warnings)
		}
		for _, broken := range []key.Key{raidsFile, fightFile} {
			from := b.save()
			from.broken = map[key.Key]error{broken: errors.New("torn")}
			b.warnings = nil
			b.boot(from)
			want := 1
			if broken == raidsFile {
				want = 3
			}
			if len(b.warnings) != want {
				b.t.Errorf("%d warnings for %s: %v", len(b.warnings), broken, b.warnings)
			}
			b.pass(40)
			for l := range b.lands() {
				if l.quiet != (broken == raidsFile || l.Dim.Key == nether) || (l.fight != nil) != (l.end && broken == raidsFile) {
					b.t.Errorf("without %s, %s has raids: %t, a fight: %t", broken, l.Dim.Key, !l.quiet, l.fight != nil)
				}
				if slices.ContainsFunc(b.s.Files(l.Level), func(f File) bool { return f.Name == broken }) {
					b.t.Errorf("%s is written over", broken)
				}
			}
		}
	})
}

func TestLevelsThatNobodyKnows(t *testing.T) {
	eachVersion(t, func(b *lab) {
		boss := b.summon("wither", at(0, 70, 0), "{NoAI:1b}")
		l := b.land.Level
		b.s.RemoveLevel(l)
		b.s.RemoveLevel(l)
		if !b.hit(nil, boss, 10) || b.ears.count("Hurting wither") != 1 {
			b.t.Errorf("a wither in a level without raids and bosses: %v", b.ears.calls)
		}
		b.hit(nil, boss, 10000)
		if b.ears.count("Dying wither") != 1 || b.s.Files(l) != nil || b.s.Village(l, geom.BlockPos{}, 1) {
			b.t.Errorf("asked %v", b.ears.calls)
		}
		b.s.AddLevel(l, Files{})
		b.land = b.in(overworld)
		b.pass(2)
	})
}

func TestListenersPassOn(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 0.5))
		for _, name := range []string{"cow", "wither"} {
			e := b.summon(name, at(3.5, 64, 0.5), "{NoAI:1b}")
			health := entities.LivingOf(e).Health
			b.ears.calls, b.ears.refuse = nil, only("Hurting")
			if b.hit(p, e, 5) || entities.LivingOf(e).Health != health || b.ears.count("Hurting "+name) != 1 {
				b.t.Errorf("refused damage of a %s: %v", name, b.ears.calls)
			}
			b.ears.calls, b.ears.refuse = nil, nil
			if !b.hit(p, e, 5) || entities.LivingOf(e).Health >= health || b.ears.count("Hurting "+name) != 1 {
				b.t.Errorf("damage of a %s: %v", name, b.ears.calls)
			}
			b.ears.refuse = only("Dying")
			if b.hit(p, e, 10000); entities.LivingOf(e).Dead() || b.ears.count("Dying "+name) != 1 {
				b.t.Errorf("the refused death of a %s: %v", name, b.ears.calls)
			}
			b.ears.refuse = nil
			b.pass(30)
			if b.hit(p, e, 10000); !entities.LivingOf(e).Dead() || b.ears.count("Dying "+name) != 2 {
				b.t.Errorf("the death of a %s: %v", name, b.ears.calls)
			}
			b.pass(30)
		}
	})
}

func TestBossesDoNotUsePortals(t *testing.T) {
	eachVersion(t, func(b *lab) {
		hears := b.s.Beings(b.ears)
		to := &entities.Place{Level: b.land.Level}
		for _, name := range []string{"wither", "ender_dragon", "cow"} {
			e := b.summon(name, at(0, 80, 0), "{NoAI:1b}")
			for _, cause := range []string{entities.ThroughNether, entities.ThroughEnd, entities.ThroughGateway, "PLUGIN", "COMMAND"} {
				b.ears.calls = nil
				want := name == "cow" || cause == "PLUGIN" || cause == "COMMAND"
				if hears.Teleporting(e, to, cause) != want || (len(b.ears.calls) == 1) != want {
					b.t.Errorf("%s with %s: asked %v", name, cause, b.ears.calls)
				}
			}
		}
	})
}

func TestNotesOfTheListeners(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 0.5))
		p.Mode = entities.Creative
		b.holding(p, "wither_skeleton_skull", 2)
		b.ears.refuse = only("Placing")
		if b.use(p, pos(2, 63, 0), geom.Up); len(b.land.placed) != 0 || b.name(2, 64, 0) != "air" {
			b.t.Errorf("a refused skull: %v", b.land.placed)
		}
		b.ears.refuse = nil
		b.use(p, pos(2, 63, 0), geom.Up)
		b.set(2, 64, 2, "stone")
		b.use(p, pos(2, 64, 2), geom.North)
		if want := []geom.BlockPos{pos(2, 64, 0), pos(2, 64, 1)}; !slices.Equal(b.land.placed, want) || b.name(2, 64, 1) != "wither_skeleton_wall_skull" {
			b.t.Errorf("skulls at %v", b.land.placed)
		}
		if b.pass(1); len(b.land.placed) != 0 {
			b.t.Errorf("skulls of the last tick: %v", b.land.placed)
		}

		star := item.Stack{Item: b.s.known.star, Count: 1}
		for i, c := range []struct {
			st  item.Stack
			age int32
		}{{star, 0}, {item.Stack{Item: b.data.ID(itemTypes, "minecraft:egg"), Count: 1}, 0}, {star, int32(witherStarAge)}} {
			b.land.starDue = i > 0
			e := b.ents.DropItem(b.land.Level, at(0, 64, 0), geom.Vec3{Y: 0.2}, c.st, 7)
			saved := b.ents.Save(e)
			if age, _ := saved.Int32("Age"); age != c.age || e.Body.Vel.Y != 0.2 || e.Logic.(*entities.Item).Delay != 7 || !b.s.here(b.land, e) {
				b.t.Errorf("drop %d is saved as %s", i, nbt.Format(saved))
			}
		}
		if b.pass(1); b.land.starDue {
			b.t.Error("stars of the next tick live long, too")
		}

		dragon := b.summon("ender_dragon", at(0, 90, 0), "")
		dragon.Logic.(*entities.Mob).Parts = []geom.AABB{{Min: at(-5, 90, 0), Max: at(-4, 91, 1)}, {Min: at(4, 90, 0), Max: at(5, 91, 1)}}
		arrow := b.shoot(p.Entity, at(9, 90, 0), at(-1, 0, 0), 1)
		hears := b.s.Beings(b.ears)
		hears.Striking(arrow, &entities.Impact{Entity: dragon, At: at(5, 90.5, 0.5)})
		if b.s.aim != (aim{dragon: dragon.ID, part: 1, direct: arrow}) {
			b.t.Errorf("the arrow hits %+v", b.s.aim)
		}
		if hears.Striking(arrow, &entities.Impact{Entity: p.Entity}); b.s.aim != (aim{}) {
			b.t.Errorf("the dragon is still aimed at: %+v", b.s.aim)
		}
	})
}

func TestNobodyListens(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e := b.summon("cow", at(0, 64, 0), "")
		if !b.s.Beings(nil).Hurting(e, &entities.Hit{Amount: 1}) || !b.s.Ground(nil).Exploding(&blocks.Blast{Level: b.land.Level}) {
			b.t.Error("without a listener nothing happens")
		}
	})
}

func TestFrozenTime(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.village(8, 64, 8)
		p := b.join("Anna", at(8.5, 64, 4.5))
		boss := b.summon("wither", at(60.5, 80, 60.5), newWither)
		b.pass(10)
		left, health := witherChargeLeft(boss), b.witherHealth()
		omenGive(b, p, b.s.known.raidOmen, 1, 20)
		b.engine.Freeze(true)
		b.pass(100) // the effects of players go on
		if n := len(b.land.raids.list); n != 1 {
			b.t.Fatalf("%d raids after the omen", n)
		}
		r := b.land.raids.list[0]
		ticks, rests := r.ticks, r.cooldown
		if b.pass(raidPause + 50); r.ticks != ticks || r.cooldown != rests || r.spawned != 0 || witherChargeLeft(boss) != left || b.witherHealth() != health {
			b.t.Errorf("a raid gets from tick %d to %d, and a wither from %d to %d", ticks, r.ticks, left, witherChargeLeft(boss))
		}
		b.engine.Freeze(false)
		if b.pass(2 * raidLook); r.ticks <= ticks || witherChargeLeft(boss) >= left {
			b.t.Errorf("after the thaw a raid gets from tick %d to %d, and a wither from %d to %d", ticks, r.ticks, left, witherChargeLeft(boss))
		}
	})
}

// TestTheLabRestarts is about the lab itself.
func TestTheLabRestarts(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 0.5))
		b.holding(p, "nether_star", 3)
		b.set(5, 64, 5, "chest")
		b.blocks.SetEntityData(b.land.Level, pos(5, 64, 5), must(nbt.Parse(`{Items:[{Slot:0b,id:"minecraft:stone",count:7}]}`)).(*nbt.Compound))
		cow := b.summon("cow", at(9.5, 64, 0.5), "{NoAI:1b}")
		b.village(-10, 64, -10)
		b.pass(5)
		old := b.save()
		b.ents.Erase(cow, entities.Erased)
		for range 2 {
			b.restart()
			if len(b.all("cow")) != 0 || len(b.all("villager")) != 3 || b.people["Anna"] == p {
				b.t.Errorf("%d cows and %d villagers after a restart", len(b.all("cow")), len(b.all("villager")))
			}
			p = b.people["Anna"]
			if st := p.Inventory.Get(p.Held); st.Item != b.s.known.star || st.Count != 3 || p.Body.Pos.X != 0.5 {
				b.t.Errorf("Anna has %+v at %v", st, p.Body.Pos)
			}
			chest := b.blocks.EntityData(b.land.Level, pos(5, 64, 5))
			if items, _ := chest.List("Items"); items.Len() != 1 {
				b.t.Errorf("the chest holds %s", nbt.Format(chest))
			}
			b.pass(3)
		}
		b.boot(old)
		if b.pass(3); len(b.all("cow")) != 1 || b.all("cow")[0].UUID != cow.UUID {
			b.t.Errorf("%d cows after a crash", len(b.all("cow")))
		}
	})
}
