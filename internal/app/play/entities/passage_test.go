package entities

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// TestWhereWaysOfEachKindLead has what Paper 1.21.11 and 26.4.1 tell plugins.
func TestWhereWaysOfEachKindLead(t *testing.T) {
	opens := strings.Fields("copper_golem piglin piglin_brute villager")
	swims := strings.Fields("cod dolphin elder_guardian guardian nautilus pufferfish salmon tadpole tropical_fish zombie_nautilus")
	floats := strings.Fields(`allay armadillo bee camel camel_husk cat cave_spider chicken cow creaking creeper donkey enderman endermite evoker fox goat
		happy_ghast horse illusioner llama magma_cube mooshroom mule ocelot panda parrot pig pillager polar_bear rabbit ravager sheep silverfish slime
		sniffer spider sulfur_cube trader_llama vex villager vindicator wandering_trader warden witch wolf zombie_horse`)
	everyVersion(t, func(t *testing.T, b *lab) {
		count := 0
		for i, k := range b.kinds {
			if k == nil || k.lifeless {
				continue
			}
			name := strings.TrimPrefix(string(b.data.Entities[i].Key), "minecraft:")
			e, _ := b.put(name, 0.5, 64, 0.5)
			equal(t, name, b.PassageOf(e), Passage{Closed: slices.Contains(opens, name), Open: !slices.Contains(swims, name), Floats: slices.Contains(floats, name)})
			b.exit(e, entity.Discarded)
			count++
		}
		for name, floats := range map[string]bool{"ender_dragon": false, "wither": true} { // which are in another package
			equal(t, name, b.PassageOf(&entity.Entity{Type: b.Types.ID(key.MC(name))}), Passage{Open: true, Floats: floats})
		}
		if count < 75 {
			t.Errorf("only %d kinds", count)
		}
	})
}

// TestOthersDecideWhereWaysLead has what was measured on Paper with each of these beings.
func TestOthersDecideWhereWaysLead(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.place(-16, 60, -16, 16, 63, 16, "stone")
		b.place(-16, 67, -16, 16, 67, 16, "stone")
		b.place(4, 64, -16, 4, 67, 16, "stone")
		b.join("Anna", 0.5, 64, 8.5)
		door := func(open string) {
			b.place(4, 64, 0, 4, 64, 0, "oak_door[facing=west,half=lower,open="+open+"]")
			b.place(4, 65, 0, 4, 65, 0, "oak_door[facing=west,half=upper,open="+open+"]")
		}
		reaches := func(e *entity.Entity, x, y float64) bool {
			way, ok := b.FindWay(e, geom.Vec3{X: x, Y: y, Z: 0.5}, 0)
			return ok && way.Reaches
		}
		for _, name := range []string{"cow", "villager", "zombie", "bee", "parrot", "turtle"} {
			e, m := b.put(name, 0.5, 64, 0.5)
			if name == "turtle" {
				m.Growth = -1000
				b.resize(e, m)
			}
			b.pass(2)
			b.Mute(e, 0, true)
			b.Stay(e)
			floats := b.PassageOf(e).Floats
			for i := range 4 {
				x := Passage{Closed: i&1 != 0, Open: i&2 != 0, Floats: floats}
				b.SetPassage(e, x)
				equal(t, "kept", b.PassageOf(e), x)
				door("false")
				equal(t, name+" through a closed door", reaches(e, 8.5, 64), x.Open && x.Closed)
				door("true")
				equal(t, name+" through an open door", reaches(e, 8.5, 64), x.Open && name != "turtle")
			}
			b.exit(e, entity.Discarded)
		}

		b.place(4, 64, -16, 4, 66, 16, "air")
		b.place(2, 61, -16, 6, 63, 16, "water")
		for _, name := range []string{"cow", "iron_golem", "frog"} {
			e, _ := b.put(name, 0.5, 64, 0.5)
			b.pass(2)
			b.Mute(e, 0, true)
			b.Stay(e)
			for _, floats := range []bool{true, false} {
				b.SetPassage(e, Passage{Open: true, Floats: floats})
				equal(t, name+" gets to the ground of the water", reaches(e, 4.5, 61), !floats && name != "frog")
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestGameDecidesAnewAboutDoors has the order in which Paper lets the game and plugins have their way.
func TestGameDecidesAnewAboutDoors(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 8.5)
		for ticks, difficulty := range []uint8{hard, normal} {
			b.rules.difficulty = difficulty
			e, _ := b.put("zombie", 0.5, 64, 0.5)
			e.Extra.PutBool(mayBreak, false)
			b.pass(1)
			closed := func(what string, want bool) {
				t.Helper()
				b.pass(ticks)
				equal(t, what, b.PassageOf(e).Closed, want)
			}
			says := func(want bool) { b.SetPassage(e, Passage{Closed: want, Open: true}) }
			breaks := func(may bool) { e.Extra.PutBool(mayBreak, may) }
			closed("at first", false)
			breaks(true)
			closed("one that breaks doors", true)
			says(false)
			closed("that was told not to", false)
			breaks(true)
			closed("still", false)
			breaks(false)
			closed("one that breaks none", false)
			breaks(true)
			closed("one that breaks doors again", true)
			says(true)
			breaks(false)
			closed("one that breaks none after all", false)
			equal(t, "what else it was told", b.PassageOf(e).Floats, false)
			b.exit(e, entity.Discarded)
		}
		e, _ := b.put("vindicator", 0.5, 64, 0.5)
		for _, raid := range []int32{0, 1} {
			b.Enlist(e, raid, 1)
			b.SetPassage(e, Passage{Closed: raid == 0, Open: false, Floats: true})
			b.pass(2)
			equal(t, "a vindicator", b.PassageOf(e), Passage{Closed: raid != 0, Floats: true})
		}
	})
}

