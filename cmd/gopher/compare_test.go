package main

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// comparison is what differs between two states of a server folder.
type comparison struct {
	*testing.T
	found map[gap][]string // where, or the values
}

type gap struct{ kind, path string }

const (
	lost    = "lost"
	added   = "added"
	changed = "changed"
	retyped = "another type"
	twice   = "twice"
)

func (c *comparison) note(kind, path, example string, args ...any) {
	d := gap{kind, path}
	c.found[d] = append(c.found[d], fmt.Sprintf(example, args...))
}

// report lists the differences that the caller does not expect, one of each kind.
func (c *comparison) report(expected func(gap) bool) (lines []string) {
	for d, where := range c.found {
		if !expected(d) {
			slices.Sort(where)
			lines = append(lines, fmt.Sprintf("%s: %s, %d times, as %s", d.kind, d.path, len(where), strings.Join(slices.Compact(where[:min(3, len(where))]), " and ")))
		}
	}
	slices.Sort(lines)
	return lines
}

func shortened(v any) string {
	s := nbt.Sorted(v)
	if len(s) > 150 {
		return s[:150] + "..."
	}
	return s
}

// identity tells an entry of a list from the others, so that one that is gone does not look like a change of all that follow.
func identity(v any) string {
	c, ok := v.(*nbt.Compound)
	if !ok {
		return ""
	}
	if objective, ok := c.Get("Objective"); ok {
		name, _ := c.Get("Name")
		return nbt.Format(name) + nbt.Format(objective)
	}
	for _, name := range []string{"chunk_pos", "Slot", "slot", "UUID", "Id", "name", "id", "Name", "BlockPos", "block_pos", "pos", "block_state", "Pos", "ticket_type", "type", "key"} {
		if v, ok := c.Get(name); ok {
			if kind, _ := nbt.KindOf(v); kind != nbt.CompoundKind && kind != nbt.ListKind {
				return name + nbt.Format(v)
			}
		}
	}
	return ""
}

func byIdentity(l *nbt.List) map[string]any {
	all := map[string]any{}
	for _, v := range l.Items {
		id := identity(v)
		if id == "" || all[id] != nil {
			return nil
		}
		all[id] = v
	}
	return all
}

// plainly returns what names and texts have in common that are written down in a short and in a long form, "" for everything else.
func plainly(v any) string {
	if c, ok := v.(*nbt.Compound); ok && c.Len() == 1 {
		if name, inner := c.At(0); name == "text" || name == "id" || name == "name" || name == "" {
			v = inner
		}
	}
	s, _ := v.(string)
	return strings.TrimPrefix(s, "minecraft:")
}

// nothing reports whether a value may as well be left out.
func nothing(v any) bool {
	switch v := v.(type) {
	case *nbt.Compound:
		return v.Len() == 0
	case *nbt.List:
		return v.Len() == 0
	case string:
		return v == ""
	}
	n, ok := nbt.AsFloat64(v)
	return ok && n == 0
}

func (c *comparison) values(a, b any, path, where string) {
	from, _ := nbt.KindOf(a)
	to, _ := nbt.KindOf(b)
	switch {
	case nbt.Equal(a, b) || plainly(a) != "" && plainly(a) == plainly(b):
	case from != to:
		c.note(retyped, path, "%s: %s %s instead of %s %s", where, to, shortened(b), from, shortened(a))
	case from == nbt.CompoundKind:
		a, b := a.(*nbt.Compound), b.(*nbt.Compound)
		for name, v := range a.All() {
			if other, ok := b.Get(name); ok {
				c.values(v, other, path+"."+name, where)
			} else if !nothing(v) {
				c.note(lost, path+"."+name, "%s: %s", where, shortened(v))
			}
		}
		for name, v := range b.All() {
			if !a.Has(name) {
				c.note(added, path+"."+name, "%s: %s", where, shortened(v))
			}
		}
	case from == nbt.ListKind:
		c.lists(a.(*nbt.List), b.(*nbt.List), path+"[]", where)
	default:
		c.note(changed, path, "%s: %s to %s", where, shortened(a), shortened(b))
	}
}

// sets are the lists in which the order says nothing.
var sets = []string{".Tags[]", ".recipes[]", ".toBeDisplayed[]", ".Trusted[]", ".Players[]"}

