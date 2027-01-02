package entity_test

import (
	"bufio"
	"math"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func distance(a, b geom.Vec3) float64 {
	return max(math.Abs(a.X-b.X), math.Abs(a.Y-b.Y), math.Abs(a.Z-b.Z))
}

func TestReferenceSteps(t *testing.T) {
	f, err := os.Open("testdata/steps.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	d := entitytest.New()
	shapes := entity.NewShapes(d)
	var (
		blocks *entitytest.Blocks
		space  *entity.Space
		body   entity.Body
		speed  geom.Vec3
		name   string
		now    int
	)
	traits := entity.Traits{Gravity: 0.08, Drag: 0.98, Step: 0.6, Living: true}
	compared := 0
	for in := bufio.NewScanner(f); in.Scan(); {
		w := strings.Fields(in.Text())
		if len(w) == 0 || w[0] == "#" {
			continue
		}
		number := func(i int) float64 {
			v, err := strconv.ParseFloat(w[i], 64)
			if err != nil {
				t.Fatalf("%s: %v", in.Text(), err)
			}
			return v
		}
		vec := func(i int) geom.Vec3 { return geom.Vec3{X: number(i), Y: number(i + 1), Z: number(i + 2)} }
		switch w[0] {
		case "scene":
			blocks = entitytest.NewBlocks(d, 4)
			space = shapes.Space(blocks)
		case "fill":
			block := func(i int) int32 { return int32(number(i)) }
			blocks.Fill(block(1), block(2), block(3), block(4), block(5), block(6), w[7])
		case "set":
			blocks.Put(int32(number(1)), int32(number(2)), int32(number(3)), w[4])
		case "cow":
			name, now, speed = w[1], 0, vec(5)
			body = entity.Body{Pos: vec(2), Size: entity.Size{Width: 0.9, Height: 1.4}}
		case "=":
			for ; now < int(number(1)); now++ {
				body.Vel = speed
				if _, ok := space.Move(&body, &traits); !ok {
					t.Fatalf("cow %s cannot move in tick %d", name, now+1)
				}
			}
			compared++
			if distance(body.Pos, vec(2)) > 1e-6 || distance(body.Vel, vec(5)) > 1e-6 || strconv.FormatBool(body.OnGround) != w[8] {
				t.Errorf("cow %s, tick %d: at %v with %v ground %v, want %s", name, now, body.Pos, body.Vel, body.OnGround, in.Text())
			}
		}
	}
	if compared < 115 {
		t.Errorf("only %d moves compared", compared)
	}
}

// TestNothingGetsIntoBlocks moves bodies around at random and looks whether one ends up inside of something.
func TestNothingGetsIntoBlocks(t *testing.T) {
	d := entitytest.New()
	b := entitytest.NewBlocks(d, 2)
	r := rand.New(rand.NewPCG(3, 4))
	names := []string{"stone", "oak_slab", "oak_fence", "cobblestone_wall", "oak_stairs[facing=west]", "snow[layers=5]", "chest", "bamboo", "slime_block", "white_bed"}
	b.Fill(-20, 60, -20, 20, 60, 20, "stone")
	for range 1500 {
		b.Put(r.Int32N(40)-20, 61+r.Int32N(10), r.Int32N(40)-20, names[r.IntN(len(names))])
	}
	space := entity.NewShapes(d).Space(b)
	space.Beings = entity.NewIndex("a")
	space.Beings.Firm = entity.KindsOf([]registry.ID{1})
	space.Beings.Stops = func(_, o *entity.Entity) (geom.AABB, bool) { return o.Body.Box(), true }
	space.Beings.Add(&entity.Entity{ID: 1, Type: 1, Body: entity.Body{Pos: geom.Vec3{X: 0.5, Y: 64, Z: 2.5}, Size: entity.Size{Width: 1.375, Height: 0.5625}}})
	traits := entity.Traits{Gravity: 0.08, Drag: 0.98, Step: 0.6}
	started := 0
	for range 400 {
		body := entity.Body{Pos: geom.Vec3{X: r.Float64()*30 - 15, Y: 61 + r.Float64()*12, Z: r.Float64()*30 - 15}, Size: entity.Size{Width: 0.6, Height: 1.8}}
		inner := func() geom.AABB { return entity.Grow(body.Box(), -1e-6, -1e-6, -1e-6) }
		if !space.Free(inner(), entity.Stance{}) {
			continue
		}
		started++
		for tick := range 60 {
			body.Vel = geom.Vec3{X: r.Float64()*1.6 - 0.8, Y: body.Vel.Y - 0.08, Z: r.Float64()*1.6 - 0.8}
			before := body
			if _, ok := space.Move(&body, &traits); !ok {
				break
			}
			if !space.Free(inner(), entity.Stance{}) {
				t.Fatalf("tick %d: moved from %v with %v into a block at %v", tick, before.Pos, before.Vel, body.Pos)
			}
		}
	}
	if started < 100 {
		t.Fatalf("only %d bodies had room", started)
	}
}

func TestArriveSeesWhatIsAtTheEnd(t *testing.T) {
	d := entitytest.New()
	names := []string{"stone", "stone", "stone", "oak_slab", "oak_fence", "oak_stairs[facing=west]", "bamboo", "scaffolding", "powder_snow"}
	r := rand.New(rand.NewPCG(5, 6))
	counts := map[bool]int{}
	for round := range 2 {
		b := entitytest.NewBlocks(d, 2)
		b.Fill(-20, 60, -20, 20, 60, 20, "stone")
		for range 2500 {
			b.Put(r.Int32N(40)-20, 61+r.Int32N(6), r.Int32N(40)-20, names[r.IntN(3+round*6)])
		}
		space, check := entity.NewShapes(d).Space(b), entity.NewShapes(d).Space(b)
		for range 20_000 {
			body := entity.Body{Pos: geom.Vec3{X: r.Float64()*30 - 15, Y: 61 + float64(r.IntN(12))/2, Z: r.Float64()*30 - 15}, Size: entity.Size{Width: 0.6, Height: 1.8}}
			by := geom.Vec3{X: r.Float64() - 0.5, Z: r.Float64() - 0.5}
			if r.IntN(2) == 0 {
				by.Y = r.Float64() - 0.5
			}
			st := entity.Stance{Fallen: r.Float64() * 4, Sinks: r.IntN(2) == 0, Snow: r.IntN(2) == 0}
			ground := r.IntN(2) == 0
			end := entity.Grow(body.Size.At(geom.Vec3{X: body.Pos.X + by.X, Y: body.Pos.Y + by.Y, Z: body.Pos.Z + by.Z}), -1e-5, -1e-5, -1e-5)
			want, loaded := check.Slide(body.Box(), by, 0.6, ground, st)
			inside := loaded && check.Stuck(end, st)
			got, blocked, ok := space.Arrive(body.Box(), by, 0.6, ground, st, end)
			if got != want || ok != loaded || blocked != inside {
				t.Fatalf("from %v by %v: got %v %v %v, want %v %v %v", body.Pos, by, got, blocked, ok, want, inside, loaded)
			}
			counts[blocked]++
		}
	}
	if counts[true] < 1000 || counts[false] < 1000 {
		t.Errorf("%v do not say much", counts)
	}
}

func TestMoreInTheWay(t *testing.T) {
	d := entitytest.New()
	blocks := entitytest.NewBlocks(d, 2)
	blocks.Put(3, 64, 0, "stone")
	space := entity.NewShapes(d).Space(blocks)
	go3 := func() float64 {
		body := entity.Body{Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Size: entity.Size{Width: 1, Height: 1}, Vel: geom.Vec3{X: 3}}
		if _, ok := space.Move(&body, &entity.Traits{Drag: 1}); !ok {
			t.Fatal("no chunks")
		}
		return body.Pos.X
	}
	if x := go3(); math.Abs(x-2.5) > 1e-6 {
		t.Errorf("the block stops it at %v", x)
	}
	space.Spared = &geom.BlockPos{X: 3, Y: 64}
	if x := go3(); x != 3.5 {
		t.Errorf("a block that is spared stops it at %v", x)
	}
	space.Extra = []geom.AABB{{Min: geom.Vec3{X: 1.5, Y: 64.5}, Max: geom.Vec3{X: 2, Y: 65, Z: 1}}}
	if x := go3(); math.Abs(x-1) > 1e-6 {
		t.Errorf("a box in the way stops it at %v", x)
	}
}

func TestBlocksOnTheirWayAreInTheWay(t *testing.T) {
	d := entitytest.New()
	blocks := entitytest.NewBlocks(d, 2)
	p := geom.BlockPos{X: 3, Y: 64}
	blocks.Put(3, 64, 0, "moving_piston")
	space := entity.NewShapes(d).Space(blocks)
	from, to := geom.Vec3{X: 0.5, Y: 64.5, Z: 0.5}, geom.Vec3{X: 6.5, Y: 64.5, Z: 0.5}
	check := func(what string, x float64, clear, solid bool) {
		t.Helper()
		body := entity.Body{Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Size: entity.Size{Width: 1, Height: 1}, Vel: geom.Vec3{X: 6}}
		if _, ok := space.Move(&body, &entity.Traits{Drag: 1}); !ok || math.Abs(body.Pos.X-x) > 1e-6 {
			t.Errorf("%s stops it at %v, want %v", what, body.Pos.X, x)
		}
		if got := space.Clear(from, to); got != clear {
			t.Errorf("%s: a free view: %v", what, got)
		}
		if got := space.Solid(p); got != solid {
			t.Errorf("%s: solid: %v", what, got)
		}
	}
	if _, ok := space.Slide(entity.Size{Width: 1, Height: 1}.At(geom.Vec3{X: 0.5, Y: 64, Z: 0.5}), geom.Vec3{X: 6}, 0, false, entity.Stance{}); ok {
		t.Error("something gets through what nobody knows the place of")
	}
	off := -0.5
	space.Beings = entity.NewIndex("minecraft:overworld")
	space.Beings.Moving = func(dst []geom.AABB, at geom.BlockPos) []geom.AABB {
		if at != p {
			t.Errorf("asked for %v", at)
		}
		return append(dst, geom.AABB{Min: geom.Vec3{X: 3 + off, Y: 64}, Max: geom.Vec3{X: 4 + off, Y: 65, Z: 1}})
	}
	check("half of the way", 2, false, false)
	off = 0
	check("the end of the way", 2.5, false, true)
	if !space.Drives(p) || space.Drives(geom.BlockPos{X: 4, Y: 64}) {
		t.Error("nobody knows what is on its way")
	}
}

func TestMoveWaitsForChunks(t *testing.T) {
	d := entitytest.New()
	b := entitytest.NewBlocks(d, 1)
	space := entity.NewShapes(d).Space(b)
	body := entity.Body{Pos: geom.Vec3{X: 15.8, Y: 70, Z: 5}, Vel: geom.Vec3{X: 0.5, Y: -0.1}, Size: entity.Size{Width: 0.25, Height: 0.25}}
	before := body
	if _, ok := space.Move(&body, &entity.Traits{}); ok || body != before {
		t.Errorf("moved to %v, into a chunk that is not loaded", body.Pos)
	}
	if space.Free(body.Box(), entity.Stance{}) != true {
		t.Error("the place next to the unloaded chunk is not free")
	}
	body.Pos.X = 15.95
	if space.Free(body.Box(), entity.Stance{}) {
		t.Error("a box in an unloaded chunk is free")
	}
}

func TestBrokenNumbersDoNotHang(t *testing.T) {
	d := entitytest.New()
	space := entity.NewShapes(d).Space(entitytest.NewBlocks(d, 1))
	for _, v := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), 1e300, -1e300, math.MaxInt32, math.MinInt32, 1e7} {
		for _, body := range []entity.Body{
			{Pos: geom.Vec3{X: v, Y: v, Z: v}, Size: entity.Size{Width: 1, Height: 1}},
			{Pos: geom.Vec3{X: 1, Y: 70, Z: 1}, Vel: geom.Vec3{X: v, Y: v, Z: v}, Size: entity.Size{Width: 1, Height: 1}},
		} {
			space.Move(&body, &entity.Traits{Step: 0.6})
			space.Free(body.Box(), entity.Stance{})
			space.Immerse(&body, 0.5)
		}
	}
}

