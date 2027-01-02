package encounters

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// dragonGuest is a player whom nothing hurts.
func dragonGuest(b *lab, at geom.Vec3) *entities.Player {
	p := b.join("Anna", at)
	p.Abilities.Invulnerable = true
	return p
}

func dragonFar(a, b geom.Vec3) float64 { return math.Hypot(a.X-b.X, a.Z-b.Z) }

// A dragon never leaves its land, never gets stuck, and does everything that it can do.
func TestDragonsFlyOn(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		seen, aside, late := map[int32]int{}, 0, 0
		for seed := range uint64(4) {
			r := rand.New(rand.NewPCG(seed, 9))
			b.s.rand = rand.New(rand.NewPCG(seed, 3))
			p := dragonGuest(b, at(0.5, 64, 9.5))
			e := b.s.newDragon(b.land, at(0.5, 128, 0.5))
			since, was, places, heights := 0, dragonPhase(e), int32(0), []float64(nil)
			for range 8000 {
				from, yaw := e.Body.Pos, e.Body.Rot.Yaw
				if b.pass(1); r.IntN(500) == 0 {
					far := []float64{30, 200}[r.IntN(2)]
					b.carry(p, b.land, at((r.Float64()-0.5)*far, 64, (r.Float64()-0.5)*far))
				}
				if far := dragonFar(e.Body.Pos, at(0, 0, 0)); !(far < 160) || !(e.Body.Pos.Y > 40 && e.Body.Pos.Y < 200) {
					b.t.Fatalf("seed %d: in phase %d it is %+v", seed, was, e.Body)
				}
				if math.Abs(math.Remainder(float64(e.Body.HeadYaw-e.Body.Rot.Yaw), 360)) > 75.01 {
					late++
				}
				if b.s.known.dives { // from 26.4 on the head follows in the tick of the turn, before that a tick later
					yaw = e.Body.Rot.Yaw
				}
				if off := math.Abs(math.Remainder(float64(e.Body.HeadYaw-yaw), 360)); off > 75.01 {
					b.t.Fatalf("seed %d: in phase %d the head is %v degrees aside", seed, was, off)
				} else if off > 74.99 {
					aside++
				}
				heights = append(heights, from.Y)
				if now := len(heights); now > 11 {
					rise, bow := (heights[now-6]-heights[now-11])*10*math.Pi/180, heights[now-1]-heights[now-6]
					if head := b.s.shapeDragon(b.land, e)[dragonHead]; math.Abs(head.Min.Y-(e.Body.Pos.Y+1+6.5*math.Sin(rise)-bow)) > 1e-6 {
						b.t.Fatalf("seed %d: in phase %d its head is at %v, it is at %v after %v", seed, was, head.Min.Y, e.Body.Pos.Y, heights[now-11:])
					}
				}
				now, m := dragonPhase(e), b.land.dragons.mind(e)
				if went := apart(e.Body.Pos, from); went > 3 || dragonSits(now) && went != 0 {
					b.t.Fatalf("seed %d: it flies %v blocks in a tick of phase %d", seed, went, now)
				}
				if since++; now != was || places != m.places {
					since, was, places = 0, now, m.places
				}
				if seen[now]++; since > 900 {
					b.t.Fatalf("seed %d: it is stuck at %v in phase %d", seed, e.Body.Pos, now)
				}
			}
			b.ents.Erase(e, entities.Erased)
			b.leave(p)
		}
		if aside < 1000 || (late < 1000) != b.s.known.dives {
			b.t.Errorf("the body drags the head along in %d ticks, in %d of them later", aside, late)
		}
		for phase := range dragonDying {
			if seen[phase] == 0 {
				b.t.Errorf("no phase %d in %v", phase, seen)
			}
		}
	})
}

// A dragon sits where it comes down, within a block of the middle, and keeps its speed until it takes off.
func TestDragonsLandFromEverywhere(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		r, perch := rand.New(rand.NewPCG(5, 5)), b.s.dragonLanding(b.land)
		slowest := 0
		for range 60 {
			start := at(r.Float64()*160-80, 70+r.Float64()*50, r.Float64()*160-80)
			e := b.summon("ender_dragon", start, "{DragonPhase:3}")
			e.Body.Rot.Yaw = r.Float32()*360 - 180
			last := e.Body
			ticks := b.until("it sits on its perch", dragonGivesUp, func() bool {
				if dragonPhase(e) == dragonLooks {
					return true
				}
				last = e.Body
				return false
			})
			if slowest = max(slowest, ticks); apart(e.Body.Pos, perch) >= dragonTouches || e.Body.Pos != last.Pos || e.Body.Vel != last.Vel {
				b.t.Errorf("from %v it lands at %v with %v, after %+v", start, e.Body.Pos, e.Body.Vel, last)
			}
			b.ents.Erase(e, entities.Erased)
		}
		if slowest > 900 {
			b.t.Errorf("a landing takes %d ticks", slowest)
		}
	})
}

// dragonStory lets a dragon go on and returns the phases that it goes through until one of them.
func dragonStory(b *lab, e *entity.Entity, last int32) (list []int32) {
	b.t.Helper()
	list = append(list, dragonPhase(e))
	b.until("the last phase", 3000, func() bool {
		if now := dragonPhase(e); now != list[len(list)-1] {
			list = append(list, now)
		}
		return list[len(list)-1] == last
	})
	return list
}

