package publish

import (
	"bytes"
	"errors"
	"fmt"
	"hash/maphash"
	"maps"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/publish/publishtest"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

func TestWhatIsHidden(t *testing.T) {
	rules := AntiXray{Enabled: true, Mode: 1, Hidden: []string{"gold_ore", "minecraft:chest", "air"}, MaxHeight: 16, UpdateRadius: 2}
	ore := func(p geom.BlockPos) map[geom.BlockPos]string { return map[geom.BlockPos]string{p: "gold_ore"} }
	beside := func(name string) map[geom.BlockPos]string {
		return map[geom.BlockPos]string{at(5, 5, 5): "gold_ore", at(6, 5, 5): name}
	}
	for _, c := range []struct {
		name   string
		blocks map[geom.BlockPos]string
		change func(*AntiXray)
		at     geom.BlockPos
		want   string
	}{
		{"buried", ore(at(5, 5, 5)), nil, at(5, 5, 5), "stone"},
		{"below the limit", ore(at(5, 15, 5)), nil, at(5, 15, 5), "stone"},
		{"at the limit", ore(at(5, 16, 5)), nil, at(5, 16, 5), "gold_ore"},
		{"limit 31", ore(at(5, 16, 5)), func(a *AntiXray) { a.MaxHeight = 31 }, at(5, 16, 5), "gold_ore"},
		{"limit 32", ore(at(5, 16, 5)), func(a *AntiXray) { a.MaxHeight = 32 }, at(5, 16, 5), "stone"},
		{"limit -1", ore(at(5, -1, 5)), func(a *AntiXray) { a.MaxHeight = -1 }, at(5, -1, 5), "gold_ore"},
		{"limit 0", ore(at(5, -1, 5)), func(a *AntiXray) { a.MaxHeight = 0 }, at(5, -1, 5), "stone"},
		{"far above the world", ore(at(5, 30, 5)), func(a *AntiXray) { a.MaxHeight = 5000 }, at(5, 30, 5), "stone"},
		{"top layer", ore(at(5, 31, 5)), func(a *AntiXray) { a.MaxHeight = 5000 }, at(5, 31, 5), "gold_ore"},
		{"bottom layer", ore(at(5, -16, 5)), nil, at(5, -16, 5), "gold_ore"},
		{"chunk border", ore(at(15, 5, 0)), nil, at(15, 5, 0), "stone"},
		{"air next door in another chunk", map[geom.BlockPos]string{at(15, 5, 0): "gold_ore", at(16, 5, 0): "air"}, nil, at(15, 5, 0), "gold_ore"},
		{"slab", beside("oak_slab"), nil, at(5, 5, 5), "gold_ore"},
		{"chest", beside("chest"), nil, at(5, 5, 5), "gold_ore"},
		{"the chest itself", beside("chest"), nil, at(6, 5, 5), "stone"},
		{"another state of the chest", beside("chest[facing=east]"), nil, at(6, 5, 5), "stone"},
		{"lava", beside("lava"), nil, at(5, 5, 5), "gold_ore"},
		{"covering lava", beside("lava"), func(a *AntiXray) { a.NearLava = true }, at(5, 5, 5), "stone"},
		{"flowing lava", beside("lava[level=3]"), func(a *AntiXray) { a.NearLava = true }, at(5, 5, 5), "stone"},
		{"air", map[geom.BlockPos]string{at(5, 5, 5): "air"}, nil, at(5, 5, 5), "air"},
		{"not listed", map[geom.BlockPos]string{at(5, 5, 5): "obsidian", at(9, 5, 5): "gold_ore"}, nil, at(5, 5, 5), "obsidian"},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := rules
			if c.change != nil {
				c.change(&a)
			}
			q := solidQuarry(t, a, c.blocks, nil)
			who := q.join(q.level, 0, 0, 2)
			q.settled()
			if got := who.chunks[c.at.Chunk()][c.at]; got != q.state(c.want) {
				t.Errorf("%d, not %s", got, c.want)
			}
		})
	}
}

