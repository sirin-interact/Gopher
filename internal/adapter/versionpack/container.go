package versionpack

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	packVersion    = 1
	packHeaderSize = 32
	listFlag       = 0x80
)

type kind uint8

const (
	kindU8 kind = iota + 1
	kindU16
	kindU32
	kindI32
	kindI64
	kindF32
	kindF64
	kindString
)

var kindSizes = [...]uint64{kindU8: 1, kindU16: 2, kindU32: 4, kindI32: 4, kindI64: 8, kindF32: 4, kindF64: 8, kindString: 4}

// problems collects everything that is wrong with a pack, so that one run names all of it.
type problems []error

func (p *problems) addf(format string, args ...any) { *p = append(*p, fmt.Errorf(format, args...)) }

type column struct {
	kind   kind
	list   bool
	count  int
	data   []byte
	starts []uint32 // lists only: rows+1 positions, ascending
}

type table struct {
	name    string
	rows    int
	columns map[string]column
	absent  bool
	pack    *pack
}

type pack struct {
	strings  []string
	tables   map[string]*table
	problems problems
}

// cursor reads little-endian values and turns every read beyond the end into short.
type cursor struct {
	b     []byte
	short bool
}

func (c *cursor) take(n uint64) []byte {
	if n > uint64(len(c.b)) {
		c.b, c.short = nil, true
		return nil
	}
	out := c.b[:n]
	c.b = c.b[n:]
	return out
}

func (c *cursor) u8() uint8 {
	if b := c.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (c *cursor) u32() uint32 {
	if b := c.take(4); b != nil {
		return binary.LittleEndian.Uint32(b)
	}
	return 0
}

func (c *cursor) u64() uint64 {
	if b := c.take(8); b != nil {
		return binary.LittleEndian.Uint64(b)
	}
	return 0
}

func (c *cursor) name() string { return string(c.take(uint64(c.u8()))) }

func at(b []byte, offset uint64) *cursor {
	c := &cursor{b: b}
	c.take(offset)
	return c
}

func parsePack(b []byte) (*pack, error) {
	h := cursor{b: b}
	if string(h.take(4)) != "GVPK" {
		return nil, errors.New("not a version pack")
	}
	version, stringsAt, tablesAt, size, sum := h.u32(), h.u32(), h.u32(), h.u32(), h.u32()
	switch {
	case len(b) < packHeaderSize:
		return nil, errors.New("truncated header")
	case version != packVersion:
		return nil, fmt.Errorf("format version %d, want %d", version, packVersion)
	case uint64(size) != uint64(len(b)):
		return nil, fmt.Errorf("truncated: %d bytes, header says %d", len(b), size)
	}
	if got := crc32.ChecksumIEEE(b[packHeaderSize:]); got != sum {
		return nil, fmt.Errorf("checksum %08x, header says %08x", got, sum)
	}
	p := &pack{tables: map[string]*table{}}
	if err := p.readStrings(at(b, uint64(stringsAt))); err != nil {
		return nil, err
	}
	if err := p.readTables(b, at(b, uint64(tablesAt))); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *pack) readStrings(c *cursor) error {
	n := c.u32()
	starts, ok := offsets(c.take(4*(uint64(n)+1)), uint64(len(c.b)))
	if c.short || !ok {
		return errors.New("broken string table")
	}
	text := string(c.b[:starts[n]])
	p.strings = make([]string, n)
	for i := range p.strings {
		p.strings[i] = text[starts[i]:starts[i+1]]
	}
	return nil
}

// offsets decodes positions that start at zero, never fall and end at or before limit.
func offsets(b []byte, limit uint64) ([]uint32, bool) {
	out := make([]uint32, len(b)/4)
	last := uint32(0)
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(b[4*i:])
		if out[i] < last || i == 0 && out[i] != 0 {
			return nil, false
		}
		last = out[i]
	}
	return out, len(out) > 0 && uint64(last) <= limit
}

