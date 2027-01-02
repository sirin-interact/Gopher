package path

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Walker is somebody who looks for a way.
type Walker struct {
	Width, Height int32 // blocks it takes up. Places on a way are the corner with the lowest X and Z.
	Drop          int32 // blocks it is ready to fall
	Climb         float64
	Swims         bool // stays at the surface of water
	Free          bool // needs no ground
	Slants        bool // goes up and down while it goes to a side, when it is free
	Brushes       bool // stays as far above plants as above the ground
	Dives         bool // rather goes up or down than to a side when both are as good, only with Free
	Surfaces      bool // also gets into the air right above water
	Rails         bool // stands on rails, and does not mind others then
	Costs         *Costs
}

// Walks returns a walker of the given size with the habits of most beings.
func Walks(width, height float32) Walker {
	return Walker{Width: int32(width + 1), Height: int32(height + 1), Drop: 3, Climb: jump, Swims: true, Costs: &Plain}
}

const (
	jump       = 1.125 // blocks
	greed      = 1.5   // how much the distance to the goal counts more than the way so far
	tableSize  = 1 << 13
	mostCells  = tableSize / 2
	farthest   = 120 // blocks from the start, to fit into a key
	openBelow  = 0.5
	surfacing  = 1.0 // what it costs to leave the water
	noNode     = -1
	straightOn = 1.0
	diagonal   = math.Sqrt2
)

// Finder looks for ways in one world. It has buffers of its own, so goroutines must not share one.
type Finder struct {
	Blocks  world.Blocks
	Lowest  int32 // block of the world
	Looked  int   // places it has looked at, until somebody sets it back
	terrain *Terrain

	who    *Walker
	origin geom.BlockPos
	goal   geom.BlockPos
	reach  int32
	limit  float32

	table [tableSize]slot
	turn  uint32
	nodes []node
	heap  []int32 // nodes to look at, the most promising one first

	known [knownSections]contents // what some sections hold, as long as they do not change
	rough geom.BlockPos           // the section, in sections from the origin, of the last place that had something to mind in its own
	wary  bool                    // there was such a place
}

// contents is which kinds of blocks a section has had since it changed the last time.
type contents struct {
	column  *world.Column
	section int32
	rev     uint32
	kinds   uint32 // one bit for each Kind
}

const (
	knownSections = 1 << 6
	// minded are the kinds that feet mind beside them.
	minded  = 1<<Thorns | 1<<Fire | 1<<Lava | 1<<Water
	anyKind = 1<<Kinds - 1
)

type slot struct {
	turn uint32
	key  uint32
	node int32
}

type node struct {
	at     geom.BlockPos
	kind   Kind
	closed bool
	cost   float32 // to be here, below 0 for never
	walked float32
	toll   float32 // way and costs so far
	guess  float32 // of the whole way
	left   float32 // blocks to the goal
	from   int32
	heaped int32 // place in the heap, or noNode
}

func (t *Terrain) Finder(b world.Blocks, lowest int32) *Finder {
	return &Finder{Blocks: b, Lowest: lowest, terrain: t}
}

// Find appends the way from one block to within reach blocks of another one, without its start. When there is none, the way
// leads as close to the goal as it gets, and Find returns false. It looks at no more than visits places, and the way is
// shorter than limit blocks.
func (f *Finder) Find(dst []geom.BlockPos, who *Walker, from, to geom.BlockPos, reach int32, limit float32, visits int) ([]geom.BlockPos, bool) {
	f.who, f.origin, f.goal, f.reach, f.limit = who, from, to, reach, min(limit, farthest)
	f.nodes, f.heap = f.nodes[:0], f.heap[:0]
	if f.turn++; f.turn == 0 {
		clear(f.table[:])
		f.turn = 1
	}
	start := f.look(from)
	if start == noNode {
		return dst, false
	}
	n := &f.nodes[start]
	n.left, n.from = distance(from, to), noNode
	n.guess = n.left
	f.push(start)
	best := start
	for ; visits > 0 && len(f.heap) > 0; visits-- {
		i := f.pop()
		n := &f.nodes[i]
		n.closed = true
		if closer(n, &f.nodes[best]) {
			best = i
		}
		if Apart(n.at, to) <= reach {
			best = i
			break
		}
		if who.Free {
			f.drift(i)
		} else {
			f.spread(i)
		}
	}
	found := Apart(f.nodes[best].at, to) <= reach
	first := len(dst)
	for i := best; i != start; i = f.nodes[i].from {
		dst = append(dst, f.nodes[i].at)
	}
	slices.Reverse(dst[first:])
	return dst, found
}

