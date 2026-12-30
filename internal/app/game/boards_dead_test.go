package game

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// TestDeadLeaveTheBoard has what the official servers do once a body is gone. Players keep their team.
func TestDeadLeaveTheBoard(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	alice := r.join("Alice").person().body.Entity
	r.run("scoreboard objectives add points dummy")
	r.run("team add red")
	r.run("summon cow ~ ~ ~")
	r.run("summon cow ~3 ~ ~")
	r.run("team join red @e")
	r.run("scoreboard players set @e points 7")
	var cows []*entity.Entity
	left := func() (names []string) {
		r.do(func() {
			b := r.boards.Main()
			names = append(b.Owners(), b.Team("red").Members()...)
		})
		slices.Sort(names)
		return names
	}
	r.do(func() {
		for e := range r.main().level.Ents.(*entity.Index).All() {
			if e != alice {
				cows = append(cows, e)
			}
		}
	})
	if got := left(); len(cows) != 2 || len(got) != 6 {
		t.Fatalf("%d cows, on the board are %v", len(cows), got)
	}
	r.do(func() {
		r.entities.Kill(alice)
		r.entities.Kill(cows[0])
	})
	one, want := cows[1].UUID.String(), []string{"Alice", "Alice"}
	want = append(want, one, one)
	slices.Sort(want)
	r.until("one cow and Alice are left", func() bool { return slices.Equal(left(), want) })
	r.do(func() { r.entities.Dismiss(cows[1]) })
	r.until("only Alice is left", func() bool { return slices.Equal(left(), []string{"Alice", "Alice"}) })
}