func TestDragonsOnTheirPerchGoOn(t *testing.T) {
	const looks, roars, breathes, off = dragonLooks, dragonRoars, dragonBreathes, dragonTakesOff
	eachDragonLand(t, func(b *lab) {
		perch := b.s.dragonLanding(b.land)
		for _, c := range []struct {
			what       string
			who        geom.Vec3
			act        func(p *entities.Player)
			difficulty uint8
			last       int32
			want       []int32
			ticks      int
		}{
			{"somebody is near", at(0.5, 64, 12.5), nil, normal, off, []int32{looks, roars, breathes, looks, roars, breathes, looks, roars, breathes, looks, roars, breathes, off}, 4 * (25 + 40 + 199)},
			{"somebody is near in peaceful", at(0.5, 64, 12.5), nil, peaceful, off, []int32{looks, roars, breathes, looks, roars, breathes, looks, roars, breathes, looks, roars, breathes, off}, 4 * (25 + 40 + 199)},
			{"somebody is far away in peaceful", at(0.5, 64, 60.5), nil, peaceful, dragonCircles, []int32{looks, dragonCharges, dragonCircles}, 0},
			{"somebody is far away", at(0.5, 64, 60.5), nil, normal, dragonCircles, []int32{looks, dragonCharges, dragonCircles}, 0},
			{"somebody is just close enough to be seen", at(0.5, 64, 127), nil, normal, dragonCircles, []int32{looks, dragonCharges, dragonCircles}, 0},
			{"somebody is too far away to be seen", at(0.5, 64, 130), nil, normal, off, []int32{looks, off}, 99},
			{"somebody is behind a wall", at(0.5, 64, 60.5), func(*entities.Player) { b.fill(-20, 64, 40, 20, 80, 40, "bedrock") }, normal, off, []int32{looks, off}, 99},
			{"somebody is creative", at(0.5, 64, 12.5), func(p *entities.Player) { p.Mode = entities.Creative }, normal, off, []int32{looks, off}, 99},
			{"nobody is there", at(0.5, 64, 160.5), nil, normal, off, []int32{looks, off}, 99},
		} {
			b.difficulty, b.news = c.difficulty, nil
			p := dragonGuest(b, c.who)
			if c.act != nil {
				c.act(p)
			}
			e := b.summon("ender_dragon", perch, "{DragonPhase:6}")
			start := b.s.now
			if got := dragonStory(b, e, c.last); !slices.Equal(got, c.want) {
				b.t.Errorf("%s: %v", c.what, got)
			}
			if ticks := int(b.s.now - start); c.ticks > 0 && ticks != c.ticks+1 {
				b.t.Errorf("%s: it takes %d ticks", c.what, ticks)
			}
			if n := len(b.sounds("entity.ender_dragon.growl")); n != 0 { // clients make them
				b.t.Errorf("%s: it growls %d times", c.what, n)
			}
			b.ents.Erase(e, entities.Erased)
			b.leave(p)
			b.fill(-20, 64, 40, 20, 80, 40, "air")
		}
	})
}

// A dragon on its perch charges at the closest player whom it sees, not at a closer one who is hidden.
func TestWhomDragonsChargeAt(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		b.fill(-20, 64, 30, 20, 80, 30, "bedrock")
		b.join("Anna", at(0.5, 64, 40.5)) // behind the wall
		b.join("Bert", at(0.5, 64, -99.5))
		seen := b.join("Carl", at(0.5, 64, -87.5))
		e := b.summon("ender_dragon", b.s.dragonLanding(b.land), "{DragonPhase:6}")
		if b.pass(dragonWaits + 1); dragonPhase(e) != dragonCharges || b.land.dragons.mind(e).goal != seen.Body.Pos {
			b.t.Errorf("in phase %d it flies to %v", dragonPhase(e), b.land.dragons.mind(e).goal)
		}
	})
}

// A dragon goes on to sit wherever it is, and comes back in the end.
func TestDragonsThatWereCarriedAway(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		for _, c := range []struct {
			what string
			act  func(e *entity.Entity)
		}{
			{"it was carried away", func(e *entity.Entity) {
				b.ents.Move(e, entities.Place{Level: b.land.Level, Pos: at(-40, 90, 30)})
			}},
			{"its perch has grown", func(*entity.Entity) { b.fill(0, 64, 0, 0, 73, 0, "bedrock") }},
		} {
			e := dragonIn(b, dragonLooks, b.s.dragonLanding(b.land), "")
			c.act(e)
			where := e.Body.Pos
			if b.pass(dragonWaits - 1); dragonPhase(e) != dragonLooks || e.Body.Pos != where {
				b.t.Errorf("%s: it is at %v in phase %d", c.what, e.Body.Pos, dragonPhase(e))
			}
			if b.pass(1); dragonPhase(e) != dragonTakesOff {
				b.t.Errorf("%s: it is in phase %d in the end", c.what, dragonPhase(e))
			}
			b.s.setDragonPhase(e, dragonLands)
			b.until("it is back after "+c.what, dragonGivesUp, func() bool { return dragonPhase(e) == dragonLooks })
			if perch := b.s.dragonLanding(b.land); apart(e.Body.Pos, perch) >= dragonTouches {
				b.t.Errorf("%s: it sits at %v, not at %v", c.what, e.Body.Pos, perch)
			}
			b.ents.Erase(e, entities.Erased)
		}
	})
}

// A dragon that charges gets there from wherever it flies and however fast, also to somebody far above or below it. It does not wait
// for land that does not run.
func TestDragonsChargeFromEverywhere(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		r := rand.New(rand.NewPCG(6, 6))
		p := dragonGuest(b, at(0.5, 64, 0.5))
		e := dragonIn(b, dragonCircles, at(0.5, 80, 0.5), "")
		for range 1000 {
			b.carry(p, b.land, e.Body.Pos.Plus(at(r.Float64()*40-20, 64+r.Float64()*60-e.Body.Pos.Y, r.Float64()*40-20)))
			b.s.setDragonPhase(e, dragonCharges)
			b.until("it is there", dragonGivesUp, func() bool { return dragonPhase(e) != dragonCharges })
			if r.IntN(3) == 0 {
				b.ents.Move(e, entities.Place{Level: b.land.Level, Pos: at(0.5, 80, 0.5)})
			}
		}
	})
}

