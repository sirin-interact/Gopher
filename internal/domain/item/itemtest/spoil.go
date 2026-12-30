package itemtest

import (
	"encoding/json"
	"maps"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// OldestAndNewest returns the data of two versions, or skips the test when GOPHER_PACK_DIR is not set.
func OldestAndNewest(t testing.TB, load func(pack, bundle string) (*registry.Data, error)) (list []*registry.Data) {
	t.Helper()
	dir := packDir(t)
	for _, v := range []string{Versions[0], Versions[len(Versions)-1]} {
		d, err := load(dir+"/"+v+".gvp", dir+"/"+v+".gvpd")
		if err != nil {
			t.Fatal(err)
		}
		list = append(list, d)
	}
	return list
}

// Spoiler makes documents that nobody wrote on purpose out of good ones.
type Spoiler struct {
	*rand.Rand
	Spare []string // names in saved data that keep their value, as nothing would be read without them
	parts []any    // of all documents seen so far
}

// Learn remembers the parts of a document, which end up in others where they do not belong.
func (s *Spoiler) Learn(doc []byte) {
	var v any
	if json.Unmarshal(doc, &v) == nil {
		s.learn(v)
	}
}

func (s *Spoiler) learn(v any) {
	s.parts = append(s.parts, v)
	switch v := v.(type) {
	case map[string]any:
		for _, name := range slices.Sorted(maps.Keys(v)) {
			s.learn(v[name])
		}
	case []any:
		for _, x := range v {
			s.learn(x)
		}
	}
}

var oddities = []any{
	nil, true, false, 0, 1, -1, 0.5, -0.5, 127, 128, 255, 256, 32767, 65536, 2147483647, -2147483648, 4294967296, 9223372036854775807, 1e300, -1e300, 1e-300,
	"", " ", "#", ":", "a", "#a:b", "a:b", "minecraft:", "minecraft:stone", "#minecraft:logs", "stone", "\x00", "\u00e4\U0001F600", "this", "add", "0", "1e999", "NaN", "true", "{}", "{a:[I;1]}",
	strings.Repeat("a", 70000), []any{}, map[string]any{}, []any{[]any{}}, []any{nil}, map[string]any{"": 1}, map[string]any{"type": "a:b"}, map[string]any{"min": 5, "max": -5},
	map[string]any{"min": -2147483648, "max": 2147483647}, map[string]any{"type": "uniform", "min": 1e300, "max": -1e300},
}

func (s *Spoiler) oddity() any {
	if len(s.parts) > 0 && s.IntN(2) == 0 {
		return s.parts[s.IntN(len(s.parts))]
	}
	return oddities[s.IntN(len(oddities))]
}

// Spoil changes a few places of a document.
func (s *Spoiler) Spoil(doc []byte) []byte {
	var v any
	if err := json.Unmarshal(doc, &v); err != nil {
		return doc
	}
	for range 1 + s.IntN(3) {
		v = s.change(v)
	}
	spoilt, err := json.Marshal(v)
	if err != nil {
		return doc
	}
	return spoilt
}

func (s *Spoiler) change(v any) any {
	switch old := v.(type) {
	case map[string]any:
		if len(old) == 0 || s.IntN(8) == 0 {
			break
		}
		name := slices.Sorted(maps.Keys(old))[s.IntN(len(old))]
		changed := maps.Clone(old)
		switch s.IntN(12) {
		case 0:
			delete(changed, name)
		case 1:
			changed[name] = s.oddity()
		default:
			changed[name] = s.change(old[name])
		}
		return changed
	case []any:
		if len(old) == 0 || s.IntN(8) == 0 {
			break
		}
		i, changed := s.IntN(len(old)), slices.Clone(old)
		switch s.IntN(12) {
		case 0:
			return slices.Delete(changed, i, i+1)
		case 1:
			return append(changed, s.oddity())
		case 2:
			for len(changed) < 1000 {
				changed = append(changed, old[i])
			}
			return changed
		}
		changed[i] = s.change(old[i])
		return changed
	}
	switch s.IntN(12) {
	case 0:
		return []any{v}
	case 1: // inside of itself, as deep as somebody likes
		if m, ok := v.(map[string]any); ok && len(m) > 0 {
			name := slices.Sorted(maps.Keys(m))[s.IntN(len(m))]
			deep := v
			for range 1 << s.IntN(9) {
				next := maps.Clone(m)
				next[name] = deep
				deep = next
			}
			return deep
		}
	}
	return s.oddity()
}

// Overlay returns the same data with other content in some files.
func Overlay(d *registry.Data, docs map[string][]byte) *registry.Data {
	return d.With(&registry.Fresh{
		Tags: d.Tags,
		File: func(path string) ([]byte, bool) {
			if doc, ok := docs[path]; ok {
				return doc, true
			}
			return d.Files(path)
		},
		List: func(prefix string) []string {
			paths := d.Dir(prefix)
			for path := range docs {
				if strings.HasPrefix(path, prefix) {
					paths = append(paths, path)
				}
			}
			slices.Sort(paths)
			return slices.Compact(paths)
		},
	})
}

// LearnNBT does what Learn does, for saved data.
func (s *Spoiler) LearnNBT(v any) {
	if len(s.parts) >= 100000 {
		s.parts[s.IntN(len(s.parts))] = v
	} else {
		s.parts = append(s.parts, v)
	}
	switch v := v.(type) {
	case *nbt.Compound:
		for _, x := range v.All() {
			s.LearnNBT(x)
		}
	case *nbt.List:
		for _, x := range v.Items {
			s.LearnNBT(x)
		}
	}
}

var savedOddities = []any{
	int8(0), int8(1), int8(-1), int8(127), int8(-128), int16(-1), int16(math.MinInt16), int16(math.MaxInt16), int32(0), int32(1), int32(-1), int32(1000), int32(math.MinInt32), int32(math.MaxInt32),
	int64(0), int64(-1), int64(math.MinInt64), int64(math.MaxInt64), float32(math.Inf(1)), float32(math.NaN()), float32(-1), float32(1e38), math.NaN(), math.Inf(-1), 1e300, -1e300, 0.5, -0.5, 1e-300,
	"", " ", "a", "a:b", "#a:b", "minecraft:", "minecraft:stone", "minecraft:air", "\x00", "\u00e4\U0001F600", "{}", "{a:[I;1]}", strings.Repeat("a", 60000), []byte{}, []byte{1, 2, 3},
	[]int32{}, []int32{1, 2, 3}, []int32{1, 2, 3, 4}, []int32{math.MinInt32, math.MaxInt32, 0}, []int64{}, []int64{-1}, []int64{1, 2, 3, 4}, nbt.NewCompound(), &nbt.List{},
	nbt.NewList(nbt.CompoundKind, nbt.NewCompound()), nbt.NewList(nbt.String, "", ""), nbt.NewList(nbt.Double, math.NaN(), 1e300, -1e300),
}

func (s *Spoiler) savedOddity(like any) any {
	if len(s.parts) > 0 && s.IntN(3) == 0 {
		return s.parts[s.IntN(len(s.parts))]
	}
	kind, _ := nbt.KindOf(like)
	for range 30 { // of the same type if there is one, as others are often looked over
		if v := savedOddities[s.IntN(len(savedOddities))]; like != nil {
			if k, _ := nbt.KindOf(v); k == kind {
				return v
			}
		}
	}
	return savedOddities[s.IntN(len(savedOddities))]
}

// SpoilNBT changes one place somewhere in v.
func (s *Spoiler) SpoilNBT(v any) any {
	switch old := v.(type) {
	case *nbt.Compound:
		if old.Len() == 0 || s.IntN(20) == 0 {
			break
		}
		name, x := old.At(s.IntN(old.Len()))
		if slices.Contains(s.Spare, name) {
			return old
		}
		changed := old.Copy()
		switch s.IntN(20) {
		case 0:
			changed.Delete(name)
		case 1:
			changed.Put(name, s.savedOddity(x))
		default:
			changed.Put(name, s.SpoilNBT(x))
		}
		return changed
	case *nbt.List:
		if len(old.Items) == 0 || s.IntN(20) == 0 {
			break
		}
		i, items := s.IntN(len(old.Items)), slices.Clone(old.Items)
		switch s.IntN(20) {
		case 0:
			items = slices.Delete(items, i, i+1)
		case 1:
			items = append(items, items[i])
		case 2:
			for len(items) < 300 {
				items = append(items, items[i])
			}
		default:
			items[i] = s.SpoilNBT(items[i])
		}
		return listOf(items)
	case []int64:
		if len(old) > 0 && s.IntN(3) > 0 {
			changed := slices.Clone(old)
			if s.IntN(3) == 0 {
				return changed[:s.IntN(len(changed))]
			}
			for range 1 + s.IntN(9) {
				changed[s.IntN(len(changed))] = int64(s.Uint64())
			}
			return changed
		}
	case []byte:
		if len(old) > 0 && s.IntN(3) > 0 {
			return slices.Clone(old)[:s.IntN(len(old))]
		}
	}
	return s.savedOddity(v)
}

// listOf wraps the values as the game does when they have different types.
func listOf(items []any) *nbt.List {
	l := &nbt.List{}
	mixed := slices.ContainsFunc(items, func(x any) bool {
		a, _ := nbt.KindOf(x)
		b, _ := nbt.KindOf(items[0])
		return a != b
	})
	for _, x := range items {
		if c, ok := x.(*nbt.Compound); mixed && (!ok || c.Len() == 1 && c.Has("")) {
			x = nbt.NewCompound().Put("", x)
		}
		l.Append(x)
	}
	return l
}
