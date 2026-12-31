package entities

import (
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// reloaded lets a being leave and come back out of a file.
func (b *lab) reloaded(e *entity.Entity, change func(c *nbt.Compound)) *entity.Entity {
	b.t.Helper()
	saved := b.Save(e)
	if change != nil {
		change(saved)
	}
	b.exit(e, entity.Discarded)
	again, err := b.Load(saved)
	if err != nil {
		b.t.Fatal(err)
	}
	b.enter(again, b.level)
	return again
}

// deepSnow is a lane with powder snow in the ground from 7 to 9 and somebody behind it.
func (b *lab) deepSnow() *Player {
	p, _ := b.join("Anna", 14.5, 64, 0.5)
	b.deepStrong(p)
	b.blocks.Fill(-2, 64, -1, 18, 66, -1, "stone")
	b.blocks.Fill(-2, 64, 1, 18, 66, 1, "stone")
	b.blocks.Fill(6, 62, -1, 9, 62, 1, "stone")
	b.blocks.Fill(7, 63, 0, 9, 63, 0, "powder_snow")
	return p
}

// TestStepsThatTakeTooLong: powder snow holds one below its way, until it gives that up and looks for another way.
func TestStepsThatTakeTooLong(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p := b.deepSnow()
		e, m, x := b.warden(0.6, 0.5)
		x.adds(p.UUID, wardenFury)
		b.until("it sinks", 400, func() bool { return e.Body.Pos.Y < 63.9 })
		x.booms = math.MaxInt32
		step := m.mind.way[m.mind.at]
		b.until("it is at the bottom", 40, func() bool { return e.Body.OnGround })
		equal(t, "step that it is still at", m.mind.way[m.mind.at], step)
		held, most := 0, 0.0
		for ; m.mind.at < len(m.mind.way) && held < 400; held++ {
			b.pass(1)
			most = max(most, e.Body.Pos.Y)
		}
		equal(t, "height at which it goes on", most, 63)
		least, top := 85, 100
		if b.data.Version.Data <= version263 { // it still got on at the first look
			least, top = 160, 230
		}
		if held < least || held > top {
			t.Errorf("it gives up the step after %d ticks", held)
		}
		was := e.Body.Pos.X
		if n := b.until("it goes on", 90, func() bool { return e.Body.Pos.X > was+0.2 }); n <= closesInAfter || n > closesInAfter+closesInAgain+4 {
			t.Errorf("it goes on after %d ticks", n)
		}
	})
}

// TestWardenGoesToTheEndOfItsWay when that is not long enough, and rests there.
func TestWardenGoesToTheEndOfItsWay(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 40.5, 64, 0.5)
		b.deepStrong(p)
		e, _, x := b.warden(0.5, 0.5)
		x.adds(p.UUID, wardenFury)
		b.until("it hunts", 200, func() bool { return e.Body.Pos.X > 4 })
		slow, rests, was := 0, 0, 0.0
		b.until("it hits", 200, func() bool {
			if d := e.Body.Pos.X - was; d < 0.2 {
				slow++
			} else {
				if slow > 0 {
					rests++
				}
				slow = 0
			}
			equal(t, "ticks in which it does not run", slow <= closesInAfter+1, true)
			was = e.Body.Pos.X
			return p.Health < 1024 || e.Body.Pos.X > 38
		})
		equal(t, "rests on its way", rests, 1)
	})
}

// TestWardenHitWhileItRemembers: before it knows its suspects again its anger has no limit.
func TestWardenHitWhileItRemembers(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 9.5, 64, 0.5)
		b.deepPen(0, 0)
		e, _, x := b.warden(0.5, 0.5)
		x.adds(p.UUID, 120)
		e = b.reloaded(e, nil)
		x = e.Logic.(*Mob).Nature.(*Warden)
		x.strange = 30
		hit := func() {
			e.Logic.(*Mob).Invulnerable = false
			b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
		}
		hit()
		equal(t, "before it knows them", x.anger(p.UUID), 220)
		equal(t, "what it does about that", x.top(), 0)
		b.until("it knows them", 60, func() bool { return x.strange == 0 })
		equal(t, "beat on which it does", (e.Age)%perSecond, 0)
		hit()
		equal(t, "afterwards", x.anger(p.UUID), wardenFury)
	})
}