func TestSectionWithoutPalette(t *testing.T) {
	q := solidQuarry(t, oresOnly, nil, nil)
	home := geom.ChunkPos{}
	q.drop(home)
	cells := &q.saved[home][1]
	for i := range 300 {
		cells[i] = uint16(i)
	}
	cells[8<<8|5<<4|5] = uint16(q.ore)
	q.put(home)
	if b := q.level.Blocks.Column(home).Blocks(2); b.Bits == 0 || b.Palette != nil {
		t.Fatal("the section has a palette")
	}
	c := q.join(q.level, 0, 0, 2)
	q.settled()
	if got := c.chunks[home][at(5, 8, 5)]; got != q.stone {
		t.Errorf("%d, not stone", got)
	}
}

func TestMixedBlocks(t *testing.T) {
	ores := map[geom.BlockPos]string{}
	for i := int32(0); i < world.Volume; i += 5 { // the section below is all stone
		ores[at(i&15, i>>8, i>>4&15)] = "redstone_ore"
	}
	for _, c := range []struct {
		hidden []string
		mode   int
	}{{[]string{"gold_ore", "gold_ore", "gold_ore", "redstone_ore"}, 2}, {[]string{"air"}, 2}, {[]string{"gold_ore", "redstone_ore", "obsidian"}, 3}} {
		t.Run(fmt.Sprint(c), func(t *testing.T) {
			q := solidQuarry(t, AntiXray{Enabled: true, Mode: c.mode, Hidden: c.hidden, Replacements: []string{"stone", "air"}, MaxHeight: 16, UpdateRadius: 2}, ores, nil)
			who := q.join(q.level, 0, 0, 2)
			q.settled()
			seen := map[registry.State]int{}
			for y := int32(-15); y < 16; y++ {
				layer := map[registry.State]bool{}
				for x := range int32(16) {
					for z := range int32(16) {
						s := who.chunks[geom.ChunkPos{}][at(x, y, z)]
						layer[s] = true
						seen[s]++
					}
				}
				if c.mode == 3 && len(layer) != 1 {
					t.Fatalf("%d kinds at height %d", len(layer), y)
				}
			}
			if seen[q.stone] != 0 {
				t.Errorf("%d are still stone", seen[q.stone])
			}
			if len(c.hidden) == 4 {
				if share := float64(seen[q.ore]) / (31 * 256); share < 0.70 || share > 0.80 {
					t.Errorf("gold is %v of all", share)
				}
			}
		})
	}
}

func TestReplacementDoesNotDependOnOtherHiddenBlocks(t *testing.T) {
	var all, even, odd world.Cells
	for w := range all {
		all[w] = ^uint64(0)
		even[w] = 0x5555555555555555
		odd[w] = ^even[w]
	}
	p := geom.ChunkPos{X: -27, Z: 15}
	for _, mode := range []int{2, 3} {
		v := veil{mixed: []uint16{1, 2, 3, 4, 5, 6, 7}, layers: mode == 3, seed: maphash.MakeSeed()}
		var full [world.Volume]uint16
		v.replace(&full, &all, p, 3)
		for _, mask := range []world.Cells{
			{}, even, odd,
			{3: 1 << 63, 4: 1, 17: ^uint64(0), 63: 1 << 63},
		} {
			var cells [world.Volume]uint16
			for i := range cells {
				cells[i] = uint16(i + 10)
			}
			wrong := mask
			v.replace(&cells, &wrong, p, 3)
			if wrong != mask {
				t.Fatalf("mode %d changed the mask", mode)
			}
			for i, got := range cells {
				want := uint16(i + 10)
				if mask.Has(i) {
					want = full[i]
				}
				if got != want {
					t.Fatalf("mode %d replaced cell %d with %d, want %d", mode, i, got, want)
				}
			}
		}
	}
}

