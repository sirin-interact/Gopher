package entities

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
)

// TestFilesOfMounts finds what says no in the files, too, as commands ask for it.
func TestFilesOfMounts(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for name, tags := range map[string][]string{"horse": {"Tame", "Bred", "EatingHaystack", "Temper"}, "donkey": {"Tame", "ChestedHorse"}, "camel": {"LastPoseTick"}, "skeleton_horse": {savedTrap, savedTrapTime}} {
			e, m := b.put(name, 0.5, 64, 0.5)
			if x, ok := m.Nature.(*Camel); ok {
				x.Since = 0
			}
			c := b.Save(e)
			for _, tag := range tags {
				equal(t, fmt.Sprint(name, " says ", tag), c.Has(tag), true)
			}
			b.exit(e, entity.Discarded)
		}
	})
}
