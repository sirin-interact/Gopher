package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	wolfArmor key.Key = "minecraft:wolf_armor"
	wolfScute key.Key = "minecraft:armadillo_scute"

	wolfPatch  = 8 // points that a scute mends
	wolfChips  = 20
	wolfSpread = 0.2
)

// wolfCracks are the points left at which one sees a new crack.
var wolfCracks = [...]int32{60, 44, 20}

func wolfWears(m *Mob, slot uint8) bool {
	return slot == BodyArmor && !m.Baby() && petOf(m).owned()
}

// wolfWards finds out whether the armor takes a hit.
func wolfWards(s *Entities, _ *entity.Entity, m *Mob, h *Hit) bool {
	x := m.Nature.(*Wolf)
	x.kept, x.armed = 0, s.isItem(m.Gear[BodyArmor], wolfArmor) && !s.data.Tagged(damageTypes, "minecraft:bypasses_wolf_armor", h.Type)
	return false
}

// wolfArmors lets the armor take a hit. The hit goes on without damage, so that it still shows and pushes.
func wolfArmors(m *Mob, h *Hit) {
	if x := m.Nature.(*Wolf); x.armed {
		x.kept, h.Amount = h.Amount, 0
	}
}

// wolfArmorTakes wears off the armor by what it has kept from its wolf.
func (s *Entities) wolfArmorTakes(e *entity.Entity, m *Mob, x *Wolf) {
	armor := m.Gear[BodyArmor]
	points := int32(min(math.Ceil(float64(x.kept)), math.MaxInt32/2))
	if x.kept = 0; points <= 0 || !s.isItem(armor, wolfArmor) {
		return
	}
	was := s.env.Items.MaxDamage(armor) - s.env.Items.Damage(armor)
	left, broke, ok := s.scuffs(e, m, BodyArmor, armor, points)
	if !ok {
		return
	}
	s.rearm(e, m, BodyArmor, left)
	now := int32(0)
	if broke {
		s.shatter(e, BodyArmor) // players hear it break
	} else {
		now = s.env.Items.MaxDamage(left) - s.env.Items.Damage(left)
	}
	cracks := slices.ContainsFunc(wolfCracks[:], func(at int32) bool { return was > at && now <= at })
	if cracks {
		s.play(e, "minecraft:item.wolf_armor.crack", 1, 1, true)
	}
	if cracks || broke {
		s.wolfScatters(e)
	}
}

// wolfScatters shows chips of the armor.
func (s *Entities) wolfScatters(e *entity.Entity) {
	at := e.Body.Pos
	at.Y += float64(e.Body.Size.Height) / 2
	s.env.Audience.Watchers(e, &out.Particles{
		Type: s.data.ID("minecraft:particle_type", "minecraft:item"), Options: s.one(wolfScute), At: at,
		Spread: [3]float32{wolfSpread, wolfSpread, wolfSpread}, Speed: 0.1, Count: wolfChips,
	})
}

func (s *Entities) wolfPutsOn(c *click) bool {
	if !s.isItem(c.st, wolfArmor) || !wolfWears(c.m, BodyArmor) || c.m.Gear[BodyArmor].Count > 0 || !s.takeOne(c) {
		return false
	}
	s.equip(c.e, c.m, BodyArmor, c.st.WithCount(1))
	return true
}

func (s *Entities) wolfMends(c *click) bool {
	armor := c.m.Gear[BodyArmor]
	if !s.isItem(c.st, wolfScute) || !s.isItem(armor, wolfArmor) || s.env.Items.Damage(armor) <= 0 || !s.takeOne(c) {
		return false
	}
	s.rearm(c.e, c.m, BodyArmor, s.env.Items.WithDamage(armor, max(s.env.Items.Damage(armor)-wolfPatch, 0)))
	s.play(c.e, "minecraft:item.wolf_armor.repair", 1, 1, true)
	return true
}
