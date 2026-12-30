package encounters

import (
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// fight is the one against the dragon that guards a land.
type fight struct {
	raw                  *nbt.Compound  // as it was read, keeps unknown keys
	scan, killed, before bool           // nobody has looked at the land yet, the dragon is dead, one has died before
	dragon               entity.UUID    // the last one
	portal               *geom.BlockPos // the middle of the podium at the layer of the portal
	gateways             []int32        // numbers of those to come, the next one at the end
	stage                string         // of the respawn, "" for none
	time                 int32          // ticks in this stage
	crystals             []entity.UUID  // that call the dragon back
	owed, egg            bool           // the death of a dragon still has to open the podium and a gateway, or to leave an egg
	fresh                int32          // ticks in which chunks that were saved earlier may still have an older podium
	spikes               []int32        // their heights, in the order in which they come back

	missing int32 // ticks without the dragon, from here on not saved
	refused bool  // somebody did not want the last one
	settled bool  // the file and the land agree since the arena is ready
	early   bool  // the last crystal came before the arena was ready
	bar     bar
	arena   arena
}

const (
	fightReach      = 192 // blocks around the middle in which players take part
	fightCheck      = 20  // ticks
	fightSoon       = 20  // ticks until the first dragon
	fightAgain      = 1200
	fightFirstWorth = 12000
	fightLaterWorth = 500
	fightFresh      = 72000 // an hour, longer than any chunk waits to be saved
	fightBar        = 2 | 4 // music and fog
)

var fightMiddle = geom.Vec3{Y: 128}

func (s *Service) runFight(l *land) {
	f := l.fight
	f.fresh = max(f.fresh-1, 0)
	if s.now%fightCheck == 0 {
		f.arena.hold(s, l, s.watched(l, fightMiddle, fightReach))
	}
	if !f.arena.ready {
		f.bar.hide(s)
		f.settled = false
		return
	}
	if !f.settled {
		f.settled = true
		s.settleFight(l)
		s.payFight(l)
	}
	if f.owed || f.egg {
		s.payFight(l)
	}
	if f.early {
		s.tryRespawn(l)
	}
	if f.stage != "" {
		s.runRespawn(l)
	}
	e := s.fightGuardian(l)
	if e == nil {
		f.bar.hide(s)
		return
	}
	health := entities.LivingOf(e).Health / s.mostHealth(e)
	if e.Logic.(*entities.Mob).Still {
		health = f.bar.value
	}
	f.bar.show(s, l, fightMiddle, fightReach, fightReach, s.env.Entities().NameOf(e), health)
}

// closeFight takes the bar away and lets go of the land.
func (s *Service) closeFight(l *land) {
	l.fight.bar.hide(s)
	l.fight.arena.hold(s, l, false)
}

// sees reports whether the whole arena runs right now, so that what is not there is really gone.
func (f *fight) sees(s *Service, l *land) bool {
	if f.arena.ready {
		f.arena.hold(s, l, true)
	}
	return f.arena.ready
}

// settleFight makes the file and the land agree, because after a crash one of them may be older.
func (s *Service) settleFight(l *land) {
	s.dropStray(l)
	f := l.fight
	if f.scan {
		f.scan = false
		if at, found := s.findPodium(l); found {
			f.portal = &at
		}
	}
	if f.spikes == nil {
		f.spikes = s.findSpikes(l)
	}
	if f.portal != nil && !podiumFits(l, *f.portal) {
		f.portal = nil
	}
	open := f.portal != nil && s.podiumOpen(l)
	if open && l.stateAt(block.Next(*f.portal, geom.East)) == s.known.endPortal { // in the chunk of the egg, so whatever a dragon had to leave is there
		f.before, f.owed, f.egg = true, false, false
	}
	if f.portal == nil {
		at := s.podiumPlace(l)
		f.portal = &at
		s.raisePodium(l, false)
	}
	e := s.fightDragon(l)
	if f.killed && e != nil && e.UUID == f.dragon {
		s.env.Entities().Erase(e, entities.Dropped)
		e = s.fightDragon(l)
	}
	switch shut := f.stage == "" && !open; {
	case !f.killed && open && e == nil:
		f.killed, f.before, f.egg, f.fresh = true, true, !f.before, fightFresh
	case f.killed && !f.owed && e != nil && (shut || f.stage != "" && s.respawnCrystals(l) == nil): // it came back after the file was written
		f.killed, f.dragon, f.fresh = false, e.UUID, fightFresh
		f.enter("")
	}
	switch over := f.killed && f.stage == ""; {
	case f.fresh == 0 && (!over || open || s.respawnCorners(l) == nil): // whoever has changed the podium since then wants it so
	case over && open:
		s.buildEnd(l, s.wayHome(l)) // some of its chunks may be older
	case over != open && (open || l.stateAt(*f.portal) == s.known.bedrock):
		s.raisePodium(l, over)
	}
	if f.stage == "" {
		s.dimCrystals(l)
	}
}

// fightDragon returns the last dragon of the fight, or another one that flies around in the arena. Summoned ones only hover.
func (s *Service) fightDragon(l *land) (other *entity.Entity) {
	for _, e := range l.dragons.list {
		if !s.here(l, e) {
			continue
		}
		if e.UUID == l.fight.dragon {
			return e
		}
		if other == nil && dragonPhase(e) != dragonHovers && apart(e.Body.Pos, fightMiddle) < fightReach {
			other = e
		}
	}
	return other
}

// fightGuardian returns the dragon that has to be fought, nil when it is dead or not there yet.
func (s *Service) fightGuardian(l *land) *entity.Entity {
	f := l.fight
	if f.killed {
		return nil
	}
	e := s.fightDragon(l)
	if e == nil {
		wait := int32(fightAgain)
		if f.dragon == (entity.UUID{}) && !f.refused {
			wait = fightSoon
		}
		if f.missing++; f.missing < wait || !f.sees(s, l) {
			return nil
		}
		f.missing = 0
		e = s.newDragon(l, fightMiddle)
		if f.refused = e == nil; f.refused {
			return nil
		}
	}
	f.dragon, f.missing = e.UUID, 0
	return e
}

// worth returns the experience for the death of a dragon.
func (s *Service) worth(l *land, e *entity.Entity) int32 {
	if f := l.fight; f != nil && !f.before && f.dragon == e.UUID {
		return fightFirstWorth
	}
	return fightLaterWorth
}

// dragonGone is called when the death of a dragon is over and it is not there any more.
func (s *Service) dragonGone(l *land, e *entity.Entity) {
	f := l.fight
	if f == nil || f.killed || f.dragon != e.UUID {
		return
	}
	f.killed, f.before, f.owed, f.egg = true, true, true, !f.before || s.everyEgg(l)
	f.bar.hide(s)
	s.payFight(l)
}

// everyEgg reports whether later dragons leave an egg, too.
func (s *Service) everyEgg(l *land) bool { return s.env.Eggs != nil && s.env.Eggs(l.Level) }

// payFight gives what the death of a dragon leaves behind, once all of the land is there.
func (s *Service) payFight(l *land) {
	f := l.fight
	if !f.sees(s, l) {
		return
	}
	opens, egg := f.owed, f.egg
	f.owed, f.egg = false, false
	if opens {
		s.raisePodium(l, true)
		s.openGateway(l)
	}
	if egg || opens {
		s.layEgg(l, egg)
	}
}

// perch returns where the dragon of a land with a fight comes down: on the highest block of the podium that it cannot break.
func (s *Service) perch(l *land) geom.Vec3 {
	var at geom.BlockPos
	f := l.fight
	if f != nil && f.portal != nil {
		at = *f.portal
	}
	if c := l.Blocks.Column(at.Chunk()); c != nil {
		at.Y = c.Height(world.MotionBlocking, at.X, at.Z)
		for y := at.Y; y > l.Dim.MinY; y-- {
			if s.known.dragonProof.has(s.data.States[c.Get(at.X, y-1, at.Z)].Block) {
				at.Y = y
				break
			}
		}
	}
	return podiumFoot(at)
}
