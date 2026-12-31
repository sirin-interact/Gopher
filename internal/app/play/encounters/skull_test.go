package encounters

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// skullShot is a shot that a listener has seen.
type skullShot struct {
	tick, head int
	blue       bool
	at, way    geom.Vec3
}

// skullShots notes all shots of a wither and lets none of them happen.
func (b *lab) skullShots(e *entity.Entity, tick *int) *[]skullShot {
	list := &[]skullShot{}
	b.ears.refuse = only("Launching", "Hurting")
	b.ears.meddle = func(call string, x *entity.Entity, _ any) {
		if call != "Launching wither_skull" {
			return
		}
		head := slices.IndexFunc([]int{0, 1, 2}, func(i int) bool { return apart(skullStart(e, i), x.Body.Pos) < 1e-9 })
		*list = append(*list, skullShot{*tick, head, isBlueSkull(x), x.Body.Pos, x.Body.Vel})
	}
	return list
}

func TestRhythmOfTheHeads(t *testing.T) {
	eachVersion(t, func(b *lab) {
		for _, c := range []struct {
			name             string
			prey             bool
			difficulty       uint8
			black, blue      bool
			least, most, now int // ticks between the shots of a side head
		}{
			{"with a target", true, normal, true, false, 40, 59, 0},
			{"with a target on easy", true, easy, true, false, 40, 59, 0},
			{"alone", false, normal, false, true, 170, 323, 0},
			{"alone in hard", false, hard, false, true, 170, 323, 0},
			{"alone on easy", false, easy, false, false, 0, 0, 0},
		} {
			b.difficulty = c.difficulty
			e := b.summon("wither", at(0.5, 70, 0.5), "{}")
			var cow *entity.Entity
			if c.prey {
				cow = b.witherLure(at(4.5, 64, 0.5))
			}
			tick := 0
			shots := b.skullShots(e, &tick)
			for ; tick < 1500; tick++ {
				b.pass(1)
			}
			last, n := [3]int{-1, -1, -1}, [3]int{}
			for _, x := range *shots {
				if x.head < 0 {
					b.t.Fatalf("%s: a shot from %v", c.name, x.at)
				}
				if x.head > 0 && x.blue != c.blue {
					b.t.Errorf("%s: head %d shoots blue: %t", c.name, x.head, x.blue)
				}
				if gap := x.tick - last[x.head]; n[x.head] > 0 && (x.head == 0 && gap != 40 || x.head > 0 && (gap < c.least || gap > c.most)) {
					b.t.Errorf("%s: head %d shoots again after %d ticks", c.name, x.head, gap)
				}
				last[x.head] = x.tick
				n[x.head]++
			}
			if (n[0] > 30) != c.prey || (n[1] > 3) != (c.black || c.blue) || (n[2] > 3) != (c.black || c.blue) {
				b.t.Errorf("%s: %v shots", c.name, n)
			}
			if got := len(b.events(b.s.known.witherShoots)); got != 0 {
				b.t.Errorf("%s: %d sounds of refused shots", c.name, got)
			}
			b.ears.refuse, b.ears.meddle = nil, nil
			b.ents.Erase(e, entities.Erased)
			if cow != nil {
				b.ents.Erase(cow, entities.Erased)
			}
		}
	})
}

// TestFirstShotOfTheMiddleHead lets a wither lose a target while there is another one, and time stand still.
func TestFirstShotOfTheMiddleHead(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e, tick := b.summon("wither", at(0.5, 70, 0.5), "{}"), 0
		shots := b.skullShots(e, &tick)
		b.pass(7)
		first := b.witherLure(at(4.5, 64, 0.5))
		m := b.land.withers.mind(e)
		b.until("it finds the cow", 2, func() bool { return m.heads[0].target == first.ID })
		second := b.witherLure(at(4.5, 64, 6.5))
		for tick = 1; tick <= 130; tick++ {
			if tick == 60 {
				b.ents.Erase(first, entities.Erased)
			} else if tick == 90 {
				b.engine.Freeze(true)
				b.pass(35)
				b.engine.Freeze(false)
			}
			b.pass(1)
		}
		var middle []int
		for _, x := range *shots {
			if x.head == 0 {
				middle = append(middle, x.tick)
			}
		}
		if !slices.Equal(middle, []int{40, 80, 120}) || m.heads[0].target != second.ID {
			b.t.Errorf("it shoots %v ticks after it has found a target", middle)
		}
	})
}

