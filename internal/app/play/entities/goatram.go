package entities

import (
	"cmp"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	goatFar      = 16.0 // blocks to a victim
	goatRunUp    = 7    // blocks from its victim where it lowers its head
	goatRunLeast = 4    // the least of them, where there is no room for more
	goatHurries  = 1.25 // pace on its way there
	goatHurt     = 2
	goatButt     = "minecraft:mob_attack_no_aggro"
	goatAims     = 21 // ticks with its head down
	goatPace     = 3

	goatCalm = 600 // ticks between two runs, and at most ten times as many
	goatRash = 100 // the same for those that scream, and at most three times as many
)

// Estimates.
const (
	goatHurtYoung  = 1
	goatShove      = 2.44
	goatShoveYoung = 0.95
	goatTires      = 80  // most ticks of a run
	goatTarries    = 160 // most ticks on its way to where it lowers its head
	goatNudge      = 0.3 // blocks in front of it where it looks what it has hit
	goatPasses     = 1.0 // blocks that it runs past where its victim was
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
	return t.b.OnGround && t.m.fluids.Water <= 0 && t.e.Vehicle == 0 && t.w.room.leads[t.e.ID] == nil
}

// goatRams makes a goat run into somebody close by.
func goatRams(rank int8) goal {
	return goal{rank: rank, uses: walks | looks | jumps, each: true, begin: func(t *thought) bool {
		x := t.m.Nature.(*Goat)
		o := t.fair(t.w.room.ents.ByID(x.sent))
		if x.sent = 0; o != nil {
			x.victim, x.to, x.phase, x.left = o.ID, o.Body.Pos, goatLowers, goatAims
			t.halt()
			return true
		}
		x.looked = x.looked || t.brainLook()
		if x.rams > 0 || !x.looked || !t.goatMay() {
			return false
		}
		if o = t.goatVictim(); o != nil && t.goatSetsOut(x, o) {
			x.left = goatTarries
			return true
		}
		if x.rams = goatLasts + goatCalm; x.screams {
			x.rams = goatLasts + goatRash
		}
		t.plan(deed{do: goatStops})
		return false
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Goat)
		return x.phase == goatNears || x.phase == goatLowers || x.phase == goatRuns
	}, run: func(t *thought) {
		x := t.m.Nature.(*Goat)
		if x.left--; x.phase == goatNears {
			t.goatNears(x)
			return
		}
		t.halt()
		if x.phase == goatLowers {
			t.goatTakesAim(x)
		} else if x.phase == goatRuns {
			t.goatCharges(x)
		}
	}, end: func(t *thought) {
		x := t.m.Nature.(*Goat)
		if x.phase != goatIdle || x.ran {
			x.rams = goatLasts + x.goatRest(&t.m.mind.dice)
		}
		if x.phase != goatIdle {
			t.goatRaises(x)
		}
		x.ran = false
		t.halt()
	}}
}

// goatRaises ends a ram.
func (t *thought) goatRaises(x *Goat) {
	x.phase = goatIdle
	t.plan(deed{do: goatStops})
}

// goatVictim finds the closest being that a goat may ram.
func (t *thought) goatVictim() *entity.Entity {
	kinds, ghasts := t.w.s.classes["Goat"], t.w.s.classes["Ghast"]
	var best *entity.Entity
	most := goatFar * goatFar
	compare := func(o *entity.Entity) bool {
		far := between(o.Body.Pos, t.b.Pos)
		if far <= most && !contains(kinds, o.Type) && !contains(ghasts, o.Type) && t.goatFair(o) != nil {
			best, most = o, far
		}
		return true
	}
	t.w.room.ents.Around(entity.Grow(t.b.Box(), goatFar, goatFar, goatFar), compare)
	for _, g := range t.w.humans(goatFar) {
		compare(t.w.room.players[g.who].Entity)
	}
	if best == nil || !t.sees(best) {
		return nil
	}
	return best
}

// goatSetsOut sends a goat to the closest of the places from which it can run straight at somebody.
func (t *thought) goatSetsOut(x *Goat, o *entity.Entity) bool {
	var places []geom.BlockPos
	for _, way := range [...]geom.Face{geom.West, geom.East, geom.North, geom.South} {
		if p, ok := t.goatPlace(o, way); ok {
			places = append(places, p)
		}
	}
	slices.SortStableFunc(places, func(a, b geom.BlockPos) int {
		return cmp.Compare(between(middle(a), t.b.Pos), between(middle(b), t.b.Pos))
	})
	for _, p := range places {
		if p != blockAt(t.b.Pos) && !(t.mayLook() && t.detours(middle(p), goatHurries, 0)) {
			continue
		}
		x.victim, x.to, x.from, x.phase = o.ID, o.Body.Pos, p, goatNears
		return true
	}
	return false
}

// goatPlace returns where a run at somebody begins on one side of it: as far away as there is room.
func (t *thought) goatPlace(o *entity.Entity, way geom.Face) (p geom.BlockPos, ok bool) {
	d := beside(geom.BlockPos{}, way)
	for far := int32(goatRunUp); far >= goatRunLeast; far-- {
		p = blockAt(o.Body.Pos)
		p.X, p.Z = p.X+far*d.X, p.Z+far*d.Z
		if t.w.paths.Stands(p) && t.m.kind.costs[t.w.paths.Kind(p)] == 0 && t.goatClear(middle(p), o.Body.Pos) {
			return p, true
		}
	}
	return p, false
}

// goatNears lets a goat lower its head once it is where it runs from.
func (t *thought) goatNears(x *Goat) {
	o := t.goatFair(t.w.room.ents.ByID(x.victim))
	switch {
	case o == nil || x.left <= 0 || t.w.room.leads[t.e.ID] != nil:
		t.goatRaises(x)
	case t.goatRethinks(x, o) || t.walking():
	case blockAt(t.b.Pos) != x.from:
		t.goatRaises(x)
	default:
		x.to, x.phase, x.left = o.Body.Pos, goatLowers, goatAims
	}
}

