package entities

import (
	"math"
	"math/rand/v2"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	axolotlAir       = 6000 // ticks on dry land
	axolotlDrink     = 1800 // air that a bottle of water gives
	axolotlSight     = 8.0  // blocks from which it notices prey
	axolotlSated     = 2400 // ticks in which it leaves fish alone after a kill
	axolotlPlays     = 200  // ticks that it plays dead
	axolotlPlayOdds  = 3
	axolotlRests     = 21   // ticks between two bites
	axolotlLosesFoes = 16.0 // blocks
	axolotlHelp      = 100  // ticks of Regeneration for one kill
	axolotlThanks    = 20.0 // blocks on each side of it in which the killer has to be
	axolotlMostHelp  = 2400
	axolotlBlue      = 4
	axolotlBlueOdds  = 1200
	axolotlCommon    = 4 // colors that appear by themselves
	axolotlFinds     = 6 // blocks from which it finds back to the water
	axolotlLooks     = 5 // tries until it looks for water again while it stands, because it looks at many blocks

	axolotlCruise = 0.1
	axolotlCrawl  = 0.15 // share of its speed that it has on land
	axolotlPace   = 0.5
	axolotlEager  = 0.6  // pace towards what it hunts, and of a young one towards a grown one
	axolotlCourts = 0.2  // pace towards its mate, and
	axolotlStalks = 0.5  // the share that it has of that on land
	axolotlFar    = 10.0 // blocks that it swims in one go
	axolotlFamily = 16.0 // blocks around one of a group that has just appeared

	axolotlHunted = "minecraft:has_hunting_cooldown" // a memory
)

const byAxolotl Dose = "AXOLOTL"

var axolotlColors = [...]string{"lucy", "wild", "gold", "cyan", "blue"}

// Axolotl is what only axolotls have.
type Axolotl struct {
	Color int32 // an index into the colors, blue is the rare one
	Sated int32 // ticks in which it hunts no fish

	other   int32     // color of the others of its group
	playing int32     // ticks that it still plays dead
	weak    bool      // it was before the last hit
	foe     entity.ID // whom it hunted in its last tick
	shoreEyes
	shoreStroke
}

func newAxolotl(x *shoreline) *species {
	k := animal("axolotl", 1, 1, 1, "minecraft:axolotl_food")
	k.goals = []goal{
		axolotlLies(0), brainBreeds(1, axolotlCourts, 2), fightsWith(2, axolotlEager, nil, fighting{pause: axolotlRests, hit: strikes, ready: true}), brainTempted(3, axolotlPace, temptedNear), axolotlSeeksWater(4), brainFollows(4, axolotlEager, true),
		shoreRoams(5, axolotlRoams), watches(6, 6),
	}
	k.hunts = []goal{shoreNotices(1, func(m *Mob) *shoreEyes { return &m.Nature.(*Axolotl).shoreEyes }, x.axolotlFinds, keeps)}
	k.costs[path.Water], k.costs[path.NearWater] = 0, 0
	k.grazes, k.heels, k.act, k.nature = false, axolotlPace, axolotlLives, func() nature { return &Axolotl{} }
	k.hit = func(s *Entities, e *entity.Entity, m *Mob, victim *entity.Entity) {
		s.play(e, "minecraft:entity.axolotl.attack", 1, 1, true)
		if l := LivingOf(victim); l != nil && l.Dead() && contains(x.prey, victim.Type) {
			m.Nature.(*Axolotl).Sated = axolotlSated
		}
	}
	k.hooks = hooks{
		roams: wades, cruise: axolotlCruise, strict: true, nudges: true, halts: true, turns: shoreTurn, legs: axolotlLegs, moves: axolotlMoves, nods: headLift, airs: axolotlBreathes, sound: axolotlSound,
		spawns: func(w *worker, _ dice, at geom.BlockPos) bool {
			return w.wet(at) && w.stands(at, "minecraft:axolotls_spawnable_on")
		},
		spares:  func(t *thought, o *entity.Entity) bool { return !t.w.wet(blockAt(o.Body.Pos)) },
		born:    axolotlBorn,
		uses:    axolotlUses,
		bears:   axolotlBears,
		wounded: axolotlWounded,
		wards: func(s *Entities, _ *entity.Entity, m *Mob, _ *Hit) bool {
			m.Nature.(*Axolotl).weak = m.Health < float32(m.Value(s.known.maxHealth))/2
			return false
		},
	}
	return k
}

// axolotlLegs leaves an axolotl a share of its speed on land, more of it on the way to its mate.
func axolotlLegs(t *thought, speed float64) float64 {
	if t.pursues("breed") {
		return speed * axolotlStalks
	}
	return speed * axolotlCrawl
}

