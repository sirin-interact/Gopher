package entities

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// The numbers in these tests are what the official servers of 1.21.11 and 26.4.1 do.

func TestHuntersNoticeTheirPrey(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40)
		for _, x := range []struct {
			hunter, prey string
			mean         float64
		}{{"wolf", "sheep", 9}, {"cat", "rabbit", 9}, {"ocelot", "chicken", 9}, {"fox", "chicken", 9}, {"wolf", "skeleton", 9}, {"fox", "salmon", 19}} {
			b.mindless(x.prey)
			sum := 0
			const tries = 80
			for range tries {
				o, _ := b.put(x.prey, 8.5, 64, 0.5)
				e, m := b.put(x.hunter, 0.5, 64, 0.5)
				for m.mind.target == 0 && sum < tries*100 {
					b.pass(1)
					sum++
				}
				b.exit(o, entity.Discarded)
				b.exit(e, entity.Discarded)
			}
			if mean := float64(sum) / tries; mean < x.mean*0.6 || mean > x.mean*1.5 {
				t.Errorf("a %s aims at a %s after %.1f ticks", x.hunter, x.prey, mean)
			}
		}
	})
}

func TestWolvesStandWhereTheyBite(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 20)
		b.mindless("sheep")
		o, prey := b.put("sheep", 8.5, 64, 0.5)
		prey.Invulnerable = false
		e, m := b.put("wolf", 0.5, 64, 0.5)
		b.aimAt(m, o)
		way, bites := 0.0, 0
		for now := range 300 {
			at := e.Body.Pos
			prey.Health = 8
			if b.pass(1); now < 100 {
				continue
			}
			if way += math.Sqrt(between(at, e.Body.Pos)); prey.Health < 8 {
				bites++
			}
		}
		if way > 5 || bites < 9 || bites > 11 {
			t.Errorf("it has walked %.1f blocks and bitten %d times", way, bites)
		}
	})
}

func TestCatsLeapAtTheirPrey(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40)
		for kind, victim := range map[string]string{"cat": "rabbit", "ocelot": "chicken"} {
			b.mindless(victim)
			leaps, fast := 0, false
			const tries = 40
			for range tries {
				o, prey := b.put(victim, 6.5, 64, 0.5)
				e, m := b.put(kind, 0.5, 64, 0.5)
				b.aimAt(m, o)
				top := 0.0
				b.until("the prey is hurt", 400, func() bool {
					top = max(top, e.Body.Pos.Y-64)
					runs := e.Flag(b.known.flags, flagSprinting)
					equal(t, kind+" is faster while it runs", m.modified(b.known.speed, sprinting.Key), runs)
					fast = fast || runs
					return prey.Dead() || prey.pause > 0
				})
				if top > 0.6 && top < 0.8 {
					leaps++
				}
				b.exit(o, entity.Discarded)
				b.exit(e, entity.Discarded)
			}
			if leaps < tries/4 || leaps > tries*9/10 || !fast {
				t.Errorf("a %s leaps in %d of %d hunts, runs %v", kind, leaps, tries, fast)
			}
		}
	})
}

func TestHowFoxesTakeAim(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40)
		b.mindless("chicken")
		b.mindless("turtle")
		aims := 26
		if b.data.Version.Name == "1.21.11" {
			aims = 16
		}
		holds := 0
		const tries = 24
		for range tries {
			o, prey := b.put("chicken", 12.5, 64, 0.5)
			e, m := b.put("fox", 0.5, 64, 0.5)
			x := foxOf(m)
			b.aimAt(m, o)
			b.quiet()
			crouched, bites, last := 0, 0, 0
			for now := range 200 {
				prey.Health = 4
				if b.pass(1); x.shown == foxSneaks|foxTilts {
					crouched++
				}
				if prey.Health < 4 {
					if bites++; bites == 5 && now-last == 10 {
						holds++
					}
					last = now
				}
			}
			equal(t, "ticks that it takes aim", crouched, aims)
			equal(t, "it swings an arm", count[*out.Animation](b.audience.watchers), 0)
			b.exit(o, entity.Discarded)
			b.exit(e, entity.Discarded)
		}
		if holds < tries/4 {
			t.Errorf("%d of %d foxes hold on to their prey", holds, tries)
		}

		o, _ := b.put("turtle", 12.5, 64, 0.5)
		b.SetGrowth(o, -1000)
		_, m := b.put("fox", 0.5, 64, 0.5)
		b.aimAt(m, o)
		b.until("it bites the turtle", 200, func() bool {
			equal(t, "it creeps up to a turtle", foxOf(m).shown, uint8(0))
			return b.heard("minecraft:entity.fox.bite") > 0
		})
	})
}

func TestHowFoxesMoveInALeap(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40)
		b.mindless("chicken")
		o, _ := b.put("chicken", 8.5, 64, 0.5)
		e, m := b.put("fox", 0.5, 64, 0.5)
		k := *m.kind
		k.goals = []goal{foxPounces(3), foxStalks(4)}
		m.kind = &k
		b.aimAt(m, o)
		type step struct{ ahead, up, pitch float64 }
		is := func(list ...step) {
			t.Helper()
			for i, want := range list {
				if got := (step{e.Body.Pos.X - 0.5, e.Body.Pos.Y - 64, float64(e.Body.Rot.Pitch)}); math.Abs(got.ahead-want.ahead) > 0.001 || math.Abs(got.up-want.up) > 0.001 || math.Abs(got.pitch-want.pitch) > 0.1 {
					t.Errorf("step %d: %+v, want %+v", i, got, want)
				}
				b.pass(1)
			}
		}
		b.until("it sets out", 60, func() bool { return e.Body.Pos.X > 0.5 })
		is(step{0.203, 0, -1.7}, step{0.516, 0, -1.8}, step{0.889, 0, -1.9}, step{1.295, 0, -2}, step{1.72, 0, -2.1}, step{2.154, 0, -2.2}, step{2.391, 0, -2.4}, step{2.521, 0, -2.5}, step{2.591, 0, -2.5})
		b.pass(5)
		is(step{2.672, 0, -2.5})
		b.until("it leaps", 20, func() bool { return e.Body.Pos.Y > 64 })
		b.pass(1)
		is(step{3.909, 1.548, 7.3}, step{4.306, 2.182, -27.9}, step{4.668, 2.725, 2.1}, step{4.997, 3.178, -24}, step{5.297, 3.544, 6}, step{5.569, 3.825, -15.8}, step{5.817, 4.021, 14.2},
			step{6.043, 4.135, 41.4}, step{6.249, 4.168, 63.3}, step{6.435, 4.123, 65.9}, step{6.606, 3.999, 68}, step{6.76, 3.8, 69.6}, step{6.901, 3.527, 70.8})
	})
}

