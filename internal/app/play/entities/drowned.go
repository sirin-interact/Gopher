package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	drownedMounted   = 0.5 // of those with a trident that appear by themselves
	drownedInRivers  = 15  // one of so many places in a river is good for them
	drownedElsewhere = 40
	drownedHighest   = 58 // they appear below, outside of rivers

	drownedThrowRest = 40   // ticks until the first trident, and between two
	drownedNear      = 10.0 // blocks from somebody at which one with a trident stays
	drownedSure      = 5    // ticks that it sees him before it stops there

	drownedCruise   = 0.1   // these four are shares of its speed, each tick
	drownedAhead    = 0.01  // into the direction in which it looks
	drownedDrawn    = 0.005 // for each block that is left to the next place of its way
	drownedNext     = 3     // blocks to that place that count at most
	drownedRises    = 0.1
	drownedAfter    = 0.002 // blocks per tick upwards, more in each, while its victim is higher
	drownedSinks    = 0.008 // the same downwards without a victim
	drownedLooksFar = 12    // blocks to each side in which it looks for land from the surface
	drownedClimbs   = 10    // the same from below
	drownedLeast    = 6     // blocks that it goes up in the water at a time
	drownedMost     = 7
	drownedFindsSea = 10 // the same for water
	drownedSeaDown  = 5  // blocks below its feet
	drownedSeaUp    = 2
	drownedLookOdds = 40
	drownedRests    = 2 * strollOdds
)

const drownedRiver key.Key = "minecraft:more_frequent_drowned_spawns" // a tag of biomes

// drownedLife is what only drowned have.
type drownedLife struct {
	*Turning
	rides bool // it gets a zombie nautilus to sit on
	swims bool // it shows that it swims
	pace  float64
	shoreStroke
}

func (x *drownedLife) takesOver(_ *Entities, was nature) {
	if old, ok := was.(*drownedLife); ok {
		x.swims, x.rides = old.swims, old.rides
	}
}

func newDrowned(x *shoreline) *species {
	k := monster("drowned", []goal{
		strikesBack(1, true), drownedHuntsPlayers(2), onlyWhen(fierce, remembers(huntsAny(3, 5, &x.folk, nil))),
		huntsAny(3, 5, &x.golems, nil), hunts(3, "Axolotl", nil),
		huntsAny(5, 10, &x.turtles, func(t *thought, o *entity.Entity, m *Mob) bool { return m.Baby() && !t.w.wet(blockAt(o.Body.Pos)) }),
	}, []goal{drownedThrows(1), swipes(2, drownedCloses, strikePause), drownedSeeksWater(3), drownedSurfaces(6), strolls(7, 1, drownedRests), battersAtOnce(1)})
	k.gills, k.burns, k.hit, k.act = true, true, kindles, drownedLives
	k.costs[path.Water], k.costs[path.NearWater] = 0, 0
	k.nature = func() nature { return &drownedLife{Turning: newTurning(false, "FrostbiteConversionTime")} }
	k.hooks = hooks{
		roams: wades, cruise: drownedCruise, strict: true, tamely: true, moves: drownedMoves, drifts: true, hurry: babySpeed, spawns: drownedAppears, born: drownedBorn, sound: drownedSound,
		wounded: zombieCallsAnother, likes: drownedLikes,
		spares: func(t *thought, o *entity.Entity) bool { return o.Type == x.drowned || t.w.s.playsDead(o) },
	}
	breaksThrough(k)
	return k
}

func drownedSound(m *Mob, sound string) (key.Key, float32, float32) {
	switch sound {
	case "ambient", "hurt", "death":
		if m.fluids.Water > 0 {
			sound += "_water"
		}
	case "splash":
		return "minecraft:entity.hostile.splash", 1, 1
	case "eat":
		return "", 0, 0
	}
	return key.Key("minecraft:entity.drowned." + sound), 1, 1
}

// --- where they come from -----------------------------------------------------------------------------------------------

func drownedAppears(w *worker, d dice, at geom.BlockPos) bool {
	if !shoreDeep(w, at) {
		return false
	}
	odds := int32(drownedInRivers)
	if !w.s.data.Tagged(biomes, drownedRiver, w.room.Biome(at)) {
		if odds = drownedElsewhere; at.Y >= drownedHighest {
			return false
		}
	}
	return d.below(odds) == 0 && w.gloomy(&d, at)
}

