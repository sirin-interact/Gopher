package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	goatNear = 4.0 // blocks to a victim, at least
	goatFar  = 16.0
	goatHurt = 2
	goatButt = "minecraft:mob_attack_no_aggro"

	goatCalm = 600 // ticks between two runs, and at most ten times as many
	goatRash = 100 // the same for those that scream, and at most three times as many
)

// Estimates.
const (
	goatHurtYoung  = 1
	goatAims       = 20 // ticks with its head down
	goatPace       = 3
	goatShove      = 2.475 // throws an armor stand 12.8 blocks far
	goatShoveYoung = 0.99  // 5.1 blocks
	goatStill      = 0.5   // blocks that a victim may move while the goat aims
	goatTires      = 80    // most ticks of a run
	goatLooks      = 20    // ticks between two looks for a victim
	goatNudge      = 0.3   // blocks in front of it that it hits
)

// goatRest returns how long a goat waits until it rams again.
func (x *Goat) goatRest(d *dice) int32 {
	if x.screams {
		return goatRash + d.below(2*goatRash+1)
	}
	return goatCalm + d.below(9*goatCalm+1)
}

// goatMay reports whether nothing holds a goat back.
func (t *thought) goatMay() bool {
	return t.m.Nature.(*Goat).ready && t.b.OnGround && t.m.fluids.Water <= 0 && t.e.Vehicle == 0 && t.w.room.leads[t.e.ID] == nil
}

// goatRams makes a goat run into somebody who stands still.
func goatRams(rank int8) goal {
	return goal{rank: rank, uses: walks | looks | jumps, each: true, begin: func(t *thought) bool {
		x := t.m.Nature.(*Goat)
		o := t.fair(t.w.room.ents.ByID(x.sent))
		if x.sent = 0; o == nil {
			if x.rams > 0 || (t.e.Age+int32(t.e.ID))%goatLooks != 0 || !t.goatMay() {
				return false
			}
			if o = t.goatVictim(); o == nil || !t.goatClear(o.Body.Pos) {
				return false
			}
		}
		x.victim, x.to, x.phase, x.left = o.ID, o.Body.Pos, goatLowers, goatAims
		t.halt()
		t.plan(deed{do: goatWarns})
		return true
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Goat)
		return x.phase == goatLowers || x.phase == goatRuns
	}, run: func(t *thought) {
		x := t.m.Nature.(*Goat)
		t.halt()
		x.left--
		if x.phase == goatLowers {
			t.goatTakesAim(x)
		} else if x.phase == goatRuns {
			t.goatCharges(x)
		}
	}, end: func(t *thought) {
		x := t.m.Nature.(*Goat)
		x.phase, x.rams = goatIdle, x.goatRest(&t.m.mind.dice)
		t.plan(deed{do: goatStops})
	}}
}

// goatVictim finds the closest being that a goat may ram.
func (t *thought) goatVictim() *entity.Entity {
	kinds, ghasts := t.w.s.classes["Goat"], t.w.s.classes["Ghast"]
	var best *entity.Entity
	most := goatFar * goatFar
	compare := func(o *entity.Entity) bool {
		far := between(o.Body.Pos, t.b.Pos)
		if far >= goatNear*goatNear && far <= most && !contains(kinds, o.Type) && !contains(ghasts, o.Type) && goatIsStill(o) && t.goatFair(o) != nil {
			best, most = o, far
		}
		return true
	}
	t.w.room.ents.Around(entity.Grow(t.b.Box(), goatFar, goatNear, goatFar), compare)
	for _, g := range t.w.humans(goatFar) {
		compare(t.w.room.players[g.who].Entity)
	}
	if best == nil || !t.sees(best) {
		return nil
	}
	return best
}

// goatFair returns o when a goat may ram it, or nil. Armor stands are as good as any mob.
func (t *thought) goatFair(o *entity.Entity) *entity.Entity {
	if o != nil {
		if x, ok := o.Logic.(*Stand); ok && !x.Dead() {
			return o
		}
	}
	return t.fair(o)
}

func goatIsStill(o *entity.Entity) bool {
	v := o.Body.Vel
	if p, ok := o.Logic.(*Player); ok {
		v = p.pace
	}
	return v.X*v.X+v.Z*v.Z < halt*halt
}

// goatClear reports whether the ground goes on evenly up to a place.
func (t *thought) goatClear(to geom.Vec3) bool {
	d := geom.Vec3{X: to.X - t.b.Pos.X, Z: to.Z - t.b.Pos.Z}
	n, y := math.Hypot(d.X, d.Z), blockAt(t.b.Pos).Y
	for i := 1.0; i < n-1; i++ {
		p := blockAt(geom.Vec3{X: t.b.Pos.X + d.X*i/n, Z: t.b.Pos.Z + d.Z*i/n})
		if p.Y = y; !t.w.paths.Stands(p) {
			if p.Y--; !t.w.paths.Stands(p) {
				return false
			}
		}
		y = p.Y
	}
	return math.Abs(float64(y)-to.Y) < 2
}