func TestWhatIsInTheWayOfALeap(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		o, _ := b.put("chicken", 6.5, 64, 0.5)
		e, m := b.put("fox", 0.5, 64, 0.5)
		for name, free := range map[string]bool{
			"air": true, "light": true, "structure_void": true, "glass": false, "stone_slab[type=top]": false, "tripwire": false, "twisting_vines_plant": false, "cobweb": false,
		} {
			b.blocks.Fill(3, 65, -5, 3, 65, 5, name)
			equal(t, name+" is out of the way", foxMayJump(&thought{w: &worker{s: b.Entities, room: b.rooms[0]}, e: e, m: m, b: &e.Body}, o), free)
			b.blocks.Fill(3, 65, -5, 3, 65, 5, "air")
			b.blocks.Fill(3, 64, -5, 3, 64, 5, name)
			equal(t, name+" at its feet is out of the way", foxMayJump(&thought{w: &worker{s: b.Entities, room: b.rooms[0]}, e: e, m: m, b: &e.Body}, o), true)
			b.blocks.Fill(3, 64, -5, 3, 64, 5, "air")
		}
	})
}

func TestFoxesDoNotCreepUpToThoseBelow(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40)
		b.mindless("chicken")
		for _, low := range []int32{0, 1} {
			if low == 1 {
				b.blocks.Fill(5, 63, -13, 13, 63, 13, "air")
				b.blocks.Fill(5, 62, -13, 13, 62, 13, "stone")
			}
			o, prey := b.put("chicken", 10.5, 64-float64(low), 0.5)
			e, m := b.put("fox", 0.5, 64, 0.5)
			k := *m.kind
			k.goals = slices.DeleteFunc(slices.Clone(k.goals), func(g goal) bool { return g.rank > 6 })
			m.kind = &k
			b.aimAt(m, o)
			crouches := false
			b.until("it bites", 300, func() bool {
				crouches = crouches || foxOf(m).shown == foxSneaks|foxTilts && e.Body.Pos.Y > 63.9
				return prey.Dead()
			})
			equal(t, fmt.Sprintf("it crouches before prey %d blocks below", low), crouches, low == 0)
			b.exit(e, entity.Discarded)
			b.exit(o, entity.Discarded)
		}
	})
}

func TestFoxesLookAwayFromTheirPrey(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40)
		b.mindless("chicken")
		o, prey := b.put("chicken", 8.5, 64, 0.5)
		e, m := b.put("fox", 0.5, 64, 0.5)
		watched := geom.Vec3{X: -5.5, Y: 74.4, Z: 0.5}
		watches := false
		k := *m.kind
		k.goals = []goal{foxPounces(3), foxStalks(4), {rank: 12, uses: looks, begin: func(*thought) bool { return watches }, stay: func(*thought) bool { return true }, run: func(t *thought) { t.lookAt(watched, headTurn) }}}
		m.kind = &k
		b.aimAt(m, o)
		x := foxOf(m)
		b.until("it holds its prey", 200, func() bool { return x.ambush.flies && e.Body.OnGround && e.Body.Pos.X > 5 })
		for now := range 50 {
			prey.Health, watches = 4, now > 10
			if b.pass(1); now < 30 {
				continue
			}
			near(t, "its head", math.Abs(float64(between180(e.Body.HeadYaw-90))), 0)
			equal(t, "it holds its prey", x.ambush.flies, true)
		}
	})
}

func TestRewrittenFoxesTakeAim(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 40)
		b.mindless("chicken")
		o, _ := b.put("chicken", 8.5, 64, 0.5)
		e, m := b.put("fox", 0.5, 64, 0.5)
		b.aimAt(m, o)
		b.until("it crouches", 60, func() bool { return foxOf(m).shown == foxSneaks|foxTilts })
		b.pass(5)
		m = b.rewrites(e)
		equal(t, "it still crouches", foxOf(m).shown, foxSneaks|foxTilts)
		aims := 26
		if b.data.Version.Name == "1.21.11" {
			aims = 16
		}
		equal(t, "ticks until it leaps", b.until("it leaps", 60, func() bool { return e.Body.Pos.Y > 64.1 }), aims-5)
		b.rewrites(e)
		b.until("it lands and stands up", 200, func() bool { return foxOf(e.Logic.(*Mob)).shown == 0 && e.Body.OnGround })
	})
}

func TestPetsTellOnlyWhatChanges(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		wolf, _, _ := b.own(p, "wolf", 1.5, 0.5)
		fox, _ := b.put("fox", 3.5, 64, 0.5)
		foxTrusts(fox, p.UUID)
		for _, e := range []*entity.Entity{wolf, fox} {
			m := e.Logic.(*Mob)
			m.Nature.show(b.Entities, e)
			e.MetaDirt = 0
			m.Nature.show(b.Entities, e)
			equal(t, "what others hear again", e.MetaDirt, 0)
		}
	})
}

func TestPetsAlwaysSaveTheirSwitches(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		for kind, names := range map[string][]string{"wolf": {"Sitting", "CollarColor"}, "cat": {"Sitting", "CollarColor"}, "parrot": {"Sitting"}, "ocelot": {"Trusting"}, "fox": {"Sleeping", "Sitting", "Crouching"}} {
			e, _ := b.put(kind, 0.5, 64, 0.5)
			c := b.Save(e)
			for _, name := range names {
				if _, ok := c.Get(name); !ok {
					t.Errorf("a %s without %s: %s", kind, name, nbt.Format(c))
				}
			}
		}
	})
}

func TestPetsAlwaysSaveTheirLooks(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		for _, x := range []struct{ kind, name, list, want string }{
			{"cat", "variant", "cat_variant", `"minecraft:black"`}, {"cat", "sound_variant", "cat_sound_variant", `"minecraft:classic"`}, {"wolf", "variant", "wolf_variant", `"minecraft:pale"`},
			{"wolf", "sound_variant", "wolf_sound_variant", `"minecraft:classic"`}, {"wolf", "anger_end_time", "", "-1L"}, {"fox", "Type", "", `"red"`}, {"fox", "Trusted", "", "[]"},
		} {
			c := nbt.NewCompound()
			c.Put("id", "minecraft:"+x.kind)
			c.Put("Pos", nbt.NewList(nbt.Double, 0.5, 64.0, 0.5))
			e, err := b.Load(c)
			if err != nil {
				t.Fatal(err)
			}
			if x.want = strings.ReplaceAll(x.want, "\"", ""); x.list != "" && b.data.Reg[key.MC(x.list)] == nil {
				x.want = "" // older versions do not have it
			}
			got := ""
			if v, ok := b.Describe(e).Get(x.name); ok {
				got = strings.ReplaceAll(nbt.Format(v), "\"", "")
			}
			equal(t, x.kind+" "+x.name, got, x.want)
		}
	})
}

func TestNobodyWatchesThroughWalls(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 0.5)
		for _, wall := range []string{"air", "stone"} {
			b.place(2, 64, -5, 2, 68, 5, wall)
			_, m := b.put("wolf", 4.5, 64, 0.5)
			k, sees := *m.kind, false
			k.goals = []goal{watches(10, 8)}
			m.kind = &k
			for range 1500 {
				b.pass(1)
				sees = sees || m.mind.watching > 0
			}
			equal(t, "it watches through "+wall, sees, wall == "air")
		}
	})
}

