package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// shoreline is what the beings at the water look for. It is filled once at the start.
type shoreline struct {
	hostile, prey []registry.ID // of axolotls
	quench        []registry.ID // potions that give axolotls air
	axolotls      []registry.ID
	playing       entity.Slot   // whether an axolotl plays dead
	young         entity.Slot   // whether a tadpole stays one
	snacks        []registry.ID // of frogs
	seats         []bool        // by block state, where frogs like to jump
	folk, turtles []registry.ID // whom drowned hunt besides players
	golems        []registry.ID
	drowned       registry.ID
	eggs          []registry.State // of turtles
}

func shore() batch {
	x := &shoreline{}
	return batch{
		kinds: map[string]*species{
			"Axolotl": newAxolotl(x), "Turtle": newTurtle(), "Frog": newFrog(x), "Tadpole": newTadpole(x), "Drowned": newDrowned(x),
		},
		flights: axolotlBottles(x),
		learns:  x.find,
		alters: func(_ *Entities, kinds map[string]*species) {
			for _, class := range stompers {
				kinds[class].goals = append(kinds[class].goals, stompsEggs(4, &x.eggs))
			}
		},
	}
}

func (x *shoreline) find(s *Entities) {
	kinds := s.data.TagsOf(entityTypes)
	x.hostile, x.prey, x.snacks = kinds["minecraft:axolotl_always_hostiles"], kinds["minecraft:axolotl_hunt_targets"], kinds["minecraft:frog_food"]
	var tagged bool
	if x.quench, tagged = s.data.TagsOf(potions)["minecraft:rehydrates_axolotls"]; !tagged {
		x.quench = []registry.ID{s.data.ID(potions, "minecraft:water")}
	}
	x.seats = make([]bool, len(s.data.States))
	for _, state := range s.statesOf(func(_ *registry.Block, id registry.ID) bool {
		return s.data.Tagged(blocks, "minecraft:frog_prefer_jump_to", id)
	}) {
		x.seats[state] = true
	}
	of := func(classes ...string) []registry.ID {
		return s.typesOf(func(_ registry.ID, k *registry.EntityType) bool { return slices.ContainsFunc(classes, k.Is) })
	}
	x.folk, x.golems, x.turtles, x.axolotls = of("AbstractVillager"), of("IronGolem"), of("Turtle"), of("Axolotl")
	x.eggs = s.statesOf(func(b *registry.Block, _ registry.ID) bool { return b.Class == "TurtleEggBlock" })
	x.drowned = s.Types.ID("minecraft:drowned")
	x.playing, x.young = s.Types.Slot("Axolotl", "DATA_PLAYING_DEAD"), s.Types.Slot("Tadpole", "AGE_LOCKED")
}

// lies reports whether somebody is an axolotl that plays dead.
func (x *shoreline) lies(o *entity.Entity) bool {
	if x.playing == entity.NoSlot || !contains(x.axolotls, o.Type) {
		return false
	}
	on, _ := o.Meta[x.playing].(bool)
	return on
}

// locked reports whether a tadpole does not grow.
func (x *shoreline) locked(e *entity.Entity) bool {
	if x.young == entity.NoSlot {
		return false
	}
	on, _ := e.Meta[x.young].(bool)
	return on
}

// shoreFind returns the closest block around a being that fits, up to side blocks away and between two heights above its feet.
func shoreFind(t *thought, side, low, high int32, fits func(w *worker, at geom.BlockPos) bool) (best geom.BlockPos, found bool) {
	here, most := blockAt(t.b.Pos), int32(math.MaxInt32)
	for ring := int32(0); ring <= side && ring*ring < most; ring++ {
		for dx := -ring; dx <= ring; dx++ {
			step := int32(1)
			if abs(dx) < ring {
				step = 2 * ring
			}
			for dz := -ring; dz <= ring; dz += step {
				for dy := low; dy <= high; dy++ {
					p := geom.BlockPos{X: here.X + dx, Y: here.Y + dy, Z: here.Z + dz}
					if far := dx*dx + dy*dy + dz*dz; far < most && fits(t.w, p) {
						best, most, found = p, far, true
					}
				}
			}
		}
	}
	return best, found
}