func TestStance(t *testing.T) {
	d := entitytest.New()
	b := entitytest.NewBlocks(d, 1)
	b.Put(1, 64, 1, "scaffolding[distance=3,bottom=false]")
	b.Put(3, 64, 3, "powder_snow")
	space := entity.NewShapes(d).Space(b)
	size := entity.Size{Width: 0.6, Height: 1.8}
	for _, c := range []struct {
		name string
		x, y float64
		st   entity.Stance
		want bool // falls
	}{
		{"on scaffolding", 1.5, 65, entity.Stance{}, false},
		{"climbing down scaffolding", 1.5, 65, entity.Stance{Sinks: true}, true},
		{"inside of scaffolding", 1.5, 64.5, entity.Stance{}, true},
		{"on powder snow", 3.5, 65, entity.Stance{}, true},
		{"on powder snow with boots", 3.5, 65, entity.Stance{Snow: true}, false},
		{"sneaking on powder snow with boots", 3.5, 65, entity.Stance{Snow: true, Sinks: true}, true},
		{"falling into powder snow", 3.5, 64.95, entity.Stance{Fallen: 3}, false},
	} {
		body := entity.Body{Pos: geom.Vec3{X: c.x, Y: c.y, Z: c.x}, Vel: geom.Vec3{Y: -0.5}, Size: size}
		space.Move(&body, &entity.Traits{Stance: c.st})
		if falls := body.Pos.Y < c.y-0.4; falls != c.want {
			t.Errorf("%s: falls %v to %v, want %v", c.name, falls, body.Pos.Y, c.want)
		}
	}
}

