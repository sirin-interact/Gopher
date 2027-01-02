package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Sniffer is what only sniffers have.
type Sniffer struct {
	state snifferState
	left  int32 // ticks of the state
	wait  int32 // ticks until it may search again
	walks bool  // it wants to go for a walk
	found bool  // it has dug something out
	place Spot  // where it digs
	dug   []Spot
}

type snifferState uint8

const (
	snifferIdles snifferState = iota
	snifferHappy
	snifferScents
	snifferSniffs
	snifferLooksFor
	snifferDigs
	snifferRises
)

const (
	snifferChildhood = 48000 // ticks
	snifferPause     = 9600  // ticks from the end of one digging to the next search
	snifferKnows     = 20    // places where it has dug
	snifferReach     = 2.25  // blocks from its middle to its nose
	snifferLoot      = "minecraft:gameplay/sniffer_digging"
	snifferCooldown  = "minecraft:sniff_cooldown"
	snifferExplored  = "minecraft:sniffer_explored_positions"

	snifferScenting = 41  // ticks, and at most 40 more
	snifferSniffing = 40  // ticks, and at most as many again
	snifferSeed     = 120 // ticks of digging until it finds something
	snifferBuried   = 40  // ticks that it digs on, and at most 20 more
	snifferRising   = 41
	snifferJoy      = 40   // and at most 60 more
	snifferPace     = 1.25 // on its way to a place
	snifferSide     = 10
	snifferSated    = 3.5 // blocks from the food at which it stops

	// What it chooses between when it has nothing to do, and how often. On a walk it does not think of another one.
	snifferWalks  = 6
	snifferSmells = 6
	snifferRests  = 11
	snifferPauses = 8 // ticks of a rest, and at most 15 more
)

// Estimates.
const (
	snifferMoods = 56 // half ticks until it begins a search that it may begin, on average
	snifferUp    = 4
	snifferSpots = 10 // places that one look tries
)

func snifferKind() *species {
	k := animal("sniffer", 2, 1.25, 1.25, "minecraft:sniffer_food")
	k.nature = func() nature { return &Sniffer{} }
	k.brained(0, false, snifferSated, 2)
	k.rejoins = 0
	k.goals = slices.DeleteFunc(k.goals, func(g goal) bool { return g.name == "follow_parent" || g.name == "water_avoiding_random_stroll" })
	k.goals = append(k.goals, snifferSearches(4), snifferStrolls(5), gazes(7, gaze{player: 0.5}))
	k.costs[path.Water], k.costs[path.OnSnow] = -1, -1
	k.act, k.lays, k.bears, k.sound, k.smacks = snifferWaits, snifferLays, snifferBears, snifferSound, true
	return k
}

func (x *Sniffer) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.wait = number(farmMemory(c, snifferCooldown), "ttl", 0)
	list, _ := farmMemory(c, snifferExplored).List("value")
	x.dug = nil
	for saved := range compounds(list) {
		if at, ok := readSpot(saved); ok && len(x.dug) < snifferKnows {
			x.dug = append(x.dug, at)
		}
	}
}

func (x *Sniffer) save(_ *Entities, c *nbt.Compound) {
	wait := x.wait
	if x.found { // or it would dig again at once when it comes back
		wait = snifferPause
	}
	if wait > 0 {
		farmRemembers(c, snifferCooldown, nbt.NewCompound().Put("value", nbt.NewCompound()).Put("ttl", int64(wait)))
	} else {
		farmRemembers(c, snifferCooldown, nil)
	}
	list := nbt.NewList(nbt.CompoundKind)
	before, _ := farmMemory(c, snifferExplored).List("value")
	for old := range compounds(before) {
		if _, ok := readSpot(old); !ok {
			list.Append(old)
		}
	}
	for _, at := range x.dug {
		list.Append(at.save())
	}
	if list.Len() == 0 {
		farmRemembers(c, snifferExplored, nil)
		return
	}
	farmRemembers(c, snifferExplored, nbt.NewCompound().Put("value", list))
}

func (x *Sniffer) rereads(_ *Entities, fresh nature) {
	f := fresh.(*Sniffer)
	if x.dug = f.dug; !x.found { // while it has, files say how long it waits afterwards
		x.wait = f.wait
	}
}

func (x *Sniffer) show(s *Entities, e *entity.Entity) {
	s.mark(e, "Sniffer", "DATA_STATE", uint8(x.state))
}

