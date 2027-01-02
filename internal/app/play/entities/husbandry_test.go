package entities

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// farmhand is a listener that does something the first time that it hears of a certain thing.
type farmhand struct {
	Quiet
	at    string
	does  func()
	heard []string
	drops []item.Stack // what shears take, nil for the usual
}

func (x *farmhand) hears(what string) bool {
	x.heard = append(x.heard, what)
	if does := x.does; does != nil && what == x.at {
		x.does = nil
		does()
	}
	return true
}

func (x *farmhand) Dresses() bool                                               { return true }
func (x *farmhand) Dressed(*entity.Entity, []uint8, []item.Stack, []item.Stack) { x.hears("dressed") }
func (x *farmhand) Going(*entity.Entity, *tick.Level, Exit)                     { x.hears("going") }
func (x *farmhand) Entered(*entity.Entity, *tick.Level)                         { x.hears("entered") }
func (x *farmhand) Shedding(_, _ *entity.Entity) bool                           { return x.hears("shedding") }
func (x *farmhand) Appearing(*entity.Entity, item.Stack) bool                   { return x.hears("appearing") }
func (x *farmhand) Sitting(*entity.Entity, bool) bool                           { return x.hears("sitting") }
func (x *farmhand) Picking(_, _ *entity.Entity, _ int32) bool                   { return x.hears("picking") }
func (x *farmhand) Dyeing(*entity.Entity, *Player, *uint8) bool                 { return x.hears("dyeing") }
func (x *farmhand) Courting(*entity.Entity, *Player, *int32) bool               { return x.hears("courting") }
func (x *farmhand) Naming(*Player, *Naming) bool                                { return x.hears("naming") }
func (x *farmhand) Rooting(*Player, *entity.Entity, item.Stack, bool, bool) bool {
	return x.hears("rooting")
}
func (x *farmhand) Tying(_, _ *entity.Entity, _ *Player, _ bool) bool { return x.hears("tying") }
func (x *farmhand) Untying(*entity.Entity, *Player, Untying, bool, *bool) bool {
	return x.hears("untying")
}
func (x *farmhand) Spawning(*entity.Entity, *tick.Level, Reason) bool { return x.hears("spawning") }
func (x *farmhand) Transforming(*entity.Entity, []*entity.Entity, string) bool {
	return x.hears("transforming")
}
func (x *farmhand) Wearing(_ *Player, _ item.Stack, _ uint8, _, points int32) int32 {
	x.hears("wearing")
	return points
}
func (x *farmhand) Fertilizing(_, _, _ *entity.Entity, _ item.Stack, _ *int32) bool {
	return x.hears("fertilizing")
}
func (x *farmhand) Breeding(_, _, _, _ *entity.Entity, _ item.Stack, _ *int32) bool {
	return x.hears("breeding")
}
func (x *farmhand) Touching(*Player, *entity.Entity, Touch) bool { return x.hears("touching") }

func (x *farmhand) Shearing(_ *entity.Entity, by *Shears) bool {
	x.hears("shearing")
	if x.drops != nil {
		by.Drops = x.drops
	}
	return true
}

var farmhandHears = []string{"", "dressed", "going", "entered", "shedding", "appearing", "sitting", "picking", "dyeing", "courting", "naming", "rooting", "tying", "untying", "spawning", "transforming",
	"wearing", "fertilizing", "breeding", "touching", "shearing"}

// barn is an animal and a player in the middle of a chore.
type barn struct {
	*lab
	x      *farmhand
	p      *Player
	e      *entity.Entity
	other  *entity.Entity
	nether *tick.Level
	lost   map[registry.ID]int32 // with what a plugin took away
	deed   string
}

// now returns the animal as it is now, or nil.
func (b *barn) now(e *entity.Entity) (*entity.Entity, *Mob) {
	for _, r := range b.rooms {
		if o := r.ents.ByUUID(e.UUID); o != nil && !LivingOf(o).Dead() {
			return o, o.Logic.(*Mob)
		}
	}
	return nil, nil
}

