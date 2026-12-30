package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

// biteFloats is a pond with a bobber that floats in it.
func biteFloats(t *testing.T, version string) (*lab, *hears, *Player, *entity.Entity, *Bobber) {
	t.Helper()
	b, x, p, _ := pond(t, version)
	b.UseItem(p, false)
	e, h := b.bobber(p)
	b.until("the bobber is in the water", 60, func() bool { return h.swims })
	return b, x, p, e, h
}

// biteWeather gives the only chunk of a lab a height map, and returns what sets its biome, the rain and the light of the sky.
func biteWeather(t *testing.T, b *lab) func(biome string, rain, sky bool) {
	t.Helper()
	arena, err := offheap.New[world.Class, world.Ref](4<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { arena.Close() })
	states, err := world.NewStates(b.data)
	if err != nil {
		t.Fatal(err)
	}
	c := b.blocks.Column(geom.ChunkPos{})
	if err := c.Dim.Bind(arena, states); err != nil {
		t.Fatal(err)
	}
	if r := b.data.Reg[biomes]; r.Values == nil {
		r.Values = []*nbt.Compound{biteBiome(true, 0.8), biteBiome(false, 2)}
	}
	return func(biome string, rain, sky bool) {
		t.Helper()
		id := b.data.ID(biomes, key.MC(biome))
		if id == registry.None {
			t.Fatalf("no biome %s", biome)
		}
		for i := range c.Sec {
			c.Sec[i].Biome = uint16(id)
			if err := c.SetLevels(world.Sky, i, world.Uniform(sky)); err != nil {
				t.Fatal(err)
			}
		}
		b.env.Sky.(*testSky).raining = rain
		b.look(b.rooms[0])
	}
}

func biteBiome(wet bool, warmth float32) *nbt.Compound {
	return nbt.NewCompound().PutBool("has_precipitation", wet).Put("temperature", warmth)
}

func TestBitesComeAndGo(t *testing.T) {
	for _, version := range ponds {
		t.Run(version, func(t *testing.T) {
			b, x, _, e, h := biteFloats(t, version)
			shown := b.Types.Slot("FishingHook", "DATA_BITING")
			const rounds = 8
			var ticks [3]int
			for was, passed := h.phase, 0; len(x.states) <= 3*rounds; was, passed = h.phase, passed+1 {
				if b.pass(1); passed > rounds*750 {
					t.Fatalf("only %v in %d ticks", x.states, passed)
				}
				if e.Meta[shown] != (h.phase == biting) {
					t.Fatalf("the client sees %v in phase %d", e.Meta[shown], h.phase)
				}
				if h.deep {
					ticks[was]++
				}
				if h.phase == was {
					continue
				}
				if h.phase != (was+1)%3 {
					t.Fatalf("phase %d comes after %d", h.phase, was)
				}
				if n := ticks[was]; was == coming && (n < 20 || n > 80) || was == biting && (n < 20 || n > 40) || n > 601 {
					t.Errorf("phase %d takes %d ticks", was, n)
				}
				ticks[was] = 0
			}
			equal(t, "questions", len(x.catch), 1+3*rounds)
			for i, c := range x.catch[1:] {
				equal(t, "question", c, Catch{State: [...]FishState{Lured, Bite, FailedAttempt}[i%3], Hook: e})
			}
			splashes := 0
			for _, m := range b.audience.near {
				if s, ok := m.(*out.Sound); ok && s.Name == "minecraft:entity.fishing_bobber.splash" {
					splashes++
				}
			}
			equal(t, "splashes", splashes, rounds)
		})
	}
}

func TestRefusedBites(t *testing.T) {
	for _, c := range []struct {
		no     FishState
		states []FishState // over and over
		last   phase
	}{
		{Lured, []FishState{Lured}, waiting},
		{Bite, []FishState{Lured, Bite}, waiting},
		{FailedAttempt, []FishState{FailedAttempt}, biting},
	} {
		b, x, p, e, h := biteFloats(t, "")
		b.blocks.Fill(-20, 50, 2, 20, 63, 40, "water")
		x.no[c.no] = true
		b.until("the first refusal", 1500, func() bool { return x.states[len(x.states)-1] == c.no })
		x.states = nil
		for range 5 {
			equal(t, "phase after a refusal", h.phase, c.last)
			least, most := 101, 601
			if c.last == biting {
				least, most = 20, 40
			}
			for i, want := range c.states {
				dry := 0
				n := b.until("the next question", 700, func() bool {
					if !h.deep {
						dry++
					}
					return len(x.states) > i
				}) - dry
				equal(t, "question", x.states[i], want)
				if i == 0 && (n < least || n > most) {
					t.Errorf("%d is asked again after %d ticks", c.no, n)
				}
			}
			x.states = nil
		}
		equal(t, "the bobber is there", alive(e) && p.line.hook == e.ID, true)
	}
}

