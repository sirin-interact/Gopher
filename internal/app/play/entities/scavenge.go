package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	scavengers = 0.55 // share of the undead that pick things up where the world is hardest
	mayGather  = "CanPickUpLoot"
)

// scavenges lets some new beings pick up what lies around.
func (s *Entities) scavenges(e *entity.Entity, b *birth, all bool) {
	if s.rand.Float32() < scavengers*b.hard || all {
		e.Extra.PutBool(mayGather, true)
	}
}

func skeletonGains(s *Entities, e *entity.Entity, _ *Mob, b *birth) {
	s.scavenges(e, b, s.rooms[b.level.Index].set.BonesTake)
}

// takesGear looks for what lies at the feet of a being that may pick things up. Those that are choosy do so in their own ways.
func (t *thought) takesGear() {
	m := t.m
	if m.kind != nil && m.kind.choosy || m.Dull || !t.w.room.griefs || t.w.room.ents.Count(t.w.s.known.item) == 0 {
		return
	}
	if may, _ := t.e.Extra.Bool(mayGather); !may {
		return
	}
	t.w.items(entity.Grow(t.b.Box(), itemReach, 0, itemReach), func(o *entity.Entity, it *Item) bool {
		if it.forMobs(o) {
			if _, ok := t.w.s.gearPlace(t.e, m, it.Stack); ok {
				t.plan(deed{do: takesGear, other: o.ID})
			}
		}
		return true
	})
}

// takesGear takes something off the ground that a being can use better than what it has, even if it does nothing else by itself.
func takesGear(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	o := s.roomOf(e).ents.ByID(d.other)
	it, ok := entityLogic[*Item](o)
	if !ok || !alive(o) {
		return
	}
	slot, ok := s.gearPlace(e, m, it.Stack)
	if !ok {
		return
	}
	count := int32(1)
	if slot == MainHand {
		count = it.Stack.Count
	}
	if got := s.snatch(e, m, o, it, count); got.Count > 0 {
		s.equip(e, m, slot, got)
	}
}

// gearPlace returns where a being would put something on. It takes armor that is no better than its own into its hand.
func (s *Entities) gearPlace(e *entity.Entity, m *Mob, st item.Stack) (slot uint8, ok bool) {
	if may, _ := e.Extra.Bool(mayGather); !may || st.Count <= 0 || s.scorns(e, m, st) {
		return 0, false
	}
	if part := s.compoundPart(st, wornPart); part != nil {
		name, _ := part.String("slot")
		switch name {
		case gearNames[OffHand]:
			return OffHand, m.Gear[OffHand].Count <= 0
		case gearNames[Saddle]:
			return Saddle, m.Gear[Saddle].Count <= 0 && s.suits(e, m, Saddle, part)
		case gearNames[BodyArmor]:
			if !s.suits(e, m, BodyArmor, part) {
				return 0, false
			} else if s.outdoes(m, BodyArmor, st) {
				return BodyArmor, true
			}
		case gearNames[Feet], gearNames[Legs], gearNames[Chest], gearNames[Head]:
			for slot := Feet; slot <= Head; slot++ {
				if gearNames[slot] == name && s.outdoes(m, slot, st) {
					return slot, true
				}
			}
		default:
			return 0, false
		}
	}
	return MainHand, s.outdoes(m, MainHand, st)
}

// suits reports whether an animal puts on by itself what is made for its back. Only donkeys, mules and nautiluses must be tame for that.
func (s *Entities) suits(e *entity.Entity, m *Mob, slot uint8, about *nbt.Compound) bool {
	kind := &s.data.Entities[e.Type]
	shy := kind.Is("AbstractNautilus") || slot == Saddle && kind.Is("AbstractChestedHorse")
	if !s.fitsOn(about, e) {
		return false
	}
	if shy {
		return m.wears(slot)
	}
	return !m.Baby() || slot != Saddle || m.puts(slot)
}

// scorns reports whether a being never takes something.
func (s *Entities) scorns(e *entity.Entity, m *Mob, st item.Stack) bool {
	in := func(tag key.Key) bool { return s.data.Tagged(itemTypes, tag, st.Item) }
	about := &s.data.Entities[e.Type]
	switch {
	case about.Is("AbstractSkeleton"):
		return in("minecraft:spears") || about.Class == "WitherSkeleton" && in("minecraft:wither_skeleton_disliked_weapons")
	case about.Class == "Drowned" && in("minecraft:spears"), about.Is("Zombie") && about.Class != "ZombifiedPiglin" && s.isItem(st, "minecraft:glow_ink_sac"):
		return true
	}
	return m.Baby() && e.Vehicle != 0 && in("minecraft:eggs")
}

// outdoes reports whether something is better than what a being has in one of its slots.
func (s *Entities) outdoes(m *Mob, slot uint8, st item.Stack) bool {
	was := m.Gear[slot]
	if was.Count <= 0 {
		return true
	}
	worth := [...]registry.ID{s.known.armor, s.known.toughness}
	if slot == MainHand {
		if m.kind == nil { // as of withers
		} else if a, b := s.data.Tagged(itemTypes, m.kind.likes, st.Item), s.data.Tagged(itemTypes, m.kind.likes, was.Item); a != b {
			return a
		}
		worth = [...]registry.ID{s.known.attackDamage, registry.None}
	} else if s.env.Spells.Binds(was) {
		return false
	}
	for _, id := range worth {
		if a, b := s.gives(st, slot, id), s.gives(was, slot, id); a != b {
			return a > b
		}
	}
	return s.finer(st, was)
}

// finer reports whether something is in a better state than something as good: more enchantments, less wear, or a name.
func (s *Entities) finer(st, was item.Stack) bool {
	if a, b := s.spellsOn(st), s.spellsOn(was); a != b {
		return a > b
	}
	if a, b := s.env.Items.Damage(st), s.env.Items.Damage(was); a != b {
		return a < b
	}
	return s.part(st, namePart) != nil && s.part(was, namePart) == nil
}

// gives returns how much of an attribute something adds in a slot.
func (s *Entities) gives(st item.Stack, slot uint8, id registry.ID) (points float64) {
	for _, m := range s.modifiersOf(st) {
		if m.id == id && m.slots>>slot&1 != 0 {
			points += m.Amount
		}
	}
	return points
}

func (s *Entities) spellsOn(st item.Stack) int {
	if s.smith.spells == nil {
		return 0
	}
	return len(s.smith.spells.Attached(st))
}

// Weapons that beings take in place of all others.
const (
	skeletonLikes key.Key = "minecraft:skeleton_preferred_weapons"
	drownedLikes  key.Key = "minecraft:drowned_preferred_weapons"
	frostLikes    key.Key = "minecraft:frostbite_preferred_weapons"
)