// Outside of the End a dragon lives in the middle of the world, too.
func TestDragonsElsewhere(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.set(0, 70, 0, "stone")
		dragonGuest(b, at(20.5, 64, -20.5))
		e := b.summon("ender_dragon", at(90.5, 80, -80.5), "{DragonPhase:0}")
		b.until("it is close", 2000, func() bool { return dragonFar(e.Body.Pos, at(0.5, 0, 0.5)) < 40 })
		for range 3000 {
			if b.pass(1); dragonFar(e.Body.Pos, at(0.5, 0, 0.5)) > 100 {
				b.t.Fatalf("it is at %v", e.Body.Pos)
			}
		}
		b.rules["minecraft:mob_griefing"] = 0
		b.set(0, 70, 0, "stone")
		b.s.setDragonPhase(e, dragonLands)
		b.until("it has landed", dragonGivesUp, func() bool { return dragonPhase(e) == dragonLooks })
		if apart(e.Body.Pos, at(0.5, 71, 0.5)) >= dragonTouches {
			b.t.Errorf("it lands at %v", e.Body.Pos)
		}
	})
}

// A plugin chooses where a dragon lands.
func TestDragonsLandForPlugins(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.rules["minecraft:mob_griefing"] = 0
		there := at(20.5, 64, 0.5)
		e := b.summon("ender_dragon", at(40.5, 80, 0.5), "{DragonPhase:0}")
		if b.s.SetPodium(e, &there); *b.s.Podium(e) != there {
			b.t.Fatalf("it lands at %v", b.s.Podium(e))
		}
		b.s.setDragonPhase(e, dragonLands)
		b.until("it has landed", dragonGivesUp, func() bool { return dragonPhase(e) == dragonLooks })
		if apart(e.Body.Pos, there) >= dragonTouches {
			b.t.Errorf("it is at %v", e.Body.Pos)
		}
		cow := b.summon("cow", at(0.5, 64, 0.5), "{}")
		if !b.s.SetPodium(e, nil) || b.s.Podium(e) != nil || b.s.SetPodium(cow, &there) || b.s.Limbs(cow) != nil || len(b.s.Limbs(e)) != len(dragonLimbs) {
			b.t.Error("a podium stays, or a cow has one")
		}
	})
}

// Where nothing runs a dragon waits.
func TestDragonsWaitForTheirLand(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		dragonGuest(b, at(0.5, 64, 12.5))
		for phase := range dragonHovers + 1 {
			e := dragonIn(b, phase, at(24, 90, 8), "")
			b.asleep = true
			body, health, was := e.Body, dragonHealth(e), dragonPhase(e)
			if b.pass(20); e.Body.Pos != body.Pos || dragonHealth(e) != health || dragonPhase(e) != was {
				b.t.Errorf("phase %d: it goes on to %v in phase %d", phase, e.Body.Pos, dragonPhase(e))
			}
			b.asleep = false
			b.ents.Erase(e, entities.Erased)
		}
		// The rest of the land sleeps, so it turns around at the edge.
		for x := int32(-labSize); x <= labSize; x++ {
			for z := int32(-labSize); z <= labSize; z++ {
				b.inactive[geom.ChunkPos{X: x, Z: z}] = max(x, -x, z, -z) > 1
			}
		}
		e := dragonIn(b, dragonCircles, at(0.5, 90, 0.5), "")
		b.summon("end_crystal", at(0.5, 100, 0.5), "")
		b.until("it has flown on", 10000, func() bool { return b.land.dragons.mind(e).places >= 10 })
	})
}

// The phase is all that is left of what a dragon was doing.
func TestDragonsGoOnAfterARestart(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		dragonGuest(b, at(0.5, 64, 12.5))
		for phase := range dragonHovers + 1 {
			start := at(24, 90, 8)
			if dragonSits(phase) {
				start = b.s.dragonLanding(b.land)
			}
			e := dragonIn(b, phase, start, "")
			b.pass(3)
			was := dragonPhase(e)
			b.restart()
			if e = onlyDragon(b); dragonPhase(e) != was {
				b.t.Errorf("phase %d after a restart in phase %d", dragonPhase(e), was)
			}
			b.people["Anna"].Abilities.Invulnerable = true
			if b.pass(1); !entities.LivingOf(e).Aloof {
				b.t.Error("it pushes others")
			}
			if phase != dragonHovers {
				b.until(fmt.Sprintf("it does something else than %d", was), 2000, func() bool { return dragonPhase(e) != was || entities.LivingOf(e).Dead() })
			}
			b.ents.Erase(e, entities.Erased)
			b.pass(1)
		}
	})
}

// What a dragon cannot do it gives up after a while.
func TestDragonsGiveUp(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		dragonGuest(b, at(0.5, 64, -20.5))
		for x := int32(-labSize); x <= labSize; x++ {
			for z := int32(-labSize); z <= labSize; z++ {
				b.inactive[geom.ChunkPos{X: x, Z: z}] = geom.ChunkPos{X: 3, Z: 3} != geom.ChunkPos{X: x, Z: z}
			}
		}
		for _, c := range []struct{ phase, next, ticks int32 }{
			{dragonStrafes, dragonCircles, dragonGivesUp}, {dragonApproaches, dragonLands, dragonGivesUp}, {dragonLands, dragonTakesOff, dragonGivesUp},
			{dragonDying, dragonDying, dragonDiesAfter},
		} {
			e := b.summon("ender_dragon", at(56.5, 90, 56.5), "{DragonPhase:10}")
			b.land.dragons.mind(e).target = b.people["Anna"].ID
			b.s.setDragonPhase(e, c.phase)
			ticks := b.until("it gives up", dragonGivesUp+1, func() bool { return dragonPhase(e) != c.phase || entities.LivingOf(e).Dead() })
			if dragonPhase(e) != c.next || ticks != int(c.ticks) || entities.LivingOf(e).Dead() != (c.phase == dragonDying) {
				b.t.Errorf("after %d ticks of phase %d it is in phase %d", ticks, c.phase, dragonPhase(e))
			}
			b.ents.Erase(e, entities.Erased)
		}
		clear(b.inactive)
		e := b.summon("ender_dragon", at(0.5, 240, 0.5), "{DragonPhase:9}")
		if b.pass(1); !entities.LivingOf(e).Dead() {
			b.t.Error("it flies home from far away")
		}
	})
}