func (t *thought) goatTakesAim(x *Goat) {
	o := t.goatFair(t.w.room.ents.ByID(x.victim))
	if o == nil || between(o.Body.Pos, x.to) > goatStill*goatStill {
		x.phase = goatIdle
		return
	}
	t.face(o)
	t.lookAtEntity(o, 30)
	if x.left > 0 {
		return
	}
	d := geom.Vec3{X: x.to.X - t.b.Pos.X, Z: x.to.Z - t.b.Pos.Z}
	n := max(math.Hypot(d.X, d.Z), tiny)
	x.way, x.phase, x.left = geom.Vec3{X: d.X / n, Z: d.Z / n}, goatRuns, goatTires
}

func (t *thought) goatCharges(x *Goat) {
	b := t.b
	ahead := geom.Vec3{X: b.Pos.X + x.way.X, Y: b.Pos.Y, Z: b.Pos.Z + x.way.Z}
	if o := t.goatMeets(); o != nil {
		x.phase = goatIdle
		t.plan(deed{do: goatButts, other: o.ID, at: x.way})
		return
	}
	if left := goatTires - x.left; left > 2 && (t.m.ground.X || t.m.ground.Z) {
		x.phase = goatIdle
		nose := float64(b.Size.Width)/2 + goatNudge
		for up := range int32(2) {
			p := blockAt(geom.Vec3{X: b.Pos.X + x.way.X*nose, Y: b.Pos.Y + float64(up), Z: b.Pos.Z + x.way.Z*nose})
			state, _ := t.w.room.Blocks.Get(p)
			if t.w.s.data.Tagged(blocks, "minecraft:snaps_goat_horn", t.w.s.data.States[state].Block) && !t.m.Baby() {
				t.plan(deed{do: goatBreaks})
				return
			}
		}
		return
	}
	if passed := (b.Pos.X-x.to.X)*x.way.X + (b.Pos.Z-x.to.Z)*x.way.Z; passed > 0 || x.left <= 0 {
		x.phase = goatIdle
		return
	}
	t.lookAt(plus(ahead, geom.Vec3{Y: float64(t.m.eyes) / 2}), mostHeadTurn)
	t.m.mind.want = steering{to: ahead, pace: goatPace, on: true}
}

// goatMeets returns whom the head of a goat touches.
func (t *thought) goatMeets() (met *entity.Entity) {
	kinds := t.w.s.classes["Goat"]
	box := entity.Grow(t.b.Box(), goatNudge, 0, goatNudge)
	t.w.room.ents.Around(box, func(o *entity.Entity) bool {
		if !contains(kinds, o.Type) && entity.Overlap(box, o.Body.Box()) && t.goatFair(o) != nil {
			met = o
		}
		return met == nil
	})
	return met
}

func goatWarns(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.emit(e, "START_RAM")
	s.call(e, "prepare_ram")
}

func goatStops(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.emit(e, "END_RAM") }

// goatButts throws somebody away.
func goatButts(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	s.play(e, m.Nature.(*Goat).voice("ram_impact"), 1, 1, true)
	hit, force := float32(goatHurt), goatShove
	if m.Baby() {
		hit, force = goatHurtYoung, goatShoveYoung
	}
	if !s.Hurt(o, Source{Type: s.Damage(goatButt).Type, By: e}, hit) || !alive(o) {
		return
	}
	s.Knock(o, LivingOf(o), e, ShovedByHit, force, -d.at.X, -d.at.Z)
}

// angers reports whether damage of a type makes a being strike back. Most of them bear it from goats.
func (s *Entities) angers(o *entity.Entity, kind registry.ID) bool {
	if !s.data.Tagged(damageTypes, "minecraft:no_anger", kind) {
		return true
	}
	for _, class := range [...]string{"AbstractPiglin", "Hoglin", "Zoglin", "WitherBoss", "Warden"} {
		if s.Types.Info(o.Type).Is(class) {
			return true
		}
	}
	return false
}

// goatBreaks takes a horn from a goat that ran into something hard.
func goatBreaks(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	s.play(e, m.Nature.(*Goat).voice("ram_impact"), 1, 1, true)
	var horns []string
	for _, side := range [...]string{goatLeft, goatRight} {
		if there, known := e.Extra.Bool(side); there || !known {
			horns = append(horns, side)
		}
	}
	if len(horns) == 0 {
		return
	}
	side := horns[s.rand.IntN(len(horns))]
	e.Extra.PutBool(side, false)
	s.dressUp(e)
	s.play(e, "minecraft:entity.goat.horn_break", 1, 1, true)
	if horn := s.one("minecraft:goat_horn"); horn.Count > 0 {
		s.shed(e, s.Level(e), s.mouth(e), s.scattered(), s.with(horn, goatInstrument, s.goatTune(e, m)))
	}
}

const goatInstrument key.Key = "minecraft:instrument"

// goatTune returns the sound of the horns of a goat, which is the same for both.
func (s *Entities) goatTune(e *entity.Entity, m *Mob) string {
	tag := key.Key("minecraft:regular_goat_horns")
	if m.Nature.(*Goat).screams {
		tag = "minecraft:screaming_goat_horns"
	}
	list := s.data.TagsOf(goatInstrument)[tag]
	if len(list) == 0 {
		return "minecraft:ponder_goat_horn"
	}
	return string(s.data.Reg[goatInstrument].Key(list[int(e.UUID[len(e.UUID)-1])%len(list)]))
}
