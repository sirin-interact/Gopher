package progress

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// advancement is one file of the data, in the form clients get it.
type advancement struct {
	out.Advancement
	announced bool // in the chat

	parent     *advancement
	children   []*advancement
	index, end int    // of itself and behind its last descendant, in tree.all
	slot       int    // in what is kept by advancement, unlike index it never changes
	first      int    // of its criteria, in tree.criteria
	added      bool   // by a plugin
	removed    bool   // by a plugin, so that it is not saved any more
	doc        []byte // of one that a plugin added
	criteria   []criterion
	needs      [][]int // one criterion of each group, counted from first
	reward     reward
	strange    []error // fields that nobody knows
}

type criterion struct {
	name    string
	of      *advancement
	trigger *trigger
	order   uint64  // registration order, even when a plugin reuses a criterion number
	kind    key.Key // of the trigger
	test    test
}

type reward struct {
	experience int32
	recipes    []key.Key
	loot       []any // each the key.Key of a table or a *loot.Table
	function   key.Key
}

// trigger lists the criteria that one kind of event can meet.
type trigger struct {
	index   int     // in state.open
	any     []int32 // those that no list below has
	byBlock map[registry.ID][]int32
	byItem  map[registry.ID][]int32
	byName  map[key.Key][]int32
}

// steady are the triggers that every look at a player asks about, nil when nothing wants to hear of them.
type steady struct{ tick, place, enter, lift *trigger }

func (s *steady) learn(kind key.Key, g *trigger) {
	switch kind {
	case tickTrigger:
		s.tick = g
	case placeTrigger:
		s.place = g
	case enterTrigger:
		s.enter = g
	case liftTrigger:
		s.lift = g
	}
}

type tree struct {
	all      []*advancement // every one before its descendants, so that a subtree is one run
	byName   map[key.Key]*advancement
	criteria []*criterion // their numbers never change
	triggers map[key.Key]*trigger
	steady   steady
	open     []int // by trigger, the criteria of somebody who has met none
	slots    int
	indexed  uint64

	removed []*advancement // in the order in which plugins removed them
	gone    []*advancement // forgotten ones, whose slot and numbers somebody may still use
	free    []*advancement // the same when nobody does
}

type reader struct {
	items *item.Catalog
	loot  *loot.Tables
}

// tree reads all files. Those with mistakes are left out, and the error names them.
func (r *reader) tree(disabled []string) (*tree, error) {
	t, problems := &tree{byName: map[key.Key]*advancement{}, triggers: map[key.Key]*trigger{}}, []error(nil)
	for _, path := range r.items.Data.List("data/") {
		name, ok := registry.NameOf(path, "advancement", ".json")
		if !ok || isDisabled(disabled, name) {
			continue
		}
		if !proper(string(name)) {
			problems = append(problems, fmt.Errorf("%s: clients cannot read this name", path))
			continue
		}
		doc, _ := r.items.Data.File(path)
		a, err := r.read(name, doc)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", path, err))
		}
		if a != nil {
			if len(a.strange) > 0 {
				problems = append(problems, fmt.Errorf("%s: %w", path, errors.Join(a.strange...)))
			}
			t.byName[name] = a
		}
	}
	problems = append(problems, t.link(disabled)...)
	for _, a := range t.all {
		if a.parent == nil {
			place(a)
		}
	}
	return t, errors.Join(problems...)
}

const longestName = math.MaxInt16

var formOfNames = regexp.MustCompile(`^[a-z0-9_.-]+:[a-z0-9_./-]+$`)

// proper reports whether clients can read a name. One that they cannot would keep all advancements from being sent.
func proper(name string) bool { return len(name) <= longestName && formOfNames.MatchString(name) }

func properKey(n datafile.Node) key.Key {
	k := n.Key()
	if !proper(string(k)) {
		n.Failf("%.80q is not a name", k)
	}
	return k
}

