package feature

import (
	"cmp"
	"slices"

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
	default:
		of.fail(o.unknown("decorator of trees"))
	}
	of.fail(o.end())
	return d
}

// inOrder returns the places that were put, each once, in the order in which the game goes through them: from below, and at one height as a
// hash set of Java has them.
func (a *Area) inOrder(l [][3]int32) [][3]int32 {
	g := &a.grown
	g.sorting = g.sorting[:0]
	for i, p := range l {
		h := uint32((p[1]+p[2]*31)*31 + p[0])
		g.sorting = append(g.sorting, sortedPlace{p, h ^ h>>16, int32(i)})
	}
	slices.SortFunc(g.sorting, func(p, q sortedPlace) int {
		return cmp.Or(cmp.Compare(p.at[1], q.at[1]), cmp.Compare(p.at[0], q.at[0]), cmp.Compare(p.at[2], q.at[2]), cmp.Compare(p.came, q.came))
	})
	g.sorting = slices.CompactFunc(g.sorting, func(p, q sortedPlace) bool { return p.at == q.at })
	room := uint32(16)
	for uint32(len(g.sorting)) > room*3/4 {
		room *= 2
	}
	slices.SortFunc(g.sorting, func(p, q sortedPlace) int {
		return cmp.Or(cmp.Compare(p.at[1], q.at[1]), cmp.Compare(p.hash&(room-1), q.hash&(room-1)), cmp.Compare(p.came, q.came))
	})
	g.ordered = g.ordered[:0]
	for _, p := range g.sorting {
		g.ordered = append(g.ordered, p.at)
	}
	return g.ordered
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
				a.Set(p[0]+s[0], p[1], p[2]+s[1], d.on[i])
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
				a.Set(p[0]+s[0], p[1]-k, p[2]+s[1], d.on[i])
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
				a.Set(x, p[1], z, d.pods[i][r.IntN(3)])
			}
		}
	}
}
