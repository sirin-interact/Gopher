package entities

import (
	"cmp"
	"math"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	parrotFood   key.Key = "minecraft:parrot_food"
	parrotPoison key.Key = "minecraft:parrot_poisonous_food"

	parrotOdds  = 10 // one of so many seeds tames it
	parrotLook  = "Variant"
	parrotMocks = 0.7 // volume of its imitation of a monster close by
	parrotFlap  = 0.15
	parrotHears = 20.0 // blocks

	parrotSick     = 900     // ticks of poison after a cookie
	parrotImitates = 400     // one of so many ticks it imitates one of those close by, if that is a monster
	parrotMistakes = 120_000 // one of so many ticks it imitates one that is not there: one of 1000 calls
	parrotFlaps    = 5 / 6.0 // blocks that one flap brings it on
	parrotPanic    = 1.25
	parrotStrolls  = 60 // one of so many times it goes somewhere
	parrotSide     = 8
	parrotUp       = 7
	parrotHigh     = 3 // blocks above the ground
	parrotReach    = 3 // blocks to the side in which it finds a branch
	parrotClimbs   = 6 // the same up and down
	parrotNear     = 3.0
	parrotFar      = 7.0
	parrotJoined   = 10  // one of so many times it joins others
	parrotStays    = 100 // ticks before it lands on a shoulder again
	parrotHelps    = 12.0
	parrotAlarm    = 100 // ticks after a hit on its owner in which it does not sit down
	parrotMusic    = 3   // blocks to a jukebox
)

// Parrot is what only parrots have.
type Parrot struct {
	Tame
	seat          // while its owner is not in the level
	flown float64 // blocks since it has flapped

	music  geom.BlockPos // the jukebox to which it dances
	dances bool
}

func parrotKind() *species {
	k := &species{
		goals: []goal{
			staysAfloat(0), keepsSeat(parrotCalm), parrotFlees(1, parrotPanic), parrotSits(2), follows(3, 1, 1, 5), parrotLands(3),
			parrotStroll(4, 1), parrotJoins(5, 1), watches(6, 8),
		},
		costs: path.Airy, voice: "parrot", loud: 1, calls: 120, worth: 1, flutters: true,
		nature: func() nature { return &Parrot{} },
		act:    parrotActs,
	}
	k.costs[path.NearFire] = -1
	k.roams, k.wings = flies, &wings{push: airPace, feet: true, lands: true}
	k.uses, k.wounded, k.sound, k.moved = parrotUses, parrotHurt, parrotSounds, parrotFlown
	k.spawns = onBlocks("minecraft:parrots_spawnable_on")
	return k
}

func (x *Parrot) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) { x.Tame.load(c) }

func (x *Parrot) save(_ *Entities, c *nbt.Compound) { x.Tame.save(c) }

func parrotSounds(m *Mob, sound string) (key.Key, float32, float32) {
	return key.Key("minecraft:entity.parrot." + sound), m.kind.loud, 1
}

func parrotUses(s *Entities, c *click) (done, swings bool) {
	x, given := c.m.Nature.(*Parrot), func(tag key.Key) bool { return c.st.Count > 0 && s.data.Tagged(itemTypes, tag, c.st.Item) }
	switch {
	case given(parrotPoison):
		if r := s.roomOf(c.e); s.takeOne(c) {
			s.AddEffect(c.e, Effect{ID: s.known.poison, Ticks: parrotSick, Flags: Visible | Icon}, ByFood, c.p.Entity)
			if s.still(r, c.e, c.m) {
				s.Hurt(c.e, Source{Type: s.Damage(playerAttack).Type, By: c.p.Entity, Direct: c.p.Entity}, math.MaxFloat32)
			}
		}
		return true, true
	case !x.owned() && given(parrotFood):
		s.munches(c.e, c.m)
		s.tame(c, parrotOdds)
		return true, true
	case x.Owner == c.p.UUID && !c.Off:
		if s.env.Listener.Sitting(c.e, !x.Sits) && alive(c.e) {
			x.Sits = !x.Sits
			x.show(s, c.e)
		}
		return true, true
	}
	return false, false
}

func parrotHurt(_ *Entities, _ *entity.Entity, m *Mob, h *Hit) {
	x := m.Nature.(*Parrot)
	if x.remembers(m, h); x.Sits && !m.Dead() {
		m.deeds = append(m.deeds, deed{do: parrotRises})
	}
}

func parrotRises(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	if m.Nature.(*Parrot).Sits {
		asksToRise(s, e, m, d)
	}
}

func (x *Parrot) barred(*thought) bool { return x.Sits }
func (x *Parrot) rises()               { x.Sits = false }
func (x *Parrot) stays()               {}

func parrotCalm(t *thought) bool { return t.m.Fire <= 0 && t.e.Age >= t.m.scared }

// parrotWaits lets a parrot sit down whose owner has left, and get up again when that one is back.
func parrotWaits(s *Entities, e *entity.Entity, m *Mob) {
	x := m.Nature.(*Parrot)
	s.settles(e, m, x.alone && !x.Sits)
	if x = e.Logic.(*Mob).Nature.(*Parrot); x.refused() { // until its owner tells it to get up
		x.Sits, x.seat = true, seat{}
	}
}

