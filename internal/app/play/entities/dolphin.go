package entities

import (
	"math"
	"slices"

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
	dolphinStrolls = 5    // one of so many checks starts a swim
	dolphinLungs   = 4800 // ticks below water
	dolphinRushes  = 0.02 // blocks per tick on top of its speed while it needs air
	dolphinRises   = 140  // air that is left when it looks for the surface
	dolphinUpwards = 8    // blocks above it that it heads for then
	dolphinCorners = 4790 // the last version of data in which it goes on along a roof
	dolphinMoist   = 2400 // ticks out of the water
	dolphinDries   = 1    // damage
	dolphinHop     = 0.5  // blocks per tick, up
	dolphinFlop    = 0.2  // and to each side
	dolphinMeets   = 9.0  // blocks to a player who swims
	dolphinLeaves  = 15.0
	dolphinSide    = 2.5 // blocks that it keeps from whom it follows
	dolphinPasses  = 3.0 // blocks to a boat at which it turns to swim ahead
	dolphinAhead   = 10.0
	dolphinBelow   = 1.1 // blocks below a boat
	dolphinLeast   = 80  // ticks ahead of a boat
	dolphinMore    = 100
	dolphinWaits   = 70  // ticks with a boat that rests
	dolphinReturns = 2.8 // paces to a boat and ahead of it
	dolphinPilots  = 1.4
	dolphinGrace   = 100 // ticks
	dolphinRenews  = 10  // ticks between two times that it gives the effect
	dolphinShuns   = 8.0
	dolphinNear    = 4.0 // blocks to the treasure
	dolphinWay     = 8   // blocks that it swims towards it at a time
	dolphinStrays  = 4   // blocks to each side of there
	dolphinHastes  = 1.1 // pace on the way there
	dolphinHearts  = 5   // one of so many times it shows its hearts again
	dolphinJumps   = 16  // one of so many checks
	dolphinUp      = 0.7 // blocks per tick that a jump adds
	dolphinOver    = 0.6
	dolphinLands   = 6     // blocks from where it jumps
	dolphinLevel   = 0.173 // blocks per tick up or down below which it gets its nose back
	dolphinEvens   = 0.8   // share that is left of its pitch then
	dolphinCalm    = 10.0  // degrees at which it swims on in the water
	dolphinToys    = 8.0
	dolphinEagerly = 4671 // the last version of data in which it prefers items to swimming around
	dolphinTires   = 100  // most ticks between two throws
	dolphinCarries = 2    // ticks
	dolphinCatches = 1.0  // blocks around its box
	dolphinThrows  = 0.3  // blocks per tick
	dolphinToyRest = 40   // ticks until somebody can pick up what it has thrown
)

const (
	dolphinGives     Dose    = "DOLPHIN" // why a player swims faster, in the words of the plugin API
	dolphinTreasures key.Key = "minecraft:dolphin_located"
)

// Dolphin is what only dolphins have.
type Dolphin struct {
	Moistness int32
	GotFish   bool

	seaDips
	seeks    bool           // the search for its treasure is under way
	treasure *geom.BlockPos // nil until it is found
	jumping  bool
	rushes   bool      // needs air, and moves twice in this tick
	spin     float32   // degrees that it turns in a tick on land
	friend   entity.ID // whom it swims with
	escorts  escort
	toy      entity.ID
	carries  int32 // ticks until it throws what it holds
	bored    int32 // ticks until it plays again
	wary     int32 // ticks until it tries to take something again that it did not get
}

