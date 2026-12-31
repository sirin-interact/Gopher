package entities

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
)

func TestMobsStayBeforeRails(t *testing.T) {
	for _, rail := range []string{"rail", "powered_rail", "detector_rail[powered=true]", "activator_rail"} {
		crossings(t, func(b *lab) { b.blocks.Fill(3, 64, -1, 3, 64, 1, rail) }, map[string]bool{
			"zombie": false, "cow": false, "villager": false, "wolf": false, "iron_golem": false, "goat": false, "warden": true,
		})
	}
}

func TestMobsOnRailsFollowThem(t *testing.T) {
	rails := func(b *lab) {
		b.blocks.Fill(-2, 64, -1, 0, 64, 1, "rail")
		b.blocks.Fill(3, 64, -1, 3, 64, 1, "rail")
	}
	crossings(t, rails, map[string]bool{"zombie": true, "cow": true})
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-4, 60, -4, 11, 69, 4, "stone")
		b.blocks.Fill(-3, 64, -1, 10, 68, 1, "air")
		rails(b)
		p, _ := b.join("Anna", 8.5, 64, 0.5)
		e, m := b.put("zombie", -0.5, 64, 0.5)
		b.until("it is past the other rails", 200, func() bool {
			b.aimAt(m, p.Entity)
			b.SetHealth(p.Entity, 20)
			return e.Body.Pos.X > 5
		})
	})
}

func TestStrollsAvoidRails(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.soil(20)
		b.blocks.Fill(-20, 64, -20, 20, 64, 20, "rail")
		b.blocks.Fill(-3, 64, -3, 3, 64, 3, "air")
		for x, want := range map[float64]bool{0.5: false, 6.5: true} {
			e, _ := b.put("cow", x, 64, 0.5)
			found, onRails := false, false
			for range 200 {
				w := b.scouts(e)
				if at, ok := w.spot(10, 7, nil, false); ok {
					found, onRails = true, onRails || w.w.paths.Kind(blockAt(at)) == path.Rail
				}
			}
			equal(t, "it finds places", found, true)
			equal(t, fmt.Sprintf("some from %v are on rails", x), onRails, want)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestFliersAvoidRails: below a low roof they do not even fly straight over them.
func TestFliersAvoidRails(t *testing.T) {
	low := func(belt string, y int32) func(b *lab) {
		return func(b *lab) {
			b.blocks.Fill(-3, 65, -1, 10, 68, 1, "stone")
			b.blocks.Fill(3, y, -1, 5, y, 1, belt)
		}
	}
	crossings(t, low("rail", 64), map[string]bool{"parrot": false})
	crossings(t, low("stone", 63), map[string]bool{"parrot": true})
}
