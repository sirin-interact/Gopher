package chunks_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/building"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// collected are the structures whose rules were measured on the collected samples and that are right in all of them.
var collected = []string{
	"ocean_ruin_warm", "ocean_ruin_cold", "shipwreck", "shipwreck_beached", "desert_pyramid",
	"ruined_portal", "ruined_portal_desert", "ruined_portal_jungle", "ruined_portal_swamp", "ruined_portal_mountain", "ruined_portal_ocean", "ruined_portal_nether",
	"igloo", "stronghold",
}

// sample is a structure that the game made in land of its own, in a world with structures and nothing else.
type sample struct {
	Kind, Dim, Prefix string
	Seed              int64
}

func samples(tb testing.TB, split string) map[string][]sample {
	tb.Helper()
	f, err := os.Open(filepath.Join(oracle.Dir(tb), "collect", "structures", version+"-"+split+".jsonl"))
	if err != nil {
		tb.Skip(err)
	}
	defer f.Close()
	l := map[string][]sample{}
	in := bufio.NewScanner(f)
	in.Buffer(nil, 1<<20)
	for in.Scan() {
		var s sample
		if err := json.Unmarshal(in.Bytes(), &s); err != nil {
			tb.Fatal(err)
		}
		l[s.Kind] = append(l[s.Kind], s)
	}
	return l
}

// TestCollectedStructures compares them in natural land. The seeds of "measure" are those on which the rules were found, those of "score" were
// only looked at afterwards.
func TestCollectedStructures(t *testing.T) {
	d := data(t)
	for _, split := range []string{"measure", "score"} {
		all := samples(t, split)
		kinds := collected
		if only := os.Getenv("KIND"); only != "" { // while the rule of one is looked for
			kinds = strings.Split(only, ",")
		}
		for _, kind := range kinds {
			l := all[kind]
			if testing.Short() {
				l = l[:min(len(l), 6)]
			}
			t.Run(split+"/"+kind, func(t *testing.T) {
				t.Parallel()
				var wrong differences
				var m *chunks.Maker
				n, last, ticks := 0, int64(-1), 0
				for _, s := range l {
					if s.Seed != last {
						o := options(t, s.Dim, "bare")
						o.Seed, o.Structures = s.Seed, setsOf(t, "")
						g, err := chunks.New(o)
						if err != nil {
							t.Fatal(err)
						}
						if m, err = g.NewMaker(); err != nil {
							t.Fatal(err)
						}
						last = s.Seed
					}
					if why := beside[s.Prefix[strings.LastIndexByte(s.Prefix, '/')+1:]]; why != "" {
						t.Logf("%s is left out: %s", s.Prefix, why)
						continue
					}
					built, before := s.Prefix+"-built.bin", wrong.n
					chunksOf := places(t, built)
					only := around(m, kind, chunksOf)
					kept, area := map[[2]int32]things{}, newArea(m, chunksOf)
					oracle.Each(t, built, func(w *oracle.Chunk) {
						at := [2]int32{w.X, w.Z}
						area.hold(held{at: at, want: &oracle.Chunk{X: w.X, Z: w.Z, Bottom: w.Bottom, States: slices.Clone(w.States)}})
						area.use(at,
							func(k [2]int32, c *feature.Chunk) { kept[k] = only.things(c) },
							func(h held, c *feature.Chunk) {
								n += only.forget(h.want, c.States)
								wrong.look(d, h.want, c.States)
							})
					})
					if wrong.n > before {
						t.Logf("%s: %d blocks", s.Prefix, wrong.n-before)
					}
					ticks += compareLines(t, data(t), only.lines(lines(filepath.Join(where, s.Prefix+"-things.txt.gz"))), kept, nil, ridden)
				}
				wrong.report(t, n)
				if ticks > 0 {
					t.Errorf("%d blocks are looked at again in only one of the two", ticks)
				}
				t.Logf("%d places, %d blocks compared", len(l), n)
			})
		}
	}
}

// beside are samples in which something else, that is not made yet or not right, reaches into the structure.
var beside = map[string]string{
	"stronghold-s102-x-291-z70":        "a block of the land is gravel in the game and dirt here",
	"igloo-s104-x173-z-1366":           "one block of the ground is gravel in the game and dirt in ours, with and without the igloo",
	"ocean_ruin_warm-s102-x-276-z-295": "a monument stands against it, which is not in our world",
}

// region is what belongs to one kind of structure in a sample: the columns of its pieces and those beside them, without the boxes of others.
type region struct{ mine, others []building.Box }

