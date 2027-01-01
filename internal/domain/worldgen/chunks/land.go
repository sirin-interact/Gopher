package chunks

import (
	"context"
	"errors"
	"math"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// Land hands out finished chunks to many goroutines. What grows in a chunk may reach into its neighbours, so a chunk is finished once the
// eight around it are decorated as well. Each of them is made and decorated once, as long as it stays in memory.
type Land struct {
	g      *Generator
	most   int // cells that stay in memory
	makers sync.Pool

	mu    sync.Mutex
	cells map[place]*cell
	clock uint64
}

type place struct{ x, z int32 }

// cell is a chunk on its way.
type cell struct {
	at   place
	used uint64 // when somebody asked for it last, and
	hold int    // how many use it now. Both belong to the lock of the land

	sync.Mutex                // for everything below
	chunk      *feature.Chunk // the ground, and what was put on it
	from       uint16         // which chunks have put their part into it: bit i when it is the i-th of the nine around that chunk
	fitted     bool           // its blocks have looked at their neighbours
}

// NewLand keeps up to so many unfinished and finished chunks. Each of them takes about 400 kB in the overworld.
func (g *Generator) NewLand(most int) *Land {
	return &Land{g: g, most: max(most, 64), cells: map[place]*cell{}}
}

// With lends a maker that nobody else uses meanwhile.
func (l *Land) With(use func(m *Maker) error) error {
	m, _ := l.makers.Get().(*Maker)
	if m == nil {
		var err error
		if m, err = l.g.NewMaker(); err != nil {
			return err
		}
	}
	defer l.makers.Put(m)
	return use(m)
}

// Chunk makes a chunk and gives it to use, which may read it until it returns.
func (l *Land) Chunk(ctx context.Context, x, z int32, use func(c *feature.Chunk) error) error {
	return l.With(func(m *Maker) error {
		err := l.finish(ctx, m, x, z, use)
		if errors.Is(err, errTorn) {
			// a neighbour was decorated, forgotten and made again. What it had put here before is gone, so everything is made anew, apart
			apart := &Land{g: l.g, most: near * near, cells: map[place]*cell{}}
			err = apart.finish(ctx, m, x, z, use)
		}
		return err
	})
}

var errTorn = errors.New("parts of the chunk are missing")

func (l *Land) finish(ctx context.Context, m *Maker, x, z int32, use func(c *feature.Chunk) error) error {
	block := l.take(x, z)
	defer l.drop(block)
	for _, c := range block {
		if err := ctx.Err(); err != nil {
			return err
		}
		c.Lock()
		if c.chunk == nil {
			c.chunk = m.Ground(c.at.x, c.at.z)
		}
		c.Unlock()
	}
	for i := range 9 {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := decorate(m, around(block, mid-1+i%3, mid-1+i/3)); err != nil {
			return err
		}
	}
	nine := around(block, mid, mid)
	c := nine[4]
	lock(nine)
	if !c.fitted {
		m.Fit(chunksOf(nine))
		c.fitted = true
	}
	for i, n := range nine {
		if i != 4 {
			n.Unlock()
		}
	}
	defer c.Unlock()
	c.chunk.Ruins = m.Ruins(x, z) // new ones each time, because whoever gets them may change them
	return use(c.chunk)
}

// decorate puts the features of the chunk in the middle, unless somebody did so already.
func decorate(m *Maker, nine [9]*cell) error {
	lock(nine)
	defer func() {
		for _, c := range nine {
			c.Unlock()
		}
	}()
	done := 0
	for i, c := range nine {
		if c.from>>i&1 != 0 {
			done++
		}
	}
	switch done {
	case 9:
		return nil
	case 0:
		m.Decorate(chunksOf(nine))
		for i, c := range nine {
			c.from |= 1 << i
		}
		return nil
	}
	return errTorn
}

// lock takes cells in the order in which they lie in the world. All do so, so nobody waits for another in a circle.
func lock(nine [9]*cell) {
	for _, c := range nine {
		c.Lock()
	}
}

func chunksOf(nine [9]*cell) (l [9]*feature.Chunk) {
	for i, c := range nine {
		l[i] = c.chunk
	}
	return l
}

// around returns the nine cells around one of a block, by z and x.
func around(block [near * near]*cell, x, z int) (nine [9]*cell) {
	for i := range nine {
		nine[i] = block[(z+i/3-1)*near+x+i%3-1]
	}
	return nine
}

const (
	near = 5 // a finished chunk needs the ground of so many chunks in each direction, itself in the middle
	mid  = near / 2
)

// take holds the chunks around a place, by z and x.
func (l *Land) take(x, z int32) (block [near * near]*cell) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.clock++
	for i := range block {
		at := place{x + int32(i%near) - mid, z + int32(i/near) - mid}
		c := l.cells[at]
		if c == nil {
			c = &cell{at: at}
			l.cells[at] = c
		}
		c.used, c.hold = l.clock, c.hold+1
		block[i] = c
	}
	return block
}

// drop gives them back, and forgets the ones that were not used for the longest time when there are too many.
func (l *Land) drop(block [near * near]*cell) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, c := range block {
		c.hold--
	}
	if len(l.cells) > l.most+l.most/4 {
		l.forget(l.most)
	}
}

// Trim forgets chunks that nobody uses, those first that were not asked for the longest, until at most so many are left. It returns
// how many that are.
func (l *Land) Trim(keep int) (left int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.forget(keep)
	return len(l.cells)
}

// forget does what Trim does, for somebody who has the lock.
func (l *Land) forget(keep int) {
	for len(l.cells) > keep { // everything older than half of the time that the cells span, until enough are gone
		oldest := uint64(math.MaxUint64)
		for _, c := range l.cells {
			if c.hold == 0 {
				oldest = min(oldest, c.used)
			}
		}
		if oldest > l.clock {
			return // all are in use
		}
		limit := oldest + (l.clock-oldest)/2
		for at, c := range l.cells {
			if c.hold == 0 && c.used <= limit {
				delete(l.cells, at)
			}
		}
	}
}
