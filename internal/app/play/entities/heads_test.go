package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
)

func TestHeadsFoolTheirKind(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 12.5, 64, 0.5)
		for _, x := range []struct {
			head, mob string
			want      float64
		}{
			{"zombie_head", "zombie", headSight}, {"zombie_head", "husk", 1}, {"zombie_head", "zombie_villager", 1}, {"zombie_head", "drowned", 1}, {"zombie_head", "frostbite", 1},
			{"skeleton_skull", "skeleton", headSight}, {"skeleton_skull", "stray", 1}, {"skeleton_skull", "bogged", 1}, {"skeleton_skull", "wither_skeleton", 1},
			{"skeleton_skull", "zombie", 1}, {"wither_skeleton_skull", "skeleton", 1}, {"wither_skeleton_skull", "wither_skeleton", 1}, {"creeper_head", "creeper", headSight},
		} {
			if !b.has(key.MC(x.mob)) {
				continue
			}
			p.Gear[Head] = b.stack(x.head, 1)
			e, _ := b.put(x.mob, 0.5, 64, 0.5)
			equal(t, x.mob+" and "+x.head, b.shoreThought(e).visible(p), x.want)
		}
	})
}
