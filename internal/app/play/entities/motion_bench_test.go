package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// Count work left on the tick goroutine independently of machine speed and the cost of a plugin.
// Of 128 items and 128 cows, 16 cows turn, one other jumps and another breathes.
func BenchmarkMoveListeners(b *testing.B) {
	for _, test := range []struct {
		name  string
		hears Frequent
	}{{"none", 0}, {"move", Moves}, {"air", Breaths}, {"jump", Hops}, {"all", Moves | Breaths | Hops}} {
		b.Run(test.name, func(b *testing.B) {
			s := newMeadow(b, nil)
			s.Entities.hears = test.hears
			var crowd [256]*entity.Entity
			for i := range 128 {
				x, z := float64(i%16)+0.5, float64(i/16)+0.5
				e, m := s.put("cow", x, 64, z)
				m.inhaled = m.Air
				crowd[i], crowd[i+128] = e, s.drop("stone", 1, x, 64, z)
				crowd[i+128].Next = crowd[i+128].Body
			}
			jumper, swimmer := bodyOf(crowd[16]), bodyOf(crowd[17])
			commits := 0
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				for _, e := range crowd[:16] {
					e.Next.Rot.Yaw = 1 - e.Body.Rot.Yaw
				}
				jumper.hopped, crowd[16].Next.Vel.Y = true, 1
				swimmer.inhaled, swimmer.Air = swimmer.Air, 2*fullAir-1-swimmer.Air
				for _, e := range crowd {
					in := moved(e)
					if !s.applyMove(nil, s.level, &in) {
						s.commitMove(nil, s.level, &in)
						commits++
					}
				}
			}
			b.ReportMetric(float64(commits)/float64(b.N), "commits/op")
		})
	}
}