func TestPattern(t *testing.T) {
	rules := AntiXray{Enabled: true, Mode: 2, Hidden: []string{"gold_ore", "redstone_ore"}, Replacements: []string{"stone"}, MaxHeight: 16, UpdateRadius: 2}
	q, home := solidQuarry(t, rules, nil, nil), geom.ChunkPos{}
	c := q.join(q.level, 0, 0, 2)
	q.settled()
	first := c.chunks[home]
	for _, far := range []geom.BlockPos{at(16, 0, 0), at(0, 0, 16), at(0, -16, 0)} {
		same := 0
		for i := range int32(256) {
			if p := at(far.X+i&15, far.Y+5, far.Z+i>>4); c.chunks[p.Chunk()][p] == first[at(i&15, 5, i>>4)] {
				same++
			}
		}
		if same == 256 {
			t.Errorf("the blocks repeat %v further on", far)
		}
	}
	q.level.Blocks.Column(home).Rev++
	q.Refresh(q.level, home)
	q.step()
	if c.fresh[home] != q.tick.Number || !maps.Equal(c.chunks[home], first) {
		t.Error("a chunk that is sent again looks different")
	}
	other := solidQuarry(t, rules, nil, nil)
	o := other.join(other.level, 0, 0, 2)
	other.settled()
	if maps.Equal(o.chunks[home], first) {
		t.Error("the pattern is the same on every server")
	}
}

func TestDisguiseKeepsTheRest(t *testing.T) {
	q := solidQuarry(t, AntiXray{Enabled: true, Mode: 2, Hidden: []string{"air", "gold_ore"}, Replacements: []string{"stone", "oak_slab"}, MaxHeight: 16, UpdateRadius: 2},
		map[geom.BlockPos]string{at(5, 5, 5): "oak_slab[type=double,waterlogged=true]"}, nil)
	col := q.level.Blocks.Column(geom.ChunkPos{})
	if err := col.SetLevels(world.Glow, 2, &world.Levels{7}); err != nil {
		t.Fatal(err)
	}
	shown, spare, err := q.workers[0].disguise(q.levelOf(q.level).veil, &cell{}, col)
	if err != nil || spare == nil {
		t.Fatal("nothing was hidden:", err)
	}
	defer spare.Release()
	for i := range col.Sec {
		want, got := col.Sec[i], shown.Sec[i]
		want.Blocks, want.Kind, want.Single = got.Blocks, got.Kind, got.Single
		want.NonAir, want.WithFluid = 0, 0
		for at := range world.Volume {
			s := q.data.States[shown.StateAt(i, at)]
			if s.Flags&registry.Air == 0 {
				want.NonAir++
			}
			if s.Fluid != 0 {
				want.WithFluid++
			}
		}
		if got != want {
			t.Errorf("section %d is %+v, not %+v", i, got, want)
		}
	}
}

type counting struct {
	*publishtest.Tape
	lists *[]int
}

func (c *counting) AppendChunk(dst []byte, col *world.Column) ([]byte, error) {
	*c.lists = append(*c.lists, len(col.Entities))
	return c.Tape.AppendChunk(dst, col)
}

// TestChunksGoToSleepWhileTheyAreSent is for the race detector: whoever keeps the chunks marks them while workers write them for players.
func TestChunksGoToSleepWhileTheyAreSent(t *testing.T) {
	q := solidQuarry(t, oresOnly, nil, nil)
	col := q.level.Blocks.Column(geom.ChunkPos{})
	var both sync.WaitGroup
	both.Go(func() { col.Awake = !col.Awake })
	both.Go(func() {
		if got := new(hiding).copyOf(col); got.Pos != col.Pos || len(got.Sec) != len(col.Sec) || got.Heights != col.Heights {
			t.Error("the copy is another chunk")
		}
	})
	both.Wait()
}

func TestHiddenChestHasNoEntity(t *testing.T) {
	var lists []int
	q := solidQuarry(t, AntiXray{Enabled: true, Mode: 1, Hidden: []string{"chest"}, MaxHeight: 16, UpdateRadius: 2},
		map[geom.BlockPos]string{at(5, 5, 5): "chest", at(5, 20, 5): "chest", at(25, 5, 5): "chest", at(25, 20, 5): "chest"}, func(o *Options) {
			o.Codec = &counting{Tape: o.Codec.(*publishtest.Tape), lists: &lists}
		})
	col := q.level.Blocks.Column(geom.ChunkPos{})
	for _, y := range []int32{5, 20} {
		col.PutEntity(&world.BlockEntity{Pos: at(5, y, 5), Type: 1, Data: sign{"loot"}})
		q.level.Blocks.Column(geom.ChunkPos{X: 1}).PutEntity(&world.BlockEntity{Pos: at(25, y, 5), Type: 1, Data: sign{"loot"}})
	}
	q.join(q.level, 0, 0, 2)
	q.settled()
	listed := 0
	for _, n := range lists {
		listed += n
	}
	if listed != 2 || len(col.Entities) != 2 {
		t.Fatalf("%d block entities were sent for two chunks, the first has %d", listed, len(col.Entities))
	}
}

