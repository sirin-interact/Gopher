package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// intruder does something to a being the first time that somebody asks about it.
type intruder struct {
	Quiet
	hurting, shoving, dressed, appearing, transforming, picking, launching func(e *entity.Entity)
}

func once(f *func(*entity.Entity), e *entity.Entity) {
	if do := *f; do != nil {
		*f = nil
		do(e)
	}
}

func (x *intruder) Hurting(e *entity.Entity, _ *Hit) bool { once(&x.hurting, e); return true }
func (x *intruder) Dresses() bool                         { return x.dressed != nil }

func (x *intruder) Dressed(e *entity.Entity, _ []uint8, _, _ []item.Stack) { once(&x.dressed, e) }

func (x *intruder) Shoving(e, _ *entity.Entity, _ Shove, _ float64, push geom.Vec3) (geom.Vec3, bool) {
	once(&x.shoving, e)
	return push, true
}

func (x *intruder) Appearing(e *entity.Entity, _ item.Stack) bool {
	once(&x.appearing, e)
	return true
}

func (x *intruder) Transforming(e *entity.Entity, _ []*entity.Entity, _ string) bool {
	once(&x.transforming, e)
	return true
}

func (x *intruder) Picking(e, _ *entity.Entity, _ int32) bool {
	once(&x.picking, e)
	return true
}

func (x *intruder) Launching(e, _ *entity.Entity) bool {
	once(&x.launching, e)
	return true
}

func TestRewrittenMobsForgetWhatTheyPlanned(t *testing.T) {
	b := newMeadow(t, nil)
	e, m := b.put("cow", 0.5, 64, 0.5)
	did := 0
	m.deeds = append(m.deeds, deed{do: func(s *Entities, e *entity.Entity, _ *Mob, _ *deed) {
		if err := s.Rewrite(e, s.Save(e).Put("Age", int32(-9000))); err != nil {
			t.Error(err)
		}
	}}, deed{do: func(*Entities, *entity.Entity, *Mob, *deed) { did++ }})
	b.carryOut(b.level, e.ID)
	equal(t, "baby", e.Logic.(*Mob).Baby(), true)
	equal(t, "deeds of the old one", did, 0)
}

func TestHitsCountForTheRewritten(t *testing.T) {
	x := &intruder{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	e, _ := b.put("zombie", 0.5, 64, 0.5)
	x.hurting = func(e *entity.Entity) {
		if err := b.Rewrite(e, b.Save(e).Put("Health", float32(7))); err != nil {
			t.Error(err)
		}
	}
	equal(t, "hits", b.Hurt(e, b.Damage(Killed), 3), true)
	equal(t, "health", LivingOf(e).Health, float32(4))
	equal(t, "kills", b.Hurt(e, b.Damage(Killed), 1000), true)
	equal(t, "is dead", LivingOf(e).Dead(), true)
}

func TestKilledByTheWayDiesOnce(t *testing.T) {
	x := &intruder{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	p, _ := b.join("Anna", 2.5, 64, 0.5)
	e, m := b.put("zombie", 0.5, 64, 0.5)
	b.equip(e, m, OffHand, b.stack("emerald", 1))
	x.shoving = func(e *entity.Entity) { b.Hurt(e, b.Damage(Killed), 1000) }
	b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity, Direct: p.Entity}, 1)
	b.pass(deathLasts + 2)
	items, _ := b.things()
	equal(t, "emeralds", items["minecraft:emerald"], 1)
	equal(t, "alive", alive(e), false)
}

// TestDiesInAnotherWorld sends a being away in the middle of the hit that kills it.
func TestDiesInAnotherWorld(t *testing.T) {
	x := &intruder{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	below := b.addLevel("minecraft:the_nether", 1)
	p, _ := b.join("Anna", 2.5, 64, 0.5)
	e, m := b.put("zombie", 0.5, 64, 0.5)
	b.equip(e, m, OffHand, b.stack("emerald", 1))
	x.shoving = func(e *entity.Entity) { b.Teleport(e, Place{Level: below, Pos: e.Body.Pos}, "PLUGIN") }
	b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity, Direct: p.Entity}, 1000)
	emeralds := 0
	for o := range b.rooms[1].ents.All() {
		if it, ok := o.Logic.(*Item); ok && it.Stack == b.stack("emerald", 1) {
			emeralds++
		}
	}
	equal(t, "emeralds in the other world", emeralds, 1)
	b.pass(deathLasts + 2)
	for o := range b.rooms[1].ents.All() {
		equal(t, "a body that stays", o.Type == e.Type, false)
	}
}

