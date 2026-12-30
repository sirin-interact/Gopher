package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestCubesDropWhatTheirBucketKept kills a cube with a block after it was in a bucket.
func TestCubesDropWhatTheirBucketKept(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		e, _, _ := b.sulfur("dirt", 0.5, 64, 0.5)
		b.hold(p, "bucket", 1)
		equal(t, "scoops", b.Interact(p, e, Touch{}), true)
		out := b.Hatch(b.level, nil, p.Inventory.Get(p.Held), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, FromBucket)
		b.Kill(out)
		equal(t, "dirt on the ground", b.dropped()["minecraft:dirt"], 1)
	}, "sulfur_cube")
}
