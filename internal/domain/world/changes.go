package world

import (
	"cmp"
	"math/bits"
	"slices"
	"sync"
	"unsafe"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Cells is a set of cells of one section.
type Cells [Volume / 64]uint64

// Add puts a cell into the set.
func (s *Cells) Add(i int) { s.add(i) }

func (s *Cells) add(i int) { s[i>>6&63] |= 1 << (i & 63) }

func (s *Cells) Has(i int) bool { return s[i>>6&63]>>(i&63)&1 != 0 }

// Len returns how many cells there are.
func (s *Cells) Len() (n int) {
	for _, word := range s {
		n += bits.OnesCount64(word)
	}
	return n
}

// Each calls f for every cell in ascending order.
func (s *Cells) Each(f func(i int)) {
	for w, word := range s {
		for ; word != 0; word &= word - 1 {
			f(w<<6 | bits.TrailingZeros64(word))
		}
	}
}

// Sections is a set of indexes into Sec.
type Sections [(MaxSections + 2) / 64]uint64

// Add puts an index into the set.
func (s *Sections) Add(i int) { s[i>>6&3] |= 1 << (i & 63) }

func (s *Sections) drop(i int) { s[i>>6&3] &^= 1 << (i & 63) }

func (s *Sections) Has(i int) bool { return s[i>>6&3]>>(i&63)&1 != 0 }

// Any reports whether there is anything in the set.
func (s *Sections) Any() bool { return s[0]|s[1]|s[2]|s[3] != 0 }

// Pop takes the lowest index out of a set that has any.
func (s *Sections) Pop() int {
	for w, word := range s {
		if word != 0 {
			s[w] = word & (word - 1)
			return w<<6 | bits.TrailingZeros64(word)
		}
	}
	return 0
}

type marks struct{ blocks, relight Cells }

// maxSpare limits what one large edit leaves behind to 1 MiB.
const maxSpare = 1 << 20 / int(unsafe.Sizeof(marks{}))

// changes is what happened to a column since publishing and lighting last looked at it. Bits are indexes into Sec.
type changes struct {
	world   *World
	index   int
	due     [2]int32 // position in the list of a TickQueue plus one
	marks   []*marks // by index, nil as long as no block has changed
	blocks  Sections
	relight Sections
	light   [2]Sections
	editing [2]Sections
	hidden  bool     // see HideLight
	minded  Sections // where somebody minds every single block, see Mind
	worn    Sections // what was written to since Compact
	joined  bool
	listed  bool

	refers []geom.ChunkPos          // where the structures begin that reach into it
	learnt map[geom.ChunkPos][]Ruin // which those are, before it joins
}

// touched lists the changed columns. Several workers may add to it, each for its own columns.
type touched struct {
	mu    sync.Mutex
	cols  []*Column
	spare []*marks
	lists [][]*marks // for the next columns that change, without any marks
}

// maxLists is how many columns may change at once without new lists for the next ones.
const maxLists = 1 << 10

// of returns what has changed in a section, or nil.
func (ch *changes) of(section int) *marks {
	if section < len(ch.marks) {
		return ch.marks[section]
	}
	return nil
}

// newMarks is for a section of a column in the world that has none.
func (c *Column) newMarks(section int) *marks {
	ch := &c.changes
	m, list := ch.world.touched.take(ch.marks == nil)
	if ch.marks == nil {
		if ch.marks = list; list == nil {
			ch.marks = make([]*marks, len(c.Sec))
		}
	}
	ch.marks[section] = m
	return m
}

func (c *Column) list() {
	w := c.changes.world
	if w == nil {
		return
	}
	c.changes.listed = true
	w.touched.mu.Lock()
	w.touched.cols = append(w.touched.cols, c)
	w.touched.mu.Unlock()
}

// take returns empty marks, and a list for them if it is asked for one and has any.
func (t *touched) take(wantList bool) (m *marks, list []*marks) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if n := len(t.lists); wantList && n > 0 {
		list, t.lists = t.lists[n-1], t.lists[:n-1]
	}
	n := len(t.spare)
	if n == 0 {
		return new(marks), list
	}
	m = t.spare[n-1]
	t.spare = t.spare[:n-1]
	return m, list
}

