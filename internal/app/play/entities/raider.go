package entities

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Raider is what patrols and raids know about witches, illagers and ravagers. Goals read it on workers, only the tick goroutine writes.
type Raider struct {
	Raid, Wave     int32 // 0 for no raid
	Joins          bool  // a raid close by may take it
	Leads, Patrols bool
	Active, Cheers bool           // its raid goes on, or has won
	Led            bool           // its wave has a captain
	Goal           *geom.BlockPos // where it is sent; replaced, never changed
	Dull           int32          // looks at its raid in a row that found it far from everything

	held       bool      // it has fought in a raid to the end since it was loaded, or is in one
	told, bold entity.ID // whom it has told its patrol about, and whom it attacks also from afar
}

func (x *Raider) raider() *Raider { return x }

// Raiders appends the possible raiders of a level in entity index order.
func (s *Entities) Raiders(l *tick.Level, dst []*entity.Entity) []*entity.Entity {
	return s.rooms[l.Index].raiders.InOrder(dst)
}

// RaiderOf returns nil for a being that takes no part in patrols and raids.
func RaiderOf(e *entity.Entity) *Raider {
	if m, ok := e.Logic.(*Mob); ok {
		if x, ok := m.Nature.(interface{ raider() *Raider }); ok {
			return x.raider()
		}
	}
	return nil
}

// Enlist makes a being part of a raid that goes on, or of none when raid is 0.
func (s *Entities) Enlist(e *entity.Entity, raid, wave int32) bool {
	x := RaiderOf(e)
	if x == nil {
		return false
	}
	x.Raid, x.Active, x.held = raid, raid != 0, x.held || raid != 0
	if raid == 0 {
		x.Goal, x.Dull = nil, 0
		s.Cheer(e, false)
	} else {
		x.Wave = wave
	}
	return true
}

// Unlist lets a being leave a raid that goes on. Unlike those whose raid is over it may vanish before it is loaded again.
func (s *Entities) Unlist(e *entity.Entity) {
	if s.Enlist(e, 0, 0) {
		RaiderOf(e).held = false
	}
}

// InRaid is why the raiders of a wave appear.
const InRaid Reason = "RAID"

// Recruit is a new raider. Without a weapon of its own it brings the usual one.
type Recruit struct {
	Raid, Wave int32
	Leads      bool
	Arm        item.Stack
}

// Recruit sends a new being into a raid. It returns nil when the type takes part in none, or somebody objects.
func (s *Entities) Recruit(l *tick.Level, kind registry.ID, at geom.Vec3, r Recruit) *entity.Entity {
	e := s.newMob(kind, at)
	x := RaiderOf(e)
	if x == nil {
		return nil
	}
	s.finish(e, l, InRaid)
	x.Raid, x.Wave, x.Joins, x.Patrols = r.Raid, r.Wave, true, r.Leads
	if r.Leads {
		x.Leads = true
		s.crown(e)
	}
	if r.Arm.Count > 0 {
		s.Wear(e, MainHand, r.Arm)
	}
	if !s.appear(e, l, InRaid) {
		return nil
	}
	return e
}

// Alone returns for how many ticks no player has been close to a raider. Up to 26.2 nobody counts them for one that never vanishes.
func Alone(e *entity.Entity) int32 {
	if m, ok := e.Logic.(*Mob); ok {
		return (m.mind.idle + hastyFor - 1) / hastyFor
	}
	return 0
}

// Cheer shows whether the raid of a being has won. Without a will of its own it does not mind.
func (s *Entities) Cheer(e *entity.Entity, on bool) {
	if x := RaiderOf(e); x != nil {
		x.Cheers = on && !e.Logic.(*Mob).Still
		x.show(s, e)
	}
}

// patrols sends a being to a place together with others, of which one leads.
func (s *Entities) patrols(e *entity.Entity, leads bool, to *geom.BlockPos) {
	x := RaiderOf(e)
	if x == nil {
		return
	}
	x.Leads, x.Patrols, x.Goal = leads, true, to
	if leads {
		s.crown(e)
	}
}

func (x *Raider) load(_ *Entities, _ *entity.Entity, c *nbt.Compound) {
	x.Raid, _ = c.Int32("RaidId")
	x.Wave, _ = c.Int32("Wave")
	x.held = x.held || x.Raid != 0
	x.Joins, _ = c.Bool("CanJoinRaid")
	x.Leads, _ = c.Bool("PatrolLeader")
	x.Patrols, _ = c.Bool("Patrolling")
	if at, _ := first(c.Get("patrol_target")).([]int32); len(at) == 3 {
		x.Goal = &geom.BlockPos{X: at[0], Y: at[1], Z: at[2]}
	}
}

func (x *Raider) save(_ *Entities, c *nbt.Compound) {
	c.Delete("RaidId")
	if x.Raid != 0 {
		c.Put("RaidId", x.Raid)
	}
	c.Put("Wave", x.Wave).PutBool("CanJoinRaid", x.Joins).PutBool("PatrolLeader", x.Leads).PutBool("Patrolling", x.Patrols)
	if x.Goal != nil {
		c.Put("patrol_target", []int32{x.Goal.X, x.Goal.Y, x.Goal.Z})
	} else {
		c.Delete("patrol_target")
	}
}

func (x *Raider) rereads(_ *Entities, fresh nature) {
	f := fresh.(interface{ raider() *Raider }).raider()
	if x.Raid != f.Raid {
		x.Active, x.Led, x.Cheers, x.Dull = false, false, false, 0
	}
	x.Raid, x.Wave, x.Joins, x.Leads, x.Patrols, x.Goal = f.Raid, f.Wave, f.Joins, f.Leads, f.Patrols, f.Goal
	x.held = x.held || f.held
}

func (x *Raider) show(s *Entities, e *entity.Entity) {
	e.Switch(s.Types.Of(e.Type, "Raider", "IS_CELEBRATING"), x.Cheers)
}
