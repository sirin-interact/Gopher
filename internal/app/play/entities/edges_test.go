package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// dropHeights returns how high the things are that lie around.
func (b *lab) dropHeights() (list []float64) {
	for e := range b.rooms[0].ents.All() {
		if _, ok := e.Logic.(*Item); ok {
			list = append(list, e.Body.Pos.Y)
		}
	}
	return list
}

func TestFramesUnderCeilings(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			side          geom.Face
			wall          geom.BlockPos
			before, later float64
		}{
			{geom.Down, geom.BlockPos{X: 0, Y: 67, Z: 0}, 66.96875, 66.71875}, {geom.Up, geom.BlockPos{X: 0, Y: 65, Z: 0}, 66.03125, 66.03125}, {geom.South, geom.BlockPos{X: 0, Y: 66, Z: -1}, 66.5, 66.5},
		} {
			b.blocks.Put(c.wall.X, c.wall.Y, c.wall.Z, "stone")
			want := c.before
			if b.data.Version.Data > version263 {
				want = c.later
			}
			e := b.frame(t, "item_frame", geom.BlockPos{Y: 66}, c.side)
			b.Show(e, b.hangings.item, b.stack("stone", 1))
			b.Hurt(e, b.Damage("minecraft:arrow"), 1)
			b.Hurt(e, b.Damage("minecraft:arrow"), 1)
			equal(t, "it is gone", alive(e), false)
			list := b.dropHeights()
			equal(t, "what it leaves", len(list), 2)
			for _, y := range list {
				near(t, "height of a drop", y, want)
			}
			b.cleared()
			b.blocks.Put(c.wall.X, c.wall.Y, c.wall.Z, "air")
		}
	})
}

// Which paintings fell was tried on the official servers of 1.21.11, 26.3 and 26.4.1.
func TestPaintingsAtTheBorder(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.blocks.Fill(-20, 64, -1, 40, 68, -1, "stone")
		falls := b.data.Version.Data <= version263
		for _, c := range []struct {
			name    string
			variant string
			edge    float64 // of the world, seen from the western side of the painting
			want    bool    // that it falls in versions where paintings do
		}{
			{"up to the edge", "pool", 2, false}, {"across it", "pool", 1, true}, {"right outside", "pool", 0, true},
			{"with its middle two blocks outside", "pool", -1, false}, {"far outside", "pool", -9, false},
			{"half a block across it", "kebab", 0.5, false}, {"next to it", "kebab", 0, true}, {"a block farther", "kebab", -1, false},
			{"four wide, next to it", "fighters", -1, true}, {"four wide, three blocks farther", "fighters", -4, false},
		} {
			ends := b.bounded()
			ends.East = 1000
			b.findEnds(nil)
			e := b.frame(t, "painting", geom.BlockPos{Y: 66}, geom.South)
			b.Show(e, b.hangings.variant, b.data.ID(paintings, key.MC(c.variant)))
			edge := e.Body.Box().Min.X + c.edge
			frame := b.frame(t, "item_frame", geom.BlockPos{X: int32(math.Ceil(edge)), Y: 68}, geom.South) // right outside
			b.pass(looksEvery + 10)
			equal(t, c.name+": hangs", alive(e), true)
			ends.East = edge
			b.findEnds(nil)
			b.pass(looksEvery + 10)
			equal(t, c.name+": is gone", !alive(e), c.want && falls)
			equal(t, c.name+": the frame stays", alive(frame), true)
			b.cleared()
		}
	})
}

func TestLeadsOfAxolotlsInBuckets(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 2.5, 64, 0.5)
		b.blocks.Put(0, 64, 3, "oak_fence")
		e, m := b.put("axolotl", 0.5, 64, 0.5)
		m.Dull = true
		if !b.Lead(e, b.knotAt(b.rooms[0], geom.BlockPos{Y: 64, Z: 3})) {
			t.Fatal("no lead")
		}
		b.hold(p, "water_bucket", 1)
		equal(t, "the bucket catches it", b.Interact(p, e, Touch{}) && !alive(e), true)
		equal(t, "leads that are left", b.dropped()["minecraft:lead"], map[bool]int32{true: 1}[b.data.Version.Protocol >= bucketsKeepLeads])
		b.pass(2 * looksEvery)
		equal(t, "knots that are left", len(b.of("leash_knot")), map[bool]int{false: 1}[b.data.Version.Protocol >= bucketsKeepLeads])
	})
}
