package entities

import (
	"math"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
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

	giftReach = 5.0 // blocks to a hero
	giftFirst = 620 // ticks near a hero until the first gift, and up to so many more
	giftSoon  = 16
	giftPause = 600 // ticks near a hero between two gifts, and up to so many more
	giftMore  = 6000
	giftSpeed = 0.3

	heroGifts = "minecraft:gameplay/hero_of_the_village/"
)

// village is what a villager has to do with the others. It is found again after a restart.
type village struct {
	rests, pause int32                       // looks for something to claim that it leaves out
	shut         [claimKinds][]geom.BlockPos // what it cannot get to

	alarm    Alarm
	alarmEnd int32 // age
	shelter  geom.BlockPos
	toBell   bool

	gift int32 // ticks near a hero until the next gift, 0 before it has met one
}

// Alarm tells a villager for so many ticks what goes on in its village. A bell changes nothing in a raid.
func (s *Entities) Alarm(e *entity.Entity, what Alarm, ticks int32) {
	m, ok := e.Logic.(*Mob)
	if !ok {
		return
	}
	if x, ok := m.Nature.(*Villager); ok && (what != BellRung || !x.raided(e)) {
		x.alarm, x.alarmEnd = what, e.Age+ticks
	}
}

func (x *Villager) mood(e *entity.Entity) Alarm {
	if e.Age >= x.alarmEnd {
		return NoAlarm
	}
	return x.alarm
}

func (x *Villager) raided(e *entity.Entity) bool {
	what := x.mood(e)
	return what == WaveComes || what == WaveFights
}

// villageLife is what the start finds out for villagers.
type villageLife struct {
	beds, bells []registry.State
	hero        registry.ID // effect
}

func villages() batch {
	v := &villageLife{}
	return batch{learns: v.learn, alters: v.alter}
}

func (v *villageLife) learn(s *Entities) {
	v.beds, v.bells = v.beds[:0], s.statesOf(func(b *registry.Block, _ registry.ID) bool { return b.Key == "minecraft:bell" })
	for _, state := range s.statesOf(func(_ *registry.Block, id registry.ID) bool { return s.data.Tagged(blocks, "minecraft:beds", id) }) {
		if part, _ := s.data.BlockOf(state).Value(state, "part"); part == "head" {
			v.beds = append(v.beds, state)
		}
	}
	v.hero = s.data.ID(effectTypes, "minecraft:hero_of_the_village")
}

func (v *villageLife) alter(_ *Entities, kinds map[string]*species) {
	k := kinds["Villager"]
	k.goals = append(k.goals, villagerWarns(2), v.hides(2), villagerSleeps(3))
	k.act = func(t *thought) {
		works(t)
		x := t.villager()
		v.claims(t, x)
		v.reacts(t, x)
		x.looksOut(t)
	}
	wounded := k.wounded
	k.wounded = func(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
		leavesBed(s, e, m, nil)
		wounded(s, e, m, h)
	}
}

func (t *thought) villager() *Villager { return t.m.Nature.(*Villager) }

// villagerWarns lets villagers run to the bell and away from it, again and again. Children only run around.
func villagerWarns(rank int8) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.villager()
		if x.mood(t.e) != WaveComes || !t.mayLook() {
			return false
		}
		bell := x.claims[claimBell]
		if x.toBell = !x.toBell && !t.m.Baby() && bell.Dim == t.w.room.Dim.Key; x.toBell {
			return t.leave(middle(bell.Pos), warnPace)
		}
		to, ok := t.place(warnStray, warnStray, nil)
		return ok && t.leave(to, warnPace)
	}, stay: func(t *thought) bool { return t.walking() && t.villager().mood(t.e) == WaveComes }, run: func(t *thought) {
		x := t.villager()
		if at := middle(x.claims[claimBell].Pos); x.toBell && between(at, t.b.Pos) < warnReach*warnReach {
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

// hides lets villagers run to any bed close by and stay there while raiders are around or after somebody has rung a bell. Without
// one they run to their own, however far away it is.
func (v *villageLife) hides(rank int8) goal {
	afraid := func(t *thought) bool {
		what := t.villager().mood(t.e)
		return what == WaveFights || what == BellRung
	}
	near := func(t *thought) bool { return between(middle(t.villager().shelter), t.b.Pos) < hideNear*hideNear }
	return farmRarely(hideLooks, goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		if !afraid(t) || !t.mayLook() {
			return false
		}
		bed, ok := t.anyOf(hideReach, v.beds)
		if home := t.villager().claims[claimHome]; !ok && home.Dim == t.w.room.Dim.Key {
			bed, ok = home.Pos, true
		}
		if !ok {
			return false
		}
		t.villager().shelter = bed
		return near(t) || t.leave(middle(bed), hidePace)
	}, stay: afraid, run: func(t *thought) {
		if near(t) {
			t.halt()
		} else if !t.walking() && t.m.mind.dice.below(hideLooks) == 0 && t.mayLook() { // by chance, so that two in a door do not block each other for ever
			t.leave(middle(t.villager().shelter), hidePace)
		}
	}, end: halts})
}

// reacts is what villagers do on the way: they sweat in a raid, celebrate its end and thank the heroes.
func (v *villageLife) reacts(t *thought, x *Villager) {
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
	case NoAlarm:
		p := v.heroNear(t)
		if p == nil {
			return
		}
		if x.gift == 0 {
			x.gift = giftFirst + dice.below(giftSoon)
		} else if x.gift = max(x.gift-1, 1); x.gift == 1 {
			t.plan(deed{do: villagerGives, other: p.ID})
		}
	}
}

// heroNear returns a hero of the village that a villager can throw something to, or nil.
func (v *villageLife) heroNear(t *thought) *Player {
	if _, far := t.nearest(); far > giftReach*giftReach {
		return nil
	}
	for _, p := range t.w.room.players {
		if p.Effect(v.hero) > 0 && p.Mode != Spectator && !p.Dead() && between(p.Body.Pos, t.b.Pos) <= giftReach*giftReach && t.sees(p.Entity) {
			return p
		}
	}
	return nil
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

// villagerGives throws something of its profession to a hero.
func villagerGives(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	r, x := s.roomOf(e), m.Nature.(*Villager)
	p := r.ents.ByID(d.other)
	if !alive(p) || s.resting(r.Level) {
		return
	}
	x.gift = giftPause + s.rand.Int32N(giftMore+1)
	name := strings.TrimPrefix(string(s.data.Reg[professions].Key(x.Job)), "minecraft:")
	if m.Baby() {
		name = "baby"
	} else if s.jobless(x) {
		name = "unemployed"
	}
	way := geom.Vec3{X: p.Body.Pos.X - e.Body.Pos.X, Y: p.Body.Pos.Y - e.Body.Pos.Y, Z: p.Body.Pos.Z - e.Body.Pos.Z}
	if far := math.Sqrt(between(p.Body.Pos, e.Body.Pos)); far > 0 {
		way = geom.Vec3{X: way.X / far * giftSpeed, Y: way.Y / far * giftSpeed, Z: way.Z / far * giftSpeed}
	}
	for _, st := range s.roll(e, key.Key(heroGifts+name+"_gift"), Occasion{}) {
		if o := s.DropItem(r.Level, s.mouth(e), way, st, pickedAfter); o != nil {
			o.Logic.(*Item).Thrower = e.UUID
		}
	}
}
