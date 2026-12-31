package encounters

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	podiumReach  = 3 // blocks from its middle to each side
	podiumEdge   = 3.5
	podiumHeight = 4 // blocks from the portal to the first one above the pillar
	mostGateways = 20
	gatewayY     = 75
)

// gatewayColumns are the columns of all gateways, in the order of their numbers.
var gatewayColumns = [mostGateways]geom.BlockPos{
	{X: 96}, {X: 91, Z: 29}, {X: 77, Z: 56}, {X: 56, Z: 77}, {X: 29, Z: 91}, {X: -1, Z: 96}, {X: -30, Z: 91}, {X: -57, Z: 77}, {X: -78, Z: 56}, {X: -92, Z: 29},
	{X: -96, Z: -1}, {X: -92, Z: -30}, {X: -78, Z: -57}, {X: -57, Z: -78}, {X: -30, Z: -92}, {Z: -96}, {X: 29, Z: -92}, {X: 56, Z: -78}, {X: 77, Z: -57}, {X: 91, Z: -30},
}

func gatewayAt(n int32) geom.BlockPos {
	at := gatewayColumns[n]
	at.Y = gatewayY
	return at
}

// podium returns the blocks of the podium with the portal at the height of its middle.
func (s *Service) podium(at geom.BlockPos, active bool) (list []blocks.Change) {
	k := &s.known
	for y := int32(-1); y < podiumHeight; y++ {
		for x := int32(-podiumReach); x <= podiumReach; x++ {
			for z := int32(-podiumReach); z <= podiumReach; z++ {
				away := math.Hypot(float64(x), float64(z))
				if away >= podiumEdge {
					continue
				}
				c := blocks.Change{Pos: block.Add(at, x, y, z)}
				switch inner := away < 2.5; {
				case y < 0 && inner, y == 0 && !inner, y >= 0 && away == 0:
					c.State = k.bedrock
				case y < 0:
					c.State = k.endStone
				case y == 0 && active:
					c.State = k.endPortal
				}
				list = append(list, c)
			}
		}
	}
	for side := geom.North; side <= geom.East; side++ {
		torch := blocks.Change{Pos: block.Next(block.Add(at, 0, 2, 0), side), State: k.torches[side]}
		i := slices.IndexFunc(list, func(c blocks.Change) bool { return c.Pos == torch.Pos })
		list[i] = torch
	}
	return list
}

func (s *Service) raisePodium(l *land, active bool) {
	l.fight.fresh = fightFresh
	s.shakePodium(l, active)
	s.buildEnd(l, s.podium(*l.fight.portal, active))
}

// shakePodium breaks what comes back at once: two of the torches when the portal closes, and all of them and the pillar when it opens.
func (s *Service) shakePodium(l *land, opens bool) {
	for side := geom.North; side <= geom.East; side++ {
		at := block.Next(block.Add(*l.fight.portal, 0, 2, 0), side)
		if (opens || side == geom.South || side == geom.East) && l.stateAt(at) == s.known.torches[side] {
			s.env.Blocks().BreakAt(l.Level, at, true, nil)
		}
	}
	for y := int32(0); opens && y < podiumHeight; y++ {
		if at := block.Add(*l.fight.portal, 0, y, 0); l.stateAt(at) == s.known.bedrock {
			s.env.Blocks().BreakAt(l.Level, at, true, nil)
		}
	}
}

// wayHome returns the portal of the open podium.
func (s *Service) wayHome(l *land) []blocks.Change {
	return slices.DeleteFunc(s.podium(*l.fight.portal, true), func(c blocks.Change) bool { return c.State != s.known.endPortal })
}

// podiumOpen reports whether a way home is left.
func (s *Service) podiumOpen(l *land) bool {
	return slices.ContainsFunc(s.wayHome(l), func(c blocks.Change) bool { return l.stateAt(c.Pos) == c.State })
}

// podiumFits reports whether a podium can stand at a place that a file names.
func podiumFits(l *land, at geom.BlockPos) bool {
	const edge = arenaActive << 4
	return at.X > -edge && at.X < edge && at.Z > -edge && at.Z < edge && at.Y >= l.Dim.MinY && at.Y < l.Dim.MinY+l.Dim.Height()-podiumHeight
}

// podiumPlace returns where a podium belongs: into the ground in the middle of the land. An old one is found by its pillar.
func (s *Service) podiumPlace(l *land) geom.BlockPos {
	c := l.Blocks.Column(geom.ChunkPos{})
	top := c.Height(world.MotionBlocking, 0, 0) - 1
	for y, pillar := top, 0; y >= l.Dim.MinY; y-- {
		if pillar++; c.Get(0, y, 0) != s.known.bedrock {
			pillar = 0
		}
		if pillar > podiumHeight {
			return geom.BlockPos{Y: y + 1}
		}
	}
	return geom.BlockPos{Y: max(top, l.Dim.MinY+1)}
}

