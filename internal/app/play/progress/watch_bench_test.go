package progress

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

func BenchmarkInventoryChanges(b *testing.B) {
	for _, size := range []int{1, 36} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			s := noticing(b, map[string][2]string{
				"one":  {"inventory_changed", `{"items":[{"items":"stone"}]}`},
				"pair": {"inventory_changed", `{"items":[{"items":"stone"},{"items":"egg"}]}`},
				"full": {"inventory_changed", `{"slots":{"full":{"min":1}}}`},
				"any":  {"inventory_changed", ""},
			}, nil)
			p := s.enter("Alice")
			st := s.players[p.ID]
			stones := [2]item.Stack{s.stack("stone", 1), s.stack("stone", 2)}
			i := 0
			b.ReportAllocs()
			for b.Loop() {
				for slot := range size {
					p.inv.Set(slot, stones[i])
				}
				i ^= 1
				s.lookInside(st)
				if len(st.pending) != 2*size {
					b.Fatalf("met %d criteria", len(st.pending))
				}
				st.pending = st.pending[:0]
				clear(st.queued)
			}
		})
	}
}

// Load the real criteria as well as the small, fully controlled set above.
func BenchmarkPackInventory(b *testing.B) {
	s := latest(b)
	p := s.enter("Alice")
	st := s.players[p.ID]
	stacks := [2]item.Stack{s.stack("stone", 1), s.stack("oak_planks", 1)}
	i := 0
	b.ReportAllocs()
	for b.Loop() {
		for slot := range 36 {
			p.inv.Set(slot, stacks[i])
		}
		i ^= 1
		s.lookInside(st)
		st.pending = st.pending[:0]
		clear(st.queued)
	}
}

func BenchmarkBlockCriteria(b *testing.B) {
	for _, size := range []int{1, 256} {
		list := map[string][2]string{"stone": {"enter_block", `{"block":"stone"}`}}
		for i := range size {
			list[fmt.Sprintf("water_%d", i)] = [2]string{"enter_block", `{"block":"water"}`}
		}
		s := noticing(b, list, nil)
		p := s.enter("Alice")
		st := s.players[p.ID]
		stone, web := s.state("stone"), s.state("cobweb")
		b.Run(fmt.Sprintf("miss/%d", size), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if s.mayEnter(st, web) {
					b.Fatal("unexpected match")
				}
			}
		})
		b.Run(fmt.Sprintf("hit/%d", size), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				s.inside(st, geom.BlockPos{}, stone)
				if len(st.pending) != 1 {
					b.Fatalf("met %d criteria", len(st.pending))
				}
				st.pending = st.pending[:0]
				clear(st.queued)
			}
		})
	}
}
