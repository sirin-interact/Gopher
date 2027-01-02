package blocks

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/race"
)

// The random ticks without anything that spares work: all of them on the tick goroutine, none left out.

func plainLava(l *level, p pos, draw func(int32) int32) {
	if !l.fireSpreads(p) {
		return
	}
	ignite := func(at pos) {
		if fire := l.fireAt(at); l.b.env.Listener.Igniting(l.place(at, l.get(at)), ByLava, nil, p) && l.air(at) {
			l.set(at, fire, notify)
		}
	}
	if up := draw(3); up > 0 {
		at := p
		for range up {
			at = block.Add(at, draw(3)-1, 1, draw(3)-1)
			s, ok := l.world.Get(at)
			switch {
			case !ok:
				return
			case l.b.table.Any(s, registry.Air):
				if l.lavaIgnites(at) {
					ignite(at)
					return
				}
			case l.b.table.In(s, l.b.tags.StopsLavaFire):
				return
			}
		}
		return
	}
	for range 3 {
		at := block.Add(p, draw(3)-1, 0, draw(3)-1)
		if s, ok := l.world.Get(at); !ok {
			return
		} else if above := block.Next(at, geom.Up); l.air(above) && l.b.table.Any(s, registry.IgnitedByLava) {
			ignite(above)
		}
	}
}

func plainGrass(l *level, p pos, s state, draw func(int32) int32) {
	t, up, soil := l.b.table, block.Next(p, geom.Up), l.b.table.Block(l.kind(s).into)
	if !l.grassLives(l.get(up)) {
		l.turn(p, s, l.kind(s).into, Fades, p)
		return
	}
	if l.light(up) < plantLight {
		return
	}
	for range 4 {
		at := block.Add(p, draw(3)-1, draw(5)-3, draw(3)-1)
		there, ok := l.world.Get(at)
		above := l.get(block.Next(at, geom.Up))
		if ok && t.Block(there) == soil && l.grassLives(above) && t.Liquid(above) != block.Water {
			l.turn(at, there, shapeSnowy(l, at, t.Default(t.Block(s)), geom.Up, above), Spreads, p)
		}
	}
}

func plainWeather(l *level, top pos) {
	t, k, rain := l.b.table, &l.b.known, l.b.env.Sky.Raining(l.Level)
	under, snows := block.Next(top, geom.Down), l.freezes(top)
	if rain && (snows || l.rainsOn(top)) {
		l.fillFromSky(under, snows)
	}
	if !snows || l.settings.NoFrost {
		return
	}
	if s := l.get(under); l.b.is(s, k.water) && t.Fluid(s).Source && l.lamp(under) < 10 && l.besideShore(under) {
		l.turn(under, s, k.ice, Forms, under)
	}
	if !rain || k.snow == block.Air || !l.inside(top) || l.lamp(top) >= 10 {
		return
	}
	limit, s := int(l.rule("minecraft:max_snow_accumulation_height")), l.get(top)
	switch {
	case limit <= 0:
	case l.kind(s).is(snowLayer):
		if n := t.Get(s, block.Layers); n < min(limit, 8) {
			l.turn(top, s, t.With(s, block.Layers, n+1), Forms, top)
		}
	case t.Any(s, registry.Air) && snowLies(l, top, k.snow):
		l.turn(top, s, k.snow, Forms, top)
	}
}