// TestMiddleHeadLooksAgain hides the target of a wither now and then: the middle head shoots 40 ticks after a shot, and looks again 41
// ticks after it has seen nobody.
func TestMiddleHeadLooksAgain(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e, tick := b.summon("wither", at(0.5, 70, 0.5), "{}"), 0
		shots := b.skullShots(e, &tick)
		m := b.land.withers.mind(e)
		cow := b.witherLure(at(4.5, 64, 0.5))
		b.until("it finds the cow", 3, func() bool { return m.heads[0].target == cow.ID })
		for tick = 1; tick <= 250; tick++ {
			switch tick {
			case 60, 190:
				b.fill(3, 64, -1, 5, 67, 1, "bedrock")
			case 130, 210:
				b.fill(3, 64, -1, 5, 67, 1, "air")
			}
			b.pass(1)
		}
		var middle []int
		for _, x := range *shots {
			if x.head == 0 {
				middle = append(middle, x.tick)
			}
		}
		if !slices.Equal(middle, []int{40, 162, 243}) { // it looks in vain at 80, 121 and 202
			b.t.Errorf("it shoots at %v", middle)
		}
	})
}

// TestTurnsOfASideHead asks one head again and again, so that only its turns count.
func TestTurnsOfASideHead(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e := b.summon("wither", at(0.5, 70, 0.5), "{NoAI:1b}")
		m, tick := &witherMind{}, 0
		shots := b.skullShots(e, &tick)
		for tick = 1; tick <= 40; tick++ {
			b.s.sideHeadShoots(b.land, e, m, 1)
		}
		if len(*shots) != 2 || (*shots)[0].tick != 17 || (*shots)[1].tick != 34 || !(*shots)[0].blue {
			b.t.Errorf("without a target it shoots %+v", *shots)
		}

		seen, rests := map[entity.ID]bool{}, map[uint64]bool{}
		look := func() {
			for range 200 {
				m.heads[1] = witherHead{}
				b.s.sideHeadShoots(b.land, e, m, 1)
				seen[m.heads[1].target], rests[m.heads[1].next-m.age] = true, true
			}
		}
		high, far := b.witherLure(at(5.5, 85, 0.5)), b.witherLure(at(25.5, 70, 0.5))
		if look(); len(seen) != 1 || !seen[0] {
			b.t.Errorf("it finds %v, too far away are %d and %d", seen, high.ID, far.ID)
		}
		clear(seen)
		one, two := b.witherLure(at(5.5, 80, 0.5)), b.witherLure(at(19.5, 70, 0.5))
		if look(); len(seen) != 2 || !seen[one.ID] || !seen[two.ID] {
			b.t.Errorf("it finds %v, close enough are %d and %d", seen, one.ID, two.ID)
		}
		if len(rests) != 10 || !rests[10] || !rests[19] {
			b.t.Errorf("it rests for so many ticks: %v", rests)
		}
	})
}

func TestHowOftenTheMiddleHeadShootsBlue(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e, cow := b.summon("wither", at(0.5, 70, 0.5), "{NoAI:1b}"), b.witherLure(at(5.5, 64, 0.5))
		tick, blue := 0, 0
		shots := b.skullShots(e, &tick)
		for range 20000 {
			b.s.witherShoots(b.land, e, &witherMind{heads: [3]witherHead{{target: cow.ID}, {next: math.MaxUint64}, {next: math.MaxUint64}}})
		}
		for _, x := range *shots {
			if x.blue {
				blue++
			}
		}
		if len(*shots) != 20000 || blue < 5 || blue > 45 {
			b.t.Errorf("%d of %d skulls are blue", blue, len(*shots))
		}
	})
}

func TestHitsBringBlueSkulls(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e := b.summon("wither", at(0.5, 70, 0.5), "{}")
		cow := b.witherLure(at(6.5, 64, 0.5))
		tick := 0
		shots := b.skullShots(e, &tick)
		refuse := b.ears.refuse
		b.ears.refuse = func(call string) bool { return refuse(call) && call != "Hurting wither" }
		for ; tick < 400; tick++ {
			entities.LivingOf(e).SetPause(0)
			b.hit(nil, e, 0.01)
			b.pass(1)
		}
		blue := 0
		for _, x := range *shots {
			if x.head > 0 && x.blue {
				blue++
			}
		}
		if blue < 10 || !b.s.here(b.land, cow) {
			b.t.Errorf("%d blue skulls", blue)
		}
	})
}

