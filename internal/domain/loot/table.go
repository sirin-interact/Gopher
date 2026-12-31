// Package loot rolls what blocks drop, chests hold, mobs leave and villagers trade.
package loot

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// These limit files that include each other.
const (
	maxDepth = 64
	maxFiles = 1 << 10
)

var (
	errNoFile  = errors.New("no such file")
	errNothing = errors.New("there is nothing in it")
	errLoop    = errors.New("a loot table leads back to itself")
)

// Tables reads loot tables when they are first used. It is safe for concurrent use.
type Tables struct {
	parser
	mu     sync.Mutex
	loaded map[key.Key]loaded
	read   atomic.Int64 // bytes of files, and what tags stand for
	lines  form         // of what a command writes out

	// Server and Warn may be set before the first use. Warn hears of what a file has that no version knows. Without it, such a
	// file cannot be used at all. It also hears of tables that ask for what their kind does not have.
	Server Server
	Warn   func(error)
	// Lucky lets luck count for everything, not only for what has a quality.
	Lucky bool
	// Sequence returns the random numbers that all tables with the same name for them share. Without it each roll has its own.
	Sequence func(name key.Key) enchant.Rand
	// Block lets a roll ask what the block entity at a place of its world holds. It may be nil.
	Block func(*Context, geom.BlockPos)
}

type loaded struct {
	table *Table
	err   error
}

type parser struct {
	items        *item.Catalog
	enchantments *enchant.Table
	recipes      *recipe.Book
	book         registry.ID
	tables       *Tables
	nested       int      // files read inside each other
	files        int      // read as parts of others
	within       string   // the file, "" for what a command writes out
	given        []string // what a document may ask for, nil for anything
	lacks        *error   // the first thing that it asks for all the same
	modern       bool     // the version is 26.3 or later
	form         form
	picky        bool // whether a condition that never holds is such a thing, too
	early        bool // reads files as they were when the server started
}

// noLoot is the name of a table without a file, for beings and chests that shall have nothing.
const noLoot key.Key = "minecraft:empty"

func New(b *recipe.Book) *Tables {
	t := &Tables{loaded: map[key.Key]loaded{noLoot: {table: &Table{}}}}
	t.parser = parser{items: b.Items, enchantments: b.Enchantments, recipes: b, book: b.Items.Item("minecraft:book"), tables: t,
		modern: command.HasType(b.Items.Data, "slot_source")}
	if t.lines = oldForm; t.modern {
		t.lines = newForm
	}
	return t
}

// Renew forgets what was read, because the files or tags have changed.
func (t *Tables) Renew() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.loaded = map[key.Key]loaded{noLoot: {table: &Table{}}}
}

// Table is one loot table.
type Table struct {
	pools    []pool
	apply    modifier
	size     int     // of its file
	sequence key.Key // of random numbers, "" for none
}

type pool struct {
	when         condition
	rolls, bonus number
	entries      []entry
	apply        modifier
}

type option struct {
	weight int32
	roll   func(*Context)
}

// entry adds what it offers to the options of one roll and reports whether it could offer anything.
type entry func(*Context) bool

// Table returns a table by name.
func (t *Tables) Table(name key.Key) (*Table, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if l, ok := t.loaded[name]; ok {
		return l.table, l.err
	}
	var l loaded
	n, err := t.file("loot_table", name)
	if errors.Is(err, errNoFile) {
		// Not kept: the names come from saved chests and may be anything.
		return nil, fmt.Errorf("loot table %s: %w", name, err)
	}
	if err == nil {
		p := t.parser
		p.within = "loot table " + string(name)
		l.table = p.table(n)
		if err = n.Err(); err == nil {
			t.check(name, n.Apart())
		}
	}
	if err != nil {
		l = loaded{err: fmt.Errorf("loot table %s: %w", name, err)}
	}
	t.loaded[name] = l
	return l.table, l.err
}

// unknown notes a type that no version of the game has. In a file it spoils only itself, in a command it is a mistake.
func (p *parser) unknown(n datafile.Node, what, kind string) {
	if p.within == "" || p.tables.Warn == nil || kind == "minecraft:" {
		n.Failf("unknown %s %q", what, kind)
	} else if n.Err() == nil {
		p.tables.Warn(fmt.Errorf("%s: unknown %s %q, the rest still counts", p.within, what, kind))
	}
}

