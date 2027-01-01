package entities

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// brawl returns the ticks in which a being hits somebody who does not move, and those in which its arms go up or down.
func (b *lab) brawl(e, o *entity.Entity, ticks int) (hits, arms []int) {
	up := e.Flag(b.known.mobFlags, mobAngry)
	for n := 1; n <= ticks; n++ {
		b.setPlace(o, o.Body.Pos, geom.Rot{})
		b.SetHealth(o, 20)
		b.aimAt(e.Logic.(*Mob), o)
		b.audience.watchers = nil
		b.pass(1)
		if _, ok := last[*out.Animation](b.audience.watchers); ok {
			hits = append(hits, n)
		}
		if now := e.Flag(b.known.mobFlags, mobAngry); now != up {
			up, arms = now, append(arms, n)
		}
	}
	return hits, arms
}

func TestZombiesRaiseTheirArms(t *testing.T) {
	for name, ticks := range map[string][2]int{ // between two hits, and from a hit until the arms go up
		"zombie": {20, 11}, "husk": {20, 11}, "zombie_villager": {20, 11}, "drowned": {20, 11}, "zombified_piglin": {20, 11}, "frostbite": {30, 16},
	} {
		t.Run(name, func(t *testing.T) {
			inUndeadLabs(t, name, func(t *testing.T, b *lab) {
				b.join("Anna", 0.5, 64, 12.5)
				e, _ := b.put(name, 0.5, 64, 0.5)
				golem, m := b.put("iron_golem", 9.5, 64, 0.5)
				m.Still = true
				hits, arms := b.brawl(e, golem, 180)
				if len(hits) < 3 || len(arms) < 5 {
					t.Fatalf("it hits in %v and moves its arms in %v", hits, arms)
				}
				equal(t, "arms go up on the way", arms[0] < hits[0]-20, true)
				equal(t, "arms come down with each hit", [2]int{arms[1], arms[3]}, [2]int{hits[0], hits[1]})
				equal(t, "ticks until they go up", [2]int{arms[2] - hits[0], arms[4] - hits[1]}, [2]int{ticks[1], ticks[1]})
				equal(t, "ticks between two hits", [2]int{hits[1] - hits[0], hits[2] - hits[1]}, [2]int{ticks[0], ticks[0]})
			})
		})
	}
}

// TestFightsBegin: whenever a target comes within reach, they look every 20 ticks whether they can fight, and when they do they hit at once.
func TestFightsBegin(t *testing.T) {
	for _, name := range []string{"husk", "wither_skeleton", "cave_spider", "enderman", "endermite", "silverfish", "vindicator"} {
		t.Run(name, func(t *testing.T) {
			b := newPackLab(t, versions[len(versions)-1], &testSky{darkness: night})
			b.join("Anna", 0.5, 64, 12.5)
			golem, x := b.put("iron_golem", 1.6, 64, 0.5)
			x.Still = true
			late := 0
			for wait := range 20 {
				e, m := b.put(name, 0.5, 64, 0.5)
				calm := *m.kind
				calm.hunts, m.kind = nil, &calm // it has only the target that it is given
				calm.goals = slices.DeleteFunc(slices.Clone(calm.goals), func(g goal) bool { return g.name == "silverfish_merge_with_stone" })
				m.mind.idle = 1000 // it does not stroll
				b.pass(wait)
				hits, _ := b.brawl(e, golem, 60)
				if len(hits) == 0 {
					t.Fatal("it does not hit")
				}
				if want := 1 + (21-(wait+1)/2*2)%21; hits[0] != want {
					t.Logf("with a target after %d ticks it hits after %d, not %d", wait, hits[0], want)
					late++
				}
				b.exit(e, entity.Discarded)
			}
			if late > 4 { // some cannot see it in time, or are elsewhere by then
				t.Errorf("%d of 20 hit at another time", late)
			}
		})
	}
}

// TestWhoFightsOn: at the end of its way one kind of beings stops to fight until its next look, the other never does.
func TestWhoFightsOn(t *testing.T) {
	for name, on := range map[string]bool{
		"wither_skeleton": false, "vindicator": false, "enderman": false, "endermite": false, "silverfish": false, "skeleton": false,
		"wolf": true, "fox": true, "iron_golem": true, "ravager": true, "panda": true, "polar_bear": true,
	} {
		t.Run(name, func(t *testing.T) {
			b := newPackLab(t, versions[len(versions)-1], &testSky{darkness: night})
			b.join("Anna", 0.5, 64, 12.5)
			o, x := b.put("husk", 6.5, 69, 0.5)
			x.Still = true
			b.blocks.Fill(6, 64, 0, 6, 68, 0, "oak_planks") // silverfish hide in stone
			e, m := b.put(name, 0.5, 64, 0.5)
			b.pass(1)
			b.aimAt(m, o)
			_, ups := b.brawl(e, o, 200)
			if n := len(ups); on && n > 6 || !on && n < 10 { // now and then one cannot see it for too long
				t.Errorf("it begins and stops in %v", ups)
			}
		})
	}
}

// TestFightsOfThoseMadeYounger: a plugin that sets back the age of a being keeps it neither from fighting nor from being seen and heard.
func TestFightsOfThoseMadeYounger(t *testing.T) {
	b := newPackLab(t, versions[len(versions)-1], &testSky{darkness: night})
	b.join("Anna", 0.5, 64, 12.5)
	golem, x := b.put("iron_golem", 1.6, 64, 0.5)
	x.Still = true
	e, m := b.put("husk", 0.5, 64, 0.5)
	e.Age = 5000
	for _, when := range []string{"at first", "younger"} {
		if hits, _ := b.brawl(e, golem, 200); len(hits) < 9 {
			t.Errorf("%s: hits in %v", when, hits)
		}
		m.Fire = 199
		b.Douse(e)
		b.pass(hissEvery)
		m.mind.target = 0
		b.pass(5)
		e.Age, m.Fire, b.audience.near = 1, 199, nil
		b.Douse(e)
		equal(t, "heard "+when, b.heard("minecraft:entity.generic.extinguish_fire"), 1)
	}
}