// TestBitesOfWhatIsGone has listeners that take the bobber away while they are asked.
func TestBitesOfWhatIsGone(t *testing.T) {
	for _, state := range []FishState{Lured, Bite, FailedAttempt} {
		for name, do := range map[string]func(b *lab, p *Player, e *entity.Entity){
			"removes it": func(b *lab, _ *Player, e *entity.Entity) { b.exit(e, entity.Discarded) },
			"reels in":   func(b *lab, p *Player, _ *entity.Entity) { b.UseItem(p, false) },
		} {
			b, x, p, e, h := biteFloats(t, "")
			x.do = func(p *Player, c *Catch) {
				if c.State == state {
					b.audience.near = nil
					do(b, p, e)
				}
			}
			b.until(name, 1500, func() bool { return !alive(e) })
			b.pass(5)
			equal(t, name+": phase", h.phase, waiting)
			equal(t, name+": particles", count[*out.Particles](b.audience.near), 0)
			equal(t, name+": bobbers", len(b.of("fishing_bobber")), 0)
			if items, points := b.things(); len(items) > 0 || points > 0 {
				t.Errorf("%s in state %d: %v and %d points are caught", name, state, items, points)
			}
			equal(t, name+": wear", b.env.Items.Damage(p.Inventory.Get(p.Held)), 0)
		}
	}
}

// TestBiteTimes compares the mean times with the rule: 1 per tick, a quarter more in the rain, a half less without the sky.
func TestBiteTimes(t *testing.T) {
	const rounds = 600
	for _, version := range ponds {
		t.Run(version, func(t *testing.T) {
			b, _, p, _ := pond(t, version)
			weather := biteWeather(t, b)
			for _, c := range []struct {
				name      string
				biome     string
				rain, sky bool
				lure      int32
				want      [3]float64 // ticks of each phase, 0 for never
			}{
				{"plain", "plains", false, true, 0, [3]float64{351, 50, 30}},
				{"rain", "plains", true, true, 0, [3]float64{281, 40, 30}},
				{"rain in the desert", "desert", true, true, 0, [3]float64{351, 50, 30}},
				{"no sky", "plains", false, false, 0, [3]float64{701, 100, 30}},
				{"no sky, rain", "plains", true, false, 0, [3]float64{468, 67, 30}},
				{"lure 1", "plains", false, true, 1, [3]float64{252, 50, 30}},
				{"lure 3", "plains", false, true, 3, [3]float64{152, 50, 30}},
				{"lure 5", "plains", false, true, 5, [3]float64{55.5, 50, 30}},
				{"lure 6", "plains", false, true, 6, [3]float64{}},
			} {
				weather(c.biome, c.rain, c.sky)
				if c.lure > 0 && version != "" {
					p.Inventory.Set(p.Held, b.rod("lure", c.lure))
				}
				b.pass(1)
				b.UseItem(p, false)
				e, h := b.bobber(p)
				if version == "" {
					h.lure = 100 * c.lure
				}
				if c.want[waiting] == 0 {
					for range 6000 {
						b.wait(b.rooms[0], p, e, h)
					}
					equal(t, c.name+": phase", h.phase, waiting)
					continue
				}
				var sum, least, most [3]int
				for range rounds {
					b.audience.near = nil
					for was := range phase(len(sum)) {
						n := 0
						for ; h.phase == was; n++ {
							if b.wait(b.rooms[0], p, e, h); n > 6000 {
								t.Fatalf("%s: phase %d does not end", c.name, was)
							}
						}
						if sum[was] += n; least[was] == 0 || n < least[was] {
							least[was] = n
						}
						most[was] = max(most[was], n)
					}
				}
				for i, want := range c.want {
					if mean := float64(sum[i]) / rounds; math.Abs(mean-want) > want/10 {
						t.Errorf("%s: phase %d takes %.1f ticks, want %.1f", c.name, i, mean, want)
					}
				}
				if least[biting] != 20 || most[biting] != 40 {
					t.Errorf("%s: a bite takes %d to %d ticks", c.name, least[biting], most[biting])
				}
				if c.name == "plain" && (least[waiting] < 101 || least[waiting] > 110 || most[waiting] < 592 || most[waiting] > 601 || least[coming] != 20 || most[coming] != 80) {
					t.Errorf("times of %v to %v", least, most)
				}
				b.UseItem(p, false)
			}
		})
	}
}