func (x *Parrot) rereads(_ *Entities, fresh nature) {
	if !x.takes(&fresh.(*Parrot).Tame) {
		x.seat = seat{}
	}
}

func (x *Parrot) show(s *Entities, e *entity.Entity) {
	x.Tame.show(s, e)
	x.looks(s, e, x.Sits || x.sits)
}

// divide is what a being does right after its death. A parrot lets its owner know.
func (x *Parrot) mourn(s *Entities, e *entity.Entity) { x.mourned(s, e) }

// parrotFlees is panics, but upwards.
func parrotFlees(rank int8, pace float64) goal {
	g := panics(rank, pace)
	g.name = "tamable_animal_panic"
	usual := g.begin
	g.begin = func(t *thought) bool {
		if t.e.Age >= t.m.scared || t.m.Fire > 0 || !t.mayLook() {
			return usual(t)
		}
		to, ok := t.place(5, 4, nil)
		if up := (geom.Vec3{X: to.X, Y: 2*t.b.Pos.Y - to.Y, Z: to.Z}); ok && up.Y > to.Y && t.skyOpen(blockAt(up)) {
			to = up
		}
		return ok && t.leave(to, pace)
	}
	return g
}

// parrotSits also calls one down that flies.
func parrotSits(rank int8) goal {
	g := sits(rank)
	g.stay = func(t *thought) bool {
		x := t.m.Nature.(*Parrot)
		return x.owned() && (x.Sits || x.alone) && t.m.fluids.Water <= 0
	}
	told := g.stay
	g.begin = func(t *thought) bool {
		if !told(t) {
			return false
		}
		o := t.master()
		if o == nil || between(o.Body.Pos, t.b.Pos) >= parrotHelps*parrotHelps {
			return true
		}
		l := LivingOf(o)
		by, _ := t.mob(l.attacker)
		return by == nil || o.Age-l.blamedAt > parrotAlarm
	}
	return g
}

func parrotLands(rank int8) goal {
	return goal{name: "parrot_land_on_owners_shoulder", rank: rank, begin: func(t *thought) bool {
		o := t.master()
		if o == nil || t.e.Age < parrotStays || t.m.Nature.(*Parrot).Sits || t.e.Vehicle != 0 || t.w.room.leads[t.e.ID] != nil {
			return false
		}
		if p, ok := o.Logic.(*Player); ok && entity.Overlap(t.b.Box(), o.Body.Box()) && t.w.s.shoulderBears(t.w.room, p) {
			t.plan(deed{do: shoulderTakes, other: o.ID})
		}
		return false
	}}
}

// parrotStroll takes it to a tree if there is one.
func parrotStroll(rank int8, pace float64) goal {
	g := stroll(rank, pace)
	g.name = "parrot_wander"
	g.begin = func(t *thought) bool {
		m := &t.m.mind
		if m.idle >= parrotStays || m.dice.below(parrotStrolls) != 0 || !t.mayLook() {
			return false
		}
		to, ok := t.parrotBranch()
		if !ok {
			to, ok = t.roost(parrotSide, parrotUp, float64(t.b.Rot.Yaw), wingWide, func(p geom.BlockPos) geom.BlockPos { return t.perch(p, 2*deepest, 0, parrotHigh) })
		}
		return ok && t.leave(to, pace)
	}
	return g
}

// parrotBranch is a place one block before the first branch around it, seen from the lowest corner.
func (t *thought) parrotBranch() (geom.Vec3, bool) {
	here, data := blockAt(t.b.Pos), t.w.s.data
	for x := int32(-parrotReach); x <= parrotReach; x++ {
		for y := int32(-parrotClimbs); y <= parrotClimbs; y++ {
			for z := int32(-parrotReach); z <= parrotReach; z++ {
				p := geom.BlockPos{X: here.X + x, Y: here.Y + y, Z: here.Z + z}
				below, _ := t.w.room.Blocks.Get(geom.BlockPos{X: p.X, Y: p.Y - 1, Z: p.Z})
				block := data.States[below].Block
				if !data.Tagged(blocks, "minecraft:leaves", block) && !data.Tagged(blocks, "minecraft:logs", block) || !t.skyOpen(p) {
					continue
				}
				if t.straight(middle(p)) { // otherwise the way ends there by itself
					p = nearer(p, here)
				}
				return middle(p), true
			}
		}
	}
	return geom.Vec3{}, false
}

// nearer goes one block from a place towards another one.
func nearer(p, to geom.BlockPos) geom.BlockPos {
	d := geom.BlockPos{X: to.X - p.X, Y: to.Y - p.Y, Z: to.Z - p.Z}
	switch side, up := max(d.X, -d.X, d.Z, -d.Z), max(d.Y, -d.Y); {
	case up > side:
		p.Y += int32(cmp.Compare(d.Y, 0))
	case max(d.X, -d.X) == side:
		p.X += int32(cmp.Compare(d.X, 0))
	default:
		p.Z += int32(cmp.Compare(d.Z, 0))
	}
	return p
}