// TestBeingsAreInTheWay puts a boat of type 1 on the ground, and another thing of type 0 beside it.
func TestBeingsAreInTheWay(t *testing.T) {
	d := entitytest.New()
	b := entitytest.NewBlocks(d, 1)
	b.Fill(-8, 63, -8, 8, 63, 8, "stone")
	space := entity.NewShapes(d).Space(b)
	x := entity.NewIndex("a")
	x.Firm, x.Blunt = entity.KindsOf([]registry.ID{1}), entity.KindsOf([]registry.ID{1})
	x.Stops = func(by, o *entity.Entity) (geom.AABB, bool) { return o.Body.Box(), o != by }
	space.Beings = x
	boat, cow := &entity.Entity{ID: 1, Type: 1}, &entity.Entity{ID: 2}
	boat.Body = entity.Body{Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Size: entity.Size{Width: 1.375, Height: 0.5625}}
	cow.Body = entity.Body{Pos: geom.Vec3{X: 3, Y: 64, Z: 0.5}, Size: entity.Size{Width: 0.9, Height: 1.4}}
	x.Add(boat)
	x.Add(cow)
	move := func(e *entity.Entity, from, by geom.Vec3, step float32) geom.Vec3 {
		body := e.Body
		body.Pos, body.OnGround = from, true
		if _, ok := space.MoveBy(&body, by, &entity.Traits{Stance: entity.Stance{By: e}, Step: step}); !ok {
			t.Fatal("no chunk")
		}
		return body.Pos
	}
	third := &entity.Entity{ID: 3, Body: cow.Body}
	for _, c := range []struct {
		name     string
		who      *entity.Entity
		from, by geom.Vec3
		step     float32
		want     geom.Vec3
	}{
		{"falls onto the boat", third, geom.Vec3{X: 0.5, Y: 66, Z: 0.5}, geom.Vec3{Y: -3}, 0, geom.Vec3{X: 0.5, Y: 64.5625, Z: 0.5}},
		{"falls onto the cow", third, geom.Vec3{X: 3, Y: 66, Z: 0.5}, geom.Vec3{Y: -3}, 0, geom.Vec3{X: 3, Y: 64, Z: 0.5}},
		{"walks into the boat", third, geom.Vec3{X: -2, Y: 64, Z: 0.5}, geom.Vec3{X: 2}, 0, geom.Vec3{X: 0.5 - 0.6875 - 0.45, Y: 64, Z: 0.5}},
		{"steps onto the boat", third, geom.Vec3{X: -1, Y: 64, Z: 0.5}, geom.Vec3{X: 0.5}, 0.6, geom.Vec3{X: -0.5, Y: 64.5625, Z: 0.5}},
		{"is inside of the boat already", third, geom.Vec3{X: 0.5, Y: 64.2, Z: 0.5}, geom.Vec3{X: 1, Y: -0.1}, 0, geom.Vec3{X: 1.5, Y: 64.1, Z: 0.5}},
		{"stands on a boat that rocks", third, geom.Vec3{X: 0.5, Y: 64.56249, Z: 0.5}, geom.Vec3{Y: -1}, 0, geom.Vec3{X: 0.5, Y: 64.56249, Z: 0.5}},
		{"the boat moves through itself", boat, boat.Body.Pos, geom.Vec3{X: -2}, 0, geom.Vec3{X: -1.5, Y: 64, Z: 0.5}},
		{"the boat meets the cow", boat, boat.Body.Pos, geom.Vec3{X: 2}, 0, geom.Vec3{X: 3 - 0.45 - 0.6875, Y: 64, Z: 0.5}},
		{"the boat falls onto the cow", boat, geom.Vec3{X: 3, Y: 66, Z: 0.5}, geom.Vec3{Y: -3}, 0, geom.Vec3{X: 3, Y: 65.4, Z: 0.5}},
	} {
		if got := move(c.who, c.from, c.by, c.step); distance(got, c.want) > 1e-6 {
			t.Errorf("%s: gets to %v, want %v", c.name, got, c.want)
		}
	}
	size := entity.Size{Width: 0.25, Height: 0.25}
	for at, want := range map[float64]bool{0.5: true, 3: false, 6: false} {
		if got := space.Caught(size.At(geom.Vec3{X: at, Y: 64.1, Z: 0.5}), third); got != want {
			t.Errorf("something small at %g is caught: %v, want %v", at, got, want)
		}
	}
}