func TestWhomTheHeadsShoot(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.rules["minecraft:mob_griefing"], b.difficulty = 0, easy
		cow := b.witherLure(at(12.5, 64, 0.5))
		e := b.summon("wither", at(0.5, 70, 0.5), "{}")
		tick := 0
		shots := b.skullShots(e, &tick)
		expect := func(what string, middle, sides entity.ID) {
			b.t.Helper()
			want := [3]entity.ID{middle, sides, sides}
			for i, h := range b.land.withers.mind(e).heads {
				if shown, _ := e.Meta[b.s.known.followed[i]].(int32); h.target != want[i] || shown != int32(want[i]) {
					b.t.Errorf("%s: head %d has the target %d, clients see %d", what, i, h.target, shown)
				}
			}
		}
		b.until("it hunts", 11, func() bool { return b.land.withers.mind(e).heads[0].target == cow.ID })
		b.fill(4, 64, -10, 4, 90, 10, "obsidian")
		b.pass(60)
		*shots = nil
		b.pass(400)
		if expect("behind a wall", cow.ID, 0); len(*shots) != 0 {
			b.t.Errorf("%d shots at a wall", len(*shots))
		}
		b.fill(4, 64, -10, 4, 90, 10, "air")
		b.pass(100)
		if expect("without the wall", cow.ID, cow.ID); len(*shots) < 3 {
			b.t.Errorf("%d shots without the wall", len(*shots))
		}
		b.set(12, 64, 0, "obsidian")
		b.set(12, 65, 0, "obsidian")
		b.pass(60)
		expect("in a block", cow.ID, 0)
		b.set(12, 64, 0, "air")
		b.set(12, 65, 0, "air")
		for range 60 {
			b.ents.Move(cow, entities.Place{Level: b.land.Level, Pos: at(e.Body.Pos.X-35, 64, 0.5)})
			b.pass(1)
		}
		expect("too far away for the sides", cow.ID, 0)
		b.ents.Move(cow, entities.Place{Level: b.land.Level, Pos: at(e.Body.Pos.X, 64, 0.5)})
		b.pass(60)
		expect("close again", cow.ID, cow.ID)
		entities.LivingOf(cow).Invulnerable = true
		b.pass(60)
		expect("when nothing hurts it", 0, 0)
	})
}

func TestWhereSkullsStart(t *testing.T) {
	eachVersion(t, func(b *lab) {
		r := rand.New(rand.NewPCG(1, 9))
		for range 50 {
			e := b.summon("wither", at(0.5, 80, 0.5), "{NoAI:1b}")
			e.Body.Rot.Yaw = r.Float32()*360 - 180
			o := b.witherLure(at(r.Float64()*40-20, 64+r.Float64()*30, r.Float64()*40-20))
			ahead := geom.Vec3{X: -math.Sin(float64(e.Body.Rot.Yaw) * math.Pi / 180), Z: math.Cos(float64(e.Body.Rot.Yaw) * math.Pi / 180)}
			for head := range 3 {
				b.news = nil
				b.s.shootSkull(b.land, e, head, b.s.skullGoal(o), false)
				list := b.all("wither_skull")
				if len(list) != 1 || len(b.events(b.s.known.witherShoots)) != 1 {
					b.t.Fatalf("%d skulls", len(list))
				}
				from := minus(list[0].Body.Pos, e.Body.Pos)
				if head == 0 && from != at(0, 3, 0) || head > 0 && (math.Abs(from.Y-2.2) > 1e-9 || math.Abs(math.Hypot(from.X, from.Z)-1.3) > 1e-9 || math.Abs(from.X*ahead.X+from.Z*ahead.Z) > 1e-6) {
					b.t.Errorf("head %d shoots from %v", head, from)
				}
				if left := from.X*ahead.Z - from.Z*ahead.X; head == 1 && left < 1 || head == 2 && left > -1 {
					b.t.Errorf("head %d is on the wrong side: %v", head, from)
				}
				_, eyes := b.types.Size(o.Type, o.Body.Pose, false)
				way := minus(plus(o.Body.Pos, geom.Vec3{Y: float64(eyes) / 2}), list[0].Body.Pos)
				if apart(times(way, 0.1/length(way)), list[0].Body.Vel) > 1e-6 {
					b.t.Errorf("head %d shoots along %v, not %v", head, list[0].Body.Vel, way)
				}
				b.ents.Erase(list[0], entities.Erased)
			}
			b.ents.Erase(e, entities.Erased)
			b.ents.Erase(o, entities.Erased)
		}
	})
}