func TestRidersGoTheWaysOfTheirMounts(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.join("Anna", 0.5, 64, 8.5)
	e, v := b.jockey("zombie", "zombie_horse", 0.5, 0.5)
	b.pass(1)
	equal(t, "a zombie on a horse", b.PassageOf(e), Passage{Open: true, Floats: true})
	told := Passage{Closed: true, Open: true}
	b.SetPassage(e, told)
	equal(t, "its horse", b.PassageOf(v), told)
	m := e.Logic.(*Mob)
	x := thought{w: &b.scout, e: e, m: m, b: &e.Body, mount: &v.Body, under: v.Logic.(*Mob)}
	equal(t, "the zombie minds doors", x.minds()[path.WoodenDoor] < 0, false)
	equal(t, "the zombie floats", x.floats(), false)
	b.Unseat(e)
	equal(t, "a zombie without its horse", b.PassageOf(e), Passage{Open: true})
	equal(t, "the horse without it", b.PassageOf(v), told)
}

// TestSinkersWalkBelowWater compares with an iron golem and a skeleton on Paper 1.21.11 and 26.4.1: blocks from the middle of a pond that is
// two blocks deep, every 20 ticks.
func TestSinkersWalkBelowWater(t *testing.T) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			for name, want := range map[string][][2]float64{
				"iron_golem": {{-6.5, -0.2}, {-5.8, -1}, {-5.3, -1.4}, {-4.8, -1.9}, {-4.3, -2}, {-3.8, -2}, {-3.3, -2}, {-2.8, -2}},
				"skeleton":   {{-6.7, -0.8}, {-6, -1.1}, {-5.5, -1.6}, {-5, -2}, {-4.5, -2}, {-4, -2}, {-3.5, -2}},
			} {
				b := newPackLab(t, v, &testSky{darkness: night})
				b.place(-14, 60, -3, 14, 63, 3, "stone")
				b.place(-14, 64, -2, 14, 68, -2, "glass")
				b.place(-14, 64, 2, 14, 68, 2, "glass")
				b.place(-14, 64, -1, -14, 68, 1, "glass")
				b.place(14, 64, -1, 14, 68, 1, "glass")
				for x := int32(-7); x <= 7; x++ {
					b.place(x, 64-min(2, 8-max(x, -x)), -1, x, 63, 1, "water")
				}
				b.join("Anna", 0.5, 64, 8.5)
				e, _ := b.put(name, -8.5, 64, 0.5)
				b.pass(2)
				b.Mute(e, 0, true)
				b.pass(3)
				b.Stay(e)
				equal(t, name+" goes", b.Send(e, geom.Vec3{X: 9.5, Y: 64, Z: 0.5}, 1, 0), true)
				for i, at := range want {
					b.pass(20)
					if p := e.Body.Pos; math.Abs(p.X-0.5-at[0]) > 0.3 || math.Abs(p.Y-64-at[1]) > 0.3 {
						t.Errorf("%s after %d ticks: %.1f %.1f, want %v", name, 20*(i+1), p.X-0.5, p.Y-64, at)
					}
				}
			}
		})
	}
}
