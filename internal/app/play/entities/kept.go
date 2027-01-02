package entities

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	savedFleeting    = "Gopher.Fleeting"
	savedKeepsLevels = "Gopher.KeepsLevels" // of somebody who is dead
	savedLegacy      = "Gopher.Legacy"
	savedNoPotion    = "Gopher.NoPotion" // of wandering traders
	savedNoMilk      = "Gopher.NoMilk"
	savedHomely      = "Gopher.StaysPut" // of cubes
	savedFriction    = "Gopher.Friction"
	savedInPeace     = "Gopher.VanishesInPeace"
	savedTrident     = "Gopher.TridentDamage"
)

// SetFriction decides whether the air and the ground slow an entity down. Players stay as they are.
func SetFriction(e *entity.Entity, v entity.Verdict) {
	e.Friction = v
	if _, ok := e.Logic.(*Player); !ok {
		keepVerdict(e, savedFriction, v)
	}
}

// SetInPeace decides whether a being vanishes in peaceful worlds. It reports false for what is no being.
func SetInPeace(e *entity.Entity, v entity.Verdict) bool {
	m, ok := e.Logic.(*Mob)
	if ok {
		m.InPeace = v
		keepVerdict(e, savedInPeace, v)
	}
	return ok
}

func keepVerdict(e *entity.Entity, name string, v entity.Verdict) {
	if v == entity.Unsaid {
		e.Extra.Delete(name)
		return
	}
	if e.Extra == nil {
		e.Extra = nbt.NewCompound()
	}
	e.Extra.PutBool(name, v == entity.Always)
}

func verdictIn(c *nbt.Compound, name string) entity.Verdict {
	switch on, said := c.Bool(name); {
	case !said:
		return entity.Unsaid
	case on:
		return entity.Always
	}
	return entity.Never
}

// Fleeting reports whether an entity goes for good together with its chunk, because a plugin wants it so. Whoever freezes the
// entities of a chunk leaves it out.
func Fleeting(e *entity.Entity) bool {
	switch x := e.Logic.(type) {
	case *Bolt:
		return true
	case *Item:
		if x.Stack.Count <= 0 { // somebody has just taken it
			return true
		}
	}
	v, _ := e.Extra.Bool(savedFleeting)
	_, hook := e.Logic.(*Bobber) // it has no saved form
	return v || hook
}

func SetFleeting(e *entity.Entity, on bool) {
	if !on {
		e.Extra.Delete(savedFleeting)
		return
	}
	if e.Extra == nil {
		e.Extra = nbt.NewCompound()
	}
	e.Extra.PutBool(savedFleeting, true)
}

// Kept returns the saved keys of the player that nobody here models. Whoever changes one of them has it saved.
func (p *Player) Kept() *nbt.Compound {
	if p.data == nil {
		p.data = nbt.NewCompound()
	}
	return p.data
}

// Modifiers returns what changes the base of an attribute.
func (a *Attributes) Modifiers(id registry.ID) []out.Modifier {
	x := a.find(id)
	if x == nil {
		return nil
	}
	list := make([]out.Modifier, len(x.mods))
	for i, m := range x.mods {
		list[i] = m.Modifier
	}
	return list
}

// Pause returns the ticks in which hits count less.
func (l *Living) Pause() int32         { return l.pause }
func (l *Living) SetPause(ticks int32) { l.pause = max(ticks, 0) }

// MostPause returns the ticks after a hit in which others count less.
func (l *Living) MostPause() int32 {
	if l.Shock == 0 {
		return hurtPause
	}
	return max(l.Shock, 0)
}

// MostAir returns the air of a being that has not been under water for a while.
func (l *Living) MostAir() int32 {
	if l.Lungs > 0 {
		return l.Lungs
	}
	return fullAir
}

func (l *Living) LastHurt() float32     { return l.lastHurt }
func (l *Living) SetLastHurt(v float32) { l.lastHurt = v }

// Attacker returns who hurt a being last, or 0.
func (l *Living) Attacker() entity.ID { return l.attacker }

// ByPlayer reports whether e leaves what only players and their wolves get when it dies now.
func (l *Living) ByPlayer(e *entity.Entity) bool {
	return l.slayer != (entity.UUID{}) && e.Age-l.slainAt < blameTicks
}

