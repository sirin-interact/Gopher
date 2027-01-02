package progress

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Happening is something that a player has a part in. A condition about what it leaves out is not met.
type Happening struct {
	Item  item.Stack   // that was used, made, picked up or changed
	Items []item.Stack // the ingredients, the rod that caught the item, or everything the player has

	Entity  *entity.Entity // the other one: victim, attacker, villager, animal, thrower, projectile or parent
	Partner *entity.Entity // the other parent, or the zombie of a cured villager
	Child   *entity.Entity
	Victims []*entity.Entity // also those who stood by a lightning

	Source       *entities.Source // of damage
	Dealt, Taken float32          // before and after a shield and a helmet, but before armor counts
	Blocked      bool             // by a shield
	At           *geom.BlockPos
	State        *registry.State
	Name, From   key.Key    // recipe, loot table or the dimension somebody came to; From is the one it left
	Start        *geom.Vec3 // where a way or a fall began
	Number       *float64   // level, count, signal, bees, kinds, duration, or change of the durability
	Durability   *float64   // what is left
}

// occasion is a happening as conditions see it. This is the player.
type occasion struct {
	loot.Context
	what                   *Happening
	entity, partner, child loot.Entity
	victims                []loot.Entity
	effect                 func(registry.ID) (Effect, bool)
}

// test is what a criterion asks of a happening. items, blocks and names are the only ones it can be about, nil for any.
type test struct {
	meets     func(*occasion) bool
	items     []registry.ID
	blocks    []registry.ID
	names     []key.Key
	inventory *inventoryTest
	enter     func(registry.State) bool // needs only the block being entered
	looks     bool                      // it is a location that looksOnly is true for
}

// An inventoryTest needs neither a description of the player nor the world.
type inventoryTest struct {
	one   bool // only a single item condition looks at the stack that changed
	holds func(item.Stack, []item.Stack) bool
	slots func([]item.Stack) bool
}

func (t *inventoryTest) fits(stack item.Stack, all []item.Stack) bool {
	return (t.holds == nil || t.holds(stack, all)) && (t.slots == nil || t.slots(all))
}

type check = func(*occasion) bool

var never = test{meets: func(*occasion) bool { return false }}

func (x *occasion) whose(field string) loot.Entity {
	switch field {
	case "player":
		return x.This
	case "partner", "zombie":
		return x.partner
	case "child":
		return x.child
	}
	return x.entity
}

func onlyFields(names []string, allowed ...string) bool {
	for _, name := range names {
		if !slices.Contains(allowed, name) {
			return false
		}
	}
	return true
}

// conditions reads what a criterion asks for. A field means the same for every trigger.
func (r *reader) conditions(kind key.Key, n datafile.Node) test {
	var t test
	var checks []check
	names, values := n.Fields()
	if kind == inventoryTrigger && onlyFields(names, "items", "slots") {
		t.inventory = &inventoryTest{}
	}
	if kind == enterTrigger && len(names) == 0 {
		t.enter = func(registry.State) bool { return true }
	}
	for i, name := range names {
		v := values[i]
		var match check
		switch name {
		case "items":
			list := v.List()
			holds := r.holds(list)
			match = func(x *occasion) bool { return holds(x.Tool, x.what.Items) }
			if kind == inventoryTrigger {
				if len(list) == 1 {
					if field := list[0].Field("items"); field.Present() {
						t.items = field.Set(r.items, "minecraft:item")
					}
				}
				if t.inventory != nil {
					t.inventory.holds, t.inventory.one = holds, len(list) == 1
				}
			}
		case "slots":
			slots := r.slots(v)
			match = func(x *occasion) bool { return slots(x.what.Items) }
			if t.inventory != nil {
				t.inventory.slots = slots
			}
		case "block", "blocks", "state":
			blocks := n.Field("block", "blocks")
			if blocks.Present() {
				if name == "state" {
					continue // read together with the block
				}
				t.blocks = blocks.Set(r.items, "minecraft:block")
			}
			fits := r.loot.State(blocks, n.Field("state"))
			match = func(x *occasion) bool { return x.State != nil && fits(*x.State) }
			if kind == enterTrigger && onlyFields(names, "block", "blocks", "state") {
				t.enter = fits
			}
		case "recipe", "recipes", "recipe_id", "loot_table", "loot_tables":
			keys := r.names(name, v)
			t.names = keys
			match = func(x *occasion) bool { return slices.Contains(keys, x.what.Name) }
		default:
			match = r.field(kind, name, v)
		}
		checks = append(checks, match)
	}
	t.meets = func(x *occasion) bool {
		for _, c := range checks {
			if !c(x) {
				return false
			}
		}
		return true
	}
	t.looks = kind == placeTrigger && n.Err() == nil && looksOnly(n)
	if n.Field("parent").Present() || n.Field("partner").Present() {
		either := t.meets
		t.meets = func(x *occasion) bool {
			if either(x) {
				return true
			}
			y := *x
			y.entity, y.partner = x.partner, x.entity
			return either(&y)
		}
	}
	return t
}

