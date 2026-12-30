package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	playReach  = 16.0 // blocks to another child, and to a bed
	playUp     = 8.0
	playRuns   = 0.6
	playBreath = 24  // ticks that it may stand after a run
	playClose  = 4.0 // squared, blocks to whom it runs after, where it stops
	playWalks  = 0.5
	playEvery  = 10 // ticks between two looks at the others
	bedsAgain  = 40 // ticks until a child looks for a bed again, and up to so many more
	bedsMore   = 320
	hopsLeast  = 60 // ticks on a bed, and up to so many more
	hopsMore   = 480
	hopRests   = 0.3 // how likely it stands for a while after a jump
	hopRest    = 36  // ticks at most
	bedWalks   = 200 // ticks that it may take to a bed
	hopsOn     = 1.0 // blocks sideways to the middle of the bed
	playsOnBed = key.Key("minecraft:villager_babies_can_jump_on_bed")
)

// games is what a child plays.
type games struct {
	after  entity.ID     // the child that it runs after, which only the tick goroutine changes
	hunter entity.ID     // who runs after it
	bed    geom.BlockPos // that it jumps on
	hops   int32         // ticks that it still has for it
	there  bool          // it has got to the bed
	rest   int32         // ticks until it looks for a bed again
	stands int32         // ticks until it runs or jumps on
}

func playing() villagerPart {
	return villagerPart{goals: []goal{onDuty(Play, villagerPlays(5))}, learn: learnBeds, act: func(_ *thought, x *Villager) {
		x.games.rest = max(x.games.rest-1, 0)
	}}
}

func learnBeds(s *Entities) {
	_, told := s.data.TagsOf(blocks)[playsOnBed]
	s.village.beds = s.statesOf(func(b *registry.Block, id registry.ID) bool {
		return !told && b.Class == "BedBlock" || told && s.data.Tagged(blocks, playsOnBed, id)
	})
}

// villagerPlays lets children run after each other, and jump on beds when there is nobody to play with.
func villagerPlays(rank int8) goal {
	return goal{rank: rank, uses: walks | looks | jumps, each: true, begin: func(t *thought) bool {
		x := t.villager()
		g := &x.games
		if !t.m.Baby() || (t.e.Age+int32(t.e.ID))%playEvery != 0 || t.panicking() || x.mood(t.e) != NoAlarm {
			return false
		}
		g.hunter, g.hops = 0, 0
		if t.meetsOthers(g); g.after != 0 || g.hunter != 0 {
			return true
		}
		return g.rest <= 0 && t.findsBed(g)
	}, stay: func(t *thought) bool {
		x := t.villager()
		g := &x.games
		return t.m.Baby() && !t.panicking() && x.mood(t.e) == NoAlarm && (g.after != 0 || g.hunter != 0 || g.hops > 0)
	}, run: func(t *thought) {
		g := &t.villager().games
		if (t.e.Age+int32(t.e.ID))%playEvery == 0 {
			t.meetsOthers(g)
		}
		if g.hunter != 0 || g.after != 0 {
			g.hops = 0
			t.runs(g)
			return
		}
		t.hops(g)
	}, end: func(t *thought) {
		g := &t.villager().games
		if g.after != 0 {
			t.plan(deed{do: chases})
		}
		g.hunter, g.hops, g.rest = 0, 0, bedsAgain+t.m.mind.dice.below(bedsMore)
		t.halt()
	}}
}

// plays returns what a child near this one plays, or nil when it does not.
func (t *thought) plays(o *entity.Entity, m *Mob) *games {
	if y, ok := m.Nature.(*Villager); ok && m.Baby() && !m.Dead() && between(o.Body.Pos, t.b.Pos) <= playReach*playReach {
		return &y.games
	}
	return nil
}

// meetsOthers looks who runs after a child, and for one that it can run after. All of them like to run after the same one.
func (t *thought) meetsOthers(g *games) {
	var prey []entity.ID
	hunter := t.closest(playReach, playUp, func(o *entity.Entity, m *Mob) bool {
		y := t.plays(o, m)
		if y == nil {
			return false
		}
		if y.after != 0 {
			prey = append(prey, y.after)
		}
		return y.after == t.e.ID
	})
	if g.hunter = 0; hunter != nil {
		g.hunter = hunter.ID
		return
	}
	if o, m := t.mob(g.after); o != nil && t.plays(o, m) != nil {
		return
	}
	var best *entity.Entity
	for _, chased := range [...]bool{true, false} {
		if best == nil {
			best = t.closest(playReach, playUp, func(o *entity.Entity, m *Mob) bool {
				y := t.plays(o, m)
				return y != nil && y.after == 0 && slices.Contains(prey, o.ID) == chased
			})
		}
	}
	if best != nil {
		t.plan(deed{do: chases, other: best.ID})
	} else if g.after != 0 {
		t.plan(deed{do: chases})
	}
}

// chases lets a child run after another one, or after nobody.
func chases(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x := m.Nature.(*Villager)
	x.games.after = 0
	if o := s.roomOf(e).ents.ByID(d.other); alive(o) {
		if y := villagerOf(o); y != nil && y.games.after == 0 && o.Logic.(*Mob).Baby() {
			x.games.after = o.ID
		}
	}
}

func (t *thought) runs(g *games) {
	if o, _ := t.mob(g.hunter); o != nil {
		if t.walking() {
			g.stands = t.m.mind.dice.below(playBreath)
			return
		}
		if g.stands--; g.stands > 0 || !t.mayLook() {
			return
		}
		from := o.Body.Pos
		if to, ok := t.place(playReach, playUp, &from); ok {
			t.leave(to, playRuns)
		}
		return
	}
	if o, _ := t.mob(g.after); o != nil {
		if t.lookAtEntity(o, headTurn); between(o.Body.Pos, t.b.Pos) < playClose {
			t.halt()
			return
		}
		t.chase(o, playRuns, 1)
	}
}

func (t *thought) findsBed(g *games) bool {
	at, ok := t.anyOf(playReach, t.w.s.village.beds)
	if !ok || !t.mayLook() || !t.walk(middle(at), playWalks, 1) {
		g.rest = bedsAgain
		return false
	}
	g.bed, g.hops, g.there = at, bedWalks, false
	return true
}

// hops lets a child jump on its bed as soon as it stands on it.
func (t *thought) hops(g *games) {
	g.hops--
	at := middle(g.bed)
	if state, _ := t.w.room.Blocks.Get(g.bed); !isOne(t.w.s.village.beds, state) {
		g.hops = 0
		return
	}
	on := t.b.Pos.Y > at.Y+0.5 && between(geom.Vec3{X: at.X, Y: t.b.Pos.Y, Z: at.Z}, t.b.Pos) < hopsOn*hopsOn
	switch {
	case on && !g.there:
		g.there, g.hops = true, hopsLeast+t.m.mind.dice.below(hopsMore)
		t.halt()
	case on && t.b.OnGround:
		if g.stands--; g.stands <= 0 {
			t.gait.jump = true
			if t.m.mind.dice.share() < hopRests {
				g.stands = t.m.mind.dice.below(hopRest)
			}
		}
	case on:
	case !t.walking() && t.b.OnGround && t.mayLook() && !t.walk(at, playWalks, 0):
		g.hops = 0
	}
}
