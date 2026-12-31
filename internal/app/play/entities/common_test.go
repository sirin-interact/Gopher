package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestEffectsThatDoNothing(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			effect, mob string
			spared      bool
		}{
			{"wither", "wither_skeleton", true}, {"wither", "skeleton", false}, {"weakness", "parched", true}, {"weakness", "husk", false},
			{"poison", "nautilus", true}, {"poison", "zombie_nautilus", true}, {"poison", "cave_spider", true}, {"poison", "witch", false},
		} {
			e, _ := b.put(c.mob, 0.5, 64, 0.5)
			equal(t, c.effect+" for "+c.mob, b.AddEffect(e, Effect{ID: b.effect(c.effect), Ticks: 100}, ByOrder, nil), !c.spared)
		}
	})
}

func TestWhoTakesASeat(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		boat, cart := b.launch("oak_boat", 0.5, 64, 0.5), b.launch("minecart", 5.5, 64, 0.5)
		for name, want := range map[string][2]bool{
			"pig": {true, true}, "cod": {false, true}, "dolphin": {false, true}, "elder_guardian": {false, true}, "creaking": {false, true},
			"iron_golem": {true, false}, "warden": {false, false}, "sulfur_cube": {false, true},
		} {
			if b.has(key.MC(name)) {
				e, m := b.put(name, 0.5, 64, 9.5)
				equal(t, name+" in boats and carts", [2]bool{b.seats(boat, e, m), b.seats(cart, e, m)}, want)
			}
		}
	})
}

func TestWhoBalksAtALead(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 2.5, 64, 0.5)
		b.SetMode(p, Creative)
		for _, name := range []string{"wolf", "nautilus", "zombie_nautilus", "zombie_horse", "camel_husk"} {
			for _, hostile := range []bool{true, false} {
				e, m := b.put(name, 0.5, 64, 0.5)
				var by *entity.Entity
				switch x := m.Nature.(type) {
				case *Wolf:
					if hostile {
						x.Until = 1 << 40
					}
				case *Nautilus:
					if hostile {
						m.mind.target = p.ID
					}
				default:
					if hostile {
						by, _ = b.put("husk", 0.5, 65, 0.5)
						equal(t, name+" is mounted", b.Mount(by, e), true)
					}
				}
				b.hold(p, "lead", 1)
				b.Interact(p, e, Touch{})
				equal(t, name+" is led", b.HolderOf(e) == p.Entity, !hostile)
				b.Dismount(p.Entity)
				b.exit(e, entity.Discarded)
				if by != nil {
					b.exit(by, entity.Discarded)
				}
			}
		}
	})
}

func TestMobsThrowOffWhomTheyCannotCarry(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.blocks.Fill(-4, 60, -4, 4, 70, 4, "water")
		b.blocks.Fill(-4, 59, -4, 4, 59, 4, "stone")
		for name, sheds := range map[string]bool{"spider": true, "chicken": true, "skeleton_horse": false, "camel_husk": false} {
			e, _ := b.put(name, 0.5, 60, 0.5)
			by, _ := b.put("skeleton", 0.5, 61, 0.5)
			equal(t, "mounts", b.Mount(by, e), true)
			b.pass(2)
			equal(t, name+" lost its rider", by.Vehicle == 0, sheds)
			b.exit(e, entity.Discarded)
			b.exit(by, entity.Discarded)
		}
	})
}

func TestDispensedGearFalls(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for range 30 {
			e, _ := b.put("pig", 0.5, 64, 1.5)
			b.quiet()
			_, ok := b.Dispense("equip", Dispenser{Level: b.level, At: geom.BlockPos{Y: 64}, Way: geom.South, Item: b.stack("saddle", 1)})
			equal(t, "saddled", ok, true)
			equal(t, "heard", b.heard("minecraft:entity.horse.saddle")+b.heard("minecraft:entity.pig.saddle"), 1)
			b.Hurt(e, b.Damage(Killed), 1000)
			b.pass(deathLasts + 1)
		}
		items, _ := b.things()
		equal(t, "saddles", items["minecraft:saddle"], 30)
	})
}

