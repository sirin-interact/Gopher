package entities

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// fires returns the fire of a shot after each of the next ticks.
func (b *lab) fires(e *entity.Entity, ticks int) (list []int32) {
	for range ticks {
		b.pass(1)
		list = append(list, e.Logic.(*Projectile).Fire)
	}
	return list
}

// alight puts a shot into the world that burns and does not fall.
func (b *lab) alight(t *testing.T, kind string, at, way geom.Vec3, fire int16) *entity.Entity {
	t.Helper()
	more := []any{"Motion", doubles(way), "NoGravity", int8(1), "Fire", fire}
	if kind == "firework_rocket" {
		more = append(more, "LifeTime", int32(60), "ShotAtAngle", int8(1), savedRocket, nbt.NewCompound().Put("id", "minecraft:firework_rocket").Put("count", int32(1)))
	}
	return b.load(t, kind, at, more...)
}

// Measured one tick after the other with shots of commands, in all versions alike.
func TestFireOnTheWayOfShots(t *testing.T) {
	onEveryMeadow(t, func(t *testing.T, b *lab) {
		slow, fast := geom.Vec3{X: 0.3}, geom.Vec3{X: 2}
		for i, c := range []struct {
			name, kind, block string
			way               geom.Vec3
			fire              int16
			want              []int32
		}{
			{"slow", "arrow", "fire", slow, 0, []int32{159, 159, 159, 159, 159, 159, 158, 157}},
			{"fast", "arrow", "fire", fast, 0, []int32{159, 158, 157}},
			{"soul fire", "arrow", "soul_fire", slow, 0, []int32{159, 159, 159, 159, 159, 159, 158, 157}},
			{"burning already", "arrow", "fire", slow, 20, []int32{159, 159}},
			{"burning longer", "arrow", "fire", slow, 500, []int32{499, 498, 497}},
			{"a campfire", "arrow", "campfire", slow, 0, []int32{0, 0, 0}},
			{"lava", "arrow", "lava", fast, 0, []int32{299, 298, 297}},
			{"a trident", "trident", "fire", fast, 0, []int32{159, 158, 157}},
			{"a snowball", "snowball", "fire", fast, 0, []int32{159, 158, 157}},
			{"a skull", "wither_skull", "fire", fast, 0, []int32{159, 0, 0}},
			{"spit", "llama_spit", "fire", fast, 0, []int32{0, 0, 0}},
		} {
			t.Run(c.name, func(t *testing.T) {
				if b.Types.ID(key.MC(c.kind)) == registry.None || b.data.ID("minecraft:block", key.MC(c.block)) == registry.None {
					t.Skip("not in this data")
				}
				z := int32(i*4 - 20)
				b.blocks.Put(1, 64, z, c.block)
				e := b.alight(t, c.kind, geom.Vec3{X: 0.5, Y: 64.3, Z: float64(z) + 0.5}, c.way, c.fire)
				if got := b.fires(e, len(c.want)); !slices.Equal(got, c.want) {
					t.Errorf("fire %v, want %v", got, c.want)
				}
			})
		}
	})
}

// inTheRain runs a test in plains, where it can rain.
func inTheRain(t *testing.T, f func(t *testing.T, b *lab, sky *testSky)) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			sky := &testSky{}
			f(t, newPlains(t, v, sky), sky)
		})
	}
}

