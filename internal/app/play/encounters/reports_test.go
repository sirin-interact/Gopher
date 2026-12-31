package encounters

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func (r *recorder) Wants() entities.Frequent { return r.hears }

func (r *recorder) Moving(e *entity.Entity, _, to *entities.Place) bool {
	return r.ask(e, to, "Moving")
}

func (r *recorder) Phasing(e *entity.Entity, was uint8, now *uint8) bool {
	return r.ask(e, now, "Phasing", was, " ", *now)
}

// crier writes down what becomes of raids.
type crier struct {
	calls  []string
	refuse bool
	more   []*entity.Entity // that a bell shows
	legacy registry.State   // instead of the egg of a dragon
}

func (c *crier) note(what string, r Raid, more ...any) {
	c.calls = append(c.calls, fmt.Sprint(what, " ", r.Status, " ", r.Spawned, " ", fmt.Sprint(more...)))
}

func (c *crier) Raiding(_ *tick.Level, r Raid, by *entities.Player) bool {
	c.note("raiding", r, by.Name)
	return !c.refuse
}

func (c *crier) Arrived(_ *tick.Level, r Raid, wave []*entity.Entity) {
	c.note("arrived", r, len(wave) == len(r.Raiders) && len(wave) > 0 && r.Health > 0)
}

func (c *crier) Decided(_ *tick.Level, r Raid, heroes []*entities.Player) {
	c.note("decided", r, len(heroes), len(r.Heroes))
}

func (c *crier) Ended(_ *tick.Level, r Raid, why Ending) { c.note("ended", r, why) }

func (c *crier) Resonating(_ *tick.Level, _ geom.BlockPos, raiders []*entity.Entity) []*entity.Entity {
	c.calls = append(c.calls, fmt.Sprint("resonating ", len(raiders)))
	return append(raiders, c.more...)
}

func (c *crier) Revealing(_ *tick.Level, _ geom.BlockPos, _ *entity.Entity) bool {
	c.calls = append(c.calls, "revealing")
	return !c.refuse
}

func (c *crier) Bequeathing(_ *tick.Level, _ geom.BlockPos, egg *registry.State, leaves bool) bool {
	c.calls = append(c.calls, fmt.Sprint("bequeathing ", leaves))
	if c.legacy != 0 {
		*egg = c.legacy
	}
	return leaves != c.refuse
}

func TestOthersHearOfRaids(t *testing.T) {
	eachVersion(t, func(b *lab) {
		c := &crier{refuse: true}
		b.s.herald = c
		hears := func(want ...string) {
			b.t.Helper()
			if !slices.Equal(c.calls, want) {
				b.t.Errorf("heard %q, not %q", c.calls, want)
			}
			c.calls = nil
		}
		b.difficulty = easy
		b.village(0, 64, 0)
		p := b.join("Anna", at(6.5, 64, 6.5))
		p.Mode, p.Abilities.Invulnerable = entities.Creative, true
		b.s.beginRaid(b.land, p, pos(0, 64, 0), 1)
		if hears("raiding ongoing 0 Anna"); len(b.s.Raids(b.land.Level)) != 0 {
			b.t.Error("a raid that nobody wants")
		}
		c.refuse = false
		b.s.beginRaid(b.land, p, pos(0, 64, 0), 1)
		r := raidNow(b)
		if !b.s.SetWaves(b.land.Level, r.id, 1) || !b.s.SetData(b.land.Level, r.id, nbt.NewCompound().Put("a:b", int32(1))) || b.s.SetOmen(b.land.Level, 99, 1) {
			b.t.Error("raids do not change as they should")
		}
		raidWaits(b, 1)
		raidKills(b, p, raidMembers(b.land))
		b.until("victory", raidCalm+1, func() bool { return r.status == raidWon })
		if hears("raiding ongoing 0 Anna", "arrived ongoing 1 true", "decided victory 1 1 1"); len(b.s.Raids(b.land.Level)) != 1 {
			b.t.Error("a raid that was won is gone at once")
		}
		if data, _ := b.s.saveRaids(b.land).List("raids"); !data.Items[0].(*nbt.Compound).Has(raidData) {
			b.t.Error("the data of plugins is not saved")
		}
		b.pass(raidCheers + 1)
		hears("ended victory 1 FINISHED")

		b.s.beginRaid(b.land, p, pos(0, 64, 0), 1)
		b.difficulty = peaceful
		b.until("peace", raidLook+3, func() bool { return len(b.land.raids.list) == 0 })
		hears("raiding ongoing 0 Anna", "ended stopped 0 PEACE")
		b.difficulty = easy
		b.s.beginRaid(b.land, p, pos(0, 64, 0), 1)
		raidWaits(b, 1)
		for _, e := range b.all("villager") {
			b.ents.Erase(e, entities.Erased)
		}
		b.until("defeat", raidLook+3, func() bool { return raidNow(b).status == raidLost })
		hears("raiding ongoing 0 Anna", "arrived ongoing 1 true", "decided loss 1 0 0")
	})
}

