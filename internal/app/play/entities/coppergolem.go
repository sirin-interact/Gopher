package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	copperGolemAge        = 504000 // ticks until it gets older, at least
	copperGolemAgeMore    = 48000
	copperGolemStatueOdds = 0.0058 // chance per tick
	copperGolemLeast      = 1e-4   // so that one without any speed gives up a way, as no other being does

	copperGolemWaxHeard = "PARTICLES_AND_SOUND_WAX_ON" // up to 26.2

	copperGolemUnset int64 = -1 // in place of the time at which it gets older: not known yet
	copperGolemWaxed int64 = -2
)

// How weathered a copper golem is.
var copperGolemWeathers = []string{"unaffected", "exposed", "weathered", "oxidized"}

const copperGolemOxidized = 3

// CopperGolem is what only copper golems have.
type CopperGolem struct {
	Weather uint8 // 0 for new to 3 for oxidized
	Older   int64 // age of the world at which it gets older, or one of the two above

	chest   geom.BlockPos   // where it goes, or is
	queues  bool            // another one uses the chest
	busy    int32           // ticks that it has been there, 0 on its way, below 0 until it sets out
	ways    int             // that it took to get there
	calm    int32           // ticks that it still stands around
	opened  entity.ID       // its number when it opened the chest, which is another one in every level
	visited []geom.BlockPos // chests without success
	tried   int             // the number of them, double chests counted once
	wait    int32           // ticks until it looks for a chest again
	state   uint8           // what it is seen doing
	boxes   *copperGolemBoxes

	next  geom.BlockPos   // on its way when it last looked for a door
	watch int32           // ticks until it does so again, below 0 while next stays the same
	doors []geom.BlockPos // that it opened and has not shut yet
}

func copperGolem(boxes *copperGolemBoxes) *species {
	k := &species{
		goals: []goal{panics(1, 1.5), copperGolemCarries(3), copperGolemWanders(5), watches(6, 6), glances(7)},
		costs: path.Plain, voice: "copper_golem", loud: 1, gills: true, treks: copperGolemSide, least: copperGolemLeast, act: copperGolemActs, ever: copperGolemAges,
		nature: func() nature {
			return &CopperGolem{Older: copperGolemUnset, wait: copperGolemUndrawn, boxes: boxes}
		},
		hooks: hooks{uses: copperGolemTouched, shears: copperGolemShorn, sound: copperGolemVoice},
	}
	k.costs[path.WoodenDoor] = 0
	return k
}

const (
	copperGolemStroll   = 2  // blocks along each axis
	copperGolemCalm     = 30 // ticks, at least
	copperGolemCalmMore = 30
)

// copperGolemWanders lets a copper golem go a few steps or stand still for a while, one as often as the other.
func copperGolemWanders(rank int8) goal {
	return goal{name: "water_avoiding_random_stroll", rank: rank, uses: walks, each: true, begin: evermore, stay: evermore, run: func(t *thought) {
		x, dice := t.m.Nature.(*CopperGolem), &t.m.mind.dice
		switch {
		case t.walking() || len(t.e.Riders) > 0:
		case x.calm > 0:
			x.calm--
		case dice.below(2) == 0:
			x.calm = copperGolemCalm + dice.below(copperGolemCalmMore+1)
		case t.mayLook():
			if to, ok := t.spot(copperGolemStroll, copperGolemStroll, nil, true); ok {
				t.walk(to, 1, 0)
			}
		}
	}, end: halts}
}

func evermore(*thought) bool { return true }

func (x *CopperGolem) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	name, _ := c.String("weather_state")
	x.Weather = uint8(max(slices.Index(copperGolemWeathers, name), 0))
	if v, ok := c.Int64("next_weather_age"); ok {
		x.Older = v
	}
}

func (x *CopperGolem) save(_ *Entities, c *nbt.Compound) {
	c.Put("weather_state", copperGolemWeathers[x.Weather]).Put("next_weather_age", x.Older)
}

// renewed lets it finish what it does at a chest, which nobody else would shut.
func (x *CopperGolem) renewed(_ *Entities, was nature) nature {
	if old, ok := was.(*CopperGolem); ok {
		old.Weather, old.Older = x.Weather, x.Older
		return old
	}
	return x
}

func (x *CopperGolem) show(s *Entities, e *entity.Entity) {
	s.mark(e, "CopperGolem", "DATA_WEATHER_STATE", x.Weather)
	s.mark(e, "CopperGolem", "COPPER_GOLEM_STATE", x.state)
}

