package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestIceMeltsWithItsNeighbours(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for age, side := range map[string]string{"0": "frosted_ice[age=1]", "2": "frosted_ice[age=3]", "3": "water"} {
			s, at := sceneOf(t, d, "minecraft:overworld").floor(), p3(0, 1, 0)
			s.fill(p3(-3, 1, -3), p3(3, 1, 3), "frosted_ice[age="+age+"]")
			s.raw(at, "frosted_ice[age=3]")
			for i := 0; i < 1000 && s.name(at) == "frosted_ice"; i++ {
				tickFrost(s.l, at, s.l.get(at))
			}
			s.expect(at, "water")
			for _, to := range block.Sides {
				s.expect(block.Next(at, to), side)
			}
			s.expect(p3(1, 1, 1), "frosted_ice[age="+age+"]")
			s.expect(p3(2, 1, 0), "frosted_ice[age="+age+"]")
		}
	})
}

func TestIceThatIsAlmostAloneMelts(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, at := sceneOf(t, d, "minecraft:overworld").floor(), p3(0, 1, 0)
		row := func() {
			s.fill(at, p3(5, 1, 3), "air")
			s.fill(at, p3(3, 1, 0), "frosted_ice")
		}
		row()
		s.put(at, "air") // a command tells the neighbours of the air alone
		s.put(p3(2, 1, 1), "stone")
		for x := int32(1); x <= 3; x++ {
			s.expect(p3(x, 1, 0), "frosted_ice[age=0]")
		}
		row()
		s.l.destroy(at, false)
		for x := int32(1); x <= 3; x++ {
			s.expect(p3(x, 1, 0), "water")
		}
		s.fill(at, p3(3, 1, 3), "frosted_ice")
		s.l.destroy(p3(1, 1, 1), false)
		s.expect(p3(1, 1, 0), "frosted_ice[age=0]")
		s.expect(at, "frosted_ice[age=0]")
	})
}

// TestRailsHearOfTheNewBlock: a switch turns for a source of power that a command puts down, not for the air that a command puts in its place.
func TestRailsHearOfTheNewBlock(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, at := sceneOf(t, d, "minecraft:overworld").floor(), p3(0, 1, 0)
		s.raw(at, "rail[shape=south_east]")
		s.raw(p3(1, 1, 0), "rail[shape=east_west]")
		s.raw(p3(-1, 1, 0), "rail[shape=east_west]")
		s.raw(p3(0, 1, 1), "rail[shape=north_south]")
		power := p3(0, 1, -1)
		s.put(power, "redstone_block")
		s.expect(at, "rail[shape=south_west]")
		s.put(power, "air")
		s.expect(at, "rail[shape=south_west]")
		s.put(power, "redstone_block")
		s.l.destroy(power, false)
		s.expect(at, "rail[shape=south_east]")
	})
}