func (t *touched) give(m *marks) {
	*m = marks{}
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.spare) < maxSpare {
		t.spare = append(t.spare, m)
	}
}

// giveList takes the list of a column without marks.
func (t *touched) giveList(c *Column) {
	if c.changes.marks != nil && len(t.lists) < maxLists {
		t.lists = append(t.lists, c.changes.marks)
	}
	c.changes.marks = nil
}

func (t *touched) remove(c *Column) {
	for i, m := range c.changes.marks {
		if m != nil {
			t.give(m)
			c.changes.marks[i] = nil
		}
	}
	t.giveList(c)
	if c.changes.listed {
		i := slices.Index(t.cols, c)
		t.cols = slices.Delete(t.cols, i, i+1)
	}
}

// touch records that something other than blocks changed.
func (c *Column) touch() {
	c.Rev++
	c.Dirty = true
	if !c.changes.listed {
		c.list()
	}
}

func (c *Column) changed(section, i int, relight bool) {
	c.touch()
	ch := &c.changes
	w := ch.world
	if w == nil {
		c.LightValid = c.LightValid && !relight
		return
	}
	w.edits.Add(1)
	m := ch.of(section)
	if m == nil {
		m = c.newMarks(section)
	}
	m.blocks.add(i)
	ch.blocks.Add(section)
	if relight {
		m.relight.add(i)
		ch.relight.Add(section)
	}
	c.seen(section)
}

// seen tells who watches the world that a section no longer is what it was a moment ago.
func (c *Column) seen(section int) {
	if w := c.changes.world; w != nil && w.watch != nil {
		w.watch(c.Pos.X, int32(section-1)+w.minY>>4, c.Pos.Z)
	}
}

// changedMany is changed for a set of cells, but leaves it to the caller to call seen.
func (c *Column) changedMany(section int, cells, relight *Cells) {
	c.touch()
	ch := &c.changes
	w := ch.world
	if w == nil {
		c.LightValid = c.LightValid && *relight == Cells{}
		return
	}
	w.edits.Add(1)
	m := ch.of(section)
	if m == nil {
		m = c.newMarks(section)
	}
	for i := range cells {
		m.blocks[i] |= cells[i]
		m.relight[i] |= relight[i]
	}
	ch.blocks.Add(section)
	if *relight != (Cells{}) {
		ch.relight.Add(section)
	}
}

// Changed returns the columns changed since ClearChanges, ordered by z, then x. The slice is valid until the next change.
func (w *World) Changed() []*Column {
	slices.SortFunc(w.touched.cols, func(a, b *Column) int {
		return cmp.Or(cmp.Compare(a.Pos.Z, b.Pos.Z), cmp.Compare(a.Pos.X, b.Pos.X))
	})
	return w.touched.cols
}

// ClearChanges starts a new record. Call it as soon as the old one was read, before anybody changes more. Work that light has not done
// yet stays.
func (w *World) ClearChanges() {
	if w.clearing != nil {
		w.clearing()
	}
	keep := w.touched.cols[:0]
	for _, c := range w.touched.cols {
		ch := &c.changes
		for left := ch.blocks; left.Any(); {
			i := left.Pop()
			if ch.relight.Has(i) {
				ch.marks[i].blocks = Cells{}
				continue
			}
			w.touched.give(ch.marks[i])
			ch.marks[i] = nil
		}
		ch.blocks, ch.light = Sections{}, [2]Sections{}
		ch.listed = c.NeedsLight()
		if ch.listed {
			keep = append(keep, c)
		}
		if !ch.relight.Any() {
			w.touched.giveList(c)
		}
	}
	clear(w.touched.cols[len(keep):])
	w.touched.cols = keep
}

// ChangedSections are those with changed blocks.
func (c *Column) ChangedSections() Sections { return c.changes.blocks }

// ChangedCells returns the changed blocks of a section named by ChangedSections.
func (c *Column) ChangedCells(section int) *Cells { return &c.changes.marks[section].blocks }

// Changed reports whether the block at p has changed since ClearChanges.
func (c *Column) Changed(p geom.BlockPos) bool {
	rel := p.Y - c.Dim.MinY
	i := int(rel>>4) + 1
	return c.changes.blocks.Has(i) && c.ChangedCells(i).Has(cell(p.X, rel, p.Z))
}