// looksOnly reports whether conditions ask for nothing but where a player is, what it stands on and what it wears. They draw no random
// numbers and need nobody else, so several goroutines may test them at once.
func looksOnly(n datafile.Node) bool {
	return onlyOf(n, func(name string, v datafile.Node) bool { return name == "player" && looksAtPlayer(v) })
}

func looksAtPlayer(n datafile.Node) bool {
	kind := n.Field("condition", "type")
	switch {
	case n.IsList():
		return !slices.ContainsFunc(n.List(), func(one datafile.Node) bool { return !looksAtPlayer(one) })
	case !kind.IsText():
		return false
	}
	switch kind.Name() {
	case "minecraft:all_of", "minecraft:any_of":
		return looksAtPlayer(n.Field("terms"))
	case "minecraft:inverted":
		return looksAtPlayer(n.Field("term"))
	case "minecraft:entity_properties":
		who := n.Field("entity")
		return who.IsText() && who.Text() == "this" && onlyOf(n.Field("predicate"), looksAtPart)
	}
	return false
}

func looksAtPart(name string, v datafile.Node) bool {
	switch strings.TrimPrefix(name, "minecraft:") {
	case "location", "stepping_on":
		return onlyOf(v, func(name string, v datafile.Node) bool {
			switch name {
			case "biomes", "structures", "dimension", "position":
				return true
			case "block":
				return onlyOf(v, func(name string, _ datafile.Node) bool { return name == "blocks" || name == "state" })
			}
			return false
		})
	case "equipment":
		return onlyOf(v, func(_ string, v datafile.Node) bool {
			return onlyOf(v, func(name string, _ datafile.Node) bool { return name == "items" })
		})
	}
	return false
}

// onlyOf reports whether all fields of an object, if there is any, are allowed.
func onlyOf(n datafile.Node, allowed func(name string, v datafile.Node) bool) bool {
	if n.Present() && !n.IsObject() {
		return false
	}
	names, values := n.Fields()
	for i, name := range names {
		if !allowed(name, values[i]) {
			return false
		}
	}
	return true
}

