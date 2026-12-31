package encounters

import (
	"github.com/sirin-interact/gopher/internal/domain/ambience"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// raidsBegin reports whether raids can begin at a place, as its dimension, its biome and the time say.
func (s *Service) raidsBegin(l *land, at geom.BlockPos) bool {
	x := ambience.Scene{Dimension: l.Dim.Type, Biome: registry.None, Clock: func(clock key.Key) int64 { return s.env.Entities().DayTime(l.Level, clock) }}
	if c := l.Blocks.Column(at.Chunk()); c != nil {
		x.Biome = c.Biome(at.X, at.Y, at.Z)
	}
	return s.mayBegin.Is(&x)
}
