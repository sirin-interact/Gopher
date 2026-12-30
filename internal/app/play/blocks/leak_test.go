package blocks

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// leaks notes who appears where.
type leaks struct {
	Beings
	who []key.Key
	at  []geom.Vec3
	why []string
}

func (x *leaks) Hatch(_ *tick.Level, kind key.Key, at geom.Vec3, why string) bool {
	x.who, x.at, x.why = append(x.who, kind), append(x.at, at), append(x.why, why)
	return true
}

// harder are rules with a difficulty that the test sets.
type harder struct {
	Rules
	level uint8
}

func (x *harder) Difficulty(*tick.Level) uint8 { return x.level }

// TestPiglinsComeOutOfPortals has the shares and the floors of the official server.
func TestPiglinsComeOutOfPortals(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:entity_type", "minecraft:zombified_piglin") == registry.None {
			t.Skip("the version has none")
		}
		out, hard := &leaks{}, &harder{}
		build := func(dimension key.Key, floor string) *scene {
			s := sceneOf(t, d, dimension, func(e *Env) { out.Beings, e.Beings, hard.Rules, e.Rules = e.Beings, out, e.Rules, hard })
			s.rules["minecraft:spawn_mobs"], s.rules["minecraft:spawn_monsters"] = 1, 1
			s.raw(p3(0, 0, 0), floor)
			for y := range int32(3) {
				s.raw(p3(0, 1+y, 0), "nether_portal[axis=x]")
			}
			return s
		}
		const ticks = 200000
		births := func(s *scene, difficulty uint8) int {
			hard.level = difficulty
			*out = leaks{Beings: out.Beings}
			for range ticks {
				randomPortal(s.l, p3(0, 3, 0), s.state("nether_portal[axis=x]"))
			}
			return len(out.who)
		}
		s := build("minecraft:overworld", "obsidian")
		for difficulty := range uint8(4) {
			want := ticks * float64(difficulty) / 2000
			if got := births(s, difficulty); math.Abs(float64(got)-want) > 5*math.Sqrt(want) {
				t.Errorf("difficulty %d: %d piglins, want %v", difficulty, got, want)
			}
		}
		if out.who[0] != "minecraft:zombified_piglin" || out.at[0] != (geom.Vec3{X: 0.5, Y: 1, Z: 0.5}) || out.why[0] != ByPortal {
			t.Errorf("got %s at %v because of %s", out.who[0], out.at[0], out.why[0])
		}
		for _, rule := range []key.Key{"minecraft:spawn_mobs", "minecraft:spawn_monsters"} {
			s.rules[rule] = 0
			if n := births(s, 3); n > 0 {
				t.Errorf("%d piglins without %s", n, rule)
			}
			s.rules[rule] = 1
		}
		s.l.settings.TightPortals = true
		if n := births(s, 3); n > 0 {
			t.Errorf("%d piglins although the owner wants none", n)
		}
		for floor, may := range map[string]bool{"barrier": false, "glass": false, "stone_slab": false, "air": false, "magma_block": true, "soul_sand": true} {
			if n := births(build("minecraft:overworld", floor), 3); n > 0 != may {
				t.Errorf("%d piglins on %s", n, floor)
			}
		}
		for _, dimension := range []key.Key{"minecraft:the_nether", "minecraft:the_end"} {
			if n := births(build(dimension, "obsidian"), 3); n > 0 {
				t.Errorf("%d piglins in %s", n, dimension)
			}
		}
	})
}
