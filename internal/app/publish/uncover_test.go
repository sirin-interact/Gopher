package publish

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/publish/publishtest"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

var oresOnly = AntiXray{Enabled: true, Mode: 1, Hidden: []string{"gold_ore"}, MaxHeight: 16, UpdateRadius: 2}

func TestOpenings(t *testing.T) {
	ores := map[geom.BlockPos]string{}
	holes := []geom.BlockPos{at(0, 5, 0), at(16, 12, 15), at(5, 16, 5), at(8, 17, 24)}
	for _, p := range holes {
		for y := int32(-3); y <= 3; y++ {
			for z := int32(-3); z <= 3; z++ {
				for x := int32(-3); x <= 3; x++ {
					ores[at(p.X+x, p.Y+y, p.Z+z)] = "gold_ore"
				}
			}
		}
	}
	q := solidQuarry(t, oresOnly, ores, nil)
	c := q.join(q.level, 0, 0, 2)
	q.settled()
	for p := range ores {
		if p.Y < 16 {
			q.mark(p)
		}
	}
	for _, p := range holes {
		q.level.Blocks.Set(p, 0)
		q.step()
		for o := range ores {
			if far := max(abs(o.X-p.X), abs(o.Y-p.Y), abs(o.Z-p.Z)); far > 3 || o.Y >= 16 {
				continue
			}
			want := q.stone
			if d := abs(o.X-p.X) + abs(o.Y-p.Y) + abs(o.Z-p.Z); d == 0 {
				want = 0
			} else if d <= 2 {
				want = q.ore
			}
			if got := c.chunks[o.Chunk()][o]; got != want {
				t.Errorf("hole %v: %v is %d, not %d", p, o, got, want)
			}
		}
		n := len(q.tape.Record())
		q.level.Blocks.Set(p, q.slab)
		q.step()
		if more := len(q.tape.Record()) - n; more != 1 {
			t.Errorf("%d messages for a slab in the hole", more)
		}
	}
}

func TestOpeningsAcrossSections(t *testing.T) {
	for _, c := range []struct{ hole, ore geom.BlockPos }{
		{at(5, 0, 5), at(5, -1, 5)}, {at(5, -1, 5), at(5, 0, 5)}, {at(5, 1, 9), at(5, -1, 9)}, {at(5, -1, 9), at(5, 1, 9)},
		{at(5, 0, 16), at(5, -1, 15)}, {at(5, -1, 16), at(5, 0, 15)},
	} {
		q := solidQuarry(t, oresOnly, map[geom.BlockPos]string{c.ore: "gold_ore"}, nil)
		who := q.join(q.level, 0, 0, 2)
		q.settled()
		if got := who.chunks[c.ore.Chunk()][c.ore]; got != q.stone {
			t.Fatalf("%d at %v, not stone", got, c.ore)
		}
		q.level.Blocks.Set(c.hole, 0)
		q.step()
		if got := who.chunks[c.ore.Chunk()][c.ore]; got != q.ore {
			t.Errorf("hole %v: %d at %v, not the ore", c.hole, got, c.ore)
		}
	}
}

func TestOnlyLayersInReachAreSearched(t *testing.T) {
	m := &mask{wrong: []*world.Cells{nil, new(world.Cells), new(world.Cells), nil}}
	setBit(m.wrong[1], 15<<8|5)
	setBit(m.wrong[2], 8<<8|250)
	for i, want := range []uint16{7 << 13, 3 | 31<<6, 0} {
		if got := m.near(i + 1); got != want {
			t.Errorf("section %d: %016b, not %016b", i+1, got, want)
		}
	}
}

func TestLateChunk(t *testing.T) {
	q := solidQuarry(t, oresOnly, map[geom.BlockPos]string{at(47, 5, 5): "gold_ore", at(48, 5, 5): "air", at(47, 9, 5): "gold_ore"}, nil)
	two, three := geom.ChunkPos{X: 2}, geom.ChunkPos{X: 3}
	q.level.Blocks.Column(three).Status = world.Partial
	c := q.join(q.level, 0, 0, 2)
	q.settled()
	if c.chunks[two][at(47, 5, 5)] != q.stone {
		t.Fatal("a chunk that is not ready uncovers blocks")
	}
	q.level.Blocks.(*world.World).Remove(three)
	q.mark(at(47, 5, 5), at(47, 9, 5))
	q.put(three)
	q.step()
	if c.chunks[two][at(47, 5, 5)] != q.ore || c.chunks[two][at(47, 9, 5)] != q.stone {
		t.Fatal("the chunk that came does not uncover the right blocks")
	}
	if c.mask(at(47, 5, 5)) || !c.mask(at(47, 9, 5)) {
		t.Error("the mask does not know what came to light")
	}
	before, frames := len(q.tape.Record()), 0
	for range 2 {
		late := q.join(q.level, 0, 0, 2)
		q.settled()
		if late.chunks[two][at(47, 5, 5)] != q.ore {
			t.Fatal("somebody got the old frame")
		}
	}
	for _, m := range q.tape.Record()[before:] {
		if m, ok := m.(*publishtest.Chunk); ok && m.Pos == two {
			frames++
		}
	}
	if frames != 1 {
		t.Errorf("the chunk was encoded %d times for two players", frames)
	}
}

