package encounters

import (
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Whoever looks for what was hit begins with the box of the whole body.
func TestDragonPartsStayInside(t *testing.T) {
	b := entity.Body{Pos: at(10, 70, -20), Size: entity.Size{Width: 16, Height: 8}}
	var parts []geom.AABB
	for yaw := range 360 {
		b.Rot.Yaw = float32(yaw - 180)
		parts = dragonParts(&b, 0, parts)
		whole := b.Box()
		for i, x := range parts {
			if x.Min.X < whole.Min.X || x.Min.Y < whole.Min.Y || x.Min.Z < whole.Min.Z || x.Max.X > whole.Max.X || x.Max.Y > whole.Max.Y || x.Max.Z > whole.Max.Z {
				t.Errorf("yaw %v: part %d is outside: %v", b.Rot.Yaw, i, x)
			}
		}
		x, z := dragonAhead(b.Rot.Yaw)
		if d := math.Remainder(float64(dragonYaw(at(x, 0, z))-b.Rot.Yaw), 360); math.Abs(d) > 1e-3 {
			t.Errorf("yaw %v flies like yaw %v", b.Rot.Yaw, dragonYaw(at(x, 0, z)))
		}
		for _, turns := range []float32{0, 3, -8} {
			x, z := dragonAhead(b.Rot.Yaw - turns*18/math.Pi)
			for i, c := range []geom.AABB{{Min: at(10+6.5*x-0.5, 71, -20+6.5*z-0.5), Max: at(10+6.5*x+0.5, 72, -20+6.5*z+0.5)}, {Min: at(10+5.5*x-1.5, 70, -20+5.5*z-1.5), Max: at(10+5.5*x+1.5, 73, -20+5.5*z+1.5)}} {
				if got := dragonParts(&b, turns, nil); apart(got[i].Min, c.Min)+apart(got[i].Max, c.Max) > 1e-5 || !slices.Equal(got[2:], parts[2:]) {
					t.Errorf("yaw %v, after %v degrees: part %d is %v", b.Rot.Yaw, turns, i, got[i])
				}
			}
		}
	}
	if len(parts) != 8 {
		t.Errorf("%d parts", len(parts))
	}
}

func TestAttacksOnParts(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		e := dragonIn(b, dragonHovers, at(0.5, 64, 0.5), ",NoAI:1b")
		mob := e.Logic.(*entities.Mob)
		x, z := dragonAhead(e.Body.Rot.Yaw)
		front, tail := at(0.5+9*x, 64, 0.5+9*z), at(0.5-9*x, 64, 0.5-9*z)
		p := b.join("Anna", front)
		b.holding(p, "iron_sword", 1)
		b.pass(20)
		hit := func(id entity.ID) (known bool, lost float32) {
			mob.SetPause(0)
			mob.Parts = nil // as after a command has changed it
			b.ents.SetHealth(e, 200)
			known = b.s.Attack(p, id)
			return known, 200 - dragonHealth(e)
		}
		for _, id := range []entity.ID{e.ID, e.ID - 1, e.ID + 9, 0, -1} {
			if known, lost := hit(id); known || lost != 0 {
				b.t.Errorf("id %d: %t, %v", id-e.ID, known, lost)
			}
		}
		for _, c := range []struct {
			from geom.Vec3
			id   entity.ID
			hits bool
		}{{front, 1, true}, {front, 2, true}, {front, 6, false}, {tail, 6, true}, {tail, 1, false}, {at(60, 64, 60), 3, false}} {
			b.carry(p, b.land, c.from)
			if known, lost := hit(e.ID + c.id); !known || (lost > 0) != c.hits {
				b.t.Errorf("part %d from %v: %t, it loses %v", c.id, c.from, known, lost)
			}
			if b.s.aim != (aim{}) {
				b.t.Errorf("it is still aimed at: %+v", b.s.aim)
			}
		}

		// No critical hits, but maces smash.
		b.carry(p, b.land, front)
		b.pass(30)
		_, stands := hit(e.ID + 1)
		b.pass(30)
		if _, neck := hit(e.ID + 2); (stands > neck+0.1) == b.s.known.wholeNeck {
			b.t.Errorf("its head takes %v, its neck %v", stands, neck)
		}
		b.pass(30)
		p.Body.OnGround, p.Fallen = false, 5
		if _, falls := hit(e.ID + 1); !dragonNear(stands, falls) || p.Fallen != 5 || p.Body.OnGround {
			b.t.Errorf("a falling player hits with %v instead of %v, then it falls %v", falls, stands, p.Fallen)
		}
		b.holding(p, "mace", 1)
		b.pass(60)
		if _, smashes := hit(e.ID + 1); smashes <= stands || p.Fallen != 0 || p.Body.OnGround {
			b.t.Errorf("a mace takes %v, a sword %v, then the player falls %v", smashes, stands, p.Fallen)
		} else {
			b.pass(60)
			p.Body.OnGround, p.Fallen = true, 5
			if _, usual := hit(e.ID + 1); !dragonNear(usual, smashes) {
				b.t.Errorf("a smash takes %v instead of %v", smashes, usual)
			}
		}

		// Who is carried away during a hit does not fall any more.
		b.holding(p, "iron_sword", 1)
		p.Body.OnGround, p.Fallen = false, 5
		b.ears.meddle = func(string, *entity.Entity, any) { b.carry(p, b.land, tail) }
		if hit(e.ID + 1); p.Fallen != 0 {
			b.t.Errorf("after a teleport a player falls %v", p.Fallen)
		}
		b.ears.meddle = nil

		b.carry(p, b.in(overworld), front)
		if known, lost := hit(e.ID + 1); known || lost != 0 {
			b.t.Errorf("from another land: %t, %v", known, lost)
		}
		b.carry(p, b.land, front)
		b.ents.Kill(e)
		b.pass(1)
		b.ears.calls = nil
		if !b.s.Attack(p, e.ID+1) && b.s.here(b.land, e) || b.ears.count("Hurting") != 0 {
			b.t.Errorf("a hit on a dead dragon: %v", b.ears.calls)
		}
	})
}

