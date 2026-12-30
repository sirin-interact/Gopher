package encounters

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
)

func TestBorderStopsWithers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.ears.refuse = only("Launching", "Hurting")
		b.ends = entity.Border{West: -19.95, North: -19.55, East: 20.55, South: 20.95} // in whole blocks up to 21
		e := b.summon("wither", at(12.5, 70, 0.5), "")
		b.summon("iron_golem", at(30.5, 70, 0.5), "{NoAI:1b,NoGravity:1b}")
		farthest := 0.
		for range 200 {
			b.pass(1)
			farthest = max(farthest, e.Body.Pos.X)
		}
		if math.Abs(farthest-20.55) > 1e-6 {
			b.t.Errorf("the wither gets to %v", farthest)
		}
		b.ends.East = 60
		b.until("it is where the border was", 200, func() bool { return e.Body.Pos.X > 22 })
	})
}
