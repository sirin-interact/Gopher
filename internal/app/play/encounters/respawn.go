package encounters

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// Stages of a respawn, as the files name them.
const (
	respawnStart   = "start"
	respawnWarns   = "preparing_to_summon_pillars"
	respawnSpikes  = "summoning_pillars"
	respawnSummons = "summoning_dragon"
	respawnEnd     = "end"
)

const (
	spikeTicks   = 40
	spikePower   = 5
	crystalPower = 6
	spikeLow     = 76 // the bedrock on top of the lowest spike
	spikeStep    = 3  // blocks to the next higher one
	spikeClear   = 10 // blocks around the bedrock that are cleared
	spikeFoot    = 66 // height from which on the corners beside the pillar are cleared, too
)

// respawnStages holds how many ticks each of them lasts, and what comes next.
var respawnStages = map[string]struct {
	ticks int32
	next  string
}{
	respawnStart: {1, respawnWarns}, respawnWarns: {101, respawnSpikes}, respawnSpikes: {int32(len(endSpikes))*spikeTicks + 1, respawnSummons},
	respawnSummons: {100, respawnEnd}, respawnEnd: {1, ""},
}

// endSpikes are the columns in the middle of the spikes, in the order in which they come back.
var endSpikes = [...]geom.BlockPos{
	{X: 42}, {X: 33, Z: 24}, {X: 12, Z: 39}, {X: -13, Z: 39}, {X: -34, Z: 24}, {X: -42, Z: -1}, {X: -34, Z: -25}, {X: -13, Z: -40}, {X: 12, Z: -40}, {X: 33, Z: -25},
}

func spikeUnder(at geom.BlockPos) bool {
	return slices.Contains(endSpikes[:], geom.BlockPos{X: at.X, Z: at.Z})
}

// findSpikes returns the heights of all spikes, which are never the same. Those whose bedrock is gone get the lowest ones that are
// left above what still stands there.
func (s *Service) findSpikes(l *land) []int32 {
	heights, left := make([]int32, len(endSpikes)), make([]int32, len(endSpikes))
	for i := range left {
		left[i] = spikeLow + int32(i)*spikeStep
	}
	take := func(spike, i int) {
		heights[spike] = left[i]
		left = slices.Delete(left, i, i+1)
	}
	for i, at := range endSpikes {
		n := slices.IndexFunc(left, func(y int32) bool { return l.stateAt(geom.BlockPos{X: at.X, Y: y, Z: at.Z}) == s.known.bedrock })
		if n >= 0 {
			take(i, n)
		}
	}
	for i, at := range endSpikes {
		if heights[i] > 0 {
			continue
		}
		for at.Y = left[len(left)-1] - 1; at.Y >= spikeLow && l.stateAt(at) != s.known.obsidian; at.Y-- {
		}
		take(i, slices.IndexFunc(left, func(y int32) bool { return y > at.Y }))
	}
	return heights
}

// spike returns the blocks of a spike as it was in the beginning, with the air around it.
func (s *Service) spike(l *land, top geom.BlockPos) (list []blocks.Change) {
	k, wide, caged := &s.known, 2+max(top.Y-76, 0)/9, top.Y == 79 || top.Y == 82
	for y := l.Dim.MinY; y <= top.Y+spikeClear; y++ {
		up, reach := y-top.Y, wide
		if up >= -spikeClear {
			reach = spikeClear
		}
		for x := -reach; x <= reach; x++ {
			for z := -reach; z <= reach; z++ {
				c, away := blocks.Change{Pos: block.Add(top, x, up, z)}, max(x, -x, z, -z)
				switch {
				case up < 0 && x*x+z*z <= wide*wide+1:
					c.State = k.obsidian
				case up == 0 && away == 0:
					c.State = k.bedrock
				case caged && (up >= 0 && up < 3 && away == 2 || up == 3 && away <= 2):
					c.State = k.bars
				case y < spikeFoot:
					continue
				}
				list = append(list, c)
			}
		}
	}
	return list
}

// enter begins a stage of the respawn, or ends it with "".
func (f *fight) enter(stage string) {
	if f.stage, f.time = stage, 0; stage == "" {
		f.crystals = nil
	}
}

// respawnCorners returns the crystals on the four sides of the podium, or nil when one is missing.
func (s *Service) respawnCorners(l *land) (four []*entity.Entity) {
	for _, side := range [...]geom.Face{geom.North, geom.East, geom.South, geom.West} {
		at := block.Far(block.Next(*l.fight.portal, geom.Up), side, 2)
		low := geom.Vec3{X: float64(at.X), Y: float64(at.Y), Z: float64(at.Z)}
		box := geom.AABB{Min: low, Max: plus(low, geom.Vec3{X: 1, Y: 1, Z: 1})}
		i := slices.IndexFunc(l.crystals.list, func(e *entity.Entity) bool {
			return s.here(l, e) && (s.known.shares || !slices.Contains(four, e)) && entity.Overlap(e.Body.Box(), box)
		})
		if i < 0 {
			return nil
		}
		four = append(four, l.crystals.list[i])
	}
	return four
}

// tryRespawn calls the dragon back when four crystals are around the podium.
func (s *Service) tryRespawn(l *land) {
	f := l.fight
	if f == nil {
		return
	}
	if f.early = !f.sees(s, l); f.early || !f.killed || f.stage != "" {
		return
	}
	four := s.respawnCorners(l)
	if four == nil {
		return
	}
	f.enter(respawnStart)
	f.name(four)
	s.guardCrystals(l)
	s.raisePodium(l, false)
}

