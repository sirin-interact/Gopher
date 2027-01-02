package blocks

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	south = 0 // yaw
	west  = 90
	north = 180
	east  = 270
)

func TestPlacing(t *testing.T) {
	for name, c := range map[string]struct {
		item       string
		yaw, pitch float32
		side       geom.Face
		x, y, z    float32
		want       string
	}{
		"log on the ground":       {"oak_log", south, 60, geom.Up, 0.5, 1, 0.5, "oak_log[axis=y]"},
		"log at a wall":           {"oak_log", south, 0, geom.North, 0.5, 0.5, 0, "oak_log[axis=z]"},
		"stairs":                  {"oak_stairs", east, 30, geom.Up, 0.5, 1, 0.5, "oak_stairs[facing=east,half=bottom]"},
		"stairs upside down":      {"oak_stairs", east, 0, geom.West, 0, 0.8, 0.5, "oak_stairs[facing=east,half=top]"},
		"slab at the upper half":  {"oak_slab", east, 0, geom.West, 0, 0.8, 0.5, "oak_slab[type=top]"},
		"torch":                   {"torch", south, 60, geom.Up, 0.5, 1, 0.5, "torch"},
		"torch at a wall":         {"torch", south, 0, geom.North, 0.5, 0.5, 0, "wall_torch[facing=north]"},
		"lever on the ground":     {"lever", south, 80, geom.Up, 0.5, 1, 0.5, "lever[face=floor,facing=south]"},
		"furnace faces player":    {"furnace", west, 30, geom.Up, 0.5, 1, 0.5, "furnace[facing=east]"},
		"dispenser faces up":      {"dispenser", west, 80, geom.Up, 0.5, 1, 0.5, "dispenser[facing=up]"},
		"observer looks ahead":    {"observer", north, 10, geom.Up, 0.5, 1, 0.5, "observer[facing=north]"},
		"repeater":                {"repeater", north, 60, geom.Up, 0.5, 1, 0.5, "repeater[facing=south]"},
		"hopper into a wall":      {"hopper", south, 0, geom.North, 0.5, 0.5, 0, "hopper[facing=south,enabled=true]"},
		"hopper on the ground":    {"hopper", south, 60, geom.Up, 0.5, 1, 0.5, "hopper[facing=down]"},
		"sign":                    {"oak_sign", south, 60, geom.Up, 0.5, 1, 0.5, "oak_sign[rotation=8]"},
		"sign at a wall":          {"oak_sign", south, 0, geom.North, 0.5, 0.5, 0, "oak_wall_sign[facing=north]"},
		"trapdoor below the edge": {"oak_trapdoor", south, 0, geom.North, 0.5, 0.2, 0, "oak_trapdoor[facing=north,half=bottom]"},
		"piston":                  {"piston", south, 10, geom.Up, 0.5, 1, 0.5, "piston[facing=north]"},
		"rail":                    {"rail", east, 60, geom.Up, 0.5, 1, 0.5, "rail[shape=east_west]"},
		"anvil":                   {"anvil", south, 60, geom.Up, 0.5, 1, 0.5, "anvil[facing=west]"},
	} {
		t.Run(name, func(t *testing.T) {
			s := newScene(t).floor()
			p := s.player()
			p.stand(4.5, 1, 4.5, c.yaw, c.pitch)
			at := p3(3, 0, 3)
			if c.side != geom.Up {
				at = p3(3, 1, 3)
				s.put(at, "stone")
			}
			p.hold(c.item, 5)
			if !p.clickAt(at, c.side, c.x, c.y, c.z) {
				t.Fatal("nothing happened")
			}
			goal := map[geom.Face]pos{geom.Up: p3(3, 1, 3), geom.North: p3(3, 1, 2), geom.West: p3(2, 1, 3)}[c.side]
			s.expect(goal, c.want)
			if p.holds() != "4 "+c.item {
				t.Errorf("the hand holds %s", p.holds())
			}
			if n := len(p.seen); n != 2 {
				t.Errorf("%d corrections were sent, want 2", n)
			}
		})
	}
}

func TestPlacingIsRefused(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	p.stand(3.5, 1, 3.5, 0, 60)
	p.hold("stone", 1)
	if p.click(p3(3, 0, 3), geom.Up); s.name(p3(3, 1, 3)) != "air" {
		t.Error("a player builds into itself")
	}
	p.seen = nil
	if p.click(p3(30, 0, 3), geom.Up); s.name(p3(30, 1, 3)) != "air" {
		t.Error("a player builds out of reach")
	}
	for _, action := range []in.DigAction{in.StartDig, in.FinishDig} {
		s.b.Dig(p, &in.Dig{Action: action, Pos: p3(30, 0, 3), Face: geom.Up})
	}
	if len(p.seen) > 0 {
		t.Errorf("a client that may not have the chunk hears of its blocks: %+v", p.seen)
	}
	if s.b.UseOn(p, &in.UseOn{Pos: p3(4, 0, 3), Face: geom.Up, Cursor: [3]float32{0.5, float32(math.NaN()), 0.5}}) {
		t.Error("a cursor that is no number works")
	}
	if s.b.UseOn(p, &in.UseOn{Pos: p3(4, 0, 3), Face: 9, Cursor: [3]float32{0.5, 0.5, 0.5}}) {
		t.Error("a seventh side works")
	}
	p.hold("wheat_seeds", 1)
	if p.click(p3(4, 0, 3), geom.Up); s.name(p3(4, 1, 3)) != "air" {
		t.Error("wheat grows on stone")
	}
	if p.holds() != "1 wheat_seeds" {
		t.Errorf("the hand holds %q", p.holds())
	}
}

func TestSlabsMerge(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	p.stand(5.5, 1, 5.5, 0, 60)
	p.hold("oak_slab", 3)
	p.click(p3(4, 0, 4), geom.Up)
	s.expect(p3(4, 1, 4), "oak_slab[type=bottom]")
	p.clickAt(p3(4, 1, 4), geom.Up, 0.5, 0.5, 0.5)
	s.expect(p3(4, 1, 4), "oak_slab[type=double]")
	p.click(p3(4, 1, 4), geom.Up)
	s.expect(p3(4, 2, 4), "oak_slab[type=bottom]")
}