// TestPluginsSendDragons sets what clients see, as plugins do, also before the first tick of a dragon.
func TestPluginsSendDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		dragonGuest(b, at(0.5, 64, -20.5))
		e := must(b.ents.Load(being("minecraft:ender_dragon", at(0.5, 90, 0.5), 0)))
		send := func(to, want int32) {
			b.t.Helper()
			e.SetInt(b.s.known.phase, to)
			b.pass(1)
			if shown, _ := e.Meta[b.s.known.phase].(int32); dragonPhase(e) != want || shown != want {
				b.t.Errorf("sent to phase %d it is in phase %d and shows %d", to, dragonPhase(e), shown)
			}
		}
		if err := b.ents.Enter(e, b.land.Level); err != nil {
			b.t.Fatal(err)
		}
		send(dragonCircles, dragonCircles)
		send(dragonApproaches, dragonApproaches)
		send(dragonHovers, dragonHovers)
		send(dragonHovers+1, dragonHovers)
		extra(e).Put(dragonPhaseKey, dragonCircles) // by the command
		if b.pass(1); dragonPhase(e) != dragonCircles {
			b.t.Errorf("a command leads to phase %d", dragonPhase(e))
		}
	})
}

// Peaceful changes nothing in what a dragon does.
func TestDragonsInPeace(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		b.difficulty = peaceful
		p := dragonGuest(b, at(0.5, 64, 60.5))
		for _, phase := range []int32{dragonStrafes, dragonCharges} {
			e := b.summon("ender_dragon", at(0.5, 90, 0.5), "")
			b.land.dragons.mind(e).target = p.ID
			b.s.setDragonPhase(e, phase)
			if b.pass(20); dragonPhase(e) != phase {
				b.t.Errorf("from phase %d to %d", phase, dragonPhase(e))
			}
			b.ents.Erase(e, entities.Erased)
		}
	})
}

// The more crystals of the fight there are the less often a dragon does something else than circling. It hunts somebody near the
// fountain more often than others, and nobody who is creative.
func TestWhatCirclingDragonsDo(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		p := dragonGuest(b, at(0.5, 64, 40.5))
		b.pass(30)
		e := dragonIn(b, dragonCircles, at(0.5, 90, 0.5), ",NoAI:1b")
		for _, c := range []struct {
			what                  string
			crystals              int
			far                   float64
			creative              bool
			difficulty            uint8
			lands, strafes, turns float64
		}{
			{"far away", 0, 40.5, false, normal, 1. / 3, 1. / 3, 1. / 24}, {"near", 0, 9.5, false, normal, 1. / 3, 1. / 2, 1. / 48}, {"in peace", 0, 9.5, false, peaceful, 1. / 3, 1. / 2, 1. / 48},
			{"creative", 0, 9.5, true, normal, 1. / 3, 0, 1. / 12}, {"with crystals", 7, 40.5, false, normal, 0.1, 0.1, 0.1},
		} {
			b.difficulty = c.difficulty
			for _, x := range b.all("end_crystal") {
				b.ents.Erase(x, entities.Erased)
			}
			for i := range c.crystals {
				b.summon("end_crystal", at(float64(endSpikes[i].X)+0.5, 80, float64(endSpikes[i].Z)+0.5), "")
			}
			b.summon("end_crystal", at(100, 64, 100), "") // does not count
			b.carry(p, b.land, at(0.5, 64, c.far))
			if b.pass(1); c.creative {
				p.Mode = entities.Creative
			}
			m, did, turns := b.land.dragons.mind(e), map[int32]int{}, 0
			const decisions = 10000
			for range decisions {
				was := m.back
				m.timer, m.goal, m.way = 2, e.Body.Pos, nil
				did[b.s.circleDragon(b.land, e, m)]++
				if m.back != was {
					turns++
				}
			}
			p.Mode = entities.Survival
			for what, x := range map[string][2]float64{"lands": {float64(did[dragonApproaches]), c.lands}, "strafes": {float64(did[dragonStrafes]), c.strafes}, "turns": {float64(turns), c.turns}} {
				if share := x[0] / decisions; math.Abs(share-x[1]) > 0.02 {
					b.t.Errorf("%s it %s in %.3f of all cases instead of %.3f", c.what, what, share, x[1])
				}
			}
		}
	})
}

// A dragon hunts who is the closest to the podium, also when somebody else is closer to itself.
func TestWhomDragonsStrafe(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		b.join("Anna", at(140.5, 64, 0.5))
		b.join("Bert", at(0.5, 64, 60.5))
		e := dragonIn(b, dragonCircles, at(130.5, 90, 0.5), ",NoAI:1b")
		m := b.land.dragons.mind(e)
		for range 200 {
			m.timer, m.goal, m.way, m.target = 2, e.Body.Pos, nil, 0
			if b.s.circleDragon(b.land, e, m) == dragonStrafes && m.target != b.people["Bert"].ID {
				b.t.Fatal("it hunts who is close to it")
			}
		}
		b.leave(b.people["Bert"])
		b.leave(b.people["Anna"])
		b.join("Carl", at(200.5, 64, 0.5))
		b.pass(1)
		for range 200 {
			m.timer, m.goal, m.way = 2, e.Body.Pos, nil
			if b.s.circleDragon(b.land, e, m) == dragonStrafes {
				b.t.Fatal("it hunts somebody far from the podium")
			}
		}
	})
}

