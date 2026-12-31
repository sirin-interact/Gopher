package worldgen

import (
	"errors"
	"math"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// carverSectionSize is the number of blocks in one 16x16x16 section
// (section-major layout: sec*4096 + ly<<8 + lz<<4 + lx).
const carverSectionSize = 4096

// carverProfileLen is the number of Y layers a canyon width profile can span.
const carverProfileLen = 384

// ---------------------------------------------------------------------------
// Configuration
// ---------------------------------------------------------------------------

// CarverBlocks holds the block IDs the carver needs in order to decide what
// may be carved and what the carved void is filled with.
type CarverBlocks struct {
	Air        uint16
	Lava       uint16
	Water      uint16
	Bedrock    uint16
	Stone      uint16
	Deepslate  uint16
	Dirt       uint16
	GrassBlock uint16
	Sand       uint16
	Sandstone  uint16
	Gravel     uint16
	Terracotta uint16
}

// CarverConfig configures a WorldCarver.
type CarverConfig struct {
	Seed              int64
	Shield            *SeedShield // optional; nil -> NewSeedShield(Seed, SeedShieldConfig{})
	MinY              int32       // e.g. -64
	Height            int32       // e.g. 384
	LavaLevel         int32       // e.g. -54
	CaveProbability   float64     // e.g. 0.142857
	CanyonProbability float64     // e.g. 0.02
	ChunkRadius       int32       // e.g. 8
	Blocks            CarverBlocks
}

// ---------------------------------------------------------------------------
// Carver
// ---------------------------------------------------------------------------

// WorldCarver is an immutable, concurrency-safe seamless cave/canyon carver.
// All per-chunk randomness is derived from the (optionally seed-shielded)
// DomainCarver stream of the *originating* neighbour chunk, so a worm always
// follows the exact same trajectory no matter which target chunk is carved.
type WorldCarver struct {
	shield     *SeedShield
	minY       int32
	height     int32
	sections   int32
	lavaLevel  int32
	caveProb   float64
	canyonProb float64
	radius     int32
	blocks     CarverBlocks
}

// NewWorldCarver applies defaults and returns an immutable carver.
func NewWorldCarver(cfg CarverConfig) *WorldCarver {
	c := &WorldCarver{
		shield:     cfg.Shield,
		minY:       cfg.MinY,
		height:     cfg.Height,
		lavaLevel:  cfg.LavaLevel,
		caveProb:   cfg.CaveProbability,
		canyonProb: cfg.CanyonProbability,
		radius:     cfg.ChunkRadius,
		blocks:     cfg.Blocks,
	}
	if c.radius <= 0 {
		c.radius = 8
	}
	if c.caveProb <= 0 {
		c.caveProb = 0.15
	}
	if c.canyonProb <= 0 {
		c.canyonProb = 0.02
	}
	if c.height <= 0 {
		c.height = 384
	}
	c.sections = c.height / 16
	if c.sections <= 0 {
		c.sections = 1
	}
	if c.shield == nil {
		c.shield = NewSeedShield(cfg.Seed, SeedShieldConfig{})
	}
	// If the caller supplied no block table at all (all zeroes) install a
	// sane default table so that Air is never mistaken for a carvable block.
	if c.blocks.Air == c.blocks.Stone && c.blocks.Air == c.blocks.Deepslate {
		c.blocks = CarverBlocks{
			Air:        0,
			Stone:      1,
			Deepslate:  2,
			GrassBlock: 3,
			Dirt:       4,
			Bedrock:    7,
			Water:      8,
			Lava:       9,
			Sand:       12,
			Sandstone:  13,
			Gravel:     14,
			Terracotta: 15,
		}
	}
	return c
}

// isCarvable reports whether block b may be replaced by a carved void.
// Bedrock, Water, Air and Lava are never carvable.
func (c *WorldCarver) isCarvable(b uint16) bool {
	switch b {
	case c.blocks.Stone,
		c.blocks.Deepslate,
		c.blocks.Dirt,
		c.blocks.GrassBlock,
		c.blocks.Sand,
		c.blocks.Sandstone,
		c.blocks.Gravel,
		c.blocks.Terracotta:
		return true
	}
	return false
}

// xoroshiroFloat64 converts one raw xoroshiro output into [0,1).
func xoroshiroFloat64(r *Xoroshiro) float64 {
	return r.NextFloat64()
}

// ---------------------------------------------------------------------------
// Tunnel state (stack allocated, bounded depth, zero heap)
// ---------------------------------------------------------------------------

type tunnelState struct {
	rng        Xoroshiro
	x, y, z    float64
	yaw, pitch float64
	width      float64
	step       int
	maxSteps   int
	stepsLeft  int
	depth      int
	branched   bool
}

// ---------------------------------------------------------------------------
// Public entry point
// ---------------------------------------------------------------------------

// CarveBuffers carves worm caves and canyons into a section-major block slice
// (index = ((y-MinY)>>4)*4096 + ((y-MinY)&15)<<8 + lz<<4 + lx).
// It returns the number of blocks actually carved and performs no heap
// allocations.
func (c *WorldCarver) CarveBuffers(pos geom.ChunkPos, blocks []uint16) int {
	if c == nil || len(blocks) == 0 {
		return 0
	}
	sections := len(blocks) / carverSectionSize
	if int(c.sections) < sections {
		sections = int(c.sections)
	}
	if sections <= 0 {
		return 0
	}

	minX := float64(pos.X) * 16
	minZ := float64(pos.Z) * 16
	r := c.radius

	caveProb := c.caveProb
	canyonProb := c.canyonProb
	carved := 0

	for ncx := pos.X - r; ncx <= pos.X+r; ncx++ {
		for ncz := pos.Z - r; ncz <= pos.Z+r; ncz++ {
			nr := c.shield.ChunkRNG(DomainCarver, ncx, ncz)
			caveRNG := nr.Fork()
			canyonRNG := nr.Fork()
			if xoroshiroFloat64(&caveRNG) < caveProb {
				carved += c.carveCave(&caveRNG, ncx, ncz, blocks, sections, minX, minZ)
			}
			if xoroshiroFloat64(&canyonRNG) < canyonProb {
				carved += c.carveCanyon(&canyonRNG, ncx, ncz, blocks, sections, minX, minZ)
			}
		}
	}
	return carved
}

const chunkHalfDiag = 8.0 * math.Sqrt2

// ---------------------------------------------------------------------------
// Worm caves
// ---------------------------------------------------------------------------

func (c *WorldCarver) carveCave(r *Xoroshiro, ncx, ncz int32, blocks []uint16, sections int, minX, minZ float64) int {
	var stack [4]tunnelState

	baseX := float64(ncx) * 16
	baseZ := float64(ncz) * 16

	yLo := float64(c.minY + 8)
	yHi := float64(c.minY + c.height - 16)
	if yHi > 120.0 {
		yHi = 120.0
	}
	if yHi <= yLo {
		yHi = yLo + 1.0
	}

	steps := 84 + int(xoroshiroFloat64(r)*29) // 84..112
	width := 1.0 + xoroshiroFloat64(r)*2.0    // 1.0..3.0

	uY := xoroshiroFloat64(r)
	stack[0] = tunnelState{
		rng:       r.Fork(),
		x:         baseX + xoroshiroFloat64(r)*16,
		y:         yLo + uY*uY*(yHi-yLo),
		z:         baseZ + xoroshiroFloat64(r)*16,
		yaw:       xoroshiroFloat64(r) * (2 * math.Pi),
		pitch:     (xoroshiroFloat64(r)*2 - 1) * (math.Pi * 0.25),
		width:     width,
		step:      0,
		maxSteps:  steps,
		stepsLeft: steps,
		depth:     0,
	}
	sp := 1

	centerX := minX + 8
	centerZ := minZ + 8
	chunkMaxX := minX + 16
	chunkMaxZ := minZ + 16

	carved := 0

	for sp > 0 {
		sp--
		t := stack[sp]
		maxH := 1.5 + t.width

		// Optional room sphere at the worm origin.
		if t.step == 0 {
			roomR := t.width * 1.6
			carved += c.carveEllipsoid(blocks, sections, t.x, t.y, t.z, roomR, roomR*0.8, minX, minZ, nil)
		}

		for t.stepsLeft > 0 {
			t.stepsLeft--

			// Smooth yaw / pitch perturbation (deterministic regardless of target chunk!).
			t.yaw += (xoroshiroFloat64(&t.rng) - 0.5) * 0.35
			t.pitch += (xoroshiroFloat64(&t.rng) - 0.5) * 0.28
			if t.pitch > 1.2 {
				t.pitch = 1.2
			} else if t.pitch < -1.2 {
				t.pitch = -1.2
			}

			cp := math.Cos(t.pitch)
			t.x += cp * math.Cos(t.yaw)
			t.y += math.Sin(t.pitch)
			t.z += cp * math.Sin(t.yaw)

			// Bounded branching MUST occur before any target-chunk-dependent skip
			// so child worms are spawned identically for every neighboring chunk!
			if !t.branched && t.depth < 2 && t.stepsLeft > 24 && sp < len(stack) {
				branchRoll := xoroshiroFloat64(&t.rng)
				if branchRoll < 0.25 {
					t.branched = true
					child := t
					child.rng = t.rng.Fork()
					child.depth = t.depth + 1
					child.branched = false
					child.yaw = t.yaw + (xoroshiroFloat64(&child.rng)-0.5)*2.0
					child.pitch = t.pitch * 0.5
					child.stepsLeft = t.stepsLeft / 2
					child.maxSteps = child.stepsLeft
					child.step = 0
					stack[sp] = child
					sp++
				}
			}

			// Ellipsoid radii.
			prog := float64(t.step) / float64(t.maxSteps+1)
			hRad := 1.5 + math.Sin(math.Pi*prog)*t.width
			vRad := hRad * 0.8

			// Whole-tunnel early rejection: only safe when no future branch can spawn
			// (t.branched || t.depth >= 2 || t.stepsLeft <= 24) and including chunkHalfDiag.
			if t.branched || t.depth >= 2 || t.stepsLeft <= 24 {
				reach := float64(t.stepsLeft) + maxH + chunkHalfDiag
				dx := t.x - centerX
				dz := t.z - centerZ
				if dx*dx+dz*dz > reach*reach {
					break
				}
			}

			// Fast bounding-box rejection (does not affect RNG state!).
			if t.x+hRad < minX || t.x-hRad >= chunkMaxX || t.z+hRad < minZ || t.z-hRad >= chunkMaxZ {
				t.step++
				continue
			}

			carved += c.carveEllipsoid(blocks, sections, t.x, t.y, t.z, hRad, vRad, minX, minZ, nil)
			t.step++
		}
	}

	return carved
}

// ---------------------------------------------------------------------------
// Canyons / ravines
// ---------------------------------------------------------------------------

func (c *WorldCarver) carveCanyon(r *Xoroshiro, ncx, ncz int32, blocks []uint16, sections int, minX, minZ float64) int {
	// Stack allocated horizontal width profile, one entry per Y layer.
	var profile [carverProfileLen]float64

	baseW := 2.0 + xoroshiroFloat64(r)*4.0 // 2.0..6.0
	for i := 0; i < carverProfileLen; i++ {
		profile[i] = baseW
	}
	// Slight random ledge variation per Y layer.
	for i := 0; i < carverProfileLen; i++ {
		if xoroshiroFloat64(r) < 0.3 {
			profile[i] *= 0.7 + 0.6*xoroshiroFloat64(r)
		}
	}
	// Two smoothing passes so ledges stay contiguous.
	maxProf := 1.0
	for pass := 0; pass < 2; pass++ {
		prev := profile[0]
		for i := 1; i < carverProfileLen-1; i++ {
			cur := profile[i]
			profile[i] = (prev + cur + profile[i+1]) * (1.0 / 3.0)
			prev = cur
		}
	}
	for i := 0; i < carverProfileLen; i++ {
		if profile[i] < 1.0 {
			profile[i] = 1.0
		}
		if profile[i] > maxProf {
			maxProf = profile[i]
		}
	}

	baseX := float64(ncx) * 16
	baseZ := float64(ncz) * 16

	x := baseX + xoroshiroFloat64(r)*16
	z := baseZ + xoroshiroFloat64(r)*16
	y := 10.0 + xoroshiroFloat64(r)*58.0 // 10..68
	yaw := xoroshiroFloat64(r) * (2 * math.Pi)
	pitch := (xoroshiroFloat64(r)*2 - 1) * 0.35

	steps := 84 + int(xoroshiroFloat64(r)*29) // 84..112
	vScale := 3.0

	centerX := minX + 8
	centerZ := minZ + 8
	chunkMaxX := minX + 16
	chunkMaxZ := minZ + 16
	minYF := float64(c.minY)

	carved := 0

	for s := 0; s < steps; s++ {
		yaw += (xoroshiroFloat64(r) - 0.5) * 0.3
		pitch += (xoroshiroFloat64(r) - 0.5) * 0.2
		if pitch > 0.6 {
			pitch = 0.6
		} else if pitch < -0.6 {
			pitch = -0.6
		}

		cp := math.Cos(pitch)
		x += cp * math.Cos(yaw)
		y += math.Sin(pitch)
		z += cp * math.Sin(yaw)

		yi := int(y - minYF)
		if yi < 0 {
			yi = 0
		} else if yi >= carverProfileLen {
			yi = carverProfileLen - 1
		}
		hRad := profile[yi]
		vRad := hRad * vScale

		reach := float64(steps-s) + maxProf + chunkHalfDiag
		dx := x - centerX
		dz := z - centerZ
		if dx*dx+dz*dz > reach*reach {
			break
		}

		if x+maxProf < minX || x-maxProf >= chunkMaxX || z+maxProf < minZ || z-maxProf >= chunkMaxZ {
			continue
		}

		carved += c.carveEllipsoid(blocks, sections, x, y, z, maxProf, vRad, minX, minZ, &profile)
	}

	return carved
}

// ---------------------------------------------------------------------------
// Ellipsoid carving
// ---------------------------------------------------------------------------

// carveEllipsoid carves the ellipsoid (dx/hRad)^2+(dy/vRad)^2+(dz/hRad)^2 < 1
// with a slightly flattened floor (dy/vRad > -0.7) into the target chunk.
// When profile != nil (canyon mode), each Y layer uses profile[clamp(wy-minY)]
// for authentic horizontal ravine ledges.
func (c *WorldCarver) carveEllipsoid(blocks []uint16, sections int, cx, cy, cz, hRad, vRad, minX, minZ float64, profile *[carverProfileLen]float64) int {
	if hRad <= 0 || vRad <= 0 {
		return 0
	}

	loX := int(minX)
	loZ := int(minZ)
	loY := int(c.minY)
	hiY := loY + sections*16 - 1

	wx0 := int(math.Floor(cx - hRad))
	wx1 := int(math.Ceil(cx + hRad))
	wz0 := int(math.Floor(cz - hRad))
	wz1 := int(math.Ceil(cz + hRad))
	wy0 := int(math.Floor(cy - vRad))
	wy1 := int(math.Ceil(cy + vRad))

	if wx0 < loX {
		wx0 = loX
	}
	if wx1 > loX+15 {
		wx1 = loX + 15
	}
	if wz0 < loZ {
		wz0 = loZ
	}
	if wz1 > loZ+15 {
		wz1 = loZ + 15
	}
	if wy0 < loY {
		wy0 = loY
	}
	if wy1 > hiY {
		wy1 = hiY
	}
	if wx0 > wx1 || wz0 > wz1 || wy0 > wy1 {
		return 0
	}

	water := c.blocks.Water
	minY := int(c.minY)

	// Water adjacency pre-check (including wy1+1 ceiling to prevent ocean-floor flooding).
	if water != c.blocks.Air {
		wyCheck := wy1 + 1
		if wyCheck > hiY {
			wyCheck = hiY
		}
		for wy := wy0; wy <= wyCheck; wy++ {
			relY := wy - minY
			base := (relY>>4)*carverSectionSize + (relY&15)<<8
			for wz := wz0; wz <= wz1; wz++ {
				row := base + (wz-loZ)<<4
				for wx := wx0; wx <= wx1; wx++ {
					if blocks[row+(wx-loX)] == water {
						return 0
					}
				}
			}
		}
	}

	invH := 1.0 / hRad
	invV := 1.0 / vRad
	lavaLevel := int(c.lavaLevel)
	lavaID := c.blocks.Lava
	airID := c.blocks.Air

	carved := 0

	for wy := wy0; wy <= wy1; wy++ {
		dy := (float64(wy) + 0.5 - cy) * invV
		if dy <= -0.7 {
			continue
		}
		dy2 := dy * dy
		relY := wy - minY
		rowInvH := invH
		if profile != nil {
			pi := relY
			if pi < 0 {
				pi = 0
			} else if pi >= carverProfileLen {
				pi = carverProfileLen - 1
			}
			rowInvH = 1.0 / profile[pi]
		}
		base := (relY>>4)*carverSectionSize + (relY&15)<<8
		isLava := wy <= lavaLevel

		for wz := wz0; wz <= wz1; wz++ {
			dz := (float64(wz) + 0.5 - cz) * rowInvH
			dz2 := dz*dz + dy2
			row := base + (wz-loZ)<<4

			for wx := wx0; wx <= wx1; wx++ {
				dx := (float64(wx) + 0.5 - cx) * rowInvH
				if dx*dx+dz2 >= 1.0 {
					continue
				}
				idx := row + (wx - loX)
				old := blocks[idx]
				if !c.isCarvable(old) {
					continue
				}
				if isLava {
					blocks[idx] = lavaID
				} else {
					blocks[idx] = airID
				}
				carved++
			}
		}
	}

	return carved
}

// ---------------------------------------------------------------------------
// *world.Column convenience helper
// ---------------------------------------------------------------------------

var errColumnNil = errors.New("worldgen: CarveColumn: nil column")

// CarveColumn carves an unloaded world.Column in place and rebuilds heights
// when anything was carved.
func (c *WorldCarver) CarveColumn(col *world.Column) (int, error) {
	if c == nil || col == nil || col.Dim == nil {
		return 0, errColumnNil
	}
	if col.Dim.MinY != c.minY {
		return 0, errors.New("worldgen: CarveColumn: MinY mismatch")
	}
	sections := int(col.Dim.Sections)
	if sections <= 0 {
		return 0, nil
	}
	if int(c.sections) < sections {
		sections = int(c.sections)
	}

	buf := make([]uint16, sections*carverSectionSize)
	for s := 0; s < sections; s++ {
		col.Blocks(s + 1).Unpack(buf[s*carverSectionSize : (s+1)*carverSectionSize])
	}

	carved := c.CarveBuffers(col.Pos, buf)
	if carved <= 0 {
		return 0, nil
	}

	var secBuf [world.Volume]uint16
	for s := 0; s < sections; s++ {
		copy(secBuf[:], buf[s*carverSectionSize:(s+1)*carverSectionSize])
		if err := col.Fill(s+1, &secBuf); err != nil {
			return carved, err
		}
	}
	col.BuildHeights()
	return carved, nil
}