// TestBitePace has rain and sky just above the water, not in it.
func TestBitePace(t *testing.T) {
	b, _ := newRealLab(t, 1)
	sky := &testSky{}
	b.env.Sky = sky
	b.data.Reg[biomes].Values = []*nbt.Compound{biteBiome(true, 0.8)}
	b.place(0, 60, 0, 15, 62, 15, "water")
	b.place(4, 80, 4, 4, 80, 4, "glass")
	c := b.level.Blocks.Column(geom.ChunkPos{})
	above := &world.Levels{}
	for i := 15 << 8; i < world.Volume; i++ {
		above.Set(i, 15)
	}
	light := func(l *world.Levels) {
		if err := c.SetLevels(world.Sky, (63+64)>>4+1, l); err != nil {
			t.Fatal(err)
		}
	}
	c.LightValid = true
	r, e := b.rooms[0], &entity.Entity{}
	for _, x := range []struct {
		name             string
		rain, lit, glass bool
		want             float64
	}{
		{"dry", false, true, false, 1},
		{"rain", true, true, false, 1.25},
		{"dark", false, false, false, 0.5},
		{"rain in the dark", true, false, false, 0.75},
		{"rain on glass", true, true, true, 1},
		{"rain on dark glass", true, false, true, 0.5},
	} {
		if sky.raining = x.rain; x.lit {
			light(above)
		} else {
			light(world.Uniform(false))
		}
		if e.Body.Pos = (geom.Vec3{X: 0.5, Y: 62.8, Z: 0.5}); x.glass {
			e.Body.Pos = geom.Vec3{X: 4.5, Y: 62.8, Z: 4.5}
		}
		b.look(r)
		how := b.Angling(e)
		const n = 8000
		var sum [3]int32
		for range n {
			for now := range phase(len(sum)) {
				sum[now] += b.pace(r, e, now, &how)
			}
		}
		for now, want := range [...]float64{x.want, x.want, 1} {
			if got := float64(sum[now]) / n; math.Abs(got-want) > 0.03 {
				t.Errorf("%s: %.3f per tick in phase %d, want %.3f", x.name, got, now, want)
			}
		}
	}
}

func TestRained(t *testing.T) {
	b, _ := newRealLab(t, 1)
	sky := &testSky{}
	b.env.Sky = sky
	b.place(-16, 60, -16, 15, 62, 15, "water")
	b.place(4, 80, 4, 4, 80, 4, "stone")
	b.place(6, 80, 6, 6, 80, 6, "glass")
	b.place(8, 80, 8, 8, 80, 8, "cobweb")
	for name, c := range map[string]struct {
		dry    bool // the weather
		wet    bool
		warmth float32
		at     geom.BlockPos
		want   bool
	}{
		"on the water":    {false, true, 0.8, geom.BlockPos{Y: 63}, true},
		"in the water":    {false, true, 0.8, geom.BlockPos{Y: 62}, false},
		"no rain":         {true, true, 0.8, geom.BlockPos{Y: 63}, false},
		"below a roof":    {false, true, 0.8, geom.BlockPos{X: 4, Y: 63, Z: 4}, false},
		"on a roof":       {false, true, 0.8, geom.BlockPos{X: 4, Y: 81, Z: 4}, true},
		"beside a roof":   {false, true, 0.8, geom.BlockPos{X: 5, Y: 63, Z: 4}, true},
		"below glass":     {false, true, 0.8, geom.BlockPos{X: 6, Y: 63, Z: 6}, false},
		"below a cobweb":  {false, true, 0.8, geom.BlockPos{X: 8, Y: 63, Z: 8}, true},
		"dry biome":       {false, false, 2, geom.BlockPos{Y: 63}, false},
		"cold biome":      {false, true, 0.1, geom.BlockPos{Y: 63}, false},
		"just warm":       {false, true, 0.15, geom.BlockPos{Y: 80}, true},
		"a hill":          {false, true, 0.2, geom.BlockPos{Y: 120}, true},
		"higher":          {false, true, 0.2, geom.BlockPos{Y: 121}, false},
		"above the world": {false, true, 2, geom.BlockPos{Y: 400}, true},
		"no chunk":        {false, true, 0.8, geom.BlockPos{X: 400, Y: 63}, false},
	} {
		sky.raining = !c.dry
		b.look(b.rooms[0])
		b.data.Reg[biomes].Values = []*nbt.Compound{biteBiome(c.wet, c.warmth)}
		equal(t, name, b.rained(b.rooms[0], c.at), c.want)
	}
	b.data.Reg[biomes].Values = nil
	equal(t, "nothing known about the biome", b.rained(b.rooms[0], geom.BlockPos{Y: 63}), false)
}

