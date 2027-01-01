package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestPlayersAndMobsPush: a mob gets half of a push for itself and half from the player that leans back, as much as from another mob.
func TestPlayersAndMobsPush(t *testing.T) {
	for _, kind := range []string{"cow", "mannequin"} {
		b := newPackLab(t, "26.4.1", &testSky{})
		p, _ := b.join("Anna", 12.5, 64, 0.5)
		pushed := func(z float64, by func()) float64 {
			var e *entity.Entity
			if kind == "mannequin" {
				e, _ = b.mannequin(t, geom.Vec3{X: 0.5, Y: 64, Z: z})
			} else {
				e, _ = b.put(kind, 0.5, 64, z)
				e.Logic.(*Mob).Dull = true
			}
			b.pass(5)
			by()
			b.pass(1)
			return e.Body.Vel.X
		}
		mob := pushed(0.5, func() { _, m := b.put("cow", 0.9, 64, 0.5); m.Dull = true })
		player := pushed(6.5, func() { b.setPlace(p.Entity, geom.Vec3{X: 0.9, Y: 64, Z: 6.5}, geom.Rot{}) })
		if mob >= 0 || math.Abs(player/mob-1) > 0.05 {
			t.Errorf("a mob pushes a %s to a speed of %v, a player to %v", kind, mob, player)
		}
	}
}

// TestPlayersLeanIntoMobs: a player that was hit pushes those whom it would get to in this tick, before its client moves it.
func TestPlayersLeanIntoMobs(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("cow", 1.4, 64, 0.5)
	m.Dull = true
	b.pass(5)
	at := e.Body.Pos
	b.pass(5)
	equal(t, "nobody touches it", e.Body.Pos, at)
	b.setVelocity(p.Entity, geom.Vec3{X: 0.5}, geom.Vec3{X: 0.5})
	b.pass(3)
	if went := e.Body.Pos.X - at.X; went < 0.02 {
		t.Errorf("the cow went %v blocks", went)
	}
	b.pass(60)
	equal(t, "speed once it has come to rest", p.sway, sway{})
	equal(t, "the server does not move it", p.Body.Pos, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
}

// TestShieldsStagger: up to 26.2 a player whose shield stops a blow leans back for a moment, so whoever has hit it gets closer.
func TestShieldsStagger(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		p.Inventory.Set(inventorySlots[OffHand], b.stack("shield", 1))
		b.Look(p.Entity, geom.Rot{}) // to the south
		e, m := b.put("husk", 0.5, 64, 1.3)
		m.Dull = true
		equal(t, "raises its shield", b.UseItem(p, true), true)
		b.pass(10)
		b.Hurt(p.Entity, Source{Type: b.Damage(mobAttack).Type, By: e}, 4)
		equal(t, "health", p.Health, float32(20))
		equal(t, "leans back", p.sway.vel.Z < -0.3, b.data.Version.Data < version263)
		b.pass(20)
		equal(t, "its own place", p.Body.Pos, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
	})
}

// TestNobodyPushesInFrozenTime: a player who waits inside of a cow does not fling it away once time goes on.
func TestNobodyPushesInFrozenTime(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("cow", 0.8, 64, 0.5)
		m.Dull = true
		for range 50 {
			b.tickPlayers(&tick.Tick{Still: true})
		}
		if v := e.Body.Vel; v.X != 0 || v.Z != 0 {
			t.Errorf("pushed to a speed of %v", v)
		}
		b.pass(40)
		if far := e.Body.Pos.X - 0.8; far < 0.3 || far > 1.5 {
			t.Errorf("the cow is %.2f away from where it was", far)
		}
	})
}

