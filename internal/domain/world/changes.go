package world

import (
	"cmp"
	"math/bits"
	"slices"
	"sync"
	"unsafe"

	"github.com/sirin-interact/gopher/internal/domain/geom"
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

type marks struct{ blocks, relight Cells }

// maxSpare limits what one large edit leaves behind to 1 MiB.
const maxSpare = 1 << 20 / int(unsafe.Sizeof(marks{}))

// changes is what happened to a column since publishing and lighting last looked at it. Bits are indexes into Sec.
type changes struct {
	world   *World
	index   int
	due     [2]int32 // position in the list of a TickQueue plus one
	marks   []*marks
	blocks  uint64
	relight uint64
	light   [2]uint64
	editing [2]uint64
	joined  bool
	listed  bool
}

// touched lists the changed columns. Several workers may add to it, each for its own columns.
type touched struct {
	mu    sync.Mutex
	cols  []*Column
	spare []*marks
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

func (t *touched) take() *marks {
	t.mu.Lock()
	defer t.mu.Unlock()
	n := len(t.spare)
	if n == 0 {
		return new(marks)
	}
	m := t.spare[n-1]
	t.spare = t.spare[:n-1]
	return m
}

func (t *touched) give(m *marks) {
	*m = marks{}
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.spare) < maxSpare {
		t.spare = append(t.spare, m)
	}
}

func (t *touched) remove(c *Column) {
	for i, m := range c.changes.marks {
		if m != nil {
			t.give(m)
			c.changes.marks[i] = nil
		}
	}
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
	m := ch.marks[section]
	if m == nil {
		m = w.touched.take()
		ch.marks[section] = m
	}
	m.blocks.add(i)
	ch.blocks |= 1 << uint(section)
	if relight {
		m.relight.add(i)
		ch.relight |= 1 << uint(section)
	}
	if w.watch != nil {
		w.watch(c.Pos.X, int32(section-1)+w.minY>>4, c.Pos.Z)
	}
}

// changedMany is changed for a set of cells.
func (c *Column) changedMany(section int, cells, relight *Cells) {
	c.touch()
	ch := &c.changes
	w := ch.world
	if w == nil {
		c.LightValid = c.LightValid && *relight == Cells{}
		return
	}
	m := ch.marks[section]
	if m == nil {
		m = w.touched.take()
		ch.marks[section] = m
	}
	for i := range cells {
		m.blocks[i] |= cells[i]
		m.relight[i] |= relight[i]
	}
	ch.blocks |= 1 << uint(section)
	if *relight != (Cells{}) {
		ch.relight |= 1 << uint(section)
	}
	if w.watch != nil {
		w.watch(c.Pos.X, int32(section-1)+w.minY>>4, c.Pos.Z)
	}
}

// Changed returns the columns changed since ClearChanges, ordered by z, then x. The slice is valid until the next change.
func (w *World) Changed() []*Column {
	slices.SortFunc(w.touched.cols, func(a, b *Column) int {
		return cmp.Or(cmp.Compare(a.Pos.Z, b.Pos.Z), cmp.Compare(a.Pos.X, b.Pos.X))
	})
	return w.touched.cols
}

// ClearChanges starts a new record. Call it right after publishing. Work that light has not done yet stays.
func (w *World) ClearChanges() {
	keep := w.touched.cols[:0]
	for _, c := range w.touched.cols {
		ch := &c.changes
		for b := ch.blocks &^ ch.relight; b != 0; b &= b - 1 {
			i := bits.TrailingZeros64(b)
			w.touched.give(ch.marks[i])
			ch.marks[i] = nil
		}
		for b := ch.blocks & ch.relight; b != 0; b &= b - 1 {
			ch.marks[bits.TrailingZeros64(b)].blocks = Cells{}
		}
		ch.blocks, ch.light = 0, [2]uint64{}
		ch.listed = c.NeedsLight()
		if ch.listed {
			keep = append(keep, c)
		}
	}
	clear(w.touched.cols[len(keep):])
	w.touched.cols = keep
}

// ChangedSections has a bit for every index of Sec with changed blocks.
func (c *Column) ChangedSections() uint64 { return c.changes.blocks }

// ChangedCells returns the changed blocks of a section named by ChangedSections.
func (c *Column) ChangedCells(section int) *Cells { return &c.changes.marks[section].blocks }

// Changed reports whether the block at p has changed since ClearChanges.
func (c *Column) Changed(p geom.BlockPos) bool {
	rel := p.Y - c.Dim.MinY
	i := int(rel>>4) + 1
	return c.changes.blocks>>uint(i)&1 != 0 && c.ChangedCells(i).Has(cell(p.X, rel, p.Z))
}

// ChangedLight has a bit for every index of Sec whose light changed.
func (c *Column) ChangedLight(l Light) uint64 { return c.changes.light[l] }

// NeedsLight reports whether light is missing or out of date.
func (c *Column) NeedsLight() bool {
	return c.Status == Full && (c.changes.relight != 0 || c.changes.joined || !c.LightValid)
}

// Joined reports whether the light at the chunk border has not been compared with the neighbours yet.
func (c *Column) Joined() bool { return c.changes.joined }

// RelightSections has a bit for every index of Sec with blocks whose light must be computed again.
func (c *Column) RelightSections() uint64 { return c.changes.relight }

// RelightCells returns those blocks for a section named by RelightSections.
func (c *Column) RelightCells(section int) *Cells { return &c.changes.marks[section].relight }

// Relit records that all light of the column is up to date.
func (c *Column) Relit() {
	ch := &c.changes
	if !c.LightValid {
		c.touch()
		if ch.world != nil {
			ch.light = [2]uint64{Glow: 1<<len(c.Sec) - 1}
			if c.Dim.SkyLight {
				ch.light[Sky] = ch.light[Glow]
			}
		}
	}
	for b := ch.relight; b != 0; b &= b - 1 {
		i := bits.TrailingZeros64(b)
		if ch.blocks>>uint(i)&1 != 0 {
			ch.marks[i].relight = Cells{}
			continue
		}
		ch.world.touched.give(ch.marks[i])
		ch.marks[i] = nil
	}
	ch.relight, ch.joined, c.LightValid = 0, false, true
}

// Unlit records that the light of the column has to be computed from nothing.
func (c *Column) Unlit() {
	c.LightValid = false
	c.touch()
}

// Watch calls f with the position of the section after every block write, possibly on several workers at once. Nil turns it off.
func (w *World) Watch(f func(x, y, z int32)) { w.watch = f }
