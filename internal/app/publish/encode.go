package publish

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// worker holds what one goroutine of the publish phase reuses. Outside of that phase the first one belongs to the tick goroutine.
type worker struct {
	p     *Publisher
	index int

	hiding *hiding

	packet    []byte
	chunkBody []byte // kept separate while batch start is encoded
	out       []byte // for the viewer at hand
	removed   []int32
	fresh     []*cell
	links     []port.Link
	made      []*tracked // got a spawn frame in this tick
	cached    []*cell    // got a chunk frame that was not listed yet
	bytes     int64      // of new chunk frames
	encoded   int        // chunks in this tick

	riders []int32
	fields []out.Field
	items  []out.Message
	cells  []out.Cell

	moving   out.EntityMove
	syncing  out.EntitySync
	gliding  out.CartPath
	turning  out.EntityHead
	pushing  out.EntityVelocity
	carrying out.Passengers
	adding   out.AddEntity
	data     out.EntityData
	bundle   out.Bundle
	block    out.BlockChange
	section  out.SectionChange
	special  out.BlockEntityData
	light    out.Light
	removing out.RemoveEntities
	begin    out.BatchStart
	end      out.BatchEnd
	ack      out.BlockAck
	center   out.Center
	forget   out.ForgetChunk
	waypoint out.Waypoint

	_ [64]byte
}

// append adds the framed form of m to dst. A message that cannot be encoded is reported and left out.
func (w *worker) append(dst []byte, m out.Message) []byte {
	var err error
	if w.packet, err = w.p.codec.Append(w.packet[:0], m); err == nil && len(w.packet) > 0 {
		dst, err = w.p.framer.Append(w.index, dst, w.packet)
	}
	if err != nil {
		w.p.report(err)
	}
	return dst
}

// twin is a message that others are likely to get as well.
type twin struct{ packet, frame []byte }

const mostTwins = 4 // the ranks that are common among players

// again is append for large messages that are the same for many players, so that they are compressed only once.
func (p *Publisher) again(dst []byte, m out.Message) []byte {
	w := &p.workers[0]
	var err error
	if w.packet, err = p.codec.Append(w.packet[:0], m); err != nil {
		p.report(err)
		return dst
	}
	i := slices.IndexFunc(p.twins, func(t twin) bool { return bytes.Equal(t.packet, w.packet) })
	if i < 0 {
		frame, err := p.framer.Append(w.index, nil, w.packet)
		if err != nil {
			p.report(err)
			return dst
		}
		if len(p.twins) == mostTwins {
			p.twins = slices.Delete(p.twins, 0, 1)
		}
		i, p.twins = len(p.twins), append(p.twins, twin{bytes.Clone(w.packet), frame})
	}
	return append(dst, p.twins[i].frame...)
}

// share returns the framed form of m in a frame of its own, or nil when it cannot be encoded.
func (w *worker) share(m out.Message) *buf.Frame {
	var err error
	if w.packet, err = w.p.codec.Append(w.packet[:0], m); err == nil {
		var f *buf.Frame
		if f, err = w.p.framer.Shared(w.index, w.packet); err == nil {
			return f
		}
	}
	w.p.report(err)
	return nil
}

// encode builds the frame of a cell: first what concerns the chunk, then its entities, the farthest visible ones first.
func (w *worker) encode(c *cell) {
	if c.mask != nil {
		c.frame = w.uncover(c.frame, c) // first, so that nobody sees them wrong through a new hole
	}
	c.frame = append(c.frame, c.events...) // before the changes, which bring the latest data of block entities
	c.events = trimmed(c.events)
	switch {
	case c.column == nil:
	case manyChanged(c.column):
		c.again = true
	default:
		c.frame = w.changed(c.frame, c)
	}
	c.spectators = false
	c.tiers = append(c.tiers[:0], tier{math.MaxInt32, len(c.frame)})
	for _, t := range c.list {
		if t.height > 0 && t.y != t.entity.Body.Pos.Y {
			c.limits.moved = append(c.limits.moved, t)
			t.y = t.entity.Body.Pos.Y
		}
		if t.owner != nil && t.owner.spectator {
			c.spectators = true
		}
		t.off = len(c.frame)
		c.frame = append(w.move(c.frame, t), t.others...)
		t.mid = len(c.frame)
		c.frame = append(w.state(c.frame, t), t.all...)
		t.end = len(c.frame)
		t.others, t.all = trimmed(t.others), trimmed(t.all)
		if last := &c.tiers[len(c.tiers)-1]; last.reach == t.reach {
			last.end = t.end
		} else {
			c.tiers = append(c.tiers, tier{t.reach, t.end})
		}
	}
	for _, t := range c.left {
		if t.cell == nil {
			t.off = len(c.tail)
			c.tail = append(append(c.tail, t.others...), t.all...)
			t.end = len(c.tail)
		}
	}
}

