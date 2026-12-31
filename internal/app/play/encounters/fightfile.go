package encounters

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const (
	fightOwedTag  = "Gopher.Podium" // a dragon has died where its podium was not loaded
	fightEggTag   = "Gopher.Egg"
	fightFreshTag = "Gopher.Fresh" // ticks
	fightSpikeTag = "Gopher.Spikes"
	respawnOldTag = "IsRespawning" // instead of the stage in the files of older versions, which cannot start with it
)

// loadFight gets nil when there is no file.
func (s *Service) loadFight(l *land, c *nbt.Compound) {
	f := &fight{raw: c, scan: !c.Has("dragon_killed"), bar: bar{flags: fightBar, value: 1}}
	l.fight = f
	if scan, ok := c.Bool("needs_state_scanning"); ok {
		f.scan = scan
	}
	f.killed, _ = c.Bool("dragon_killed")
	f.before, _ = c.Bool("previously_killed")
	f.owed, _ = c.Bool(fightOwedTag)
	f.egg, _ = c.Bool(fightEggTag)
	f.fresh, _ = c.Int32(fightFreshTag)
	id, _ := c.Get("dragon_uuid")
	f.dragon, _ = entity.ReadUUID(id)
	f.portal = fightPlace(c, "exit_portal_location")
	f.gateways = s.loadGateways(c)
	v, _ := c.Get(fightSpikeTag)
	if list, _ := v.([]int32); len(list) == len(endSpikes) && slices.Min(list) >= spikeLow && slices.Max(list) < spikeLow+int32(len(list))*spikeStep {
		f.spikes = list
	}
	if f.killed {
		f.loadRespawn(c)
	}
}

// loadGateways returns the numbers of the gateways that are still to come, in the order of chance when there is no list.
func (s *Service) loadGateways(c *nbt.Compound) (list []int32) {
	saved, ok := c.Get("gateways")
	if !ok {
		for _, n := range s.rand.Perm(mostGateways) {
			list = append(list, int32(n))
		}
		return list
	}
	numbers, _ := saved.([]int32)
	if x, ok := saved.(*nbt.List); ok {
		for _, v := range x.Items {
			if n, ok := nbt.AsInt64(v); ok {
				numbers = append(numbers, int32(n))
			}
		}
	}
	for _, n := range numbers {
		if n >= 0 && n < mostGateways && !slices.Contains(list, n) {
			list = append(list, n)
		}
	}
	return list
}

func (f *fight) loadRespawn(c *nbt.Compound) {
	stage, _ := c.String("respawn_stage")
	if _, known := respawnStages[stage]; !known {
		if runs, _ := c.Bool(respawnOldTag); runs {
			f.enter(respawnStart)
		}
		return
	}
	f.enter(stage)
	time, _ := c.Int32("respawn_time")
	f.time = min(max(time, 0), respawnStages[stage].ticks-1)
	list, _ := c.List("respawn_crystals")
	if list == nil {
		return
	}
	for _, v := range list.Items {
		if id, ok := entity.ReadUUID(v); ok {
			f.crystals = append(f.crystals, id)
		}
	}
}

func (s *Service) saveFight(l *land) *nbt.Compound {
	f := l.fight
	c := fileCopy(f.raw)
	c.PutBool("needs_state_scanning", f.scan).PutBool("dragon_killed", f.killed).PutBool("previously_killed", f.before)
	if f.dragon != (entity.UUID{}) {
		c.Put("dragon_uuid", f.dragon.Ints())
	}
	if f.portal != nil {
		c.Put("exit_portal_location", []int32{f.portal.X, f.portal.Y, f.portal.Z})
	}
	gateways := nbt.NewList(nbt.Int)
	for _, n := range f.gateways {
		gateways.Append(n)
	}
	c.Put("gateways", gateways)
	if c.Delete(fightOwedTag); f.owed {
		c.PutBool(fightOwedTag, true)
	}
	if c.Delete(fightEggTag); f.egg {
		c.PutBool(fightEggTag, true)
	}
	if c.Delete(fightFreshTag); f.fresh > 0 {
		c.Put(fightFreshTag, f.fresh)
	}
	if c.Delete(fightSpikeTag); f.spikes != nil {
		c.Put(fightSpikeTag, f.spikes)
	}
	if c.Has(respawnOldTag) {
		c.PutBool(respawnOldTag, false)
	}
	if f.stage == "" {
		c.Delete("respawn_stage")
		c.Delete("respawn_time")
		c.Delete("respawn_crystals")
		return c
	}
	crystals := nbt.NewList(nbt.IntArray)
	for _, id := range f.crystals {
		crystals.Append(id.Ints())
	}
	return c.Put("respawn_stage", f.stage).Put("respawn_time", f.time).Put("respawn_crystals", crystals)
}

// fightPlace reads a block position, which older files have as a compound.
func fightPlace(c *nbt.Compound, name string) *geom.BlockPos {
	v, _ := c.Get(name)
	if list, ok := v.([]int32); ok && len(list) == 3 {
		return &geom.BlockPos{X: list[0], Y: list[1], Z: list[2]}
	}
	if old, ok := v.(*nbt.Compound); ok {
		x, hasX := old.Int32("X")
		y, hasY := old.Int32("Y")
		z, hasZ := old.Int32("Z")
		if hasX && hasY && hasZ {
			return &geom.BlockPos{X: x, Y: y, Z: z}
		}
	}
	return nil
}
