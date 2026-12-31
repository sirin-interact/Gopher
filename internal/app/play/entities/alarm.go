package entities

import (
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/play/places"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Alarm is what upsets a village.
type Alarm uint8

const (
	NoAlarm    Alarm = iota
	WaveComes        // a raid waits for its next wave
	WaveFights       // raiders are there
	RaidWon
	BellRung // without a raid
)

const (
	warnPace   = 0.75
	warnReach  = 2   // blocks from which it can ring the bell
	warnTurns  = 1.3 // blocks to the bell where it turns around
	warnOdds   = 20  // one of so many ticks that close to it
	warnStray  = 10  // blocks to a place between two visits
	hidePace   = 0.625
	hideReach  = 32  // blocks to a bed that somebody else may have claimed
	fleePace   = 0.7 // from bed to bed while raiders are there
	fleeReach  = 24
	hideBeside = 1.6 // blocks to the bed at which a villager stops
	hideNear   = 2.5 // blocks to its bed from which on one that was pushed away goes back
	hideLooks  = 20  // one of so many ticks for another look where the last way got it no closer
	sweatOdds  = 100 // one of so many ticks
	cheerOdds  = 100
	rocketOdds = 200
	rocketMore = 3    // ways how far a rocket flies
	partyPace  = 0.55 // after the victory
	partyStray = 10   // blocks to the next place
)

// alarm is what a villager has heard. It is told again after a restart.
type alarm struct {
	what    Alarm
	until   int32 // age
	shelter Spot
	closest float64 // blocks from there to where its last way began
	settled bool    // it has got to its shelter, or as close as it can
	toBell  bool
}

// alarming lets villagers warn each other, hide, and celebrate when it is over.
func alarming() villagerPart {
	return villagerPart{goals: []goal{villagerWarns(2), villagerHides(2), villagerDances(2)}, act: reacts, renews: func(x, was *Villager) { x.alarm = was.alarm }}
}

// Alarm tells a villager for so many ticks what goes on in its village. A bell changes nothing in a raid, and whoever hears it has to find a
// bed before life goes on.
func (s *Entities) Alarm(e *entity.Entity, what Alarm, ticks int32) {
	if x := villagerOf(e); x != nil && (what != BellRung || !x.raided(e)) {
		x.alarm.what, x.alarm.until, x.alarm.settled = what, e.Age+ticks, false
	}
}

func (x *Villager) mood(e *entity.Entity) Alarm {
	if e.Age < x.alarm.until || x.alarm.what == BellRung && !x.alarm.settled {
		return x.alarm.what
	}
	return NoAlarm
}

func (x *Villager) raided(e *entity.Entity) bool {
	what := x.mood(e)
	return what == WaveComes || what == WaveFights
}

// villagerWarns lets villagers run to the bell and away from it, again and again. Children only run around.
func villagerWarns(rank int8) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.villager()
		if x.mood(t.e) != WaveComes || !t.mayLook() {
			return false
		}
		bell := x.Mind.Bell
		if x.alarm.toBell = !x.alarm.toBell && !t.m.Baby() && bell.Dim == t.w.room.Dim.Key; x.alarm.toBell {
			return t.leave(middle(bell.Pos), warnPace)
		}
		to, ok := t.place(warnStray, warnStray, nil)
		return ok && t.leave(to, warnPace)
	}, stay: func(t *thought) bool {
		x := t.villager()
		return t.walking() && x.mood(t.e) == WaveComes && (!x.alarm.toBell || between(middle(x.Mind.Bell.Pos), t.b.Pos) > warnTurns*warnTurns)
	}, end: halts}
}

// ringsBell hits a bell from a side where it swings.
func ringsBell(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	r, at := s.roomOf(e), blockAt(d.at)
	state, _ := r.Blocks.Get(at)
	b := s.data.BlockOf(state)
	way, _ := b.Value(state, "facing")
	if how, _ := b.Value(state, "attachment"); strings.HasSuffix(how, "_wall") {
		way = map[string]string{"north": "east", "south": "west", "east": "south", "west": "north"}[way]
	}
	for i, name := range [...]string{geom.North: "north", geom.South: "south", geom.West: "west", geom.East: "east"} {
		if name != "" && name == way && b.Key == "minecraft:bell" && s.feeling != nil {
			s.feeling.Strike(r.Level, at, geom.Face(i), middle(at), e)
		}
	}
}

// refuge returns the bed to which a villager runs: any close by but the last one, each as likely as the others, or its own however far away
// that is. After a bell it stays where it is if a bed is right there.
func (t *thought) refuge(last Spot, stays bool) Spot {
	w, reach := t.w, int32(fleeReach)
	if stays {
		reach = hideReach
	}
	w.places = w.room.places.Near(w.places[:0], blockAt(t.b.Pos), reach, w.s.claimed[homeClaim], false)
	if len(w.places) == 0 {
		if home := t.villager().Mind.Home; home.Dim == w.room.Dim.Key {
			return home
		}
		return Spot{}
	}
	if stays && between(middle(w.places[0].At), t.b.Pos) < hideBeside*hideBeside {
		return Spot{w.room.Dim.Key, w.places[0].At}
	}
	if len(w.places) > 1 {
		w.places = slices.DeleteFunc(w.places, func(p places.Place) bool { return p.At == last.Pos && last.Dim != "" })
	}
	return Spot{w.room.Dim.Key, w.places[t.m.mind.dice.below(int32(len(w.places)))].At}
}