// A dragon flies from one place to the next, inside of the ring only when it is closer that way.
func TestTheWaysOfDragons(t *testing.T) {
	names := "0123456789xyABCDEFGHabcd"
	ring := &dragonRing{}
	for i, x := range dragonPlaces {
		high := map[byte]float64{'0': 75, '1': 74, '4': 74, '5': 75, '6': 76, '7': 74, 'y': 75, 'A': 100, 'B': 75, 'D': 75, 'E': 106, 'F': 75, 'H': 74}[names[i]] // measured
		ring.at[i] = at(float64(x.X), max(high, 73), float64(x.Z))
	}
	// Seen on the official server, first with crystals and then without.
	for first, ways := range map[int][]string{
		0:           {"EDC3", "yHdF76", "01BbD5", "cdHy", "5DcdHx", "2BadG9", "9GdcD4", "9GdaB2", "1BadF8", "adF7", "yHdcD4"},
		dragonOuter: {"AB", "BA", "DE", "HG", "aB", "acE", "cbB", "dcE", "Aad", "bD", "0AabD", "0AadF", "0AacE"},
	} {
		ring.first = first
		for _, want := range ways {
			got := want[:1]
			for _, x := range ring.way(strings.Index(names, want[:1]), strings.Index(names, want[len(want)-1:])) {
				got += names[slices.Index(ring.at[:], x):][:1]
			}
			if got != want {
				t.Errorf("it flies %s, not %s", got, want)
			}
		}
	}
}

// A place is above the ground there, and a dragon goes on from the closest one.
func TestTheRingOfDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		b.set(40, 90, 0, "stone")
		if ring := b.s.dragonRing(b.land); ring.at[dragonOuter] != at(40, 106, 0) || ring.at[dragonOuter+2].Y < dragonLowest || ring.first != dragonOuter {
			b.t.Errorf("the ring is %v", ring)
		}
		b.set(40, 90, 0, "air")
		e := dragonIn(b, dragonHovers, at(-3.5, 80, 38.5), "")
		m, on, back := &dragonMind{}, 0, 0
		for range 400 {
			m.back = true
			b.s.roundDragon(b.land, e, m)
			if m.goal.Y < dragonLowest || m.goal.X != math.Floor(m.goal.X) || m.goal.Z != math.Floor(m.goal.Z) {
				b.t.Fatalf("it flies to %v", m.goal)
			}
			if m.back && m.goal.X == -29 && m.goal.Z == 28 {
				on++
			} else if !m.back && m.goal.X != -29 {
				back++
			}
		}
		if on < 320 || on > 380 || on+back != 400 {
			b.t.Errorf("it goes on around the ring in %d of 400 cases", on)
		}
		if ring := b.s.dragonRing(b.land); ring.next(0, -1) != 15 || ring.next(0, 1) != 17 { // for one that is far away
			b.t.Errorf("from the first place of the outer ring it flies to %d and %d", ring.next(0, -1), ring.next(0, 1))
		}
		for x, lost := range map[float64]bool{-168: false, -175.5: true} { // 128 and 135.5 blocks from the closest place
			if place := b.s.dragonRing(b.land).closest(at(x, 73, 0)); (place == 0) != lost {
				b.t.Errorf("from %v it flies on from place %d", x, place)
			}
		}
		for i, x := range [][2]float64{{-52, 29}, {-60, 0}, {-52, -30}} { // outside while there are crystals
			ring := b.s.dragonRing(b.land)
			ring.first = 0
			if got := dragonPlaces[ring.next(ring.closest(at(-60, 60, 0.5)), i-1)]; float64(got.X) != x[0] || float64(got.Z) != x[1] {
				b.t.Errorf("%d places on it flies to %v", i-1, got)
			}
		}
	})
}

// A hit pushes a dragon that flies for a moment, but does not change where to.
func TestHitsPushDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 90.5))
		for phase, pushed := range map[int32]bool{dragonCircles: true, dragonHovers: b.s.known.drifts} {
			e := dragonIn(b, phase, at(30.5, 90, 0.5), "")
			b.pass(5)
			m := b.land.dragons.mind(e)
			places, back, goal, v, start := m.places, m.back, m.goal, e.Body.Vel, e.Body.Pos
			away := start.Minus(p.Body.Pos)
			away.Y = 0
			away = away.Times(0.4 / length(away))
			b.hit(p, e, 8)
			if m.places != places || m.back != back || m.goal != goal {
				b.t.Errorf("phase %d: from place %d and %v it flies to %d and %v", phase, places, goal, m.places, m.goal)
			}
			b.pass(1)
			went, want := e.Body.Pos.Minus(start).Minus(v), geom.Vec3{}
			if pushed {
				want = away.Minus(at(v.X, 0, v.Z).Times(0.5))
			}
			if apart(went, want) > 0.13 {
				b.t.Errorf("phase %d: it is pushed by %v instead of %v", phase, went, want)
			}
			b.ents.Erase(e, entities.Erased)
		}

		e := dragonIn(b, dragonLooks, at(30.5, 90, 0.5), "")
		start := e.Body.Pos
		b.hit(p, e, 8)
		if b.pass(3); e.Body.Pos != start {
			b.t.Errorf("a sitting dragon is pushed from %v to %v", start, e.Body.Pos)
		}
	})
}

