package entities

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func farm() batch {
	f := &farmFinds{}
	return batch{
		kinds: map[string]*species{
			"Rabbit": rabbitKind(f), "Goat": goatKind(), "Armadillo": armadilloKind(f), "PolarBear": bearKind(f), "Panda": pandaKind(f), "Sniffer": snifferKind(),
		},
		learns: f.fill,
		alters: func(_ *Entities, kinds map[string]*species) {
			kinds["MushroomCow"] = mooshroomKind(kinds["Cow"])
			for _, class := range [...]string{"Cow", "Sheep", "Chicken", "Wolf"} {
				kinds[class].born = func(s *Entities, e *entity.Entity, _ *Mob, b *birth) { s.farmLitter(e, b) }
			}
			kinds["Chicken"].pays = func(_ *Entities, m *Mob) int32 {
				if m.jockeyed() {
					return farmJockey
				}
				return usually
			}
		},
	}
}

// farmFinds is what animals look for in this version.
type farmFinds struct {
	foxes, undead   []registry.ID
	carrots, bamboo []registry.State // carrots that are ripe
}

func (f *farmFinds) fill(s *Entities) {
	f.foxes = s.typesOf(func(_ registry.ID, x *registry.EntityType) bool { return x.Is("Fox") })
	f.undead = s.data.TagsOf(entityTypes)["minecraft:undead"]
	f.bamboo = s.statesOf(func(b *registry.Block, _ registry.ID) bool { return b.Key == "minecraft:bamboo" })
	if id := s.data.ID(blocks, "minecraft:carrots"); id != registry.None {
		b := &s.data.Blocks[id]
		if ripe, ok := b.With(b.Default, "age", "7"); ok {
			f.carrots = []registry.State{ripe}
		}
	}
}

const (
	farmBabies  = 0.05
	farmJockey  = 10 // experience for a chicken that came with a rider
	farmHelpers = 16 // most beings that one cry for help reaches

	farmDread key.Key = "minecraft:panic_environmental_causes"
)

// farmLitter makes some of those that appear by themselves babies.
func (s *Entities) farmLitter(e *entity.Entity, b *birth) {
	if b.why == Naturally {
		s.litter(e, farmBabies)
	}
}

// farmGroup makes a share of a group that appears by itself babies, apart from the first one.
func (s *Entities) farmGroup(e *entity.Entity, b *birth, share float64) {
	if b.why != Naturally {
		return
	}
	x := s.shoalOf(b)
	if x.size++; x.size > 1 {
		s.litter(e, share)
	}
}

// farmAlarm makes others of the type of a being hunt whoever hurt it. fits may look at everything, nothing thinks meanwhile.
func (s *Entities) farmAlarm(e *entity.Entity, h *Hit, side, up float64, fits func(*Mob) bool) {
	if !s.farmBlames(e, h) {
		return
	}
	r, by := s.roomOf(e), h.By
	if _, ok := by.Logic.(*Player); ok && s.env.Rules.Difficulty(r.Level) == peaceful {
		return
	}
	var others []*entity.Entity
	r.ents.InBox(entity.Grow(e.Body.Box(), side, up, side), func(o *entity.Entity) bool {
		if m, ok := o.Logic.(*Mob); ok && o != e && o != by && o.Type == e.Type && m.mind.target == 0 && !m.Dead() && fits(m) {
			others = append(others, o)
		}
		return len(others) < farmHelpers
	})
	for _, o := range others {
		if s.in(r, o) && s.in(r, by) && s.SetTarget(o, by, ForOthers) {
			o.Logic.(*Mob).mind.hunts &^= 1 // no goal of its own, which would ask how far away that one is
		}
	}
}

// farmForgives makes a being that others have called forget somebody whom it cannot hunt any more.
func (t *thought) farmForgives() {
	if t.m.mind.target != 0 && t.m.mind.hunts == 0 && t.prey() == nil {
		t.m.mind.target = 0
		t.plan(deed{do: forgetsTarget})
	}
}

// farmBlames reports whether whoever dealt a being a hit can be hunted for it.
func (s *Entities) farmBlames(e *entity.Entity, h *Hit) bool {
	if !alive(h.By) || !s.angers(e, h.Type) {
		return false
	}
	switch l := h.By.Logic.(type) {
	case *Player:
		return !l.Dead() && !l.Abilities.Invulnerable && l.Mode != Spectator
	case *Mob:
		return !l.Dead()
	case *Mannequin:
		return !l.Dead()
	}
	return false
}

// farmRarely lets a goal begin only in one of so many ticks, an even number.
func farmRarely(every int32, g goal) goal {
	return onlyWhen(func(t *thought) bool { return (t.e.Age+int32(t.e.ID))%every == 0 }, g)
}

func farmGrown(t *thought) bool { return !t.m.Baby() }

