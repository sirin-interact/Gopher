package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	drownedMounted   = 0.5  // of those with a trident that appear by themselves
	drownedChickens  = 0.05 // babies that ride a chicken nearby, and as many of the others a new one
	drownedInRivers  = 15   // one of so many places in a river is good for them
	drownedElsewhere = 40
	drownedHighest   = 58 // they appear below, outside of rivers

	drownedThrowRest = 30   // ticks between two tridents
	drownedReach     = 20.0 // blocks that they throw a trident
	drownedTrident   = 8    // damage
	drownedLoud      = 0.9

	drownedCruise    = 0.5
	drownedSinks     = 0.01 // blocks per tick, more in each
	drownedLooksFar  = 12   // blocks to each side in which it looks for water or land
	drownedLookOdds  = 40
	drownedNearMount = 5.0 // blocks to a chicken that it takes
)

const drownedRiver key.Key = "minecraft:more_frequent_drowned_spawns" // a tag of biomes

// drownedLife is what only drowned have.
type drownedLife struct {
	rides key.Key // what it gets to sit on, "" for nothing
	swims bool    // it shows that it swims
	shoreStroke
}

func newDrowned(x *shoreline) *species {
	land := func(t *thought, o *entity.Entity, _ *Mob) bool {
		return drownedMay(t, o) && (fierce(t) || !t.w.s.Types.Info(o.Type).Is("AbstractVillager"))
	}
	k := monster("drowned", []goal{
		strikesBack(1, true), drownedChecks(drownedHuntsPlayers(2)), drownedChecks(huntsAny(3, 5, &x.folk, land)), hunts(3, "Axolotl", nil),
		drownedChecks(huntsAny(5, 10, &x.turtles, func(t *thought, o *entity.Entity, m *Mob) bool {
			return m.Baby() && !t.w.wet(blockAt(o.Body.Pos)) && drownedMay(t, o)
		})),
	}, []goal{drownedThrows(2), fights(3, 1, nil), drownedSeeksWater(5), drownedSurfaces(6), stroll(7, 1)})
	k.gills, k.burns, k.loud, k.act = true, true, drownedLoud, drownedLives
	k.costs[path.Water], k.costs[path.NearWater] = 0, 0
	k.nature = func() nature { return &drownedLife{} }
	k.hooks = hooks{
		roams: wades, cruise: drownedCruise, hurry: babySpeed, spawns: drownedAppears, born: drownedBorn, sound: drownedSound,
		spares: func(_ *thought, o *entity.Entity) bool { return o.Type == x.drowned || x.lies(o) },
	}
	return k
}

func (*drownedLife) load(*Entities, *entity.Entity, *nbt.Compound) {}
func (*drownedLife) save(*Entities, *nbt.Compound)                 {}
func (*drownedLife) show(*Entities, *entity.Entity)                {}

func drownedSound(m *Mob, sound string) (key.Key, float32, float32) {
	volume := float32(drownedLoud)
	switch sound {
	case "step":
		volume = shoreSoftly
	case "ambient", "hurt", "death":
		if m.fluids.Water > 0 {
			sound += "_water"
		}
	case "splash", "eat":
		return "", 0, 0
	}
	return key.Key("minecraft:entity.drowned." + sound), volume, 1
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
	if m.Baby() {
		if b.why != Called && b.why != Jockey {
			x.rides = "minecraft:chicken"
		}
		return
	}
	if b.why == Naturally && s.isItem(m.Gear[MainHand], trident) && !s.data.Tagged(biomes, drownedRiver, b.biome) && s.rand.Float64() < drownedMounted {
		x.rides = "minecraft:zombie_nautilus"
	}
}

// drownedMounts gives a new one something to ride on.
func drownedMounts(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r, kind := s.roomOf(e), s.Types.ID(d.name)
	if kind == registry.None || e.Vehicle != 0 || !s.isMob(kind) {
		return
	}
	if m.Baby() {
		if s.rand.Float64() < drownedChickens {
			var mount *entity.Entity
			r.ents.InBox(entity.Grow(e.Body.Box(), drownedNearMount, 3, drownedNearMount), func(o *entity.Entity) bool {
				if x, ok := o.Logic.(*Mob); ok && o.Type == kind && !x.Baby() && !x.Dead() && len(o.Riders) == 0 && o.Vehicle == 0 {
					mount = o
				}
				return mount == nil
			})
			if mount != nil {
				drownedSits(s, e, mount)
			}
			return
		}
		if s.rand.Float64() >= drownedChickens {
			return
		}
	}
	mount := s.newMob(kind, e.Body.Pos)
	s.finish(mount, r.Level, Jockey)
	s.SetGrowth(mount, 0)
	if s.appear(mount, r.Level, Jockey) && s.still(r, e, m) && s.in(r, mount) {
		drownedSits(s, e, mount)
	}
}

func drownedSits(s *Entities, e, mount *entity.Entity) {
	if x, ok := mount.Logic.(*Mob).Nature.(*Chicken); ok {
		x.Ridden = true
	}
	s.Seat(e, mount)
}

// --- whom they hunt -----------------------------------------------------------------------------------------------------

// drownedDares reports whether it is dark enough for a drowned to leave the water.
func drownedDares(t *thought) bool {
	sky := t.w.s.env.Sky
	return t.w.room.darkness >= sunset || sky != nil && sky.Thundering(t.w.room.Level)
}