// findPodium looks for the portal of a podium in the whole arena.
func (s *Service) findPodium(l *land) (middle geom.BlockPos, found bool) {
	var list []geom.BlockPos
	for x := int32(-arenaActive); x <= arenaActive; x++ {
		for z := int32(-arenaActive); z <= arenaActive; z++ {
			list = s.findPortals(l, l.Blocks.Column(geom.ChunkPos{X: x, Z: z}), list)
		}
	}
	if len(list) == 0 {
		return middle, false
	}
	first := slices.MinFunc(list, func(a, b geom.BlockPos) int { return int(a.X*a.X + a.Z*a.Z - b.X*b.X - b.Z*b.Z) })
	if l.stateAt(geom.BlockPos{Y: first.Y + 1}) == s.known.bedrock { // its pillar, for a part of the portal may be older
		return geom.BlockPos{Y: first.Y}, true
	}
	low, high := first, first
	for _, p := range list {
		if p.Y == first.Y && max(p.X-first.X, first.X-p.X, p.Z-first.Z, first.Z-p.Z) < 2*podiumReach-1 {
			low.X, low.Z = min(low.X, p.X), min(low.Z, p.Z)
			high.X, high.Z = max(high.X, p.X), max(high.Z, p.Z)
		}
	}
	return geom.BlockPos{X: (low.X + high.X) >> 1, Y: first.Y, Z: (low.Z + high.Z) >> 1}, true
}

func (s *Service) findPortals(l *land, c *world.Column, list []geom.BlockPos) []geom.BlockPos {
	portal := s.known.endPortal
	for i := 1; i <= int(l.Dim.Sections); i++ {
		packed := c.Blocks(i)
		if packed.Bits == 0 && packed.Single != uint16(portal) || packed.Palette != nil && !slices.Contains(packed.Palette, uint16(portal)) {
			continue
		}
		for cell := range world.Volume {
			if c.StateAt(i, cell) == portal {
				list = append(list, geom.BlockPos{X: c.Pos.X<<4 | int32(cell&15), Y: l.Dim.MinY + int32(i-1)<<4 + int32(cell>>8), Z: c.Pos.Z<<4 | int32(cell>>4&15)})
			}
		}
	}
	return list
}

// buildEnd puts blocks into the land. What others have built there drops first, because SetAll takes away what a chest holds.
func (s *Service) buildEnd(l *land, plan []blocks.Change) {
	do := s.env.Blocks()
	for _, c := range plan {
		now := l.stateAt(c.Pos)
		ours := now == c.State || now == s.known.endStone || now == s.known.endPortal
		if !ours && !s.table.Any(now, registry.Air) {
			do.BreakAt(l.Level, c.Pos, true, nil)
		}
	}
	do.SetAll(l.Level, plan, true)
}

func (s *Service) gatewayBlocks(at geom.BlockPos) (list []blocks.Change) {
	for y := int32(-2); y <= 2; y++ {
		for x := int32(-1); x <= 1; x++ {
			for z := int32(-1); z <= 1; z++ {
				c := blocks.Change{Pos: block.Add(at, x, y, z)}
				switch aside := x*x + z*z; {
				case y == 0 && aside == 0:
					c.State = s.known.gateway
				case y == 0:
				case y*y == 1 && aside < 2, y*y == 4 && aside == 0:
					c.State = s.known.bedrock
				default:
					continue
				}
				list = append(list, c)
			}
		}
	}
	return list
}

// openGateway opens the next gateway that is not there yet.
func (s *Service) openGateway(l *land) {
	f := l.fight
	for len(f.gateways) > 0 {
		last := len(f.gateways) - 1
		at := gatewayAt(f.gateways[last])
		f.gateways = f.gateways[:last]
		if l.stateAt(at) == s.known.gateway {
			continue
		}
		s.openGatewayAt(l, at)
		return
	}
}

func (s *Service) openGatewayAt(l *land, at geom.BlockPos) {
	s.buildEnd(l, s.gatewayBlocks(at))
	s.env.Blocks().SetEntityData(l.Level, at, nbt.NewCompound().Put("Age", int64(0)))
	s.happen(l, block.Middle(at), s.known.gatewayAppears, 0)
}

// layEgg puts the egg of a land onto whatever is the highest there.
func (s *Service) layEgg(l *land, leaves bool) {
	at := geom.BlockPos{Y: l.Blocks.Column(geom.ChunkPos{}).Height(world.MotionBlocking, 0, 0)}
	if leaves && !s.everyEgg(l) && l.stateAt(block.Next(at, geom.Down)) == s.known.egg { // it is from before a crash
		return
	}
	egg := s.known.egg
	if !s.herald.Bequeathing(l.Level, at, &egg, leaves) {
		return
	}
	s.env.Blocks().BreakAt(l.Level, at, true, nil)
	s.env.Blocks().Set(l.Level, at, egg, true)
}

// podiumFoot returns the middle of the lower side of a block.
func podiumFoot(at geom.BlockPos) geom.Vec3 {
	return geom.Vec3{X: float64(at.X) + 0.5, Y: float64(at.Y), Z: float64(at.Z) + 0.5}
}
