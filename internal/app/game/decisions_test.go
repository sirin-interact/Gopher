package game

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// guide makes land with rough bedrock and finds everything at one place.
type guide struct {
	at      geom.BlockPos
	bedrock registry.State
	wait    chan struct{} // the search takes until it is closed, nil for no time
}

func (g *guide) Generate(_ context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	c := d.NewColumn(p)
	var cells [world.Volume]uint16
	for i := range cells {
		if y := i >> 8; y == 0 || y < 5 && i%3 == 0 {
			cells[i] = uint16(g.bedrock)
		}
	}
	return c, nil, c.Fill(1, &cells)
}

func (g *guide) Remake(ctx context.Context, d *world.Dimension, _ *int64, p geom.ChunkPos) (*world.Column, error) {
	c, _, err := g.Generate(ctx, d, p)
	return c, err
}

func (g *guide) Locate(context.Context, *world.Dimension, port.Search) (*port.Spot, error) {
	if g.wait != nil {
		<-g.wait
	}
	return &port.Spot{At: g.at, Name: "minecraft:village_plains"}, nil
}

func TestStructuresOutsideOfTheBorder(t *testing.T) {
	for _, wide := range []bool{false, true} {
		d := newDisk(testData())
		r := start(t, d, func(o *Options) {
			o.Terrain = &guide{at: geom.BlockPos{X: 300, Z: -20}}
			o.World = func(key.Key, string) World {
				w := usualWorld()
				w.WideSearch = wide
				return w
			}
		})
		for _, c := range []struct {
			size         float64
			most         int
			biome, found bool
		}{{1000, 0, false, true}, {500, 0, false, wide}, {500, 0, true, true}, {1000, 200, false, wide}} {
			answer := make(chan *geom.BlockPos, 1)
			r.do(func() {
				l := r.lands[1]
				l.border.X, l.border.Z, l.border.Size, l.settings.Radius = 0, 0, c.size, c.most
				l.structures = true
				r.locator().Locate(l.level, geom.BlockPos{}, c.biome, "#minecraft:village", func(at *geom.BlockPos, _ key.Key) { answer <- at })
			})
			if at := <-answer; (at != nil) != c.found {
				t.Errorf("wide %t, %+v: found %v", wide, c, at)
			}
		}
		r.stop(server.ExitOK)
	}
}

func TestStructuresOfAWorldThatIsClosedMeanwhile(t *testing.T) {
	d := newDisk(testData())
	a := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
	g := &guide{wait: make(chan struct{})}
	r := start(t, d, func(o *Options) { o.Levels, o.Terrain = a, g })
	l := r.create(arena("normal"))
	answer := make(chan *geom.BlockPos, 1)
	r.do(func() {
		r.land(l).structures = true
		r.locator().Locate(l, geom.BlockPos{}, false, "#minecraft:village", func(at *geom.BlockPos, _ key.Key) { answer <- at })
		if err := (realm{r.Game}).Unload(l, true); err != nil {
			t.Error(err)
		}
	})
	r.until("the world is gone", func() (gone bool) {
		r.do(func() { gone = r.landOf(l.Dim) == nil })
		return gone
	})
	close(g.wait)
	r.until("an answer", func() bool { return len(answer) > 0 })
	if at := <-answer; at != nil {
		t.Errorf("found %v", at)
	}
	r.stop(server.ExitOK)
}

func TestFlatBedrock(t *testing.T) {
	villages := nbt.NewCompound().Put("type", "minecraft:flat").Put("settings", nbt.NewCompound().Put("biome", "minecraft:plains").
		Put("layers", nbt.NewList(nbt.CompoundKind)).Put("structure_overrides", nbt.NewList(nbt.String, "minecraft:villages")))
	for _, c := range []struct{ wanted, layers, flat bool }{{}, {true, false, true}, {true, true, false}} {
		d := newDisk(testData())
		blocks := d.data.Reg["minecraft:block"].ByKey
		blocks["minecraft:bedrock"], blocks["minecraft:netherrack"] = blocks["minecraft:stone"], blocks["minecraft:glass"]
		blocks["minecraft:deepslate"] = blocks["minecraft:glass"]
		bedrock := stateOf(d.data, "minecraft:bedrock")
		r := start(t, d, func(o *Options) {
			o.Terrain = &guide{bedrock: bedrock}
			o.World = func(key.Key, string) World {
				w := usualWorld()
				w.FlatBedrock = c.wanted
				return w
			}
		})
		var l *tick.Level
		var maker port.Generator
		var remake func(context.Context, *int64, geom.ChunkPos) (*world.Column, error)
		r.do(func() {
			l = r.lands[1].level
			if r.lands[1].structures = true; c.layers {
				r.lands[1].generator = villages
			}
			maker, _ = r.levels.maker(l.Dim)
			remake = nature{r.Game}.Remaker(l)
		})
		made, _, err := maker.Generate(t.Context(), l.Dim, geom.ChunkPos{X: 99})
		if err != nil {
			t.Fatal(err)
		}
		again, err := remake(t.Context(), nil, geom.ChunkPos{X: 99})
		if err != nil {
			t.Fatal(err)
		}
		r.do(func() {
			for name, column := range map[string]*world.Column{"new": made, "made again for a plugin": again} {
				rough := 0
				for i := 256; i < world.Volume; i++ {
					if column.StateAt(1, i) == bedrock {
						rough++
					}
				}
				if whole := column.StateAt(1, 0) == bedrock; !whole || (rough == 0) != c.flat {
					t.Errorf("%+v, %s: %d blocks of bedrock above the lowest layer, which has it: %t", c, name, rough, whole)
				}
				column.Release()
			}
		})
		r.stop(server.ExitOK)
	}
}

