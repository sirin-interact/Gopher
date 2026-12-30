package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	dolphinBabies  = 0.1
	dolphinCruise  = 0.2
	dolphinLungs   = 4800 // ticks below water
	dolphinSips    = 10   // ticks between two times that its air gets less, since everybody around hears of it
	dolphinRises   = 140  // air that is left when it looks for the surface
	dolphinClimbs  = 128  // blocks up to the surface that it looks for
	dolphinMoist   = 2400 // ticks out of the water
	dolphinTells   = 100  // ticks between two times that others hear how moist it is
	dolphinDries   = 1    // damage
	dolphinShore   = 8    // blocks around in which it looks for water
	dolphinHops    = 5    // ticks on the ground between two hops, on average
	dolphinHop     = 0.35 // blocks per tick, up and to the water
	dolphinMeets   = 9.0  // blocks to a player who swims
	dolphinLeaves  = 15.0
	dolphinSide    = 2.5 // blocks that it keeps from whom it follows
	dolphinGrace   = 100 // ticks
	dolphinRenews  = 10  // ticks between two times that it gives the effect
	dolphinShuns   = 8.0
	dolphinNear    = 4.0 // blocks to the treasure
	dolphinWay     = 8   // blocks that it swims towards it at a time
	dolphinStrays  = 4   // blocks to each side of there
	dolphinHastes  = 1.1 // pace on the way there
	dolphinHearts  = 5   // one of so many times it shows its hearts again
	dolphinJumps   = 10  // one of so many checks
	dolphinUp      = 0.7 // blocks per tick
	dolphinOver    = 0.4
	dolphinLands   = 6 // blocks from where it jumps
	dolphinToys    = 8.0
	dolphinSeeks   = 10  // one of so many checks
	dolphinTires   = 100 // most ticks between two throws
	dolphinCarries = 2   // ticks
	dolphinCatches = 1.0 // blocks around its box
	dolphinThrows  = 0.3 // blocks per tick
	dolphinToyRest = 40  // ticks until somebody can pick up what it has thrown
)

const (
	dolphinGives     Dose    = "DOLPHIN" // why a player swims faster, in the words of the plugin API
	dolphinTreasures key.Key = "minecraft:dolphin_located"
)

// Dolphin is what only dolphins have.
type Dolphin struct {
	Moistness int32
	GotFish   bool

	seaStrokes
	seeks    bool           // the search for its treasure is under way
	treasure *geom.BlockPos // nil until it is found
	jumping  bool
	friend   entity.ID // whom it swims with
	toy      entity.ID
	carries  int32 // ticks until it throws what it holds
	bored    int32 // ticks until it plays again
}

func (x *Dolphin) load(_ *Entities, e *entity.Entity, c *nbt.Compound) {
	x.Moistness = number(c, "Moistness", dolphinMoist)
	x.GotFish, _ = c.Bool("GotFish")
	m := e.Logic.(*Mob)
	m.Lungs, m.Air = dolphinLungs, number(c, "Air", dolphinLungs)
}

func (x *Dolphin) save(_ *Entities, c *nbt.Compound) {
	note(c, "Moistness", x.Moistness, x.Moistness == dolphinMoist)
	note(c, "GotFish", switched(x.GotFish), !x.GotFish)
}

func (x *Dolphin) show(s *Entities, e *entity.Entity) {
	s.mark(e, "Dolphin", "GOT_FISH", x.GotFish)
	s.mark(e, "Dolphin", "MOISTNESS_LEVEL", x.Moistness)
}

