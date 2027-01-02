package blocks

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/block/blocktest"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func sculkScene(t *testing.T, d *registry.Data) *scene {
	if _, err := d.ParseState("sculk_sensor"); err != nil || len(d.GameEvents) == 0 {
		t.Skip("no sculk")
	}
	s := sceneOf(t, d, "minecraft:overworld").floor()
	s.rules["minecraft:spawn_wardens"] = 1
	return s
}

func (s *scene) hears(what noise.Event, at pos, by being, on string) {
	st := state(0)
	if on != "" {
		st = s.state(on)
	}
	s.b.Noise(s.l.Level, what, block.Middle(at), by, st)
}

func (s *scene) power(p pos) int { return s.b.table.Get(s.l.get(p), block.Power) }

func TestSensorsHear(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sculkScene(t, d)
		at := p3(0, 1, 0)
		s.put(at, "sculk_sensor")
		s.put(p3(1, 1, 0), "redstone_wire")
		cow := s.crowd.add("cow", geom.Vec3{X: 4.5, Y: 1, Z: 0.5})
		phase := func() string {
			v, _ := s.data.BlockOf(s.l.get(at)).Value(s.l.get(at), "sculk_sensor_phase")
			return v
		}
		s.hears(noise.Step, p3(4, 1, 0), cow, "")
		if s.run(2); phase() != "inactive" {
			t.Fatal("the vibration has no way to go")
		}
		s.until(8, "the sensor wakes up", func() bool { return phase() == "active" })
		if n := s.power(at); n != 8 { // 15 - 15/8*4 blocks
			t.Errorf("the power is %d", n)
		}
		if n := sensorMeasure(s.l, at, s.l.get(at)); n != 1 {
			t.Errorf("a comparator reads %d", n)
		}
		if s.power(p3(1, 1, 0)) == 0 {
			t.Error("the wire has no power")
		}
		if n, _ := s.b.Saved(s.l.Level, at).Int32("last_vibration_frequency"); n != 1 {
			t.Errorf("it saves the frequency %d", n)
		}
		s.until(31, "the sensor cools down", func() bool { return phase() == "cooldown" })
		if s.power(at) != 0 || s.power(p3(1, 1, 0)) != 0 {
			t.Error("it still gives power")
		}
		s.hears(noise.Step, p3(4, 1, 0), cow, "")
		s.until(11, "the sensor rests", func() bool { return phase() == "inactive" })
		silent := func(what string, f func()) {
			t.Helper()
			f()
			for range 12 {
				if s.run(1); phase() != "inactive" {
					t.Errorf("it hears %s", what)
					s.run(45)
					return
				}
			}
		}
		silent("what happens too far away", func() { s.hears(noise.BlockPlace, p3(9, 1, 0), cow, "stone") })
		silent("steps on wool", func() { s.hears(noise.Step, p3(3, 1, 0), cow, "white_wool") })
		silent("somebody who sneaks", func() { s.crowd.sneaks = true; s.hears(noise.Step, p3(3, 1, 0), cow, ""); s.crowd.sneaks = false })
		silent("a spectator", func() {
			s.crowd.hushed = true
			s.hears(noise.BlockPlace, p3(3, 1, 0), cow, "stone")
			s.crowd.hushed = false
		})
		silent("another sensor", func() { s.hears(noise.SensorClicks, p3(3, 1, 0), cow, "") })
		silent("what is behind wool", func() {
			s.fill(p3(2, 1, -2), p3(2, 3, 2), "white_wool")
			s.hears(noise.BlockPlace, p3(4, 1, 0), cow, "stone")
		})
		s.fill(p3(2, 1, -2), p3(2, 3, 2), "air")
		s.crowd.sneaks = true
		s.hears(noise.BlockOpen, p3(4, 1, 0), cow, "")
		s.crowd.sneaks = false
		s.until(8, "it hears a door", func() bool { return phase() == "active" })
		if n := sensorMeasure(s.l, at, s.l.get(at)); n != 10 {
			t.Errorf("a door has the frequency %d", n)
		}
		s.put(at, "air")
		if s.l.spread(s.b.noises[noise.Step], block.Middle(at), cow, 0); s.l.noises() {
			t.Error("somebody still listens")
		}
	})
}

