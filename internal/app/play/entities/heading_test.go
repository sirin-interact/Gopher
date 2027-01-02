package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// TestHeading asks a cow that walks and a skeleton that strafes where they want to go.
func TestHeading(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		cow, _ := b.put("cow", 20.5, 64, 0.5)
		b.Mute(cow, 0, true) // or it goes elsewhere at times
		b.pass(2)
		heading := func() [3]float32 {
			ahead, left, up, _ := Heading(cow)
			return [3]float32{ahead, left, up}
		}
		equal(t, "stands", heading(), [3]float32{})
		equal(t, "goes", b.Send(cow, geom.Vec3{X: 29.5, Y: 64, Z: 0.5}, 1, 0), true)
		b.pass(5)
		equal(t, "goes ahead", heading(), [3]float32{1})
		b.Stay(cow)
		b.pass(2)
		equal(t, "stops", heading(), [3]float32{})

		p, _ := b.join("Anna", 0.5, 64, 0.5)
		if _, _, _, ok := Heading(p.Entity); ok {
			t.Error("a player has a way")
		}
		e, m := b.put("skeleton", 7.5, 64, 0.5)
		b.rearm(e, m, MainHand, b.stack("bow", 1))
		b.aimAt(m, p.Entity)
		sides := map[float32]bool{}
		for range 200 {
			b.SetHealth(p.Entity, 20)
			b.pass(1)
			_, left, _, _ := Heading(e)
			sides[left] = true
			was := e.Body
			if b.pass(1); left == 0.5 && m.strode.side > 0 {
				ahead := geom.Vec3{X: p.Body.Pos.X - was.Pos.X, Z: p.Body.Pos.Z - was.Pos.Z}
				went := geom.Vec3{X: e.Body.Pos.X - was.Pos.X, Z: e.Body.Pos.Z - was.Pos.Z}
				if ahead.Z*went.X-ahead.X*went.Z < 0 {
					t.Fatalf("left is on the right: %v, while its prey is at %v", went, ahead)
				}
			}
		}
		equal(t, "goes to both sides", sides[0.5] && sides[-0.5], true)
	})
}

// TestMayPay has what those mobs leave for a player who kills them.
func TestMayPay(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		for name, want := range map[string][2]int32{"cow": {1, 3}, "zombie": {5, 5}, "slime": {2, 2}, "villager": {0, 0}} {
			e, m := b.put(name, 0.5, 64, 0.5)
			m.Gear = [len(m.Gear)]item.Stack{}
			if x, ok := m.Nature.(*Slime); ok {
				x.Size = 2
			}
			seen := map[int32]bool{}
			for range 200 {
				points, _ := b.MayPay(e)
				seen[points] = true
			}
			equal(t, name+": numbers", len(seen), int(want[1]-want[0]+1))
			equal(t, name+": least and most", seen[want[0]] && seen[want[1]], true)
			b.exit(e, entity.Discarded)
		}
		e, m := b.put("zombie", 0.5, 64, 0.5)
		m.Gear[MainHand], m.Gear[Head] = b.stack("iron_sword", 1), b.stack("iron_helmet", 1)
		e.Extra.Put(savedChances, nbt.NewCompound().Put("head", float32(2)))
		for range 50 {
			if points, _ := b.MayPay(e); points <= 5 || points > 5+gearPoints {
				t.Fatalf("with a sword that may fall and a helmet that will: %d", points)
			}
		}
		b.SetGrowth(e, forever)
		m.Gear = [len(m.Gear)]item.Stack{}
		points, _ := b.MayPay(e)
		equal(t, "a baby", points, 12)
	})
}