// TestWhatStopsAMove tells beings from blocks. A boat of type 1 moves from the middle, and a wall is at 3.
func TestWhatStopsAMove(t *testing.T) {
	d := entitytest.New()
	b := entitytest.NewBlocks(d, 1)
	b.Fill(-8, 63, -8, 8, 63, 8, "stone")
	b.Fill(3, 64, -8, 3, 66, 8, "stone")
	space := entity.NewShapes(d).Space(b)
	boat, cow := &entity.Entity{ID: 1, Type: 1}, &entity.Entity{ID: 2}
	size := entity.Size{Width: 1, Height: 1}
	for _, c := range []struct {
		name   string
		cow    geom.Vec3
		by     geom.Vec3
		x, z   bool
		beings bool
	}{
		{"a wall", geom.Vec3{X: -5}, geom.Vec3{X: 4}, true, false, false},
		{"a cow", geom.Vec3{X: 2}, geom.Vec3{X: 4}, true, false, true},
		{"a cow in the way of the other axis", geom.Vec3{Z: -2}, geom.Vec3{X: 1, Z: -4}, false, true, true},
		{"a wall with a cow behind", geom.Vec3{X: -1}, geom.Vec3{X: 4}, true, false, false},
		{"a wall with a cow at the side", geom.Vec3{X: 2, Z: 1}, geom.Vec3{X: 4}, true, false, false},
		{"a cow behind the wall", geom.Vec3{X: 4.5}, geom.Vec3{X: 4}, true, false, false},
		{"a cow below", geom.Vec3{Y: -1}, geom.Vec3{X: 1, Y: -1}, false, false, false},
	} {
		x := entity.NewIndex("a")
		x.Blunt = entity.KindsOf([]registry.ID{1})
		x.Stops = func(by, o *entity.Entity) (geom.AABB, bool) { return o.Body.Box(), o != by }
		space.Beings = x
		boat.Body = entity.Body{Pos: geom.Vec3{X: 0, Y: 66}, Size: size}
		if c.by.Y == 0 {
			boat.Body.Pos.Y = 64
		}
		cow.Body = entity.Body{Pos: geom.Vec3{X: c.cow.X, Y: boat.Body.Pos.Y + c.cow.Y, Z: c.cow.Z}, Size: size}
		x.Add(boat)
		x.Add(cow)
		body := boat.Body
		got, ok := space.MoveBy(&body, c.by, &entity.Traits{Stance: entity.Stance{By: boat}})
		if !ok || got.X != c.x || got.Z != c.z || got.Being != c.beings {
			t.Errorf("%s: %+v, %v, want %v %v %v", c.name, got, ok, c.x, c.z, c.beings)
		}
	}
}