func TestDoorAndBedHaveTwoHalves(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	p.stand(0.5, 1, -2.5, south, 60)
	p.hold("oak_door", 1)
	p.clickAt(p3(0, 0, 0), geom.Up, 0.2, 1, 0.5)
	s.expect(p3(0, 1, 0), "oak_door[half=lower,facing=south,hinge=right]")
	s.expect(p3(0, 2, 0), "oak_door[half=upper,facing=south,hinge=right]")
	p.click(p3(0, 1, 0), geom.North)
	s.expect(p3(0, 2, 0), "oak_door[open=true]")
	p.hold("white_bed", 1)
	p.click(p3(3, 0, 0), geom.Up)
	s.expect(p3(3, 1, 0), "white_bed[part=foot,facing=south]")
	s.expect(p3(3, 1, 1), "white_bed[part=head,facing=south]")
	p.hold("apple", 1)
	p.click(p3(3, 1, 0), geom.Up)
	if len(p.slept) != 1 || p.slept[0] != p3(3, 1, 1) {
		t.Errorf("the player sleeps at %v", p.slept)
	}
	p.creative = true
	s.b.breakBy(p, p3(3, 1, 0))
	s.expect(p3(3, 1, 1), "air")
	s.b.breakBy(p, p3(0, 2, 0))
	s.expect(p3(0, 1, 0), "air")
	if len(s.crowd.dropped) != 0 {
		t.Errorf("a creative player drops %v", s.crowd.dropped)
	}
}

func TestConnections(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 0)
	s.put(at, "oak_fence")
	s.put(p3(1, 1, 0), "oak_fence")
	s.put(p3(-1, 1, 0), "nether_brick_fence")
	s.put(p3(0, 1, 1), "stone")
	s.put(p3(0, 1, -1), "oak_leaves")
	s.expect(at, "oak_fence[east=true,west=false,south=true,north=false]")
	s.put(p3(-1, 1, 0), "oak_fence_gate[facing=north]")
	s.expect(at, "oak_fence[west=true]")

	at = p3(5, 1, 5)
	s.put(at, "cobblestone_wall")
	s.expect(at, "cobblestone_wall[up=true,east=none]")
	s.put(p3(4, 1, 5), "cobblestone_wall")
	s.put(p3(6, 1, 5), "cobblestone_wall")
	s.expect(at, "cobblestone_wall[up=false,east=low,west=low]")
	s.put(p3(5, 2, 5), "stone")
	s.expect(at, "cobblestone_wall[up=false,east=tall,west=tall]")
	s.put(p3(5, 2, 5), "torch")
	s.expect(at, "cobblestone_wall[up=true,east=low,west=low]")
	s.put(p3(5, 1, 6), "cobblestone_wall")
	s.expect(at, "cobblestone_wall[up=true,south=low]")
}

func TestStairsTurnCorners(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 0)
	s.put(at, "oak_stairs[facing=north]")
	s.put(p3(0, 1, -1), "oak_stairs[facing=west]")
	s.expect(at, "oak_stairs[shape=outer_left]")
	s.put(p3(0, 1, -1), "oak_stairs[facing=east]")
	s.expect(at, "oak_stairs[shape=outer_right]")
	s.put(p3(0, 1, -1), "air")
	s.put(p3(0, 1, 1), "oak_stairs[facing=west]")
	s.expect(at, "oak_stairs[shape=inner_left]")
	s.put(p3(0, 1, 1), "oak_stairs[facing=west,half=top]")
	s.expect(at, "oak_stairs[shape=straight]")
}

func TestBuckets(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	p.stand(0.5, 1, 0.5, south, 45)
	p.hold("water_bucket", 1)
	if !s.b.Use(p, false) || p.holds() != "1 bucket" {
		t.Fatalf("the hand holds %q", p.holds())
	}
	s.expect(p3(0, 1, 2), "water[level=0]")
	if !s.b.Use(p, false) || p.holds() != "1 water_bucket" {
		t.Fatalf("the hand holds %q", p.holds())
	}
	s.expect(p3(0, 1, 2), "air")
	s.put(p3(0, 1, 1), "oak_slab[type=bottom]")
	p.stand(0.5, 1, -1.5, south, 28)
	s.b.Use(p, false)
	s.expect(p3(0, 1, 1), "oak_slab[waterlogged=true]")
	hot := sceneOf(t, s.data, "minecraft:the_nether").floor()
	q := hot.player()
	q.stand(0.5, 1, 0.5, south, 45)
	q.hold("water_bucket", 1)
	if !hot.b.Use(q, false) || q.holds() != "1 bucket" {
		t.Errorf("the hand holds %q", q.holds())
	}
	hot.expect(p3(0, 1, 2), "air")
}

// Measured: the game of a player plays the sounds of its buckets and bottles itself.
func TestWhoUsesABucketHearsItOnce(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		if s.b.sounds.BucketEmpty == registry.None {
			t.Skip("no sounds")
		}
		p := s.player()
		p.stand(0.5, 1, 0.5, south, 45)
		use := func(what string, sound registry.ID) {
			p.hold(what, 1)
			*s.news = news{}
			if s.b.Use(p, false); !slices.Equal(s.news.sounds, []registry.ID{sound}) || !slices.Equal(s.news.except, []entity.ID{p.body.ID}) {
				t.Errorf("%s sounds like %v to all but %v", what, s.news.sounds, s.news.except)
			}
		}
		use("water_bucket", s.b.sounds.BucketEmpty)
		use("glass_bottle", s.b.sounds.BottleFill)
		use("bucket", s.b.sounds.BucketFill)
		use("lava_bucket", s.b.sounds.BucketEmptyLava)
		use("bucket", s.b.sounds.BucketFillLava)
		*s.news = news{}
		if s.l.pourInto(p3(0, 1, 1), s.b.known.water, 0, nil, nil); !slices.Equal(s.news.except, []entity.ID{0}) {
			t.Errorf("all but %v hear a dispenser", s.news.except)
		}
	})
}

