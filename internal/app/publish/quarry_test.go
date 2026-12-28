package publish

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/publish/publishtest"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block/blocktest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

func eachVersion(t *testing.T, f func(t *testing.T, d *registry.Data)) {
	t.Run("test", func(t *testing.T) { d := blocktest.New(); d.Entities = testData().Entities; f(t, d) })
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		return
	}
	for _, v := range []string{"1.21.11", "26.1.2", "26.2", "26.3", "26.4.1"} {
		t.Run(v, func(t *testing.T) {
			d := readPack(t, filepath.Join(dir, v))
			d.Entities = testData().Entities
			f(t, d)
		})
	}
}

type quarry struct {
	*rig
	data                                      *registry.Data
	level                                     *tick.Level
	rules                                     AntiXray
	saved                                     map[geom.ChunkPos]*[2 + 1][world.Volume]uint16
	told                                      map[geom.BlockPos]bool // what clients may know although it is covered
	stone, ore, chest, slab, planks, obsidian registry.State
}

func (q *quarry) state(name string) registry.State {
	s, err := q.data.ParseState(name)
	if err != nil {
		q.Fatal(err)
	}
	return s
}

const quarrySections = 3

func newQuarry(t testing.TB, d *registry.Data, workers int, rules AntiXray, change func(*Options)) *quarry {
	q := &quarry{data: d, rules: rules, saved: map[geom.ChunkPos]*[3][world.Volume]uint16{}, told: map[geom.BlockPos]bool{}}
	q.rig = newRig(t, workers, func(o *Options) {
		o.Data = d
		o.AntiXray = func(*tick.Level) AntiXray { return rules }
		if change != nil {
			change(o)
		}
	})
	states, err := world.NewStates(d)
	if err != nil {
		t.Fatal(err)
	}
	dim := &world.Dimension{Key: key.MC("overworld"), Sections: quarrySections, MinY: -16, SkyLight: true}
	if r := d.Reg["minecraft:dimension_type"]; r != nil {
		dim.Type = r.ID("minecraft:overworld")
	}
	if err := dim.Bind(q.slots, states); err != nil {
		t.Fatal(err)
	}
	q.level = &tick.Level{Dim: dim, Blocks: world.New(dim), Ents: publishtest.NewStore()}
	q.tick.Levels = append(q.tick.Levels, q.level)
	q.stone, q.ore, q.chest, q.slab, q.planks, q.obsidian = q.state("stone"), q.state("gold_ore"), q.state("chest"), q.state("oak_slab"), q.state("oak_planks"), q.state("obsidian")
	return q
}

func (q *quarry) random() registry.State {
	switch n := q.rand.IntN(100); {
	case n < 70:
		return q.stone
	case n < 85:
		return q.ore
	case n < 88:
		return q.chest
	case n < 90:
		return q.slab
	case n < 92:
		return q.planks
	case n < 95:
		return q.obsidian
	}
	return 0
}

func (q *quarry) put(p geom.ChunkPos) {
	col := q.level.Dim.NewColumn(p)
	cells := q.saved[p]
	if cells == nil {
		cells = new([3][world.Volume]uint16)
		for s := range cells {
			for i := range cells[s] {
				cells[s][i] = uint16(q.random())
			}
		}
	}
	for s := range cells {
		if err := col.Fill(s+1, &cells[s]); err != nil {
			q.Fatal(err)
		}
	}
	if err := q.level.Blocks.(*world.World).Add(col); err != nil {
		q.Fatal(err)
	}
	col.Relit()
}

func (q *quarry) drop(p geom.ChunkPos) {
	col := q.level.Blocks.Column(p)
	cells := new([3][world.Volume]uint16)
	for s := range cells {
		col.Blocks(s + 1).Unpack(cells[s][:])
	}
	q.saved[p] = cells
	q.level.Blocks.(*world.World).Remove(p)
}

func (q *quarry) solid(p geom.BlockPos) bool {
	s, ok := q.level.Blocks.Get(p)
	return !ok || q.data.States[s].Flags&registry.SolidRender != 0
}

func (q *quarry) buried(p geom.BlockPos) bool {
	for _, d := range [6]geom.BlockPos{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}, {Z: 1}, {Z: -1}} {
		if !q.solid(geom.BlockPos{X: p.X + d.X, Y: p.Y + d.Y, Z: p.Z + d.Z}) {
			return false
		}
	}
	return true
}

func (q *quarry) around(p geom.BlockPos, f func(geom.BlockPos)) {
	for _, d := range q.levels[0].veil.reach {
		if at := (geom.BlockPos{X: p.X + d.X, Y: p.Y + d.Y, Z: p.Z + d.Z}); at.Y >= -16 && at.Y < 32 {
			f(at)
		}
	}
}

func (q *quarry) tell(p geom.BlockPos) {
	if len(q.levels) > 0 {
		q.around(p, func(at geom.BlockPos) { q.told[at] = true })
	}
}

func (q *quarry) limit() int32 { return int32(q.rules.MaxHeight >> 4 << 4) }