func TestPetsComeAtOnce(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for range 10 {
			e, _, _ := b.own(p, "wolf", 11.4, 0.5)
			edit(e, func(b *entity.Body) { b.Pos.Y, b.OnGround = 64.3, false })
			b.pass(14)
			if far := flat(e, p.Entity); far > 10.7 {
				t.Errorf("it is still %.1f blocks away", far)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestWolvesFearAnyLlama(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 60)
		b.mindless("llama")
		runs := 0
		const tries = 20
		for range tries {
			o, _ := b.put("llama", 8.5, 64, 0.5)
			o.Set(b.Types.Of(o.Type, "Llama", "DATA_STRENGTH_ID"), int32(1))
			e, _ := b.put("wolf", 0.5, 64, 0.5)
			b.pass(60)
			if flat(e, o) > 12 {
				runs++
			}
			b.exit(o, entity.Discarded)
			b.exit(e, entity.Discarded)
		}
		if runs < tries*3/4 {
			t.Errorf("%d of %d wolves run from a weak llama", runs, tries)
		}
	})
}

func TestWolvesBegAgainAndAgain(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, _, _ := b.own(p, "wolf", 5.5, 0.5)
		b.hold(p, "beef", 1)
		slot, told, first := b.Types.Slot("Wolf", "DATA_INTERESTED_ID"), 0, -1
		for now := range 600 {
			e.MetaDirt &^= 1 << slot
			if b.pass(1); e.MetaDirt&(1<<slot) != 0 && e.Meta[slot] == true {
				if told++; first < 0 {
					first = now
				}
			}
		}
		if first > 3 || told < 8 || told > 15 {
			t.Errorf("it begs first after %d ticks and then %d times", first, told)
		}
	})
}

func TestCatsPurrInBed(t *testing.T) {
	petHomes(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.place(1, 64, 0, 1, 64, 0, "red_bed[part=head,facing=north]")
		b.place(1, 64, 1, 1, 64, 1, "red_bed[part=foot,facing=north]")
		_, m, _ := b.own(p, "cat", 3.5, 4.5)
		b.GoToBed(p, Bed{Head: geom.BlockPos{X: 1, Y: 64, Z: 0}, Foot: geom.BlockPos{X: 1, Y: 64, Z: 1}, Way: geom.North}, Sleeps)
		b.until("it lies", 100, func() bool { return m.Nature.(*Cat).pose == catLies })
		b.quiet()
		b.pass(2000)
		n, middling := 0, 0
		for _, x := range b.audience.near {
			if s, ok := x.(*out.Sound); ok && slices.Contains([]string{"minecraft:entity.cat.purr", "minecraft:entity.cat_royal.purr"}, string(s.Name)) {
				if n++; math.Abs(float64(s.Volume)-catPurrLoud) < catPurrVaries/2 {
					middling++
				}
			}
		}
		equal(t, "it purrs", n, 400)
		if middling < 260 || middling > 340 { // three of four, half of them if all were equally likely
			t.Errorf("%d of 400 purrs are neither loud nor quiet", middling)
		}
	})
}

func TestHowLongCatsRest(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 20)
		for _, x := range []struct {
			at    geom.BlockPos
			walls bool
			sits  bool
		}{{geom.BlockPos{X: 3, Y: 64}, false, true}, {geom.BlockPos{X: 7, Y: 64}, false, true}, {geom.BlockPos{X: 8, Y: 64}, false, false}, {geom.BlockPos{X: 7, Y: 64, Z: 7}, false, true}, {geom.BlockPos{X: 4, Y: 64}, true, false}} {
			if x.walls {
				b.place(x.at.X-1, 64, x.at.Z-1, x.at.X+1, 66, x.at.Z+1, "glass")
				b.place(x.at.X, 65, x.at.Z, x.at.X, 65, x.at.Z, "air")
			}
			b.place(x.at.X, 64, x.at.Z, x.at.X, 64, x.at.Z, "chest")
			e, m, _ := b.own(p, "cat", 0.5, 0.5)
			k := *m.kind
			k.goals = []goal{catSitsOnBlocks(6)}
			m.kind = &k
			var turns []int
			sat := false
			for now := range 9000 {
				if b.pass(1); b.sits(e) != sat {
					sat = !sat
					turns = append(turns, now)
				}
			}
			if equal(t, fmt.Sprintf("it sits on a chest at %v", x.at), len(turns) > 0, x.sits); len(turns) == 0 {
				if way := flat(e, p.Entity); x.walls && way < 1 {
					t.Errorf("it is still there")
				}
			}
			for i, now := range turns {
				switch {
				case i == 0:
					if x.at.X == 3 && (now < 50 || now > 70) {
						t.Errorf("it sits after %d ticks", now)
					}
				case i%2 == 1:
					if n := now - turns[i-1]; n < 1190 || n > 3610 {
						t.Errorf("it rests for %d ticks", n)
					}
				default:
					if n := now - turns[i-1]; n < 190 || n > 450 {
						t.Errorf("it stands for %d ticks", n)
					}
				}
			}
			b.exit(e, entity.Discarded)
			b.place(x.at.X-1, 64, x.at.Z-1, x.at.X+1, 66, x.at.Z+1, "air")
		}
	})
}

func TestOcelotsCallSeldom(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 0.5)
		_, m := b.put("ocelot", 4.5, 64, 0.5)
		m.wantsNothing()
		b.quiet()
		b.pass(10000)
		if n := b.heard("minecraft:entity.ocelot.ambient"); n < 6 || n > 13 {
			t.Errorf("it has called %d times", n)
		}
	})
}

func TestShyOnesRunFromWhomTheySee(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 0.5)
		b.mindless("wolf")
		b.put("wolf", 0.5, 64, 1.5)
		for _, wall := range []string{"air", "stone"} {
			b.place(3, 64, -20, 3, 68, 20, wall)
			for _, kind := range []string{"cat", "ocelot", "fox"} {
				e, m := b.put(kind, 6.5, 64, 0.5)
				k, runs := *m.kind, false
				k.goals = slices.DeleteFunc(slices.Clone(k.goals), func(g goal) bool { return g.rank > 4 })
				m.kind = &k
				for range 60 {
					b.pass(1)
					runs = runs || m.mind.at < len(m.mind.way)
				}
				equal(t, fmt.Sprintf("a %s runs with %s between them", kind, wall), runs, wall == "air")
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func TestSpectatorsHearCalls(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.SetMode(p, Spectator)
		_, m := b.put("wolf", 4.5, 64, 0.5)
		m.wantsNothing()
		b.quiet()
		b.pass(2000)
		equal(t, "calls", len(b.audience.near) > 2, true)
	})
}

func TestFoxesGetUpForAWalk(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 25)
		var foxes [5]*Mob
		for i := range foxes {
			_, foxes[i] = b.put("fox", float64(4*i)-8, 64, 0.5)
		}
		sat, walks := [len(foxes)]bool{}, 0
		for range 10000 {
			b.pass(1)
			for i, m := range foxes {
				x := foxOf(m)
				sits := x.shown == foxSits
				if sat[i] && !sits && x.turns > 0 && m.mind.at < len(m.mind.way) {
					walks++
				}
				sat[i] = sits
			}
		}
		if walks < 3 {
			t.Errorf("they have got up for %d walks", walks)
		}
	})
}

