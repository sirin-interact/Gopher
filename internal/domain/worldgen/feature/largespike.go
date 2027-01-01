package feature

// Measured with src/measure/lar2.py to lar59.py of the oracle: more than 12,000 spikes one by one, in empty halls, in caves below ground, open to
// the sky and flooded, in rock full of holes and in rock and air mixed with water, lava and 24 other blocks. Not measured: whether the wind and the
// factor of a short column are float32 or double. 1,235 spikes with wind and 388,234 short columns gave no place where that matters.

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/angle"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["large_speleothem"] = (*Book).largeSpikes }

// largeSpikes hang one thick spike from the ceiling of a cave and stand another one on its floor. Wind can bend both.
type largeSpikes struct {
	angles      angle.Way // of the version. 2,700 spikes of 26.2 (src/measure/old_large.py of the oracle) come out the same with the sine of today
	rock        State
	solid       bool    // all maps that follow changes count the rock
	is          []uint8 // by state, what it is for a spike
	least, most int32   // radius
	part        float32 // of the height of the cave that the radius may have at most
	scale       floats
	blunt       [2]floats // of the hanging and the standing one
	wind        floats
	windRadius  int32 // both have to be at least so wide and so blunt for the wind to bend them
	windBlunt   float32
	shapes      [spikeWidest + 1]*spikeShape
}

// What a block is for a large spike.
const (
	spikeOpen  = 1 << iota // air or water: a cave
	spikeLava              // takes a spike too, but nothing stands on it
	spikeHolds             // a spike may stand on it
	spikeEnds              // ends a column that came out of the rock before
)

// The numbers of a large spike.
const (
	spikeWidest    = 16
	spikeSearch    = 30    // blocks from the start, of which floor and ceiling are nearer
	spikeLeastRoom = 4     // blocks that a cave is high at least
	spikeBaseTries = 10    // levels that are looked at for a base
	spikeShort     = 0.2   // how likely a column is shorter than its neighbours
	spikeShortest  = 0.8   // of the usual height
	spikeStretch   = 0.384 // how much of the curve below a spike has from the middle to its edge
)

// spikeCurve is the outline of a spike: its height at a distance from the middle.
func spikeCurve(t float64) float64 {
	return float64(0.75*math.Pow(t, 4.0/3)) - math.Pow(t, 2.0/3) - math.Log(t)/3
}

// spikeShape is what all spikes of one radius have in common.
type spikeShape struct {
	curve []float64  // by the square of the distance
	ring  [][2]int32 // the middle and the places at the edge that have to lie in rock
}

func shapeOf(radius int32, way angle.Way) *spikeShape {
	s := &spikeShape{curve: make([]float64, radius*radius+1), ring: [][2]int32{{0, 0}}}
	for d := range s.curve {
		s.curve[d] = spikeCurve(float64(float32(math.Sqrt(float64(d)))) * spikeStretch / float64(radius))
	}
	for a := 0.0; a < 2*math.Pi; a += 6 / float64(radius) {
		s.ring = append(s.ring, [2]int32{int32(float64(way.Cos(a)) * float64(radius)), int32(float64(way.Sin(a)) * float64(radius))})
	}
	return s
}

func (b *Book) largeSpikes(o *object) (Feature, error) {
	l := &largeSpikes{
		angles: b.angles, rock: b.stateOf(o, "base_block"), part: float32(o.number("max_column_radius_to_cave_height_ratio")), scale: o.floats("height_scale"),
		blunt: [2]floats{o.floats("stalactite_bluntness"), o.floats("stalagmite_bluntness")}, wind: o.floats("wind_speed"),
		windRadius: o.integer("min_radius_for_wind"), windBlunt: float32(o.number("min_bluntness_for_wind")),
	}
	turns, width := b.named(o, "replaceable_blocks"), o.ints("column_radius")
	stone, water, lava := b.Tag("minecraft:base_stone_overworld"), b.namedFor(o, "water"), b.namedFor(o, "lava")
	if o.err != nil {
		return nil, o.end()
	}
	if l.least, l.most = ends(width); l.least < 1 || l.most < l.least || l.most > spikeWidest {
		return nil, o.unknown("radius of a large spike")
	}
	for r := int32(1); r <= l.most; r++ {
		l.shapes[r] = shapeOf(r, b.angles)
	}
	holds := b.merge(turns, b.Blocks([]registry.ID{b.Block(l.rock)}), func(p, q uint64) uint64 { return p | q })
	l.solid = b.counts(l.rock)&living == living
	l.is = make([]uint8, len(b.Data.States))
	for i := range l.is {
		s := State(i)
		switch {
		case b.IsAir(s) || water.Has(s):
			l.is[i] = spikeOpen
		case lava.Has(s):
			l.is[i] = spikeLava
		}
		if holds.Has(s) {
			l.is[i] |= spikeHolds
		}
		if stone.Has(s) {
			l.is[i] |= spikeEnds
		}
	}
	return l, o.end()
}

