package bind

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Plugins hear when hooks and sensors give power and when they stop, and may say how much. A hook with anything but full power is off, and
// asks once more when it looks at its string again. A sensor that must go on stays active.
func TestPluginsHearOfHooksAndSensors(t *testing.T) {
	const free, rises = -1, 15
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct {
			block        string
			to           [2]int // what plugins want instead of a rising and a falling power, or free
			heard        []string
			during, last string // the block while somebody has just been there, and long after
		}{
			{"tripwire_hook", [2]int{free, free}, []string{"3 0->15", "1 0->15", "3 15->0", "1 15->0"}, "tripwire_hook[attached=true,powered=true,facing=east]", "tripwire_hook[attached=true,facing=east]"},
			{"tripwire_hook", [2]int{5, free}, []string{"3 0->15", "1 0->15", "3 0->15", "1 0->15"}, "tripwire_hook[attached=true,facing=east]", "tripwire_hook[attached=true,facing=east]"},
			{"tripwire_hook", [2]int{free, rises}, []string{"3 0->15", "1 0->15", "3 15->0", "1 15->0", "3 15->0", "1 15->0"}, "tripwire_hook[attached=true,powered=true,facing=east]", "tripwire_hook[attached=true,powered=true,facing=east]"},
			{"sculk_sensor", [2]int{free, free}, []string{"1 0->15", "1 15->0"}, "sculk_sensor[sculk_sensor_phase=active,power=15]", "sculk_sensor"},
			{"sculk_sensor", [2]int{5, free}, []string{"1 0->15", "1 5->0"}, "sculk_sensor[sculk_sensor_phase=active,power=5]", "sculk_sensor"},
			{"sculk_sensor", [2]int{0, free}, []string{"1 0->15"}, "sculk_sensor", "sculk_sensor"},
			{"sculk_sensor", [2]int{free, 7}, []string{"1 0->15", "1 15->0"}, "sculk_sensor[sculk_sensor_phase=active,power=15]", "sculk_sensor[sculk_sensor_phase=active,power=7]"},
		} {
			if d.ID("minecraft:block", key.MC(c.block)) == registry.None {
				continue
			}
			g := newGame(t, d)
			for x := range int32(5) {
				g.put(geom.BlockPos{X: x, Y: 0, Z: 2}, "stone")
			}
			at := geom.BlockPos{X: 1, Y: 1, Z: 2}
			if c.block == "tripwire_hook" {
				g.put(geom.BlockPos{X: 0, Y: 1, Z: 2}, "stone")
				g.put(geom.BlockPos{X: 4, Y: 1, Z: 2}, "stone")
				g.put(at, "tripwire_hook[facing=east]")
				g.put(geom.BlockPos{X: 3, Y: 1, Z: 2}, "tripwire_hook[facing=west]")
				g.put(geom.BlockPos{X: 2, Y: 1, Z: 2}, "tripwire")
				for range 12 {
					g.tick()
				}
			} else {
				g.put(at, c.block)
			}
			var heard []string
			g.bus.On(event.KindBlockRedstone, func(e event.Event) {
				x := e.(*event.BlockRedstone)
				heard = append(heard, fmt.Sprintf("%d %d->%d", x.Block.X, x.Old, x.Now))
				if to := c.to[map[bool]int{true: 1}[x.Now == 0]]; to != free {
					x.Now = uint8(to)
				}
			})
			g.tick() // in which the blocks learn who listens
			cow := g.ents.Spawn(g.level, d.ID("minecraft:entity_type", "minecraft:cow"), geom.Vec3{X: 2.5, Y: 1, Z: 2.5}, "COMMAND")
			if c.block == "sculk_sensor" {
				cow.Body.Pos = geom.Vec3{X: 1.5, Y: 1.5, Z: 2.5}
				g.blocks.Step(g.level, at, cow)
			} else {
				within(g, at, cow)
			}
			g.ents.Dismiss(cow)
			for range 3 {
				g.tick()
			}
			if now, _ := g.world.Get(at); now != g.state(c.during) {
				t.Errorf("%s with %v: %s while somebody is there, want %s", c.block, c.to, d.AppendState(nil, now), c.during)
			}
			for range 50 {
				g.tick()
			}
			if now, _ := g.world.Get(at); now != g.state(c.last) {
				t.Errorf("%s with %v: %s in the end, want %s", c.block, c.to, d.AppendState(nil, now), c.last)
			}
			if !slices.Equal(heard, c.heard) {
				t.Errorf("%s with %v: plugins hear of %v, want %v", c.block, c.to, heard, c.heard)
			}
		}
	})
}