// axolotlRoams swims ten blocks towards one of the blocks around its feet, or up to what is in the way, and stays off the ground.
func axolotlRoams(t *thought) bool {
	if !t.free() {
		return t.shoreGoes(axolotlPace, shoreSide, shoreUp)
	}
	d, at := &t.m.mind.dice, t.b.Pos
	p := blockAt(at)
	way := geom.Vec3{X: float64(p.X+d.spread(1)) + 0.5 - at.X, Y: float64(p.Y+d.spread(1)) - at.Y, Z: float64(p.Z+d.spread(1)) + 0.5 - at.Z}
	n := math.Sqrt(way.X*way.X + way.Y*way.Y + way.Z*way.Z)
	if n < boxMargin {
		return false
	}
	goal := blockAt(t.shoreCuts(geom.Vec3{X: at.X + way.X/n*axolotlFar, Y: at.Y + way.Y/n*axolotlFar, Z: at.Z + way.Z/n*axolotlFar}))
	return t.leave(middle(t.shoreLifts(goal)), axolotlPace)
}

func (x *Axolotl) load(_ *Entities, e *entity.Entity, c *nbt.Compound) {
	x.Color, x.Sated = number(c, "Variant", 0), number(farmMemory(c, axolotlHunted), "ttl", 0)
	if _, known := c.Get("Air"); !known {
		e.Logic.(*Mob).Air = axolotlAir
	}
}

func (x *Axolotl) save(_ *Entities, c *nbt.Compound) {
	c.Put("Variant", x.Color)
	if x.Sated > 0 {
		farmRemembers(c, axolotlHunted, nbt.NewCompound().PutBool("value", true).Put("ttl", int64(x.Sated)))
	} else {
		farmRemembers(c, axolotlHunted, nil)
	}
}

func (x *Axolotl) rereads(_ *Entities, fresh nature) {
	f := fresh.(*Axolotl)
	x.Color, x.Sated = f.Color, f.Sated
}

func (x *Axolotl) show(s *Entities, e *entity.Entity) {
	if at := s.Types.Of(e.Type, "Axolotl", "DATA_VARIANT"); x.color() != 0 || int(at) < len(e.Meta) && e.Meta[at] != nil {
		e.Set(at, x.color())
	}
	e.Switch(s.Types.Of(e.Type, "Axolotl", "DATA_PLAYING_DEAD"), x.playing > 0)
}

func (x *Axolotl) color() int32 {
	if x.Color < 0 || int(x.Color) >= len(axolotlColors) {
		return 0
	}
	return x.Color
}

func axolotlSound(m *Mob, sound string) (key.Key, float32, float32) {
	switch {
	case sound == "eat":
		return "", 0, 0
	case sound == "ambient" && m.fluids.Water > 0:
		sound = "idle_water"
	case sound == "ambient":
		sound = "idle_air"
	}
	return key.Key("minecraft:entity.axolotl." + sound), 1, 1
}

func axolotlSees(t *thought, o *entity.Entity, _ *Mob) bool {
	return t.m.Nature.(*Axolotl).playing <= 0 && between(o.Body.Pos, t.b.Pos) <= axolotlSight*axolotlSight
}

// axolotlFinds returns the closest one that an axolotl sees and hunts.
func (x *shoreline) axolotlFinds(t *thought) *entity.Entity {
	near := func(kinds []registry.ID, fits func(*thought, *entity.Entity, *Mob) bool) *entity.Entity {
		return t.closestOf(kinds, axolotlSight, axolotlSight, func(o *entity.Entity, m *Mob) bool { return fits(t, o, m) && t.chooses(o) != nil && t.sees(o) })
	}
	foe, fish := near(x.hostile, axolotlSees), near(x.prey, axolotlHungers)
	if foe == nil || fish != nil && between(fish.Body.Pos, t.b.Pos) < between(foe.Body.Pos, t.b.Pos) {
		return fish
	}
	return foe
}

func axolotlHungers(t *thought, o *entity.Entity, m *Mob) bool {
	return t.m.Nature.(*Axolotl).Sated <= 0 && axolotlSees(t, o, m)
}

func axolotlLives(t *thought) {
	x := t.m.Nature.(*Axolotl)
	x.Sated = max(x.Sated-1, 0)
	if x.playing > 0 {
		t.halt()
		t.m.mind.want.on = false
		if x.playing--; x.playing == 0 {
			t.plan(deed{do: showsItself})
		}
	}
	foe, _ := t.mob(t.m.mind.target)
	if foe == nil && x.foe != 0 {
		t.plan(deed{do: axolotlHelps, other: x.foe})
	}
	if x.foe = 0; foe != nil {
		x.foe = foe.ID
	}
	x.goes(t)
}