func (p *pack) readTables(b []byte, c *cursor) error {
	for n := c.u32(); n > 0 && !c.short; n-- {
		t := &table{name: c.name(), pack: p, columns: map[string]column{}}
		rows := c.u32()
		if uint64(rows) > uint64(len(b)) {
			return fmt.Errorf("table %s: %d rows do not fit into the file", t.name, rows)
		}
		t.rows = int(rows)
		for m := c.u32(); m > 0 && !c.short; m-- {
			name := c.name()
			col, err := readColumn(b, c, uint64(rows))
			if err != nil {
				return fmt.Errorf("column %s.%s: %w", t.name, name, err)
			}
			t.columns[name] = col
		}
		p.tables[t.name] = t
	}
	if c.short {
		return errors.New("broken table directory")
	}
	return nil
}

func readColumn(b []byte, c *cursor, rows uint64) (column, error) {
	tag, startsAt, dataAt, count := c.u8(), c.u64(), c.u64(), c.u32()
	col := column{kind: kind(tag &^ listFlag), list: tag&listFlag != 0, count: int(count)}
	if c.short {
		return col, errors.New("cut off")
	}
	if col.kind == 0 || int(col.kind) >= len(kindSizes) {
		return col, fmt.Errorf("unknown type %d", tag)
	}
	data := at(b, dataAt)
	col.data = data.take(uint64(count) * kindSizes[col.kind])
	if data.short {
		return col, errors.New("data lies outside the file")
	}
	if !col.list {
		if uint64(count) != rows {
			return col, fmt.Errorf("%d values for %d rows", count, rows)
		}
		return col, nil
	}
	starts, ok := offsets(at(b, startsAt).take(4*(rows+1)), uint64(count))
	if !ok || starts[rows] != count {
		return col, errors.New("broken list positions")
	}
	col.starts = starts
	return col, nil
}

func (p *pack) table(name string) *table {
	t := p.tables[name]
	if t == nil {
		p.problems.addf("missing table %s", name)
		t = &table{name: name, pack: p, absent: true}
		p.tables[name] = t
	}
	return t
}

// find returns a stand-in full of zeros when the column is missing, so that one pass reports every missing column.
func (t *table) find(name string, list bool, kinds ...kind) column {
	c, ok := t.columns[name]
	switch {
	case t.absent:
	case !ok:
		t.pack.problems.addf("missing column %s.%s", t.name, name)
	case c.list != list || !slices.Contains(kinds, c.kind):
		t.pack.problems.addf("column %s.%s has an unexpected type", t.name, name)
	default:
		return c
	}
	if list {
		return column{kind: kinds[0], list: true, starts: make([]uint32, t.rows+1)}
	}
	return column{kind: kinds[0], count: t.rows, data: make([]byte, uint64(t.rows)*kindSizes[kinds[0]])}
}

func (c *column) integer(i int) int64 {
	switch c.kind {
	case kindU8:
		return int64(c.data[i])
	case kindU16:
		return int64(binary.LittleEndian.Uint16(c.data[2*i:]))
	case kindI32:
		return int64(int32(binary.LittleEndian.Uint32(c.data[4*i:])))
	case kindI64:
		return int64(binary.LittleEndian.Uint64(c.data[8*i:]))
	default:
		return int64(binary.LittleEndian.Uint32(c.data[4*i:]))
	}
}

type integer interface {
	~uint8 | ~uint16 | ~uint32 | ~int32
}

var integerKinds = []kind{kindU8, kindU16, kindU32, kindI32, kindI64}

func convert[T integer](t *table, name string, c column) []T {
	out := make([]T, c.count)
	for i := range out {
		v := c.integer(i)
		out[i] = T(v)
		if int64(out[i]) != v {
			t.pack.problems.addf("%s.%s: value %d is %d, which does not fit", t.name, name, i, v)
			break
		}
	}
	return out
}

// integers reads a column of any integer width. The extractor stores the narrowest width that fits.
func integers[T integer](t *table, name string) []T {
	return convert[T](t, name, t.find(name, false, integerKinds...))
}

// bytesOf borrows a byte column only while building the state table.
// Wider encodings still need the usual range checks.
func (t *table) bytesOf(name string) []byte {
	c := t.find(name, false, integerKinds...)
	if c.kind == kindU8 {
		return c.data
	}
	return convert[byte](t, name, c)
}

