package encounters

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// endBegins lets Anna into the End and waits for the dragon.
func endBegins(b *lab) (p *entities.Player, dragon *entity.Entity) {
	b.t.Helper()
	p = b.join("Anna", at(20.5, 64, 0.5))
	b.until("a dragon", 60, func() bool { return len(b.all("ender_dragon")) == 1 })
	return p, endDragon(b)
}

// endDragon returns the only dragon there is, which stays where it is from now on.
func endDragon(b *lab) *entity.Entity {
	b.t.Helper()
	list := b.all("ender_dragon")
	if len(list) != 1 {
		b.t.Fatalf("%d dragons", len(list))
	}
	list[0].Logic.(*entities.Mob).Still = true
	return list[0]
}

// endKill lets a dragon be dead, as it is when its death is over.
func endKill(b *lab, dragon *entity.Entity) {
	b.ents.Erase(dragon, entities.Erased)
	b.s.dragonGone(b.land, dragon)
}

// endFile returns the file of the fight on a disk.
func endFile(d *disk) *nbt.Compound { return d.files[theEnd][fightFile] }

// endEggs counts the eggs on the podium and on the ground.
func endEggs(b *lab) (n int) {
	for x := int32(-4); x <= 4; x++ {
		for z := int32(-4); z <= 4; z++ {
			for y := int32(50); y < 80; y++ {
				if b.name(x, y, z) == "dragon_egg" {
					n++
				}
			}
		}
	}
	return n + int(b.lying("dragon_egg"))
}

func endGateways(b *lab) (n int) {
	for i := range int32(mostGateways) {
		if b.land.stateAt(gatewayAt(i)) == b.s.known.gateway {
			n++
		}
	}
	return n
}

func TestFightBegins(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		if b.pass(100); len(b.all("ender_dragon")) != 0 || b.holds != 0 || b.land.fight.portal != nil {
			b.t.Error("a fight without anybody")
		}
		if v := b.land.fight.bar.value; v != 1 {
			b.t.Errorf("before a dragon without a will is hurt its bar is at %v", v)
		}
		far := b.join("Bert", at(135, 64, 135))
		if b.pass(50); len(b.all("ender_dragon")) != 0 || b.holds != 0 {
			b.t.Error("a fight with somebody who is too far away")
		}
		anna, dragon := endBegins(b)
		f := b.land.fight
		if b.holds != 1 || f.dragon != dragon.UUID || f.killed || f.before || f.scan || b.ears.count("Spawning ender_dragon NATURAL") != 1 {
			b.t.Errorf("%d holds, the fight %+v after %v", b.holds, f, b.ears.calls)
		}
		podiumStands(b, false)
		b.pass(1)
		bars := b.bars(anna)
		if len(bars) != 1 || bars[0].Color != 0 || bars[0].Style != 0 || bars[0].Flags != 6 || bars[0].Value != 1 || !nbt.Equal(bars[0].Title.Value, b.ents.NameOf(dragon).Value) {
			b.t.Fatalf("bars %+v", bars)
		}
		if len(b.bars(far)) != 0 {
			b.t.Error("a bar for somebody who is too far away")
		}
		b.carry(far, b.land, at(120, 64, 120))
		if b.pass(1); len(b.bars(far)) != 1 {
			b.t.Error("no bar for somebody at the edge")
		}
		b.carry(far, b.land, at(135, 64, 135))
		b.ents.SetHealth(dragon, 50)
		b.summon("ender_dragon", at(40, 90, 0), "{NoAI:1b,Health:10f}")
		for _, still := range []bool{true, false} { // without a will it does not care for its bar
			dragon.Logic.(*entities.Mob).Still = still
			if b.pass(1); len(b.bars(anna)) != 1 || (b.bars(anna)[0].Value == 0.25) == still {
				b.t.Errorf("bars %+v with a second dragon, without a will: %t", b.bars(anna), still)
			}
		}
		dragon.Logic.(*entities.Mob).Still = true
		b.inactive[geom.ChunkPos{Z: 7}] = true
		if b.pass(fightCheck); len(b.bars(anna)) != 0 {
			b.t.Error("a bar where not all of the land runs")
		}
		clear(b.inactive)
		if b.pass(fightCheck); len(b.bars(anna)) != 1 {
			b.t.Error("no bar any more")
		}
		had := b.bars(anna)[0].Value
		b.ents.SetHealth(dragon, 150)
		b.carry(anna, b.in(overworld), at(0.5, 64, 0.5))
		if b.pass(fightCheck); b.holds != 0 || f.settled || len(b.bars(anna)) != 0 {
			b.t.Error("the land is held for nobody")
		}
		b.carry(anna, b.land, at(0.5, 64, 40.5))
		if b.pass(fightCheck); len(b.bars(anna)) != 1 || b.bars(anna)[0].Value != had {
			b.t.Errorf("without a will its bar was at %v and comes back as %+v", had, b.bars(anna))
		}
		b.carry(anna, b.in(overworld), at(0.5, 64, 0.5))
		b.pass(1500)
		if n := len(b.all("ender_dragon")); n != 2 {
			b.t.Errorf("%d dragons", n)
		}
	})
}