// TestOthersHearOfWorseRaids has omens that come true while a raid goes on.
func TestOthersHearOfWorseRaids(t *testing.T) {
	eachVersion(t, func(b *lab) {
		c := &crier{}
		b.s.herald = c
		b.village(0, 64, 0)
		p := b.join("Anna", at(6.5, 64, 6.5))
		b.s.beginRaid(b.land, p, pos(0, 64, 0), 1)
		r := raidNow(b)
		r.started = true
		for i, x := range []struct {
			refuse      bool
			level, want int32
			asked       int
		}{{true, 1, 1, 1}, {false, 2, 3, 1}, {false, 4, worstOmen, 1}, {false, 1, worstOmen, 0}} {
			c.refuse, c.calls = x.refuse, nil
			omenGive(b, p, b.s.known.raidOmen, x.level, 2)
			if b.pass(3); r.level != x.want || len(c.calls) != x.asked {
				b.t.Errorf("omen %d: a raid of level %d, heard %q", i, r.level, c.calls)
			}
		}
	})
}

func TestOthersDecideAboutPhases(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e := b.summon("ender_dragon", at(0, 90, 0), "{DragonPhase:0}")
		b.pass(1)
		b.ears.refuse = only("Phasing")
		if b.s.setDragonPhase(e, dragonStrafes); dragonPhase(e) != dragonCircles || b.ears.count("Phasing ender_dragon 0 1") != 1 {
			b.t.Errorf("phase %d although somebody objects: %v", dragonPhase(e), b.ears.calls)
		}
		b.ears.refuse = nil
		b.ears.meddle = func(call string, _ *entity.Entity, about any) {
			if now, ok := about.(*uint8); ok {
				*now = uint8(dragonLands)
			}
		}
		if b.s.setDragonPhase(e, dragonStrafes); dragonPhase(e) != dragonLands || e.Meta[b.s.known.phase] != int32(dragonLands) {
			b.t.Errorf("phase %d, not the one that somebody has chosen", dragonPhase(e))
		}
		b.ears.meddle = func(string, *entity.Entity, any) { b.ents.Erase(e, entities.Erased) }
		b.s.setDragonPhase(e, dragonStrafes)
		b.ears.meddle = nil
		b.pass(2)
	})
}

func TestOthersHearOfTheStepsOfBosses(t *testing.T) {
	eachVersion(t, func(b *lab) {
		for _, name := range []string{"wither", "ender_dragon"} {
			b.ears.hears = 0
			e := b.summon(name, at(0.5, 90, 0.5), "{DragonPhase:0,Invul:0}")
			b.pass(2)
			b.ears.calls, b.ears.hears = nil, entities.Moves
			b.pass(3)
			if n := b.ears.count("Moving " + name); n != 3 {
				b.t.Errorf("%d steps of a %s in 3 ticks", n, name)
			}
			b.ears.refuse = only("Moving")
			was := e.Body.Pos
			if b.pass(3); e.Body.Pos != was {
				b.t.Errorf("a %s goes to %v although somebody objects", name, e.Body.Pos)
			}
			b.ears.refuse = nil
			b.ears.meddle = func(call string, _ *entity.Entity, about any) {
				if to, ok := about.(*entities.Place); ok {
					to.Pos = geom.Vec3{X: 5.5, Y: 95, Z: 5.5}
				}
			}
			if b.pass(1); e.Body.Pos != (geom.Vec3{X: 5.5, Y: 95, Z: 5.5}) {
				b.t.Errorf("a %s goes to %v, not where somebody sends it", name, e.Body.Pos)
			}
			b.ears.meddle = func(string, *entity.Entity, any) { b.ents.Erase(e, entities.Erased) }
			b.pass(2)
			b.ears.meddle = nil
		}
	})
}