// A hook that may not turn stays tied or loose as it is, and plugins hear of one that is broken, too. Paper 1.21.11 and 26.4.1 say so.
func TestPluginsKeepHooksAsTheyAre(t *testing.T) {
	const (
		nobody        = -1
		loose1, live1 = "tripwire_hook[facing=east]", "tripwire_hook[attached=true,powered=true,facing=east]"
		loose3, live3 = "tripwire_hook[facing=west]", "tripwire_hook[attached=true,powered=true,facing=west]"
		pressed       = "tripwire[powered=true]"
	)
	off, on := []string{"3 15->0", "1 15->0"}, []string{"3 0->15", "1 0->15"}
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:tripwire_hook") == registry.None {
			t.Skip("no hooks")
		}
		for _, c := range []struct {
			was           string // between the hooks
			x             int32
			becomes       string
			kept          int32 // the hook that a plugin does not let turn
			heard         []string
			first, second string // hooks in the end
		}{
			{pressed, 1, "air", nobody, off, "air", loose3},
			{pressed, 1, "air", 3, off, "air", live3},
			{pressed, 2, "air", nobody, off, loose1, loose3},
			{pressed, 2, "air", 1, off, live1, loose3},
			{"air", 2, pressed, nobody, on, live1, live3},
			{"air", 2, pressed, 1, on, loose1, live3},
		} {
			g := newGame(t, d)
			place := func(x int32) geom.BlockPos { return geom.BlockPos{X: x, Y: 1, Z: 2} }
			for x := range int32(5) {
				g.put(geom.BlockPos{X: x, Y: 0, Z: 2}, "stone")
			}
			for _, x := range [...]int32{0, 4, 1, 3, 2} { // what the hooks hang on comes first
				g.put(place(x), [...]string{"stone", loose1, c.was, loose3, "stone"}[x])
			}
			var heard []string
			g.bus.On(event.KindBlockRedstone, func(e event.Event) {
				x := e.(*event.BlockRedstone)
				if heard = append(heard, fmt.Sprintf("%d %d->%d", x.Block.X, x.Old, x.Now)); x.Block.X == c.kept {
					x.Now = x.Old
				}
			})
			g.tick() // in which the blocks learn who listens
			g.put(place(c.x), c.becomes)
			for range 5 {
				g.tick()
			}
			if c.becomes == "air" {
				for range 10 { // until the hooks look again
					g.tick()
				}
			}
			want := c.heard
			if d.Version.Protocol >= 775 && c.x == 1 && c.kept == nobody {
				want = want[:1] // the broken one is no longer asked about
			}
			if !slices.Equal(heard, want) {
				t.Errorf("%+v: plugins hear of %v, want %v", c, heard, want)
			}
			if now, _ := g.world.Get(place(2)); c.x == 1 && strings.Contains(string(d.AppendState(nil, now)), "attached=true") != (len(want) == 1) {
				t.Errorf("%+v: the string is %s", c, d.AppendState(nil, now))
			}
			for x, want := range map[int32]string{1: c.first, 3: c.second} {
				if now, _ := g.world.Get(place(x)); now != g.state(want) {
					t.Errorf("%+v: the hook at %d is %s", c, x, d.AppendState(nil, now))
				}
			}
		}
	})
}

// A second cow on a weighted plate is news for plugins only since 26.1.
func TestPluginsHearOfWeights(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:light_weighted_pressure_plate") == registry.None {
			t.Skip("no weighted plates")
		}
		g := newGame(t, d)
		at := geom.BlockPos{X: 1, Y: 1, Z: 2}
		g.put(at, "light_weighted_pressure_plate")
		var heard []string
		g.bus.On(event.KindBlockRedstone, func(e event.Event) {
			x := e.(*event.BlockRedstone)
			heard = append(heard, fmt.Sprintf("%d->%d", x.Old, x.Now))
		})
		g.tick()
		for range 2 {
			cow := g.ents.Spawn(g.level, d.ID("minecraft:entity_type", "minecraft:cow"), geom.Vec3{X: 1.5, Y: 1, Z: 2.5}, "COMMAND")
			within(g, at, cow)
			for range 15 {
				g.tick()
			}
		}
		want := []string{"0->1"}
		if d.Version.Protocol >= 775 {
			want = append(want, "1->2")
		}
		if now, _ := g.world.Get(at); !slices.Equal(heard, want) || now != g.state("light_weighted_pressure_plate[power=2]") {
			t.Errorf("plugins hear of %v, want %v, and it is %s", heard, want, d.AppendState(nil, now))
		}
	})
}

// Ice that breaks is no change by the one who stands on it. It asks for itself and for all that is beside it, as Paper 26.4.1 does.
func TestPluginsHearOfIceThatBreaks(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:brittle_ice") == registry.None {
			t.Skip("no brittle ice")
		}
		at := geom.BlockPos{X: 2, Y: 1, Z: 2}
		const north, south, west, east = "2,1", "2,3", "1,2", "3,2"
		for _, kept := range []string{"", "2,2", north} {
			g := newGame(t, d)
			g.rules["minecraft:mob_griefing"] = 1
			for x := range int32(5) {
				for z := range int32(5) {
					g.put(geom.BlockPos{X: x, Y: 1, Z: z}, "brittle_ice[age=3]")
				}
			}
			g.put(geom.BlockPos{X: 3, Y: 1, Z: 2}, "brittle_ice[age=1]")
			var heard []string
			g.bus.On(event.KindEntityChangeBlock, func(event.Event) { heard = append(heard, "change") })
			g.bus.On(event.KindBlockFade, func(e event.Event) {
				x := e.(*event.BlockFade)
				where := fmt.Sprintf("%d,%d", x.Block.X, x.Block.Z)
				heard, x.Cancelled = append(heard, where), where == kept
			})
			g.tick()
			cow := g.ents.Spawn(g.level, d.ID("minecraft:entity_type", "minecraft:cow"), geom.Vec3{X: 2.5, Y: 2, Z: 2.5}, "COMMAND")
			cow.Body.OnGround = true
			g.blocks.Step(g.level, at, cow)
			if want := []string{"2,2", north, south, west, east}; !slices.Equal(heard, want) {
				t.Errorf("without %q: plugins hear of %v, want %v", kept, heard, want)
			}
			for x := range int32(5) {
				for z := range int32(5) {
					where, want := fmt.Sprintf("%d,%d", x, z), "brittle_ice[age=3]"
					switch {
					case where == east:
						want = "brittle_ice[age=2]"
					case where != kept && slices.Contains([]string{"2,2", north, south, west}, where):
						want = "air"
					}
					if now, _ := g.world.Get(geom.BlockPos{X: x, Y: 1, Z: z}); now != g.state(want) {
						t.Errorf("without %q: %s at %s, want %s", kept, d.AppendState(nil, now), where, want)
					}
				}
			}
		}
	})
}