func (r *reader) field(kind key.Key, name string, v datafile.Node) check {
	switch name {
	case "bystander": // any of them
		when := r.person(v)
		return func(x *occasion) bool {
			return slices.ContainsFunc(x.victims, func(e loot.Entity) bool { return about(x, e, when) })
		}
	case "player", "entity", "parent", "partner", "child", "projectile", "source", "cause", "lightning", "villager", "zombie":
		when := r.person(v)
		return func(x *occasion) bool { return about(x, x.whose(name), when) }
	case "count": // of those a spear has hit, so many or more
		least := float64(v.IntOr(0))
		return func(x *occasion) bool { return x.what.Number != nil && *x.what.Number >= least }
	case "level", "levels", "signal_strength", "num_bees_inside", "unique_entity_types", "delta", "duration":
		within := loot.Within(v)
		return func(x *occasion) bool { return x.what.Number != nil && within(*x.what.Number) }
	case "durability":
		within := loot.Within(v)
		return func(x *occasion) bool { return x.what.Durability != nil && within(*x.what.Durability) }
	case "location":
		when := r.loot.When(v)
		return func(x *occasion) bool { return x.World != nil && when(&x.Context) }
	case "victims":
		var each []func(loot.Entity, *occasion) bool
		for _, one := range v.List() {
			when := r.person(one)
			each = append(each, func(e loot.Entity, x *occasion) bool { return about(x, e, when) })
		}
		if kind == "minecraft:channeled_lightning" { // one victim may be what several entries want
			return func(x *occasion) bool {
				return !slices.ContainsFunc(each, func(fits func(loot.Entity, *occasion) bool) bool {
					return !slices.ContainsFunc(x.victims, func(e loot.Entity) bool { return fits(e, x) })
				})
			}
		}
		return func(x *occasion) bool { return matched(each, x.victims, x) }
	case "ingredients":
		var each []func(item.Stack, *occasion) bool
		for _, one := range v.List() {
			fits := r.loot.Item(one)
			each = append(each, func(s item.Stack, _ *occasion) bool { return !s.Empty() && fits(s) })
		}
		return func(x *occasion) bool { return matched(each, x.what.Items, x) }
	case "rod":
		fits := r.loot.Item(v)
		return func(x *occasion) bool { return oneFits(x.what.Items, fits) }
	case "item", "fired_from_weapon":
		fits, bare := r.loot.Item(v), kind == "minecraft:player_interacted_with_entity" // where an empty hand can fit, too
		return func(x *occasion) bool { return (bare || !x.Tool.Empty()) && fits(x.Tool) }
	case "potion":
		fits := r.loot.Potion(v)
		return func(x *occasion) bool { return fits(x.Tool) }
	case "to":
		names := r.names(name, v)
		return func(x *occasion) bool { return slices.Contains(names, x.what.Name) }
	case "from":
		from := v.Key()
		return func(x *occasion) bool { return x.what.From == from }
	case "killing_blow":
		hurts := r.loot.Hurts(v)
		return func(x *occasion) bool { return x.Damage && hurts(&x.Context) }
	case "damage":
		return r.damage(v)
	case "distance":
		if kind == "minecraft:used_ender_eye" { // how far away the stronghold is, as one number
			return r.field(kind, "level", v)
		}
		within := loot.Distance(v)
		return func(x *occasion) bool {
			e, ok := x.This.(loot.Placed)
			if !ok || x.what.Start == nil {
				return false
			}
			_, at, _ := e.Place()
			return within(*x.what.Start, at)
		}
	case "start_position":
		fits := r.loot.Place(v)
		return func(x *occasion) bool { return x.what.Start != nil && x.World != nil && fits(x.World, *x.what.Start) }
	case "effects":
		return r.effects(v)
	}
	v.Ignore()
	return func(*occasion) bool { return true }
}

// names reads the name of something or several of them. Loot tables may also be a tag.
func (r *reader) names(field string, n datafile.Node) (list []key.Key) {
	if !strings.HasPrefix(field, "loot_table") {
		return keys(n)
	}
	for _, x := range r.loot.Several(n) {
		if name, ok := x.(key.Key); ok {
			list = append(list, name)
		}
	}
	return list
}

// person reads conditions about one entity, the name of a file with one, or a predicate alone.
func (r *reader) person(n datafile.Node) func(*loot.Context) bool {
	word := "condition"
	if r.items.Data.Version.Protocol >= conditionsHaveTypes {
		word = "type"
	}
	if n.IsList() || n.IsText() || n.Field(word).Present() {
		return r.loot.When(n)
	}
	fits := r.loot.Entity(n)
	return func(x *loot.Context) bool { return fits(x.This) }
}

// Since this protocol a condition names its kind in "type" and the predicate of an entity has only full names.
const conditionsHaveTypes = 777

// about looks at the occasion with e in the middle. Places are those around the player then, not around a block it used.
func about(x *occasion, e loot.Entity, when func(*loot.Context) bool) bool {
	if e == nil {
		return false
	}
	this, at := x.This, x.At
	if p, ok := this.(loot.Placed); ok {
		_, feet, _ := p.Place()
		x.At, x.Exact, x.IsExact = command.BlockAt(feet), feet, true
	}
	x.This = e
	ok := when(&x.Context)
	x.This, x.At, x.IsExact = this, at, false
	return ok
}

// matched reports whether every test can have a value of its own.
func matched[T any](tests []func(T, *occasion) bool, have []T, x *occasion) bool {
	if len(tests) > len(have) {
		return false
	}
	owner, seen := make([]int, len(have)), make([]bool, len(have)) // the test that has a value, counted from 1
	var place func(test int) bool
	place = func(test int) bool {
		for i, v := range have {
			if seen[i] || !tests[test-1](v, x) {
				continue
			}
			seen[i] = true
			if owner[i] == 0 || place(owner[i]) {
				owner[i] = test
				return true
			}
		}
		return false
	}
	for i := range tests {
		clear(seen)
		if !place(i + 1) {
			return false
		}
	}
	return true
}

