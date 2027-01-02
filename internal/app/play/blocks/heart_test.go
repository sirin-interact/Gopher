package blocks

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// creaks is what a crowd knows of creakings.
type creaks struct {
	alone, ignored, crowded, strays bool // no player is near, or none who counts, there is no room for one, it has gone too far
	fell, broke                     int
	by                              *entity.Entity
}

func (c *crowd) CreakingAt(*tick.Level, geom.BlockPos) *entity.Entity {
	if c.creaks.crowded {
		return nil
	}
	return c.add("creaking", geom.Vec3{X: 4.5, Y: 1, Z: 0.5})
}
func (c *crowd) CreakingHolds(_ *entity.Entity, _ geom.BlockPos, night bool) bool {
	return night && !c.creaks.strays
}
func (c *crowd) CreakingFalls(e *entity.Entity) {
	c.creaks.fell++
	c.store.Remove(e.ID, entity.Discarded)
}
func (c *crowd) CreakingBreaks(_, by *entity.Entity) {
	c.creaks.broke++
	c.creaks.by = by
}

// heartNews keeps the sounds and particles of hearts.
type heartNews struct {
	Audience
	sounds []out.Sound
	sap    map[int32]int
	dim    int // those that one does not see from far away
}

func (n *heartNews) Nearby(l *tick.Level, at geom.Vec3, far float64, except entity.ID, m out.Message) {
	switch m := m.(type) {
	case *out.Sound:
		n.sounds = append(n.sounds, *m)
	case *out.Particles:
		if way, ok := m.Options.(*nbt.Compound); ok {
			color, _ := way.Int32("color")
			n.sap[color] += int(m.Count)
			n.dim += switched(far < heartShows || !m.Force || !m.Always)
		}
	}
	n.Audience.Nearby(l, at, far, except, m)
}

// heartScenes runs a test by night with each version that has hearts.
func heartScenes(t *testing.T, f func(t *testing.T, s *scene, n *heartNews)) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:creaking_heart") == registry.None {
			t.Skip("no hearts")
		}
		n := &heartNews{sap: map[int32]int{}}
		s := sceneOf(t, d, "minecraft:overworld", func(e *Env) { n.Audience, e.Audience = e.Audience, n })
		s.rules["minecraft:spawn_mobs"], s.rules["minecraft:spawn_monsters"] = 1, 1
		s.sky.time = 18000
		f(t, s, n)
	})
}

func (s *scene) heart(at pos) *heart {
	s.fill(p3(at.X, at.Y-2, at.Z), p3(at.X, at.Y+2, at.Z), "pale_oak_log")
	s.put(at, "creaking_heart")
	return s.l.dataAt(at).(*heart)
}

func (s *scene) creakings() int {
	return len(slices.Collect(s.crowd.store.All()))
}

func TestHeartWakes(t *testing.T) {
	heartScenes(t, func(t *testing.T, s *scene, _ *heartNews) {
		s.crowd.creaks.crowded = true
		at := p3(0, 5, 0)
		for _, c := range []struct {
			above, below string
			time         int64
			want         string
		}{
			{"pale_oak_log", "stripped_pale_oak_wood", 18000, awake}, {"pale_oak_log", "pale_oak_log", 12599, dormant}, {"pale_oak_log", "pale_oak_log", 12600, awake},
			{"pale_oak_log", "pale_oak_log", 23400, awake}, {"pale_oak_log", "pale_oak_log", 23401, dormant},
			{"pale_oak_log[axis=x]", "pale_oak_log", 18000, uprooted}, {"pale_oak_log", "oak_log", 18000, uprooted}, {"pale_oak_log", "air", 18000, uprooted},
		} {
			s.sky.time = c.time
			s.put(at, "air")
			s.put(p3(0, 6, 0), c.above)
			s.put(p3(0, 4, 0), c.below)
			s.put(at, "creaking_heart")
			s.expect(at, "creaking_heart[creaking_heart_state=uprooted]")
			s.run(1)
			s.expect(at, "creaking_heart[creaking_heart_state="+c.want+"]")
		}
		s.put(p3(0, 4, 0), "pale_oak_log")
		s.run(1)
		s.expect(at, "creaking_heart[creaking_heart_state=awake]")
		s.run(3) // it has just looked
		s.put(p3(0, 4, 0), "air")
		s.run(1)
		s.expect(at, "creaking_heart[creaking_heart_state=awake]")
		s.run(30)
		s.expect(at, "creaking_heart[creaking_heart_state=uprooted]")
	})
}