func TestPaceOfSkulls(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e := b.summon("wither", at(-100.5, 90, 0.5), "{NoAI:1b}")
		for blue, want := range map[bool]float64{false: 1.9, true: 0.27037} {
			b.ears.calls = nil
			b.ears.meddle = func(call string, skull *entity.Entity, _ any) {
				if told, _ := skull.Meta[b.s.known.dangerous].(bool); call == "Launching wither_skull" && (told != blue || isBlueSkull(skull) != blue) {
					b.t.Errorf("blue: %t, plugins hear %t", blue, told)
				}
			}
			if b.s.shootSkull(b.land, e, 0, at(100, 93, 0.5), blue); b.ears.count("Launching") != 1 {
				b.t.Error("nobody hears of a skull")
			}
			b.ears.meddle = nil
			list, keeps := b.all("wither_skull"), map[bool]float64{false: 0.95, true: 0.73}[blue]
			for i, pace := 0, 0.1; i < 5; i++ {
				if v := length(list[0].Body.Vel); math.Abs(v-pace) > 1e-6 {
					b.t.Errorf("blue: %t: speed %v instead of %v after %d ticks", blue, v, pace, i)
				}
				b.pass(1)
				pace = (pace + 0.1) * keeps
			}
			if power, _ := b.ents.Save(list[0]).Float64("acceleration_power"); power != 0.1 {
				b.t.Errorf("blue: %t: it is saved with a power of %v", blue, power)
			}
			b.pass(75)
			list = b.all("wither_skull")
			if len(list) != 1 || math.Abs(length(list[0].Body.Vel)-want) > want/50 {
				b.t.Fatalf("blue: %t: %d skulls, speed %v", blue, len(list), list[0].Body.Vel)
			}
			if shown, _ := list[0].Meta[b.s.known.dangerous].(bool); shown != blue {
				b.t.Errorf("blue: %t, clients see %t", blue, shown)
			}
			b.restart()
			b.pass(1)
			e = b.theWither()
			again := b.all("wither_skull")
			if len(again) != 1 || math.Abs(length(again[0].Body.Vel)-want) > want/50 {
				b.t.Fatalf("blue: %t: %d skulls after a restart", blue, len(again))
			}
			if shown, _ := again[0].Meta[b.s.known.dangerous].(bool); shown != blue {
				b.t.Errorf("blue: %t, clients see %t after a restart", blue, shown)
			}
			b.ents.Erase(again[0], entities.Erased)
		}
		foreign := b.summon("wither_skull", at(0.5, 90, 0.5), "{dangerous:1b,acceleration_power:0.1d,Motion:[0.1d,0d,0d]}")
		if b.pass(80); math.Abs(length(foreign.Body.Vel)-0.27) > 0.01 {
			b.t.Errorf("a blue skull of another server flies at %v", foreign.Body.Vel)
		}
		painted := b.summon("wither_skull", at(0.5, 95, 0.5), "{Motion:[0.1d,0d,0d]}")
		b.ents.Paint(painted, b.s.known.dangerous, true)
		if b.pass(80); math.Abs(length(painted.Body.Vel)-0.27) > 0.01 {
			b.t.Errorf("a skull that a plugin has made blue flies at %v", painted.Body.Vel)
		}
	})
}

