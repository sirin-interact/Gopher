package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// springs lets a trap go off, and returns the horse that was there first, the others and all riders.
func (b *lab) springs() (first *entity.Entity, others, riders []*entity.Entity) {
	b.t.Helper()
	b.SetFeeling(&struckGround{})
	b.join("Anna", 8.5, 64, 0.5)
	first, _ = b.loadIllager("skeleton_horse", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, savedTrap, int8(1))
	b.until("the trap springs", 2, func() bool { return len(b.of("skeleton")) > 0 })
	for _, e := range b.of("skeleton_horse") {
		if e != first {
			others = append(others, e)
		}
	}
	return first, others, b.of("skeleton")
}

func TestTrapsBringMagic(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.rules.difficulty = easy
		_, _, riders := b.springs()
		equal(t, "riders", len(riders), 1+trapOthers)
		for _, e := range riders {
			for _, gear := range []uint8{Head, MainHand} {
				st := e.Logic.(*Mob).Gear[gear]
				if _, usual := b.component(st, "minecraft:enchantments"); st.Count <= 0 || usual {
					t.Errorf("a rider wears a plain %v", st)
				}
			}
		}
	})
}

func TestTrapsAreSpared(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		first, others, riders := b.springs()
		p, _ := b.join("Bert", 40.5, 64, 0.5)
		b.SetMode(p, Creative)
		newer := b.data.Version.Data >= immuneSince
		loses := func(e *entity.Entity) bool {
			m := e.Logic.(*Mob)
			health := m.Health
			m.pause = 0 // of another hit
			b.Hurt(e, b.Damage("minecraft:generic"), 1)
			return m.Health < health
		}
		equal(t, "the first horse can be hurt", loses(first), true)
		equal(t, "the first horse stays", first.Logic.(*Mob).Stays, false)
		all := append(others, riders...)
		for _, e := range all {
			equal(t, "one that is new can be hurt", loses(e), !newer)
			equal(t, "one that is new stays", e.Logic.(*Mob).Stays, true)
			equal(t, "one that is new is spared by a creative player", b.spared(e, &e.Logic.(*Mob).Living, &Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, &hurt{}), newer)
			left, saved := b.again(e).Get(savedImmune)
			equal(t, "its time is saved", saved, newer)
			if saved {
				equal(t, "ticks", left.(int32) > trapSpared-2 && left.(int32) <= trapSpared, true)
			}
		}
		if newer {
			b.pass(trapSpared + 1)
			for _, e := range all {
				equal(t, "can be hurt later on", loses(e), true)
				equal(t, "saves no more time", b.Save(e).Has(savedImmune), false)
			}
		}
	})
}

func TestTrapsThatStay(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
		b.loadIllager("skeleton_horse", at, savedTrap, int8(1), savedTrapTime, int32(trapWaits-3))
		e, _ := b.loadIllager("skeleton_horse", at, savedTrap, int8(1), savedTrapTime, int32(trapWaits-3), "PersistenceRequired", int8(1))
		b.pass(8)
		left := b.of("skeleton_horse")
		if equal(t, "traps whose time is over", len(left), int(switched(b.modernMounts(e)))); len(left) > 0 {
			equal(t, "the time of one that stays", number(b.Save(left[0]), savedTrapTime, 0), trapWaits-3)
		}
	})
}

// TestTrapsCountTheirOwnTicks has worlds that stand still for a while, in which only the clock of the server goes on.
func TestTrapsCountTheirOwnTicks(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		e, _ := b.loadIllager("skeleton_horse", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, savedTrap, int8(1), savedTrapTime, int32(trapWaits-10))
		b.pass(5)
		b.clock += trapWaits
		b.pass(5)
		equal(t, "it still waits", alive(e), true)
		equal(t, "its time", number(b.Save(e), savedTrapTime, 0), trapWaits)
		b.pass(1)
		equal(t, "it waits forever", alive(e), false)
	})
}
