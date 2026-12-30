package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// The places of the exits come from watching the official server with the same blocks.
func TestExitsOfGateways(t *testing.T) {
	inHaste(t, 1, func(t *testing.T, r *rig, _ *host) {
		type spot struct {
			x, y, z int32
			block   key.Key
		}
		end := r.landNamed(theEnd).level
		middle, over := geom.ChunkPos{X: 64}, make(chan error, 1)
		// build makes the land around the middle bare but for some blocks.
		build := func(spots ...spot) {
			for x := int32(-3); x <= 3; x++ {
				for z := int32(-3); z <= 3; z++ {
					at := geom.ChunkPos{X: middle.X + x, Z: middle.Z + z}
					c := end.Blocks.Column(at)
					for i := range int32(256) {
						x, z := at.X<<4+i&15, at.Z<<4+i>>4
						for y := c.Height(world.WorldSurface, x, z) - 1; y >= end.Dim.MinY; y-- {
							r.blocks.Set(end, geom.BlockPos{X: x, Y: y, Z: z}, 0, true)
						}
					}
				}
			}
			for _, s := range spots {
				r.blocks.Set(end, geom.BlockPos{X: s.x, Y: s.y, Z: s.z}, stateOf(r.data, s.block), true)
			}
		}
		exitAt := func(at geom.BlockPos) bool {
			s, _ := end.Blocks.Get(at)
			return r.data.BlockOf(s).Key == "minecraft:end_gateway"
		}
		r.do(func() {
			r.withChunks(end, middle, 3, func(err error) {
				if over <- err; err != nil {
					return
				}
				from, near := geom.BlockPos{X: 96, Y: 75}, geom.BlockPos{X: 1024, Y: 75}
				build(spot{1024, 40, 0, "minecraft:end_stone"}, spot{1053, 45, 31, "minecraft:stone"}, spot{1010, 44, -16, "minecraft:stone"})
				if r.linkGateway(end, from, near); !exitAt(geom.BlockPos{X: 1053, Y: 55, Z: 31}) {
					t.Error("the gateway is not above the highest block around the south-east corner of the chunk")
				}
				build(spot{1024, 40, 0, "minecraft:end_stone"}, spot{1039, 50, 15, "minecraft:stone_slab"})
				if r.linkGateway(end, from, near); !exitAt(geom.BlockPos{X: 1024, Y: 50}) {
					t.Error("a slab counts as a full block")
				}
				build(spot{1024, 40, 0, "minecraft:end_stone"}, spot{1024, 42, 0, "minecraft:glass"})
				if r.islandIn(end, middle, stateOf(r.data, "minecraft:end_stone")) {
					t.Error("ground without room above it is good enough")
				}

				exit := geom.BlockPos{X: 1030, Y: 42, Z: 5}
				for _, c := range []struct {
					spot spot
					want geom.BlockPos
				}{
					{spot{1030, 20, 5, "minecraft:stone"}, exit}, {spot{1030, 44, 5, "minecraft:stone"}, exit},
					{spot{1031, 20, 5, "minecraft:stone"}, geom.BlockPos{X: 1031, Y: 20, Z: 5}},
					{spot{1031, 44, 5, "minecraft:stone"}, geom.BlockPos{X: 1031, Y: 44, Z: 5}},
					{spot{1033, 60, 2, "minecraft:stone"}, geom.BlockPos{X: 1033, Y: 60, Z: 2}}, {spot{1033, 60, 2, "minecraft:stone_slab"}, exit},
				} {
					build(c.spot, spot{1030, 41, 4, "minecraft:bedrock"})
					if got := tallestAround(r.data, end, exit, gatewayReach, true); got != c.want {
						t.Errorf("with %+v one lands on %v", c.spot, got)
					}
				}
			})
		})
		if err := <-over; err != nil {
			t.Fatal(err)
		}
		r.do(func() {})
	})
}

func TestGatewaysLeadOneAwayAtATime(t *testing.T) {
	inHaste(t, 1, func(t *testing.T, r *rig, _ *host) {
		r.join("Alice")
		at := geom.BlockPos{X: 2, Y: 6, Z: 2}
		var pigs []*entity.Entity
		for range 2 {
			pigs = append(pigs, r.put("minecraft:pig", geom.Vec3{X: 2.5, Y: 6, Z: 2.5}))
		}
		r.do(func() {
			l := r.main().level
			r.blocks.Set(l, at, stateOf(r.data, "minecraft:end_gateway"), true)
			var away []bool
			for _, pig := range pigs {
				r.blocks.Inside(l, r.entities.Move(pig, entities.Place{Level: l, Pos: geom.Vec3{X: 2.5, Y: 6, Z: 2.5}}))
				away = append(away, r.portals.by[pig.ID].away)
			}
			if !away[0] || away[1] {
				t.Errorf("on the way are %v", away)
			}
			r.blocks.Set(l, at, 0, true)
		})
	})
}