// A dragon that hovers flies in small rounds about the place where it began. The numbers are from the official server.
func TestDragonsHover(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		b.fill(-12, 63, -12, 28, 63, 28, "end_stone")
		start := at(8.5, 64, 8.5)
		e := b.summon("ender_dragon", start, "{DragonPhase:10,Rotation:[90f,0f]}")
		seen := map[int]geom.Vec3{ // x and z, and in the middle where it looks
			3: at(8.500738, 86.775, 8.502699), 4: at(8.460143, 80.796, 8.509560), 5: at(8.473995, 75.737, 8.503268), 6: at(8.532344, 72.168, 8.482759),
		}
		first := e.Age
		for e.Age-first < 60 {
			b.pass(1)
			if want, ok := seen[int(e.Age-first)]; ok && (dragonFar(e.Body.Pos, want) > 1e-4 || math.Abs(float64(e.Body.Rot.Yaw)-want.Y) > 0.01) {
				b.t.Errorf("after %d ticks it is at %v and looks to %v, not %v", e.Age-first, e.Body.Pos, e.Body.Rot.Yaw, want)
			}
			if dragonFar(e.Body.Pos, start) > 0.5 || e.Body.Pos.Y != 64 {
				b.t.Fatalf("it flies away to %v", e.Body.Pos)
			}
		}
		b.ents.Erase(e, entities.Erased)

		start = at(8.5, 80, 8.5) // in the air, and with its goal right behind it
		e = b.summon("ender_dragon", start, "{DragonPhase:10,Rotation:[0f,0f]}")
		if b.pass(4); dragonFar(e.Body.Pos, start.Plus(at(0.015665, 0, 0.067709))) > 1e-4 || math.Abs(float64(e.Body.Rot.Yaw)+9.2039) > 0.01 {
			b.t.Errorf("after 4 ticks it is at %v and looks to %v", e.Body.Pos, e.Body.Rot.Yaw)
		}
	})
}

// The ground slows a dragon that hovers just above it, but not one that charges there.
func TestTheGroundSlowsDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		b.fill(-12, 63, -12, 28, 63, 28, "end_stone")
		b.join("Anna", at(40.5, 64, 8.5))
		for phase, slow := range map[int32]bool{dragonHovers: true, dragonLooks: true, dragonCharges: false, dragonCircles: false} {
			e := dragonIn(b, phase, at(8.5, 64, 8.5), "")
			if m := b.land.dragons.mind(e); m.stuck != slow {
				b.t.Errorf("phase %d: slowed %t", phase, m.stuck)
			}
			b.ents.Erase(e, entities.Erased)
		}
	})
}

// A dragon on its perch turns to who stands beside it, the faster the closer they are to its head, and spins on when it lands in a
// turn. The numbers are from the official server, where one that is summoned on its perch begins a tick later.
func TestSittingDragonsTurn(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		turns := func(what string, e *entity.Entity, seen map[int]float64) {
			for tick := range 20 {
				b.pass(1)
				if want, ok := seen[tick+1]; ok && math.Abs(math.Remainder(float64(e.Body.Rot.Yaw)-want, 360)) > 0.05 {
					b.t.Errorf("%s: after %d ticks it looks to %v, not %v", what, tick+1, e.Body.Rot.Yaw, want)
				}
			}
			b.ents.Erase(e, entities.Erased)
		}
		start := at(8.5, 80, 8.5)
		for _, c := range []struct {
			aside, far float64
			seen       map[int]float64
		}{
			{9.4, 15, map[int]float64{1: 90, 20: 90}},
			{9.55, 9, map[int]float64{1: 91.558, 20: 91.558}},
			{12, 19, map[int]float64{1: 90.074, 5: 90.782, 10: 92.092, 20: 92.646}},
			{60, 8, map[int]float64{1: 91.005, 5: 102.104, 10: 130.21, 20: 148.597}},
			{150, 10, map[int]float64{1: 90.254, 5: 92.837, 10: 97.907, 20: 110.141}},
		} {
			sin, cos := math.Sincos(c.aside * math.Pi / 180)
			p := dragonGuest(b, start.Plus(at(c.far*cos, 0, c.far*sin)))
			p.Abilities.Flying = true
			turns(fmt.Sprintf("%v degrees aside, %v blocks away", c.aside, c.far), b.summon("ender_dragon", start, "{DragonPhase:6,Rotation:[90f,0f]}"), c.seen)
			b.leave(p)
		}
		p := dragonGuest(b, at(9.5, 80, 0.5))
		p.Abilities.Flying = true
		e := b.summon("ender_dragon", at(1.2344, 80, 0.757), "{DragonPhase:6,Rotation:[-78.8124f,0f]}")
		b.land.dragons.mind(e).bent = 1.9615
		turns("after a turn in the air", e, map[int]float64{1: -62.832, 2: -49.751, 3: -38.972})
		b.leave(p)
	})
}