// ends returns the least and the most value of a provider. The radius of a large spike is as likely to be any number between them, whatever
// the provider says.
func ends(v ints) (least, most int32) {
	switch v := v.(type) {
	case constInt:
		return v.value, v.value
	case intUniform:
		return v.min, v.max
	case intBiased:
		return v.min, v.max
	case intNormal:
		return v.min, v.max
	case intTrapezoid:
		return v.min, v.max
	case intClamped:
		least, most = ends(v.source)
		return min(max(least, v.min), v.max), min(max(most, v.min), v.max)
	case intList:
		least = math.MaxInt32
		for _, e := range v.entries {
			lo, hi := ends(e.data)
			least, most = min(least, lo), max(most, hi)
		}
		return least, most
	}
	return 0, 0 // not measured
}

// largeSpike is one of the two spikes.
type largeSpike struct {
	scale, blunt float64
	radius       int32 // 0 when there is none
	foot         int32 // the block of the floor or the ceiling that it began at, later the one that it stands on
	step         int32 // towards its tip
}

// windOn bends spikes: every layer is moved as a whole, the farther the more it is above or below the start.
type windOn struct {
	x, y, z int32   // the start
	dx, dz  float64 // for each block of height
	most    int32
}

func (w *windOn) at(y int32) (x, z int32) {
	if w.most == 0 {
		return w.x, w.z
	}
	h := float64(w.y - y)
	return w.x + min(max(int32(math.Floor(h*w.dx)), -w.most), w.most), w.z + min(max(int32(math.Floor(h*w.dz)), -w.most), w.most)
}

func (l *largeSpikes) Place(a *Area, r random.Source, x, y, z int32) bool {
	if l.is[a.Get(x, y, z)]&spikeOpen == 0 {
		return false
	}
	ceiling, above := l.end(a, x, y, z, 1)
	floor, below := l.end(a, x, y, z, -1)
	room := ceiling - floor - 1
	if above == 0 || below == 0 || room < spikeLeastRoom {
		return false
	}
	radius := random.Between(r, l.least, min(max(int32(l.part*float32(room)), l.least), l.most))
	spikes := [2]largeSpike{{foot: ceiling, step: -1}, {foot: floor, step: 1}}
	windy := radius >= l.windRadius
	for i := range spikes {
		blunt := l.blunt[i].draw(r)
		windy = windy && blunt >= l.windBlunt
		spikes[i].blunt, spikes[i].scale = float64(blunt), float64(l.scale.draw(r))
	}
	wind := windOn{x: x, y: y, z: z}
	if windy {
		speed, way := float64(l.wind.draw(r)), float64(r.Float())*math.Pi
		wind.dx, wind.dz, wind.most = speed*float64(l.angles.Cos(way)), speed*float64(l.angles.Sin(way)), spikeWidest-radius
	}
	// Both look for their rock before the first one grows, as its blocks could pass for rock.
	for i, kind := range [2]uint8{above, below} {
		if kind&spikeHolds != 0 {
			spikes[i].radius = l.settle(a, &spikes[i], &wind, radius)
		}
	}
	for i := range spikes {
		if spikes[i].radius > 0 {
			l.grow(a, r, &spikes[i], &wind)
		}
	}
	return true
}