// TestFightRewards kills three dragons, of which only the first leaves an egg, also when somebody takes it away.
func TestFightRewards(t *testing.T) {
	for _, on := range []string{"air", "torch", "end_stone_brick_slab", "end_crystal"} {
		t.Run(on, func(t *testing.T) {
			eachVersionIn(t, theEnd, func(b *lab) {
				anna, dragon := endBegins(b)
				top := b.land.fight.portal.Y + podiumHeight
				switch on {
				case "end_crystal":
					b.summon(on, at(0.5, float64(top), 0.5), "")
				default:
					b.set(0, top, 0, on)
				}
				other := b.summon("ender_dragon", at(40, 90, 0), "{NoAI:1b}")
				if w := b.s.worth(b.land, other); w != 500 {
					b.t.Errorf("another dragon is worth %d", w)
				}
				endKill(b, other)
				for i := range 3 {
					want := int32(500)
					if i == 0 {
						want = 12000
					}
					if w := b.s.worth(b.land, dragon); w != want {
						b.t.Errorf("dragon %d is worth %d", i, w)
					}
					b.pass(1)
					podiumStands(b, false)
					endKill(b, dragon)
					endKill(b, dragon) // nobody gets it twice
					podiumStands(b, true)
					if len(b.bars(anna)) != 0 {
						b.t.Error("the bar of a dead dragon")
					}
					b.pass(30)
					left := 1
					if on == "air" && i > 0 {
						left = 0
					}
					if eggs, gateways := endEggs(b), endGateways(b); eggs != left || gateways != i+1 {
						b.t.Errorf("%d eggs and %d gateways after %d dragons", eggs, gateways, i+1)
					}
					if on == "air" {
						b.set(0, top, 0, "air")
					}
					if b.pass(1300); len(b.all("ender_dragon")) != 0 {
						b.t.Fatal("a dead dragon comes back by itself")
					}
					f := b.land.fight
					f.killed = false // as after a respawn
					b.s.raisePodium(b.land, false)
					b.until("another dragon", 1300, func() bool { return len(b.all("ender_dragon")) == 1 })
					dragon = endDragon(b)
				}
			})
		})
	}
}