func TestNewGearFallsWithWhoeverDiesOfIt(t *testing.T) {
	x := &intruder{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	for n := int32(1); n <= 40; n++ {
		e, m := b.put("zombie", 0.5, 64, 0.5)
		x.dressed = func(e *entity.Entity) { b.Hurt(e, b.Damage(Killed), 1000) }
		b.equip(e, m, OffHand, b.stack("emerald", 1))
		equal(t, "dead", m.Dead(), true)
		items, _ := b.things()
		equal(t, "emeralds", items["minecraft:emerald"], n)
	}
}

func TestEmptyHandsTieNothing(t *testing.T) {
	x := &intruder{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	p, _ := b.join("Anna", 2.5, 64, 0.5)
	e, _ := b.put("pig", 0.5, 64, 0.5)
	to, _ := b.put("cow", 0.5, 64, 2.5)
	equal(t, "tied", b.Lead(e, to), true)
	b.hold(p, "lead", 1)
	x.appearing = func(*entity.Entity) { p.Inventory.Set(p.Held, item.Stack{}) }
	b.Interact(p, e, Touch{})
	equal(t, "is led by nobody", b.HolderOf(e) == nil, true)
	b.hold(p, "lead", 1)
	b.Interact(p, e, Touch{})
	equal(t, "is led", b.HolderOf(e), p.Entity)
}

// unmaker removes new beings while it is asked about them, all of them or only those that others turn into.
type unmaker struct {
	Quiet
	turned bool
}

func (x unmaker) Spawning(e *entity.Entity, _ *tick.Level, _ Reason) bool {
	if !x.turned {
		e.Removed = entity.Discarded
	}
	return true
}

func (x unmaker) Transforming(_ *entity.Entity, into []*entity.Entity, _ string) bool {
	into[0].Removed = entity.Discarded
	return true
}

func TestRemovedBeforeTheyAppear(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.perch(p, 2)
	zombie, z := b.put("zombie", 6.5, 64, 0.5)
	allay, _ := b.put("allay", 1.5, 64, 0.5)
	b.allayDance(allay, true)
	b.hold(p, "amethyst_shard", 1)
	for _, turned := range []bool{true, false} {
		b.env.Listener = unmaker{turned: turned}
		equal(t, "turns", b.turnInto(zombie, z, b.Types.ID("minecraft:drowned"), Drowned) != nil, false)
	}
	equal(t, "appears", b.Spawn(b.level, b.Types.ID("minecraft:cow"), geom.Vec3{Y: 64}, Naturally) != nil, false)
	equal(t, "leaves the shoulder", b.shoulderFrees(p, shoulders[0].saved) != nil, false)
	b.Interact(p, allay, Touch{})
	equal(t, "shards", p.Inventory.Get(p.Held).Count, int32(1))
	for name, want := range map[string]int{"zombie": 1, "drowned": 0, "cow": 0, "parrot": 0, "allay": 1} {
		equal(t, name, len(b.of(name)), want)
	}
}

// strips takes a piece of what a being wears and lets it fall.
func (b *lab) strips(slot uint8) func(*entity.Entity) {
	return func(e *entity.Entity) {
		st := LivingOf(e).Gear[slot]
		b.Wear(e, slot, item.Stack{})
		b.DropItem(b.level, e.Body.Pos, geom.Vec3{}, st, 0)
	}
}

func TestStrippedWhileItTurns(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.env.Listener = &intruder{transforming: b.strips(Head)}
	e, m := b.put("zombie", 0.5, 64, 0.5)
	b.equip(e, m, Head, b.stack("iron_helmet", 1))
	helmets := func() int32 {
		items, _ := b.things()
		for _, name := range []string{"zombie", "drowned"} {
			for _, e := range b.of(name) {
				items["minecraft:iron_helmet"] += LivingOf(e).Gear[Head].Count
			}
		}
		return items["minecraft:iron_helmet"]
	}
	b.turnInto(e, m, b.Types.ID("minecraft:drowned"), Drowned)
	equal(t, "helmets of one that is stripped", helmets(), int32(1))
	b.turnInto(e, m, b.Types.ID("minecraft:drowned"), Drowned)
	equal(t, "helmets", helmets(), int32(1))
}

// TestChangedWhileItTurns rewrites a mooshroom, as plugins do with the next stew and much else, and gives it something to wear.
func TestChangedWhileItTurns(t *testing.T) {
	x := &intruder{}
	b := newPackLab(t, "26.4.1", &testSky{})
	b.env.Listener = x
	for what, does := range map[string]func(*entity.Entity){
		"rewritten": func(e *entity.Entity) {
			if err := b.Rewrite(e, b.Save(e).Put("Type", mooshroomBrown)); err != nil {
				t.Error(err)
			}
		},
		"dressed": func(e *entity.Entity) { b.Wear(e, Head, b.stack("iron_helmet", 1)) },
		"killed":  func(e *entity.Entity) { b.Hurt(e, b.Damage(Killed), 1000) },
	} {
		e, _ := b.put("mooshroom", 0.5, 64, 0.5)
		x.transforming = does
		shorn := b.Shear(e, &Shears{Tool: b.stack("shears", 1)})
		items, _ := b.things()
		if want := what != "killed"; shorn != want || (len(b.of("cow")) == 1) != want || alive(e) == want || (items["minecraft:red_mushroom"] == 5) != want {
			t.Errorf("%s: shorn %v, %d cows, %v", what, shorn, len(b.of("cow")), items)
		}
		for _, cow := range b.of("cow") {
			if helmets := LivingOf(cow).Gear[Head].Count; (helmets == 1) != (what == "dressed") {
				t.Errorf("%s: the cow wears %d helmets", what, helmets)
			}
		}
		for _, o := range slices.Collect(b.rooms[0].ents.All()) {
			b.exit(o, entity.Discarded)
		}
	}
}

func TestWhatIsPickedUpChanges(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	for _, c := range []struct {
		what       string
		does       func(e, o *entity.Entity)
		took, left int32
	}{
		{"nothing", func(_, _ *entity.Entity) {}, 5, 0},
		{"the stack shrinks", func(_, o *entity.Entity) { b.setStack(o, o.Logic.(*Item), b.stack("diamond", 2)) }, 0, 2},
		{"it is gone", func(e, _ *entity.Entity) { b.exit(e, entity.Discarded) }, 0, 5},
	} {
		e, m := b.put("fox", 0.5, 64, 0.5)
		o := b.DropItem(b.level, e.Body.Pos, geom.Vec3{}, b.stack("diamond", 5), 0)
		b.env.Listener = &intruder{picking: func(e *entity.Entity) { c.does(e, o) }}
		got := b.grab(e, m, o, o.Logic.(*Item), 5)
		items, _ := b.things()
		equal(t, c.what+": taken and left", [2]int32{got.Count, items["minecraft:diamond"]}, [2]int32{c.took, c.left})
		b.exit(e, entity.Discarded)
		if alive(o) {
			b.exit(o, entity.Discarded)
		}
	}
}

func TestDisarmedWhileItShoots(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 8.5, 64, 0.5)
	e, m := b.put("pillager", 0.5, 64, 0.5)
	m.Gear[MainHand] = b.withPart(b.stack("crossbow", 1), loadedPart, nbt.NewList(nbt.CompoundKind, b.env.Items.Encode(b.stack("arrow", 1))))
	b.env.Listener = &intruder{launching: func(*entity.Entity) { b.strips(MainHand)(e) }}
	shootsBolt(b.Entities, e, m, &deed{other: p.ID})
	items, _ := b.things()
	equal(t, "arrows that fly", len(b.of("arrow")), 1)
	equal(t, "crossbows", items["minecraft:crossbow"]+m.Gear[MainHand].Count, int32(1))
}

func TestStandTakesOnce(t *testing.T) {
	x := &intruder{}
	b := newPackLab(t, "26.4.1", &testSky{})
	b.env.Listener = x
	p, _ := b.join("Anna", 0.5, 64, 3.5)
	e, _ := b.stand(t, geom.Vec3{X: 0.5, Y: 64, Z: 1.5})
	b.hold(p, "iron_helmet", 1)
	x.dressed = func(*entity.Entity) { // it drops what the player holds
		st := p.Inventory.Get(p.Held)
		p.Inventory.Set(p.Held, item.Stack{})
		b.DropItem(b.level, p.Body.Pos, geom.Vec3{}, st, 0)
	}
	b.Interact(p, e, Touch{At: geom.Vec3{Y: 1.8}})
	items, _ := b.things()
	equal(t, "helmets", items["minecraft:iron_helmet"]+LivingOf(e).Gear[Head].Count+p.Inventory.Get(p.Held).Count, int32(1))
}

// TestRefusedTargets has a being that says that it is angry when it finds somebody, and does another thing in every tick.
func TestRefusedTargets(t *testing.T) {
	x := &jealous{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	angry, other := 0, 0
	k := monster("zombie", []goal{{rank: 1, uses: aims, begin: func(t *thought) bool {
		if t.e.Age%6 != 0 {
			return false
		}
		p, _ := t.nearest()
		t.aim(p.Entity, AtPlayer)
		return true
	}, stay: keeps, end: gives}}, []goal{{rank: 1, uses: walks, begin: func(t *thought) bool {
		if t.prey() == nil {
			return false
		}
		t.plan(deed{do: func(*Entities, *entity.Entity, *Mob, *deed) { angry++ }})
		return true
	}, stay: func(t *thought) bool { return t.prey() != nil }}})
	k.act = func(t *thought) {
		t.plan(deed{do: func(*Entities, *entity.Entity, *Mob, *deed) { other++ }})
	}
	b.teach("zombie", k)
	p, _ := b.join("Anna", 6.5, 64, 0.5)
	x.spare = p.ID
	_, m := b.put("zombie", 0.5, 64, 0.5)
	b.pass(20)
	equal(t, "asked", len(x.heard) > 2, true)
	equal(t, "target", m.mind.target, 0)
	equal(t, "is angry at nobody", angry, 0)
	equal(t, "other deeds", other, 20)
	x.spare = 0
	b.until("a target", 10, func() bool { return m.mind.target == p.ID })
	b.pass(5)
	equal(t, "is angry once", angry, 1)
}

// usher does something to the next being that is about to go.
type usher struct {
	Quiet
	going func(e *entity.Entity)
}

func (x *usher) Going(e *entity.Entity, _ *tick.Level, _ Exit) {
	if do := x.going; do != nil && !isPlayer(e) {
		x.going = nil
		do(e)
	}
}

// TestKilledWhileItGoes has a plugin that kills whatever is about to go, such as a fish that a bucket has caught.
func TestKilledWhileItGoes(t *testing.T) {
	x := &usher{}
	b := newPackLab(t, "26.4.1", &testSky{})
	b.env.Listener = x
	for what, kill := range map[string]func(e *entity.Entity){
		"killed":         b.Kill,
		"hurt":           func(e *entity.Entity) { b.Hurt(e, b.Damage(anything), 1000) },
		"without health": func(e *entity.Entity) { b.SetHealth(e, 0) },
	} {
		e, _ := b.put("cod", 0.5, 64, 0.5)
		x.going = kill
		b.Vanish(e)
		b.pass(30)
		if n := b.rooms[0].ents.Len(); n != 0 {
			t.Errorf("%s: %d entities are left", what, n)
			for _, e := range slices.Collect(b.rooms[0].ents.All()) {
				b.Vanish(e)
			}
		}
	}
}

// TestSentAwayWhileItGoes has a plugin that teleports or removes whatever is about to go. None of it may be there twice, or come back.
func TestSentAwayWhileItGoes(t *testing.T) {
	x := &usher{}
	b := newPackLab(t, "26.4.1", &testSky{})
	b.env.Listener = x
	nether := b.addLevel("minecraft:the_nether", 1)
	there := Place{Level: nether, Pos: geom.Vec3{X: 3.5, Y: 64, Z: 3.5}}
	everywhere := func() (n int) {
		for _, r := range b.rooms {
			n += r.ents.Len()
		}
		return n
	}
	for _, c := range []struct {
		what string
		goes func(e *entity.Entity, m *Mob)
		left [2]int // when it is sent away, and when it is removed
	}{
		{"teleported", func(e *entity.Entity, _ *Mob) { b.Teleport(e, there, "PLUGIN") }, [2]int{1, 0}},
		{"changed", func(e *entity.Entity, m *Mob) { b.turnInto(e, m, b.Types.ID("minecraft:drowned"), Drowned) }, [2]int{1, 1}},
		{"removed", func(e *entity.Entity, _ *Mob) { b.Vanish(e) }, [2]int{}},
	} {
		for i, removes := range []bool{false, true} {
			e, m := b.put("zombie", 0.5, 64, 0.5)
			x.going = func(e *entity.Entity) {
				if removes {
					b.Vanish(e)
				} else if b.Teleport(e, there, "PLUGIN") != nil {
					t.Errorf("%s: somebody who goes is sent somewhere else", c.what)
				}
			}
			c.goes(e, m)
			equal(t, c.what+": beings that are left", everywhere(), c.left[i])
			for _, r := range b.rooms {
				for _, e := range slices.Collect(r.ents.All()) {
					b.Vanish(e)
				}
			}
		}
	}
}

// haggler does something to a villager whenever somebody hears of one of its offers.
type haggler struct {
	Quiet
	offering func(e *entity.Entity)
	heard    int
}

func (x *haggler) Offering(e *entity.Entity, _ *item.Offer, _ bool) bool {
	x.heard++
	x.offering(e)
	return true
}

func TestVillagersThatLoseTheirOffers(t *testing.T) {
	x := &haggler{offering: func(*entity.Entity) {}}
	b := newPackLab(t, "26.4.1", &testSky{})
	b.env.Listener = x
	farmer := func() (*entity.Entity, *Mob) {
		e, m := b.put("villager", 0.5, 64, 0.5)
		b.SetJob(e, b.data.ID(professions, "minecraft:farmer"), mostLevels)
		return e, m
	}
	removed := func(e *entity.Entity) { b.Vanish(e) }

	e, m := farmer()
	x.offering = removed
	b.stock(e, m.Nature.(*Villager), 1)
	equal(t, "offers that a plugin hears of when it has removed the villager", x.heard, 1)

	for what, does := range map[string]func(*entity.Entity){
		"removed": removed, "without offers": func(e *entity.Entity) { e.Logic.(*Mob).Nature.(*Villager).Trader.Offers = nil },
	} {
		x.offering = func(*entity.Entity) {}
		e, m := farmer()
		v := m.Nature.(*Villager)
		b.stock(e, v, 1)
		for i := range v.Trader.Offers {
			v.Trader.Offers[i].Uses = 1
		}
		x.offering, x.heard = does, 0
		fillsUp(b.Entities, e, m, nil)
		equal(t, what+": offers that a plugin hears of", x.heard, 1)
	}
}

// doubter takes away whoever could be saved from death.
type doubter struct {
	Quiet
	b      *lab
	deaths int
}

func (x *doubter) Reviving(e *entity.Entity, _ uint8) bool { x.b.Vanish(e); return false }
func (x *doubter) Dying(*entity.Entity, *Death) bool       { x.deaths++; return true }

func TestTakenAwayBeforeItDies(t *testing.T) {
	x := &doubter{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	x.b = b
	e, _ := b.put("zombie", 0.5, 64, 0.5)
	b.Hurt(e, b.Damage(anything), 1000)
	equal(t, "alive", alive(e), false)
	equal(t, "deaths of somebody who is gone", x.deaths, 0)
}

// rescuer sends whoever could be saved from death to another level.
type rescuer struct {
	Quiet
	b      *lab
	there  Place
	saves  bool
	deaths int
}

func (x *rescuer) Reviving(e *entity.Entity, _ uint8) bool {
	x.b.Teleport(e, x.there, "PLUGIN")
	return x.saves
}
func (x *rescuer) Dying(*entity.Entity, *Death) bool { x.deaths++; return true }

// TestSentAwayBeforeItDies lets a being die, or live on, where a plugin sends it in its last moment. A dead body that nobody asks about would keep all that it wears.
func TestSentAwayBeforeItDies(t *testing.T) {
	for _, saves := range []bool{false, true} {
		x := &rescuer{saves: saves}
		b := newPackLab(t, "26.4.1", &testSky{})
		b.env.Listener, x.b = x, b
		nether := b.addLevel("minecraft:the_nether", 1)
		x.there = Place{Level: b.addLevel("minecraft:the_end", 2), Pos: geom.Vec3{X: 3.5, Y: 64, Z: 3.5}}
		b.RemoveLevel(nether)
		e, m := b.put("pig", 0.5, 64, 0.5)
		m.Gear[Saddle] = item.Stack{Item: b.data.ID(itemTypes, "minecraft:saddle"), Count: 1}
		SetDropChance(e, Saddle, alwaysDropped)
		b.Hurt(e, b.Damage(anything), 1000)
		saddles, bodies, living := int32(0), 0, 0
		for o := range b.roomOf(&entity.Entity{Dim: x.there.Level.Dim.Key}).ents.All() {
			if it, ok := o.Logic.(*Item); ok && it.Stack.Item == b.data.ID(itemTypes, "minecraft:saddle") {
				saddles += it.Stack.Count
			}
			if l := LivingOf(o); l != nil && l.Dead() {
				bodies++
			} else if l != nil {
				living++
			}
		}
		want := [4]int{1, 1, 1, 0}
		if saves {
			want = [4]int{0, 0, 0, 1}
		}
		equal(t, "deaths, saddles, bodies and living beings over there", [4]int{x.deaths, int(saddles), bodies, living}, want)
	}
}

// TestSaddlesAreNotDoubled lets a plugin empty the hand as soon as it hears of a saddle on a pig.
func TestSaddlesAreNotDoubled(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("pig", 1.5, 64, 0.5)
	b.hold(p, "saddle", 1)
	b.env.Listener = &intruder{dressed: func(*entity.Entity) {
		st := p.Inventory.Get(p.Held)
		p.Inventory.Set(p.Held, item.Stack{})
		b.Throw(p, st)
	}}
	b.Interact(p, e, Touch{})
	equal(t, "saddles on the pig, saddles on the ground", [2]int32{m.Gear[Saddle].Count, b.dropped()["minecraft:saddle"]}, [2]int32{1, 0})
}

// sexton takes a corpse away as soon as it hears of a death, as plugins do that want to see no corpses.
type sexton struct {
	Quiet
	b     *lab
	money int32
}

func (x *sexton) Dying(e *entity.Entity, d *Death) bool {
	d.Drops, d.Experience = append(d.Drops, x.b.stack("emerald", 2)), x.money
	x.b.Vanish(e)
	return true
}

func TestLootWithoutACorpse(t *testing.T) {
	x := &sexton{money: 5}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	x.b = b
	for n, name := range []key.Key{"minecraft:zombie", "minecraft:armor_stand"} {
		e, err := b.Load(nbt.NewCompound().Put("id", string(name)).Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5})))
		if err != nil {
			t.Fatal(err)
		}
		b.enter(e, b.level)
		b.Hurt(e, b.Damage(Killed), 1000)
		equal(t, string(name)+": alive", alive(e), false)
		items, points := b.things()
		equal(t, string(name)+": emeralds", items["minecraft:emerald"], int32(2*n+2))
		equal(t, string(name)+": points", points, int32(5*n+5))
	}
}