func dolphin() *species {
	return &species{
		hunts: []goal{strikesBack(1, true)},
		goals: []goal{
			dolphinBreathes(0), dolphinFindsWater(1), dolphinLeads(1), dolphinSwimsWith(2), dolphinLeaps(3), fights(4, 1.2, nil), heels(4, 1), dolphinPlays(5),
			dolphinFollowsBoats(6), shuns(7, "Guardian", dolphinShuns, 1, 1), stroll(8, 1), watches(9, 6),
		},
		costs: path.Wet, voice: "dolphin", loud: 1, calls: 120, worth: 1, act: dolphinActs, nature: func() nature { return &Dolphin{Moistness: dolphinMoist} },
		hit: func(s *Entities, e *entity.Entity, _ *Mob, _ *entity.Entity) {
			s.play(e, "minecraft:entity.dolphin.attack", 1, 1, true)
		},
		hooks: hooks{
			roams: swims, cruise: dolphinCruise, airs: dolphinAirs, moves: dolphinMoves, sound: dolphinSound, uses: dolphinEats,
			spawns: seaBetween(seaBottom, seaTop), spares: func(t *thought, _ *entity.Entity) bool { return t.m.Baby() },
			stays: func(m *Mob) bool { return m.Gear[MainHand].Count > 0 }, exempt: true,
			born: func(s *Entities, e *entity.Entity, m *Mob, b *birth) {
				m.Lungs, m.Air = dolphinLungs, dolphinLungs
				if b.why == Naturally {
					s.litter(e, dolphinBabies)
				}
			},
		},
	}
}

func dolphinSound(m *Mob, sound string) (key.Key, float32, float32) {
	if sound == "ambient" && m.fluids.Water > 0 {
		sound = "ambient_water"
	}
	return key.Key("minecraft:entity.dolphin." + sound), 1, 1
}

func dolphinActs(t *thought) {
	x := t.m.Nature.(*Dolphin)
	x.swims(t, "minecraft:entity.dolphin.swim", "minecraft:entity.dolphin.splash")
	if x.bored > 0 {
		x.bored--
	}
	if held := t.m.Gear[MainHand].Count > 0; held && x.carries > 0 {
		if x.carries--; x.carries == 0 {
			t.plan(deed{do: dolphinThrowsAway})
		}
	} else if held {
		x.carries = dolphinCarries
	}
}

// dolphinAirs is how dolphins breathe: they need air from above the water, and a wet skin. It is an airs hook.
func dolphinAirs(t *thought) bool {
	m, x, w := t.m, t.m.Nature.(*Dolphin), t.w
	if !m.fluids.EyesWet || m.breathesWater(&w.s.known) || t.dolphinInBubbles() {
		m.Air = m.MostAir()
	} else if (t.e.Age+int32(t.e.ID))%dolphinSips == 0 {
		if m.Air -= dolphinSips; m.Air <= drownsAt {
			m.Air = 0
			t.plan(deed{do: gasps})
			t.hurt(drowning, drownDamage)
		}
	}
	was := x.Moistness
	if m.fluids.Water > 0 || w.s.rained(w.room, blockAt(t.b.Pos)) {
		x.Moistness = dolphinMoist
	} else if x.Moistness--; x.Moistness <= 0 {
		t.hurt(driedOut, dolphinDries)
	}
	if x.Moistness != was && (x.Moistness == dolphinMoist || x.Moistness%dolphinTells == 0) {
		t.plan(deed{do: dolphinShows})
	}
	return true
}

func (t *thought) dolphinInBubbles() bool {
	at := t.b.Pos
	at.Y += float64(t.m.eyes)
	state, _ := t.w.room.Blocks.Get(blockAt(at))
	return t.w.s.data.BlockOf(state).Class == "BubbleColumnBlock"
}

func dolphinShows(s *Entities, e *entity.Entity, m *Mob, _ *deed) { m.Nature.(*Dolphin).show(s, e) }

var dolphinSwims = seaMoves(sharpestTurn)

// dolphinMoves is how dolphins swim, and fly after a jump.
func dolphinMoves(t *thought, g gait) bool {
	x, b := t.m.Nature.(*Dolphin), t.b
	if !x.jumping {
		return dolphinSwims(t, g)
	}
	able := t.m.power(&t.w.s.known)
	traits := entity.Traits{Stance: t.w.s.feet(t.e, &t.m.Living), Drag: float32(airDrag), Step: float32(able.step), Living: true}
	if !t.step(&t.drift, &traits, false) {
		return false
	}
	b.Vel = overlay(b.Vel, airDrag, airDrag, airDrag)
	b.Vel.Y -= able.gravity
	t.seaTurns(b.Vel, sharpestTurn)
	if b.OnGround || t.m.fluids.Water > 0 && b.Vel.Y < 0 {
		x.jumping = false
	}
	return true
}

