package feature

import (
	"math"
	"math/bits"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/angle"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() {
	kinds["ore"] = (*Book).ore
	kinds["scattered_ore"] = (*Book).scattered
}

// ore puts a blob into the ground. How blobs look was found from 2400 of them that the game made in a world of solid stone: a row of balls,
// as many as the size says, from one end to the other. The ends lie an eighth of the size to both sides of the place, in a drawn direction,
// each one or two blocks below it or at its height. The balls are thickest in the middle.
type ore struct {
	size    int32
	discard float32 // the chance that a block beside air is left out
	targets []oreTarget
	picky   bool  // a target tells kinds of air apart
	table   table // by state, the state that a target leaves for it; nil when a target is not a plain set of states
	angles  angle.Way
	old     bool // the version is one before 26.4: see byBall, and the box of reachesGround is one block wider
}

// table gives the state that a target leaves for every state of the blocks that it holds, or none. It is made when the JSON is read.
type table []State

type oreTarget struct {
	holds rule
	state State
}

// cheap reports whether every target is a plain set of states, so that the table by state answers all of them.
func (f *ore) cheap() bool {
	if f.picky {
		return false
	}
	for i := range f.targets {
		if _, ok := f.targets[i].holds.(stateRule); !ok {
			return false
		}
	}
	return true
}

// plain stands for the same question once the table was made.
func (f *ore) plain() bool { return f.table != nil }

// noState is what the table holds for a state that no target takes.
const noState = ^State(0)

// makeTable gives the state that a target leaves for every state of the blocks that it holds, or none. It is made when the JSON is read.
func (f *ore) makeTable(states int) {
	t := make(table, states)
	for i := range t {
		t[i] = noState
	}
	for i := len(f.targets) - 1; i >= 0; i-- { // the state that stays is the one of the first target that fits
		if s, ok := f.targets[i].holds.(stateRule); ok {
			for j := range t {
				if s.in.Has(State(j)) {
					t[j] = f.targets[i].state
				}
			}
		}
	}
	f.table = t
}

func (a *Area) besideAir(x, y, z int32) bool {
	for side := geom.Down; side <= geom.East; side++ {
		if a.IsAir(a.near(x, y, z, side)) {
			return true
		}
	}
	return false
}

func (b *Book) ore(o *object) (Feature, error) {
	f := &ore{angles: b.angles, old: b.old, size: o.integer("size"), discard: float32(o.number("discard_chance_on_air_exposure"))}
	for _, raw := range o.list("targets") {
		t := open(raw, "")
		f.targets = append(f.targets, oreTarget{b.ruleOf(t, "target"), b.stateOf(t, "state")})
		f.picky = f.picky || b.tellsAirs(f.targets[len(f.targets)-1].holds)
		o.fail(t.end())
	}
	if f.size < 0 || f.size > maxOre {
		o.fail(ErrUnsupported)
	}
	if f.cheap() {
		f.makeTable(len(b.Data.States))
		f.table = b.oneTable(f.table)
	}
	return f, o.end()
}

// scattered puts single blocks around a place, each a little further away than the one before. The places of all 3312 blocks of such ores in
// a world for experiments were foretold by it.
type scattered struct{ ore }

func (b *Book) scattered(o *object) (Feature, error) {
	f, err := b.ore(o)
	if err != nil {
		return nil, err
	}
	return &scattered{*f.(*ore)}, nil
}

func (f *scattered) Place(a *Area, r random.Source, x, y, z int32) bool {
	for k := range r.IntN(f.size + 1) {
		far := float32(min(k, 7))
		off := func() int32 { return int32(math.Floor(float64((r.Float()-r.Float())*far) + 0.5)) }
		px := x + off()
		py := y + off()
		pz := z + off()
		if py >= a.Bottom && py < a.Top {
			f.put(a, r, px, py, pz)
		}
	}
	return true
}

