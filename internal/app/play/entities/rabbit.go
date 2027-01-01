package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Rabbit is what only rabbits have. Its coat is a part of the saved form.
type Rabbit struct {
	Fed int32 // ticks until it eats another carrot

	killer  bool
	flies   bool
	pause   int32 // ticks until the next hop
	at      geom.Vec3
	springs bool  // at somebody at that place
	raid    int32 // ticks until it looks for carrots and one more, or 0 before it has thought of that
}

// Coats of rabbits, as the files number them.
const (
	rabbitBrown int32 = iota
	rabbitWhite
	rabbitBlack
	rabbitSplotched
	rabbitGold
	rabbitSalt

	rabbitKiller int32 = 99
)

const (
	rabbitCoat   = "RabbitType"
	rabbitArmor  = 8 // of a killer
	rabbitCrops  = 16
	rabbitSated  = 40
	rabbitRaids  = 200  // ticks between two looks for carrots at least, and at most twice as many
	rabbitNear   = 1.0  // blocks to the middle of the carrots that it nibbles at
	rabbitOdd    = 0.05 // share of the children that look like none of their parents
	rabbitSplash = 0.2  // share of the white ones that are splotched
)

const (
	rabbitFlees   = 2.2
	rabbitWalks   = 0.6
	rabbitWatches = 10.0 // blocks to a player at whom it looks
	rabbitEats    = 0.7
	rabbitHunts   = 1.4

	rabbitRest       = 10  // ticks on the ground before a hop
	rabbitHaste      = 1   // the same on the run
	rabbitHasteNew   = 3   // and in the versions with the steeper hops
	rabbitLow        = 0.2 // speed upwards of a hop at a stroll
	rabbitHigh       = 0.3 // and at any other pace
	rabbitClimbs     = 0.5 // and onto a step
	rabbitSprings    = 4.0 // blocks to its prey at which a killer springs at it
	rabbitPush       = 0.1 // speed that a hop adds to the step, for one that is slower than that
	rabbitSteep      = 1.5 // of that, how much goes up for each part that goes forwards
	rabbitSteepYoung = 0.5
	rabbitSteepens   = 775 // protocol from which on hops are steep
)

// Estimates.
const (
	rabbitSwims = 1.5
	rabbitDepth = 3   // blocks up and down in which it sees carrots
	rabbitStep  = 0.5 // blocks that it goes up without a higher hop
)

var rabbitEvil = out.Modifier{Key: "minecraft:evil", Amount: 5, Op: addValue}

func rabbitKind(f *farmFinds) *species {
	k := animal("rabbit", rabbitFlees, 1, 1, "minecraft:rabbit_food")
	k.nature = func() nature { return &Rabbit{} }
	k.goals = []goal{
		staysAfloat(0), panics(1, rabbitFlees), breeds(2, 0.8), tempted(3, 1),
		shunsPlayers(4, 8, rabbitFlees, rabbitFlees, func(t *thought, _ *Player) bool { return rabbitShy(t) }),
		farmRarely(10, onlyWhen(rabbitShy, shuns(4, "Wolf", 10, rabbitFlees, rabbitFlees))),
		farmRarely(10, onlyWhen(rabbitShy, shuns(4, "Monster", 4, rabbitFlees, rabbitFlees))),
		onlyWhen(rabbitWild, leapsAt(4, 0.4)), fightsOn(4, rabbitHunts, rabbitWild), rabbitEatsCarrots(5, f), stroll(6, rabbitWalks), watches(7, rabbitWatches),
	}
	k.hunts = []goal{
		onlyWhen(rabbitWild, strikesBack(1, false)), onlyWhen(rabbitWild, huntsPlayers(2, nil)), onlyWhen(rabbitWild, hunts(3, "Wolf", nil)),
	}
	k.act, k.light, k.hit = rabbitHops, true, rabbitBites
	k.spawns, k.born, k.bears = onBlocks("minecraft:rabbits_spawnable_on"), rabbitBorn, rabbitBears
	k.sound = rabbitSound
	return k
}

