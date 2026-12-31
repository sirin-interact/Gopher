package item

import (
	"cmp"
	"hash/crc32"
	"math"
	"slices"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// The client describes components by a CRC-32C over a tagged form of their saved value. A node contains the sums of
// its children, and every number is little-endian.
const (
	tagMap       = 2
	tagMapEnd    = 3
	tagList      = 4
	tagListEnd   = 5
	tagByte      = 6
	tagShort     = 7
	tagInt       = 8
	tagLong      = 9
	tagFloat     = 10
	tagDouble    = 11
	tagString    = 12
	tagBool      = 13
	tagBytes     = 14
	tagBytesEnd  = 15
	tagInts      = 16
	tagIntsEnd   = 17
	tagLongs     = 18
	tagLongsEnd  = 19
	maxHashDepth = 64
)

// tables advance a sum by up to eight bytes at once: the entries of tables[k] are followed by k zero bytes.
var tables = func() (t [8]crc32.Table) {
	t[0] = *crc32.MakeTable(crc32.Castagnoli)
	for i, sum := range t[0] {
		for k := 1; k < len(t); k++ {
			sum = t[0][byte(sum)] ^ sum>>8
			t[k][i] = sum
		}
	}
	return t
}()

type node uint32

func startNode(tag byte) node { return node(math.MaxUint32).u8(tag) }

func (n node) u8(b byte) node { return node(tables[0][byte(n)^b]) ^ n>>8 }

func (n node) u16(v uint16) node {
	v ^= uint16(n)
	return node(tables[1][byte(v)]^tables[0][v>>8]) ^ n>>16
}

func (n node) u32(v uint32) node {
	v ^= uint32(n)
	return node(tables[3][byte(v)] ^ tables[2][byte(v>>8)] ^ tables[1][byte(v>>16)] ^ tables[0][v>>24])
}

func (n node) u64(v uint64) node { return n.u32(uint32(v)).u32(uint32(v >> 32)) }

// ascii adds four letters as UTF-16.
func (n node) ascii(v uint32) node {
	two := v&0xFF | v>>8&0xFF<<16 ^ uint32(n)
	return node(tables[7][byte(two)] ^ tables[6][byte(two>>8)] ^ tables[5][byte(two>>16)] ^ tables[4][two>>24] ^
		tables[3][byte(v>>16)] ^ tables[1][v>>24])
}

func (n node) sum() uint32 { return ^uint32(n) }

func hashByte(v int8) uint32   { return startNode(tagByte).u8(byte(v)).sum() }
func hashInt(v int32) uint32   { return startNode(tagInt).u32(uint32(v)).sum() }
func hashLong(v int64) uint32  { return startNode(tagLong).u64(uint64(v)).sum() }
func hashUnit(struct{}) uint32 { return startNode(tagMap).u8(tagMapEnd).sum() }

func hashFloat(v float32) uint32 { return startNode(tagFloat).u32(math.Float32bits(v)).sum() }

func hashDouble(v float64) uint32 { return startNode(tagDouble).u64(math.Float64bits(v)).sum() }

func hashBool(v bool) uint32 {
	if v {
		return startNode(tagBool).u8(1).sum()
	}
	return startNode(tagBool).u8(0).sum()
}

func hashString(s string) uint32 {
	if !utf8.ValidString(s) {
		s = string([]rune(s))
	}
	units := 0
	for i := range len(s) {
		// Every character counts once, and one of four bytes needs two units.
		if b := s[i]; b < 0x80 || b >= 0xC0 {
			units++
			if b >= 0xF0 {
				units++
			}
		}
	}
	n := startNode(tagString).u32(uint32(units))
	for i := 0; i < len(s); {
		if i+4 <= len(s) {
			if v := uint32(s[i]) | uint32(s[i+1])<<8 | uint32(s[i+2])<<16 | uint32(s[i+3])<<24; v&0x80808080 == 0 {
				n = n.ascii(v)
				i += 4
				continue
			}
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if i += size; r >= 0x10000 {
			hi, lo := utf16.EncodeRune(r)
			n = n.u32(uint32(hi) | uint32(lo)<<16)
		} else {
			n = n.u16(uint16(r))
		}
	}
	return n.sum()
}

func hashInts(v []int32) uint32 {
	n := startNode(tagInts)
	for _, x := range v {
		n = n.u32(uint32(x))
	}
	return n.u8(tagIntsEnd).sum()
}

type hashedEntry struct{ key, value uint32 }

func hashEntries(entries []hashedEntry) uint32 {
	slices.SortFunc(entries, func(a, b hashedEntry) int {
		return cmp.Or(cmp.Compare(a.key, b.key), cmp.Compare(a.value, b.value))
	})
	n := startNode(tagMap)
	for _, e := range entries {
		n = n.u32(e.key).u32(e.value)
	}
	return n.u8(tagMapEnd).sum()
}

// hashNBT hashes a value whose NBT kinds are its real kinds, as in custom data.
func hashNBT(v any, depth int) (uint32, bool) {
	if depth > maxHashDepth {
		return 0, false
	}
	switch v := v.(type) {
	case int8:
		return hashByte(v), true
	case int16:
		return startNode(tagShort).u16(uint16(v)).sum(), true
	case int32:
		return hashInt(v), true
	case int64:
		return hashLong(v), true
	case float32:
		return hashFloat(v), true
	case float64:
		return hashDouble(v), true
	case string:
		return hashString(v), true
	case []byte:
		n := startNode(tagBytes)
		for _, b := range v {
			n = n.u8(b)
		}
		return n.u8(tagBytesEnd).sum(), true
	case []int32:
		return hashInts(v), true
	case []int64:
		n := startNode(tagLongs)
		for _, x := range v {
			n = n.u64(uint64(x))
		}
		return n.u8(tagLongsEnd).sum(), true
	case *nbt.List:
		n := startNode(tagList)
		for i := range v.Len() {
			h, ok := hashNBT(nbt.Unwrap(v.Items[i]), depth+1)
			if !ok {
				return 0, false
			}
			n = n.u32(h)
		}
		return n.u8(tagListEnd).sum(), true
	case *nbt.Compound:
		entries := make([]hashedEntry, 0, 8)
		for k, x := range v.All() {
			h, ok := hashNBT(x, depth+1)
			if !ok {
				return 0, false
			}
			entries = append(entries, hashedEntry{hashString(k), h})
		}
		return hashEntries(entries), true
	}
	return 0, false
}

// Hash returns the sum a client computes for a component. It is false for data without a saved form or of unknown shape.
func (c *Catalog) Hash(t registry.ID, data any) (int32, bool) {
	if _, raw := data.(Opaque); raw || t < 0 || int(t) >= len(c.shapes) || c.shapes[t] == nil {
		return 0, false
	}
	h, _, ok := c.shapes[t](data, false)
	return int32(h), ok
}

// Hashes keeps the hashes of patches, because a client can name the same large items with every click. Only one goroutine
// at a time may use it.
type Hashes struct {
	items *Catalog
	known map[*Patch][]hashed
}

type hashed struct {
	hash int32
	ok   bool
}

// More patches than the largest window has slots.
const maxHashes = 128

func NewHashes(c *Catalog) *Hashes { return &Hashes{items: c, known: map[*Patch][]hashed{}} }

func (h *Hashes) of(p *Patch) []hashed {
	list, ok := h.known[p]
	if !ok {
		list = make([]hashed, len(p.Set))
		for i, v := range p.Set {
			list[i].hash, list[i].ok = h.items.Hash(v.Type, v.Data)
		}
		if len(h.known) >= maxHashes {
			clear(h.known)
		}
		h.known[p] = list
	}
	return list
}

// Forget drops what was kept.
func (h *Hashes) Forget() { clear(h.known) }

// Same is like the function Same, but compares the content of large items only when their hashes are equal.
func (h *Hashes) Same(a, b Stack) bool {
	if a.Item == b.Item && a.Patch != b.Patch && a.Patch != nil && b.Patch != nil && !slices.Equal(h.of(a.Patch), h.of(b.Patch)) {
		return false
	}
	return Same(a, b)
}

// Matches reports whether a client that describes a stack by component hashes surely means s.
func (h *Hashes) Matches(s Stack, id registry.ID, count int32, added map[registry.ID]int32, removed []registry.ID) bool {
	if s.Empty() || count <= 0 {
		return s.Empty() && count <= 0
	}
	if s.Item != id || s.Count != count {
		return false
	}
	if s.Patch == nil {
		return len(added)+len(removed) == 0
	}
	if len(added) != len(s.Patch.Set) || len(removed) != len(s.Patch.Removed) {
		return false
	}
	for _, t := range s.Patch.Removed {
		if !slices.Contains(removed, t) {
			return false
		}
	}
	for i, have := range h.of(s.Patch) {
		if want, claimed := added[s.Patch.Set[i].Type]; !claimed || !have.ok || have.hash != want {
			return false
		}
	}
	return true
}
