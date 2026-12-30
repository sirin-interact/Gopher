package entities

import (
	"strings"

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
	warnReach  = 2.5 // blocks to the bell
	warnStray  = 10  // blocks to a place between two visits
	hidePace   = 0.7
	hideReach  = 32 // blocks to a bed that somebody else may have claimed
	hideNear   = 2.5
	hideLooks  = 20  // ticks between two looks for a way
	sweatOdds  = 125 // one of so many ticks
	cheerOdds  = 100
	rocketOdds = 200
	rocketMore = 3 // ways how far a rocket flies
)

// alarm is what a villager has heard. It is told again after a restart.
type alarm struct {
	what    Alarm
	until   int32 // age
	shelter geom.BlockPos
	toBell  bool
}

// alarming lets villagers warn each other, hide, and celebrate when it is over.
func alarming() villagerPart {
	return villagerPart{goals: []goal{villagerWarns(2), villagerHides(2)}, act: reacts, renews: func(x, was *Villager) { x.alarm = was.alarm }}
}

// Alarm tells a villager for so many ticks what goes on in its village. A bell changes nothing in a raid.
func (s *Entities) Alarm(e *entity.Entity, what Alarm, ticks int32) {
	if x := villagerOf(e); x != nil && (what != BellRung || !x.raided(e)) {
		x.alarm.what, x.alarm.until = what, e.Age+ticks
	}
}

func (x *Villager) mood(e *entity.Entity) Alarm {
	if e.Age >= x.alarm.until {
		return NoAlarm
	}
	return x.alarm.what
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
	}, stay: func(t *thought) bool { return t.walking() && t.villager().mood(t.e) == WaveComes }, run: func(t *thought) {
		x := t.villager()
		if at := middle(x.Mind.Bell.Pos); x.alarm.toBell && between(at, t.b.Pos) < warnReach*warnReach {
			t.halt()
			t.plan(deed{do: ringsBell, at: at})
		}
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

// anyBed returns one of the beds up to reach blocks away, each as likely as the others.
func (t *thought) anyBed(reach int32) (geom.BlockPos, bool) {
	w := t.w
	w.places = w.room.places.Near(w.places[:0], blockAt(t.b.Pos), reach, w.s.claimed[homeClaim], false)
	if len(w.places) == 0 {
		return geom.BlockPos{}, false
	}
	return w.places[t.m.mind.dice.below(int32(len(w.places)))].At, true
}

// villagerHides lets villagers run to any bed close by and stay there while raiders are around or after somebody has rung a bell. Without
// one they run to their own, however far away it is.
func villagerHides(rank int8) goal {
	afraid := func(t *thought) bool {
		what := t.villager().mood(t.e)
		return what == WaveFights || what == BellRung
	}
	near := func(t *thought) bool { return between(middle(t.villager().alarm.shelter), t.b.Pos) < hideNear*hideNear }
	return farmRarely(hideLooks, goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		if !afraid(t) || !t.mayLook() {
			return false
		}
		bed, ok := t.anyBed(hideReach)
		if home := t.villager().Mind.Home; !ok && home.Dim == t.w.room.Dim.Key {
			bed, ok = home.Pos, true
		}
		if !ok {
			return false
		}
		t.villager().alarm.shelter = bed
		return near(t) || t.leave(middle(bed), hidePace)
	}, stay: afraid, run: func(t *thought) {
		if near(t) {
			t.halt()
		} else if !t.walking() && t.m.mind.dice.below(hideLooks) == 0 && t.mayLook() { // by chance, so that two in a door do not block each other for ever
			t.leave(middle(t.villager().alarm.shelter), hidePace)
		}
	}, end: halts})
}

// reacts is what villagers do on the way: they sweat in a raid and celebrate its end.
func reacts(t *thought, x *Villager) {
	dice := &t.m.mind.dice
	switch x.mood(t.e) {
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
	if s.env.Listener.Launching(o, e) && alive(e) {
		s.enter(o, s.Level(e))
	}
}
