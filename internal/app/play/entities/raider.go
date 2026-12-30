package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Raider is what patrols and raids know about witches, illagers and ravagers. Goals read it on workers, only the tick goroutine writes.
type Raider struct {
	Raid, Wave     int32 // 0 for no raid
	Joins          bool  // a raid close by may take it
	Leads, Patrols bool
	Active, Cheers bool           // its raid goes on, or has won
	Goal           *geom.BlockPos // where it is sent; replaced, never changed
}

func (x *Raider) raider() *Raider { return x }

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
	x.Raid, x.Wave, x.Active = raid, wave, raid != 0
	if raid == 0 {
		x.Wave, x.Goal = 0, nil
		s.Cheer(e, false)
	}
	return true
}

// Cheer shows whether the raid of a being has won.
func (s *Entities) Cheer(e *entity.Entity, on bool) {
	if x := RaiderOf(e); x != nil {
		x.Cheers = on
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
	x.Joins, _ = c.Bool("CanJoinRaid")
	x.Leads, _ = c.Bool("PatrolLeader")
	x.Patrols, _ = c.Bool("Patrolling")
	if v, _ := c.Get("patrol_target"); x.Patrols {
		if at, ok := v.([]int32); ok && len(at) == 3 {
			x.Goal = &geom.BlockPos{X: at[0], Y: at[1], Z: at[2]}
		}
	}
}

func (x *Raider) save(_ *Entities, c *nbt.Compound) {
	c.Delete("RaidId")
	c.Delete("Wave")
	if x.Raid != 0 {
		c.Put("RaidId", x.Raid).Put("Wave", x.Wave)
	}
	note(c, "CanJoinRaid", switched(x.Joins), !x.Joins)
	note(c, "PatrolLeader", switched(x.Leads), !x.Leads)
	note(c, "Patrolling", switched(x.Patrols), !x.Patrols)
	if x.Patrols && x.Goal != nil {
		c.Put("patrol_target", []int32{x.Goal.X, x.Goal.Y, x.Goal.Z})
	} else {
		c.Delete("patrol_target")
	}
}

func (x *Raider) show(s *Entities, e *entity.Entity) { s.mark(e, "Raider", "IS_CELEBRATING", x.Cheers) }