// Measured like the above.
func TestWaterPutsOutShots(t *testing.T) {
	inTheRain(t, func(t *testing.T, b *lab, sky *testSky) {
		for i, kind := range []string{"arrow", "trident", "snowball", "ender_pearl", "wind_charge", "llama_spit"} {
			z := int32(i*6 - 20)
			wet := []int32{0, 0, 0}
			if kind == "llama_spit" {
				wet = []int32{1999, 1998, 1997}
			}
			burns := func(x float64) string {
				e := b.alight(t, kind, geom.Vec3{X: x, Y: 66, Z: float64(z) + 0.5}, geom.Vec3{X: 0.1}, 2000)
				defer b.exit(e, entity.Discarded)
				return fmt.Sprint(b.fires(e, 3))
			}
			b.place(-20, 70, z-1, 10, 70, z+1, "stone")
			sky.raining = true
			equal(t, kind+" under a roof in the rain", burns(0.5), "[1999 1998 1997]")
			equal(t, kind+" under the sky in the rain", burns(20.5), fmt.Sprint(wet))
			sky.raining = false
			if kind == "llama_spit" {
				continue // it breaks in water
			}
			for x, name := range map[int32]string{-4: "water", -10: "powder_snow"} {
				b.place(x, 65, z, x+2, 67, z, name)
				equal(t, kind+" in "+name, burns(float64(x)+0.8), "[0 0 0]")
			}
		}
	})
}

// A stuck arrow does not burn down, but what comes to its place still lights it or puts it out.
func TestFireOfStuckArrows(t *testing.T) {
	inTheRain(t, func(t *testing.T, b *lab, sky *testSky) {
		for i, c := range []struct {
			kind, block string
			fire        int16
			rain        bool
			was, is     int32
		}{
			{"arrow", "air", 2000, false, 1998, 1998},
			{"arrow", "air", 2000, true, 1998, 0},
			{"trident", "air", 2000, true, 1998, 0},
			{"arrow", "water", 2000, false, 1998, 0},
			{"arrow", "powder_snow", 2000, false, 1998, 0},
			{"arrow", "fire", 0, false, 0, 160},
			{"arrow", "lava", 0, false, 0, 300},
		} {
			x := int32(i*3 - 12)
			b.place(x, 63, 0, x, 63, 0, "netherrack")
			e := b.load(t, c.kind, geom.Vec3{X: float64(x) + 0.5, Y: 65, Z: 0.5}, "Motion", doubles(geom.Vec3{Y: -0.5}), "Fire", c.fire)
			b.pass(10)
			s := e.Logic.(*Projectile)
			equal(t, fmt.Sprint(c, " before"), [2]any{s.stuck, s.Fire}, [2]any{true, c.was})
			b.place(x, 64, 0, x, 64, 0, c.block)
			sky.raining = c.rain
			b.pass(3)
			equal(t, fmt.Sprint(c, " after"), [2]any{s.stuck, s.Fire}, [2]any{true, c.is})
			sky.raining = false
		}
	})
}

// Measured with shots of commands through three blocks of it, in all versions alike. Fireballs always burn.
func TestBurningShotsMeltSnow(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for i, c := range []struct {
			kind string
			fire int16
			want string // what is left
			is   int32
		}{
			{"arrow", 2000, "air powder_snow powder_snow", 0},
			{"arrow", 0, "powder_snow powder_snow powder_snow", 0},
			{"snowball", 2000, "air powder_snow powder_snow", 0},
			{"wither_skull", 2000, "powder_snow powder_snow powder_snow", 0},
			{"llama_spit", 2000, "powder_snow powder_snow powder_snow", 1994}, // it is gone one tick later
			{"small_fireball", 0, "air air air", 20},
		} {
			z := int32(i*4 - 12)
			b.blocks.Fill(1, 64, z, 3, 64, z, "powder_snow")
			e := b.alight(t, c.kind, geom.Vec3{X: -0.5, Y: 64.3, Z: float64(z) + 0.5}, geom.Vec3{X: 0.3}, c.fire)
			fire := b.fires(e, 7)
			left := make([]string, 3)
			for x := range left {
				left[x] = strings.TrimPrefix(string(b.blockAt(int32(x)+1, 64, z)), "minecraft:")
			}
			equal(t, fmt.Sprint(c.kind, " with fire ", c.fire), [2]any{strings.Join(left, " "), fire[6]}, [2]any{c.want, c.is})
		}
	})
}

