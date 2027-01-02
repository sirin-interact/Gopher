package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const catBlack key.Key = "minecraft:all_black"

// catsAppear lets cats try to come so many times, each time without those that came before.
func (b *lab) catsAppear(tries int) (all []*entity.Entity) {
	r := b.rooms[b.level.Index]
	b.look(r)
	b.followPlaces()
	for range tries {
		g := b.visitorsAsk(nil)
		b.catsCome(r)
		for _, e := range g.came {
			b.exit(e, entity.Discarded)
		}
		equal(b.t, "cats at once", len(g.came) < 2, true)
		all = append(all, g.came...)
	}
	return all
}

// catsVillage puts villagers with beds of their own to the west of the player.
func (b *lab) catsVillage(beds int32) {
	b.catsBeds(beds, 64, true)
	for i := range beds {
		_, _, x := b.villager(-2.5, float64(i)+0.5)
		x.Mind.Home = b.here(-4-i, 64, 0)
	}
}

func (b *lab) catsBeds(beds, y int32, taken bool) {
	b.t.Helper()
	for i := range beds {
		b.villageBed(-4-i, y, 0)
	}
	b.landArrives()
	for i := range beds {
		if at := (geom.BlockPos{X: -4 - i, Y: y}); taken && !b.Places(b.level).Take(at, b.claimed[homeClaim]) {
			b.t.Fatalf("no bed at %v", at)
		}
	}
}

func TestCatsComeToVillages(t *testing.T) {
	for _, v := range versions {
		b, p := newVisitorLab(t, v, &testSky{day: 24000})
		const tries = 200
		b.visitorChecks(p, map[string]func(*lab, *Player){
			"":                         func(b *lab, _ *Player) { b.catsVillage(5) },
			"by night":                 func(b *lab, _ *Player) { b.catsVillage(5); b.env.Sky = &testSky{darkness: night} },
			"in a peaceful world":      func(b *lab, _ *Player) { b.catsVillage(5); b.rules.difficulty = peaceful },
			"near spectators":          func(b *lab, p *Player) { b.catsVillage(5); b.SetMode(p, Spectator) },
			"where four cats are":      func(b *lab, _ *Player) { b.catsVillage(5); b.strays(4, 64) },
			"where others are high up": func(b *lab, _ *Player) { b.catsVillage(5); b.strays(5, 74) },
			"where five cats are":      func(b *lab, _ *Player) { b.catsVillage(5); b.strays(5, 64) },
			"to four beds":             func(b *lab, _ *Player) { b.catsVillage(4) },
			"to beds that nobody has":  func(b *lab, _ *Player) { b.catsBeds(5, 64, false) },
			"to those who lost theirs": func(b *lab, _ *Player) { b.catsVillage(5); b.place(-4, 64, -1, -4, 64, 0, "air") },
			"above a village":          func(b *lab, _ *Player) { b.catsBeds(5, 32, true) },
			"far above a village":      func(b *lab, _ *Player) { b.catsBeds(5, 31, true) }, // three sections
			"where nothing may":        func(b *lab, _ *Player) { b.catsVillage(5); b.rules.off["minecraft:spawn_mobs"] = true },
			"without a mind":           func(b *lab, _ *Player) { b.catsVillage(5); b.mindless("cat") },
			"to the dead":              func(b *lab, p *Player) { b.catsVillage(5); p.Health = 0 },
			"up in the air": func(b *lab, p *Player) {
				b.catsVillage(5)
				b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: 65, Z: 0.5}, geom.Rot{})
			},
		}, func(p *Player) bool {
			all := b.catsAppear(tries)
			for _, e := range all {
				x, z := blockAt(e.Body.Pos).X, blockAt(e.Body.Pos).Z
				if x, z = max(x, -x), max(z, -z); x < 8 || x > 31 || z < 8 || z > 31 || e.Body.Pos.Y != 64 {
					t.Fatalf("a cat comes to %v", e.Body.Pos)
				}
				equal(t, "stays for good", e.Logic.(*Mob).Stays, false)
			}
			return len(all) > tries/2
		}, "", "by night", "in a peaceful world", "near spectators", "where four cats are", "where others are high up", "above a village")
	}
}

// strays puts some cats beside the player.
func (b *lab) strays(count int, y float64) {
	for i := range count {
		b.put("cat", float64(i)+0.5, y, 1.5)
	}
}

func TestCatsComeToHuts(t *testing.T) {
	for _, v := range versions {
		b, _ := newVisitorLab(t, v, &testSky{day: 24000})
		b.builds("minecraft:swamp_hut", []int32{-24, 60, -24, -9, 70, -9})
		all := b.catsAppear(400)
		if len(all) < 20 || len(all) > 80 { // a ninth of the places is there
			t.Errorf("%s: %d cats come", v, len(all))
		}
		for _, e := range all {
			look, _ := e.Extra.String("variant")
			equal(t, v+": look", look, string(catBlack))
			if e.Body.Pos.X > -8 || e.Body.Pos.X < -24 || e.Body.Pos.Z > -8 || e.Body.Pos.Z < -24 {
				t.Errorf("%s: a cat comes to %v", v, e.Body.Pos)
			}
		}
		for _, x := range []struct {
			x, y float64
			far  int32 // blocks to the east from which on one comes
		}{{-24.5, 64, -8}, {-24.5, 72, -8}, {-32.5, 64, -17}, {-32.5, 56, -17}, {-24.5, 73, -99}, {-24.5, 55, -99}, {-41.5, 64, -99}} {
			e, _ := b.put("cat", x.x, x.y, -16.5)
			east := 0
			for _, o := range b.catsAppear(400) {
				if at := blockAt(o.Body.Pos).X; at > x.far {
					east++
				} else {
					t.Errorf("%s: a cat comes to %d while one is at %v", v, at, x)
				}
			}
			equal(t, v+": others come", east > 0, x.far != -8)
			b.exit(e, entity.Discarded)
		}
		b.builds("minecraft:igloo", []int32{-24, 60, -24, -9, 70, -9})
		equal(t, v+": cats in an igloo", len(b.catsAppear(400)), 0)
	}
}

func TestCatsComeEveryMinute(t *testing.T) {
	b, _ := newVisitorLab(t, "26.4.1", &testSky{day: 24000})
	b.catsVillage(5)
	g := b.visitorsAsk(func(*entity.Entity) bool { return false })
	for now := 1; now <= 20*catsEvery; now++ {
		seen := len(g.came)
		b.tickVisitors(nil)
		if n := len(g.came) - seen; n > 1 || n > 0 && now%catsEvery != 0 {
			t.Fatalf("%d cats after %d ticks", n, now)
		}
	}
	equal(t, "cats come", g.why[Naturally] > 10, true)
}

// TestMoonOfOtherWorlds has the night of a new moon in every world by its clocks. On Paper there are black cats in the nether and in the end then, as often as at a full moon, and none in the overworld.
func TestMoonOfOtherWorlds(t *testing.T) {
	b := newLab(t, func(e *Env) { e.Sky = &testSky{day: 4 * 24000} })
	b.addLevel("minecraft:the_nether", 1)
	b.pass(1)
	equal(t, "the moon above the overworld", b.rooms[0].moon, 0)
	equal(t, "the moon of the nether", b.rooms[1].moon, 1)
}