func copperGolemVoice(m *Mob, sound string) (name key.Key, volume, pitch float32) {
	kind := "copper_golem"
	if x := m.Nature.(*CopperGolem); x.Weather > 1 {
		kind += "_" + copperGolemWeathers[x.Weather]
	}
	return key.Key("minecraft:entity." + kind + "." + sound), 1, 1
}

const (
	copperGolemWatch = 19 // ticks until it opens a door that it comes to
	copperGolemPast  = 3  // blocks from a door, squared, from which it shuts it
)

// copperGolemDoors opens the door that a copper golem is in or comes to and shuts all that it opened when it is past them.
func (t *thought) copperGolemDoors(x *CopperGolem) {
	x.doors = slices.DeleteFunc(x.doors, func(p geom.BlockPos) bool {
		if between(geom.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}, t.b.Pos) <= copperGolemPast || t.inTheWay(p) {
			return false
		}
		t.plan(deed{do: swingsDoor, at: middle(p)})
		return true
	})
	if !t.walking() {
		x.next, x.watch = geom.BlockPos{Y: math.MinInt32}, 0
		return
	}
	next := t.m.mind.way[t.m.mind.at]
	if x.watch <= 0 && next != x.next {
		x.next, x.watch = next, copperGolemWatch
		return
	}
	if x.watch--; x.watch > 0 || x.watch%copperGolemWatch != 0 {
		return
	}
	x.next = next
	for _, p := range [...]geom.BlockPos{blockAt(t.b.Pos), next} {
		if t.w.paths.Kind(p) == path.WoodenDoor {
			if !slices.Contains(x.doors, p) {
				x.doors = append(x.doors, p)
			}
			t.plan(deed{do: swingsDoor, at: middle(p), n: 1})
			return
		}
	}
}

func copperGolemActs(t *thought) {
	x := t.m.Nature.(*CopperGolem)
	t.copperGolemDoors(x)
	switch {
	case x.wait > 0:
		x.wait--
	case x.wait == copperGolemUndrawn:
		x.wait = copperGolemNew + t.m.mind.dice.below(copperGolemNewMore+1)
	}
}

func copperGolemAges(t *thought) {
	x, clock := t.m.Nature.(*CopperGolem), t.w.s.env.Clock
	switch {
	case x.Older == copperGolemWaxed:
	case x.Weather == copperGolemOxidized:
		if t.m.mind.dice.share() < copperGolemStatueOdds {
			t.plan(deed{do: copperGolemSets})
		}
	case clock == nil:
	case x.Older == copperGolemUnset:
		x.Older = clock(t.w.room.Level) + copperGolemAge + int64(t.m.mind.dice.below(copperGolemAgeMore+1))
	case clock(t.w.room.Level) >= x.Older:
		x.Older += copperGolemAge + int64(t.m.mind.dice.below(copperGolemAgeMore+1))
		t.plan(deed{do: copperGolemWeathersOn})
	}
}

func copperGolemWeathersOn(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if x := m.Nature.(*CopperGolem); x.Weather < copperGolemOxidized && x.Older != copperGolemWaxed {
		x.Weather++
		x.show(s, e)
	}
}

// brightens is what lightning does to a copper golem. Before 26.4 wax does not protect it, and is gone afterwards.
func (x *CopperGolem) brightens(s *Entities, e *entity.Entity) {
	if x.Weather > 0 && (x.Older != copperGolemWaxed || !s.has("minecraft:frostbite")) {
		x.Weather, x.Older = x.Weather-1, copperGolemUnset
		x.show(s, e)
	}
}

// copperGolemFree reports whether there is nothing but air where a body is.
func (s *Entities) copperGolemFree(r *room, b *entity.Body) bool {
	box := b.Box()
	low, high := blockAt(box.Min), blockAt(box.Max)
	for x := low.X; x <= high.X; x++ {
		for y := low.Y; y <= high.Y; y++ {
			for z := low.Z; z <= high.Z; z++ {
				if state, ok := r.Blocks.Get(geom.BlockPos{X: x, Y: y, Z: z}); !ok || s.data.States[state].Flags&registry.Air == 0 {
					return false
				}
			}
		}
	}
	return true
}

// copperGolemStatues lets a statue keep the name of the golem that it was.
type copperGolemStatues interface {
	SetEntityData(l *tick.Level, at geom.BlockPos, data *nbt.Compound) bool
}