func TestFoxesStandBeforeTheySleep(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.shade(true)
		b.join("Anna", 0.5, 64, 40)
		e, m := b.put("fox", 0.5, 64, 0.5)
		k, x := *m.kind, foxOf(m)
		k.goals = []goal{foxNaps(6)}
		m.kind = &k
		var took []int
		for range 40 {
			took = append(took, b.until("it sleeps", foxDozes, func() bool { return x.bits == foxSleeps }))
			b.shade(false)
			b.pass(4)
			b.shade(true)
		}
		slices.Sort(took)
		if took[4] > 40 || took[20] < 35 || took[20] > 105 || took[35] < 100 {
			t.Errorf("it stands for %v ticks", took)
		}

		k.goals = append(k.goals, goal{rank: 11, uses: walks, begin: func(t *thought) bool { return t.leave(geom.Vec3{X: 6.5, Y: 64, Z: 0.5}, 1) }, stay: walking, end: halts})
		for range 12 {
			b.exit(e, entity.Discarded)
			b.shade(false)
			e, m = b.put("fox", 0.5, 64, 0.5)
			m.kind = &k
			b.pass(8)
			at := e.Body.Pos
			b.shade(true)
			b.until("it sleeps after its walk", 100+foxDozes, func() bool { return foxOf(m).shown == foxSleeps })
			if e.Body.Pos.X < 5 || at.X > 4 {
				t.Errorf("it sleeps at %v, and was at %v", e.Body.Pos, at)
			}
		}
	})
}

// TestArmsThatClientsDoNotMove feeds, tames and shears. The player sees its own arm move then, and others see it once.
func TestArmsThatClientsDoNotMove(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		tells := slices.Contains(b.data.Packets["play.serverbound"], "swing")
		p, c := b.join("Anna", 0.5, 64, 0.5)
		for _, x := range []struct {
			kind, item string
			young      bool
			want       int
		}{
			{"wolf", "bone", false, 1}, {"wolf", "beef", false, 1}, {"fox", "sweet_berries", false, 1}, {"cow", "wheat", false, 1}, {"horse", "sugar", false, 1}, {"sheep", "shears", false, 1},
			{"cow", "wheat", true, 0}, {"cat", "cod", false, 0}, {"cow", "bucket", false, 0},
		} {
			for _, off := range []bool{false, true} {
				e, _ := b.put(x.kind, 1.5, 64, 0.5)
				if x.young {
					b.SetGrowth(e, -childhood)
				}
				p.Inventory.Set(p.slot(!off), item.Stack{})
				p.Inventory.Set(p.slot(off), b.one("minecraft:"+key.Key(x.item)))
				b.pass(wavesFor)
				b.audience.watchers, c.got = nil, nil
				what := x.item + " for a " + x.kind
				equal(t, what, b.Interact(p, e, Touch{Off: off}), true)
				code := out.SwingMain
				if off {
					code = out.SwingOff
				}
				arms := func(list []out.Message) (n int) {
					for _, m := range list {
						if a, ok := m.(*out.Animation); ok && a.ID == int32(p.ID) && a.Code == code {
							n++
						}
					}
					return n
				}
				equal(t, what+": the player sees its arm", arms(c.got), x.want)
				seen := 0
				if tells {
					seen = x.want
				}
				equal(t, what+": others see its arm", arms(b.audience.watchers), seen)
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func TestYoungChickensHaveAVoiceOfTheirOwn(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		e, _ := b.put("chicken", 0.5, 64, 0.5)
		b.SetGrowth(e, -childhood)
		for _, sound := range []string{"ambient", "hurt", "death"} {
			want := key.Key("minecraft:entity.baby_chicken." + sound)
			if b.data.ID(sounds, want) == registry.None {
				want = key.Key("minecraft:entity.chicken." + sound)
			}
			name, _, pitch := b.voiceOf(e, sound)
			if name != want || pitch < 1.29 || pitch > 1.71 {
				t.Errorf("%s: %s with a pitch of %.2f, want %s", sound, name, pitch, want)
			}
		}
	})
}

func TestHuntersJumpDeeper(t *testing.T) {
	for _, x := range []struct {
		kind         string
		health, full float32
		level        uint8
		deepest      int32
	}{
		{"zombie", 20, 20, hard, 16}, {"zombie", 20, 20, normal, 12}, {"zombie", 20, 20, easy, 8}, {"zombie", 15, 20, hard, 11}, {"zombie", 10, 20, hard, 6}, {"zombie", 10, 20, normal, 3},
		{"zombie", 13.65, 20, hard, 10}, {"zombie", 50, 100, hard, 20}, {"zombie", 50, 100, easy, 12}, {"zombie", 120, 300, normal, 19}, {"ocelot", 20, 20, peaceful, 4},
		{"wolf", 8, 8, hard, 8}, {"wolf", 8, 8, normal, 4}, {"wolf", 8, 8, easy, 3}, {"calm wolf", 8, 8, hard, 3}, {"calm zombie", 20, 20, hard, 3},
		{"creeper", 4, 20, easy, 6}, {"creeper", 10, 20, easy, 12}, {"creeper", 10, 20, hard, 12},
	} {
		for _, high := range []int32{x.deepest, x.deepest + 1} {
			b := newPackLab(t, "26.4.1", &testSky{darkness: night})
			b.rules.difficulty = x.level
			b.mindless("cow")
			prey, _ := b.put("cow", 6.5, 64, 0.5)
			b.place(0, 64, 0, 0, 63+high, 0, "stone")
			kind, calm := strings.CutPrefix(x.kind, "calm ")
			e, m := b.put(kind, 0.5, 64+float64(high), 0.5)
			m.Register(b.known.maxHealth)
			m.SetBase(b.known.maxHealth, float64(x.full))
			m.Health, m.kind = x.health, &species{goals: []goal{{uses: walks, begin: func(t *thought) bool { return t.mayLook() && t.leave(prey.Body.Pos, 1) }, stay: walking, end: halts}}, costs: m.kind.costs}
			for range 100 {
				if !calm {
					b.aimAt(m, prey)
				}
				b.pass(1)
			}
			equal(t, fmt.Sprintf("a %s with %v of %v health jumps %d blocks on level %d", x.kind, x.health, x.full, high, x.level), e.Body.Pos.Y < 64+float64(high)-1.5, high == x.deepest)
		}
	}
}

func TestWhenBeingsCall(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 0.5)
		const cows = 40
		first := func(change func(e *entity.Entity, m *Mob)) (sum int) {
			for range cows {
				e, m := b.put("cow", 4.5, 64, 0.5)
				m.wantsNothing()
				change(e, m)
				b.quiet()
				for b.heard("minecraft:entity.cow.ambient") == 0 && sum < cows*400 {
					b.pass(1)
					sum++
				}
				b.exit(e, entity.Discarded)
			}
			return sum / cows
		}
		pause := int(b.kinds[b.Types.ID("minecraft:cow")].calls)
		for _, x := range []struct {
			what   string
			change func(e *entity.Entity, m *Mob)
			after  int
		}{
			{"born", func(*entity.Entity, *Mob) {}, 0},
			{"without a mind", func(_ *entity.Entity, m *Mob) { m.Still = true }, 0},
			{"hurt", func(e *entity.Entity, _ *Mob) { b.pass(5); b.Hurt(e, b.Damage("minecraft:generic"), 1) }, pause},
		} {
			// The chance grows by a thousandth in each tick, which makes about 39 ticks.
			if n := first(x.change); n < x.after+25 || n > x.after+55 {
				t.Errorf("a cow %s calls after %d ticks", x.what, n)
			}
		}
	})
}

