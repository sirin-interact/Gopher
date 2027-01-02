package game

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// around counts the blocks of a type in the chunk of the spawn of a world.
func (r *rig) around(l *tick.Level, name key.Key) (n int, last geom.BlockPos) {
	r.do(func() {
		at, _ := realm{r.Game}.Spawn(l)
		for i := range int32(256 * 16) {
			p := geom.BlockPos{X: at.X&^15 + i&15, Y: at.Y - 8 + i>>8, Z: at.Z&^15 + i>>4&15}
			if s, _ := l.Blocks.Get(p); r.data.BlockOf(s).Key == name {
				n, last = n+1, p
			}
		}
	})
	return n, last
}

func TestBonusChest(t *testing.T) {
	for _, on := range []bool{true, false} {
		r := start(t, newDisk(testData()), func(o *Options) { o.BonusChest = on })
		if n, _ := r.around(r.main().level, "minecraft:chest"); (n == 1) != on {
			t.Errorf("%t: %d chests", on, n)
		}
	}
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		main := r.main().level
		r.do(func() { r.putBonusChest(main, r.levels.info.Spawn) })
		n, at := r.around(main, "minecraft:chest")
		if n != 1 {
			t.Fatalf("%d chests", n)
		}
		if said := r.run(fmt.Sprintf("data get block %d %d %d", at.X, at.Y, at.Z)); !strings.Contains(said, bonusLoot) {
			t.Error(said)
		}
		if n, _ := r.around(main, "minecraft:torch"); n < 2 {
			t.Errorf("%d torches", n)
		}
	})
}

// TestBonusChestStandsAsInTheGame covers the land around the spawn with one block. What the game does then was asked with each of its blocks: how high above the
// block's own place the chest is, and with how many torches.
func TestBonusChestStandsAsInTheGame(t *testing.T) {
	const signsLieLow, honeyHolds = 777, 779 // the first protocols in which signs are no ground, and honey holds a torch
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		l, spawn := r.main().level, r.levels.info.Spawn
		type stand struct {
			up      int32
			torches int
		}
		cases := map[key.Key]stand{
			"minecraft:stone": {1, 4}, "minecraft:oak_fence": {1, 4}, "minecraft:glass": {1, 4}, "minecraft:oak_slab": {1, 0}, "minecraft:water": {1, 0}, "minecraft:lava": {1, 0},
			"minecraft:short_grass": {0, 4}, "minecraft:snow": {0, 4}, "minecraft:oak_sign": {0, 4}, "minecraft:honey_block": {1, 4},
			"minecraft:oak_leaves": {}, // no ground for a chest, and there is none then
		}
		if r.data.Version.Protocol < signsLieLow {
			cases["minecraft:oak_sign"] = stand{1, 0}
		}
		if r.data.Version.Protocol < honeyHolds {
			cases["minecraft:honey_block"] = stand{1, 0}
		}
		for name, want := range cases {
			r.do(func() {
				y := spawn.Y + 6
				cover := func(name key.Key) {
					s := r.data.Blocks[r.data.ID("minecraft:block", name)].Default
					for i := range int32(18 * 18) { // a block more on each side, for the torches
						x, z := spawn.X&^15-1+i%18, spawn.Z&^15-1+i/18
						for dy, s := range [...]registry.State{stateOf(r.data, "minecraft:stone"), s, 0, 0} {
							r.blocks.Set(l, geom.BlockPos{X: x, Y: y - 1 + int32(dy), Z: z}, s, false)
						}
					}
				}
				cover(name)
				r.putBonusChest(l, spawn)
				var got stand
				for i := range int32(18 * 18 * 2) {
					p := geom.BlockPos{X: spawn.X&^15 - 1 + i%18, Y: y + i/18/18, Z: spawn.Z&^15 - 1 + i/18%18}
					switch s, _ := l.Blocks.Get(p); r.data.BlockOf(s).Key {
					case "minecraft:chest":
						got.up = p.Y - y
					case "minecraft:torch":
						got.torches++
					}
				}
				if got != want {
					t.Errorf("on %s: %+v, want %+v", name, got, want)
				}
				cover("minecraft:air")
			})
		}
	})
}