// plainTicks gives all chunks the random ticks of one tick.
func (s *scene) plainTicks(r *rand.Rand) {
	l, speed := s.l, int(s.rules["minecraft:random_tick_speed"])
	for c := range l.world.All() {
		if !s.b.active(l.Level, c.Pos) {
			continue
		}
		for i := 1; i <= int(l.Dim.Sections); i++ {
			if c.Sec[i].NonAir == 0 {
				continue
			}
			for range speed {
				cell := r.IntN(world.Volume)
				now, p := c.StateAt(i, cell), c.Spot(i, cell)
				k := l.kind(now)
				if s.data.States[now].Flags&registry.FluidTicksRandomly != 0 {
					plainLava(l, p, r.Int32N)
				}
				if s.data.States[now].Flags&registry.TicksRandomly == 0 || k.random == nil {
					continue
				}
				pace := float32(1)
				if l.paces != nil {
					pace = l.paces[k.id]
				}
				for ; pace > 0 && (pace >= 1 || r.Float32() < pace); pace-- {
					switch about := &s.data.Blocks[k.id]; {
					case k.scout != nil:
						plainGrass(l, p, now, r.Int32N)
					case about.Class == "IceBlock":
						if int(l.lamp(p)) > 11-int(s.data.States[now].Dampening) {
							l.melt(p, now)
						}
					case about.Class == "SnowLayerBlock":
						if l.lamp(p) > 11 {
							s.b.env.Listener.Becoming(l.place(p, now), block.Air, Fades, p)
						}
					default:
						k.random(l, p, now)
					}
				}
			}
		}
		for range speed {
			if x, z := r.Int32N(16), r.Int32N(16); r.IntN(weatherOneIn) == 0 {
				plainWeather(l, pos{X: c.Pos.X<<4 | x, Y: c.Height(world.MotionBlocking, x, z), Z: c.Pos.Z<<4 | z})
			}
		}
	}
}

// wish is something a random tick wants to do.
type wish struct {
	at, from pos
	was, to  state
	fire     bool
}

// judge remembers what blocks want to do, and lets them or not.
type judge struct {
	Quiet
	list []wish
	lets func(pos) bool
}

func (j *judge) Becoming(at Place, to state, _ Reason, from pos) bool {
	j.list = append(j.list, wish{at.Pos, from, at.State, to, false})
	return j.lets(at.Pos)
}

func (j *judge) Igniting(at Place, _ Spark, _ *entity.Entity, from pos) bool {
	j.list = append(j.list, wish{at.Pos, from, at.State, 0, true})
	return j.lets(at.Pos)
}

func (j *judge) Decaying(at Place) bool {
	j.list = append(j.list, wish{at.Pos, at.Pos, at.State, block.Air, false})
	return j.lets(at.Pos)
}

// TestScoutsFollowTheLots gives the scouts of lava and grass the same lots as the random ticks without them, on random land also at the
// ends of the world and of the loaded chunks, with a plugin that forbids some of it. Both have to ask for the same in the same order.
func TestScoutsFollowTheLots(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		j := &judge{}
		s := sceneOf(t, d, "minecraft:overworld", func(e *Env) { e.Listener = j })
		r, l, low, high := dice(21), s.l, s.l.Dim.MinY, s.l.Dim.MinY+s.l.Dim.Height()-1
		land := []string{"air", "air", "air", "air", "oak_planks", "oak_leaves", "stone", "glass", "water", "lava", "dirt", "dirt", "dirt", "grass_block", "snow[layers=1]", "oak_slab[type=bottom]", "farmland"}
		did := map[string]int{}
		rounds := 400
		if race.Enabled {
			rounds = 60
		}
		for round := range rounds {
			p := p3([]int32{5, 16*size - 1, -16 * size, 15}[r.IntN(4)], []int32{5, 5, low, low + 2, high, high - 1}[r.IntN(6)], r.Int32N(20)-10)
			var places []pos
			for n := range int32(7 * 10 * 7) {
				if at := block.Add(p, n%7-3, n/49-5, n/7%7-3); l.inside(at) && l.loaded(at) {
					places = append(places, at)
				}
			}
			few := land[:4+r.IntN(len(land)-3)]
			for _, at := range places {
				s.raw(at, few[r.IntN(len(few))])
			}
			name := []string{"lava", "grass_block", "mycelium"}[round%3]
			s.raw(p, name)
			self := l.get(p)
			var land []state
			for _, at := range places {
				land = append(land, l.get(at))
			}
			s.sky.dark = []uint8{0, 15 - plantLight, 16 - plantLight}[r.IntN(3)]
			s.crowd.creaks.alone = r.IntN(4) == 0
			s.rules["minecraft:fire_spread_radius_around_player"] = []int32{-1, -1, 0, 64}[r.IntN(4)]
			l.kindles = s.rules["minecraft:fire_spread_radius_around_player"] != 0
			some := r.Int32N(4)
			j.lets = func(at pos) bool { return some > 0 && (at.X+at.Z+at.Y)%some == 0 }
			try := func(do func()) (wishes []wish, after []state) {
				j.list = nil
				do()
				for i, at := range places {
					now := l.get(at)
					if after = append(after, now); now != land[i] {
						l.world.Set(at, land[i])
					}
				}
				return j.list, after
			}
			for range 150 {
				n := r.Uint64()
				want, left := try(func() {
					lots := n
					draw := func(of int32) int32 { return lot(&lots, uint64(of)) }
					if name == "lava" {
						plainLava(l, p, draw)
					} else {
						plainGrass(l, p, self, draw)
					}
				})
				got, have := try(func() {
					var list []pick
					if name != "lava" {
						list = scoutGrass(l, p, self, n, nil)
					} else if l.kindles {
						list = l.scoutLava(p, self, n, nil)
					}
					for _, x := range list {
						l.runPick(x)
					}
				})
				if did[name] += len(want); !slices.Equal(got, want) || !slices.Equal(have, left) {
					t.Fatalf("round %d: %s at %v with %#x wants %v, and with a scout %v", round, name, p, n, want, got)
				}
			}
		}
		if did["lava"] < 100 || did["grass_block"] < 100 || did["mycelium"] < 100 {
			t.Errorf("hardly anything happened: %v", did)
		}
	})
}