// upTo returns the length of the part of the frame for viewers at distance d.
func (c *cell) upTo(d int32) (end int) {
	for _, t := range c.tiers {
		if t.reach < d {
			break
		}
		end = t.end
	}
	return end
}

// state appends what the player behind an entity gets as well.
func (w *worker) state(dst []byte, t *tracked) []byte {
	e := t.entity
	if e.MetaDirt != 0 {
		w.fields = w.fields[:0]
		for dirt := e.MetaDirt; dirt != 0; dirt &= dirt - 1 {
			i := bits.TrailingZeros64(dirt)
			f := out.Field{Index: uint8(i)}
			if i < len(e.Meta) {
				f.Value = e.Meta[i]
			}
			w.fields = append(w.fields, f)
		}
		e.MetaDirt = 0
		w.data = out.EntityData{ID: int32(t.id), Type: e.Type, Fields: w.fields}
		dst = w.append(dst, &w.data)
	}
	if ridersChanged(t.motion.riders, e.Riders) {
		m := w.ridersOf(e)
		t.motion.riders = append(t.motion.riders[:0], m.Riders...)
		dst = w.append(dst, m)
	}
	return dst
}

func (w *worker) looks(e *entity.Entity) *out.EntityData {
	w.fields = w.fields[:0]
	for i, v := range e.Meta {
		if v != nil && !w.p.usual(e, i, v) {
			w.fields = append(w.fields, out.Field{Index: uint8(i), Value: v})
		}
	}
	w.data = out.EntityData{ID: int32(e.ID), Type: e.Type, Fields: w.fields}
	return &w.data
}

// usual reports whether clients give a new entity a value by themselves.
func (p *Publisher) usual(e *entity.Entity, slot int, v any) bool {
	f := p.data.Entities[e.Type].Fields
	i, ok := slices.BinarySearchFunc(f, slot, func(f registry.MetaField, slot int) int { return int(f.Index) - slot })
	if !ok || len(f[i].Default) == 0 {
		return false
	}
	switch b := f[i].Default; v := v.(type) {
	case bool:
		return (b[0] != 0) == v
	case int8:
		return int8(b[0]) == v
	case int32:
		n, size := binary.Uvarint(b)
		if size != len(b) || uint32(n) != uint32(v) {
			return false
		}
		return int(f[i].Serializer) != slices.Index(p.data.Enums["EntityDataSerializer"], "optional_unsigned_int") // none is 0 on the wire
	case int64:
		n, size := binary.Uvarint(b)
		return size == len(b) && int64(n) == v
	case float32:
		return len(b) == 4 && math.Float32frombits(binary.BigEndian.Uint32(b)) == v
	}
	return false
}

// introduction returns the packets that show t to a new viewer, the same frame for all viewers of a tick.
func (w *worker) introduction(l *level, t *tracked) []byte {
	if f := t.spawn.Load(); f != nil {
		return f.B
	}
	f := w.introduce(l, t)
	if !t.spawn.CompareAndSwap(nil, f) {
		f.Release()
		return t.spawn.Load().B
	}
	w.made = append(w.made, t)
	return f.B
}

func (w *worker) introduce(l *level, t *tracked) *buf.Frame {
	e, at := t.entity, &t.motion.before
	w.adding = out.AddEntity{ID: int32(t.id), UUID: e.UUID, Type: e.Type, Pos: at.position(), Vel: t.motion.velocity,
		Rot: at.rotation(), HeadYaw: degrees(at.head), Data: w.p.looks.Data(e)}
	w.items = append(w.items[:0], &w.adding)
	if data := w.looks(e); len(data.Fields) > 0 {
		w.items = append(w.items, data)
	}
	w.items = w.p.looks.Details(e, w.items)
	if len(e.Riders) > 0 {
		w.items = append(w.items, w.ridersOf(e))
	}
	if e.Vehicle != 0 {
		if v := l.Ents.ByID(e.Vehicle); v != nil {
			w.items = append(w.items, w.ridersOf(v))
		}
	}
	defer clear(w.items)
	if len(w.items) > 1 {
		w.bundle.Items = w.items
		if f := w.share(&w.bundle); f != nil {
			return f
		}
	}
	if f := w.share(&w.adding); f != nil {
		return f
	}
	return buf.Get(0)
}

