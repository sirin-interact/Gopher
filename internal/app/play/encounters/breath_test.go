package encounters

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// dragonFeast is a player in the sight of a dragon that hunts it.
func dragonFeast(b *lab) (e *entity.Entity, p *entities.Player) {
	p = b.join("Anna", at(0.5, 64, -30.5))
	e = b.summon("ender_dragon", at(0.5, 80, 0.5), "{DragonPhase:1}")
	b.pass(1)
	b.land.dragons.mind(e).target = p.ID
	b.s.setDragonPhase(e, dragonStrafes)
	return e, p
}

// onlyDragonBall waits for the fireball of a dragon.
func onlyDragonBall(b *lab) *entity.Entity {
	b.t.Helper()
	b.until("a fireball", dragonGivesUp, func() bool { return len(b.all("dragon_fireball")) > 0 })
	return b.all("dragon_fireball")[0]
}

// TestFireballsFarAbove has a fireball that vanishes too far above the level since 26.4, and leaves no cloud there.
func TestFireballsFarAbove(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		b.join("Anna", at(0.5, 64, -30.5))
		top := float64(b.land.Dim.MinY+b.land.Dim.Height()) + 30
		for _, c := range []struct {
			high  float64
			stays bool
		}{{-3, true}, {3, b.s.data.Version.Data <= version263}} {
			ball := b.summon("dragon_fireball", at(0.5, top+c.high, -20.5), "{Motion:[0d,0.5d,0d]}")
			if b.pass(2); b.s.here(b.land, ball) != c.stays || len(b.all("area_effect_cloud")) != 0 {
				b.t.Errorf("%v blocks above the limit: there %t, want %t", c.high, !c.stays, c.stays)
			}
			b.ents.Erase(ball, entities.Erased)
		}
	})
}

func TestDragonsSpit(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		b.rules["minecraft:natural_health_regeneration"] = 0
		e, p := dragonFeast(b)
		ball := onlyDragonBall(b)
		if b.ears.count("Launching dragon_fireball") != 1 || len(b.events(b.s.known.dragonShoots)) != 1 || dragonPhase(e) != dragonCircles {
			b.t.Errorf("asked %v, phase %d", b.ears.calls, dragonPhase(e))
		}
		if v, _ := ball.Extra.Float64(dragonPushKey); v != 0.1 || math.Abs(length(ball.Body.Vel)-0.1) > 1e-9 {
			b.t.Errorf("it starts with %v and gains %v", ball.Body.Vel, v)
		}
		for i, again := range []func(){
			func() {
				b.s.crystalLost(b.land, b.summon("end_crystal", at(0.5, 64, 90.5), ""), crystalMind{struck: true, by: p.Entity})
			},
			func() { b.pass(1); b.s.setDragonPhase(e, dragonStrafes) },
		} {
			again()
			if ticks := b.until("one more", dragonGivesUp, func() bool { return b.ears.count("Launching") > i+1 }); ticks < dragonAims {
				b.t.Errorf("it spits again after %d ticks", ticks)
			}
		}
		for _, x := range append(append(b.all("dragon_fireball"), b.all("area_effect_cloud")...), e) {
			b.ents.Erase(x, entities.Erased)
		}
		p.Health = 20
		e = dragonIn(b, dragonHovers, at(0.5, 80, 0.5), "")
		b.s.spitDragon(b.land, e, p)
		b.pass(5)
		b.restart()
		e, p, ball = onlyDragon(b), b.people["Anna"], b.all("dragon_fireball")[0]
		b.news, b.ears.calls = nil, nil
		b.until("the fireball hits", 100, func() bool { return !b.s.here(b.land, ball) })
		list := b.all("area_effect_cloud")
		if len(list) != 1 || b.ears.count("Striking dragon_fireball") != 1 || len(b.events(b.s.known.fireballSplashes)) != 1 {
			b.t.Fatalf("%d clouds, asked %v", len(list), b.ears.calls)
		}
		if m := b.events(b.s.known.fireballSplashes)[0].message.(*out.WorldEvent); m.Data != 1 {
			b.t.Error("a fireball bursts without a sound")
		}
		c := list[0].Logic.(*entities.Cloud)
		if c.Owner != e.UUID || c.Radius < 3 || c.Lasts != 600 || list[0].Body.Pos != p.Body.Pos {
			b.t.Errorf("a cloud at %v: %+v", list[0].Body.Pos, c)
		}
		health := p.Health
		if b.pass(dragonMistWaits + 10); health-p.Health != 6 {
			b.t.Errorf("the cloud takes %v", health-p.Health)
		}
		if b.pass(560); c.Radius < 6.7 || c.Radius > 7 {
			b.t.Errorf("in the end its radius is %v", c.Radius)
		}
		if b.pass(60); len(b.all("area_effect_cloud")) != 0 {
			b.t.Error("the cloud stays")
		}
		if dragonHealth(e) != 200 {
			b.t.Errorf("the dragon has %v", dragonHealth(e))
		}
	})
}