func TestHeartNeedsASun(t *testing.T) {
	heartScenes(t, func(t *testing.T, s *scene, _ *heartNews) {
		for i, name := range s.b.data.Reg["minecraft:dimension_type"].Keys {
			s.l.Dim.Type = registry.ID(i)
			if want := name == "minecraft:overworld" || name == "minecraft:overworld_caves"; s.l.creaks(p3(0, 5, 0)) != want {
				t.Errorf("awake in %s: %t", name, !want)
			}
		}
	})
}

func TestHeartCalls(t *testing.T) {
	heartScenes(t, func(t *testing.T, s *scene, n *heartNews) {
		at := p3(0, 5, 0)
		d := s.heart(at)
		s.run(1)
		if s.creakings() != 0 {
			t.Error("a creaking comes at once")
		}
		s.run(1)
		if s.creakings() != 1 || d.creaking == (entity.UUID{}) || len(n.sounds) != 1 {
			t.Fatalf("%d creakings, %d sounds", s.creakings(), len(n.sounds))
		}
		s.run(100)
		if s.creakings() != 1 {
			t.Errorf("%d creakings", s.creakings())
		}
		gone := func() {
			for e := range s.crowd.store.All() {
				s.crowd.store.Remove(e.ID, entity.Discarded)
			}
		}
		for _, c := range []struct {
			what string
			has  func(yes int32)
		}{
			{"danger", func(yes int32) { s.rules["peaceful"] = 1 - yes }}, {"mobs", func(yes int32) { s.rules["minecraft:spawn_mobs"] = yes }}, {"monsters", func(yes int32) { s.rules["minecraft:spawn_monsters"] = yes }},
			{"players", func(yes int32) { s.crowd.creaks.alone = yes == 0 }}, {"players who count", func(yes int32) { s.crowd.creaks.ignored = yes == 0 }}, {"night", func(yes int32) { s.sky.time = 6000 + int64(yes)*12000 }},
		} {
			gone()
			c.has(0)
			s.run(29)
			if d.creaking == (entity.UUID{}) {
				t.Error("the heart forgets its creaking too early")
			}
			if s.run(100); s.creakings() != 0 || d.creaking != (entity.UUID{}) {
				t.Errorf("a creaking without %s", c.what)
			}
			c.has(1)
			if s.run(heartEvery + heartLag); s.creakings() != 1 {
				t.Errorf("no creaking with %s", c.what)
			}
		}
		looks := map[int]bool{}
		for range 60 {
			gone()
			s.run(heartForgets)
			d.wait = 0
			s.run(1) // it looks and has another one
			gone()
			d.creaking = entity.UUID{}
			looks[s.until(40, "another creaking", func() bool { return s.creakings() == 1 })] = true
		}
		if len(looks) != heartLag || !looks[22] || !looks[26] {
			t.Errorf("ticks between two looks: %v", looks)
		}
	})
}

func TestHeartLetsGo(t *testing.T) {
	heartScenes(t, func(t *testing.T, s *scene, _ *heartNews) {
		at := p3(0, 5, 0)
		d := s.heart(at)
		s.run(2)
		s.put(p3(0, 4, 0), "air")
		s.run(60)
		s.expect(at, "creaking_heart[creaking_heart_state=awake]") // as long as it has one
		s.sky.time = 1000
		s.run(27)
		s.expect(at, "creaking_heart[creaking_heart_state=uprooted]")
		if s.crowd.creaks.fell != 1 || d.creaking != (entity.UUID{}) {
			t.Errorf("%d fall apart by day", s.crowd.creaks.fell)
		}
		s.put(p3(0, 4, 0), "pale_oak_log")
		s.sky.time = 18000
		s.run(30)
		s.crowd.creaks.strays = true
		if s.run(27); s.crowd.creaks.fell < 2 {
			t.Error("one that is too far away stays")
		}
	})
}