// TestWardenKnowsItsSuspectsAgain some time after it was loaded, always at the end of a second.
func TestWardenKnowsItsSuspectsAgain(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 9.5, 64, 0.5)
		b.deepPen(0, 0)
		times := map[int]int{}
		for range 24 {
			e, _, x := b.warden(0.5, 0.5)
			x.adds(p.UUID, 100)
			e = b.reloaded(e, nil)
			x = e.Logic.(*Mob).Nature.(*Warden)
			times[b.until("it knows them", 60, func() bool { return x.strange == 0 })]++
			b.exit(e, entity.Discarded)
		}
		for n := range times {
			equal(t, "ticks until it knows them", n == perSecond || n == 2*perSecond, true)
		}
		equal(t, "is up to chance", len(times), 2)
	})
}

// TestCalmWardenIsSaved with an empty list of suspects before 26.2, and without a list since then.
func TestCalmWardenIsSaved(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		b.deepPen(0, 0)
		e, _, x := b.warden(0.5, 0.5)
		lists := func() bool {
			anger, ok := b.Save(e).Compound("anger")
			equal(t, "anger is saved", ok, true)
			_, ok = anger.List("suspects")
			return ok
		}
		equal(t, "a list without anybody", lists(), b.data.Version.Data < 4903)
		x.adds(entity.UUID{1}, 10)
		equal(t, "a list with somebody", lists(), true)
	})
}

// TestWardenKeepsMoreAngerThanItCanHave out of a file, and lets it go like any other.
func TestWardenKeepsMoreAngerThanItCanHave(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		b.deepPen(0, 0)
		e, _, x := b.warden(0.5, 0.5)
		who := entity.UUID{1, 2, 3}
		x.adds(who, 100)
		e = b.reloaded(e, func(c *nbt.Compound) {
			anger, _ := c.Compound("anger")
			list, _ := anger.List("suspects")
			list.Items[0].(*nbt.Compound).Put("anger", int32(2000))
		})
		x = e.Logic.(*Mob).Nature.(*Warden)
		equal(t, "anger", x.anger(who), 2000)
		b.pass(3 * perSecond)
		equal(t, "anger after three seconds", x.anger(who), 1997)
	})
}

func TestWardenHearsWholeBlocks(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		e, _, _ := b.warden(0.5, 0.5)
		x := e.Logic.(*Mob).Nature.(*Warden)
		b.Hear(e, b.data.ID(gameEvents, "minecraft:block_open"), geom.Vec3{X: 6.5, Y: 66.9, Z: 0.5}, nil)
		near(t, "distance from its eyes", math.Sqrt(x.heard.far), math.Hypot(6, 66.9-64-float64(e.Logic.(*Mob).eyes)))
	})
}

// TestWardenCountsProjectiles: the second one of somebody counts in full up to 100 ticks after the first.
func TestWardenCountsProjectiles(t *testing.T) {
	x := &Warden{}
	for _, c := range []struct {
		wait, want int32
	}{{99, wardenNoticed}, {100, wardenNoticed}, {101, wardenShot}} {
		x.recent, x.shooter = 0, 0
		equal(t, "the first", x.shots(7), wardenShot)
		x.recent -= c.wait
		equal(t, fmt.Sprint("another one after ticks: ", c.wait), x.shots(7), c.want)
	}
}

// TestWardenAndGhasts: in 26.1.2 it roars at them again and again, but hunts none.
func TestWardenAndGhasts(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		ghast, still := b.put("ghast", 8.5, 66, 0.5)
		still.Still = true
		b.deepPen(0, 0)
		e, m, x := b.warden(0.5, 0.5)
		roars, hunts, pose := 0, false, e.Body.Pose
		for range 300 {
			x.adds(ghast.UUID, wardenFury)
			b.pass(1)
			if e.Body.Pose != pose && e.Body.Pose == b.Types.Pose("roaring") {
				roars++
			}
			pose, hunts = e.Body.Pose, hunts || m.mind.target == ghast.ID
		}
		only := b.data.Version.Data == wardenRoarsOn
		equal(t, "hunts it", hunts, !only)
		equal(t, "roars", roars, map[bool]int{true: 4, false: 1}[only])
	})
}