// An arrow hits the part that it meets, and flies on where there is none.
func TestArrowsHitPartsOfDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 60.5))
		e := dragonIn(b, dragonHovers, at(0.5, 80, 0.5), ",NoAI:1b")
		for i, part := range e.Logic.(*entities.Mob).Parts {
			b.ents.SetHealth(e, 200)
			e.Logic.(*entities.Mob).SetPause(0)
			middle := times(plus(part.Min, part.Max), 0.5)
			var hit aim
			b.ears.meddle = func(call string, _ *entity.Entity, _ any) {
				if call == "Hurting ender_dragon" {
					hit = b.s.aim
				}
			}
			arrow := b.shoot(p.Entity, at(middle.X, part.Max.Y+3, middle.Z), at(0, -1, 0), 2)
			b.until("it hits", 20, func() bool { return dragonHealth(e) < 200 })
			if closest := hit.part; closest != i && !entity.Overlap(e.Logic.(*entities.Mob).Parts[closest], part) || hit.direct != arrow {
				b.t.Errorf("above part %d it hits %d", i, closest)
			}
		}
	})
}

func TestDragonsHurtWhatTheyTouch(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		x, z := dragonAhead(0)
		head, wing, middle := at(6.5*x, 65, 6.5*z), at(5*z, 65, -5*x), at(z, 65, -x)
		for _, c := range []struct {
			what  string
			phase int32
			where geom.Vec3
			mode  entities.Mode
			hit   float32
			flies bool
		}{
			{"its head", dragonHovers, head, entities.Survival, 10, false},
			{"a wing", dragonCircles, wing, entities.Survival, 5, true},
			{"a wing from below", dragonCharges, plus(wing, at(0, -3.5, 0)), entities.Survival, 5, true},
			{"a wing at rest", dragonLooks, wing, entities.Survival, 0, true},
			{"a wing at rest from below", dragonLooks, plus(wing, at(0, -3.5, 0)), entities.Survival, 0, true},
			{"a wing while it hovers", dragonHovers, wing, entities.Survival, 0, true},
			{"both wings at rest", dragonLooks, middle, entities.Survival, 0, true},
			{"its head at rest", dragonLooks, head, entities.Survival, 10, false},
			{"a wing and a creative player", dragonCircles, wing, entities.Creative, 0, false},
			{"its head and a spectator", dragonHovers, head, entities.Spectator, 0, false},
			{"nothing", dragonHovers, at(14, 64, 14), entities.Survival, 0, false},
		} {
			perch := plus(b.s.perch(b.land), at(0, 10, 0))
			p := b.join("Anna", plus(minus(c.where, at(0, 64, 0)), perch))
			p.Mode = c.mode
			other := b.summon("ender_dragon", at(-2, 64, 2), "{NoAI:1b}")
			e := b.summon("ender_dragon", perch, "{NoAI:1b}")
			b.pass(1)
			v := p.Body.Vel
			b.s.touchDragon(b.land, e, c.phase)
			if lost := 20 - p.Health; lost != c.hit || (p.Body.Vel.Y > v.Y+0.1) != c.flies && c.hit != 10 || dragonHealth(other) != 200 {
				b.t.Errorf("%s: it takes %v, speed %v", c.what, lost, p.Body.Vel)
			}
			if away := (p.Body.Pos.X-perch.X)*p.Body.Vel.X + (p.Body.Pos.Z-perch.Z)*p.Body.Vel.Z; c.flies && (away <= 0 || math.Hypot(p.Body.Vel.X, p.Body.Vel.Z) > dragonHurls+0.5) {
				b.t.Errorf("%s: thrown with %v from %v", c.what, p.Body.Vel, p.Body.Pos)
			}
			if thrown := minus(p.Body.Vel, v); c.flies && c.hit == 0 && math.Abs(math.Hypot(thrown.X, thrown.Z)-min(4/dragonFar(p.Body.Pos, perch), dragonHurls)) > 1e-6 {
				b.t.Errorf("%s: thrown with %v", c.what, thrown)
			}
			e.Logic.(*entities.Mob).SetPause(e.Logic.(*entities.Mob).MostPause())
			p.Health = 20
			entities.LivingOf(p.Entity).SetPause(0)
			if b.s.touchDragon(b.land, e, c.phase); p.Health != 20 {
				b.t.Errorf("%s: a dragon that was just hurt takes %v", c.what, 20-p.Health)
			}
			b.ents.Erase(e, entities.Erased)
			b.ents.Erase(other, entities.Erased)
			b.leave(p)
		}
	})
}