func TestHeartSignals(t *testing.T) {
	heartScenes(t, func(t *testing.T, s *scene, _ *heartNews) {
		at := p3(0, 1, 0)
		d := s.heart(at)
		s.put(p3(2, 0, 0), "stone")
		s.put(p3(1, 0, 0), "stone")
		s.put(p3(1, 1, 0), "comparator[facing=west]")
		s.run(2)
		e := s.l.Ents.ByUUID(d.creaking)
		for x, want := range map[float64]int{0.5: 15, 2.6: 15, 2.7: 14, 10.5: 11, 32.4: 1, 32.5: 0, 40: 0} {
			e.Body.Pos = geom.Vec3{X: x, Y: 1, Z: 0.5}
			if s.run(4); s.l.comparatorOutput(p3(1, 1, 0)) != want {
				t.Errorf("%d at %v, want %d", s.l.comparatorOutput(p3(1, 1, 0)), x, want)
			}
		}
		e.Body.Pos.X = 2
		s.run(4)
		s.crowd.store.Remove(e.ID, entity.Discarded)
		if s.run(4); s.l.comparatorOutput(p3(1, 1, 0)) != 0 {
			t.Errorf("%d without a creaking", s.l.comparatorOutput(p3(1, 1, 0)))
		}
	})
}

func TestHeartAches(t *testing.T) {
	heartScenes(t, func(t *testing.T, s *scene, n *heartNews) {
		at := p3(10, 5, 5)
		d := s.heart(at)
		s.run(2)
		e := s.l.Ents.ByUUID(d.creaking)
		e.Body.Pos, e.Body.Size = geom.Vec3{X: 0.5, Y: 3, Z: 0.5}, entity.Size{Width: 0.9, Height: 2.7}
		n.sounds = nil
		s.b.Bleed(s.l.Level, at, e)
		if n.sap[sapOfCreaking] != heartSap {
			t.Errorf("%d particles at once", n.sap[sapOfCreaking])
		}
		clumps := len(n.sounds)
		if clumps != 2 && clumps != 3 {
			t.Errorf("%d clumps", clumps)
		}
		n.sounds = nil
		s.b.Bleed(s.l.Level, at, e)
		s.run(120)
		if n.sap[sapOfCreaking] != heartSap+heartWeeps || n.sap[sapOfHeart] != heartWeeps {
			t.Errorf("particles: %v", n.sap)
		}
		if n.dim > 0 {
			t.Errorf("%d particles are not seen from far away", n.dim)
		}
		var got []string
		for i, m := range n.sounds {
			if want := 1 - 0.05*float32(i); m.Pitch != 1 || m.Volume-want > 1e-6 || want-m.Volume > 1e-6 {
				t.Errorf("sound %d: volume %v, pitch %v", i, m.Volume, m.Pitch)
			}
			got = append(got, fmt.Sprint(block.At(m.At)))
		}
		// as on the official server, moved to here
		want := []string{"{2 4 1}", "{3 4 1}", "{4 4 2}", "{4 4 2}", "{5 4 3}", "{6 5 3}", "{7 5 3}", "{8 5 4}", "{8 5 4}", "{9 5 5}"}
		if !slices.Equal(got, want) {
			t.Errorf("sounds at %v", got)
		}
		clumps = s.clumps()
		other := s.crowd.add("creaking", geom.Vec3{})
		s.b.Bleed(s.l.Level, at, other)
		if s.clumps() != clumps || !s.b.Beats(s.l.Level, at, e) || s.b.Beats(s.l.Level, at, other) {
			t.Error("a heart feels what happens to the creaking of another one")
		}
	})
}

// clumps counts the sides with resin.
func (s *scene) clumps() (n int) {
	for x := int32(-3); x < 14; x++ {
		for y := int32(0); y < 12; y++ {
			for z := int32(-3); z < 10; z++ {
				st := s.l.get(p3(x, y, z))
				if s.b.data.BlockOf(st).Key == resinClump {
					for side := geom.Down; side <= geom.East; side++ {
						n += switched(s.b.table.Is(st, block.SideProperty(side)))
					}
				}
			}
		}
	}
	return n
}

func switched(on bool) int {
	if on {
		return 1
	}
	return 0
}