// A dragon spits after it has seen its target in front of it for a while.
func TestDragonsTakeAim(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		for _, c := range []struct {
			what  string
			where geom.Vec3
			act   func(e *entity.Entity, p *entities.Player)
			next  int32
			balls int
		}{
			{"in sight", at(0.5, 64, -40.5), func(*entity.Entity, *entities.Player) {}, dragonCircles, 1},
			{"far away", at(0.5, 64, -70.5), func(*entity.Entity, *entities.Player) {}, dragonStrafes, 0},
			{"behind it", at(0.5, 64, 40.5), func(*entity.Entity, *entities.Player) {}, dragonStrafes, 0},
			{"at its side", at(12.5, 64, -40.5), func(*entity.Entity, *entities.Player) {}, dragonStrafes, 0},
			{"9.7 degrees aside", at(7.5, 64, -40.5), func(*entity.Entity, *entities.Player) {}, dragonStrafes, 0},
			{"9.3 degrees aside", at(7.2, 64, -40.5), func(*entity.Entity, *entities.Player) {}, dragonCircles, 1},
			{"behind a wall", at(0.5, 64, -40.5), func(*entity.Entity, *entities.Player) { b.fill(-2, 64, -38, 2, 70, -38, "stone") }, dragonStrafes, 0},
			{"dead", at(0.5, 64, -40.5), func(_ *entity.Entity, p *entities.Player) { b.ents.Kill(p.Entity) }, dragonCircles, 0},
			{"a spectator", at(0.5, 64, -40.5), func(_ *entity.Entity, p *entities.Player) { p.Mode = entities.Spectator }, dragonCircles, 0},
		} {
			p := b.join("Anna", c.where)
			e := dragonIn(b, dragonHovers, at(0.5, 70, 0.5), ",NoAI:1b")
			c.act(e, p)
			m, next := &dragonMind{target: p.ID}, dragonStrafes
			for tick := range 5 {
				if next != dragonStrafes || len(b.all("dragon_fireball")) != 0 {
					if c.balls > 0 {
						b.t.Errorf("%s: it spits after %d ticks", c.what, tick)
					}
					break
				}
				next = b.s.strafeDragon(b.land, e, m)
			}
			if n := len(b.all("dragon_fireball")); next != c.next || n != c.balls {
				b.t.Errorf("%s: phase %d, %d fireballs", c.what, next, n)
			}
			if c.what == "at its side" { // it has seen enough of it, and has only to turn
				b.carry(p, b.land, at(0.5, 64, -40.5))
				if next = b.s.strafeDragon(b.land, e, m); next != dragonCircles || len(b.all("dragon_fireball")) != 1 {
					b.t.Errorf("it does not spit as soon as it faces somebody, phase %d", next)
				}
			}
			for _, x := range append(b.all("dragon_fireball"), e) {
				b.ents.Erase(x, entities.Erased)
			}
			b.fill(-2, 64, -38, 2, 70, -38, "air")
			b.leave(p)
		}
	})
}

// A dragon forgets a target that it does not see as fast as it has noticed it, and does not spit at somebody who is hidden.
func TestDragonsLoseSightOfTheirTargets(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		for ways, spits := range map[string]bool{"ooooo": true, "oooo": false, "ooooxxooo": true, "ooooxxoo": false, "xxxooooo": true, "ooxooxoo": false, "ooooxo": false, "ooooxoo": true} {
			p := b.join("Anna", at(0.5, 64, -40.5))
			e := dragonIn(b, dragonHovers, at(0.5, 70, 0.5), ",NoAI:1b")
			m, next := &dragonMind{target: p.ID}, dragonStrafes
			for i, way := range ways {
				if next != dragonStrafes {
					b.t.Errorf("%s: it spits after %d ticks", ways, i)
					break
				}
				what := "air"
				if way == 'x' {
					what = "stone"
				}
				b.fill(-8, 64, -38, 8, 80, -38, what)
				next = b.s.strafeDragon(b.land, e, m)
			}
			if (next == dragonCircles) != spits {
				b.t.Errorf("%s: phase %d", ways, next)
			}
			for _, x := range append(b.all("dragon_fireball"), e) {
				b.ents.Erase(x, entities.Erased)
			}
			b.fill(-8, 64, -38, 8, 80, -38, "air")
			b.leave(p)
		}
	})
}

// The numbers are from the official server.
func TestHowLowDragonsHunt(t *testing.T) {
	for far, up := range map[float64]float64{9.38: -0.4827, 24.27: -0.2966, 40.09: -0.0988, 60.17: 0.1521} {
		b, p := entity.Body{Pos: at(0.5, 90, 0.5)}, entity.Body{Pos: at(0.5, 64, 0.5+far)}
		if got := dragonClosesIn(b, p); got.X != p.Pos.X || got.Z != p.Pos.Z || math.Abs(got.Y-p.Pos.Y-up) > 0.001 {
			t.Errorf("%v blocks away it flies to %v", far, got)
		}
	}
}

// A landing starts on the side that is away from the closest player, or always on the same one.
func TestWhereDragonsApproach(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		e := dragonIn(b, dragonHovers, at(30.5, 90, -30.5), "")
		m := b.land.dragons.mind(e)
		last := func() [2]float64 {
			b.s.dragonApproach(b.land, e, m)
			if len(m.way) > 0 {
				return [2]float64{m.way[len(m.way)-1].X, m.way[len(m.way)-1].Z}
			}
			return [2]float64{m.goal.X, m.goal.Z}
		}
		if got := last(); got != [2]float64{20, 0} {
			b.t.Errorf("alone: %v", got)
		}
		b.land.fight = &fight{}
		crystal := b.summon("end_crystal", at(float64(endSpikes[0].X)+0.5, 80, float64(endSpikes[0].Z)+0.5), "")
		b.land.crystals.refresh(b.land.ents)
		if got := last(); got != [2]float64{60, 0} {
			b.t.Errorf("alone with crystals: %v", got)
		}
		b.ents.Erase(crystal, entities.Erased)
		p := b.join("Anna", at(9.5, 64, 0.5))
		b.join("Bert", at(0.5, 64, -40.5))
		b.pass(1)
		if got := last(); got != [2]float64{-40, 0} {
			b.t.Errorf("away from the closest player: %v", got)
		}
		p.Mode = entities.Creative
		if got := last(); got != [2]float64{0, 40} {
			b.t.Errorf("away from the closest player who is not creative: %v", got)
		}
	})
}

