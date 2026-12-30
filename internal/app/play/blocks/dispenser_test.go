package blocks

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// As recorded on the official server.
func TestDispensersSound(t *testing.T) {
	const click, fail, smoke = "SOUND_DISPENSER_DISPENSE", "SOUND_DISPENSER_FAIL", "PARTICLES_SHOOT_SMOKE"
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		at, front := p3(0, 1, 0), p3(1, 1, 0)
		_, older := d.LevelEvents["SOUND_DISPENSER_PROJECTILE_LAUNCH"]
		for _, c := range []struct {
			item, front string
			old, late   []string // what is heard and seen up to 26.3 and from 26.4 on
			left        int32
		}{
			{"", "air", []string{fail}, nil, 0},
			{"stone", "air", []string{click, smoke}, nil, 1},
			{"shears", "air", []string{fail, smoke}, nil, 2},
			{"brush", "stone", []string{fail, smoke}, nil, 2},
			{"carved_pumpkin", "air", []string{fail, smoke}, nil, 2},
			{"wither_skeleton_skull", "air", []string{fail, smoke}, nil, 2},
			{"bone_meal", "stone", []string{fail, smoke}, nil, 2},
			{"flint_and_steel", "stone", []string{fail, smoke}, nil, 2},
			{"glowstone", "respawn_anchor[charges=4]", []string{fail, smoke}, nil, 2},
			{"flint_and_steel", "air", []string{click, smoke}, []string{"item.flintandsteel.use", smoke}, 2},
			{"powder_snow_bucket", "air", []string{"item.bucket.empty_powder_snow", click, smoke}, nil, 2},
			{"cod_bucket", "air", []string{"item.bucket.empty_fish", click, smoke}, nil, 2},
			{"potion", "dirt", []string{"item.bottle.empty", click, smoke}, nil, 2},
			{"honeycomb", "copper_block", []string{"PARTICLES_WAX_ON", click, smoke}, []string{"item.honeycomb.wax_on", "PARTICLES_WAX_ON", click, smoke}, 1},
			{"arrow", "air", []string{"SOUND_DISPENSER_PROJECTILE_LAUNCH", smoke}, []string{"block.dispenser.launch", smoke}, 1},
			{"splash_potion", "air", []string{"SOUND_DISPENSER_PROJECTILE_LAUNCH", smoke}, []string{"block.dispenser.launch", smoke}, 1},
			{"fire_charge", "air", []string{"SOUND_BLAZE_FIREBALL", smoke}, []string{"entity.blaze.shoot", smoke}, 1},
			{"wind_charge", "air", []string{"SOUND_WIND_CHARGE_SHOOT", smoke}, []string{"entity.wind_charge.throw", smoke}, 1},
			{"firework_rocket", "air", []string{"SOUND_FIREWORK_SHOOT", smoke}, []string{"entity.firework_rocket.shoot", smoke}, 1},
		} {
			if d.Version.Name == "test" && !slices.Contains([]string{"", "stone", "shears", "bone_meal", "flint_and_steel"}, c.item) {
				continue
			}
			s.put(front, c.front)
			s.put(at, "air")
			s.put(at, "dispenser[facing=east]")
			if c.item != "" {
				s.stock(at, 0, c.item, 2)
			}
			*s.news = news{}
			tickDispenser(s.l, at, s.l.get(at))
			var got []string
			for _, id := range s.news.sounds {
				got = append(got, strings.TrimPrefix(string(d.Reg["minecraft:sound_event"].Key(id)), "minecraft:"))
			}
			for _, e := range s.news.happens {
				for name, about := range d.LevelEvents {
					if about == e.Code {
						got = append(got, strings.Replace(name, "_AND_SOUND_WAX", "_WAX", 1))
					}
				}
			}
			want := c.old
			_, silent := d.LevelEvents["PARTICLES_WAX_ON"]
			if older && c.item == "flint_and_steel" && s.b.entityNamed("minecraft:sulfur_cube") != registry.None {
				want = []string{click, smoke}
			}
			if c.late != nil && (!older || silent && c.item == "honeycomb") {
				want = c.late
			}
			if slices.Sort(got); !slices.Equal(got, slices.Sorted(slices.Values(want))) {
				t.Errorf("%q in front of %s: %q, want %q", c.item, c.front, got, want)
			}
			if n := s.count(at); n != c.left {
				t.Errorf("%q in front of %s: %d are left, want %d", c.item, c.front, n, c.left)
			}
		}
	})
}

// The frequencies are those that a comparator beside a sensor showed on the official server.
func TestSculkHearsDispensers(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sculkScene(t, d)
		at, front, ear := p3(0, 1, 0), p3(1, 1, 0), p3(3, 1, 0)
		s.put(ear, "sculk_sensor")
		for _, c := range []struct {
			item, front string
			want        int32
		}{
			{"flint_and_steel", "air", 13},
			{"flint_and_steel", "campfire[lit=false]", 11},
			{"flint_and_steel", "candle", 11},
			{"glowstone", "respawn_anchor", 11},
			{"honeycomb", "copper_block", 11},
			{"bucket", "powder_snow", 12},
			{"bucket", "lava", 12},
			{"powder_snow_bucket", "air", 13},
			{"lava_bucket", "air", 13},
			{"shulker_box", "air", 13},
			{"shears", "air", 0},
		} {
			s.put(front, c.front)
			s.put(at, "air")
			s.put(at, "dispenser[facing=east]")
			s.stock(at, 0, c.item, 1)
			s.run(60)
			x := s.l.dataAt(ear).(*sculk)
			x.frequency = 0
			tickDispenser(s.l, at, s.l.get(at))
			if _, older := d.LevelEvents["SOUND_DISPENSER_PROJECTILE_LAUNCH"]; older && c.item == "honeycomb" {
				c.want = 0
			}
			if s.run(5); x.frequency != c.want {
				t.Errorf("%s in front of %s has the frequency %d, want %d", c.item, c.front, x.frequency, c.want)
			}
			s.put(front, "air")
		}
	})
}

// brushing are beings that a dispenser may brush.
type brushing struct {
	Beings
	works bool
}

func (b *brushing) Dispense(_ Place, _ geom.Face, _ string, s item.Stack, _ *registry.Dispense) (item.Stack, bool) {
	return s, b.works
}

// Up to 26.3 the official server never forgets that a brush has failed.
func TestDispensersRememberFailedBrushes(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:item", "minecraft:brush") == registry.None {
			t.Skip("no brush")
		}
		beings := &brushing{}
		s := sceneOf(t, d, "minecraft:overworld", func(e *Env) { beings.Beings, e.Beings = e.Beings, beings }).floor()
		at := p3(0, 1, 0)
		_, older := d.LevelEvents["SOUND_DISPENSER_PROJECTILE_LAUNCH"]
		for i, c := range []struct{ works, clicks bool }{{true, true}, {false, false}, {true, !older}, {true, !older}} {
			s.put(at, "air")
			s.put(at, "dispenser[facing=east]")
			s.stock(at, 0, "brush", 1)
			beings.works, *s.news = c.works, news{}
			tickDispenser(s.l, at, s.l.get(at))
			want := d.LevelEvents["SOUND_DISPENSER_FAIL"]
			if c.clicks {
				want = d.LevelEvents["SOUND_DISPENSER_DISPENSE"]
			}
			if len(s.news.happens) != 2 || s.news.happens[0].Code != want {
				t.Errorf("use %d: %+v, want %d", i, s.news.happens, want)
			}
		}
	})
}
