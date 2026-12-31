package command

import (
	"cmp"
	"encoding/binary"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Order says which entities a limited selector keeps.
type Order uint8

const (
	Arbitrary Order = iota
	Nearest
	Furthest
	Random
)

var orderNames = []string{"arbitrary", "nearest", "furthest", "random"}

// Bounds is a range with optional ends.
type Bounds[T cmp.Ordered] struct{ Min, Max *T }

func (b Bounds[T]) Contains(v T) bool {
	return (b.Min == nil || v >= *b.Min) && (b.Max == nil || v <= *b.Max)
}

func (b Bounds[T]) Open() bool { return b.Min == nil && b.Max == nil }

// Want is one wish of a selector, or with Not its opposite.
type Want[T any] struct {
	Value T
	Not   bool
}

// EntityKind is an entity type, or a tag when Tag is set.
type EntityKind struct {
	Type registry.ID
	Tag  key.Key
}

// Advancement is a wish about an advancement, or about some of its criteria.
type Advancement struct {
	Key      key.Key
	Done     bool
	Criteria map[string]bool
}

// Selector chooses players or entities: by name, by UUID, or by variable (@a and its relatives) and options.
type Selector struct {
	Name     string
	UUID     *[16]byte
	Variable byte // a, e, n, p, r, s or 0
	Players  bool // nothing but players can match
	Limit    int  // 0 means no limit
	Order    Order

	X, Y, Z    *float64
	DX, DY, DZ *float64
	Distance   Bounds[float64]
	Level      Bounds[int32]
	Pitch, Yaw Bounds[float64] // Min may be greater than Max, then the range goes through 180 degrees

	Types        []Want[EntityKind]
	Names        []Want[string]
	Tags         []Want[string]
	Teams        []Want[string]
	Modes        []Want[uint8]
	Data         []Want[*nbt.Compound]
	Predicates   []Want[key.Key]
	Scores       map[string]Bounds[int32]
	Advancements []Advancement
}

// Single reports whether at most one entity can match.
func (s *Selector) Single() bool { return s.Limit == 1 }

func maySelect(src Source) bool { return src.May(Gamemaster, SelectorPermission) }

type entities struct {
	data    *registry.Data
	single  bool
	players bool
}

// Entities accepts selectors and names. The value is a *Selector.
func Entities(d *registry.Data) Type { return entities{data: d} }
func Entity(d *registry.Data) Type   { return entities{data: d, single: true} }
func Players(d *registry.Data) Type  { return entities{data: d, players: true} }
func Player(d *registry.Data) Type   { return entities{data: d, single: true, players: true} }

func (e entities) Spec() Spec {
	s := Spec{Type: "minecraft:entity"}
	if e.single {
		s.Flags |= 1
	}
	if e.players {
		s.Flags |= 2
	}
	return s
}

func (e entities) parse(r *Reader, src Source) (any, *Error) {
	p := selectorReader{Reader: r, data: e.data}
	if failure := p.read(maySelect(src)); failure != nil {
		return nil, failure
	}
	s := &p.out
	switch {
	case e.single && !s.Single() && e.players:
		return nil, r.failAt(0, "argument.player.toomany")
	case e.single && !s.Single():
		return nil, r.failAt(0, "argument.entity.toomany")
	case e.players && !s.Players && s.Variable != 's':
		return nil, r.failAt(0, "argument.player.entities")
	}
	return s, nil
}

func (e entities) suggest(c *Completion) { suggestSelector(c, e.data) }

func suggestSelector(c *Completion, d *registry.Data) {
	p := selectorReader{Reader: &Reader{line: c.Line, pos: c.start}, data: d}
	allowed := maySelect(c.Source)
	p.hint.set(c.start, func(c *Completion, at int) {
		c.words(at, c.Players...)
		if allowed && !p.more() {
			suggestVariables(c, at)
		}
	})
	if p.peek() == '@' {
		p.give = nil
		p.read(allowed)
	}
	if p.give != nil {
		p.give(c, p.at)
	}
}

func suggestVariables(c *Completion, at int) {
	for _, v := range variables {
		tip := Translate("argument.entity.selector." + v.tip)
		c.add(at, "@"+string(rune(v.char)), &tip)
	}
}

// Profile names players who may never have been online.
type Profile struct {
	Name string
	Who  *Selector // set instead of Name when a selector was written
}

type profiles struct{ data *registry.Data }

// Profiles accepts a selector for players, a name or a UUID. The value is a Profile.
func Profiles(d *registry.Data) Type { return profiles{d} }

func (profiles) Spec() Spec { return Spec{Type: "minecraft:game_profile"} }

func (g profiles) parse(r *Reader, src Source) (any, *Error) {
	if r.peek() != '@' {
		return Profile{Name: r.while(notSpace)}, nil
	}
	p := selectorReader{Reader: r, data: g.data}
	if failure := p.read(maySelect(src)); failure != nil {
		return nil, failure
	}
	if !p.out.Players {
		return nil, r.fail("argument.player.entities")
	}
	return Profile{Who: &p.out}, nil
}

func (g profiles) suggest(c *Completion) { suggestSelector(c, g.data) }

const maxPlayerName = 16

type variable struct {
	char byte
	tip  string
	base Selector
}

var variables = []variable{
	{'a', "allPlayers", Selector{Players: true}},
	{'e', "allEntities", Selector{}},
	{'n', "nearestEntity", Selector{Limit: 1, Order: Nearest}},
	{'p', "nearestPlayer", Selector{Players: true, Limit: 1, Order: Nearest}},
	{'r', "randomPlayer", Selector{Players: true, Limit: 1, Order: Random}},
	{'s', "self", Selector{Limit: 1}},
}

type selectorReader struct {
	*Reader
	hint
	data *registry.Data
	out  Selector
	used map[string]bool // options that cannot be repeated, once they were given
}

func readSelector(r *Reader, d *registry.Data) (*Selector, *Error) {
	p := selectorReader{Reader: r, data: d}
	failure := p.read(true)
	return &p.out, failure
}

func (p *selectorReader) read(allowed bool) *Error {
	start := p.pos
	if !p.next('@') {
		return p.readName(start)
	}
	if !allowed {
		return p.failAt(start, "argument.entity.selector.not_allowed")
	}
	p.hint.set(start, suggestVariables)
	if !p.more() {
		return p.fail("argument.entity.selector.missing")
	}
	i := slices.IndexFunc(variables, func(v variable) bool { return v.char == p.peek() })
	if i < 0 {
		_, size := utf8.DecodeRuneInString(p.rest())
		return p.fail("argument.entity.selector.unknown", "@"+p.rest()[:size])
	}
	p.out = variables[i].base
	p.out.Variable = p.peek()
	p.pos++
	p.hint.words(p.pos, "[")
	if p.peek() == '[' {
		return p.readOptions()
	}
	return nil
}

func (p *selectorReader) readName(start int) *Error {
	name, failure := p.text()
	if failure != nil {
		return failure
	}
	p.out.Limit = 1
	if id, ok := ParseUUID(name); ok {
		p.out.UUID = &id
		return nil
	}
	if name == "" || text.Units(name) > maxPlayerName {
		return p.failAt(start, "argument.entity.invalid")
	}
	p.out.Name, p.out.Players = name, true
	return nil
}

// ParseUUID accepts five groups of hexadecimal digits. Groups may be shorter than usual.
func ParseUUID(s string) (id [16]byte, ok bool) {
	if len(s) > 36 {
		return id, false
	}
	groups := strings.Split(s, "-")
	if len(groups) != 5 {
		return id, false
	}
	var v [5]uint64
	for i, g := range groups {
		n, err := strconv.ParseUint(g, 16, 63)
		if err != nil {
			return id, false
		}
		v[i] = n
	}
	binary.BigEndian.PutUint64(id[:], v[0]<<32|v[1]&0xFFFF<<16|v[2]&0xFFFF)
	binary.BigEndian.PutUint64(id[8:], v[3]<<48|v[4]&0xFFFFFFFFFFFF)
	return id, true
}

func (p *selectorReader) hintOptions() {
	p.hint.set(p.pos, func(c *Completion, at int) {
		input := strings.ToLower(c.Line[at:])
		for _, name := range optionNames {
			if strings.HasPrefix(name, input) && p.applicable(name) {
				tip := Translate("argument.entity.options." + name + ".description")
				c.add(at, name+"=", &tip)
			}
		}
	})
}

func (p *selectorReader) readOptions() *Error {
	p.pos++
	p.spaces()
	p.hintOptions()
	for p.more() && p.peek() != ']' {
		start := p.pos
		name, failure := p.text()
		if failure != nil {
			return failure
		}
		read := options[name]
		switch {
		case read == nil:
			return p.failAt(start, "argument.entity.options.unknown", name)
		case !p.applicable(name):
			return p.failAt(start, "argument.entity.options.inapplicable", name)
		}
		p.spaces()
		if !p.next('=') {
			return p.failAt(start, "argument.entity.options.valueless", name)
		}
		p.spaces()
		p.give = nil
		if failure := read(p, name); failure != nil {
			return failure
		}
		p.spaces()
		p.hint.words(p.pos, ",", "]")
		if !p.next(',') {
			break
		}
		p.spaces()
		p.hintOptions()
	}
	if !p.next(']') {
		return p.fail("argument.entity.options.unterminated")
	}
	p.give = nil
	return nil
}

// applicable reports whether an option may still follow the ones that were read.
func (p *selectorReader) applicable(name string) bool {
	if p.out.Variable == 's' && (name == "limit" || name == "sort") {
		return false
	}
	return !p.used[name]
}

func (p *selectorReader) use(name string) {
	if p.used == nil {
		p.used = map[string]bool{}
	}
	p.used[name] = true
}

func (p *selectorReader) not() bool {
	if !p.next('!') {
		return false
	}
	p.spaces()
	return true
}

type option func(p *selectorReader, name string) *Error

var (
	options     map[string]option
	optionNames []string
)

func init() {
	options = map[string]option{
		"name":         exclusive((*selectorReader).readNames),
		"gamemode":     exclusive((*selectorReader).readModes),
		"team":         exclusive((*selectorReader).readTeams),
		"type":         exclusive((*selectorReader).readTypes),
		"tag":          (*selectorReader).readTags,
		"nbt":          (*selectorReader).readData,
		"predicate":    (*selectorReader).readPredicates,
		"distance":     once((*selectorReader).readDistance),
		"level":        once((*selectorReader).readLevel),
		"x_rotation":   once(angle(func(s *Selector) *Bounds[float64] { return &s.Pitch })),
		"y_rotation":   once(angle(func(s *Selector) *Bounds[float64] { return &s.Yaw })),
		"x":            once(coordinate(func(s *Selector) **float64 { return &s.X })),
		"y":            once(coordinate(func(s *Selector) **float64 { return &s.Y })),
		"z":            once(coordinate(func(s *Selector) **float64 { return &s.Z })),
		"dx":           once(coordinate(func(s *Selector) **float64 { return &s.DX })),
		"dy":           once(coordinate(func(s *Selector) **float64 { return &s.DY })),
		"dz":           once(coordinate(func(s *Selector) **float64 { return &s.DZ })),
		"limit":        once((*selectorReader).readLimit),
		"sort":         once((*selectorReader).readOrder),
		"scores":       once((*selectorReader).readScores),
		"advancements": once((*selectorReader).readAdvancements),
	}
	optionNames = slices.Sorted(maps.Keys(options))
}

// once makes an option that cannot be repeated.
func once(read option) option {
	return func(p *selectorReader, name string) *Error {
		p.use(name)
		return read(p, name)
	}
}

// exclusive makes an option that allows any number of negated values or a single plain one.
// read reports whether its value was a final one: it stands alone. Tags are not, they can be combined.
func exclusive(read func(p *selectorReader, not bool, start int) (bool, *Error)) option {
	return func(p *selectorReader, name string) *Error {
		start := p.pos
		open := name + " open" // earlier values leave room for more
		p.hintValue(name, !p.used[open])
		not := p.not()
		final, failure := read(p, not, start)
		switch {
		case failure != nil:
			return failure
		case not || !final:
			p.use(open)
		case p.used[open]:
			return p.failAt(start, "argument.entity.options.inapplicable", name)
		default:
			p.use(name)
		}
		return nil
	}
}

func (p *selectorReader) hintValue(name string, positive bool) {
	switch name {
	case "gamemode":
		p.hint.set(p.pos, func(c *Completion, at int) {
			for _, mode := range gameModes {
				if positive {
					c.words(at, mode)
				}
				c.words(at, "!"+mode)
			}
		})
	case "type":
		p.hint.set(p.pos, func(c *Completion, at int) {
			tags, types := tagNames(p.data, entityRegistry), entries(p.data, entityRegistry)
			if positive {
				c.keys(at, "", types, nil)
			}
			c.keys(at, "#", tags, nil)
			c.keys(at, "!#", tags, nil)
			c.keys(at, "!", types, nil)
		})
	}
}

const entityRegistry = "minecraft:entity_type"

func (p *selectorReader) readNames(not bool, _ int) (bool, *Error) {
	name, failure := p.text()
	p.out.Names = append(p.out.Names, Want[string]{name, not})
	return true, failure
}

func (p *selectorReader) readTeams(not bool, _ int) (bool, *Error) {
	p.out.Teams = append(p.out.Teams, Want[string]{p.word(), not})
	return true, nil
}

func (p *selectorReader) readModes(not bool, start int) (bool, *Error) {
	name := p.word()
	mode := slices.Index(gameModes, name)
	if mode < 0 {
		return false, p.failAt(start, "argument.entity.options.mode.invalid", name)
	}
	p.out.Players = true
	p.out.Modes = append(p.out.Modes, Want[uint8]{uint8(mode), not})
	return true, nil
}

func (p *selectorReader) readTypes(not bool, start int) (bool, *Error) {
	if p.next('#') {
		tag, failure := readKey(p.Reader)
		p.out.Types = append(p.out.Types, Want[EntityKind]{EntityKind{Type: registry.None, Tag: tag}, not})
		return false, failure
	}
	name, failure := readKey(p.Reader)
	if failure != nil {
		return false, failure
	}
	id := p.data.ID(entityRegistry, name)
	if id == registry.None {
		return false, p.failAt(start, "argument.entity.options.type.invalid", name)
	}
	if name == "minecraft:player" && !not {
		p.out.Players = true
	}
	p.out.Types = append(p.out.Types, Want[EntityKind]{EntityKind{Type: id}, not})
	return true, nil
}

func (p *selectorReader) readTags(string) *Error {
	not := p.not()
	p.out.Tags = append(p.out.Tags, Want[string]{p.word(), not})
	return nil
}

func (p *selectorReader) readData(string) *Error {
	not := p.not()
	c, failure := readCompound(p.Reader)
	p.out.Data = append(p.out.Data, Want[*nbt.Compound]{c, not})
	return failure
}

func (p *selectorReader) readPredicates(string) *Error {
	not := p.not()
	k, failure := readKey(p.Reader)
	p.out.Predicates = append(p.out.Predicates, Want[key.Key]{k, not})
	return failure
}

func (p *selectorReader) readDistance(string) *Error {
	start := p.pos
	b, failure := readBounds[float64](p.Reader, false)
	if failure != nil {
		return failure
	}
	if negative(b) {
		return p.failAt(start, "argument.entity.options.distance.negative")
	}
	p.out.Distance = b
	return nil
}

func (p *selectorReader) readLevel(string) *Error {
	start := p.pos
	b, failure := readBounds[int32](p.Reader, false)
	if failure != nil {
		return failure
	}
	if negative(b) {
		return p.failAt(start, "argument.entity.options.level.negative")
	}
	p.out.Players, p.out.Level = true, b
	return nil
}

func negative[T int32 | float64](b Bounds[T]) bool {
	return b.Min != nil && *b.Min < 0 || b.Max != nil && *b.Max < 0
}

func angle(field func(*Selector) *Bounds[float64]) option {
	return func(p *selectorReader, _ string) *Error {
		b, failure := readBounds[float64](p.Reader, true)
		*field(&p.out) = b
		return failure
	}
}

func coordinate(field func(*Selector) **float64) option {
	return func(p *selectorReader, _ string) *Error {
		v, failure := readNumber[float64](p.Reader)
		*field(&p.out) = &v
		return failure
	}
}

func (p *selectorReader) readLimit(string) *Error {
	start := p.pos
	n, failure := readNumber[int32](p.Reader)
	if failure != nil {
		return failure
	}
	if n < 1 {
		return p.failAt(start, "argument.entity.options.limit.toosmall")
	}
	p.out.Limit = int(n)
	return nil
}

func (p *selectorReader) readOrder(string) *Error {
	start := p.pos
	p.hint.words(start, orderNames...)
	name := p.word()
	i := slices.Index(orderNames, name)
	if i < 0 {
		return p.failAt(start, "argument.entity.options.sort.irreversible", name)
	}
	p.out.Order = Order(i)
	return nil
}

func (p *selectorReader) readScores(string) *Error {
	p.out.Scores = map[string]Bounds[int32]{}
	return p.readMap(func() *Error {
		name := p.word()
		if failure := p.readEquals(); failure != nil {
			return failure
		}
		b, failure := readBounds[int32](p.Reader, false)
		p.out.Scores[name] = b
		return failure
	})
}

func (p *selectorReader) readAdvancements(string) *Error {
	return p.readMap(func() *Error {
		k, failure := readKey(p.Reader)
		if failure != nil {
			return failure
		}
		if failure := p.readEquals(); failure != nil {
			return failure
		}
		a := Advancement{Key: k}
		if p.peek() != '{' {
			a.Done, failure = readBool(p.Reader)
		} else {
			a.Criteria = map[string]bool{}
			failure = p.readMap(func() *Error {
				name := p.word()
				if failure := p.readEquals(); failure != nil {
					return failure
				}
				done, failure := readBool(p.Reader)
				a.Criteria[name] = done
				return failure
			})
		}
		p.out.Players, p.out.Advancements = true, append(p.out.Advancements, a)
		return failure
	})
}

func (p *selectorReader) readEquals() *Error {
	p.spaces()
	if failure := p.expect('='); failure != nil {
		return failure
	}
	p.spaces()
	return nil
}

// readMap reads {entry,entry}. The last comma may be left over.
func (p *selectorReader) readMap(entry func() *Error) *Error {
	if failure := p.expect('{'); failure != nil {
		return failure
	}
	p.spaces()
	for p.more() && p.peek() != '}' {
		if failure := entry(); failure != nil {
			return failure
		}
		p.spaces()
		if !p.next(',') {
			break
		}
		p.spaces()
	}
	return p.expect('}')
}

// readBounds reads 5, 5.., ..5 or 1..5. wraps allows the first number to be the greater one.
func readBounds[T int32 | float64](r *Reader, wraps bool) (Bounds[T], *Error) {
	start := r.pos
	read := func() (*T, *Error) {
		from := r.pos
		for digit(r.peek()) || r.peek() == '-' || r.peek() == '.' && !strings.HasPrefix(r.rest(), "..") {
			r.pos++
		}
		if r.pos == from {
			return nil, nil
		}
		word := Reader{line: r.line[from:r.pos]}
		v, failure := readNumber[T](&word)
		if failure != nil {
			failure.Line, failure.At = r.line, start
			return nil, failure
		}
		return &v, nil
	}
	var b Bounds[T]
	low, failure := read()
	if failure != nil {
		return b, failure
	}
	high := low
	if strings.HasPrefix(r.rest(), "..") {
		r.pos += 2
		if high, failure = read(); failure != nil {
			return b, failure
		}
	}
	switch {
	case low == nil && high == nil:
		return b, r.failAt(start, "argument.range.empty")
	case low != nil && high != nil && *low > *high && !wraps:
		return b, r.failAt(start, "argument.range.swapped")
	}
	return Bounds[T]{low, high}, nil
}
