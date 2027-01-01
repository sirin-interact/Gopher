package chunks

import (
	"cmp"
	"context"
	"errors"
	"math/bits"
	"slices"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/feature"
)

// Land hands out finished chunks to many goroutines. What grows in a chunk may reach into its neighbours, so a chunk is finished once the
// eight around it are decorated as well. Each of them is made and decorated once, as long as it stays in memory.
type Land struct {
	g      *Generator
	most   int // unfinished chunks that stay in memory
	makers sync.Pool
	shelf  *shelf
	atHand int // readyMost

	mu    sync.Mutex
	cells map[place]*cell
	clock uint64
	ready []*cell // those whose blocks are not put away, without the ones that somebody has made or fetched and not dropped yet
	made  int     // how often a ground was made
	done  int     // cells that nobody around needs any more, which still have their blocks
	gone  int     // and those that have none
}

// A chunk that nobody around needs any more only stays for somebody who asks for it again. An unfinished one that is forgotten costs much more, as all around it
// have to be made once more. And when one is gone its neighbours still want to know that it was there.
const (
	doneShare = 4 // for so many unfinished ones a done one stays,
	goneTimes = 8 // and for each of them so many that are gone
)

// readyMost is how many chunks that nobody uses have their blocks at hand. The others are packed, which takes a ninth of the room. A chunk is asked for again
// with the ones beside it, and then with the next row of chunks, which is too long to wait for.
const readyMost = 64

type place struct{ x, z int32 }

// cell is a chunk on its way.
type cell struct {
	at   place
	used uint64 // when somebody asked for it last, and
	hold int    // how many use it now. Both belong to the lock of the land

	sync.Mutex                // for everything below
	chunk      *feature.Chunk // the ground, and what was put on it
	rest       rest           // its blocks and biomes while it has none
	from       uint16         // which chunks have put their part into it: bit i when it is the i-th of the nine around that chunk
	seen       uint16         // and which ones have looked at it with their own blocks, after which they do not need it any more
	fitted     bool           // its blocks have looked at their neighbours
	gone       bool           // it was done, and has no blocks any more
}

const allNine = 1<<9 - 1

// done reports whether nobody around needs it any more.
func (c *cell) done() bool { return c.from == allNine && c.seen == allNine }

// NewLand keeps up to so many unfinished chunks, and a quarter as many finished ones. Around a player who sees 32 chunks far about 1000 are unfinished. One of the overworld takes about 400 kB while it is made and when somebody has just asked for it, and
// else 45 kB.
func (g *Generator) NewLand(most int) *Land {
	return &Land{g: g, most: max(most, 64), cells: map[place]*cell{}, shelf: &shelf{size: int(g.o.Height) << 8}, atHand: readyMost}
}

// With lends a maker that nobody else uses meanwhile.
func (l *Land) With(use func(m *Maker) error) error {
	m, _ := l.makers.Get().(*Maker)
	if m == nil {
		var err error
		if m, err = l.g.NewMaker(); err != nil {
			return err
		}
		m.ground.Lend = l.shelf.take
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
			apart := &Land{g: l.g, most: near * near, cells: map[place]*cell{}, shelf: l.shelf, atHand: readyMost}
			err = apart.finish(ctx, m, x, z, use)
			apart.Trim(0)
		}
		return err
	})
}

var errTorn = errors.New("parts of the chunk are missing")