// TestWardenStaysWhereItIsKept: one that never vanishes stays above the ground.
func TestWardenStaysWhereItIsKept(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		for _, kept := range []bool{true, false} {
			e, m, x := b.warden(0.5, 0.5)
			m.Stays, x.calm = kept, 30
			b.pass(100)
			equal(t, fmt.Sprintf("digs itself in while it is kept (%t)", kept), e.Body.Pose == b.Types.Pose("digging"), !kept)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestWardenForgetsTheDead(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		cow, _ := b.put("cow", 9.5, 64, 0.5)
		b.deepPen(0, 0)
		_, _, x := b.warden(0.5, 0.5)
		x.adds(cow.UUID, 70)
		b.pass(2)
		equal(t, "anger", x.anger(cow.UUID), 70)
		b.Kill(cow)
		b.pass(1)
		equal(t, "anger at the dead", len(x.Grudges), 0)
	})
}

// TestWardenShowsWhereItBooms also behind its target.
func TestWardenShowsWhereItBooms(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 8.5, 64, 0.5)
		b.deepStrong(p)
		e, m, _ := b.warden(0.5, 0.5)
		sonicBooms(b.Entities, e, m, &deed{other: p.ID})
		farthest, n := 0.0, 0
		for _, m := range b.audience.near {
			if x, ok := m.(*out.Particles); ok && x.Type == b.data.ID(particleTypes, sonicBoom) {
				farthest, n = max(farthest, x.At.X), n+1
			}
		}
		equal(t, "particles", n, 8+sonicBeyond)
		equal(t, "blocks behind", farthest > 14 && farthest < 15, true)
	})
}

// TestWardenStrollsForAWhile: it stops after 150 to 250 ticks, wherever it is by then. One that cannot walk does not give up earlier.
func TestWardenStrollsForAWhile(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		for _, slow := range []bool{true, false} {
			most, long := 0, 0
			for i := range 20 {
				e, m, x := b.warden(float64(i%5)*8-16, float64(i/5)*8-16)
				if b.pass(2); slow {
					m.SetBase(b.known.speed, 0)
				}
				b.until("it sets out", 60, func() bool {
					x.waits = 0
					return m.mind.at < len(m.mind.way)
				})
				n := 0
				for ; m.mind.at < len(m.mind.way) && n < 400; n++ {
					b.pass(1)
				}
				if most = max(most, n); n >= wardenStrolls {
					long++
				} else if slow {
					t.Errorf("one that cannot walk gives up after %d ticks", n)
				}
				b.exit(e, entity.Discarded)
			}
			equal(t, fmt.Sprintf("walks too long (without speed: %t)", slow), most > wardenStrolls*5/3+1, false)
			equal(t, fmt.Sprintf("some walk for long (without speed: %t)", slow), long > 5, true)
		}
	})
}

// TestWardenListensToBeings: one hears it listen when it gets angrier, and not when a thing has made the noise.
func TestWardenListensToBeings(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		e, m, x := b.warden(0.5, 0.5)
		cow, _ := b.put("cow", 6.5, 64, 0.5)
		listens := func() int {
			calm, _ := b.deepHeard("entity.warden.listening")
			angry, _ := b.deepHeard("entity.warden.listening_angry")
			return calm + angry
		}
		at := geom.Vec3{X: 6.5, Y: 64, Z: 0.5}
		for _, thing := range []entity.UUID{{}, b.drop("stone", 1, 6, 64, 0).UUID} {
			x.coming = vibration{on: true, at: at, by: thing, what: b.data.ID(gameEvents, "minecraft:hit_ground")}
			vibrated(b.Entities, e, m, &deed{})
		}
		equal(t, "listens to a thing", listens(), 0)
		equal(t, "minds its place", x.wary, wardenWary)
		x.coming = vibration{on: true, at: at, by: cow.UUID, what: b.data.ID(gameEvents, "minecraft:hit_ground")}
		vibrated(b.Entities, e, m, &deed{})
		equal(t, "listens to a cow", listens(), 1)
		wardenTouched(b.Entities, e, m, &deed{other: cow.ID})
		equal(t, "listens to who touches it", listens(), 2)
		x.busy[wardenRoars] = 40
		wardenTouched(b.Entities, e, m, &deed{other: cow.ID})
		equal(t, "listens while it roars", listens(), 2)
		x.busy[wardenRoars] = 85
		wardenTouched(b.Entities, e, m, &deed{other: cow.ID})
		equal(t, "listens in the tick in which it begins to roar", listens(), 3)
	})
}