// Credited returns the last player who hurt e within five seconds, or whose wolf did, or nil. It gets the kill, whatever e dies of.
func (s *Entities) Credited(e *entity.Entity) *entity.Entity {
	l := LivingOf(e)
	if l == nil || l.slayer == (entity.UUID{}) || e.Age-l.DeadFor-l.slainAt > blameTicks {
		return nil
	}
	return s.inGame(l.slayer)
}

// Killer returns whom the death of e counts for: that player, otherwise who gave the last blow, or an earlier one, or nil.
func (s *Entities) Killer(e *entity.Entity, last *Source) *entity.Entity {
	if p := s.Credited(e); p != nil {
		return p
	}
	if l := LivingOf(e); last.By == nil && l != nil {
		return s.culprit(e, l)
	}
	return last.By
}

// inGame returns a player who is in the game, or nil.
func (s *Entities) inGame(who entity.UUID) *entity.Entity {
	if p := s.PlayerByUUID(who); p != nil {
		return p.Entity
	}
	return nil
}

// AttackerOf returns the last being that hurt e, which commands know for five seconds and in every dimension, or nil.
func (s *Entities) AttackerOf(e *entity.Entity) *entity.Entity {
	l := LivingOf(e)
	if l == nil || l.hurtBy == (entity.UUID{}) || e.Age-l.hurtAt > blameTicks {
		return nil
	}
	by := s.anyone(l.hurtBy)
	if b := LivingOf(by); b != nil && b.DeadFor > 0 {
		return nil
	}
	return by
}

// anyone finds somebody in any level, or returns nil.
func (s *Entities) anyone(id entity.UUID) *entity.Entity {
	for _, r := range s.rooms {
		if r == nil {
			continue
		}
		if e := r.ents.ByUUID(id); alive(e) {
			return e
		}
	}
	return nil
}

// Culprit returns who gets the credit when e dies now, or nil.
func (s *Entities) Culprit(e *entity.Entity) *entity.Entity { return s.culprit(e, LivingOf(e)) }

// Blame makes by the one who gets the credit when e dies soon. Nil takes the credit away.
func Blame(e, by *entity.Entity) {
	l := LivingOf(e)
	if l == nil {
		return
	}
	l.attacker, l.byPlayer = 0, false
	l.blame(e, by)
	l.slayer, _ = Backer(by)
	l.slainAt = e.Age
}

// Fluids returns what the being stood in at its last tick.
func (l *Living) Fluids() entity.Immersion { return l.fluids }

// succeeds takes over what no file has from the state that a being had before.
func (l *Living) succeeds(was *Living) {
	l.pause, l.lastHurt, l.scared, l.handles = was.pause, was.lastHurt, was.scared, was.handles
	l.attacker, l.byPlayer, l.blamedAt = was.attacker, was.byPlayer, was.blamedAt
	l.struck, l.struckAt = was.struck, was.struckAt
	l.fight, l.clung, l.cushion, l.dropped, l.fluids = was.fight, was.clung, was.cushion, was.dropped, was.fluids
	l.Aloof, l.excepted, l.Lungs, l.Shock, l.Shrugs = was.Aloof, was.excepted, was.Lungs, was.Shock, was.Shrugs
	l.Jumping, l.jumpWait, l.tread, l.hisses, l.afoot = was.Jumping, was.jumpWait, was.tread, was.hisses, was.afoot
	l.ArrowCooldown, l.StingerCooldown, l.leaving, l.life = was.ArrowCooldown, was.StingerCooldown, was.leaving, was.life
	l.keepsFall, l.felt = was.keepsFall, was.felt
	l.passOn(&was.Attributes)
	l.goOn(was)
}

// resumes is succeeds for what only mobs have. Their nature stays, as windows, goals and others hold on to it.
func (m *Mob) resumes(s *Entities, was *Mob) {
	m.mind, m.clings, m.seated, m.reins, m.swung, m.grasped = was.mind, was.clings, was.seated, was.reins, was.swung, was.grasped
	m.fed, m.meal, m.thriving, m.dusted = was.fed, was.meal, was.thriving, was.dusted
	m.ground, m.grip, m.inhaled, m.jumpNext, m.hopped = was.ground, was.grip, was.inhaled, was.jumpNext, was.hopped
	m.went, m.dry, m.dives, m.Calm, m.Parts = was.went, was.dry, was.dives, was.Calm, was.Parts
	m.limb = was.limb
	if !s.has("minecraft:frostbite") {
		m.dash = was.dash
	}
	if m.Nature != nil && was.Nature != nil {
		was.Nature.rereads(s, m.Nature)
		m.Nature = was.Nature
	}
}

