package progress

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Compare the queue itself. A reward that revokes its criterion can make every
// occurrence matter, including the order of changes in a single turn.
func TestInventoryBatchMatchesIndividualChanges(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"any":  {"inventory_changed", ""},
		"two":  {"inventory_changed", `{"items":[{"items":"stone"},{"items":"egg"}]}`},
		"full": {"inventory_changed", `{"slots":{"full":{"min":2}}}`},
		"some": {"inventory_changed", `{"items":[{"count":{"min":5}}]}`},
		"one":  {"inventory_changed", `{"items":[{"items":["stone","egg"]}],"slots":{"occupied":{"min":4}}}`},
		"hand": {"inventory_changed", `{"items":[{"items":"stone"}],"player":{"equipment":{"mainhand":{"items":"stone"}}}}`},
	}, nil)
	p := s.enter("Alice")
	st := s.players[p.ID]
	rng := rand.New(rand.NewPCG(1, 7))
	stacks := []item.Stack{{}, s.stack("egg", 16), s.stack("stone", 5), s.stack("stone", 1), s.stack("stick", 1)}
	for turn := range 200 {
		before := st.watch.carried
		for range 1 + rng.IntN(40) {
			p.inv.Set(rng.IntN(36), stacks[rng.IntN(len(stacks))])
		}
		s.lookInside(st)
		got := slices.Clone(st.pending)
		s.noticed(p)
		cleared := false
		for i, x := range st.watch.carried {
			if item.Equal(before[i], x) || cleared && x.Empty() {
				continue
			}
			s.Happened(p.Player, "minecraft:inventory_changed", Happening{Item: x, Items: st.watch.carried[:]})
			cleared = cleared || x.Empty()
		}
		if !slices.Equal(got, st.pending) {
			t.Fatalf("turn %d: met %v, want %v", turn, got, st.pending)
		}
		s.noticed(p)
	}
}

func TestInventorySnapshotDoesNotAllocatePerSlot(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"two":  {"inventory_changed", `{"items":[{"items":"stone"},{"items":"egg"}]}`},
		"full": {"inventory_changed", `{"slots":{"full":{"min":1}}}`},
		"one":  {"inventory_changed", `{"items":[{"items":"stone"}]}`},
	}, nil)
	p := s.enter("Alice")
	st := s.players[p.ID]
	stacks := [2]item.Stack{s.stack("stone", 1), s.stack("stone", 64)}
	i := 0
	n := testing.AllocsPerRun(100, func() {
		for slot := range 36 {
			p.inv.Set(slot, stacks[i])
		}
		s.lookInside(st)
		if len(st.pending) != 36*(1+i) {
			t.Fatalf("got %d criteria for stack %d", len(st.pending), i)
		}
		st.pending = st.pending[:0]
		clear(st.queued)
		i ^= 1
	})
	if n > 1 {
		t.Errorf("%v allocations to check 36 slots", n)
	}
}

type slotListener struct {
	Quiet
	calls int
}

func (l *slotListener) Carrying(p *entities.Player, _ int, _, _ item.Stack) bool {
	l.calls++
	if l.calls == 3 {
		p.Body.Pos.Y = 80
	}
	return l.calls != 2
}

func TestInventoryBatchKeepsPluginDecisions(t *testing.T) {
	l := &slotListener{}
	s := noticing(t, map[string][2]string{
		"any":   {"inventory_changed", ""},
		"high":  {"inventory_changed", `{"player":{"type":"minecraft:entity_properties","entity":"this","predicate":{"location":{"position":{"y":{"min":70}}}}}}`},
		"stone": {"inventory_changed", `{"items":[{"items":"stone"}]}`},
		"egg":   {"inventory_changed", `{"items":[{"items":"egg"}]}`},
	}, func(e *Env) { e.Listener = l })
	p := s.enter("Alice")
	p.inv.Set(0, s.stack("stone", 1))
	p.inv.Set(1, s.stack("egg", 1))
	p.inv.Set(2, s.stack("stone", 2))
	s.lookInside(s.players[p.ID])
	if l.calls != 3 {
		t.Fatalf("%d listener calls", l.calls)
	}
	s.wantQueue(p, "a:any", "a:stone", "a:any", "a:high", "a:stone")
}