// closer compares ends for a way that does not reach its goal.
func closer(a, b *node) bool { return a.left < b.left || a.left == b.left && a.toll < b.toll }

func distance(a, b geom.BlockPos) float32 {
	x, y, z := float64(a.X-b.X), float64(a.Y-b.Y), float64(a.Z-b.Z)
	return float32(math.Sqrt(x*x + y*y + z*z))
}

// Apart returns how many steps along the axes are between two blocks.
func Apart(a, b geom.BlockPos) int32 { return abs(a.X-b.X) + abs(a.Y-b.Y) + abs(a.Z-b.Z) }

func abs(v int32) int32 { return max(v, -v) }

// look returns the node of a place, or noNode when it is too far away or there are too many.
func (f *Finder) look(p geom.BlockPos) int32 {
	x, y, z := p.X-f.origin.X, p.Y-f.origin.Y, p.Z-f.origin.Z
	if abs(x) > farthest || abs(y) > farthest || abs(z) > farthest {
		return noNode
	}
	key := uint32(uint8(x))<<16 | uint32(uint8(y))<<8 | uint32(uint8(z))
	at := key * 0x9E3779B1 >> 19
	for f.table[at].turn == f.turn {
		if f.table[at].key == key {
			return f.table[at].node
		}
		at = (at + 1) % tableSize
	}
	if len(f.nodes) == mostCells {
		return noNode
	}
	f.Looked++
	i := int32(len(f.nodes))
	kind, cost := f.judge(p)
	f.nodes = append(f.nodes, node{at: p, kind: kind, cost: cost, from: noNode, heaped: noNode})
	f.table[at] = slot{f.turn, key, i}
	return i
}

func (f *Finder) kindAt(p geom.BlockPos) Kind {
	s, ok := f.Blocks.Get(p)
	if !ok {
		return Blocked
	}
	return f.terrain.kinds[s]
}

// judge returns what it means to be at a place with the whole body.
func (f *Finder) judge(p geom.BlockPos) (Kind, float32) {
	costs, worst, kind := f.who.Costs, float32(0), Open
	for dx := range f.who.Width {
		for dz := range f.who.Width {
			for dy := range f.who.Height {
				k := f.stand(geom.BlockPos{X: p.X + dx, Y: p.Y + dy, Z: p.Z + dz}, dy == 0)
				c := costs[k]
				if k == Open && dy == 0 && f.who.Brushes && f.grows(up(p, -1)) {
					k, c = Walkable, costs[Walkable]
				} else if k == Open && c < 0 && f.who.Surfaces && f.kindAt(up(p, -1)) == Water {
					c = surfacing
				} else if k == Rail && f.who.Rails {
					c = 0
				}
				if k == Fence || c < 0 {
					return k, -1
				}
				if c > worst || c == worst && dy == 0 && k != Open {
					worst, kind = c, k
				}
			}
		}
	}
	return kind, worst
}

// grows reports whether a plant or the like is in a block, through which everybody walks.
func (f *Finder) grows(p geom.BlockPos) bool {
	s, ok := f.Blocks.Get(p)
	return ok && f.terrain.kinds[s] == Open && f.terrain.data.States[s].Flags&registry.Air == 0
}