// holds compares one condition with the stack that changed, and several of them with everything the player has.
func (r *reader) holds(list []datafile.Node) func(item.Stack, []item.Stack) bool {
	var each []func(item.Stack) bool
	for _, one := range list {
		each = append(each, r.loot.Item(one))
	}
	if len(each) == 1 {
		return func(stack item.Stack, _ []item.Stack) bool { return !stack.Empty() && each[0](stack) }
	}
	return func(_ item.Stack, all []item.Stack) bool {
		for _, fits := range each {
			if !oneFits(all, fits) {
				return false
			}
		}
		return true
	}
}

func oneFits(list []item.Stack, fits func(item.Stack) bool) bool {
	return slices.ContainsFunc(list, func(s item.Stack) bool { return !s.Empty() && fits(s) })
}

func (r *reader) slots(n datafile.Node) func([]item.Stack) bool {
	within := loot.Ranges(n, "occupied", "full", "empty")
	return func(all []item.Stack) bool {
		var used, stuffed, free float64
		for _, s := range all {
			if s.Empty() {
				free++
				continue
			}
			if used++; s.Count >= r.items.StackSize(s) {
				stuffed++
			}
		}
		return len(all) > 0 && within[0](used) && within[1](stuffed) && within[2](free)
	}
}

func (r *reader) damage(n datafile.Node) check {
	var checks []check
	names, values := n.Fields()
	for i, name := range names {
		switch v := values[i]; name {
		case "type":
			hurts := r.loot.Hurts(v)
			checks = append(checks, func(x *occasion) bool { return hurts(&x.Context) })
		case "source_entity":
			fits := r.loot.Entity(v)
			checks = append(checks, func(x *occasion) bool { return x.Attacker != nil && fits(x.Attacker) })
		case "blocked":
			want := v.BoolOr(true)
			checks = append(checks, func(x *occasion) bool { return x.what.Blocked == want })
		case "dealt", "taken":
			within := loot.Within(v)
			checks = append(checks, func(x *occasion) bool {
				amount := x.what.Dealt
				if name == "taken" {
					amount = x.what.Taken
				}
				return within(float64(amount))
			})
		default:
			v.Ignore()
		}
	}
	return func(x *occasion) bool {
		return x.Damage && !slices.ContainsFunc(checks, func(c check) bool { return !c(x) })
	}
}

func (r *reader) effects(n datafile.Node) check {
	type wanted struct {
		id   registry.ID
		fits func(Effect) bool
	}
	var list []wanted
	names, values := n.Fields()
	for i, name := range names {
		w := wanted{r.items.ID("minecraft:mob_effect", key.Key(item.Canonical(name))), effectTest(values[i])}
		if w.id == registry.None {
			values[i].Failf("unknown effect")
		}
		list = append(list, w)
	}
	return func(x *occasion) bool {
		for _, w := range list {
			if x.effect == nil {
				return false
			}
			if e, ok := x.effect(w.id); !ok || !w.fits(e) {
				return false
			}
		}
		return true
	}
}

func effectTest(n datafile.Node) func(Effect) bool {
	var checks []func(Effect) bool
	names, values := n.Fields()
	for i, name := range names {
		switch v := values[i]; name {
		case "amplifier":
			within := loot.Within(v)
			checks = append(checks, func(e Effect) bool { return within(float64(e.Amplifier)) })
		case "duration":
			within := loot.Within(v)
			checks = append(checks, func(e Effect) bool { return within(float64(e.Ticks)) })
		case "ambient":
			want := v.BoolOr(true)
			checks = append(checks, func(e Effect) bool { return e.Ambient == want })
		case "visible":
			want := v.BoolOr(true)
			checks = append(checks, func(e Effect) bool { return e.Visible == want })
		default:
			v.Ignore()
		}
	}
	return func(e Effect) bool {
		return !slices.ContainsFunc(checks, func(fits func(Effect) bool) bool { return !fits(e) })
	}
}
