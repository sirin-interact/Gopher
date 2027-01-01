package game

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/structure"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// painter has the game put things into worlds.
type painter struct {
	*Game
	port.Painter
}

func (g *Game) painter() cmds.Painter {
	if p, ok := g.opt.Terrain.(port.Painter); ok {
		return painter{g, p}
	}
	return nil
}

// Paint puts a feature into the world before it returns. A structure may be large and is drawn aside, in copies of its chunks. What the
// generator cannot do in memory it does from the disk. As in the game, nothing is loaded for it: a feature wants the eight chunks around its own
// as well, whatever it reaches, and a structure those that its box touches.
func (p painter) Paint(l *tick.Level, what port.Painting, done func(error)) {
	if what.Seed == 0 {
		what.Seed = p.rand.Int64()
	}
	if what.Kind == port.Feature && !around(l, what.At.Chunk()) {
		done(port.ErrUnsaved)
		return
	}
	s, ok := p.Painter.(port.Sketcher)
	if !ok {
		p.fromDisk(l, what, done)
		return
	}
	finish := func(work *picture, err error) {
		if errors.Is(err, errors.ErrUnsupported) {
			p.fromDisk(l, what, done)
			return
		}
		p.finish(l, work, err, done)
	}
	if what.Kind == port.Feature {
		painted, err := s.Sketch(context.Background(), l.Dim, what, scenes(l))
		finish(arrange(painted), err)
		return
	}
	dim := l.Dim
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), longestQuest)
		defer cancel()
		painted, err := s.Sketch(ctx, dim, what, p.copies(l))
		work := arrange(painted)
		p.opt.Engine.Post(func() { finish(work, err) })
	}()
}

// around reports whether a chunk and the eight around it are loaded.
func around(l *tick.Level, p geom.ChunkPos) bool {
	for i := range int32(9) {
		if l.Blocks.Column(geom.ChunkPos{X: p.X + i%3 - 1, Z: p.Z + i/3 - 1}) == nil {
			return false
		}
	}
	return true
}

// scenes shows the chunks of a level as they are to somebody on the tick goroutine.
func scenes(l *tick.Level) port.Look {
	return func(_ context.Context, at []geom.ChunkPos) ([]port.Scene, error) {
		all := make([]port.Scene, len(at))
		for i, p := range at {
			if c := l.Blocks.Column(p); c != nil {
				all[i] = c
			}
		}
		return all, nil
	}
}

const copiedAtOnce = 32 // chunks, which takes less than half a millisecond

// copies shows copies of them, for every other goroutine.
func (g *Game) copies(l *tick.Level) port.Look {
	return func(ctx context.Context, at []geom.ChunkPos) ([]port.Scene, error) {
		all := make([]port.Scene, len(at))
		for from := 0; from < len(at); from += copiedAtOnce {
			done := make(chan struct{})
			g.opt.Engine.Post(func() {
				defer close(done)
				if !slices.Contains(g.openLevels(), l) {
					return
				}
				for i := from; i < min(from+copiedAtOnce, len(at)); i++ {
					if c := l.Blocks.Column(at[i]); c != nil {
						all[i] = world.NewImage(c, nil)
					}
				}
			})
			select {
			case <-done:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return all, nil
	}
}

// fromDisk saves the chunks first, because a Painter reads them there.
func (p painter) fromDisk(l *tick.Level, what port.Painting, done func(error)) {
	dim := l.Dim
	p.chunks.SaveAll(false, func(err error) {
		if err != nil {
			done(err)
			return
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), longestQuest)
			defer cancel()
			painted, err := p.Painter.Paint(ctx, dim, what)
			work := arrange(painted)
			p.opt.Engine.Post(func() { p.finish(l, work, err, done) })
		}()
	})
}

// finish shows what was painted, or says why there is nothing.
func (p painter) finish(l *tick.Level, work *picture, err error, done func(error)) {
	switch {
	case err != nil:
	case work == nil:
		err = cmds.ErrNoRoom
	case !slices.Contains(p.openLevels(), l):
		err = port.ErrUnsaved
	default:
		p.show(l, work, func() { done(nil) })
		return
	}
	done(err)
}