// Measured with dispensers in front of every block, and by hand: a bucket washes away what is not solid, unless water can stand in it. What one
// clicks at stays there, and the fluid goes in front of it.
func TestBucketsWashAway(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		s.fill(p3(-1, 1, 1), p3(1, 1, 3), "stone")
		at := p3(0, 1, 2)
		for _, c := range []struct {
			fluid, before, after string
			pours                bool
		}{
			{"water", "poppy", "water[level=0]", true}, {"water", "lever", "water[level=0]", true}, {"water", "nether_portal", "water[level=0]", true},
			{"water", "short_grass", "water[level=0]", true}, {"lava", "redstone_wire", "lava[level=0]", true}, {"lava", "short_grass", "lava[level=0]", true},
			{"lava", "ladder[waterlogged=true]", "lava[level=0]", true}, {"lava", "rail", "lava[level=0]", true}, {"lava", "kelp", "lava[level=0]", true},
			{"water", "rail", "rail[waterlogged=true]", true}, {"water", "oak_slab[type=bottom,waterlogged=true]", "oak_slab[waterlogged=true]", true},
			{"water", "kelp", "kelp", true}, {"water", "seagrass", "seagrass", true},
			{"lava", "oak_slab[type=bottom,waterlogged=true]", "oak_slab[waterlogged=true]", false}, {"water", "oak_slab[type=double]", "oak_slab[waterlogged=false]", false},
			{"water", "barrier", "barrier[waterlogged=false]", false}, {"lava", "barrier", "barrier[waterlogged=false]", false}, {"lava", "end_portal", "end_portal", false},
			{"water", "end_portal", "end_portal", false}, {"water", "cobweb", "cobweb", false}, {"lava", "stone_pressure_plate", "stone_pressure_plate", false},
		} {
			if name, _, _ := strings.Cut(c.before, "["); d.ID("minecraft:block", key.MC(name)) == registry.None {
				continue
			}
			s.raw(at, c.before)
			if !s.b.table.Any(s.l.get(at), registry.Solid) && strings.Contains(" cobweb stone_pressure_plate ", " "+c.before+" ") {
				continue // the made up version knows it otherwise
			}
			if got := s.l.pourInto(at, s.state(c.fluid), 0, nil, nil); got != c.pours {
				t.Errorf("%s pours into %s: %v", c.fluid, c.before, got)
			}
			s.expect(at, c.after)
			s.raw(at, "air")
		}
		s.fill(p3(-1, 1, 1), p3(1, 1, 3), "air")
		p := s.player()
		for _, c := range []struct {
			before, in, after string
			creative          bool
		}{
			{"barrier", "barrier[waterlogged=false]", "water[level=0]", false}, {"barrier", "barrier[waterlogged=true]", "air", true},
			{"seagrass", "seagrass", "water[level=0]", false}, {"snow[layers=3]", "snow[layers=3]", "water[level=0]", false}, {"stone", "stone", "water[level=0]", false},
		} {
			if name, _, _ := strings.Cut(c.before, "["); d.ID("minecraft:block", key.MC(name)) == registry.None {
				continue
			}
			s.fill(p3(-1, 1, 1), p3(1, 1, 3), "air")
			s.raw(p3(0, 1, 2), c.before)
			p.stand(0.5, 1, 0.5, south, 40)
			p.hold("water_bucket", 1)
			p.creative = c.creative
			hit, side, _ := s.l.aim(p, false)
			if s.b.Use(p, false); hit != p3(0, 1, 2) {
				t.Errorf("the player looks at %v", hit)
			}
			s.expect(hit, c.in)
			s.expect(block.Next(hit, side), c.after)
		}
	})
}

func TestCauldron(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	at := p3(0, 1, 2)
	s.put(at, "cauldron")
	p.hold("potion", 1)
	for level := 1; level <= 3; level++ {
		p.hold("potion", 1)
		p.click(at, geom.North)
		if p.holds() != "1 glass_bottle" {
			t.Fatalf("the hand holds %q", p.holds())
		}
	}
	s.expect(at, "water_cauldron[level=3]")
	p.hold("bucket", 2)
	p.click(at, geom.North)
	s.expect(at, "cauldron")
	if p.holds() != "1 bucket" || len(p.given) != 1 {
		t.Errorf("the hand holds %q, %d stacks were given", p.holds(), len(p.given))
	}
}

// Measured: one who burns loses the flames in a cauldron, which loses a level. Powder snow melts.
func TestCauldronsPutOutFires(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		at := p3(0, 1, 2)
		cow := s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1.25, Z: 2.5})
		for before, after := range map[string]string{
			"powder_snow_cauldron[level=3]": "water_cauldron[level=2]", "powder_snow_cauldron[level=2]": "water_cauldron[level=1]", "powder_snow_cauldron[level=1]": "cauldron",
			"water_cauldron[level=3]": "water_cauldron[level=2]", "water_cauldron[level=1]": "cauldron",
		} {
			s.put(at, before)
			s.b.Inside(s.l.Level, cow)
			s.expect(at, before) // it does not burn
			s.crowd.burning = true
			s.b.Inside(s.l.Level, cow)
			if s.expect(at, after); s.crowd.burning {
				t.Errorf("it burns on in %s", before)
			}
		}
	})
}

func TestDiggingSpeed(t *testing.T) {
	s := newScene(t)
	p := s.player()
	ticks := func(text string) int { return int(math.Ceil(1/float64(s.b.Speed(p, s.state(text))) - 0.01)) }
	check := func(what, text string, want int) {
		t.Helper()
		if got := ticks(text); got != want {
			t.Errorf("%s takes %d ticks for %s, want %d", what, got, text, want)
		}
	}
	// Times from the table of breaking speeds that players use.
	check("a hand", "dirt", 15)
	check("a hand", "stone", 150)
	check("a hand", "obsidian", 5000)
	check("a hand", "oak_planks", 60)
	p.hold("diamond_pickaxe", 1)
	check("a diamond pickaxe", "stone", 6)
	check("a diamond pickaxe", "obsidian", 188)
	p.digging.Efficiency, p.digging.Haste = 26, 2
	if v := s.b.Speed(p, s.state("stone")); v < 1 {
		t.Errorf("efficiency 5 with haste 2 breaks stone at %v, want at once", v)
	}
	p.digging = Digging{Speed: 1, Submerged: 0.2, UnderWater: true}
	check("a diamond pickaxe while swimming", "stone", 141)
	p.digging = Digging{Speed: 1, Fatigue: 1, OnGround: true}
	check("a diamond pickaxe with mining fatigue", "stone", 19)
	if s.b.Speed(p, s.state("bedrock")) != 0 {
		t.Error("bedrock breaks")
	}
}

