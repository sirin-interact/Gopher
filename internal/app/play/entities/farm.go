package entities

import (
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
	farmJockey  = 10  // experience for a chicken that came with a rider
	farmGroup   = 8.0 // blocks around a new being in which the others of its group are
	farmHelpers = 16  // most beings that one cry for help reaches

	farmDread key.Key = "minecraft:panic_environmental_causes"
)

// farmLitter makes some of those that appear by themselves babies.
func (s *Entities) farmLitter(e *entity.Entity, b *birth) {
	if b.why == Naturally {
		s.litter(e, farmBabies)
	}
}

// farmFollows makes a being that appears by itself next to a grown one of its type a baby.
func (s *Entities) farmFollows(e *entity.Entity, b *birth) {
	if r := s.byName[b.level.Dim.Key]; b.why == Naturally && r != nil && r.farmHas(e, farmGroup, farmGroup, false) {
		s.SetGrowth(e, -childhood)
	}
}

// farmHas reports whether there is a baby or somebody grown up of the type of a being around it.
func (r *room) farmHas(e *entity.Entity, side, up float64, baby bool) (found bool) {
	r.ents.InBox(entity.Grow(e.Body.Box(), side, up, side), func(o *entity.Entity) bool {
		m, ok := o.Logic.(*Mob)
		found = ok && o != e && o.Type == e.Type && m.Baby() == baby && !m.Dead()
		return !found
	})
	return found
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
		if s.in(r, o) && s.in(r, by) {
			s.SetTarget(o, by, ForOthers)
		}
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

// farmFalls takes something off the damage of a fall. It returns true when nothing is left.
func (s *Entities) farmFalls(h *Hit, less float32) bool {
	if !s.hurtOf(h.Type).fall {
		return false
	}
	h.Amount -= less
	return h.Amount <= 0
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
