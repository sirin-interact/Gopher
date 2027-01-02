package entities

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const wildSide = 48 // chunks, half of them on each side of the middle

// wilderness is land of many biomes, caves, seas and structures, in which everything that matters for spawning changes at random.
type wilderness struct {
	*zooPark
	*rand.Rand
	runs   map[geom.ChunkPos]bool
	around map[*Player][2]int32 // chunks that run, and in which beings appear
	guests int
}

func newWilderness(t *testing.T, version string, seed uint64) *wilderness {
	w := &wilderness{newZooPark(t, version, geom.ChunkPos{}, false), rand.New(rand.NewPCG(seed, 1)), map[geom.ChunkPos]bool{}, map[*Player][2]int32{}, 0}
	block := func(name string) uint16 {
		s, err := w.data.ParseState(name)
		if err != nil {
			t.Fatal(err)
		}
		return uint16(s)
	}
	grass, stone, brick, water, lava, rack, clay := block("grass_block"), block("stone"), block("nether_bricks"), block("water"), block("lava"), block("netherrack"), block("clay")
	var lives []uint16
	for _, name := range []string{"plains", "ocean", "swamp", "mushroom_fields", "deep_dark", "lush_caves", "nether_wastes", "soul_sand_valley", "warped_forest", "the_void", "the_end", "desert", "warm_ocean", "river"} {
		lives = append(lives, uint16(w.data.ID(biomes, key.MC(name))))
	}
	structures := []string{"minecraft:fortress", "minecraft:swamp_hut", "minecraft:monument", "minecraft:pillager_outpost", "minecraft:mineshaft"}
	land := w.level.Blocks.(*world.World)
	var dark []geom.ChunkPos
	home, kind := uint16(0), 0
	for i := range int32(wildSide * wildSide) {
		p := geom.ChunkPos{X: i%wildSide - wildSide/2, Z: i/wildSide - wildSide/2}
		if w.IntN(6) == 0 {
			home = lives[w.IntN(len(lives))]
		}
		if w.IntN(3) == 0 {
			kind = w.IntN(5)
		}
		c := land.Dim.NewColumn(p)
		var cells [2][world.Volume]uint16
		for at := range 2 * world.Volume {
			s, y := uint16(0), at>>8
			switch {
			case kind == 0 && y < 4, kind == 4 && y < 4+(at&15+int(p.X))%5+at>>4&15/5:
				s = grass
			case kind == 1 && y < 29:
				if s = water; y < 2 {
					s = clay
				}
			case kind == 2 && y%5 == 0:
				s = []uint16{stone, rack, brick}[uint32(p.X+p.Z)%3]
			case kind == 3 && y < 14:
				if s = lava; y < 2 {
					s = rack
				}
			}
			cells[at>>12][at&(world.Volume-1)] = s
		}
		for n := range cells {
			if err := c.Fill(n+1, &cells[n]); err != nil {
				t.Fatal(err)
			}
		}
		for n := range c.Sec {
			c.Sec[n].Biome = home
		}
		if w.IntN(4) == 0 {
			some := make([]uint16, w.data.BiomeSize)
			var cell [64]uint16
			for n := range cell {
				if cell[n] = home; w.IntN(3) == 0 {
					cell[n] = lives[w.IntN(len(lives))]
				}
			}
			for n := range some {
				at := n
				if len(some) > len(cell) {
					at = n>>10<<4 | n>>6&3<<2 | n>>2&3
				}
				some[n] = cell[at]
			}
			if err := c.FillBiomes(1+w.IntN(2), some); err != nil {
				t.Fatal(err)
			}
		}
		if w.IntN(5) == 0 {
			name, box := structures[w.IntN(len(structures))], []int32{p.X << 4, -64, p.Z << 4, p.X<<4 + 9, -40, p.Z<<4 + 15}
			children := nbt.NewList(nbt.CompoundKind)
			children.Append(nbt.NewCompound().Put("BB", box))
			c.Extra = nbt.NewCompound().Put("structures", nbt.NewCompound().
				Put("References", nbt.NewCompound().Put(name, []int64{int64(uint32(p.X)) | int64(p.Z)<<32})).
				Put("starts", nbt.NewCompound().Put(name, nbt.NewCompound().Put("id", name).Put("Children", children))))
		}
		c.BuildHeights()
		if kind == 2 || kind == 1 && w.IntN(2) == 0 {
			dark = append(dark, p)
		}
		if err := land.Add(c); err != nil {
			t.Fatal(err)
		}
		w.runs[p] = w.IntN(40) != 0
	}
	w.light(-64)
	for _, p := range dark {
		for n := range 2 {
			if err := land.Column(p).SetLevels(world.Sky, n+1, world.Uniform(false)); err != nil {
				t.Fatal(err)
			}
		}
	}
	land.ClearChanges()
	w.env.Active = func(_ *tick.Level, p geom.ChunkPos) bool { return w.runs[p] }
	w.env.Runs = func(p *Player) (all, spawn int32) { return w.around[p][0], w.around[p][1] }
	w.env.Start = func(*tick.Level) (geom.BlockPos, bool) { return geom.BlockPos{X: 20, Y: -60, Z: -30}, seed%2 == 0 }
	w.env.Sky = &testSky{darkness: uint8(seed % 3 * 5)}
	w.appoint()
	for range 1 + w.IntN(60) {
		w.comes()
	}
	return w
}