func (l *Land) finish(ctx context.Context, m *Maker, x, z int32, use func(c *feature.Chunk) error) error {
	w := work{l: l, m: m}
	block := l.take(x, z)
	defer func() { l.drop(block, &w) }()
	// Whoever makes the chunk beside this one at the same time needs most of the same ones. So what somebody else works on is left for later, and both make
	// different ones, where else the second would wait for the first all the time.
	if err := twice(ctx, len(block), func(i int, wait bool) (bool, error) {
		c := block[i]
		if !wait && !c.TryLock() {
			return false, nil
		} else if wait {
			c.Lock()
		}
		defer c.Unlock()
		if c.chunk == nil && !c.gone {
			c.chunk = m.Ground(c.at.x, c.at.z)
			w.has(c)
			w.made++
		}
		return true, nil
	}); err != nil {
		return err
	}
	if err := twice(ctx, 9, func(i int, wait bool) (bool, error) {
		nine := around(block, mid-1+i%3, mid-1+i/3)
		if !wait && !tryLock(nine) {
			return false, nil
		} else if wait {
			lock(nine)
		}
		return true, w.decorate(nine)
	}); err != nil {
		return err
	}
	nine := around(block, mid, mid)
	c := nine[4]
	lock(nine)
	if c.gone {
		for _, n := range nine {
			n.Unlock()
		}
		return errTorn
	}
	w.open(c)
	if !c.fitted {
		if c.chunk.WakeOnce(); len(c.chunk.Loose) > 0 {
			m.Fit(w.chunks(nine))
		}
		c.fitted = true
		for i, n := range nine {
			if n.seen |= 1 << i; n.done() {
				w.done++
			}
		}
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

// twice does up to 32 things. Those that somebody is in the way of come last, and are waited for.
func twice(ctx context.Context, n int, do func(i int, wait bool) (done bool, err error)) error {
	var left uint32
	for i := range n {
		if err := ctx.Err(); err != nil {
			return err
		}
		done, err := do(i, false)
		if err != nil {
			return err
		}
		if !done {
			left |= 1 << i
		}
	}
	for ; left != 0; left &= left - 1 {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := do(bits.TrailingZeros32(left), true); err != nil {
			return err
		}
	}
	return nil
}

// work is one call of finish.
type work struct {
	l      *Land
	m      *Maker
	opened [near * near]*cell // those that it has made or fetched: each of them once, as nobody puts away what is in use
	n      int
	made   int // grounds
	done   int // cells that became so
}

func (w *work) has(c *cell) {
	w.opened[w.n] = c
	w.n++
}

// open brings the blocks of a chunk back that is there. It is locked.
func (w *work) open(c *cell) *feature.Chunk {
	if c.chunk.States == nil {
		w.l.shelf.fetch(&c.rest, c.chunk)
		w.has(c)
	}
	return c.chunk
}

func (w *work) chunks(nine [9]*cell) (l [9]*feature.Chunk) {
	for i, c := range nine {
		l[i] = w.open(c)
	}
	return l
}

// decorate puts the features of the chunk in the middle, unless somebody did so already. It unlocks all nine.
func (w *work) decorate(nine [9]*cell) error {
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
		w.m.Decorate(w.chunks(nine))
		for i, c := range nine {
			if c.from |= 1 << i; c.done() {
				w.done++
			}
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

// tryLock takes all nine when nobody has one of them.
func tryLock(nine [9]*cell) bool {
	for i, c := range nine {
		if !c.TryLock() {
			for _, c := range nine[:i] {
				c.Unlock()
			}
			return false
		}
	}
	return true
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

// drop gives them back, with those that have their blocks now and had none before. It forgets the ones that were not used for the longest time when there are too
// many, and puts the blocks of others away.
func (l *Land) drop(block [near * near]*cell, w *work) {
	l.mu.Lock()
	for _, c := range block {
		c.hold--
	}
	l.ready = append(l.ready, w.opened[:w.n]...)
	l.made += w.made
	l.done += w.done
	l.clean()
	old := l.old()
	l.mu.Unlock()
	if len(old) == 0 {
		return
	}
	for _, c := range old {
		c.Lock()
		l.shelf.lay(&c.rest, c.chunk)
		c.Unlock()
	}
	l.mu.Lock()
	for _, c := range old {
		c.hold--
	}
	l.mu.Unlock()
}

// old takes some out of ready when there are too many, those first that nobody asked for since the longest, and holds them.
func (l *Land) old() (some []*cell) {
	if len(l.ready) <= l.atHand {
		return nil
	}
	slices.SortFunc(l.ready, func(a, b *cell) int { return cmp.Compare(a.used, b.used) })
	some = make([]*cell, 0, len(l.ready)-l.atHand*3/4)
	kept := l.ready[:0]
	for i, c := range l.ready {
		if len(l.ready)-i > l.atHand*3/4 && c.hold == 0 {
			c.hold++
			some = append(some, c)
		} else {
			kept = append(kept, c)
		}
	}
	clear(l.ready[len(kept):])
	l.ready = kept
	return some
}

// clean makes room when there is too much of something.
func (l *Land) clean() {
	if most := l.most / doneShare; l.done > most+most/4 {
		l.oldest(l.done-most, func(c *cell) bool { return c.done() && !c.gone }, func(c *cell) {
			l.shelf.free(&c.rest, c.chunk)
			c.chunk, c.gone = nil, true
			l.done--
			l.gone++
		})
	}
	if n := len(l.cells) - l.done - l.gone; n > l.most+l.most/4 {
		l.oldest(n-l.most, func(c *cell) bool { return !c.done() }, l.forget)
	}
	if most := l.most * goneTimes; l.gone > most+most/4 {
		l.oldest(l.gone-most, func(c *cell) bool { return c.gone }, l.forget)
	}
}

// Trim forgets chunks that nobody uses, those first that were not asked for the longest, until at most so many are left. It returns
// how many that are.
func (l *Land) Trim(keep int) (left int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.oldest(len(l.cells)-keep, func(*cell) bool { return true }, l.forget)
	return len(l.cells)
}

// oldest does something to n cells of a kind that nobody uses, those first that were not asked for the longest. Who calls it has the lock, and as nobody holds the
// cells nobody changes them.
func (l *Land) oldest(n int, kind func(c *cell) bool, do func(c *cell)) {
	if n <= 0 {
		return
	}
	var some []*cell
	for _, c := range l.cells {
		if c.hold == 0 && kind(c) {
			some = append(some, c)
		}
	}
	slices.SortFunc(some, func(a, b *cell) int { return cmp.Compare(a.used, b.used) })
	for _, c := range some[:min(n, len(some))] {
		do(c)
	}
	l.ready = slices.DeleteFunc(l.ready, func(c *cell) bool { return c.hold == 0 && c.chunk == nil })
}

func (l *Land) forget(c *cell) {
	switch {
	case c.gone:
		l.gone--
	case c.done():
		l.done--
	}
	l.shelf.free(&c.rest, c.chunk)
	c.chunk = nil
	delete(l.cells, c.at)
}