func shoreDeep(w *worker, at geom.BlockPos) bool {
	return w.wet(at) && w.wet(beside(at, geom.Down))
}

func shoreDry(w *worker, at geom.BlockPos) bool { return !w.wet(at) && w.paths.Stands(at) }

const shorePatience = 20 // ticks between two looks for a way

// shoreTravels keeps a being on the way to a place that may be too far away for a single one.
func shoreTravels(t *thought, to geom.Vec3) {
	m := &t.m.mind
	if m.retry--; t.walking() || m.retry > 0 || !t.mayLook() {
		return
	}
	m.retry = shorePatience
	if t.walk(to, 1, 0) || t.walking() && m.dice.below(4) != 0 {
		return
	}
	if at, ok := t.place(10, 7, nil); ok {
		t.walk(at, 1, 1)
	}
}

const (
	shoreTurn = 10    // degrees that their bodies turn in a tick
	shoreLift = 0.005 // blocks per tick by which water carries frogs up
	shoreSide = 10    // blocks to each side that they go at a time
	shoreUp   = 7

	shoreSight = 16 // blocks from which they notice players

	shoreFirst = 150 // ticks after which some of them give a way up
	shoreLast  = 250 // and all of them
)

const shoreLooksEvery = 20 // ticks

// shoreEyes is whom a being has noticed.
type shoreEyes struct{ seen entity.ID }

// shoreLooks reports whether one of the senses of a being is at work in this tick. Each being has times of its own for each of them.
func (t *thought) shoreLooks(sense uint32) bool {
	lot := int32((uint32(t.e.ID)*2+sense)*2654435769>>16%(shoreLooksEvery/2)) * 2 // it aims in every second tick
	return (t.e.Age+int32(t.e.ID)+lot)%shoreLooksEvery == 0
}

// shoreNotices makes a being hunt whom one sense has found as soon as the other one thinks of it.
func shoreNotices(rank int8, eyes func(m *Mob) *shoreEyes, finds func(t *thought) *entity.Entity, stay func(t *thought) bool) goal {
	return goal{name: "nearest_attackable", rank: rank, uses: aims, begin: func(t *thought) bool {
		x := eyes(t.m)
		if t.shoreLooks(0) {
			x.seen = 0
			if o := finds(t); o != nil {
				x.seen = o.ID
			}
		}
		if x.seen == 0 || !t.shoreLooks(1) {
			return false
		}
		o, _ := t.mob(x.seen)
		if x.seen = 0; t.fair(o) == nil {
			return false
		}
		t.aim(o, AtPrey)
		return true
	}, stay: stay, end: gives}
}

// shoreLegs leaves a being a share of its speed on land.
func shoreLegs(share float64) func(*thought, float64) float64 {
	return func(_ *thought, speed float64) float64 { return speed * share }
}

// shoreSwims lets a being push where its nose points.
func (t *thought) shoreSwims(g gait, lift float64) bool {
	t.b.Vel.Y += lift
	t.seaNoses(g, t.m.kind.cruise)
	return t.seaGlides(0)
}

// shoreRoams is for those that never rest: where one way ends the next one begins, or whatever else picks starts. On a lead, which often ends
// their ways, they set out as seldom as others.
func shoreRoams(rank int8, picks func(t *thought) bool) goal {
	return goal{name: "random_stroll", rank: rank, uses: walks, begin: func(t *thought) bool {
		return len(t.e.Riders) == 0 && (t.w.room.leadOf(t.e) == nil || t.m.mind.dice.below(strollOdds) == 0) && t.mayLook() && picks(t)
	}, stay: func(t *thought) bool { return t.walking() && !t.shoreTires() }, end: halts}
}

// shoreTires reports whether a being gives its way up, which happens at some time between two.
func (t *thought) shoreTires() bool {
	left := shoreLast - int32(t.w.s.clock-t.m.mind.since)
	return left <= shoreLast-shoreFirst && t.m.mind.dice.below(max(left/2, 1)) == 0
}