// picture is a painting as a structure.
type picture struct {
	structure.Structure
	kinds map[registry.State]int32 // the places of states in the palette
	tiles map[geom.BlockPos]*nbt.Compound
}

func (s *picture) add(at geom.BlockPos, state registry.State) {
	kind, known := s.kinds[state]
	if !known {
		kind = int32(len(s.kinds))
		s.kinds[state] = kind
		s.Palettes[0] = append(s.Palettes[0], state)
	}
	c := structure.Cell{At: at, Kind: kind}
	if len(s.tiles) > 0 {
		c.Data = s.tiles[at]
		delete(s.tiles, at)
	}
	s.Cells = append(s.Cells, c)
}

// arrange may run on any goroutine, because a large painting takes a while. What is left in tiles belongs to blocks that were there already.
func arrange(painted *port.Painted) *picture {
	if painted == nil {
		return nil
	}
	s := &picture{kinds: map[registry.State]int32{}, tiles: make(map[geom.BlockPos]*nbt.Compound, len(painted.Tiles))}
	s.Palettes, s.Cells = [][]registry.State{nil}, make([]structure.Cell, 0, len(painted.Blocks)+len(painted.Tiles))
	for _, c := range painted.Tiles {
		x, _ := c.Int32("x")
		y, _ := c.Int32("y")
		z, _ := c.Int32("z")
		s.tiles[geom.BlockPos{X: x, Y: y, Z: z}] = c
	}
	for i := range painted.Blocks {
		s.add(painted.Blocks[i].At, painted.Blocks[i].State)
	}
	for _, c := range painted.Bodies {
		at, _ := c.List("Pos")
		if at.Len() != 3 {
			continue
		}
		b := structure.Body{Data: c}
		for i, to := range [...]*float64{&b.At.X, &b.At.Y, &b.At.Z} {
			*to, _ = nbt.AsFloat64(at.Items[i])
		}
		s.Bodies = append(s.Bodies, b)
	}
	return s
}

// show puts the changes into the world like a structure.
func (g *Game) show(l *tick.Level, work *picture, done func()) {
	for at := range work.tiles {
		if now, ok := l.Blocks.Get(at); ok {
			work.add(at, now)
		}
	}
	how := structure.Order{Integrity: 1, Seed: g.rand.Int64(), Bodies: true}
	g.blocks.Lay(l, &work.Structure, how, func() {
		g.populate(l, &work.Structure, how)
		done()
	})
}

// growJigsaw is the button of a jigsaw block.
func (g *Game) growJigsaw(p *person, m in.JigsawGenerate) {
	l := p.session.Level()
	if !p.hand.Master() || !g.blocks.Reaches(p.hand, m.Pos) {
		return
	}
	state, _ := l.Blocks.Get(m.Pos)
	info := g.data.BlockOf(state)
	if info.Class != "JigsawBlock" {
		return
	}
	saved := g.blocks.EntityData(l, m.Pos)
	pool, _ := saved.String("pool")
	target, _ := saved.String("target")
	way, _ := info.Value(state, "orientation")
	front, _, _ := strings.Cut(way, "_")
	at, ok := m.Pos, true
	switch front {
	case "up":
		at.Y++
	case "down":
		at.Y--
	case "north":
		at.Z--
	case "south":
		at.Z++
	case "west":
		at.X--
	case "east":
		at.X++
	default:
		ok = false
	}
	from, okFrom := command.ParseKey(pool)
	to, okTo := command.ParseKey(target)
	works := g.painter()
	if !ok || !okFrom || !okTo || works == nil {
		p.body.Tell(command.Translate("commands.place.jigsaw.failed"), false)
		return
	}
	works.Paint(l, port.Painting{Kind: port.Jigsaw, Name: from, At: at, Target: to, Depth: min(max(m.Levels, 0), mostJigsaws), Keeps: m.Keeps}, func(err error) {
		if err != nil {
			g.log.Warnf("The jigsaw of %s at %d %d %d does not grow: %v", key.Key(pool), m.Pos.X, m.Pos.Y, m.Pos.Z, err)
			p.body.Tell(command.Translate("commands.place.jigsaw.failed"), false)
		}
	})
}

const mostJigsaws = 20