func TestDigging(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	at := p3(0, 1, 2)
	s.put(at, "stone")
	p.hold("diamond_pickaxe", 1)
	dig := func(a in.DigAction) { s.b.Dig(p, &in.Dig{Action: a, Pos: at, Face: geom.North}) }
	dig(in.StartDig)
	s.run(1)
	dig(in.FinishDig)
	s.expect(at, "stone")
	// The client was too fast: the server goes on until the block is really broken.
	s.run(4)
	s.expect(at, "air")
	if s.crowd.dropped["stone"] != 1 {
		t.Errorf("dropped %v", s.crowd.dropped)
	}
	if n := len(s.news.cracks); n < 4 || s.news.cracks[n-1] != -1 {
		t.Errorf("cracks %v", s.news.cracks)
	}
	s.put(at, "stone")
	dig(in.StartDig)
	s.run(3)
	dig(in.AbortDig)
	s.run(20)
	s.expect(at, "stone")
	p.hands[0] = item.Stack{}
	dig(in.StartDig)
	s.run(149)
	dig(in.FinishDig)
	s.expect(at, "air")
	if s.crowd.dropped["stone"] != 1 {
		t.Error("stone drops without a pickaxe")
	}
	if len(s.b.diggers) != 0 {
		t.Errorf("%d diggers are left", len(s.b.diggers))
	}
}

func TestExperienceFromOre(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	p.hold("diamond_pickaxe", 1)
	for range 50 {
		s.put(p3(0, 1, 2), "redstone_ore")
		before := s.crowd.points
		s.b.breakBy(p, p3(0, 1, 2))
		if got := s.crowd.points - before; got < 1 || got > 5 {
			t.Fatalf("%d points", got)
		}
	}
}

// Measured: what lives in a block comes out where its drops would, and the rule for these counts for it.
func TestSilverfishFollowTheRuleForDrops(t *testing.T) {
	whereKnown(t, "minecraft:infested_stone", func(t *testing.T, s *scene) {
		at, p := p3(0, 1, 2), s.player()
		ways := map[string]func(){
			"a player digs it": func() {
				s.b.Dig(p, &in.Dig{Action: in.StartDig, Pos: at, Face: geom.North})
				s.run(200)
				s.b.Dig(p, &in.Dig{Action: in.FinishDig, Pos: at, Face: geom.North})
			},
			"a command breaks it": func() { s.b.Break(s.l.Level, at) },
			"an explosion does it": func() {
				s.b.Explode(s.l.Level, Explosion{At: block.Middle(block.Next(at, geom.Up)), Power: 4})
			},
		}
		for name, way := range ways {
			for _, drops := range []int32{0, 1} {
				s.rules["minecraft:block_drops"] = drops
				s.put(at, "infested_stone")
				s.crowd.hatched = nil
				way()
				if n := int32(len(s.crowd.hatched)); n != drops || !s.l.air(at) {
					t.Errorf("%s with the rule at %d: %d come out", name, drops, n)
				}
			}
		}
	})
}

// refusing forbids what a test names.
type refusing struct {
	Quiet
	breaking, placing, using bool
	asked                    int
	change                   func(Place)
	placed                   func(Place) // changes what is being placed
	drops                    *bool       // of what is broken, nil for the usual
}

func (r *refusing) Breaking(_ Player, b *Break) bool {
	r.asked++
	if r.change != nil {
		r.change(b.Place)
	}
	if r.drops != nil {
		b.Drops = *r.drops
	}
	return !r.breaking
}
func (r *refusing) Placing(_ Player, at Place, _ registry.State, _ []Change, _ geom.BlockPos, _ bool) bool {
	if r.placed != nil {
		r.placed(at)
	}
	return !r.placing
}
func (r *refusing) Using(Player, Place, *Click) (bool, bool) { return !r.using, true }

func TestListenerForbids(t *testing.T) {
	r := &refusing{breaking: true, placing: true, using: true}
	s := newScene(t, func(e *Env) { e.Listener = r }).floor()
	p := s.player()
	at := p3(0, 1, 2)
	s.put(at, "lever[face=floor]")
	p.click(at, geom.Up)
	s.expect(at, "lever[powered=false]")
	p.hold("stone", 1)
	p.click(p3(1, 0, 2), geom.Up)
	s.expect(p3(1, 1, 2), "air")
	if p.holds() != "1 stone" {
		t.Errorf("the hand holds %q", p.holds())
	}
	if s.b.breakBy(p, at) {
		t.Error("the lever broke")
	}
	s.expect(at, "lever")
	r.breaking = false
	r.change = func(b Place) { s.l.set(b.Pos, s.state("obsidian"), notify) }
	s.b.breakBy(p, at)
	s.expect(at, "obsidian")
}

// TestChangedPlacingsCost: plugins make burning TNT out of a block that is placed, or turn it. The item is used up all the same.
func TestChangedPlacingsCost(t *testing.T) {
	r := &refusing{}
	s := newScene(t, func(e *Env) { e.Listener = r }).floor()
	p := s.player()
	for i, now := range []string{"air", "oak_planks", "stone"} {
		r.placed = func(at Place) { s.l.set(at.Pos, s.state(now), notify) }
		p.hold("stone", 3)
		p.click(p3(int32(i), 0, 2), geom.Up)
		s.expect(p3(int32(i), 1, 2), now)
		if p.holds() != "2 stone" {
			t.Errorf("after a change to %s the hand holds %q", now, p.holds())
		}
	}
	r.placing = true
	p.hold("stone", 3)
	p.click(p3(4, 0, 2), geom.Up)
	if p.holds() != "3 stone" {
		t.Errorf("a refused block costs something: %q", p.holds())
	}
}

// TestPlacedIsWhatWasPaid: a plugin exchanges the box in the hand for an empty one. The full one must not be there twice.
func TestPlacedIsWhatWasPaid(t *testing.T) {
	r := &refusing{}
	s := newScene(t, func(e *Env) { e.Listener = r }).floor()
	p := s.player()
	p.hold("stone", 1)
	r.placed = func(Place) { p.hands[0] = item.Stack{} }
	p.click(p3(0, 0, 2), geom.Up)
	s.expect(p3(0, 1, 2), "air")
	r.placed = func(Place) { p.hold("oak_planks", 5) }
	p.hold("stone", 1)
	p.click(p3(1, 0, 2), geom.Up)
	s.expect(p3(1, 1, 2), "air")
	if p.holds() != "5 oak_planks" {
		t.Errorf("the hand holds %q", p.holds())
	}
}