// plain are attributes that a server writes down or not, as they are the same for all.
func plain(attribute any) bool {
	c, _ := attribute.(*nbt.Compound)
	id, _ := c.String("id")
	return !c.Has("modifiers") && id != "minecraft:max_health" && id != "minecraft:jump_strength" && id != "minecraft:scale"
}

func (c *comparison) lists(a, b *nbt.List, path, where string) {
	for _, name := range sets {
		if strings.HasSuffix(path, name) {
			a, b = nbt.NewList(a.Kind, slices.Clone(a.Items)...), nbt.NewList(b.Kind, slices.Clone(b.Items)...)
			for _, l := range []*nbt.List{a, b} {
				slices.SortFunc(l.Items, func(x, y any) int { return strings.Compare(nbt.Format(x), nbt.Format(y)) })
			}
		}
	}
	if strings.HasSuffix(path, ".attributes[]") {
		a, b = nbt.NewList(a.Kind, slices.DeleteFunc(slices.Clone(a.Items), plain)...), nbt.NewList(b.Kind, slices.DeleteFunc(slices.Clone(b.Items), plain)...)
	}
	before, after := byIdentity(a), byIdentity(b)
	if before == nil || after == nil {
		for i := range min(a.Len(), b.Len()) {
			c.values(a.Items[i], b.Items[i], path, where)
		}
		for _, v := range a.Items[min(a.Len(), b.Len()):] {
			c.note(lost, path, "%s: %s", where, shortened(v))
		}
		for _, v := range b.Items[min(a.Len(), b.Len()):] {
			c.note(added, path, "%s: %s", where, shortened(v))
		}
		return
	}
	for id, v := range before {
		if other, ok := after[id]; ok {
			c.values(v, other, path, where)
		} else {
			c.note(lost, path, "%s: %s", where, shortened(v))
		}
	}
	for id, v := range after {
		if before[id] == nil {
			c.note(added, path, "%s: %s", where, shortened(v))
		}
	}
}

// chunksIn reads a region file without the code of the server.
func chunksIn(t *testing.T, name string) map[geom.ChunkPos]*nbt.Compound {
	t.Helper()
	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	var x, z int32
	if _, err := fmt.Sscanf(filepath.Base(name), "r.%d.%d.mca", &x, &z); err != nil {
		t.Fatal(name, err)
	}
	all := map[geom.ChunkPos]*nbt.Compound{}
	for i := int32(0); i < 1024 && len(content) >= 8192; i++ {
		at := int(binary.BigEndian.Uint32(content[4*i:])>>8) * 4096
		if at == 0 {
			continue
		}
		p := geom.ChunkPos{X: x*32 + i%32, Z: z*32 + i/32}
		size, kind := int(binary.BigEndian.Uint32(content[at:])), content[at+4]
		packed := content[at+5 : at+4+size]
		if kind&128 != 0 {
			if packed, err = os.ReadFile(filepath.Join(filepath.Dir(name), fmt.Sprintf("c.%d.%d.mcc", p.X, p.Z))); err != nil {
				t.Fatal(err)
			}
		}
		var r io.Reader = bytes.NewReader(packed)
		switch kind & 127 {
		case 1:
			r, err = gzip.NewReader(r)
		case 2:
			r, err = zlib.NewReader(r)
		case 3:
		default:
			t.Fatalf("%s has compression %d", name, kind)
		}
		if err == nil {
			packed, err = io.ReadAll(r)
		}
		if err == nil {
			_, all[p], err = nbt.Decode(packed)
		}
		if err != nil {
			t.Fatalf("chunk %v in %s: %v", p, name, err)
		}
	}
	return all
}

// stateName is a block or biome as people write it.
func stateName(v any) string {
	c, ok := nbt.Unwrap(v).(*nbt.Compound)
	if !ok {
		name, _ := nbt.Unwrap(v).(string)
		return name
	}
	name, ok := c.String("id")
	props, _ := c.Compound("properties")
	if !ok {
		name, _ = c.String("Name")
		props, _ = c.Compound("Properties")
	}
	var all []string
	for k, v := range props.All() {
		all = append(all, fmt.Sprint(k, "=", v))
	}
	slices.Sort(all)
	return name + "[" + strings.Join(all, ",") + "]"
}