// reachesGround reports whether a box around the blob comes down to the ground somewhere. If not, the game draws no more numbers. The box is as
// long as the row and as thick as the thickest ball, rounded up; of 288 other boxes none fits what the game did. The column in the middle is
// asked first, since it holds for a blob that lies in the ground.
func (f *ore) reachesGround(a *Area, x, y, z int32) bool {
	thick := (f.size + 8 + 15) / 16 // half of (2*size/16 + 1), rounded up
	reach := (f.size+7)/8 + thick
	limit := y - 2 - thick
	end := reach // how far the box goes to the south and the east
	if f.old {
		end++ // src/measure/old_most.sh of the oracle: 1,993 wrong blocks of ore in four places with it, 8,000 without
	}
	if limit <= a.Height(FloorOfGround, x, z) {
		return true
	}
	// The rest of the box is read as the heights of the chunks lie in memory: a row of one chunk at a time.
	for pz := z - reach; pz < z+end; pz++ {
		for px := x - reach; px < x+end; {
			c := a.chunk(px, pz)
			if c == nil {
				if limit <= a.Bottom {
					return true // a place too far away has the ground of the whole world
				}
				px++
				continue
			}
			if c.late != 0 {
				a.Height(FloorOfGround, px, pz)
			}
			at, left, right := (pz&15)<<4, max(px, c.X<<4), min((c.X+1)<<4, x+end)
			if slices.Max(c.Heights[FloorOfGround][at|int32(left&15):at|int32((right-1)&15)+1]) >= limit {
				return true
			}
			px = right
		}
	}
	return false
}

const (
	maxOre  = 64
	oreWide = 40 // no blob reaches over a box of so many blocks

	ballWide = 16 // and no ball of it over so many: the largest is 9 blocks thick
)

type ball struct{ x, y, z, r float64 }

// holds reports whether another ball lies inside of this one.
func (b *ball) holds(c *ball) bool {
	dx, dy, dz, wider := b.x-c.x, b.y-c.y, b.z-c.z, b.r-c.r
	return wider >= 0 && float64(wider*wider) > float64(dx*dx)+float64(dy*dy)+float64(dz*dz)
}

// blob is the memory for one of them.
type blob struct {
	balls   [maxOre]ball              // of which only byBall reads all
	columns [oreWide * oreWide]uint64 // by x and z, a bit for each y
}

func (f *ore) Place(a *Area, r random.Source, x, y, z int32) bool {
	turn := float64(r.Float() * float32(math.Pi))
	reach := float64(f.size) / 8
	dx, dz := random.Sine(turn)*reach, random.Cosine(turn)*reach
	y0, y1 := float64(y+r.IntN(3)-2), float64(y+r.IntN(3)-2)
	b := &a.blob // every column of the last blob was zeroed again after it
	if !f.reachesGround(a, x, y, z) {
		return false
	}
	byBall := f.old && f.discard > 0 && f.discard < 1
	n := int(f.size)
	x0, low, z0 := x-oreWide/2, y-oreWide/2, z-oreWide/2
	xa, xb, za, zb := int32(oreWide), int32(-1), int32(oreWide), int32(-1) // the columns that have something
	for k := range n {
		t := float32(k) / float32(n)
		thick := float64(f.angles.Sin(float64(float32(math.Pi)*t))+1) * r.Double() * float64(f.size) / 16
		b.balls[k] = ball{float64(x) + dx - 2*dx*float64(t), y0 + (y1-y0)*float64(t), float64(z) + dz - 2*dz*float64(t), (thick + 1) / 2}
	}
	if byBall {
		return f.byBall(a, r, b, x0, low, z0)
	}
	in := hidden(b.balls[:n], math.Sqrt(4*dx*dx+4*dz*dz+(y1-y0)*(y1-y0))/float64(n))
	for left := ^in & (1<<n - 1); left != 0; left &= left - 1 {
		c := &b.balls[bits.TrailingZeros64(left)]
		pa, pb := int32(math.Floor(c.x-c.r))-x0, int32(math.Floor(c.x+c.r))-x0
		qa, qb := int32(math.Floor(c.z-c.r))-z0, int32(math.Floor(c.z+c.r))-z0
		xa, xb, za, zb = min(xa, pa), max(xb, pb), min(za, qa), max(zb, qb)
		ya, yb := int32(math.Floor(c.y-c.r)), int32(math.Floor(c.y+c.r))
		// A block lies in the ball when the squares of how far it is along each axis, in parts of the radius, add up to less than 1. They are worked out once for all columns.
		var deep, tall [ballWide]float64
		for i := range deep[:min(qb-qa+1, ballWide)] {
			w := (float64(qa+int32(i)+z0) + 0.5 - c.z) / c.r
			deep[i] = w * w
		}
		for i := range tall[:min(yb-ya+1, ballWide)] {
			v := (float64(ya+int32(i)) + 0.5 - c.y) / c.r
			tall[i] = v * v
		}
		for p := pa; p <= pb; p++ {
			u := (float64(p+x0) + 0.5 - c.x) / c.r
			u *= u
			if u >= 1 {
				continue
			}
			columns := b.columns[p*oreWide+qa:][:qb-qa+1]
			for q := range columns {
				flat := u + deep[q&(ballWide-1)]
				if flat >= 1 {
					continue // the column lies beside the ball, at every height
				}
				lo, hi := int32(0), yb-ya
				for lo <= hi && flat+tall[lo&(ballWide-1)] >= 1 {
					lo++
				}
				for hi > lo && flat+tall[hi&(ballWide-1)] >= 1 {
					hi--
				}
				if lo <= hi {
					columns[q] |= (1<<(hi-lo+1) - 1) << (ya + lo - low)
				}
			}
		}
	}
	// the game looks at the blocks by x, z and y. That matters where a number decides about blocks beside air
	some := false
	if xa > xb {
		return false // no ball reached over a column
	}
	if f.plain() {
		f.fill(a, r, b, x0, low, z0, xa, xb, za, zb, &some)
		return some
	}
	for p := xa; p <= xb; p++ {
		for q := za; q <= zb; q++ {
			at := &b.columns[p*oreWide+q]
			for left := *at; left != 0; left &= left - 1 {
				if h := low + int32(bits.TrailingZeros64(left)); h >= a.Bottom && h < a.Top && f.put(a, r, p+x0, h, q+z0) {
					some = true
				}
			}
			*at = 0
		}
	}
	return some
}