// farmStandsOn returns the kind of the block that carries a being.
func (t *thought) farmStandsOn() touchKind {
	state, _ := t.w.room.Blocks.Get(blockAt(geom.Vec3{X: t.b.Pos.X, Y: t.b.Pos.Y - sole, Z: t.b.Pos.Z}))
	return t.w.s.touches[t.w.s.data.States[state].Block].kind
}

// farmMemory reads something that a being remembers, or nil.
func farmMemory(c *nbt.Compound, name string) *nbt.Compound {
	brain, _ := c.Compound("Brain")
	all, _ := brain.Compound("memories")
	v, _ := all.Compound(name)
	return v
}

// farmRemembers writes something that a being remembers, or takes it away when v is nil.
func farmRemembers(c *nbt.Compound, name string, v *nbt.Compound) {
	if v == nil && farmMemory(c, name) == nil {
		return
	}
	brain, _ := c.Compound("Brain")
	all, _ := brain.Compound("memories")
	if brain == nil {
		brain = nbt.NewCompound()
	}
	if all == nil {
		all = nbt.NewCompound()
	}
	if v == nil {
		all.Delete(name)
	} else {
		all.Put(name, v)
	}
	c.Put("Brain", brain.Put("memories", all))
}

// farmTells is play for a sound that goes with a being.
func (s *Entities) farmTells(e *entity.Entity, name key.Key, volume, pitch float32) {
	s.farmTellsAs(e, s.sourceOf(e), name, volume, pitch)
}

func (s *Entities) farmTellsAs(e *entity.Entity, source uint8, name key.Key, volume, pitch float32) {
	if quiet, _ := e.Meta[s.known.silent].(bool); quiet {
		return
	}
	s.env.Audience.Near(s.Level(e), e.Body.Pos, soundReach*float64(max(volume, 1)), nil, &out.Sound{
		ID: s.data.ID(sounds, name), Name: name, Range: -1, Source: source, Entity: int32(e.ID), Volume: volume, Pitch: pitch, Seed: s.rand.Int64(),
	})
}

// --- fights -------------------------------------------------------------------------------------------------------------

// brawl is how an animal goes after somebody it is angry at.
type brawl struct {
	asked int32 // ticks until it looks again whether it can begin
	again int32 // ticks until it may look for a new way
}

type brawler interface{ fight() *brawl }

func (x *brawl) fight() *brawl { return x }

// passes counts a tick.
func (x *brawl) passes() { x.asked = max(x.asked-1, 0) }

const (
	brawlEvery = 20 // ticks between two looks whether a fight can begin
	brawlPause = 4  // ticks between two looks for a new way at least
	brawlMore  = 7
	brawlStays = 40 // one of so many ticks in which it looks for a way to somebody who has not moved
	brawlFails = 15 // ticks more after it has found none
)

// begins reports whether an animal sets out after its prey now.
func (x *brawl) begins(t *thought, pace float64) bool {
	o := t.prey()
	if x.asked > 0 || o != nil && !t.mayLook() {
		return false
	}
	x.asked, x.again = brawlEvery, 0
	if o == nil || !t.sets(o.Body.Pos, pace) && !t.reaches(o) {
		return false
	}
	t.m.mind.rest = 0
	return true
}

// closesIn goes after somebody. Where its way ends it stays, until that one has moved or it tries again by chance.
func (x *brawl) closesIn(t *thought, o *entity.Entity, pace float64) {
	if x.again--; x.again > 0 || between(o.Body.Pos, t.m.mind.goal) < 1 && t.m.mind.dice.below(brawlStays) != 0 || !t.mayLook() {
		return
	}
	x.again = brawlPause + t.m.mind.dice.below(brawlMore)
	if far := between(o.Body.Pos, t.b.Pos); far > 32*32 {
		x.again += 10
	} else if far > 16*16 {
		x.again += 5
	}
	if !t.sets(o.Body.Pos, pace) {
		x.again += brawlFails
	}
}

// sets makes a being go to a place, or as close to it as it gets.
func (t *thought) sets(to geom.Vec3, pace float64) bool {
	t.walk(to, pace, 0)
	return t.looked && t.walking()
}

// farmFights is fights for the animals of a farm.
func farmFights(rank int8, pace float64, when func(*thought) bool) goal {
	g := fights(rank, pace, when)
	g.begin = func(t *thought) bool {
		if when != nil && !when(t) || !t.m.Nature.(brawler).fight().begins(t, pace) {
			return false
		}
		t.plan(deed{do: threatens, n: 1})
		return true
	}
	g.run = func(t *thought) {
		m, o := &t.m.mind, t.prey()
		if m.rest = max(m.rest-1, 0); o == nil {
			return
		}
		t.lookAtEntity(o, 30)
		t.m.Nature.(brawler).fight().closesIn(t, o, pace)
		if m.rest == 0 && t.reaches(o) && t.sees(o) {
			m.rest = strikePause
			t.plan(deed{do: strikes, other: o.ID})
		}
	}
	return g
}
