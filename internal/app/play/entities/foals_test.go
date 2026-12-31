package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// TestFoalsGrowSilently feeds foals. Clients are told nothing of what the meal did.
func TestFoalsGrowSilently(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		for name, meal := range map[string]string{"horse": "wheat", "donkey": "apple", "llama": "wheat", "camel": "cactus"} {
			e, m := b.put(name, 0.5, 64, 0.5)
			m.Growth = -20000
			b.offers(p, e, meal, 2, false)
			equal(t, name+" grows", m.Growth > -20000, true)
			equal(t, name+" shows it", b.shown("VILLAGER_HAPPY"), 0)
			b.exit(e, entity.Discarded)
		}
	})
}