// Rewrite gives an entity the state that c describes. Its identity, its place and its riders stay.
func (s *Entities) Rewrite(e *entity.Entity, c *nbt.Compound) error {
	last := s.last
	fresh, err := s.revive(c)
	s.last = last // it never comes into the world: the next being gets its number
	if err != nil {
		return err
	}
	if fresh.Type != e.Type {
		return fmt.Errorf("%s cannot turn into %s", s.Types.Info(e.Type).Key, s.Types.Info(fresh.Type).Key)
	}
	if it, ok := fresh.Logic.(*Item); ok && it.Stack.Count <= 0 && alive(e) {
		return errNoItem
	}
	var claims [claimKinds]Spot
	if x := villagerOf(e); x != nil {
		claims = x.Mind.spots()
	}
	now := bodyOf(fresh)
	mob := now != nil
	if was := bodyOf(e); mob && was != nil {
		settlesJob(s, fresh, was.Nature, now.Nature)
	}
	if was, now := LivingOf(e), LivingOf(fresh); was != nil && now != nil {
		if was.listed == e {
			now.listed = e
		}
		now.succeeds(was)
		loadWronged(e, now, c)
	}
	if was, ok := e.Logic.(*Mob); ok {
		now := fresh.Logic.(*Mob)
		if now.resumes(s, was); now.Nature != nil {
			now.Nature.show(s, fresh)
		}
	}
	for i, v := range fresh.Meta {
		if v == nil && (e.Meta[i] == nil || (mob || isVessel(e)) && s.unsaid[e.Type][i]) {
			continue
		}
		if was, ok := e.Meta[i].(int8); ok && mob && entity.Slot(i) == s.known.flags {
			now, _ := v.(int8)
			v = int8(uint8(now) | uint8(was)&movingFlags)
		}
		e.Replace(entity.Slot(i), v)
	}
	if h, ok := e.Logic.(*Bobber); ok {
		fresh.Logic = h // it has no saved form
	}
	if left, ok := e.Extra.List(passengers); ok {
		fresh.Extra.Put(passengers, left)
	} else {
		fresh.Extra.Delete(passengers)
	}
	if was, now := cargoOf(e), cargoOf(fresh); was != nil && now != nil {
		now.takeOver(s, was)
	}
	if was, ok := e.Logic.(*Cart); ok && was.order != nil {
		fresh.Logic.(*Cart).order = orderOf(c, was.order.Command)
	}
	if was, now := missileOf(e), missileOf(fresh); was != nil && now != nil {
		aim, _ := e.Extra.Get(savedAim)
		if to, _ := fresh.Extra.Get(savedAim); nbt.Equal(aim, to) {
			now.prey = was.prey
		}
		if was.rocket != nil && was.rocket.pulls != 0 {
			e.SetInt(s.Types.Slot(rocketClass, "DATA_ATTACHED_TO_TARGET"), int32(was.rocket.pulls))
		}
	}
	grown := false
	if was, ok := e.Logic.(*Mob); ok {
		now := fresh.Logic.(*Mob)
		now.keepBag(s, fresh, was)
		grown = was.Baby() && !now.Baby()
	}
	if was, ok := e.Logic.(*Stand); ok {
		fresh.Logic.(*Stand).shaken = was.shaken // or no second hit would break it
	}
	led, _ := e.Extra.Get(savedLead)
	goesOn[Mob](e, fresh, nil)
	goesOn[Stand](e, fresh, nil)
	goesOn[Mannequin](e, fresh, nil)
	goesOn(e, fresh, (*Item).resumes)
	goesOn(e, fresh, (*Orb).resumes)
	goesOn(e, fresh, (*Projectile).resumes)
	goesOn(e, fresh, (*Cart).resumes)
	goesOn(e, fresh, (*Boat).resumes)
	goesOn(e, fresh, (*Hanging).resumes)
	goesOn(e, fresh, (*Cushion).resumes)
	goesOn(e, fresh, (*Knot).resumes)
	goesOn(e, fresh, (*Crystal).resumes)
	goesOn(e, fresh, (*Eye).resumes)
	goesOn(e, fresh, (*Cloud).resumes)
	goesOn(e, fresh, (*Fangs).resumes)
	goesOn(e, fresh, (*Bolt).resumes)
	if _, ok := e.Logic.(*Cloud); ok {
		e.Age = fresh.Age // which decides when it is over
	}
	if x, ok := e.Logic.(interface{ Reread(*nbt.Compound) }); ok { // it belongs to the blocks
		x.Reread(fresh.Extra)
		fresh.Logic = x
	}
	e.Logic, e.Extra, e.Tags, e.Alight, e.Friction = fresh.Logic, fresh.Extra, fresh.Tags, fresh.Alight, fresh.Friction
	edit(e, func(b *entity.Body) {
		if _, ok := e.Logic.(*Mannequin); ok {
			b.Pose = fresh.Body.Pose
		}
		b.Size, b.Hold = fresh.Body.Size, fresh.Body.Hold
		if b.Hold != nil && LivingOf(e) == nil {
			b.Pos, b.Rot, b.HeadYaw = fresh.Body.Pos, fresh.Body.Rot, fresh.Body.HeadYaw
		}
	})
	if m, ok := e.Logic.(*Mob); ok {
		if e.Body.Pose != fresh.Body.Pose {
			s.resize(e, m)
		}
		switch m.Nature.(type) {
		case *Villager, *Camel, *Warden: // who sleep, sit or dig
			m.Nature.show(s, e)
		}
	}
	if l := s.Level(e); l != nil && l.Ents.ByID(e.ID) == e {
		l.Ents.Moved(e)
		if b := LivingOf(e); b != nil && len(b.ailments) > 0 {
			s.listAiling(e, b)
		}
		if x, ok := e.Logic.(bound); ok {
			x.bind(s, l, e.ID)
		}
		if x := missileOf(e); x != nil {
			x.settle(s, e)
		}
		if x := villagerOf(e); x != nil {
			s.swaps(claims, x)
		}
		if now, _ := e.Extra.Get(savedLead); !nbt.Equal(led, now) {
			r := s.roomOf(e)
			if s.untie(r, e, false); now != nil {
				e.Extra.Put(savedLead, now)
				s.remindLead(r, e)
			}
		}
		if grown {
			s.outgrows(e)
		}
	}
	return nil
}