func TestStartOfDigging(t *testing.T) {
	q := solidQuarry(t, oresOnly, map[geom.BlockPos]string{at(5, 5, 5): "air", at(7, 5, 5): "gold_ore", at(9, 5, 5): "gold_ore", at(63, 5, 5): "air"}, nil)
	c := q.join(q.level, 0, 0, 2)
	q.settled()
	q.mark(at(7, 5, 5), at(9, 5, 5))
	home := geom.ChunkPos{}
	q.Uncover(q.level, at(8, 5, 5))  // buried, nobody can dig there
	q.Uncover(q.level, at(64, 5, 5)) // not loaded
	if n := len(q.levels[0].veil.touched); n != 0 {
		t.Fatalf("%d places were accepted", n)
	}
	q.Uncover(q.level, at(6, 5, 5))
	q.step()
	if c.chunks[home][at(7, 5, 5)] != q.ore || c.chunks[home][at(9, 5, 5)] != q.stone {
		t.Fatal("wrong blocks came to light")
	}
	n := len(q.tape.Record())
	for range 1000 {
		q.Uncover(q.level, at(6, 5, 5))
	}
	if n := len(q.levels[0].veil.touched); n != 1 {
		t.Fatalf("the same place is kept %d times", n)
	}
	for i := range int32(1000) {
		q.Uncover(q.level, at(i%40, 31, i/40))
	}
	if n := len(q.levels[0].veil.touched); n != maxTouched {
		t.Fatalf("%d places are kept", n)
	}
	q.step()
	if more := len(q.tape.Record()) - n; more != 0 || len(q.levels[0].veil.touched) != 0 {
		t.Fatalf("%d messages for the same block", more)
	}
}

func TestEveryLevelHasItsOwnSettings(t *testing.T) {
	q := solidQuarry(t, oresOnly, map[geom.BlockPos]string{at(5, 5, 5): "air", at(7, 5, 5): "gold_ore", at(12, 5, 5): "obsidian"}, func(o *Options) {
		o.AntiXray = func(l *tick.Level) AntiXray {
			a := oresOnly
			if l.Index == 0 {
				a.Hidden = []string{"obsidian"}
			}
			return a
		}
	})
	first := q.level
	dim := *first.Dim
	dim.Key = "minecraft:the_nether"
	q.level = &tick.Level{Index: 1, Dim: &dim, Blocks: world.New(&dim), Ents: publishtest.NewStore()}
	q.tick.Levels = append(q.tick.Levels, q.level)
	for p := range q.saved {
		q.put(p)
	}
	a, b := q.join(first, 0, 0, 2), q.join(q.level, 0, 0, 2)
	q.settled()
	check := func(who string, c *client, ore, obsidian registry.State) {
		t.Helper()
		if x, y := c.chunks[geom.ChunkPos{}][at(7, 5, 5)], c.chunks[geom.ChunkPos{}][at(12, 5, 5)]; x != ore || y != obsidian {
			t.Errorf("%s has %d and %d, not %d and %d", who, x, y, ore, obsidian)
		}
	}
	check("the first level", a, q.ore, q.stone)
	check("the second level", b, q.stone, q.obsidian)
	q.Uncover(q.level, at(6, 5, 5))
	q.step()
	check("the uncovered level", b, q.ore, q.obsidian)
}

func TestStartOfDiggingThroughLava(t *testing.T) {
	rules := oresOnly
	rules.NearLava = true
	p, home := at(5, 5, 5), geom.ChunkPos{}
	q := solidQuarry(t, rules, map[geom.BlockPos]string{p: "gold_ore", at(6, 5, 5): "lava"}, nil)
	c := q.join(q.level, 0, 0, 2)
	q.settled()
	if c.chunks[home][p] != q.stone || !q.Conceals(q.level, p) {
		t.Fatal("lava does not cover")
	}
	q.Uncover(q.level, p)
	q.step()
	if got := c.chunks[home][p]; got != q.ore {
		t.Fatalf("%d, not the ore", got)
	}
}

