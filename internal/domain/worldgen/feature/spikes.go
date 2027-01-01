package feature

// Measured with src/measure/thick.py of the oracle: about 1300 rows of pointed dripstone, sulfur spikes and icicles in chunks of the game.

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// pointed returns the states of the blocks that stand or hang in rows with a tip.
func (f *Facts) pointed() *Set {
	return f.Classes("PointedDripstoneBlock", "SulfurSpikeBlock", "IcicleBlock")
}

// fitSpike gives a spike the form that its place in its row asks for. The last one is the tip, or stays what it is when it touches a row
// that comes the other way, the one before it the frustum, the first one the base, and those between them are the middle.
func (a *Area) fitSpike(x, y, z int32) {
	s := a.Get(x, y, z)
	t, d := a.Table, int32(1)
	way := t.Get(registry.State(s), block.Vertical)
	if way != int(geom.Up) {
		d = -1
	}
	same := func(y int32) bool {
		o := a.Get(x, y, z)
		return a.Block(o) == a.Block(s) && t.Get(registry.State(o), block.Vertical) == way
	}
	form := block.SpikeBase
	switch {
	case !same(y + d):
		if form = t.Get(registry.State(s), block.Thickness); form != block.SpikeMerged {
			form = block.SpikeTip
		}
	case !same(y + 2*d):
		form = block.SpikeFrustum
	case same(y - d):
		form = block.SpikeMiddle
	}
	if to := State(t.With(registry.State(s), block.Thickness, form)); to != s {
		a.Set(x, y, z, to)
	}
}

func init() { kinds["speleothem"] = (*Book).speleothem }

// speleothem is one spike, one or two blocks high, on a floor or below a ceiling that it turns into its own rock.
//
// Measured with src/measure/spelfloor.py, spelrule.py, spelrule2.py, spgaps.py and spcells.py of the oracle: 2700 single spikes on floors
// and ceilings, and 7000 in gaps, in water, in lava, in rock and on rock that does not give way.
type speleothem struct {
	rock    State
	holds   *Set           // what a spike may stand on or hang from
	turns   *Set           // what becomes rock
	open    *Set           // where the second block of a spike may be
	water   *Set           // what wets a spike
	pointed [2][5][2]State // by down and up, by form, by dry and wet
}

// The numbers of a spike: how likely the rock beside its foot turns, how likely that goes on from there, and how likely it is two high.
const (
	rockSpreads     = 0.7
	rockGoesOn      = 0.5
	rockGoesOnTwice = 2
	spikeIsTall     = 0.2
)

// around are the sides of the foot, in the order of their numbers, and ways the directions in which the rock goes on from there.
var (
	around = [4][3]int32{{0, 0, -1}, {1, 0, 0}, {0, 0, 1}, {-1, 0, 0}}
	ways   = [6][3]int32{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}
)

// The forms of the blocks of a spike, from the end to the foot.
const (
	spikeMerged = iota // the end that touches another
	spikeTip
	spikeFrustum
	spikeMiddle
	spikeBase
)

func (b *Book) speleothem(o *object) (Feature, error) {
	s, err := b.spikes(o)
	o.fail(err)
	return s, o.end()
}

// spikes reads what all kinds of spikes have.
func (b *Book) spikes(o *object) (*speleothem, error) {
	s := &speleothem{rock: b.stateOf(o, "base_block")}
	spike := b.stateOf(o, "pointed_block")
	s.turns = b.named(o, "replaceable_blocks")
	if o.err != nil {
		return s, nil
	}
	s.holds = b.merge(s.turns, b.Blocks([]registry.ID{b.Block(s.rock)}), func(p, q uint64) uint64 { return p | q })
	var err error
	if s.open, err = b.Named("air", "cave_air", "void_air", "water"); err != nil {
		return s, err
	}
	if s.water, err = b.Named("water"); err != nil {
		return s, err
	}
	for d, way := range [2]string{"down", "up"} {
		for k, form := range [5]string{"tip_merge", "tip", "frustum", "middle", "base"} {
			for w, wet := range [2]string{"false", "true"} {
				s.pointed[d][k][w] = b.With(b.With(b.With(spike, "vertical_direction", way), "thickness", form), "waterlogged", wet)
			}
		}
	}
	return s, nil
}

func (s *speleothem) Place(a *Area, r random.Source, x, y, z int32) bool {
	below, above := s.holds.Has(a.Get(x, y-1, z)), s.holds.Has(a.Get(x, y+1, z))
	up := below
	switch {
	case below && above:
		up = !r.Bool()
	case !below && !above:
		return false
	}
	way, d := 0, int32(-1)
	if up {
		way, d = 1, 1
	}
	s.turn(a, x, y-d, z)
	for _, n := range around {
		if r.Float() >= rockSpreads {
			continue
		}
		px, py, pz := x+n[0], y-d, z+n[2]
		s.turn(a, px, py, pz)
		for range rockGoesOnTwice {
			if r.Float() >= rockGoesOn {
				break
			}
			w := ways[r.IntN(6)]
			px, py, pz = px+w[0], py+w[1], pz+w[2]
			s.turn(a, px, py, pz)
		}
	}
	tall := r.Float() < spikeIsTall && s.open.Has(a.Get(x, y+d, z))
	if tall {
		s.put(a, x, y, z, way, spikeFrustum)
		s.put(a, x, y+d, z, way, spikeTip)
	} else {
		s.put(a, x, y, z, way, spikeTip)
	}
	return true
}

func (s *speleothem) turn(a *Area, x, y, z int32) {
	if s.turns.Has(a.Get(x, y, z)) {
		a.Set(x, y, z, s.rock)
	}
}

func (s *speleothem) put(a *Area, x, y, z int32, way, form int) {
	wet := 0
	if s.water.Has(a.Get(x, y, z)) {
		wet = 1
	}
	a.Set(x, y, z, s.pointed[way][form][wet])
}
