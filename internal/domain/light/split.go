package light

import (
	"cmp"
	"math"
	"slices"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Task is a whole island or one strip of a large one. A worker may run
// several tasks in turn, including all the strips of the same island.
type Task struct {
	Island []*world.Column
	part   *strip
}

type division struct {
	left    atomic.Int32
	origin  geom.ChunkPos
	alongX  bool
	ordered []*world.Column
	parts   []strip
}

type strip struct {
	division  *division
	low, high int32 // inclusive, including the neighbours of the island
	cols      []*world.Column
	edges     [2]boundary
	suspect   []geom.ChunkPos
	edits     []world.LightEdit
	failed    bool
}

// A boundary holds just the work that would read or write another strip.
// Positions are relative to the origin of the whole island.
type boundary struct {
	borders []border
	fade    [16][]place
	spread  []place
}

type border struct {
	column *world.Column
	face   geom.Face
}

// Tasks splits the groups of Group for a pool of workers. Run each task
// once before the next call to Group or Tasks.
func (g *Islands) Tasks(cols []*world.Column, workers int) []Task {
	clear(g.tasks)
	g.tasks = g.tasks[:0]
	n := 0
	for _, island := range g.Group(cols) {
		// Small islands cost less to light than to split and join again.
		count := min(workers, len(island)/4)
		if count < 2 {
			g.tasks = append(g.tasks, Task{Island: island})
			continue
		}
		if n == len(g.splits) {
			g.splits = append(g.splits, new(division))
		}
		d := g.splits[n]
		n++
		d.split(island, count)
		for i := range d.parts {
			g.tasks = append(g.tasks, Task{Island: island, part: &d.parts[i]})
		}
	}
	return g.tasks
}

func (d *division) axis(p geom.ChunkPos) int32 {
	if d.alongX {
		return p.X
	}
	return p.Z
}

// Cut across the longer side, keeping whole rows together. The first
// and last strips extend out to the usual limit checked by mayTouch.
func (d *division) split(cols []*world.Column, count int) {
	low, high := cols[0].Pos.X, cols[0].Pos.X
	for _, c := range cols {
		low, high = min(low, c.Pos.X), max(high, c.Pos.X)
	}
	d.origin = geom.ChunkPos{X: low - 2, Z: cols[0].Pos.Z - 2}
	d.alongX = high-low > cols[len(cols)-1].Pos.Z-cols[0].Pos.Z
	if d.alongX {
		d.ordered = append(d.ordered[:0], cols...)
		cols = d.ordered
		slices.SortFunc(cols, func(a, b *world.Column) int {
			return cmp.Or(cmp.Compare(a.Pos.X, b.Pos.X), cmp.Compare(a.Pos.Z, b.Pos.Z))
		})
	}
	d.parts = slices.Grow(d.parts[:0], count)
	low = math.MinInt32
	for len(cols) > 0 {
		end := (len(cols) + count - 1) / count
		for end < len(cols) && d.axis(cols[end].Pos) == d.axis(cols[end-1].Pos) {
			end++
		}
		high = math.MaxInt32
		if end < len(cols) {
			high = d.axis(cols[end].Pos) - 1
		}
		d.parts = d.parts[:len(d.parts)+1]
		p := &d.parts[len(d.parts)-1]
		p.division, p.low, p.high, p.cols = d, low, high, cols[:end:end]
		if end == len(cols) {
			break
		}
		cols, low, count = cols[end:], high+1, count-1
	}
	d.left.Store(int32(len(d.parts)))
}

func (p *strip) owns(pos geom.ChunkPos) bool {
	x := p.division.axis(pos)
	return p.low <= x && x <= p.high
}

// join runs on the last worker, after every strip has stopped writing.
// No worker waits for another. Even a single worker can finish the job.
func (k *Worker) join(d *division) {
	for i := range d.parts {
		p := &d.parts[i]
		k.failed = k.failed || p.failed
		for _, pos := range p.suspect {
			k.distrust(pos)
		}
		p.suspect = p.suspect[:0]
	}
	for _, kind := range [...]world.Light{world.Glow, world.Sky} {
		if kind == world.Sky && !k.world.Dim.SkyLight {
			continue
		}
		k.begin(kind)
		for i := range d.parts {
			b := &d.parts[i].edges[kind]
			if !k.failed {
				k.resume(b)
			}
			clear(b.borders)
			b.borders, b.spread = b.borders[:0], b.spread[:0]
			for j := range b.fade {
				b.fade[j] = b.fade[j][:0]
			}
		}
		k.runFade()
		k.runSpread()
	}
	// Until this point both the local changes and those across cuts are
	// private edits. A failed allocation rolls all of them back together.
	k.finish()
	for i := range d.parts {
		p := &d.parts[i]
		finishEdits(p.edits, k.failed)
		p.edits, p.cols = p.edits[:0], nil
	}
	clear(d.ordered)
	d.ordered = d.ordered[:0]
}

func (k *Worker) resume(b *boundary) {
	for _, edge := range b.borders {
		k.queueFace(edge.column, edge.face)
	}
	for level, entries := range b.fade {
		k.fade[level] = append(k.fade[level], entries...)
	}
	// The source may have got brighter or darker while the other strip
	// was at work. Use the level it has now, just as after a fade.
	for _, e := range b.spread {
		p := e & positionMask
		if level := k.at(p).levels.At(p.index()); level > 1 {
			k.spread[level] = append(k.spread[level], e|shaped)
		}
	}
}