func TestOthersAimWithers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(8.5, 64, 0.5))
		e, cow := b.summon("wither", at(0.5, 64, 0.5), "{NoAI:1b,Invul:0}"), b.summon("cow", at(4.5, 64, 0.5), "")
		if _, ok := b.s.Prey(cow, 0); ok || b.s.SetPrey(cow, 0, e) || b.s.SetPrey(e, 3, cow) {
			b.t.Error("a cow is no wither, and a wither has three heads")
		}
		for head := range 3 {
			b.s.SetPrey(e, head, p.Entity)
			if o, _ := b.s.Prey(e, head); o != p.Entity {
				b.t.Errorf("head %d hunts %v", head, o)
			}
		}
		b.ears.refuse = only("Targeting")
		b.s.SetPrey(e, 0, cow)
		if o, _ := b.s.Prey(e, 0); o != p.Entity {
			b.t.Error("a target that somebody has refused")
		}
		b.ears.refuse = nil
		b.s.SetPrey(e, 0, nil)
		if o, _ := b.s.Prey(e, 0); o != nil {
			b.t.Error("it still hunts")
		}
	})
}

// TestOthersSeeABarEarly asks for the bar of a wither before it was ever shown.
func TestOthersSeeABarEarly(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(3.5, 64, 0.5))
		b.s.BarFor(b.land.Level, BarOf{Wither: b.summon("wither", at(0.5, 64, 9.5), "{Invul:3}")})
		if b.pass(1); len(b.bars(p)) != 1 || p.Client.(*client).told != 2 {
			b.t.Errorf("%d operations for the bars %v, a new bar is full and then changes", p.Client.(*client).told, b.bars(p))
		}
	})
}

func TestOthersChangeBars(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(3.5, 64, 0.5))
		e := b.summon("wither", at(0.5, 64, 0.5), "{NoAI:1b,Invul:0}")
		b.pass(1)
		l, of := b.land.Level, BarOf{Wither: e}
		x, ok := b.s.BarFor(l, of)
		if !ok || len(x.Viewers) != 1 || x.Hidden || len(b.bars(p)) != 1 {
			b.t.Fatalf("the bar of a wither is %+v", x)
		}
		x.Title, x.Color, x.Flags = text.Text{Value: "mine"}, 3, 0
		b.s.ChangeBar(l, of, x)
		b.pass(2)
		if now := b.bars(p)[0]; now.Title.Value != "mine" || now.Color != 3 || now.Flags != 0 {
			b.t.Errorf("the client shows %+v", now)
		}
		x.Hidden = true
		b.s.ChangeBar(l, of, x)
		b.pass(2)
		if x, _ = b.s.BarFor(l, of); len(b.bars(p)) != 0 || !x.Hidden {
			b.t.Error("a hidden bar shows")
		}
		x.Hidden = false
		b.s.ChangeBar(l, of, x)
		if b.pass(1); len(b.bars(p)) != 1 || b.bars(p)[0].Title.Value != "mine" {
			b.t.Errorf("the bar does not come back: %v", b.bars(p))
		}
		b.s.Watch(l, of, p, false)
		if b.pass(2); len(b.bars(p)) != 0 {
			b.t.Error("somebody sees a bar who should not")
		}
		b.ents.Teleport(p.Entity, entities.Place{Level: l, Pos: at(0.5, 64, 200.5)}, "TEST")
		b.s.Watch(l, of, p, true)
		if b.pass(2); len(b.bars(p)) != 1 {
			b.t.Error("somebody far away does not see a bar who should")
		}
		if _, ok := b.s.BarFor(l, BarOf{Raid: 5}); ok {
			b.t.Error("a bar of no raid")
		}
	})
}