// dolphinBreathes takes a dolphin to the surface before it runs out of air.
func dolphinBreathes(rank int8) goal {
	return goal{name: "breath_air", rank: rank, uses: walks | jumps, each: true, begin: func(t *thought) bool {
		if t.m.Air >= dolphinRises || !t.m.fluids.EyesWet || t.m.mind.dice.below(3) != 0 || !t.mayLook() {
			return false
		}
		for try := range int32(placeTries) {
			at := blockAt(t.b.Pos)
			if try > 0 {
				at.X, at.Z = at.X+t.m.mind.dice.spread(try), at.Z+t.m.mind.dice.spread(try)
			}
			if to, ok := t.dolphinSurface(at); ok && t.leave(to, 1) {
				return true
			}
		}
		return false
	}, stay: func(t *thought) bool {
		_, open := t.dolphinSurface(blockAt(t.b.Pos))
		return t.m.fluids.EyesWet && (open || t.walking())
	}, run: func(t *thought) {
		if to, open := t.dolphinSurface(blockAt(t.b.Pos)); open && !t.walking() {
			t.m.mind.want = steering{to: plus(to, geom.Vec3{Y: 1}), pace: 1, on: true}
		}
	}, end: halts}
}

// dolphinSurface returns the uppermost water of a column when there is air above it.
func (t *thought) dolphinSurface(at geom.BlockPos) (geom.Vec3, bool) {
	for range dolphinClimbs {
		if t.w.paths.Kind(at) != path.Water {
			return geom.Vec3{}, false
		}
		if above := beside(at, geom.Up); t.w.paths.Kind(above) == path.Water {
			at = above
			continue
		} else if state, ok := t.w.room.Blocks.Get(above); !ok || t.w.s.data.States[state].Flags&registry.FullCollision != 0 {
			return geom.Vec3{}, false
		}
		return middle(at), true
	}
	return geom.Vec3{}, false
}

// dolphinFindsWater lets a dolphin on land hop to the closest water.
func dolphinFindsWater(rank int8) goal {
	dry := func(t *thought) bool { return t.m.fluids.Water <= 0 && !t.m.Nature.(*Dolphin).jumping }
	return goal{name: "try_find_liquid", rank: rank, uses: walks | jumps, begin: func(t *thought) bool {
		if !dry(t) || !t.b.OnGround || t.m.mind.dice.below(dolphinHops) != 0 {
			return false
		}
		d := &t.m.mind.dice
		at, ok := t.water(dolphinShore)
		if !ok {
			at = plus(t.b.Pos, geom.Vec3{X: 2*d.share() - 1, Z: 2*d.share() - 1})
		}
		way := geom.Vec3{X: at.X - t.b.Pos.X, Z: at.Z - t.b.Pos.Z}
		if n := math.Hypot(way.X, way.Z); n > boxMargin {
			t.b.Vel = geom.Vec3{X: way.X / n * dolphinHop, Y: dolphinHop, Z: way.Z / n * dolphinHop}
			t.b.Rot.Yaw = yawTo(way)
		}
		return true
	}, stay: func(t *thought) bool { return dry(t) && !t.b.OnGround }}
}