func TestHowOftenBeingsCall(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		for pause, kinds := range map[int32]string{
			80: "zombie skeleton villager bat ghast", 120: "cow wolf cat fox parrot happy_ghast strider pig", 200: "turtle", 400: "horse donkey mule llama trader_llama camel skeleton_horse zombie_horse", 900: "ocelot",
		} {
			for kind := range strings.FieldsSeq(kinds) {
				if k := b.kinds[b.Types.ID(key.MC(kind))]; k.calls != pause {
					t.Errorf("a %s is quiet for %d ticks, want %d", kind, k.calls, pause)
				}
			}
		}
	})
}

func TestStrayWolvesAreLoadedWeak(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		wild, _ := b.put("wolf", 4.5, 64, 0.5)
		tame, _, _ := b.own(p, "wolf", 5.5, 0.5)
		for _, x := range []struct {
			e    *entity.Entity
			want float32
		}{{wild, wildWolfHealth}, {tame, tame.Logic.(*Mob).maxed(b)}} {
			again, err := b.Load(b.Save(x.e))
			if err != nil {
				t.Fatal(err)
			}
			equal(t, "most health", again.Logic.(*Mob).maxed(b), x.want)
		}

		strong := wild.Logic.(*Mob)
		strong.Register(b.known.maxHealth)
		strong.SetBase(b.known.maxHealth, 40)
		b.SetHealth(wild, 40)
		if err := b.Rewrite(wild, b.Save(wild).PutBool("PersistenceRequired", true)); err != nil {
			t.Fatal(err)
		}
		equal(t, "most health of one that a plugin writes to", wild.Logic.(*Mob).maxed(b), 40)
		again, err := b.Load(b.Save(wild))
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "health of one that had too much", again.Logic.(*Mob).Health, wildWolfHealth)
	})
}

func TestFoxesRestAlone(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.mindless("cow")
		for _, x := range []struct {
			what string
			put  func()
			want bool
		}{
			{"nobody", func() {}, true}, {"a cow", func() { b.put("cow", 8.5, 64, 0.5) }, false}, {"a cow far away", func() { b.put("cow", 14.5, 64, 0.5) }, true},
			{"a cow behind a wall", func() { b.place(4, 64, -9, 4, 70, 9, "stone"); b.put("cow", 8.5, 64, 0.5) }, false},
		} {
			_, m := b.put("fox", 0.5, 64, 0.5)
			k, sits := *m.kind, false
			k.goals = []goal{foxRests(11)}
			m.kind = &k
			x.put()
			for range 2000 {
				b.pass(1)
				sits = sits || foxOf(m).shown == foxSits
			}
			equal(t, "it rests with "+x.what, sits, x.want)
			for _, o := range b.all() {
				b.exit(o, entity.Discarded)
			}
		}
	})
}

func TestFoxesRunOutOfTheSun(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 28)
		for z := int32(-2); z < 2; z++ { // the sun does not shine from x = 16 on
			c := b.level.Blocks.Column(geom.ChunkPos{X: 1, Z: z})
			for i := range c.Sec {
				if err := c.SetLevels(world.Sky, i, world.Uniform(false)); err != nil {
					t.Fatal(err)
				}
			}
		}
		e, m := b.put("fox", 12.5, 64, 0.5)
		k := *m.kind
		k.goals = []goal{foxSeeksShade(6)}
		m.kind = &k
		stays := func(what string) {
			b.pass(100)
			at := e.Body.Pos
			for range 1000 {
				if b.pass(1); flat(e, &entity.Entity{Body: entity.Body{Pos: at}}) > 0.1 {
					t.Fatalf("%s it goes from %v to %v", what, at, e.Body.Pos)
				}
			}
		}
		sky := b.env.Sky.(*testSky)
		sky.darkness = night
		stays("at night")
		sky.darkness = 0
		b.until("it is in the shade", 20000, func() bool { return e.Body.Pos.X >= 16 && m.mind.at >= len(m.mind.way) })
		stays("in the shade")
	})
}

func TestWhenFoxesRunInTheSun(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 28)
		waits := map[int]int{}
		for range 10 {
			e, m := b.put("fox", 0.5, 64, 0.5)
			k := *m.kind
			k.goals = []goal{foxSeeksShade(6)}
			m.kind = &k
			for now, last, first := 1, 0, true; now < 1000; now++ {
				at := e.Body.Pos
				if b.pass(1); flat(e, &entity.Entity{Body: entity.Body{Pos: at}}) < 0.003 {
					continue
				}
				if wait := now - last; first {
					first = false
					waits[wait/2+1000]++
				} else if wait > 1 {
					waits[wait]++
				}
				last = now
			}
			b.exit(e, entity.Discarded)
		}
		// A fox that finds no place waits once more, which happens seldom.
		if on := waits[1000+50]; on < 8 {
			t.Errorf("%d of 10 foxes run for the first time after 100 ticks", on)
		}
		on, all := waits[195]+waits[196], 0
		for wait, n := range waits {
			if wait < 1000 {
				all += n
			}
		}
		if all < 25 || on < all*9/10 {
			t.Errorf("%d of %d foxes run again after 195 ticks: %v", on, all, waits)
		}
	})
}

func TestRewrittenFoxesGoOn(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 28)
		e, m := b.put("fox", 0.5, 64, 0.5)
		k := *m.kind
		k.goals = []goal{foxSeeksShade(6)}
		m.kind = &k
		for range 20 {
			b.pass(7)
			b.rewrites(e).kind = &k
		}
		if at := e.Body.Pos; math.Hypot(at.X-0.5, at.Z-0.5) < 0.5 {
			t.Error("it does not run out of the sun")
		}
	})
}