// compare checks what a client believes against a slow and simple idea of what it may believe.
func (q *quarry) compare(c *client) (fakes int) {
	q.Helper()
	bad := 0
	for at, blocks := range c.chunks {
		for y := int32(-16); y < 32; y++ {
			for z := range int32(16) {
				for x := range int32(16) {
					p := geom.BlockPos{X: at.X<<4 + x, Y: y, Z: at.Z<<4 + z}
					real, _ := q.level.Blocks.Get(p)
					if !q.solid(p) || !q.buried(p) {
						q.told[p] = true
					} else if k := q.levels[0].veil.kinds[real]; q.rules.Mode == 1 && !c.trusted && blocks[p] == real && real != q.fill(y) && k&secret != 0 && y < q.limit() && !q.told[p] {
						q.Fatalf("client %d learned of %d at %v", c.link.Num, real, p)
					}
					if got := blocks[p]; got != real {
						fakes++
						if k := q.levels[0].veil.kinds[real]; y >= q.limit() || k&secret == 0 || !q.buried(p) {
							if bad++; bad < 5 {
								q.Errorf("client %d has %d at %v, not %d (buried %v)", c.link.Num, got, p, real, q.buried(p))
							}
						}
						if !c.mask(p) && !c.trusted {
							q.Errorf("the mask does not know %v", p)
						}
					}
				}
			}
		}
	}
	if bad > 0 {
		q.Fatalf("%d wrong blocks", bad)
	}
	return fakes
}

func (c *client) mask(p geom.BlockPos) bool {
	l := c.levels[0]
	return l.cells[p.Chunk()].mask.has(p)
}

// checkFrames looks at every chunk that was encoded in this tick.
func (q *quarry) checkFrames(record []out.Message) {
	q.Helper()
	for _, m := range record {
		m, ok := m.(*publishtest.Chunk)
		if !ok {
			continue
		}
		for y := int32(-16); y < q.limit(); y++ {
			for z := range int32(16) {
				for x := range int32(16) {
					p := geom.BlockPos{X: m.Pos.X<<4 + x, Y: y, Z: m.Pos.Z<<4 + z}
					real, _ := q.level.Blocks.Get(p)
					if q.levels[0].veil.kinds[real]&secret == 0 || !q.buried(p) {
						continue
					}
					if q.rules.Mode == 1 && m.Blocks[p] != q.fill(y) {
						q.Fatalf("a new frame has %d at %v", m.Blocks[p], p)
					}
				}
			}
		}
	}
}

func (q *quarry) fill(y int32) registry.State {
	if y < 0 {
		if s, err := q.data.ParseState("deepslate"); err == nil {
			return s
		}
	}
	return q.stone
}

func simple() *registry.Data {
	d := blocktest.New()
	d.Entities = testData().Entities
	return d
}

// solidQuarry is stone from y -16 to 31 except for the given blocks.
func solidQuarry(t testing.TB, rules AntiXray, blocks map[geom.BlockPos]string, change func(*Options)) *quarry {
	q := newQuarry(t, simple(), 1, rules, change)
	for z := int32(-3); z <= 3; z++ {
		for x := int32(-3); x <= 3; x++ {
			cells := new([3][world.Volume]uint16)
			for s := range cells {
				for i := range cells[s] {
					cells[s][i] = uint16(q.stone)
				}
			}
			q.saved[geom.ChunkPos{X: x, Z: z}] = cells
		}
	}
	for p, name := range blocks {
		up := p.Y + 16
		q.saved[p.Chunk()][up>>4][int(up&15)<<8|int(p.Z&15)<<4|int(p.X&15)] = uint16(q.state(name))
	}
	for p := range q.saved {
		q.put(p)
	}
	return q
}

// used returns how much memory outside of the heap is taken.
func (q *quarry) used() int64 {
	a := q.slots.(*offheap.Arena[world.Class, world.Ref])
	a.Reclaim()
	return a.Stats().Used
}

func at(x, y, z int32) geom.BlockPos { return geom.BlockPos{X: x, Y: y, Z: z} }

// mark makes all clients wrong about places, as if they had got their chunks in disguise.
func (q *quarry) mark(places ...geom.BlockPos) {
	q.Helper()
	l := q.levels[0]
	for _, p := range places {
		c := l.cells[p.Chunk()]
		if c.mask == nil {
			c.mask = &mask{veil: l.veil, wrong: make([]*world.Cells, l.veil.top+1)}
			for i, d := range sides {
				c.mask.beside[i] = l.veil.full(geom.ChunkPos{X: c.pos.X + d.X, Z: c.pos.Z + d.Z})
			}
		}
		up := p.Y - l.veil.lowest
		i := int(up>>4) + 1
		if c.mask.wrong[i] == nil {
			c.mask.wrong[i] = new(world.Cells)
		}
		setBit(c.mask.wrong[i], int(up&15)<<8|int(p.Z&15)<<4|int(p.X&15))
		for _, who := range q.clients {
			if who.chunks[p.Chunk()] != nil {
				who.chunks[p.Chunk()][p] = q.stone
			}
		}
	}
}

// usual are the settings that a server has from the start, but switched on.
var usual = AntiXray{Enabled: true, Mode: 1, MaxHeight: 64, UpdateRadius: 2,
	Hidden: []string{"copper_ore", "deepslate_copper_ore", "raw_copper_block", "gold_ore", "deepslate_gold_ore", "iron_ore", "deepslate_iron_ore",
		"raw_iron_block", "coal_ore", "deepslate_coal_ore", "lapis_ore", "deepslate_lapis_ore", "mossy_cobblestone", "obsidian",
		"chest", "diamond_ore", "deepslate_diamond_ore", "redstone_ore", "deepslate_redstone_ore", "clay", "emerald_ore",
		"deepslate_emerald_ore", "ender_chest"},
	Replacements: []string{"stone", "oak_planks", "deepslate"}}

func readPack(t testing.TB, path string) *registry.Data {
	d, err := versionpack.Load(versionpack.Options{Pack: path + ".gvp", Bundle: path + ".gvpd"})
	if err != nil {
		t.Fatal(err)
	}
	return d
}
