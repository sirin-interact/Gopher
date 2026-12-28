package publish

import (
	"fmt"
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

type noted struct {
	testLog
	warnings []string
}

func (n *noted) Warnf(f string, a ...any) { n.warnings = append(n.warnings, fmt.Sprintf(f, a...)) }

func TestVersions(t *testing.T) {
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	for _, v := range []string{"1.21.11", "26.1.2", "26.2", "26.3", "26.4.1"} {
		d := readPack(t, filepath.Join(dir, v))
		state := func(name string) registry.State {
			s, err := d.ParseState(name)
			if err != nil {
				t.Fatal(err)
			}
			return s
		}
		for _, dim := range []struct{ name, high, low string }{{"overworld", "stone", "deepslate"}, {"the_nether", "netherrack", "netherrack"}, {"the_end", "end_stone", "end_stone"}} {
			for mode := 1; mode <= 3; mode++ {
				t.Run(fmt.Sprint(v, " ", dim.name, " ", mode), func(t *testing.T) {
					a := usual
					a.Mode = mode
					log := &noted{testLog: testLog{TB: t}}
					r := newRig(t, 1, func(o *Options) {
						o.Data, o.Log, o.AntiXray = d, log, func(*tick.Level) AntiXray { return a }
					})
					states, err := world.NewStates(d)
					if err != nil {
						t.Fatal(err)
					}
					w := &world.Dimension{Key: key.MC(dim.name), Type: d.ID("minecraft:dimension_type", key.MC(dim.name)), MinY: -64, Sections: 24}
					if err := w.Bind(r.slots, states); err != nil {
						t.Fatal(err)
					}
					l := &tick.Level{Dim: w, Blocks: world.New(w), Ents: publishtest.NewStore()}
					r.tick.Levels = append(r.tick.Levels, l)
					for z := int32(-3); z <= 3; z++ {
						for x := int32(-3); x <= 3; x++ {
							c := w.NewColumn(geom.ChunkPos{X: x, Z: z})
							for i := 1; i <= 10; i++ {
								var cells [world.Volume]uint16
								for at := range cells {
									if cells[at] = uint16(state("stone")); at%7 == 0 {
										cells[at] = uint16(state("diamond_ore"))
									}
								}
								if err := c.Fill(i, &cells); err != nil {
									t.Fatal(err)
								}
							}
							if err := l.Blocks.(*world.World).Add(c); err != nil {
								t.Fatal(err)
							}
							c.Relit()
						}
					}
					c := r.join(l, 8, 8, 2)
					r.settled()
					seen := map[registry.State]int{}
					for p, s := range c.chunks[geom.ChunkPos{}] {
						real, _ := l.Blocks.Get(p)
						if p.Y >= 64 || p.Y == -64 {
							if s != real {
								t.Fatalf("%d at %v", s, p)
							}
							continue
						}
						seen[s]++
						if mode > 1 {
							continue
						}
						want := real
						if real == state("diamond_ore") {
							if want = state(dim.high); p.Y < 0 {
								want = state(dim.low)
							}
						}
						if s != want {
							t.Fatalf("%d at %v, not %d", s, p, want)
						}
					}
					if mode > 1 && seen[state("stone")] != 0 || mode == 2 && len(seen) != 21 {
						t.Errorf("%d kinds of blocks: %v", len(seen), seen)
					}
					hole := geom.BlockPos{X: 0, Y: 20, Z: 0}
					l.Blocks.Set(hole, 0)
					r.step()
					for _, o := range []geom.BlockPos{{X: 1}, {X: -1}, {X: 2}, {X: -1, Z: -1}, {Y: 1}, {Y: -2}, {Z: -1}} {
						p := geom.BlockPos{X: hole.X + o.X, Y: hole.Y + o.Y, Z: hole.Z + o.Z}
						real, _ := l.Blocks.Get(p)
						if s := c.chunks[p.Chunk()][p]; s != real {
							t.Errorf("%d at %v, not %d", s, p, real)
						}
					}
					if len(log.warnings) > 0 || log.errors > 0 {
						t.Error(log.warnings, log.errors)
					}
				})
			}
		}
	}
}
