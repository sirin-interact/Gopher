package feature

import (
	"fmt"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// What comes onto trees once their trunk and leaves are there. Which number decides what was found from 400 trees of each kind.

type (
	// trunkVines hang on the sides of the trunk.
	trunkVines struct{ on [4]State }
	// leafVines hang down from the sides of leaves.
	leafVines struct {
		on     [4]State
		chance float32
	}
	// cocoa grows low on some trunks.
	cocoa struct {
		chance float32
		pods   [4][3]State // by the side that they look to, in the order of compass, and by age
	}
	// nest hangs on the trunk right below the leaves, on any side but the north.
	nest struct {
		chance float32
		state  State
	}
	// litter lies on the ground around the trunk.
	litter struct {
		of                  provider
		radius, tall, tries int32
		vine                *Set // which gives way to it
	}
	// newGround is other ground around the trunk, in round patches around each of its lowest blocks.
	newGround struct{ of provider }
	// shelves are mushrooms on a trunk: low on two sides next to each other when it stands, and all along both sides when it lies.
	shelves struct {
		chance float32
		ages   [4][2]State // by side and age
		all    *Set
		room   *Set    // where one may be: they take the place of leaf litter
		axis   []uint8 // of logs by state: 0 for x, 1 for y, 2 for z
	}
	// sideways is something that stands next to some logs or leaves, such as mushrooms on a log.
	sideways struct {
		of     provider
		chance float32
		sides  [][3]int32
	}
)

func (b *Book) decorator(raw []byte, of *object) decorator {
	o := open(raw, "type")
	var d decorator
	state := func(name string) State {
		s, err := b.Parse(name)
		o.fail(err)
		return s
	}
	vines := func() (l [4]State) { // on the west side of something a vine holds on to its east, and so on
		for i, side := range [4]string{"east", "west", "south", "north"} {
			if s := state("minecraft:vine[east=false,north=false,south=false,up=false,west=false]"); o.err == nil {
				l[i] = b.With(s, side, "true")
			}
		}
		return l
	}
	switch o.kind {
	case "trunk_vine":
		d = &trunkVines{vines()}
	case "leave_vine":
		d = &leafVines{vines(), float32(o.number("probability"))}
	case "cocoa":
		c := &cocoa{chance: float32(o.number("probability"))}
		for i, side := range [4]string{"north", "east", "south", "west"} {
			for age, n := range [3]string{"0", "1", "2"} {
				c.pods[i][age] = state("minecraft:cocoa[age=" + n + ",facing=" + side + "]")
			}
		}
		d = c
	case "beehive":
		d = &nest{float32(o.number("probability")), state("minecraft:bee_nest[facing=south,honey_level=0]")}
	case "place_on_ground":
		vine, err := b.Named("vine")
		o.fail(err)
		d = &litter{b.providerOf(o, "block_state_provider"), o.size("radius", 2), o.size("height", 1), o.integer("tries", 128), vine}
	case "alter_ground":
		d = &newGround{b.providerOf(o, "provider")}
	case "shelf_mushroom":
		m := &shelves{chance: float32(o.number("probability"))}
		for i, side := range [4]string{"north", "east", "south", "west"} {
			for age, n := range [2]string{"0", "1"} {
				m.ages[i][age] = state("minecraft:shelf_mushroom[age=" + n + ",facing=" + side + "]")
			}
		}
		var err error
		m.all, err = b.Named("shelf_mushroom")
		o.fail(err)
		m.room, err = b.Named("air", "cave_air", "void_air", "leaf_litter") // not measured: whether more gives way to them
		o.fail(err)
		m.axis = make([]uint8, len(b.Data.States))
		for s := range m.axis {
			if v := b.Value(State(s), "axis"); v != "" {
				m.axis[s] = v[0] - 'x'
			}
		}
		d = m
	case "pale_moss":
		d = b.paleMoss(o)
	case "creaking_heart":
		d = b.heart(o)
	case "attached_to_logs":
		d = b.beside(o)
	case "attached_to_leaves":
		d = b.hanging(o)
	default:
		of.fail(o.unknown("decorator of trees"))
	}
	of.fail(o.end())
	return d
}

func (b *Book) beside(o *object) *sideways {
	p := &sideways{of: b.providerOf(o, "block_provider"), chance: float32(o.number("probability"))}
	for _, side := range o.names("directions") {
		at, ok := sideOf[side]
		if !ok {
			o.fail(fmt.Errorf("%s: %s is no direction", o.kind, side))
		}
		p.sides = append(p.sides, at)
	}
	if len(p.sides) == 0 {
		o.fail(fmt.Errorf("%s: no directions", o.kind))
	}
	return p
}

type sortedPlace struct {
	at   [3]int32
	hash uint32
	came int32
}

// westFirst are the sides in the order of vines, by x and z.
var westFirst = [4][2]int32{{-1, 0}, {1, 0}, {0, -1}, {0, 1}}

func (d *trunkVines) dress(_ *tree, a *Area, r random.Source) {
	for _, p := range a.inOrder(a.grown.logs) {
		for i, s := range westFirst {
			if r.IntN(3) > 0 && a.IsAir(a.Get(p[0]+s[0], p[1], p[2]+s[1])) {
				a.adorn(p[0]+s[0], p[1], p[2]+s[1], d.on[i])
			}
		}
	}
}

func (d *leafVines) dress(_ *tree, a *Area, r random.Source) {
	for _, p := range a.inOrder(a.grown.leaves) {
		for i, s := range westFirst {
			if r.Float() >= d.chance {
				continue
			}
			for k := range int32(5) {
				if !a.IsAir(a.Get(p[0]+s[0], p[1]-k, p[2]+s[1])) {
					break
				}
				a.adorn(p[0]+s[0], p[1]-k, p[2]+s[1], d.on[i])
			}
		}
	}
}

func (d *cocoa) dress(_ *tree, a *Area, r random.Source) {
	if r.Float() >= d.chance {
		return
	}
	l := a.inOrder(a.grown.logs)
	for _, p := range l {
		if p[1]-l[0][1] > 2 {
			return
		}
		for i, s := range compass {
			if x, z := p[0]-s[0], p[2]-s[1]; r.Float() <= 0.25 && a.IsAir(a.Get(x, p[1], z)) {
				a.adorn(x, p[1], z, d.pods[i][r.IntN(3)])
			}
		}
	}
}

func (d *nest) dress(_ *tree, a *Area, r random.Source) {
	g := &a.grown
	if len(g.leaves) == 0 || len(g.logs) == 0 || r.Float() >= d.chance {
		return
	}
	lowest := g.leaves[0][1]
	for _, p := range g.leaves {
		lowest = min(lowest, p[1])
	}
	l, logs := g.sides[:0], a.inOrder(g.logs)
	level := max(lowest-1, logs[0][1]+1) // two mangroves whose leaves hang lower than the trunk begins show the second
	for _, p := range logs {
		if p[1] == level {
			l = append(l, [3]int32{p[0] + 1, p[1], p[2]}, [3]int32{p[0], p[1], p[2] + 1}, [3]int32{p[0] - 1, p[1], p[2]})
		}
	}
	g.sides = l
	random.Shuffle(r, l)
	for _, p := range l {
		if !a.IsAir(a.Get(p[0], p[1], p[2])) || !a.IsAir(a.Get(p[0], p[1], p[2]+1)) { // bees need a way out
			continue
		}
		a.adorn(p[0], p[1], p[2], d.state)
		bees := nbt.NewList(nbt.CompoundKind)
		for range 2 + r.IntN(2) {
			bees.Items = append(bees.Items, nbt.NewCompound().Put("entity_data", nbt.NewCompound().Put("id", "minecraft:bee")).
				Put("ticks_in_hive", r.IntN(599)).Put("min_ticks_in_hive", int32(600)))
		}
		a.PutTile(p[0], p[1], p[2], nbt.NewCompound().Put("id", "minecraft:beehive").Put("bees", bees))
		return
	}
}

// dress looks for places around the lowest of the logs, one block above them: the soil below a trunk is one of them, but a tree on moss has none, and
// its litter lies a block higher (pale_litter4.py).
func (d *litter) dress(_ *tree, a *Area, r random.Source) {
	g := &a.grown
	if len(g.logs) == 0 {
		return
	}
	low, high := g.logs[0], g.logs[0]
	for _, p := range g.logs[1:] {
		switch {
		case p[1] < low[1]:
			low, high = p, p
		case p[1] == low[1]:
			low[0], low[2], high[0], high[2] = min(low[0], p[0]), min(low[2], p[2]), max(high[0], p[0]), max(high[2], p[2])
		}
	}
	low[1]++
	for range d.tries {
		x := low[0] - d.radius + r.IntN(high[0]-low[0]+2*d.radius+1)
		y := low[1] - d.tall + r.IntN(2*d.tall+1)
		z := low[2] - d.radius + r.IntN(high[2]-low[2]+2*d.radius+1)
		if b := a.Get(x, y, z); !a.IsAir(b) && !d.vine.Has(b) || !a.Is(a.Get(x, y-1, z), registry.SolidRender) || a.Height(BlockingNoLeaves, x, z) > y {
			continue
		}
		if s, ok := d.of.at(a, r, x, y, z); ok {
			a.adorn(x, y, z, s)
		}
	}
}

var sideOf = map[string][3]int32{"down": {0, -1, 0}, "up": {0, 1, 0}, "north": {0, 0, -1}, "south": {0, 0, 1}, "west": {-1, 0, 0}, "east": {1, 0, 0}}

func (d *sideways) dress(_ *tree, a *Area, r random.Source) {
	l := a.inOrder(a.grown.logs)
	random.Shuffle(r, l)
	for _, p := range l {
		s := d.sides[r.IntN(int32(len(d.sides)))]
		x, y, z := p[0]+s[0], p[1]+s[1], p[2]+s[2]
		if r.Float() > d.chance || !a.IsAir(a.Get(x, y, z)) {
			continue
		}
		if s, ok := d.of.at(a, r, x, y, z); ok {
			a.adorn(x, y, z, s)
		}
	}
}

func (d *newGround) dress(_ *tree, a *Area, r random.Source) {
	l := a.inOrder(a.grown.logs)
	for _, p := range l {
		if p[1] != l[0][1] {
			return
		}
		for _, c := range [4][2]int32{{-1, -1}, {2, -1}, {-1, 2}, {2, 2}} {
			d.patch(a, r, p[0]+c[0], p[1], p[2]+c[1])
		}
		for range 5 {
			k := r.IntN(64)
			if dx, dz := k%8, k/8; dx == 0 || dx == 7 || dz == 0 || dz == 7 {
				d.patch(a, r, p[0]+dx-3, p[1], p[2]+dz-3)
			}
		}
	}
}

func (d *newGround) patch(a *Area, r random.Source, x, y, z int32) {
	for dx := int32(-2); dx <= 2; dx++ {
		for dz := int32(-2); dz <= 2; dz++ {
			if dx*dx == 4 && dz*dz == 4 {
				continue
			}
			for dy := int32(2); dy >= -3; dy-- {
				if s, ok := d.of.at(a, r, x+dx, y+dy, z+dz); ok {
					a.adorn(x+dx, y+dy, z+dz, s)
					break
				}
				if dy < 0 && !a.IsAir(a.Get(x+dx, y+dy, z+dz)) {
					break
				}
			}
		}
	}
}

// dress looks at the four blocks above the lowest log, which is the soil below the trunk when the tree has put any. On moss it has not, and the lowest
// log of the trunk stays bare (two poplars of the sample overworld-weighted_random_selector-2214 show it).
func (d *shelves) dress(_ *tree, a *Area, r random.Source) {
	g := &a.grown
	if len(g.trunk) == 0 || r.Float() >= d.chance {
		return
	}
	if p := g.trunk[0]; d.axis[a.Get(p[0], p[1], p[2])] != 1 {
		lies := int(d.axis[a.Get(p[0], p[1], p[2])])
		d.lying(a, r, a.inOrder(g.trunk), [2]int{lies / 2, lies/2 + 2})
		return
	}
	way := r.IntN(4)
	l := a.inOrder(g.logs)
	for _, p := range l {
		if p[1] == l[0][1] {
			continue
		}
		if p[1] > l[0][1]+4 {
			return
		}
		for _, side := range [2]int32{way, (way + 1) % 4} {
			if r.Float() >= 0.25 {
				continue
			}
			x, z := p[0]+compass[side][0], p[2]+compass[side][1]
			if !d.room.Has(a.Get(x, p[1], z)) || d.all.Has(a.Get(x, p[1]-1, z)) {
				continue
			}
			a.adorn(x, p[1], z, d.ages[side][r.IntN(2)])
			break
		}
	}
}

// lying puts mushrooms on both sides of a log that lies, none next to another and never two on one block of it.
func (d *shelves) lying(a *Area, r random.Source, l [][3]int32, sides [2]int) {
	for _, p := range l {
		had := false
		for _, side := range sides {
			if r.Float() >= 0.25 || had {
				continue
			}
			c := compass[side]
			x, z := p[0]+c[0], p[2]+c[1]
			if !d.room.Has(a.Get(x, p[1], z)) || d.all.Has(a.Get(x-c[1], p[1], z-c[0])) || d.all.Has(a.Get(x+c[1], p[1], z+c[0])) {
				continue
			}
			a.adorn(x, p[1], z, d.ages[side][r.IntN(2)])
			had = true
		}
	}
}
