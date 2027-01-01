package feature

// Measured with src/measure/coral.py, coral2.py, coral3.py, claw.py and claw2.py of the oracle: 784 corals of each shape. Of all orders
// of the numbers that were played only these agree with the game.

import "github.com/sirin-interact/gopher/internal/domain/worldgen/random"

func init() {
	kinds["coral_tree"] = (*Book).coralTree
	kinds["coral_claw"] = (*Book).coralClaw
}

const coralRises = 0.25 // how likely an arm bends at a block

type (
	// coralTree is a stem with two to four branches that go up beside it.
	coralTree struct{ of *Placed }
	// coralClaw has two or three arms that bend to the same side.
	coralClaw struct{ of *Placed }
)

func (b *Book) coralOf(o *object) *Placed {
	p, err := b.Placed(o.raw("feature"))
	o.fail(err)
	return p
}

// Up to 26.2 the files did not say what a block of a coral is.

func (b *Book) coralTree(o *object) (Feature, error) {
	if !o.has("feature") && b.coded {
		return b.codedCoral(o, treeShape)
	}
	return coralTree{b.coralOf(o)}, o.end()
}

func (b *Book) coralClaw(o *object) (Feature, error) {
	if !o.has("feature") && b.coded {
		return b.codedCoral(o, clawShape)
	}
	return coralClaw{b.coralOf(o)}, o.end()
}

// placer puts one block of a coral with what grows on it, or reports that there is no room.
type placer interface {
	Place(a *Area, r random.Source, x, y, z int32) bool
}

func (c coralTree) Place(a *Area, r random.Source, x, y, z int32) bool {
	return growCoralTree(c.of, a, r, x, y, z)
}
func (c coralClaw) Place(a *Area, r random.Source, x, y, z int32) bool {
	return growCoralClaw(c.of, a, r, x, y, z)
}

func growCoralTree[P placer](of P, a *Area, r random.Source, x, y, z int32) bool {
	for range r.IntN(3) + 1 {
		if !of.Place(a, r, x, y, z) {
			return true
		}
		y++
	}
	branches := r.IntN(3) + 2 // what the blocks of the stem draw comes before
	sides := compass
	random.Shuffle(r, sides[:])
	for _, d := range sides[:branches] {
		px, py, pz := x+d[0], y, z+d[1]
		length, since := r.IntN(5)+2, 0
		for i := range length {
			if !of.Place(a, r, px, py, pz) {
				break
			}
			since++
			py++
			if i == 0 || since >= 2 && r.Float() < coralRises {
				px, pz, since = px+d[0], pz+d[1], 0
			}
		}
	}
	return true
}

func growCoralClaw[P placer](of P, a *Area, r random.Source, x, y, z int32) bool {
	if !of.Place(a, r, x, y, z) {
		return false
	}
	way := r.IntN(4)
	arms := r.IntN(2) + 2
	turns := [3]int32{0, 1, 3}
	random.Shuffle(r, turns[:])
	ahead := compass[way]
	for _, t := range turns[:arms] {
		d := compass[(way+t)&3]
		px, py, pz := x+d[0], y, z+d[1]
		first, second := r.IntN(2)+1, int32(0)
		step := [3]int32{d[0], 0, d[1]}
		if t == 0 {
			second = r.IntN(3) + 2
		} else {
			py++
			if r.IntN(2) == 1 {
				step = [3]int32{0, 1, 0}
			}
			second = r.IntN(3) + 3
		}
		for range first {
			if !of.Place(a, r, px, py, pz) {
				break
			}
			px, py, pz = px+step[0], py+step[1], pz+step[2]
		}
		px, py, pz = px-step[0]+ahead[0], py-step[1]+1, pz-step[2]+ahead[1]
		for range second {
			if !of.Place(a, r, px, py, pz) {
				break
			}
			if r.Float() < coralRises {
				py++
			}
			px, pz = px+ahead[0], pz+ahead[1]
		}
	}
	return true
}