// keeping holds on to every frame that several players share.
type keeping struct {
	publishtest.Plain
	frames []*buf.Frame
}

func (k *keeping) Shared(worker int, packet []byte) (*buf.Frame, error) {
	f, err := k.Plain.Shared(worker, packet)
	f.Retain(1)
	k.frames = append(k.frames, f)
	return f, err
}

func TestTrustedPlayers(t *testing.T) {
	var boss entity.ID
	k := &keeping{}
	q := solidQuarry(t, AntiXray{Enabled: true, Mode: 2, Hidden: []string{"gold_ore"}, Replacements: []string{"stone"}, MaxHeight: 32, UpdateRadius: 2, Permission: true}, nil, func(o *Options) {
		o.Framer, o.Trusted = k, func(e *entity.Entity) bool { return e.ID == boss }
	})
	a, b := q.join(q.level, 0, 0, 2), q.join(q.level, 0, 0, 2)
	boss = b.body.ID
	q.settled()
	check := func(fakes bool) {
		t.Helper()
		if (q.compare(a) > 0) != fakes || q.compare(b) != 0 {
			t.Error("wrong blocks")
		}
	}
	check(true)
	batches := b.batches
	q.Refresh(q.level, geom.ChunkPos{})
	q.step()
	if b.batches != batches+1 {
		t.Error("nothing came again")
	}
	check(true)
	boss = 0
	q.step()
	if q.compare(b) != 0 {
		t.Error("known chunks changed")
	}
	q.checkBooks()
	held := 0
	for _, f := range k.frames {
		held += int(f.Refs.Load()) - 1
	}
	if held != len(q.cached) {
		t.Errorf("%d frames are held, %d are in the cache", held, len(q.cached))
	}
}

// With the plain test framer the frame and its original must be identical,
// even if the worker wrote a batch start in between.
type chunkLink struct {
	port.Link
	t            *testing.T
	count, fresh int
}

func (l *chunkLink) QueueChunk(f *buf.Frame, raw []byte) {
	l.count++
	if raw != nil {
		l.fresh++
		if !bytes.Equal(raw, f.B) {
			l.t.Error("chunk body was overwritten")
		}
	}
	l.Queue(f)
}

func TestOnlyTrustedPlayersSeeOres(t *testing.T) {
	for _, permission := range []bool{false, true} {
		t.Run(fmt.Sprint(permission), func(t *testing.T) {
			near, far := at(5, 5, 5), at(-37, 5, 5)
			var boss entity.ID
			rules := oresOnly
			rules.Permission = permission
			q := solidQuarry(t, rules, map[geom.BlockPos]string{near: "gold_ore", far: "gold_ore"}, func(o *Options) {
				o.Trusted = func(e *entity.Entity) bool { return e.ID == boss }
			})
			a, b := q.join(q.level, 0, 0, 2), q.join(q.level, 0, 0, 2)
			boss = b.body.ID
			ordinary, privileged := &chunkLink{Link: a.link, t: t}, &chunkLink{Link: b.link, t: t}
			a.Viewer.link, b.Viewer.link = ordinary, privileged
			want := q.stone
			if permission {
				want = q.ore
			}
			check := func(when string) {
				t.Helper()
				if x, y := a.chunks[near.Chunk()][near], b.chunks[near.Chunk()][near]; x != q.stone || y != want {
					t.Errorf("%s: %d and %d, not %d and %d", when, x, y, q.stone, want)
				}
			}
			q.settled()
			check("at first")
			batches := a.batches
			q.Refresh(q.level, near.Chunk())
			q.step()
			if check("sent again"); a.batches == batches {
				t.Error("nothing came again")
			}
			if ordinary.count == 0 || ordinary.fresh+privileged.fresh == 0 || (privileged.count == 0) != permission {
				t.Fatalf("wrong chunk path: ordinary %d, privileged %d", ordinary.count, privileged.count)
			}
			boss = 0
			q.moveTo(q.level, b.body, -5, 0)
			q.settled()
			if got := b.chunks[far.Chunk()][far]; got != q.stone {
				t.Errorf("%d after the trust is gone, not stone", got)
			}
		})
	}
}