// TestNothingFallsOutWhenAPluginSaysSo: it has put what was in the chest into the inventory of the player.
func TestNothingFallsOutWhenAPluginSaysSo(t *testing.T) {
	r := &refusing{}
	s := newScene(t, func(e *Env) { e.Listener = r }).floor()
	p := s.player()
	at := p3(0, 1, 2)
	for _, drops := range []bool{true, false} {
		r.drops = &drops
		s.put(at, "chest")
		s.l.peek(at).Inventory.Set(3, item.Stack{Item: s.data.ID("minecraft:item", "minecraft:stone"), Count: 7})
		before := s.crowd.dropped["stone"]
		if !s.b.breakBy(p, at) {
			t.Fatal("the chest stays")
		}
		if n := s.crowd.dropped["stone"] - before; (n > 0) != drops {
			t.Errorf("drops %t: %d stones fall out", drops, n)
		}
	}
	p.creative, r.drops = true, nil
	s.put(at, "chest")
	s.l.peek(at).Inventory.Set(3, item.Stack{Item: s.data.ID("minecraft:item", "minecraft:stone"), Count: 7})
	before := s.crowd.dropped["stone"]
	if s.b.breakBy(p, at); s.crowd.dropped["stone"] == before {
		t.Error("in creative mode nothing falls out of a chest")
	}
	none := false
	r.drops = &none
	s.put(at, "chest")
	s.l.peek(at).Inventory.Set(3, item.Stack{Item: s.data.ID("minecraft:item", "minecraft:stone"), Count: 7})
	before = s.crowd.dropped["stone"]
	if s.b.breakBy(p, at); s.crowd.dropped["stone"] != before {
		t.Error("in creative mode something falls out of a chest although a plugin has forbidden it")
	}
}

// Only what the item in the hand did counts as its use.
func TestWhatReacts(t *testing.T) {
	r := &refusing{}
	s := newScene(t, func(e *Env) { e.Listener = r }).floor()
	p := s.player()
	at := p3(0, 1, 2)
	for _, c := range []struct {
		block, item, now string
		want             Reaction
	}{
		{"copper_door[half=lower]", "iron_axe", "copper_door[open=true]", ByBlock},
		{"exposed_copper_door[half=lower]", "iron_axe", "exposed_copper_door[open=true]", ByBlock},
		{"exposed_copper", "iron_axe", "copper_block", ByItem},
		{"copper_block", "iron_axe", "copper_block", Passed},
		{"chest", "stone", "chest", ByBlock},
		{"lever", "", "lever[powered=true]", ByBlock},
		{"stone", "", "stone", Passed},
		{"stone", "stone", "stone", ByItem},
		{"respawn_anchor[charges=3]", "glowstone", "respawn_anchor[charges=4]", ByItem},
		{"respawn_anchor[charges=4]", "glowstone", "air", ByBlock},
	} {
		s.fill(p3(-1, 1, 1), p3(1, 4, 3), "air")
		s.raw(at, c.block)
		p.hands[0] = item.Stack{}
		if c.item != "" {
			p.hold(c.item, 1)
		}
		if got := s.b.ClickOn(p, &in.UseOn{Pos: at, Face: geom.Up, Cursor: [3]float32{0.5, 0.5, 0.5}}); got != c.want {
			t.Errorf("%s with %q: %d, want %d", c.block, c.item, got, c.want)
		}
		s.expect(at, c.now)
	}
	r.placing = true
	s.raw(at, "stone")
	if p.hold("stone", 1); s.b.ClickOn(p, &in.UseOn{Pos: at, Face: geom.North, Cursor: [3]float32{0.5, 0.5, 0.5}}) != Denied {
		t.Error("a listener refused, and somebody else may try")
	}
}

// Blocks that hold things take an item from the hand, or react to it as they do to an empty one.
func TestWhatCabinetsReactTo(t *testing.T) {
	at := p3(0, 1, 0)
	for _, c := range []struct {
		block, first, then string
		want               Reaction
	}{
		{"decorated_pot", "", "apple", ByItem},
		{"decorated_pot", "apple", "apple", ByItem},
		{"decorated_pot", "apple", "book", ByBlock},
		{"decorated_pot", "apple", "", ByBlock},
		{"chiseled_bookshelf", "", "book", ByItem},
		{"chiseled_bookshelf", "", "apple", Passed},
		{"chiseled_bookshelf", "book", "book", ByBlock},
		{"chiseled_bookshelf", "book", "apple", ByBlock},
		{"chiseled_bookshelf", "book", "", ByBlock},
		{"oak_shelf", "", "apple", ByItem},
		{"oak_shelf", "apple", "", ByBlock},
	} {
		whereKnown(t, key.MC(c.block), func(t *testing.T, s *scene) {
			s.put(at, c.block+"[facing=north]")
			p := s.player()
			p.stand(0.5, 1, -1.5, 0, 0)
			click := func(with string) Reaction {
				p.hands[0] = item.Stack{}
				if with != "" {
					p.hold(with, 2)
				}
				return s.b.ClickOn(p, &in.UseOn{Pos: at, Face: geom.North, Cursor: [3]float32{0.9, 0.9, 0}})
			}
			if c.first != "" {
				click(c.first)
			}
			if got := click(c.then); got != c.want {
				t.Errorf("%s after %q with %q: %d, want %d", c.block, c.first, c.then, got, c.want)
			}
		})
	}
}

// Whatever somebody holds, a click on any block has to be survived.
func TestEverythingIsClickedWithAnything(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		p := s.player()
		p.stand(0.5, 1, 0.5, south, 45)
		kinds := map[string]item.Stack{"": {}}
		for i := range d.Items {
			it := &d.Items[i]
			kind := it.Transformer
			switch {
			case it.Block > 0:
				kind += d.Blocks[it.Block].Class
			case i < len(d.Dispense):
				kind += strings.Join(d.Dispense[i].Kinds, " ")
			}
			kinds[kind] = item.Stack{Item: registry.ID(i), Count: 2}
		}
		at := p3(0, 1, 2)
		for i := range d.Blocks {
			for _, held := range kinds {
				s.fill(p3(-1, 1, 1), p3(1, 4, 3), "air")
				s.l.set(at, d.Blocks[i].Default, notify)
				p.hands[0] = held
				p.creative = i%2 == 0
				p.click(at, geom.Face(i%6))
				p.hands[0] = held
				s.b.Use(p, false)
			}
		}
	})
}

func TestDiggingNeedsThePlayerThere(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	at := p3(0, 0, 2)
	dig := func(a in.DigAction) { s.b.Dig(p, &in.Dig{Action: a, Pos: at, Face: geom.Up}) }
	dig(in.StartDig)
	s.run(200)
	p.stand(20, 1, 20, 0, 0)
	dig(in.FinishDig)
	s.expect(at, "stone")
	// Somebody who left the dimension digs nothing there, and nothing at the same place of the new one.
	p.stand(0.5, 1, 0.5, 0, 0)
	dig(in.StartDig)
	dig(in.FinishDig)
	other := &tick.Level{Index: 1, Dim: s.l.Dim, Blocks: s.l.world, Ents: s.crowd.store}
	s.b.AddLevel(other, s.l.world)
	p.level = other
	s.run(200)
	s.expect(at, "stone")
	if len(s.b.diggers) != 0 {
		t.Error("somebody still digs")
	}
}