// The numbers are from the official server.
func TestHowDragonsMove(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		start := at(-20.5, 90, 0.5)
		p := dragonGuest(b, at(0.5, 64, 0.5))
		b.carry(p, b.land, start.Plus(at(40, 0, 3)))
		p.Abilities.Flying = true
		e := b.summon("ender_dragon", start, "{DragonPhase:8,Rotation:[90f,0f]}")
		for _, c := range []struct {
			ticks              int
			x, z, fast, degree float64
		}{{10, 2.852, 0.1, 0.481, 94.75}, {47, 35.53, 2.66, 1.092, 94.51}} {
			var from geom.Vec3
			for int(b.land.dragons.mind(e).timer) < c.ticks {
				from = e.Body.Pos
				b.pass(1)
			}
			went := e.Body.Pos.Minus(start)
			if math.Abs(went.X-c.x) > 0.03 || math.Abs(went.Z-c.z) > 0.01 || math.Abs(apart(e.Body.Pos, from)-c.fast) > 0.002 || math.Abs(float64(e.Body.Rot.Yaw)-c.degree) > 0.02 {
				b.t.Errorf("after %d ticks it is at %v, %v from there, and looks to %v", c.ticks, went, apart(e.Body.Pos, from), e.Body.Rot.Yaw)
			}
		}
		if b.pass(1); dragonPhase(e) != dragonCharges {
			b.t.Error("it is there too soon")
		}
		if b.pass(1); dragonPhase(e) != dragonCircles {
			b.t.Errorf("it is there, but in phase %d", dragonPhase(e))
		}

		b.leave(p)
		b.s.setDragonPhase(e, dragonCharges)
		if b.pass(1); dragonPhase(e) != dragonCircles {
			b.t.Errorf("without anybody to charge it is in phase %d", dragonPhase(e))
		}

		e = dragonIn(b, dragonCircles, at(30.5, 160, 0.5), "")
		if b.pass(60); (e.Body.Pos.Y < 145) != b.s.known.dives || e.Body.Pos.Y >= 160 {
			b.t.Errorf("it gets down to %v", e.Body.Pos.Y)
		}
	})
}

// A dragon that charges flies down to somebody as steeply as on its last flight. The numbers are from the official server.
func TestDragonsDiveAtPlayers(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		start, went, yaw := at(-20.5, 120, 0.5), at(12.6522, -3.8112, 11.4239), 140.356
		if b.s.known.dives {
			went, yaw = at(12.2707, -29.084, 11.3082), 139.671
		}
		p := dragonGuest(b, start.Plus(at(20, -40, 20)))
		p.Abilities.Flying = true
		e := b.summon("ender_dragon", start, "{DragonPhase:8,Rotation:[90f,0f]}")
		if b.pass(30); apart(e.Body.Pos.Minus(start), went) > 0.01 || math.Abs(float64(e.Body.Rot.Yaw)-yaw) > 0.02 {
			b.t.Errorf("after 30 ticks it is at %v and looks to %v", e.Body.Pos.Minus(start), e.Body.Rot.Yaw)
		}
	})
}

// Walls that it cannot break hold a dragon up.
func TestWallsSlowDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		flies := func(what string, breaks int32) float64 {
			b.rules["minecraft:mob_griefing"] = breaks
			b.fill(20, 84, -8, 50, 98, 8, what)
			start := at(40.5, 90, 0.5)
			e := b.summon("ender_dragon", start, "{DragonPhase:3,Rotation:[-90f,0f]}")
			b.pass(10)
			far := apart(e.Body.Pos, start)
			b.fill(20, 84, -8, 50, 98, 8, "air")
			b.ents.Erase(e, entities.Erased)
			return far
		}
		free := flies("air", 0)
		for _, c := range []struct {
			what   string
			breaks int32
			slow   bool
		}{{"obsidian", 1, true}, {"stone", 1, false}, {"stone", 0, true}} {
			if far := flies(c.what, c.breaks); (far < 0.95*free) != c.slow || !c.slow && far != free {
				b.t.Errorf("in %s, rule %d, it flies %v blocks, and %v in the air", c.what, c.breaks, far, free)
			}
		}
	})
}

// The speed over ground and the way up and down of a dragon that circles, and the ticks of a landing, as measured on the official
// servers. The land is flat here, so they are only about the same.
func TestHowFastDragonsFly(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		fast, lands := 0.73, 160.0
		if b.s.known.dives {
			fast, lands = 0.84, 65
		}
		var way, ticks, highest, took, landings float64
		for seed := range uint64(6) {
			b.s.rand = rand.New(rand.NewPCG(seed, 5))
			e := dragonIn(b, dragonCircles, at(40.5, 90, 0.5), "")
			var since float64
			was := dragonPhase(e)
			for n := range 6000 {
				from := e.Body.Pos
				b.pass(1)
				now := dragonPhase(e)
				if now == dragonCircles && was == now && n > 200 {
					way, ticks = way+dragonFar(e.Body.Pos, from), ticks+1
					highest = max(highest, math.Abs(e.Body.Pos.Y-from.Y))
				}
				if since++; now != was {
					if was == dragonLands {
						took, landings = took+since, landings+1
					}
					since, was = 0, now
				}
			}
			b.ents.Erase(e, entities.Erased)
		}
		if got := way / ticks; math.Abs(got-fast) > 0.07 {
			b.t.Errorf("it circles with %v blocks per tick, not %v", got, fast)
		}
		if (highest > 0.067) != b.s.known.dives {
			b.t.Errorf("it gets %v blocks up or down in a tick", highest)
		}
		if got := took / landings; !(math.Abs(got-lands) < lands/6) {
			b.t.Errorf("a landing takes %v ticks, not %v", got, lands)
		}
	})
}
