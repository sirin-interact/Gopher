package bind

import (
	"maps"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Redstone ore lights up below everything that lies on it, again and again, but not below what floats.
func TestThingsLightOre(t *testing.T) {
	things := []struct {
		name, saved string
		lights      bool
	}{
		{"item", `{id:"minecraft:item",Item:{id:"minecraft:stone",count:1}}`, true}, {"orb", `{id:"minecraft:experience_orb",Value:3}`, true},
		{"stand", `{id:"minecraft:armor_stand"}`, true}, {"minecart", `{id:"minecraft:minecart"}`, true}, {"boat", `{id:"minecraft:oak_boat"}`, true},
		{"lit TNT", `{id:"minecraft:tnt",fuse:80}`, true}, {"cow", `{id:"minecraft:cow",NoAI:0b}`, true},
		{"floating item", `{id:"minecraft:item",Item:{id:"minecraft:stone",count:1},NoGravity:1b}`, false}, {"floating stand", `{id:"minecraft:armor_stand",NoGravity:1b}`, false},
	}
	inManor(t, map[string]func(*manor){"all": func(m *manor) {
		l := m.lands[0]
		at := func(i int) geom.BlockPos { return geom.BlockPos{X: int32(6*(i%3)) - 6, Z: int32(6*(i/3)) - 6} }
		for i, x := range things {
			for dx := range int32(3) { // a cow walks about
				for dz := range int32(3) {
					m.put(l, block.Add(at(i), dx-1, 0, dz-1), "redstone_ore[lit=false]")
				}
			}
			e := m.summon(l, geom.Vec3{X: float64(at(i).X) + 0.5, Y: 1.01, Z: float64(at(i).Z) + 0.5}, x.saved)
			e.Body.OnGround = false
		}
		for turn := range 2 {
			m.pass(6)
			for i, x := range things {
				lit := false
				for dx := range int32(3) {
					for dz := range int32(3) {
						p := block.Add(at(i), dx-1, 0, dz-1)
						now, _ := l.Blocks.Get(p)
						lit = lit || now == m.state("redstone_ore[lit=true]")
						m.put(l, p, "redstone_ore[lit=false]")
					}
				}
				if lit != x.lights {
					m.t.Errorf("%s: lit %t the %d. time", x.name, lit, turn+1)
				}
			}
		}
	}})
}

// A sensor answers again and again to what stays on it, also to wool.
func TestSensorsFeelWhatLiesOnThem(t *testing.T) {
	things := map[string]bool{
		`{id:"minecraft:item",Item:{id:"minecraft:stone",count:1}}`: true, `{id:"minecraft:item",Item:{id:"minecraft:white_wool",count:1}}`: true, `{id:"minecraft:armor_stand"}`: true,
		`{id:"minecraft:minecart"}`: true, `{id:"minecraft:oak_boat"}`: true, `{id:"minecraft:experience_orb",Value:3}`: true, `{id:"minecraft:tnt",fuse:400}`: true, `{id:"minecraft:cow",NoAI:1b}`: false,
	}
	inManor(t, map[string]func(*manor){"all": func(m *manor) {
		l, at := m.lands[0], geom.BlockPos{Y: 1}
		for _, what := range slices.Sorted(maps.Keys(things)) {
			m.put(l, at, "sculk_sensor")
			m.pass(5)
			e := m.summon(l, geom.Vec3{X: 0.5, Y: 1.5, Z: 0.5}, what)
			idle, began := true, 0
			for range 100 {
				m.pass(1)
				now, _ := l.Blocks.Get(at)
				rests := now == m.state("sculk_sensor")
				if idle && !rests {
					began++
				}
				idle = rests
			}
			if want := map[bool]int{true: 3}[things[what]]; began != want {
				m.t.Errorf("%s: active %d times, want %d", what, began, want)
			}
			m.ents.Erase(e, "PLUGIN")
			m.put(l, at, "air")
			m.pass(50) // the ticks that the last sensor has asked for
		}
	}})
}

// Stands count among the living: they crack the eggs of turtles and brittle ice. Things do not.
func TestStandsBreakWhatIsFragile(t *testing.T) {
	inManor(t, map[string]func(*manor){"all": func(m *manor) {
		l, eggs, ice := m.lands[0], "turtle_egg[eggs=4,hatch=0]", "brittle_ice[age=0]"
		if m.d.ID("minecraft:block", "minecraft:brittle_ice") == registry.None {
			ice = ""
		}
		for i, what := range []string{`{id:"minecraft:armor_stand"}`, `{id:"minecraft:item",Item:{id:"minecraft:stone",count:1}}`} {
			at := geom.BlockPos{X: int32(4 * i), Y: 1}
			m.put(l, at, eggs)
			m.summon(l, geom.Vec3{X: float64(at.X) + 0.5, Y: 1.5, Z: 0.5}, what)
			if at.Z = 4; ice != "" {
				m.put(l, at, ice)
				m.summon(l, geom.Vec3{X: float64(at.X) + 0.5, Y: 2, Z: 4.5}, what)
			}
		}
		m.pass(3000)
		for i, name := range []string{"stand", "item"} {
			for z, block := range map[int32]string{0: eggs, 4: ice} {
				if block == "" {
					continue
				}
				now, _ := l.Blocks.Get(geom.BlockPos{X: int32(4 * i), Y: 1, Z: z})
				if whole := now == m.state(block); whole != (name == "item") {
					m.t.Errorf("%s below a %s: whole %t", block, name, whole)
				}
			}
		}
	}})
}
