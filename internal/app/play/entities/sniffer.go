package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Sniffer is what only sniffers have.
type Sniffer struct {
	state snifferState
	left  int32 // ticks of the state
	wait  int32 // ticks until it may search again
	tries int32 // to find a place, that are left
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
	snifferPause     = 9600  // ticks from one find to the next search
	snifferKnows     = 20    // places where it has dug
	snifferReach     = 2.25  // blocks from its middle to its nose
	snifferLoot      = "minecraft:gameplay/sniffer_digging"
	snifferCooldown  = "minecraft:sniff_cooldown"
	snifferExplored  = "minecraft:sniffer_explored_positions"
)

// Estimates.
const (
	snifferScenting = 40 // ticks
	snifferSniffing = 40 // and at most as many again
	snifferDigging  = 180
	snifferSeed     = 120 // ticks of digging until it finds something
	snifferRising   = 40
	snifferJoy      = 40 // and at most 60 more
	snifferSide     = 16
	snifferUp       = 4
	snifferSpots    = 10 // places that one look tries
	snifferLooks    = 8  // looks for a place
	snifferEvery    = 10 // ticks between two looks
	snifferRests    = 600
	snifferPace     = 1.25 // on its way to a place
)

func snifferKind() *species {
	k := animal("sniffer", 2, 1.25, 1.25, "minecraft:sniffer_food")
	k.nature = func() nature { return &Sniffer{} }
	k.goals = []goal{
		staysAfloat(0), panics(1, 2), breeds(2, 1), tempted(3, 1.25), heels(4, 1), snifferSearches(4), stroll(5, 1), watches(6, 6), glances(7),
	}
	k.costs[path.Water] = -1
	k.act, k.begets, k.bears, k.sound = snifferWaits, snifferLays, snifferBears, snifferSound
	return k
}

func (x *Sniffer) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.wait = number(farmMemory(c, snifferCooldown), "ttl", 0)
	list, _ := farmMemory(c, snifferExplored).List("value")
	for saved := range compounds(list) {
		if at, ok := readSpot(saved); ok && len(x.dug) < snifferKnows {
			x.dug = append(x.dug, at)
		}
	}
}