// TestChancesGoWithTheGear gives something to a being while it turns into another one.
func TestChancesGoWithTheGear(t *testing.T) {
	x := &intruder{}
	b := newPackLab(t, "26.4.1", &testSky{})
	b.env.Listener = x
	e, m := b.put("piglin", 0.5, 64, 0.5)
	x.transforming = func(e *entity.Entity) { b.equip(e, m, MainHand, b.stack("stone", 1)) }
	to := b.turnInto(e, m, b.Types.ID("minecraft:zombified_piglin"), Zombified)
	equal(t, "holds", to.Logic.(*Mob).Gear[MainHand], b.stack("stone", 1))
	equal(t, "drops it", DropChance(to, MainHand), float32(alwaysDropped))
}

// sorter takes a being away when it is about to fall into smaller ones.
type sorter struct {
	Quiet
	b     *lab
	turns int
}

func (x *sorter) Dividing(e *entity.Entity, _ *int32) bool { x.b.Vanish(e); return true }
func (x *sorter) Transforming(*entity.Entity, []*entity.Entity, string) bool {
	x.turns++
	return true
}

func TestTakenAwayBeforeItDivides(t *testing.T) {
	x := &sorter{}
	b := newPackLab(t, "26.4.1", &testSky{})
	b.env.Listener, x.b = x, b
	for _, name := range []string{"slime", "magma_cube", "sulfur_cube"} {
		e, m := b.put(name, 0.5, 64, 0.5)
		if x, ok := m.Nature.(*Slime); ok {
			x.become(b.Entities, e, 4)
		}
		b.Hurt(e, b.Damage(anything), 1000)
		b.pass(deathLasts)
		equal(t, name+": alive", alive(e), false)
		equal(t, name+": transformations of somebody who is gone", x.turns, 0)
		if b.rooms[0].ents.Len() < 2 {
			t.Errorf("%s: nothing is left of it", name)
		}
		for _, e := range slices.Collect(b.rooms[0].ents.All()) {
			b.Vanish(e)
		}
	}
}

