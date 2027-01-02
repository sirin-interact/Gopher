package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const reinless key.Key = "minecraft:non_controlling_rider" // a tag of those who sit on a mob without steering it

// bid is how a rider wants its mount to go.
type bid struct {
	gait
	yaw   float32
	since uint64 // when the rider chose its way, or stopped
}

// reins says who gets a being on: a mob that it steers, or one that steers it. The wilful also go their own way then, and so does a
// ravager under raiders.
func (t *thought) reins() {
	e := t.e
	t.bridles()
	if len(e.Riders) > 0 {
		_, ravager := t.m.Nature.(*Ravager)
		if o := t.w.room.ents.ByID(e.Riders[0]); o != nil && t.w.s.obeysMob(t.m, o) && !t.m.kind.wilful && !(ravager && RaiderOf(o) != nil) {
			t.yoke, t.m.mind.since = walks|looks|jumps, 0
		}
	}
}

// bridles finds the mob that a being steers.
func (t *thought) bridles() {
	if v, x := t.mob(t.e.Vehicle); x != nil && slices.Index(v.Riders, t.e.ID) == 0 && t.w.s.obeysMob(x, t.e) {
		t.mount, t.under = &v.Body, x
	}
}

// treads returns the species that says where the legs of a being may go. On something that walks on lava it is that one.
func (t *thought) treads() *species {
	if t.mount != nil && t.under.kind.skims {
		return t.under.kind
	}
	return t.m.kind
}

// legs returns the body that gets a being on: its own, or that of its mount.
func (t *thought) legs() *entity.Body {
	if t.mount != nil {
		return t.mount
	}
	return t.b
}

// obeysMob reports whether a being goes where a mob on its back wants to.
func (s *Entities) obeysMob(m *Mob, rider *entity.Entity) bool {
	x, ok := rider.Logic.(*Mob)
	return ok && x.kind != nil && !x.Dead() && m.kind != nil && m.kind.roams == afoot && !m.Still && !s.data.Tagged(entityTypes, reinless, rider.Type)
}

// bids tells the mount how its rider wants to get on.
func (t *thought) bids() {
	if g, since := t.gait, t.m.mind.since; t.mount != nil && (g.ahead != 0 || g.side != 0 || g.jump || since == t.w.s.clock) {
		t.m.mind.tells = bid{g, t.b.Rot.Yaw, since}
		t.plan(deed{do: pulls, other: t.e.Vehicle})
	}
}

// pulls passes a bid on. A mount has its own speed.
func pulls(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	v := s.roomOf(e).ents.ByID(d.other)
	x, ok := entityLogic[*Mob](v)
	if !ok || v.ID != e.Vehicle {
		return
	}
	g, own := m.mind.tells, m.Value(s.known.speed)
	if own > 0 {
		share := x.Value(s.known.speed) / own
		g.ahead, g.side, g.pace = g.ahead*share, g.side*share, float32(float64(g.pace)*share)
	}
	x.mind.told = g
}

// follows makes a mount do what its rider has told it. It returns false when it goes its own way, which it may have chosen since.
func (t *thought) follows() bool {
	x := &t.m.mind.told
	if t.yoke == 0 && (x.since == 0 || x.since < t.m.mind.since) {
		return false
	}
	if x.gait != (gait{}) {
		t.gait, t.b.Rot.Yaw, x.gait = x.gait, x.yaw, gait{}
	}
	return true
}