func TestWhatSkullsBreak(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e := b.summon("wither", at(-20.5, 64.5, 0.1), "{NoAI:1b}")
		shoot := func(blue bool) {
			b.fill(4, 64, -2, 8, 70, 2, "obsidian")
			b.set(4, 66, 0, "bedrock")
			b.set(4, 68, 0, "reinforced_deepslate")
			b.set(4, 67, -1, "water")
			b.set(4, 67, 1, "end_portal_frame")
			b.s.shootSkull(b.land, e, 0, at(4, 67.5, 0.1), blue)
			skull := b.all("wither_skull")[0]
			skull.Body.Pos = at(3, 67.5, 0.1)
			skull.Next = skull.Body
			b.land.ents.Moved(skull)
			b.until("it explodes", 40, func() bool { return len(b.all("wither_skull")) == 0 })
		}
		for _, blue := range []bool{false, true} {
			shoot(blue)
			if got := b.name(4, 67, 0); (got == "obsidian") == blue {
				b.t.Errorf("blue: %t, it leaves %s", blue, got)
			}
			if got := b.name(4, 67, -1); (got == "water") == blue {
				b.t.Errorf("blue: %t, beside it is %s", blue, got)
			}
			if b.name(4, 66, 0) != "bedrock" || b.name(4, 68, 0) != "reinforced_deepslate" || b.name(4, 67, 1) != "end_portal_frame" {
				b.t.Errorf("blue: %t, it breaks what nothing breaks", blue)
			}
		}
		if n := b.ears.count("Exploding wither_skull"); n != 2 || b.ears.count("Priming wither_skull") != 2 || entities.LivingOf(e).Health != 300 {
			b.t.Errorf("asked %v", b.ears.calls)
		}
		b.rules["minecraft:mob_griefing"] = 0
		if shoot(true); b.name(4, 67, 0) != "obsidian" {
			b.t.Error("a blue skull breaks blocks although mobs may not")
		}
		b.rules["minecraft:mob_griefing"] = 1
		for _, call := range []string{"Priming", "Exploding"} {
			b.ears.refuse = only(call)
			if shoot(true); b.name(4, 67, 0) != "obsidian" {
				b.t.Errorf("a blue skull breaks blocks although somebody objects to %s", call)
			}
		}
		b.ears.refuse = nil
		var yields []float32
		blamed, burns := false, false
		b.ears.meddle = func(_ string, _ *entity.Entity, about any) {
			switch x := about.(type) {
			case primed:
				*x.power, *x.fire = 2, true
			case *blocks.Blast:
				yields = append(yields, x.Yield)
			case *entities.Hit:
				blamed = x.By == e
			}
		}
		shoot(true)
		b.rules["minecraft:mob_explosion_drop_decay"] = 0
		if shoot(true); !slices.Equal(yields, []float32{0.5, 1}) {
			b.t.Errorf("yields %v", yields)
		}
		b.witherLure(at(3.5, 64, 2.5))
		for range 20 {
			shoot(true)
			burns = burns || b.name(4, 67, 0) == "fire"
		}
		if !blamed || !burns {
			b.t.Errorf("a wither is to blame: %t, a listener has added fire: %t", blamed, burns)
		}
	})
}

func TestWhatSkullsDoToOthers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.rules["minecraft:mob_griefing"] = 0
		for difficulty, ticks := range map[uint8]int32{easy: 0, normal: 200, hard: 800} {
			b.difficulty = difficulty
			e := b.summon("wither", at(-10.5, 64, 0.5), "{NoAI:1b,Health:200f}")
			golem := b.summon("iron_golem", at(0.5, 64, 0.5), "{NoAI:1b}")
			b.s.shootSkull(b.land, e, 0, b.s.skullGoal(golem), false)
			b.until("it explodes", 60, func() bool { return len(b.all("wither_skull")) == 0 })
			x := entities.LivingOf(golem)
			i := slices.IndexFunc(x.Effects(), func(x entities.Effect) bool { return x.ID == b.data.ID(effectTypes, "minecraft:wither") })
			if x.Health > 92 || (i >= 0) != (ticks > 0) || i >= 0 && (x.Effects()[i].Level != 1 || x.Effects()[i].Ticks < ticks-5 || x.Effects()[i].Ticks > ticks) {
				b.t.Errorf("difficulty %d: %v health and %+v", difficulty, x.Health, x.Effects())
			}
			b.ents.Erase(golem, entities.Erased)
			chicken := b.summon("chicken", at(0.5, 64, 0.5), "{NoAI:1b}")
			b.s.shootSkull(b.land, e, 0, b.s.skullGoal(chicken), false)
			b.until("it explodes", 60, func() bool { return len(b.all("wither_skull")) == 0 })
			if got := entities.LivingOf(e).Health; got != 205 || !entities.LivingOf(chicken).Dead() {
				b.t.Errorf("a wither has %v health after it has killed", got)
			}
			b.ents.Erase(e, entities.Erased)
			b.pass(25)
		}
	})
}