// TestSensorsCountWholeBlocks: the power of a sensor depends on the block of the noise, not on the place in it.
func TestSensorsCountWholeBlocks(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct {
			at   geom.Vec3
			want int
		}{{geom.Vec3{X: 4.05, Y: 1.05, Z: 0.05}, 8}, {geom.Vec3{X: 4.95, Y: 1.95, Z: 1.95}, 8}, {geom.Vec3{X: 5.95, Y: 1.05, Z: 2.95}, 5}, {geom.Vec3{X: 6.05, Y: 1.05, Z: 3.05}, 3}} {
			s := sculkScene(t, d)
			at := p3(0, 1, 0)
			s.put(at, "sculk_sensor")
			s.b.Noise(s.l.Level, noise.BlockOpen, c.at, nil, 0)
			s.until(12, "the sensor wakes up", func() bool { return s.power(at) > 0 })
			if n := s.power(at); n != c.want {
				t.Errorf("a noise at %v gives the power %d instead of %d", c.at, n, c.want)
			}
		}
	})
}

// Everything that players do near a sensor reaches it through the blocks themselves.
func TestBlocksMakeNoise(t *testing.T) {
	s := sculkScene(t, readyVersion(t))
	at := p3(0, 1, 0)
	s.put(at, "sculk_sensor")
	p := s.player()
	p.creative = true
	frequency := func(what string, want int32, f func()) {
		t.Helper()
		f()
		d := s.l.dataAt(at).(*sculk)
		for range 10 {
			if s.run(1); s.b.table.Get(s.l.get(at), block.Phase) == block.PhaseActive {
				if d.frequency != want {
					t.Errorf("%s has the frequency %d, want %d", what, d.frequency, want)
				}
				s.run(45)
				return
			}
		}
		t.Errorf("%s makes no noise", what)
	}
	s.put(p3(3, 1, 0), "oak_door[half=lower]")
	s.put(p3(3, 2, 0), "oak_door[half=upper]")
	s.put(p3(0, 1, 3), "lever[face=floor]")
	s.put(p3(0, 1, -3), "chest")
	s.run(60)
	click := func(p pos) *Click { return &Click{Side: geom.Up} }
	use := func(at pos) func() {
		return func() {
			c := click(at)
			c.By = p
			done := s.b.acting(p.body, at)
			s.l.click(at, c)
			done()
		}
	}
	frequency("opening a door", 10, use(p3(3, 1, 0)))
	frequency("closing a door", 9, use(p3(3, 1, 0)))
	frequency("a lever that goes on", 10, use(p3(0, 1, 3)))
	frequency("a lever that goes off", 9, use(p3(0, 1, 3)))
	frequency("a broken block", 12, func() { s.b.breakBy(p, p3(0, 1, -3)) })
	frequency("an explosion", 15, func() {
		s.b.Explode(s.l.Level, Explosion{At: geom.Vec3{X: 5.5, Y: 2.5, Z: 0.5}, Power: 0.1, Spares: true})
	})
}

// vandal breaks things in the middle of what sculk hears.
type vandal struct {
	Quiet
	hearing, blooming func()
}

func (vandal) Wants() Frequent { return Hearings }
func (v *vandal) Hearing(Place, registry.ID, being) bool {
	v.hearing()
	return true
}
func (v *vandal) Becoming(Place, state, Reason, pos) bool {
	if f := v.blooming; f != nil {
		v.blooming = nil
		f()
	}
	return true
}

func TestSensorsGoWhileOthersHear(t *testing.T) {
	v := &vandal{}
	s := sceneOf(t, readyVersion(t), "minecraft:overworld", func(e *Env) { e.Listener = v }).floor()
	for x := int32(1); x < 6; x++ {
		s.put(p3(x, 1, 1), "sculk_sensor")
	}
	n := 0
	v.hearing = func() {
		if n++; n == 2 {
			for x := int32(1); x < 5; x++ {
				s.put(p3(x, 1, 1), "stone")
			}
			s.hears(noise.BlockPlace, p3(3, 1, 3), nil, "stone")
		}
	}
	s.b.hot = Hearings
	s.hears(noise.BlockPlace, p3(3, 1, 3), nil, "stone")
	s.until(10, "the last one wakes up", func() bool { return s.power(p3(5, 1, 1)) != 0 })
	if len(s.l.ears[geom.ChunkPos{}]) != 1 {
		t.Errorf("%d of them still listen", len(s.l.ears[geom.ChunkPos{}]))
	}
}

func TestBrokenSensorsHearNothing(t *testing.T) {
	s := sculkScene(t, readyVersion(t))
	at := p3(0, 1, 0)
	s.put(at, "sculk_sensor")
	s.put(p3(2, 1, 0), "sculk_sensor")
	s.hears(noise.BlockPlace, p3(6, 1, 0), nil, "stone")
	s.run(2)
	s.b.breakBy(s.player(), at)
	s.put(at, "air")
	s.hears(noise.BlockPlace, p3(6, 1, 0), nil, "stone")
	s.until(10, "the other one wakes up", func() bool { return s.power(p3(2, 1, 0)) != 0 })
	if len(s.l.stirred) != 0 {
		t.Errorf("something is on its way to %d sensors", len(s.l.stirred))
	}
}