// dolphinLeads takes a dolphin that got a fish to the closest shipwreck or ocean ruin, also one that is angry. It forgets the fish when
// it is there, or finds nowhere to swim to.
func dolphinLeads(rank int8) goal {
	knows := func(t *thought) bool { return t.m.Nature.(*Dolphin).treasure != nil && t.m.fluids.Water > 0 }
	return goal{name: "dolphin_swim_to_treasure", rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		if x := t.m.Nature.(*Dolphin); x.GotFish && x.treasure == nil && !x.seeks {
			t.plan(deed{do: dolphinAsks})
		}
		return knows(t)
	}, stay: knows, run: func(t *thought) {
		to := middle(*t.m.Nature.(*Dolphin).treasure)
		if to.Y = t.b.Pos.Y; between(to, t.b.Pos) < dolphinNear*dolphinNear {
			t.plan(deed{do: dolphinForgets})
			return
		}
		if t.walking() || !t.mayLook() {
			return
		}
		if at, ok := t.dolphinAhead(to); !ok || !t.leave(at, dolphinHastes) {
			t.plan(deed{do: dolphinForgets})
		} else if t.m.mind.dice.below(dolphinHearts) == 0 {
			t.plan(deed{do: dolphinHopes})
		}
	}, end: halts}
}

// dolphinAhead picks water on the way to a place, or else anywhere around.
func (t *thought) dolphinAhead(to geom.Vec3) (geom.Vec3, bool) {
	way, d := geom.Vec3{X: to.X - t.b.Pos.X, Z: to.Z - t.b.Pos.Z}, &t.m.mind.dice
	far := dolphinWay / math.Hypot(way.X, way.Z)
	next := blockAt(geom.Vec3{X: t.b.Pos.X + way.X*far, Y: t.b.Pos.Y, Z: t.b.Pos.Z + way.Z*far})
	for range placeTries {
		p := geom.BlockPos{X: next.X + d.spread(dolphinStrays), Y: next.Y, Z: next.Z + d.spread(dolphinStrays)}
		if t.w.paths.Kind(p) == path.Water && t.straight(middle(p)) {
			return middle(p), true
		}
	}
	return t.place(dolphinWay, dolphinStrays, nil)
}

func dolphinAsks(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x, r := m.Nature.(*Dolphin), s.roomOf(e)
	dolphinHopes(s, e, m, nil)
	if s.env.Seek == nil {
		dolphinForgets(s, e, m, nil)
		return
	}
	x.seeks = true
	s.env.Seek(r.Level, blockAt(e.Body.Pos), dolphinTreasures, func(at *geom.BlockPos) {
		if x.seeks = false; !x.GotFish || !s.still(r, e, m) {
			return
		}
		if x.treasure = at; at == nil {
			dolphinForgets(s, e, m, nil)
		}
	})
}

// dolphinHopes shows the hearts of a dolphin that looks for a treasure.
func dolphinHopes(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.emit(e, "DOLPHIN_LOOKING_FOR_TREASURE")
}

// dolphinForgets ends the search for a treasure.
func dolphinForgets(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x := m.Nature.(*Dolphin)
	x.GotFish, x.treasure = false, nil
	x.show(s, e)
}

// dolphinSwimsWith takes a dolphin to a player who swims fast, and lets that one swim even faster.
func dolphinSwimsWith(rank int8) goal {
	swims := func(t *thought, p *Player, reach float64) bool {
		if p == nil || !p.Flag(t.w.s.known.flags, flagSwimming) || p.ID == t.m.mind.target {
			return false
		}
		reach *= t.visible(p)
		return between(p.Body.Pos, t.b.Pos) <= reach*reach
	}
	return goal{name: "dolphin_swim_with_player", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		if _, far := t.nearest(); far > dolphinMeets*dolphinMeets {
			return false
		}
		for _, p := range t.w.room.players {
			if swims(t, p, dolphinMeets) && !p.Dead() && p.Mode != Spectator {
				t.m.Nature.(*Dolphin).friend, t.m.mind.retry = p.ID, 0
				return true
			}
		}
		return false
	}, stay: func(t *thought) bool {
		return t.m.fluids.Water > 0 && swims(t, t.player(t.m.Nature.(*Dolphin).friend), dolphinLeaves)
	}, run: func(t *thought) {
		p := t.player(t.m.Nature.(*Dolphin).friend)
		if p == nil {
			return
		}
		if (t.e.Age+int32(t.e.ID))%dolphinRenews == 0 && swims(t, p, dolphinLeaves) {
			t.plan(deed{do: dolphinGraces, other: p.ID})
		}
		t.dolphinFollows(p.Entity, 1.5)
	}, end: halts}
}

