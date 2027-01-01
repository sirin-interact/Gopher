package feature

// Measured with src/measure/pale_trunk2.py, pale_leaves1.py, pale_ground2.py, pale_hang2.py, pale_heart1.py, pale_heart3.py, pale_room1.py and
// pale_equal.py of the oracle: 379 trees with moss below their logs, 378 below their leaves, 433 that begin moss on the ground, 714 with things at
// their leaves and 4115 with hearts. For each of them one way out of 256 to 3840 explains every tree.
// Not measured: trees without logs, a block_provider that gives nothing, and 0 for required_empty_blocks.

import (
	"encoding/json"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

type (
	// paleMoss spreads over the ground from the foot of a tree and hangs below its logs and leaves.
	paleMoss struct {
		spreads, logs, leaves float32 // how likely each of them is
		ground                Feature
		more, end             State // moss with more of it below, and the lowest
	}
	// heart takes the place of one log that has logs on all six sides.
	heart struct {
		chance float32
		state  State
		logs   *Set
	}
	// hanging are things beside leaves, such as young mangroves, that keep a distance from each other.
	hanging struct {
		sideways
		apart, apartY, room int32
	}
)

func (b *Book) paleMoss(o *object) *paleMoss {
	d := &paleMoss{spreads: float32(o.number("ground_probability")), logs: float32(o.number("trunk_probability")), leaves: float32(o.number("leaves_probability"))}
	var err error
	d.more, err = b.Parse("minecraft:pale_hanging_moss[tip=false]")
	o.fail(err)
	d.end, err = b.Parse("minecraft:pale_hanging_moss[tip=true]")
	o.fail(err)
	d.ground, err = b.Feature(json.RawMessage(`"minecraft:pale_moss_patch"`))
	o.fail(err)
	return d
}

func (b *Book) heart(o *object) *heart {
	s, err := b.Parse("minecraft:creaking_heart[axis=y,creaking_heart_state=dormant,natural=true]")
	o.fail(err)
	return &heart{float32(o.number("probability")), s, b.Tag("minecraft:logs")}
}

func (b *Book) hanging(o *object) *hanging {
	return &hanging{*b.beside(o), o.integer("exclusion_radius_xz"), o.integer("exclusion_radius_y"), o.integer("required_empty_blocks")}
}

// dress shuffles the logs, and the first of the lowest ones is where the ground begins, which takes the place of the log above it. The number for
// that comes after the shuffle, then the logs have their turn and then the leaves, both in their usual order.
func (d *paleMoss) dress(_ *tree, a *Area, r random.Source) {
	g := &a.grown
	if len(g.logs) == 0 {
		return
	}
	g.mossy = append(g.mossy[:0], a.inOrder(g.logs)...)
	foot := shuffledLowest(r, g.ordered)
	if r.Float() < d.spreads {
		d.ground.Place(a, r, foot[0], foot[1]+1, foot[2])
	}
	d.drape(a, r, g.mossy, d.logs)
	d.drape(a, r, a.inOrder(g.leaves), d.leaves)
}

// shuffledLowest shuffles places and returns the first of those that are lowest.
func shuffledLowest(r random.Source, l [][3]int32) [3]int32 {
	random.Shuffle(r, l)
	low := l[0]
	for _, p := range l[1:] {
		if p[1] < low[1] {
			low = p
		}
	}
	return low
}

// drape hangs moss below blocks. Each takes a number, also when there is no air below it. The moss grows by another block as long as there is air and
// a number says so, and where it meets something no number is drawn.
func (d *paleMoss) drape(a *Area, r random.Source, blocks [][3]int32, chance float32) {
	for _, p := range blocks {
		x, y, z := p[0], p[1]-1, p[2]
		if r.Float() >= chance || !a.IsAir(a.Get(x, y, z)) {
			continue
		}
		for ; a.IsAir(a.Get(x, y-1, z)) && r.Float() >= 0.5; y-- {
			a.adorn(x, y, z, d.more)
		}
		a.adorn(x, y, z, d.end)
	}
}

// dress looks through the shuffled logs for the first that can become the heart. The soil that the tree put below its trunk is one of them.
func (d *heart) dress(_ *tree, a *Area, r random.Source) {
	if len(a.grown.logs) == 0 || r.Float() >= d.chance {
		return
	}
	l := a.inOrder(a.grown.logs)
	random.Shuffle(r, l)
	for _, p := range l {
		if d.hidden(a, p) {
			a.adorn(p[0], p[1], p[2], d.state)
			return
		}
	}
}

// hidden says whether a place has logs on all sides, of whatever tree.
func (d *heart) hidden(a *Area, p [3]int32) bool {
	for _, s := range allSides {
		if !d.logs.Has(a.Get(p[0]+s[0], p[1]+s[1], p[2]+s[2])) {
			return false
		}
	}
	return true
}

// dress draws a side for every leaf, and then a number for its chance unless another thing is too near to that side.
func (d *hanging) dress(_ *tree, a *Area, r random.Source) {
	g := &a.grown
	l := a.inOrder(g.leaves)
	random.Shuffle(r, l)
	g.sides = g.sides[:0]
	for _, p := range l {
		s := d.sides[r.IntN(int32(len(d.sides)))]
		q := [3]int32{p[0] + s[0], p[1] + s[1], p[2] + s[2]}
		if d.crowded(g.sides, q) || r.Float() >= d.chance || !d.open(a, q, s) {
			continue
		}
		if b, ok := d.of.at(a, r, q[0], q[1], q[2]); ok {
			a.adorn(q[0], q[1], q[2], b)
		}
		g.sides = append(g.sides, q)
	}
}

// crowded says whether one of the things is too near to a place.
func (d *hanging) crowded(things [][3]int32, p [3]int32) bool {
	for _, q := range things {
		if within(p[1]-q[1], d.apartY) && within(p[0]-q[0], d.apart) && within(p[2]-q[2], d.apart) {
			return true
		}
	}
	return false
}

func within(d, most int32) bool { return d <= most && -d <= most }

// open says whether there is air at a place and further on.
func (d *hanging) open(a *Area, p, s [3]int32) bool {
	for range d.room {
		if !a.IsAir(a.Get(p[0], p[1], p[2])) {
			return false
		}
		p = [3]int32{p[0] + s[0], p[1] + s[1], p[2] + s[2]}
	}
	return true
}