func TestDragonsAskBeforeTheyThrow(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		x, z := dragonAhead(0)
		wing := at(5*z, 65, -5*x)
		for _, refuses := range []bool{false, true} {
			o := b.summon("cow", wing, "{NoAI:1b}")
			e := b.summon("ender_dragon", at(0, 64, 0), "{NoAI:1b}")
			b.ears.calls = nil
			b.ears.refuse = func(call string) bool { return refuses && call == "Shoving cow PUSH" }
			b.s.touchDragon(b.land, e, dragonLooks)
			if b.ears.count("Shoving cow PUSH") != 1 || (o.Body.Vel.Y > 0) == refuses {
				b.t.Errorf("refused %t: the cow flies with %v, asked %v", refuses, o.Body.Vel, b.ears.calls)
			}
			b.ents.Erase(o, entities.Erased)
			b.ents.Erase(e, entities.Erased)
		}
	})
}

// Those whom a dragon touches may die or vanish while others hear of it.
func TestDragonsTouchWhoVanishes(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		var cows []*entity.Entity
		for i := range 6 {
			cows = append(cows, b.summon("cow", at(float64(i)*3-7, 64, 0.5), "{NoAI:1b,Health:4f}"))
		}
		b.ears.meddle = func(call string, e *entity.Entity, _ any) {
			if call == "Hurting cow" {
				for _, o := range cows {
					if o != e && b.s.here(b.land, o) {
						b.ents.Erase(o, entities.Erased)
					}
				}
			}
		}
		dragonIn(b, dragonCircles, at(0.5, 64, 0.5), "")
		if n := b.ears.count("Hurting cow"); n != 1 || b.ears.count("Dying cow") != 1 {
			b.t.Errorf("%d cows are hurt, asked %v", n, b.ears.calls)
		}

		// Who hears of the hit takes the dragon or the victim away.
		x, z := dragonAhead(0)
		head, wing := at(100+6.5*x, 65, 6.5*z), at(100+5*z, 65, -5*x)
		for _, dragon := range []bool{true, false} {
			one, two := b.summon("sheep", wing, "{NoAI:1b}"), b.summon("sheep", head, "{NoAI:1b}")
			e := b.summon("ender_dragon", at(100, 64, 0), "{NoAI:1b}")
			b.ears.meddle = func(call string, o *entity.Entity, _ any) {
				if call == "Hurting sheep" && o == one {
					if dragon {
						o = e
					}
					b.ents.Erase(o, entities.Erased)
				}
			}
			b.s.touchDragon(b.land, e, dragonCircles)
			if one.Body.Vel.Y > 0 && !dragon || (dragonHealth(two) == 8) != dragon {
				b.t.Errorf("the dragon goes: %t, the sheep fly with %v and have %v", dragon, one.Body.Vel, dragonHealth(two))
			}
			for _, o := range []*entity.Entity{one, two, e} {
				b.ents.Erase(o, entities.Erased)
			}
		}
	})
}