// all counts the items of a kind that are anywhere.
func (b *barn) all(name string) (n int32) {
	n = b.lost[b.data.ID(itemTypes, key.MC(name))] + b.carried(b.p, name)
	for _, r := range b.rooms {
		for e := range r.ents.All() {
			switch x := e.Logic.(type) {
			case *Item:
				if b.isItem(x.Stack, key.MC(name)) {
					n += x.Stack.Count
				}
			case *Mob:
				n += b.worn(x, name)
			}
		}
	}
	return n
}

// leads counts those that hold somebody, too.
func (b *barn) leads() int32 {
	n := b.all("lead")
	for _, r := range b.rooms {
		for e := range r.ents.All() {
			if r.leadOf(e) != nil { // also one that waits for its holder in another level
				n++
			}
		}
	}
	return n
}

// newcomers returns those of the kind of the animal who were not there before.
func (b *barn) newcomers() (list []*entity.Entity) {
	for _, r := range b.rooms {
		for e := range r.ents.All() {
			if e.Type == b.e.Type && e.UUID != b.e.UUID && (b.other == nil || e.UUID != b.other.UUID) {
				list = append(list, e)
			}
		}
	}
	return list
}

// stopped reports whether the listener may have ended it before anything came of it.
func (b *barn) stopped() bool {
	return b.deed != "nothing" && b.deed != "is rewritten"
}

func (b *lab) worn(m *Mob, name string) (n int32) {
	for _, st := range m.Gear {
		if b.isItem(st, key.MC(name)) {
			n += st.Count
		}
	}
	return n
}

