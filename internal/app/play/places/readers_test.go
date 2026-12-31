package places

import (
	"math/rand/v2"
	"slices"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// town has 2000 places in 7x7 chunks. Half of them are taken.
func town(t testing.TB) *land {
	l := newLand(t, small(), 4)
	r := rand.New(rand.NewPCG(1, 2))
	names := []string{bed, "bell", "loom", "composter", "smithing_table"}
	for n := 0; n < 2000; {
		p := at(r.Int32N(112)-56, 60+r.Int32N(12), r.Int32N(112)-56)
		if s, _ := l.world.Get(p); s != 0 {
			continue
		}
		l.set(p, names[n%len(names)])
		if n%2 == 0 {
			l.Take(p, l.all())
		}
		n++
	}
	l.Follow()
	return l
}

// TestReaders lets workers ask while nothing changes, as in a tick. The race detector watches.
func TestReaders(t *testing.T) {
	l := town(t)
	type answer struct {
		near           [5]Place
		count, taken   int
		middle         geom.BlockPos
		village        bool
		steps, outside int32
	}
	r := rand.New(rand.NewPCG(5, 6))
	for range 20 {
		var answers [8]answer
		var all sync.WaitGroup
		from := at(r.Int32N(100)-50, 64, r.Int32N(100)-50)
		for i := range answers {
			all.Go(func() {
				a, near := &answers[i], l.Near(nil, from, 48, l.all(), true)
				copy(a.near[:], near)
				a.count, a.taken = l.Count(from, 48, l.all(), false), l.Count(from, 48, l.all(), true)
				a.middle, _ = l.Middle(from, 64)
				a.village = l.Village(from, 1)
				a.steps, a.outside = l.Steps(from, 6), l.Steps(at(200, 64, 0), 6)
				l.At(near[0].At)
			})
		}
		all.Wait()
		for _, a := range answers {
			equal(t, "answer", a, answers[0])
		}
		for _, p := range answers[0].near {
			l.Take(p.At, l.all())
			l.set(p.At, "stone")
			l.set(p.At, "loom")
		}
		l.Follow()
	}
}

func BenchmarkNear(b *testing.B) {
	l := town(b)
	home := l.kinds("minecraft:home")
	var list []Place
	for _, c := range []struct {
		name  string
		kinds Kinds
		free  bool
	}{{"free beds", home, true}, {"everything", l.all(), false}} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				list = l.Near(list[:0], at(int32(i%16), 64, 0), 48, c.kinds, c.free)
			}
			b.ReportMetric(float64(len(list)), "found")
		})
	}
	b.Run("all taken", func(b *testing.B) {
		for _, p := range slices.Clone(l.Near(nil, at(0, 64, 0), 100, home, true)) {
			l.Take(p.At, home)
		}
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			list = l.Near(list[:0], at(int32(i%16), 64, 0), 48, home, true)
		}
		b.ReportMetric(float64(len(list)), "found")
	})
}

func BenchmarkSteps(b *testing.B) {
	l := town(b)
	for _, c := range []struct {
		name string
		at   geom.BlockPos
	}{{"inside", at(0, 64, 0)}, {"outside", at(500, 64, 0)}} {
		b.Run(c.name, func(b *testing.B) {
			for b.Loop() {
				l.Steps(c.at, 6)
			}
		})
	}
}
