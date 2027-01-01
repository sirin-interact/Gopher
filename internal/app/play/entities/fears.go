package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	zombieDread = 8.0
	dreadLooks  = 20 // ticks between two looks at who is around, and between two for a monster among them
	dreadPace   = 0.75
	dreadHop    = 2  // blocks to each side of most ways, which lead anywhere
	dreadFar    = 14 // one of so many ways leads far away from the monster
	dreadRest   = 3  // ticks between two ways
)

type scare struct {
	class string
	reach float64
}

// villagerScares are the monsters besides zombies that villagers run from, and from how many blocks.
var villagerScares = [...]scare{{"Pillager", 15}, {"Evoker", 12}, {"Illusioner", 12}, {"Ravager", 12}, {"Vindicator", 10}, {"Zoglin", 10}, {"Vex", 8}}

// fears is what a villager runs from.
type fears struct {
	of     entity.ID   // the closest monster of its last look, 0 for none
	around []entity.ID // all monsters that it saw when it looked at everybody
	turn   int32       // one more than its age at such a look, modulo dreadLooks, and 0 before it is known
	hurt   bool        // something had hurt it not long before its last look
	rest   int32       // ticks since its last way
	hit    int32       // Mob.scared of its last hit
	ways   int32       // since then
}

// menaces is what the start finds out about these monsters.
type menaces struct {
	kinds []registry.ID
	reach []float64 // by entity type
	most  float64
}

// fearing lets villagers run from monsters and from what has hurt them.
func fearing() villagerPart {
	d := &menaces{}
	return villagerPart{
		goals: []goal{
			villagerFlees(1, "avoid_entity", func(t *thought) bool { return t.villager().fears.of != 0 }),
			villagerFlees(1, "panic", func(t *thought) bool {
				return t.villager().fears.hurt && t.villager().mood(t.e) != BellRung
			}),
		},
		learn: d.learn, act: d.looks, renews: func(x, was *Villager) { x.fears = was.fears },
	}
}

func (d *menaces) learn(s *Entities) {
	d.reach, d.most = make([]float64, len(s.data.Entities)), 0
	d.kinds = s.typesOf(func(kind registry.ID, k *registry.EntityType) bool {
		for _, x := range append(villagerScares[:], scare{"Zombie", zombieDread}) {
			if k.Is(x.class) && !k.Is("ZombifiedPiglin") {
				d.reach[kind], d.most = x.reach, max(d.most, x.reach)
			}
		}
		return d.reach[kind] > 0
	})
}

// looks lets a villager notice that something has hurt it, and the closest monster that it sees and is afraid of. It has to have seen
// that one before, when it looked at everybody around.
func (d *menaces) looks(t *thought, x *Villager) {
	if x.fears.turn == 0 {
		x.fears.turn = 1 + int32(roll(t.e, 3)*dreadLooks)
	}
	if t.e.Age%dreadLooks == x.fears.turn-1 {
		x.fears.around = x.fears.around[:0]
		if t.w.room.has(d.kinds) {
			set := entity.KindsOf(d.kinds)
			t.w.room.ents.AroundOf(&set, entity.Grow(t.e.Body.Box(), d.most, d.most, d.most), func(o *entity.Entity) bool {
				if d.scares(t, o) {
					x.fears.around = append(x.fears.around, o.ID)
				}
				return true
			})
		}
	}
	if (t.e.Age+int32(t.e.ID))%dreadLooks != dreadLooks/2 { // one that dozes is woken up for the ticks after 0
		return
	}
	x.fears.hurt = t.e.Age < t.m.scared
	if x.fears.of = 0; x.mood(t.e) == BellRung { // which counts for more
		return
	}
	most := math.Inf(1)
	for _, id := range x.fears.around {
		if o := t.w.room.ents.ByID(id); o != nil {
			if far := between(o.Body.Pos, t.b.Pos); far < most && d.scares(t, o) {
				x.fears.of, most = id, far
			}
		}
	}
}

func (d *menaces) scares(t *thought, o *entity.Entity) bool {
	m, reach := bodyOf(o), d.reach[o.Type]
	return m != nil && !m.Dead() && !m.harmless() && between(o.Body.Pos, t.b.Pos) <= reach*reach && t.sees(o)
}

// panicking reports whether a villager has noticed that it was hurt or is afraid of a monster.
func (t *thought) panicking() bool { f := &t.villager().fears; return f.hurt || f.of != 0 }

// villagerFlees lets a villager run around while it is afraid, and once far away from whoever has hurt it. One with a customer stops after a way.
func villagerFlees(rank int8, name string, afraid func(*thought) bool) goal {
	return goal{name: name, rank: rank, uses: walks, each: true, begin: func(t *thought) bool { return afraid(t) && t.mayLook() && t.flees() },
		stay: func(t *thought) bool { return t.walking() || t.villager().customer == 0 && afraid(t) }, run: func(t *thought) {
			x := &t.villager().fears
			if t.walking() {
				x.rest = 0
			} else if x.rest++; x.rest >= dreadRest && t.mayLook() {
				t.flees()
			}
		}, end: halts}
}

// flees sends a villager that is afraid on its next way. Whoever calls it has asked mayLook.
func (t *thought) flees() bool {
	x := &t.villager().fears
	if x.hit != t.m.scared {
		x.hit, x.ways = t.m.scared, 0
	}
	if x.ways == 1 && x.hurt && t.m.hurtAt+fright == x.hit { // the first way after a hit leads anywhere
		if by := t.w.room.ents.ByUUID(t.m.hurtBy); by != nil && t.fleesFar(by.Body.Pos) {
			return true
		}
	}
	if t.m.mind.dice.below(dreadFar) == 0 {
		if o := t.w.room.ents.ByID(x.of); o != nil && t.fleesFar(o.Body.Pos) {
			return true
		}
	}
	to, ok := t.place(dreadHop, dreadHop, nil)
	return ok && t.dashes(to)
}

func (t *thought) fleesFar(from geom.Vec3) bool {
	to, ok := t.farther(from)
	return ok && t.dashes(to)
}

func (t *thought) dashes(to geom.Vec3) bool {
	t.walk(to, dreadPace, 0)
	if !t.looked || !t.walking() {
		return false
	}
	t.villager().fears.ways++
	return true
}
