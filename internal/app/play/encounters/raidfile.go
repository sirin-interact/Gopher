package encounters

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// loadRaids gets nil when there is no file.
func (s *Service) loadRaids(l *land, c *nbt.Compound) {
	x := &l.raids
	x.raw = c
	x.next, _ = c.Int32("next_id")
	x.next = max(x.next, 1) // raiders have 0 for no raid
	x.time, _ = c.Int32("tick")
	list, _ := c.List("raids")
	if list == nil {
		return
	}
	var loaded []*raid
	for _, v := range list.Items {
		if saved, ok := v.(*nbt.Compound); ok {
			if r := readRaid(saved); r != nil {
				loaded = append(loaded, r)
				x.next = max(x.next, r.id)
			}
		}
	}
	for _, r := range loaded {
		if r.id < 1 || x.find(r.id) != nil {
			x.next++
			r.id = x.next
		}
		x.add(r)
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
	if ticks, ok := c.Int32("cooldown_ticks"); ok && ticks >= 0 && ticks < raidPause {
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
			if id, ok := entity.ReadUUID(v); ok {
				r.heroes = append(r.heroes, id)
			}
		}
	}
	return r
}

// saveRaids leaves the list out when there is no raid.
func (s *Service) saveRaids(l *land) *nbt.Compound {
	x := &l.raids
	list := nbt.NewList(nbt.CompoundKind)
	for _, r := range x.list {
		list.Append(r.save())
	}
	c := fileCopy(x.raw).Put("next_id", x.next).Put("tick", x.time)
	if c.Delete("raids"); list.Len() > 0 {
		c.Put("raids", list)
	}
	return c
}

func (r *raid) save() *nbt.Compound {
	heroes := nbt.NewList(nbt.IntArray)
	for _, id := range r.heroes {
		heroes.Append(id.Ints())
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