func TestCatalystsWakeUpWhileOthersSpread(t *testing.T) {
	v := &vandal{}
	s := sceneOf(t, readyVersion(t), "minecraft:overworld", func(e *Env) { e.Listener = v }).floor()
	s.put(p3(0, 1, 0), "sculk_catalyst")
	s.put(p3(12, 1, 0), "sculk_catalyst")
	v.blooming = func() { s.b.Dies(s.l.Level, geom.Vec3{X: 12.5, Y: 1, Z: 2.5}, 5) }
	s.b.Dies(s.l.Level, geom.Vec3{X: 0.5, Y: 1, Z: 2.5}, 5)
	s.run(1)
	if v.blooming != nil {
		t.Fatal("nothing spreads")
	}
	s.run(3)
	if !s.l.isVein(s.l.get(p3(12, 1, 2))) && !s.l.isSculk(s.l.get(p3(12, 0, 2))) {
		t.Errorf("the second catalyst does nothing, there is %s", s.text(p3(12, 1, 2)))
	}
}

// Plugins and commands write the data of a catalyst while its charges wander. From then on only those count that they have written.
func TestWrittenCatalysts(t *testing.T) {
	d := blocktest.New()
	d.Blocks[d.ID("minecraft:block", "minecraft:beacon")].Class = "SculkCatalystBlock" // it has no block of this class
	s, x := rudely(t, d)
	at := p3(0, 1, 0)
	s.put(at, "beacon")
	write := func(charges ...any) {
		s.b.SetEntityData(s.l.Level, at, nbt.NewCompound().Put("cursors", nbt.NewList(nbt.CompoundKind, charges...)))
	}
	written := nbt.NewCompound().Put("pos", []int32{3, 1, 0}).Put("charge", int32(20)).Put("decay_delay", int32(50))
	dies := func(points int32) { s.b.Dies(s.l.Level, geom.Vec3{X: 2.5, Y: 1, Z: 0.5}, points) }
	charges := func() []charge { return s.l.dataAt(at).(*catalyst).charges }
	dies(900)
	write(written)
	s.run(10)
	if c := charges(); len(c) != 1 || c[0].fades != 40 || len(s.l.seething) != 1 {
		t.Errorf("ten ticks later it has %+v, and %d work", c, len(s.l.seething))
	}
	x.once("Blooming", func() { write(written) })
	dies(7)
	if c := charges(); len(c) != 2 || c[1].points != 7 {
		t.Errorf("after a listener has written it has %+v", c)
	}
	write()
	if s.run(1); len(s.l.seething) != 0 {
		t.Errorf("%d work without a charge", len(s.l.seething))
	}
}

// Plugins and commands write the data of a sensor or a shrieker while it is about to hear something.
func TestWrittenSculkHearsOn(t *testing.T) {
	for class, name := range map[string]string{"SculkSensorBlock": "last_vibration_frequency", "SculkShriekerBlock": "warning_level"} {
		d := blocktest.New()
		d.Blocks[d.ID("minecraft:block", "minecraft:beacon")].Class = class // it has no block of these classes
		s, _ := rudely(t, d)
		at := p3(0, 1, 0)
		s.put(at, "beacon")
		was := s.l.dataAt(at).(*sculk)
		was.heard, was.comes, was.left = &vibration{frequency: 4}, &vibration{frequency: 7}, 5
		s.b.SetEntityData(s.l.Level, at, nbt.NewCompound().Put(name, int32(3)))
		now := s.l.dataAt(at).(*sculk)
		if now.heard == nil || now.heard.frequency != 4 || now.comes == nil || now.comes.frequency != 7 || now.left != 5 {
			t.Errorf("%s: %+v is on its way in %d ticks, and then %+v", class, now.comes, now.left, now.heard)
		}
		if n, _ := s.b.EntityData(s.l.Level, at).Int32(name); n != 3 {
			t.Errorf("%s: %s is %d, not 3", class, name, n)
		}
		if now != was {
			t.Errorf("%s: whoever asks a listener about it holds another one", class)
		}
	}
}