func TestFireballsThatSomebodyRefuses(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		e, p := dragonFeast(b)
		b.ears.refuse = only("Launching")
		b.until("it is asked", dragonGivesUp, func() bool { return b.ears.count("Launching") > 0 })
		if b.pass(1); len(b.all("dragon_fireball")) != 0 || dragonPhase(e) != dragonCircles {
			b.t.Errorf("a refused fireball flies, phase %d", dragonPhase(e))
		}
		b.s.setDragonPhase(e, dragonHovers)

		b.ears.calls, b.ears.refuse = nil, only("Striking")
		b.s.spitDragon(b.land, e, p)
		ball := onlyDragonBall(b)
		b.until("it is gone", 100, func() bool { return !b.s.here(b.land, ball) })
		if n := b.ears.count("Striking"); n != 2 || len(b.all("area_effect_cloud")) != 0 {
			b.t.Errorf("it hits %d times, clouds: %d", n, len(b.all("area_effect_cloud")))
		}

		b.ears.refuse, b.ears.meddle = nil, func(call string, e *entity.Entity, _ any) {
			if call == "Launching dragon_fireball" {
				e.Removed = entity.Discarded
			}
		}
		if b.s.spitDragon(b.land, e, p); len(b.all("dragon_fireball")) != 0 {
			b.t.Error("a fireball that was taken away at once flies")
		}

		b.ears.meddle = func(call string, e *entity.Entity, _ any) {
			if call == "Striking dragon_fireball" {
				b.ents.Erase(e, entities.Erased)
			}
		}
		b.s.spitDragon(b.land, e, p)
		if b.pass(100); len(b.all("dragon_fireball")) != 0 || len(b.all("area_effect_cloud")) != 0 {
			b.t.Error("a fireball that was taken away leaves a cloud")
		}
	})
}

// TestWhatDragonsAskFirst has listeners that forbid fireballs and clouds, change them, or take them away.
func TestWhatDragonsAskFirst(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, -30.5))
		e := dragonIn(b, dragonHovers, at(0.5, 80, 0.5), "")
		clouds := func(want int, what string) {
			b.t.Helper()
			if n := len(b.all("area_effect_cloud")); n != want {
				b.t.Errorf("%s: %d clouds, not %d", what, n, want)
			}
			for _, c := range b.all("area_effect_cloud") {
				b.ents.Erase(c, entities.Erased)
			}
		}
		b.ears.refuse = only("Spitting")
		if b.s.spitDragon(b.land, e, p); len(b.all("dragon_fireball")) != 0 || b.ears.count("Spitting ender_dragon") != 1 || b.ears.count("Launching") != 0 {
			b.t.Errorf("it spits although nobody lets it, %v", b.ears.calls)
		}
		b.ears.refuse = only("Splitting")
		b.s.spitDragon(b.land, e, p)
		b.until("the end of the fireball", 200, func() bool { return len(b.all("dragon_fireball")) == 0 })
		if b.ears.count("Splitting dragon_fireball 1") != 1 || len(b.events(b.s.known.fireballSplashes)) != 0 {
			b.t.Errorf("a cloud was not forbidden once, %v", b.ears.calls)
		}
		clouds(0, "a fireball that may not leave one")

		b.ears.refuse = nil
		b.ears.meddle = func(call string, _ *entity.Entity, about any) {
			if c, ok := about.(*entity.Entity); ok && strings.HasPrefix(call, "Splitting") {
				c.Logic.(*entities.Cloud).Radius = 7
			}
		}
		b.s.spitDragon(b.land, e, p)
		b.until("the end of the fireball", 200, func() bool { return len(b.all("dragon_fireball")) == 0 })
		if list := b.all("area_effect_cloud"); len(list) != 1 || list[0].Logic.(*entities.Cloud).Radius < 6.9 {
			b.t.Errorf("clouds %v", list)
		}
		clouds(1, "a fireball")

		m := b.land.dragons.mind(e)
		m.timer = dragonExhales
		b.ears.meddle, b.ears.refuse = nil, only("Flaming")
		b.s.breatheDragon(b.land, e, m)
		clouds(0, "a breath that may not leave one")
		b.ears.refuse = nil
		b.s.breatheDragon(b.land, e, m)
		clouds(1, "a breath")
		if b.ears.count("Flaming ender_dragon") != 2 {
			b.t.Errorf("asked %v", b.ears.calls)
		}
	})
}