// crier is a listener that counts what it hears.
type crier struct {
	Quiet
	asked, noises int
}

func (c *crier) Becoming(Place, state, Reason, pos) bool {
	c.asked++
	return true
}

func (c *crier) Noising(*tick.Level, registry.ID, geom.Vec3, being, *int32) bool {
	c.noises++
	return true
}

func TestHeartsTakeOrders(t *testing.T) {
	heartScenes(t, func(t *testing.T, s *scene, n *heartNews) {
		at := p3(0, 5, 0)
		d := s.heart(at)
		asks := func(what string) any {
			t.Helper()
			answer, ok := s.b.Order(s.l.Level, at, what, nil)
			if !ok {
				t.Errorf("a heart knows nothing of %q", what)
			}
			return answer
		}
		s.crowd.creaks.crowded = true
		if got := asks("creaking"); got != nil || s.creakings() != 0 {
			t.Errorf("without room: %v", got)
		}
		s.crowd.creaks.crowded = false
		id, _ := asks("creaking").(int32)
		e := s.l.Ents.ByID(entity.ID(id))
		if e == nil || d.creaking != e.UUID || len(n.sounds) != 1 {
			t.Fatalf("number %d came, the heart knows %v, with %d sounds", id, d.creaking, len(n.sounds))
		}
		id, _ = asks("creaking").(int32) // measured on Paper: it takes the new one, and the old one falls apart
		if again := s.l.Ents.ByID(entity.ID(id)); again == nil || again == e || d.creaking != again.UUID || s.b.Beats(s.l.Level, at, e) {
			t.Errorf("number %d came, the heart knows %v", id, d.creaking)
		}

		x := &crier{}
		s.b.env.Listener, s.b.hot = x, Noises
		clumps := func() (n int) {
			for x := int32(-4); x <= 4; x++ {
				for y := int32(0); y <= 10; y++ {
					for z := int32(-4); z <= 4; z++ {
						n += switched(s.name(p3(x, y, z)) == "resin_clump")
					}
				}
			}
			return n
		}
		got, _ := asks("resin").([]int32)
		if len(got) != 3 || clumps() != 1 || s.name(p3(got[0], got[1], got[2])) != "resin_clump" {
			t.Errorf("%d clumps, one should be at %v", clumps(), got)
		}
		if x.asked != 0 || x.noises != 0 { // measured on Paper
			t.Errorf("plugins are asked %d times and hear %d noises", x.asked, x.noises)
		}
		if _, ok := s.b.Order(s.l.Level, p3(0, 6, 0), "resin", nil); ok {
			t.Error("a log is a heart")
		}
	})
}

func TestHeartResin(t *testing.T) {
	heartScenes(t, func(t *testing.T, s *scene, _ *heartNews) {
		at := p3(5, 5, 5)
		s.heart(at)
		s.run(2)
		for range 40 {
			s.l.resin(at)
		}
		if n := s.clumps(); n != 4*4+2 {
			t.Errorf("%d clumps around two logs above and two below", n)
		}
		s.fill(p3(2, 2, 2), p3(8, 8, 8), "stone")
		s.heart(at)
		for i, there := range []struct {
			block string
			want  string
		}{
			{"air", "resin_clump[west=true]"}, {"water", "resin_clump[west=true,waterlogged=true]"}, {"water[level=3]", "resin_clump[west=true,waterlogged=false]"},
			{"resin_clump[down=true]", "resin_clump[west=true,down=true]"}, {"short_grass", "short_grass"}, {"lava", "lava"}, {"stone", "stone"},
		} {
			s.put(p3(6, 6, 5), there.block)
			s.l.resin(at)
			if s.expect(p3(6, 6, 5), there.want); t.Failed() {
				t.Fatalf("case %d", i)
			}
		}
		// a branch: the third log is too far away
		s.fill(p3(6, 6, 5), p3(9, 6, 5), "pale_oak_log[axis=x]")
		s.put(p3(8, 7, 5), "air")
		s.l.resin(at)
		s.expect(p3(8, 7, 5), "air")
		s.put(p3(6, 7, 5), "air")
		s.l.resin(at)
		s.expect(p3(6, 7, 5), "resin_clump[down=true]")
		s.sky.time = 1000
		s.put(p3(6, 7, 5), "air")
		s.run(30)
		e := s.crowd.add("creaking", geom.Vec3{})
		s.l.dataAt(at).(*heart).creaking = e.UUID
		s.b.Bleed(s.l.Level, at, e)
		s.expect(p3(6, 7, 5), "air")
	})
}

