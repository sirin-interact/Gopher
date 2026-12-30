package encounters

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func (b *lab) decide(set Settings) {
	b.s.env.Settings = func(*tick.Level) Settings { return set }
}

func TestHowFarBossesAreHeard(t *testing.T) {
	eachVersion(t, func(b *lab) {
		for _, c := range []struct {
			set            Settings
			dragon, wither float64
		}{{Settings{}, 64, 64}, {Settings{DragonHeard: 200}, 200, 64}, {Settings{WitherHeard: 10}, 64, 10}} {
			b.decide(c.set)
			for event, want := range map[registry.LevelEvent]float64{b.s.known.dragonDies: c.dragon, b.s.known.witherSpawns: c.wither} {
				for _, global := range []int32{1, 0} {
					b.rules["minecraft:global_sound_events"], b.news = global, nil
					b.s.everywhere(b.land, at(0.5, 70, 0.5), event)
					if list := b.events(event); len(list) != 1 || list[0].everyone != (global == 1) || global == 0 && list[0].distance != want {
						b.t.Errorf("%+v with the rule at %d: %+v, want %v blocks", c.set, global, list, want)
					}
				}
			}
		}
	})
}

func TestCrystalsElsewhere(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		anna := respawnReady(b)
		for _, side := range respawnSides {
			b.summon("end_crystal", podiumFoot(block.Next(block.Far(*b.land.fight.portal, side, 3), geom.Up)), "{ShowBottom:0b}")
		}
		for i, c := range []struct {
			podiumOnly, calls bool
		}{{true, false}, {false, true}} {
			b.decide(Settings{PodiumOnly: c.podiumOnly})
			b.pass(1)
			on, before := pos(20, 64, int32(20+4*i)), len(b.all("end_crystal"))
			b.set(on.X, on.Y, on.Z, "obsidian")
			b.carry(anna, b.land, at(22.5, 64, float64(on.Z)+0.5))
			if b.use(anna, on, geom.Up); len(b.all("end_crystal")) != before+1 {
				b.t.Fatal("no crystal far away")
			}
			if b.pass(1); (b.land.fight.stage != "") != c.calls {
				b.t.Errorf("only on the podium: %t, the stage is %q", c.podiumOnly, b.land.fight.stage)
			}
		}
	})
}

func TestCrystalsOnThePodium(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		respawnReady(b)
		b.decide(Settings{PodiumOnly: true})
		if respawnCall(b, respawnSides...); b.land.fight.stage == "" {
			b.t.Error("crystals on the podium call nobody")
		}
	})
}

func TestDragonsWithoutAPodium(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		for _, goes := range []bool{false, true} {
			b.boot(&disk{})
			b.decide(Settings{NoStrays: goes})
			stray := b.summon("ender_dragon", at(0.5, 100, 0.5), "{DragonPhase:0}")
			b.join("Anna", at(20.5, 64, 0.5))
			b.until("the fight", 60, func() bool { return b.land.fight.settled })
			if here := b.s.here(b.land, stray); here == goes {
				b.t.Errorf("strays go: %t, but it is there: %t", goes, here)
			}
			b.until("a dragon", 1300, func() bool { return len(b.all("ender_dragon")) == 1 })
			if e := b.all("ender_dragon")[0]; (e == stray) == goes || b.land.fight.dragon != e.UUID {
				b.t.Errorf("strays go: %t, the fight is about %v", goes, b.land.fight.dragon)
			}
			b.ents.Erase(b.all("ender_dragon")[0], entities.Erased)
		}
	})
}

func TestCrystalsMovedOffTheirSpikes(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		respawnReady(b)
		respawnCall(b, respawnSides...)
		f := b.land.fight
		for _, loose := range []bool{false, true} {
			b.decide(Settings{LooseGuard: loose})
			var moved *entity.Entity
			b.until("a crystal on a spike", 700, func() bool {
				for _, e := range b.all("end_crystal") {
					if spikeUnder(under(e)) && b.land.crystals.mind(e).safe {
						moved = e
					}
				}
				return moved != nil && f.stage != ""
			})
			body := moved.Body
			body.Pos = at(30.5, 100, 30.5)
			b.s.move(b.land, moved, body)
			b.pass(2)
			if b.land.crystals.mind(moved).safe {
				b.t.Error("the fight guards a crystal that is not on its spike")
			}
			if lasts, _ := moved.Extra.Bool("Invulnerable"); lasts != loose {
				b.t.Errorf("a crystal that was moved stays safe: %v, want %v", lasts, loose)
			}
		}
	})
}