// copperGolemSets turns an oxidized copper golem into a statue. What it had falls down.
func copperGolemSets(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x, r, at := m.Nature.(*CopperGolem), s.roomOf(e), blockAt(e.Body.Pos)
	if x.Weather != copperGolemOxidized || x.Older == copperGolemWaxed || x.boxes.statue == registry.None || !s.copperGolemFree(r, &e.Body) {
		return
	}
	b := &s.data.Blocks[x.boxes.statue]
	state := b.Default
	if i := b.Property("copper_golem_pose"); i >= 0 {
		state = b.WithIndex(state, i, s.rand.IntN(len(b.Props[i].Values)))
	}
	front := [...]string{"south", "west", "north", "east"}[int(math.Floor(float64(e.Body.Rot.Yaw)/90+0.5))&3]
	if to, ok := b.With(state, "facing", front); ok {
		state = to
	}
	if !s.change(e, at, state) || !s.still(r, e, m) {
		return
	}
	name, _ := e.Meta[s.known.customName].(*text.Text)
	if x, ok := s.feeling.(copperGolemStatues); ok && name != nil {
		x.SetEntityData(r.Level, at, nbt.NewCompound().Put("components", nbt.NewCompound().Put("minecraft:custom_name", name.Value)))
	}
	s.sound(r.Level, middle(at), "minecraft:entity.copper_golem_become_statue", sourceNeutral, 1, 1)
	s.exit(e, entity.Discarded)
	for slot, st := range m.Gear {
		if DropChance(e, uint8(slot)) > 1 { // what it has taken or was given, but not what it came with
			s.golemDrops(r.Level, e, st)
		}
	}
}

func copperGolemTouched(s *Entities, c *click) (done, swings bool) {
	x, was := c.m.Nature.(*CopperGolem), c.m.Gear[MainHand]
	switch {
	case c.st.Count <= 0:
		if was.Count <= 0 || c.Off {
			return false, false
		}
		s.rearm(c.e, c.m, MainHand, item.Stack{})
		s.golemDrops(s.Level(c.e), c.e, was)
		s.noise(c.e, noise.Action)
	case s.isItem(c.st, "minecraft:honeycomb") && x.Older != copperGolemWaxed && s.takeOne(c):
		x.Older = copperGolemWaxed
		s.waves(c.p, c.slot)
		if _, ok := s.data.LevelEvents[copperGolemWaxHeard]; ok {
			s.happen(s.Level(c.e), blockAt(c.e.Body.Pos), copperGolemWaxHeard, 0)
		} else {
			s.copperGolemPolished(c.e, "item.honeycomb.wax_on", "PARTICLES_WAX_ON")
		}
	case s.data.Tagged(itemTypes, "minecraft:axes", c.st.Item) && (x.Older == copperGolemWaxed || x.Weather > 0):
		if x.Older == copperGolemWaxed {
			s.copperGolemPolished(c.e, "item.axe.wax_off", "PARTICLES_WAX_OFF")
		} else {
			x.Weather--
			x.show(s, c.e)
			s.farmTells(c.e, "minecraft:item.axe.scrape", 1, 1)
			s.happen(s.Level(c.e), blockAt(c.e.Body.Pos), "PARTICLES_SCRAPE", 0)
		}
		x.Older = copperGolemUnset
		s.blunt(c.p, c.slot, c.st, 1)
	default:
		return false, false
	}
	return true, true
}

func (s *Entities) copperGolemPolished(e *entity.Entity, sound key.Key, particles string) {
	s.play(e, "minecraft:"+sound, 1, 1, true)
	s.happen(s.Level(e), blockAt(e.Body.Pos), particles, 0)
}

// copperGolemShorn takes the poppy off a copper golem.
func copperGolemShorn(s *Entities, e *entity.Entity, m *Mob, by *Shears) bool {
	r, worn := s.roomOf(e), m.Gear[Saddle]
	if worn.Count <= 0 || !s.data.Tagged(itemTypes, "minecraft:shearable_from_copper_golem", worn.Item) {
		return false
	}
	by.Drops = []item.Stack{worn}
	if !s.env.Listener.Shearing(e, by) || !s.still(r, e, m) || m.Gear[Saddle] != worn {
		return false
	}
	s.rearm(e, m, Saddle, item.Stack{})
	s.clipped(e, by, "minecraft:entity.copper_golem.shear")
	s.golemDrops(r.Level, e, by.Drops...)
	return true
}