func TestBeingsWantSomethingInTheirFirstTick(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		for range 4 { // with odd and even numbers
			e, m := b.put("cow", 0.5, 64, 0.5)
			asked := 0
			m.kind = &species{goals: []goal{{begin: func(*thought) bool { asked++; return false }}}}
			b.pass(1)
			equal(t, "in the first tick", asked, 1)
			b.pass(10)
			equal(t, "in ten more", asked, 6)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestCatsLookForASeatAtOnce(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", -2.5, 64, 0.5)
		b.place(3, 64, 0, 3, 64, 0, "chest")
		for range 6 {
			e, _, _ := b.own(p, "cat", 0.5, 0.5)
			equal(t, "it goes there after", b.until("it goes", 60, func() bool { return e.Body.Pos.X != 0.5 }), 40)
			b.exit(e, entity.Discarded)

			e, _, _ = b.own(p, "cat", 0.5, 0.5)
			edit(e, func(b *entity.Body) { b.OnGround = true })
			if n := b.until("it goes", 60, func() bool { return e.Body.Pos.X != 0.5 }); n > 2 {
				t.Errorf("from the ground it goes after %d ticks", n)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestOtherCatsLeaveTheBedAlone(t *testing.T) {
	petHomes(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		b.place(0, 64, 0, 0, 64, 0, "red_bed[part=foot,facing=east]")
		b.place(1, 64, 0, 1, 64, 0, "red_bed[part=head,facing=east]")
		first, _, _ := b.own(p, "cat", -1.5, 0.5)
		other, m, _ := b.own(p, "cat", 0.5, 7.5)
		k := *m.kind
		k.goals = slices.DeleteFunc(slices.Clone(k.goals), func(g goal) bool { return g.rank > 5 })
		m.kind = &k
		bed := Bed{Head: geom.BlockPos{X: 1, Y: 64, Z: 0}, Foot: geom.BlockPos{X: 0, Y: 64, Z: 0}, Way: geom.East}
		if b.GoToBed(p, bed, Sleeps) != Sleeps {
			t.Fatal("she cannot sleep")
		}
		b.until("the first one lies", 60, func() bool { return first.Logic.(*Mob).Nature.(*Cat).pose == catLies })
		at := other.Body.Pos
		b.pass(100)
		if far := math.Sqrt(between(other.Body.Pos, at)); far > 0.5 || at.Z < 2 {
			t.Errorf("the other one goes on from %v to %v", at, other.Body.Pos)
		}
	})
}

func TestBodiesFollowHeads(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		for _, x := range []struct {
			yaw   float64 // that it looks to
			ticks int
			want  float32 // where its head stays afterwards
		}{{60, 40, 60}, {-90, 60, -90}, {60, 7, 0}, {150, 16, 75}} {
			e, m := b.put("cow", 0.5, 64, 0.5)
			at, turns := geom.Vec3{X: 0.5 - 9*math.Sin(x.yaw*math.Pi/180), Y: 64 + float64(m.eyes), Z: 0.5 + 9*math.Cos(x.yaw*math.Pi/180)}, true
			m.kind = &species{goals: []goal{{uses: looks, begin: func(*thought) bool { return turns }, stay: func(*thought) bool { return turns }, run: func(t *thought) { t.lookAt(at, headTurn) }}}}
			b.pass(x.ticks)
			turns = false
			b.pass(40)
			near(t, fmt.Sprintf("its head after %d ticks to %v", x.ticks, x.yaw), float64(e.Body.HeadYaw), float64(x.want))
			equal(t, "it turns itself", e.Body.Rot.Yaw, 0)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestLoversMeet(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.place(5, 64, 5, 9, 65, 9, "stone")
		b.place(6, 64, 6, 8, 65, 8, "air")
		for _, name := range []string{"fox", "cat"} {
			var pair [2]*entity.Entity
			for i := range pair {
				at := geom.Vec3{X: 6.5 + 2*float64(i), Y: 64, Z: 7.5}
				if pair[i], _ = b.put(name, at.X, at.Y, at.Z); name == "cat" { // the other one is more than ten blocks away from its owner, whom it cannot reach
					petOf(pair[i].Logic.(*Mob)).Owner = p.UUID
				}
				pair[i].Logic.(*Mob).Love = 600
			}
			b.pass(4)
			equal(t, name+": both are on their way", pair[0].Body.Pos.X > 6.55 && pair[1].Body.Pos.X < 8.45, true)
			b.pass(12)
			if d := pair[1].Body.Pos.X - pair[0].Body.Pos.X; name == "fox" && (d < 0.7 || d > 1) {
				t.Errorf("foxes stop %v blocks from each other", d)
			}
			b.pass(8)
			if at := pair[0].Body.Pos; name == "cat" && at.Z > 7.52 {
				t.Errorf("the cat does not turn to the one that has gone on, but stands at %v", at)
			}
			for _, e := range pair {
				b.exit(e, entity.Discarded)
			}
		}
	})
}

// TestWolvesOfPlayersWhoAreAway puts a wolf of Anna beside one whose owner is not there and that sits down for this reason. They
// have a young one when hers wants it at once, but not when it wants to go to her first.
func TestWolvesOfPlayersWhoAreAway(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.place(5, 64, 5, 9, 65, 9, "stone")
		b.place(6, 64, 6, 8, 65, 8, "air")
		for young, x := range []float64{8.5, 6.5} { // 10.6 and 9.2 blocks from her
			_, m, _ := b.own(p, "wolf", x, 7.5)
			other, _ := b.put("wolf", 15-x, 64, 7.5)
			o := other.Logic.(*Mob)
			petOf(o).Owner, o.Love, m.Love = entity.UUID{1}, 600, 600
			b.pass(140)
			equal(t, "wolves", len(b.of("wolf")), 2+young)
			equal(t, "it sits", petOf(o).down, true)
			for _, e := range b.of("wolf") {
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func TestPetsGiveUpWhereNoWayLeadsOn(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.place(5, 64, 5, 9, 65, 9, "stone")
		b.place(6, 64, 6, 8, 65, 8, "air")
		e, m, _ := b.own(p, "cat", 8.5, 7.5)
		k := *m.kind
		k.goals = slices.DeleteFunc(slices.Clone(k.goals), func(g goal) bool { return g.rank != 5 })
		m.kind = &k
		b.pass(10)
		equal(t, "it follows", m.mind.goals != 0 && e.Body.Pos.X < 8, true)
		b.pass(30)
		equal(t, "it still does", m.mind.goals, 0)
	})
}

func TestPetsStayWhereTheyLand(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for range 12 {
			e, m, _ := b.own(p, "wolf", 0.5, 16.5)
			k := *m.kind
			k.goals = slices.DeleteFunc(slices.Clone(k.goals), func(g goal) bool { return g.rank != 6 })
			m.kind = &k
			b.until("it teleports", 60, func() bool { return between(e.Body.Pos, p.Body.Pos) < 36 })
			b.pass(1)
			at := e.Body.Pos
			b.pass(20)
			if d := between(at, e.Body.Pos); d > 0.01 {
				t.Errorf("it lands at %v and goes on to %v", at, e.Body.Pos)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestArmsFinishHalfASwing(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p, c := b.join("Anna", 0.5, 64, 0.5)
		c.got = nil
		for range 30 {
			b.waves(p, 0)
			b.pass(1)
		}
		equal(t, "swings in 30 ticks of clicks", count[*out.Animation](c.got), 8)
	})
}

// TestArmsMoveAtSomeBeings clicks where the official servers send a swing to the player, and where they do not.
func TestArmsMoveAtSomeBeings(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		for _, x := range []struct {
			item, being string
			swings      bool
		}{
			{"cow_spawn_egg", "cow", true}, {"pig_spawn_egg", "cow", false}, {"villager_spawn_egg", "villager", true}, {"golden_apple", "zombie_villager", true}, {"honeycomb", "copper_golem", true},
			{"iron_boots", "armor_stand", true}, {"shears", "sheep", true}, {"shears", "snow_golem", false}, {"shears", "mooshroom", false}, {"", "oak_boat", false}, {"", "minecart", b.data.Version.Protocol >= 777},
		} {
			p, c := b.join("Anna", 0.5, 64, 0.5)
			at := geom.Vec3{X: 1.5, Y: 64, Z: 0.5}
			var e *entity.Entity
			switch x.being {
			case "armor_stand":
				e, _ = b.stand(t, at)
			case "oak_boat", "minecart":
				e = b.launch(x.being, at.X, at.Y, at.Z)
			default:
				e, _ = b.put(x.being, at.X, at.Y, at.Z)
			}
			if x.being == "zombie_villager" {
				b.afflict(e, "weakness", 0, 1000)
			}
			if x.item != "" {
				b.hold(p, x.item, 2)
			}
			c.got = nil
			b.Interact(p, e, Touch{})
			equal(t, x.item+" on "+x.being, count[*out.Animation](c.got) > 0, x.swings)
			b.exit(e, entity.Discarded)
			b.exit(p.Entity, entity.Quit)
		}
		e, m := b.put("strider", 1.5, 64, 0.5)
		m.Gear[Saddle] = b.stack("saddle", 1)
		p, c := b.join("Anna", 0.5, 64, 0.5)
		b.hold(p, "warped_fungus_on_a_stick", 1)
		equal(t, "rides", b.Mount(p.Entity, e), true)
		c.got = nil
		equal(t, "urges the strider", b.UseItem(p, false), true)
		equal(t, "a rod on a strider", count[*out.Animation](c.got), 1)
	})
}

func TestCatsLieOnTheirSeats(t *testing.T) {
	petHomes(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		b.place(0, 64, 0, 0, 64, 0, "red_bed[part=foot,facing=east]")
		b.place(1, 64, 0, 1, 64, 0, "red_bed[part=head,facing=east]")
		e, m, _ := b.own(p, "cat", -2.5, 0.5)
		b.pass(6)
		if bed := (Bed{Head: geom.BlockPos{X: 1, Y: 64, Z: 0}, Foot: geom.BlockPos{X: 0, Y: 64, Z: 0}, Way: geom.East}); b.GoToBed(p, bed, Sleeps) != Sleeps {
			t.Fatal("she cannot sleep")
		}
		b.pass(60)
		equal(t, "it lies", b.metaOf(e, "Cat", "IS_LYING"), any(true))
		equal(t, "it sits, too", b.sits(e), true)
		at := e.Body.Pos
		for range 231 {
			if b.pass(1); e.Body.Pos != at {
				t.Fatal("it gets up")
			}
		}
		b.WakeUp(p)
		b.setPlace(e, geom.Vec3{X: -3.5, Y: 64, Z: 0.5}, geom.Rot{})
		k := *m.kind
		k.goals = slices.DeleteFunc(slices.Clone(k.goals), func(g goal) bool { return g.rank > 6 })
		m.kind = &k
		n := b.until("it goes back to its seat", 60, func() bool { return e.Body.Pos.X > -3.49 })
		if n < 18 || n > 20 {
			t.Errorf("it goes back after %d ticks", n)
		}
	})
}

// Cats that already walk turn to the bed, too, and no stroll, seat or hit makes them slower.
func TestCatsHurryToBed(t *testing.T) {
	petHomes(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.place(0, 64, 0, 0, 64, 0, "red_bed[part=foot,facing=east]")
		b.place(1, 64, 0, 1, 64, 0, "red_bed[part=head,facing=east]")
		bed := Bed{Head: geom.BlockPos{X: 1, Y: 64, Z: 0}, Foot: geom.BlockPos{X: 0, Y: 64, Z: 0}, Way: geom.East}
		for _, x := range []struct {
			from        float64
			cats        int
			hit         int // after so many ticks
			least, most int // ticks until the last push
		}{{-2.5, 5, 40, 14, 14}, {-7.5, 40, 0, 33, 37}, {-7.5, 5, 14, 33, 37}, {-10, 10, 0, 42, 48}} {
			for range x.cats {
				p, _ := b.join("Anna", 0.5, 64, 2.5)
				e, _, _ := b.own(p, "cat", x.from, 0.5)
				if b.pass(5); b.GoToBed(p, bed, Sleeps) != Sleeps {
					t.Fatal("she cannot sleep")
				}
				last := 0
				for n := range 60 {
					if n > 0 && n == x.hit {
						b.Hurt(e, b.Damage("minecraft:hot_floor"), 1)
					}
					at := e.Body.Pos
					if b.pass(1); math.Hypot(e.Body.Pos.X-at.X, e.Body.Pos.Z-at.Z) > .08 {
						last = n + 1
					}
				}
				if last < x.least || last > x.most {
					t.Errorf("from %v, hit after %d ticks, it walks for %d ticks, want %d to %d", x.from, x.hit, last, x.least, x.most)
				}
				b.exit(e, entity.Discarded)
				b.Leave(p)
			}
		}
	})
}

func TestCatsLookAroundOnTheirSeats(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 3.5)
		b.place(3, 64, 0, 3, 64, 0, "chest")
		e, _, _ := b.own(p, "cat", 0.5, 0.5)
		b.until("it sits", 200, func() bool { return b.sits(e) })
		b.pass(20)
		head := e.Body.HeadYaw
		b.until("it turns its head", 1000, func() bool { return e.Body.HeadYaw != head })
		equal(t, "it still sits", b.sits(e), true)
	})
}