func TestSupportPicksTheClosestBlock(t *testing.T) {
	d := entitytest.New()
	b := entitytest.NewBlocks(d, 1)
	b.Put(1, 64, 1, "stone")
	b.Put(2, 64, 1, "ice")
	space := entity.NewShapes(d).Space(b)
	size := entity.Size{Width: 0.6, Height: 1.8}
	for _, c := range []struct {
		x, z float64
		want geom.BlockPos
		ok   bool
	}{
		{1.9, 1.5, geom.BlockPos{X: 1, Y: 64, Z: 1}, true},
		{2.1, 1.5, geom.BlockPos{X: 2, Y: 64, Z: 1}, true},
		{2.4, 2.2, geom.BlockPos{X: 2, Y: 64, Z: 1}, true},
		{2.4, 2.4, geom.BlockPos{}, false},
	} {
		feet := geom.Vec3{X: c.x, Y: 65, Z: c.z}
		if got, ok := space.Support(size.At(feet), feet, entity.Stance{}); got != c.want || ok != c.ok {
			t.Errorf("at %v %v stands on %v %v, want %v %v", c.x, c.z, got, ok, c.want, c.ok)
		}
	}
}

func TestSupportBetweenEqualBlocks(t *testing.T) {
	d := entitytest.New()
	b := entitytest.NewBlocks(d, 1)
	for _, p := range [][2]int32{{0, 1}, {2, 1}, {1, 0}, {1, 2}} {
		b.Put(p[0], 64, p[1], "stone")
	}
	feet := geom.Vec3{X: 1.5, Y: 65, Z: 1.5}
	want := geom.BlockPos{X: 1, Y: 64, Z: 2}
	if got, ok := entity.NewShapes(d).Space(b).Support(entity.Size{Width: 1.4, Height: 1.4}.At(feet), feet, entity.Stance{}); got != want || !ok {
		t.Errorf("stands on %v, want %v", got, want)
	}
}

