package feature

// PROVENANCE: src/measure/ice*.py of the oracle, NOTES-ice.md there: 9,000 icebergs in water, ice, packed ice and mixtures with caves, and 3,600 that cross each
// other, block by block. Two long ones of these differ, where the sine of the JVM is not the nearest float64, see random.Sine. Not measured: what it returns.

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["iceberg"] = (*Book).iceberg }

// iceberg floats at the level of the sea, wherever it starts. It is round or long, it may have snow on top, and a hole may go through its side.
type iceberg struct {
	ice, snow, water State
	role             []uint8 // by state, what it is for an iceberg
}

// What a state can be for an iceberg.
const (
	bergYields = 1 << iota // the iceberg takes its place
	bergIce                // what holes and smoothing take away
	bergAir                // nothing stands on it
	bergWater              // no snow falls into it
)

const (
	bergHalf = 11 // how far an iceberg reaches to each side at most, one less towards south and east
	bergTall = 43 // one more than there can be layers above the sea
	bergNear = (bergHalf/2 + 1) * (bergHalf/2 + 1)
)

func (b *Book) iceberg(o *object) (Feature, error) {
	f := &iceberg{ice: b.stateOf(o, "state"), snow: b.parsed(o, "snow_block"), water: b.parsed(o, "water[level=0]"), role: make([]uint8, len(b.Data.States))}
	for _, k := range []struct {
		role uint8
		set  *Set
	}{
		{bergYields | bergAir, b.airs()}, {bergYields, b.namedFor(o, "ice")}, {bergYields | bergIce, b.namedFor(o, "snow_block")},
		{bergYields | bergWater, b.namedFor(o, "water")}, {bergIce, b.namedFor(o, "packed_ice", "blue_ice")},
	} {
		for s := range f.role {
			if k.set.Has(State(s)) {
				f.role[s] |= k.role
			}
		}
	}
	return f, o.end()
}

// berg is one iceberg while it is made. Heights count from the first layer above the sea.
type berg struct {
	*iceberg
	a             *Area
	r             random.Source
	x, y, z       int32
	tall, deep    int32 // layers above and below
	wide          int32 // the radius in the middle is half of it
	length, width int32 // half of both for a long one, otherwise only the hole has to do with them
	flakes        int32 // in how many layers snow and ice lie side by side, or 0 without snow
	long          bool
	sin, cos      float64 // of its direction
}

func (f *iceberg) Place(a *Area, r random.Source, x, _, z int32) bool {
	b := berg{iceberg: f, a: a, r: r, x: x, y: a.SeaLevel, z: z}
	snowy := r.Double() > 0.7
	turn := r.Double() * 2 * math.Pi
	b.length, b.width = bergHalf-r.IntN(5), 3+r.IntN(3)
	b.long = r.Double() > 0.7
	if b.long {
		b.tall = 6 + r.IntN(6)
	} else if b.tall = 3 + r.IntN(15); r.Double() > 0.9 {
		b.tall += 7 + r.IntN(19)
	}
	b.deep = min(b.tall+r.IntN(11), 18)
	b.wide = min(b.tall+r.IntN(7)-r.IntN(5), bergHalf)
	if b.long {
		b.sin, b.cos = random.Sine(turn), random.Cosine(turn)
	}
	if snowy {
		b.flakes = b.tall / 2
		if b.long {
			b.flakes = b.tall / 3
		}
	}
	if b.long {
		b.longTop()
		b.smooth()
		b.longFoot()
	} else {
		b.roundTop()
		b.smooth()
		b.roundFoot()
	}
	b.hole(turn)
	return true
}

// mostOfFloat is the largest number that Float can give.
const mostOfFloat = 1 - 0x1p-24

// radiusOfDome and radiusOfTower are the radii of a layer above the sea in a low and in a high iceberg, for a random number u. They may be below 0 near the top.
func (b *berg) radiusOfDome(y int32, u float32) int32 {
	return ceil32(float32(float32(1-float32(float32(y*y)/float32(float32(b.tall)*(3.5-u))))*float32(b.wide)) / 2)
}

func (b *berg) radiusOfTower(y int32, u float32) int32 {
	return ceil32(float32(float32(1-float32(float32(y)/float32(float32(b.tall)*(1.4-float32(0.4*u)))))*float32(b.wide)) / 2)
}

// radiusBelow is the radius of a layer below the sea, when the iceberg is so deep.
func (b *berg) radiusBelow(y, deep int32, u float32) int32 {
	return ceil32(float32(float32(1-float32(float32(y)/float32(float32(deep)*(1+u/2))))*float32(b.wide)) / 2)
}

func ceil32(v float32) int32 { return int32(math.Ceil(float64(v))) }