// stand is kindAt with a look at what is below and, for feet, around.
func (f *Finder) stand(p geom.BlockPos, feet bool) Kind {
	k := f.kindAt(p)
	if k != Open || p.Y <= f.Lowest || !feet {
		return k
	}
	switch below := f.kindAt(up(p, -1)); below {
	case Open, Water, Lava:
		return Open
	case Fire, Thorns, Sticky:
		return below
	case Snow:
		return OnSnow
	}
	if f.calm(p) {
		return Walkable
	}
	near := Walkable
	for dx := int32(-1); dx <= 1; dx++ {
		for dz := int32(-1); dz <= 1; dz++ {
			if dx == 0 && dz == 0 {
				continue
			}
			for dy := int32(-1); dy <= 1; dy++ {
				switch f.kindAt(geom.BlockPos{X: p.X + dx, Y: p.Y + dy, Z: p.Z + dz}) {
				case Thorns:
					return NearThorns
				case Fire, Lava:
					near = NearFire
				case Water:
					if near == Walkable {
						near = NearWater
					}
				}
			}
		}
	}
	return near
}

// calm reports whether the sections around a place hold nothing that feet mind. Most land is like that, and there the look at
// every block around is not needed.
func (f *Finder) calm(p geom.BlockPos) bool {
	w, ok := f.Blocks.(*world.World)
	if !ok {
		return false
	}
	// Places follow each other closely, so where the last one had water or the like in its section, the next one mostly has too. It
	// goes on to look at every block then, without a question to the sections that costs a little as well.
	own := geom.BlockPos{X: p.X >> 4, Y: p.Y >> 4, Z: p.Z >> 4}
	if f.wary && f.rough == own {
		return false
	}
	low, high := (p.Y-1-w.Dim.MinY)>>4+1, (p.Y+1-w.Dim.MinY)>>4+1
	if c, i := w.Column(geom.ChunkPos{X: own.X, Z: own.Z}), (p.Y-w.Dim.MinY)>>4+1; c != nil && i >= 1 && i <= int32(len(c.Sec))-2 && f.holds(c, i)&minded != 0 {
		f.rough, f.wary = own, true
		return false
	}
	for x := (p.X - 1) >> 4; x <= (p.X+1)>>4; x++ {
		for z := (p.Z - 1) >> 4; z <= (p.Z+1)>>4; z++ {
			c := w.Column(geom.ChunkPos{X: x, Z: z})
			if c == nil {
				continue // nothing is known there, which nobody minds
			}
			for i := max(low, 1); i <= min(high, int32(len(c.Sec))-2); i++ {
				if f.holds(c, i)&minded != 0 {
					return false
				}
			}
		}
	}
	return minded>>f.terrain.kinds[0]&1 == 0 // which is what lies beyond the height of the world
}

// holds returns the kinds of blocks that a section may have. It reads its palette, which keeps what was there once, so some of them
// may be gone.
func (f *Finder) holds(c *world.Column, section int32) uint32 {
	s := &c.Sec[section]
	if s.NonAir == 0 {
		return 1 << Open
	}
	k := &f.known[(uint32(c.Pos.X)*0x9E3779B1^uint32(c.Pos.Z)*0x85EBCA6B^uint32(section)*0xC2B2AE35)>>26]
	if k.column != c || k.section != section || k.rev != s.Rev {
		*k = contents{c, section, s.Rev, f.terrain.kindsIn(c.Blocks(int(section)))}
	}
	return k.kinds
}

// Forget lets go of the chunks that the finder remembers something of. Whoever keeps a finder for long calls it now and then, so that
// chunks that are gone can be freed.
func (f *Finder) Forget() {
	clear(f.known[:])
	f.wary = false
}

// floor returns the height at which feet stand in a block. Above lava it is the bottom of that lava, so the only way out of deep lava leads
// down or through more of it.
func (f *Finder) floor(p geom.BlockPos) float64 {
	if f.who.Swims && f.kindAt(p) == Water {
		return float64(p.Y) + openBelow
	}
	if s, ok := f.Blocks.Get(up(p, -1)); ok {
		if top := f.terrain.tops[s]; top > 0 {
			return float64(p.Y-1) + float64(top)
		}
		if f.terrain.kinds[s] == Lava {
			return float64(p.Y - 1)
		}
	}
	return float64(p.Y)
}

