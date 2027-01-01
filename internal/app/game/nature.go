package game

import (
	"context"

	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// nature is what the code of the game makes for plugins.
type nature struct{ *Game }

func (n nature) Fix(ctx context.Context, kind port.OldKind, from int32, thing []byte) ([]byte, error) {
	if f, ok := n.opt.Terrain.(port.Fixer); ok {
		return f.Fix(ctx, kind, from, thing)
	}
	return nil, plugapi.ErrUnsupported
}

func (n nature) Painter(l *tick.Level) func(context.Context, port.Painting) (*port.Painted, error) {
	p, ok := n.opt.Terrain.(port.Painter)
	if !ok {
		return nil
	}
	dim := l.Dim
	return func(ctx context.Context, what port.Painting) (*port.Painted, error) { return p.Paint(ctx, dim, what) }
}

func (n nature) Sketcher(l *tick.Level) plugapi.Sketch {
	s, ok := n.opt.Terrain.(port.Sketcher)
	if !ok {
		return nil
	}
	dim := l.Dim
	return func(ctx context.Context, what port.Painting, aside bool) (*port.Painted, error) {
		if aside {
			return s.Sketch(ctx, dim, what, n.copies(l))
		}
		return s.Sketch(ctx, dim, what, scenes(l))
	}
}

func (n nature) Remaker(l *tick.Level) func(context.Context, *int64, geom.ChunkPos) (*world.Column, error) {
	dim := l.Dim
	if n.land(l).byPlugin {
		return nil
	}
	maker, err := n.levels.generator(dim)
	if err != nil {
		return nil
	}
	if maker != n.opt.Terrain {
		return func(ctx context.Context, _ *int64, p geom.ChunkPos) (*world.Column, error) {
			c, _, err := maker.Generate(ctx, dim, p) // the same with every seed
			return c, err
		}
	}
	r, ok := maker.(port.Remaker)
	if !ok {
		return nil
	}
	finish := n.levels.finish(dim)
	return func(ctx context.Context, seed *int64, p geom.ChunkPos) (*world.Column, error) {
		return finish.work(r.Remake(ctx, dim, seed, p))
	}
}