func TestFightAsksForItsDragon(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		b.ears.refuse = only("Spawning ender_dragon")
		anna := b.join("Anna", at(20.5, 64, 0.5))
		asked := func() bool { return b.ears.count("Spawning ender_dragon") == 1 }
		b.until("a question", 60, asked)
		for range 2 {
			b.ears.calls = nil
			if n := b.until("the next question", 1300, asked); n != fightAgain {
				b.t.Errorf("asked again after %d ticks", n)
			}
		}
		b.ears.refuse = nil
		b.until("a dragon", 1300, func() bool { return len(b.all("ender_dragon")) == 1 })
		dragon := endDragon(b)
		b.pass(1)
		b.ents.Erase(dragon, entities.Erased) // by a plugin
		if b.pass(1); len(b.bars(anna)) != 0 {
			b.t.Error("the bar of a dragon that is gone")
		}
		if n := b.until("another dragon", 1300, func() bool { return len(b.all("ender_dragon")) == 1 }); n != fightAgain-1 {
			b.t.Errorf("a new dragon after %d ticks", n+1)
		}
		if endEggs(b) != 0 || b.land.fight.before {
			b.t.Error("a dragon that vanished counts as killed")
		}

		b.until("a tick between two checks", fightCheck, func() bool { return b.s.now%fightCheck == 5 })
		b.ents.Erase(endDragon(b), entities.Erased)
		b.until("the last tick", 1300, func() bool { return b.land.fight.missing == fightAgain-1 })
		b.inactive[geom.ChunkPos{X: 7}] = true
		if b.pass(1); len(b.all("ender_dragon")) != 0 {
			b.t.Error("a dragon in land that does not run any more")
		}
		clear(b.inactive)
		b.until("the last dragon", 60, func() bool { return len(b.all("ender_dragon")) == 1 })
	})
}

func TestFightTakesOverADragonThatFlies(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		b.summon("ender_dragon", at(40, 90, 0), "{NoAI:1b}")
		b.summon("ender_dragon", at(40, 90, 40), "{NoAI:1b,DragonPhase:10}")
		b.summon("ender_dragon", at(0, 330, 0), "{NoAI:1b,DragonPhase:3}")
		b.join("Anna", at(20.5, 64, 0.5))
		b.until("a dragon", 60, func() bool { return len(b.all("ender_dragon")) == 4 }) // two hover, and one is far above
		f := b.land.fight
		for _, e := range b.all("ender_dragon") {
			if e.UUID == f.dragon {
				b.ents.Erase(e, entities.Erased)
			}
		}
		b.pass(600)
		e := b.summon("ender_dragon", at(-40, 90, 0), "{NoAI:1b,DragonPhase:3}")
		b.pass(1)
		extra(e).Put(dragonPhaseKey, dragonHovers)
		if b.pass(1300); f.dragon != e.UUID || len(b.all("ender_dragon")) != 4 {
			b.t.Errorf("%d dragons, the one of the fight is not the one that flies", len(b.all("ender_dragon")))
		}
		b.ents.Erase(e, entities.Erased)
		if n := b.until("another dragon", 1300, func() bool { return len(b.all("ender_dragon")) == 4 }); n != fightAgain {
			b.t.Errorf("a new dragon after %d ticks", n)
		}
	})
}

// TestFightWaitsForItsLand lets a dragon die where a part of the land does not run, while another one flies around.
func TestFightWaitsForItsLand(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		edge := geom.ChunkPos{X: -7, Z: 7}
		b.inactive[edge] = true
		anna := b.join("Anna", at(20.5, 64, 0.5))
		if b.pass(1300); len(b.all("ender_dragon")) != 0 || b.land.fight.portal != nil || len(b.bars(anna)) != 0 {
			b.t.Error("a fight in land that does not run")
		}
		delete(b.inactive, edge)
		b.until("a dragon", 60, func() bool { return len(b.all("ender_dragon")) == 1 })
		dragon := endDragon(b)
		b.summon("ender_dragon", at(40, 90, 0), "{NoAI:1b,DragonPhase:0}")
		b.pass(1)
		b.inactive[edge] = true
		endKill(b, dragon)
		f := b.land.fight
		if !f.killed || !f.before || !f.owed || !f.egg || len(b.bars(anna)) != 0 {
			b.t.Errorf("a dragon is dead, and the fight is %+v", f)
		}
		b.pass(100)
		owes := b.save()
		if b.boot(owes); endEggs(b) != 0 || endGateways(b) != 0 {
			b.t.Error("a reward in land that does not run")
		}
		b.pass(100)
		delete(b.inactive, edge)
		for _, from := range []*disk{owes, nil, nil} { // first as after a crash
			b.pass(30)
			podiumStands(b, true)
			if !b.land.fight.killed || endEggs(b) != 1 || endGateways(b) != 1 {
				b.t.Errorf("%d eggs, %d gateways and %+v", endEggs(b), endGateways(b), b.land.fight)
			}
			if c := endFile(b.save()); c.Has(fightOwedTag) || c.Has(fightEggTag) {
				b.t.Errorf("the file still owes something: %s", nbt.Format(c))
			}
			if from == nil {
				from = b.save()
			}
			b.boot(from)
		}
	})
}