func TestLoadedFangsBite(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		_, m := b.put("cow", 0.5, 64, 0.5)
		m.Still = true
		e, err := b.Load(nbt.NewCompound().Put("id", string(fangsKind)).Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5})).Put("Warmup", int32(5)))
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Enter(e, b.level); err != nil {
			t.Fatal(err)
		}
		equal(t, "ticks to the bite", b.until("they bite", 40, func() bool { return m.Health < 10 }) >= 5+fangsBite, true)
		b.until("they are gone", 40, func() bool { return !alive(e) })
	})
}

func TestIceBallsAreThrown(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "ice_ball", 3)
	equal(t, "flies", b.ThrowItem(p, false), true)
	equal(t, "heard", b.heard("minecraft:entity.ice_ball.throw"), 1)
	equal(t, "left", p.Inventory.Get(p.Held).Count, 2)
	_, ok := b.dispense("shoot_projectile", b.stack("ice_ball", 1))
	equal(t, "is shot", ok, true)
	equal(t, "balls", len(b.of("ice_ball")), 2)
}

// TestSlowWalkersKeepTheirWay has cows that are as slow as sniffers and lazy pandas.
func TestSlowWalkersKeepTheirWay(t *testing.T) {
	b := newMeadow(t, nil)
	b.join("Anna", 0.5, 64, 9.5)
	k := animal("cow", 1, 1, 1, "")
	to := geom.Vec3{X: 6.5, Y: 64, Z: 0.5}
	k.goals = []goal{{rank: 1, uses: walks, begin: func(t *thought) bool {
		t.walk(to, 0.7, 0)
		return t.walking()
	}, stay: func(*thought) bool { return true }}}
	b.teach("cow", k)
	e, m := b.put("cow", 0.5, 64, 0.5)
	m.SetBase(b.known.speed, 0.1)
	b.until("it is there", 2000, func() bool { return e.Body.Pos.X > 5.5 })
}

func TestAllOfAKindHelp(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.blocks.Fill(3, 64, -20, 3, 67, 20, "stone")
	var all []*Mob
	for i := range 40 {
		_, m := b.put("zombie", 5.5+float64(i%8), 64, float64(i/8)-2)
		all = append(all, m)
	}
	b.Hurt(b.of("zombie")[0], Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
	b.pass(4)
	hunt := 0
	for _, m := range all {
		if m.mind.target == p.ID {
			hunt++
		}
	}
	equal(t, "hunters", hunt, len(all))
}

func TestWhoAnIdBelongsTo(t *testing.T) {
	b := newMeadow(t, nil)
	r := b.rooms[0]
	a, _ := b.put("cow", 0.5, 64, 0.5)
	o, _ := b.put("pig", 5.5, 64, 0.5)
	id := a.ID
	equal(t, "an id without a UUID", r.owner(&id, entity.UUID{}), a)
	equal(t, "an old id", r.owner(&id, o.UUID), o)
	equal(t, "the id now", id, o.ID)
}

func TestLeapsEnd(t *testing.T) {
	for _, gravity := range []float64{0, -0.5, 1e-300} {
		if h := leapHeight(1, gravity); h < 1 {
			t.Errorf("with a gravity of %v it leaps %v", gravity, h)
		}
	}
}

func TestLoyalToEverybody(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 9.5)
	cow, _ := b.put("cow", 0.5, 64, 0.5)
	for _, by := range []*entity.Entity{p.Entity, cow} {
		e := b.Shoot(b.level, Shot{Kind: b.known.arrow, By: by, At: geom.Vec3{X: 9.5, Y: 64.5, Z: 0.5}, Way: geom.Vec3{Y: -1}, Force: 1})
		x := e.Logic.(*Projectile)
		x.flight, x.loyalty = newFlights()["ThrownTrident"], 3
		was := e.Body.Pos
		b.pass(12)
		equal(t, "comes back", !alive(e) || between(e.Body.Pos, was) > 4, true)
	}
}

func TestEndermenStayInVehicles(t *testing.T) {
	b := newMeadow(t, nil)
	e, m := b.put("enderman", 0.5, 64, 0.5)
	b.Mount(e, b.launch("minecart", 0.5, 64, 0.5))
	equal(t, "jumps", b.evades(e, m), false)
	b.Dismount(e)
	equal(t, "jumps without it", b.evades(e, m), true)
}