// hidden returns the balls of a row, one bit for each, that lie inside of another one and add nothing to the blob. The balls are a quarter of a block apart and as thick as chance has it,
// so these are most of a large blob. What rounding does to the places of balls and to blocks at the edge is far less than the gap.
func hidden(balls []ball, apart float64) (in uint64) {
	const gap = 1e-4
	reach := -apart // how thick a ball here could be and still be inside of one before it
	for k := range balls {
		if reach -= apart; reach > balls[k].r+gap {
			in |= 1 << k
		} else {
			reach = max(reach, balls[k].r)
		}
	}
	reach = -apart
	for k := len(balls) - 1; k >= 0; k-- {
		if reach -= apart; reach > balls[k].r+gap {
			in |= 1 << k
		} else {
			reach = max(reach, balls[k].r)
		}
	}
	return in
}

// byBall puts the blocks of one ball after the other, each by x, y and z, as the versions before 26.4 do. A ball that lies inside of a later one is left out, so that its
// blocks come with that one. Both matter for ores of which some blocks beside air are left out by luck: src/measure/old_ore2.py of the oracle has 2,304 veins in rock full
// of holes, all right so, 200 of the first 200 against 170 and less with another order and 179 with all balls. The columns of the blob have to be empty, and are so again.
func (f *ore) byBall(a *Area, r random.Source, b *blob, x0, low, z0 int32) bool {
	some, balls := false, b.balls[:f.size]
	for i, c := range balls {
		if slices.ContainsFunc(balls[i+1:], func(d ball) bool { return d.holds(&c) }) {
			continue
		}
		pa, pb := int32(math.Floor(c.x-c.r)), int32(math.Floor(c.x+c.r))
		ya, yb := int32(math.Floor(c.y-c.r)), int32(math.Floor(c.y+c.r))
		qa, qb := int32(math.Floor(c.z-c.r)), int32(math.Floor(c.z+c.r))
		for px := pa; px <= pb; px++ {
			u := (float64(px) + 0.5 - c.x) / c.r
			if u *= u; u >= 1 {
				continue
			}
			for h := max(ya, a.Bottom); h <= min(yb, a.Top-1); h++ {
				for pz := qa; pz <= qb; pz++ {
					w := (float64(pz) + 0.5 - c.z) / c.r
					at, bit := &b.columns[(px-x0)*oreWide+pz-z0], uint64(1)<<(h-low)
					if *at&bit != 0 || !inside(h, u+w*w, c.y, c.r) {
						continue
					}
					*at |= bit
					some = f.put(a, r, px, h, pz) || some
				}
			}
		}
	}
	for _, c := range b.balls[:f.size] {
		for px := int32(math.Floor(c.x - c.r)); px <= int32(math.Floor(c.x+c.r)); px++ {
			clear(b.columns[(px-x0)*oreWide+int32(math.Floor(c.z-c.r))-z0 : (px-x0)*oreWide+int32(math.Floor(c.z+c.r))-z0+1])
		}
	}
	return some
}