// Measured: the nearest of several catalysts blooms, in whatever order and chunk they stand.
func TestTheNearestCatalystBlooms(t *testing.T) {
	d := readyVersion(t)
	for _, x := range [][2]int32{{2, 5}, {5, 2}, {-2, 5}, {5, -2}, {2, -5}, {-5, 2}, {1, 8}, {8, 1}} {
		for _, border := range []int32{0, 14} {
			s := sceneOf(t, d, "minecraft:overworld").floor()
			near, far := p3(border+x[0], 1, 0), p3(border+x[1], 1, 0)
			s.put(near, "sculk_catalyst")
			s.put(far, "sculk_catalyst")
			if x[0]*x[0] > x[1]*x[1] {
				near, far = far, near
			}
			if !s.b.Dies(s.l.Level, geom.Vec3{X: float64(border) + 0.5, Y: 1, Z: 0.5}, 5) || !s.is(near, block.Bloom) || s.is(far, block.Bloom) {
				t.Errorf("at %v from a death at %d the one at %v does not bloom alone", x, border, near.X)
			}
		}
	}
}

func TestCalibratedSensorsChoose(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sculkScene(t, d)
		at := p3(0, 1, 0)
		s.put(at, "calibrated_sculk_sensor[facing=north]")
		// Its input is at the back. Steps have the frequency 1.
		s.put(p3(0, 1, 1), "redstone_wire[power=2]")
		cow := s.crowd.add("cow", geom.Vec3{X: 12.5, Y: 1, Z: 0.5})
		s.l.world.Set(p3(0, 1, 1), s.state("redstone_wire[power=2,north=side,south=side]"))
		s.hears(noise.Step, p3(12, 1, 0), cow, "")
		if s.run(20); s.power(at) != 0 {
			t.Fatal("it hears another frequency than the one it is set to")
		}
		s.l.world.Set(p3(0, 1, 1), s.state("redstone_wire[power=1,north=side,south=side]"))
		s.hears(noise.Step, p3(12, 1, 0), cow, "")
		s.until(20, "the sensor wakes up", func() bool { return s.power(at) != 0 })
		if n := s.power(at); n != 4 { // 15 - 15/16*12 blocks
			t.Errorf("the power is %d", n)
		}
		if n := s.l.weak(at, geom.North); n != 0 {
			t.Errorf("its front gives the power %d", n)
		}
		s.until(11, "it cools down", func() bool { return s.power(at) == 0 })
	})
}

// gardener is a listener that hears of sculk that grows.
type gardener struct {
	Quiet
	blooms []geom.BlockPos
	sizes  []int32
	from   map[pos]bool
	takes  int32 // what it makes of a charge
	no     bool
}

func (g *gardener) Blooming(at Place, n *int32) bool {
	g.blooms, g.sizes = append(g.blooms, at.Pos), append(g.sizes, *n)
	if g.takes > 0 {
		*n = g.takes
	}
	return !g.no
}

func (g *gardener) Becoming(_ Place, _ state, why Reason, from pos) bool {
	if why == Spreads {
		g.from[from] = true
	}
	return true
}

// Measured on Paper: each charge is asked for by itself, at the place where it begins, and what spreads comes from the catalyst.
func TestPluginsHearWhereSculkGrows(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		g := &gardener{from: map[pos]bool{}}
		s, at, to := sculkScene(t, d), p3(0, 1, 0), p3(3, 1, 0)
		s.b.env.Listener = g
		s.put(at, "sculk_catalyst")
		charges := func() (sizes []int32) {
			for _, c := range s.l.dataAt(at).(*catalyst).charges {
				sizes = append(sizes, c.points)
			}
			return sizes
		}
		bloom := func(n int32) {
			s.b.Order(s.l.Level, at, "bloom", nbt.NewCompound().Put("at", []int32{to.X, to.Y, to.Z}).Put("charge", n))
		}
		g.no = true
		if bloom(20); charges() != nil || !s.is(at, block.Bloom) {
			t.Errorf("refused, and there are %v at %s", charges(), s.text(at))
		}
		g.no, g.blooms, g.sizes = false, nil, nil
		if bloom(2500); !slices.Equal(g.sizes, []int32{1000, 1000, 500}) || !slices.Equal(g.blooms, []pos{to, to, to}) || !slices.Equal(charges(), g.sizes) {
			t.Errorf("heard of %v at %v, there are %v", g.sizes, g.blooms, charges())
		}
		g.blooms = nil
		if bloom(100000); len(g.blooms) != mostCharges-3 || len(charges()) != mostCharges {
			t.Errorf("heard of %d, there are %d", len(g.blooms), len(charges()))
		}
		s.put(at, "air")
		s.put(at, "sculk_catalyst")
		g.takes, g.blooms = 30, nil
		s.b.Dies(s.l.Level, geom.Vec3{X: 3.5, Y: 1.7, Z: 0.5}, 5)
		if want := p3(3, 2, 0); !slices.Equal(g.blooms, []pos{want}) || !slices.Equal(charges(), []int32{30}) {
			t.Errorf("a death is heard at %v, there are %v", g.blooms, charges())
		}
		bloom(5)
		if s.run(20); len(g.from) != 1 || !g.from[at] {
			t.Errorf("it spreads from %v", g.from)
		}
	})
}