func drownedBorn(s *Entities, e *entity.Entity, m *Mob, b *birth) {
	x := m.Nature.(*drownedLife)
	if m.Gear[OffHand].Count > 0 {
		SetDropChance(e, OffHand, alwaysDropped)
	}
	x.rides = !m.Baby() && b.why == Naturally && s.isItem(m.Gear[MainHand], trident) && !s.data.Tagged(biomes, drownedRiver, b.biome) && s.rand.Float64() < drownedMounted
	s.charms(m, b.hard)
	zombieGains(s, e, m, b)
}

// drownedMounts gives a new one a zombie nautilus to ride on.
func drownedMounts(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	r, kind := s.roomOf(e), s.Types.ID("minecraft:zombie_nautilus")
	if kind == registry.None || e.Vehicle != 0 || !s.isMob(kind) {
		return
	}
	mount := s.newMob(kind, e.Body.Pos)
	s.finish(mount, r.Level, Mounted)
	s.SetGrowth(mount, 0)
	if s.appear(mount, r.Level, Mounted) && s.still(r, e, m) && s.in(r, mount) {
		s.Seat(e, mount)
	}
}

// --- whom they hunt -----------------------------------------------------------------------------------------------------

// drownedDares reports whether it is dark enough for a drowned to leave the water.
func drownedDares(t *thought) bool {
	sky := t.w.s.env.Sky
	return t.w.room.darkness >= sunset || sky != nil && sky.Thundering(t.w.room.Level)
}

// drownedCloses reports whether a drowned without a trident goes to its victim and hits it: by day only when that is in the water.
func drownedCloses(t *thought) bool { return drownedDares(t) || t.preyInWater() }

// drownedHuntsPlayers makes a drowned look for players: for all of them in the dark, and by day only for those in the water.
func drownedHuntsPlayers(rank int8) goal {
	fits := func(t *thought, p *Player) bool {
		return (drownedDares(t) || t.w.soaked(p.Entity)) && t.sees(p.Entity)
	}
	return goal{name: "nearest_attackable", rank: rank, uses: aims, begin: func(t *thought) bool { return t.picksPlayer(t.sight(), nil, fits) }, stay: keeps, end: gives}
}

// drownedThrows makes one with a trident throw it again and again, from as far as it sees. It never loses it.
func drownedThrows(rank int8) goal {
	armed := func(t *thought) bool { return t.prey() != nil && t.holds(trident) }
	return goal{name: "drowned_trident_attack", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		if !armed(t) {
			return false
		}
		t.m.mind.sighted, t.m.mind.rest = 0, drownedThrowRest
		t.plan(deed{do: threatens, n: 1})
		t.plan(deed{do: draws, n: 1})
		return true
	}, stay: armed, run: func(t *thought) {
		if o := t.prey(); o != nil && t.pelts(o, drownedNear, drownedSure, drownedThrowRest) {
			t.plan(deed{do: drownedHurls, other: o.ID})
		}
	}, end: func(t *thought) {
		standsDown(t)
		t.plan(deed{do: draws})
	}}
}

func drownedHurls(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) || !s.isItem(m.Gear[MainHand], trident) {
		return
	}
	at, way := s.sights(e, m, o)
	shot := s.Shoot(s.Level(e), Shot{
		Kind: s.Types.ID(trident), By: e, Item: m.Gear[MainHand], Weapon: m.Gear[MainHand], At: at, Way: way, Force: 1.6,
		Spread: float32(14 - 4*s.env.Rules.Difficulty(s.Level(e))), Damage: tridentDamage, Pickup: Nobody,
	})
	if shot != nil {
		s.play(e, "minecraft:entity.drowned.shoot", 1, 1/(s.rand.Float32()*0.4+0.8), true)
	}
}

// --- in and out of the water --------------------------------------------------------------------------------------------

func drownedLives(t *thought) {
	x := t.m.Nature.(*drownedLife)
	if x.rides {
		x.rides = false
		t.plan(deed{do: drownedMounts})
	}
	zombieActs(t)
	if swims := t.strict(); swims != x.swims {
		x.swims = swims
		t.plan(deed{do: drownedStretches})
	}
	x.goes(t)
}