// Measured with shots of commands at a block of it that is 4 long, 3 high and 2 wide: what melts is what they are in when they first meet some.
func TestHowMuchSnowShotsMelt(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for i, c := range []struct {
			kind    string
			at, way geom.Vec3
			ticks   int
			keeps   bool // mob_griefing is off
			want    string
		}{
			{"arrow", geom.Vec3{X: -0.5, Y: 2.3}, geom.Vec3{X: 2}, 3, false, "020"},
			{"arrow", geom.Vec3{X: -0.5, Y: 2.3}, geom.Vec3{X: 4}, 3, false, "020"},
			{"arrow", geom.Vec3{X: -0.5, Y: 1.8}, geom.Vec3{X: 0.3}, 3, false, "010 020"},
			{"arrow", geom.Vec3{X: -0.5, Y: 1.8, Z: 0.5}, geom.Vec3{X: 2}, 3, false, "010 011 020 021"},
			{"arrow", geom.Vec3{X: -0.5, Y: 2.9}, geom.Vec3{X: 1.5, Y: -1}, 3, false, "020 030"},
			{"trident", geom.Vec3{X: -0.5, Y: 2.3}, geom.Vec3{X: 2}, 3, false, "020"},
			{"snowball", geom.Vec3{X: -0.5, Y: 1.9}, geom.Vec3{X: 0.3}, 4, false, "010 020"},
			{"fireball", geom.Vec3{X: -1, Y: 1.5, Z: 0.5}, geom.Vec3{X: 0.3}, 4, false, "010 011 020 021 110 111 120 121"},
			{"arrow", geom.Vec3{X: -0.5, Y: 2.3}, geom.Vec3{X: 2}, 3, true, ""},
			{"fireball", geom.Vec3{X: -1, Y: 1.5, Z: 0.5}, geom.Vec3{X: 0.3}, 4, true, ""},
		} {
			z := int32(i*5 - 25)
			b.rules.off["minecraft:mob_griefing"] = c.keeps
			b.blocks.Fill(0, 65, z, 3, 67, z+1, "powder_snow")
			b.fires(b.alight(t, c.kind, plus(c.at, geom.Vec3{Y: 64, Z: float64(z) + 0.5}), c.way, 2000), c.ticks)
			var gone []string
			for x := range int32(4) {
				for y := range int32(3) {
					for side := range int32(2) {
						if b.blockAt(x, y+65, z+side) == "minecraft:air" {
							gone = append(gone, fmt.Sprint(x, y+1, side))
						}
					}
				}
			}
			equal(t, fmt.Sprint(i, " ", c.kind), strings.ReplaceAll(strings.Join(gone, ","), " ", ""), strings.ReplaceAll(c.want, " ", ","))
		}
	})
}

// Measured with what a player beside them hears, in 1.21.11 and 26.4.1 alike.
func TestShotsHiss(t *testing.T) {
	inTheRain(t, func(t *testing.T, b *lab, sky *testSky) {
		for i, c := range []struct {
			kind, block string // rain without a block
			want        int
		}{
			{"arrow", "water", 1}, {"arrow", "powder_snow", 1}, {"arrow", "", 0}, {"trident", "powder_snow", 1}, {"trident", "", 0}, {"spectral_arrow", "", 0},
			{"snowball", "water", 1}, {"snowball", "", 1}, {"wind_charge", "", 1}, {"firework_rocket", "", 1}, {"wither_skull", "", 0}, {"small_fireball", "", 0}, {"fireball", "powder_snow", 0},
		} {
			x, z := int32(-14), int32(i*4-24)
			if c.block != "" {
				b.place(x, 65, z, x+3, 67, z, c.block)
			}
			sky.raining = c.block == ""
			b.quiet()
			e := b.alight(t, c.kind, geom.Vec3{X: float64(x) + 0.8, Y: 66, Z: float64(z) + 0.5}, geom.Vec3{X: 0.1}, 2000)
			b.fires(e, 3)
			equal(t, fmt.Sprint(c.kind, " in ", c.block), len(b.soundsOf("entity.generic.extinguish_fire")), c.want)
			b.exit(e, entity.Discarded)
			sky.raining = false
		}
	})
}