// healer takes away whoever loses an effect.
type healer struct {
	Quiet
	b          *lab
	asks, hits int
}

func (x *healer) Hurting(*entity.Entity, *Hit) bool { x.hits++; return true }

func (x *healer) Afflicting(e *entity.Entity, _, now Effect, _ Affliction, _ bool) (bool, bool) {
	if now.Ticks == 0 {
		x.asks++
		x.b.Vanish(e)
	}
	return true, true
}

func TestTakenAwayWhileItsEffectsEnd(t *testing.T) {
	x := &healer{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	x.b = b
	e, _ := b.put("zombie", 0.5, 64, 0.5)
	for _, name := range []key.Key{"minecraft:speed", "minecraft:luck", "minecraft:strength"} {
		b.AddEffect(e, Effect{ID: b.data.ID(effectTypes, name), Ticks: 200}, ByUnknown, nil)
	}
	b.ClearEffects(e, ByMilk)
	equal(t, "effects that end, as others hear", x.asks, 1)
	b.RemoveEffect(e, b.data.ID(effectTypes, "minecraft:luck"), ByMilk)
	b.RemoveEffect(e, b.data.ID(effectTypes, "minecraft:strength"), ByMilk)
	b.ClearEffects(e, ByMilk)
	equal(t, "effects that end after it has gone", x.asks, 1)

	e, _ = b.put("cow", 0.5, 64, 0.5)
	b.AddEffect(e, Effect{ID: b.data.ID(effectTypes, "minecraft:speed"), Ticks: 1}, ByUnknown, nil)
	b.AddEffect(e, Effect{ID: b.data.ID(effectTypes, "minecraft:wither"), Ticks: 40}, ByUnknown, nil)
	b.pass(2)
	equal(t, "effects that run out, as others hear", x.asks, 2)
	equal(t, "hits of an effect after it has gone", x.hits, 0)
}

func TestTakenAwayWhenTheAttackerDrawsItsSword(t *testing.T) {
	x := &intruder{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	for _, name := range []key.Key{"minecraft:fireball", "minecraft:zombie"} {
		e, err := b.Load(nbt.NewCompound().Put("id", string(name)).Put("Pos", doubles(geom.Vec3{X: 1.5, Y: 65, Z: 0.5})))
		if err != nil {
			t.Fatal(err)
		}
		b.enter(e, b.level)
		x.dressed = func(*entity.Entity) { b.Vanish(e) }
		x.hurting = func(*entity.Entity) { t.Errorf("%s is hurt when it is gone", name) }
		b.holdsNow(p, "iron_sword", 1)
		equal(t, string(name)+": hit", b.Strike(p, e), false)
		equal(t, string(name)+": alive", alive(e), false)
		b.hold(p, "stone", 1)
	}
}

// abductor takes somebody away at the first question of a kind and then counts what others still hear of that.
type abductor struct {
	Quiet
	b             *lab
	victim        *entity.Entity
	ghosts, takes int
}

func (x *abductor) heard(e *entity.Entity) bool {
	if e == x.victim && !alive(e) {
		x.ghosts++
	}
	return true
}

func (x *abductor) take() bool {
	if x.takes++; alive(x.victim) {
		x.b.Vanish(x.victim)
	}
	return true
}

func (*abductor) Wants() Frequent                             { return Moves | Breaths }
func (x *abductor) Breathing(*entity.Entity, *int32) bool     { return x.take() }
func (x *abductor) Moving(e *entity.Entity, _, _ *Place) bool { return x.heard(e) }
func (x *abductor) Merging(e, into *entity.Entity) bool       { return x.heard(e) && x.heard(into) }
func (x *abductor) Going(e *entity.Entity, _ *tick.Level, why Exit) {
	if why == Merged {
		x.take()
	}
}

func TestTakenAwayBeforeItMovesOrMerges(t *testing.T) {
	x := &abductor{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	x.b = b
	e, m := b.put("cow", 0.5, 64, 0.5)
	x.victim, b.Entities.hears = e, Moves|Breaths
	m.inhaled, m.Air = m.Air, m.Air-1
	e.Next.Pos.X++
	b.commitMove(nil, b.level, &tick.Intent{Entity: e.ID})
	equal(t, "breaths", x.takes, 1)
	equal(t, "moves of who is gone", x.ghosts, 0)

	x.takes = 0
	x.victim = b.DropItem(b.level, geom.Vec3{X: 20.5, Y: 64, Z: 0.5}, geom.Vec3{}, b.stack("stone", 9), 0)
	for range 3 {
		b.DropItem(b.level, geom.Vec3{X: 20.5, Y: 64, Z: 0.5}, geom.Vec3{}, b.stack("stone", 1), 0)
	}
	b.mergeItem(b.level, x.victim.ID)
	equal(t, "items that joined it", x.takes, 1)
	equal(t, "items that others hear of when it is gone", x.ghosts, 0)
}

// valet does something to those who come into the world.
type valet struct {
	Quiet
	entered func(e *entity.Entity)
}

func (x *valet) Entered(e *entity.Entity, _ *tick.Level) { x.entered(e) }

func TestPassengersThatAreMetOnTheWay(t *testing.T) {
	x := &valet{entered: func(*entity.Entity) {}}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	pig := func(id string) *nbt.Compound {
		return nbt.NewCompound().Put("id", "minecraft:"+id).Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5}))
	}
	check := func(what string) {
		t.Helper()
		b.pass(1)
		b.sweep(nil)
		ents := b.rooms[0].ents
		for e := range ents.All() {
			if v := ents.ByID(e.Vehicle); e.Vehicle != 0 && (v == nil || !slices.Contains(v.Riders, e.ID)) {
				t.Errorf("%s: %d rides %d, which does not know it", what, e.ID, e.Vehicle)
			}
			for _, id := range e.Riders {
				if o := ents.ByID(id); o == nil || o.Vehicle != e.ID {
					t.Errorf("%s: %d carries %d, which does not know it", what, e.ID, id)
				}
			}
		}
	}
	for what, does := range map[string]func(vehicle, rider, other *entity.Entity){
		"goes":                          func(_, rider, _ *entity.Entity) { b.Vanish(rider) },
		"loses its vehicle":             func(vehicle, _, _ *entity.Entity) { b.Vanish(vehicle) },
		"rides something else":          func(_, rider, other *entity.Entity) { b.Ride(rider, other) },
		"carries what should carry it":  func(vehicle, rider, _ *entity.Entity) { b.Ride(vehicle, rider) },
		"goes, and so does its vehicle": func(vehicle, rider, _ *entity.Entity) { b.Vanish(rider); b.Vanish(vehicle) },
	} {
		other, _ := b.put("cow", 2.5, 64, 0.5)
		list := nbt.NewList(nbt.CompoundKind)
		list.Append(pig("zombie"))
		e, err := b.Load(pig("cow").Put("Passengers", list))
		if err != nil {
			t.Fatal(err)
		}
		var rider *entity.Entity
		x.entered = func(o *entity.Entity) {
			if o != e && rider == nil {
				rider = o
				does(e, o, other)
			}
		}
		if err := b.Enter(e, b.level); err != nil {
			t.Fatal(err)
		}
		if x.entered = func(*entity.Entity) {}; alive(rider) && rider.Vehicle != other.ID && len(rider.Riders) == 0 {
			b.Ride(rider, other)
		}
		check("a passenger that " + what)
		for _, e := range slices.Collect(b.rooms[0].ents.All()) {
			b.Vanish(e)
		}
	}

	rider, _ := b.put("zombie", 0.5, 64, 0.5)
	was, _ := b.put("cow", 0.5, 64, 0.5)
	next, _ := b.put("cow", 2.5, 64, 0.5)
	b.Ride(rider, was)
	b.rooms[0].ents.Remove(was.ID, entity.Discarded) // as blocks do
	b.Ride(rider, next)
	equal(t, "the zombie rides", rider.Vehicle, next.ID)
	check("whose vehicle was taken away")
	equal(t, "the zombie still rides", rider.Vehicle, next.ID)
}