// radiusAbove draws the radius of a layer above the sea. Icebergs of 16 to 19 layers are low in some places and high in others.
func (b *berg) radiusAbove(y int32) int32 {
	u := b.r.Float()
	if b.tall <= 15+b.r.IntN(5) {
		return b.radiusOfDome(y, u)
	}
	if y < 3+b.r.IntN(6) {
		y /= 2
	}
	return b.radiusOfTower(y, u)
}

// drawn says for each x how many random numbers a column takes that is too far away from the middle for any block. A place without blocks takes some for its
// radius and one more when its x is below that. Where the numbers decide which it is, the layer has to be looked at.
type drawn [2 * bergHalf]struct {
	before [bergTall]uint8 // the numbers of the layers since the one that was looked at before, the last one is for those after all
	open   [bergTall]uint8 // the layers to look at
	n      int
}

func (d *drawn) add(y int32, numbers uint8, one, other int32) {
	lowest, highest := min(one, other), max(one, other)
	for i := range d {
		c, x := &d[i], int32(i)-bergHalf
		switch {
		case x < lowest:
			c.before[c.n] += numbers + 1
		case x >= highest:
			c.before[c.n] += numbers
		default:
			c.open[c.n] = uint8(y)
			c.n++
			c.before[c.n] = 0
		}
	}
}

func (b *berg) drawnAbove(d *drawn) {
	for y := range b.tall {
		switch {
		case b.tall <= 15:
			d.add(y, 2, b.radiusOfDome(y, mostOfFloat), b.radiusOfDome(y, 0))
		case b.tall < 20: // one or the other
			d.add(y, 0, -2*bergHalf, 2*bergHalf)
		case y < 3:
			d.add(y, 3, b.radiusOfTower(y/2, mostOfFloat), b.radiusOfTower(y/2, 0))
		case y < 8:
			d.add(y, 3, b.radiusOfTower(y, mostOfFloat), b.radiusOfTower(y/2, 0))
		default:
			d.add(y, 3, b.radiusOfTower(y, mostOfFloat), b.radiusOfTower(y, 0))
		}
	}
}

func (b *berg) drawnBelow(d *drawn) {
	for y := int32(1); y < b.deep; y++ {
		d.add(y, 1, b.radiusBelow(y, b.deep, 0), b.radiusBelow(y, b.deep, mostOfFloat))
	}
}

// skip takes the random numbers of a column without blocks.
func (b *berg) skip(d *drawn, dx int32, above bool) {
	c := &d[dx+bergHalf]
	for i, y := range c.open[:c.n] {
		b.r.Consume(int(c.before[i]))
		var radius int32
		if above {
			radius = b.radiusAbove(int32(y))
		} else {
			radius = b.radiusBelow(int32(y), b.deep, b.r.Float())
		}
		if dx < radius {
			b.r.Consume(1)
		}
	}
	b.r.Consume(int(c.before[c.n]))
}

func (b *berg) roundTop() {
	var d drawn
	b.drawnAbove(&d)
	for dx := int32(-bergHalf); dx < bergHalf; dx++ {
		for dz := int32(-bergHalf); dz < bergHalf; dz++ {
			far := dx*dx + dz*dz
			if far >= bergNear {
				b.skip(&d, dx, true)
				continue
			}
			for y := range b.tall {
				if radius := b.radiusAbove(y); dx < radius && b.round(far, radius) {
					b.put(dx, y, dz)
				}
			}
		}
	}
}

func (b *berg) roundFoot() {
	var d drawn
	b.drawnBelow(&d)
	for dx := int32(-bergHalf); dx < bergHalf; dx++ {
		for dz := int32(-bergHalf); dz < bergHalf; dz++ {
			far := dx*dx + dz*dz
			if far >= bergNear {
				b.skip(&d, dx, false)
				continue
			}
			for y := int32(1); y < b.deep; y++ {
				if radius := b.radiusBelow(y, b.deep, b.r.Float()); dx < radius && b.round(far, radius) {
					b.put(dx, -y, dz)
				}
			}
		}
	}
}

// round reports whether a place belongs to a round iceberg, with the square of how far it lies from the middle. Near the edge one place of ten is left out.
func (b *berg) round(far, radius int32) bool {
	u := min(max(b.r.Float(), 0.2), 0.8)
	if radius == 0 {
		return false
	}
	v := float32(far-radius*radius) + float32(10*u)/float32(radius)
	return v < 0 && (v <= float32(-6-b.r.IntN(3)) || b.r.Double() <= 0.9)
}

// oval is the value of a place for an ellipse with half axes that may be below 0. It is below 0 inside. Without an axis there is no inside.
func oval(p, q float64, length, width int32) float64 {
	p /= float64(length)
	q /= float64(width)
	return float64(p*p) + float64(q*q) - 1
}

func (b *berg) turned(dx, dz int32) (p, q float64) {
	x, z := float64(dx), float64(dz)
	return float64(x*b.cos) - float64(z*b.sin), float64(x*b.sin) + float64(z*b.cos)
}