func TestRainInBiomesOfEveryVersion(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			weather := biteWeather(t, b)
			for _, c := range []struct {
				biome string
				y     int32
				want  bool
			}{
				{"plains", 63, true},
				{"river", 200, true},
				{"desert", 63, false},
				{"snowy_plains", 63, false},
				{"frozen_river", 63, false},
				{"windswept_hills", 120, true},
				{"windswept_hills", 121, false},
				{"nether_wastes", 63, false},
			} {
				weather(c.biome, true, true)
				equal(t, c.biome, b.rained(b.rooms[0], geom.BlockPos{Y: c.y}), c.want)
			}
		})
	}
}

func TestOpenWater(t *testing.T) {
	middle := geom.BlockPos{X: 0, Y: 63, Z: 10} // on this level the water ends
	for _, version := range ponds {
		t.Run(version, func(t *testing.T) {
			b, _, _, _ := pond(t, version)
			w := &worker{s: b.Entities, room: b.rooms[0], space: b.rooms[0].space}
			for name, c := range map[string]struct {
				x0, y0, z0, x1, y1, z1 int32 // from the middle
				state                  string
				want, realOnly         bool
			}{
				"pool":                  {0, 0, 0, 0, 0, 0, "water", true, false},
				"stone 1 above":         {1, 1, 0, 1, 1, 0, "stone", false, false},
				"stone 2 above":         {1, 2, 0, 1, 2, 0, "stone", false, false},
				"stone 3 above":         {-2, 3, -2, 2, 3, 2, "stone", true, false},
				"cobweb in the air":     {0, 1, 0, 0, 1, 0, "cobweb", false, false},
				"first corner":          {-2, 0, -2, -2, 0, -2, "stone", false, false},
				"last corner":           {2, 0, 2, 2, 0, 2, "stone", false, false},
				"highest corner":        {2, 2, 2, 2, 2, 2, "stone", false, false},
				"lowest corner":         {-2, -1, -2, -2, -1, -2, "stone", false, false},
				"beyond in x":           {3, -1, -2, 3, 2, 2, "stone", true, false},
				"beyond in z":           {-2, -1, -3, 2, 2, -3, "stone", true, false},
				"ground 1 below":        {-2, -1, -2, 2, -1, 2, "stone", false, false},
				"ground 2 below":        {-2, -2, -2, 2, -2, 2, "stone", true, false},
				"no water below":        {-2, -1, -2, 2, -1, 2, "air", false, false},
				"no water at all":       {-2, -1, -2, 2, 2, 2, "air", false, false},
				"hole in the water":     {1, 0, 1, 1, 0, 1, "air", false, false},
				"flowing water":         {1, 0, 0, 1, 0, 0, "water[level=3]", false, false},
				"falling water":         {1, 0, 0, 1, 0, 0, "water[level=8]", false, false},
				"lava":                  {1, 0, 0, 1, 0, 0, "lava", false, false},
				"bubbles":               {0, -1, 0, 0, 0, 0, "bubble_column", true, false},
				"some water in the air": {1, 1, 0, 1, 1, 0, "water", false, false},
				"water above air":       {-2, 2, -2, 2, 2, 2, "water", false, false},
				"1 deeper":              {-2, 1, -2, 2, 1, 2, "water", true, false},
				"all in the water":      {-2, 1, -2, 2, 6, 2, "water", true, false},
				"other air":             {-2, 1, -2, 2, 2, 2, "cave_air", true, true},
				"lily pad":              {1, 1, 0, 1, 1, 0, "lily_pad", true, true},
				"lily pads":             {-2, 1, -2, 2, 1, 2, "lily_pad", true, true},
				"kelp":                  {1, -1, 0, 1, -1, 0, "kelp", true, true},
				"sign in the water":     {1, 0, 0, 1, 0, 0, "oak_sign[waterlogged=true]", true, true},
				"sign that is dry":      {1, 0, 0, 1, 0, 0, "oak_sign[waterlogged=false]", false, true},
				"slab in the water":     {1, 0, 0, 1, 0, 0, "oak_slab[type=bottom,waterlogged=true]", false, true},
			} {
				if c.realOnly && version == "" {
					continue
				}
				b.blocks.Fill(-20, 60, 2, 20, 63, 40, "water")
				b.blocks.Fill(-20, 64, 2, 20, 70, 40, "air")
				b.blocks.Fill(middle.X+c.x0, middle.Y+c.y0, middle.Z+c.z0, middle.X+c.x1, middle.Y+c.y1, middle.Z+c.z1, c.state)
				equal(t, name, w.openWater(middle), c.want)
			}
		})
	}
}