// appoint gives the level other settings.
func (w *wilderness) appoint() {
	r, set := w.rooms[0], Usual()
	set.Shared, set.Unseen = w.IntN(3) == 0, w.IntN(2) == 0
	set.SpawnReach = []int32{8, 8, 8, 5, 2}[w.IntN(5)]
	set.WaterLow = []int32{-64, seaBottom}[w.IntN(2)]
	for h := range set.Dozes {
		if set.Dozes[h] = (Doze{}); w.IntN(2) == 0 {
			set.Dozes[h] = Doze{Beyond: int32(uint32(math.MaxInt32) >> w.IntN(31)), Every: 100, For: 20, Most: 4}
		}
	}
	r.settle(w.Entities, set)
	for i := range r.groups {
		if r.groups[i].Cap >= 0 {
			r.groups[i].Cap = []int32{2, 6, 20, 70}[w.IntN(4)]
		}
		if r.every[i] > 1 {
			r.every[i] = 1 + w.Int32N(20)
		}
	}
}

func (w *wilderness) somewhere() geom.Vec3 {
	const wide = wildSide * 8 // to each side
	if n := len(w.players); n > 0 && w.IntN(2) == 0 {
		at := w.players[w.IntN(n)].Body.Pos
		return geom.Vec3{X: min(max(at.X+w.Float64()*40-20, -wide), wide-1), Y: at.Y, Z: min(max(at.Z+w.Float64()*40-20, -wide), wide-1)}
	}
	return geom.Vec3{X: w.Float64()*2*wide - wide, Y: -60 + w.Float64()*40, Z: w.Float64()*2*wide - wide}
}

func (w *wilderness) comes() {
	at := w.somewhere()
	w.guests++
	p, _ := w.join(fmt.Sprint("Guest", w.guests), at.X, at.Y, at.Z)
	w.around[p] = [][2]int32{{10, 9}, {10, 9}, {12, 12}, {5, 4}, {2, 1}}[w.IntN(5)]
}

// stir changes a few things between two ticks.
func (w *wilderness) stir() {
	r := w.rooms[0]
	if w.IntN(4) == 0 {
		w.comes()
	}
	if w.IntN(4) == 0 && len(r.players) > 0 {
		p := r.players[w.IntN(len(r.players))]
		delete(w.around, p)
		w.Leave(p)
	}
	if w.IntN(30) == 0 {
		w.appoint()
	}
	for _, p := range r.players {
		switch p.Body.Pos.X += w.Float64() - 0.5; w.IntN(60) {
		case 0:
			p.Body.Pos = w.somewhere()
		case 1:
			p.Mode = []Mode{Survival, Creative, Spectator}[w.IntN(3)]
		case 2:
			p.Unnoticed = !p.Unnoticed
		case 3:
			if r.zone.own == nil {
				r.zone.own = map[*Player]int32{}
			}
			r.zone.own[p] = w.Int32N(9)
		case 4:
			p.Health = float32(w.IntN(2) * 20)
		case 5:
			all := 1 + w.Int32N(12)
			w.around[p] = [2]int32{all, all - w.Int32N(2)}
		}
		r.ents.Moved(p.Entity)
	}
	for _, e := range w.all() {
		if _, ok := e.Logic.(*Mob); !ok {
			continue
		}
		if e.Body.Pos.X += w.Float64() - 0.5; w.IntN(15) == 0 {
			w.exit(e, entity.Discarded)
			continue
		}
		r.ents.Moved(e)
	}
	c := w.level.Blocks.Column(geom.ChunkPos{X: w.Int32N(wildSide) - wildSide/2, Z: w.Int32N(wildSide) - wildSide/2})
	c.SetBiome(c.Pos.X<<4+w.Int32N(16), -64+w.Int32N(32), c.Pos.Z<<4+w.Int32N(16), registry.ID(w.IntN(len(w.data.Reg[biomes].Keys))))
}

