package blocks

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestGolems(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		p := s.player()
		p.stand(0.5, 1, -2.5, 0, 0)
		snowman := func() {
			s.fill(p3(0, 1, 0), p3(0, 2, 0), "snow_block")
			p.hold("carved_pumpkin", 1)
			p.click(p3(0, 2, 0), geom.Up)
		}
		s.crowd.refuses = true
		snowman()
		s.expect(p3(0, 3, 0), "carved_pumpkin")
		s.crowd.hatched, s.crowd.refuses = nil, false
		s.put(p3(0, 3, 0), "air")
		snowman()
		s.expect(p3(0, 3, 0), "air")
		s.expect(p3(0, 1, 0), "air")

		s.fill(p3(0, 1, 0), p3(0, 2, 0), "iron_block")
		s.raw(p3(1, 2, 0), "iron_block")
		s.put(p3(0, 3, 0), "carved_pumpkin")
		s.expect(p3(0, 3, 0), "carved_pumpkin")
		s.put(p3(0, 3, 0), "air")
		s.raw(p3(-1, 2, 0), "iron_block")
		s.put(p3(0, 3, 0), "carved_pumpkin")
		if n := len(s.crowd.built); n != 3*3 {
			t.Errorf("an iron golem is made of %d places", n)
		}
		s.expect(p3(0, 3, 0), "air")
		s.expect(p3(1, 2, 0), "air")
		if n := s.crowd.hatched; len(n) != 2 || n[0] != "minecraft:snow_golem" || n[1] != "minecraft:iron_golem" {
			t.Errorf("%v appear", n)
		}

		s.put(p3(0, 1, 0), "exposed_copper")
		s.put(p3(0, 2, 0), "carved_pumpkin[facing=west]")
		if d.ID("minecraft:block", "minecraft:exposed_copper_chest") != registry.None {
			s.expect(p3(0, 1, 0), "exposed_copper_chest[facing=west]")
			s.expect(p3(0, 2, 0), "air")
			if !slices.Contains(s.news.sounds, d.ID("minecraft:sound_event", "minecraft:entity.copper_golem.spawn")) {
				t.Error("nobody hears the copper golem")
			}
		} else {
			s.expect(p3(0, 2, 0), "carved_pumpkin")
		}
	})
}

// workshop builds bodies of golems around one place and then puts a head there.
type workshop struct {
	*scene
	head pos
}

func (w *workshop) body(name string, down, arm face) (parts []pos) {
	chest := block.Next(w.head, down)
	parts = []pos{chest}
	if name != "copper_block" {
		parts = append(parts, block.Far(w.head, down, 2))
	}
	if name == "iron_block" {
		parts = append(parts, block.Next(chest, arm), block.Next(chest, block.Opposite(arm)))
	}
	for _, p := range parts {
		w.raw(p, name)
	}
	return parts
}

// crown returns what comes to life, and clears the place of the head.
func (w *workshop) crown(head string) key.Key {
	w.crowd.hatched = nil
	w.put(w.head, head)
	w.raw(w.head, "air")
	if len(w.crowd.hatched) != 1 {
		return ""
	}
	return w.crowd.hatched[0]
}

func (w *workshop) gone(parts []pos) bool {
	return !slices.ContainsFunc(parts, func(p pos) bool { return !w.l.air(p) })
}