// end goes up or down to the end of the cave and returns what is there, or 0 when it is too far away or nothing for a spike. Lava that the
// data lets a spike replace is lava all the same.
func (l *largeSpikes) end(a *Area, x, y, z, step int32) (int32, uint8) {
	for range spikeSearch - 1 {
		y += step
		switch kind := l.is[a.Get(x, y, z)]; {
		case kind&spikeOpen != 0:
		case kind&spikeLava != 0:
			return y, spikeLava
		default:
			return y, kind & spikeHolds
		}
	}
	return y, 0
}

// tall returns the whole height of a spike in its middle, or at a distance that the curve is given for.
func (s *largeSpike) tall(curve float64, radius int32) int32 {
	return int32(s.scale * curve / spikeStretch * float64(radius))
}

// settle looks for the level where the middle and the edge of a spike lie in rock, from one block outside of it on. A spike that finds none
// gets half as wide. It returns the radius, or 0.
func (l *largeSpikes) settle(a *Area, s *largeSpike, w *windOn, radius int32) int32 {
	for ; radius > 1; radius /= 2 {
		tries := min(s.tall(s.top(radius), radius), spikeBaseTries)
	levels:
		for i := range tries {
			y := s.foot + (1-i)*s.step
			x, z := w.at(y)
			for k, d := range l.shapes[radius].ring {
				if kind := l.is[a.Get(x+d[0], y, z+d[1])]; kind&(spikeOpen|spikeLava) != 0 {
					if k == 0 && kind&spikeLava != 0 {
						return 0
					}
					continue levels
				}
			}
			s.foot = y
			return radius
		}
	}
	return 0
}

// top is the curve in the middle, which the bluntness cuts off.
func (s *largeSpike) top(radius int32) float64 {
	return spikeCurve(s.blunt * spikeStretch / float64(radius))
}

// spikeColumn is a column of a spike that still grows.
type spikeColumn struct {
	dx, dz int8
	out    bool // has come out of the rock
	tall   int32
}

// grow builds one spike. Every column draws its height, then they grow layer by layer.
func (l *largeSpikes) grow(a *Area, r random.Source, s *largeSpike, w *windOn) {
	radius := s.radius
	// The height of the columns by the square of their distance, which falls from the middle to the edge. Beyond far there are none.
	var tall [spikeWidest*spikeWidest + 1]int32
	curve, top := l.shapes[radius].curve, s.top(radius)
	far := int32(-1)
	for d := range curve {
		c := curve[d]
		if float64(d) < s.blunt*s.blunt {
			c = top
		}
		if tall[d] = s.tall(c, radius); tall[d] < 1 {
			break
		}
		far = int32(d)
	}
	var columns [(2*spikeWidest + 1) * (2*spikeWidest + 1)]spikeColumn
	n := 0
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			d := dx*dx + dz*dz
			if d > far {
				continue
			}
			h := tall[d]
			if r.Float() < spikeShort {
				h = int32(float64(h) * (spikeShortest + float64((1-spikeShortest)*float64(r.Float()))))
			}
			if s.step > 0 { // a standing one does not come out of the ground, whatever the wind does
				h = min(h, a.Height(SurfaceOfGround, w.x+dx, w.z+dz)-s.foot)
			}
			columns[n] = spikeColumn{dx: int8(dx), dz: int8(dz), tall: h}
			n++
		}
	}
	for i, y := int32(0), s.foot; n > 0 && y >= a.Bottom && y < a.Top; i, y = i+1, y+s.step {
		x, z := w.at(y)
		layer := (y - a.Bottom) << 8
		left := 0
		for _, c := range columns[:n] {
			if c.tall <= i {
				continue
			}
			px, pz := x+int32(c.dx), z+int32(c.dz)
			if chunk, at := a.chunk(px, pz), pz&15<<4|px&15; chunk != nil {
				state := &chunk.States[layer|at]
				if kind := l.is[*state]; kind&(spikeOpen|spikeLava) != 0 {
					if c.out = true; l.solid && y < chunk.Heights[Floor][at] && y < chunk.Heights[BlockingNoLeaves][at] {
						*state = l.rock // below all that the maps count, so none of them changes
					} else {
						a.Set(px, y, pz, l.rock)
					}
				} else if c.out && kind&spikeEnds != 0 {
					continue
				}
			}
			columns[left] = c
			left++
		}
		n = left
	}
}
