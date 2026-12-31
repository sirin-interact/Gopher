package entities

import (
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestRidersComeFarFromPlayers lets mounts and riders appear where mobs that are left alone do nothing.
func TestRidersComeFarFromPlayers(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		drowsy(nil)(&b.env)
		b.Reconfigure()
		b.join("Anna", 0.5, 64, 60.5)
		b.pass(5)
		b.Spawn(b.level, b.Types.ID("minecraft:zombie_horse"), geom.Vec3{X: 0.5, Y: 64, Z: -10.5}, Naturally)
		b.huskWithCamel()
		b.pass(4)
		riders := 0
		for _, name := range []string{"zombie", "husk", "parched"} {
			for _, e := range b.of(name) {
				riders += int(switched(e.Vehicle != 0))
			}
		}
		equal(t, "riders after 4 ticks", riders, 3)
	})
}

// TestRidersFightInBouts has zombies without a weapon ride at a villager. They hit from the side of their mount, give up at the end of their way,
// and begin again 20 ticks after they began last, with a blow at once.
func TestRidersFightInBouts(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 34.5)
		early := 0
		for range 6 {
			victim, v := b.put("villager", 0.5, 64, 0.5)
			v.SetBase(b.known.speed, 0)
			v.SetBase(b.data.ID(attributes, "minecraft:knockback_resistance"), 1)
			e, m := b.put("zombie", -4.5, 64, 0.5)
			horse, hm := b.put("zombie_horse", -4.5, 64, 0.5)
			hm.SetBase(b.known.speed, 0.225)
			b.Mount(e, horse)
			m.Gear[MainHand] = b.stack("stick", 1)
			b.SetTarget(e, victim, ForOthers)
			var hits []int
			for i := range 160 {
				v.Health = 20
				was := horse.Body.Pos.X
				if b.pass(1); v.Health < 20 {
					if hits = append(hits, i); len(hits) == 1 {
						if away := math.Abs(victim.Body.Pos.X - was); away < 1.6 || away > 1.95 {
							t.Errorf("the first blow lands from %.2f blocks away", away)
						}
					}
				}
			}
			if len(hits) > 1 && hits[1]-hits[0] < strikePause {
				early++
			}
			for _, o := range []*entity.Entity{victim, e, horse} {
				b.exit(o, entity.Discarded)
			}
		}
		if early == 0 {
			t.Error("no rider hits again at the end of its way")
		}
	})
}

// TestRidersGoToTheirVictim has beings on mounts look for a way to somebody at each corner of a block. All of these ways end in that block.
func TestRidersGoToTheirVictim(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 164, 0.5)
		for _, name := range []string{"horse", "camel_husk", "pig"} {
			e, _ := b.put(name, 0.5, 64, 0.5)
			z, _ := b.put("zombie", 0.5, 64, 0.5)
			b.Mount(z, e)
			b.pass(1)
			for _, to := range []geom.Vec3{{X: 6.1, Y: 64, Z: 3.1}, {X: 6.9, Y: 64, Z: 3.1}, {X: 6.1, Y: 64, Z: 3.9}, {X: 6.9, Y: 64, Z: 3.9}} {
				th := b.shoreThought(z)
				th.bridles()
				th.mount.OnGround = true
				equal(t, name+" finds a way", th.walk(to, 1, 0), true)
				equal(t, fmt.Sprintf("the end of the way on a %s to %v", name, to), th.m.mind.way[len(th.m.mind.way)-1], blockAt(to))
			}
			b.exit(z, entity.Discarded)
			b.exit(e, entity.Discarded)
		}
	})
}