func TestImmersion(t *testing.T) {
	d := entitytest.New()
	b := entitytest.NewBlocks(d, 1)
	b.Fill(0, 64, 0, 3, 65, 3, "water")
	b.Fill(8, 64, 8, 9, 64, 9, "lava")
	space := entity.NewShapes(d).Space(b)
	size := entity.Size{Width: 0.6, Height: 1.8}
	im := space.Immerse(&entity.Body{Pos: geom.Vec3{X: 1.5, Y: 64.5, Z: 1.5}, Size: size}, 1.62)
	if math.Abs(im.Water-(1.5-1.0/9)) > 1e-6 || im.EyesWet || im.Lava != 0 {
		t.Errorf("in a pool: %+v", im)
	}
	im = space.Immerse(&entity.Body{Pos: geom.Vec3{X: 1.5, Y: 64, Z: 1.5}, Size: size}, 1.62)
	if !im.EyesWet || im.EyesInLava {
		t.Errorf("under water: %+v", im)
	}
	im = space.Immerse(&entity.Body{Pos: geom.Vec3{X: 9, Y: 64.2, Z: 9}, Size: size}, 1.62)
	if im.Water != 0 || math.Abs(im.Lava-(0.8-1.0/9)) > 1e-6 {
		t.Errorf("in lava: %+v", im)
	}
}

func TestTypes(t *testing.T) {
	d := entitytest.New()
	types, err := entity.NewTypes(d)
	if err != nil {
		t.Fatal(err)
	}
	player := types.ID("minecraft:player")
	size, eye := types.Size(player, types.Pose("crouching"), false)
	if size != (entity.Size{Width: 0.6, Height: 1.5}) || eye != 1.27 {
		t.Errorf("a crouching player is %v with eyes at %v", size, eye)
	}
	if size, eye = types.Size(player, types.Pose("long_jumping"), true); size != (entity.Size{Width: 0.6, Height: 1.8}) || eye != 1.62 {
		t.Errorf("a pose without a size is %v with eyes at %v", size, eye)
	}
	health := types.Slot("LivingEntity", "DATA_HEALTH_ID")
	if health != 9 || types.Slot("LivingEntity", "DATA_NONSENSE") != entity.NoSlot {
		t.Errorf("health is field %d", health)
	}
	e := types.New(3, entity.UUID{1}, player)
	e.SetFloat(health, 20)
	e.SetInt(entity.NoSlot, 5)
	e.SetFlag(0, 8, true)
	e.SetFlag(0, 0x80, true)
	e.Set(4, true)
	if e.Meta[health] != float32(20) || e.Meta[0] != int8(-0x78) || !e.Flag(0, 0x80) || e.Flag(0, 2) || e.MetaDirt != 1<<9|1<<4|1 {
		t.Errorf("metadata %v, changed %b", e.Meta, e.MetaDirt)
	}
	e.MetaDirt = 0
	e.SetFloat(health, 20)
	e.SetFlag(0, 8, true)
	e.Set(4, true)
	if e.MetaDirt != 0 {
		t.Errorf("setting the same values changed %b", e.MetaDirt)
	}
	e.Set(4, nil)
	if e.MetaDirt != 1<<4 || e.Meta[4] != nil {
		t.Error("going back to the default is no change")
	}
	d.Entities[0].Fields[0].Index = 5
	if _, err := entity.NewTypes(d); err == nil {
		t.Error("a field with two indexes was accepted")
	}
}

