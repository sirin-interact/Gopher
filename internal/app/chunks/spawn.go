package chunks

import (
	"context"
	"fmt"
	"iter"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	spawnRadius  = 3 // chunks around the spawn that are loaded before the server is ready
	searchRadius = 5 // chunks around the origin that may have the spawn of a new world

	progressEvery = time.Second
)

// Seeker is implemented by generators that know around which chunk the spawn of a new world has to be.
type Seeker interface {
	Origin(context.Context) (geom.ChunkPos, error)
}

// arrival tells the operator how much of the spawn area is there.
type arrival struct {
	level *level
	at    geom.ChunkPos
	said  time.Duration
}

func (s *Service) loadSpawn(ctx context.Context) error {
	if s.info.Raw == nil {
		s.info.Raw = nbt.NewCompound().PutBool("initialized", false)
	}
	if chosen, known := s.info.Raw.Bool("initialized"); known && !chosen {
		if err := s.chooseSpawn(ctx); err != nil {
			return err
		}
	}
	at := s.info.Spawn
	defer s.expect(at.Chunk()).Release()
	defer func() { s.arrival = nil }()
	c, err := s.Load(ctx, s.main.Level, at.Chunk(), true)
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		s.log.Errorf("The spawn at %d %d is missing, so nobody can enter there: %v", at.X, at.Z, err)
	case c.Status != world.Full:
		s.log.Errorf("The spawn at %d %d is in a chunk that is not finished or belongs to another version, so nobody can enter there", at.X, at.Z)
	}
	around(at.Chunk(), spawnRadius, func(p geom.ChunkPos, _ int) {
		if ctx.Err() == nil {
			_, _ = s.Load(ctx, s.main.Level, p, true) // the failure is in the log and the chunk is tried again
		}
	})
	return ctx.Err()
}

// expect asks for the chunks around a place, so that they can be made at the same time.
func (s *Service) expect(at geom.ChunkPos) *Ticket {
	if s.arrival == nil || s.arrival.at != at {
		s.arrival = &arrival{s.main, at, s.opt.Clock()}
	}
	return s.Ticket(s.main.Level, at, spawnRadius, -1)
}

// progress is called for every chunk that has arrived.
func (s *Service) progress() {
	a, now := s.arrival, s.opt.Clock()
	if now-a.said < progressEvery {
		return
	}
	a.said = now
	there, all := 0, 0
	around(a.at, spawnRadius, func(p geom.ChunkPos, _ int) {
		if c := a.level.chunks[p]; c != nil && c.state == loaded {
			there++
		}
		all++
	})
	s.log.Infof("Preparing spawn area: %d%%", there*100/all)
}

// chooseSpawn finds the place in a new world where the game would put it.
func (s *Service) chooseSpawn(ctx context.Context) error {
	origin := s.info.Spawn.Chunk()
	seeker, seeks := s.main.generator.(Seeker)
	if seeks {
		if err := s.offTick(ctx, func() (err error) {
			origin, err = seeker.Origin(ctx)
			return err
		}); err != nil {
			return fmt.Errorf("choose the spawn: %w", err)
		}
	}
	defer s.expect(origin).Release()
	c, err := s.Load(ctx, s.main.Level, origin, true)
	if err != nil {
		return err
	}
	if c.Status != world.Full {
		return fmt.Errorf("the generator has not finished chunk %d %d", origin.X, origin.Z)
	}
	at := s.info.Spawn
	if seeks {
		at = geom.BlockPos{X: origin.X<<4 + 8, Z: origin.Z<<4 + 8}
	}
	at.Y = c.Height(world.MotionBlocking, at.X, at.Z)
	for p := range spiral(origin, searchRadius) {
		if !seeks {
			break
		}
		if c, err = s.Load(ctx, s.main.Level, p, true); err != nil {
			return err
		}
		if place, ok := s.dryPlace(c); ok {
			at = place
			break
		}
	}
	s.info.Spawn = at
	s.info.Raw.PutBool("initialized", true)
	return nil
}

// spiral yields a chunk and those up to radius away in the order in which the game looks at them.
func spiral(from geom.ChunkPos, radius int32) iter.Seq[geom.ChunkPos] {
	return func(yield func(geom.ChunkPos) bool) {
		p, step := from, geom.ChunkPos{X: 1}
		for leg := int32(1); ; leg++ {
			for range 2 { // sides of the same length
				for range leg {
					if !within(p, from, radius) || !yield(p) {
						return
					}
					p.X, p.Z = p.X+step.X, p.Z+step.Z
				}
				step = geom.ChunkPos{X: -step.Z, Z: step.X}
			}
		}
	}
}

// dryPlace returns the first place in a chunk where somebody can stand under the sky without getting wet.
func (s *Service) dryPlace(c *world.Column) (geom.BlockPos, bool) {
	d := s.opt.Data
	for x := c.Pos.X << 4; x < c.Pos.X<<4+16; x++ {
		for z := c.Pos.Z << 4; z < c.Pos.Z<<4+16; z++ {
			top, surface := c.Height(world.MotionBlocking, x, z), c.Height(world.WorldSurface, x, z)
			if top == c.Dim.MinY || surface <= top && surface > c.Height(world.OceanFloor, x, z) {
				continue
			}
			for y := top; y >= c.Dim.MinY; y-- {
				state := &d.States[c.Get(x, y, z)]
				if d.Fluids[state.Fluid].Amount > 0 {
					break
				}
				if state.Sturdy>>(3*uint(geom.Up))&1 != 0 {
					return geom.BlockPos{X: x, Y: y + 1, Z: z}, true
				}
			}
		}
	}
	return geom.BlockPos{}, false
}