// lacksTable notes a loot table that is not there. In a file it only counts as an empty one.
func (p *parser) lacksTable(n datafile.Node) {
	if p.within == "" || p.tables.Warn == nil {
		n.Failf("no such loot table")
	} else if n.Err() == nil {
		p.tables.Warn(fmt.Errorf("%s: there is no loot table %s, the rest still counts", p.within, n.Key()))
	}
}

func (p *parser) document(kind string, name key.Key) ([]byte, bool) {
	namespace, path, _ := strings.Cut(string(name), ":")
	if file := "data/" + namespace + "/" + kind + "/" + path + ".json"; !p.early {
		return p.items.Data.File(file)
	} else if p.items.Data.Files != nil {
		return p.items.Data.Files(file)
	}
	return nil, false
}

func (p *parser) file(kind string, name key.Key) (datafile.Node, error) {
	doc, ok := p.document(kind, name)
	if !ok {
		return datafile.Node{}, errNoFile
	}
	p.tables.read.Add(int64(len(doc)))
	return datafile.Parse(doc)
}

// BytesRead is how long all files were that have been read so far, each as often as it was read.
func (t *Tables) BytesRead() int { return int(t.read.Load()) }

// include reads another file as part of the one that names it.
func (p *parser) include(kind string, n datafile.Node, read func(*parser, datafile.Node)) {
	if n.Err() != nil {
		return // or a file that names itself twice would be read 2^maxDepth times
	}
	inner := *p
	inner.nested, inner.files, inner.form = p.nested+1, p.files+1, anyForm
	if inner.nested > maxDepth || inner.files > maxFiles {
		n.Failf("too many files include each other")
		return
	}
	doc, err := p.file(kind, n.Key())
	if err == nil && !doc.Present() {
		err = errNothing
	}
	if err == nil {
		known := p.lacks == nil || *p.lacks != nil
		read(&inner, doc)
		p.files = inner.files
		err = doc.Err()
		if !known && *p.lacks != nil { // which names a place in the other file
			at := n.Apart()
			at.Failf("%s %s: %v", kind, n.Text(), *p.lacks)
			*p.lacks = at.Err()
		}
	}
	if err != nil {
		n.Failf("%s %s: %v", kind, n.Text(), err)
	}
}

func (p *parser) predicateFile(n datafile.Node) condition {
	c := condition(never)
	p.include("predicate", n, func(p *parser, doc datafile.Node) {
		holds := p.needed(doc)
		c = func(x *Context) bool { x.read(doc.Size()); return holds(x) }
	})
	return c
}

func (p *parser) modifierFile(n datafile.Node) modifier {
	f := modifier(unchanged)
	p.include("item_modifier", n, func(p *parser, doc datafile.Node) {
		apply := p.modifiers(doc)
		f = func(x *Context, s item.Stack) item.Stack { x.read(doc.Size()); return apply(x, s) }
	})
	return f
}

func (p *parser) table(n datafile.Node) *Table {
	t := &Table{apply: p.changes(n), size: n.Size()}
	if name := n.Field("random_sequence"); name.Present() {
		t.sequence = name.Key()
	}
	for _, v := range n.Field("pools").List() {
		when := p.only(v)
		q := pool{when: p.condition(when), bonus: constant(0)}
		p.under(when, func() {
			q.apply, q.rolls, q.entries = p.changes(v), p.count(v.Field("rolls")), p.entries(v.Field("entries"))
			if bonus := v.Field("bonus_rolls"); bonus.Present() {
				q.bonus = p.number(bonus)
			}
		})
		t.pools = append(t.pools, q)
	}
	return t
}

func (p *parser) entries(n datafile.Node) []entry {
	var list []entry
	for _, v := range n.List() {
		list = append(list, p.entry(v))
	}
	return list
}

func (p *parser) entry(n datafile.Node) entry {
	only := p.only(n)
	p.hopeless(only)
	when := p.condition(only)
	e := p.unconditional(n)
	if when == nil {
		return e
	}
	return func(x *Context) bool { return when(x) && e(x) }
}