func TestHowFarPetsWatch(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for kind, far := range map[string]float64{"fox": 24, "wolf": 8, "cat": 10, "ocelot": 10} {
			for _, off := range []float64{-0.5, 0.5} {
				e, m := b.put(kind, 0.5+far+off, 64, 0.5)
				k := *m.kind
				k.goals = slices.DeleteFunc(slices.Clone(k.goals), func(g goal) bool { return g.name != "look_at_player" })
				m.kind = &k
				seen := false
				for i := 0; i < 1500 && !seen; i++ {
					b.pass(1)
					seen = m.mind.watching > 0 && m.mind.watch == p.ID
				}
				equal(t, fmt.Sprintf("a %s watches from %v blocks", kind, far+off), seen, off < 0)
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func TestFoxesLookAheadWhenTheyStand(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		e, m := b.put("fox", 0.5, 64, 0.5)
		k := *m.kind
		k.goals = slices.DeleteFunc(slices.Clone(k.goals), func(g goal) bool { return g.rank < 12 || g.name == "fox_perch_and_search" })
		m.kind = &k
		head := e.Body.HeadYaw
		for now := range 2000 {
			if b.pass(1); e.Body.HeadYaw != head {
				t.Fatalf("it looks around after %d ticks", now)
			}
		}
	})
}

func TestFallingPetsGoOn(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.place(11, 64, 0, 11, 66, 0, "stone")
		e, _, _ := b.own(p, "wolf", 11.5, 0.5)
		b.setPlace(e, geom.Vec3{X: 11.5, Y: 67, Z: 0.5}, geom.Rot{})
		b.until("it jumps", 40, func() bool { return e.Body.Pos.Y < 67 })
		for was := e.Body.Pos.X; !e.Body.OnGround; was = e.Body.Pos.X {
			if b.pass(1); e.Body.Pos.X >= was || e.Body.Rot.Yaw != 90 {
				t.Fatalf("at the height of %v it turns back: %v after %v, yaw %v", e.Body.Pos.Y, e.Body.Pos.X, was, e.Body.Rot.Yaw)
			}
		}
	})
}