func isDisabled(list []string, name key.Key) bool {
	namespace, _, _ := strings.Cut(string(name), ":")
	return slices.ContainsFunc(list, func(d string) bool { return d == "*" || d == string(name) || d == namespace+":*" })
}

// read returns an advancement together with an error when some of its criteria can never be met.
func (r *reader) read(name key.Key, doc []byte) (*advancement, error) {
	n, err := datafile.Parse(doc)
	if err != nil {
		return nil, err
	}
	a := &advancement{Advancement: out.Advancement{Name: name, Telemetry: n.Field("sends_telemetry_event").BoolOr(false)}}
	if p := n.Field("parent"); p.Present() {
		a.Parent = properKey(p)
	}
	if d := n.Field("display"); d.Present() {
		a.display(d, r.items)
	}
	all := n.Field("criteria")
	names, _ := all.Fields()
	if len(names) == 0 {
		n.Failf("no criteria")
	}
	for _, c := range names {
		if len(c) > longestName {
			all.Failf("the name %.80q is too long", c)
		}
		a.criteria = append(a.criteria, criterion{name: c, of: a, test: never})
	}
	a.require(n.Field("requirements"))
	w := n.Field("rewards")
	a.reward.experience = w.Field("experience").IntOr(0)
	a.reward.recipes, a.reward.loot = keys(w.Field("recipes")), r.loot.Several(w.Field("loot"))
	if f := w.Field("function"); f.Present() {
		a.reward.function = properKey(f)
	}
	if n.Err() != nil {
		return nil, n.Err()
	}
	return a, r.criteria(a, all)
}

// criteria reads each one by itself, so that a mistake in one does not spoil the others.
func (r *reader) criteria(a *advancement, all datafile.Node) error {
	var problems []error
	for i := range a.criteria {
		c := &a.criteria[i]
		f := all.Field(c.name).Apart()
		kind := properKey(f.Field("trigger"))
		if known := r.items.Data.Reg["minecraft:trigger_type"]; known != nil {
			if _, ok := known.ByKey[kind]; !ok {
				f.Field("trigger").Failf("unknown trigger")
			}
		}
		t := r.conditions(kind, f.Field("conditions"))
		if err := f.Err(); err != nil {
			problems = append(problems, fmt.Errorf("criterion %s: %w", c.name, err))
			continue
		}
		for _, field := range f.Ignored() {
			a.strange = append(a.strange, fmt.Errorf("criterion %s: %s is unknown, and the rest still counts", c.name, field))
		}
		c.kind, c.test = kind, t
	}
	return errors.Join(problems...)
}

func (a *advancement) display(d datafile.Node, c *item.Catalog) {
	a.Display = &out.AdvancementDisplay{
		Title: words(d.Field("title"), c), Description: words(d.Field("description"), c),
		Icon: d.Field("icon").Stack(c), Toast: d.Field("show_toast").BoolOr(true), Hidden: d.Field("hidden").BoolOr(false),
	}
	if c.Clean(a.Display.Icon).Empty() {
		d.Field("icon").Failf("want an item")
	}
	a.announced = d.Field("announce_to_chat").BoolOr(true)
	if b := d.Field("background"); b.Present() {
		a.Display.Background = properKey(b)
	}
	if f := d.Field("frame"); f.Present() {
		at := slices.Index(frames[:], f.Text())
		if at < 0 {
			f.Failf("unknown frame")
		}
		a.Display.Frame = uint8(max(at, 0))
	}
}

func keys(n datafile.Node) (list []key.Key) {
	for _, x := range n.List() {
		list = append(list, properKey(x))
	}
	return list
}

