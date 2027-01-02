package entities

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// bolter is a being with a crossbow that hunts a player six blocks away and does not leave its place.
type bolter struct {
	*lab
	e *entity.Entity
	m *Mob
	p *Player
}

// bolters gives beings of every version a crossbow.
func bolters(t *testing.T, run func(t *testing.T, x *bolter), kinds ...string) {
	for _, v := range versions {
		for _, kind := range kinds {
			t.Run(v+" "+kind, func(t *testing.T) {
				b, _ := newSpellLab(t, v)
				b.env.Sky = &testSky{darkness: night}
				x := &bolter{lab: b}
				x.p, _ = b.join("Anna", 0.5, 64, 6.5)
				x.e, x.m = b.put(kind, 0.5, 64, 0.5)
				if n, ok := x.m.Nature.(*Piglin); ok {
					n.Immune = true
				}
				b.rearm(x.e, x.m, MainHand, b.stack("crossbow", 1))
				b.rearm(x.e, x.m, OffHand, item.Stack{})
				b.aimAt(x.m, x.p.Entity)
				run(t, x)
			})
		}
	}
}

// lives passes one tick and returns what everybody has heard of the crossbow in it.
func (x *bolter) lives() (heard []*out.Sound) {
	x.p.Health = 20
	x.quiet()
	x.pass(1)
	x.pin(x.e, 0.5, 64, 0.5)
	for _, n := range x.audience.near {
		if s, ok := n.(*out.Sound); ok && strings.HasPrefix(string(s.Name), "minecraft:item.crossbow.") && s.Name != "minecraft:item.crossbow.hit" {
			heard = append(heard, s)
		}
	}
	return heard
}

// volley waits for a shot and returns all that flies, and the sounds.
func (x *bolter) volley() (flies []*entity.Entity, shots []*out.Sound) {
	x.t.Helper()
	for _, name := range []string{"arrow", "firework_rocket"} {
		for _, old := range x.of(name) {
			x.exit(old, entity.Discarded)
		}
	}
	for range 200 {
		for _, s := range x.lives() {
			if s.Name == "minecraft:item.crossbow.shoot" {
				shots = append(shots, s)
			}
		}
		if len(shots) > 0 {
			return append(x.of("arrow"), x.of("firework_rocket")...), shots
		}
	}
	x.t.Fatal("it does not shoot")
	return nil, nil
}

func TestCrossbowsOfMobsAreHeard(t *testing.T) {
	bolters(t, func(t *testing.T, x *bolter) {
		for _, c := range []struct {
			quick int32
			names []string
			after []int // ticks since the one before; the last wait is up to 19 longer
		}{
			{0, []string{"loading_start", "loading_middle", "loading_end", "shoot"}, []int{7, 8, 11, 21}},
			{2, []string{"quick_charge_2", "loading_end", "shoot"}, []int{5, 11, 21}},
		} {
			bow := x.stack("crossbow", 1)
			if c.quick > 0 {
				bow = x.spelled("crossbow", "quick_charge", c.quick)
			}
			x.rearm(x.e, x.m, MainHand, bow)
			x.volley()
			waits, n := 0, 0
			for range 400 {
				waits++
				for _, s := range x.lives() {
					i, most := n%len(c.names), 0
					if i == len(c.names)-1 {
						most = 19
					}
					equal(t, "sound", string(s.Name), "minecraft:item.crossbow."+c.names[i])
					if waits < c.after[i] || waits > c.after[i]+most {
						t.Errorf("%s comes after %d ticks, want %d to %d", s.Name, waits, c.after[i], c.after[i]+most)
					}
					switch c.names[i] {
					case "loading_end":
						equal(t, "category and volume of "+string(s.Name), [2]float32{float32(s.Source), s.Volume}, [2]float32{5, 1})
						if s.Pitch < 0.866 || s.Pitch > 1.2 {
							t.Errorf("the pitch of %s is %v", s.Name, s.Pitch)
						}
					case "shoot":
						equal(t, "how it sounds", [3]float32{float32(s.Source), s.Volume, s.Pitch}, [3]float32{5, 1, 1})
					default:
						equal(t, "how "+string(s.Name)+" sounds", [3]float32{float32(s.Source), s.Volume, s.Pitch}, [3]float32{7, 0.5, 1})
					}
					waits, n = 0, n+1
				}
			}
			if n < 3*len(c.names) {
				t.Errorf("%d sounds in 400 ticks", n)
			}
		}
	}, "pillager", "piglin")
}