// TestNothingIsLeftOut lets the workers and the random ticks that spare nothing look at the same random land many times. Whatever
// wants to happen has to do so about as often with both.
func TestNothingIsLeftOut(t *testing.T) {
	ticks := 160
	if race.Enabled {
		ticks = 60
	}
	scenes := []struct {
		name   string
		sky    sky
		change func(*Settings)
		rules  rules
	}{
		{"fair", sky{}, func(*Settings) {}, rules{}},
		{"rain at dusk", sky{rain: true, dark: 15 - plantLight}, func(*Settings) {}, rules{"minecraft:max_snow_accumulation_height": 4}},
		{"rain at night, other settings", sky{rain: true, dark: 11}, func(set *Settings) { set.NoFrost, set.Grass, set.WetFarm = true, 2, 2 }, rules{"minecraft:fire_spread_radius_around_player": 0}},
		{"frost, other settings", sky{}, func(set *Settings) {
			set.DryFarm, set.Growth = 3, map[key.Key]int{"minecraft:mycelium": 250, "minecraft:ice": 50}
		}, rules{"minecraft:fire_spread_radius_around_player": 64}},
	}
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for n, x := range scenes {
			j := &judge{lets: func(pos) bool { return false }}
			asleep := geom.ChunkPos{X: 1}
			s := sceneOf(t, d, "minecraft:overworld", func(e *Env) {
				e.Listener, e.Settings = j, decided(x.change)
				e.Active = func(_ *tick.Level, p geom.ChunkPos) bool { return p != asleep }
				e.Regions = func(l *tick.Level, dst []tick.RegionKey) []tick.RegionKey {
					return append(dst, tick.RegionKey{X: -1, Z: -1}, tick.RegionKey{X: -1}, tick.RegionKey{Z: -1}, tick.RegionKey{})
				}
			})
			for c := range s.l.world.All() {
				c.Awake = c.Pos != asleep
			}
			*s.sky = x.sky
			for name, v := range x.rules {
				s.rules[name] = v
			}
			unasked := s.wild(dice(uint64(n) + 31))
			s.rules["minecraft:random_tick_speed"] = world.Volume
			count := func(run func(n uint64)) map[wish]int {
				all := map[wish]int{}
				for n := range uint64(ticks) {
					j.list = j.list[:0]
					run(n + 1)
					for at, was := range unasked {
						if now := s.l.get(at); now != was {
							j.list = append(j.list, wish{at, at, was, now, false})
							s.l.world.Set(at, was)
						}
					}
					for _, x := range j.list {
						x.from = pos{} // or there would be too few of each
						all[x]++
					}
				}
				return all
			}
			r, before := dice(41), s.hash()
			want := count(func(uint64) { s.plainTicks(r) })
			got := count(func(n uint64) {
				tk := &tick.Tick{Number: n}
				s.search(tk)
				s.b.runRandomTicks(tk)
			})
			if s.hash() != before {
				t.Fatalf("%s: the land has changed", x.name)
			}
			for what := range want {
				got[what] += 0
			}
			kinds, sum := map[string][2]int{}, 0
			for what, b := range got {
				a := want[what]
				if math.Abs(float64(a-b)) > 6*math.Sqrt(float64(a+b)) {
					t.Errorf("%s: %s at %v wants to become %s %d times, with workers %d times", x.name, s.data.AppendState(nil, what.was), what.at, s.data.AppendState(nil, what.to), a, b)
				}
				name := string(s.data.BlockOf(what.was).Key) + " to " + string(s.data.BlockOf(what.to).Key)
				if what.fire {
					name = "fire"
				}
				k := kinds[name]
				kinds[name] = [2]int{k[0] + a, k[1] + b}
				sum += a
			}
			for name, k := range kinds {
				if math.Abs(float64(k[0]-k[1])) > 6*math.Sqrt(float64(k[0]+k[1])) {
					t.Errorf("%s: %s %d times, with workers %d times", x.name, name, k[0], k[1])
				}
			}
			if sum < 1000*ticks || len(kinds) < 10 {
				t.Errorf("%s: only %d wishes of %d kinds", x.name, sum, len(kinds))
			}
		}
	})
}

