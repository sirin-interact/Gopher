package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
)

func TestNobodyHuntsThroughWalls(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		zombie, z := b.put("zombie", 6.5, 64, 0.5)
		z.Still = true
		e, m := b.put("iron_golem", 0.5, 64, 0.5)
		tries := func() entity.ID {
			for range 200 {
				b.pin(e, 0.5, 64, 0.5)
				b.pass(1)
				if m.mind.target != 0 {
					break
				}
			}
			return m.mind.target
		}
		b.blocks.Fill(4, 64, -20, 4, 80, 20, "stone")
		equal(t, "target behind a wall", tries(), 0)
		b.blocks.Fill(4, 64, -20, 4, 80, 20, "air")
		equal(t, "target without the wall", tries(), zombie.ID)
	})
}