// TestBonusChestsOfPlugins has worlds whose spawn is known at once and others whose land takes time.
func TestBonusChestsOfPlugins(t *testing.T) {
	for _, gen := range []string{stoneFloor, "normal"} {
		for _, on := range []bool{true, false} {
			r, _, _, s := startWithLatecomer(t)
			w := arena(gen)
			w.BonusChest = on
			l := r.create(w)
			close(s.gate)
			if n, _ := r.around(l, "minecraft:chest"); (n == 1) != on {
				t.Errorf("%s, %t: %d chests", gen, on, n)
			}
			if n, _ := r.around(r.main().level, "minecraft:chest"); n != 0 {
				t.Errorf("%s, %t: %d chests in the first world", gen, on, n)
			}
			r.do(func() {
				if about := (realm{r.Game}).About(l); about.BonusChest != on {
					t.Errorf("%s, %t: the world is %+v", gen, on, about)
				}
				if err := (realm{r.Game}).Unload(l, true); err != nil {
					t.Error(err)
				}
			})
			if n, _ := r.around(r.create(w), "minecraft:chest"); n != 0 { // the disk of the rig forgets its chunks
				t.Errorf("%s, %t: another %d chests when the world is opened again", gen, on, n)
			}
			r.stop(server.ExitOK)
		}
	}
}

// cavern makes rock with a hollow from 5 to 31 and a roof above it.
type cavern struct{ guide }

func (s *cavern) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	c, mobs, err := s.guide.Generate(ctx, d, p)
	if err != nil {
		return c, mobs, err
	}
	var roof [world.Volume]uint16
	for i := range roof {
		roof[i] = uint16(s.bedrock)
	}
	err = c.Fill(3, &roof)
	c.BuildHeights()
	return c, mobs, err
}

// TestBonusChestUnderARoof: nobody gets to the top of worlds like the nether.
func TestBonusChestUnderARoof(t *testing.T) {
	for _, roof := range []bool{false, true} {
		d := newDisk(testData())
		d.data.Reg["minecraft:dimension_type"].Values[d.data.ID("minecraft:dimension_type", theNether)].PutBool("has_ceiling", roof)
		a := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
		s := &cavern{guide{bedrock: stateOf(d.data, "minecraft:stone")}}
		r := start(t, d, func(o *Options) { o.Levels, o.Terrain = a, s })
		l := r.create(plugapi.NewWorld{Key: "minecraft:embers", Name: "embers", Env: 1, Gen: "normal"})
		r.do(func() {
			if _, err := r.chunks.Load(t.Context(), l, geom.ChunkPos{}, true); err != nil {
				t.Error(err)
			}
			r.putBonusChest(l, geom.BlockPos{X: 8, Y: 9, Z: 8})
			var found []int32
			for i := range int32(256 * 64) {
				p := geom.BlockPos{X: i & 15, Y: i >> 8, Z: i >> 4 & 15}
				if s, _ := l.Blocks.Get(p); r.data.BlockOf(s).Key == "minecraft:chest" {
					found = append(found, p.Y)
				}
			}
			if len(found) != 1 || (found[0] < 32) != roof {
				t.Errorf("with a roof %t: chests at the heights %d", roof, found)
			}
		})
		r.stop(server.ExitOK)
	}
}

// TestTheLevelHasOneBonusChest: its nether is closed until a plugin opens it, and may say that it has one.
func TestTheLevelHasOneBonusChest(t *testing.T) {
	d := newDisk(testData())
	a := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
	s := &latecomer{guide{bedrock: stateOf(d.data, "minecraft:stone")}, make(chan struct{})}
	close(s.gate)
	r := start(t, d, func(o *Options) { o.Levels, o.Terrain, o.Closed = a, s, map[key.Key]bool{theNether: true} })
	l := r.create(plugapi.NewWorld{Key: string(theNether), Name: "world_nether", Env: 1, Gen: "normal", BonusChest: true})
	if n, _ := r.around(l, "minecraft:chest"); n != 0 {
		t.Errorf("%d chests", n)
	}
	r.stop(server.ExitOK)
}