var ways = [8][2]int32{{0, 1}, {-1, 0}, {1, 0}, {0, -1}, {-1, 1}, {1, 1}, {-1, -1}, {1, -1}}

// corners are the straight ways beside each diagonal one.
var corners = [4][2]int{{0, 1}, {0, 2}, {3, 1}, {3, 2}}

func (f *Finder) spread(i int32) {
	at := f.nodes[i].at
	floor := f.floor(at)
	climb := int32(max(1, f.who.Climb))
	if f.nodes[i].kind == Sticky || f.who.Costs[f.kindAt(up(at, f.who.Height))] < 0 {
		climb = 0
	}
	var next [4]int32
	for k, w := range ways[:4] {
		next[k] = f.step(geom.BlockPos{X: at.X + w[0], Y: at.Y, Z: at.Z + w[1]}, climb, floor)
		if n := next[k]; n != noNode && f.nodes[n].cost >= 0 {
			f.reached(i, n, straightOn)
		}
	}
	for k, c := range corners {
		a, b := next[c[0]], next[c[1]]
		if a == noNode || b == noNode || !f.beside(a, at) || !f.beside(b, at) {
			continue
		}
		w := ways[4+k]
		if n := f.step(geom.BlockPos{X: at.X + w[0], Y: at.Y, Z: at.Z + w[1]}, climb, floor); n != noNode && f.nodes[n].cost >= 0 {
			f.reached(i, n, diagonal)
		}
	}
}

// beside reports whether a corner can be cut along a node.
func (f *Finder) beside(i int32, at geom.BlockPos) bool {
	n := &f.nodes[i]
	return n.at.Y <= at.Y && n.kind != OpenDoor && n.kind != WoodenDoor && (n.cost >= 0 || n.at.Y < at.Y)
}

// step returns where one gets on the way to a place next to a floor: there, on top of what is there, or below it.
func (f *Finder) step(p geom.BlockPos, climb int32, floor float64) int32 {
	for {
		if f.floor(p)-floor > max(jump, f.who.Climb) {
			return noNode
		}
		i := f.look(p)
		if i == noNode {
			return noNode
		}
		n := &f.nodes[i]
		if n.cost < 0 {
			if climb == 0 || n.kind != Blocked && n.kind != Leaves && n.kind != WoodenDoor && n.kind != IronDoor {
				return i
			}
			climb--
			p.Y++
			continue
		}
		if n.kind == Open {
			return f.fall(p)
		}
		if n.kind == Water && !f.who.Swims {
			return f.sink(i)
		}
		return i
	}
}

// fall returns where one lands below a place without ground.
func (f *Finder) fall(p geom.BlockPos) int32 {
	for range f.who.Drop {
		p.Y--
		if p.Y < f.Lowest {
			return noNode
		}
		i := f.look(p)
		if i == noNode || f.nodes[i].cost < 0 {
			return noNode
		}
		if f.nodes[i].kind != Open {
			return i
		}
	}
	return noNode
}

// sink returns the bottom of the water at a node.
func (f *Finder) sink(i int32) int32 {
	for {
		at := up(f.nodes[i].at, -1)
		if f.kindAt(at) != Water { // the head can still be in water when the feet are not
			return i
		}
		below := f.look(at)
		if below == noNode || f.nodes[below].kind != Water {
			return i
		}
		i = below
	}
}

// reached improves the way to a node with the one that comes from another.
func (f *Finder) reached(from, to int32, length float32) {
	a, b := &f.nodes[from], &f.nodes[to]
	if b.closed {
		return
	}
	if a.at.Y != b.at.Y {
		length = distance(a.at, b.at)
	}
	if a.walked+length >= f.limit {
		return
	}
	toll := a.toll + length + b.cost
	if b.heaped != noNode && toll >= b.toll {
		return
	}
	b.from, b.toll, b.walked = from, toll, a.walked+length
	b.left = distance(b.at, f.goal)
	b.guess = toll + b.left*greed
	if b.heaped == noNode {
		f.push(to)
	} else {
		f.rise(b.heaped)
	}
}