// escort is how a dolphin follows a boat.
type escort struct {
	moved int32 // age at which the boat did so last
	back  int32 // age at which it comes back from ahead of the boat, 0 while it comes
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

func (x *Dolphin) rereads(_ *Entities, fresh nature) {
	f := fresh.(*Dolphin)
	x.Moistness, x.GotFish = f.Moistness, f.GotFish
}

func (x *Dolphin) show(s *Entities, e *entity.Entity) {
	s.mark(e, "Dolphin", "GOT_FISH", x.GotFish)
	s.mark(e, "Dolphin", "MOISTNESS_LEVEL", x.Moistness)
}

func dolphin() *species {
	return &species{
		hunts: []goal{strikesBack(1, true)},
		goals: []goal{
			dolphinBreathes(0), dolphinLeads(1), dolphinSwimsWith(2), dolphinLeaps(3),
			dolphinEscorts(6), shuns(7, "Guardian", dolphinShuns, 1, 1), strolls(8, 1, dolphinStrolls), fights(9, 1.2, nil), watches(11, 6), glances(11),
		},
		costs: path.Wet, voice: "dolphin", loud: 1, calls: 120, worth: 1, act: dolphinActs, nature: func() nature { return &Dolphin{Moistness: dolphinMoist} },
		hit: func(s *Entities, e *entity.Entity, _ *Mob, _ *entity.Entity) {
			s.play(e, "minecraft:entity.dolphin.attack", 1, 1, true)
		},
		hooks: hooks{
			roams: swims, cruise: dolphinCruise, strict: true, nods: headLift, eases: true, airy: true, airs: dolphinAirs, moves: dolphinMoves, sound: dolphinSound, uses: dolphinEats,
			spawns: seaUsual, strokes: func(*Mob) key.Key { return "minecraft:entity.dolphin.swim" },
			stays: func(m *Mob) bool { return m.Gear[MainHand].Count > 0 }, exempt: true, robed: robedNever, choosy: true,
			born: func(s *Entities, e *entity.Entity, m *Mob, b *birth) {
				m.Lungs, m.Air = dolphinLungs, dolphinLungs
				if b.why != Summoned && !e.Extra.Has(mayGather) {
					e.Extra.PutBool(mayGather, true)
				}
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
	x.dips(t, "minecraft:entity.dolphin.splash")
	if t.m.ground.Y && t.seaFlops(dolphinFlop, dolphinHop) {
		d := &t.m.mind.dice
		t.b.Rot = turned(geom.Rot{Yaw: float32(360 * d.share())})
		x.spin = seaTurn * float32(2*d.below(2)-1)
	}
	if x.bored > 0 {
		x.bored--
	}
	if x.wary > 0 {
		x.wary--
	}
	if t.dolphinMay() {
		t.dolphinSnaps()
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
	if m.Still {
		m.Air = m.MostAir()
		return true
	}
	switch {
	case !m.fluids.EyesWet || m.breathesWater(&w.s.known) || t.dolphinInBubbles():
		m.Air = m.MostAir()
	case m.holdsBreath(&w.s.known):
	default:
		if m.Air--; m.Air <= drownsAt {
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
	if x.Moistness != was {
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

// dolphinMoves is how dolphins swim, and fly after a jump.
func dolphinMoves(t *thought, g gait) bool {
	x, b := t.m.Nature.(*Dolphin), t.b
	if !t.free() {
		if x.jumping {
			b.Rot.Pitch = towards(b.Rot.Pitch, 0, seaTilt)
		} else {
			b.Rot = turned(geom.Rot{Yaw: b.Rot.Yaw + x.spin, Pitch: b.Rot.Pitch})
			b.HeadYaw = b.Rot.Yaw
		}
		return t.stride(gait{}, &t.drift)
	}
	if x.rushes {
		if x.rushes = false; g.pace > 0 {
			b.Vel = plus(b.Vel, seaAhead(t.e.Body.Rot, dolphinRushes))
		}
		if !t.seaSteps() {
			return false
		}
	}
	lift := t.buoyed()
	b.Vel.Y += lift
	if x.jumping {
		b.Rot.Pitch = towards(b.Rot.Pitch, 0, seaTilt)
	} else {
		t.seaNoses(g, dolphinCruise*(1-seaKeeps))
	}
	return t.seaGlides(lift)
}

// dolphinBreathes makes a dolphin that runs out of air swim up, and a little to the northwest. Below a roof it waits, in old versions in the
// corner. It does not look for holes.
func dolphinBreathes(rank int8) goal {
	return goal{name: "breath_air", rank: rank, uses: walks | jumps, each: true, begin: func(t *thought) bool {
		return t.m.Air < dolphinRises && t.m.fluids.EyesWet && t.m.mind.dice.below(3) == 0
	}, stay: func(t *thought) bool { return t.m.fluids.EyesWet }, run: func(t *thought) {
		t.m.Nature.(*Dolphin).rushes = t.odd()
		up, at := float64(dolphinUpwards), blockAt(t.b.Pos)
		blocked := func(f geom.Face) bool { return t.w.paths.Kind(beside(at, f)) == path.Blocked }
		if t.halt(); blocked(geom.Up) {
			if up = 0; t.w.s.data.Version.Data > dolphinCorners || blocked(geom.West) && blocked(geom.North) {
				return
			}
		}
		t.m.mind.want = steering{to: plus(t.b.Pos, geom.Vec3{X: -1, Y: up, Z: -1}), pace: 1, on: true}
	}, end: halts}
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
	at, _ := t.place(dolphinWay, dolphinStrays, nil)
	return at, t.w.paths.Kind(blockAt(at)) == path.Water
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
				t.m.Nature.(*Dolphin).friend = p.ID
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

// dolphinShip returns what a player rides and dolphins follow, and whether the client of a rider moves it. Since 26.1 a nautilus is such a thing, too.
func (t *thought) dolphinShip(p *Player) (v *entity.Entity, moves bool) {
	if p == nil || p.Vehicle == 0 {
		return nil, false
	}
	if v = t.w.room.ents.ByID(p.Vehicle); v == nil {
		return nil, false
	}
	driven := int32(0)
	switch x := v.Logic.(type) {
	case *Boat:
		driven = x.driven
	case *Mob:
		n, ok := x.Nature.(*Nautilus)
		if !ok || !t.w.s.modernMounts(v) {
			return nil, false
		}
		driven = n.went
	default:
		return nil, false
	}
	return v, v.Age-driven <= 1 && (v.Body.Vel.X != 0 || v.Body.Vel.Z != 0)
}

// dolphinEscorts takes a dolphin to a player whose boat moves. It comes close, swims for a while to where the player looks, and comes back, until the boat rests.
// Its numbers are fitted to how dolphins were seen to swim around boats.
func dolphinEscorts(rank int8) goal {
	return goal{name: "follow_player_ridden_entity", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		p, far := t.nearest()
		if far > dolphinMeets*dolphinMeets || t.m.fluids.Water <= 0 {
			return false
		}
		if _, moves := t.dolphinShip(p); !moves {
			return false
		}
		x := t.m.Nature.(*Dolphin)
		x.friend, x.escorts = p.ID, escort{moved: t.e.Age}
		t.m.mind.retry = 0
		return true
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Dolphin)
		p := t.player(x.friend)
		v, _ := t.dolphinShip(p)
		return v != nil && t.e.Age-x.escorts.moved < dolphinWaits && between(p.Body.Pos, t.b.Pos) <= dolphinLeaves*dolphinLeaves
	}, run: func(t *thought) {
		x := &t.m.Nature.(*Dolphin).escorts
		p := t.player(t.m.Nature.(*Dolphin).friend)
		v, moves := t.dolphinShip(p)
		if v == nil {
			return
		}
		if moves {
			x.moved = t.e.Age
		}
		to, pace := v.Body.Pos, dolphinReturns
		switch far := between(to, t.b.Pos); {
		case x.back == 0 && far <= sq(dolphinPasses):
			x.back = t.e.Age + dolphinLeast + t.m.mind.dice.below(dolphinMore)
			t.m.mind.retry = 0
		case x.back != 0 && t.e.Age >= x.back:
			x.back, t.m.mind.retry = 0, 0
		}
		if x.back != 0 {
			sin, cos := math.Sincos(float64(p.Body.Rot.Yaw) * math.Pi / 180)
			to, pace = geom.Vec3{X: to.X - sin*dolphinAhead, Y: to.Y, Z: to.Z + cos*dolphinAhead}, dolphinPilots
		}
		to.Y -= dolphinBelow
		t.allayGoes(to, pace)
	}, end: halts}
}

// dolphinLeaps lets a dolphin that swims nowhere, or only after somebody whom it bites, jump out of the water where there is water again
// behind it. It jumps along the rows of blocks, and dives until its nose is level.
func dolphinLeaps(rank int8) goal {
	return goal{name: "dolphin_jump", rank: rank, uses: walks | jumps, begin: func(t *thought) bool {
		b := t.b
		goes := t.walking() && !t.e.Flag(t.w.s.known.mobFlags, mobAngry)
		if t.m.fluids.Water <= 0 || goes || t.m.mind.dice.below(dolphinJumps) != 0 {
			return false
		}
		sin, cos := math.Sincos(math.Round(float64(b.Rot.Yaw)/90) * math.Pi / 2)
		sin, cos = math.Round(sin), math.Round(cos)
		for i := range dolphinLands + 2 {
			at := blockAt(geom.Vec3{X: b.Pos.X - sin*float64(i), Y: b.Pos.Y, Z: b.Pos.Z + cos*float64(i)})
			if (i < 2 || i >= dolphinLands) && t.w.paths.Kind(at) != path.Water || !t.dolphinClear(beside(at, geom.Up)) {
				return false
			}
		}
		t.m.Nature.(*Dolphin).jumping = true
		b.Vel = plus(b.Vel, geom.Vec3{X: -sin * dolphinOver, Y: dolphinUp, Z: cos * dolphinOver})
		t.plan(deed{do: makesSound, name: "minecraft:entity.dolphin.jump"})
		return true
	}, stay: func(t *thought) bool {
		dived := t.m.fluids.Water > 0 && math.Abs(t.b.Vel.Y) < dolphinLevel && math.Abs(float64(t.b.Rot.Pitch)) < dolphinCalm
		return !dived && !t.b.OnGround
	}, run: func(t *thought) {
		if b := t.b; math.Abs(b.Vel.Y) < dolphinLevel {
			b.Rot.Pitch *= dolphinEvens
		} else {
			b.Rot.Pitch = pitchTo(b.Vel)
		}
	}, end: func(t *thought) { t.m.Nature.(*Dolphin).jumping = false }}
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

// dolphinLearnsToPlay gives dolphins the goal of a version: older ones prefer items to swimming around.
func dolphinLearnsToPlay(k *species, data int32) {
	at, g := slices.IndexFunc(k.goals, func(g goal) bool { return g.rank > 5 }), dolphinPlays(5)
	if data > dolphinEagerly {
		at, g = len(k.goals)-2, dolphinPlays(10)
	}
	k.goals = slices.Insert(k.goals, at, g)
}

// dolphinMay reports whether a dolphin takes things into its mouth. One that a command brought does not.
func (t *thought) dolphinMay() bool {
	if t.w.room.ents.Count(t.w.s.known.item) == 0 || t.m.Gear[MainHand].Count > 0 || t.m.Nature.(*Dolphin).wary > 0 {
		return false
	}
	return gleans(t.e)
}

// dolphinPlays lets a dolphin chase items in the water.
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
		if x.bored > 0 || t.m.fluids.Water <= 0 || t.m.Gear[MainHand].Count > 0 || t.w.room.ents.Count(t.w.s.known.item) == 0 {
			return false
		}
		best := math.Inf(1)
		t.w.items(entity.Grow(t.b.Box(), dolphinToys, dolphinToys, dolphinToys), func(o *entity.Entity, it *Item) bool {
			if it.Stack.Count > 0 && !guarded(o) && t.w.wet(blockAt(o.Body.Pos)) {
				if d := between(o.Body.Pos, t.b.Pos); d < best {
					best, x.toy = d, o.ID
				}
			}
			return true
		})
		if math.IsInf(best, 1) {
			return false
		}
		t.plan(deed{do: makesSound, name: "minecraft:entity.dolphin.play"})
		return true
	}, stay: func(t *thought) bool {
		return t.m.Nature.(*Dolphin).bored <= 0 && t.m.Gear[MainHand].Count <= 0 && toy(t) != nil
	}, run: func(t *thought) {
		o := toy(t)
		if o == nil {
			return
		}
		t.lookAtEntity(o, 30)
		t.chase(o, 1.2, 0)
	}, end: halts}
}

// dolphinSnaps takes an item that a dolphin touches, whatever it is doing.
func (t *thought) dolphinSnaps() {
	t.w.items(entity.Grow(t.b.Box(), dolphinCatches, dolphinCatches, dolphinCatches), func(o *entity.Entity, it *Item) bool {
		if !it.forMobs(o) {
			return true
		}
		t.plan(deed{do: dolphinCatchesToy, other: o.ID})
		return false
	})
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
		x.wary = dolphinTires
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

// dolphinEats lets a player feed a dolphin. It is a uses hook.
func dolphinEats(s *Entities, c *click) (done, swings bool) {
	if !s.data.Tagged(itemTypes, "minecraft:fishes", c.st.Item) || c.m.Baby() && s.locked(c.e) {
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
