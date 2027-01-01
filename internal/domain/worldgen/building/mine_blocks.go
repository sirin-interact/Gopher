package building

import (
	"encoding/json"
	"slices"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// What the pieces put into a chunk was read from 120 mineshafts of the game (seeds 101 to 106) and from worlds that were made for it: one
// with a wide gap in the stone, one with seven times as many mineshafts, one with single blocks of water and one with 51 kinds of blocks
// among the stone. The scripts are mine_build.py, which plays the rule and holds it against the game, and mine_alt.py, mine_alt2.py and
// mine_mix.py, which turn every part of it the other way.

const (
	mineLoot  = "minecraft:chests/abandoned_mineshaft"
	logsDown  = 20 // how many logs hold up a corridor at most
	chainsUp  = 50 // and from how many blocks above it can hang, with the fence at the lower end
	webHolds  = 2  // how many solid blocks a web beside a frame needs around it
	cartOneIn = 100
)

// minePiece is a part of a mineshaft at its place.
type minePiece struct {
	minePart
	nest nest
}

// nest is the cage of the spiders. A corridor has one in all its chunks, and the first that has a place for it gets it. A chunk that is made again, because it was
// forgotten in between, finds everything as it was the first time.
type nest struct {
	sync.Mutex
	there  bool
	in     [2]int32   // the chunk
	looked [][2]int32 // the chunks that were made before it was there
}

// open reports whether a chunk looks for a place.
func (n *nest) open(chunk [2]int32) bool {
	n.Lock()
	defer n.Unlock()
	if slices.Contains(n.looked, chunk) {
		return true
	}
	if !n.there {
		n.looked = append(n.looked, chunk)
	}
	return !n.there
}

// take reports whether the chunk that has found a place gets the cage.
func (n *nest) take(chunk [2]int32) bool {
	n.Lock()
	defer n.Unlock()
	if !n.there {
		n.there, n.in = true, chunk
	}
	return n.in == chunk
}

func (n *nest) is() bool {
	n.Lock()
	defer n.Unlock()
	return n.there
}

// mineWood is what a mineshaft is built of.
type mineWood struct {
	planks, log, fence uint16
	kept               *feature.Set // what later pieces leave as it is: this wood and chains, but not the wood of the other kind
	posts              [2][2]uint16 // fences that hold on to the wall: of corridors along z or x, on the side of the smaller coordinate or the other
}

// mineBlocks is what the pieces of mineshafts have to know of blocks.
type mineBlocks struct {
	woods   [2]mineWood  // oak and dark oak
	rails   [2]uint16    // along z and along x
	torches [4]uint16    // by the way they look
	avoid   []bool       // the biomes that have no pieces
	wet     *feature.Set // what keeps a piece away

	bears   *feature.Set // what carries rails
	footing *feature.Set // what logs stand on, and where a corridor needs no planks
	hook    *feature.Set // what a chain hangs from
	open    *feature.Set // what logs and chains go through
	walls   [6]*feature.Set
}

func (p *Planner) learnMines() (err error) {
	b, k, m := p.Book, &p.known, &p.mines
	with := func(s uint16, side block.Property, v int) uint16 {
		return uint16(b.Table.With(registry.State(s), side, v))
	}
	for i, w := range [2]mineWood{{planks: k.oakPlanks, log: k.oakLog, fence: k.oakFence}, {planks: k.darkOakPlanks, log: k.darkOakLog, fence: k.darkOakFence}} {
		w.posts = [2][2]uint16{{with(w.fence, block.West, 1), with(w.fence, block.East, 1)}, {with(w.fence, block.North, 1), with(w.fence, block.South, 1)}}
		if w.kept, err = b.Named([2]string{"oak_planks", "dark_oak_planks"}[i], [2]string{"oak_log", "dark_oak_log"}[i], [2]string{"oak_fence", "dark_oak_fence"}[i], "iron_chain"); err != nil {
			return err
		}
		m.woods[i] = w
	}
	m.rails = [2]uint16{k.rail, with(k.rail, block.Shape, block.RailEastWest)}
	for way, f := range [4]geom.Face{toSouth: geom.South, toWest: geom.West, toNorth: geom.North, toEast: geom.East} {
		m.torches[way] = uint16(b.Table.Turn(registry.State(k.wallTorch), f))
	}
	if m.avoid, err = p.biomes(json.RawMessage(`"#minecraft:mineshaft_blocking"`)); err != nil {
		return err
	}
	// Lava, kelp, sculk veins, hanging roots and five more stop them. not measured: vines and columns of bubbles.
	thin, err := b.Named("water", "glow_lichen", "seagrass", "tall_seagrass")
	if err != nil {
		return err
	}
	of := func(holds func(s registry.State) bool) *feature.Set {
		next := registry.State(0) // Where goes through all states in their order
		return b.Where(func(*registry.StateInfo) bool { next++; return holds(next - 1) })
	}
	m.wet = of(func(s registry.State) bool { return b.Table.Any(s, registry.Liquid) })
	m.bears = of(func(s registry.State) bool { return b.Table.Any(s, registry.SolidRender) })
	m.open = of(func(s registry.State) bool { return b.Table.Any(s, registry.Air) || thin.Has(uint16(s)) })
	brushed := b.Classes("BrushableBlock") // they fall too, but chains hang from them
	m.hook = of(func(s registry.State) bool {
		return b.Table.Sturdy(s, geom.Down, block.Center) && (!p.falls.Has(uint16(s)) || brushed.Has(uint16(s)))
	})
	for f := range m.walls {
		m.walls[f] = of(func(s registry.State) bool { return b.Table.Sturdy(s, geom.Face(f), block.Full) })
	}
	m.footing = m.walls[geom.Up]
	return nil
}

// miner puts a piece into the chunk of a job. Its places count across, up and along, from the block right behind the entry that has the
// smaller coordinate. What lies outside of the chunk is left out, but takes its numbers all the same.
type miner struct {
	*job
	m              *mineBlocks
	w              *mineWood
	x, y, z        int32
	aside, forward [2]int32 // one step across and along, in x and z
	axis           int      // 0 for a piece that leads along z
}

func (p *minePiece) place(j *job) {
	m := &j.p.mines
	if m.shut(j, p.box) {
		return
	}
	d := miner{job: j, m: m, w: &m.woods[0], x: p.box.X0, y: p.box.Y0, z: p.box.Z0, aside: [2]int32{1, 0}, forward: [2]int32{0, 1}}
	if p.mesa {
		d.w = &m.woods[1]
	}
	switch p.way {
	case toWest:
		d.x, d.aside, d.forward, d.axis = p.box.X1, [2]int32{0, 1}, [2]int32{-1, 0}, 1
	case toNorth:
		d.z, d.forward = p.box.Z1, [2]int32{0, -1}
	case toEast:
		d.aside, d.forward, d.axis = [2]int32{0, 1}, [2]int32{1, 0}, 1
	}
	switch p.kind {
	case mineRoom:
		d.room(p)
	case mineCorridor:
		d.corridor(p)
	case mineCrossing:
		d.crossing(p.box)
	case mineStairs:
		d.stairs()
	}
}

// shut reports whether a chunk leaves a piece out: for a biome in the middle of what the chunk has of the piece and of the blocks around
// it, or for a fluid on the outside of that. A fluid inside does not count.
func (m *mineBlocks) shut(j *job, b Box) bool {
	a := j.a
	b = Box{max(b.X0-1, j.box.X0), max(b.Y0-1, a.Bottom), max(b.Z0-1, j.box.Z0), min(b.X1+1, j.box.X1), min(b.Y1+1, a.Top-1), min(b.Z1+1, j.box.Z1)}
	if m.avoid[a.Biome((b.X0+b.X1)/2, (b.Y0+b.Y1)/2, (b.Z0+b.Z1)/2)] { // rounded towards zero, as the biomes at the edge say
		return true
	}
	states := a.Chunks[4].States
	for y := b.Y0; y <= b.Y1; y++ {
		layer := states[(y-a.Bottom)<<8:][:256]
		for z := b.Z0; z <= b.Z1; z++ {
			row := layer[z&15<<4:][:16]
			if y > b.Y0 && y < b.Y1 && z > b.Z0 && z < b.Z1 {
				if m.wet.Has(row[b.X0&15]) || m.wet.Has(row[b.X1&15]) {
					return true
				}
				continue
			}
			for _, s := range row[b.X0&15 : b.X1&15+1] {
				if m.wet.Has(s) {
					return true
				}
			}
		}
	}
	return false
}

// at returns the place in the world.
func (d *miner) at(across, up, along int32) (x, y, z int32) {
	return d.x + across*d.aside[0] + along*d.forward[0], d.y + up, d.z + across*d.aside[1] + along*d.forward[1]
}

// force changes a block of the chunk, whatever is there.
func (d *miner) force(s uint16, x, y, z int32) {
	if d.box.has(x, y, z) {
		d.a.Set(x, y, z, s)
		if d.p.unsure.Has(s) {
			d.a.FitLater(x, y, z)
		}
	}
}

// put changes a block of the chunk that is not of the wood of a piece before.
func (d *miner) put(s uint16, x, y, z int32) {
	if d.box.has(x, y, z) && !d.w.kept.Has(d.a.Get(x, y, z)) {
		d.force(s, x, y, z)
	}
}

// dig empties a place.
func (d *miner) dig(x, y, z int32) { d.put(d.p.known.caveAir, x, y, z) }

// get returns the state of a place, and air for one outside of the chunk.
func (d *miner) get(x, y, z int32) uint16 {
	if !d.box.has(x, y, z) {
		return d.a.Air
	}
	return d.a.Get(x, y, z)
}

// roofed reports whether the ground goes on above a place of the chunk.
func (d *miner) roofed(x, y, z int32) bool {
	return d.box.has(x, y, z) && y+1 < d.a.Height(feature.FloorOfGround, x, z)
}

// room has a dome over three layers, and its floor stays.
func (d *miner) room(p *minePiece) {
	for i := range p.doors {
		c := &p.doors[i]
		for y := c.Y1 - 2; y <= c.Y1; y++ {
			for z := c.Z0; z <= c.Z1; z++ {
				for x := c.X0; x <= c.X1; x++ {
					d.dig(x, y, z)
				}
			}
		}
	}
	// A place belongs to the dome when u*u + v*v + w*w < 1.05, each of them counted from the middle in radiuses. In whole numbers nothing is
	// lost: some places lie at 1.05 itself, and they stay.
	b := &p.box
	wide, high, deep := int64(b.X1-b.X0+1), int64(b.tall()-4), int64(b.Z1-b.Z0+1)
	uu, vv, ww := deep*deep*high*high, wide*wide*high*high, 4*wide*wide*deep*deep
	most := 21 * wide * wide * deep * deep * high * high
	for y := b.Y0 + 1; y <= b.Y1; y++ {
		w := max(int64(y-b.Y0-4), 0)
		for z := max(b.Z0, d.box.Z0); z <= min(b.Z1, d.box.Z1); z++ {
			v := 2*int64(z-b.Z0) - deep
			for x := max(b.X0, d.box.X0); x <= min(b.X1, d.box.X1); x++ {
				u := 2*int64(x-b.X0) - wide
				if y < b.Y0+4 || 20*(u*u*uu+v*v*vv)+5*w*w*ww < most {
					d.dig(x, y, z)
				}
			}
		}
	}
}

// mineSteps has for each place along stairs the lowest and the highest layer that is dug.
var mineSteps = [9][2]int32{{5, 7}, {5, 7}, {4, 7}, {3, 6}, {2, 5}, {1, 4}, {1, 3}, {0, 2}, {0, 2}}

func (d *miner) stairs() {
	for along, l := range mineSteps {
		for across := range int32(3) {
			for up := l[0]; up <= l[1]; up++ {
				d.dig(d.at(across, up, int32(along)))
			}
		}
	}
}

// crossing is a cross of three blocks' width on each floor, with a shaft between two floors, and a pillar at each of its four inner corners.
func (d *miner) crossing(b Box) {
	between := b.Y0 + 3
	if b.tall() == 3 {
		between = b.Y1 + 1
	}
	for y := b.Y0; y <= b.Y1; y++ {
		for z := b.Z0; z <= b.Z1; z++ {
			for x := b.X0; x <= b.X1; x++ {
				if edgeX, edgeZ := x == b.X0 || x == b.X1, z == b.Z0 || z == b.Z1; edgeX && edgeZ || y == between && (edgeX || edgeZ) {
					continue
				}
				d.dig(x, y, z)
			}
		}
	}
	for _, z := range [2]int32{b.Z0 + 1, b.Z1 - 1} {
		for _, x := range [2]int32{b.X0 + 1, b.X1 - 1} {
			if d.a.IsAir(d.get(x, b.Y1+1, z)) {
				continue // it would carry nothing
			}
			for y := b.Y0; y <= b.Y1; y++ {
				d.put(d.w.planks, x, y, z)
			}
		}
	}
	for z := b.Z0; z <= b.Z1; z++ {
		for x := b.X0; x <= b.X1; x++ {
			d.bridge(x, b.Y0-1, z)
		}
	}
}

// bridge puts planks below a piece where nothing would carry a foot, but not in the open.
func (d *miner) bridge(x, y, z int32) {
	if d.roofed(x, y, z) && !d.m.footing.Has(d.a.Get(x, y, z)) {
		d.force(d.w.planks, x, y, z)
	}
}

// mineWebs are the places of webs beside a frame, across and along, with how often they come.
var mineWebs = [8]struct {
	across, along int32
	chance        float32
}{{0, -1, .1}, {2, -1, .1}, {0, 1, .1}, {2, 1, .1}, {0, -2, .05}, {2, -2, .05}, {0, 2, .05}, {2, 2, .05}}

func (d *miner) corridor(p *minePiece) {
	r, long := d.r, int32(p.fives)*five
	for up := range int32(2) {
		for across := range int32(3) {
			for along := range long {
				d.dig(d.at(across, up, along))
			}
		}
	}
	for across := range int32(3) {
		for along := range long {
			if r.Float() <= .8 {
				d.dig(d.at(across, 2, along))
			}
		}
	}
	if p.webs {
		for up := range int32(2) {
			for across := range int32(3) {
				for along := range long {
					if x, y, z := d.at(across, up, along); r.Float() < .6 && d.roofed(x, y, z) {
						d.put(d.p.known.cobweb, x, y, z)
					}
				}
			}
		}
	}
	here := [2]int32{d.a.X, d.a.Z}
	cage := p.webs && p.nest.open(here)
	for frame := int32(2); frame < long; frame += five {
		d.frame(frame)
		for i := range mineWebs {
			w := &mineWebs[i]
			if x, y, z := d.at(w.across, 2, frame+w.along); d.roofed(x, y, z) && r.Float() < w.chance && d.holdsWeb(x, y, z) {
				d.put(d.p.known.cobweb, x, y, z)
			}
		}
		d.cart(d.at(2, 0, frame-1))
		d.cart(d.at(0, 0, frame+1))
		if cage {
			if x, y, z := d.at(1, 0, frame-1+r.IntN(3)); d.roofed(x, y, z) {
				cage = false // one is enough, or another chunk was faster
				if p.nest.take(here) {
					d.spawner(x, y, z, "cave_spider")
				}
			}
		}
	}
	for across := range int32(3) {
		for along := range long {
			d.bridge(d.at(across, -1, along))
		}
	}
	d.carry(2)
	if long > five {
		d.carry(long - 3)
	}
	if !p.rails {
		return
	}
	for along := range long {
		x, y, z := d.at(1, 0, along)
		if !d.box.has(x, y, z) || !d.m.bears.Has(d.a.Get(x, y-1, z)) {
			continue
		}
		chance := float32(.9)
		if d.roofed(x, y, z) {
			chance = .7
		}
		if r.Float() < chance {
			d.put(d.m.rails[d.axis], x, y, z)
		}
	}
}

// frame puts two posts with a beam over them, where it has something to hold over its whole width. One beam in four is broken in the middle;
// a whole one may have torches on both sides.
func (d *miner) frame(along int32) {
	for across := range int32(3) {
		if x, y, z := d.at(across, 3, along); !d.box.has(x, y, z) || d.a.IsAir(d.a.Get(x, y, z)) {
			return
		}
	}
	posts, r := &d.w.posts[d.axis], d.r
	for i, across := range [2]int32{0, 2} {
		for up := range int32(2) {
			x, y, z := d.at(across, up, along)
			d.put(posts[i], x, y, z)
		}
		x, y, z := d.at(across, 2, along)
		d.put(d.w.planks, x, y, z)
	}
	if r.IntN(4) == 0 {
		return
	}
	x, y, z := d.at(1, 2, along)
	d.put(d.w.planks, x, y, z)
	way := d.way()
	if r.Float() < .05 {
		x, y, z := d.at(1, 2, along-1)
		d.put(d.m.torches[back(way)], x, y, z)
	}
	if r.Float() < .05 {
		x, y, z := d.at(1, 2, along+1)
		d.put(d.m.torches[way], x, y, z)
	}
}

// way returns where the piece leads.
func (d *miner) way() int8 {
	switch {
	case d.forward[1] > 0:
		return toSouth
	case d.forward[0] < 0:
		return toWest
	case d.forward[1] < 0:
		return toNorth
	}
	return toEast
}

// holdsWeb reports whether enough of the six blocks around a place are solid on the side that looks at it. Those of other chunks do not count.
func (d *miner) holdsWeb(x, y, z int32) bool {
	n := 0
	for f := geom.Down; f <= geom.East; f++ {
		if at := block.Next(geom.BlockPos{X: x, Y: y, Z: z}, f); d.box.has(at.X, at.Y, at.Z) && d.m.walls[block.Opposite(f)].Has(d.a.Get(at.X, at.Y, at.Z)) {
			n++
		}
	}
	return n >= webHolds
}

// cart puts a cart with a chest onto rails of its own, one time in a hundred.
func (d *miner) cart(x, y, z int32) {
	r := d.r
	if r.IntN(cartOneIn) != 0 || !d.a.IsAir(d.get(x, y, z)) || d.a.IsAir(d.get(x, y-1, z)) { // outside of the chunk is air, above and below
		return
	}
	axis := 1 - d.axis
	if r.Bool() {
		axis = d.axis
	}
	d.put(d.m.rails[axis], x, y, z)
	fx, fz := float64(x)+.5, float64(z)+.5
	d.a.PutBody(fx, fz, nbt.NewCompound().Put("id", "minecraft:chest_minecart").Put("Pos", nbt.NewList(nbt.Double, fx, float64(y)+.5, fz)).
		Put("LootTable", mineLoot).Put("LootTableSeed", r.Long()))
}

// carry holds the planks below the two sides of a frame.
func (d *miner) carry(along int32) {
	for _, across := range [2]int32{0, 2} {
		if x, y, z := d.at(across, -1, along); d.get(x, y, z) == d.w.planks {
			d.support(x, y, z)
		}
	}
}

// support goes down and up from planks at the same pace, until it finds ground to put logs on or something that a fence with chains can hang
// from. Down comes first.
func (d *miner) support(x, y, z int32) {
	a, m := d.a, d.m
	down, up := true, true
	for n := int32(1); down || up; n++ {
		if down = down && y-n > a.Bottom; down {
			if s := a.Get(x, y-n, z); m.open.Has(s) {
				down = n <= logsDown
			} else if down = false; m.footing.Has(s) {
				for i := int32(1); i < n; i++ {
					d.force(d.w.log, x, y-i, z)
				}
				return
			}
		}
		if up {
			if s := a.Get(x, y+n, z); m.open.Has(s) {
				up = n <= chainsUp
			} else if up = false; m.hook.Has(s) {
				d.force(d.w.fence, x, y+1, z) // in the place of a post, if there is one
				for i := int32(2); i < n; i++ {
					d.force(d.p.known.ironChain, x, y+i, z)
				}
				return
			}
		}
	}
}

// spawner puts one for a kind of mob.
func (j *job) spawner(x, y, z int32, mob string) {
	j.a.Set(x, y, z, j.p.known.spawner)
	j.a.PutTile(x, y, z, cage(mob))
}
