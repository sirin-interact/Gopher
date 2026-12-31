package entities

import (
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestLancers has beings that run at a cow with a spear, turn around and run again.
func TestLancers(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"piglin", "zombified_piglin"} {
			cow, c := b.put("cow", 0.5, 64, 7.5)
			c.Still = true
			e, m := b.put(name, 0.5, 64, 0.5)
			b.rearm(e, m, MainHand, b.stack("golden_spear", 1))
			from, to := lanceTimes(b.compoundPart(m.Gear[MainHand], kineticPart))
			if from <= 0 || to <= from {
				t.Fatalf("a spear hurts from %d to %d", from, to)
			}
			b.SetTarget(e, cow, ForOthers)
			x := m.Nature.(interface{ spear() *lance }).spear()
			hits, close, turns, late, longest := 0, math.Inf(1), 0, false, int32(0)
			left := false
			pauses, pause, away, was := 0, -1, false, int32(0) // since the spear was held out for too long
			for range 1200 {
				b.netherMoves(cow, geom.Vec3{X: 0.5, Y: 64, Z: 7.5})
				c.Health = 10
				b.pass(1)
				if was == to && x.held == 0 {
					pauses, pause, away = pauses+1, 0, false
				} else if pause++; was == 0 && x.held > 0 && pauses > 0 {
					if name == "piglin" && pause > 2 || name != "piglin" && !away && pause < lanceRests {
						t.Errorf("a %s holds the spear out again after %d ticks, was it away: %v", name, pause, away)
					}
				}
				was, away = x.held, away || x.leaves
				if c.Health < 10 {
					hits++
					late = late || x.held > 0 && x.held <= from
				}
				longest = max(longest, x.held)
				turns += int(switched(x.leaves && !left))
				left = x.leaves
				close = min(close, flat(e, cow))
				if x.held > 0 && !e.Flag(b.known.living, usesItem) {
					t.Fatal("nobody sees that it holds the spear out")
				}
			}
			if hits < 3 || turns < 3 || pauses < 2 || late || longest != to {
				t.Errorf("a %s hits %d times (too soon: %v), turns %d times, comes as close as %.1f and holds the spear out for %d of %d ticks", name, hits, late, turns, close, longest, to)
			}
			b.netherMoves(cow, geom.Vec3{X: 0.5, Y: 120, Z: 7.5}) // where an angry one does not find it again
			b.SetTarget(e, nil, Forgotten)
			b.pass(2)
			equal(t, "holds the spear out without a target", e.Flag(b.known.living, usesItem), false)
			b.clearNether()
		}
	})
}

// TestLanceHits measures the harm and the reach of a spear at some speed.
func TestLanceHits(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			what, spear string
			far, pace   float64
			ticks       int32
			hurts       bool
		}{
			{"in front", "golden_spear", 1.7, 0.2, 5, true}, {"a stronger one", "iron_spear", 1.7, 0.2, 5, true}, {"standing", "golden_spear", 1.7, 0, 5, false},
			{"too slow", "golden_spear", 1.7, 0.04, 5, false}, {"too far", "golden_spear", 3.2, 0.2, 5, false}, {"too long", "golden_spear", 1.7, 0.2, 400, false},
		} {
			villager, v := b.put("villager", 0.5, 64, 0.5+c.far)
			v.Still = true
			e, m := b.put("piglin", 0.5, 64, 0.5)
			m.Still = true
			b.rearm(e, m, MainHand, b.stack(c.spear, 1))
			about := b.compoundPart(m.Gear[MainHand], kineticPart)
			x := m.Nature.(*Piglin)
			x.held, x.pace = number(about, "delay_ticks", 0)+c.ticks, geom.Vec3{Z: c.pace}
			d := deed{n: float32(x.held)}
			was := v.Health
			lanceHits(b.Entities, e, m, &d)
			want := float32(0)
			if c.hurts {
				bare := m.Base(b.known.attackDamage)
				want = float32(bare + math.Floor(c.pace*perSecond*decimal(about, "damage_multiplier", 1)))
			}
			if got := was - v.Health; math.Abs(float64(got-want)) > 1e-4 {
				t.Errorf("%s: it loses %v, want %v", c.what, got, want)
			}
			if c.hurts {
				v.pause, was = 0, v.Health
				x.held += 5
				lanceHits(b.Entities, e, m, &deed{n: float32(x.held)})
				equal(t, "harm of the next ticks", v.Health, was)
				x.held, villager.Body.Vel = x.held+10, geom.Vec3{}
				lanceHits(b.Entities, e, m, &deed{n: float32(x.held)})
				equal(t, "it hurts again later", v.Health < was, true)
			}
			b.exit(villager, entity.Discarded)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestLanceRooms has rooms in the rock, where nobody gets as far away as they want to.
func TestLanceRooms(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"piglin", "zombified_piglin"} {
			for _, half := range []int32{2, 4} {
				b.blocks.Fill(-14, 64, -14, 14, 70, 14, "stone")
				b.blocks.Fill(-half, 64, -half, half, 67, half, "air")
				cow, c := b.put("cow", 0.5, 64, 0.5)
				c.Still = true
				e, m := b.put(name, 2.5, 64, 0.5)
				b.rearm(e, m, MainHand, b.stack("golden_spear", 1))
				b.SetTarget(e, cow, ForOthers)
				hits := 0
				for range 1200 {
					b.netherMoves(cow, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
					c.Health = 10
					b.pass(1)
					hits += int(switched(c.Health < 10))
				}
				if hits < 12 {
					t.Errorf("a %s hits %d times in a room of %d blocks", name, hits, 2*half+1)
				}
				b.clearNether()
			}
		}
	})
}

