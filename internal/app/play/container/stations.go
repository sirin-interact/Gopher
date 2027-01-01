package container

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	grindBonus     = 5 // percent of the full durability
	maxBannerSteps = 6
	nonePicked     = -1
	untouched      = 0 // what the client gets in place of a choice until something changes what it can choose from

	itemRegistry    = "minecraft:item"
	patternRegistry = "minecraft:banner_pattern"
)

// station adds inputs and the output that is made from them. tells is set where a listener may change that.
func (w *Window) station(s *Screen, tells bool, work func(in *inventory.Inventory) item.Stack, use func(in *inventory.Inventory), inputs ...inventory.Slot) *computed {
	c := &computed{}
	c.in = w.addLoose(inputs...)
	c.work = func() item.Stack { return work(c.in) }
	if tells {
		c.told = func(made *item.Stack) {
			if s.listener != nil && !blank(c.in) {
				s.listener.Making(w, made, false)
			}
		}
	}
	c.use = func() {
		use(c.in)
		w.used()
	}
	w.add(inventory.Slot{Output: c})
	return c
}

// again makes the output be worked out anew although the inputs are the same.
func (w *Window) again(c *computed) {
	c.valid = false
	w.seen.pending = true
}

// Grindstone returns the window of a grindstone.
func (s *Screen) Grindstone(st Station) *Window {
	w := newWindow(s, "grindstone", st)
	c, table := s.book.Items, s.book.Enchantments
	grindable := inventory.Slot{Accept: func(x item.Stack) bool { return c.Damageable(x) || len(table.On(x)) > 0 }}
	w.station(s, true, func(in *inventory.Inventory) item.Stack {
		return s.grind(in.Get(0), in.Get(1))
	}, func(in *inventory.Inventory) {
		worth := table.Worth(in.Get(0)) + table.Worth(in.Get(1))
		in.Clear()
		if half := (worth + 1) / 2; half > 0 {
			s.player.Reward(half + int32(s.player.Rand().IntN(int(half))))
		}
	}, grindable, grindable)
	w.addPlayer()
	w.Route = func(at int, _ item.Stack) []inventory.Range {
		if at <= 2 {
			return w.toPlayer(at == 2)
		}
		if !w.Slots[0].Get().Empty() && !w.Slots[1].Get().Empty() {
			return w.to(w.otherRow(at))
		}
		return w.to(inventory.Range{Last: 2})
	}
	return w
}

func (s *Screen) grind(a, b item.Stack) item.Stack {
	c, table := s.book.Items, s.book.Enchantments
	if a.Empty() {
		a, b = b, a
	}
	switch {
	case a.Empty() || a.Count > 1 || b.Count > 1 || !b.Empty() && a.Item != b.Item:
		return item.Stack{}
	case b.Empty():
		if len(table.On(a)) == 0 {
			return item.Stack{}
		}
		return table.Strip(a)
	case !c.Damageable(a):
		if c.StackSize(a) < 2 || !item.Same(a, b) {
			return item.Stack{}
		}
		return table.Strip(a.WithCount(2))
	}
	full := max(c.MaxDamage(a), c.MaxDamage(b))
	health := c.MaxDamage(a) - c.Damage(a) + c.MaxDamage(b) - c.Damage(b) + full*grindBonus/100
	levels := table.On(a)
	for _, l := range table.On(b) {
		if !slices.ContainsFunc(levels, func(x enchant.Level) bool { return x.ID == l.ID }) {
			levels = append(levels, l)
		}
	}
	out := c.WithDamage(c.With(a, c.Types.MaxDamage, full), full-health)
	return table.Strip(table.With(out, levels))
}

// SmithingTable returns the window of a smithing table.
func (s *Screen) SmithingTable(st Station) *Window {
	const result = 3
	w := newWindow(s, "smithing", st)
	var inputs [result]inventory.Slot
	for i := range inputs {
		inputs[i].Accept = func(x item.Stack) bool { return s.book.FitsSmithing(i, x) }
	}
	var by *recipe.Smithing
	made := w.station(s, true, func(in *inventory.Inventory) (out item.Stack) {
		out, by = s.book.Forge(in.Get(0), in.Get(1), in.Get(2))
		return out
	}, func(in *inventory.Inventory) {
		forged, used := by, make([]item.Stack, result)
		for i := range result {
			used[i] = in.Take(i, 1)
		}
		if forged != nil { // otherwise only a listener has made something of it
			s.crafted(forged.Name, used)
		}
	}, inputs[:]...)
	made.count = s.countMade
	w.addPlayer()
	w.Route = func(at int, x item.Stack) []inventory.Range {
		if at <= result {
			return w.toPlayer(at == result)
		}
		for i := range inputs {
			if inputs[i].Accept(x) && made.in.Get(i).Empty() {
				return w.to(inventory.Range{Last: result})
			}
		}
		return w.to(w.otherRow(at))
	}
	w.props = func(p *properties) {
		full := !made.in.Get(0).Empty() && !made.in.Get(1).Empty() && !made.in.Get(2).Empty()
		if full && made.Offer().Empty() {
			p.add(1)
		} else {
			p.add(0)
		}
	}
	return w
}

