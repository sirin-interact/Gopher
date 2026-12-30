package encounters

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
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
		seen := map[int32]int{}
		for seed := range uint64(4) {
			r := rand.New(rand.NewPCG(seed, 9))
			b.s.rand = rand.New(rand.NewPCG(seed, 3))
			p := dragonGuest(b, at(0.5, 64, 9.5))
			e := b.s.newDragon(b.land, at(0.5, 128, 0.5))
			since, was, nodes := 0, dragonPhase(e), int32(0)
			for range 5000 {
				from := e.Body.Pos
				if b.pass(1); r.IntN(500) == 0 {
					far := []float64{30, 200}[r.IntN(2)]
					b.carry(p, b.land, at((r.Float64()-0.5)*far, 64, (r.Float64()-0.5)*far))
				}
				if far := dragonFar(e.Body.Pos, at(0, 0, 0)); !(far <= dragonRange+1) || !(e.Body.Pos.Y > 0 && e.Body.Pos.Y < 200) || math.Abs(math.Remainder(float64(e.Body.HeadYaw-e.Body.Rot.Yaw), 360)) > 75.01 {
					b.t.Fatalf("seed %d: in phase %d it is %+v", seed, was, e.Body)
				}
				now, m, want := dragonPhase(e), b.land.dragons.mind(e), minus(e.Body.Pos, from)
				if was == dragonLands && now == dragonLooks {
					want = geom.Vec3{}
				}
				if apart(e.Body.Vel, want) > 1e-9 {
					b.t.Fatalf("seed %d: it flies by %v with a speed of %v", seed, want, e.Body.Vel)
				}
				if since++; now != was || nodes != m.nodes {
					since, was, nodes = 0, now, m.nodes
				}
				if seen[now]++; since > dragonGivesUp {
					b.t.Fatalf("seed %d: it is stuck at %v in phase %d", seed, e.Body.Pos, now)
				}
			}
			b.ents.Erase(e, entities.Erased)
			b.leave(p)
			b.summon("end_crystal", at(20*float64(seed)-30, 64, 40), "")
		}
		for phase := range dragonDying {
			if seen[phase] == 0 {
				b.t.Errorf("no phase %d in %v", phase, seen)
			}
		}
	})
}