func TestMultishotOfMobs(t *testing.T) {
	bolters(t, func(t *testing.T, x *bolter) {
		x.rules.difficulty = hard
		x.rearm(x.e, x.m, MainHand, x.spelled("crossbow", "multishot", 1))
		for range 5 {
			was := x.env.Items.Damage(x.m.Gear[MainHand])
			flies, shots := x.volley()
			if len(flies) != 3 || len(shots) != 3 {
				t.Fatalf("%d arrows with %d sounds", len(flies), len(shots))
			}
			equal(t, "wear", x.env.Items.Damage(x.m.Gear[MainHand])-was, 3)
			slices.SortFunc(flies, func(a, b *entity.Entity) int { return int(a.ID - b.ID) })
			for i, turn := range []float64{0, 10, -10} {
				shot := flies[i].Logic.(*Projectile)
				_, usual := x.component(shot.Item, "minecraft:intangible_projectile")
				equal(t, fmt.Sprint("nobody may keep arrow ", i), [2]bool{!usual, shot.Pickup == CreativeOnly}, [2]bool{i > 0, i > 0})
				equal(t, "critical", shot.Crit, false)
				// It misses by up to two hundredths for each point of the spread, on every axis.
				v := flies[i].Body.Vel
				if yaw := -math.Atan2(v.X, v.Z) * 180 / math.Pi; math.Abs(yaw-turn) > 4 {
					t.Errorf("arrow %d flies %v degrees to the side, want %v", i, yaw, turn)
				}
			}
			equal(t, "pitch of the one in the middle", shots[0].Pitch, 1)
			if a, b := shots[1].Pitch, shots[2].Pitch; a < 1.065 || a > 1.186 || b < 0.865 || b > 0.986 {
				t.Errorf("the others sound like %v and %v", a, b)
			}
		}
	}, "pillager", "piglin")
}

func TestRocketsOfPillagers(t *testing.T) {
	bolters(t, func(t *testing.T, x *bolter) {
		rocket := x.with(x.stack("firework_rocket", 3), "minecraft:fireworks", nbt.NewCompound().Put("flight_duration", int8(1)))
		x.rearm(x.e, x.m, OffHand, rocket)
		pillager := RaiderOf(x.e) != nil
		arrows := 0.0
		for i := range 4 {
			was := x.env.Items.Damage(x.m.Gear[MainHand])
			flies, _ := x.volley()
			want, wear := "minecraft:firework_rocket", int32(3)
			if i == 3 || !pillager {
				want, wear = "minecraft:arrow", 1
			}
			equal(t, "how many fly", len(flies), 1)
			equal(t, "what flies", string(x.data.Entities[flies[0].Type].Key), want)
			equal(t, "wear", x.env.Items.Damage(x.m.Gear[MainHand])-was, wear)
			start := flies[0].Body.Pos.Y - x.e.Body.Pos.Y
			if arrows = start; want == "minecraft:firework_rocket" {
				near(t, "how much lower it starts", float64(x.eye(x.e))-0.1-start, 0.05)
			}
		}
		near(t, "how high arrows start", arrows, float64(x.eye(x.e))-0.1)
		left := x.m.Gear[OffHand].Count
		if bag := x.Bag(x.e); !pillager { // it puts away what it holds there
			for i := range bag.Len() {
				left += bag.Get(i).Count
			}
		}
		equal(t, "rockets left", left, map[bool]int32{false: 3}[pillager])
	}, "pillager", "piglin")
}

func TestLoadingWithoutSight(t *testing.T) {
	bolters(t, func(t *testing.T, x *bolter) {
		x.until("it loads", 100, func() bool { return x.m.mind.strafe == loading })
		x.blocks.Fill(-20, 64, 3, 20, 75, 3, "stone")
		loaded := false
		for range 40 {
			x.lives()
			loaded = loaded || x.loaded(x.m.Gear[MainHand])
		}
		equal(t, "it loads on", loaded, x.data.Entities[x.e.Type].Key == "minecraft:pillager")
		equal(t, "it stops", x.m.mind.strafe == loading, false)
		x.blocks.Fill(-20, 64, 3, 20, 75, 3, "air")
		x.p.Body.Pos = geom.Vec3{X: 0.5, Y: 64, Z: 6.5}
		x.aimAt(x.m, x.p.Entity)
		x.volley()
	}, "pillager", "piglin")
}

