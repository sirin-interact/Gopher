package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	netherLamps    = 11 // light of blocks up to which piglins appear
	netherAnyLight = 15
	netherSight    = 16.0
	netherLeastRun = 5 * perSecond
	netherRunMore  = 15 * perSecond // at random
	netherRests    = 20             // one of so many tries to walk on
)

// netherLore is what those of the Nether know about the loaded version. It is filled at the start.
type netherLore struct {
	turns    []bool        // by type of dimension, whether piglins and hoglins become undead there
	withers  []registry.ID // that piglins hate
	everyone []registry.ID // that zoglins hate

	piglinDreads, hoglinDreads []registry.State
}

func nether() batch {
	x := &netherLore{}
	return batch{
		kinds: map[string]*species{
			"Piglin": piglins(x), "PiglinBrute": brutes(x), "ZombifiedPiglin": deadPiglins(), "Hoglin": hoglins(x), "Zoglin": zoglins(x),
		},
		learns: func(s *Entities) {
			x.turns = s.netherZombifies()
			x.withers = s.typesOf(func(_ registry.ID, x *registry.EntityType) bool { return x.Is("WitherSkeleton") || x.Is("WitherBoss") })
			x.everyone = s.typesOf(func(_ registry.ID, x *registry.EntityType) bool {
				return x.Is("Mob") && x.Class != "Zoglin" && x.Class != "Creeper" && x.Class != "Ghast"
			})
			x.piglinDreads, x.hoglinDreads = s.netherRepellents("minecraft:piglin_repellents"), s.netherRepellents("minecraft:hoglin_repellents")
		},
		alters: func(s *Entities, kinds map[string]*species) { kinds["Piglin"].gentle = s.has("minecraft:sulfur_cube") },
	}
}

// netherRepellents returns the sorted states of the blocks of a tag, without campfires that are out.
func (s *Entities) netherRepellents(tag key.Key) (list []registry.State) {
	for _, state := range s.statesOf(func(_ *registry.Block, id registry.ID) bool { return s.data.Tagged(blocks, tag, id) }) {
		if lit, ok := s.data.BlockOf(state).Value(state, "lit"); !ok || lit == "true" {
			list = append(list, state)
		}
	}
	return list
}

// netherGround lets beings appear anywhere but on nether wart blocks, up to some light of blocks.
func netherGround(most uint8) func(*worker, dice, geom.BlockPos) bool {
	return func(w *worker, _ dice, at geom.BlockPos) bool {
		below, _ := w.room.Blocks.Get(geom.BlockPos{X: at.X, Y: at.Y - 1, Z: at.Z})
		return w.s.data.BlockOf(below).Key != "minecraft:nether_wart_block" && w.lamps(at) <= most
	}
}

// netherVoice returns the sounds of a being that has only some. mood names the one that fits what it is up to when it calls.
func netherVoice(voice string, mood func(*Mob) string, has ...string) func(*Mob, string) (key.Key, float32, float32) {
	return func(m *Mob, sound string) (key.Key, float32, float32) {
		if sound == "ambient" {
			sound = mood(m)
		}
		if !slices.Contains(has, sound) {
			return "", 0, 0
		}
		return key.Key("minecraft:entity." + voice + "." + sound), 1, 1
	}
}

// netherMood is the mood of those that know no other.
func netherMood(m *Mob) string {
	if m.mind.target != 0 {
		return "angry"
	}
	return "ambient"
}

// netherHolds keeps a being after somebody whom others have chosen for it.
func netherHolds(rank int8) goal {
	return goal{rank: rank, uses: aims, begin: func(*thought) bool { return false }, stay: keeps, end: gives}
}

// netherFlight is what those know that run from somebody for a while. Natures embed it.
type netherFlight struct {
	runs int32 // ticks
	from entity.ID
}

func (x *netherFlight) flight() *netherFlight { return x }

func (x *netherFlight) runsFrom(o *entity.Entity, ticks int32) { x.runs, x.from = ticks, o.ID }

// netherFlees takes a being away from whom it runs.
func netherFlees(rank int8, pace float64) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.m.Nature.(interface{ flight() *netherFlight }).flight()
		o := t.w.room.ents.ByID(x.from)
		return x.runs > 0 && o != nil && t.netherLeaves(o.Body.Pos, pace)
	}, stay: walking, end: halts}
}

// netherLeaves starts to walk to a place that is farther from another one.
func (t *thought) netherLeaves(from geom.Vec3, pace float64) bool {
	if !t.mayLook() {
		return false
	}
	to, ok := t.place(16, 7, &from)
	return ok && between(to, from) >= between(t.b.Pos, from) && t.leave(to, pace)
}

const repelledEvery = 40 // ticks between two looks for repellents

// netherShuns keeps a being that hunts nobody away from blocks. seen hears what it found, and may be nil.
func netherShuns(rank int8, pace float64, side, up int32, states *[]registry.State, seen func(t *thought, near bool)) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		if (t.e.Age+int32(t.e.ID))/2%(repelledEvery/2) != 0 {
			return false
		}
		at, found := t.seek(side, up, *states)
		if seen != nil {
			seen(t, found)
		}
		return found && t.prey() == nil && t.netherLeaves(middle(at), pace)
	}, stay: walking, end: halts}
}

// netherRoams is stroll for those who rest only for a moment, whoever rides them and however far away all players are.
func netherRoams(rank int8, pace float64) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		if t.m.mind.dice.below(netherRests) != 0 || !t.mayLook() {
			return false
		}
		to, ok := t.place(10, 7, nil)
		return ok && t.leave(to, pace)
	}, stay: walking, end: halts}
}

// notices reports whether a being is aware of somebody, who may be hard to see.
func (t *thought) notices(o *entity.Entity) bool {
	reach := t.sight()
	if p, ok := o.Logic.(*Player); ok {
		reach = max(reach*t.visible(p), leastSight)
	}
	return between(o.Body.Pos, t.b.Pos) <= reach*reach
}

// netherGathers is gathers with another deed for what lies at the feet of a being, in every tick.
func (t *thought) netherGathers(do func(*Entities, *entity.Entity, *Mob, *deed), wants func(t *thought, st item.Stack) bool) {
	t.w.room.ents.Around(entity.Grow(t.b.Box(), itemReach, 0, itemReach), func(o *entity.Entity) bool {
		it, ok := entityLogic[*Item](o)
		if !ok || it.Delay != 0 || it.Stack.Count <= 0 || !wants(t, it.Stack) {
			return true
		}
		t.plan(deed{do: do, other: o.ID})
		return false
	})
}

// netherGrown returns the grown beings within 16 blocks that fit. It is not for workers.
func (s *Entities) netherGrown(e *entity.Entity, fits func(o *entity.Entity, m *Mob, class string) bool) (list []*entity.Entity) {
	s.roomOf(e).ents.InBox(entity.Grow(e.Body.Box(), netherSight, netherSight, netherSight), func(o *entity.Entity) bool {
		if m, ok := o.Logic.(*Mob); ok && o != e && !m.Dead() && !m.Still && !m.Baby() && fits(o, m, s.data.Entities[o.Type].Class) {
			list = append(list, o)
		}
		return true
	})
	return list
}

// netherCalls makes one of the sounds of a being.
func netherCalls(s *Entities, e *entity.Entity, _ *Mob, d *deed) { s.call(e, string(d.name)) }
