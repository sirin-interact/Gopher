package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestParrotsDance: only those who are near a jukebox as its song begins, until it ends or they have flown away.
func TestParrotsDance(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		h, box := b.hives(), geom.BlockPos{X: 4, Y: 64}
		h.music = true
		dance := func(e *entity.Entity) bool { dances, _ := b.ParrotDances(e); return dances }
		sits := func(x, y, z float64) *entity.Entity {
			e, _ := b.put("parrot", x, y, z)
			b.Mute(e, 0, true)
			return e
		}
		b.place(4, 64, 0, 4, 64, 0, "jukebox")
		near, far, late := sits(4.5, 65, 0.5), sits(4.5, 64, 4.5), sits(20.5, 64, 0.5)
		b.HearSong(b.level, box)
		b.pass(5)
		equal(t, "near, 4 blocks away and far away", [3]bool{dance(near), dance(far), dance(late)}, [3]bool{true, false, false})
		b.Move(late, at(b, 5.5, 64, 0.5))
		b.HearMusic(b.level, box)
		b.pass(5)
		equal(t, "comes later", dance(late), false)
		b.HearSong(b.level, box)
		equal(t, "the next song", dance(late), true)
		b.Move(late, at(b, 9.5, 64, 0.5))
		b.pass(1)
		equal(t, "near and one that has left", [2]bool{dance(near), dance(late)}, [2]bool{true, false})
		h.music = false
		b.pass(1)
		equal(t, "after the song", dance(near), false)
	})
}