func (t *table) bools(name string) []bool {
	c := t.find(name, false, integerKinds...)
	out := make([]bool, c.count)
	for i := range out {
		out[i] = c.integer(i) != 0
	}
	return out
}

func (t *table) float32s(name string) []float32 {
	c := t.find(name, false, kindF32)
	out := make([]float32, c.count)
	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(c.data[4*i:]))
	}
	return out
}

func (c *column) float64s() []float64 {
	out := make([]float64, c.count)
	for i := range out {
		out[i] = math.Float64frombits(binary.LittleEndian.Uint64(c.data[8*i:]))
	}
	return out
}

func (t *table) float64s(name string) []float64 {
	c := t.find(name, false, kindF64)
	return c.float64s()
}

func (t *table) resolve(name string, c column) []string {
	out := make([]string, c.count)
	for i := range out {
		v := c.integer(i)
		if v >= int64(len(t.pack.strings)) {
			t.pack.problems.addf("%s.%s: value %d is string %d of %d", t.name, name, i, v, len(t.pack.strings))
			break
		}
		out[i] = t.pack.strings[v]
	}
	return out
}

func (t *table) strings(name string) []string {
	return t.resolve(name, t.find(name, false, kindString))
}

type lists[T any] struct {
	starts []uint32
	items  []T
}

func (l lists[T]) at(i int) []T { return l.items[l.starts[i]:l.starts[i+1]:l.starts[i+1]] }

func (t *table) stringLists(name string) lists[string] {
	c := t.find(name, true, kindString)
	return lists[string]{c.starts, t.resolve(name, c)}
}

func (t *table) float64Lists(name string) lists[float64] {
	c := t.find(name, true, kindF64)
	return lists[float64]{c.starts, c.float64s()}
}

func (t *table) integerLists(name string) lists[int32] {
	c := t.find(name, true, integerKinds...)
	return lists[int32]{c.starts, convert[int32](t, name, c)}
}

func (t *table) byteLists(name string) lists[byte] {
	c := t.find(name, true, kindU8)
	return lists[byte]{c.starts, bytes.Clone(c.data)}
}

func (t *table) check(name string, ids []registry.ID, first registry.ID, limit int) []registry.ID {
	for i, id := range ids {
		if id < first || int(id) >= limit {
			t.pack.problems.addf("%s.%s: value %d refers to entry %d of %d", t.name, name, i, id, limit)
			break
		}
	}
	return ids
}

// ids reads references to entries below limit.
func (t *table) ids(name string, limit int) []registry.ID {
	return t.check(name, integers[registry.ID](t, name), 0, limit)
}

// optionalIDs reads references stored as id+1, where zero means none.
func (t *table) optionalIDs(name string, limit int) []registry.ID {
	ids := integers[registry.ID](t, name)
	for i := range ids {
		ids[i]--
	}
	return t.check(name, ids, registry.None, limit)
}

// rowsOf reads row numbers of another table that has limit rows.
func (t *table) rowsOf(name string, limit int) []uint16 {
	c := t.find(name, false, integerKinds...)
	out := make([]uint16, c.count)
	for i := range out {
		id := c.integer(i)
		if id < 0 || id >= int64(limit) {
			t.pack.problems.addf("%s.%s: value %d refers to entry %d of %d", t.name, name, i, id, limit)
			break
		}
		if id > math.MaxUint16 {
			t.pack.problems.addf("%s.%s: value %d is %d, which does not fit", t.name, name, i, id)
			break
		}
		out[i] = uint16(id)
	}
	return out
}

func (t *table) idLists(name string, limit int) lists[registry.ID] {
	c := t.find(name, true, integerKinds...)
	return lists[registry.ID]{c.starts, t.check(name, convert[registry.ID](t, name, c), 0, limit)}
}

func (t *table) sortedIDLists(name string, limit int) lists[registry.ID] {
	l := t.idLists(name, limit)
	for i := range t.rows {
		if !slices.IsSorted(l.at(i)) {
			t.pack.problems.addf("%s.%s: row %d is not sorted", t.name, name, i)
			break
		}
	}
	return l
}