// live lets a tick pass. each learns what Compute says about 2 x 2 regions, in the order in which the engine has them.
func (w *wilderness) live(now uint64, each func(tk *tick.Tick, k tick.RegionKey, got []tick.Intent)) {
	tk, x := &tick.Tick{Number: now}, spawning{w.Entities}
	keys := x.Regions(tk, nil)
	var all []tick.Intent
	for i := range int32(wildSide * wildSide / 64) {
		k := tick.RegionKey{X: i%(wildSide/8)*2 - wildSide/8, Z: i/(wildSide/8)*2 - wildSide/8}
		var got []tick.Intent
		if slices.Contains(keys, k) {
			chunks := parkChunks(k)
			got = x.Compute(tk, 0, k, chunks[:], nil)
		}
		each(tk, k, got)
		all = append(all, got...)
	}
	for i := range all {
		w.noteSpawn(tk, w.level, &all[i])
	}
	w.settleSpawns(tk)
	w.stir()
}

// plainly tells who wants to appear in 2 x 2 regions by asking everybody in the level about each place.
func (w *wilderness) plainly(tk *tick.Tick, k tick.RegionKey) (dst []tick.Intent) {
	b, r := &w.workers[1], w.rooms[0]
	b.enter(w.Entities, r)
	for _, p := range parkChunks(k) {
		p = inTurn(k, p, tk.Number)
		if !slices.ContainsFunc(r.zone.flocks, func(f flock) bool { return f.draws(p) }) || !w.active(r, p) {
			continue
		}
		for group := range w.data.Categories {
			if r.census.open>>group&1 == 0 || w.plainRoom(group, p) <= 0 {
				continue
			}
			d := dice(w.env.Seed ^ tk.Number*0x9E3779B97F4A7C15 ^ uint64(uint32(p.X))<<32 ^ uint64(uint32(p.Z)) ^ uint64(group)<<54)
			d = dice(d.next())
			for range r.attempts(group, tk.Number) {
				dst = w.plainTry(b, &d, p, uint8(group), dst)
			}
		}
	}
	return dst
}

// plainRoom is vacancies.
func (w *wilderness) plainRoom(group int, p geom.ChunkPos) int64 {
	r, left := w.rooms[0], int64(math.MaxInt64)
	c, near, some := &r.census, false, false
	for i := range c.homes {
		f := &c.homes[i]
		if !c.holds(f, p) {
			continue
		}
		free := int64(r.groups[group].Cap) - int64(c.at[i][group])
		near, left, some = true, min(left, free), some || free > 0 && f.draws(p)
	}
	switch {
	case c.shared && some:
		return math.MaxInt64
	case c.shared || !near:
		return 0
	}
	return max(left, 0)
}

// plainTry is attempt.
func (w *wilderness) plainTry(b *worker, d *dice, p geom.ChunkPos, group uint8, dst []tick.Intent) []tick.Intent {
	r := w.rooms[0]
	x, z := p.X<<4+d.below(16), p.Z<<4+d.below(16)
	y := r.Dim.MinY + d.below(r.Blocks.Column(p).Height(world.WorldSurface, x, z)-r.Dim.MinY+1)
	if state, _ := r.Blocks.Get(geom.BlockPos{X: x, Y: y, Z: z}); y <= r.Dim.MinY || w.data.States[state].Flags&registry.Conducts != 0 {
		return dst
	}
	made, order := 0, d.share()
	for range spawnGroups {
		var pick *spawn
		at := geom.BlockPos{X: x, Y: y, Z: z}
		size, lot := 1+d.below(mostInGroup), d.share()
		for i := int32(0); i < size; i++ {
			at.X += d.below(spawnSide) - d.below(spawnSide)
			at.Z += d.below(spawnSide) - d.below(spawnSide)
			spot, far := middle(at), math.Inf(1)
			for _, p := range r.players {
				if p.Mode != Spectator && !p.Unnoticed {
					far = min(far, between(p.Body.Pos, spot))
				}
			}
			if far <= leastFar*leastFar || far > eyesight*eyesight || r.begins && between(r.start, spot) < leastFar*leastFar || !w.active(r, at.Chunk()) {
				continue
			}
			h := w.habitat(r, at)
			if h == nil {
				continue
			}
			lives := w.haunted(r, h, group, at)
			if pick == nil {
				if pick = lives.pick(d, group); pick == nil {
					break
				}
				size = pick.least + d.below(pick.most-pick.least+1)
			}
			if pick.kind == registry.None || !lives.has(group, pick.kind) || !b.suits(d, pick.kind, at, far) || !w.affords(r, h, pick.kind, spot) {
				continue
			}
			dst = append(dst, tick.Intent{Kind: tick.SpawnEntity, Pos: at, State: registry.State(pick.kind), Amount: lot, Vec: geom.Vec3{X: order, Y: float64(p.X), Z: float64(p.Z)}})
			if made++; made >= w.flock(pick.kind) {
				return dst
			}
		}
	}
	return dst
}

