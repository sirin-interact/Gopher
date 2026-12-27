package blocks

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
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
	if p.click(p3(30, 0, 3), geom.Up); s.name(p3(30, 1, 3)) != "air" {
		t.Error("a player builds out of reach")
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
		s.put(p3(0, 1, 2), "gold_ore")
		before := s.crowd.points
		s.b.breakBy(p, p3(0, 1, 2))
		if got := s.crowd.points - before; got < 2 || got > 4 {
			t.Fatalf("%d points", got)
		}
	}
}

// refusing forbids what a test names.
type refusing struct {
	Quiet
	breaking, placing, using bool
	asked                    int
	change                   func(Place)
}

func (r *refusing) Breaking(_ Player, b *Break) bool {
	r.asked++
	if r.change != nil {
		r.change(b.Place)
	}
	return !r.breaking
}
func (r *refusing) Placing(Player, Place, registry.State, geom.BlockPos, bool) bool {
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