// TestFightPaysSoon has a chunk that does not run in the tick in which the dragon dies, and before anybody looks it runs again.
func TestFightPaysSoon(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		_, dragon := endBegins(b)
		b.until("the tick before a look", fightCheck, func() bool { return b.s.now%fightCheck == fightCheck-1 })
		b.inactive[geom.ChunkPos{X: 7}] = true
		endKill(b, dragon)
		clear(b.inactive)
		if !b.land.fight.owed {
			b.t.Error("a reward in land that does not run")
		}
		b.pass(5)
		if podiumStands(b, true); b.land.fight.owed || endEggs(b) != 1 || endGateways(b) != 1 {
			b.t.Errorf("%d eggs, %d gateways and %+v", endEggs(b), endGateways(b), b.land.fight)
		}
	})
}

// TestFightPaysOnce lets a dragon that is back after a crash die before anybody has looked at the land.
func TestFightPaysOnce(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		_, dragon := endBegins(b)
		b.pass(1)
		alive := b.save()
		endKill(b, dragon)
		b.pass(1)
		b.boot(alive)
		endKill(b, endDragon(b))
		b.pass(60)
		if podiumStands(b, true); endEggs(b) != 1 || endGateways(b) != 1 {
			b.t.Errorf("%d eggs and %d gateways", endEggs(b), endGateways(b))
		}
	})
}