// longTop is an oval in each layer. It takes random numbers where it is only.
func (b *berg) longTop() {
	for dx := -b.length; dx < b.length; dx++ {
		for dz := -b.length; dz < b.length; dz++ {
			p, q := b.turned(dx, dz)
			for y := range b.tall {
				width := b.width - max(0, 4-b.tall+y)
				if v := oval(p, q, b.length, width); width > 0 && v < 0 && b.solid(v) {
					b.put(dx, y, dz)
				}
			}
		}
	}
}

// longFoot is an oval that becomes shorter towards the bottom, and longer again when the iceberg is deep.
func (b *berg) longFoot() {
	var length [18]int32
	for y := int32(1); y < b.deep; y++ {
		length[y] = ceil32(float32(b.length) * (1 - float32(float32(y*y)/float32(8*b.deep))))
	}
	for dx := -b.length; dx < b.length; dx++ {
		for dz := -b.length; dz < b.length; dz++ {
			p, q := b.turned(dx, dz)
			for y := int32(1); y < b.deep; y++ {
				u := b.r.Float()
				if v := oval(p, q, length[y], b.width); length[y] != 0 && v < 0 && dx < b.radiusBelow(y, b.deep, u) && b.solid(v) {
					b.put(dx, -y, dz)
				}
			}
		}
	}
}

func (b *berg) solid(v float64) bool { return v <= -0.5 || b.r.Double() <= 0.9 }

// put places a block, if what is there gives way.
func (b *berg) put(dx, y, dz int32) {
	x, z := b.x+dx, b.z+dz
	old := b.role[b.a.Get(x, b.y+y, z)]
	if old&bergYields == 0 {
		return
	}
	s := b.ice
	bare := b.long && b.r.Double() <= 0.05
	if b.flakes > 0 && old&bergWater == 0 && 5*(y+b.r.IntN(b.flakes)) >= 2*b.tall && !bare && y >= 0 {
		s = b.snow
	}
	b.a.Set(x, b.y+y, z, s)
}

// smooth takes away what stands on air, with whatever lies on it, and what has other ice at one side at most. Ice that was there before is treated alike.
func (b *berg) smooth() {
	half := b.wide / 2
	if b.long {
		half = b.length
	}
	is := func(x, y, z int32, role uint8) bool { return b.role[b.a.Get(x, y, z)]&role != 0 }
	for x := b.x - half; x <= b.x+half; x++ {
		for z := b.z - half; z <= b.z+half; z++ {
			for y := b.y; y <= b.y+b.tall; y++ {
				if !is(x, y, z, bergIce) {
					continue
				}
				if is(x, y-1, z, bergAir) {
					b.a.Set(x, y, z, b.a.Air)
					b.a.Set(x, y+1, z, b.a.Air)
					continue
				}
				open := 0
				for _, d := range compass {
					if !is(x+d[0], y, z+d[1], bergIce) {
						open++
					}
				}
				if open >= 3 {
					b.a.Set(x, y, z, b.a.Air)
				}
			}
		}
	}
}

// hole takes an oval out of each layer, often at the side. In a long iceberg it lies across.
func (b *berg) hole(turn float64) {
	least := 0.7
	if b.long {
		least = 0.1
	}
	if b.r.Double() <= least {
		return
	}
	west, north := b.r.Bool(), b.r.Bool()
	dx, dz := b.aside(), b.aside()
	if b.long {
		dx = b.r.IntN(max(1, b.length-5))
		dz = dx
		turn += math.Pi / 2
	} else {
		turn = b.r.Double() * 2 * math.Pi
	}
	if west {
		dx = -dx
	}
	if north {
		dz = -dz
	}
	b.sin, b.cos = random.Sine(turn), random.Cosine(turn)
	for y := range b.tall - 3 {
		b.carve(dx, y, dz, b.radiusAbove(y), b.a.Air)
	}
	for y := int32(1); y < b.tall-b.r.IntN(5); y++ {
		b.carve(dx, -y, dz, b.radiusBelow(y, b.tall, b.r.Float()), b.water)
	}
}

// aside draws how far the middle of a hole lies from that of the iceberg.
func (b *berg) aside() int32 {
	n := b.r.IntN(max(1, b.wide/2-2))
	if b.r.Bool() {
		n = b.wide/2 + 1 - b.r.IntN(max(1, b.wide-b.wide/2-1))
	}
	return n
}

func (b *berg) carve(mx, y, mz, radius int32, s State) {
	length, width := radius+1+b.length/3, radius-4+b.width/2
	if length == 0 || width == 0 {
		return
	}
	for dx := -length; dx < length; dx++ {
		for dz := -length; dz < length; dz++ {
			p, q := b.turned(dx-mx, dz-mz)
			if oval(p, q, length, width) < 0 && b.role[b.a.Get(b.x+dx, b.y+y, b.z+dz)]&bergIce != 0 {
				b.a.Set(b.x+dx, b.y+y, b.z+dz, s)
			}
		}
	}
}