// scribe notes how it has been asked for land, and refuses what somebody has already.
type scribe struct {
	guide
	known geom.ChunkPos
	asked []string
}

func (s *scribe) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	if s.asked = append(s.asked, fmt.Sprint("new ", p.X)); p == s.known {
		return nil, nil, errors.New("it is finished already")
	}
	return s.guide.Generate(ctx, d, p)
}

func (s *scribe) Remake(ctx context.Context, d *world.Dimension, seed *int64, p geom.ChunkPos) (*world.Column, error) {
	s.asked = append(s.asked, fmt.Sprint("again ", p.X))
	return s.guide.Remake(ctx, d, seed, p)
}

// TestLandForPluginsIsMadeOnce lets the game keep what it made for a plugin, unless the world has the chunk already.
func TestLandForPluginsIsMadeOnce(t *testing.T) {
	land := &scribe{known: geom.ChunkPos{X: 98}}
	r := start(t, newDisk(testData()), func(o *Options) { o.Terrain = land })
	var l *tick.Level
	var remake func(context.Context, *int64, geom.ChunkPos) (*world.Column, error)
	r.do(func() {
		l = r.lands[1].level
		r.lands[1].structures = true
		remake = nature{r.Game}.Remaker(l)
	})
	r.do(func() {
		if _, err := r.chunks.Load(t.Context(), l, geom.ChunkPos{X: 97}, true); err != nil {
			t.Fatal(err)
		}
		land.asked = nil
	})
	seed := int64(5)
	for _, x := range []struct {
		at   int32
		seed *int64
		want string
	}{{99, nil, "[new 99]"}, {98, nil, "[new 98 again 98]"}, {97, nil, "[again 97]"}, {99, &seed, "[again 99]"}} {
		c, err := remake(t.Context(), x.seed, geom.ChunkPos{X: x.at})
		if err != nil {
			t.Fatal(err)
		}
		c.Release()
		if got := fmt.Sprint(land.asked); got != x.want {
			t.Errorf("chunk %d is asked for as %s, want %s", x.at, got, x.want)
		}
		land.asked = nil
	}
	r.stop(server.ExitOK)
}

// settler is a guide in another process, which knows where players begin.
type settler struct{ guide }

func (*settler) Parallel() int { return 3 }

func (*settler) Origin(context.Context, *world.Dimension) (geom.ChunkPos, error) {
	return geom.ChunkPos{X: 40, Z: -3}, nil
}

func TestFlatBedrockMovesNoSpawn(t *testing.T) {
	d := newDisk(testData())
	blocks := d.data.Reg["minecraft:block"].ByKey
	blocks["minecraft:bedrock"], blocks["minecraft:netherrack"], blocks["minecraft:deepslate"] = blocks["minecraft:stone"], blocks["minecraft:glass"], blocks["minecraft:glass"]
	a := &atlas{Levels: &d.levels, d: d, worlds: map[key.Key]*port.StoredWorld{}, open: map[key.Key]bool{}}
	r := start(t, d, func(o *Options) {
		o.Levels, o.Terrain = a, &settler{guide{bedrock: stateOf(d.data, "minecraft:bedrock")}}
		o.World = func(key.Key, string) World {
			w := usualWorld()
			w.FlatBedrock = true
			return w
		}
	})
	l := r.create(arena("normal"))
	r.until("the spawn", func() (chosen bool) {
		r.do(func() { chosen = r.land(l).own.Begun })
		return chosen
	})
	r.do(func() {
		if at := r.land(l).own.Spawn; at.Chunk() != (geom.ChunkPos{X: 40, Z: -3}) {
			t.Errorf("the spawn is at %v", at)
		}
		maker, err := r.levels.maker(l.Dim)
		if err != nil {
			t.Fatal(err)
		}
		if far, ok := maker.(chunks.Remote); !ok || far.Parallel() != 3 {
			t.Error("the workers of the server wait for another process")
		}
	})
	r.stop(server.ExitOK)
}

func TestSnowOfNewLand(t *testing.T) {
	r := start(t, newDisk(testData()), func(o *Options) { o.Terrain = &guide{} })
	r.do(func() {
		l := r.lands[1]
		for _, wanted := range []bool{false, true} {
			l.settings.TreeSnow = wanted
			for kind, may := range map[string]bool{"minecraft:noise": true, "minecraft:flat": false} {
				l.generator = nbt.NewCompound().Put("type", kind)
				if snows := r.levels.finish(l.dim).snow != nil; snows != (wanted && may) {
					t.Errorf("wanted %v in a world of the type %s: %v", wanted, kind, snows)
				}
			}
		}
	})
}

func TestTeamsInChat(t *testing.T) {
	r := startWithHost(t, newDisk(testData()), &host{}, func(o *Options) {
		o.World = func(key.Key, string) World {
			w := usualWorld()
			w.TeamNames = true
			return w
		}
	})
	r.join("Alice")
	b := r.join("Bob")
	r.run("team add red")
	r.run(`team modify red prefix "[Red] "`)
	r.run("team join red Alice")
	r.do(func() { r.sessions.ByName("Alice").Speak("hi") })
	r.until("a line", func() bool {
		return has(b, func(m *out.PlayerChat) bool { return strings.Contains(plain(m.Name), "[Red] ") })
	})
	r.do(func() {
		a := r.sessions.ByName("Alice")
		a.Speak("bye")
		time.Sleep(50 * time.Millisecond) // plugins have heard of the line then, but it is not shown yet
		a.Kick(text.Plain("enough"))
	})
	r.run("list")
	r.stop(server.ExitOK)
}