func (p *parser) unconditional(n datafile.Node) entry {
	c := p.items
	switch kind := n.Field("type").Name(); kind {
	case "minecraft:alternatives":
		children := p.entries(n.Field("children"))
		return func(x *Context) bool {
			for _, e := range children {
				if e(x) {
					return true
				}
			}
			return false
		}
	case "minecraft:sequence":
		children := p.entries(n.Field("children"))
		return func(x *Context) bool {
			for _, e := range children {
				if !e(x) {
					return false
				}
			}
			return true
		}
	case "minecraft:group":
		children := p.entries(n.Field("children"))
		return func(x *Context) bool {
			for _, e := range children {
				e(x)
			}
			return true
		}
	case "minecraft:empty":
		return p.single(n, func(*Context) {})
	case "minecraft:item":
		id := n.Field("name")
		s := item.Stack{Item: c.Item(id.Key()), Count: 1}
		if s.Item == registry.None {
			id.Failf("unknown item")
		}
		return p.single(n, func(x *Context) { x.emit(s) })
	case "minecraft:tag":
		return p.tagEntry(n)
	case "minecraft:dynamic":
		name := n.Field("name").Key()
		return p.single(n, func(x *Context) {
			if x.Dynamic == nil {
				return
			}
			for _, s := range x.Dynamic(name) {
				x.emit(s)
			}
		})
	case "minecraft:loot_table":
		return p.single(n, p.tableEntry(n.Field("value")))
	case "minecraft:slots":
		from := p.slotSource(n.Field("slot_source"))
		return p.single(n, func(x *Context) {
			for s := range from(x) {
				if have := s.Get(); !have.Empty() {
					x.emit(have)
				}
			}
		})
	default:
		p.unknown(n, "entry", kind)
		return func(*Context) bool { return false }
	}
}

// single is an entry with a weight of its own.
func (p *parser) single(n datafile.Node, roll func(*Context)) entry { return p.weighted(n)(roll) }

// weighted makes entries that have the weight and the functions of n.
func (p *parser) weighted(n datafile.Node) func(roll func(*Context)) entry {
	weight, quality, apply := n.Field("weight").IntOr(1), n.Field("quality").IntOr(0), p.changes(n)
	return func(roll func(*Context)) entry {
		if apply != nil {
			plain := roll
			roll = func(x *Context) {
				x.modifiers = append(x.modifiers, apply)
				plain(x)
				x.modifiers = x.modifiers[:len(x.modifiers)-1]
			}
		}
		return func(x *Context) bool {
			w := max(int32(math.Floor(float64(float32(weight)+float32(quality)*x.Luck))), 0)
			if p.tables != nil && p.tables.Lucky {
				w = lucky(float32(weight)+float32(quality)*x.Luck, x.Luck)
			}
			if w > 0 {
				x.options = append(x.options, option{w, roll})
			}
			return true
		}
	}
}

// lucky is the formula of luckformula.emc.gs: up to luck 10 the weight of common things falls. Weights are a hundred times larger, so that rounding does not matter.
func lucky(weight, luck float32) int32 {
	const scale = 100
	w := float64(weight) * scale
	less := w * (w - scale) / scale / scale
	return int32(max(math.Ceil(w-less*min(float64(luck)/10, 1)), 0))
}

const bytesPerItem = 1 << 4 // of a file that are read with the effort of making the entry for an item

func (p *parser) tagEntry(n datafile.Node) entry {
	items, expand := p.field(n, "items", "name"), n.Field("expand")
	if p.form == oldForm && !expand.Present() {
		expand.Failf("want true or false")
	}
	if p.form == oldForm && (!items.IsText() || isTag(items)) {
		items.Failf("want the name of a tag")
	}
	if name := n.Field("name"); p.form != newForm && name.IsText() && (!p.modern || !n.Field("items").Present()) {
		items = items.Instead("#" + strings.TrimPrefix(name.Name(), "#"))
	}
	if isTag(items) {
		items = items.Apart() // nothing is in a tag that is not there
	}
	ids := p.inOrder(items, "minecraft:item")
	if !expand.BoolOr(false) {
		return p.single(n, func(x *Context) {
			for _, id := range ids {
				x.emit(item.Stack{Item: id, Count: 1})
			}
		})
	}
	p.tables.read.Add(int64(len(ids) * bytesPerItem))
	parts, like := make([]entry, len(ids)), p.weighted(n)
	for i, id := range ids {
		s := item.Stack{Item: id, Count: 1}
		parts[i] = like(func(x *Context) { x.emit(s) })
	}
	return func(x *Context) bool {
		x.effort += len(parts)
		for _, e := range parts {
			e(x)
		}
		return true
	}
}

func (p *parser) tableEntry(n datafile.Node) func(*Context) {
	if n.IsText() {
		name, tables := n.Key(), p.tables
		if _, ok := p.document("loot_table", name); !ok && name != noLoot {
			p.lacksTable(n)
		}
		if p.given != nil {
			p.include("loot_table", n, func(p *parser, doc datafile.Node) { p.table(doc) })
		}
		told := new(sync.Once)
		return func(x *Context) {
			t, err := tables.Table(name)
			switch {
			case err == nil:
				t.roll(x)
			case tables.Warn == nil:
				x.err = err
			case !errors.Is(err, errNoFile): // of which the owner knows
				told.Do(func() { tables.Warn(err) })
			}
		}
	}
	return p.table(n).roll
}

