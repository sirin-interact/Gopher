package chunks

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	spawnRadius  = 3 // chunks around the spawn that are loaded before the server is ready
	searchRadius = 5 // chunks around the origin that may have the spawn of a new world

	progressEvery = time.Second

	belowCeiling = 64 // where the game looks for a spawn in dimensions like the Nether
	overVoid     = 64 // height of the spawn of a world without any land
	bodyRoom     = 2  // free blocks that somebody needs there
)

// Seeker is implemented by generators that know around which chunk the spawn of a new world has to be.
type Seeker interface {
	Origin(context.Context, *world.Dimension) (geom.ChunkPos, error)
}

// arrival tells the operator how much of the spawn area is there.
type arrival struct {
	level *level
	at    geom.ChunkPos
	said  time.Duration
}

// SpawnDimension is where the spawn of the world lies, which a command can move to any dimension. It is empty when nobody has chosen one.
func SpawnDimension(info *port.LevelInfo) key.Key {
	if spawn, ok := info.Raw.Compound("spawn"); ok {
		dim, _ := spawn.String("dimension")
		return key.Key(dim)
	}
	return ""
}

func (s *Service) loadSpawn(ctx context.Context) error {
	if s.info.Raw == nil {
		s.info.Raw = nbt.NewCompound().PutBool("initialized", false)
	}
	if chosen, known := s.info.Raw.Bool("initialized"); known && !chosen {
		at, err := s.chooseSpawn(ctx, s.main, s.info.Spawn)
		if err != nil {
			return err
		}
		if chosen, _ = s.info.Raw.Bool("initialized"); !chosen { // by a plugin meanwhile
			s.info.Spawn = at
			s.info.Raw.PutBool("initialized", true)
		}
	}
	s.ready = true
	at, lv := s.info.Spawn, s.main
	for _, other := range s.levels {
		if other != nil && other.Dim.Key == SpawnDimension(s.info) {
			lv = other
		}
	}
	defer s.expect(lv, at.Chunk()).Release()
	defer func() { s.arrival = nil }()
	c, err := s.Load(ctx, lv.Level, at.Chunk(), true)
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
			_, _ = s.Load(ctx, lv.Level, p, true) // the failure is in the log and the chunk is tried again
		}
	})
	return ctx.Err()
}