// snifferWaits lets a sniffer choose between a walk, a smell of the air and a rest, again and again.
func snifferWaits(t *thought) {
	x, m := t.m.Nature.(*Sniffer), &t.m.mind
	x.wait = max(x.wait-1, 0)
	busy := m.brain.fears > 0
	for i := range t.m.kind.goals {
		if m.goals>>i&1 != 0 {
			switch t.m.kind.goals[i].name {
			case "panic", "tempt", "breed":
				busy = true
			}
		}
	}
	if x.state == snifferScents {
		if x.left--; busy || x.left <= 0 {
			x.turns(t, snifferIdles, 0)
			m.brain.muses = 1
		}
		return
	}
	if busy || x.state != snifferIdles || m.brain.muses > 0 {
		return
	}
	first := int32(0)
	if t.walking() {
		first = snifferWalks
	}
	switch n := first + m.dice.below(snifferWalks+snifferSmells+snifferRests-first); {
	case n < snifferWalks:
		x.walks, m.brain.muses = true, 2
	case n < snifferWalks+snifferSmells:
		x.turns(t, snifferScents, snifferScenting+m.dice.below(41))
	default:
		m.brain.muses = snifferPauses + m.dice.below(16)
	}
}

func snifferStrolls(rank int8) goal {
	return goal{name: "water_avoiding_random_stroll", rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.m.Nature.(*Sniffer)
		wants := x.walks
		x.walks = false
		return wants && t.w.room.leadOf(t.e) == nil && t.saunters(1)
	}, stay: walking, end: halts}
}

// --- children -----------------------------------------------------------------------------------------------------------

// snifferLays drops an egg in place of a child.
func snifferLays(s *Entities, a *entity.Entity) {
	s.play(a, "minecraft:block.sniffer_egg.plop", 1, (s.rand.Float32()-s.rand.Float32())*0.2+0.5, true)
	if egg := s.one("minecraft:sniffer_egg"); egg.Count > 0 {
		s.shed(a, s.Level(a), s.mouth(a), s.hopping(), egg)
	}
}

func snifferBears(s *Entities, child, _, _ *entity.Entity) { s.SetGrowth(child, -snifferChildhood) }

func snifferSound(_ *Mob, sound string) (name key.Key, volume, pitch float32) {
	if sound == "ambient" {
		sound = "idle"
	}
	return key.Key("minecraft:entity.sniffer." + sound), 1, 1
}

// --- searches -----------------------------------------------------------------------------------------------------------

// snifferSearches lets a sniffer sniff at the ground, look for a place and dig for old seeds.
func snifferSearches(rank int8) goal {
	return goal{rank: rank, uses: walks | looks | jumps, each: true, begin: func(t *thought) bool {
		x := t.m.Nature.(*Sniffer)
		if d := &t.m.mind.dice; x.wait <= 0 && x.state == snifferIdles && !t.m.Baby() && t.b.OnGround && t.snifferMay() && d.below(snifferMoods) == 0 {
			t.halt()
			x.turns(t, snifferSniffs, snifferSniffing+d.below(snifferSniffing+1))
			return true
		}
		return false
	}, stay: func(t *thought) bool { return t.m.Nature.(*Sniffer).state != snifferIdles && t.snifferMay() }, run: func(t *thought) {
		t.snifferGoesOn(t.m.Nature.(*Sniffer))
	}, end: func(t *thought) {
		x := t.m.Nature.(*Sniffer)
		x.rises()
		t.halt()
		if x.state != snifferIdles {
			x.turns(t, snifferIdles, 0)
		}
	}}
}

// rises lets the time to the next search begin, once it has found something.
func (x *Sniffer) rises() {
	if x.found {
		x.found, x.wait = false, snifferPause
	}
}

// snifferMay reports whether nothing keeps a sniffer from its search.
func (t *thought) snifferMay() bool {
	return t.m.fluids.Water <= 0 && t.w.room.leads[t.e.ID] == nil && t.e.Vehicle == 0 && len(t.e.Riders) == 0
}

func (x *Sniffer) turns(t *thought, to snifferState, ticks int32) {
	x.state, x.left = to, ticks
	t.plan(deed{do: snifferTurns, n: float32(to)})
}

