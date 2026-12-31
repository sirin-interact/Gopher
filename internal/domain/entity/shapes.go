package entity

import (
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Shapes knows how the blocks of one version stand in the way of entities. Only Renew changes it after NewShapes.
type Shapes struct {
	data   *registry.Data
	states []obstacle
	ground []ground // by block
	fluids []liquid // by index into Data.Fluids
	dams   []bool   // states that currents do not flow through, by state
	thin   bool     // nothing that counts as air is in the way of anything
}

type obstacle struct {
	kind  solidity
	reach uint8 // one more than the sides on which it may be outside of an area and still get in the way there
	shape uint16
}

// ground is how a block acts on what stands on it.
type ground struct {
	friction, speed, bounce float32
	jump                    float32
	fence, wall             bool // carries things above its own space
	deadens                 bool // never lets anything bounce
	water                   bool // slows down only what is inside
	ice                     bool
	slime                   bool // slows down what does not bounce
}

// solidity tells how to get the boxes of a state.
type solidity uint8

const (
	passable solidity = iota
	cube
	boxes
	shifted // boxes with the random offset of the block
	scaffold
	powder
	molten // lava that does not flow, which carries some
)

type liquid struct {
	kind   fluid
	height float32 // when there is something else above
}

type fluid uint8

const (
	noFluid fluid = iota
	water
	lava
)

var unit = geom.AABB{Max: geom.Vec3{X: 1, Y: 1, Z: 1}}

func NewShapes(d *registry.Data) *Shapes {
	s := &Shapes{data: d, states: make([]obstacle, len(d.States)), fluids: make([]liquid, len(d.Fluids)), dams: make([]bool, len(d.States))}
	const fluids, blocks = "minecraft:fluid", "minecraft:block"
	for i, f := range d.Fluids {
		l := &s.fluids[i]
		l.height = f.Height
		switch {
		case f.Amount == 0:
		case d.Tagged(fluids, "minecraft:water", f.Fluid):
			l.kind = water
		case d.Tagged(fluids, "minecraft:lava", f.Fluid):
			l.kind = lava
		}
	}
	s.ground = make([]ground, len(d.Blocks))
	for i := range d.Blocks {
		b, id := &d.Blocks[i], registry.ID(i)
		s.ground[i] = ground{
			friction: b.Friction, speed: b.Speed, bounce: b.Bounce, jump: b.Jump,
			fence:   d.Tagged(blocks, "minecraft:fences", id),
			wall:    d.Tagged(blocks, "minecraft:walls", id) || b.Class == "FenceGateBlock",
			deadens: d.Tagged(blocks, "minecraft:suppresses_bounce", id),
			water:   b.Class == "BubbleColumnBlock" || b.Class == "LiquidBlock" && s.fluids[d.States[b.Default].Fluid].kind == water,
			ice:     b.Class == "IceBlock",
			slime:   b.Class == "SlimeBlock",
		}
	}
	_, named := d.TagsOf(blocks)["minecraft:blocks_fluid_flow"]
	s.thin = true
	for i := range d.States {
		info := &d.States[i]
		if s.dams[i] = info.Flags&registry.Solid != 0; named {
			s.dams[i] = d.Tagged(blocks, "minecraft:blocks_fluid_flow", info.Block)
		}
		o := &s.states[i]
		o.shape = info.Collision
		class, shape := d.Blocks[info.Block].Class, d.Shapes[info.Collision]
		switch {
		case class == "ScaffoldingBlock":
			o.kind = scaffold
		case class == "PowderSnowBlock":
			o.kind = powder
		case len(shape) == 0 && s.fluids[info.Fluid].kind == lava && registry.State(i) == d.Blocks[info.Block].Default:
			o.kind = molten
		case len(shape) == 0:
		case info.Flags&registry.CollisionOffset != 0:
			o.kind = shifted
		case len(shape) == 1 && shape[0] == unit:
			o.kind = cube
		default:
			o.kind = boxes
		}
		if info.Flags&registry.Air != 0 && o.kind != passable {
			s.thin = false
		}
		switch {
		case o.kind == passable:
		case class == "MovingPistonBlock":
			o.reach = 3
		case info.Flags&registry.LargeCollision != 0:
			o.reach = 2
		default:
			o.reach = 1
		}
	}
	return s
}

// Renew follows the tags as they are now. Nobody else may look at the shapes meanwhile.
func (s *Shapes) Renew() { *s = *NewShapes(s.data) }

// offset returns how far the shape of a block at p is from its regular place.
func (s *Shapes) offset(b *registry.Block, p geom.BlockPos) geom.Vec3 {
	seed := int64(p.X*3129871) ^ int64(p.Z)*116129781
	seed = (seed*seed*42317861 + seed*11) >> 16
	side := func(bits int64) float64 {
		v := (float64(float32(bits&15)/15) - 0.5) * 0.5
		limit := float64(b.MaxOffsetXZ)
		return min(max(v, -limit), limit)
	}
	d := geom.Vec3{X: side(seed), Z: side(seed >> 8)}
	if b.Offset == offsetXYZ {
		d.Y = (float64(float32(seed>>4&15)/15) - 1) * float64(b.MaxOffsetY)
	}
	return d
}

const offsetXYZ = 2 // value of registry.Block.Offset

const (
	margin = 1e-7
	// Feet this close to the upper side of a block count as above it.
	above = float64(float32(1e-5))

	plankHeight     = 2.0 / 16
	snowHeight      = float64(float32(0.9))
	snowCatchesFrom = 2.5
	crustHeight     = 0.5
)

// Stance is what makes some blocks and beings solid for one entity and not for another.
type Stance struct {
	By     *Entity // who moves, nil if that makes no difference
	Fallen float64 // distance since it last stood
	Sinks  bool    // climbs down through scaffolding
	Snow   bool    // walks on powder snow
	Lava   bool    // walks on lava
}

// appendBoxes adds what a state puts in the way of an entity whose feet are at the given height.
func (s *Shapes) appendBoxes(dst []geom.AABB, state registry.State, p geom.BlockPos, feet float64, st Stance) []geom.AABB {
	o := s.states[state]
	at := geom.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
	list := s.data.Shapes[o.shape]
	switch o.kind {
	case passable:
		return dst
	case shifted:
		at = add(at, s.offset(s.data.BlockOf(state), p))
	case scaffold:
		if feet <= at.Y+1-above || st.Sinks {
			b := s.data.BlockOf(state)
			distance, _ := b.Value(state, "distance")
			bottom, _ := b.Value(state, "bottom")
			if distance == "0" || bottom != "true" || feet <= at.Y-above {
				return dst
			}
			plank := unit
			plank.Max.Y = plankHeight
			return append(dst, shift(plank, at))
		}
	case powder:
		snow := unit
		if st.Fallen > snowCatchesFrom {
			snow.Max.Y = snowHeight
		} else if !st.Snow || st.Sinks || feet <= at.Y+1-above {
			return dst
		}
		return append(dst, shift(snow, at))
	case molten:
		crust := unit
		crust.Max.Y = crustHeight
		if !st.Lava || feet <= at.Y+crust.Max.Y-above {
			return dst
		}
		return append(dst, shift(crust, at))
	}
	for _, b := range list {
		dst = append(dst, shift(b, at))
	}
	return dst
}

// collide reports whether a box in the way takes part in a search for obstacles.
func collide(area, b geom.AABB) bool {
	return area.Max.X-b.Min.X > margin && b.Max.X-area.Min.X > margin &&
		area.Max.Y-b.Min.Y > margin && b.Max.Y-area.Min.Y > margin &&
		area.Max.Z-b.Min.Z > margin && b.Max.Z-area.Min.Z > margin
}

func cubeAt(p geom.BlockPos) geom.AABB {
	at := geom.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)}
	return geom.AABB{Min: at, Max: geom.Vec3{X: at.X + 1, Y: at.Y + 1, Z: at.Z + 1}}
}