// ChangedLight are the sections whose light changed.
func (c *Column) ChangedLight(l Light) Sections { return c.changes.light[l] }

// NeedsLight reports whether light is missing or out of date.
func (c *Column) NeedsLight() bool {
	return c.Status == Full && (c.changes.relight.Any() || c.changes.joined || !c.LightValid)
}

// Joined reports whether the light at the chunk border has not been compared with the neighbours yet.
func (c *Column) Joined() bool { return c.changes.joined }

// RelightSections are those with blocks whose light must be computed again.
func (c *Column) RelightSections() Sections { return c.changes.relight }

// RelightCells returns those blocks for a section named by RelightSections.
func (c *Column) RelightCells(section int) *Cells { return &c.changes.marks[section].relight }

// Relit records that all light of the column is up to date.
func (c *Column) Relit() {
	ch := &c.changes
	if !c.LightValid {
		c.touch()
		if ch.world != nil {
			for i := range c.Sec {
				ch.light[Glow].Add(i)
			}
			if c.Dim.SkyLight {
				ch.light[Sky] = ch.light[Glow]
			}
		}
	}
	for left := ch.relight; left.Any(); {
		i := left.Pop()
		if ch.blocks.Has(i) {
			ch.marks[i].relight = Cells{}
			continue
		}
		ch.world.touched.give(ch.marks[i])
		ch.marks[i] = nil
	}
	ch.relight, ch.joined, c.LightValid = Sections{}, false, true
}

// Unlit records that the light of the column has to be computed from nothing.
func (c *Column) Unlit() {
	c.LightValid = false
	c.touch()
}

// Watch calls f with the position of the section after every block write, possibly on several workers at once. Nil turns it off.
func (w *World) Watch(f func(x, y, z int32)) { w.watch = f }

// WatchChunks calls f with the position of a chunk after it has come into the world or has left it. Nil turns it off.
func (w *World) WatchChunks(f func(geom.ChunkPos)) { w.coming = f }

// BeforeClear calls f whenever ClearChanges is about to end a record, for those who need all of it besides the caller. Nil turns it off.
func (w *World) BeforeClear(f func()) { w.clearing = f }

// Mindful is told about blocks that somebody has asked for with Mind.
type Mindful struct {
	// Changed is called after a block has changed, before Set returns.
	Changed func(p geom.BlockPos, before, after registry.State)
	// Lost is called when so many of a chunk have changed that nobody counts them, or when a chunk with such blocks goes away. Mind has to be called
	// again for all places there.
	Lost func(geom.ChunkPos)
}

// Heed sets who hears of the blocks that are asked for with Mind.
func (w *World) Heed(m Mindful) { w.mindful = m }

// Mind asks for all changes of blocks up to reach away from p, and a little farther. It is false when nobody
// would be told, also because some of these places are not loaded.
func (w *World) Mind(p geom.BlockPos, reach int32) bool {
	if w.mindful.Changed == nil {
		return false
	}
	low, high := geom.BlockPos{X: p.X - reach, Y: p.Y - reach, Z: p.Z - reach}.Chunk(), geom.BlockPos{X: p.X + reach, Y: p.Y + reach, Z: p.Z + reach}.Chunk()
	from, to := max(int((p.Y-reach-w.minY)>>4), 0)+1, min(int((p.Y+reach-w.minY)>>4), int(w.Dim.Sections)-1)+1
	for x := low.X; x <= high.X; x++ {
		for z := low.Z; z <= high.Z; z++ {
			c := w.Column(geom.ChunkPos{X: x, Z: z})
			if c == nil {
				return false
			}
			for i := from; i <= to; i++ {
				c.changes.minded.Add(i)
			}
		}
	}
	return true
}

// noted tells who minds a cell that it has changed.
func (c *Column) noted(section, i int, before, after uint16) {
	p := geom.BlockPos{X: c.Pos.X<<4 | int32(i&15), Y: c.Dim.MinY + int32(section-1)<<4 + int32(i>>8), Z: c.Pos.Z<<4 | int32(i>>4&15)}
	c.changes.world.mindful.Changed(p, registry.State(before), registry.State(after))
}
