package building

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// Singles lays out structures that somebody asks for, one at a time and wherever that is. One goroutine at a time reads them.
type Singles struct {
	*Planner
	kinds map[string]*kind
}

// NewSingles needs no set of structures.
func NewSingles(o Options) (*Singles, error) {
	p, err := NewPlanner(o, nil)
	return &Singles{p, map[string]*kind{}}, err
}

// Single is a structure or a pool that is ready to be laid out. Many goroutines may do that.
type Single struct {
	p    *Planner
	kind *kind
	at   *geom.BlockPos // where a jigsaw begins. Others begin in a chunk
}

// Structure reads a structure.
func (l *Singles) Structure(id string) (*Single, error) {
	k := l.kinds[id]
	if k == nil {
		var err error
		if k, err = l.kind(id, true); err != nil {
			return nil, err
		}
		l.kinds[id] = k
	}
	return &Single{p: l.Planner, kind: k}, nil
}

// leash is how many blocks the pieces of a jigsaw may be away from its beginning.
const leash = 80

// Jigsaw reads a pool of which one piece comes to a place with the jigsaw that has the name of the target, and others to that.
func (l *Singles) Jigsaw(id, target string, steps int32, at geom.BlockPos) (*Single, error) {
	of, err := l.pool(id)
	if err != nil {
		return nil, err
	}
	l.settle()
	j := &jigsaw{start: of, anchor: l.word(target), steps: steps, wide: leash, high: leash, liquids: "apply_waterlogging"}
	return &Single{p: l.Planner, kind: &kind{id: id, layout: j}, at: &at}, nil
}

// Start lays the structure out in a chunk. Nobody asks for the biome. It is nil when there cannot be one. An error that wraps ErrUnsupported
// means that a piece is known, but not how it is built.
func (k *Single) Start(land Land, x, z int32) (*Start, error) {
	s := &site{Planner: k.p, land: land, r: random.NewWorldGen(random.NewLegacy(0)), x: x, z: z}
	s.r.SetLargeFeatureSeed(k.p.seed, x, z)
	var build func() []Piece
	var ok bool
	if j, grows := k.kind.layout.(*jigsaw); grows && k.at != nil {
		if len(j.start.cards) == 0 {
			return nil, nil
		}
		_, build, ok = j.from(&growth{of: j, r: s.stream(), land: land}, s, *k.at)
	} else {
		_, build, ok = k.kind.layout.find(s)
	}
	if !ok {
		return nil, nil
	}
	pieces := build()
	for _, piece := range pieces {
		if _, ok := piece.(placer); !ok {
			return nil, fmt.Errorf("%w: building %s", ErrUnsupported, k.kind.id)
		}
	}
	return start(k.kind, pieces, x, z), nil
}

// Put puts down what the middle chunk of an area has of a structure.
func (k *Single) Put(a *feature.Area, s *Start, r random.Source) {
	j := k.job(a, s, r)
	for _, piece := range s.Pieces {
		if b := piece.Box(); b.X1 >= j.box.X0 && b.X0 <= j.box.X1 && b.Z1 >= j.box.Z0 && b.Z0 <= j.box.Z1 {
			piece.(placer).place(j)
		}
	}
	if q, ok := k.kind.layout.(finishing); ok {
		q.finish(j, s)
	}
}

// job is the work at a structure in a chunk. Here the lowest and the highest layer of the world count too, unlike in new chunks.
func (k *Single) job(a *feature.Area, s *Start, r random.Source) *job {
	j := k.p.job(a, s, r)
	j.box.Y0, j.box.Y1 = a.Bottom, a.Top
	return j
}

// PutPiece puts down what the middle chunk of an area has of one piece.
func (k *Single) PutPiece(a *feature.Area, s *Start, piece Piece, r random.Source, keeps bool) {
	j := k.job(a, s, r)
	j.keeps = keeps
	piece.(placer).place(j)
}