// Stonecutter returns the window of a stonecutter.
func (s *Screen) Stonecutter(st Station) *Window {
	w := newWindow(s, "stonecutter", st)
	var choices []*recipe.Cutting
	kind, picked, touched := registry.None, nonePicked, false
	made := w.station(s, false, func(in *inventory.Inventory) item.Stack {
		x := in.Get(0)
		now := x.Item
		if x.Empty() {
			now = registry.None
		}
		if now != kind {
			kind, picked, touched, choices = now, nonePicked, true, s.book.Cut(choices[:0], x)
		}
		if picked == nonePicked {
			return item.Stack{}
		}
		if !choices[picked].Fits(x) {
			return item.Stack{}
		}
		return choices[picked].Result
	}, func(in *inventory.Inventory) {
		used := in.Take(0, 1)
		if picked != nonePicked { // otherwise only a plugin has made something of it
			s.crafted(choices[picked].Name, []item.Stack{used})
		}
	}, inventory.Slot{})
	made.count = s.countMade
	w.addPlayer()
	w.Route = func(at int, x item.Stack) []inventory.Range {
		switch {
		case at <= 1:
			return w.toPlayer(at == 1)
		case s.book.Cuttable(x):
			return w.to(slotAt(0))
		}
		return w.to(w.otherRow(at))
	}
	named := func(name key.Key) int {
		return slices.IndexFunc(choices, func(c *recipe.Cutting) bool { return c.Name == name })
	}
	w.button = func(n int32) {
		made.Offer()
		if n < 0 || int(n) >= len(choices) {
			return
		}
		if n, ok := s.chosen(w, choices[n].Name, int(n), named); ok {
			picked = n
			w.again(made)
		}
	}
	w.choiceIs(&picked, &touched)
	w.choices = func() (list []key.Key) {
		made.Offer()
		for _, c := range choices {
			list = append(list, c.Name)
		}
		return list
	}
	return w
}

// choiceIs makes a choice the number of a window.
func (w *Window) choiceIs(picked *int, touched *bool) {
	w.numbers = func() []int32 { return []int32{int32(*picked)} }
	w.props = func(p *properties) {
		if *touched {
			p.add(int16(*picked))
		} else {
			p.add(untouched)
		}
	}
}

// chosen asks the listener about a choice in a window and returns the one that counts. find looks for what the window offers by then.
func (s *Screen) chosen(w *Window, name key.Key, n int, find func(key.Key) int) (int, bool) {
	if s.listener == nil {
		return n, true
	}
	ok := s.listener.Choosing(w, &name)
	if n = find(name); !ok || n < 0 || s.Window() != w {
		s.Resend()
		return n, false
	}
	return n, true
}

// loom keeps the patterns a player can choose from.
type loom struct {
	items    *item.Catalog
	patterns []registry.ID
	picked   int
	touched  bool // something has been put in
}

// Loom returns the window of a loom.
func (s *Screen) Loom(st Station) *Window {
	const banner, dye, pattern, result = 0, 1, 2, 3
	w := newWindow(s, "loom", st)
	c := s.book.Items
	l := &loom{items: c, picked: nonePicked}
	inputs := [result]inventory.Slot{
		banner:  {Accept: func(x item.Stack) bool { return c.Tagged(itemRegistry, "minecraft:banners", x.Item) }},
		dye:     {Accept: func(x item.Stack) bool { return c.Color(x) != "" && listed(c, "minecraft:loom_dyes", x) }},
		pattern: {Accept: func(x item.Stack) bool { return l.provides(x) != nil && listed(c, "minecraft:loom_patterns", x) }},
	}
	made := w.station(s, false, func(in *inventory.Inventory) item.Stack {
		return l.weave(in.Get(banner), in.Get(dye), in.Get(pattern))
	}, func(in *inventory.Inventory) {
		in.Take(banner, 1)
		in.Take(dye, 1)
	}, inputs[:]...)
	w.addPlayer()
	w.Route = func(at int, x item.Stack) []inventory.Range {
		if at <= result {
			return w.toPlayer(at == result)
		}
		for i := range inputs {
			if inputs[i].Accept(x) {
				return w.to(slotAt(i))
			}
		}
		return w.to(w.otherRow(at))
	}
	named := func(name key.Key) int { return slices.Index(l.patterns, c.ID(patternRegistry, name)) }
	w.button = func(n int32) {
		made.Offer()
		if n < 0 || int(n) >= len(l.patterns) {
			return
		}
		if n, ok := s.chosen(w, c.Name(patternRegistry, l.patterns[n]), int(n), named); ok {
			l.picked = n
			w.again(made)
		}
	}
	w.choiceIs(&l.picked, &l.touched)
	w.choices = func() (list []key.Key) {
		made.Offer()
		for _, id := range l.patterns {
			list = append(list, c.Name(patternRegistry, id))
		}
		return list
	}
	return w
}