// The server counts the ticks like the client does, the first one included.
func TestDiggingCannotBeRushed(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	p.hold("diamond_pickaxe", 1)
	at := p3(0, 0, 2)
	share := s.b.Speed(p, s.l.get(at))
	early := int(0.7/share) - 1 // ticks after the first one that are not enough
	for _, wait := range []int{early, early + 1} {
		s.raw(at, "stone")
		s.b.Dig(p, &in.Dig{Action: in.StartDig, Pos: at, Face: geom.Up})
		s.run(wait)
		s.b.Dig(p, &in.Dig{Action: in.FinishDig, Pos: at, Face: geom.Up})
		if broken := s.name(at) == "air"; broken != (wait > early) {
			t.Errorf("after %d ticks the block is broken: %t", wait, broken)
		}
	}
	p.digging.Speed = 0
	if v := s.b.Speed(p, s.state("torch")); v != 0 {
		t.Errorf("a player who cannot dig breaks a torch at %v", v)
	}
}

func TestSpectatorsOnlyLook(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	p.spectator = true
	at := p3(0, 1, 2)
	for _, text := range []string{"comparator", "white_bed[part=head]", "oak_sign", "bell", "daylight_detector", "lever", "chest"} {
		s.raw(at, "air")
		s.put(at, text)
		before := s.l.get(at)
		p.click(at, geom.Up)
		if s.l.get(at) != before {
			t.Errorf("a spectator turned %s into %s", text, s.text(at))
		}
	}
	if len(p.windows) != 1 || p.windows[0].Kind != Container || len(p.slept) != 0 {
		t.Errorf("windows %+v, slept at %v", p.windows, p.slept)
	}
	unmade := nbt.NewCompound().Put("LootTable", "minecraft:chests/simple_dungeon")
	refused := func(what string, at pos, want ...string) {
		t.Helper()
		windows, said := p.looks(at)
		if windows != 0 || !slices.Equal(said, want) {
			t.Errorf("%s: %d windows, says %q", what, windows, said)
		}
	}
	const notYet = "container.spectatorCantOpen red true"
	for _, text := range []string{"chest", "barrel", "shulker_box", "dispenser", "dropper"} {
		s.raw(at, "air")
		s.put(at, text)
		s.b.SetEntityData(s.l.Level, at, unmade)
		if refused(text, at, notYet); s.l.peek(at).table == "" {
			t.Errorf("a spectator rolls the loot of a %s", text)
		}
	}
	other := p3(1, 1, 2)
	s.raw(at, "air")
	s.put(at, "chest[type=right,facing=south]")
	s.put(other, "chest[type=left,facing=south]")
	s.b.SetEntityData(s.l.Level, other, unmade)
	refused("the full half of a double chest", at, notYet)
	refused("the other half", other, notYet)
	s.put(block.Next(at, geom.Up), "stone")
	refused("a chest that cannot open", at)
}

// looks clicks a block and returns how many windows open and what the player reads.
func (b *builder) looks(at pos) (windows int, said []string) {
	b.windows, b.seen = nil, nil
	b.click(at, geom.Up)
	for _, m := range b.seen {
		if m, ok := m.(*out.SystemChat); ok {
			c := m.Text.Value.(*nbt.Compound)
			name, _ := c.String("translate")
			color, _ := c.String("color")
			said = append(said, fmt.Sprint(name, " ", color, " ", m.ActionBar))
		}
	}
	return len(b.windows), said
}

func TestSpectatorsClickPortals(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		p := s.player()
		p.spectator = true
		at, want := p3(0, 1, 2), 0
		if d.Version.Protocol >= spectatorsTravel {
			want = 1
		}
		for _, name := range []string{"nether_portal", "end_portal", "end_gateway"} {
			if d.ID("minecraft:block", key.MC(name)) == registry.None {
				continue
			}
			s.raw(at, name)
			s.crowd.portals, s.news.events = 0, nil
			if p.click(at, geom.Up); s.crowd.portals != want {
				t.Errorf("a click on %s takes a spectator along %d times, want %d", name, s.crowd.portals, want)
			}
			if s.b.GatewayRests(s.l.Level, at) || len(s.news.events) != 0 {
				t.Errorf("%s rests after a click", name)
			}
		}
		p.spectator, s.crowd.portals = false, 0
		if p.click(at, geom.Up); s.crowd.portals != 0 {
			t.Error("a click takes others along, too")
		}
	})
}

func TestCreativeBucketsAreGivenOnce(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	p.creative = true
	p.stand(0.5, 1, 0.5, south, 50)
	for range 3 {
		s.put(p3(0, 1, 1), "water")
		p.hold("bucket", 1)
		s.b.Use(p, false)
		s.expect(p3(0, 1, 1), "air")
	}
	if len(p.given) != 1 || p.holds() != "1 bucket" {
		t.Errorf("got %d buckets, holds %s", len(p.given), p.holds())
	}
	// Kelp keeps its water.
	s.put(p3(0, 1, 1), "kelp")
	s.b.Use(p, false)
	s.expect(p3(0, 1, 1), "kelp")
}

func TestLitCandlesTakeMore(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	at := p3(0, 1, 2)
	s.put(at, "candle[lit=true]")
	p.hold("candle", 2)
	p.click(at, geom.Up)
	s.expect(at, "candle[lit=true,candles=2]")
	p.hands[0] = item.Stack{}
	p.click(at, geom.Up)
	s.expect(at, "candle[lit=false,candles=2]")
}