// Fireballs start in front of the head, which looks back in a curve, and get faster and faster.
func TestHowFireballsFly(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, -90.5))
		e := dragonIn(b, dragonHovers, at(0.5, 80, 0.5), "")
		m := b.land.dragons.mind(e)
		m.turns, e.Body.HeadYaw = 3, -30
		x, z := dragonAhead(-3 * 18 / math.Pi)
		head := plus(e.Body.Pos, at(6.5*x, 1, 6.5*z))
		x, z = dragonAhead(-30)
		b.s.spitDragon(b.land, e, p)
		ball := b.all("dragon_fireball")[0]
		start := ball.Body.Pos
		if want := plus(head, at(x, 0, z)); apart(start, want) > 1e-5 {
			b.t.Errorf("it starts at %v and not at %v", start, want)
		}
		way := minus(plus(p.Body.Pos, at(0, float64(p.Body.Size.Height)/2, 0)), start)
		if v := ball.Body.Vel; apart(v, times(way, 0.1/length(way))) > 1e-6 {
			b.t.Errorf("it starts with %v", v)
		}

		for _, c := range []struct {
			saved string
			went  []float64 // measured blocks in the first ticks
			later float64   // in the 25th
		}{
			{"{Motion:[0.1d,0d,0d],acceleration_power:0.1d}", []float64{0.190, 0.275, 0.357, 0.434, 0.507, 0.577, 0.643, 0.706, 0.766, 0.822}, 1.401},
			{"{Motion:[0d,1d,0d]}", []float64{1.045, 1.088, 1.128}, 1.650},
			{"{Motion:[0d,0d,-1d],acceleration_power:0d}", []float64{0.95, 0.902, 0.857}, 0.277},
			{"{}", []float64{0, 0}, 0},
		} {
			x := b.summon("dragon_fireball", at(0.5, 100, 50.5), c.saved)
			for i := range 25 {
				from := x.Body.Pos
				b.pass(1)
				if went := apart(x.Body.Pos, from); i < len(c.went) && math.Abs(went-c.went[i]) > 1e-3 || i == 24 && math.Abs(went-c.later) > 1e-3 {
					b.t.Errorf("%s: %v blocks in tick %d", c.saved, went, i+1)
				}
			}
			b.ents.Erase(x, entities.Erased)
		}
	})
}