func (x *Sniffer) save(_ *Entities, c *nbt.Compound) {
	if x.wait > 0 {
		farmRemembers(c, snifferCooldown, nbt.NewCompound().Put("value", nbt.NewCompound()).Put("ttl", int64(x.wait)))
	} else {
		farmRemembers(c, snifferCooldown, nil)
	}
	if len(x.dug) == 0 {
		return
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
	farmRemembers(c, snifferExplored, nbt.NewCompound().Put("value", list))
}

func (x *Sniffer) show(s *Entities, e *entity.Entity) {
	s.mark(e, "Sniffer", "DATA_STATE", uint8(x.state))
}

func snifferWaits(t *thought) {
	x := t.m.Nature.(*Sniffer)
	x.wait = max(x.wait-1, 0)
}

// --- children -----------------------------------------------------------------------------------------------------------

// snifferLays drops an egg in place of a child.
func snifferLays(s *Entities, a, _ *entity.Entity) registry.ID {
	s.play(a, "minecraft:block.sniffer_egg.plop", 1, (s.rand.Float32()-s.rand.Float32())*0.2+0.5, true)
	if egg := s.one("minecraft:sniffer_egg"); egg.Count > 0 {
		s.shed(a, s.Level(a), s.mouth(a), s.hopping(), egg)
	}
	return registry.None
}

func snifferBears(s *Entities, child, _, _ *entity.Entity) { s.SetGrowth(child, -snifferChildhood) }

func snifferSound(_ *Mob, sound string) (name key.Key, volume, pitch float32) {
	if sound == "ambient" {
		sound = "idle"
	}
	return key.Key("minecraft:entity.sniffer." + sound), 1, 1
}

// --- searches -----------------------------------------------------------------------------------------------------------

// snifferSearches lets a sniffer smell, look for a place and dig for old seeds.
func snifferSearches(rank int8) goal {
	return goal{rank: rank, uses: walks | looks | jumps, each: true, begin: func(t *thought) bool {
		x := t.m.Nature.(*Sniffer)
		if x.wait > 0 || t.m.Baby() || !t.b.OnGround || !t.snifferMay() {
			return false
		}
		t.halt()
		x.turns(t, snifferScents, snifferScenting)
		return true
	}, stay: func(t *thought) bool { return t.m.Nature.(*Sniffer).state != snifferIdles && t.snifferMay() }, run: func(t *thought) {
		t.snifferGoesOn(t.m.Nature.(*Sniffer))
	}, end: func(t *thought) {
		x := t.m.Nature.(*Sniffer)
		if x.wait <= 0 {
			x.wait = snifferRests
		}
		t.halt()
		if x.state != snifferIdles {
			x.turns(t, snifferIdles, 0)
		}
	}}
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
	case snifferScents:
		if x.left <= 0 {
			x.turns(t, snifferSniffs, snifferSniffing+d.below(snifferSniffing+1))
		}
	case snifferSniffs:
		if x.left <= 0 {
			x.tries = snifferLooks
			x.turns(t, snifferLooksFor, 0)
		}
	case snifferLooksFor:
		if t.b.OnGround && !t.walking() {
			t.snifferArrives(x)
		}
	case snifferDigs:
		if x.left == snifferDigging-snifferSeed {
			x.wait = snifferPause
			t.plan(deed{do: snifferFinds})
		}
		if x.left <= 0 {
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

// snifferArrives begins to dig at the place that was looked for, or looks for another one.
func (t *thought) snifferArrives(x *Sniffer) {
	if x.place.Dim == t.e.Dim && between(middle(x.place.Pos), t.b.Pos) < snifferReach*snifferReach && t.snifferDiggable(x.place.Pos) {
		if len(x.dug) >= snifferKnows {
			x.dug = slices.Delete(x.dug, 0, 1)
		}
		x.dug, x.place = append(x.dug, x.place), Spot{}
		x.turns(t, snifferDigs, snifferDigging)
		return
	}
	x.place = Spot{}
	if x.left > 0 || !t.mayLook() {
		return
	}
	x.left = snifferEvery
	if x.tries--; x.tries < 0 {
		x.turns(t, snifferIdles, 0)
		return
	}
	if at, ok := t.snifferPlace(x); ok && t.walk(middle(at), snifferPace, 0) && t.walking() {
		x.place = Spot{t.e.Dim, at}
	}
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

func snifferTurns(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	m.Nature.show(s, e)
	switch snifferState(d.n) {
	case snifferScents:
		s.call(e, "scenting")
	case snifferSniffs:
		s.call(e, "sniffing")
	case snifferLooksFor:
		s.call(e, "searching")
	case snifferDigs:
		s.mark(e, "Sniffer", "DATA_DROP_SEED_AT_TICK", e.Age+snifferSeed)
		s.emit(e, "SNIFFER_DIGGING_SOUND")
		s.noise(e, noise.Action)
	case snifferRises:
		s.call(e, "digging_stop")
	case snifferHappy:
		s.call(e, "happy")
	}
}

// snifferFinds drops what was in the ground at the nose of a sniffer.
func snifferFinds(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	look := direction(geom.Rot{Yaw: e.Body.Rot.Yaw})
	at := plus(e.Body.Pos, geom.Vec3{X: look.X * snifferReach, Y: 0.2, Z: look.Z * snifferReach})
	for _, st := range s.roll(e, snifferLoot, Occasion{}) {
		s.shed(e, s.Level(e), at, geom.Vec3{}, st)
	}
	s.play(e, "minecraft:entity.sniffer.drop_seed", 0.8, 0.6+s.rand.Float32()*0.2, true)
}