func TestSculkTakesOrders(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sculkScene(t, d)
		shrieker, source := p3(0, 1, 0), p3(6, 1, 0)
		s.put(shrieker, "sculk_shrieker[can_summon=true]")
		s.put(source, "sculk_catalyst")
		orders := func(at pos, what string, v *nbt.Compound) {
			t.Helper()
			if _, ok := s.b.Order(s.l.Level, at, what, v); !ok {
				t.Errorf("%s knows nothing of %q", s.text(at), what)
			}
		}
		player := s.crowd.add("player", geom.Vec3{X: 20.5, Y: 1, Z: 3.5})
		orders(shrieker, "shriek", nbt.NewCompound().Put("by", int32(-1)))
		if s.is(shrieker, block.Shrieking) {
			t.Error("it shrieks for nobody")
		}
		orders(shrieker, "shriek", nbt.NewCompound().Put("by", int32(player.ID)))
		if !s.is(shrieker, block.Shrieking) || s.crowd.warned != 1 {
			t.Errorf("it is %s after %d warnings", s.text(shrieker), s.crowd.warned)
		}
		orders(source, "bloom", nbt.NewCompound().Put("at", []int32{9, 1, 2}).Put("charge", int32(2500)))
		charges := s.l.dataAt(source).(*catalyst).charges
		if at := p3(9, 1, 2); !s.is(source, block.Bloom) || !slices.EqualFunc(charges, []int32{1000, 1000, 500}, func(c charge, n int32) bool { return c.at == at && c.points == n }) {
			t.Errorf("%s with %+v", s.text(source), charges)
		}
		for _, what := range []string{"shriek", "bloom"} {
			if _, ok := s.b.Order(s.l.Level, p3(0, 0, 0), what, nbt.NewCompound()); ok {
				t.Errorf("the ground knows %q", what)
			}
		}
	})
}

// A sensor hears as far as a plugin has written into it, and as usual once that is gone.
func TestSensorsHearAsFarAsTheyAreTold(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, at := sculkScene(t, d), p3(0, 1, 0)
		s.put(at, "sculk_sensor")
		hears := func(what string, far int32, want int) {
			t.Helper()
			s.hears(noise.BlockOpen, p3(far, 1, 0), nil, "")
			power := 0
			for range 40 {
				if s.run(1); s.power(at) > 0 {
					power = s.power(at)
					break
				}
			}
			if power != want {
				t.Errorf("%s: the power is %d from %d blocks away, want %d", what, power, far, want)
			}
			s.run(50)
		}
		write := func(reach int32) {
			data := s.b.Saved(s.l.Level, at)
			if data.Delete(savedEar); reach != 0 {
				data.Put(savedEar, reach)
			}
			s.b.SetEntityData(s.l.Level, at, data)
		}
		hears("usual", 8, 1)
		hears("usual", 9, 0)
		write(12)
		hears("twelve", 12, 1)
		hears("twelve", 13, 0)
		hears("twelve", 6, 8) // 15 - 15/12*6
		saved := s.b.Saved(s.l.Level, at)
		if n, _ := saved.Int32(savedEar); n != 12 {
			t.Errorf("saved as %s", nbt.Format(saved))
		}
		e := s.l.entity(at)
		e.Data, s.l.ears = readSensor(s.b, saved), map[geom.ChunkPos][]*ear{}
		s.l.hearsAt(e, s.l.kind(s.l.get(at)))
		hears("loaded again", 12, 1)
		write(40)
		for far, want := range map[int32]int{20: 8, 31: 4, 32: 0, -17: 0} { // measured on Paper: a noise reaches whole sections within 16 blocks
			hears("forty", far, want)
		}
		write(3)
		hears("three", 4, 0)
		write(0)
		hears("usual again", 8, 1)
	})
}