func missileOf(e *entity.Entity) *Projectile {
	x, _ := e.Logic.(*Projectile)
	return x
}

// SetStack replaces what a dropped item is. With an empty stack the item is gone after its next tick. It reports false for
// anything else.
func (s *Entities) SetStack(e *entity.Entity, st item.Stack) bool {
	it, ok := e.Logic.(*Item)
	if ok {
		s.setStack(e, it, st)
	}
	return ok
}

// loose returns the state that a thing without a life has in common with beings, or nil.
func loose(e *entity.Entity) (now, next *drift) {
	switch x := e.Logic.(type) {
	case *Item:
		return &x.drift, &x.next.drift
	case *Orb:
		return &x.drift, &x.next.drift
	case *Bobber:
		return &x.drift, &x.drift
	case vessel:
		return &x.hull().drift, &x.hull().drift
	}
	return nil, nil
}

// Fire returns how many ticks an entity still burns, below 0 while it cannot catch fire, and Fallen how far it fell.
func Fire(e *entity.Entity) int32 {
	if l := LivingOf(e); l != nil {
		return l.Fire
	}
	if x := missileOf(e); x != nil {
		return x.Fire
	}
	if d, _ := loose(e); d != nil {
		return d.fire
	}
	return 0
}

func Fallen(e *entity.Entity) float64 {
	if l := LivingOf(e); l != nil {
		return l.Fallen
	}
	if d, _ := loose(e); d != nil {
		return d.fallen
	}
	return 0
}

// SetFire and SetFallen report false for an entity that has no such state.
func SetFire(e *entity.Entity, ticks int32) bool {
	if l := LivingOf(e); l != nil {
		l.Fire = ticks
		return true
	}
	if x := missileOf(e); x != nil {
		x.Fire = ticks
		return true
	}
	now, next := loose(e)
	if now == nil {
		return false
	}
	now.fire, next.fire = ticks, ticks
	return true
}

func SetFallen(e *entity.Entity, blocks float64) bool {
	if l := LivingOf(e); l != nil {
		l.Fallen = blocks
		return true
	}
	now, next := loose(e)
	if now == nil {
		return false
	}
	now.fallen, next.fallen = blocks, blocks
	return true
}
