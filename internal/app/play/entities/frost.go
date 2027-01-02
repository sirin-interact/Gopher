package entities

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	freezing   key.Key = "minecraft:freeze"
	frostSpeed key.Key = "minecraft:powder_snow" // modifier
	frostLock          = "Paper.FreezeLock"      // saved while a plugin keeps the frost as it is

	frozenAt   = 140 // ticks in powder snow
	thaws      = 2   // ticks of that in every tick outside
	frostEvery = 40  // ticks between two bites of the frost
	frostHurts = 1
	frostBites = 1.5            // points of damage by the effect
	frostSlows = float32(-0.05) // blocks per tick for somebody who is frozen
)

// treadsSnow are the beings that powder snow carries.
const treadsSnow key.Key = "minecraft:powder_snow_walkable_mobs"

// rules reports whether a tag that only some versions have names something. In the others a pack may use the name for anything.
func (s *Entities) rules(registry, tag key.Key, id registry.ID) bool {
	return s.data.Knows(registry, tag) && s.data.Tagged(registry, tag, id)
}

func (s *Entities) readFrost() {
	s.warmed, s.snowfeet = make([]bool, len(s.data.Entities)), make([]bool, len(s.data.Entities))
	for i := range s.warmed {
		s.snowfeet[i] = s.data.Tagged(entityTypes, treadsSnow, registry.ID(i))
		for _, tag := range [...]key.Key{"minecraft:immune_to_freezing", "minecraft:freeze_immune_entity_types"} {
			s.warmed[i] = s.warmed[i] || s.data.Tagged(entityTypes, tag, registry.ID(i))
		}
	}
}

// Treads reports whether powder snow carries a being because of its kind.
func (s *Entities) Treads(e *entity.Entity) bool { return s.snowfeet[e.Type] }

// freezes reports whether a being can freeze: some never do, and leather keeps the others warm.
func (s *Entities) freezes(e *entity.Entity, l *Living) bool {
	if s.warmed[e.Type] {
		return false
	}
	for slot, st := range l.Gear {
		if uint8(slot) != MainHand && uint8(slot) != OffHand && uint8(slot) != Saddle && st.Count > 0 && s.data.Tagged(itemTypes, "minecraft:freeze_immune_wearables", st.Item) {
			return false
		}
	}
	return true
}

// chilly reports whether anything has to be done about the frost on a being.
func (s *Entities) chilly(e *entity.Entity, l *Living, snowed bool) bool {
	ticks, _ := e.Meta[s.known.frozen].(int32)
	return snowed || ticks > 0 || len(l.ailments) > 0 && l.Effect(s.known.freezing) > 0
}

// chill is what powder snow and the effect of the same kind do to a being in a tick.
func (s *Entities) chill(e *entity.Entity, l *Living, snowed bool) {
	was, _ := e.Meta[s.known.frozen].(int32)
	freezes := s.freezes(e, l)
	cold, hurts := int32(0), float32(frostHurts)
	if snowed {
		cold++
	}
	if l.Effect(s.known.freezing) > 0 && l.Fire <= 0 && l.fluids.Lava <= 0 {
		cold, hurts = cold+1, frostBites
	}
	ticks := max(was-thaws, 0)
	if cold > 0 && freezes {
		ticks = max(min(was+cold, frozenAt), was)
	}
	if ticks != was && frostLocked(e) {
		ticks = was
	}
	if ticks != was {
		e.SetInt(s.known.frozen, ticks)
	}
	if share := float32(min(ticks, frozenAt)) / frozenAt; share > 0 {
		l.Modify(s.known.speed, out.Modifier{Key: frostSpeed, Amount: float64(frostSlows * share)}, false)
	} else {
		l.Unmodify(s.known.speed, frostSpeed)
	}
	if ticks >= frozenAt && freezes && e.Age%frostEvery == 0 {
		s.Hurt(e, s.Damage(freezing), hurts)
	}
}

// frostLocked reports whether the ticks in the cold stay as they are. They hurt and slow down all the same.
func frostLocked(e *entity.Entity) bool {
	saved := e.Extra
	if p, ok := e.Logic.(*Player); ok {
		saved = p.data
	}
	locked, _ := saved.Bool(frostLock)
	return locked
}

func chills(s *Entities, e *entity.Entity, m *Mob, d *deed) { s.chill(e, &m.Living, d.n > 0) }

// melts lets a burning being fall through powder snow, which puts out its fire.
func (s *Entities) melts(e *entity.Entity, at geom.BlockPos) {
	if _, ok := e.Logic.(*Player); !ok && !s.rule(s.Level(e), "minecraft:mob_griefing") {
		return
	}
	l := s.Level(e)
	if snow, _ := l.Blocks.Get(at); s.change(e, at, 0) {
		s.happen(l, at, "PARTICLES_AND_SOUND_DESTROY_BLOCK", int32(snow))
	}
}

func meltsSnow(s *Entities, e *entity.Entity, _ *Mob, d *deed) { s.melts(e, blockAt(d.at)) }

// soaked reports whether rain falls on a being.
func (s *Entities) soaked(r *room, b *entity.Body) bool {
	if !r.raining {
		return false
	}
	head := b.Pos
	head.Y += float64(b.Size.Height)
	return s.rained(r, blockAt(b.Pos)) || s.rained(r, blockAt(head))
}