func TestDragonsLandFromEverywhere(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		r, perch := rand.New(rand.NewPCG(5, 5)), b.s.perch(b.land)
		slowest := 0
		for range 60 {
			start := at(r.Float64()*160-80, 40+r.Float64()*80, r.Float64()*160-80)
			e := b.summon("ender_dragon", start, "{DragonPhase:3}")
			e.Body.Rot.Yaw = r.Float32()*360 - 180
			ticks := b.until("it sits on its perch", dragonGivesUp, func() bool { return dragonPhase(e) == dragonLooks })
			if slowest = max(slowest, ticks); e.Body.Pos != perch {
				b.t.Errorf("from %v it lands at %v", start, e.Body.Pos)
			}
			b.ents.Erase(e, entities.Erased)
		}
		if slowest > 300 {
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
		perch := b.s.perch(b.land)
		for _, c := range []struct {
			what       string
			who        geom.Vec3
			difficulty uint8
			last       int32
			want       []int32
			ticks      int
		}{
			{"somebody is near", at(0.5, 64, 12.5), normal, off, []int32{looks, roars, breathes, looks, roars, breathes, looks, roars, breathes, looks, roars, breathes, off}, 4 * (25 + 40 + 200)},
			{"somebody is far away", at(0.5, 64, 60.5), normal, dragonCircles, []int32{looks, dragonCharges, dragonCircles}, 0},
			{"nobody is there", at(0.5, 64, 160.5), normal, off, []int32{looks, off}, 100},
			{"in peace", at(0.5, 64, 12.5), peaceful, off, []int32{looks, off}, 1},
		} {
			b.difficulty, b.news = c.difficulty, nil
			p := dragonGuest(b, c.who)
			e := b.summon("ender_dragon", perch, "{DragonPhase:6}")
			start := b.s.now
			got := dragonStory(b, e, c.last)
			if !slices.Equal(got, c.want) {
				b.t.Errorf("%s: %v", c.what, got)
			}
			if ticks := int(b.s.now - start); c.ticks > 0 && ticks != c.ticks {
				b.t.Errorf("%s: it takes %d ticks", c.what, ticks)
			}
			if n := len(b.sounds("entity.ender_dragon.growl")); c.ticks > 1000 && n != 4 {
				b.t.Errorf("%s: it growls %d times", c.what, n)
			}
			b.s.setDragonPhase(e, dragonLands)
			b.until("it is back", dragonGivesUp, func() bool { return dragonPhase(e) == looks })
			if again := dragonStory(b, e, c.last); !slices.Equal(again, c.want) {
				b.t.Errorf("%s, once more: %v", c.what, again)
			}
			b.ents.Erase(e, entities.Erased)
			b.leave(p)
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
			{"it was carried out of its land", func(e *entity.Entity) {
				b.ents.Move(e, entities.Place{Level: b.land.Level, Pos: at(125, 90, -125)})
			}},
			{"its perch has grown", func(*entity.Entity) { b.fill(0, 64, 0, 0, 73, 0, "bedrock") }},
		} {
			e := dragonIn(b, dragonLooks, b.s.perch(b.land), "")
			c.act(e)
			where := e.Body.Pos
			if ticks := b.until("it does something else after "+c.what, dragonWaits, func() bool { return dragonPhase(e) != dragonLooks }); ticks < dragonWaits-2 || e.Body.Pos != where {
				b.t.Errorf("%s: it sits for %d ticks and is at %v then", c.what, ticks, e.Body.Pos)
			}
			b.s.setDragonPhase(e, dragonLands)
			b.until("it is back after "+c.what, dragonGivesUp, func() bool { return dragonPhase(e) == dragonLooks })
			if e.Body.Pos != b.s.perch(b.land) {
				b.t.Errorf("%s: it sits at %v", c.what, e.Body.Pos)
			}
			b.ents.Erase(e, entities.Erased)
		}
	})
}

// Outside of the End a dragon lives in the middle of the world, too.
func TestDragonsElsewhere(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.set(0, 70, 0, "stone")
		dragonGuest(b, at(20.5, 64, -20.5))
		e := b.summon("ender_dragon", at(90.5, 80, -80.5), "{DragonPhase:0}")
		b.until("it is close", 2000, func() bool { return dragonFar(e.Body.Pos, at(0.5, 0, 0.5)) < dragonNarrowRing })
		for range 3000 {
			if b.pass(1); dragonFar(e.Body.Pos, at(0.5, 0, 0.5)) > dragonRange {
				b.t.Fatalf("it is at %v", e.Body.Pos)
			}
		}
		b.rules["minecraft:mob_griefing"] = 0
		b.set(0, 70, 0, "stone")
		b.s.setDragonPhase(e, dragonLands)
		b.until("it has landed", dragonGivesUp, func() bool { return dragonPhase(e) == dragonLooks })
		if e.Body.Pos != at(0.5, 71, 0.5) {
			b.t.Errorf("it lands at %v", e.Body.Pos)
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
		b.until("it has flown on", 10000, func() bool { return b.land.dragons.mind(e).nodes >= 10 })
	})
}

