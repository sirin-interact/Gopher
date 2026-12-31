package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	endermanRage     = 20 * perSecond
	endermanRageMore = 19*perSecond + 1 // at random
	endermanHunts    = 30 * perSecond   // ticks for which it bears the light of the day, from its birth or since it has another target
	endermanTires    = 25               // it then jumps away in one of so many ticks
	endermanBears    = 10               // one of so many hits does not make it try to jump away

	endermanShuns key.Key = "minecraft:enderman_does_not_teleport_to"
)

func altersEnderman(s *Entities, k *species) {
	k.hunts = append(k.hunts, hunts(3, "Endermite", nil))
	k.recoils, k.sound, k.unmoved = endermanEscapes, endermanSounds, true
	stubborn := len(s.data.TagsOf(blocks)[endermanShuns]) == 0
	if stubborn {
		k.dodges = endermanInVehicle
	}
	k.ducks = func(s *Entities, e *entity.Entity, m *Mob, src *Source) bool {
		if !s.flyingAt(src) {
			return false
		}
		away := s.evades(e, m) || stubborn
		if stubborn && alive(e) && s.Types.Info(src.Direct.Type).Class == "SmallFireball" { // it has caught fire before it can jump
			s.Ignite(e, scorchTicks)
		}
		return away
	}
	was := k.act
	k.act = func(t *thought) {
		t.m.Nature.(*Enderman).rages(t)
		endermanShunsDay(t)
		was(t)
	}
}

// endermanKeeps is keeps for one that hunts a player through walls, at any distance and into other levels.
func endermanKeeps(t *thought) bool {
	if p := t.w.s.PlayerByID(t.m.mind.target); p != nil {
		return t.fair(p.Entity) != nil
	}
	return keeps(t)
}

// rages keeps it angry for as long as it has a target, and some time longer.
func (x *Enderman) rages(t *thought) {
	m, now := &t.m.mind, t.w.s.now(t.w.room.Level, t.e)
	if m.target != 0 {
		o := t.w.room.ents.ByID(m.target)
		if p := t.w.s.PlayerByID(m.target); p != nil {
			o = p.Entity
		}
		if o != nil {
			x.ragesOn(t, now, endermanRage+m.dice.below(endermanRageMore), o)
		}
		return
	}
	if !x.raging(now) {
		x.calmsDown()
		return
	}
	for _, p := range t.w.s.Players() {
		if p.UUID == x.At && (p.Abilities.Invulnerable || p.Mode == Spectator || p.Dead() && t.w.s.rule(t.w.room.Level, "minecraft:forgive_dead_players")) {
			x.calmsDown()
		}
	}
}

// endermanShunsDay lets it jump about in the light of the day. It then forgets whom it hunts.
func endermanShunsDay(t *thought) {
	x, m := t.m.Nature.(*Enderman), &t.m.mind
	if x.hunting++; x.was != m.target {
		x.was, x.hunting = m.target, 0
	}
	if x.hunting >= endermanHunts && t.w.room.sunny && t.w.room.Open(blockAt(t.b.Pos)) && m.dice.below(endermanTires) == 0 {
		gives(t)
		t.jumpAway(nil, FromDaylight)
	}
}

// endermanLikes reports whether nothing at a place keeps an enderman from jumping there.
func (s *Entities) endermanLikes(r *room, size entity.Size, at geom.Vec3) bool {
	if s.has("minecraft:cushion") && !r.border.holds(at) { // up to 26.2 they pass the border
		return false
	}
	return !s.shunned(r, size, at, endermanShuns)
}

// shunned reports whether something at a place or right below it has a tag. No block has one that the version does not know.
func (s *Entities) shunned(r *room, size entity.Size, at geom.Vec3, tag key.Key) bool {
	list := s.data.TagsOf(blocks)[tag]
	box := size.At(at)
	box.Min.Y--
	for p := range cellsIn(box).all() {
		if state, _ := r.Blocks.Get(p); isOne(list, s.data.States[state].Block) {
			return true
		}
	}
	return false
}

// endermanEscapes lets it try to jump away from nearly each hit of what is no being, also when that comes too soon to hurt.
func endermanEscapes(s *Entities, e *entity.Entity, m *Mob, h *Hit) {
	if _, thrown := entityLogic[*Projectile](h.Direct); thrown && h.Type == s.Damage(indirectMagic).Type && !s.flyingAt(&h.Source) {
		s.evades(e, m) // a bottle of water hurts, but it does not stay for more
		return
	} else if h.By != nil || s.rand.IntN(endermanBears) == 0 {
		return
	}
	from := FromHarm
	if h.Type == s.Damage(drowning).Type {
		from = FromWater
	}
	if s.env.Listener.Escaping(e, from) && alive(e) && !m.Dead() {
		s.flees(e)
	}
}

// flyingAt reports whether an enderman jumps away from what hits it before that can hurt: from all shots and thrown things but water.
func (s *Entities) flyingAt(src *Source) bool {
	x, ok := entityLogic[*Projectile](src.Direct)
	if !ok || src.Type != s.Damage(indirectMagic).Type {
		return s.data.Tagged(damageTypes, "minecraft:is_projectile", src.Type)
	}
	list, _ := s.potionIn(x.Item, 1)
	return len(list) > 0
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
	if sound == "ambient" && m.mind.target != 0 {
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