func axolotlMoves(t *thought, g gait) bool {
	if !t.free() {
		return t.stride(g, &t.drift)
	}
	g.pace *= min(g.pace, 1)
	return t.shoreSwims(g, 0)
}

// --- air ----------------------------------------------------------------------------------------------------------------

func axolotlMostAir(m *Mob) int32 {
	if m.Lungs > 0 {
		return m.Lungs
	}
	return axolotlAir
}

func axolotlBreathes(t *thought) bool {
	m := t.m
	if m.fluids.Water > 0 || t.w.s.rained(t.w.room, blockAt(t.b.Pos)) {
		m.Air = axolotlMostAir(m)
		return true
	}
	if m.Air--; m.Air <= drownsAt {
		m.Air = 0
		t.hurt(driedOut, drownDamage)
	}
	return true
}

// axolotlBottles are the bottles that give axolotls air when they break.
func axolotlBottles(about *shoreline) map[string]*flight {
	all, some := newFlights(), map[string]*flight{}
	parched := func(s *Entities, e *entity.Entity, x *Projectile) []*entity.Entity {
		if id := s.axolotlPotion(x.Item); id != registry.None && contains(about.quench, id) {
			return s.axolotlsNear(e)
		}
		return nil
	}
	splash, lingering := all["ThrownSplashPotion"], all["ThrownLingeringPotion"]
	splash.wets = parched
	lands := lingering.lands
	lingering.lands = func(s *Entities, e *entity.Entity, x *Projectile, victim *entity.Entity) {
		s.axolotlsDrink(s.roomOf(e), parched(s, e, x))
		lands(s, e, x, victim)
	}
	some["ThrownSplashPotion"], some["ThrownLingeringPotion"] = splash, lingering
	return some
}

func (s *Entities) axolotlPotion(st item.Stack) registry.ID {
	saved := s.part(st, potionPart)
	name, _ := saved.(string)
	if c, ok := saved.(*nbt.Compound); ok {
		name, _ = c.String("potion")
	}
	return s.data.ID(potions, key.Full(name))
}

func (s *Entities) axolotlsNear(bottle *entity.Entity) (list []*entity.Entity) {
	s.roomOf(bottle).ents.InBox(entity.Grow(bottle.Body.Box(), splashSide, splashUp, splashSide), func(o *entity.Entity) bool {
		if m, ok := o.Logic.(*Mob); ok && !m.Dead() && between(o.Body.Pos, bottle.Body.Pos) < splashReach {
			if _, ok := m.Nature.(*Axolotl); ok {
				list = append(list, o)
			}
		}
		return true
	})
	return list
}

func (s *Entities) axolotlsDrink(r *room, list []*entity.Entity) {
	for _, o := range list {
		if m, ok := o.Logic.(*Mob); ok && s.in(r, o) {
			if _, ok := m.Nature.(*Axolotl); ok {
				s.setAir(o, &m.Living, min(m.Air+axolotlDrink, axolotlMostAir(m)))
			}
		}
	}
}

func axolotlSeeksWater(rank int8) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		m := &t.m.mind
		if !t.w.s.lures || t.m.fluids.Water > 0 || !t.b.OnGround { // no way begins in the air
			return false
		} else if t.walking() { // it ends its stroll first
			m.retry = 0
			return false
		} else if m.retry--; m.retry > 0 || !t.mayLook() {
			return false
		}
		m.retry = axolotlLooks
		at, ok := shoreFind(t, axolotlFinds, -4, 2, turtleWater)
		return ok && t.leave(middle(at), axolotlPace)
	}, stay: walking, end: halts}
}

// --- playing dead -------------------------------------------------------------------------------------------------------

// axolotlFaints decides whether a hit makes an axolotl play dead. lot and force are drawn, both below 3.
func axolotlFaints(lot, force int32, damage float32, weak bool) bool {
	return lot == 0 && (float32(force) < damage || weak)
}

func axolotlWounded(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
	x := m.Nature.(*Axolotl)
	if m.Dead() || m.Still || h.By == nil || x.playing > 0 || m.fluids.Water <= 0 || !axolotlFaints(s.rand.Int32N(axolotlPlayOdds), s.rand.Int32N(3), h.Amount, x.weak) {
		return
	}
	x.playing = axolotlPlays
	x.show(s, e)
	s.AddEffect(e, Effect{ID: s.known.regeneration, Ticks: axolotlPlays, Flags: Visible | Icon}, ByUnknown, nil)
	r := s.roomOf(e)
	var foes []*entity.Entity
	r.ents.InBox(entity.Grow(e.Body.Box(), axolotlLosesFoes, axolotlLosesFoes, axolotlLosesFoes), func(o *entity.Entity) bool {
		if TargetOf(o) == e.ID {
			foes = append(foes, o)
		}
		return true
	})
	for _, o := range append(foes, e) {
		if s.in(r, o) {
			s.SetTarget(o, nil, Forgotten)
		}
	}
}