// around finds the region of a kind in some chunks.
func around(m *chunks.Maker, kind string, of [][2]int32) (r region) {
	wide := int32(1)
	if strings.HasPrefix(kind, "ruined_portal") {
		wide = 14 // the ground changes that far away
	}
	x0, z0, x1, z1 := of[0][0], of[0][1], of[0][0], of[0][1]
	for _, c := range of {
		x0, z0, x1, z1 = min(x0, c[0]), min(z0, c[1]), max(x1, c[0]), max(z1, c[1])
	}
	for z := z0 - 8; z <= z1+8; z++ {
		for x := x0 - 8; x <= x1+8; x++ {
			for _, s := range m.Starts(x, z) {
				for _, p := range s.Pieces {
					b := p.Box()
					if s.ID == "minecraft:"+kind {
						r.mine = append(r.mine, building.Box{X0: b.X0 - wide, Y0: b.Y0, Z0: b.Z0 - wide, X1: b.X1 + wide, Y1: b.Y1, Z1: b.Z1 + wide})
						continue
					}
					b.X0, b.Y0, b.Z0, b.X1, b.Y1, b.Z1 = b.X0-1, b.Y0-1, b.Z0-1, b.X1+1, b.Y1+1, b.Z1+1
					if strings.Contains(s.ID, "ruined_portal") {
						b.X0, b.Z0, b.X1, b.Z1, b.Y0 = b.X0-13, b.Z0-13, b.X1+13, b.Z1+13, b.Y0-10
					}
					if s.ID == "minecraft:ancient_city" {
						b.X0, b.Y0, b.Z0, b.X1, b.Y1, b.Z1 = b.X0-16, b.Y0-16, b.Z0-16, b.X1+16, b.Y1+16, b.Z1+16 // its sculk grows that far
					}
					if strings.Contains(s.ID, "shipwreck") || strings.Contains(s.ID, "ocean_ruin") {
						b.Y0, b.Y1 = math.MinInt32, math.MaxInt32 // they find their height later
					}
					r.others = append(r.others, b)
				}
			}
		}
	}
	return r
}

func (r region) has(x, y, z int32) bool {
	return slices.ContainsFunc(r.mine, func(b building.Box) bool { return x >= b.X0 && x <= b.X1 && z >= b.Z0 && z <= b.Z1 }) &&
		!slices.ContainsFunc(r.others, func(b building.Box) bool {
			return x >= b.X0 && x <= b.X1 && z >= b.Z0 && z <= b.Z1 && y >= b.Y0 && y <= b.Y1
		})
}

// forget makes all blocks of a chunk of the game that are not in the region the same as ours, and returns how many are left.
func (r region) forget(want *oracle.Chunk, ours []uint16) (left int) {
	here := func(l []building.Box) (in []building.Box) {
		for _, b := range l {
			if b.X1 >= want.X*16 && b.X0 <= want.X*16+15 && b.Z1 >= want.Z*16 && b.Z0 <= want.Z*16+15 {
				in = append(in, b)
			}
		}
		return in
	}
	of := region{here(r.mine), here(r.others)}
	if len(of.mine) == 0 {
		copy(want.States, ours)
		return 0
	}
	for i := range want.States {
		if of.has(want.X*16+int32(i&15), want.Bottom+int32(i>>8), want.Z*16+int32(i>>4&15)) {
			left++
		} else {
			want.States[i] = ours[i]
		}
	}
	return left
}

// things returns what a chunk of ours has in the region.
func (r region) things(c *feature.Chunk) (k things) {
	for _, t := range c.Tiles {
		if r.has(t.X, t.Y, t.Z) {
			k.tiles = append(k.tiles, t)
		}
	}
	for _, t := range c.Ticks {
		if r.has(t.X, t.Y, t.Z) {
			k.ticks = append(k.ticks, t)
		}
	}
	for _, b := range c.Beings {
		if x, y, z := placeOf(b); r.has(x, y, z) {
			k.beings = append(k.beings, b)
		}
	}
	return k
}

// lines keeps the lines about things in the region.
func (r region) lines(all []string) (l []string) {
	for _, s := range all {
		f := strings.Fields(s)
		var x, y, z int32
		if f[2] == "block" || f[2] == "fluid" {
			fmt.Sscan(strings.Join(f[4:7], " "), &x, &y, &z)
		} else {
			v, err := nbt.Parse(strings.SplitN(s, " ", 4)[3])
			if err != nil {
				continue
			}
			c := v.(*nbt.Compound)
			if f[2] == "body" {
				x, y, z = placeOf(c)
			} else {
				x, _ = c.Int32("x")
				y, _ = c.Int32("y")
				z, _ = c.Int32("z")
			}
		}
		if r.has(x, y, z) {
			l = append(l, s)
		}
	}
	return l
}

// placeOf returns the block in which a mob stands.
func placeOf(c *nbt.Compound) (x, y, z int32) {
	var at [3]int32
	if l, ok := c.List("Pos"); ok && l.Len() == 3 {
		for i := range at {
			f, _ := nbt.AsFloat64(l.Items[i])
			at[i] = int32(math.Floor(f))
		}
	}
	return at[0], at[1], at[2]
}

// ridden returns the mob on the back of another one, which is not measured, or the mob itself.
func ridden(c *nbt.Compound) *nbt.Compound {
	if l, ok := c.List("Passengers"); ok && l.Len() > 0 {
		if of, ok := l.Items[0].(*nbt.Compound); ok {
			return of
		}
	}
	return c
}