// Measured: a sensor under the feet hears those who sneak as well, but a calibrated one only when it is set to steps.
func TestSensorsFeelFeet(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sculkScene(t, d)
		steps := func(at pos) int {
			cow := s.crowd.add("cow", geom.Vec3{X: float64(at.X) + 0.5, Y: 1.5, Z: float64(at.Z) + 0.5})
			steppedSensor(s.l, at, s.l.get(at), cow)
			if n := s.power(at); n != 0 {
				t.Errorf("the power is %d at once", n)
			}
			s.run(2)
			return s.power(at)
		}
		s.crowd.sneaks = true
		at := p3(0, 1, 0)
		s.put(at, "sculk_sensor")
		if n := steps(at); n != 15 || sensorMeasure(s.l, at, s.l.get(at)) != 1 {
			t.Errorf("under somebody who sneaks the power is %d", n)
		}
		for wire, want := range []int{15, 15, 0, 0} {
			at := p3(int32(3*wire), 1, 8)
			s.put(at, "calibrated_sculk_sensor[facing=north]")
			if wire > 0 {
				s.raw(p3(at.X, 1, 9), fmt.Sprintf("redstone_wire[power=%d,north=side,south=side]", wire))
			}
			if n := steps(at); n != want {
				t.Errorf("set to %d the power is %d, want %d", wire, n, want)
			}
		}
		s.crowd.hushed = true
		s.put(p3(0, 1, 4), "sculk_sensor")
		if n := steps(p3(0, 1, 4)); n != 0 {
			t.Errorf("under a spectator the power is %d", n)
		}
	})
}

// Measured with somebody who stands on a sensor: what sounds in every tick does not keep it from hearing.
func TestSensorsHearWhatNeverStops(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for name, every := range map[string]int{"sculk_sensor": 41, "calibrated_sculk_sensor": 21} {
			s := sculkScene(t, d)
			at := p3(0, 1, 0)
			s.put(at, name)
			cow := s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1.5, Z: 0.5})
			var active []int
			for n, was := 0, false; n < every*2+8; n++ {
				s.b.Step(s.l.Level, at, cow)
				s.run(1)
				is := s.b.table.Get(s.l.get(at), block.Phase) == block.PhaseActive
				if is && !was {
					active = append(active, n)
				}
				was = is
			}
			if len(active) != 3 || active[1]-active[0] != every || active[2]-active[1] != every {
				t.Errorf("%s is active from the ticks %v, want it every %d", name, active, every)
			}

			s = sculkScene(t, d)
			s.put(at, name)
			for range 5 {
				s.l.world.Time++ // what happens in a tick comes after its clock and before its vibrations
				s.l.noise(noise.BlockDestroy, geom.Vec3{X: 3.5, Y: 1.5, Z: 0.5}, nil, 0)
				s.l.world.Time--
				s.run(1)
			}
			if s.power(at) == 0 {
				t.Errorf("%s does not hear blocks that break in every tick", name)
			}
		}
	})
}

func TestShriekersWarn(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sculkScene(t, d)
		s.put(p3(0, 1, 0), "sculk_sensor")
		s.put(p3(4, 1, 0), "sculk_shrieker[can_summon=true]")
		s.put(p3(-4, 1, 0), "sculk_shrieker[can_summon=false]")
		shrieks := func(p pos) bool { return s.b.table.Is(s.l.get(p), block.Shrieking) }
		cow, player := s.crowd.add("cow", geom.Vec3{Y: 1, Z: 3.5}), s.crowd.add("player", geom.Vec3{X: 0.5, Y: 1, Z: 3.5})
		s.hears(noise.Step, p3(0, 1, 3), cow, "")
		if s.run(20); shrieks(p3(4, 1, 0)) {
			t.Fatal("a cow makes it shriek")
		}
		s.run(40)
		s.hears(noise.Step, p3(0, 1, 3), player, "")
		s.until(20, "both shriek", func() bool { return shrieks(p3(4, 1, 0)) && shrieks(p3(-4, 1, 0)) })
		if s.crowd.warned != 1 || len(s.crowd.darkened) != 0 {
			t.Fatalf("%d warnings, %v answers", s.crowd.warned, s.crowd.darkened)
		}
		if n, _ := s.b.Saved(s.l.Level, p3(4, 1, 0)).Int32("warning_level"); n != 1 {
			t.Errorf("it saves the level %d", n)
		}
		s.until(91, "they are silent", func() bool { return !shrieks(p3(4, 1, 0)) && !shrieks(p3(-4, 1, 0)) })
		if !slices.Equal(s.crowd.darkened, []int32{1}) {
			t.Errorf("the answers are %v", s.crowd.darkened)
		}
	})
}