// The phase is all that is left of what a dragon was doing.
func TestDragonsGoOnAfterARestart(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		dragonGuest(b, at(0.5, 64, 12.5))
		for phase := range dragonHovers + 1 {
			start := at(24, 90, 8)
			if dragonSits(phase) {
				start = b.s.perch(b.land)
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
		only := func(at geom.ChunkPos) {
			for x := int32(-labSize); x <= labSize; x++ {
				for z := int32(-labSize); z <= labSize; z++ {
					b.inactive[geom.ChunkPos{X: x, Z: z}] = at != geom.ChunkPos{X: x, Z: z}
				}
			}
		}
		dragonGuest(b, at(0.5, 64, -20.5))
		for _, c := range []struct{ phase, next, ticks int32 }{
			{dragonStrafes, dragonCircles, dragonLosesPrey}, {dragonApproaches, dragonLands, dragonGivesUp}, {dragonLands, dragonTakesOff, dragonGivesUp},
			{dragonCharges, dragonCircles, dragonChargesFor}, {dragonDying, dragonDying, dragonDiesAfter},
		} {
			only(geom.ChunkPos{X: 3, Z: 3})
			e := b.summon("ender_dragon", at(56.5, 90, 56.5), "{DragonPhase:10}")
			b.land.dragons.mind(e).target = b.people["Anna"].ID
			b.s.setDragonPhase(e, c.phase)
			ticks := b.until("it gives up", dragonGivesUp+1, func() bool { return dragonPhase(e) != c.phase || entities.LivingOf(e).Dead() })
			if dragonPhase(e) != c.next || ticks != int(c.ticks) || entities.LivingOf(e).Dead() != (c.phase == dragonDying) {
				b.t.Errorf("after %d ticks of phase %d it is in phase %d", ticks, c.phase, dragonPhase(e))
			}
			b.ents.Erase(e, entities.Erased)
		}
		only(geom.ChunkPos{})
		e := b.summon("ender_dragon", at(0.5, 64, 0.5), "{DragonPhase:4}")
		b.land.dragons.mind(e).back = true // to where nothing runs
		if ticks := b.until("it gives up", dragonGivesUp+1, func() bool { return dragonPhase(e) == dragonCircles }); ticks != dragonGivesUp {
			b.t.Errorf("it takes off after %d ticks", ticks)
		}
		if e.Body.Vel != (geom.Vec3{}) {
			b.t.Errorf("it stands still with a speed of %v", e.Body.Vel)
		}
		clear(b.inactive)
		e = b.summon("ender_dragon", at(0.5, 240, 0.5), "{DragonPhase:9}")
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

func TestDragonsInPeace(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		b.difficulty = peaceful
		p := dragonGuest(b, at(0.5, 64, 40.5))
		for _, phase := range []int32{dragonStrafes, dragonCharges} {
			e := b.summon("ender_dragon", at(0.5, 90, 0.5), "")
			b.land.dragons.mind(e).target = p.ID
			b.s.setDragonPhase(e, phase)
			if b.pass(1); dragonPhase(e) != dragonCircles {
				b.t.Errorf("from phase %d to %d", phase, dragonPhase(e))
			}
			b.ents.Erase(e, entities.Erased)
		}
	})
}

// The more crystals there are the less often a dragon does something else than circling.
func TestWhatCirclingDragonsDo(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		dragonGuest(b, at(0.5, 64, 40.5))
		e := dragonIn(b, dragonCircles, at(0.5, 90, 0.5), ",NoAI:1b")
		for _, c := range []struct {
			crystals              int
			calm                  bool
			lands, strafes, turns float64
		}{{0, false, 1. / 3, 1. / 3, 1. / 24}, {0, true, 1. / 3, 0, 1. / 12}, {7, false, 0.1, 0.1, 0.1}} {
			for len(b.all("end_crystal")) < c.crystals {
				b.summon("end_crystal", at(100, 64, 100), "")
			}
			b.pass(1)
			m, did, turns := b.land.dragons.mind(e), map[int32]int{}, 0
			const decisions = 10000
			for range decisions * dragonThinks {
				was := m.back
				m.timer, m.goal = 2, e.Body.Pos
				did[b.s.circleDragon(b.land, e, m, b.s.perch(b.land), c.calm)]++
				if m.back != was {
					turns++
				}
			}
			for what, x := range map[string][2]float64{"lands": {float64(did[dragonApproaches]), c.lands}, "strafes": {float64(did[dragonStrafes]), c.strafes}, "turns": {float64(turns), c.turns}} {
				if share := x[0] / decisions; math.Abs(share-x[1]) > 0.02 {
					b.t.Errorf("with %d crystals, peace %t, it %s in %.3f of all cases instead of %.3f", c.crystals, c.calm, what, share, x[1])
				}
			}
		}
	})
}

