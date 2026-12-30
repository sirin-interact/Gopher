package entities

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Rabbit is what only rabbits have. Its coat is a part of the saved form.
type Rabbit struct {
	Fed int32 // ticks until it eats another carrot

	killer bool
	pause  int32 // ticks until the next hop
	crop   geom.BlockPos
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
	rabbitSafe   = 2 // damage of a fall that it does not feel
	rabbitCrops  = 16
	rabbitSated  = 40
	rabbitOdd    = 0.05 // share of the children that look like none of their parents
	rabbitSplash = 0.2  // share of the white ones that are splotched
)

// Estimates.
const (
	rabbitFlees  = 2.2
	rabbitWalks  = 0.6
	rabbitEats   = 0.7
	rabbitHunts  = 1.4
	rabbitSwims  = 1.5
	rabbitRest   = 10  // ticks between two hops
	rabbitHaste  = 1   // the same on the run
	rabbitLow    = 0.3 // speed upwards of a hop over flat ground
	rabbitFar    = 0.4 // speed forwards at a pace of 1
	rabbitGlide  = 5.4 // blocks that a hop gets on for each point of its speed
	rabbitBends  = 5   // places of its way that one hop may take at once
	rabbitAside  = 0.3 // blocks that those may be off a straight line
	rabbitDepth  = 3   // blocks up and down in which it sees carrots
	rabbitCloser = 1.5
)

var rabbitEvil = out.Modifier{Key: "minecraft:evil", Amount: 5, Op: addValue}

func rabbitKind(f *farmFinds) *species {
	k := animal("rabbit", rabbitFlees, 1, 1, "minecraft:rabbit_food")
	k.nature = func() nature { return &Rabbit{} }
	k.goals = []goal{
		staysAfloat(0), panics(1, rabbitFlees), breeds(2, 0.8), tempted(3, 1), heels(4, 1),
		shunsPlayers(4, 8, rabbitFlees, rabbitFlees, func(t *thought, _ *Player) bool { return rabbitShy(t) }),
		farmRarely(10, onlyWhen(rabbitShy, shuns(4, "Wolf", 10, rabbitFlees, rabbitFlees))),
		farmRarely(10, onlyWhen(rabbitShy, shuns(4, "Monster", 4, rabbitFlees, rabbitFlees))),
		onlyWhen(rabbitWild, leapsAt(4, 0.4)), fights(4, rabbitHunts, rabbitWild), rabbitEatsCarrots(5, f), stroll(6, rabbitWalks), watches(7, 6), glances(8),
	}
	k.hunts = []goal{
		onlyWhen(rabbitWild, strikesBack(1, false)), onlyWhen(rabbitWild, huntsPlayers(2, nil)), onlyWhen(rabbitWild, hunts(3, "Wolf", nil)),
	}
	k.act, k.light, k.hit = rabbitHops, true, rabbitBites
	k.spawns, k.born, k.bears = onBlocks("minecraft:rabbits_spawnable_on"), rabbitBorn, rabbitBears
	k.wards, k.sound = rabbitWards, rabbitSound
	return k
}

func rabbitWild(t *thought) bool { return t.m.Nature.(*Rabbit).killer }

func rabbitShy(t *thought) bool { return !rabbitWild(t) }

func (x *Rabbit) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Fed = number(c, "MoreCarrotTicks", 0)
}

func (x *Rabbit) save(_ *Entities, c *nbt.Compound) { note(c, "MoreCarrotTicks", x.Fed, x.Fed == 0) }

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

func rabbitBorn(s *Entities, e *entity.Entity, _ *Mob, b *birth) { s.farmFollows(e, b) }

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

