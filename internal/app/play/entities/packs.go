package entities

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// What mounts wear and carry.

const (
	mountChest  key.Key = "minecraft:chest"
	mountSaddle key.Key = "minecraft:entity.horse.saddle" // sound of a saddle that says nothing else

	nautilusSaddle    key.Key = "minecraft:item.nautilus_saddle_equip"
	nautilusSaddleWet key.Key = "minecraft:item.nautilus_saddle_underwater_equip"

	mostLlama = 5 // points of strength
)

// saddleSounds are how saddles sound on those that are no horses.
var saddleSounds = map[string]struct {
	name          key.Key
	volume, pitch float32
}{
	"Pig":       {"minecraft:entity.pig.saddle", 0.5, 1},
	"Strider":   {"minecraft:entity.strider.saddle", 0.5, 1},
	"Camel":     {"minecraft:entity.camel.saddle", 0.5, 0.8},
	"CamelHusk": {"minecraft:entity.camel_husk.saddle", 1, 1},

	"Nautilus": {nautilusSaddle, 1, 1}, "ZombieNautilus": {nautilusSaddle, 1, 1},
}

// mountTame reports whether a mount lets others put something on it.
func mountTame(m *Mob) bool {
	x, ok := m.Nature.(interface{ self() *Steed })
	return !ok || x.self().tame()
}

// mountSlot returns where a mount could put on an item now.
func (s *Entities) mountSlot(c *click) (slot uint8, ok bool) {
	about := s.compoundPart(c.st, wornPart)
	place, _ := about.String("slot")
	i := slices.Index(gearNames[:], place)
	if i != int(Saddle) && i != int(BodyArmor) || c.m.Baby() || c.m.Gear[i].Count > 0 || !s.fitsOn(about, c.e) {
		return 0, false
	}
	return uint8(i), true
}

// mountDress puts armor or a carpet on a mount. harness does that with everything that says of itself that a click puts it on.
func (s *Entities) mountDress(c *click, slot uint8) (done, swings bool) {
	if on, _ := s.compoundPart(c.st, wornPart).Bool("equip_on_interact"); on {
		return false, false
	}
	if !s.takeOne(c) {
		return true, false
	}
	s.equip(c.e, c.m, slot, c.st.WithCount(1))
	return true, true
}

// mountShorn reports whether shears take something off a mount. One that somebody rides keeps everything.
func (s *Entities) mountShorn(c *click) bool {
	return len(c.e.Riders) == 0 && s.isItem(c.st, "minecraft:shears") && slices.ContainsFunc(c.m.Gear[BodyArmor:Saddle+1], func(st item.Stack) bool {
		can, _ := s.compoundPart(st, wornPart).Bool("can_be_sheared")
		return can
	})
}

// saddles returns how a saddle sounds on a being.
func (s *Entities) saddles(e *entity.Entity, slot uint8, name key.Key) (own key.Key, volume, pitch float32) {
	x, ok := saddleSounds[s.data.Entities[e.Type].Class]
	if !ok || slot != Saddle || name != mountSaddle && s.has("minecraft:frostbite") {
		return name, 1, 1
	}
	if m, _ := e.Logic.(*Mob); x.name == nautilusSaddle && m != nil && m.fluids.Water > 0 {
		x.name = nautilusSaddleWet
	}
	return x.name, x.volume, x.pitch
}

// mountDropsGear lets a dying mount drop what it wears for sure, also when no player has put it on.
func mountDropsGear(e *entity.Entity, m *Mob) {
	chances, _ := e.Extra.Compound(savedChances)
	for _, slot := range [...]uint8{BodyArmor, Saddle} {
		if !chances.Has(gearNames[slot]) && m.Gear[slot].Count > 0 {
			SetDropChance(e, slot, alwaysDropped)
		}
	}
}

// --- chests -------------------------------------------------------------------------------------------------------------

// packable reports whether a mount can carry a chest, and chested whether it does.
func (s *Entities) packable(e *entity.Entity) bool {
	return s.Types.Info(e.Type).Is("AbstractChestedHorse")
}

func (s *Entities) chested(e *entity.Entity) bool {
	has, _ := e.Extra.Bool(savedChested)
	return has && s.packable(e)
}

// packs gives a mount a chest. It is false for one that has one, or carries none.
func (x *Steed) packs(s *Entities, e *entity.Entity, m *Mob) bool {
	if !s.packable(e) || s.chested(e) || !x.tame() || m.Baby() {
		return false
	}
	e.Extra.PutBool(savedChested, true)
	m.Stays = true
	m.Nature.show(s, e)
	return true
}

func (x *Steed) takesChest(s *Entities, e *entity.Entity, m *Mob) bool {
	if !x.packs(s, e, m) {
		return false
	}
	if s.has("minecraft:frostbite") {
		s.steedClasps(e, m)
	}
	return true
}

func (s *Entities) steedClasps(e *entity.Entity, m *Mob) {
	s.play(e, key.Key("minecraft:entity."+m.kind.voice+".chest"), 1, s.voice(), true)
}

func (x *Steed) shares() bool { return x.tame() }
