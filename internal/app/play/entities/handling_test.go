package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestMobsUseItems has plugins that let mobs use what they hold.
func TestMobsUseItems(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 8.5)
		shown := func(e *entity.Entity) [2]bool {
			return [2]bool{e.Flag(b.known.living, usesItem), e.Flag(b.known.living, otherHand)}
		}
		arrows := func() []*entity.Entity { return b.of("arrow") }
		e, m := b.put("skeleton", 4.5, 64, 4.5)
		b.Mute(e, 0, true)
		m.Gear[MainHand] = b.stack("bow", 1)
		equal(t, "begins, and not twice", [3]bool{b.Begins(e, true), b.Begins(e, false), b.Begins(e, false)}, [3]bool{false, true, false})
		b.pass(10)
		ticks, left := b.InUse(e)
		equal(t, "draws its bow", [3]any{shown(e), ticks, left}, [3]any{[2]bool{true, false}, int32(10), forEver - 10})
		b.Ends(e)
		ticks, left = b.InUse(e)
		equal(t, "lets go", [4]any{shown(e), ticks, left, len(arrows())}, [4]any{[2]bool{}, int32(0), int32(0), 0})
		b.Begins(e, false)
		b.pass(20)
		e.Body.Rot, e.Body.HeadYaw = geom.Rot{}, 90
		b.Completes(e)
		if list := arrows(); len(list) != 1 || list[0].Body.Vel.X > -1 || shown(e) != [2]bool{} {
			t.Errorf("%d arrows after it has looked to the west", len(list))
		}

		e, m = b.put("pillager", 8.5, 64, 4.5)
		b.Mute(e, 0, true)
		m.Gear[MainHand] = b.stack("crossbow", 1)
		b.Begins(e, false)
		b.pass(5)
		equal(t, "loads", shown(e), [2]bool{true, false})
		b.Completes(e)
		equal(t, "has loaded", [2]any{shown(e), len(b.bolts(m.Gear[MainHand]))}, [2]any{[2]bool{}, 1})
		equal(t, "loads it twice", b.Begins(e, false), false)

		e, m = b.put("zombie", 12.5, 64, 4.5)
		b.Mute(e, 0, true)
		m.Gear[MainHand], m.Gear[OffHand], m.Still = b.stack("stone", 1), b.stack("apple", 1), true
		equal(t, "a stone and an apple", [2]bool{b.Begins(e, false), b.Begins(e, true)}, [2]bool{false, true})
		b.pass(30)
		equal(t, "eats with the other hand", shown(e), [2]bool{true, true})
		b.pass(4)
		equal(t, "has eaten", shown(e), [2]bool{})
	})
}

// TestDrawnBowsGoOn has a skeleton that a plugin lets draw its bow before it sees anybody.
func TestDrawnBowsGoOn(t *testing.T) {
	b, _ := newSpellLab(t, "26.4.1")
	p, _ := b.join("Anna", 0.5, 64, 8.5)
	e, m := b.put("skeleton", 0.5, 64, 0.5)
	m.Gear[MainHand] = b.stack("bow", 1)
	b.Begins(e, false)
	b.SetTarget(e, p.Entity, AtPlayer)
	b.pass(15)
	b.Completes(e)
	equal(t, "rests after the shot", [2]bool{e.Flag(b.known.living, usesItem), m.mind.rest > 0}, [2]bool{false, true})
	b.pass(10)
	equal(t, "still rests", e.Flag(b.known.living, usesItem), false)
}
