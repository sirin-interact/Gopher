package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// inLane runs a test at one end of a closed lane that is 3 blocks wide, with a belt of 3 blocks across it that build makes.
func inLane(t *testing.T, build func(b *lab), run func(t *testing.T, b *lab, crosses func(name string) bool)) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-4, 60, -4, 11, 69, 4, "stone")
		b.blocks.Fill(-3, 64, -1, 10, 68, 1, "air")
		build(b)
		run(t, b, func(name string) bool {
			e, _ := b.put(name, -1, 64, 0.5)
			e.Body.OnGround = true
			way, _ := b.FindWay(e, geom.Vec3{X: 8.5, Y: 64, Z: 0.5}, 0)
			b.exit(e, entity.Discarded)
			return way.Reaches
		})
	})
}

// crossings asks whether each of some kinds finds a way over the belt. Kinds that a version does not have are left out.
func crossings(t *testing.T, build func(b *lab), kinds map[string]bool) {
	inLane(t, build, func(t *testing.T, b *lab, crosses func(name string) bool) {
		for name, want := range kinds {
			if b.has(key.MC(name)) {
				equal(t, name+" gets over it", crosses(name), want)
			}
		}
	})
}