// rustler takes an animal away as soon as somebody ties one.
type rustler struct {
	abductor
}

func (x *rustler) Tying(e, holder *entity.Entity, _ *Player, _ bool) bool {
	return x.heard(e) && x.heard(holder) && x.take()
}

func TestTakenAwayAsItIsTied(t *testing.T) {
	for _, what := range []string{"the holder", "the next one"} {
		x := &rustler{}
		b := newMeadow(t, func(e *Env) { e.Listener = x })
		x.b = b
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		to, _ := b.put("cow", 1.5, 64, 0.5)
		led := make([]*entity.Entity, 3)
		for i := range led {
			led[i], _ = b.put("cow", 0.5, 64, 1.5)
			b.Lead(led[i], p.Entity)
		}
		if x.victim = to; what == "the next one" {
			x.victim = led[1]
		}
		b.hold(p, "lead", 1)
		b.Interact(p, to, Touch{Sneaks: true})
		equal(t, what+" is taken away: others hear of it afterwards", x.ghosts, 0)
	}
}

// undertaker does something to whoever dies while others are asked about it.
type undertaker struct {
	Quiet
	dies          func(e *entity.Entity)
	refuses, busy bool
}

func (x *undertaker) Dying(e *entity.Entity, _ *Death) bool {
	if !x.busy {
		x.busy = true
		x.dies(e)
		x.busy = false
	}
	return !x.refuses
}

