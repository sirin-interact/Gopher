package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// What the game looks at in every tick, or for every being, makes nothing while there is nothing to tell.
func TestQuietTicksDoNotAllocate(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	a := r.join("Alice")
	pig := &entity.Entity{Dim: overworld}
	r.do(func() {
		alice := a.personHere().body.Entity
		for what, f := range map[string]func(){
			"nobody waits for land":  r.comfort,
			"a being without a team": func() { r.teamOf(pig) },
			"the reach of a bar":     func() { r.seenFrom(alice) },
		} {
			if n := testing.AllocsPerRun(100, f); n > 0 {
				t.Errorf("%s: %v allocations", what, n)
			}
		}
	})
}