func rabbitWild(t *thought) bool { return t.m.Nature.(*Rabbit).killer }

func rabbitShy(t *thought) bool { return !rabbitWild(t) }

func (x *Rabbit) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Fed = number(c, "MoreCarrotTicks", 0)
}

func (x *Rabbit) save(_ *Entities, c *nbt.Compound) { note(c, "MoreCarrotTicks", x.Fed, x.Fed == 0) }

func (x *Rabbit) rereads(_ *Entities, fresh nature) { x.Fed = fresh.(*Rabbit).Fed }

func (x *Rabbit) show(s *Entities, e *entity.Entity) {
	coat, _ := e.Extra.Int32(rabbitCoat)
	if x.killer = coat == rabbitKiller; x.killer {
		m := e.Logic.(*Mob)
		m.SetBase(s.known.armor, rabbitArmor)
		m.Modify(s.known.attackDamage, rabbitEvil, false)
		if e.Meta[s.known.customName] == nil {
			name := translate("entity.minecraft.killer_bunny")
			e.Replace(s.known.customName, &name)
		}
	}
}

// --- coats --------------------------------------------------------------------------------------------------------------

func rabbitBorn(s *Entities, e *entity.Entity, _ *Mob, b *birth) { s.farmGroup(e, b, 1, 1) }

func rabbitBears(s *Entities, child, a, b *entity.Entity) {
	from := a
	if s.rand.IntN(2) == 0 {
		from = b
	}
	coat, _ := from.Extra.Int32(rabbitCoat)
	if s.rand.Float64() < rabbitOdd {
		coat = s.rabbitCoatOf(s.roomOf(a).Biome(blockAt(a.Body.Pos)))
	}
	child.Extra.Put(rabbitCoat, coat)
}

// rabbitCoatOf picks a coat that belongs to a biome.
func (s *Entities) rabbitCoatOf(biome registry.ID) int32 {
	n := s.rand.Float64()
	switch {
	case s.data.Tagged(biomes, "minecraft:spawns_white_rabbits", biome):
		if n < rabbitSplash {
			return rabbitSplotched
		}
		return rabbitWhite
	case s.data.Tagged(biomes, "minecraft:spawns_gold_rabbits", biome):
		return rabbitGold
	case n < 0.5:
		return rabbitBrown
	case n < 0.9:
		return rabbitSalt
	}
	return rabbitBlack
}

// --- hops ---------------------------------------------------------------------------------------------------------------

// rabbitHops takes a rabbit where it wants to go in hops, after each of which it rests.
func rabbitHops(t *thought) {
	x, m, b := t.m.Nature.(*Rabbit), &t.m.mind, t.b
	if x.raid > 1 {
		x.raid--
	}
	if x.Fed > 0 {
		x.Fed = max(x.Fed-m.dice.below(3), 0)
	}
	if t.m.fluids.Water > 0 {
		m.want.pace = max(m.want.pace, rabbitSwims)
	}
	w, steep := &m.want, t.w.s.data.Version.Protocol >= rabbitSteepens
	if !b.OnGround || t.m.fluids.Water > 0 || t.m.fluids.Lava > 0 || t.e.Vehicle != 0 {
		if x.flies = true; x.springs && !w.on {
			w.to, w.on = x.at, true
		}
		return
	}
	x.springs, w.hopping = false, false
	if x.flies {
		if x.flies, x.pause = false, rabbitRest; w.pace >= rabbitFlees {
			if x.pause = rabbitHaste; steep {
				x.pause = rabbitHasteNew
			}
		}
	} else if x.pause > 0 {
		x.pause--
	}
	// A killer always springs at somebody close by, wherever else it is on its way to, and as fast as it was last.
	if o := t.prey(); x.killer && o != nil && x.pause <= 0 && between(o.Body.Pos, b.Pos) < rabbitSprings*rabbitSprings {
		x.springs, x.at = true, o.Body.Pos
		w.to, w.on = x.at, true
	}
	d := geom.Vec3{X: w.to.X - b.Pos.X, Y: w.to.Y - b.Pos.Y, Z: w.to.Z - b.Pos.Z}
	n := math.Hypot(d.X, d.Z)
	if x.pause > 0 || n < tiny {
		w.on = false
	}
	if !w.on {
		return
	}
	b.Rot.Yaw = yawTo(d)
	up, push, rise := rabbitLow, rabbitPush, 0.0
	if d.Y > rabbitStep || t.blocked(d) {
		up = rabbitClimbs
	} else if w.pace > rabbitWalks {
		up = rabbitHigh
	}
	if steep {
		if rise = rabbitSteep; t.m.Baby() {
			rise = rabbitSteepYoung
		}
		push /= math.Hypot(1, rise)
	}
	if w.pace > 0 && b.Vel.X*b.Vel.X+b.Vel.Z*b.Vel.Z < rabbitPush*rabbitPush {
		b.Vel.X, b.Vel.Z, up = b.Vel.X+d.X*push/n, b.Vel.Z+d.Z*push/n, up+push*rise
	}
	b.Vel.Y = up
	if t.plan(deed{do: rabbitJumps}); x.springs {
		t.plan(deed{do: rabbitCries})
	}
}