func TestCatalystsSpreadSculk(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sculkScene(t, d)
		at := p3(0, 1, 0)
		s.put(at, "sculk_catalyst")
		if s.b.Dies(s.l.Level, geom.Vec3{X: 20, Y: 1}, 5) {
			t.Fatal("it takes experience from afar")
		}
		if !s.b.Dies(s.l.Level, geom.Vec3{X: 3.5, Y: 1, Z: 0.5}, 20) || !s.b.table.Is(s.l.get(at), block.Bloom) {
			t.Fatal("it takes no experience")
		}
		saved := s.b.Saved(s.l.Level, at)
		if list, _ := saved.List("cursors"); list.Len() != 1 {
			t.Fatalf("it saves %s", nbt.Format(saved))
		}
		s.run(1)
		if !s.l.isVein(s.l.get(p3(3, 1, 0))) {
			t.Errorf("there is %s where somebody has died", s.text(p3(3, 1, 0)))
		}
		s.run(1500)
		count := map[string]int{}
		for x := int32(-20); x <= 20; x++ {
			for z := int32(-20); z <= 20; z++ {
				for y := int32(0); y <= 3; y++ {
					count[s.name(p3(x, y, z))]++
				}
			}
		}
		if n := count["sculk"]; n < 5 || n > 20 {
			t.Errorf("20 points make %d blocks of sculk", n)
		}
		if count["sculk_vein"] == 0 {
			t.Error("no veins")
		}
		if len(s.l.seething) != 0 {
			t.Errorf("%d charges never end", len(s.l.dataAt(at).(*catalyst).charges))
		}
		if s.b.table.Is(s.l.get(at), block.Bloom) {
			t.Error("it blooms for ever")
		}
		// What it saves goes on after a restart.
		again := readCatalyst(s.b, saved).(*catalyst)
		if len(again.charges) != 1 || again.charges[0].points != 20 {
			t.Errorf("it reads %+v", again.charges)
		}
	})
}

// TestBrokenShriekersAnswer ends a shriek in all the ways that a block can go.
func TestBrokenShriekersAnswer(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct {
			what    string
			ends    func(s *scene, at pos)
			answers bool
		}{
			{"digging", func(s *scene, at pos) { s.b.breakBy(s.player(), at) }, true},
			{"an explosion", func(s *scene, _ pos) { s.l.explode(&explosion{at: geom.Vec3{X: 3.5, Y: 1.5, Z: 0.5}, power: 6}) }, true},
			{"a command that destroys", func(s *scene, at pos) { s.b.Break(s.l.Level, at) }, true},
			{"a command that puts something else there", func(s *scene, at pos) { s.put(at, "air") }, false},
		} {
			s := sculkScene(t, d)
			s.put(p3(0, 1, 0), "sculk_sensor")
			at := p3(4, 1, 0)
			s.put(at, "sculk_shrieker[can_summon=true]")
			player := s.crowd.add("player", geom.Vec3{X: 0.5, Y: 1, Z: 3.5})
			s.hears(noise.Step, p3(0, 1, 3), player, "")
			s.until(20, "it shrieks", func() bool { return s.b.table.Is(s.l.get(at), block.Shrieking) })
			s.run(10)
			if len(s.crowd.darkened) != 0 {
				t.Fatalf("%s: it answers too early", c.what)
			}
			c.ends(s, at)
			if answered := len(s.crowd.darkened) == 1; answered != c.answers || !s.b.table.Any(s.l.get(at), registry.Air) {
				t.Errorf("%s: %v answers", c.what, s.crowd.darkened)
			}
			s.run(shriekFor)
			if len(s.crowd.darkened) > 1 {
				t.Errorf("%s: it answers twice", c.what)
			}

			s.put(at, "sculk_shrieker[can_summon=true]")
			before := len(s.crowd.darkened)
			if c.ends(s, at); len(s.crowd.darkened) != before {
				t.Errorf("%s: a silent one answers", c.what)
			}
		}
	})
}