// Fireballs burst on dragons from everywhere but from inside, also on the dragon that has spat them.
func TestFireballsAndDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		spared := b.s.known.dives
		for _, c := range []struct {
			what        string
			start, way  geom.Vec3
			other, mine bool // it bursts
			at          geom.Vec3
		}{
			{"head on", at(0, 1.5, -20), at(0, 0, 1), true, true, at(0, 1.5, -7.3)},
			{"the tail", at(0, 1.5, 20), at(0, 0, -1), true, true, at(0, 1.5, 7.3)},
			{"a wing", at(4.5, 20, 0), at(0, -1, 0), true, true, at(4.5, 4.3, 0)},
			{"the neck from above", at(0, 20, -5.5), at(0, -1, 0), true, true, at(0, 3.3, -5.5)},
			{"the back", at(0, 20, 0.5), at(0, -1, 0), true, true, geom.Vec3{}},
			{"the belly", at(0, -12, 0.5), at(0, 1, 0), true, true, geom.Vec3{}},
			{"the side of the neck", at(1.7, 1, -5.5), at(-1, 0, 0), true, !spared, at(1.5, 1, -5.5)},
			{"between its body and its neck", at(0, 1.5, -3), at(0, 0, -1), true, !spared, at(0, 1.5, -3.9)},
			{"out of its head", at(0, 1.5, -6.5), at(0, 0, -1), false, false, geom.Vec3{}},
			{"out of its neck", at(1.2, 0.5, -5.5), at(1, 0, 0), false, false, geom.Vec3{}},
		} {
			for _, owner := range []string{"", "another", "its own"} {
				e := dragonIn(b, dragonLooks, at(0.5, 80, 0.5), ",NoAI:1b")
				more, bursts := "", c.other
				switch owner {
				case "another":
					more = ",Owner:[I;1,2,3,4]"
				case "its own":
					id := uuidInts(e.UUID)
					more, bursts = fmt.Sprintf(",Owner:[I;%d,%d,%d,%d]", id[0], id[1], id[2], id[3]), c.mine
				}
				v := times(c.way, 0.1)
				b.summon("dragon_fireball", plus(e.Body.Pos, c.start), fmt.Sprintf("{Motion:[%gd,%gd,%gd]%s}", v.X, v.Y, v.Z, more))
				b.pass(25)
				clouds := b.all("area_effect_cloud")
				if len(clouds) == 1 != bursts || bursts && apart(clouds[0].Body.Pos, plus(e.Body.Pos, c.at)) > 1e-6 {
					b.t.Errorf("%s, owner %q: %d clouds", c.what, owner, len(clouds))
				}
				for _, x := range append(append(clouds, b.all("dragon_fireball")...), e) {
					b.ents.Erase(x, entities.Erased)
				}
			}
		}
	})
}

// A fireball flies through crystals, and not for ever.
func TestWhatFireballsMeet(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		for _, c := range []struct {
			name, more string
			meets      bool
		}{{"cow", "{NoAI:1b}", true}, {"minecart", "", true}, {"end_crystal", "", false}, {"ender_dragon", "{NoAI:1b}", true}, {"arrow", "", false}} {
			o := b.summon(c.name, at(0.5, 64, 0.5), c.more)
			if b.s.meetsBall(o) != c.meets {
				b.t.Errorf("a fireball meets a %s: %t", c.name, !c.meets)
			}
			b.ents.Erase(o, entities.Erased)
		}
		ball := b.summon("dragon_fireball", at(0.5, 100, 0.5), "{}")
		if b.pass(dragonBallLasts); !b.s.here(b.land, ball) {
			b.t.Error("it ends too soon")
		}
		if b.pass(1); b.s.here(b.land, ball) {
			b.t.Error("it never ends")
		}
		ball = b.summon("dragon_fireball", at(0.5, 100, 0.5), "{Motion:[1d,0d,0d]}")
		b.inactive[geom.ChunkPos{X: 1}] = true
		if b.pass(100); ball.Body.Pos.X >= 16 {
			b.t.Errorf("it flies into land that sleeps: %v", ball.Body.Pos)
		}
	})
}

func TestTheBreathOfDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		b.rules["minecraft:natural_health_regeneration"] = 0
		perch := b.s.dragonLanding(b.land)
		x, z := dragonAhead(0)
		p := b.join("Anna", plus(perch, at(11*x, 0, 11*z)))
		e := dragonIn(b, dragonBreathes, perch, "")
		if b.pass(dragonExhales - 2); len(b.all("area_effect_cloud")) != 0 {
			b.t.Error("a cloud too soon")
		}
		b.pass(1)
		list := b.all("area_effect_cloud")
		if len(list) != 1 {
			b.t.Fatalf("%d clouds", len(list))
		}
		if c := list[0].Logic.(*entities.Cloud); c.Radius != 5 || c.Waits != 20 || list[0].Body.Pos.Y != 64 || dragonFar(list[0].Body.Pos, plus(perch, at(9*x, 0, 9*z))) > 0.01 {
			b.t.Errorf("a cloud at %v: %+v", list[0].Body.Pos, c)
		}
		if b.pass(dragonMistWaits + 10); p.Health != 17 {
			b.t.Errorf("a player in it has %v", p.Health)
		}
		p.Abilities.Invulnerable = true

		// After a restart it is the same cloud, and it ends when it would have ended.
		b.pass(80)
		b.restart()
		e = onlyDragon(b)
		b.people["Anna"].Abilities.Invulnerable = true
		ticks := 0
		for ; dragonPhase(e) == dragonBreathes; ticks++ {
			if b.pass(1); len(b.all("area_effect_cloud")) > 1 {
				b.t.Fatal("two clouds after a restart")
			}
		}
		if ticks < 75 || ticks > 85 {
			b.t.Errorf("it goes on for %d ticks", ticks)
		}
		if b.pass(1); len(b.all("area_effect_cloud")) != 0 {
			b.t.Error("the cloud stays")
		}

		// It sinks to the ground from any height, is not the cloud of somebody else, and appears only where something runs.
		b.s.setDragonPhase(e, dragonHovers)
		b.ents.Move(e, entities.Place{Level: b.land.Level, Pos: at(0.5, 120, 0.5)})
		b.pass(1)
		where := plus(at(0.5, 64, 0.5), at(9*x, 0, 9*z))
		b.set(int32(math.Floor(where.X)), 121, int32(math.Floor(where.Z)), "obsidian")
		b.s.leaveMist(b.land, where, e.UUID, dragonSpat, anyMist)
		b.s.leaveMist(b.land, where, entity.UUID{1}, dragonBreathed, anyMist)
		b.s.setDragonPhase(e, dragonBreathes)
		b.pass(dragonExhales)
		if list := b.all("area_effect_cloud"); len(list) != 3 || list[2].Body.Pos.Y != 64 || list[2].ID != b.land.dragons.mind(e).cloud {
			b.t.Errorf("%d clouds", len(list))
		}
		for _, c := range b.all("area_effect_cloud") {
			b.ents.Erase(c, entities.Erased)
		}
		b.s.setDragonPhase(e, dragonHovers)
		b.pass(1)
		b.inactive[entity.ChunkAt(where)] = true
		b.s.setDragonPhase(e, dragonBreathes)
		if b.pass(dragonExhales); len(b.all("area_effect_cloud")) != 0 {
			b.t.Error("a cloud where nothing runs")
		}
		clear(b.inactive)
		b.s.setDragonPhase(e, dragonHovers)
		b.pass(1)

		// It ends together with the phase.
		b.s.setDragonPhase(e, dragonBreathes)
		b.pass(dragonExhales)
		if len(b.all("area_effect_cloud")) != 1 {
			b.t.Fatal("no cloud")
		}
		b.s.aim = aim{dragon: e.ID, part: dragonBody}
		b.hit(b.people["Anna"], e, 210)
		if b.pass(1); dragonPhase(e) == dragonBreathes || len(b.all("area_effect_cloud")) != 0 {
			b.t.Errorf("phase %d with %d clouds", dragonPhase(e), len(b.all("area_effect_cloud")))
		}
	})
}

func TestCrystalsHealDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		e := dragonIn(b, dragonHovers, at(0.5, 80, 0.5), ",Health:100f")
		b.summon("end_crystal", at(60.5, 80, 0.5), "")
		if b.pass(40); dragonHealth(e) != 100 {
			b.t.Errorf("a crystal far away heals it: %v", dragonHealth(e))
		}
		near := b.summon("end_crystal", at(30.5, 60, 20.5), "")
		if b.pass(40); dragonHealth(e) != 104 || b.ears.count("Healing ender_dragon ENDER_CRYSTAL") != 4 || b.land.dragons.mind(e).heals != near {
			b.t.Errorf("after 40 ticks it has %v, asked %v", dragonHealth(e), b.ears.calls)
		}
		b.ears.refuse = only("Healing")
		if b.pass(40); dragonHealth(e) != 104 {
			b.t.Errorf("it heals although somebody refuses: %v", dragonHealth(e))
		}
		b.ears.refuse = nil
		b.summon("end_crystal", at(5.5, 80, 0.5), "")
		b.until("the closer crystal heals it", 200, func() bool { return b.land.dragons.mind(e).heals != near })
		b.ents.Move(e, entities.Place{Level: b.land.Level, Pos: at(-60, 80, 0.5)})
		if b.pass(1); b.land.dragons.mind(e).heals != nil {
			b.t.Error("a crystal that is far away now heals it")
		}
		b.ents.Move(e, entities.Place{Level: b.land.Level, Pos: at(0.5, 80, 0.5)})
		if b.pass(1); b.land.dragons.mind(e).heals == nil {
			b.t.Error("no crystal heals it")
		}
		b.s.setDragonPhase(e, dragonDying)
		if b.pass(1); b.land.dragons.mind(e).heals != nil {
			b.t.Error("a dying dragon is healed")
		}
	})
}

