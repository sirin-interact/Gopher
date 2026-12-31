package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// inputPlainly and those below it are the rules of comparators one by one, each with a look of its own.
func (l *level) inputPlainly(p pos, s state) int {
	t, n, side := l.b.table, l.inputOf(p, s), l.b.table.Facing(s)
	at := block.Next(p, side)
	there := l.get(at)
	if k := l.kind(there); k.measure != nil {
		return k.measure(l, at, there)
	}
	if n < fullPower && t.Any(there, registry.Conducts) {
		at = block.Next(at, side)
		framed := l.b.env.Beings.Signal(l.Level, at, side)
		if k := l.kind(l.get(at)); k.measure != nil {
			framed = max(framed, k.measure(l, at, l.get(at)))
		}
		if framed >= 0 {
			n = framed
		}
	}
	return n
}

func (l *level) resultPlainly(p pos, s state) int {
	in := l.inputPlainly(p, s)
	if in == 0 || l.sideInput(p, s, false) > in {
		return 0
	}
	if l.b.table.Get(s, block.Mode) == block.Subtract {
		return in - l.sideInput(p, s, false)
	}
	return in
}

func (l *level) onPlainly(p pos, s state) bool {
	in, beside := l.inputPlainly(p, s), l.sideInput(p, s, false)
	return in > 0 && (in > beside || in == beside && l.b.table.Get(s, block.Mode) == block.Compare)
}

func TestComparatorsFollowTheirRules(t *testing.T) {
	s := newScene(t).floor()
	r := dice(5)
	s.crowd.frames = map[pos]int{}
	behind := []string{"chest", "barrel", "composter[level=5]", "cake[bites=2]", "redstone_block", "redstone_wire[power=9]", "stone", "air", "target[power=7]", "repeater[powered=true,facing=west]", "chiseled_bookshelf"}
	beside := []string{"air", "redstone_block", "redstone_wire[power=9]", "redstone_wire[power=4]", "target[power=7]", "stone", "repeater[powered=true,facing=north]"}
	at := p3(0, 1, 0)
	on, results := 0, map[int]bool{}
	for n := range 4000 {
		way := []string{"west", "east"}[r.IntN(2)]
		in := geom.West
		if way == "east" {
			in = geom.East
		}
		near, far := block.Next(at, in), block.Far(at, in, 2)
		for _, p := range []pos{near, far} {
			s.raw(p, "air")
			s.l.dropEntity(p)
			s.b.Set(s.l.Level, p, s.state(behind[r.IntN(len(behind))]), false)
			if d := s.l.peek(p); d != nil {
				for range r.IntN(30) {
					d.Inventory.Set(r.IntN(d.Inventory.Len()), item.Stack{Item: 1, Count: 1 + r.Int32N(64)})
				}
			}
		}
		delete(s.crowd.frames, far)
		if r.IntN(3) == 0 {
			s.crowd.frames[far] = r.IntN(9)
		}
		for _, side := range []face{geom.North, geom.South} {
			s.raw(block.Next(at, side), beside[r.IntN(len(beside))])
		}
		st := s.state("comparator[facing=" + way + ",mode=" + []string{"compare", "subtract"}[r.IntN(2)] + "]")
		x := s.l.compare(at, st)
		if want := s.l.resultPlainly(at, st); x.result != want || x.on != s.l.onPlainly(at, st) || !x.steady {
			t.Fatalf("round %d with %s and %s behind: %+v, want %d", n, s.text(near), s.text(far), x, want)
		}
		if results[x.result] = true; x.on {
			on++
		}
	}
	if len(results) < 12 || on < 500 || on > 3500 {
		t.Errorf("%d results, and %d of 4000 are on", len(results), on)
	}
}

// looks counts how often somebody asks for the cargo on a rail and for the size of a stack.
type looks struct {
	*crowd
	carts int
}

func (x *looks) CargoIn(l *tick.Level, in geom.AABB) (*entity.Entity, Inventory) {
	x.carts++
	return x.crowd.CargoIn(l, in)
}

type sizes struct {
	Items
	asked *int
}

func (x sizes) StackSize(s item.Stack) int32 { *x.asked++; return x.Items.StackSize(s) }

// Which of several minecarts on a rail counts is a matter of luck, so there every look is one of its own. A chest is counted once.
func TestComparatorsLookOnceUnlessThatIsLuck(t *testing.T) {
	x, stacks := &looks{}, 0
	s := newScene(t, func(e *Env) {
		x.crowd = e.Beings.(*crowd)
		e.Beings, e.Items = x, sizes{e.Items, &stacks}
	}).floor()
	at, in := p3(1, 1, 0), p3(0, 1, 0)
	s.put(in, "chest")
	s.put(at, "comparator[facing=west]")
	s.stock(in, 0, "stone", 64)
	s.run(4)
	stacks = 0
	s.l.checkComparator(at, s.l.get(at))
	if stacks != 1 {
		t.Errorf("one stack is counted %d times", stacks)
	}
	if stacks = 0; s.l.world.BlockTicks.Waiting(at, s.b.table.Block(s.l.get(at))) {
		t.Fatal("the comparator is not done")
	}
	tickComparator(s.l, at, s.l.get(at))
	if stacks != 1 {
		t.Errorf("one stack is counted %d times when the comparator works", stacks)
	}
	s.l.b.hot |= Currents // somebody may change the chest then
	stacks = 0
	tickComparator(s.l, at, s.l.get(at))
	if stacks != 2 {
		t.Errorf("one stack is counted %d times where a listener hears of the power", stacks)
	}
	s.l.b.hot = 0

	s.put(in, "air")
	s.raw(in, "detector_rail[powered=true]")
	s.run(4)
	x.carts = 0
	s.l.checkComparator(at, s.l.get(at))
	if s.b.table.Is(s.l.get(at), block.Powered) || x.carts != 2 {
		t.Errorf("%d looks at the minecarts", x.carts)
	}
	if x.carts = 0; !func() bool { tickComparator(s.l, at, s.l.get(at)); return x.carts == 2 }() {
		t.Errorf("%d looks at the minecarts when the comparator works", x.carts)
	}

	// Loot that comes in may ask plugins, who can change what was counted.
	s.put(in, "chest")
	s.l.peek(in).table = "test:loot"
	if first, again := s.l.compare(at, s.l.get(at)), s.l.compare(at, s.l.get(at)); first.steady || !again.steady || first.result != again.result {
		t.Errorf("with loot %+v, then %+v", first, again)
	}
}