// TestLanceCrowds has groups that hunt a player who cannot be hurt. Those with spears hurt everybody in between. Zombified
// piglins strike back, piglins do not.
func TestLanceCrowds(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		now := int64(1000)
		b.env.Clock = func(*tick.Level) int64 { return now }
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		p.Invulnerable = true
		for _, c := range []struct {
			name        string
			spears, all int
			ticks       int
			least, most int // that are left
			turns       bool
		}{{"zombified_piglin", 2, 24, 600, 14, 23, true}, {"piglin", 1, 20, 300, 4, 17, false}} {
			var all []*entity.Entity
			for i := range c.all {
				e, m := b.put(c.name, float64(i%6*2)-4.5, 64, float64(i/6*2)+3.5)
				if i < c.spears {
					b.rearm(e, m, MainHand, b.stack("golden_spear", 1))
				}
				all = append(all, e)
			}
			b.netherHits(p.Entity, all[c.all-1], 1)
			turned := false
			for range c.ticks {
				now++
				b.netherMoves(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
				b.pass(1)
				for _, e := range all {
					at := TargetOf(e)
					turned = turned || alive(e) && at != 0 && at != p.ID
				}
			}
			if left := len(b.of(c.name)); left < c.least || left > c.most || turned != c.turns {
				t.Errorf("%d of %d are left of a group of %ss, does one hunt another: %v", left, c.all, c.name, turned)
			}
			b.clearNether()
		}
	})
}

// TestLanceStruck has somebody who hunts a player because others told it to, or because the player hit it, and whom a spear hurts then.
func TestLanceStruck(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 6.5)
		p.Invulnerable = true
		for _, c := range []struct {
			name      string
			own, turn bool
		}{{"zombified_piglin", false, true}, {"zombified_piglin", true, false}, {"piglin", false, false}} {
			by, _ := b.put(c.name, 4.5, 64, 0.5)
			e, m := b.put(c.name, 0.5, 64, 0.5)
			if c.own {
				b.netherHits(p.Entity, e, 1)
			} else {
				b.SetTarget(e, p.Entity, ForOthers)
			}
			b.pass(2)
			equal(t, "target at first", m.mind.target, p.ID)
			b.netherHits(by, e, 1)
			b.pass(2)
			want := p.ID
			if c.turn {
				want = by.ID
			}
			equal(t, fmt.Sprintf("%+v: target after the spear", c), m.mind.target, want)
			b.clearNether()
		}
	})
}

// TestLanceBlows looks at what a spear does besides the harm, and at one that a wall holds back.
func TestLanceBlows(t *testing.T) {
	inTheNether(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			what                  string
			pace                  float64
			ticks                 int32
			wall                  bool
			hurts, pushes, throws bool
		}{
			{what: "at once", pace: 0.2, ticks: 5, hurts: true, pushes: true, throws: true},
			{what: "too slow to throw somebody off", pace: 0.08, ticks: 5, hurts: true, pushes: true},
			{what: "too late to throw somebody off", pace: 0.2, ticks: 100, hurts: true, pushes: true},
			{what: "too late to push", pace: 0.2, ticks: 200, hurts: true},
			{what: "through a wall", pace: 0.2, ticks: 5, wall: true},
		} {
			for _, rides := range []bool{false, true} {
				victim, v := b.put("villager", 0.5, 64, 2.2)
				v.Still = true
				if rides {
					pig, _ := b.put("pig", 0.5, 64, 2.2)
					b.Seat(victim, pig)
				}
				if c.wall {
					b.blocks.Fill(0, 64, 1, 0, 66, 1, "stone")
				}
				e, m := b.put("piglin", 0.5, 64, 0.5)
				b.rearm(e, m, MainHand, b.stack("golden_spear", 1))
				x := m.Nature.(*Piglin)
				x.held, x.pace = number(b.compoundPart(m.Gear[MainHand], kineticPart), "delay_ticks", 0)+c.ticks, geom.Vec3{Z: c.pace}
				was := v.Health
				lanceHits(b.Entities, e, m, &deed{n: float32(x.held)})
				equal(t, c.what+": it hurts", v.Health < was, c.hurts)
				if rides {
					equal(t, c.what+": it throws off", victim.Vehicle == 0, c.throws)
				} else {
					push := 0.0
					if c.pushes {
						push = hitPush
					}
					if got := victim.Body.Vel.Z; math.Abs(got-push) > 1e-6 {
						t.Errorf("%s: it pushes with %v, want %v", c.what, got, push)
					}
				}
				b.blocks.Fill(0, 64, 1, 0, 66, 1, "air")
				b.clearNether()
			}
		}
	})
}