func TestMotionDoesNotAllocate(t *testing.T) {
	d := entitytest.New()
	b := entitytest.NewBlocks(d, 1)
	b.Fill(-8, 63, -8, 8, 63, 8, "stone")
	b.Fill(2, 64, -2, 3, 64, 2, "oak_stairs[facing=east]")
	b.Fill(-4, 64, -4, -2, 64, 4, "water")
	space := entity.NewShapes(d).Space(b)
	space.Beings = entity.NewIndex("a")
	space.Beings.Firm = entity.KindsOf([]registry.ID{1})
	space.Beings.Stops = func(_, o *entity.Entity) (geom.AABB, bool) { return o.Body.Box(), true }
	space.Beings.Add(&entity.Entity{ID: 1, Type: 1, Body: entity.Body{Pos: geom.Vec3{X: 0.5, Y: 64, Z: 2.5}, Size: entity.Size{Width: 1.375, Height: 0.5625}}})
	traits := entity.Traits{Gravity: 0.08, Drag: 0.98, Step: 0.6}
	start := entity.Body{Pos: geom.Vec3{X: 0.5, Y: 64.5, Z: 0.5}, Size: entity.Size{Width: 0.6, Height: 1.8}}
	run := func() {
		for _, speed := range []geom.Vec3{{X: 0.3, Y: -0.4}, {X: -0.4, Y: -0.4, Z: 0.1}} {
			body := start
			for range 20 {
				body.Vel = speed
				c, _ := space.Move(&body, &traits)
				space.Friction(&body, &c)
				im := space.Immerse(&body, 1.62)
				im.Push(&body.Vel, false, false)
				space.Free(body.Box(), entity.Stance{})
			}
		}
	}
	run()
	if n := testing.AllocsPerRun(50, run); n != 0 {
		t.Errorf("%v allocations", n)
	}
}

func BenchmarkMove(b *testing.B) {
	d := entitytest.New()
	blocks := entitytest.NewBlocks(d, 1)
	blocks.Fill(-8, 63, -8, 8, 63, 8, "stone")
	space := entity.NewShapes(d).Space(blocks)
	traits := entity.Traits{Gravity: 0.04, Drag: 0.98}
	b.ReportAllocs()
	for range b.N {
		body := entity.Body{Pos: geom.Vec3{X: 0.5, Y: 64.02, Z: 0.5}, Vel: geom.Vec3{X: 0.1, Y: -0.04, Z: 0.1}, Size: entity.Size{Width: 0.25, Height: 0.25}}
		space.Move(&body, &traits)
	}
}

// TestFluidsOfStates compares what shapes know about water and lava with the tags, also when a datapack changes those.
func TestFluidsOfStates(t *testing.T) {
	const fluids = "minecraft:fluid"
	d := entitytest.New()
	d.Fluids = append(d.Fluids, registry.FluidState{Fluid: 1}, registry.FluidState{Fluid: 2, Amount: 8}) // water that ran dry, and other lava
	d.States[len(d.States)-1].Fluid, d.States[len(d.States)-2].Fluid = uint16(len(d.Fluids)-1), uint16(len(d.Fluids)-2)
	shapes := entity.NewShapes(d)
	for _, tags := range []map[key.Key][]registry.ID{d.Tags[fluids], {"minecraft:water": {2}, "minecraft:lava": {1}}, {"minecraft:water": {1, 2}, "minecraft:lava": {2}}, {}} {
		d.Tags[fluids] = tags
		shapes.Renew()
		wet, hot := 0, 0
		for i := range d.States {
			f, state := d.Fluids[d.States[i].Fluid], registry.State(i)
			water, lava := f.Amount > 0 && d.Tagged(fluids, "minecraft:water", f.Fluid), f.Amount > 0 && d.Tagged(fluids, "minecraft:lava", f.Fluid)
			if shapes.Water(state) != water || shapes.Lava(state) != lava {
				t.Fatalf("state %d has water %v and lava %v, want %v and %v", i, shapes.Water(state), shapes.Lava(state), water, lava)
			}
			if water {
				wet++
			}
			if lava {
				hot++
			}
		}
		if len(tags) > 0 && (wet == 0 || hot == 0) {
			t.Error("there are no fluids")
		}
	}
}