func TestTrustedPlayersGetWhatCanBeSent(t *testing.T) {
	q := solidQuarry(t, AntiXray{Enabled: true, Mode: 1, Hidden: []string{"gold_ore"}, MaxHeight: 16, UpdateRadius: 2, Permission: true}, map[geom.BlockPos]string{at(5, 5, 5): "gold_ore"}, func(o *Options) {
		o.Trusted = func(*entity.Entity) bool { return true }
	})
	tries, home := 0, geom.ChunkPos{}
	q.tape.Refuse = func(m out.Message) error {
		if c, ok := m.(*publishtest.Chunk); ok && c.Blocks[at(5, 5, 5)] == q.ore {
			tries++
			return errors.New("too large")
		}
		return nil
	}
	c := q.join(q.level, 0, 0, 2)
	q.settled()
	if c.chunks[home][at(5, 5, 5)] != q.stone {
		t.Fatal("no disguise instead of the chunk")
	}
	q.Refresh(q.level, home)
	batches := c.batches
	for range 5 {
		q.step()
	}
	if c.batches != batches+1 || tries != 1 {
		t.Errorf("%d batches, %d tries", c.batches-batches, tries)
	}
	q.tape.Refuse = nil
	q.level.Blocks.Set(at(9, 5, 5), q.obsidian)
	q.Refresh(q.level, home)
	q.step()
	if got := c.chunks[home][at(5, 5, 5)]; got != q.ore {
		t.Errorf("%d after a change, not the ore", got)
	}
	q.checkBooks()
}

func TestTrustedPlayersWaitForLight(t *testing.T) {
	rules := oresOnly
	rules.Permission = true
	q := solidQuarry(t, rules, nil, func(o *Options) { o.Trusted = func(*entity.Entity) bool { return true } })
	home := q.level.Blocks.Column(geom.ChunkPos{})
	home.Unlit()
	c := q.join(q.level, 0, 0, 2)
	for range 5 {
		q.step()
	}
	if c.chunks[home.Pos] != nil || c.missing != 1 {
		t.Errorf("%d chunks are missing, not the dark one", c.missing)
	}
	home.Relit()
	q.step()
	if c.chunks[home.Pos] == nil {
		t.Error("the chunk does not come with its light")
	}
}

func TestDisguisesCountTowardsTheLimit(t *testing.T) {
	for _, trusted := range []bool{false, true} {
		t.Run(fmt.Sprint(trusted), func(t *testing.T) {
			q := solidQuarry(t, AntiXray{Enabled: true, Mode: 2, Hidden: []string{"gold_ore"}, Replacements: []string{"stone"}, MaxHeight: 32, UpdateRadius: 2, Permission: true}, nil, func(o *Options) {
				o.Trusted = func(*entity.Entity) bool { return trusted }
			})
			used := q.used()
			c := q.join(q.level, 0, 0, 3)
			c.Answered(64)
			most, want := 0, maxEncodes/2
			if trusted {
				want = maxEncodes
			}
			for range 10 {
				before := len(c.chunks)
				q.step()
				most = max(most, len(c.chunks)-before)
			}
			if most != want || c.missing != 0 {
				t.Errorf("%d chunks in one tick, %d are missing", most, c.missing)
			}
			if now := q.used(); now != used {
				t.Errorf("%d bytes were not given back", now-used)
			}
			batches := c.batches
			for p := range q.saved {
				q.Refresh(q.level, p)
			}
			for range 10 {
				q.step()
			}
			if n := c.batches - batches; n != len(q.saved) {
				t.Errorf("%d of %d chunks came again", n, len(q.saved))
			}
			if fakes := q.compare(c); trusted != (fakes == 0) {
				t.Errorf("%d blocks are hidden", fakes)
			}
			w, l := &q.workers[0], q.levels[0]
			home := l.cells[geom.ChunkPos{}]
			home.chunk.old, w.encoded = true, maxEncodes+1 // a disguise can go beyond the limit
			if w.chunk(l, home) != nil || w.real(l, home) != nil {
				t.Error("a chunk was encoded beyond the limit")
			}
		})
	}
}

