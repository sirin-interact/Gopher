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
)

// painter has the generator of the game put things into worlds that it has made.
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

var errNotOfTheGame = errors.New("only worlds with the terrain of Minecraft can have features and structures of the game")

// Paint saves the chunks first, because the generator reads them from the disk.
func (p painter) Paint(l *tick.Level, what port.Painting, done func(error)) {
	if maker, _ := p.levels.generator(l.Dim); maker != p.opt.Terrain {
		done(errNotOfTheGame)
		return
	}
	if what.Seed == 0 {
		what.Seed = p.rand.Int64()
	}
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
			p.opt.Engine.Post(func() {
				switch {
				case err != nil:
				case painted == nil:
					err = cmds.ErrNoRoom
				case !slices.Contains(p.openLevels(), l):
					err = port.ErrUnsaved
				default:
					p.show(l, painted, func() { done(nil) })
					return
				}
				done(err)
			})
		}()
	})
}

// show puts the changes into the world like a structure.
func (g *Game) show(l *tick.Level, painted *port.Painted, done func()) {
	s := &structure.Structure{Palettes: [][]registry.State{nil}}
	tiles := map[geom.BlockPos]*nbt.Compound{}
	for _, c := range painted.Tiles {
		x, _ := c.Int32("x")
		y, _ := c.Int32("y")
		z, _ := c.Int32("z")
		tiles[geom.BlockPos{X: x, Y: y, Z: z}] = c
	}
	numbers := map[registry.State]int32{}
	add := func(at geom.BlockPos, state registry.State) {
		kind, known := numbers[state]
		if !known {
			kind = int32(len(numbers))
			numbers[state] = kind
			s.Palettes[0] = append(s.Palettes[0], state)
		}
		s.Cells = append(s.Cells, structure.Cell{At: at, Kind: kind, Data: tiles[at]})
		delete(tiles, at)
	}
	for _, b := range painted.Blocks {
		add(b.At, b.State)
	}
	for at := range tiles { // whose block was there already
		if now, ok := l.Blocks.Get(at); ok {
			add(at, now)
		}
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
	how := structure.Order{Integrity: 1, Seed: g.rand.Int64(), Bodies: true}
	g.blocks.Lay(l, s, how, func() {
		g.populate(l, s, how)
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