// Measured with burning shots of commands at these, in all versions alike.
func TestBurningTridentsLightNobody(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for i, name := range []string{"cow", "husk", "iron_golem"} {
			for k, kind := range []string{"trident", "arrow"} {
				z := float64(i*8-20) + float64(k*4) + 0.5
				o := b.lay(t, name, 2, 64, z)
				o.Logic.(*Mob).Still = true
				b.load(t, kind, geom.Vec3{X: 0, Y: 64.4, Z: z}, "Motion", doubles(geom.Vec3{X: 0.9}), "Fire", int16(2000))
				burnt := false
				for range 4 {
					b.pass(1)
					burnt = burnt || o.Flag(b.known.flags, flagBurning)
				}
				equal(t, fmt.Sprint(kind, " at ", name), burnt, kind == "arrow")
			}
		}
	})
}

// Measured one tick after the other, in all versions alike. Small fireballs light none of these.
func TestBurningArrowsLightWhatTheyHit(t *testing.T) {
	onEveryMeadow(t, func(t *testing.T, b *lab) {
		for i, c := range []struct {
			name string
			want []int32
		}{
			{"minecart", []int32{100, 100, 100, 100}}, {"chest_minecart", []int32{100, 100, 100, 100}}, {"oak_boat", []int32{100, 99, 98, 97}},
			{"blaze", []int32{100, 0, 0, 0}}, {"strider", []int32{100, 0, 0, 0}}, {"pig", []int32{100, 99, 98, 97}},
		} {
			z := float64(i*5-15) + 0.5
			hit := b.lay(t, c.name, 2.5, 64, z)
			if hit == nil {
				continue // not in this data
			}
			if m, ok := hit.Logic.(*Mob); ok {
				m.Still = true
			}
			arrow := b.alight(t, "arrow", geom.Vec3{X: 1, Y: 64.3, Z: z}, geom.Vec3{X: 0.9}, 2000)
			b.until("it hits "+c.name, 5, func() bool { return !alive(arrow) || arrow.Body.Pos.X > 2.5 || Fire(hit) > 0 })
			var got []int32
			for range c.want {
				got = append(got, Fire(hit))
				b.pass(1)
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("%s burns %v, want %v", c.name, got, c.want)
			}
		}
	})
}

// Measured one tick after the other, in all versions alike.
func TestBulletsInFire(t *testing.T) {
	onEveryMeadow(t, func(t *testing.T, b *lab) {
		for i, c := range []struct {
			name, block string
			fire        int16
			lasts       bool
		}{
			{"alone", "air", 0, true}, {"burning", "air", 2015, true}, {"about to burn out", "air", 1, true}, {"hurt by its fire", "air", 2000, false},
			{"in fire", "fire", 0, false}, {"in soul fire", "soul_fire", 0, false}, {"in berries", "sweet_berry_bush", 0, true},
		} {
			if b.Types.ID("minecraft:shulker_bullet") == registry.None || b.data.ID("minecraft:block", key.MC(c.block)) == registry.None {
				continue // not in this data
			}
			z := int32(i*4 - 12)
			b.blocks.Put(1, 64, z, c.block)
			b.quiet()
			e := b.alight(t, "shulker_bullet", geom.Vec3{X: 0.5, Y: 64.3, Z: float64(z) + 0.5}, geom.Vec3{X: 0.2}, c.fire)
			b.pass(3)
			equal(t, "a bullet "+c.name+" is there", alive(e), c.lasts)
			if c.lasts {
				equal(t, "its fire "+c.name, e.Logic.(*Projectile).Fire, 0)
				near(t, "its height "+c.name, e.Body.Pos.Y, 64.3)
				b.exit(e, entity.Discarded)
			} else {
				equal(t, "sounds of its end "+c.name, b.heard("minecraft:entity.shulker_bullet.hurt"), 1)
			}
		}
	})
}
