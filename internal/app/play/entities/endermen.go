package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	endermanTires = 25 * perSecond // ticks between two moments in which it loses its target in the light of the day

	endermanShuns key.Key = "minecraft:enderman_does_not_teleport_to"
)

func altersEnderman(s *Entities, k *species) {
	k.hunts = append(k.hunts, hunts(3, "Endermite", nil))
	k.wounded, k.sound = endermanEscapes, endermanSounds
	if len(s.data.TagsOf(blocks)[endermanShuns]) == 0 {
		k.dodges = endermanInVehicle
	}
	was := k.act
	k.act = func(t *thought) {
		planned := len(t.m.deeds)
		endermanForgets(t)
		was(t)
		list := t.m.deeds[:planned]
		for _, d := range t.m.deeds[planned:] {
			if jump := d.at != (geom.Vec3{}); !jump || t.e.Vehicle == 0 && t.w.s.endermanLikes(t.w.room, t.b.Size, d.at) {
				list = append(list, d)
			}
		}
		t.m.deeds = list
	}
}

// endermanForgets lets it get away from its target in the light of the day.
func endermanForgets(t *thought) {
	if t.m.mind.target != 0 && (t.e.Age+int32(t.e.ID))%endermanTires == 0 && t.w.room.sunny && t.w.room.Open(blockAt(t.b.Pos)) {
		gives(t)
		t.jumpAway(nil)
	}
}

// endermanLikes reports whether nothing at a place keeps an enderman from jumping there.
func (s *Entities) endermanLikes(r *room, size entity.Size, at geom.Vec3) bool {
	box := size.At(at)
	box.Min.Y--
	for p := range cellsIn(box).all() {
		if state, _ := r.Blocks.Get(p); s.data.Tagged(blocks, endermanShuns, s.data.States[state].Block) {
			return false
		}
	}
	return true
}

// endermanEscapes lets it jump away from what is no being, once the hit is over, because a listener of the jump may kill it.
func endermanEscapes(_ *Entities, _ *entity.Entity, m *Mob, h *Hit) {
	if h.By == nil {
		m.deeds = append(m.deeds, deed{do: endermanFlees})
	}
}

func endermanFlees(s *Entities, e *entity.Entity, m *Mob, _ *deed) {
	if !m.Dead() {
		s.evades(e, m)
	}
}

// endermanInVehicle lets arrows bounce off one that cannot jump away.
func endermanInVehicle(_ *Entities, e *entity.Entity, _ *Mob, shot *entity.Entity, x *Projectile) bool {
	if !x.flight.arrow || e.Vehicle == 0 {
		return false
	}
	edit(shot, func(b *entity.Body) {
		b.Vel, b.Rot.Yaw = overlay(b.Vel, -bounceShare, -bounceShare, -bounceShare), between180(b.Rot.Yaw+180)
	})
	return true
}

func endermanSounds(m *Mob, sound string) (name key.Key, volume, pitch float32) {
	if sound == "ambient" && (m.Nature.(*Enderman).angry || m.mind.target != 0) {
		sound = "scream"
	}
	return key.Key("minecraft:entity.enderman." + sound), m.kind.loud, 1
}

// contents is what the block it carries gives to an axe that is gentle to it.
func (x *Enderman) contents(s *Entities, e *entity.Entity) []item.Stack {
	table := s.data.BlockOf(x.Carries).Loot
	if x.Carries == 0 || table == "" || s.env.Loot == nil || !s.rule(s.Level(e), "minecraft:mob_drops") {
		return nil
	}
	c := s.context(e, Occasion{Tool: s.with(s.one("minecraft:diamond_axe"), "minecraft:enchantments", nbt.NewCompound().Put("minecraft:silk_touch", int32(1)))})
	state := x.Carries
	c.State = &state
	drops, err := s.env.Loot.Roll(nil, table, c)
	if err != nil {
		s.warn(err)
	}
	return drops
}

func (x *Enderman) empty() { x.Carries = 0 }