func (t *Table) roll(x *Context) {
	if slices.Contains(x.active, t) {
		x.err = errLoop
		return
	}
	x.active = append(x.active, t)
	x.read(t.size)
	outer := len(x.modifiers)
	if t.apply != nil {
		x.modifiers = append(x.modifiers, t.apply)
	}
	for i := range t.pools {
		t.pools[i].roll(x, t.size)
	}
	x.modifiers = x.modifiers[:outer]
	x.active = x.active[:len(x.active)-1]
}

// These bound what a careless datapack can cost, nested tables included.
const (
	maxRolls  = 1 << 14
	maxStacks = 1 << 12
	maxEffort = 1 << 28

	functionEffort = 1 << 8 // of one function for one item
	dyeEffort      = 1 << 3
	effectEffort   = 1 << 5 // of one that a stew has already
	bytesPerEffort = 1 << 3 // of a file that is gone through
)

// read counts that everything in a file of a size may be asked once.
func (x *Context) read(size int) { x.effort += size / bytesPerEffort }

// roll is for a pool of a file with a size.
func (q *pool) roll(x *Context, size int) {
	if q.when != nil && !q.when(x) {
		return
	}
	outer := len(x.modifiers)
	if q.apply != nil {
		x.modifiers = append(x.modifiers, q.apply)
	}
	for range min(q.rolls.whole(x)+int32(math.Floor(float64(q.bonus.real(x)*x.Luck))), maxRolls) {
		if x.rolls++; x.rolls > maxRolls || x.effort > maxEffort {
			break
		}
		x.read(size)
		if o, ok := q.pick(x); ok {
			o.roll(x)
		}
	}
	x.modifiers = x.modifiers[:outer]
}

// pick chooses one of the options by weight. Tables inside the choice use the list of options again.
func (q *pool) pick(x *Context) (option, bool) {
	x.options = x.options[:0]
	for _, e := range q.entries {
		e(x)
	}
	total := 0
	for i := range x.options {
		total += int(x.options[i].weight)
	}
	if total == 0 {
		return option{}, false
	}
	at := 0
	if len(x.options) > 1 {
		at = x.Rand.IntN(total)
	}
	for _, o := range x.options {
		if at -= int(o.weight); at < 0 {
			return o, true
		}
	}
	return option{}, false
}

// emit hands out an item after the functions around its entry have changed it, the innermost first. One function may
// raise a count that another one set to 0.
func (x *Context) emit(s item.Stack) {
	if x.effort > maxEffort {
		return
	}
	for _, t := range x.active {
		x.read(t.size)
	}
	for i := len(x.modifiers) - 1; i >= 0; i-- {
		s = x.modifiers[i](x, s)
	}
	if s = x.items.Clean(s); s.Empty() && x.Hollow && len(x.rolled) < maxStacks {
		x.rolled = append(x.rolled, item.Stack{})
	}
	size := x.items.StackSize(s)
	if x.Hoarding {
		size = s.Count
	}
	for !s.Empty() && len(x.rolled) < maxStacks {
		x.rolled = append(x.rolled, s.Split(size))
	}
}

// Roll appends what a table gives. Stacks are split where they are larger than their item allows. When a table inside it
// is broken, the rest is still rolled.
func (t *Tables) Roll(dst []item.Stack, name key.Key, x *Context) ([]item.Stack, error) {
	table, err := t.Table(name)
	if err != nil {
		return dst, err
	}
	return t.RollTable(dst, table, x)
}

// RollTable is Roll for a table that Read returned.
func (t *Tables) RollTable(dst []item.Stack, table *Table, x *Context) ([]item.Stack, error) {
	x.items, x.rolled, x.active, x.rolls, x.effort, x.err = t.items, x.rolled[:0], x.active[:0], 0, 0, nil
	if t.Sequence != nil && table.sequence != "" && !x.Seeded {
		defer func(r enchant.Rand) { x.Rand = r }(x.Rand)
		x.Rand = t.Sequence(table.sequence)
	}
	table.roll(x)
	return append(dst, x.rolled...), x.err
}

// Rolls is how often the last roll chose from a pool, nested tables included.
func (x *Context) Rolls() int { return x.rolls }

// Effort is how much the last roll took, and what was asked with the context since, in random numbers that take as long.
func (x *Context) Effort() int { return x.effort }