func axolotlLies(rank int8) goal {
	lies := func(t *thought) bool { return t.m.Nature.(*Axolotl).playing > 0 }
	return goal{rank: rank, uses: walks | looks | jumps, begin: lies, stay: lies}
}

// axolotlHelps thanks the player nearby who has killed what an axolotl fought.
func axolotlHelps(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if l := LivingOf(o); l != nil && l.Dead() {
		by := s.culprit(o, l)
		if _, ok := s.playerOf(by); ok && entity.Overlap(entity.Grow(e.Body.Box(), axolotlThanks, axolotlThanks, axolotlThanks), by.Body.Box()) {
			was, _ := LivingOf(by).effect(s.known.regeneration)
			s.AddEffect(by, Effect{ID: s.known.regeneration, Ticks: min(was.Ticks+axolotlHelp, axolotlMostHelp), Flags: Visible | Icon}, byAxolotl, e)
			s.RemoveEffect(by, s.known.fatigue, byAxolotl)
		}
	}
}

// --- where they come from -----------------------------------------------------------------------------------------------

func axolotlBorn(s *Entities, e *entity.Entity, m *Mob, b *birth) {
	m.Air = axolotlMostAir(m)
	x := m.Nature.(*Axolotl)
	if b.why == FromBucket {
		return
	}
	x.Color, x.other = number(e.Extra, "Variant", 0), s.rand.Int32N(axolotlCommon)
	r := s.rooms[b.level.Index]
	if r == nil || b.why != Naturally {
		return
	}
	r.ents.InBox(entity.Grow(e.Body.Box(), axolotlFamily, axolotlFamily, axolotlFamily), func(o *entity.Entity) bool {
		first, ok := o.Logic.(*Mob)
		if !ok || o.Type != e.Type || o.Age > 1 {
			return true
		}
		x.Color, x.other = first.Nature.(*Axolotl).Color, first.Nature.(*Axolotl).other
		if s.rand.IntN(2) == 0 {
			x.Color, x.other = x.other, x.Color
		}
		return false
	})
}

func axolotlBears(s *Entities, child, a, b *entity.Entity) {
	m := child.Logic.(*Mob)
	m.Air = axolotlMostAir(m)
	m.Nature.(*Axolotl).Color = axolotlColor(s.rand, a.Logic.(*Mob).Nature.(*Axolotl).Color, b.Logic.(*Mob).Nature.(*Axolotl).Color)
}

// axolotlColor returns the color of a child of two others.
func axolotlColor(r *rand.Rand, a, b int32) int32 {
	switch {
	case r.IntN(axolotlBlueOdds) == 0:
		return axolotlBlue
	case r.IntN(2) == 0:
		return a
	}
	return b
}

// --- buckets ------------------------------------------------------------------------------------------------------------

func axolotlUses(s *Entities, c *click) (done, swings bool) {
	if !c.m.kind.eats(c.st) {
		return false, false
	}
	switch {
	case c.m.Growth == 0 && s.court(c.e, c.price()):
		s.givesBack(c, s.one("minecraft:water_bucket"))
	case c.m.Baby() && !s.locked(c.e) && c.p.Inventory.Get(c.slot) == c.st:
		s.swap(c.p, c.slot, s.one("minecraft:water_bucket"))
		s.ages(c.e, c.m, -c.m.Growth/perSecond/mealShare)
		s.show(c.e, &out.EntityStatus{ID: int32(c.e.ID), Code: s.known.happy})
	default:
		return true, false
	}
	s.munches(c.e, c.m)
	return true, true
}

const axolotlSatedKey = "HuntingCooldown" // name in buckets

// axolotlKeeps puts into a bucket for how long the axolotl in it does not hunt, axolotlRecalls takes that out again.
func axolotlKeeps(kept, saved *nbt.Compound) {
	if left := number(farmMemory(saved, axolotlHunted), "ttl", 0); left > 0 {
		kept.Put(axolotlSatedKey, left)
	}
}

func axolotlRecalls(saved, kept *nbt.Compound) {
	if left := number(kept, axolotlSatedKey, 0); left > 0 {
		farmRemembers(saved, axolotlHunted, nbt.NewCompound().PutBool("value", true).Put("ttl", int64(left)))
	}
}