// rabbitHops takes a rabbit where it wants to go in hops.
func rabbitHops(t *thought) {
	x, m, b := t.m.Nature.(*Rabbit), &t.m.mind, t.b
	if x.Fed > 0 {
		x.Fed = max(x.Fed-m.dice.below(3), 0)
	}
	if t.m.fluids.Water > 0 {
		m.want.pace = max(m.want.pace, rabbitSwims)
	}
	if !b.OnGround || t.m.fluids.Water > 0 || t.m.fluids.Lava > 0 || t.e.Vehicle != 0 {
		return
	}
	w := &m.want
	w.hopping = false
	if x.pause > 0 {
		x.pause--
		w.on = false
		return
	}
	d := geom.Vec3{X: w.to.X - b.Pos.X, Y: w.to.Y - b.Pos.Y, Z: w.to.Z - b.Pos.Z}
	n := math.Hypot(d.X, d.Z)
	if !w.on || n < tiny {
		return
	}
	if x.pause = rabbitRest; w.pace >= rabbitHunts {
		x.pause = rabbitHaste
	}
	if !t.blocked(d) {
		w.on = false
		b.Rot.Yaw = yawTo(d)
		speed := min(rabbitFar*w.pace, t.rabbitRoom(d)/rabbitGlide) / n
		b.Vel = geom.Vec3{X: d.X * speed, Y: rabbitLow, Z: d.Z * speed}
	}
	t.plan(deed{do: rabbitJumps})
}

// rabbitRoom returns how many blocks the way of a rabbit goes on in the direction of d, which leads to its next place.
func (t *thought) rabbitRoom(d geom.Vec3) float64 {
	m, inset, n := &t.m.mind, t.inset(), math.Hypot(d.X, d.Z)
	far := n
	for i := m.at + 1; i < len(m.way) && i < m.at+rabbitBends && m.way[i].Y == m.way[m.at].Y; i++ {
		x, z := float64(m.way[i].X)+inset-t.b.Pos.X, float64(m.way[i].Z)+inset-t.b.Pos.Z
		if math.Abs(x*d.Z-z*d.X)/n > rabbitAside {
			break
		}
		far = max(far, (x*d.X+z*d.Z)/n)
	}
	return far
}

func rabbitJumps(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.emit(e, "JUMP")
	s.play(e, "minecraft:entity.rabbit.jump", 0.1, s.voice()*0.8, true)
}

// --- carrots ------------------------------------------------------------------------------------------------------------

// rabbitEatsCarrots makes a rabbit nibble at ripe carrots.
func rabbitEatsCarrots(rank int8, f *farmFinds) goal {
	const every = 100
	there := func(t *thought) bool {
		return between(middle(t.m.Nature.(*Rabbit).crop), t.b.Pos) < rabbitCloser*rabbitCloser
	}
	return farmRarely(every, goal{name: "rabbit_raid_garden", rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		x := t.m.Nature.(*Rabbit)
		if x.killer || x.Fed > 0 || t.w.s.env.Rules.Rule(t.w.room.Level, "minecraft:mob_griefing") == 0 {
			return false
		}
		at, ok := t.seek(rabbitCrops, rabbitDepth, f.carrots)
		x.crop = at
		return ok && (there(t) || t.mayLook() && t.leave(middle(at), rabbitEats))
	}, stay: func(t *thought) bool {
		x := t.m.Nature.(*Rabbit)
		now, _ := t.w.room.Blocks.Get(x.crop)
		return x.Fed <= 0 && isOne(f.carrots, now) && (t.walking() || there(t))
	}, run: func(t *thought) {
		at := middle(t.m.Nature.(*Rabbit).crop)
		t.lookAt(at, headTurn)
		if there(t) {
			t.plan(deed{do: rabbitNibbles, at: at})
		}
	}, end: halts})
}

// rabbitNibbles takes one stage of the growth of a carrot.
func rabbitNibbles(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r, at := s.roomOf(e), blockAt(d.at)
	m.Nature.(*Rabbit).Fed = rabbitSated
	was, _ := r.Blocks.Get(at)
	if left, ok := s.data.BlockOf(was).With(was, "age", "6"); ok {
		s.change(e, at, left)
	}
}

// --- fights -------------------------------------------------------------------------------------------------------------

func rabbitBites(s *Entities, e *entity.Entity, _ *Mob, _ *entity.Entity) {
	s.play(e, "minecraft:entity.rabbit.attack", 1, s.voice(), true)
}

func rabbitWards(s *Entities, _ *entity.Entity, _ *Mob, h *Hit) bool {
	return s.farmFalls(h, rabbitSafe)
}

func rabbitSound(_ *Mob, sound string) (name key.Key, volume, pitch float32) {
	switch sound {
	case "ambient":
		return "minecraft:entity.rabbit.ambient", 0.25, 1
	case "hurt", "death":
		return key.Key("minecraft:entity.rabbit." + sound), 0.5, 1
	}
	return "", 0, 0
}