// TestWardenSniffsAfterAFight at once: while it is after somebody it minds no noise, and so it does not wait either.
func TestWardenSniffsAfterAFight(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		e, m, x := b.warden(0.5, 0.5)
		x.booms = math.MaxInt32
		cow, _ := b.put("cow", 2.5, 64, 0.5)
		b.pass(perSecond)
		m.hunt(cow)
		x.adds(cow.UUID, wardenFury)
		x.sniffed, x.wary = 0, 0
		b.pass(1)
		x.coming = vibration{on: true, at: cow.Body.Pos, by: cow.UUID, what: b.data.ID(gameEvents, "minecraft:step")}
		vibrated(b.Entities, e, m, &deed{})
		equal(t, "minds a noise in a fight", x.wary > 0 || x.sniffed > 0, false)
		b.Kill(cow)
		b.pass(4)
		equal(t, "sniffs after the fight", x.busy[wardenSniffs] > 0, true)
	})
}

// TestWardenTurnsItsHeadToTheTarget lets somebody get behind a warden that breathes in.
func TestWardenTurnsItsHeadToTheTarget(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		b.deepPen(0, 0)
		p, _ := b.join("Anna", 9.5, 64, 0.5)
		b.deepStrong(p)
		e, _, x := b.warden(0.5, 0.5)
		x.adds(p.UUID, wardenFury)
		b.until("it breathes in", 500, func() bool { return b.deepShowed("SONIC_CHARGE") > 0 })
		b.setPlace(p.Entity, geom.Vec3{X: -8.5, Y: 64, Z: 0.5}, geom.Rot{})
		most, was := float32(0), e.Body.HeadYaw
		for range 30 {
			b.pass(1)
			most, was = max(most, float32(math.Abs(float64(between180(e.Body.HeadYaw-was))))), e.Body.HeadYaw
		}
		equal(t, "degrees per tick", most, 10)
	})
}

// TestWardenGoesOnSniffing: whatever comes first for a moment does not end a sniff, and it is heard once.
func TestWardenGoesOnSniffing(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		b.deepPen(0, 0)
		b.join("Anna", 5.5, 64, 0.5)
		e, m, x := b.warden(0.5, 0.5)
		x.sniffed = 0
		sniffs := b.Types.Pose("sniffing")
		b.until("it sniffs", 21, func() bool { return e.Body.Pose == sniffs })
		b.pass(40)
		going := m.mind.goals
		m.mind.goals = 0
		b.pass(1)
		equal(t, "goes on", m.mind.goals, going)
		equal(t, "ticks until it is done", b.until("it is done", 100, func() bool { return e.Body.Pose != sniffs }), 85-40)
		n, _ := b.deepHeard("entity.warden.sniff")
		equal(t, "is heard", n, 1)
	})
}

// steppedOn notes who steps on which block.
type steppedOn struct {
	Feeling
	times int
}

func (*steppedOn) Listens(*tick.Level) bool                          { return false }
func (*steppedOn) Reacts(registry.ID) (inside, under, hit bool)      { return false, true, false }
func (x *steppedOn) Step(*tick.Level, geom.BlockPos, *entity.Entity) { x.times++ }

func TestPlayersPressWhatTheyStandOn(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.pass(10)
	feels := &steppedOn{}
	b.SetFeeling(feels)
	quietTurns = 0
	b.pass(5)
	equal(t, "ticks in which the ground feels a player", feels.times, 5)
	equal(t, "ticks in which nothing happens to it", quietTurns, 0)
	b.SetMode(p, Spectator)
	b.pass(5)
	equal(t, "ticks in which it feels a spectator", feels.times, 5)
}