func rabbitJumps(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.emit(e, "JUMP")
	rabbitCries(s, e, nil, nil)
}

func rabbitCries(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.play(e, "minecraft:entity.rabbit.jump", 1, s.voice()*0.8, true)
}

// --- carrots ------------------------------------------------------------------------------------------------------------

// rabbitEatsCarrots sends a rabbit to ripe carrots now and then. It only nibbles when it stands in front of them at that moment, and forgets why
// it set out as soon as something else crosses its mind.
func rabbitEatsCarrots(rank int8, f *farmFinds) goal {
	return goal{name: "rabbit_raid_garden", rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		x := t.m.Nature.(*Rabbit)
		if x.raid == 0 {
			x.raid = 1 + rabbitRaids + t.m.mind.dice.below(rabbitRaids)
		}
		if x.raid > 1 || !t.b.OnGround || !t.mayLook() {
			return false
		}
		x.raid = 0
		if x.killer || x.Fed > 0 || !t.w.room.griefs {
			return false
		}
		at, ok := t.seek(rabbitCrops, rabbitDepth, f.carrots)
		if !ok {
			return false
		}
		if between(geom.Vec3{X: float64(at.X) + 0.5, Y: float64(at.Y) + 0.5, Z: float64(at.Z) + 0.5}, t.b.Pos) < rabbitNear*rabbitNear {
			t.plan(deed{do: rabbitNibbles, at: middle(at)})
			return false
		}
		return t.leave(middle(at), rabbitEats)
	}, stay: func(*thought) bool { return false }}
}

// rabbitNibbles takes one stage of the growth of a carrot.
func rabbitNibbles(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r, at := s.roomOf(e), blockAt(d.at)
	m.Nature.(*Rabbit).Fed = rabbitSated
	was, _ := r.Blocks.Get(at)
	if left, ok := s.data.BlockOf(was).With(was, "age", "6"); ok && s.change(e, at, left) {
		s.happen(r.Level, at, "PARTICLES_AND_SOUND_DESTROY_BLOCK", int32(was))
		s.noiseAt(e, noise.BlockChange, middle(at))
	}
}

// --- fights -------------------------------------------------------------------------------------------------------------

func rabbitBites(s *Entities, e *entity.Entity, _ *Mob, _ *entity.Entity) {
	s.play(e, "minecraft:entity.rabbit.attack", 1, s.voice(), true)
}

func rabbitSound(_ *Mob, sound string) (name key.Key, volume, pitch float32) {
	switch sound {
	case "ambient", "hurt", "death":
		return key.Key("minecraft:entity.rabbit." + sound), 1, 1
	}
	return "", 0, 0
}