// TestGolemsLie builds golems in every direction. Their places and which body comes first are those of the official servers.
func TestGolemsLie(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		w := &workshop{sceneOf(t, d, "minecraft:overworld"), p3(0, 20, 0)}
		coppers := d.ID("minecraft:block", "minecraft:copper_chest") != registry.None
		at := func(p pos) geom.Vec3 {
			return geom.Vec3{X: float64(p.X) + 0.5, Y: float64(p.Y) + 0.05, Z: float64(p.Z) + 0.5}
		}
		for down := geom.Down; down <= geom.East; down++ {
			parts := w.body("snow_block", down, 0)
			if got := w.crown("carved_pumpkin"); got != "minecraft:snow_golem" || !w.gone(parts) || w.crowd.cradle != at(block.Far(w.head, down, 2)) {
				t.Errorf("snow to side %d: %q appears at %v", down, got, w.crowd.cradle)
			}
			for arm := geom.Down; arm <= geom.East; arm++ {
				if block.AxisOf(arm) == block.AxisOf(down) {
					continue
				}
				parts := w.body("iron_block", down, arm)
				for _, near := range [...]pos{block.Next(w.head, arm), block.Next(parts[1], block.Opposite(arm))} {
					if w.raw(near, "short_grass"); w.crown("carved_pumpkin") != "" {
						t.Errorf("iron to side %d with arms to side %d has no room for its arms and comes to life", down, arm)
					}
					w.raw(near, "air")
				}
				if got := w.crown("carved_pumpkin"); got != "minecraft:iron_golem" || !w.gone(parts) || w.crowd.cradle != at(parts[1]) {
					t.Errorf("iron to side %d with arms to side %d: %q appears at %v", down, arm, got, w.crowd.cradle)
				}
			}
			if coppers {
				parts := w.body("copper_block", down, 0)
				if got := w.crown("carved_pumpkin[facing=east]"); got != "minecraft:copper_golem" || w.crowd.cradle != at(w.head) {
					t.Errorf("copper to side %d: %q appears at %v", down, got, w.crowd.cradle)
				}
				w.expect(parts[0], "copper_chest[facing=east]")
				w.raw(parts[0], "air")
			}
		}

		// With several bodies the head belongs to the first of them.
		type choice struct {
			name      string
			down, arm face
		}
		first := func(list ...choice) {
			t.Helper()
			var bodies [][]pos
			for _, c := range list {
				bodies = append(bodies, w.body(c.name, c.down, c.arm))
			}
			for i, c := range list {
				w.crown("carved_pumpkin")
				if c.name == "copper_block" {
					if w.l.b.is(w.l.get(bodies[i][0]), w.state("copper_block")) {
						t.Errorf("number %d of %v is not next", i, list)
					}
				} else if !w.gone(bodies[i]) {
					t.Errorf("number %d of %v is not next", i, list)
				}
			}
			for _, parts := range bodies {
				for _, p := range parts {
					w.raw(p, "air")
				}
			}
		}
		sides := [...]face{geom.South, geom.North, geom.East, geom.West, geom.Up, geom.Down}
		var snow, copper []choice
		for _, side := range sides {
			snow, copper = append(snow, choice{"snow_block", side, 0}), append(copper, choice{"copper_block", side, 0})
		}
		first(snow...)
		iron := func(arm face, sides ...face) (list []choice) {
			for _, side := range sides {
				list = append(list, choice{"iron_block", side, arm})
			}
			return list
		}
		first(iron(geom.East, geom.North, geom.South, geom.Up, geom.Down)...)
		first(iron(geom.Up, geom.West, geom.East, geom.South, geom.North)...)
		first(iron(geom.South, geom.East, geom.West, geom.Down, geom.Up)...)
		first(choice{"iron_block", geom.Down, geom.East}, choice{"iron_block", geom.Up, geom.South})
		first(choice{"iron_block", geom.West, geom.Up}, choice{"iron_block", geom.East, geom.South})
		first(choice{"snow_block", geom.South, 0}, choice{"iron_block", geom.Down, geom.East})
		if coppers {
			first(copper...)
			first(choice{"iron_block", geom.Down, geom.East}, choice{"copper_block", geom.South, 0})
		}
	})
}

// TestDispensersCrownGolems lets dispensers complete bodies of every posture. The chest of a copper golem always looks to the north then.
func TestDispensersCrownGolems(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		w := &workshop{sceneOf(t, d, "minecraft:overworld"), p3(0, 20, 0)}
		pumpkin := d.ID("minecraft:item", "minecraft:carved_pumpkin")
		if int(pumpkin) >= len(d.Dispense) || !slices.Contains(d.Dispense[pumpkin].Kinds, "spawn_golem_from_carved_pumpkin") {
			t.Skip("dispensers cannot do that")
		}
		coppers := d.ID("minecraft:block", "minecraft:copper_chest") != registry.None
		fire := func(at pos, way face) (left int32) {
			w.crowd.hatched = nil
			w.put(at, "dispenser[facing="+[...]string{"down", "up", "north", "south", "west", "east"}[way]+"]")
			w.stock(at, 0, "carved_pumpkin", 1)
			power := block.Next(at, block.Opposite(way))
			w.put(power, "redstone_block")
			w.run(5)
			left = w.count(at)
			w.put(power, "air")
			w.put(at, "air")
			return left
		}
		for way := geom.Down; way <= geom.East; way++ {
			at := block.Next(w.head, block.Opposite(way))
			if fire(at, way); w.crowd.hatched != nil || !w.l.air(w.head) {
				t.Errorf("a dispenser to side %d makes %v out of nothing", way, w.crowd.hatched)
			}
			for down := geom.Down; down <= geom.East; down++ {
				if down == block.Opposite(way) {
					continue
				}
				for name, want := range map[string]key.Key{"snow_block": "minecraft:snow_golem", "iron_block": "minecraft:iron_golem", "copper_block": "minecraft:copper_golem"} {
					if name == "copper_block" && !coppers {
						continue
					}
					arm := (down + 2) % 6
					parts := w.body(name, down, arm)
					if name == "iron_block" && (block.Next(w.head, arm) == at || block.Next(w.head, block.Opposite(arm)) == at) {
						want = "" // it needs that place for itself
					}
					left := fire(at, way)
					if got := w.crowd.hatched; want == "" && got != nil || want != "" && (len(got) != 1 || got[0] != want || left != 0) {
						t.Errorf("%s to side %d and a dispenser to side %d: %v, not %q, and %d left", name, down, way, got, want, left)
					}
					if name == "copper_block" {
						w.expect(parts[0], "copper_chest[facing=north]")
					}
					for _, p := range append(parts, w.head) {
						w.raw(p, "air")
					}
				}
			}
		}
	})
}

