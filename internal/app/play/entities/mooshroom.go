package entities

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	mooshroomColor = "Type"
	mooshroomRed   = "red"
	mooshroomBrown = "brown"
	mooshroomTurns = 1024 // one of so many children has the other color
	mooshroomPuffs = 2    // estimate
)

// mooshroomMeals are the flowers that change the stew of a brown one, with the effect and its ticks.
var mooshroomMeals = map[key.Key]struct {
	effect key.Key
	ticks  int32
}{
	"minecraft:allium":             {"minecraft:fire_resistance", 60},
	"minecraft:azure_bluet":        {"minecraft:blindness", 220},
	"minecraft:open_eyeblossom":    {"minecraft:blindness", 220},
	"minecraft:blue_orchid":        {"minecraft:saturation", 7},
	"minecraft:dandelion":          {"minecraft:saturation", 7},
	"minecraft:golden_dandelion":   {"minecraft:saturation", 7},
	"minecraft:closed_eyeblossom":  {"minecraft:nausea", 140},
	"minecraft:cornflower":         {"minecraft:jump_boost", 100},
	"minecraft:lily_of_the_valley": {"minecraft:poison", 220},
	"minecraft:oxeye_daisy":        {"minecraft:regeneration", 140},
	"minecraft:poppy":              {"minecraft:night_vision", 100},
	"minecraft:torchflower":        {"minecraft:night_vision", 100},
	"minecraft:red_tulip":          {"minecraft:weakness", 140},
	"minecraft:orange_tulip":       {"minecraft:weakness", 140},
	"minecraft:white_tulip":        {"minecraft:weakness", 140},
	"minecraft:pink_tulip":         {"minecraft:weakness", 140},
	"minecraft:wither_rose":        {"minecraft:wither", 140},
}

func mooshroomKind(cow *species) *species {
	k := cow.like("cow")
	k.shears, k.uses, k.sound = mooshroomShears, mooshroomUses, mooshroomSound
	k.spawns, k.born, k.bears = onBlocks("minecraft:mooshrooms_spawnable_on"), mooshroomBorn, mooshroomBears
	return k
}

func mooshroomColorOf(e *entity.Entity) string {
	if name, _ := e.Extra.String(mooshroomColor); name == mooshroomBrown {
		return mooshroomBrown
	}
	return mooshroomRed
}

func mooshroomOther(color string) string {
	if color == mooshroomBrown {
		return mooshroomRed
	}
	return mooshroomBrown
}

func mooshroomBorn(s *Entities, e *entity.Entity, _ *Mob, b *birth) {
	e.Extra.Put(mooshroomColor, mooshroomRed)
	s.farmLitter(e, b)
}

func mooshroomBears(s *Entities, child, a, b *entity.Entity) {
	color, other := mooshroomColorOf(a), mooshroomColorOf(b)
	if color != other && s.rand.IntN(2) == 0 || color == other && s.rand.IntN(mooshroomTurns) == 0 {
		color = mooshroomOther(color)
	}
	child.Extra.Put(mooshroomColor, color)
}

// --- what players do with them ------------------------------------------------------------------------------------------

func mooshroomUses(s *Entities, c *click) (done, swings bool) {
	// Babies ate flowers for their first stew until golden dandelions came.
	if c.st.Count <= 0 || c.m.Baby() && s.data.ID(itemTypes, "minecraft:golden_dandelion") != registry.None {
		return false, false
	}
	meal, ok := mooshroomMeals[s.data.Items[c.st.Item].Key]
	if !ok || mooshroomColorOf(c.e) != mooshroomBrown {
		return false, false
	}
	if stew, _ := c.e.Extra.List(savedStew); stew.Len() > 0 {
		s.mooshroomPuff(c.e, "minecraft:smoke", mooshroomPuffs)
		return true, false
	}
	if !s.takeOne(c) {
		return true, false
	}
	c.e.Extra.Put(savedStew, nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", string(meal.effect)).Put("duration", meal.ticks)))
	s.play(c.e, "minecraft:entity.mooshroom.eat", 2, 1, true)
	return true, true
}

func (s *Entities) mooshroomPuff(e *entity.Entity, particle key.Key, count int32) {
	at := e.Body.Pos
	at.Y += float64(e.Body.Size.Height) / 2
	s.env.Audience.Watchers(e, &out.Particles{Type: s.data.ID("minecraft:particle_type", particle), At: at, Count: count})
}

// mooshroomShears leaves a cow and some mushrooms.
func mooshroomShears(s *Entities, e *entity.Entity, m *Mob, by *Shears) bool {
	if m.Baby() {
		return false
	}
	r := s.roomOf(e)
	// The table that picks one by color asks for a component that no being answers.
	by.Drops = s.roll(e, key.Key("minecraft:shearing/mooshroom/"+mooshroomColorOf(e)), Occasion{Tool: by.Tool})
	if !s.env.Listener.Shearing(e, by) {
		return false
	}
	health := m.Health
	cow := s.turnInto(e, m, s.Types.ID("minecraft:cow"), Sheared)
	if cow == nil {
		return false
	}
	s.SetHealth(cow, health)
	s.play(cow, "minecraft:entity.mooshroom.shear", 1, 1, true)
	s.noise(cow, noise.Shear)
	s.mooshroomPuff(cow, "minecraft:explosion", 1)
	up := cow.Body.Pos
	up.Y++
	spread := func() float64 { return (s.rand.Float64() - s.rand.Float64()) * 0.1 }
	for _, st := range by.Drops {
		s.shed(cow, r.Level, up, geom.Vec3{X: spread(), Y: s.rand.Float64() * 0.05, Z: spread()}, st)
	}
	return true
}

func mooshroomSound(m *Mob, sound string) (name key.Key, volume, pitch float32) {
	if sound == "eat" {
		return "minecraft:entity.mooshroom.eat", 1, 1
	}
	return key.Key("minecraft:entity.cow." + sound), m.kind.loud, 1
}