// cells unpacks what a section has of blocks or biomes.
func cells(c *nbt.Compound, atLeast int) (names []string) {
	const blocks = 4096
	names = make([]string, blocks)
	list, _ := c.List("palette")
	palette := make([]string, list.Len())
	for i := range palette {
		palette[i] = stateName(list.Items[i])
	}
	v, _ := c.Get("data")
	data, _ := v.([]int64)
	if len(data) == 0 {
		for i := range names {
			names[i] = palette[0]
		}
		return names
	}
	width := max(atLeast, bits.Len(uint(len(palette)-1)))
	each := 64 / width
	at := func(i int) string { return palette[uint64(data[i/each])>>(i%each*width)&(1<<width-1)] }
	small := len(data) == (64+each-1)/each // up to 26.3 there is one biome for 64 blocks
	for i := range names {
		if small && atLeast == 1 {
			names[i] = at(i>>10<<4 | i>>6&3<<2 | i>>2&3)
		} else {
			names[i] = at(i)
		}
	}
	return names
}

// flows reports whether a block has come or gone with water and lava, or has fallen, or is one of the leaves that count how far the log is.
func flows(from, to string) bool {
	was, _, _ := strings.Cut(from, "[")
	if is, _, _ := strings.Cut(to, "["); was == is && strings.HasSuffix(is, "_leaves") {
		return true
	}
	for _, state := range []string{from, to} {
		for _, fluid := range []string{"water", "lava", "bubble_column", "sand", "gravel", "scaffolding"} {
			if strings.HasPrefix(state, "minecraft:"+fluid) {
				return true
			}
		}
	}
	return false
}

// marked returns the blocks of each section that the generator wants to have looked at when all chunks around are there: plants without
// the right ground go then, and fences reach out to what has come beside them.
func marked(chunk *nbt.Compound) map[int64]map[int16]bool {
	all := map[int64]map[int16]bool{}
	lowest, _ := chunk.Int64("yPos")
	list, _ := chunk.List(marks)
	for i := range list.Len() {
		section, _ := list.Items[i].(*nbt.List)
		here := map[int16]bool{}
		for n := range section.Len() {
			at := section.Items[n].(int16)
			here[at>>4&15<<8|at>>8&15<<4|at&15] = true
		}
		all[lowest+int64(i)] = here
	}
	return all
}

func (c *comparison) chunk(a, b *nbt.Compound, p geom.ChunkPos, where string) {
	status, _ := a.String("status")
	if old, ok := a.String("Status"); ok { // up to 26.3
		status = old
	}
	if plainly(status) != "full" {
		return // the next server may go on with it
	}
	sections := func(chunk *nbt.Compound) map[int64]*nbt.Compound {
		all := map[int64]*nbt.Compound{}
		list, _ := chunk.Get("sections")
		for _, s := range nbt.Compounds(list) {
			y, _ := s.Int64("Y")
			all[y] = s
		}
		return all
	}
	before, after, due := sections(a), sections(b), marked(a)
	for y, s := range before {
		other := after[y]
		for name, atLeast := range map[string]int{"block_states": 4, "biomes": 1} {
			had, ok := s.Compound(name)
			has, also := other.Compound(name)
			switch {
			case ok && !also:
				c.note(lost, "section."+name, "%s height %d", where, y*16)
			case ok && !nbt.Equal(had, has):
				old := cells(had, atLeast)
				for i, now := range cells(has, atLeast) {
					if now != old[i] && !flows(old[i], now) && !(atLeast == 4 && due[y][int16(i)]) {
						was, _, _ := strings.Cut(old[i], "[")
						if !strings.Contains(where, "overworld") && !strings.HasPrefix(where, "world ") || p.X < 0 || p.X > 14 || p.Z < 0 || p.Z > 5 {
							was += " outside of the museum"
						}
						c.note(changed, name+" "+was, "%s to %s at %d %d %d in %s", old[i], now, p.X*16+int32(i&15), y*16+int64(i>>8), p.Z*16+int32(i>>4&15), where)
					}
				}
			}
		}
		for name := range s.All() {
			if name != "block_states" && name != "biomes" && !other.Has(name) {
				c.note(lost, "section."+name, "%s height %d", where, y*16)
			}
		}
	}
	entities := func(chunk *nbt.Compound) map[string]*nbt.Compound {
		all := map[string]*nbt.Compound{}
		list, _ := chunk.Get("block_entities")
		for _, e := range nbt.Compounds(list) {
			x, _ := e.Int64("x")
			y, _ := e.Int64("y")
			z, _ := e.Int64("z")
			all[fmt.Sprintf("%d %d %d", x, y, z)] = e
		}
		return all
	}
	was, is := entities(a), entities(b)
	for at, e := range was {
		id, _ := e.String("id")
		if is[at] == nil {
			c.note(lost, "block entity "+id, "%s: %s", at, shortened(e))
			continue
		}
		c.values(e, is[at], "block entity "+id, at)
	}
	for at, e := range is {
		if was[at] == nil {
			id, _ := e.String("id")
			c.note(added, "block entity "+id, "%s: %s", at, shortened(e))
		}
	}
	a, b = a.Copy(), b.Copy()
	for _, name := range []string{"sections", "block_entities"} {
		a.Delete(name)
		b.Delete(name)
	}
	c.values(a, b, "chunk", where)
}