// Whoever takes away the crystal that heals the dragon of the fight hurts it, however that happens, but only once. Others do not mind.
func TestLostCrystalsHurtDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 40.5))
		far := b.join("Bert", at(0.5, 64, 90.5))
		for _, c := range []struct {
			what   string
			act    func(l *land, crystal *entity.Entity)
			lost   float32
			phase  int32
			target *entities.Player
		}{
			{"nobody has broken it", func(l *land, x *entity.Entity) {
				b.ents.Erase(x, entities.Erased)
				b.s.crystalLost(l, x, crystalMind{struck: true})
			}, 10, dragonStrafes, p},
			{"the dragon was summoned", func(l *land, x *entity.Entity) {
				l.fight = nil
				b.hit(far, x, 1)
				b.s.loseCrystals(l)
			}, 0, dragonStrafes, far},
			{"a player has broken it", func(l *land, x *entity.Entity) { b.hit(far, x, 1); b.s.loseCrystals(l) }, 10, dragonStrafes, far},
			{"a cow has broken it", func(l *land, x *entity.Entity) {
				b.s.crystalLost(l, x, crystalMind{struck: true, by: b.summon("cow", at(50, 64, 50), "{NoAI:1b}")})
				b.ents.Erase(x, entities.Erased)
			}, 10, dragonStrafes, p},
			{"the command", func(l *land, x *entity.Entity) { b.ents.Kill(x); b.s.loseCrystals(l) }, 10, dragonCircles, nil},
			{"its chunk is not there any more", func(l *land, x *entity.Entity) { b.unload(x) }, 0, dragonCircles, nil},
		} {
			crystal := b.summon("end_crystal", at(0.5, 64, 20.5), "")
			e := dragonIn(b, dragonCircles, at(0.5, 80, 0.5), "")
			if b.land.dragons.mind(e).heals != crystal {
				b.t.Fatalf("%s: no crystal heals it", c.what)
			}
			b.ents.SetHealth(e, 150)
			entities.LivingOf(e).SetPause(20) // a hard hit just before
			entities.LivingOf(e).SetLastHurt(100)
			dragonOfFight(b, e, func() { c.act(b.land, crystal) })
			if c.target != nil && b.land.dragons.mind(e).target != c.target.ID {
				b.t.Errorf("%s: it hunts %d", c.what, b.land.dragons.mind(e).target)
			}
			b.ears.refuse = only("Healing")
			if b.pass(2); 150-dragonHealth(e) != c.lost || dragonPhase(e) != c.phase {
				b.t.Errorf("%s: it loses %v and is in phase %d", c.what, 150-dragonHealth(e), dragonPhase(e))
			}
			b.ears.refuse = nil
			b.ents.Erase(e, entities.Erased)
			b.pass(1)
		}
	})
}