// Measured at official servers with two players far from each other: all who draw a crossbow share what has been heard. Times are ticks after
// the first click, and Anna has her tick before Bert.
func TestTwoWhoDrawCrossbowsShareTheirSounds(t *testing.T) {
	inSpellLabs(t, func(t *testing.T, b *lab) {
		anna, _ := b.join("Anna", 0.5, 64, 0.5)
		bert, _ := b.join("Bert", 4.5, 64, 0.5)
		for _, c := range []struct {
			quick [2]int32
			later int // when Bert begins
			stop  int // when Anna lets go
			heard [2]string
		}{
			{later: 90, stop: 90, heard: [2]string{"S6 M14 E26", ""}},
			{heard: [2]string{"S6 M14 E26", "E26"}, stop: 90},
			{later: 3, stop: 90, heard: [2]string{"S6 S7 S8 S9 M14 E26", "E29"}},
			{later: 11, stop: 90, heard: [2]string{"S6 S12 S13 S14 M14 S15 M15 S16 M16 S17 M17 E26", "E37"}},
			{later: 20, stop: 90, heard: [2]string{"S6 M14 S21 M21 S22 M22 S23 M23 S24 M24 S25 M25 S26 M26 E26", "E46"}},
			{later: 9, stop: 7, heard: [2]string{"S6", "S15 M23 E35"}},
			{quick: [2]int32{3, 0}, stop: 90, heard: [2]string{"Q3 Q4 Q5 Q6 E11", "E26"}},
			{quick: [2]int32{4, 0}, later: 90, stop: 90, heard: [2]string{"Q2 E6", ""}},
			{quick: [2]int32{5, 0}, later: 90, stop: 90, heard: [2]string{"Q2 E2", ""}},
		} {
			both := [2]*Player{anna, bert}
			for i, p := range both {
				bow := b.stack("crossbow", 1)
				if c.quick[i] > 0 {
					bow = b.spelled("crossbow", "quick_charge", c.quick[i])
				}
				p.Inventory.Set(p.Held, bow)
				p.Inventory.Set(5, b.stack("arrow", 1))
			}
			var heard [2][]string
			for now := range 50 {
				if now == 0 {
					equal(t, "Anna draws", b.UseItem(anna, false), true)
				}
				if now == c.stop {
					b.Release(anna)
				}
				if now == c.later {
					equal(t, "Bert draws", b.UseItem(bert, false), true)
				}
				b.audience.near = nil
				b.pass(1)
				for _, m := range b.audience.near {
					s, ok := m.(*out.Sound)
					if !ok || !strings.HasPrefix(string(s.Name), "minecraft:item.crossbow.") {
						continue
					}
					letter := map[string]string{"loading_start": "S", "loading_middle": "M", "loading_end": "E"}[strings.TrimPrefix(string(s.Name), "minecraft:item.crossbow.")]
					who := 0
					if s.At.X > 2 {
						who = 1
					}
					heard[who] = append(heard[who], cmp.Or(letter, "Q")+strconv.Itoa(now+1))
				}
			}
			for i, p := range both {
				if got := strings.Join(heard[i], " "); got != c.heard[i] {
					t.Errorf("quick charge %v, Bert %d later, Anna until %d: %s is heard %q, want %q", c.quick, c.later, c.stop, p.Name, got, c.heard[i])
				}
				b.Release(p)
			}
		}
	})
}

// Measured with a player and a pillager: it lets a player be heard again, also one who holds on to a crossbow that is loaded.
func TestPlayersAndMobsShareTheSoundsOfCrossbows(t *testing.T) {
	inSpellLabs(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.hold(p, "crossbow", 1)
		p.Inventory.Set(5, b.stack("arrow", 1))
		e, m := b.put("pillager", 4.5, 64, 0.5)
		b.rearm(e, m, MainHand, b.stack("crossbow", 1))
		m.Still = true
		b.UseItem(p, false)
		for starts, ticks := range []int{8, 20} {
			b.audience.near = nil
			b.pass(ticks)
			equal(t, "starts alone", len(b.soundsOf("item.crossbow.loading_start")), 1-starts)
			m.mind.aiming = b.loadTime(m.Gear[MainHand]) - 1
			strains(b.Entities, e, m, nil)
			b.pass(1)
			equal(t, "starts beside a pillager", len(b.soundsOf("item.crossbow.loading_start")), 2-starts)
		}
		equal(t, "loaded", b.loaded(p.Inventory.Get(p.Held)), true)
	})
}

// Measured: a mob that somebody else has made heard again is also heard in the tick in which its crossbow is loaded.
func TestMobsAreHeardUntilTheirCrossbowsAreLoaded(t *testing.T) {
	bolters(t, func(t *testing.T, x *bolter) {
		x.until("it has all but loaded", 100, func() bool { return x.m.mind.strafe == loading && x.m.mind.aiming == 1 })
		x.strained = [2]bool{} // as if somebody began to draw one
		var heard []string
		for _, s := range x.lives() {
			heard = append(heard, strings.TrimPrefix(string(s.Name), "minecraft:item.crossbow."))
		}
		equal(t, "sounds", strings.Join(heard, " "), "loading_start loading_middle loading_end")
	}, "pillager", "piglin")
}