// Where somebody looks decides only among the faces that were not clicked.
func TestClickedFaceComesFirst(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	at := p3(0, 1, 2)
	s.put(p3(0, 1, 3), "stone")
	for _, c := range []struct {
		item       string
		click      pos
		side       geom.Face
		yaw, pitch float32
		want       string
	}{
		{"torch", p3(0, 0, 2), geom.Up, south, 0, "torch"},
		{"torch", p3(0, 1, 3), geom.North, south, 80, "wall_torch[facing=north]"},
		{"torch", p3(0, 1, 3), geom.North, west, 80, "wall_torch[facing=north]"},
		{"lever", p3(0, 0, 2), geom.Up, south, 0, "lever[face=floor,facing=south]"},
		{"stone_button", p3(0, 1, 3), geom.North, south, 80, "stone_button[face=wall,facing=north]"},
		{"oak_sign", p3(0, 1, 3), geom.North, south, 80, "oak_wall_sign[facing=north]"},
		{"glow_lichen", p3(0, 1, 3), geom.North, south, 80, "glow_lichen[south=true,down=false]"},
		{"piston", p3(0, 1, 3), geom.North, south, 80, "piston[facing=up]"},
	} {
		s.put(at, "air")
		p.stand(0.5, 1, 0.5, c.yaw, c.pitch)
		p.hold(c.item, 1)
		p.click(c.click, c.side)
		s.expect(at, c.want)
	}
	// In place of grass the player decides alone.
	s.put(p3(0, 0, 2), "dirt")
	s.put(at, "short_grass")
	p.stand(0.5, 1, 0.5, south, 0)
	p.hold("torch", 1)
	p.click(at, geom.Up)
	s.expect(at, "wall_torch[facing=north]")
}

func TestVinesAndKelpContinue(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	at := p3(0, 2, 2)
	p.stand(0.5, 1, 0.5, south, 0)
	s.put(p3(0, 3, 3), "stone")
	s.put(p3(0, 3, 2), "vine[south=true]")
	s.put(p3(0, 1, 2), "stone")
	p.hold("vine", 1)
	p.click(p3(0, 1, 2), geom.Up)
	s.expect(at, "vine[south=true,north=false]")
	s.put(at, "air")
	s.fill(at, p3(0, 3, 2), "water")
	s.raw(p3(0, 3, 2), "kelp")
	p.hold("kelp", 1)
	p.click(p3(0, 1, 2), geom.Up)
	s.expect(at, "kelp_plant")
}

func TestVinesAndLichenHangOnLeaves(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 3, 1), "oak_leaves[persistent=true]")
	s.put(p3(0, 3, 0), "vine[south=true]")
	s.put(p3(0, 2, 0), "vine[south=true]")
	s.put(p3(0, 3, 2), "glow_lichen[north=true]")
	s.put(p3(0, 3, 1), "oak_leaves[persistent=true,distance=1]")
	s.run(3)
	s.expect(p3(0, 3, 0), "vine[south=true]")
	s.expect(p3(0, 2, 0), "vine[south=true]")
	s.expect(p3(0, 3, 2), "glow_lichen[north=true]")
	p := s.player()
	p.stand(0.5, 1, -1.5, south, 0)
	s.put(p3(0, 1, 1), "oak_leaves[persistent=true]")
	p.hold("vine", 1)
	p.click(p3(0, 1, 1), geom.North)
	s.expect(p3(0, 1, 0), "vine[south=true]")
	s.put(p3(0, 3, 1), "air")
	s.run(3)
	s.expect(p3(0, 2, 0), "air")
	s.expect(p3(0, 3, 2), "air")
}

func TestScaffoldingGrowsAtItsEnd(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	p.stand(0.5, 1, 0.5, south, 20)
	p.hold("scaffolding", 64)
	foot := p3(0, 1, 2)
	p.click(p3(0, 0, 2), geom.Up)
	for range 3 {
		p.click(foot, geom.North)
	}
	s.expect(p3(0, 4, 2), "scaffolding[distance=0,bottom=false]")
	for range 6 {
		p.click(p3(0, 4, 2), geom.Up)
	}
	s.expect(p3(0, 4, 8), "scaffolding[distance=6,bottom=true]")
	s.expect(p3(0, 4, 9), "air")
	p.sneaking = true
	p.click(foot, geom.North)
	s.expect(p3(0, 1, 1), "scaffolding")
	if p.holds() != "53 scaffolding" {
		t.Errorf("%s left", p.holds())
	}
	s.run(5)
	s.expect(p3(0, 4, 8), "scaffolding")
	s.put(foot, "air")
	s.run(20)
	s.expect(p3(0, 4, 8), "air")
}

// Measured: the seventh ahead of its foot is placed and falls a tick later, also when the end of the arm itself is clicked. Ten in a row get no longer.
func TestScaffoldingFallsBeyondItsReach(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, sneaks := range []bool{false, true} {
			s := sceneOf(t, d, "minecraft:overworld").floor()
			p, clicked, side := s.player(), p3(0, 3, 2), geom.Up
			p.stand(0.5, 1, 0.5, south, 20)
			if p.hold("scaffolding", 64); sneaks {
				p.sneaking, clicked, side = true, p3(0, 3, 8), geom.South
				p.stand(0.5, 1, 6.5, south, 20)
			}
			s.fill(p3(0, 1, 2), p3(0, 3, 2), "scaffolding[distance=0]")
			for i := range int32(6) {
				s.raw(p3(0, 3, 3+i), fmt.Sprintf("scaffolding[distance=%d,bottom=true]", i+1))
			}
			p.click(clicked, side)
			s.expect(p3(0, 3, 9), "scaffolding[distance=7,bottom=true]")
			if p.holds() != "63 scaffolding" {
				t.Errorf("sneaks %t: %s left", sneaks, p.holds())
			}
			if s.run(2); len(s.l.bodies) != 1 {
				t.Errorf("sneaks %t: %d blocks fall", sneaks, len(s.l.bodies))
			}
			s.expect(p3(0, 3, 9), "air")
			s.run(40)
			s.expect(p3(0, 1, 9), "scaffolding[distance=0,bottom=false]")
			if !sneaks {
				s.fill(p3(0, 3, 3), p3(0, 3, 12), "scaffolding[distance=1]")
				p.click(clicked, side)
			}
			s.raw(p3(5, 3, 3), "stone")
			p.stand(5.5, 1, 1.5, south, 20)
			p.click(p3(5, 3, 3), geom.North)
			if s.expect(p3(5, 3, 2), "air"); p.holds() != "63 scaffolding" {
				t.Errorf("sneaks %t: %s left where none may be", sneaks, p.holds())
			}
		}
	})
}