// villagerHides lets villagers get where they are going and then run to a bed after somebody has rung a bell, or from bed to bed while raiders
// are around. Without any bed they stand still.
func villagerHides(rank int8) goal {
	afraid := func(t *thought) bool {
		what := t.villager().mood(t.e)
		return what == WaveFights || what == BellRung
	}
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		falls := !t.b.OnGround && t.m.fluids.Water <= 0 && t.e.Vehicle == 0
		if !afraid(t) || t.walking() || falls || !t.mayLook() {
			return false
		}
		t.villager().alarm.shelter = Spot{}
		t.hides()
		return true
	}, stay: afraid, run: (*thought).hides, end: halts}
}

func (t *thought) hides() {
	x := &t.villager().alarm
	pace, fights := hidePace, x.what == WaveFights
	if fights {
		pace = fleePace
	}
	fresh := x.shelter.Dim == "" || fights && t.toShelter() < hideBeside
	if fresh {
		if x.shelter, x.closest, x.settled = t.refuge(x.shelter, !fights), math.Inf(1), false; x.shelter.Dim == "" {
			return
		}
	}
	away := t.toShelter()
	switch closer := away < x.closest-1; {
	case away < hideBeside || x.settled && away < hideNear:
		if x.settled = true; t.walking() {
			t.halt()
		}
	case t.walking() && !fresh || !t.mayLook():
	case closer || t.m.mind.dice.below(hideLooks) == 0: // it goes a long way in parts, but two in a door do not block each other for ever
		x.closest = away
		t.leave(middle(x.shelter.Pos), pace)
	default:
		x.settled = true
	}
}

// toShelter returns how many blocks a villager is from its bed.
func (t *thought) toShelter() float64 {
	return math.Sqrt(between(middle(t.villager().alarm.shelter.Pos), t.b.Pos))
}

// villagerDances lets villagers run around after a victory.
func villagerDances(rank int8) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		if t.villager().mood(t.e) != RaidWon || !t.mayLook() {
			return false
		}
		to, ok := t.place(partyStray, 7, nil)
		return ok && t.leave(to, partyPace)
	}, stay: func(t *thought) bool { return t.walking() }}
}

// reacts is what villagers do on the way: they ring the bell and sweat in a raid, and celebrate its end.
func reacts(t *thought, x *Villager) {
	dice := &t.m.mind.dice
	what := x.mood(t.e)
	if at := middle(x.Mind.Bell.Pos); what == WaveComes && !t.m.Baby() && x.Mind.Bell.Dim == t.w.room.Dim.Key && between(at, t.b.Pos) < warnReach*warnReach && dice.below(warnOdds) == 0 {
		t.plan(deed{do: ringsBell, at: at})
	}
	switch what {
	case WaveComes, WaveFights:
		if dice.below(sweatOdds) == 0 {
			t.plan(deed{do: villagerSweats})
		}
	case RaidWon:
		if dice.below(rocketOdds) == 0 && t.underSky() {
			t.plan(deed{do: villagerFires})
		}
		if dice.below(cheerOdds) == 0 {
			t.plan(deed{do: villagerCheers})
		}
	}
}

// underSky reports whether nothing is above the head of a being.
func (t *thought) underSky() bool {
	at := t.b.Pos
	at.Y += float64(t.m.eyes)
	p := blockAt(at)
	c := t.w.room.Blocks.Column(p.Chunk())
	return c != nil && c.Height(world.MotionBlocking, p.X, p.Z) <= p.Y
}

func villagerSweats(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.emit(e, "VILLAGER_SWEAT") }

func villagerCheers(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.call(e, "celebrate") }

// starColors are the colors of the dyes in fireworks.
var starColors = [...]int32{
	0xF0F0F0, 0xEB8844, 0xC354CD, 0x6689D3, 0xDECF2A, 0x41CD34, 0xD88198, 0x434343, 0xABABAB, 0x287697, 0x7B2FBE, 0x253192, 0x51301A, 0x3B511A, 0xB3312C, 0x1E1B1B,
}

// villagerFires starts a rocket with one star.
func villagerFires(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	star := nbt.NewCompound().Put("shape", "burst").Put("colors", []int32{starColors[s.rand.IntN(len(starColors))]})
	saved := nbt.NewCompound().Put("explosions", nbt.NewList(nbt.CompoundKind, star))
	if far := s.rand.Int32N(rocketMore); far > 0 {
		saved.Put("flight_duration", int8(far))
	}
	at := e.Body.Pos
	at.Y += float64(s.eye(e))
	o := s.rocketAt(s.with(s.one(rocketItem), "minecraft:fireworks", saved), at)
	if o == nil {
		return
	}
	x := o.Logic.(*Projectile)
	x.shooter, x.Owner, o.Dim = e.ID, e.UUID, e.Dim
	if s.env.Listener.Launching(o, e) && alive(o) && alive(e) {
		s.enter(o, s.Level(e))
	}
}