func TestHeartBreaks(t *testing.T) {
	heartScenes(t, func(t *testing.T, s *scene, _ *heartNews) {
		at, p := p3(2, 1, 0), s.player()
		s.heart(at)
		s.run(2)
		s.b.breakBy(p, at)
		if s.expect(at, "air"); s.crowd.creaks.broke != 1 || s.crowd.creaks.by != p.body {
			t.Errorf("%d fall apart, by %v", s.crowd.creaks.broke, s.crowd.creaks.by)
		}
		if s.crowd.points != 0 {
			t.Errorf("%d points for a heart that somebody has made", s.crowd.points)
		}
		s.put(at, "creaking_heart[natural=true]")
		if s.b.breakBy(p, at); s.crowd.points < 20 || s.crowd.points > 24 {
			t.Errorf("%d points for one that has grown", s.crowd.points)
		}
		s.heart(at)
		s.run(2)
		s.l.explode(&explosion{at: geom.Vec3{X: 3.5, Y: 1.5, Z: 0.5}, power: 4, by: p.body})
		if s.expect(at, "air"); s.crowd.creaks.broke != 2 {
			t.Errorf("%d fall apart after an explosion", s.crowd.creaks.broke)
		}
	})
}

func TestHeartForgetsWhatWasSaved(t *testing.T) {
	heartScenes(t, func(t *testing.T, s *scene, _ *heartNews) {
		s.crowd.creaks.crowded = true
		at := p3(0, 5, 0)
		s.heart(at)
		s.b.SetEntityData(s.l.Level, at, nbt.NewCompound().Put("creaking", []int32{1, 2, 3, 4}).Put("more", "x"))
		chunk := s.l.world.Column(at.Chunk())
		s.run(29)
		if saved := s.b.EntityData(s.l.Level, at); !saved.Has("creaking") {
			t.Error("the heart forgets its creaking too early")
		}
		chunk.Dirty = false
		s.run(1)
		if saved := s.b.EntityData(s.l.Level, at); saved.Has("creaking") || !saved.Has("more") || !chunk.Dirty {
			t.Errorf("it saves %s, and its chunk is to be saved: %t", nbt.Format(saved), chunk.Dirty)
		}
		s.run(heartEvery + heartLag)
		s.crowd.creaks.crowded, chunk.Dirty = false, false
		s.until(heartEvery+heartLag, "a creaking", func() bool { return s.creakings() == 1 })
		if saved := s.b.EntityData(s.l.Level, at); !saved.Has("creaking") || !chunk.Dirty {
			t.Errorf("it saves %s with a new creaking, and its chunk is to be saved: %t", nbt.Format(saved), chunk.Dirty)
		}
	})
}

func TestHeartIsSaved(t *testing.T) {
	heartScenes(t, func(t *testing.T, s *scene, _ *heartNews) {
		at := p3(0, 5, 0)
		d := s.heart(at)
		saved := nbt.NewCompound()
		if d.Save(saved); saved.Has("creaking") {
			t.Error("a creaking is saved that is not there")
		}
		s.run(2)
		if got := nbt.Format(d.ClientData()); got != "{}" {
			t.Errorf("clients are told %s", got)
		}
		d.Save(saved)
		v, _ := saved.Get("creaking")
		if id, ok := v.([]int32); !ok || len(id) != 4 {
			t.Fatalf("creaking: %v", v)
		}
		if again := readHeart(s.b, saved).(*heart); again.creaking != d.creaking {
			t.Error("a heart comes back with another creaking")
		}
		// one that has grown with the terrain has never had any
		for what, c := range map[string]*nbt.Compound{"no data": nil, "nothing": nbt.NewCompound(), "nonsense": nbt.NewCompound().Put("creaking", "x")} {
			if again := readHeart(s.b, c).(*heart); again.creaking != (entity.UUID{}) {
				t.Errorf("a heart with %s comes back with a creaking", what)
			}
		}
	})
}