func (t *thought) snifferGoesOn(x *Sniffer) {
	d := &t.m.mind.dice
	x.left--
	switch x.state {
	case snifferSniffs:
		if x.left > 0 {
			return
		}
		if at, ok := t.snifferPlace(x); ok && t.mayLook() && t.walk(middle(at), snifferPace, 1) && t.walking() {
			x.place = Spot{t.e.Dim, at}
			x.turns(t, snifferLooksFor, 0)
		} else {
			x.turns(t, snifferIdles, 0)
		}
	case snifferLooksFor:
		if t.b.OnGround && !t.walking() {
			t.snifferArrives(x)
		}
	case snifferDigs:
		if x.left <= 0 && !x.found {
			x.found, x.left = true, snifferBuried+d.below(21)
			t.plan(deed{do: snifferFinds})
		} else if x.left <= 0 {
			x.rises()
			x.turns(t, snifferRises, snifferRising)
		}
	case snifferRises:
		if x.left <= 0 {
			x.turns(t, snifferHappy, snifferJoy+d.below(61))
		}
	case snifferHappy:
		if x.left <= 0 {
			x.turns(t, snifferIdles, 0)
		}
	}
}

// snifferArrives begins to dig at the place that was looked for.
func (t *thought) snifferArrives(x *Sniffer) {
	at := x.place
	if x.place = (Spot{}); at.Dim != t.e.Dim || between(middle(at.Pos), t.b.Pos) >= snifferReach*snifferReach || !t.snifferDiggable(at.Pos) {
		x.turns(t, snifferIdles, 0)
		return
	}
	x.remembers(at)
	x.turns(t, snifferDigs, snifferSeed)
}

// remembers notes a place where it has dug, and forgets the oldest one when there are too many.
func (x *Sniffer) remembers(at Spot) {
	if len(x.dug) >= snifferKnows {
		x.dug = slices.Delete(x.dug, 0, 1)
	}
	x.dug = append(x.dug, at)
}

// snifferPlace picks a place around where it has not dug yet.
func (t *thought) snifferPlace(x *Sniffer) (geom.BlockPos, bool) {
	d, here := &t.m.mind.dice, blockAt(t.b.Pos)
	for range snifferSpots {
		p := t.w.paths.Ground(geom.BlockPos{X: here.X + d.spread(snifferSide), Y: here.Y + d.spread(snifferUp), Z: here.Z + d.spread(snifferSide)}, 2*snifferUp)
		if t.snifferDiggable(p) && !slices.Contains(x.dug, Spot{t.e.Dim, p}) && t.w.space.Free(t.b.Size.At(middle(p)), entity.Stance{}) {
			return p, true
		}
	}
	return here, false
}

// snifferDiggable reports whether there may be seeds in the ground below a place.
func (t *thought) snifferDiggable(p geom.BlockPos) bool {
	return t.w.paths.Stands(p) && t.w.stands(p, "minecraft:sniffer_diggable_block")
}

// snifferTurns shows a state. While a sniffer looks for a place and digs, the clients make its sounds.
func snifferTurns(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	m.Nature.show(s, e)
	says := func(sound key.Key, pitch float32) { s.play(e, "minecraft:entity.sniffer."+sound, 1, pitch, true) }
	switch snifferState(d.n) {
	case snifferScents:
		pitch := float32(1)
		if m.Baby() {
			pitch = 1.3
		}
		says("scenting", pitch)
	case snifferSniffs:
		says("sniffing", 1)
	case snifferDigs:
		s.mark(e, "Sniffer", "DATA_DROP_SEED_AT_TICK", e.Age+snifferSeed)
		s.emit(e, "SNIFFER_DIGGING_SOUND")
		s.noise(e, noise.Action)
	case snifferRises:
		says("digging_stop", 1)
	case snifferHappy:
		says("happy", 1)
	}
}

// snifferFinds drops what was in the ground at the nose of a sniffer.
func snifferFinds(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	look := geom.Rot{Yaw: e.Body.Rot.Yaw}.Direction()
	at := plus(e.Body.Pos, geom.Vec3{X: look.X * snifferReach, Y: 0.2, Z: look.Z * snifferReach})
	for _, st := range s.roll(e, snifferLoot, Occasion{}) {
		s.shed(e, s.Level(e), at, s.hopping(), st)
	}
	s.play(e, "minecraft:entity.sniffer.drop_seed", 1, 1, true)
}
