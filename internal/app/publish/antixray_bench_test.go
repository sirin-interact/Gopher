package publish

import (
	"fmt"
	"hash/maphash"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/publish/publishtest"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func BenchmarkReplace(b *testing.B) {
	for _, mode := range []int{2, 3} {
		for _, count := range []int{32, 256, 2048, world.Volume} {
			b.Run(fmt.Sprintf("mode_%d/%d_blocks", mode, count), func(b *testing.B) {
				var wrong world.Cells
				for i := range count {
					wrong.Add(i * 7919 % world.Volume)
				}
				v := veil{mixed: make([]uint16, 21), layers: mode == 3, seed: maphash.MakeSeed()}
				for i := range v.mixed {
					v.mixed[i] = uint16(i + 1)
				}
				var cells [world.Volume]uint16
				b.ReportAllocs()
				for b.Loop() {
					v.replace(&cells, &wrong, geom.ChunkPos{X: -7, Z: 11}, 3)
				}
			})
		}
	}
}

func BenchmarkDisguise(b *testing.B) {
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		b.Skip("GOPHER_PACK_DIR is not set")
	}
	d := readPack(b, filepath.Join(dir, "26.4.1"))
	for mode := 1; mode <= 3; mode++ {
		b.Run(fmt.Sprint("mode ", mode), func(b *testing.B) {
			rules := usual
			rules.Mode = mode
			r := newRig(b, 1, func(o *Options) { o.Data, o.AntiXray = d, func(*tick.Level) AntiXray { return rules } })
			states, err := world.NewStates(d)
			if err != nil {
				b.Fatal(err)
			}
			dim := &world.Dimension{Key: key.MC("overworld"), Sections: 24, MinY: -64, SkyLight: true, Type: d.Reg["minecraft:dimension_type"].ID("minecraft:overworld")}
			if err := dim.Bind(r.slots, states); err != nil {
				b.Fatal(err)
			}
			l := &tick.Level{Dim: dim, Blocks: world.New(dim), Ents: publishtest.NewStore()}
			for z := int32(-1); z <= 1; z++ {
				for x := int32(-1); x <= 1; x++ {
					col := dim.NewColumn(geom.ChunkPos{X: x, Z: z})
					landscape(b, d, col)
					if err := l.Blocks.(*world.World).Add(col); err != nil {
						b.Fatal(err)
					}
				}
			}
			v, c, w := r.levelOf(l).veil, &cell{}, &r.workers[0]
			b.ReportAllocs()
			for n := 1; b.Loop(); n++ {
				_, spare, err := w.disguise(v, c, l.Blocks.Column(c.pos))
				if err != nil {
					b.Fatal(err)
				}
				if spare.Release(); n%16 == 0 {
					r.slots.Reclaim()
				}
			}
		})
	}
}

func landscape(b testing.TB, d *registry.Data, col *world.Column) {
	s := func(n string) uint16 {
		v, err := d.ParseState(n)
		if err != nil {
			b.Fatal(err)
		}
		return uint16(v)
	}
	stone, deep := s("stone"), s("deepslate")
	stones := []uint16{s("andesite"), s("granite"), s("diorite"), s("dirt"), s("gravel"), s("tuff")}
	ores := [2][]uint16{{s("deepslate_iron_ore"), s("deepslate_gold_ore"), s("deepslate_redstone_ore"), s("deepslate_diamond_ore"), s("deepslate_lapis_ore"), s("deepslate_copper_ore")},
		{s("coal_ore"), s("iron_ore"), s("copper_ore"), s("gold_ore"), s("lapis_ore"), s("redstone_ore")}}
	hash := func(x, y, z, k int32) uint32 {
		h := uint32(x)*0x9E3779B1 ^ uint32(y)*0x85EBCA77 ^ uint32(z)*0xC2B2AE3D ^ uint32(k)*0x27D4EB2F
		h ^= h >> 15
		h *= 0x2C1B3C6D
		return h ^ h>>12
	}
	var cells [world.Volume]uint16
	for i := 1; i <= 9; i++ {
		for at := range cells {
			x, y, z := col.Pos.X<<4+int32(at&15), int32(i-1)<<4-64+int32(at>>8), col.Pos.Z<<4+int32(at>>4&15)
			v := stone
			if y < 0 {
				v = deep
			}
			if h := hash(x>>2, y>>2, z>>2, 1); h%100 < 14 {
				v = stones[h>>8%uint32(len(stones))]
			}
			if h := hash(x>>1, y>>1, z>>1, 2); h%100 < 4 && hash(x, y, z, 3)%3 > 0 {
				k := 0
				if y >= 0 {
					k = 1
				}
				v = ores[k][h>>8%6]
			}
			fx, fy, fz := float64(x), float64(y), float64(z)
			if n := math.Sin(fx/9+fy/13) + math.Sin(fz/11-fy/7) + math.Sin((fx+fz)/17); n > 1.7 {
				v = 0
			}
			if y >= 70 {
				v = 0
			}
			cells[at] = v
		}
		if err := col.Fill(i, &cells); err != nil {
			b.Fatal(err)
		}
	}
}

// hiddenCrowd is a crowd above ground in which every 31st block is an ore.
func hiddenCrowd(tb testing.TB, mode int) *quarry {
	q := newQuarry(tb, simple(), 4, AntiXray{Enabled: mode > 0, Mode: mode, Hidden: []string{"gold_ore", "obsidian"}, Replacements: []string{"stone", "oak_planks"}, MaxHeight: 32, UpdateRadius: 2}, func(o *Options) {
		o.Codec, o.Network = &thin{}, wires{}
	})
	for z := int32(-7); z <= 12; z++ {
		for x := int32(-7); x <= 12; x++ {
			cells := new([3][4096]uint16)
			for s := range cells {
				for i := range cells[s] {
					if cells[s][i] = uint16(q.stone); i*7919%31 == 0 {
						cells[s][i] = uint16(q.ore)
					}
				}
			}
			q.saved[geom.ChunkPos{X: x, Z: z}] = cells
			q.put(geom.ChunkPos{X: x, Z: z})
		}
	}
	for i := range 50 {
		e := q.spawn(q.level, playerType, float64(i%10)*9.6, float64(i/10)*19)
		v := q.Add(&wire{id: uint32(i)}, e, 6)
		v.Answered(64)
		v.Enter(q.level)
	}
	for range 200 {
		q.publish()
		for _, v := range q.viewers {
			v.Answered(64)
		}
	}
	return q
}

func edit(q *quarry, n int) {
	a, _ := q.data.ParseState("redstone_wire")
	for i := range int32(1000) {
		q.level.Blocks.Set(geom.BlockPos{X: i % 90, Y: 5 + i/90%8, Z: i * 7 % 90}, a+registry.State(n%2))
	}
}

func TestHidingDoesNotAllocate(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector allocates")
	}
	for mode := 1; mode <= 3; mode++ {
		q := hiddenCrowd(t, mode)
		n := 0
		turn := func() { n++; edit(q, n); q.publish() }
		for range 200 {
			turn()
		}
		if a := testing.AllocsPerRun(100, turn); a != 0 {
			t.Errorf("mode %d: %v allocations per tick", mode, a)
		}
	}
}

func BenchmarkHidingChanges(b *testing.B) {
	for mode := range 4 {
		b.Run(fmt.Sprint("mode ", mode), func(b *testing.B) {
			q := hiddenCrowd(b, mode)
			n := 0
			b.ReportAllocs()
			for b.Loop() {
				n++
				edit(q, n)
				q.publish()
			}
		})
	}
}