func (t *thought) dolphinFollows(o *entity.Entity, pace float64) {
	t.lookAtEntity(o, 30)
	if t.odd() {
		return
	}
	if between(o.Body.Pos, t.b.Pos) > dolphinSide*dolphinSide {
		t.chase(o, pace, 1)
	} else {
		t.halt()
	}
}

func dolphinGraces(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	if o := s.roomOf(e).ents.ByID(d.other); alive(o) {
		s.AddEffect(o, Effect{ID: s.data.ID(effectTypes, "minecraft:dolphins_grace"), Ticks: dolphinGrace, Flags: Visible | Icon}, dolphinGives, e)
	}
}

// dolphinFollowsBoats takes a dolphin to a player in a boat.
func dolphinFollowsBoats(rank int8) goal {
	inBoat := func(t *thought, p *Player) bool {
		if p == nil || p.Vehicle == 0 {
			return false
		}
		v := t.w.room.ents.ByID(p.Vehicle)
		if v == nil {
			return false
		}
		_, ok := v.Logic.(*Boat)
		return ok && between(p.Body.Pos, t.b.Pos) <= dolphinLeaves*dolphinLeaves
	}
	return goal{name: "follow_player_ridden_entity", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		p, far := t.nearest()
		if far > dolphinMeets*dolphinMeets || !inBoat(t, p) || t.m.fluids.Water <= 0 {
			return false
		}
		t.m.Nature.(*Dolphin).friend, t.m.mind.retry = p.ID, 0
		return true
	}, stay: func(t *thought) bool { return inBoat(t, t.player(t.m.Nature.(*Dolphin).friend)) }, run: func(t *thought) {
		if p := t.player(t.m.Nature.(*Dolphin).friend); p != nil {
			t.dolphinFollows(p.Entity, 1.2)
		}
	}, end: halts}
}

// dolphinLeaps lets a dolphin jump out of the water where there is water again behind it.
func dolphinLeaps(rank int8) goal {
	return goal{name: "dolphin_jump", rank: rank, uses: walks | jumps, begin: func(t *thought) bool {
		x, b := t.m.Nature.(*Dolphin), t.b
		if t.m.fluids.Water <= 0 || t.m.mind.dice.below(dolphinJumps) != 0 || math.Hypot(b.Vel.X, b.Vel.Z) < boxMargin {
			return false
		}
		sin, cos := math.Sincos(float64(b.Rot.Yaw) * math.Pi / 180)
		for i := range dolphinLands + 2 {
			at := blockAt(geom.Vec3{X: b.Pos.X - sin*float64(i), Y: b.Pos.Y, Z: b.Pos.Z + cos*float64(i)})
			if (i < 2 || i >= dolphinLands) && t.w.paths.Kind(at) != path.Water || !t.dolphinClear(beside(at, geom.Up)) {
				return false
			}
		}
		x.jumping = true
		b.Vel = geom.Vec3{X: -sin * dolphinOver, Y: dolphinUp, Z: cos * dolphinOver}
		t.plan(deed{do: seaPlays, name: "minecraft:entity.dolphin.jump"})
		return true
	}, stay: func(t *thought) bool { return t.m.Nature.(*Dolphin).jumping }}
}

// dolphinClear reports whether there is only air at a place and above it.
func (t *thought) dolphinClear(p geom.BlockPos) bool {
	for range 2 {
		if state, ok := t.w.room.Blocks.Get(p); !ok || t.w.s.data.States[state].Flags&registry.Air == 0 {
			return false
		}
		p.Y++
	}
	return true
}

// --- toys ---------------------------------------------------------------------------------------------------------------