// TestHeadsOfGolems has what is a new head and what is not.
func TestHeadsOfGolems(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:jack_o_lantern") == registry.None {
			t.Skip("no lanterns")
		}
		s := sceneOf(t, d, "minecraft:overworld")
		at := p3(0, 20, 0)
		s.put(at, "carved_pumpkin")
		s.raw(p3(0, 19, 0), "snow_block")
		s.raw(p3(0, 18, 0), "snow_block")
		s.put(at, "carved_pumpkin[facing=east]")
		s.expect(at, "carved_pumpkin[facing=east]")
		s.put(at, "jack_o_lantern")
		s.expect(at, "air")
	})
}

func TestChestsOfCopperGolems(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:copper_chest") == registry.None {
			t.Skip("no copper chests")
		}
		w := &workshop{sceneOf(t, d, "minecraft:overworld"), p3(0, 20, 0)}
		chest, beside := p3(0, 19, 0), p3(1, 19, 0)
		wax := "" // is lost in old versions
		if d.ID("minecraft:entity_type", "minecraft:sulfur_cube") != registry.None {
			wax = "waxed_"
		}
		for body, want := range map[string]string{
			"exposed_copper": "exposed_copper_chest", "oxidized_copper": "oxidized_copper_chest", "waxed_copper_block": wax + "copper_chest", "waxed_weathered_copper": wax + "weathered_copper_chest",
		} {
			w.raw(chest, body)
			if copper, ok := w.l.b.CopperOf(w.l.Level, w.head); !ok || copper != w.state(body) {
				t.Errorf("a head would wake %v, want %s", copper, body)
			}
			w.crown("carved_pumpkin")
			w.expect(chest, want+"[facing=north,type=single]")
		}
		if w.raw(chest, "cut_copper"); w.crown("carved_pumpkin") != "" {
			t.Error("cut copper comes to life")
		}
		if _, ok := w.l.b.CopperOf(w.l.Level, w.head); ok {
			t.Error("a head would wake cut copper")
		}

		// A chest that finds a neighbour looks like the newer half, and both keep what is in them.
		for _, c := range [...]struct{ body, near, want string }{
			{"copper_block", "copper_chest[facing=north]", "copper_chest"}, {"oxidized_copper", "copper_chest[facing=north]", "copper_chest"},
			{"copper_block", "oxidized_copper_chest[facing=north]", "copper_chest"}, {"weathered_copper", "waxed_exposed_copper_chest[facing=north]", "exposed_copper_chest"},
			{"waxed_weathered_copper", "waxed_oxidized_copper_chest[facing=north]", wax + "weathered_copper_chest"},
			{"copper_block", "copper_chest[facing=south]", ""},
		} {
			w.put(beside, c.near)
			w.l.storageAt(beside).Inventory.Set(4, w.item("diamond", 5))
			w.raw(chest, c.body)
			w.crown("carved_pumpkin[facing=north]")
			if c.want == "" {
				w.expect(chest, "copper_chest[facing=north,type=single]")
				w.expect(beside, c.near)
			} else {
				w.expect(chest, c.want+"[facing=north,type=left]")
				w.expect(beside, c.want+"[facing=north,type=right]")
			}
			if there := w.l.storageAt(beside).Inventory.Get(4); there != w.item("diamond", 5) {
				t.Errorf("%v: the neighbour holds %v", c, there)
			}
			w.put(chest, "air")
			w.put(beside, "air")
		}
	})
}
