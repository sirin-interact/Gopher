package command

import (
	"math"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Path leads to values inside of NBT data, such as Items[{Slot:0b}].count.
type Path struct {
	text  string
	ends  []int // of the parts, in the text
	parts []part
	deep  int // levels that Change makes on the way, at most
}

// part goes one level deeper: to a child of a compound, or to elements of a list.
type part struct {
	key    string // "" for the start itself
	inList bool
	index  *int          // nil for every element
	match  *nbt.Compound // what the value has to cover, or nil
}

// all reports whether the part is [], which leads to every element.
func (q *part) all() bool { return q.inList && q.index == nil && q.match == nil }

// Deepest is how many levels commands may nest, less than nbt.MaxDepth because a mixed list takes two levels in a file.
const Deepest = 250

func (p *Path) String() string { return p.text }

// Len is how many compounds and lists are around what the path leads to.
func (p *Path) Len() int { return len(p.parts) }

// Root reports whether the path is only a condition for the whole data.
func (p *Path) Root() bool { return len(p.parts) == 1 && p.parts[0].key == "" && !p.parts[0].inList }

// Paths accepts the way to values in NBT data. The value is a *Path.
func Paths() Type { return simple{spec: Spec{Type: "minecraft:nbt_path"}, read: readPath} }

// Tag accepts any NBT value.
func Tag() Type {
	return simple{spec: Spec{Type: "minecraft:nbt_tag"}, read: func(r *Reader) (any, *Error) { return readTag(r) }}
}

// ParsePath reads a path that is written in a file.
func ParsePath(text string) (*Path, error) {
	r := &Reader{line: text}
	v, failure := readPath(r)
	if failure == nil && r.more() {
		failure = r.fail("arguments.nbtpath.node.invalid")
	}
	if failure != nil {
		return nil, failure
	}
	return v.(*Path), nil
}

func inPathKey(c byte) bool { return !blank(c) && !strings.ContainsRune(`"'[]{}.`, rune(c)) }

func readPath(r *Reader) (any, *Error) {
	start, end := r.pos, -1
	p := &Path{}
	for r.more() && r.peek() != ' ' {
		at := r.pos
		if len(p.parts) == Deepest {
			return nil, r.failAt(at, "arguments.nbtpath.node.invalid")
		}
		if len(p.parts) > 0 && r.peek() != '[' {
			if failure := r.expect('.'); failure != nil {
				return nil, failure
			}
			if !r.more() || r.peek() == ' ' { // a point at the end means nothing
				end = at
				break
			}
		}
		q, failure := readPart(r, len(p.parts) == 0)
		if failure != nil {
			return nil, failure
		}
		p.parts, p.ends = append(p.parts, q), append(p.ends, r.pos-start)
		if q.match != nil {
			p.deep = max(p.deep, len(p.parts)+Depth(q.match))
		}
	}
	if end < 0 {
		end = r.pos
	}
	p.text, p.deep = r.line[start:end], max(p.deep, len(p.parts))
	if p.text == "" {
		return nil, r.fail("arguments.nbtpath.node.invalid")
	}
	return p, nil
}

func readPart(r *Reader, first bool) (q part, failure *Error) {
	at, wrong := r.pos, r.pos
	switch c := r.peek(); {
	case c == '[':
		r.pos++
		q.inList = true
		switch r.peek() {
		case ']':
		case '{':
			q.match, failure = readCompound(r)
		default:
			var n int32
			n, failure = readNumber[int32](r)
			i := int(n)
			q.index = &i
		}
		if failure == nil {
			failure = r.expect(']')
		}
		return q, failure
	case c == '"' || c == '\'':
		if q.key, failure = r.text(); failure != nil {
			return q, failure
		}
		wrong = r.pos
	case c != '{' || !first:
		q.key = r.while(inPathKey)
	}
	if r.peek() == '{' {
		q.match, failure = readCompound(r)
	}
	if failure == nil && (q.key == "" && !(first && q.match != nil && r.line[at] == '{') || !storable(q.key)) {
		failure = r.failAt(wrong, "arguments.nbtpath.node.invalid")
	}
	return q, failure
}

// Find returns the values the path leads to. They belong to root.
func (p *Path) Find(root *nbt.Compound) (found []any) {
	e := editor{leaf: func(v any) (any, bool) {
		found = append(found, v)
		return v, true
	}}
	e.edit(root, p.parts)
	return found
}

// Until returns the path up to the first part that finds nothing.
func (p *Path) Until(root *nbt.Compound) string {
	e := editor{leaf: func(v any) (any, bool) { return v, true }, left: len(p.parts)}
	e.edit(root, p.parts)
	return p.upTo(e.left)
}

// upTo returns the path up to the first of the left parts at its end. In the place of a [] the game names the last [] of the path.
func (p *Path) upTo(left int) string {
	if left == 0 {
		return p.text
	}
	at := len(p.parts) - left
	if p.parts[at].all() {
		for at = len(p.parts) - 1; !p.parts[at].all(); at-- {
		}
	}
	return p.text[:p.ends[at]]
}

// Reach returns how many values the path has to look at. Long keys count as more. It stops soon after there are more than most.
func (p *Path) Reach(root *nbt.Compound, most int) int {
	e := editor{leaf: func(v any) (any, bool) { return v, true }, counts: true, most: most}
	e.edit(root, p.parts)
	return e.looked
}

// Change replaces what the path leads to, or nothing after an error. An error that comes with a value stops halfway: what was changed
// before stays, and change gives the first value of all others that are missing. With room it makes the missing way, whose size room
// hears, and that way stays when nothing can be put at its end.
func (p *Path) Change(root *nbt.Compound, room func(size int) error, change func(old any) (any, error)) (changed, moved int, err error) {
	return p.change(root, false, room, change)
}

// Set is Change for a value that does not depend on the old one. A condition at the end of the path then only finds what is there, but
// a list without elements takes the value.
func (p *Path) Set(root *nbt.Compound, room func(size int) error, value func() (any, error)) (changed, moved int, err error) {
	return p.change(root, true, room, func(any) (any, error) { return value() })
}

func (p *Path) change(root *nbt.Compound, sets bool, room func(size int) error, change func(old any) (any, error)) (changed, moved int, err error) {
	create := room != nil
	if create && p.deep > Deepest {
		return 0, 0, Fail("arguments.nbtpath.too_deep")
	}
	var answers []any
	halfway := false
	ask := editor{create: create, sets: sets, left: len(p.parts)}
	ask.room = func(q *part) bool {
		if err == nil || halfway {
			size := perValue
			if q.match != nil {
				size = Size(q.match)
			}
			if full := room(len(q.key) + size); full != nil {
				err, halfway = full, false
			}
		}
		return err == nil || halfway
	}
	ask.leaf = func(old any) (any, bool) {
		if err == nil || halfway {
			now, failed := change(old)
			if _, whole := now.(*nbt.Compound); failed == nil && p.Root() && !whole {
				failed, now = Fail("commands.data.modify.expected_object", nbt.Sorted(now)), nil
			}
			if err == nil {
				err, halfway = failed, failed != nil && now != nil
			}
			answers = append(answers, now)
		}
		return old, true
	}
	if ask.edit(root, p.parts); err != nil && !halfway {
		return 0, 0, err
	}
	if len(answers) == 0 && ask.left > 1 { // there is nothing that could hold what the path ends with
		err = Fail("arguments.nbtpath.nothing_found", p.upTo(ask.left))
	}
	put := editor{create: create, sets: sets, builds: create}
	put.leaf = func(old any) (any, bool) {
		now := answers[0]
		answers = answers[1:]
		made, whole := now.(*nbt.Compound)
		switch {
		case old == nil && !sets && whole && made.Len() == 0: // merging nothing makes the compound, but does not count
			put.built++
		case old == nil || put.made && sets || !nbt.Equal(old, now):
			put.changed++
		}
		return now, true
	}
	put.edit(root, p.parts)
	return put.changed, put.moved, err
}

// Remove takes the values the path leads to out of root. moved is about how many values were copied to close the gaps.
func (p *Path) Remove(root *nbt.Compound) (removed, moved int) {
	if p.Root() {
		return 0, 0
	}
	e := editor{}
	e.leaf = func(any) (any, bool) {
		e.changed++
		return nil, false
	}
	e.edit(root, p.parts)
	return e.changed, e.moved
}

// editor walks along a path. leaf returns what a value becomes, or false when it goes.
type editor struct {
	create  bool
	sets    bool             // see Path.Set
	room    func(*part) bool // reports whether what a part begins with may be made, nil when it was asked before
	leaf    func(old any) (any, bool)
	changed int
	counts  bool // only looks, at not much more than most values
	most    int
	looked  int
	moved   int
	left    int  // the fewest parts that were still to go
	made    bool // an element that was not there
	builds  bool // what is made on the way stays, also with nothing at its end
	built   int
}

const (
	shiftedPerMoved = 1 << 6 // elements that move up with the work of copying one
	keyPerLooked    = 1 << 6 // bytes of a key that are compared with the work of looking at a value
)

func (e *editor) covers(v any, q *part) bool {
	if e.counts && e.looked <= e.most {
		e.looked += Effort(v, q.match)
	}
	return (!e.counts || e.looked <= e.most) && Covers(v, q.match)
}

func (e *editor) edit(v any, parts []part) (any, bool) {
	e.left = min(e.left, len(parts))
	if len(parts) == 0 {
		return e.leaf(v)
	}
	if e.counts && e.looked > e.most {
		return v, true
	}
	q := &parts[0]
	e.looked += 1 + len(q.key)/keyPerLooked
	if q.inList {
		return e.elements(v, parts), true
	}
	c, ok := v.(*nbt.Compound)
	if !ok {
		return v, true
	}
	if q.key == "" {
		if e.covers(c, q) {
			if now, _ := e.edit(c, parts[1:]); now != v {
				*c = *now.(*nbt.Compound)
			}
		}
		return v, true
	}
	old, has := c.Get(q.key)
	switch {
	case has && q.match != nil && !e.covers(old, q), !has && (e.sets && q.match != nil && len(parts) == 1 || !e.may(q)):
		return v, true
	case !has:
		old = q.begin(parts[1:])
	}
	before := e.changed + e.built
	if e.builds && !has && (len(parts) > 1 || q.match != nil) {
		e.built++
	}
	now, keep := e.edit(old, parts[1:])
	if !keep {
		e.moved += c.Len() - c.Index(q.key)
		c.Delete(q.key)
	} else if e.changed+e.built > before {
		c.Put(q.key, now)
	}
	return v, true
}

func (e *editor) may(q *part) bool { return e.create && (e.room == nil || e.room(q)) }

// begin makes what a missing part holds at first, nil when it is the last one.
func (q *part) begin(after []part) any {
	switch {
	case q.match != nil:
		return q.match.Clone()
	case len(after) == 0:
		return nil
	case after[0].inList:
		return &nbt.List{}
	}
	return nbt.NewCompound()
}

func (e *editor) elements(v any, parts []part) any {
	q := &parts[0]
	if q.index != nil {
		return e.element(v, *q.index, parts[1:])
	}
	_, free := v.(*nbt.List)
	if !free && q.match != nil { // arrays have no compounds and get none
		return v
	}
	old, ok := Elements(v)
	if !ok {
		return v
	}
	e.looked += len(old)
	var items []any
	met, changed, built := false, e.changed, e.built
	for _, x := range old {
		if q.match != nil && !e.covers(x, q) {
			items = append(items, x)
			continue
		}
		met = true
		x, keep, fits := e.inside(v, x, parts[1:])
		switch {
		case !fits: // it is lost, but does not count
			e.built++
		case keep:
			items = append(items, x)
		}
	}
	if !met && (free || len(parts) == 1) && !(e.sets && q.match != nil && len(parts) == 1 && len(old) > 0) && e.may(q) {
		e.made = true
		if e.builds && (len(parts) > 1 || q.match != nil) {
			e.built++
		}
		x, keep, fits := e.inside(v, q.begin(parts[1:]), parts[1:])
		switch {
		case !fits && e.sets: // this counts, though the array stays empty
			e.changed++
		case fits && keep && x != nil:
			items = append(items, x)
		}
		e.made = false
	}
	if e.changed == changed && e.built == built {
		return v
	}
	now, _ := WithElements(v, items)
	return now
}

// inside is edit for an element of a list or an array. Arrays turn a number into their own kind, nothing else fits there.
func (e *editor) inside(list, old any, rest []part) (now any, keep, fits bool) {
	changed, built := e.changed, e.built
	now, keep = e.edit(old, rest)
	if _, free := list.(*nbt.List); free || !keep || e.changed == changed && e.built == built {
		return now, keep, true
	}
	if now, fits = Held(list, now); !fits {
		e.changed, e.built = changed, built
	}
	return now, true, fits
}

// element is elements for a single one. Long lists are not copied for it.
func (e *editor) element(v any, index int, rest []part) any {
	old, i, ok := elementAt(v, index)
	if !ok {
		return v
	}
	changed, built := e.changed, e.built
	now, keep, fits := e.inside(v, old, rest)
	switch {
	case !fits || e.changed == changed && e.built == built || keep && setElement(v, i, now):
		return v
	case !keep:
		return e.without(v, i)
	}
	items, _ := Elements(v)
	e.moved += len(items)
	items[i] = now
	list, _ := WithElements(v, items)
	return list
}

// elementAt returns one element of a list or an array. A negative index counts from the end.
func elementAt(v any, index int) (x any, i int, ok bool) {
	n := 0
	switch v := v.(type) {
	case *nbt.List:
		n = len(v.Items)
	case []byte:
		n = len(v)
	case []int32:
		n = len(v)
	case []int64:
		n = len(v)
	}
	if i = index; i < 0 {
		i += n
	}
	if i < 0 || i >= n {
		return nil, 0, false
	}
	switch v := v.(type) {
	case *nbt.List:
		x = nbt.Unwrap(v.Items[i])
	case []byte:
		x = int8(v[i])
	case []int32:
		x = v[i]
	case []int64:
		x = v[i]
	}
	return x, i, true
}

// setElement reports false when the whole list has to be made anew for the value.
func setElement(v any, i int, now any) bool {
	switch v := v.(type) {
	case *nbt.List:
		if k, _ := nbt.KindOf(now); k != v.Kind || k == nbt.CompoundKind && nbt.Unwrap(v.Items[i]) != v.Items[i] {
			return false
		}
		v.Items[i] = now
		return true
	case []byte:
		n, ok := now.(int8)
		if ok {
			v[i] = byte(n)
		}
		return ok
	case []int32:
		return setNumber(v, i, now)
	case []int64:
		return setNumber(v, i, now)
	}
	return false
}

// without takes an element out of a list or an array.
func (e *editor) without(v any, i int) any {
	switch v := v.(type) {
	case []byte:
		return cut(e, v, i)
	case []int32:
		return cut(e, v, i)
	case []int64:
		return cut(e, v, i)
	case *nbt.List:
		gone := bareKind(v.Items[i])
		v.Items = cut(e, v.Items, i)
		if len(v.Items) > 0 && (v.Kind != nbt.CompoundKind || e.staysMixed(v.Items, gone)) {
			return v
		}
	}
	items, _ := Elements(v)
	v, _ = WithElements(v, items)
	return v
}

func cut[T any](e *editor, list []T, i int) []T {
	e.moved += (len(list) - i) / shiftedPerMoved
	return slices.Delete(list, i, i+1)
}

// staysMixed reports whether a list with compounds needs no change after a value of the kind gone was taken out.
func (e *editor) staysMixed(items []any, gone nbt.Kind) bool {
	first, last := bareKind(items[0]), bareKind(items[len(items)-1])
	if first == nbt.CompoundKind || first != last || first == gone {
		return true
	}
	e.moved += len(items) // which are all looked at, and copied when it stays no more
	return slices.ContainsFunc(items, func(x any) bool { return bareKind(x) != first })
}

func bareKind(v any) nbt.Kind {
	k, _ := nbt.KindOf(nbt.Unwrap(v))
	return k
}

func setNumber[T any](v []T, i int, now any) bool {
	n, ok := now.(T)
	if ok {
		v[i] = n
	}
	return ok
}

// Elements returns the elements of a list or an array.
func Elements(v any) ([]any, bool) {
	switch v := v.(type) {
	case *nbt.List:
		if v == nil { // what a compound without such a list returns
			return nil, false
		}
		items := slices.Clone(v.Items)
		for i, x := range items {
			items[i] = nbt.Unwrap(x)
		}
		return items, true
	case []byte:
		return boxed(v, func(x byte) any { return int8(x) }), true
	case []int32:
		return boxed(v, func(x int32) any { return x }), true
	case []int64:
		return boxed(v, func(x int64) any { return x }), true
	}
	return nil, false
}

func boxed[T any](v []T, box func(T) any) []any {
	items := make([]any, len(v))
	for i, x := range v {
		items[i] = box(x)
	}
	return items
}

// Held returns v as an element of list. An array keeps the low bits of whole numbers and rounds others down to one that fits.
func Held(list, v any) (held any, ok bool) {
	bits := 0
	switch list.(type) {
	case []byte:
		bits = 8
	case []int32:
		bits = 32
	case []int64:
		bits = 64
	default:
		return v, true
	}
	n, ok := nbt.AsInt64(v)
	switch v.(type) {
	case float32, float64:
		f, _ := nbt.AsFloat64(v)
		n = min(max(Whole(math.Floor(f)), math.MinInt64>>(64-bits)), math.MaxInt64>>(64-bits))
	}
	switch bits {
	case 8:
		return int8(n), ok
	case 32:
		return int32(n), ok
	}
	return n, ok
}

// WithElements makes a list or an array like v with other elements. ok is false when an array cannot hold them.
func WithElements(v any, items []any) (now any, ok bool) {
	switch v.(type) {
	case []byte:
		out := make([]byte, len(items))
		for i, x := range items {
			n, ok := x.(int8)
			if out[i] = byte(n); !ok {
				return nil, false
			}
		}
		return out, true
	case []int32:
		return unboxed[int32](items)
	case []int64:
		return unboxed[int64](items)
	}
	return nbt.Pack(items), true
}

func unboxed[T any](items []any) (any, bool) {
	out := make([]T, len(items))
	for i, x := range items {
		n, ok := x.(T)
		if out[i] = n; !ok {
			return nil, false
		}
	}
	return out, true
}

// Merge puts everything of with into c, compounds inside of compounds too. It returns how many values differ now.
func Merge(c, with *nbt.Compound) (changed int) {
	for k, v := range with.All() {
		old, has := c.Get(k)
		into, ok := old.(*nbt.Compound)
		if part, both := v.(*nbt.Compound); ok && both {
			changed += Merge(into, part)
			continue
		}
		if !has || !nbt.Equal(old, v) {
			changed++
			c.Put(k, nbt.Clone(v))
		}
	}
	return changed
}

// Depth is how many compounds and lists are inside each other.
func Depth(v any) int {
	most := 0
	switch v := v.(type) {
	case *nbt.Compound:
		for _, x := range v.All() {
			most = max(most, Depth(x))
		}
	case *nbt.List:
		for _, x := range v.Items {
			most = max(most, Depth(nbt.Unwrap(x)))
		}
	default:
		return 0
	}
	return most + 1
}

// Storable reports whether files can hold every text in a value. The format has no room for longer ones.
func Storable(v any) bool {
	switch v := v.(type) {
	case string:
		return storable(v)
	case *nbt.List:
		return !slices.ContainsFunc(v.Items, func(x any) bool { return !Storable(x) })
	case *nbt.Compound:
		for k, x := range v.All() {
			if !storable(k) || !Storable(x) {
				return false
			}
		}
	}
	return true
}

func storable(s string) bool {
	n := len(s)
	if n > math.MaxUint16/2 {
		for _, r := range s {
			if r == 0 {
				n++
			} else if r > math.MaxUint16 {
				n += 2
			}
		}
	}
	return n <= math.MaxUint16
}

const perValue = 32 // bytes a value takes at least

// Size is about how much memory a value takes.
func Size(v any) int {
	n := perValue
	switch v := v.(type) {
	case string:
		n += len(v)
	case []byte:
		n += len(v)
	case []int32:
		n += 4 * len(v)
	case []int64:
		n += 8 * len(v)
	case *nbt.List:
		for _, x := range v.Items {
			n += Size(x)
		}
	case *nbt.Compound:
		for k, x := range v.All() {
			n += len(k) + Size(x)
		}
	}
	return n
}