// manyChanges is how many blocks of a chunk may change in a tick before clients get all of the chunk again, which is shorter.
const manyChanges = world.Volume

func manyChanged(col *world.Column) bool {
	n := 0
	for sections := col.ChangedSections(); sections.Any(); {
		n += col.ChangedCells(sections.Pop()).Len()
	}
	return n >= manyChanges
}

// changed appends the blocks of a column that changed, and prepares its light for viewers who cannot compute it.
func (w *worker) changed(dst []byte, c *cell) []byte {
	col := c.column
	lowest := col.Dim.MinY >> 4
	for sections := col.ChangedSections(); sections.Any(); {
		i := sections.Pop()
		w.cells = w.cells[:0]
		cells := col.ChangedCells(i)
		if len(c.hushed) > 0 {
			cells = c.told(i)
		}
		cells.Each(func(at int) {
			w.cells = append(w.cells, out.Cell{Index: wireIndex(at), State: col.StateAt(i, at)})
		})
		if len(w.cells) == 0 {
			continue
		}
		dst = w.blocks(dst, col, lowest+int32(i)-1)
	}
	sky, glow := col.ChangedLight(world.Sky), col.ChangedLight(world.Glow)
	if sky.Any() || glow.Any() {
		w.light.Pos = c.pos
		w.light.SkyMask, w.light.SkyEmpty, w.light.Sky = levels(col, world.Sky, sky, w.light.SkyMask, w.light.SkyEmpty, w.light.Sky)
		w.light.GlowMask, w.light.GlowEmpty, w.light.Glow = levels(col, world.Glow, glow, w.light.GlowMask, w.light.GlowEmpty, w.light.Glow)
		c.light = w.append(c.light, &w.light)
	}
	return dst
}

// told returns the changed blocks of a section but for those that are still as they were when they were hushed.
func (c *cell) told(section int) *world.Cells {
	left := *c.column.ChangedCells(section)
	for _, h := range c.hushed {
		y := h.at.Y - c.column.Dim.MinY
		at := int(y&15<<8 | h.at.Z&15<<4 | h.at.X&15)
		if int(y>>4)+1 == section && c.column.StateAt(section, at) == h.state {
			left[at>>6] &^= 1 << (at & 63)
		}
	}
	return &left
}

var noData = nbt.NewCompound()

// blocks appends w.cells, which belong to the section y of col, with the data of their block entities. Untold marks data that clients work out by themselves from what
// they have and the event of a block. Only who gets the chunk now has to be told.
func (w *worker) blocks(dst []byte, col *world.Column, y int32) []byte {
	if len(w.cells) == 1 {
		w.block = out.BlockChange{Pos: blockAt(col.Pos, y, w.cells[0].Index), State: w.cells[0].State}
		dst = w.append(dst, &w.block)
	} else {
		w.section = out.SectionChange{X: col.Pos.X, Y: y, Z: col.Pos.Z, Cells: w.cells}
		dst = w.append(dst, &w.section)
	}
	if len(col.Entities) == 0 {
		return dst
	}
	for _, changed := range w.cells {
		b := col.Entity(blockAt(col.Pos, y, changed.Index))
		if b == nil {
			continue
		}
		if _, ok := b.Data.(interface{ Untold() }); ok {
			continue
		}
		w.special = out.BlockEntityData{Pos: b.Pos, Type: b.Type}
		d := clientData(b)
		if x, ok := b.Data.(interface{ Shown() bool }); d == nil && ok && x.Shown() {
			d = noData
		}
		if d != nil {
			w.special.Data = d
			dst = w.append(dst, &w.special)
		}
	}
	return dst
}

// wireIndex turns the index of a cell in a section into that of out.Cell.
func wireIndex(at int) uint16 { return uint16(at&15<<8 | at>>4&15<<4 | at>>8) }