var barnDeeds = map[string]func(b *barn){
	"nothing": func(*barn) {},
	"is rewritten": func(b *barn) {
		if e, _ := b.now(b.e); e != nil {
			if err := b.Rewrite(e, b.Save(e).Put("BukkitValues", nbt.NewCompound().Put("a", int32(1)))); err != nil {
				b.t.Error(err)
			}
		}
	},
	"dies": func(b *barn) { b.Hurt(b.e, b.Damage(Killed), 1000) },
	"is removed": func(b *barn) {
		if e, m := b.now(b.e); e != nil {
			for _, st := range m.Gear {
				b.lost[st.Item] += st.Count
			}
			if b.roomOf(e).leadOf(e) != nil {
				b.lost[b.stack("lead", 1).Item]++
			}
			b.Vanish(e)
		}
	},
	"goes elsewhere": func(b *barn) {
		if e, _ := b.now(b.e); e != nil {
			b.Move(e, Place{Level: b.nether, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
		}
	},
	"hand is empty": func(b *barn) {
		b.p.Inventory.Set(20, b.p.Inventory.Get(b.p.Held))
		b.p.Inventory.Set(b.p.Held, item.Stack{})
	},
	"player dies":  func(b *barn) { b.Kill(b.p.Entity) },
	"player quits": func(b *barn) { b.Leave(b.p) },
}

type chore struct {
	kind  string
	item  string
	count int32
	ready func(b *barn, e *entity.Entity, m *Mob)
	does  func(b *barn, e *entity.Entity, m *Mob) // nil for a click
	fair  verdict
}

// verdict says what is wrong when a chore is over.
type verdict func(b *barn, bad func(string, ...any))

// paidFor checks that as many items have gone as something was done.
func paidFor(name string, had int32, done func(b *barn, e *entity.Entity, m *Mob) bool) verdict {
	return func(b *barn, bad func(string, ...any)) {
		paid := had - b.all(name)
		e, m := b.now(b.e)
		if e == nil {
			if paid < 0 || paid > 1 {
				bad("%d %s are paid for one that is gone", paid, name)
			}
			return
		}
		if did := done(b, e, m); (paid == 1) != did || paid < 0 || paid > 1 {
			bad("%d %s are paid, done: %v", paid, name, did)
		}
	}
}

// stays checks that nothing is lost or doubled.
func stays(things map[string]int32) verdict {
	return func(b *barn, bad func(string, ...any)) {
		for name, want := range things {
			if got := b.all(name); got != want {
				bad("%d of %d %s", got, want, name)
			}
		}
	}
}

// swaps checks that one of two things is there, and only once.
func swaps(one, other string) verdict {
	return func(b *barn, bad func(string, ...any)) {
		if x, y := b.all(one), b.all(other); x+y != 1 {
			bad("%d %s, %d %s", x, one, y, other)
		}
	}
}

// comesOnce checks that a thing comes once, or not at all when the listener stops it.
func comesOnce(name string) verdict {
	return func(b *barn, bad func(string, ...any)) {
		if n := b.all(name); n > 1 || n == 0 && !b.stopped() {
			bad("%d %s", n, name)
		}
	}
}

// parentsGet checks that two of them get one of what they get, and that both have to wait until they get another one.
func parentsGet(count func(b *barn) int) verdict {
	return func(b *barn, bad func(string, ...any)) {
		n := count(b)
		if n > 1 || n == 0 && !b.stopped() {
			bad("they get %d", n)
		}
		for _, e := range []*entity.Entity{b.e, b.other} {
			if _, m := b.now(e); n > 0 && m != nil && m.Growth <= 0 {
				bad("one of them does not wait")
			}
		}
	}
}

func keepsLeads(want int32) verdict {
	return func(b *barn, bad func(string, ...any)) {
		if n := b.leads(); n != want {
			bad("%d of %d leads", n, want)
		}
	}
}

// shears makes the listener let an animal drop three things, and checks that all of them fall as soon as the animal is shorn, and none otherwise.
func shears(kind string, shorn func(b *barn) bool) chore {
	return chore{kind: kind, item: "shears", count: 1, ready: func(b *barn, _ *entity.Entity, _ *Mob) {
		b.x.drops = []item.Stack{b.stack("black_wool", 1), b.stack("diamond", 1), b.stack("emerald", 1)}
	}, fair: func(b *barn, bad func(string, ...any)) {
		wool, asked := b.all("black_wool"), b.x.at == "shearing"
		if d, g := b.all("diamond"), b.all("emerald"); wool != d || wool != g || wool > 1 {
			bad("it drops %d, %d and %d", wool, d, g)
		}
		if wool > 0 && asked && slices.Contains([]string{"dies", "is removed", "goes elsewhere"}, b.deed) {
			bad("it is shorn although it has gone")
		}
		if wool == 0 && (b.deed == "nothing" || b.deed == "is rewritten" && asked) {
			bad("it is not shorn")
		}
		if e, _ := b.now(b.e); (e != nil || kind == "mooshroom" && !b.stopped()) && shorn(b) != (wool > 0) {
			bad("%d wool, shorn: %v", wool, shorn(b))
		}
	}}
}

var chores = map[string]chore{
	"feeds a cow": {kind: "cow", item: "wheat", count: 2, fair: paidFor("wheat", 2, func(_ *barn, _ *entity.Entity, m *Mob) bool { return m.Love > 0 })},
	"feeds a calf": {kind: "cow", item: "wheat", count: 2, ready: func(b *barn, e *entity.Entity, _ *Mob) { b.SetGrowth(e, -20000) },
		fair: paidFor("wheat", 2, func(_ *barn, _ *entity.Entity, m *Mob) bool { return m.Growth > -20000 })},
	"feeds a panda": {kind: "panda", item: "bamboo", count: 3, ready: func(b *barn, e *entity.Entity, _ *Mob) { b.SetGrowth(e, 6000) },
		fair: stays(map[string]int32{"bamboo": 3})},
	"feeds a panda that holds something": {kind: "panda", item: "bamboo", count: 3, ready: func(b *barn, e *entity.Entity, m *Mob) {
		b.SetGrowth(e, 6000)
		b.equip(e, m, MainHand, b.stack("diamond", 1))
	}, fair: stays(map[string]int32{"bamboo": 3, "diamond": 1})},
	"gives a flower": {kind: "mooshroom", item: "poppy", count: 2, ready: func(_ *barn, e *entity.Entity, _ *Mob) { e.Extra.Put(mooshroomColor, mooshroomBrown) },
		fair: paidFor("poppy", 2, func(_ *barn, e *entity.Entity, _ *Mob) bool { return e.Extra.Has(savedStew) })},
	"milks a cow":  {kind: "cow", item: "bucket", count: 1, fair: swaps("bucket", "milk_bucket")},
	"milks a goat": {kind: "goat", item: "bucket", count: 1, fair: swaps("bucket", "milk_bucket")},
	"takes stew": {kind: "mooshroom", item: "bowl", count: 1, ready: func(_ *barn, e *entity.Entity, _ *Mob) {
		e.Extra.Put(savedStew, nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:poison").Put("duration", int32(5))))
	}, fair: swaps("bowl", "suspicious_stew")},
	"shears a sheep": shears("sheep", func(b *barn) bool {
		_, m := b.now(b.e)
		return m.Nature.(*Sheep).Sheared
	}),
	"shears a mooshroom": shears("mooshroom", func(b *barn) bool {
		e, _ := b.now(b.e)
		return e == nil
	}),
	"brushes an armadillo": {kind: "armadillo", item: "brush", count: 1, fair: comesOnce("armadillo_scute")},
	"leads a goat":         {kind: "goat", item: "lead", count: 2, fair: keepsLeads(2)},
	"leads a goat away": {kind: "goat", item: "lead", count: 2, ready: func(b *barn, e *entity.Entity, _ *Mob) {
		b.other, _ = b.put("cow", 2.5, 64, 2.5)
		b.Lead(e, b.other)
	}, fair: keepsLeads(3)},
	"names a goat": {kind: "goat", item: "name_tag", count: 2, ready: func(b *barn, _ *entity.Entity, _ *Mob) {
		b.p.Inventory.Set(b.p.Held, b.with(b.stack("name_tag", 2), "minecraft:custom_name", "Berta"))
	}, fair: paidFor("name_tag", 2, func(b *barn, e *entity.Entity, _ *Mob) bool { return e.Meta[b.known.customName] != nil })},
	"hatches a kid": {kind: "goat", item: "goat_spawn_egg", count: 2, fair: func(b *barn, bad func(string, ...any)) {
		if paid, born := int(2-b.all("goat_spawn_egg")), len(b.newcomers()); paid != born || paid > 1 {
			bad("%d paid, %d born", paid, born)
		}
	}},
	"keeps a kid young": {kind: "goat", item: "golden_dandelion", count: 2, ready: func(b *barn, e *entity.Entity, _ *Mob) { b.SetGrowth(e, -20000) },
		fair: paidFor("golden_dandelion", 2, func(b *barn, e *entity.Entity, _ *Mob) bool { return b.locked(e) })},
	"dyes a sheep": {kind: "sheep", item: "red_dye", count: 2, fair: paidFor("red_dye", 2, func(b *barn, _ *entity.Entity, m *Mob) bool {
		return int(m.Nature.(*Sheep).Color) == slices.Index(b.data.Enums["DyeColor"], "RED")
	})},
	"a panda picks up": {kind: "panda", ready: func(b *barn, e *entity.Entity, m *Mob) { b.equip(e, m, MainHand, b.stack("diamond", 1)) },
		does: func(b *barn, e *entity.Entity, m *Mob) {
			o := b.DropItem(b.level, e.Body.Pos, geom.Vec3{}, b.stack("bamboo", 5), 0)
			pandaPicks(b.Entities, e, m, &deed{other: o.ID})
		}, fair: stays(map[string]int32{"bamboo": 5, "diamond": 1})},
	"a panda drops its food": {kind: "panda", ready: func(b *barn, e *entity.Entity, m *Mob) { b.equip(e, m, MainHand, b.stack("bamboo", 5)) },
		does: func(b *barn, e *entity.Entity, m *Mob) { pandaDrops(b.Entities, e, m, nil) }, fair: stays(map[string]int32{"bamboo": 5})},
	"a panda gets up": {kind: "panda", ready: func(b *barn, e *entity.Entity, m *Mob) {
		b.equip(e, m, MainHand, b.stack("bamboo", 5))
		m.Nature.(*Panda).does = pandaEats
		pandaShows(b.Entities, e, m, nil)
	}, does: func(b *barn, e *entity.Entity, m *Mob) {
		m.Nature.(*Panda).does = pandaNothing
		m.deeds = append(m.deeds, deed{do: pandaShows}, deed{do: pandaDrops})
		b.carryOut(b.level, e.ID)
	}, fair: stays(map[string]int32{"bamboo": 5})},
	"a fox picks up": {kind: "fox", ready: func(b *barn, e *entity.Entity, m *Mob) { b.equip(e, m, MainHand, b.stack("diamond", 1)) },
		does: func(b *barn, e *entity.Entity, m *Mob) {
			o := b.DropItem(b.level, e.Body.Pos, geom.Vec3{}, b.stack("sweet_berries", 1), 0)
			foxTakes(b.Entities, e, m, &deed{other: o.ID})
		}, fair: stays(map[string]int32{"sweet_berries": 1, "diamond": 1})},
	"a dolphin picks up": {kind: "dolphin", does: func(b *barn, e *entity.Entity, m *Mob) {
		o := b.DropItem(b.level, e.Body.Pos, geom.Vec3{}, b.stack("diamond", 1), 0)
		dolphinCatchesToy(b.Entities, e, m, &deed{other: o.ID})
	}, fair: stays(map[string]int32{"diamond": 1})},
	"a goat breaks a horn": {kind: "goat", ready: func(_ *barn, e *entity.Entity, _ *Mob) { e.Extra.PutBool(goatLeft, true).PutBool(goatRight, true) },
		does: func(b *barn, e *entity.Entity, m *Mob) { goatBreaks(b.Entities, e, m, nil) }, fair: func(b *barn, bad func(string, ...any)) {
			n := b.all("goat_horn")
			if e, _ := b.now(b.e); e != nil {
				for _, side := range []string{goatLeft, goatRight} {
					if on, _ := e.Extra.Bool(side); on {
						n++
					}
				}
				if n != 2 {
					bad("%d horns", n)
				}
			} else if n != 1 {
				bad("%d horns of one that is gone", n)
			}
		}},
	"an armadillo sheds": {kind: "armadillo", does: func(b *barn, e *entity.Entity, m *Mob) { armadilloDrops(b.Entities, e, m, nil) }, fair: stays(map[string]int32{"armadillo_scute": 1})},
	"sniffers breed":     {kind: "sniffer", ready: farmPairs, does: farmBirth, fair: parentsGet(func(b *barn) int { return int(b.all("sniffer_egg")) })},
	"goats breed":        {kind: "goat", ready: farmPairs, does: farmBirth, fair: parentsGet(func(b *barn) int { return len(b.newcomers()) })},
}

func farmPairs(b *barn, e *entity.Entity, m *Mob) {
	b.other, _ = b.put(strings.TrimPrefix(string(b.data.Entities[e.Type].Key), "minecraft:"), 1.5, 64, 0.5)
	m.Love, b.other.Logic.(*Mob).Love = 600, 600
}

// farmBirth lets two have a child, and goes on to see whether they want another one.
func farmBirth(b *barn, e *entity.Entity, m *Mob) {
	givesBirth(b.Entities, e, m, &deed{other: b.other.ID})
	b.pass(400)
}

// cleared takes everybody out of the world, and what falls down when they go.
func (b *lab) cleared() {
	for _, r := range b.rooms {
		for all := slices.Collect(r.ents.All()); len(all) > 0; all = slices.Collect(r.ents.All()) {
			for _, e := range all {
				if p, ok := e.Logic.(*Player); ok {
					b.Leave(p)
				} else {
					b.exit(e, entity.Discarded)
				}
			}
		}
	}
}

func TestHusbandryPaysOnce(t *testing.T) {
	farmLab(t, func(t *testing.T, l *lab) {
		nether := l.addLevel("minecraft:the_nether", 1)
		for _, name := range slices.Sorted(maps.Keys(chores)) {
			c := chores[name]
			if c.item != "" && l.data.ID(itemTypes, key.MC(c.item)) == registry.None {
				continue
			}
			for _, at := range farmhandHears {
				for _, doing := range slices.Sorted(maps.Keys(barnDeeds)) {
					if at == "" && doing != "nothing" {
						continue
					}
					x := &farmhand{}
					b := &barn{lab: l, x: x, nether: nether, lost: map[registry.ID]int32{}, deed: doing}
					l.env.Listener = Quiet{}
					b.p, _ = l.join("Anna", 0.5, 64, 2.5)
					if c.item != "" {
						b.hold(b.p, c.item, c.count)
					}
					e, m := l.put(c.kind, 0.5, 64, 0.5)
					e.Extra.Put("DeathLootTable", "minecraft:empty")
					if b.e = e; c.ready != nil {
						c.ready(b, e, m)
					}
					x.at, x.does = at, func() { barnDeeds[doing](b) }
					l.env.Listener = x
					if c.does != nil {
						c.does(b, e, m)
					} else {
						b.Interact(b.p, e, Touch{})
					}
					met := slices.Contains(x.heard, at)
					x.does = nil
					if met || at == "" {
						c.fair(b, func(format string, args ...any) {
							t.Errorf("%s, %s while %s: %s", name, doing, at, fmt.Sprintf(format, args...))
						})
					}
					l.env.Listener = Quiet{}
					l.cleared()
				}
			}
		}
	})
}

// TestRewrittenSniffersDigOn changes something about a sniffer while it digs.
func TestRewrittenSniffersDigOn(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		e, _ := b.put("sniffer", 0.5, 64, 0.5)
		b.until("it digs", 40000, func() bool { return e.Logic.(*Mob).Nature.(*Sniffer).state == snifferDigs })
		if err := b.Rewrite(e, b.Save(e).PutBool("Silent", false)); err != nil {
			t.Fatal(err)
		}
		b.quiet()
		b.pass(snifferSeed + 1)
		equal(t, "finds", b.farmHeard("minecraft:entity.sniffer.drop_seed"), 1)
	})
}

// TestSniffersRestOnceTheyHaveFound saves one, or changes something about it, as soon as it has dug something out.
func TestSniffersRestOnceTheyHaveFound(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		finds := func() int { return b.farmHeard("minecraft:entity.sniffer.drop_seed") }
		for _, c := range []struct {
			what string
			does func(e *entity.Entity) *entity.Entity
		}{
			{"nothing", func(e *entity.Entity) *entity.Entity { return e }},
			{"it is loaded again", func(e *entity.Entity) *entity.Entity {
				saved := b.Save(e)
				b.exit(e, entity.Unloaded)
				fresh, err := b.Load(saved)
				if err != nil {
					t.Fatal(err)
				}
				b.enter(fresh, b.level)
				return fresh
			}},
			{"it is rewritten", func(e *entity.Entity) *entity.Entity {
				if err := b.Rewrite(e, b.Save(e).PutBool("Silent", false)); err != nil {
					t.Fatal(err)
				}
				return e
			}},
		} {
			b.quiet()
			e, _ := b.put("sniffer", 0.5, 64, 0.5)
			b.until("it finds something", 40000, func() bool { return finds() == 1 })
			e = c.does(e)
			b.quiet()
			b.pass(snifferPause - 200)
			equal(t, "finds after "+c.what, finds(), 0)
			b.exit(e, entity.Discarded)
		}
	})
}