// gathers compares what a worker knows of the players around a region with a look at all of them.
func (w *wilderness) gathers(k tick.RegionKey) {
	r, b := w.rooms[0], &w.workers[2]
	b.enter(w.Entities, r)
	b.gather(k)
	x, z := float64(k.X)*64+32, float64(k.Z)*64+32
	within := func(reach float64) (list []human) {
		for i, p := range r.players {
			if at := p.Body.Pos; p.Mode != Spectator && !p.Dead() && max(math.Abs(at.X-x), math.Abs(at.Z-z)) <= 32+reach {
				list = append(list, human{at, i})
			}
		}
		return list
	}
	for _, reach := range []float64{wideSight, 0, nearSight} {
		if got, want := b.humans(reach), within(max(reach, nearSight)); !slices.Equal(got, want) {
			w.t.Fatalf("up to %v blocks from region %v: %v, want %v", reach, k, got, want)
		}
	}
	guards := 0
	for _, p := range r.players {
		if at := p.Body.Pos; r.doze > 0 && max(math.Abs(at.X-x), math.Abs(at.Z-z)) < 32+r.doze && (p.Mode != Spectator || !r.set.Unseen) {
			if guards++; !slices.Contains(b.guards, at) {
				w.t.Fatalf("%v does not keep region %v awake, %v blocks around it", at, k, r.doze)
			}
		}
	}
	if guards != len(b.guards) {
		w.t.Fatalf("%d players keep region %v awake, want %d", len(b.guards), k, guards)
	}
	for _, p := range parkChunks(k) {
		for _, e := range r.ents.InChunk(p) {
			want := math.Inf(1)
			for _, g := range r.humans {
				want = min(want, between(g.at, e.Body.Pos))
			}
			th := thought{w: b, e: e}
			th.b = &e.Body
			if _, got := th.nearest(); got != want {
				w.t.Fatalf("the nearest player of %v is %v away, want %v", e.Body.Pos, math.Sqrt(got), math.Sqrt(want))
			}
		}
	}
}

// TestSpawningAsksAllWhoMatter compares who wants to appear in random land with what comes out when everybody is asked about each place.
func TestSpawningAsksAllWhoMatter(t *testing.T) {
	for n, version := range versions {
		t.Run(version, func(t *testing.T) {
			came, kinds, groups := 0, map[registry.State]bool{}, map[uint8]int{}
			for seed := uint64(n); seed < 15; seed += uint64(len(versions)) {
				w := newWilderness(t, version, seed)
				for now := range uint64(60) {
					w.live(now, func(tk *tick.Tick, k tick.RegionKey, got []tick.Intent) {
						if want := w.plainly(tk, k); !slices.EqualFunc(got, want, sameSpawn) {
							t.Fatalf("land %d, tick %d, region %v: %v, want %v", seed, now, k, got, want)
						}
						w.gathers(tick.RegionKey{X: k.X + int32(now&1), Z: k.Z + int32(now>>1&1)})
						for _, in := range got {
							kinds[in.State] = true
							groups[w.data.Entities[in.State].Category]++
						}
						came += len(got)
					})
				}
			}
			if t.Logf("%d beings of %d kinds wanted to appear, by category %v", came, len(kinds), groups); came < 2000 || len(kinds) < 20 || len(groups) < 7 {
				t.Errorf("only %d beings of %d kinds in %d categories wanted to appear", came, len(kinds), len(groups))
			}
		})
	}
}

func sameSpawn(a, b tick.Intent) bool {
	return a.Pos == b.Pos && a.State == b.State && a.Amount == b.Amount && a.Vec == b.Vec
}