// drownedMoves swims after a victim in the water, and walks on the ground of the water otherwise.
func drownedMoves(t *thought, g gait) bool {
	x, b, want := t.m.Nature.(*drownedLife), t.b, &t.m.mind.want
	if !t.strict() {
		x.pace = 0
		if t.free() {
			if want.hopping = g.jump; g.jump && (!b.OnGround || t.m.fluids.Water > t.m.wades()) { // else it has jumped as on land
				b.Vel.Y += hopOut - paddle
			}
			if !b.OnGround {
				b.Vel.Y -= drownedSinks
			}
		}
		return t.stride(g, &t.drift)
	}
	want.hopping = false
	if t.prey().Body.Pos.Y > b.Pos.Y {
		b.Vel.Y += drownedAfter
	}
	d := geom.Vec3{X: want.to.X - b.Pos.X, Y: want.to.Y - b.Pos.Y, Z: want.to.Z - b.Pos.Z}
	if n := math.Sqrt(d.X*d.X + d.Y*d.Y + d.Z*d.Z); g.pace <= 0 || n < boxMargin {
		x.pace = 0
	} else {
		x.pace += (1 - x.pace) * finsHaste
		push, drawn := x.pace*float64(g.pace), drownedDrawn*min(1, drownedNext/n)
		sin, cos := math.Sincos(float64(b.Rot.Yaw) * math.Pi / 180)
		b.Vel = plus(b.Vel, geom.Vec3{X: push * (d.X*drawn - sin*drownedAhead), Y: push * drownedRises * d.Y / n, Z: push * (d.Z*drawn + cos*drownedAhead)})
	}
	return t.seaGlides(0)
}

func drownedStretches(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	e.SetFlag(s.known.flags, flagSwimming, m.Nature.(*drownedLife).swims)
}

// drownedSeeksWater takes them back into the water by day, before they care for eggs. As on the official server, they try some places around them by lot.
func drownedSeeksWater(rank int8) goal {
	return goal{name: "drowned_go_to_water", rank: rank, uses: walks, begin: func(t *thought) bool {
		if t.m.fluids.Water > 0 || drownedDares(t) {
			return false
		}
		d, here := &t.m.mind.dice, blockAt(t.b.Pos)
		for range placeTries {
			at := geom.BlockPos{
				X: here.X + d.below(2*drownedFindsSea) - drownedFindsSea, Y: here.Y + d.below(drownedSeaDown+drownedSeaUp+1) - drownedSeaDown,
				Z: here.Z + d.below(2*drownedFindsSea) - drownedFindsSea,
			}
			if t.w.wet(at) {
				return t.mayLook() && t.leave(middle(at), 1)
			}
		}
		return false
	}, stay: walking, end: halts}
}

// drownedSurfaces takes them ashore by night, and up in deep water.
func drownedSurfaces(rank int8) goal {
	return goal{name: "drowned_swim_up", rank: rank, uses: walks, begin: func(t *thought) bool {
		if t.m.fluids.Water <= 0 || !drownedDares(t) || !t.mayLook() {
			return false
		}
		d, here := &t.m.mind.dice, blockAt(t.b.Pos)
		tries := d.below(drownedLookOdds) == 0
		if top := t.w.paths.Surface(here); top.Y <= here.Y+1 {
			if !tries {
				return false
			}
			at, ok := shoreFind(t, drownedLooksFar, -1, 3, shoreDry)
			return ok && t.leave(middle(at), 1)
		}
		at := geom.BlockPos{X: here.X + d.spread(drownedClimbs), Y: here.Y + 1 + d.below(drownedMost), Z: here.Z + d.spread(drownedClimbs)}
		if at.Y >= here.Y+drownedLeast && t.w.wet(at) {
			return t.walk(middle(at), 1, 1) || t.walking()
		}
		return tries && shoreDry(t.w, at) && t.drownedLands(at)
	}, stay: walking, end: halts}
}

// drownedLands takes a drowned from below to a place on land, through the water next to it.
func (t *thought) drownedLands(at geom.BlockPos) bool {
	here := blockAt(t.b.Pos)
	by := geom.BlockPos{X: at.X, Y: t.w.paths.Surface(here).Y, Z: at.Z}
	for (by.X != here.X || by.Z != here.Z) && t.w.paths.Kind(by) != path.Water {
		by.X, by.Z = by.X-min(max(by.X-here.X, -1), 1), by.Z-min(max(by.Z-here.Z, -1), 1)
	}
	if t.walk(middle(by), 1, 0); !t.looked || !t.walking() {
		return false
	}
	m := &t.m.mind
	if end := m.way[len(m.way)-1]; end.X == by.X && end.Z == by.Z && end.Y >= by.Y-1 {
		m.way = append(m.way, at)
	}
	return true
}