// dolphinPlays lets a dolphin chase items in the water, carry them around and throw them.
func dolphinPlays(rank int8) goal {
	toy := func(t *thought) *entity.Entity {
		o := t.w.room.ents.ByID(t.m.Nature.(*Dolphin).toy)
		if o == nil {
			return nil
		}
		if _, ok := o.Logic.(*Item); !ok || between(o.Body.Pos, t.b.Pos) > sq(2*dolphinToys) || !t.w.wet(blockAt(o.Body.Pos)) {
			return nil
		}
		return o
	}
	return goal{name: "dolphin_play_with_items", rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		x := t.m.Nature.(*Dolphin)
		if x.bored > 0 || t.m.fluids.Water <= 0 || t.m.Gear[MainHand].Count > 0 || t.w.room.ents.Count(t.w.s.known.item) == 0 || t.m.mind.dice.below(dolphinSeeks) != 0 {
			return false
		}
		best := math.Inf(1)
		t.w.room.ents.Around(entity.Grow(t.b.Box(), dolphinToys, dolphinToys, dolphinToys), func(o *entity.Entity) bool {
			if it, ok := o.Logic.(*Item); ok && it.Stack.Count > 0 && !guarded(o) && t.w.wet(blockAt(o.Body.Pos)) {
				if d := between(o.Body.Pos, t.b.Pos); d < best {
					best, x.toy = d, o.ID
				}
			}
			return true
		})
		if math.IsInf(best, 1) {
			return false
		}
		t.m.mind.retry = 0
		t.plan(deed{do: seaPlays, name: "minecraft:entity.dolphin.play"})
		return true
	}, stay: func(t *thought) bool {
		return t.m.Nature.(*Dolphin).bored <= 0 && t.m.Gear[MainHand].Count <= 0 && toy(t) != nil
	}, run: func(t *thought) {
		o := toy(t)
		if o == nil {
			return
		}
		t.lookAtEntity(o, 30)
		if !entity.Overlap(entity.Grow(t.b.Box(), dolphinCatches, dolphinCatches, dolphinCatches), o.Body.Box()) {
			t.chase(o, 1.2, 0)
		} else if o.Logic.(*Item).forMobs(o) {
			t.plan(deed{do: dolphinCatchesToy, other: o.ID})
		}
	}, end: halts}
}

func dolphinCatchesToy(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	x, o := m.Nature.(*Dolphin), s.roomOf(e).ents.ByID(d.other)
	if !alive(o) || m.Gear[MainHand].Count > 0 {
		return
	}
	it, ok := o.Logic.(*Item)
	if !ok {
		return
	}
	got := s.grab(e, m, o, it, it.Stack.Count)
	if got.Count <= 0 {
		x.bored = dolphinTires
		return
	}
	stays := m.Stays
	s.equip(e, m, MainHand, got)
	m.Stays, x.carries = stays, dolphinCarries
}

func dolphinThrowsAway(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	x, st := m.Nature.(*Dolphin), m.Gear[MainHand]
	if st.Count <= 0 {
		return
	}
	s.rearm(e, m, MainHand, item.Stack{})
	sin, cos := math.Sincos(float64(e.Body.Rot.Yaw) * math.Pi / 180)
	x.bored = s.rand.Int32N(dolphinTires)
	s.shedAfter(e, s.Level(e), s.mouth(e), geom.Vec3{X: -sin * dolphinThrows, Y: dolphinThrows / 3, Z: cos * dolphinThrows}, st, dolphinToyRest)
}

var dolphinFood = [...]key.Key{"minecraft:cod", "minecraft:salmon", "minecraft:tropical_fish", "minecraft:pufferfish"}

// dolphinEats lets a player feed a dolphin. It is a uses hook.
func dolphinEats(s *Entities, c *click) (done, swings bool) {
	eats := false
	for _, name := range dolphinFood {
		eats = eats || s.isItem(c.st, name)
	}
	if !eats || c.m.Baby() && s.locked(c.e) {
		return false, false
	}
	if !s.takeOne(c) {
		return true, false
	}
	s.play(c.e, "minecraft:entity.dolphin.eat", 1, 1, true)
	if c.m.Baby() {
		s.ages(c.e, c.m, -c.m.Growth/perSecond/mealShare)
		s.emit(c.e, "VILLAGER_HAPPY")
		return true, true
	}
	x := c.m.Nature.(*Dolphin)
	x.GotFish = true
	x.show(s, c.e)
	return true, true
}