// alone splits an entity from those that ride it. What it rides, and who rides it, become values.
func alone(e *nbt.Compound, all map[string]*nbt.Compound, vehicle string) {
	e = e.Copy()
	riders, _ := e.Get("Passengers")
	e.Delete("Passengers")
	id, _ := e.String("id")
	if vehicle != "" {
		e.Put("(rides)", vehicle)
	}
	var names []string
	for _, r := range nbt.Compounds(riders) {
		name, _ := r.String("id")
		names = append(names, name)
		alone(r, all, id)
	}
	if len(names) > 0 {
		e.Put("(riders)", strings.Join(names, " "))
	}
	uuid, _ := e.Get("UUID")
	who := nbt.Format(uuid)
	for all[who] != nil {
		who += " again"
	}
	all[who] = e
}

func entitiesIn(chunks map[geom.ChunkPos]*nbt.Compound, all map[string]*nbt.Compound) {
	for _, chunk := range chunks {
		list, _ := chunk.Get("Entities")
		for _, e := range nbt.Compounds(list) {
			alone(e, all, "")
		}
	}
}

func placeOf(e *nbt.Compound) string {
	list, _ := e.List("Pos")
	var at []string
	for _, v := range list.Items {
		f, _ := nbt.AsFloat64(v)
		at = append(at, fmt.Sprintf("%.0f", f))
	}
	return strings.Join(at, " ")
}

func (c *comparison) entities(before, after map[string]*nbt.Compound, where string) {
	for who, e := range before {
		id, _ := e.String("id")
		if tags, _ := e.List("Tags"); tags.Len() == 0 {
			id += " in the wild"
		}
		if other := after[who]; other == nil {
			c.note(lost, "entity "+id, "%s %s: %s", where, placeOf(e), shortened(e))
		} else {
			c.values(e, other, "entity "+id, where+" "+placeOf(e))
		}
	}
	for who, e := range after {
		tags, _ := e.List("Tags")
		if id, _ := e.String("id"); before[who] == nil && tags.Len() > 0 { // others come by themselves
			c.note(added, "entity "+id, "%s %s: %s", where, placeOf(e), shortened(e))
		}
		if strings.HasSuffix(who, " again") {
			c.note(twice, "entity", "%s %s: %s", where, placeOf(e), shortened(e))
		}
	}
}

// likeNBT turns JSON into the values that the comparison knows.
func likeNBT(v any) any {
	switch v := v.(type) {
	case map[string]any:
		c := nbt.NewCompound()
		for name, v := range v {
			c.Put(name, likeNBT(v))
		}
		return c
	case []any:
		l := nbt.NewList(nbt.CompoundKind)
		for _, v := range v {
			l.Items = append(l.Items, likeNBT(v))
		}
		return l
	}
	return fmt.Sprint(v)
}

// kindOfFile is where a file belongs, without the names that every player or map has for itself.
func kindOfFile(name string) string {
	dir, base := filepath.Split(name)
	if ext := filepath.Ext(base); strings.Count(base, "-") == 4 {
		base = "UUID" + ext
	}
	return filepath.ToSlash(filepath.Join(dir, base))
}