// TestFightsThatGetNowhere: a husk that a villager is in the way of gives up and begins anew, with a hit at once. Up to 26.3 that takes
// longer the slower it is, since then it does so after 101 ticks.
func TestFightsThatGetNowhere(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 12.5)
		villager, x := b.put("villager", 9.5, 64, 0.5)
		x.Still = true
		for _, c := range []struct {
			speed    float64
			old, now [2]int
		}{{0.15, [2]int{426, 270}, [2]int{204, 122}}, {0.23, [2]int{341, 172}, [2]int{121, 102}}} {
			speed := c.speed
			// Ticks from the first hit to the first one out of turn, and to the next of these.
			var firsts, nexts []int
			for range 7 {
				e, m := b.put("husk", 0.5, 64, 0.5)
				m.SetBase(b.data.ID(attributes, "minecraft:movement_speed"), speed)
				hits, _ := b.brawl(e, villager, 1000)
				b.exit(e, entity.Discarded)
				var again []int
				for i := range hits[1:] {
					if hits[i+1]-hits[i] != strikePause {
						again = append(again, hits[i+1]-hits[0])
					}
				}
				if len(again) < 2 {
					t.Fatalf("at a speed of %v it hits in %v", speed, hits)
				}
				firsts, nexts = append(firsts, again[0]), append(nexts, again[1]-again[0])
			}
			slices.Sort(firsts)
			slices.Sort(nexts)
			first, next := firsts[3], nexts[3]
			if b.data.Version.Data > version263 {
				equal(t, fmt.Sprintf("hits out of turn at a speed of %v", speed), [2]int{first, next}, c.now)
			} else if first < c.old[0]-3 || first > c.old[0]+3 || next < c.old[1]-20 || next > c.old[1]+20 {
				t.Errorf("at a speed of %v it hits out of turn after %v, and again after %v ticks more, want about %v", speed, firsts, nexts, c.old)
			}
		}
	})
}

// TestLongWaysEndEarly: a husk that is on its way for long enough gives up, although nothing is in its way, and sets out anew.
func TestLongWaysEndEarly(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 12.5)
		villager, x := b.put("villager", 40.5, 64, 0.5)
		x.Still = true
		e, m := b.put("husk", 0.5, 64, 0.5)
		m.SetBase(b.data.ID(attributes, "minecraft:movement_speed"), 0.15)
		m.SetBase(b.data.ID(attributes, "minecraft:follow_range"), 64)
		b.aimAt(m, villager)
		set, ends := b.until("it sets out", 40, func() bool { return b.Walks(e) }), []int(nil)
		for n := range 700 {
			if b.pass(1); !b.Walks(e) {
				ends = append(ends, n+1)
				b.until("it goes on", 20, func() bool { return b.Walks(e) })
			}
		}
		if len(ends) != 1 || ends[0] < 590 || ends[0] > 600 {
			t.Errorf("it set out after %d ticks and stopped %v ticks later", set, ends)
		}
	})
}

// TestWaysAreShorterThanTheSight: only those who see less than 16 blocks far find longer ones.
func TestWaysAreShorterThanTheSight(t *testing.T) {
	for _, x := range []struct {
		sight float64
		steps int32
		want  int
	}{{12, 12, 12}, {15.5, 16, 15}, {16, 16, 15}, {16.5, 16, 16}, {20, 20, 19}, {20.5, 20, 20}} {
		b := newMeadow(t, nil)
		_, m := b.put("zombie", 0.9, 64, 0.5)
		prey, still := b.put("villager", float64(x.steps)+0.1, 64, 0.5)
		still.Still = true
		m.mind.idle = 1000 // it does not stroll
		m.SetBase(b.known.followRange, x.sight)
		b.until("it is on its way", 60, func() bool {
			b.aimAt(m, prey)
			return len(m.mind.way) > 0 && blockAt(m.mind.goal) == blockAt(prey.Body.Pos)
		})
		equal(t, fmt.Sprintf("steps of %d with a sight of %v", x.steps, x.sight), len(m.mind.way), x.want)
	}
}

// TestFightsAcrossAWall: whoever cannot get to its target raises its arms again and again, for two ticks each time.
func TestFightsAcrossAWall(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 12.5)
		golem, x := b.put("iron_golem", 6.5, 64, 0.5)
		x.Still = true
		b.blocks.Fill(3, 64, -20, 3, 68, 20, "stone")
		e, m := b.put("wither_skeleton", 2.5, 64, 0.5)
		var begins, lasts []int
		raised := false
		for i := range 300 {
			b.aimAt(m, golem)
			b.pass(1)
			now := e.Flag(b.known.mobFlags, mobAngry)
			if now && !raised {
				begins, lasts = append(begins, i), append(lasts, 0)
			}
			if raised = now; now {
				lasts[len(lasts)-1]++
			}
		}
		most := slices.Sorted(slices.Values(lasts)) // now and then it has walked away and comes back first
		if n := len(begins); n < 14 || n > 16 || most[0] != 2 || most[n/2] != 2 {
			t.Errorf("begins at %v, for %v ticks", begins, lasts)
		}
	})
}