// require reads the groups. Without any, every criterion is needed.
func (a *advancement) require(n datafile.Node) {
	if n.Present() {
		for _, g := range n.List() {
			group := []string{}
			for _, x := range g.List() {
				group = append(group, x.Text())
			}
			a.Requirements = append(a.Requirements, group)
		}
	} else {
		for _, c := range a.criteria {
			a.Requirements = append(a.Requirements, []string{c.name})
		}
	}
	used := make([]bool, len(a.criteria))
	for _, g := range a.Requirements {
		var at []int
		for _, name := range g {
			i, ok := a.find(name)
			if !ok {
				n.Failf("there is no criterion %s", name)
				continue
			}
			used[i], at = true, append(at, i)
		}
		a.needs = append(a.needs, at)
	}
	if i := slices.Index(used, false); i >= 0 {
		n.Failf("criterion %s is not required", a.criteria[i].name)
	}
}

// find returns the place of a criterion. They are sorted by name.
func (a *advancement) find(name string) (int, bool) {
	return slices.BinarySearchFunc(a.criteria, name, func(c criterion, name string) int { return strings.Compare(c.name, name) })
}

// link joins the files to trees, leaves out what does not hang on a root, and numbers the rest.
func (t *tree) link(disabled []string) (problems []error) {
	names := make([]key.Key, 0, len(t.byName))
	for name := range t.byName {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if a := t.byName[name]; t.byName[a.Parent] != nil {
			a.parent = t.byName[a.Parent]
			a.parent.children = append(a.parent.children, a)
		}
	}
	for _, name := range names {
		if a := t.byName[name]; a.Parent == "" {
			t.add(a)
		}
	}
	for _, name := range names {
		a := t.byName[name]
		if a.end > 0 {
			continue
		}
		top, steps := a, 0
		for ; top.parent != nil && steps <= len(names); steps++ {
			top = top.parent
		}
		if top.parent != nil {
			problems = append(problems, fmt.Errorf("advancement %s: its parents lead in a circle", name))
		} else if !isDisabled(disabled, top.Parent) {
			problems = append(problems, fmt.Errorf("advancement %s: %s above it is missing", name, top.Parent))
		}
	}
	maps.DeleteFunc(t.byName, func(_ key.Key, a *advancement) bool { return a.end == 0 })
	return problems
}

func (t *tree) add(a *advancement) {
	t.number(a)
	a.index = len(t.all)
	t.all = append(t.all, a)
	for _, x := range a.children {
		t.add(x)
	}
	a.end = len(t.all)
}

// number gives an advancement its slot and its criteria their numbers, those of a forgotten one if there is any like it.
func (t *tree) number(a *advancement) {
	if i := slices.IndexFunc(t.free, func(f *advancement) bool { return len(f.criteria) == len(a.criteria) }); i >= 0 {
		a.slot, a.first = t.free[i].slot, t.free[i].first
		t.free = slices.Delete(t.free, i, i+1)
	} else {
		a.slot, a.first = t.slots, len(t.criteria)
		t.slots++
		t.criteria = append(t.criteria, make([]*criterion, len(a.criteria))...)
	}
	for i := range a.criteria {
		t.criteria[a.first+i] = &a.criteria[i]
		t.index(&a.criteria[i], int32(a.first+i))
	}
}

func (t *tree) index(c *criterion, at int32) {
	if c.kind == "" {
		return
	}
	g := t.triggers[c.kind]
	if g == nil {
		g = &trigger{index: len(t.triggers), byItem: map[registry.ID][]int32{}, byName: map[key.Key][]int32{}}
		t.triggers[c.kind] = g
		t.steady.learn(c.kind, g)
		t.open = append(t.open, 0)
	}
	t.indexed++
	c.trigger, c.order = g, t.indexed
	t.open[g.index]++
	switch {
	case c.test.items != nil:
		for _, id := range c.test.items {
			g.byItem[id] = append(g.byItem[id], at)
		}
	case c.test.names != nil:
		for _, name := range c.test.names {
			g.byName[name] = append(g.byName[name], at)
		}
	case c.test.blocks != nil:
		if g.byBlock == nil {
			g.byBlock = map[registry.ID][]int32{}
		}
		for _, id := range c.test.blocks {
			g.byBlock[id] = append(g.byBlock[id], at)
		}
	default:
		g.any = append(g.any, at)
	}
}