// A crystal that heals nobody makes the dragon angry all the same.
func TestLostCrystalsAngerDragons(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 60.5))
		for phase := range dragonHovers + 1 {
			start := at(0.5, 90, 0.5)
			if dragonSits(phase) {
				start = b.s.dragonLanding(b.land)
			}
			crystal := b.summon("end_crystal", at(0.5, 64, 70.5), "")
			e := dragonIn(b, phase, start, ",Health:150f")
			b.s.setDragonPhase(e, phase)
			b.s.crystalLost(b.land, crystal, crystalMind{struck: true, by: p.Entity})
			want := phase
			if phase <= dragonTakesOff || phase == dragonCharges {
				want = dragonStrafes
			}
			if dragonPhase(e) != want || dragonHealth(e) != 150 {
				b.t.Errorf("from phase %d to %d, health %v", phase, dragonPhase(e), dragonHealth(e))
			}
			b.difficulty = peaceful
			b.s.setDragonPhase(e, dragonCircles)
			if b.s.crystalLost(b.land, crystal, crystalMind{struck: true, by: p.Entity}); dragonPhase(e) != dragonCircles {
				b.t.Error("it gets angry in peace")
			}
			b.difficulty = normal
			b.ents.Erase(e, entities.Erased)
			b.ents.Erase(crystal, entities.Erased)
		}

		// It forgets who it was after, and how long.
		crystal := b.summon("end_crystal", at(0.5, 64, 70.5), "")
		e := dragonIn(b, dragonHovers, at(-90, 90, 0.5), "")
		m := b.land.dragons.mind(e)
		m.target = p.ID
		b.s.setDragonPhase(e, dragonStrafes)
		b.pass(1)
		m.timer = dragonGivesUp - 1
		b.s.crystalLost(b.land, crystal, crystalMind{struck: true, by: p.Entity})
		if b.pass(3); dragonPhase(e) != dragonStrafes {
			b.t.Errorf("it gives up at once, phase %d", dragonPhase(e))
		}

		b.s.setDragonPhase(e, dragonCircles)
		b.ents.Kill(e)
		if b.s.crystalLost(b.land, crystal, crystalMind{struck: true, by: p.Entity}); dragonPhase(e) != dragonCircles {
			b.t.Errorf("a dead dragon is in phase %d", dragonPhase(e))
		}
	})
}

// Outside of the End only the dragon that a crystal healed cares for it.
func TestLostCrystalsElsewhere(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 60.5))
		crystal := b.summon("end_crystal", at(0.5, 64, 0.5), "")
		near, far := dragonIn(b, dragonCircles, at(0.5, 90, 0.5), ""), dragonIn(b, dragonCircles, at(-90, 90, 0.5), "")
		b.s.crystalLost(b.land, crystal, crystalMind{struck: true, by: p.Entity})
		if dragonPhase(near) != dragonStrafes || dragonPhase(far) != dragonCircles {
			b.t.Errorf("they are in the phases %d and %d", dragonPhase(near), dragonPhase(far))
		}
	})
}

// The clouds of a dragon look like its breath.
func TestTheLookOfDragonClouds(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		e := b.s.leaveMist(b.land, at(0.5, 64, 0.5), entity.UUID{1}, dragonSpat, anyMist)
		slot := b.types.Of(e.Type, "AreaEffectCloud", "DATA_PARTICLE")
		for _, when := range []string{"at once", "after a restart"} {
			b.pass(1)
			look, _ := b.all("area_effect_cloud")[0].Meta[slot].(*nbt.Compound)
			if name, _ := look.String("type"); name != "minecraft:dragon_breath" || b.data.ID("minecraft:particle_type", "minecraft:dragon_breath") == registry.None {
				b.t.Errorf("%s it looks like %q", when, name)
			}
			b.restart()
		}
	})
}

// Players may leave while a dragon hunts them, or after they have beaten it.
func TestDragonsWhosePlayersLeave(t *testing.T) {
	eachDragonLand(t, func(b *lab) {
		e, p := dragonFeast(b)
		if b.pass(2); dragonPhase(e) != dragonStrafes {
			b.t.Fatalf("phase %d", dragonPhase(e))
		}
		b.leave(p)
		if b.pass(1); dragonPhase(e) != dragonCircles || len(b.all("dragon_fireball")) != 0 {
			b.t.Errorf("without its target it is in phase %d", dragonPhase(e))
		}
		p = b.join("Bert", at(0.5, 64, 90.5))
		b.hit(p, e, 5000)
		b.leave(p)
		killer := e
		b.ears.meddle = func(_ string, _ *entity.Entity, about any) {
			if d, ok := about.(*entities.Death); ok {
				killer = d.Source.By
			}
		}
		b.until("it is gone", dragonDiesAfter+dragonFalls+2, func() bool { return !b.s.here(b.land, e) })
		if killer != nil || b.points() != 500 {
			b.t.Errorf("killed by %v, %d points", killer, b.points())
		}
	})
}