func TestDeepDisguisesCountMore(t *testing.T) {
	q := newQuarry(t, simple(), 1, AntiXray{Enabled: true, Mode: 2, Hidden: []string{"gold_ore"}, Replacements: []string{"stone"}, MaxHeight: 64}, nil)
	states, _ := world.NewStates(q.data)
	dim := &world.Dimension{Key: "minecraft:overworld", Sections: 24, MinY: -64}
	dim.Bind(q.slots, states)
	v, w, col := q.veilOf(&tick.Level{Dim: dim, Blocks: world.New(dim)}), &q.workers[0], dim.NewColumn(geom.ChunkPos{})
	var cells [world.Volume]uint16
	for i := range cells {
		cells[i] = uint16(q.stone)
	}
	for i, want := range []int{1, 1, 1, 1, 2, 2, 2, 2, 2, 2} { // two sections are above the limit
		if err := col.Fill(i+1, &cells); err != nil {
			t.Fatal(err)
		}
		w.encoded = 0
		_, spare, err := w.disguise(v, &cell{}, col)
		if err != nil {
			t.Fatal(err)
		}
		spare.Release()
		if w.encoded != want {
			t.Errorf("%d sections count as %d chunks, not %d", i+1, w.encoded, want)
		}
	}
}

func TestManyWorkersDisguise(t *testing.T) {
	q := newQuarry(t, simple(), 4, AntiXray{Enabled: true, Mode: 2, Hidden: []string{"gold_ore", "obsidian"}, Replacements: []string{"stone"}, MaxHeight: 32, UpdateRadius: 2}, nil)
	for z := int32(-4); z <= 4; z++ {
		for x := int32(-4); x <= 4; x++ {
			q.put(geom.ChunkPos{X: x, Z: z})
		}
	}
	for i := range 4 * viewersPerItem {
		q.join(q.level, float64(i%4)*20-30, 0, 2)
	}
	q.settled()
	for _, c := range q.clients[:4] {
		if q.compare(c) == 0 {
			t.Error("nothing was hidden")
		}
	}
}

type narrow struct {
	world.Slots
	left int // slots until the memory is full, negative for no limit
}

func (n *narrow) Alloc(c world.Class) world.Ref {
	if n.left == 0 {
		return 0
	}
	n.left--
	return n.Slots.Alloc(c)
}

func TestNoMemoryForADisguise(t *testing.T) {
	d := simple()
	q := newQuarry(t, d, 1, AntiXray{Enabled: true, Mode: 2, Hidden: []string{"gold_ore", "obsidian"}, Replacements: []string{"stone"}, MaxHeight: 32, UpdateRadius: 2}, nil)
	n := &narrow{Slots: q.slots, left: -1}
	states, _ := world.NewStates(d)
	dim := &world.Dimension{Key: "minecraft:overworld", Sections: 3, MinY: -16, SkyLight: true}
	dim.Bind(n, states)
	q.level = &tick.Level{Dim: dim, Blocks: world.New(dim), Ents: publishtest.NewStore()}
	q.tick.Levels[0] = q.level
	q.put(geom.ChunkPos{})
	col := q.level.Blocks.Column(geom.ChunkPos{})
	before := col.Rev
	used := q.used()
	c := q.join(q.level, 0, 0, 2)
	for range 5 {
		n.left = 1 // enough for the first section
		q.step()
	}
	if len(c.chunks) != 0 || q.log.errors != 1 {
		t.Fatal(len(c.chunks), "chunks,", q.log.errors, "errors")
	}
	if now := q.used(); now != used {
		t.Errorf("%d bytes were not given back", now-used)
	}
	n.left = -1
	q.step()
	if len(c.chunks) != 1 || q.compare(c) == 0 {
		t.Fatal("the chunk did not come")
	}
	if col.Rev != before || q.levels[0].cells[geom.ChunkPos{}].chunk.failed {
		t.Fatal("the world changed")
	}
}