func TestDragonsBreakBlocks(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		build := func() *entity.Entity {
			b.fill(-1, 70, -1, 1, 70, 1, "stone")
			for i, name := range []string{"obsidian", "iron_bars", "crying_obsidian", "oak_slab[waterlogged=true]", "water", "stone", "chest", "light", "glowstone"} {
				b.set(int32(i%3)-1, 70, int32(i/3)-1, name)
			}
			b.blocks.SetEntityData(b.land.Level, pos(-1, 70, 1), must(nbt.Parse(`{Items:[{Slot:0b,id:"minecraft:nether_star",count:7}]}`)).(*nbt.Compound))
			b.news, b.ears.calls = nil, nil
			return b.summon("ender_dragon", at(0.5, 69.5, 0.5), "{DragonPhase:10}")
		}
		row := func() (list []string) {
			for i := range int32(9) {
				list = append(list, b.name(i%3-1, 70, i/3-1))
			}
			return list
		}
		before := []string{"obsidian", "iron_bars", "crying_obsidian", "oak_slab", "water", "stone", "chest", "light", "glowstone"}

		b.rules["minecraft:mob_griefing"] = 0
		e := build()
		if b.pass(1); !slices.Equal(row(), before) || b.ears.count("Exploding") != 0 {
			b.t.Errorf("without the rule: %v, asked %v", row(), b.ears.calls)
		}
		b.ents.Erase(e, entities.Erased)

		b.rules["minecraft:mob_griefing"] = 1
		e = build()
		b.ears.refuse = only("Exploding")
		if b.pass(1); !slices.Equal(row(), before) || b.ears.count("Exploding ender_dragon") != 1 || len(b.events(b.s.known.dragonBreaks)) != 0 {
			b.t.Errorf("refused: %v, asked %v", row(), b.ears.calls)
		}
		b.ents.Erase(e, entities.Erased)

		e = build()
		b.ears.refuse = nil
		b.ears.meddle = func(_ string, _ *entity.Entity, about any) {
			if x, ok := about.(*blocks.Blast); ok {
				x.Blocks = nil
			}
		}
		if b.pass(1); !slices.Equal(row(), before) || len(b.events(b.s.known.dragonBreaks)) != 0 {
			b.t.Errorf("a listener spares all: %v", row())
		}
		b.ents.Erase(e, entities.Erased)

		e = build()
		b.set(0, 73, 0, "torch")
		b.set(0, 72, 0, "stone")
		b.set(0, 71, -6, "stone") // in its head and its neck
		b.set(1, 71, -1, "dragon_egg")
		breaks := []geom.BlockPos{pos(0, 71, -6), pos(1, 71, -1), pos(-1, 70, 0), pos(1, 70, 0), pos(-1, 70, 1), pos(1, 70, 1), pos(0, 72, 0)}
		b.ears.meddle = func(_ string, _ *entity.Entity, about any) {
			if x, ok := about.(*blocks.Blast); ok {
				if len(x.Blocks) != len(breaks) || slices.ContainsFunc(breaks, func(at geom.BlockPos) bool { return !slices.Contains(x.Blocks, at) }) {
					b.t.Errorf("asked for %v, not for %v", x.Blocks, breaks)
				}
				if x.How != blocks.BreaksBlocks || x.Yield != 0 { // guards take no notice of what keeps blocks
					b.t.Errorf("an explosion of the kind %d that lets %v of the blocks drop", x.How, x.Yield)
				}
				x.Blocks = append(slices.DeleteFunc(x.Blocks, func(at geom.BlockPos) bool { return at == pos(1, 70, 1) }), pos(5000, 70, 0))
			}
		}
		b.pass(1)
		if want := []string{"obsidian", "iron_bars", "crying_obsidian", "water", "water", "air", "air", "light", "glowstone"}; !slices.Equal(row(), want) {
			b.t.Errorf("left are %v", row())
		}
		if n := b.name(1, 71, -1); n != "air" || b.lying("dragon_egg") != 0 {
			b.t.Errorf("instead of an egg there is %s, and %d eggs drop", n, b.lying("dragon_egg"))
		}
		if b.ears.count("Exploding ender_dragon") != 1 || len(b.events(b.s.known.dragonBreaks)) != 1 {
			b.t.Errorf("asked %v, to be seen %d times", b.ears.calls, len(b.events(b.s.known.dragonBreaks)))
		}
		if b.lying("nether_star") != 7 || b.lying("chest") != 0 || b.lying("stone") != 0 {
			b.t.Errorf("on the ground: %d stars, %d chests, %d stones", b.lying("nether_star"), b.lying("chest"), b.lying("stone"))
		}
		b.ears.meddle = nil
		if b.pass(2); b.name(0, 73, 0) != "air" {
			b.t.Errorf("a %s stays in the air", b.name(0, 73, 0))
		}
	})
}