// TestWhatTheDeadCarryIsThereOnce counts what animals and monsters carry when plugins get in the way of their death.
func TestWhatTheDeadCarryIsThereOnce(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		x := &undertaker{}
		b.env.Listener = x
		type load struct {
			slot uint8
			name string
		}
		carriers := map[string][]load{
			"donkey": {{Saddle, "saddle"}}, "mule": {{Saddle, "saddle"}}, "llama": {{BodyArmor, "red_carpet"}}, "horse": {{Saddle, "saddle"}, {BodyArmor, "diamond_horse_armor"}},
			"pig": {{Saddle, "saddle"}}, "strider": {{Saddle, "saddle"}}, "camel": {{Saddle, "saddle"}}, "wolf": {{BodyArmor, "wolf_armor"}},
			"zombie": {{MainHand, "diamond_sword"}, {Head, "diamond_helmet"}, {Feet, "diamond_boots"}}, "allay": {{MainHand, "emerald"}}, "fox": {{MainHand, "emerald"}},
			"piglin": {{MainHand, "golden_sword"}}, "villager": nil, "pillager": nil, "enderman": nil,
		}
		for name, worn := range carriers {
			for what, does := range map[string]struct {
				dies            func(e *entity.Entity)
				refuses         bool
				ground, carried int32
			}{
				"is left alone":                         {func(*entity.Entity) {}, false, 1, 0},
				"is taken away":                         {func(e *entity.Entity) { b.Vanish(e) }, false, 1, 0},
				"lives on":                              {func(e *entity.Entity) { b.SetHealth(e, 5) }, false, 1, 0},
				"lives on and dies again":               {func(e *entity.Entity) { b.SetHealth(e, 5); b.Kill(e) }, false, 1, 0},
				"dies twice":                            {func(e *entity.Entity) { b.Kill(e) }, false, 1, 0},
				"is rewritten, lives on and dies again": {func(e *entity.Entity) { _ = b.Rewrite(e, b.Save(e)); b.SetHealth(e, 5); b.Kill(e) }, false, 1, 0},
				"is rewritten":                          {func(e *entity.Entity) { _ = b.Rewrite(e, b.Save(e).Put("Silent", int8(1))) }, false, 1, 0},
				"may not die":                           {func(*entity.Entity) {}, true, 0, 1},
				"may not die, but goes away":            {func(e *entity.Entity) { b.Vanish(e) }, true, 0, 0},
			} {
				e, m := b.put(name, 0.5, 64, 0.5)
				want := map[string]int32{}
				for _, l := range worn {
					b.Harness(e, l.slot, b.stack(l.name, 1))
					want["minecraft:"+l.name]++
				}
				if b.packable(e) {
					e.Extra.PutBool(savedChested, true)
					want["minecraft:chest"]++
				}
				if n, _, _ := b.bagOf(e); n > 0 && slices.ContainsFunc(emptied, b.Types.Info(e.Type).Is) {
					b.Bag(e).Set(n-1, b.stack("diamond", 1))
					want["minecraft:diamond"]++
				}
				if o, ok := m.Nature.(*Enderman); ok {
					o.Carries = b.state("dirt")
					want["minecraft:dirt"]++
				}
				x.dies, x.refuses = does.dies, does.refuses
				b.Hurt(e, b.Damage(Killed), 1000)
				b.pass(1)
				ground := b.dropped()
				carried := map[string]int32{}
				if alive(e) {
					m = e.Logic.(*Mob)
					for _, st := range append(slices.Clone(m.Gear[:]), b.holdings(e, m)...) {
						if st.Count > 0 {
							carried[string(b.data.Items[st.Item].Key)] += st.Count
						}
					}
				}
				for thing := range want {
					equal(t, name+" "+what+": "+thing+" on the ground", ground[thing], does.ground)
					equal(t, name+" "+what+": "+thing+" with it", carried[thing], does.carried)
				}
				x.dies, x.refuses = func(*entity.Entity) {}, false
				for _, e := range slices.Collect(b.rooms[0].ents.All()) {
					b.exit(e, entity.Discarded)
				}
			}
		}
	})
}