func dragonAngle(v geom.Vec3) float64 { return math.Atan2(v.Z, v.X) * 180 / math.Pi }

func TestTheRingOfDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		for _, ring := range []float64{dragonNarrowRing, dragonRing} {
			for _, perch := range []geom.Vec3{at(0.5, 40, 0.5), at(0.5, 80, 0.5)} {
				m := &dragonMind{}
				for i := range 40 {
					m.back = i >= 20
					was := m.goal
					b.s.nextDragonNode(b.land, m, perch)
					way, lowest := minus(m.goal, perch), max(perch.Y+dragonOver, dragonLowest)
					if math.Abs(math.Hypot(way.X, way.Z)-ring) > 1e-6 || m.goal.Y < lowest || m.goal.Y > lowest+dragonOver {
						b.t.Fatalf("above %v it flies to %v", perch, m.goal)
					}
					by := math.Remainder(dragonAngle(way)-dragonAngle(minus(was, perch)), 360)
					if i > 0 && (math.Abs(math.Abs(by)-30) > 1e-6 || by < 0 != m.back) {
						b.t.Fatalf("it turns by %v degrees, back: %t", by, m.back)
					}
				}
			}
			b.summon("end_crystal", at(100, 64, 100), "")
			b.pass(1)
		}

		// It begins with the next node from where it is, and does not look for one that is too far away.
		perch := b.s.perch(b.land)
		for yaw := range 36 {
			x, z := dragonAhead(float32(yaw)*10 + 1)
			e := dragonIn(b, dragonCircles, plus(perch, at(50*x, 20, 50*z)), "")
			m := b.land.dragons.mind(e)
			by := math.Remainder(dragonAngle(minus(m.goal, perch))-dragonAngle(at(x, 0, z)), 360)
			if by < 14 || by > 46 {
				b.t.Errorf("from %v it flies to %v", e.Body.Pos, m.goal)
			}
			for _, far := range []float64{dragonSees - 10, dragonSees + 10} {
				goal := plus(e.Body.Pos, at(far, 0, 0))
				m.timer, m.goal = 2, goal
				if b.s.circleDragon(b.land, e, m, perch, true); (m.goal != goal) != (far > dragonSees) {
					b.t.Errorf("%v blocks away: it flies to %v", far, m.goal)
				}
			}
			b.ents.Erase(e, entities.Erased)
		}
	})
}