func TestNewcomersGetNoNewsOfHiddenBlocks(t *testing.T) {
	q := solidQuarry(t, oresOnly, nil, nil)
	home, p := geom.ChunkPos{X: 1}, at(21, 5, 5)
	q.drop(home)
	c := q.join(q.level, 0, 0, 2)
	for range 5 {
		q.step()
	}
	check := func(why string, c *client) {
		t.Helper()
		q.step()
		if c.fresh[home] != q.tick.Number {
			t.Fatalf("%s: the chunk does not come with the news", why)
		}
		if got := c.chunks[home][p]; got != q.stone {
			t.Errorf("%s: %d, not stone", why, got)
		}
	}
	q.put(home)
	q.level.Blocks.Set(p, q.ore)
	q.Chunk(q.level, home, &out.BlockEntityData{Pos: p, Type: 1})
	if check("late chunk", c); count[*out.BlockEntityData](c.other) != 0 {
		t.Error("late chunk: the data of a hidden block came")
	}
	q.level.Blocks.Set(p, q.obsidian)
	q.step()
	q.level.Blocks.Set(p, q.ore)
	check("late client", q.join(q.level, 20, 0, 2)) // in the chunk with the news
	if got := c.chunks[home][p]; got != q.ore {
		t.Errorf("who had the chunk got %d, not the ore", got)
	}
}

func TestDataOfAHiddenBlock(t *testing.T) {
	q := solidQuarry(t, AntiXray{Enabled: true, Mode: 1, Hidden: []string{"chest"}, MaxHeight: 16, UpdateRadius: 2}, map[geom.BlockPos]string{at(5, 5, 5): "chest"}, nil)
	home := geom.ChunkPos{}
	q.level.Blocks.Column(home).PutEntity(&world.BlockEntity{Pos: at(5, 5, 5), Type: 1, Data: sign{"loot"}})
	c := q.join(q.level, 0, 0, 2)
	q.settled()
	q.mark(at(5, 5, 5))
	news := func(want int, why string) {
		t.Helper()
		if n := count[*out.BlockEntityData](c.other); n != want {
			t.Fatalf("%s: %d messages, not %d", why, n, want)
		}
	}
	q.Chunk(q.level, home, &out.BlockEntityData{Pos: at(5, 5, 5), Type: 1})
	q.step()
	news(0, "hidden")
	q.level.Blocks.Set(at(5, 7, 5), 0)
	q.step()
	news(1, "uncovered")
	record := q.tape.Record()
	if last, ok := record[len(record)-1].(*out.BlockChange); !ok || last.Pos != at(5, 7, 5) {
		t.Error("the hole comes before what is behind it")
	}
	if c.chunks[home][at(5, 5, 5)] != q.chest {
		t.Fatal("no chest")
	}
	q.Chunk(q.level, home, &out.BlockEntityData{Pos: at(5, 5, 5), Type: 1})
	q.step()
	news(2, "covered but known")
}

func TestChangedBlockIsKnown(t *testing.T) {
	q := solidQuarry(t, AntiXray{Enabled: true, Mode: 1, Hidden: []string{"gold_ore", "chest"}, MaxHeight: 16, UpdateRadius: 2}, map[geom.BlockPos]string{at(5, 5, 5): "gold_ore"}, nil)
	c := q.join(q.level, 0, 0, 2)
	q.settled()
	p, home := at(5, 5, 5), geom.ChunkPos{}
	q.mark(p)
	q.level.Blocks.Set(p, q.chest) // still covered on all sides
	q.level.Blocks.Column(home).PutEntity(&world.BlockEntity{Pos: p, Type: 1, Data: sign{"loot"}})
	q.step()
	if c.chunks[home][p] != q.chest || q.levels[0].cells[home].mask.has(p) {
		t.Fatal("a changed block is not sent as it is")
	}
	if q.levels[0].cells[home].mask.wrong[2] != nil {
		t.Error("an empty section stays in the mask")
	}
	q.Chunk(q.level, home, &out.BlockEntityData{Pos: p, Type: 1})
	q.step()
	if n := count[*out.BlockEntityData](c.other); n != 2 {
		t.Fatalf("%d messages", n)
	}
}