func (s *scene) wantQueue(p *person, want ...key.Key) {
	s.t.Helper()
	var got []key.Key
	for _, at := range s.players[p.ID].pending {
		got = append(got, s.tree.criteria[at].of.Name)
	}
	if !slices.Equal(got, want) {
		s.t.Fatalf("pending %v, want %v", got, want)
	}
	s.noticed(p)
}

func TestEnteringSimpleBlocksDoesNotAllocate(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"a": {"enter_block", `{"blocks":["stone","water"]}`},
		"b": {"enter_block", ""},
		"c": {"enter_block", `{"block":"water","state":{"level":"3"}}`},
		"d": {"enter_block", `{"state":{"level":"0"}}`},
	}, nil)
	p := s.enter("Alice")
	st := s.players[p.ID]
	water := s.state("water[level=3]")
	n := testing.AllocsPerRun(100, func() {
		s.inside(st, geom.BlockPos{}, water)
		if !slices.Equal(st.pending, []int32{0, 1, 2}) {
			t.Fatalf("pending %v", st.pending)
		}
		st.pending = st.pending[:0]
		clear(st.queued)
	})
	if n != 0 {
		t.Errorf("%v allocations to check a block", n)
	}
	s.inside(st, geom.BlockPos{}, s.state("water"))
	s.wantQueue(p, "a:a", "a:b", "a:d")
}

func TestBlockListsKeepOrderAcrossAChange(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"a": {"item_used_on_block", `{"block":"water"}`},
		"b": {"item_used_on_block", ""},
		"c": {"item_used_on_block", `{"blocks":["stone","water","stone"]}`},
		"d": {"item_used_on_block", `{"block":"stone"}`},
		"e": {"item_used_on_block", `{"block":"cobweb"}`},
		"f": {"item_used_on_block", `{"blocks":"water","state":{"level":"3"}}`},
	}, nil)
	p := s.enter("Alice")
	c := &s.tree.byName["a:e"].criteria[0]
	c.test.meets = func(*occasion) bool {
		t.Error("tested a cobweb condition for a different block")
		return false
	}
	at, stick := geom.BlockPos{X: 2, Y: 64}, s.stack("stick", 1)
	s.blocks.Put(2, 64, 0, "water[level=3]")
	s.Used(p.Player, at, s.state("stone"), stick, stick, blocks.ByItem)
	s.wantQueue(p, "a:a", "a:b", "a:c", "a:d", "a:f")
	s.Used(p.Player, at, s.state("water"), stick, stick, blocks.ByItem)
	s.wantQueue(p, "a:a", "a:b", "a:c", "a:f")
	s.Happened(p.Player, "minecraft:item_used_on_block", Happening{})
	s.wantQueue(p, "a:b")
}

func TestBlockListsForgetReusedNumbers(t *testing.T) {
	s := noticing(t, nil, nil)
	p := s.enter("Alice")
	add := func(name, conditions string) {
		t.Helper()
		if err := s.Add(files(name, `{"criteria":{"x":{"trigger":"minecraft:enter_block","conditions":`+conditions+`}}}`)); err != nil {
			t.Fatal(err)
		}
	}
	add("a:old", `{"blocks":["stone","cobweb"]}`)
	add("a:any", `{}`)
	first := s.tree.byName["a:old"].first
	s.keeps = 0
	if !s.Remove("a:old") {
		t.Fatal("did not remove old criterion")
	}
	s.tidy()
	add("a:new", `{"block":"water"}`)
	if s.tree.byName["a:new"].first != first {
		t.Fatal("did not reuse the number")
	}
	st := s.players[p.ID]
	s.inside(st, geom.BlockPos{}, s.state("water"))
	s.wantQueue(p, "a:any", "a:new")
	if !s.Grant(p.Entity, "a:any", "x", true) {
		t.Fatal("did not grant wildcard")
	}
	if s.mayEnter(st, s.state("stone")) || s.mayEnter(st, s.state("cobweb")) || !s.mayEnter(st, s.state("water")) {
		t.Fatal("an old block list points to the new criterion")
	}
}