func TestWhatDeadPlayersCarryIsThereOnce(t *testing.T) {
	x := &undertaker{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	for what, dies := range map[string]func(e *entity.Entity){
		"is left alone":           func(*entity.Entity) {},
		"lives on":                func(e *entity.Entity) { b.SetHealth(e, 5) },
		"lives on and dies again": func(e *entity.Entity) { b.SetHealth(e, 5); b.Kill(e) },
		"dies twice":              func(e *entity.Entity) { b.Kill(e) },
	} {
		for _, keeps := range []bool{false, true} {
			for _, refuses := range []bool{false, true} {
				b.rules.off["keep"], x.dies, x.refuses = keeps, dies, refuses
				p, _ := b.join("Anna", 0.5, 64, 0.5)
				p.Inventory.Set(3, b.stack("emerald", 5))
				b.Kill(p.Entity)
				ground, carried := b.dropped()["minecraft:emerald"], p.Inventory.Get(3).Count
				if keeps || refuses {
					equal(t, what+": emeralds that stay", [2]int32{ground, carried}, [2]int32{0, 5})
				} else {
					equal(t, what+": emeralds that go", [2]int32{ground, carried}, [2]int32{5, 0})
				}
				equal(t, what+": is still about to die", p.dying || p.leaving, false)
				b.Leave(p)
				for _, e := range slices.Collect(b.rooms[0].ents.All()) {
					b.Vanish(e)
				}
			}
		}
	}
}

// TestRewrittenBagsHaveEverythingOnce gives an allay more than it can carry, which then waits in its file.
func TestRewrittenBagsHaveEverythingOnce(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	thing := func(id string) *nbt.Compound {
		return nbt.NewCompound().Put("id", "minecraft:"+id).Put("count", int32(1))
	}
	e := b.load(t, "allay", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "Inventory", nbt.NewList(nbt.CompoundKind, thing("emerald"), thing("diamond")))
	equal(t, "what it throws", b.isItem(emptyHand(b.Bag(e)), "minecraft:emerald"), true)
	if err := b.Rewrite(e, b.Save(e)); err != nil {
		t.Fatal(err)
	}
	list, _ := b.Save(e).List("Inventory")
	equal(t, "things that are left", list.Len(), 1)
	equal(t, "it has the other one", b.isItem(b.Bag(e).Get(0), "minecraft:diamond"), true)
}

// pursuer hits everybody who is about to go once more.
type pursuer struct {
	Quiet
	b *lab
}

func (x *pursuer) Going(e *entity.Entity, _ *tick.Level, _ Exit) {
	if _, ok := e.Logic.(*Item); !ok && !isPlayer(e) {
		x.b.Hurt(e, x.b.Damage("minecraft:explosion"), 1000)
		x.b.Kill(e)
	}
}

func TestHitWhileItGoes(t *testing.T) {
	x := &pursuer{}
	b := newPackLab(t, "26.4.1", &testSky{})
	b.env.Listener, x.b = x, b
	stone := nbt.NewCompound().Put("id", "minecraft:stone").Put("count", int32(1))
	for name, more := range map[string][]any{
		"armor_stand": {"equipment", nbt.NewCompound().Put("mainhand", stone)}, "item_frame": {"Item", stone, "Facing", int8(1), "block_pos", []int32{0, 64, 0}}, "painting": {"block_pos", []int32{0, 64, 0}},
		"chest_minecart": {"Items", nbt.NewList(nbt.CompoundKind, stone.Clone().Put("Slot", int8(3)))}, "oak_boat": nil, "minecart": nil, "cod": nil, "donkey": {"ChestedHorse", int8(1)},
	} {
		e := b.load(t, name, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, more...)
		b.Hurt(e, b.Damage("minecraft:explosion"), 1000)
		b.pass(deathLasts + 1)
		equal(t, name+" is alive", alive(e), false)
		for thing, n := range b.dropped() {
			if thing != "minecraft:cod" && thing != "minecraft:leather" && n > 1 {
				t.Errorf("%s leaves %d of %s", name, n, thing)
			}
		}
		b.env.Listener = Quiet{}
		for _, e := range slices.Collect(b.rooms[0].ents.All()) {
			b.Vanish(e)
		}
		b.env.Listener = x

		e = b.load(t, name, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, more...)
		b.exit(e, entity.Unloaded)
		equal(t, name+" is unloaded, things that it leaves", len(b.dropped()), 0)
		for _, e := range slices.Collect(b.rooms[0].ents.All()) {
			b.Vanish(e)
		}
	}
}