func TestHooksAreHeard(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sculkScene(t, d)
		s.crowd.keen = []*entity.Entity{s.crowd.add("warden", geom.Vec3{X: 3.5, Y: 1, Z: 2.5})}
		s.put(p3(0, 1, -1), "stone")
		s.put(p3(0, 1, 5), "stone")
		s.put(p3(0, 1, 0), "tripwire_hook[facing=south]")
		p := s.player()
		hears := func(what string, want ...noise.Event) {
			t.Helper()
			ids := noise.Table(d)
			got := map[registry.ID]int{}
			for _, id := range s.crowd.heard {
				if id != ids[noise.BlockPlace] && id != ids[noise.BlockDestroy] {
					got[id]++
				}
			}
			for _, w := range want {
				if got[ids[w]] != 2 { // one from each hook
					t.Errorf("%s: %v is heard %d times", what, w, got[ids[w]])
				}
			}
			if len(got) != len(want) {
				t.Errorf("%s: %d noises are heard", what, len(got))
			}
			s.crowd.heard = nil
		}
		for z := int32(1); z < 4; z++ {
			s.put(p3(0, 1, z), "tripwire")
		}
		s.crowd.heard = nil
		p.hold("tripwire_hook", 1)
		p.stand(2.5, 1, 2.5, 0, 0)
		p.click(p3(0, 1, 5), geom.North)
		hears("a closed wire", noise.BlockAttach)
		cow := s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1, Z: 2.5})
		s.b.Inside(s.l.Level, cow)
		hears("a cow in it", noise.BlockActivate)
		s.crowd.Remove(s.l.Level, cow)
		s.run(25)
		hears("no cow any more", noise.BlockDeactivate)
		s.put(p3(0, 1, 5), "air")
		if d.Version.Protocol >= hooksQuit {
			hears("a lost hook")
			return
		}
		hears("a lost hook", noise.BlockDetach)
	})
}

func TestPluginsMakeNoise(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sculkScene(t, d)
		at, from := p3(0, 1, 0), p3(4, 1, 0)
		s.put(at, "sculk_sensor")
		if _, ok := s.b.Order(s.l.Level, from, "noise", nbt.NewCompound().Put("x", 4.5)); ok {
			t.Error("there is a noise without a name")
		}
		step := nbt.NewCompound().Put("event", int32(d.ID(gameEvents, "minecraft:step"))).Put("by", int32(-1)).Put("x", 4.5).Put("y", 1.0).Put("z", 0.5)
		if _, ok := s.b.Order(s.l.Level, from, "noise", step); !ok {
			t.Fatal("nobody makes the noise")
		}
		s.until(10, "the sensor hears it", func() bool { return s.power(at) > 0 })
	})
}

// Measured: most of what hands change is felt, but not the parts of redstone that only get another setting.
func TestSomeHandsAreNotFelt(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, x := range []struct {
			block, item string
			want        []noise.Event
		}{
			{"repeater", "", nil}, {"comparator", "", nil}, {"redstone_wire", "", nil}, {"redstone_ore", "", nil}, {"end_portal_frame", "ender_eye", nil},
			{"note_block", "", []noise.Event{noise.NoteBlock}}, {"daylight_detector", "", []noise.Event{noise.BlockChange}}, {"lever[face=floor]", "", []noise.Event{noise.BlockActivate}},
		} {
			if _, err := d.ParseState(x.block); err != nil {
				continue
			}
			s := sculkScene(t, d)
			s.crowd.keen = []*entity.Entity{s.crowd.add("cow", geom.Vec3{X: 4.5, Y: 1, Z: 0.5})}
			at, b := p3(0, 1, 0), s.player()
			s.put(at, x.block)
			if x.item != "" {
				if d.ID("minecraft:item", key.MC(x.item)) == registry.None {
					continue
				}
				b.hold(x.item, 1)
			}
			s.run(20)
			s.crowd.heard = nil
			before := s.l.get(at)
			b.click(at, geom.Up)
			s.run(30)
			if s.l.get(at) == before && x.block != "redstone_ore" {
				t.Errorf("a click does nothing to %s", x.block)
			}
			want := []registry.ID(nil)
			for _, e := range x.want {
				want = append(want, s.b.noises[e])
			}
			if !slices.Equal(slices.Compact(s.crowd.heard), want) {
				t.Errorf("hands at %s: %v is heard, want %v", x.block, s.crowd.heard, want)
			}
		}
	})
}

// Measured: since 26.4 sculk feels what water and lava carry off.
func TestBlocksAreFeltCarriedOff(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, fluid := range []string{"water", "lava"} {
			s := sculkScene(t, d)
			s.crowd.keen = []*entity.Entity{s.crowd.add("cow", geom.Vec3{X: 4.5, Y: 1, Z: 0.5})}
			at := p3(0, 1, 0)
			for _, side := range block.Sides {
				s.put(block.Next(at, side), "stone")
			}
			s.put(at, "torch")
			s.run(20)
			s.crowd.heard = nil
			s.put(p3(0, 2, 0), fluid)
			s.run(60)
			if s.name(at) != fluid {
				t.Fatalf("there is %s", s.name(at))
			}
			if heard := slices.Contains(s.crowd.heard, s.b.noises[noise.BlockDestroy]); heard != (d.Version.Protocol >= showsAll) {
				t.Errorf("a torch in %s is heard: %v", fluid, heard)
			}
		}
	})
}
