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

// shoreCrawls slows a being down as long as it is out of the water.
func shoreCrawls(t *thought, most float64) {
	m := &t.m.mind
	if t.m.fluids.Water > 0 {
		m.pace = max(m.pace, 1)
		return
	}
	m.pace, m.want.pace = min(m.pace, most), min(m.want.pace, most)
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