// listed checks a tag that older versions lack.
func listed(c *item.Catalog, tag key.Key, x item.Stack) bool {
	_, known := c.Data.TagsOf(itemRegistry)[tag]
	return !known || c.Tagged(itemRegistry, tag, x.Item)
}

func (l *loom) provides(x item.Stack) []registry.ID {
	v, ok := l.items.Get(x, l.items.Types.ProvidesBannerPatterns)
	if !ok {
		return nil
	}
	ids, err := l.items.Set(patternRegistry, v)
	if err != nil {
		return nil
	}
	return ids
}

func (l *loom) weave(banner, dye, pattern item.Stack) item.Stack {
	before, had := registry.None, l.picked != nonePicked
	if had {
		before = l.patterns[l.picked]
	}
	l.patterns, l.picked = nil, nonePicked
	l.touched = l.touched || !banner.Empty() || !dye.Empty() || !pattern.Empty()
	if banner.Empty() || dye.Empty() {
		return item.Stack{}
	}
	if pattern.Empty() {
		l.patterns = l.items.Data.TagsOf(patternRegistry)["minecraft:no_item_required"]
	} else {
		l.patterns = l.provides(pattern)
	}
	if len(l.patterns) == 1 {
		l.picked = 0
	} else if had {
		l.picked = slices.Index(l.patterns, before)
	}
	v, patterned := l.items.Get(banner, l.items.Types.BannerPatterns)
	layers, readable := v.(*nbt.List)
	if patterned && !readable || layers.Len() > 0 && layers.Kind != nbt.CompoundKind || layers.Len() >= maxBannerSteps {
		l.picked = nonePicked
	}
	if l.picked == nonePicked {
		return item.Stack{}
	}
	next := &nbt.List{}
	if readable {
		next.Items, next.Kind = slices.Clone(layers.Items), layers.Kind
	}
	next.Append(nbt.NewCompound().Put("pattern", string(l.items.Name(patternRegistry, l.patterns[l.picked]))).Put("color", l.items.Color(dye)))
	return l.items.With(banner.WithCount(1), l.items.Types.BannerPatterns, next)
}

// Beacon is what a beacon does and could do.
type Beacon struct {
	Levels             int32
	Primary, Secondary registry.ID // None without an effect
}

// beaconEffects lists what each level of the pyramid adds. The last one is only a second effect.
var beaconEffects = [...][]key.Key{
	{"minecraft:speed", "minecraft:haste"},
	{"minecraft:resistance", "minecraft:jump_boost"},
	{"minecraft:strength"},
	{"minecraft:regeneration"},
}

// allows reports whether the pyramid is large enough for a choice of effects.
func (b *Beacon) allows(c *item.Catalog, primary, secondary registry.ID) bool {
	level := func(effect registry.ID) int32 {
		for i, names := range beaconEffects {
			if slices.Contains(names, c.Name("minecraft:mob_effect", effect)) {
				return int32(i) + 1
			}
		}
		return math.MaxInt32
	}
	most := int32(len(beaconEffects))
	if primary != registry.None && (level(primary) > b.Levels || level(primary) == most) {
		return false
	}
	return secondary == registry.None || b.Levels >= most && (secondary == primary || level(secondary) == most)
}

// Beacon returns the window of a beacon. Station.Used is called when its effects changed.
func (s *Screen) Beacon(st Station, b *Beacon) *Window {
	w := newWindow(s, "beacon", st)
	c := s.book.Items
	pays := func(x item.Stack) bool { return c.Tagged(itemRegistry, "minecraft:beacon_payment_items", x.Item) }
	payment := w.addLoose(inventory.Slot{Max: 1, Accept: pays})
	w.addPlayer()
	w.Route = func(at int, x item.Stack) []inventory.Range {
		switch {
		case at == 0:
			return w.toPlayer(true)
		case x.Count == 1 && pays(x) && payment.Get(0).Empty():
			return w.to(slotAt(0))
		}
		return w.to(w.otherRow(at))
	}
	w.effects = func(primary, secondary registry.ID) {
		if payment.Get(0).Empty() || !b.allows(c, primary, secondary) {
			return
		}
		pays := true
		if s.listener != nil && (!s.listener.Tuning(w, &primary, &secondary, &pays) || s.Window() != w || !b.allows(c, primary, secondary)) {
			s.Resend()
			return
		}
		if pays {
			payment.Take(0, 1)
		}
		b.Primary, b.Secondary = primary, secondary
		w.used()
	}
	w.props = func(p *properties) { p.add(int16(b.Levels), int16(b.Primary+1), int16(b.Secondary+1)) }
	w.numbers = func() []int32 { return []int32{b.Levels, int32(b.Primary), int32(b.Secondary)} }
	w.tune = func(what int, v int32) bool {
		switch what {
		case 1:
			b.Primary = registry.ID(max(v, -1))
		case 2:
			b.Secondary = registry.ID(max(v, -1))
		default:
			return false
		}
		w.used()
		return true
	}
	return w
}