// A hit pushes a dragon for a moment, but does not change where it flies.
func TestHitsPushDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 90.5))
		for phase, flies := range map[int32]bool{dragonCircles: true, dragonHovers: b.s.known.drifts, dragonLooks: false} {
			e := dragonIn(b, phase, at(30.5, 90, 0.5), "")
			b.pass(5)
			m := b.land.dragons.mind(e)
			node, back, goal, v, start := m.node, m.back, m.goal, e.Body.Vel, e.Body.Pos
			away := minus(start, p.Body.Pos)
			away.Y = 0
			away = times(away, 0.4/length(away))
			b.hit(p, e, 8)
			if m.node != node || m.back != back || m.goal != goal {
				b.t.Errorf("phase %d: from node %d and %v it flies to %d and %v", phase, node, goal, m.node, m.goal)
			}
			b.pass(1)
			went := minus(minus(e.Body.Pos, start), v)
			if want := minus(away, times(at(v.X, 0, v.Z), 0.5)); flies && apart(went, want) > 0.1 || !flies && e.Body.Pos != start {
				b.t.Errorf("phase %d: it is pushed by %v instead of %v", phase, went, want)
			}
			if b.pass(4); flies && phase == dragonHovers && math.Abs(dragonFar(e.Body.Pos, start)-1.45) > 0.03 { // measured
				b.t.Errorf("phase %d: from %v it is pushed to %v", phase, start, e.Body.Pos)
			}
			if b.pass(56); length(m.shove) > 0.01 {
				b.t.Errorf("phase %d: %v of the push is left", phase, m.shove)
			}
			b.ents.Erase(e, entities.Erased)
		}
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
			{"behind a wall", at(0.5, 64, -40.5), func(*entity.Entity, *entities.Player) { b.fill(-2, 64, -38, 2, 70, -38, "stone") }, dragonStrafes, 0},
			{"dead", at(0.5, 64, -40.5), func(_ *entity.Entity, p *entities.Player) { b.ents.Kill(p.Entity) }, dragonCircles, 0},
			{"a spectator", at(0.5, 64, -40.5), func(_ *entity.Entity, p *entities.Player) { p.Mode = entities.Spectator }, dragonCircles, 0},
		} {
			p := b.join("Anna", c.where)
			e := dragonIn(b, dragonHovers, at(0.5, 70, 0.5), ",NoAI:1b")
			c.act(e, p)
			m, next := &dragonMind{target: p.ID}, dragonStrafes
			for tick := range dragonAims {
				if next != dragonStrafes || len(b.all("dragon_fireball")) != 0 {
					if c.balls > 0 {
						b.t.Errorf("%s: it spits after %d ticks", c.what, tick)
					}
					break
				}
				next = b.s.strafeDragon(b.land, e, m, false)
			}
			if n := len(b.all("dragon_fireball")); next != c.next || n != c.balls {
				b.t.Errorf("%s: phase %d, %d fireballs", c.what, next, n)
			}
			for _, x := range append(b.all("dragon_fireball"), e) {
				b.ents.Erase(x, entities.Erased)
			}
			b.fill(-2, 64, -38, 2, 70, -38, "air")
			b.leave(p)
		}
	})
}

func TestWhereDragonsApproach(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		perch, from := at(0.5, 64, 0.5), at(0.5, 90, 40.5)
		if got := b.s.dragonApproach(b.land, from, perch); got != at(0.5, 79, 20.5) {
			b.t.Errorf("alone: %v", got)
		}
		b.join("Anna", at(12.5, 64, 0.5))
		b.join("Bert", at(0.5, 64, -40.5))
		b.pass(1)
		if got := b.s.dragonApproach(b.land, from, perch); got != at(-19.5, 79, 0.5) {
			b.t.Errorf("away from the closest player: %v", got)
		}
	})
}

func TestHowDragonsMove(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := dragonGuest(b, at(60.5, 64, 0.5))

		// The body turns, and drags the head along.
		e := b.summon("ender_dragon", b.s.perch(b.land), "{DragonPhase:6}")
		for ticks := range 28 {
			want := 3 * float32(ticks+1)
			if b.pass(1); !dragonNear(e.Body.Rot.Yaw, want) || !dragonNear(e.Body.HeadYaw, max(want-75, 0)) || b.land.dragons.mind(e).turns != 3 {
				b.t.Errorf("on its perch it turns to %v and its head to %v after %v ticks", e.Body.Rot.Yaw, e.Body.HeadYaw, ticks+1)
			}
		}
		b.s.setDragonPhase(e, dragonCharges)
		if ticks := b.until("it is there", dragonChargesFor, func() bool { return dragonPhase(e) == dragonCircles }); ticks > 100 {
			b.t.Errorf("it charges for %d ticks", ticks)
		}
		b.s.setDragonPhase(e, dragonHovers)
		b.pass(1)
		still := e.Body.Pos
		if b.pass(5); e.Body.Pos != still || e.Body.Vel != (geom.Vec3{}) {
			b.t.Errorf("it hovers at %v with %v", e.Body.Pos, e.Body.Vel)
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
