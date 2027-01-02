package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

type use struct {
	on, off     bool
	ticks, left int32
}

func (b *lab) useOf(e *entity.Entity) use {
	ticks, left := b.InUse(e)
	return use{e.Flag(b.known.living, usesItem), e.Flag(b.known.living, otherHand), ticks, left}
}

// TestBeingsUseItems has plugins that let beings use what they hold. What happens when is what Paper does.
func TestBeingsUseItems(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 8.5)
		holder := func(name string, main, off item.Stack) (*entity.Entity, *Living) {
			e, m := b.put(name, 4.5, 64, 4.5)
			if m != nil {
				m.Still = true
			}
			l := LivingOf(e)
			l.Gear[MainHand], l.Gear[OffHand] = main, off
			return e, l
		}
		nothing := item.Stack{}

		e, l := holder("skeleton", b.stack("bow", 1), nothing)
		equal(t, "begins, and not twice", [3]bool{b.Begins(e, true), b.Begins(e, false), b.Begins(e, false)}, [3]bool{false, true, false})
		b.pass(30)
		equal(t, "draws its bow", b.useOf(e), use{true, false, 30, forEver - 30})
		b.Completes(e)
		equal(t, "lets go", b.useOf(e), use{})
		equal(t, "arrows", len(b.of("arrow")), 0)
		b.Begins(e, false)
		b.pass(5)
		l.Gear[MainHand] = b.stack("stone", 1)
		b.pass(1)
		equal(t, "holds something else", b.useOf(e), use{})

		e, l = holder("zombie", b.stack("crossbow", 1), nothing)
		b.Begins(e, false)
		b.pass(5)
		b.Completes(e)
		equal(t, "too early", len(b.bolts(l.Gear[MainHand])), 0)
		b.Begins(e, false)
		b.pass(crossbowTime)
		equal(t, "nearly", len(b.bolts(l.Gear[MainHand])), 0)
		b.pass(1)
		equal(t, "has loaded", len(b.bolts(l.Gear[MainHand])), 1)
		b.pass(4)
		equal(t, "goes on", b.useOf(e), use{true, false, 30, forEver - 30})
		b.Ends(e)
		equal(t, "uses one that is loaded", b.Begins(e, false), true)
		b.remove(e, entity.Discarded)

		e, l = holder("zombie", b.stack("stone", 1), b.stack("golden_apple", 2))
		b.Begins(e, false)
		b.pass(5)
		equal(t, "a stone", b.useOf(e), use{true, false, 5, -5})
		b.Ends(e)
		b.Begins(e, true)
		b.pass(31)
		equal(t, "eats with the other hand", b.useOf(e), use{true, true, 31, 1})
		b.pass(1)
		equal(t, "has eaten", b.useOf(e), use{off: true})
		equal(t, "is left", l.Gear[OffHand].Count, int32(1))
		equal(t, "works", len(l.ailments) > 0, true)
		b.Begins(e, true)
		b.SetLeft(e, 3)
		b.pass(2)
		equal(t, "nearly", b.useOf(e), use{true, true, 31, 1})
		b.pass(1)
		equal(t, "ate faster", l.Gear[OffHand].Count, int32(0))

		l.Gear[MainHand] = b.stack("honey_bottle", 1)
		b.Begins(e, false)
		b.SetLeft(e, 0)
		b.pass(50)
		equal(t, "never ends", b.useOf(e), use{true, false, 90, -50})
		b.Completes(e)
		equal(t, "the bottle stays", b.data.Items[l.Gear[MainHand].Item].Key, key.Key("minecraft:glass_bottle"))

		for _, name := range []string{"armor_stand", "mannequin"} {
			e, l = holder(name, b.stack("apple", 1), nothing)
			b.Begins(e, false)
			b.pass(32)
			equal(t, name+" has eaten", [2]any{b.useOf(e), l.Gear[MainHand].Count}, [2]any{use{}, int32(0)})
		}
	})
}

// TestHandlingIsHeard: sculk hears how mobs begin and end, and how they eat.
func TestHandlingIsHeard(t *testing.T) {
	b := newMeadow(t, nil)
	ground := &listeningGround{}
	b.SetFeeling(ground)
	e, m := b.put("zombie", 2.5, 64, 2.5)
	m.Still, m.Gear[MainHand] = true, b.stack("bread", 1)
	b.pass(2)
	for _, c := range []struct {
		name string
		end  func(*entity.Entity)
		want []noise.Event
	}{
		{"stops", b.Ends, []noise.Event{noise.UseStart, noise.UseFinish}},
		{"eats", b.Completes, []noise.Event{noise.UseStart, noise.UseFinish, noise.Eat}},
	} {
		ground.heard = nil
		b.Begins(e, false)
		c.end(e)
		if !slices.Equal(ground.heard, c.want) {
			t.Errorf("one that %s makes the noises %v, want %v", c.name, ground.heard, c.want)
		}
	}
}

