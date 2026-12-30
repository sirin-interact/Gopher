package encounters

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Plugins hear of everything that this package takes away, and why.
func TestWhyThingsGo(t *testing.T) {
	eachVersion(t, func(b *lab) {
		gone := func(what, why string, n int) {
			b.t.Helper()
			if b.ears.count("Going "+what) != n || b.ears.count("Going "+what+" "+why) != n {
				b.t.Errorf("not %d times %s %s: %v", n, what, why, b.ears.calls)
			}
			b.ears.calls = nil
		}
		skull := b.summon("wither_skull", at(0.5, 200, 0.5), "{acceleration_power:0d}")
		b.pass(1)
		b.land.skulls.mind(skull).age = skullLasts
		b.pass(1)
		gone("wither_skull", "DESPAWN", 1)

		b.summon("dragon_fireball", at(0.5, 65, 0.5), "{Motion:[0d,-1d,0d]}")
		b.pass(3)
		gone("dragon_fireball", "HIT", 1)

		f := standingFrame(20, 20)
		b.buildFrame(f, "soul_sand")
		b.ears.meddle = func(call string, _ *entity.Entity, _ any) {
			if strings.HasPrefix(call, "Spawning wither") {
				b.set(f.foot.X, f.foot.Y, f.foot.Z, "stone")
			}
		}
		b.land.placed = append(b.land.placed, f.heads[0])
		b.pass(1)
		b.ears.meddle = nil
		gone("wither", "DISCARD", 1)

		raidHere(b, 1)
		raiders := map[string]int{}
		for _, e := range raidWaits(b, 1).alive {
			raiders[strings.TrimPrefix(string(b.types.Info(e.Type).Key), "minecraft:")]++
		}
		b.difficulty = peaceful
		b.pass(3)
		calls := b.ears.calls
		for what, n := range raiders {
			b.ears.calls = calls
			gone(what, "DESPAWN", n)
		}
	})
}

func TestWhyThingsGoInTheEnd(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		respawnReady(b)
		respawnCall(b, respawnSides...)
		b.ears.calls = nil
		b.until("a dragon", 700, func() bool { return len(b.all("ender_dragon")) == 1 })
		if n := b.ears.count("Going end_crystal"); n != 4 || b.ears.count("Going end_crystal EXPLODE") != 4 {
			b.t.Errorf("%d crystals go: %v", n, b.ears.calls)
		}
		e := onlyDragon(b)
		b.s.setDragonPhase(e, dragonBreathes)
		b.s.leaveMist(b.land, e.Body.Pos, e.UUID, dragonBreathed, anyMist)
		b.land.dragons.mind(e).cloud = b.all("area_effect_cloud")[0].ID
		b.s.endBreath(b.land, b.land.dragons.mind(e))
		if b.ears.count("Going area_effect_cloud DESPAWN") != 1 || len(b.all("area_effect_cloud")) != 0 {
			b.t.Errorf("the breath goes: %v", b.ears.calls)
		}
	})
}

// An explosion pushes a wither that it cannot hurt, but not one that somebody protects.
func TestExplosionsPushWithers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		for _, c := range []struct {
			name, more    string
			refuse        func(string) bool
			hurts, pushes bool
		}{
			{"any", "{NoAI:1b}", nil, true, true},
			{"one that charges", "{Invul:200}", nil, false, true},
			{"one that somebody protects", "{NoAI:1b}", only("Hurting wither"), false, false},
		} {
			e := b.summon("wither", at(0.5, 90, 0.5), c.more)
			before := e.Body.Vel
			b.ears.refuse = c.refuse
			b.blocks.Explode(b.land.Level, blocks.Explosion{At: at(3.5, 90, 0.5), Power: 4, Spares: true})
			if x := entities.LivingOf(e); (x.Health < float32(x.Value(b.s.known.maxHealth))) != c.hurts || (e.Body.Vel != before) != c.pushes {
				b.t.Errorf("%s: %v health, it flies at %v", c.name, x.Health, e.Body.Vel)
			}
			b.ears.refuse = nil
			b.ents.Erase(e, entities.Erased)
		}
	})
}

// Bottles take the breath of a dragon, and what its fireballs leave.
func TestBottlesTakeTheBreathOfDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(20.5, 64, 0.5))
		e := dragonIn(b, dragonHovers, at(0.5, 90, 0.5), "")
		full := b.data.ID(itemTypes, "minecraft:dragon_breath")
		for _, mist := range []dragonMist{dragonSpat, dragonBreathed} {
			c := b.s.leaveMist(b.land, at(21.5, 64, 0.5), e.UUID, mist, anyMist)
			b.holding(p, "glass_bottle", 1)
			if used := b.ents.UseItem(p, false); !used || p.Inventory.Get(p.Held).Item != full || c.Logic.(*entities.Cloud).Radius != float64(mist.radius)-0.5 {
				b.t.Errorf("used: %t, it holds %+v, the cloud is %v wide", used, p.Inventory.Get(p.Held), c.Logic.(*entities.Cloud).Radius)
			}
			b.ents.Erase(c, entities.Erased)
		}
	})
}

// How far a client may be ahead is up to the owner of the server.
func TestReachOfDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 0.5))
		for lenient, hits := range map[float64]bool{3: true, 1: false} {
			b.ents.Decided(b.land.Level).Leniency = lenient
			e := dragonIn(b, dragonHovers, at(0.5, 90, 0.5), "")
			head := b.s.shapeDragon(b.land, e)[dragonHead]
			b.ents.Move(p.Entity, entities.Place{Level: b.land.Level, Pos: geom.Vec3{X: head.Min.X + 0.5, Y: head.Max.Y + 5 - 1.62, Z: head.Min.Z + 0.5}})
			if b.s.Attack(p, e.ID+1); (dragonHealth(e) < 200) != hits {
				b.t.Errorf("%v blocks ahead: %v health", lenient, dragonHealth(e))
			}
			long := must(nbt.Parse(`{max_reach:6f}`))
			b.holding(p, "stick", 1)
			p.Inventory.Set(p.Held, b.goods.Items.With(p.Inventory.Get(p.Held), b.data.ID("minecraft:data_component_type", "minecraft:attack_range"), long))
			b.ents.SetHealth(e, 200)
			entities.LivingOf(e).SetPause(0)
			if b.s.Attack(p, e.ID+1); dragonHealth(e) == 200 {
				b.t.Errorf("%v blocks ahead: a long weapon does nothing", lenient)
			}
			p.Inventory.Set(p.Held, item.Stack{})
			b.ents.Erase(e, entities.Erased)
		}
	})
}