// expect asks for the chunks around a place, so that they can be made at the same time.
func (s *Service) expect(lv *level, at geom.ChunkPos) *Ticket {
	if s.arrival == nil || s.arrival.at != at || s.arrival.level != lv {
		s.arrival = &arrival{lv, at, s.opt.Clock()}
	}
	return s.Ticket(lv.Level, at, spawnRadius, -1)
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

// chooseSpawn holds everything up until the spawn of the level is found.
func (s *Service) chooseSpawn(ctx context.Context, lv *level, at geom.BlockPos) (geom.BlockPos, error) {
	origin := at.Chunk()
	seeker, seeks := lv.generator.(Seeker)
	if seeks {
		if err := s.offTick(ctx, func() (err error) {
			origin, err = seeker.Origin(ctx, lv.Dim)
			return err
		}); err != nil {
			return at, fmt.Errorf("choose the spawn: %w", err)
		}
	}
	defer s.expect(lv, origin).Release()
	q := s.quest(at, origin, seeks)
	for {
		c, err := s.Load(ctx, lv.Level, q.left[0], true)
		if err != nil {
			return at, err
		}
		if over, err := q.see(c); over || err != nil {
			return q.at, err
		}
	}
}

// quest is how far the look for the spawn of a new world has come.
type quest struct {
	s     *Service
	at    geom.BlockPos   // the best place so far
	left  []geom.ChunkPos // to look at, in the order of the game
	seeks bool            // for dry land, and not only for the height
	begun bool
}

func (s *Service) quest(at geom.BlockPos, origin geom.ChunkPos, seeks bool) quest {
	if !seeks {
		return quest{s: s, at: at, left: []geom.ChunkPos{origin}}
	}
	middle := geom.BlockPos{X: origin.X<<4 + 8, Z: origin.Z<<4 + 8}
	return quest{s: s, at: middle, left: slices.Collect(spiral(origin, searchRadius)), seeks: true}
}

// see looks at the next chunk and reports whether no other one is needed.
func (q *quest) see(c *world.Column) (over bool, err error) {
	if !q.begun {
		if c.Status != world.Full {
			return false, fmt.Errorf("the generator has not finished chunk %d %d", c.Pos.X, c.Pos.Z)
		}
		if q.begun, q.at.Y = true, q.s.topOf(c, q.at.X, q.at.Z); q.seeks && q.at.Y == c.Dim.MinY {
			q.at.Y = overVoid
		}
	}
	q.left = q.left[1:]
	if !q.seeks {
		return true, nil
	}
	place, dry := q.s.dryPlace(c)
	if dry {
		q.at = place
	}
	return dry || len(q.left) == 0, nil
}

// Search looks for the spawn of a new world while the ticks go on. Its methods belong to the tick goroutine.
type Search struct {
	quest
	level *level
	reach int                        // chunks around the origin that are wanted at once
	done  func(geom.BlockPos, error) // nil once it is over
	ctx   context.Context
	stop  context.CancelFunc

	found  chan struct{}  // closed when the quest may begin or err says why not
	origin *geom.ChunkPos // what the generator has said, to be read afterwards like err
	err    error
	near   *Ticket // for the chunks around the origin, nil before the first look
	wanted int     // chunks that were left when one of them was asked for
	over   chan struct{}
}

// Ready reports whether the first world has its spawn. Nobody can look for that of another one before.
func (s *Service) Ready() bool { return s.ready }

// SearchSpawn finds the place in a new world where the game would put its spawn, or only the height of at when the terrain is not that of the
// game. With busy the chunks around it are made, too, because players will be there soon. done hears of it between two ticks or during Finish,
// but never before SearchSpawn returns. The error is ErrClosed when the level goes first.
func (s *Service) SearchSpawn(l *tick.Level, at geom.BlockPos, busy bool, done func(geom.BlockPos, error)) *Search {
	lv := s.of(l)
	x := &Search{quest: s.quest(at, at.Chunk(), false), level: lv, done: done, found: make(chan struct{}), over: make(chan struct{})}
	if busy {
		x.reach = spawnRadius
	}
	x.ctx, x.stop = context.WithCancel(s.loads.ctx)
	context.AfterFunc(lv.ctx, x.stop)
	seeker, seeks := lv.generator.(Seeker)
	if !seeks {
		close(x.found)
		s.post(x.advance)
		return x
	}
	go func() { // and not in a job, because another process may have to start first
		var origin geom.ChunkPos
		fault, err := safely(x.ctx, func(ctx context.Context) (err error) {
			origin, err = seeker.Origin(ctx, lv.Dim)
			return err
		})
		if fault != nil {
			s.opt.Background.Go(x.ctx, usual, func(context.Context, func()) { panic(fault) })
		}
		if x.origin = &origin; err != nil {
			x.err = fmt.Errorf("choose the spawn: %w", err)
		}
		close(x.found)
		s.post(x.advance)
	}()
	return x
}

// Finish waits for the result. Plugin threads are served meanwhile.
func (x *Search) Finish() {
	if x.done == nil {
		return
	}
	if err := x.s.engine.WaitFor(x.ctx, x.found, func() string { return "the spawn of " + string(x.level.Dim.Key) }); err != nil {
		x.end(err)
		return
	}
	for x.advance(); x.done != nil; x.advance() {
		if _, err := x.s.Load(x.ctx, x.level.Level, x.left[0], true); err != nil && !errors.Is(err, ErrLate) { // only others give up on a chunk that is on its way
			x.end(err)
		}
	}
}

// Over returns what is closed once the search has ended, for those who wait on other goroutines.
func (x *Search) Over() <-chan struct{} { return x.over }

// Stop ends the search, and done hears nothing.
func (x *Search) Stop() {
	if x.done != nil {
		x.done = func(geom.BlockPos, error) {}
		x.end(nil)
	}
}

// advance looks at all chunks that are there, and comes back when the next one is.
func (x *Search) advance() {
	switch {
	case x.done == nil:
	case x.err != nil:
		x.end(x.err)
	case x.near == nil:
		if x.origin != nil {
			x.quest = x.s.quest(x.at, *x.origin, true)
		}
		x.near = x.s.Ticket(x.level.Level, x.left[0], x.reach, -1)
	}
	for x.done != nil {
		c := x.level.chunks[x.left[0]]
		if c == nil || c.state != loaded {
			if x.wanted != len(x.left) {
				x.wanted = len(x.left)
				x.s.Request(x.level.Level, x.left[0], true, x.arrived)
			}
			return
		}
		if over, err := x.see(c.column); over || err != nil {
			x.end(err)
		}
	}
}

func (x *Search) arrived(err error) {
	if err != nil {
		x.end(err)
		return
	}
	x.advance()
}

func (x *Search) end(err error) {
	done := x.done
	if done == nil {
		return
	}
	x.done = nil
	x.stop()
	if x.near != nil {
		x.near.Release()
	}
	if x.level.closed.Load() {
		err = ErrClosed
	}
	done(x.at, err)
	close(x.over)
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

// topOf is where somebody comes down, or the height below the ceiling of a dimension.
func (s *Service) topOf(c *world.Column, x, z int32) int32 {
	top := c.Height(world.MotionBlocking, x, z)
	if types := s.opt.Data.Reg["minecraft:dimension_type"]; types != nil && c.Dim.Type >= 0 && int(c.Dim.Type) < len(types.Values) {
		if covered, _ := types.Values[c.Dim.Type].Bool("has_ceiling"); covered {
			return min(top, belowCeiling)
		}
	}
	return top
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
			from, room := s.topOf(c, x, z), 0
			if from == top {
				room = bodyRoom // the sky
			}
			for y := from; y >= c.Dim.MinY; y-- {
				id := c.Get(x, y, z)
				state := &d.States[id]
				if d.Fluids[state.Fluid].Amount > 0 {
					break
				}
				if state.Sturdy>>(3*uint(geom.Up))&1 != 0 && room >= bodyRoom {
					return geom.BlockPos{X: x, Y: y + 1, Z: z}, true
				}
				if room++; id != 0 && from != top {
					room = 0
				}
			}
		}
	}
	return geom.BlockPos{}, false
}