func TestWhomWolvesForget(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		for i, x := range []struct {
			prey  string
			tame  bool
			after int // ticks behind a wall until the wolf forgets it, 0 for never
		}{{"skeleton", true, 0}, {"skeleton", false, 0}, {"sheep", false, 2}} {
			z := int32(8*i - 8)
			o, other := b.put(x.prey, 6.5, 64, float64(z)+0.5)
			other.Still = true
			e, m := b.put("wolf", 0.5, 64, float64(z)+0.5)
			m.Attributes.SetBase(b.known.speed, 0)
			if x.tame {
				petOf(m).Owner = entity.UUID{1}
			}
			b.until("it hunts the "+x.prey, 400, func() bool { return m.mind.target == o.ID })
			b.place(5, 64, z-1, 5, 66, z+1, "stone")
			for now := 1; now <= 200; now++ {
				if b.pass(1); m.mind.target != o.ID && (x.after == 0 || now < x.after-1) || m.mind.target == o.ID && x.after > 0 && now > x.after {
					t.Errorf("after %d ticks a wolf hunts the %s behind the wall: %v", now, x.prey, m.mind.target == o.ID)
					break
				}
			}
			b.exit(e, entity.Discarded)
			b.exit(o, entity.Discarded)
		}
	})
}

// TestOthersHearWhomBeingsGoTo has a wolf and a fox that run at their prey, and two cows in love. All of them only go to somebody.
func TestOthersHearWhomBeingsGoTo(t *testing.T) {
	petLabs(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		r := &ranger{wants: Ways}
		b.env.Listener, b.Entities.hears = r, Ways
		b.join("Anna", 0.5, 64, 40)
		b.mindless("sheep")
		only := func(m *Mob, name string) {
			k := *m.kind
			k.goals = slices.DeleteFunc(slices.Clone(k.goals), func(g goal) bool { return g.name != name })
			m.kind = &k
		}
		for hunter, prey := range map[string]string{"wolf": "sheep", "fox": "sheep"} {
			o, _ := b.put(prey, 12.5, 64, 0.5)
			e, m := b.put(hunter, 0.5, 64, 0.5)
			only(m, "melee_attack")
			b.aimAt(m, o)
			r.asked = nil
			b.pass(40)
			if len(r.asked) == 0 || slices.Contains(r.asked, "routefalse") {
				t.Errorf("a %s after a %s: %q", hunter, prey, r.asked)
			}
			b.exit(e, entity.Discarded)
			b.exit(o, entity.Discarded)
		}
		for i := range 2 {
			_, m := b.put("cow", 0.5+6*float64(i), 64, 0.5)
			only(m, "breed")
			m.Love = 600
		}
		r.asked = nil
		b.pass(40)
		if n := len(r.asked); n == 0 || n > 30 || slices.Contains(r.asked, "routefalse") {
			t.Errorf("two cows in love look %d times: %q", n, r.asked)
		}
	})
}

func TestCatsGoBackToTheirSeats(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 20)
		b.place(3, 64, 0, 3, 64, 0, "chest")
		// It looks for the way once in 40 ticks, of which those on its seat count backwards. After 60 ticks that is in the air, where it cannot.
		for sat, want := range map[int]int{39: 21, 46: 28, 52: 34, 60: 42, 69: 11, 78: 20} {
			e, m, _ := b.own(p, "cat", 0.5, 0.5)
			k := *m.kind
			k.goals = []goal{catSitsOnBlocks(6)}
			m.kind = &k
			b.until("it goes", 60, func() bool { return e.Body.Pos.X > 0.5 })
			equal(t, "it sits after", b.until("it sits", 60, func() bool { return b.sits(e) }), 20)
			b.pass(15)
			if x := e.Body.Pos.X; math.Abs(x-3.431) > 0.001 { // it does not run on when it lands
				t.Errorf("it sits at %v", x)
			}
			b.pass(sat - 15)
			b.setPlace(e, geom.Vec3{X: 0.5, Y: 64.5, Z: 0.5}, geom.Rot{})
			edit(e, func(b *entity.Body) { b.OnGround = false })
			equal(t, fmt.Sprintf("pushed off after %d ticks it goes back after", sat), b.until("it goes back", 90, func() bool { return e.Body.Pos.X > 0.5 }), want)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestWhichSeatCatsLikeBest(t *testing.T) {
	petHomes(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", -1.5, 64, 2.5)
		for _, x := range []struct {
			best, other geom.BlockPos
			on          string // the best one
		}{
			{geom.BlockPos{X: 3, Z: 3}, geom.BlockPos{X: 4}, ""}, {geom.BlockPos{X: -4, Z: 4}, geom.BlockPos{X: 5}, ""}, {geom.BlockPos{Z: 4}, geom.BlockPos{X: 4}, ""}, {geom.BlockPos{X: 4}, geom.BlockPos{X: -4}, ""},
			{geom.BlockPos{Z: 4}, geom.BlockPos{Z: -4}, ""}, {geom.BlockPos{X: 5}, geom.BlockPos{X: 2}, "stone"}, {geom.BlockPos{X: 5}, geom.BlockPos{X: 2}, "torch"},
		} {
			x.best.Y, x.other.Y = 64, 64
			for _, at := range []geom.BlockPos{x.best, x.other} {
				b.place(at.X, 64, at.Z, at.X, 64, at.Z, "chest")
			}
			if x.on != "" {
				b.place(x.other.X, 65, x.other.Z, x.other.X, 65, x.other.Z, x.on)
			}
			e, m, _ := b.own(p, "cat", 0.5, 0.5)
			at := &m.Nature.(*Cat).perch.spot
			b.until("it finds a seat", 10, func() bool { return *at != geom.BlockPos{} })
			equal(t, fmt.Sprintf("of %v and %v below %q it finds", x.best, x.other, x.on), *at, x.best)
			b.exit(e, entity.Discarded)
			b.place(-6, 64, -6, 6, 65, 6, "air")
		}
	})
}

// TestFoxesInLoveStay: on the official servers foxes in love went to each other in spite of a player, a wolf or a chicken close by.
func TestFoxesInLoveStay(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", -3.5, 64, 0.5)
		for i, love := range []int32{600, 0} {
			e, m := b.put("fox", 0.5, 64, 0.5)
			o, x := b.put("fox", 6.5, 64, 0.5)
			m.Love, x.Love = love, love
			b.pass(60)
			equal(t, fmt.Sprintf("they meet, love %d", love), flat(e, o) < 3, love > 0)
			equal(t, "young ones", len(b.of("fox")) > 2, i == 0)
			for _, e := range b.of("fox") {
				b.exit(e, entity.Discarded)
			}
		}
	})
}