func TestOnlyVillagersLearn(t *testing.T) {
	b := newMeadow(t, nil)
	points := func(villager bool) (sum int32) {
		e, _ := b.put("villager", 0.5, 64, 0.5)
		for range 200 {
			x := &Villager{Trader: container.Trader{Level: 1, Villager: villager, XP: levelXP[0] - 1}}
			b.traded(e, x, &item.Offer{XP: 1}, true)
		}
		_, all := b.things()
		for _, o := range b.of("experience_orb") {
			b.exit(o, entity.Discarded)
		}
		return all
	}
	if some, more := points(false), points(true); some > 200*6 || more < 200*8 {
		t.Errorf("%d points without a level, %d with one", some, more)
	}
}

func TestSmallMagmaCubesHaveTheirOwnVoice(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		e, m := b.put("magma_cube", 0.5, 64, 0.5)
		for size, name := range map[int32]key.Key{smallSlime: "minecraft:entity.magma_cube.hurt_small", 4: "minecraft:entity.magma_cube.hurt"} {
			m.Nature.(*Slime).become(b.Entities, e, size)
			b.quiet()
			b.call(e, "hurt")
			equal(t, string(name), b.heard(name), 1)
		}
	})
}

func TestBabiesInAHurry(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		for name, share := range map[string]float64{"zombie": 0.5, "husk": 0.5, "drowned": 0.5, "zombie_villager": 0.5, "zombified_piglin": 0.5, "piglin": 0.2, "cow": 0} {
			e, m := b.put(name, 0.5, 64, 0.5)
			faster := func(m *Mob) float64 { return m.Value(b.known.speed)/m.Base(b.known.speed) - 1 }
			b.SetGrowth(e, forever)
			near(t, name+": a baby", faster(m), share)
			again, err := b.Load(b.Save(e))
			if err != nil {
				t.Fatal(err)
			}
			near(t, name+": a loaded baby", faster(again.Logic.(*Mob)), share)
			b.SetGrowth(e, 0)
			near(t, name+": a grown one", faster(m), 0)
		}
	})
}

// TestWhoVanishesFromALead has what the official servers do.
func TestWhoVanishesFromALead(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 264, 0.5)
		post, m := b.put("cow", 0.5, 64, 0.5)
		m.Still, m.Stays = true, true
		for _, name := range []string{"hoglin", "zoglin", "dolphin", "squid", "glow_squid", "nautilus", "zombie_nautilus", "cat", "ocelot"} {
			loose, _ := b.put(name, 2.5, 64, 0.5)
			tied, _ := b.put(name, 0.5, 64, 2.5)
			equal(t, "ties a "+name, b.Lead(tied, post), true)
			loose.Age, tied.Age = petStrayAge, petStrayAge
			b.pass(2 * watchEvery)
			equal(t, name+": the loose and the tied one are there", [2]bool{alive(loose), alive(tied)}, [2]bool{false, b.data.Version.Data > leadFrees})
			b.exit(tied, entity.Discarded)
			for _, o := range b.of("item") { // a dolphin that holds a lead stays
				b.exit(o, entity.Discarded)
			}
		}
	})
}

// TestWhoIsKeptByAHand has the mounts that would vanish like monsters, with a lead that a player puts on them and takes off them.
func TestWhoIsKeptByAHand(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for name, want := range map[string]bool{"zombie_horse": true, "camel_husk": true, "nautilus": true, "zombie_nautilus": true, "hoglin": false} {
			tied, m := b.put(name, 2.5, 64, 0.5)
			b.hold(p, "lead", 1)
			b.Interact(p, tied, Touch{})
			equal(t, name+" is led", b.HolderOf(tied) == p.Entity, true)
			equal(t, name+" stays", m.Stays, want)
			loose, n := b.put(name, 0.5, 64, 2.5)
			b.Lead(loose, p.Entity)
			equal(t, name+" stays without a hand", n.Stays, false)
			b.hold(p, "stick", 1)
			b.Interact(p, loose, Touch{})
			equal(t, name+" is not led", b.HolderOf(loose) == nil, true)
			equal(t, name+" stays without the lead", n.Stays, want)
			b.Lead(tied, nil)
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 264, Z: 0.5}})
			b.pass(2 * watchEvery)
			equal(t, name+": both are there", [2]bool{alive(tied), alive(loose)}, [2]bool{want, want})
			b.exit(tied, entity.Discarded)
			b.exit(loose, entity.Discarded)
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
		}
	})
}