// shoreCuts returns where a straight way to a place ends when something is in the way.
func (t *thought) shoreCuts(to geom.Vec3) geom.Vec3 {
	at := t.b.Pos
	hit, met := t.w.space.Trace(at, to)
	if far := math.Sqrt(between(at, to)); met && far > 0 {
		part := max(math.Sqrt(between(at, hit.At))-0.01, 0) / far
		to = geom.Vec3{X: at.X + (to.X-at.X)*part, Y: at.Y + (to.Y-at.Y)*part, Z: at.Z + (to.Z-at.Z)*part}
	}
	return to
}

// shoreLifts returns the place above one on the ground of the water, where there is water, too.
func (t *thought) shoreLifts(at geom.BlockPos) geom.BlockPos {
	over := beside(at, geom.Up)
	if t.w.wet(at) && t.w.wet(over) && !t.w.wet(beside(at, geom.Down)) {
		return over
	}
	return at
}

// shoreGoes takes a being to any place around, in the water up to what is in the way.
func (t *thought) shoreGoes(pace float64, side, up int32) bool {
	if !t.free() {
		to, ok := t.spot(side, up, nil, true)
		return ok && t.leave(to, pace)
	}
	d, here := &t.m.mind.dice, blockAt(t.b.Pos)
	for range placeTries {
		p := geom.BlockPos{X: here.X + d.spread(side), Y: here.Y + d.spread(up), Z: here.Z + d.spread(side)}
		if p = blockAt(t.shoreCuts(middle(p))); t.w.wet(p) {
			if t.m.kind.lifts {
				p = t.shoreLifts(p)
			}
			return t.leave(middle(p), pace)
		}
	}
	return false
}

// shoreMeets takes a being closer to a player whom it sees.
func (t *thought) shoreMeets(pace float64) bool {
	const near = 3
	p, far := t.nearest()
	if p == nil || far > shoreSight*shoreSight || far <= near*near || !t.sees(p.Entity) {
		return false
	}
	return t.leave(p.Body.Pos, pace)
}

const (
	shoreStrokeEvery  = 1 / 0.6 // blocks along the ground between two sounds of swimming
	turtleStrokeEvery = 0.25

	shoreStrokeLoud  = 0.35 // volume of swimming with one block per tick up or down
	turtleStrokeLoud = 0.525
	shoreSplashLoud  = 0.2
)

// shoreStroke makes the sounds of a being that gets into the water and swims.
type shoreStroke struct {
	wet  bool
	was  geom.Vec3
	went float64 // blocks since the last sound
}

func (x *shoreStroke) goes(t *thought) {
	wet, first, d := t.m.fluids.Water > 0, x.was == geom.Vec3{}, geom.Vec3{X: t.b.Pos.X - x.was.X, Y: t.b.Pos.Y - x.was.Y, Z: t.b.Pos.Z - x.was.Z}
	way := math.Hypot(d.X, d.Z)
	force := math.Sqrt(0.2*way*way + d.Y*d.Y)
	if x.was = t.b.Pos; wet != x.wet {
		if x.wet, x.went = wet, 0; wet && !first {
			t.plan(deed{do: shoreSplashes, n: float32(min(force*shoreSplashLoud, 1))})
		}
	}
	if way > 1 || !wet {
		return
	}
	every, loud := shoreStrokeEvery, shoreStrokeLoud
	if _, turtle := t.m.Nature.(*Turtle); turtle {
		every, loud = turtleStrokeEvery, turtleStrokeLoud
	}
	if x.went += way; x.went < every {
		return
	}
	x.went = math.Mod(x.went, every)
	if _, far := t.nearest(); far < soundReach*soundReach {
		t.plan(deed{do: shoreSwims, n: float32(min(force*loud, 1))})
	}
}

func shoreSplashes(s *Entities, e *entity.Entity, m *Mob, d *deed) { s.stirs(e, m, "splash", d.n) }

func shoreSwims(s *Entities, e *entity.Entity, m *Mob, d *deed) { s.stirs(e, m, "swim", d.n) }

// stirs lets a being be heard in the water.
func (s *Entities) stirs(e *entity.Entity, m *Mob, sound string, volume float32) {
	name, _, _ := m.kind.sound(m, sound)
	s.play(e, name, volume, 1+(s.rand.Float32()-s.rand.Float32())*0.4, true)
}
