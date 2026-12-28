package chunks

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

func TestSpiral(t *testing.T) {
	var all []geom.ChunkPos
	for p := range spiral(at(10, 20), searchRadius) {
		all = append(all, p)
	}
	want := []geom.ChunkPos{at(10, 20), at(11, 20), at(11, 21), at(10, 21), at(9, 21), at(9, 20), at(9, 19), at(10, 19), at(11, 19), at(12, 19), at(12, 20)}
	if !slices.Equal(all[:len(want)], want) {
		t.Errorf("it begins with %v", all[:len(want)])
	}
	seen := map[geom.ChunkPos]bool{}
	for _, p := range all {
		seen[p] = true
	}
	if len(seen) != 121 || len(all) != 121 || !seen[at(5, 15)] || !seen[at(15, 25)] {
		t.Errorf("%d chunks, %d different ones", len(all), len(seen))
	}
}

// islands is an ocean around the chunks in which shape puts something.
type islands struct {
	port.Generator
	origin geom.ChunkPos
	err    error
	shape  func(c *world.Column)
}

func (i *islands) Origin(context.Context, *world.Dimension) (geom.ChunkPos, error) {
	return i.origin, i.err
}

func (i *islands) Generate(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	c, mobs, err := i.Generator.Generate(ctx, d, p)
	if err != nil {
		return nil, nil, err
	}
	for x := p.X << 4; x < p.X<<4+16; x++ {
		for z := p.Z << 4; z < p.Z<<4+16; z++ {
			for y := int32(-60); y < -50; y++ {
				c.Set(x, y, z, water)
			}
		}
	}
	i.shape(c)
	return c, mobs, nil
}

func TestSpawnIsOnDryLand(t *testing.T) {
	origin := at(100, -7)
	for name, c := range map[string]struct {
		shape func(c *world.Column)
		want  geom.BlockPos
	}{
		"beach": {func(c *world.Column) {
			if c.Pos == at(99, -6) {
				c.Set(99<<4+3, -50, -6<<4+9, stone)
				c.Set(99<<4+3, -50, -6<<4+10, stone)
				c.Set(99<<4+4, -50, -6<<4, stone)
			}
		}, geom.BlockPos{X: 99<<4 + 3, Y: -49, Z: -6<<4 + 9}},
		"torch on a rock": {func(c *world.Column) {
			if c.Pos == origin {
				c.Set(100<<4, -50, -7<<4+15, stone)
				c.Set(100<<4, -49, -7<<4+15, torch)
			}
		}, geom.BlockPos{X: 100 << 4, Y: -49, Z: -7<<4 + 15}},
		"nothing but water": {func(*world.Column) {}, geom.BlockPos{X: 100<<4 + 8, Y: -50, Z: -7<<4 + 8}},
		"too far": {func(c *world.Column) {
			if c.Pos == at(106, -7) {
				c.Set(106<<4, -50, -7<<4, stone)
			}
		}, geom.BlockPos{X: 100<<4 + 8, Y: -50, Z: -7<<4 + 8}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t, func(f *fixture) { f.generator = &islands{Generator: f.generator, origin: origin, shape: c.shape} })
			must(t, f.Open(t.Context(), &f.info))
			if f.info.Spawn != c.want {
				t.Errorf("the spawn is at %v instead of %v", f.info.Spawn, c.want)
			}
			if chosen, _ := f.info.Raw.Bool("initialized"); !chosen || !f.allIn(c.want.Chunk(), spawnRadius) {
				t.Error("the spawn is not ready")
			}
		})
	}
}

func TestNoWorldWithoutASpawn(t *testing.T) {
	reason := errors.New("no Java")
	f := newFixture(t, func(f *fixture) { f.generator = &islands{Generator: f.generator, err: reason} })
	if err := f.Open(t.Context(), &f.info); !errors.Is(err, reason) {
		t.Errorf("got %v", err)
	}
	if chosen, _ := f.info.Raw.Bool("initialized"); chosen {
		t.Error("the spawn would never be chosen")
	}
}

// TestSpawnOfAKnownWorldMayBeMissing: players may have homes in the rest of the world.
func TestSpawnOfAKnownWorldMayBeMissing(t *testing.T) {
	down := port.Unavailable{Reason: errors.New("no Java")}
	f := newFixture(t, func(f *fixture) {
		f.info.Raw = nbt.NewCompound().PutBool("initialized", true)
		f.generator = &switchable{Generator: f.generator, err: down}
	})
	must(t, f.Open(t.Context(), &f.info))
	if f.log.count("nobody can enter there: ") != 1 || f.log.count("has to wait") != 1 {
		t.Errorf("the log is %q", f.log.lines)
	}
}

func TestProgressOfTheSpawnArea(t *testing.T) {
	f := newFixture(t, func(f *fixture) {
		f.disk.pace(func() time.Duration { return progressEvery / 12 })
		f.workers = 1
	})
	must(t, f.Open(t.Context(), &f.info))
	if n := f.log.count("Preparing spawn area: "); n < 2 || n > 6 {
		t.Errorf("%d lines: %q", n, f.log.lines)
	}
	n := len(f.log.lines)
	f.Ticket(f.level(0), at(50, 50), 2, 0)
	f.until("loaded", func() bool { return f.allIn(at(50, 50), 2) })
	if f.log.count("") != n {
		t.Errorf("it goes on: %q", f.log.lines[n:])
	}
}