// TestWhoIsNotPushed: a player moves nobody whom other mobs do not move either. One without a will gets faster all the same.
func TestWhoIsNotPushed(t *testing.T) {
	cow := func(b *lab) *entity.Entity {
		e, m := b.put("cow", 0.5, 64, 0.5)
		m.Dull = true
		return e
	}
	for _, x := range []struct {
		name   string
		pushes int32
		put    func(b *lab) *entity.Entity
		moves  bool
		gains  bool // speed, for when it may move again
	}{
		{"a cow", mostPushes, cow, true, true},
		{"a cow when nobody pushes", 0, cow, false, false},
		{"a cow without a will", mostPushes, func(b *lab) *entity.Entity {
			e := cow(b)
			e.Logic.(*Mob).Still = true
			return e
		}, false, true},
		{"a cow on a ladder", mostPushes, func(b *lab) *entity.Entity {
			b.blocks.Fill(0, 64, -1, 0, 66, -1, "stone")
			b.blocks.Fill(0, 64, 0, 0, 66, 0, "ladder[facing=south]")
			return cow(b)
		}, false, false},
		{"a creaking that somebody looks at", mostPushes, func(b *lab) *entity.Entity {
			b.join("Bela", 0.5, 64, -4.5)
			e, _, _ := b.creaking(0.5, 0.5, nil)
			return e
		}, false, false},
		{"a mannequin", mostPushes, func(b *lab) *entity.Entity {
			e, _ := b.mannequin(b.t.(*testing.T), geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			return e
		}, true, true},
		{"a mannequin that stays", mostPushes, func(b *lab) *entity.Entity {
			e, _ := b.mannequin(b.t.(*testing.T), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "immovable", int8(1))
			return e
		}, false, false},
	} {
		t.Run(x.name, func(t *testing.T) {
			b := newPackLab(t, "26.4.1", &testSky{})
			b.rooms[0].set.Pushes = x.pushes
			e := x.put(b)
			b.pass(5)
			at := e.Body.Pos
			p, _ := b.join("Anna", 0.9, 64, 0.5)
			p.Abilities.Invulnerable = true
			b.pass(40)
			equal(t, "moves", between(e.Body.Pos, at) > 0.01, x.moves)
			if v := e.Body.Vel; !x.moves && math.Hypot(v.X, v.Z) > 0 != x.gains {
				t.Errorf("it has a speed of %v", v)
			}
		})
	}
}

// TestCrowdsPushPlayersLittle: no more push a player at once than one of their own kind.
func TestCrowdsPushPlayersLittle(t *testing.T) {
	speed := func(others int) float64 {
		b := newPackLab(t, "26.4.1", &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for range others {
			_, m := b.put("cow", 0.9, 64, 0.5)
			m.Still = true
		}
		b.pass(1)
		return p.sway.vel.X
	}
	one, most := speed(1), speed(mostPushes)
	if one >= 0 || most >= one {
		t.Errorf("one gives a speed of %v, %d of %v", one, mostPushes, most)
	}
	equal(t, "speed in a big crowd", speed(60), most)
}

// bouncer does something whenever it is asked about a push.
type bouncer struct {
	Quiet
	asked func(e, o *entity.Entity) bool
}

func (x *bouncer) Clashing(e, o *entity.Entity) bool { return x.asked(e, o) }

// TestPlayersSentAwayWhileTheyLean has a plugin that does something to a player, or to who is pushed, when the player leans into it.
func TestPlayersSentAwayWhileTheyLean(t *testing.T) {
	away := Place{Pos: geom.Vec3{X: 60.5, Y: 64, Z: 0.5}}
	for name, does := range map[string]func(b *lab, p *Player, cow *entity.Entity){
		"is sent away":           func(b *lab, p *Player, _ *entity.Entity) { b.Move(p.Entity, away) },
		"leaves":                 func(b *lab, p *Player, _ *entity.Entity) { b.Leave(p) },
		"dies":                   func(b *lab, p *Player, _ *entity.Entity) { b.Kill(p.Entity) },
		"somebody is taken away": func(b *lab, _ *Player, cow *entity.Entity) { b.exit(cow, entity.Discarded) },
		"somebody is sent away":  func(b *lab, _ *Player, cow *entity.Entity) { b.Move(cow, away) },
	} {
		t.Run(name, func(t *testing.T) {
			x, asked := &bouncer{}, 0
			b := newMeadow(t, func(e *Env) { e.Listener = x })
			away.Level, b.Entities.hears = b.level, Clashes
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			for _, z := range []float64{0.4, 0.6} {
				_, m := b.put("cow", 0.9, 64, z)
				m.Still = true
			}
			x.asked = func(e, o *entity.Entity) bool {
				if e != p.Entity {
					return true
				}
				if asked++; asked == 1 {
					does(b, p, o)
				}
				return true
			}
			b.pass(3)
			equal(t, "asked", asked > 0, true)
			if name == "is sent away" {
				equal(t, "place and speed", [2]any{p.Body.Pos, p.sway}, [2]any{away.Pos, sway{}})
			}
			if name == "leaves" || name == "dies" {
				equal(t, "asked about others afterwards", asked, 1)
			}
		})
	}
}

// TestNobodyLeansIntoVexes, which push nobody either.
func TestNobodyLeansIntoVexes(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.SetMode(p, Creative)
	e, m := b.put("vex", 0.8, 64, 0.5)
	m.Still = true
	b.pass(5)
	equal(t, "speed", [2]geom.Vec3{p.sway.vel, e.Body.Vel}, [2]geom.Vec3{})
}

// TestTeamsThatDoNotPush: who is in the place of somebody whose team does not push stays there, but minecarts push each other all the same.
func TestTeamsThatDoNotPush(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		kinds := []string{"cow", "oak_boat", "minecart", "player"}
		for _, shoves := range []bool{true, false} {
			b.env.Shove = func(x, y *entity.Entity) bool { return shoves }
			for i, one := range kinds {
				for _, other := range kinds[i:] {
					var both []*entity.Entity
					for j, kind := range []string{one, other} {
						x := 0.5 + 0.3*float64(j)
						switch kind {
						case "player":
							p, _ := b.join("Anna", x, 64, 0.5)
							both = append(both, p.Entity)
						case "cow":
							e, m := b.put(kind, x, 64, 0.5)
							m.Dull = true
							both = append(both, e)
						default:
							both = append(both, b.launch(kind, x, 64, 0.5))
						}
					}
					b.pass(10)
					moved := both[0].Body.Pos.X < 0.49 || both[1].Body.Pos.X > 0.81 || both[0].Vehicle != 0
					if want := (shoves || one == other && one == "minecart") && one != "player"; moved != want {
						t.Errorf("%s and %s, whose teams push: %v, are at %.2f and %.2f", one, other, shoves, both[0].Body.Pos.X, both[1].Body.Pos.X)
					}
					for _, e := range both {
						if p, ok := e.Logic.(*Player); ok {
							b.Leave(p)
						} else {
							b.exit(e, entity.Discarded)
						}
					}
				}
			}
			b.rules.cramming = 2
			for _, kind := range []string{"cow", "minecart", "oak_boat"} {
				e, m := b.put("cow", 0.5, 64, 0.5)
				m.Dull, m.Still = true, true
				all := []*entity.Entity{e}
				for range 2 {
					o := e
					if kind != "cow" {
						o = b.launch(kind, 0.5, 64, 0.5)
					} else if o, m = b.put("cow", 0.5, 64, 0.5); true {
						m.Dull, m.Still = true, true
					}
					all = append(all, o)
				}
				b.pass(60)
				if h := LivingOf(e).Health; h < 10 != shoves {
					t.Errorf("a cow between two of %s, whose teams push: %v, has a health of %v", kind, shoves, h)
				}
				for _, o := range all {
					b.exit(o, entity.Discarded)
				}
			}
			b.rules.cramming = 0
		}
	})
}