// compareFolders compares the worlds, the players and the lists of two states of a server folder.
func compareFolders(t *testing.T, from, to string) *comparison {
	t.Helper()
	c := &comparison{T: t, found: map[gap][]string{}}
	before, after := partsOf(t, from), partsOf(t, to)
	was, is := map[string]map[string]*nbt.Compound{}, map[string]map[string]*nbt.Compound{} // entities of the folders
	for _, name := range slices.Sorted(maps.Keys(after)) {
		if !before[name] {
			c.note(added, "file "+kindOfFile(filepath.Dir(name)), "%s", name)
		}
		if dir := filepath.Dir(name); filepath.Base(dir) == "entities" {
			if is[dir] == nil {
				is[dir] = map[string]*nbt.Compound{}
			}
			entitiesIn(chunksIn(t, filepath.Join(to, name)), is[dir])
		}
	}
	for _, name := range slices.Sorted(maps.Keys(before)) {
		old, now, dir := filepath.Join(from, name), filepath.Join(to, name), filepath.Dir(name)
		if filepath.Base(dir) == "entities" {
			if was[dir] == nil {
				was[dir] = map[string]*nbt.Compound{}
			}
			entitiesIn(chunksIn(t, old), was[dir])
			continue
		}
		if !after[name] {
			c.note(lost, "file "+kindOfFile(name), "%s", name)
			continue
		}
		kind := filepath.Ext(name)
		if filepath.Base(name) == "uid.dat" {
			kind = "" // which has no NBT
		}
		switch kind {
		case ".mca":
			c.regions(chunksIn(t, old), chunksIn(t, now), filepath.ToSlash(dir))
		case ".dat", ".nbt":
			a, err := store.ReadNBT(old)
			if err != nil {
				t.Fatal(name, err)
			}
			b, err := store.ReadNBT(now)
			if err != nil {
				t.Fatal(name, err)
			}
			c.values(a, b, kindOfFile(name), name)
		case ".json":
			var values [2]any
			for i, name := range []string{old, now} {
				content, err := os.ReadFile(name)
				if err == nil {
					err = json.Unmarshal(content, &values[i])
				}
				if err != nil {
					t.Fatal(name, err)
				}
			}
			c.values(likeNBT(values[0]), likeNBT(values[1]), kindOfFile(name), name)
		default:
			a, err := os.ReadFile(old)
			if err != nil {
				t.Fatal(err)
			}
			if b, err := os.ReadFile(now); err != nil || !bytes.Equal(a, b) {
				c.note(changed, "file "+kindOfFile(name), "%d to %d bytes, %v", len(a), len(b), err)
			}
		}
	}
	for dir := range was {
		c.entities(was[dir], is[dir], filepath.ToSlash(filepath.Dir(dir)))
	}
	return c
}

func (c *comparison) regions(before, after map[geom.ChunkPos]*nbt.Compound, dir string) {
	kind := filepath.Base(dir)
	for p, chunk := range before {
		where, other := fmt.Sprintf("%s chunk %d %d", filepath.ToSlash(filepath.Dir(dir)), p.X, p.Z), after[p]
		switch {
		case other == nil:
			c.note(lost, kind+" chunk", "%s: %s", where, shortened(chunk))
		case kind == "region":
			c.chunk(chunk, other, p, where)
		default:
			c.values(chunk, other, kind, where)
		}
	}
}

// partsOf lists the files of a server folder that belong to its worlds and players.
func partsOf(t *testing.T, dir string) map[string]bool {
	t.Helper()
	all := map[string]bool{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		base := filepath.Base(name)
		if d.IsDir() {
			if _, err := os.Stat(filepath.Join(path, "level.dat")); err != nil && filepath.Dir(name) == "." && name != "." {
				return filepath.SkipDir
			}
			return nil
		}
		inWorld := filepath.Dir(name) != "."
		list := slices.Contains([]string{"ops.json", "whitelist.json", "banned-players.json", "banned-ips.json", "usercache.json"}, name)
		if (inWorld || list) && base != "session.lock" && base != "level.dat_old" && filepath.Ext(name) != ".mcc" {
			all[name] = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}
