package encounters

import (
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// loadRaids gets nil when there is no file.
func (s *Service) loadRaids(l *land, c *nbt.Compound) {
	x := &l.raids
	x.raw, x.used = c, c != nil
	x.next, _ = c.Int32("next_id")
	x.next = max(x.next, 1) // raiders have 0 for no raid
	x.time, _ = c.Int32("tick")
	list, _ := c.List("raids")
	if list == nil {
		return
	}
	for _, v := range list.Items {
		if saved, ok := v.(*nbt.Compound); ok {
			if r := readRaid(saved); r != nil {
				x.list = append(x.list, r)
				x.next = max(x.next, r.id+1)
			}
		}
	}
	for _, r := range x.list {
		if r.id < 1 || x.find(r.id) != r {
			r.id, x.next = x.next, x.next+1
		}
	}
}

// readRaid returns nil for a raid that is nowhere.
func readRaid(c *nbt.Compound) *raid {
	v, _ := c.Get("center")
	at, _ := v.([]int32)
	if len(at) != 3 {
		return nil
	}
	id, _ := c.Int32("id")
	level, _ := c.Int32("raid_omen_level")
	r := newRaid(id, level, geom.BlockPos{X: at[0], Y: at[1], Z: at[2]})
	r.raw = c
	r.started, _ = c.Bool("started")
	r.ticks, _ = c.Int64("ticks_active")
	r.groups, _ = c.Int32("group_count")
	r.spawned, _ = c.Int32("groups_spawned")
	r.after, _ = c.Int32("post_raid_ticks")
	if ticks, _ := c.Int32("cooldown_ticks"); ticks > 0 && ticks < raidPause { // it can be 0 while a wave fights
		r.cooldown = ticks
	}
	if total, _ := c.Float64("total_health"); total > 0 {
		r.total = float32(total)
	}
	if status, ok := c.String("status"); ok {
		r.status = status
	}
	if heroes, ok := c.List("heroes_of_the_village"); ok {
		for _, v := range heroes.Items {
			if id, ok := uuidOf(v); ok {
				r.heroes = append(r.heroes, id)
			}
		}
	}
	return r
}

// saveRaids returns nil as long as there never was a raid.
func (s *Service) saveRaids(l *land) *nbt.Compound {
	x := &l.raids
	if !x.used {
		return nil
	}
	list := nbt.NewList(nbt.CompoundKind)
	for _, r := range x.list {
		list.Append(r.save())
	}
	return fileCopy(x.raw).Put("raids", list).Put("next_id", x.next).Put("tick", x.time)
}

func (r *raid) save() *nbt.Compound {
	heroes := nbt.NewList(nbt.IntArray)
	for _, id := range r.heroes {
		heroes.Append(uuidInts(id))
	}
	return fileCopy(r.raw).Put("id", r.id).PutBool("started", r.started).PutBool("active", r.arena.ready).Put("ticks_active", r.ticks).
		Put("raid_omen_level", r.level).Put("groups_spawned", r.spawned).Put("cooldown_ticks", r.cooldown).Put("post_raid_ticks", r.after).
		Put("total_health", r.total).Put("group_count", r.groups).Put("status", r.status).
		Put("center", []int32{r.center.X, r.center.Y, r.center.Z}).Put("heroes_of_the_village", heroes)
}

// fileCopy returns a copy of what was read, for a file that keeps what nobody here knows.
func fileCopy(raw *nbt.Compound) *nbt.Compound {
	if raw == nil {
		return nbt.NewCompound()
	}
	return raw.Clone()
}
