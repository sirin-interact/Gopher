package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// leadJudge hears why leads come off, and says whether those of the dead leave an item.
type leadJudge struct {
	Quiet
	heard   []Untying
	refuse  bool
	drops   *bool
	entered func(e *entity.Entity)
}

func (x *leadJudge) Entered(e *entity.Entity, _ *tick.Level) {
	if f := x.entered; f != nil {
		x.entered = nil
		f(e)
	}
}

func (x *leadJudge) Untying(_ *entity.Entity, _ *Player, why Untying, _ bool, drops *bool) bool {
	if x.heard = append(x.heard, why); x.drops != nil {
		*drops = *x.drops
	}
	return !x.refuse
}

// TestLeadsOfTheGone: on the official server the lead of the dead falls in the next tick, and that of a boat also where entities leave nothing.
func TestLeadsOfTheGone(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.place(-16, 63, -16, 16, 63, 16, "stone")
		b.place(0, 64, 0, 0, 64, 0, "oak_fence")
		yes, no := true, false
		why := map[string][]Untying{"cow": {LedGone}, "oak_boat": {LedGone}}
		if b.data.Version.Protocol < saysLedGone { // as on Paper 1.21.11
			why = map[string][]Untying{"cow": {ByHand}}
		}
		ties := func(name string) *entity.Entity {
			e := b.lay(t, name, 2.5, 64, 0.5)
			b.Lead(e, b.knotAt(b.rooms[0], geom.BlockPos{Y: 64}))
			return e
		}
		for _, c := range []struct {
			being string
			drops bool
			says  *bool
			want  int32
		}{{"cow", true, nil, 1}, {"cow", false, nil, 0}, {"cow", true, &no, 0}, {"cow", false, &yes, 1}, {"oak_boat", true, nil, 1}, {"oak_boat", false, nil, 1}, {"oak_boat", true, &no, 0}} {
			if c.says != nil && len(why[c.being]) == 0 {
				continue
			}
			for _, dies := range []bool{true, false} {
				if dies && c.being != "cow" {
					continue
				}
				x := &leadJudge{drops: c.says, refuse: true}
				b.env.Listener = x
				b.rules.off["minecraft:entity_drops"] = !c.drops
				e := ties(c.being)
				if dies {
					m := e.Logic.(*Mob)
					m.Health = 0
					equal(t, "on its lead at first", b.HolderOf(e) != nil, true)
					b.pass(1)
				} else {
					b.exit(e, entity.Discarded)
				}
				equal(t, c.being+" still on its lead", b.HolderOf(e) != nil, false)
				equal(t, "knots", len(b.of("leash_knot")), 0)
				if !slices.Equal(x.heard, why[c.being]) {
					t.Errorf("%s: heard %v", c.being, x.heard)
				}
				equal(t, "leads on the ground", b.dropped()["minecraft:lead"], c.want)
				for _, o := range b.all() {
					b.exit(o, entity.Discarded)
				}
			}
		}
	})
}

// TestLeadsGoWithWhomAPluginRemoves as on Paper, where nobody hears of it. Boats leave theirs.
func TestLeadsGoWithWhomAPluginRemoves(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.place(-16, 63, -16, 16, 63, 16, "stone")
		b.place(0, 64, 0, 0, 64, 0, "oak_fence")
		x := &leadJudge{}
		b.env.Listener = x
		for being, want := range map[string]int32{"cow": 0, "oak_boat": 1} {
			x.heard = nil
			e := b.lay(t, being, 2.5, 64, 0.5)
			b.Lead(e, b.knotAt(b.rooms[0], geom.BlockPos{Y: 64}))
			b.Vanish(e)
			equal(t, being+": leads on the ground", b.dropped()["minecraft:lead"], want)
			equal(t, "knots", len(b.of("leash_knot")), 0)
			if being == "cow" {
				equal(t, "questions", len(x.heard), 0)
			}
			for _, o := range b.all() {
				b.exit(o, entity.Discarded)
			}
		}
	})
}

// TestTurnedBeingsOnTwoLeads: a plugin ties or removes the new one as soon as it is there.
func TestTurnedBeingsOnTwoLeads(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.place(-16, 63, -16, 16, 63, 16, "stone")
		b.place(0, 64, 0, 0, 64, 0, "oak_fence")
		p, _ := b.join("Anna", 3.5, 64, 0.5)
		x := &leadJudge{}
		b.env.Listener = x
		for _, c := range []struct {
			do     func(e *entity.Entity)
			tied   int
			holder *entity.Entity
		}{{func(e *entity.Entity) { b.Lead(e, p.Entity) }, 1, p.Entity}, {b.Vanish, 0, nil}} {
			e, m := b.put("hoglin", 2.5, 64, 0.5)
			b.Lead(e, b.knotAt(b.rooms[0], geom.BlockPos{Y: 64}))
			x.entered = c.do
			o := b.turnInto(e, m, b.Types.ID("minecraft:zoglin"), Zombified)
			b.pass(1)
			equal(t, "leads", len(b.rooms[0].tied), c.tied)
			equal(t, "holder", b.HolderOf(o), c.holder)
			equal(t, "knots", len(b.of("leash_knot")), 0)
			equal(t, "leads on the ground", b.dropped()["minecraft:lead"], int32(1))
			for _, o := range b.all() {
				if !isPlayer(o) {
					b.exit(o, entity.Unloaded)
				}
			}
		}
	})
}

// TestTurnedBeingsKeepTheirLead as on the official server.
func TestTurnedBeingsKeepTheirLead(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.place(-16, 63, -16, 16, 63, 16, "stone")
		b.place(0, 64, 0, 0, 64, 0, "oak_fence")
		x := &leadJudge{}
		b.env.Listener = x
		for from, to := range map[string]string{"hoglin": "zoglin", "pig": "zombified_piglin"} {
			e, m := b.put(from, 2.5, 64, 0.5)
			knot := b.knotAt(b.rooms[0], geom.BlockPos{Y: 64})
			b.Lead(e, knot)
			if from == "pig" {
				b.turnsInto(b.level, e, nil, "minecraft:zombified_piglin")
			} else {
				b.turnInto(e, m, b.Types.ID("minecraft:zoglin"), StruckByLightning)
			}
			b.pass(3)
			o := b.only(b.Types.Info(b.Types.ID(key.MC(to))).Class)
			equal(t, to+" on the same lead", b.HolderOf(o), knot)
			equal(t, "leads", len(b.roomOf(o).tied), 1)
			equal(t, "leads on the ground", b.dropped()["minecraft:lead"], 0)
			equal(t, "questions", len(x.heard), 0)
			b.exit(o, entity.Unloaded)
			b.exit(knot, entity.Discarded)
		}
	})
}

// TestSavedLeadsOfAnybody: the official server ties also those that take no lead from a player.
func TestSavedLeadsOfAnybody(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.place(-16, 63, -16, 16, 63, 16, "stone")
		b.place(0, 64, 0, 0, 64, 0, "oak_fence")
		for _, name := range []string{"skeleton", "slime", "zombified_piglin"} {
			e := b.load(t, name, geom.Vec3{X: 2.5, Y: 64, Z: 0.5}, "leash", []int32{0, 64, 0})
			b.pass(3)
			equal(t, name+" on a lead", b.HolderOf(e) != nil, true)
			b.exit(e, entity.Killed)
			equal(t, "leads on the ground", b.dropped()["minecraft:lead"], int32(1))
			b.exit(b.must("ItemEntity"), entity.Discarded)
		}
	})
}