// TestFightAfterACrash mixes files and beings of different ages.
func TestFightAfterACrash(t *testing.T) {
	dragons := func(b *lab) int { return len(b.all("ender_dragon")) }
	for _, c := range []struct {
		name string
		with func(b *lab, alive, dead *disk) *disk
		open bool
		// what is there some time later
		then func(b *lab)
	}{
		{"alive, no dragon, open", func(_ *lab, alive, dead *disk) *disk { alive.beings = dead.beings; return alive }, true, func(b *lab) {
			if f := b.land.fight; !f.killed || !f.before || dragons(b) != 0 {
				b.t.Errorf("%d dragons in %+v", dragons(b), f)
			}
		}},
		{"alive, no dragon, shut", func(_ *lab, alive, dead *disk) *disk { alive.beings = dead.beings; return alive }, false, func(b *lab) {
			if f := b.land.fight; f.killed || f.before || dragons(b) != 0 {
				b.t.Errorf("%d dragons in %+v", dragons(b), f)
			}
			if b.pass(1200); dragons(b) != 1 {
				b.t.Errorf("%d dragons after a minute", dragons(b))
			}
		}},
		{"alive, a dragon, open", func(_ *lab, alive, _ *disk) *disk { return alive }, true, func(b *lab) {
			if f := b.land.fight; f.killed || !f.before || dragons(b) != 1 || b.s.worth(b.land, endDragon(b)) != 500 {
				b.t.Errorf("%d dragons in %+v", dragons(b), f)
			}
		}},
		{"dead, a dragon, open", func(_ *lab, alive, dead *disk) *disk { dead.beings = alive.beings; return dead }, true, func(b *lab) {
			if f := b.land.fight; !f.killed || dragons(b) != 0 {
				b.t.Errorf("%d dragons in %+v", dragons(b), f)
			}
		}},
		{"dead, a dragon, shut", func(_ *lab, alive, dead *disk) *disk { dead.beings = alive.beings; return dead }, false, func(b *lab) {
			if f := b.land.fight; !f.killed || dragons(b) != 0 {
				b.t.Errorf("%d dragons in %+v", dragons(b), f)
			}
		}},
		{"no file, a dragon, shut", func(_ *lab, alive, _ *disk) *disk { delete(alive.files[theEnd], fightFile); return alive }, false, func(b *lab) {
			if f := b.land.fight; f.killed || f.before || dragons(b) != 1 || f.dragon != endDragon(b).UUID {
				b.t.Errorf("%d dragons in %+v", dragons(b), f)
			}
		}},
		{"a file of nobody, no dragon, open", func(_ *lab, _, dead *disk) *disk {
			dead.files[theEnd][fightFile] = must(nbt.Parse(`{needs_state_scanning:1b,dragon_killed:0b,previously_killed:0b}`)).(*nbt.Compound)
			return dead
		}, true, func(b *lab) {
			if f := b.land.fight; !f.killed || !f.before || dragons(b) != 0 {
				b.t.Errorf("%d dragons in %+v", dragons(b), f)
			}
		}},
		{"no file, no dragon, open", func(_ *lab, _, dead *disk) *disk { delete(dead.files[theEnd], fightFile); return dead }, true, func(b *lab) {
			if f := b.land.fight; !f.killed || !f.before || dragons(b) != 0 {
				b.t.Errorf("%d dragons in %+v", dragons(b), f)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			eachVersionIn(t, theEnd, func(b *lab) {
				_, dragon := endBegins(b)
				b.pass(1)
				alive := b.save()
				portal := *b.land.fight.portal
				endKill(b, dragon)
				b.pass(1)
				dead := b.save()
				b.fill(0, portal.Y+podiumHeight, 0, 0, portal.Y+podiumHeight, 0, "air") // the egg was taken away
				b.s.raisePodium(b.land, c.open)
				for _, from := range []*disk{c.with(b, alive, dead), nil} {
					if from == nil {
						from = b.save()
					}
					b.boot(from)
					b.pass(60)
					f := b.land.fight
					if f.portal == nil || *f.portal != portal || endEggs(b) != 0 {
						b.t.Fatalf("the podium was at %v, now %+v, and there are %d eggs", portal, f.portal, endEggs(b))
					}
					podiumStands(b, f.killed)
				}
				c.then(b)
			})
		})
	}
}

// TestFightWithAPodiumOfTwoAges has every mix of its four chunks from before and after the death of the first dragon.
func TestFightWithAPodiumOfTwoAges(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		_, dragon := endBegins(b)
		b.pass(1)
		alive := b.save()
		endKill(b, dragon)
		b.pass(1)
		dead := b.save()
		portal := *b.land.fight.portal
		egg := blocks.Change{Pos: block.Far(portal, geom.Up, podiumHeight), State: b.s.known.egg}
		for _, disk := range []struct {
			what string
			*disk
		}{
			{"the dragon is alive", alive}, {"the dragon is dead", dead}, {"the dragon is gone", &disk{files: alive.files, beings: dead.beings, people: dead.people}},
			{"alive without a file", &disk{beings: alive.beings, people: alive.people}}, {"dead without a file", &disk{beings: dead.beings, people: dead.people}},
		} {
			for mix := range 16 {
				var plan []blocks.Change
				after := append(b.s.podium(portal, true), egg)
				for i, c := range append(b.s.podium(portal, false), blocks.Change{Pos: egg.Pos}) {
					if at := c.Pos.Chunk(); mix>>(-2*at.X-at.Z)&1 != 0 { // chunk 0 0 is the first bit
						c = after[i]
					}
					plan = append(plan, c)
				}
				b.blocks.SetAll(b.land.Level, plan, false)
				b.boot(disk.disk)
				b.until("the fight", 60, func() bool { return b.land.fight.settled })
				f, want := b.land.fight, 1
				if disk.disk == dead {
					want = mix & 1 // nobody can know that the egg is missing
				}
				if !f.killed {
					b.until("a dragon", 1300, func() bool { return len(b.all("ender_dragon")) == 1 })
					if worth := b.s.worth(b.land, endDragon(b)); (worth == fightFirstWorth) != (mix&1 == 0) {
						b.t.Errorf("%s, mix %04b: it is worth %d", disk.what, mix, worth)
					}
					endKill(b, endDragon(b))
				}
				b.pass(1)
				if podiumStands(b, true); *f.portal != portal || endEggs(b) != want || !f.killed || !f.before {
					b.t.Errorf("%s, mix %04b: the podium is at %v, %d eggs, %+v", disk.what, mix, *f.portal, endEggs(b), f)
				}
			}
		}
	})
}