// Scaffolding that knows that it is too far from its foot falls as a block. All other loose scaffolding turns into an item at once.
func TestLooseScaffoldingFalls(t *testing.T) {
	for state, falls := range map[string]bool{"scaffolding[distance=7]": true, "scaffolding[distance=7,bottom=true]": true, "scaffolding[distance=3]": false, "scaffolding[distance=0]": false} {
		s := newScene(t).floor()
		s.put(p3(0, 6, 0), state)
		s.l.schedule(p3(0, 6, 0), s.state(state), 1)
		s.run(2)
		s.expect(p3(0, 6, 0), "air")
		if f, n := len(s.l.bodies) == 1, s.crowd.dropped["scaffolding"]; f != falls || n > 0 == falls {
			t.Errorf("%s: falls %v, %d dropped", state, f, n)
		}
		if s.run(60); falls {
			s.expect(p3(0, 1, 0), "scaffolding[distance=0,bottom=false]")
		}
	}
}

// In place of grass a head stands on the ground, because there is nothing behind it to hang at.
func TestHeadInPlaceOfGrass(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" {
			return
		}
		s := sceneOf(t, d, "minecraft:overworld").floor()
		p := s.player()
		p.stand(0.5, 1, 0.5, south, 0)
		at := p3(0, 1, 2)
		s.put(p3(0, 0, 2), "dirt")
		s.put(at, "short_grass")
		p.hold("skeleton_skull", 2)
		p.click(at, geom.Up)
		s.expect(at, "skeleton_skull[rotation=0]")
		s.put(p3(0, 1, 3), "stone")
		s.put(at, "short_grass")
		p.click(at, geom.Up)
		s.expect(at, "skeleton_wall_skull[facing=north]")
	})
}

func TestPlacedInRealVersions(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct{ item, ground, want, beside string }{
			{"mangrove_propagule", "dirt", "mangrove_propagule[age=4,hanging=false]", "air"},
			{"straw_bed", "stone", "straw_bed[part=foot,facing=south]", "straw_bed[part=head]"},
			{"jigsaw", "stone", "jigsaw[orientation=up_north]", "air"},
			{"crafter", "stone", "crafter[orientation=north_up]", "air"},
		} {
			if d.ID("minecraft:item", key.MC(c.item)) == registry.None {
				continue
			}
			s := sceneOf(t, d, "minecraft:overworld").floor()
			p := s.player()
			p.stand(0.5, 1, 0.5, south, 40)
			s.put(p3(0, 0, 2), c.ground)
			p.hold(c.item, 1)
			p.click(p3(0, 0, 2), geom.Up)
			s.expect(p3(0, 1, 2), c.want)
			s.expect(p3(0, 1, 3), c.beside)
		}
	})
}

// tailor hears whether blocks fit.
type tailor struct {
	Quiet
	fits  []bool
	other bool
	more  []Change
}

func (x *tailor) Fitting(_ Player, _ Place, _, fits bool) bool {
	x.fits = append(x.fits, fits)
	return fits != x.other
}

func (x *tailor) Placing(_ Player, _ Place, _ registry.State, more []Change, _ geom.BlockPos, _ bool) bool {
	x.more = more
	return true
}

func TestListenersHearWhetherBlocksFit(t *testing.T) {
	x := &tailor{}
	s := newScene(t, func(e *Env) { e.Listener = x }).floor()
	p := s.player()
	p.stand(4.5, 1, 4.5, south, 60)
	p.hold("oak_door", 5)
	p.clickAt(p3(3, 0, 3), geom.Up, 0.5, 1, 0.5)
	s.expect(p3(3, 1, 3), "oak_door")
	if len(x.fits) != 1 || !x.fits[0] || len(x.more) != 1 || x.more[0].Pos != p3(3, 2, 3) {
		t.Errorf("a door fits %v, and with it come %v", x.fits, x.more)
	}
	x.other = true
	p.hold("torch", 5)
	s.put(p3(2, 1, 2), "oak_fence")
	p.clickAt(p3(5, 0, 3), geom.Up, 0.5, 1, 0.5)
	s.expect(p3(5, 1, 3), "air")
	p.hold("wheat_seeds", 5)
	p.clickAt(p3(5, 0, 3), geom.Up, 0.5, 1, 0.5)
	s.expect(p3(5, 1, 3), "wheat")
	if want := []bool{true, true, false}; !slices.Equal(x.fits, want) {
		t.Errorf("the blocks fit %v, not %v", x.fits, want)
	}
}

func TestOnlyBlocksWithTwoHalvesComeWithMore(t *testing.T) {
	whereKnown(t, "minecraft:dried_ghast", func(t *testing.T, s *scene) {
		x := &tailor{}
		s.b.env.Listener = x
		p := s.player()
		p.hold("dried_ghast", 1)
		p.clickAt(p3(0, 0, 2), geom.Up, 0.5, 1, 0.5)
		if s.expect(p3(0, 1, 2), "dried_ghast"); len(x.more) != 0 {
			t.Errorf("with a dried ghast come %v", x.more)
		}
	})
}

// lamplighter hears of beacons.
type lamplighter struct {
	Quiet
	on []bool
}

func (x *lamplighter) Shining(_ Place, on bool) { x.on = append(x.on, on) }

func TestListenersHearOfBeacons(t *testing.T) {
	x := &lamplighter{}
	s := newScene(t, func(e *Env) { e.Listener = x }).floor()
	s.fill(p3(2, 1, 2), p3(4, 1, 4), "iron_block")
	s.put(p3(3, 2, 3), "beacon")
	s.run(beaconEvery + 1)
	s.b.Set(s.l.Level, p3(3, 2, 3), block.Air, true)
	if !slices.Equal(x.on, []bool{true, false}) {
		t.Errorf("a beacon shines %v", x.on)
	}
}

// Which side a player looks at most follows from the yaw of the last tick and the pitch of now. What only turns takes both from now.
func TestBlocksFaceTheLookOfTheLastTick(t *testing.T) {
	const west, north, down = 90, 180, 60
	for _, c := range []struct {
		item            string
		was, yaw, pitch float32
		want            string
	}{
		{"observer", west, north, 0, "observer[facing=west]"},
		{"observer", north, north, 0, "observer[facing=north]"},
		{"observer", west, north, down, "observer[facing=down]"},
		{"observer", north, west, 0, "observer[facing=north]"},
		{"chest", west, north, 0, "chest[facing=south]"},
		{"chest", west, north, down, "chest[facing=south]"},
	} {
		s := newScene(t).floor()
		p := s.player()
		p.stand(4.5, 1, 4.5, c.yaw, c.pitch)
		p.faced = c.was
		p.hold(c.item, 5)
		p.click(p3(3, 0, 3), geom.Up)
		s.expect(p3(3, 1, 3), c.want)
	}
}