func TestOpenWaterAtTheEdgeOfTheWorld(t *testing.T) {
	b, _, _, _ := pond(t, "")
	side := b.blocks.Radius * 16
	b.blocks.Fill(side-10, 60, 0, side-1, 63, 9, "water")
	w := &worker{s: b.Entities, room: b.rooms[0], space: b.rooms[0].space}
	equal(t, "open where all chunks are there", w.openWater(geom.BlockPos{X: side - 3, Y: 63, Z: 5}), true)
	equal(t, "open where one is not", w.openWater(geom.BlockPos{X: side - 2, Y: 63, Z: 5}), false)
}

// TestBitesInOpenWater follows a bobber, which fish pull down, in water of different depths.
func TestBitesInOpenWater(t *testing.T) {
	for _, version := range ponds {
		t.Run(version, func(t *testing.T) {
			b, _, p, _ := pond(t, version)
			for bottom, want := range map[int32]bool{50: true, 62: true, 63: false} {
				b.blocks.Fill(-20, 50, 2, 20, 63, 40, "stone")
				b.blocks.Fill(-20, bottom, 2, 20, 63, 40, "water")
				b.pass(1)
				b.UseItem(p, false)
				e, h := b.bobber(p)
				for range 3 {
					b.until("a bite", 1500, func() bool { return h.phase == biting })
					dips := false // so far that it needs one more layer of water
					for i := 0; h.phase == biting && i < 40; i++ {
						if want := want && !(dips && bottom == 62); h.open != want {
							t.Fatalf("open water is %v with the bottom at %d and %d ticks to go", h.open, bottom, h.left)
						}
						dips = dips || e.Body.Pos.Y < 63
						b.pass(1)
					}
				}
				b.UseItem(p, false)
			}
		})
	}
}

func TestOpenWaterIsLostUntilTheNextWait(t *testing.T) {
	b, _, _, e, h := biteFloats(t, "")
	shade := func(state string, ticks int) {
		at := blockAt(e.Body.Pos)
		b.blocks.Put(at.X+1, at.Y+2, at.Z, state)
		b.pass(ticks)
	}
	b.until("a time", 100, func() bool { return h.left > 50 })
	shade("stone", 3)
	shade("air", 3)
	equal(t, "phase", h.phase, waiting)
	equal(t, "open after a stone while nothing comes", h.open, true)
	b.until("a fish", 700, func() bool { return h.phase == coming })
	b.pass(2)
	equal(t, "open while a fish comes", h.open, true)
	shade("stone", 2)
	equal(t, "open below a stone", h.open, false)
	shade("air", 2)
	b.until("a bite", 100, func() bool { return h.phase == biting })
	for range h.left - 1 {
		b.pass(1)
		equal(t, "open after the stone is gone", h.open, false)
	}
	b.until("the next time", 3, func() bool { return h.phase == waiting && h.left > 0 })
	equal(t, "open in the next wait", h.open, true)
	b.until("the next bite", 1500, func() bool { return h.phase == biting })
	equal(t, "open at the next bite", h.open, true)
}

func TestFishStayOnTheLineOutOfTheWater(t *testing.T) {
	for _, phase := range []phase{waiting, coming, biting} {
		b, _, p, h := bitten(t, "")
		l := b.reelStones(1)
		b.pass(2)
		equal(t, "open in the water", h.open, true)
		h.phase, h.left = phase, 40
		b.blocks.Fill(-20, 59, 2, 20, 59, 40, "stone")
		b.blocks.Fill(-20, 60, 2, 20, 63, 40, "air")
		b.pass(200)
		equal(t, "phase", h.phase, phase)
		equal(t, "ticks left", h.left, 40)
		if phase != biting {
			b.blocks.Fill(-20, 60, 2, 20, 63, 40, "water")
			b.until("it goes on in the water", 100, func() bool { return h.phase != phase })
			continue
		}
		e, _ := b.bobber(p)
		b.until("it is on the ground", 2, func() bool { return e.Body.OnGround })
		b.UseItem(p, false)
		equal(t, "catches", len(l.seen), 1)
		equal(t, "wear", b.used(), groundWear)
	}
}