// TestFightLeavesThePodiumAlone has a podium that somebody has changed long after the last fight, which stays so however often people come.
func TestFightLeavesThePodiumAlone(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		_, dragon := endBegins(b)
		endKill(b, dragon)
		b.pass(1)
		at := *b.land.fight.portal
		for _, c := range []struct {
			what  string
			built map[geom.BlockPos]string
		}{
			{"a bridge over a part of it", map[geom.BlockPos]string{block.Next(at, geom.East): "glass"}},
			{"no way home at all", func() map[geom.BlockPos]string {
				all := map[geom.BlockPos]string{}
				for _, x := range b.s.wayHome(b.land) {
					all[x.Pos] = "oak_planks"
				}
				return all
			}()},
		} {
			b.land.fight.fresh = 0
			for p, name := range c.built {
				b.set(p.X, p.Y, p.Z, name)
			}
			b.restart()
			b.pass(100)
			b.carry(b.people["Anna"], b.in(overworld), geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			b.pass(100)
			b.carry(b.people["Anna"], b.land, geom.Vec3{X: 20.5, Y: 64, Z: 0.5})
			b.pass(100)
			if !b.land.fight.settled || !b.land.fight.killed {
				b.t.Fatalf("%s: %+v", c.what, b.land.fight)
			}
			for p, name := range c.built {
				if got := b.name(p.X, p.Y, p.Z); got != name {
					b.t.Fatalf("%s: there is %s at %v", c.what, got, p)
				}
			}
		}

		// Servers of 1.21.11 forget that a dragon was on its way, and only its crystals tell why the way home is shut.
		b.s.raisePodium(b.land, false)
		for side := geom.North; side <= geom.East; side++ {
			b.summon("end_crystal", podiumFoot(block.Far(block.Next(at, geom.Up), side, 3)), "")
		}
		b.land.fight.fresh = 0
		b.restart()
		if b.pass(100); !b.s.podiumOpen(b.land) {
			b.t.Error("nobody finds the way home")
		}
	})
}

func TestFightFile(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		boot := func(text string) *fight {
			from := b.save()
			from.files[theEnd][fightFile] = must(nbt.Parse(text)).(*nbt.Compound)
			b.boot(from)
			return b.land.fight
		}
		f := boot(`{needs_state_scanning:0b,dragon_killed:1b,previously_killed:1b,dragon_uuid:[I;1,2,3,-4],exit_portal_location:[I;3,61,-2],gateways:[3,19,0],Odd:{a:1}}`)
		if f.scan || !f.killed || !f.before || f.portal == nil || *f.portal != pos(3, 61, -2) || !slices.Equal(f.gateways, []int32{3, 19, 0}) || f.stage != "" {
			b.t.Errorf("read as %+v", f)
		}
		for range 2 {
			c := endFile(b.save())
			if want := must(nbt.Parse(`{needs_state_scanning:0b,dragon_killed:1b,previously_killed:1b,dragon_uuid:[I;1,2,3,-4],exit_portal_location:[I;3,61,-2],gateways:[3,19,0],Odd:{a:1}}`)); !nbt.Equal(c, want) {
				b.t.Errorf("written as %s", nbt.Format(c))
			}
			b.restart()
		}
		for _, c := range []struct {
			text   string
			portal *geom.BlockPos
			ways   int
		}{
			{`{dragon_killed:0b,exit_portal_location:{X:3,Y:61,Z:-2},gateways:[I;1,2]}`, &geom.BlockPos{X: 3, Y: 61, Z: -2}, 2},
			{`{dragon_killed:0b,exit_portal_location:[I;3,61],gateways:[1,1,20,-1]}`, nil, 1},
			{`{dragon_killed:0b,exit_portal_location:{X:3,Y:61},gateways:[]}`, nil, 0},
			{`{dragon_killed:0b,exit_portal_location:"here",respawn_stage:"summoning_dragon"}`, nil, mostGateways},
			{`{dragon_killed:1b,gateways:[],respawn_stage:"nonsense",respawn_time:5}`, nil, 0},
		} {
			f := boot(c.text)
			if (f.portal == nil) != (c.portal == nil) || f.portal != nil && *f.portal != *c.portal || len(f.gateways) != c.ways || f.scan || f.stage != "" {
				b.t.Errorf("%s is read as %+v", c.text, f)
			}
		}
		if f := boot(`{dragon_killed:1b,respawn_stage:"summoning_pillars",respawn_time:-50}`); f.stage != respawnSpikes || f.time != 0 {
			b.t.Errorf("a respawn with a wrong time is read as %+v", f)
		}
		if f := boot(`{dragon_killed:1b,respawn_stage:"summoning_pillars",respawn_time:2147483647}`); f.stage != respawnSpikes || f.time != 400 {
			b.t.Errorf("a respawn with a time that never comes is read as %+v", f)
		}
		if b.s.saveFight(b.land).PutBool("mine", true); b.s.saveFight(b.land).Has("mine") {
			b.t.Error("whoever writes the file can change the fight")
		}
		from := b.save()
		delete(from.files[theEnd], fightFile)
		b.boot(from)
		ways := slices.Clone(b.land.fight.gateways)
		sorted := slices.Sorted(slices.Values(ways))
		if !b.land.fight.scan || slices.Equal(ways, sorted) || len(ways) != mostGateways || sorted[0] != 0 || sorted[mostGateways-1] != mostGateways-1 {
			b.t.Errorf("without a file the gateways are %v", ways)
		}
		if b.restart(); !slices.Equal(b.land.fight.gateways, ways) {
			b.t.Errorf("after a restart the gateways are %v", b.land.fight.gateways)
		}
	})
}