// parrotJoins makes it fly along with others, also with monsters, but not with other parrots.
func parrotJoins(rank int8, pace float64) goal {
	return goal{name: "follow_mob", rank: rank, uses: walks | looks, begin: func(t *thought) bool {
		if t.m.mind.dice.below(parrotJoined) != 0 {
			return false
		}
		o := t.closest(parrotFar, parrotFar, func(o *entity.Entity, _ *Mob) bool { return o.Type != t.e.Type })
		if o == nil || between(o.Body.Pos, t.b.Pos) <= parrotNear*parrotNear {
			return false
		}
		t.m.mind.parent = o.ID
		return true
	}, stay: func(t *thought) bool {
		o, _ := t.mob(t.m.mind.parent)
		if o == nil {
			return false
		}
		far := between(o.Body.Pos, t.b.Pos)
		return far > parrotNear*parrotNear && far < sq(2*parrotFar)
	}, run: func(t *thought) {
		o, _ := t.mob(t.m.mind.parent)
		t.lookAtEntity(o, headTurn)
		t.chase(o, pace, 1)
	}, end: halts}
}

// mimicry is what parrots know about the voices of monsters.
type mimicry struct {
	of  map[registry.ID]key.Key
	all []key.Key
}

func (x *mimicry) learn(s *Entities) {
	const imitate = "minecraft:entity.parrot.imitate."
	x.of, x.all = map[registry.ID]key.Key{}, nil
	for _, name := range s.data.Reg[sounds].Keys {
		if of, ok := strings.CutPrefix(string(name), imitate); ok {
			x.all = append(x.all, name)
			if kind := s.Types.ID(key.MC(of)); kind != registry.None {
				x.of[kind] = name
			}
		}
	}
	if spider := x.of[s.Types.ID("minecraft:spider")]; spider != "" {
		x.of[s.Types.ID("minecraft:cave_spider")] = spider
	}
}

// around returns the voice of one of the beings that a parrot hears, itself among them. It is empty for all but monsters.
func (x *mimicry) around(s *Entities, r *room, box geom.AABB, below func(int32) int32) (name key.Key) {
	n := int32(0)
	r.ents.Around(entity.Grow(box, parrotHears, parrotHears, parrotHears), func(o *entity.Entity) bool {
		if m, ok := o.Logic.(*Mob); ok && !m.Dead() {
			if n++; below(n) == 0 {
				name = x.of[o.Type]
				if quiet, _ := o.Meta[s.known.silent].(bool); quiet {
					name = ""
				}
			}
		}
		return true
	})
	return name
}

func parrotActs(t *thought) {
	x, d, mimics := t.m.Nature.(*Parrot), &t.m.mind.dice, &t.w.s.mimics
	x.adopts(t)
	x.minds(t)
	if x.dances {
		t.plan(deed{do: parrotListens})
	}
	if t.w.room.difficulty == peaceful || len(mimics.all) == 0 {
		return
	}
	if d.below(parrotImitates) == 0 {
		if name := mimics.around(t.w.s, t.w.room, t.b.Box(), d.below); name != "" {
			t.plan(deed{do: parrotSays, name: name, n: parrotMocks})
		}
	} else if d.below(parrotMistakes) == 0 {
		t.plan(deed{do: parrotSays, name: mimics.all[d.below(int32(len(mimics.all)))], n: 1})
	}
}

// HearSong lets the parrots around a jukebox dance that begins a song. Those who come later do not.
func (s *Entities) HearSong(l *tick.Level, at geom.BlockPos) {
	s.rooms[l.Index].ents.InBox(entity.Grow(entity.Size{Width: 1, Height: 1}.At(middle(at)), parrotMusic, parrotMusic, parrotMusic), func(e *entity.Entity) bool {
		if x, ok := natureIn[*Parrot](e); ok && between(middle(at), e.Body.Pos) <= parrotMusic*parrotMusic {
			x.music, x.dances = at, true
		}
		return true
	})
}

// parrotListens stops the dance when the music is over or too far away.
func parrotListens(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	m.Nature.(*Parrot).dances, _ = s.ParrotDances(e)
}

func parrotSays(s *Entities, e *entity.Entity, _ *Mob, d *deed) {
	s.play(e, d.name, d.n, s.voice(), true)
}

// parrotFlown lets a parrot flap as it gets on through the air.
func parrotFlown(t *thought) {
	x := t.m.Nature.(*Parrot)
	if t.b.OnGround || t.e.Vehicle != 0 || t.m.fluids.Water > 0 {
		return
	}
	if x.flown += math.Sqrt(between(t.b.Pos, t.e.Body.Pos)); x.flown <= parrotFlaps {
		return
	}
	x.flown = 0
	if _, far := t.nearest(); far < soundReach*soundReach {
		t.plan(deed{do: parrotBeats})
	}
}

func parrotBeats(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
	s.play(e, "minecraft:entity.parrot.fly", parrotFlap, 1, true)
}