func (f *Finder) push(i int32) {
	f.heap = append(f.heap, i)
	f.nodes[i].heaped = int32(len(f.heap) - 1)
	f.rise(int32(len(f.heap) - 1))
}

func (f *Finder) swap(a, b int32) {
	f.heap[a], f.heap[b] = f.heap[b], f.heap[a]
	f.nodes[f.heap[a]].heaped, f.nodes[f.heap[b]].heaped = a, b
}

func (f *Finder) guess(at int32) float32 { return f.nodes[f.heap[at]].guess }

func (f *Finder) rise(at int32) {
	for at > 0 {
		parent := (at - 1) / 2
		if f.guess(parent) <= f.guess(at) {
			return
		}
		f.swap(at, parent)
		at = parent
	}
}

func (f *Finder) pop() int32 {
	top, last := f.heap[0], int32(len(f.heap)-1)
	f.swap(0, last)
	f.heap = f.heap[:last]
	f.nodes[top].heaped = noNode
	for at := int32(0); ; {
		least := at
		for child := 2*at + 1; child <= 2*at+2 && child < last; child++ {
			if f.guess(child) < f.guess(least) {
				least = child
			}
		}
		if least == at {
			return top
		}
		f.swap(at, least)
		at = least
	}
}

// Kind returns what it means to have the feet at a place, with a look at what is below and around.
func (f *Finder) Kind(p geom.BlockPos) Kind { return f.stand(p, true) }

// Stands reports whether there is ground to stand on at a place, and no wall.
func (f *Finder) Stands(p geom.BlockPos) bool {
	switch f.stand(p, true) {
	case Open, Blocked, Fence, Water, Lava, Leaves:
		return false
	}
	return true
}

// Fits reports whether somebody may be at a place with its whole body.
func (f *Finder) Fits(who *Walker, p geom.BlockPos) bool {
	f.who = who
	_, cost := f.judge(p)
	return cost >= 0
}

// Floor returns the height at which feet stand at a place.
func (f *Finder) Floor(p geom.BlockPos) float64 {
	if f.kindAt(p) == Water {
		return float64(p.Y)
	}
	if s, ok := f.Blocks.Get(up(p, -1)); ok {
		if top := f.terrain.tops[s]; top > 0 || f.terrain.kinds[s] == Snow {
			return float64(p.Y-1) + float64(top)
		}
	}
	return float64(p.Y)
}

func (f *Finder) solid(p geom.BlockPos) bool {
	switch f.kindAt(p) {
	case Blocked, Fence, Leaves:
		return true
	}
	return false
}

// Ground returns where one stands who wants to be at p: on top of what is there, or below it. It looks at most depth
// blocks far.
func (f *Finder) Ground(p geom.BlockPos, depth int32) geom.BlockPos {
	at := p
	for range depth {
		if !f.solid(at) {
			break
		}
		at.Y++
	}
	for range depth {
		if f.kindAt(at) != Open || f.kindAt(up(at, -1)) != Open {
			return at
		}
		at.Y--
	}
	return p
}

// Surface returns the highest place in the water or lava at p, or p itself where there is none.
func (f *Finder) Surface(p geom.BlockPos) geom.BlockPos {
	fluid := f.kindAt(p)
	if fluid != Water && fluid != Lava {
		return p
	}
	for range farthest {
		if f.kindAt(up(p, 1)) != fluid {
			return p
		}
		p.Y++
	}
	return p
}

// Bed returns the lowest place in the water at p, or p itself where there is none.
func (f *Finder) Bed(p geom.BlockPos) geom.BlockPos {
	if f.kindAt(p) != Water {
		return p
	}
	for range farthest {
		if f.kindAt(up(p, -1)) != Water {
			return p
		}
		p.Y--
	}
	return p
}