// goatRethinks begins anew when a goat looks around and finds its victim somewhere else.
func (t *thought) goatRethinks(x *Goat, o *entity.Entity) bool {
	if !t.brainLook() || blockAt(o.Body.Pos) == blockAt(x.to) {
		return false
	}
	if t.goatRaises(x); t.goatSetsOut(x, o) {
		x.left = goatTarries
	}
	return true
}

// goatFair returns o when a goat may ram it, or nil. Armor stands are as good as any mob.
func (t *thought) goatFair(o *entity.Entity) *entity.Entity {
	if o != nil {
		if x, ok := o.Logic.(*Stand); ok && !x.Dead() {
			return o
		}
	}
	return t.chooses(o)
}

// goatClear reports whether the ground goes on without a jump from one place to another.
func (t *thought) goatClear(from, to geom.Vec3) bool {
	d := geom.Vec3{X: to.X - from.X, Z: to.Z - from.Z}
	n, y, f := math.Hypot(d.X, d.Z), blockAt(from).Y, t.w.paths
	floor := f.Floor(blockAt(from))
	for i := 1.0; i < n; i++ {
		p := blockAt(geom.Vec3{X: from.X + d.X*i/n, Z: from.Z + d.Z*i/n})
		p.Y = y + 1
		for !f.Stands(p) {
			if p.Y--; p.Y < y-1 {
				return false
			}
		}
		next := f.Floor(p)
		if next-floor > 1 {
			return false
		}
		y, floor = p.Y, next
	}
	return y == blockAt(to).Y
}

func (t *thought) goatTakesAim(x *Goat) {
	o := t.goatFair(t.w.room.ents.ByID(x.victim))
	if o == nil {
		t.goatRaises(x)
		return
	}
	if t.goatRethinks(x, o) {
		return
	}
	t.face(o)
	t.lookAtEntity(o, 30)
	t.plan(deed{do: goatWarns, n: float32(x.left)})
	if x.left > 0 {
		return
	}
	d := geom.Vec3{X: x.to.X - t.b.Pos.X, Z: x.to.Z - t.b.Pos.Z}
	n := max(math.Hypot(d.X, d.Z), tiny)
	x.way, x.began, x.phase, x.left, x.ran = geom.Vec3{X: d.X / n, Z: d.Z / n}, t.b.Pos, goatRuns, goatTires, true
}

func (t *thought) goatCharges(x *Goat) {
	b, left := t.b, goatTires-x.left
	if left <= 1 {
		return
	}
	ahead := geom.Vec3{X: b.Pos.X + x.way.X, Y: b.Pos.Y, Z: b.Pos.Z + x.way.Z}
	if o := t.goatMeets(); o != nil {
		// It throws them away from the corner of the block in which it began to run.
		away := geom.Vec3{X: o.Body.Pos.X + x.way.X/2 - math.Floor(x.began.X), Z: o.Body.Pos.Z + x.way.Z/2 - math.Floor(x.began.Z)}
		x.began = b.Pos
		t.plan(deed{do: goatButts, other: o.ID, at: away})
		t.goatRaises(x)
		return
	}
	if left > 3 && (t.m.ground.X || t.m.ground.Z) {
		t.goatRaises(x)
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
	if passed := (b.Pos.X-x.to.X)*x.way.X + (b.Pos.Z-x.to.Z)*x.way.Z; passed > goatPasses || x.left <= 0 {
		t.goatRaises(x)
		return
	}
	t.lookAt(plus(ahead, geom.Vec3{Y: float64(t.m.eyes) / 2}), mostHeadTurn)
	t.m.mind.want = steering{to: ahead, pace: goatPace, on: true}
}

// goatMeets returns whom a goat touches.
func (t *thought) goatMeets() (met *entity.Entity) {
	kinds := t.w.s.classes["Goat"]
	box := t.b.Box()
	t.w.room.ents.Around(box, func(o *entity.Entity) bool {
		if !contains(kinds, o.Type) && entity.Overlap(box, o.Body.Box()) && t.goatFair(o) != nil {
			met = o
		}
		return met == nil
	})
	return met
}

func goatWarns(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	s.emit(e, "START_RAM")
	if d.n > 0 {
		return
	}
	if name, volume, pitch := s.voiceOf(e, "prepare_ram"); name != "" {
		s.farmTells(e, name, volume, pitch)
	}
}

func goatStops(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.emit(e, "END_RAM") }

// goatButts throws somebody away.
func goatButts(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) {
		return
	}
	s.farmTells(e, m.Nature.(*Goat).voice("ram_impact"), 1, 1)
	hit, force := float32(goatHurt), goatShove
	if m.Baby() {
		hit, force = goatHurtYoung, goatShoveYoung
	}
	if !s.Hurt(o, Source{Type: s.Damage(goatButt).Type, By: e, from: &m.Nature.(*Goat).began}, hit) || !alive(o) {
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
	s.farmTells(e, m.Nature.(*Goat).voice("ram_impact"), 1, 1)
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
	s.farmTells(e, "minecraft:entity.goat.horn_break", 1, 1)
	if horn := s.one("minecraft:goat_horn"); horn.Count > 0 {
		s.shed(e, s.Level(e), e.Body.Pos, geom.Vec3{X: s.rand.Float64()*0.4 - 0.2, Y: s.rand.Float64()*0.4 + 0.3, Z: s.rand.Float64()*0.4 - 0.2}, s.with(horn, goatInstrument, s.goatTune(e, m)))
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