// TestSkullsOfNobody compares a skull that nobody has shot, which hurts like magic, with that of a wither.
func TestSkullsOfNobody(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.rules["minecraft:mob_griefing"] = 0
		w := b.summon("wither", at(0.5, 90, 0.5), "{NoAI:1b}")
		for _, by := range []*entity.Entity{nil, w} {
			cow := b.witherLure(at(5.5, 64, 0.5))
			var hits []entities.Hit
			b.ears.meddle = func(_ string, _ *entity.Entity, about any) {
				if h, ok := about.(*entities.Hit); ok {
					hits = append(hits, *h)
				}
			}
			skull := b.ents.Shoot(b.land.Level, entities.Shot{Kind: b.s.known.skull, By: by, At: at(3, 64.7, 0.5), Way: geom.Vec3{X: 1}, Force: 0.5})
			b.pass(10)
			want := entities.Hit{Source: entities.Source{Type: b.ents.Damage("minecraft:magic").Type}, Amount: 5}
			if by != nil {
				want = entities.Hit{Source: entities.Source{Type: b.ents.Damage("minecraft:wither_skull").Type, By: by, Direct: skull}, Amount: 8}
			}
			if len(hits) == 0 || hits[0].Source != want.Source || hits[0].Amount != want.Amount || hits[0].Refused || hits[0].Warded {
				b.t.Errorf("shot by a wither: %t, %+v", by != nil, hits)
			}
			b.ents.Erase(cow, entities.Erased)
		}
	})
}

func TestSkullsEnd(t *testing.T) {
	eachVersion(t, func(b *lab) {
		skull := b.summon("wither_skull", at(0.5, 90, 0.5), "{acceleration_power:0d}")
		if b.pass(1500); !b.s.here(b.land, skull) {
			b.t.Error("a skull that hits nothing vanishes")
		}
		b.ents.Erase(skull, entities.Erased)
		e := b.summon("wither", at(0.5, 300, 0.5), "{NoAI:1b}")
		b.s.shootSkull(b.land, e, 0, at(0.5, 400, 0.5), false)
		b.s.shootSkull(b.land, e, 0, at(0.5, 400, 0.5), true)
		if len(b.events(b.s.known.witherShoots)) != 2 {
			b.t.Error("nobody hears them")
		}
		b.pass(1000)
		left, burst := 2, 0 // up to 26.3 they rise for ever
		if b.s.data.Version.Data > version263 {
			left, burst = 0, 2
		}
		if n, m := len(b.all("wither_skull")), b.ears.count("Exploding"); n != left || m != burst {
			b.t.Errorf("above the world %d are left and %d explode, want %d and %d", n, m, left, burst)
		}
		for _, skull := range b.all("wither_skull") {
			b.ents.Erase(skull, entities.Erased)
		}

		quiet := b.summon("wither", at(0.5, 90, 0.5), "{NoAI:1b,Silent:1b}")
		if b.s.shootSkull(b.land, quiet, 0, at(0.5, 0, 0.5), false); len(b.events(b.s.known.witherShoots)) != 2 {
			b.t.Error("a silent wither is to be heard")
		}

		// Whoever hears of a shot may do anything to the wither.
		for _, call := range []string{"Launching wither_skull", "Priming wither_skull", "Striking wither_skull", "Exploding wither_skull"} {
			b.ears.meddle = nil
			for _, e := range b.all("wither") {
				b.ents.Erase(e, entities.Erased)
			}
			cow := b.witherLure(at(3.5, 64, 0.5))
			m := b.land.withers.mind(b.summon("wither", at(0.5, 70, 0.5), "{}"))
			m.heads[1] = witherHead{target: cow.ID, idle: sideHeadWaits}
			m.heads[2] = m.heads[1]
			b.ears.calls = nil
			b.ears.meddle = func(now string, _ *entity.Entity, _ any) {
				if now == call {
					for _, e := range b.all("wither") {
						b.ents.Erase(e, entities.Erased)
					}
				}
			}
			if b.pass(100); len(b.all("wither")) != 0 {
				b.t.Errorf("it is still there after %s", call)
			}
			if n := b.ears.count("Launching"); call == "Launching wither_skull" && n != 1 {
				b.t.Errorf("it shoots %d times although it is gone", n)
			}
			if b.s.here(b.land, cow) {
				b.ents.Erase(cow, entities.Erased)
			}
		}
	})
}