func blockAt(p geom.ChunkPos, section int32, index uint16) geom.BlockPos {
	return geom.BlockPos{X: p.X<<4 | int32(index>>8), Y: section<<4 | int32(index&15), Z: p.Z<<4 | int32(index>>4&15)}
}

// levels describes the light of the given sections. The slices are reused.
func levels(col *world.Column, kind world.Light, sections world.Sections, full, empty []uint64, arrays [][]byte) ([]uint64, []uint64, [][]byte) {
	var some, none world.Sections
	arrays = arrays[:0]
	for sections.Any() {
		i := sections.Pop()
		switch col.Sec[i].LightKind(kind) {
		case world.LightNone:
		case world.LightZero:
			none.Add(i)
		default:
			some.Add(i)
			arrays = append(arrays, col.Levels(kind, i)[:])
		}
	}
	return append(full[:0], some[:]...), append(empty[:0], none[:]...), arrays
}

// maxEncodes is how many chunks a worker may encode in one tick. All others have to wait or be in the cache.
const maxEncodes = 32

// sectionsPerEncode is how many disguised sections count as one more encoded chunk.
const sectionsPerEncode = 4

// chunk returns the frame of a chunk, or nil when it has to wait: it is not ready, another worker is busy with it, or the tick has no time left.
func (w *worker) chunk(l *level, c *cell) *buf.Frame {
	f, _ := w.chunkWithBody(l, c)
	return f
}

// chunkWithBody also lends the original bytes until the next chunk on
// this worker. On a cache hit only the frame is available.
func (w *worker) chunkWithBody(l *level, c *cell) (*buf.Frame, []byte) {
	col := l.Blocks.Column(c.pos)
	if col == nil || col.Status != world.Full || col.NeedsLight() || !c.chunk.mu.TryLock() {
		return nil, nil
	}
	defer c.chunk.mu.Unlock()
	k := &c.chunk
	if k.rev == col.Rev && !k.old && (k.frame != nil || k.failed) {
		k.used = w.p.now
		return k.frame, nil
	}
	if w.encoded >= maxEncodes {
		return nil, nil
	}
	w.encoded++
	if k.frame != nil {
		w.bytes -= int64(cap(k.frame.B))
		k.frame.Release()
	}
	k.old = false
	var f *buf.Frame
	var err error
	if w.chunkBody, err = w.appendChunk(w.chunkBody[:0], l, c, col); err == nil {
		f, err = w.p.framer.Shared(w.index, w.chunkBody)
	}
	k.frame, k.failed, k.rev, k.used = f, err != nil && !errors.Is(err, world.ErrFull), col.Rev, w.p.now
	if err != nil {
		w.p.report(fmt.Errorf("chunk %d,%d: %w", c.pos.X, c.pos.Z, err))
		return nil, nil
	}
	w.bytes += int64(cap(f.B))
	if !k.kept {
		k.kept = true
		w.cached = append(w.cached, c)
	}
	return f, w.chunkBody
}

// appendChunk writes a chunk as clients may see it.
func (w *worker) appendChunk(dst []byte, l *level, c *cell, col *world.Column) ([]byte, error) {
	if l.veil == nil {
		return w.p.codec.AppendChunk(dst, col)
	}
	shown, spare, err := w.disguise(l.veil, c, col)
	if err != nil {
		return dst, err
	}
	dst, err = w.p.codec.AppendChunk(dst, shown)
	if spare != nil {
		spare.Release()
	}
	return dst, err
}

// real is chunk with nothing hidden, unless that cannot be encoded. The caller releases the frame.
func (w *worker) real(l *level, c *cell) *buf.Frame {
	col := l.Blocks.Column(c.pos)
	if col == nil || col.Status != world.Full || col.NeedsLight() {
		return nil
	}
	if c.chunk.broken.Load() == uint64(col.Rev)+1 {
		f := w.chunk(l, c)
		if f != nil {
			f.Retain(1)
		}
		return f
	}
	if w.encoded >= maxEncodes {
		return nil
	}
	w.encoded++
	var f *buf.Frame
	var err error
	if w.packet, err = w.p.codec.AppendChunk(w.packet[:0], col); err == nil {
		f, err = w.p.framer.Shared(w.index, w.packet)
	}
	if err != nil {
		c.chunk.broken.Store(uint64(col.Rev) + 1)
		w.p.report(fmt.Errorf("chunk %d,%d: %w", c.pos.X, c.pos.Z, err))
	}
	return f
}