// wild makes random land with all that the workers judge, and returns what changes without a question: cauldrons, and what hangs in the
// air beside them.
func (s *scene) wild(r *rand.Rand) map[pos]state {
	s.snowy()
	s.climate(geom.ChunkPos{X: size - 1}, "minecraft:plains")
	ground := []string{"dirt", "dirt", "dirt", "dirt", "grass_block", "mycelium", "stone", "crimson_nylium", "farmland", "farmland[moisture=3]", "farmland[moisture=6]", "farmland[moisture=7]", "air", "air", "lava", "oak_planks", "glass", "water", "water[level=3]",
		"ice", "snow[layers=1]", "snow[layers=5]", "oak_slab[type=bottom]", "oak_slab[type=top,waterlogged=true]", "copper_block", "wheat[age=3]", "snow_block"}
	still := []string{"stone", "air", "dirt", "oak_planks", "glass", "water"}
	tops := []string{"grass_block", "dirt", "water", "water", "ice", "snow[layers=1]", "snow[layers=3]", "snow[layers=8]", "cauldron", "water_cauldron[level=1]", "powder_snow_cauldron[level=1]", "stone", "farmland[moisture=7]", "lava", "oak_leaves", "mycelium"}
	low, high, near := s.l.Dim.MinY, s.l.Dim.MinY+s.l.Dim.Height()-1, map[pos]state{}
	for _, c := range []geom.ChunkPos{{}, {X: 1}, {X: size - 1}, {X: -size, Z: -size}} {
		for i := range int32(256) {
			x, z := c.X<<4|i&15, c.Z<<4|i>>4
			top := r.Int32N(12)
			if r.IntN(20) == 0 {
				top = high
			}
			for y := low; y < top; y++ {
				list := ground
				if y&3 == 2 {
					list = still
				}
				s.raw(p3(x, y, z), list[r.IntN(len(list))])
			}
			at := p3(x, top, z)
			s.raw(at, tops[r.IntN(len(tops))])
			if i&15 < 5 { // open water
				s.fill(p3(x, 4, z), p3(x, 11, z), "water")
				s.fill(p3(x, 12, z), p3(x, high, z), "air")
			}
			if s.b.isPot(s.l.get(at)) {
				for n := range int32(125) {
					near[block.Add(at, n%5-2, n/25-2, n/5%5-2)] = 0
				}
			}
		}
		for i := range s.l.world.Column(c).Sec {
			var lamps world.Levels
			for n := range world.Volume {
				lamps.Set(n, uint8(max(0, r.IntN(32)-16)))
			}
			if err := s.l.world.Column(c).SetLevels(world.Glow, i, &lamps); err != nil {
				s.t.Fatal(err)
			}
		}
	}
	for at := range near {
		near[at] = s.l.get(at)
	}
	return near
}