// TestTrailOfAFish looks at the particles that come closer on the water, and only there.
func TestTrailOfAFish(t *testing.T) {
	b, _, _, e, h := biteFloats(t, "")
	b.pass(60)
	turns := 0.0
	h.phase, h.left = coming, 80
	for range h.left - 1 {
		b.audience.near = nil
		from := h.angle
		b.pass(1)
		m, ok := last[*out.Particles](b.audience.near)
		if !ok {
			t.Fatalf("no trail %d ticks before the bite", h.left)
		}
		x, z := m.At.X-e.Body.Pos.X, m.At.Z-e.Body.Pos.Z
		near(t, "distance", math.Hypot(x, z), float64(h.left)*0.1)
		near(t, "height", m.At.Y, 64)
		turn := math.Abs(h.angle - from)
		if turns += turn; turn > 0.2 {
			t.Errorf("it turns by %v", turn)
		}
	}
	if turns == 0 {
		t.Error("it comes straight on")
	}

	at := blockAt(e.Body.Pos)
	b.blocks.Fill(-20, 60, 2, 20, 63, 40, "stone")
	b.blocks.Fill(at.X-2, 60, at.Z-2, at.X+2, 63, at.Z+2, "water")
	b.audience.near = nil
	b.pass(3000)
	n := 0
	for _, m := range b.audience.near {
		if m, ok := m.(*out.Particles); ok {
			n++
			if p := blockAt(m.At); m.Spread[1] == 0 && max(p.X-at.X, at.X-p.X) > 2 || max(p.Z-at.Z, at.Z-p.Z) > 2 {
				t.Fatalf("particles on dry land at %v", m.At)
			}
		}
	}
	if n < 50 {
		t.Errorf("only %d particles in 3000 ticks", n)
	}
}

// TestTrailOverWaterloggedBlocks expects one from 26.4 on.
func TestTrailOverWaterloggedBlocks(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _, _, e, _ := biteFloats(t, version)
			for state, want := range map[string]bool{
				"water": true, "stone": false, "oak_slab[type=bottom,waterlogged=false]": false,
				"oak_slab[type=bottom,waterlogged=true]": version >= "26.4", "kelp_plant": version >= "26.4",
			} {
				b.blocks.Fill(-20, 63, 2, 20, 63, 40, state)
				b.audience.near = nil
				b.trail(b.rooms[0], e, 1, 3)
				equal(t, state, count[*out.Particles](b.audience.near) > 0, want)
			}
		})
	}
}

func TestBitesOnTheWire(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _, _, e, h := biteFloats(t, version)
			c, err := codec.New(codec.Config{Table: codec.NewTable(), Data: b.data, Packets: b.data.Packets})
			if err != nil {
				t.Fatal(err)
			}
			b.until("a bite", 1500, func() bool { return h.phase == biting })
			got := map[key.Key]int{}
			for _, m := range b.audience.near {
				switch m := m.(type) {
				case *out.Particles:
					if m.Type == registry.None {
						t.Fatal("unknown particles")
					}
					got[b.data.Reg["minecraft:particle_type"].Key(m.Type)]++
				case *out.Sound:
					if m.ID == registry.None {
						t.Errorf("no sound %s", m.Name)
					}
					got[m.Name]++
				}
				if _, err := c.Append(nil, m); err != nil {
					t.Error(err)
				}
			}
			for _, name := range []key.Key{"minecraft:splash", "minecraft:fishing", "minecraft:bubble", "minecraft:entity.fishing_bobber.splash"} {
				if got[name] == 0 {
					t.Errorf("no %s among %v", name, got)
				}
			}
			m := out.EntityData{ID: int32(e.ID), Type: e.Type}
			for slot, v := range e.Meta {
				if v != nil {
					m.Fields = append(m.Fields, out.Field{Index: uint8(slot), Value: v})
				}
			}
			if _, err := c.Append(nil, &m); err != nil {
				t.Error(err)
			}
		})
	}
}