// TestHandlingEndsWithItsBeing: nobody goes on in another level or after its death.
func TestHandlingEndsWithItsBeing(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	nether := b.addLevel("minecraft:the_nether", 1)
	b.join("Anna", 2.5, 64, 0.5)
	for name, end := range map[string]func(e *entity.Entity) *entity.Entity{
		"in another level": func(e *entity.Entity) *entity.Entity { return b.Move(e, Place{Level: nether, Pos: geom.Vec3{Y: 64}}) },
		"dead": func(e *entity.Entity) *entity.Entity {
			b.Hurt(e, b.Damage(anything), 1000)
			b.pass(1)
			return e
		},
		"removed": func(e *entity.Entity) *entity.Entity {
			b.remove(e, entity.Discarded)
			return e
		},
	} {
		e, m := b.put("zombie", 0.5, 64, 0.5)
		m.Still, m.Gear[MainHand] = true, b.stack("apple", 1)
		b.Begins(e, false)
		b.pass(5)
		e = end(e)
		if name != "removed" {
			equal(t, name, b.useOf(e), use{})
		}
		b.pass(1)
		equal(t, name+" a tick later", [2]any{b.useOf(e), len(b.handlers)}, [2]any{use{}, 0})
	}
}

// TestPlayersBeginWithoutAClick has plugins that let a player use what a click would throw or shoot.
func TestPlayersBeginWithoutAClick(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 8.5)
		full := b.withPart(b.stack("crossbow", 1), loadedPart, nbt.NewList(nbt.CompoundKind, b.env.Items.Encode(b.stack("arrow", 1))))
		for _, st := range []item.Stack{b.stack("ender_pearl", 1), full, b.stack("bow", 1), b.stack("stone", 1), b.stack("apple", 1)} {
			b.wield(p, st)
			equal(t, "begins", b.Begins(p.Entity, false), true)
			b.pass(3)
			if x := b.useOf(p.Entity); !x.on || x.ticks != 3 || p.Inventory.Get(p.Held) != st {
				t.Errorf("%s: %v with %v in the hand", b.data.Items[st.Item].Key, x, p.Inventory.Get(p.Held))
			}
			b.Completes(p.Entity)
			equal(t, "is over", b.useOf(p.Entity), use{})
		}
		equal(t, "the apple", p.Inventory.Get(p.Held).Count, int32(0))
		b.wield(p, b.stack("shield", 1))
		b.Begins(p.Entity, false)
		b.Hurt(p.Entity, b.Damage(anything), 1000)
		b.pass(1)
		equal(t, "dead", b.useOf(p.Entity), use{})
	})
}

// TestGoalsGoOnWithWhatPluginsBegin has mobs that find a target while they already draw.
func TestGoalsGoOnWithWhatPluginsBegin(t *testing.T) {
	b, _ := newSpellLab(t, "26.4.1")
	p, _ := b.join("Anna", 0.5, 64, 12.5)
	b.SetMode(p, Creative)
	prey, x := b.put("cow", 0.5, 64, 8.5) // which they do not hunt by themselves
	x.Still, x.Health = true, 1000
	shots := 0
	arrows := func() int {
		for _, a := range b.of("arrow") {
			b.exit(a, entity.Discarded)
			shots++
		}
		return shots
	}
	e, m := b.put("skeleton", 0.5, 64, 0.5)
	m.Gear[MainHand] = b.stack("bow", 1)
	b.Begins(e, false)
	b.pass(40)
	equal(t, "waits for a target", [2]any{b.useOf(e).ticks, arrows()}, [2]any{int32(40), 0})
	b.SetTarget(e, prey, AimByPlugin)
	b.pass(3)
	equal(t, "shoots at once", [2]any{b.useOf(e).on, arrows()}, [2]any{false, 1})
	b.until("it draws again", 60, func() bool { return b.useOf(e).on })
	b.pass(5)
	b.Completes(e)
	equal(t, "has not shot", [2]any{b.useOf(e).on, arrows()}, [2]any{false, 1})
	b.pass(2)
	equal(t, "begins anew", b.useOf(e).on, true)
	b.remove(e, entity.Discarded)

	e, m = b.put("pillager", 0.5, 64, 0.5)
	m.Gear[MainHand] = b.stack("crossbow", 1)
	b.Begins(e, false)
	b.pass(10)
	b.SetTarget(e, prey, AimByPlugin)
	b.pass(crossbowTime - 11)
	equal(t, "still loads", [2]any{b.useOf(e).on, b.loaded(m.Gear[MainHand])}, [2]any{true, false})
	b.pass(1)
	equal(t, "has loaded as its goal does", [2]any{b.useOf(e).on, b.loaded(m.Gear[MainHand])}, [2]any{false, true})
	b.until("it loads again", 100, func() bool { return b.useOf(e).on })
	b.pass(5)
	b.Ends(e)
	b.pass(2)
	equal(t, "begins anew", [2]any{b.useOf(e).on, b.loaded(m.Gear[MainHand])}, [2]any{true, false})
	b.pass(crossbowTime)
	equal(t, "has loaded", b.loaded(m.Gear[MainHand]), true)
}