// drownedMay reports whether a drowned attacks somebody on its own account.
func drownedMay(t *thought, o *entity.Entity) bool {
	if drownedDares(t) {
		return true
	}
	_, rows := entityLogic[*Boat](t.w.room.ents.ByID(o.Vehicle))
	return !rows && !t.holds(trident) && t.w.wet(blockAt(o.Body.Pos))
}

// drownedChecks ends a hunt when the victim gets out of the water by day.
func drownedChecks(g goal) goal {
	usual := g.stay
	g.stay = func(t *thought) bool {
		o := t.prey()
		return o != nil && drownedMay(t, o) && usual(t)
	}
	return g
}

func drownedHuntsPlayers(rank int8) goal {
	fits := func(t *thought, p *Player) bool { return drownedMay(t, p.Entity) && t.sees(p.Entity) }
	return goal{name: "nearest_attackable", rank: rank, uses: aims, begin: func(t *thought) bool { return t.picksPlayer(t.sight(), nil, fits) }, stay: keeps, end: gives}
}

// drownedThrows makes one with a trident throw it again and again. It never loses it.
func drownedThrows(rank int8) goal {
	armed := func(t *thought) bool { return t.prey() != nil && t.holds(trident) }
	return goal{name: "drowned_trident_attack", rank: rank, uses: walks | looks, each: true, begin: func(t *thought) bool {
		if !armed(t) {
			return false
		}
		t.m.mind.retry = 0
		t.plan(deed{do: threatens, n: 1})
		return true
	}, stay: armed, run: func(t *thought) {
		m, o := &t.m.mind, t.prey()
		if m.rest > 0 {
			m.rest--
		}
		if o == nil {
			return
		}
		t.lookAtEntity(o, 30)
		if between(o.Body.Pos, t.b.Pos) > drownedReach*drownedReach || !t.sees(o) {
			if !t.odd() {
				t.chase(o, 1, 0)
			}
			return
		}
		t.halt()
		if m.rest == 0 {
			m.rest = drownedThrowRest
			t.plan(deed{do: drownedHurls, other: o.ID})
		}
	}, end: standsDown}
}

func drownedHurls(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	if !alive(o) || !s.isItem(m.Gear[MainHand], trident) {
		return
	}
	at, way := s.sights(e, m, o)
	shot := s.Shoot(s.Level(e), Shot{
		Kind: s.Types.ID(trident), By: e, Item: m.Gear[MainHand], Weapon: m.Gear[MainHand], At: at, Way: way, Force: 1.6,
		Spread: float32(14 - 4*s.env.Rules.Difficulty(s.Level(e))), Damage: drownedTrident, Pickup: Nobody,
	})
	if shot != nil {
		s.play(e, "minecraft:entity.drowned.shoot", 1, 1/(s.rand.Float32()*0.4+0.8), true)
	}
}

// --- in and out of the water --------------------------------------------------------------------------------------------

func drownedLives(t *thought) {
	x := t.m.Nature.(*drownedLife)
	if x.rides != "" {
		t.plan(deed{do: drownedMounts, name: x.rides})
		x.rides = ""
	}
	hunts := t.prey() != nil
	if t.free() && !t.b.OnGround && !hunts && !t.walking() && !drownedDares(t) {
		t.b.Vel.Y -= drownedSinks
	}
	if swims := t.free() && !t.b.OnGround && t.walking() && (hunts || t.b.Vel.Y > 0); swims != x.swims {
		x.swims = swims
		t.plan(deed{do: drownedStretches})
	}
	x.goes(t)
}

func drownedStretches(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	swims, pose := m.Nature.(*drownedLife).swims, s.known.standing
	if swims {
		pose = s.known.swimming
	}
	e.SetFlag(s.known.flags, flagSwimming, swims)
	s.poses(e, e.Logic.(*Mob), pose)
}

// drownedSeeksWater takes them back into the water by day.
func drownedSeeksWater(rank int8) goal {
	return goal{name: "drowned_go_to_water", rank: rank, uses: walks, begin: func(t *thought) bool {
		if t.m.fluids.Water > 0 || t.m.mind.dice.below(drownedLookOdds) != 0 || drownedDares(t) || !t.mayLook() {
			return false
		}
		at, ok := shoreFind(t, drownedLooksFar, -4, 2, func(w *worker, at geom.BlockPos) bool { return w.wet(at) })
		return ok && t.leave(middle(at), 1)
	}, stay: walking, end: halts}
}

// drownedSurfaces takes them up and ashore by night.
func drownedSurfaces(rank int8) goal {
	return goal{name: "drowned_swim_up", rank: rank, uses: walks, begin: func(t *thought) bool {
		if t.m.fluids.Water <= 0 || t.m.mind.dice.below(drownedLookOdds) != 0 || !drownedDares(t) || !t.mayLook() {
			return false
		}
		here := blockAt(t.b.Pos)
		if top := t.w.paths.Surface(here); top.Y > here.Y+1 {
			return t.leave(middle(top), 1)
		}
		at, ok := shoreFind(t, drownedLooksFar, -1, 3, shoreDry)
		return ok && t.leave(middle(at), 1)
	}, stay: walking, end: halts}
}