// inside reports whether a block of a column lies in a ball, as Place works it out for whole columns.
func inside(h int32, flat, y, r float64) bool {
	v := (float64(h) + 0.5 - y) / r
	return flat+v*v < 1
}

// put replaces a block by the first target that fits it.
func (f *ore) put(a *Area, r random.Source, x, y, z int32) bool {
	s := a.Get(x, y, z)
	blank := false
	if f.picky {
		seen := a.seen(s, x, y, z)
		blank, s = seen != s, seen
	}
	for i := range f.targets {
		t := &f.targets[i]
		if !t.holds.matches(a, s, y, r) {
			continue
		}
		if f.discard > 0 && (f.discard >= 1 || r.Float() < f.discard) && a.besideAir(x, y, z) {
			continue
		}
		if !blank || t.state != a.Air {
			a.Set(x, y, z, t.state)
		}
		return true
	}
	return false
}

// fill changes the blocks of a blob when the targets are plain sets of states: each column is looked for once, written to and measured once.
// Most blobs lie in one chunk. Blocks are still asked about by x, then z, then y.
func (f *ore) fill(a *Area, r random.Source, b *blob, x0, low, z0, xa, xb, za, zb int32, some *bool) {
	y0 := low // where the columns of the blob begin in the world
	for p := xa; p <= xb; p++ {
		px := p + x0
		for q := za; q <= zb; q++ {
			at := &b.columns[p*oreWide+q]
			if left := *at; left != 0 {
				f.pour(a, r, px, q+z0, y0, left, some)
				*at = 0
			}
		}
	}
}

// pour changes the blocks of one column of a blob, given by the lowest height and by the bitset of the heights above it. The chunk is found
// once for the column, the states are written into it as Set does, and the heights of the column are found again once.
func (f *ore) pour(a *Area, r random.Source, x, z, low int32, heights uint64, some *bool) {
	c := a.chunk(x, z)
	if c == nil {
		return
	}
	column, bottom := z&15<<4|x&15, a.Bottom-low // bottom is the first bit of the world in the bitset
	if heights &= worldBits(bottom, a.Top-low-1); heights == 0 {
		return // the whole column lies outside of the world
	}
	first := low + int32(bits.TrailingZeros64(heights)) // the lowest block of the column that is in the world
	t, tiles := f.table, len(c.Tiles) > 0
	for left := heights; left != 0; left &= left - 1 {
		i := int32(bits.TrailingZeros64(left))
		at := &c.States[(i-bottom)<<8|column]
		s := t[*at]
		if s == noState {
			continue
		}
		// A block beside air may be left out, and that has to be looked at before the state is changed.
		if f.discard > 0 && !f.keep(r, a, x, low+i, z) {
			continue
		}
		if tiles && a.Tall[*at] {
			a.Set(x, low+i, z, s) // the block may hold something, which has to go
		} else {
			*at = s
		}
		*some = true
	}
	f.rise(a, c, column, first)
}

// worldBits leaves out the bits of a blob that lie below or above the world, given the first and the last bit of it.
func worldBits(from, to int32) uint64 {
	if to < 0 || from > 63 {
		return 0
	}
	from, to = max(from, 0), min(to, 63)
	if from == 0 && to == 63 {
		return ^uint64(0)
	}
	mask := ^uint64(0) << uint(from)
	if to < 63 {
		mask &= ^uint64(0) >> uint(63-to)
	}
	return mask
}

// keep reports whether a block that a target holds stays: the chance of leaving it out is drawn, then the block is looked at.
func (f *ore) keep(r random.Source, a *Area, x, y, z int32) bool {
	return f.discard < 1 && r.Float() >= f.discard || !a.besideAir(x, y, z)
}

// rise finds the heights of a column again after the lowest block that may change, the ground of the blob, was looked at.
func (f *ore) rise(a *Area, c *Chunk, column, y int32) {
	if y < a.Top-1 {
		a.remeasure(c, column, max(y+1, a.Bottom))
	}
}