// TestFightWithAStrangePodium lets a dragon die whose file has the podium where none can stand.
func TestFightWithAStrangePodium(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		endBegins(b)
		usual := *b.land.fight.portal
		b.pass(1)
		alive := b.save()
		for _, c := range []struct {
			file  string
			stays bool
		}{
			{"[I;0,-1,0]", false}, {"[I;0,253,0]", false}, {"[I;0,5000,0]", false}, {"[I;100000,64,0]", false}, {"[I;0,64,-112]", false},
			{"[I;2147483647,64,-2147483648]", false}, {"[I;0,0,0]", true}, {"[I;0,251,0]", true}, {"[I;110,63,0]", true},
		} {
			place := must(nbt.Parse(c.file)).([]int32)
			endFile(alive).Put("exit_portal_location", place)
			b.boot(alive)
			b.until("the fight", 60, func() bool { return b.land.fight.settled })
			f := b.land.fight
			if stays := *f.portal == pos(place[0], place[1], place[2]); stays != c.stays || !stays && *f.portal != usual {
				b.t.Errorf("with %s the podium is at %v", c.file, *f.portal)
			}
			if endKill(b, endDragon(b)); !b.s.podiumOpen(b.land) {
				b.t.Errorf("with %s there is no way home", c.file)
			}
			b.s.raisePodium(b.land, false)
		}
	})
}

func TestFightPerch(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		if got := b.s.dragonLanding(b.land); got != at(0.5, 64, 0.5) {
			b.t.Errorf("without a podium: %v", got)
		}
		endBegins(b)
		top := float64(b.land.fight.portal.Y + podiumHeight)
		b.set(0, int32(top), 0, "dragon_egg")
		if got := b.s.dragonLanding(b.land); got != at(0.5, top+1, 0.5) {
			b.t.Errorf("with an egg: %v, the podium ends at %v", got, top)
		}
		b.set(0, int32(top)+3, 0, "obsidian")
		if got := b.s.dragonLanding(b.land); got != at(0.5, top+4, 0.5) {
			b.t.Errorf("with obsidian above: %v", got)
		}
		over := b.in(overworld)
		if got := b.s.dragonLanding(over); got != at(0.5, 64, 0.5) {
			b.t.Errorf("without a fight: %v", got)
		}
	})
}