func (f *fight) name(four []*entity.Entity) {
	f.crystals = nil
	for _, e := range four {
		f.crystals = append(f.crystals, e.UUID)
	}
}

// respawnCrystals returns those of the four that call the dragon back, or nil when it does not come any more.
func (s *Service) respawnCrystals(l *land) (four []*entity.Entity) {
	f := l.fight
	if len(f.crystals) != 4 { // some files do not name them
		if four = s.respawnCorners(l); four != nil {
			f.name(four)
		}
		return four
	}
	for _, id := range f.crystals {
		i := slices.IndexFunc(l.crystals.list, func(e *entity.Entity) bool { return e.UUID == id })
		if i >= 0 {
			four = append(four, l.crystals.list[i])
		} else if !s.known.holdsOn {
			return nil
		}
	}
	return four
}

func (s *Service) runRespawn(l *land) {
	f := l.fight
	four := s.respawnCrystals(l)
	if four == nil {
		if f.sees(s, l) {
			s.stopRespawn(l)
		}
		return
	}
	stage, time := f.stage, f.time
	if f.time++; f.time >= respawnStages[stage].ticks {
		f.enter(respawnStages[stage].next)
	}
	var top geom.BlockPos
	beams, restores := block.At(fightMiddle), false
	switch stage {
	case respawnWarns:
		if time >= 50 && time <= 52 || time >= 95 && time < 100 {
			s.happen(l, fightMiddle, s.known.dragonAppears, 0)
		}
	case respawnSpikes:
		n := int(time / spikeTicks)
		if n == len(endSpikes) {
			return
		}
		top = geom.BlockPos{X: endSpikes[n].X, Y: f.spikes[n], Z: endSpikes[n].Z}
		beams, restores = block.Next(top, geom.Up), time%spikeTicks == spikeTicks-1
	case respawnSummons:
		for _, e := range l.crystals.list {
			if s.here(l, e) && spikeUnder(under(e)) {
				s.aimCrystal(e, &beams)
			}
		}
		if time > 0 && time < 5 || time >= 80 {
			s.happen(l, fightMiddle, s.known.dragonAppears, 0)
		}
	case respawnEnd:
		s.endRespawn(l, four)
		return
	}
	for _, e := range four {
		s.aimCrystal(e, &beams)
	}
	if restores {
		s.restoreSpike(l, top)
	}
}

// restoreSpike builds a spike again and brings its crystal back.
func (s *Service) restoreSpike(l *land, top geom.BlockPos) {
	s.blast(l, blocks.Explosion{At: podiumFoot(top), Power: spikePower, Spares: true})
	plan := s.spike(l, top)
	for _, c := range plan {
		if x := l.Blocks.Column(c.Pos.Chunk()); x != nil && x.Entity(c.Pos) != nil { // what it holds falls out
			s.env.Blocks().BreakAt(l.Level, c.Pos, true, nil)
		}
	}
	s.env.Blocks().SetAll(l.Level, plan, true)
	i := slices.IndexFunc(l.crystals.list, func(e *entity.Entity) bool {
		at := under(e)
		return s.here(l, e) && at.X == top.X && at.Z == top.Z && at.Y > top.Y && at.Y <= top.Y+2
	})
	var e *entity.Entity
	if i >= 0 {
		e = l.crystals.list[i]
	} else if e = s.raiseCrystal(l, top); e == nil {
		return
	}
	beams := block.At(fightMiddle)
	s.aimCrystal(e, &beams)
	s.guardCrystals(l)
}

// stopRespawn leaves everything as it was before, but for the beams of the crystals on the podium that are left.
func (s *Service) stopRespawn(l *land) {
	four := l.fight.crystals
	l.fight.enter("")
	s.dimCrystals(l, four)
	s.guardCrystals(l)
	s.raisePodium(l, true)
}

// dimCrystals takes the beams of a respawn away from all crystals but some.
func (s *Service) dimCrystals(l *land, but []entity.UUID) {
	for _, e := range l.crystals.list {
		if to := s.crystalBeam(e); s.here(l, e) && !slices.Contains(but, e.UUID) && to != nil && (*to == block.At(fightMiddle) || spikeUnder(*to)) {
			s.aimCrystal(e, nil)
		}
	}
}

// endRespawn lets the crystals explode, and the dragon is back.
func (s *Service) endRespawn(l *land, four []*entity.Entity) {
	f := l.fight
	f.enter("")
	f.killed = false
	s.dimCrystals(l, nil)
	s.guardCrystals(l)
	for _, e := range four {
		l.crystals.mind(e).safe = true // or the first one breaks the others
	}
	for _, e := range four {
		if s.here(l, e) {
			s.blast(l, blocks.Explosion{At: e.Body.Pos, Power: crystalPower, Spares: true, Source: e})
		}
		s.env.Entities().Erase(e, entities.Exploded)
	}
	dragon := s.newDragon(l, fightMiddle)
	if dragon == nil {
		return
	}
	f.dragon = dragon.UUID
	s.angerDragon(l, dragon, l.dragons.mind(dragon), s.dragonLanding(l), nil)
	for _, p := range s.people(l, fightMiddle, fightReach) {
		if s.here(l, p.Entity) && s.here(l, dragon) {
			s.env.Feats.Tell(p.Entity, feat.Feat{Kind: "minecraft:summoned_entity", Entity: dragon})
		}
	}
}
