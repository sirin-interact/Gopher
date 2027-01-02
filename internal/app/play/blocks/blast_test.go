package blocks

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Clients take lit TNT away after 80 ticks unless they know of another fuse.
func TestClientsKnowUnusualFuses(t *testing.T) {
	s := newScene(t).floor()
	s.b.known.fuse, s.b.known.fused = 0, 1
	for name, c := range map[string]struct {
		saved *nbt.Compound
		want  []any
	}{
		"usual": {nbt.NewCompound(), []any{nil, nil}},
		"slow":  {nbt.NewCompound().Put("fuse", int16(400)), []any{int32(400), nil}},
		"other": {nbt.NewCompound().Put("block_state", nbt.NewCompound().Put("Name", "minecraft:stone")), []any{nil, s.state("stone")}},
	} {
		e := &entity.Entity{Type: s.b.known.primed, Extra: c.saved, Meta: make([]any, 2)}
		s.b.Track(s.l.Level, e)
		if !slices.Equal(e.Meta, c.want) {
			t.Errorf("%s: clients hear %v, want %v", name, e.Meta, c.want)
		}
	}
}

func TestSandFalls(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 8, 0), "stone")
	for y := int32(9); y < 12; y++ {
		s.put(p3(0, y, 0), "sand")
	}
	s.put(p3(0, 8, 0), "air")
	s.run(2)
	s.expect(p3(0, 9, 0), "air")
	s.run(60)
	for y := int32(1); y <= 3; y++ {
		s.expect(p3(0, y, 0), "sand")
	}
	s.expect(p3(0, 4, 0), "air")
	if s.crowd.store.Len() != 0 || len(s.l.bodies) != 0 {
		t.Errorf("%d entities are left", s.crowd.store.Len())
	}
	// On a torch it breaks.
	s.put(p3(5, 1, 5), "torch")
	s.put(p3(5, 4, 5), "gravel")
	s.run(40)
	s.expect(p3(5, 1, 5), "torch")
	s.expect(p3(5, 2, 5), "air")
	if s.crowd.dropped["gravel"] != 1 {
		t.Errorf("dropped %v", s.crowd.dropped)
	}
}

func TestSuspiciousBlocksBreakWhenTheyLand(t *testing.T) {
	for _, name := range []string{"suspicious_sand", "suspicious_gravel"} {
		whereKnown(t, key.MC(name), func(t *testing.T, s *scene) {
			s.crowd.keen = []*entity.Entity{s.crowd.add("cow", geom.Vec3{X: 4.5, Y: 1, Z: 0.5})}
			for _, ground := range []string{"stone", "oak_slab[type=bottom]"} {
				from, to := p3(0, 6, 0), p3(0, 1, 0)
				s.fill(p3(0, 1, 0), from, "air")
				if ground != "stone" {
					s.put(to, ground)
				}
				s.news.happens = nil
				s.put(from, name)
				s.run(3)
				if s.expect(from, "air"); len(s.l.bodies) != 1 {
					t.Fatalf("%d blocks fall", len(s.l.bodies))
				}
				saved := nbt.NewCompound()
				s.l.bodies[0].Logic.(*Falling).Save(saved)
				if never, _ := saved.Bool("CancelDrop"); !never {
					t.Error("others would not know that it breaks")
				}
				s.run(40)
				if len(s.l.bodies) != 0 || s.crowd.popped != 0 {
					t.Errorf("on %s %d still fall and %v lie there", ground, len(s.l.bodies), s.crowd.dropped)
				}
				breaks := s.data.LevelEvents["PARTICLES_AND_SOUND_DESTROY_BLOCK"]
				if len(s.news.happens) != 1 || s.news.happens[0].Code != breaks || s.news.happens[0].Pos != to || state(s.news.happens[0].Data) != s.state(name) {
					t.Errorf("on %s clients see %+v", ground, s.news.happens)
				}
				if destroyed := s.b.noises[noise.BlockDestroy]; destroyed != registry.None && !slices.Contains(s.crowd.heard, destroyed) {
					t.Errorf("on %s nobody hears more than %v", ground, s.crowd.heard)
				}
				if s.crowd.heard = nil; ground == "stone" {
					s.expect(to, "air")
				} else {
					s.expect(to, ground)
				}
			}
			// One that a command makes can land, and shows the same when there is no room.
			for ground, lies := range map[string]int{"stone": 0, "oak_slab[type=bottom]": 1} {
				s.raw(p3(0, 1, 0), "air")
				s.raw(p3(0, 0, 0), ground)
				s.news.happens, s.crowd.popped = nil, 0
				s.b.Track(s.l.Level, s.crowd.Spawn(nil, s.b.known.falling, geom.Vec3{X: 0.5, Y: 3, Z: 0.5}, geom.Vec3{}, &Falling{State: s.state(name), Ticks: 1}))
				if s.run(40); len(s.news.happens) != lies || s.crowd.popped != lies || (s.name(p3(0, 1, 0)) == name) != (lies == 0) {
					t.Errorf("on %s clients see %+v, %d items lie there, and there is %s", ground, s.news.happens, s.crowd.popped, s.name(p3(0, 1, 0)))
				}
			}
		})
	}
}

// On Paper 26.4.1 a falling block takes the place of one layer of snow. In deeper snow it breaks into its item, and the snow stays.
func TestFallingBlocksInSnow(t *testing.T) {
	for _, what := range []string{"sand", "anvil"} {
		for layers := 1; layers <= 8; layers++ {
			s := newScene(t).floor()
			snow, at := fmt.Sprintf("snow[layers=%d]", layers), p3(0, 1, 0)
			s.raw(at, snow)
			s.put(p3(0, 3, 0), what) // from so low that an anvil stays whole
			s.run(40)
			items := int32(1)
			if layers == 1 {
				snow, items = what, 0
			}
			s.expect(at, snow)
			s.expect(p3(0, 2, 0), "air")
			if got := s.crowd.dropped[what]; got != items {
				t.Errorf("%s in %d layers of snow leaves %d items, want %d", what, layers, got, items)
			}
		}
	}
}

func TestFallingBlocksThatHoverOrVanish(t *testing.T) {
	s := newScene(t).floor()
	for x, name := range []string{"NoGravity", "CancelDrop"} {
		s.put(p3(int32(x), 5, 0), "sand")
		s.run(3)
		e := s.l.bodies[len(s.l.bodies)-1]
		saved := nbt.NewCompound().PutBool(name, true).Put("BlockState", s.b.table.Data.SaveState(e.Logic.(*Falling).State))
		s.b.readBody(e, saved)
		s.b.known.hovers, e.Meta = 0, []any{name == "NoGravity"}
		e.Body.Vel = geom.Vec3{}
		s.run(60)
		if hovers := e.Removed == entity.Alive; hovers != (name == "NoGravity") {
			t.Errorf("%s: removed %v", name, e.Removed)
		}
		s.expect(p3(int32(x), 1, 0), "air")
		into := nbt.NewCompound()
		if e.Logic.(*Falling).Save(into); !into.Has("CancelDrop") {
			t.Error("CancelDrop is not saved")
		}
	}
}

// Commands may leave the namespace of a block out, in every spelling.
func TestBlocksWithoutNamespace(t *testing.T) {
	s := newScene(t)
	for _, said := range []string{`{x:{Name:anvil}}`, `{x:{id:anvil}}`, `{x:anvil}`, `{x:{Name:"minecraft:anvil"}}`} {
		v, err := nbt.Parse(said)
		if err != nil {
			t.Fatal(err)
		}
		if got := readState(s.b.table, v.(*nbt.Compound), "x"); got != s.state("anvil") {
			t.Errorf("%s is %v", said, got)
		}
	}
}

// TestFallingBlocksThatLast lets one hover for longer than others stay, and fall out of the world after that.
func TestFallingBlocksThatLast(t *testing.T) {
	for _, lasts := range []bool{false, true} {
		s := newScene(t).floor()
		s.put(p3(0, 5, 0), "sand")
		s.run(3)
		e := s.l.bodies[len(s.l.bodies)-1]
		s.b.readBody(e, nbt.NewCompound().PutBool(savedLasts, lasts).Put("BlockState", s.b.table.Data.SaveState(e.Logic.(*Falling).State)))
		s.b.known.hovers, e.Meta = 0, []any{true}
		e.Body.Vel = geom.Vec3{}
		if s.run(mostFallen + 5); (e.Removed == entity.Alive) != lasts {
			t.Errorf("one that lasts: %v is removed: %v", lasts, e.Removed)
		}
		e.Body.Pos.Y = float64(s.l.Dim.MinY) - endOfFall - 1
		if s.run(1); e.Removed == entity.Alive {
			t.Errorf("one that lasts: %v is there below the world", lasts)
		}
	}
}

func TestBodiesSlideDownHoney(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		s.fill(p3(0, 1, 0), p3(0, 40, 0), "honey_block")
		s.fill(p3(8, 1, 0), p3(8, 40, 0), "stone")
		for _, c := range []struct {
			name  string
			kind  registry.ID
			logic func() any
			x     float64
			fell  float64 // blocks in 12 ticks
		}{
			{"sand at honey", s.b.known.falling, func() any { return &Falling{State: s.state("sand"), table: s.b.table} }, 1.46, 2.853372},
			{"tnt at honey", s.b.known.primed, func() any { return &Primed{Fuse: 200, State: s.b.known.tnt, table: s.b.table} }, 1.46, 2.853372},
			{"sand at stone", s.b.known.falling, func() any { return &Falling{State: s.state("sand"), table: s.b.table} }, 9.5, 13.666403},
		} {
			s.crowd.skids = nil
			e := s.crowd.Spawn(s.l.Level, c.kind, geom.Vec3{X: c.x, Y: 30, Z: .5}, geom.Vec3{Y: -1}, c.logic())
			s.b.Track(s.l.Level, e)
			s.run(12)
			if fell := 30 - e.Body.Pos.Y; math.Abs(fell-c.fell) > 1e-5 {
				t.Errorf("%s falls %v blocks", c.name, fell)
			}
			if f, ok := e.Logic.(*Falling); ok && c.x < 2 && f.fallen > .2 {
				t.Errorf("%s would hit as after a fall of %v blocks", c.name, f.fallen)
			}
			// Being next to two blocks of honey does not make it louder.
			if n := len(s.crowd.skids); c.x < 2 && n != 12 || c.x > 2 && n > 0 {
				t.Errorf("%s slides %d times in 12 ticks", c.name, n)
			}
			s.crowd.Dismiss(e)
			s.run(1)
		}
	})
}

func TestBodiesGoOnWithNewData(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 12, 0), "sand")
	s.put(p3(5, 1, 5), "tnt")
	s.put(p3(6, 1, 5), "redstone_block")
	s.run(4)
	if len(s.l.bodies) != 2 {
		t.Fatalf("%d bodies", len(s.l.bodies))
	}
	for _, e := range s.l.bodies {
		if renew(e); e.Type == s.b.known.primed {
			renew(e, "fuse", int16(10))
		}
	}
	s.run(9)
	if s.crowd.blasts != 0 {
		t.Error("too early")
	}
	s.run(1)
	if s.crowd.blasts != 1 {
		t.Error("too late")
	}
	s.run(40)
	s.expect(p3(0, 1, 0), "sand")
	if len(s.l.bodies) != 0 {
		t.Errorf("%d bodies are left", len(s.l.bodies))
	}
}

// renew gives an entity its own data again, like a command does.
func renew(e being, more ...any) {
	saved := nbt.NewCompound()
	e.Logic.(interface{ Save(*nbt.Compound) }).Save(saved)
	for i := 0; i < len(more); i += 2 {
		saved.Put(more[i].(string), more[i+1])
	}
	e.Logic.(interface{ Reread(*nbt.Compound) }).Reread(saved)
}

// TestWrittenBodiesGoOn has a plugin that writes the data of what falls in every tick. It hangs in a cobweb all the same, TNT knows that it came through
// a portal, and an ominous item falls in time.
func TestWrittenBodiesGoOn(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:cobweb") == registry.None {
			t.Skip("no cobwebs")
		}
		for _, written := range []bool{false, true} {
			s := sceneOf(t, d, "minecraft:overworld").floor()
			for x := range int32(2) {
				s.fill(p3(x, 3, 0), p3(x, 4, 0), "cobweb")
			}
			at := func(x float64) geom.Vec3 { return geom.Vec3{X: x + 0.5, Y: 4.5, Z: 0.5} }
			sand := s.crowd.Spawn(nil, s.b.known.falling, at(0), geom.Vec3{}, &Falling{State: s.state("sand"), Ticks: 1})
			tnt := s.crowd.Spawn(nil, s.b.known.primed, at(1), geom.Vec3{}, &Primed{Fuse: 60, State: s.b.known.tnt})
			omen := s.crowd.Spawn(nil, s.b.known.omen, at(2), geom.Vec3{}, &Omen{After: 20, trial: true})
			for _, e := range []being{sand, tnt, omen} {
				s.b.Track(s.l.Level, e)
			}
			tnt.Logic.(*Primed).Travels()
			for range 30 {
				for _, e := range []being{sand, tnt, omen} {
					if written && e.Removed == entity.Alive {
						renew(e)
					}
				}
				s.run(1)
			}
			if sand.Body.Pos.Y < 4 || tnt.Body.Pos.Y < 4 {
				t.Errorf("written %v: sand falls through cobwebs to %.3f and TNT to %.3f", written, sand.Body.Pos.Y, tnt.Body.Pos.Y)
			}
			if p := tnt.Logic.(*Primed); !p.passed || p.Fuse != 30 {
				t.Errorf("written %v: TNT has a fuse of %d ticks and came through a portal: %v", written, p.Fuse, p.passed)
			}
			if omen.Removed == entity.Alive || !omen.Logic.(*Omen).trial {
				t.Errorf("written %v: an item of a trial still hangs in the air", written)
			}
		}
	})
}

// A plugin gives it a yield, and a command another power later.
func TestLastPowerOfTntCounts(t *testing.T) {
	s := newScene(t).floor()
	s.l.prime(p3(0, 1, 0), nil, 50)
	e := s.l.bodies[0]
	e.Extra = nbt.NewCompound()
	for _, x := range []struct {
		name  string
		power float32
	}{{"yield", 6}, {"explosion_power", 1}, {"yield", 2}} {
		e.Logic.(*Primed).Save(e.Extra)
		e.Logic.(*Primed).Reread(e.Extra.Put(x.name, x.power))
		s.run(1)
		if got := e.Logic.(*Primed).Power; got != x.power {
			t.Errorf("power %v with the %s %v", got, x.name, x.power)
		}
	}
}

// Whoever lit it is behind the blast.
func TestTntWithNewDataKnowsWhoLitIt(t *testing.T) {
	for _, change := range []bool{false, true} {
		for _, lit := range []bool{false, true} {
			s := newScene(t).floor()
			s.crowd.add("cow", geom.Vec3{X: 2.5, Y: 1, Z: 0.5})
			var by being
			want := key.Key("minecraft:explosion")
			if lit {
				by, want = s.crowd.add("cow", geom.Vec3{X: 40, Y: 1, Z: 0.5}), "minecraft:player_explosion"
			}
			s.l.prime(p3(0, 1, 0), by, 10)
			for range 20 {
				s.run(1)
				for _, e := range s.l.bodies {
					if change {
						renew(e)
					}
				}
			}
			if len(s.crowd.hurt) != 1 || s.crowd.hurt[want] == 0 {
				t.Errorf("new data %v, lit by somebody %v: hurt by %v", change, lit, s.crowd.hurt)
			}
		}
	}
}

func TestAnvilWithNewDataHurtsAsMuch(t *testing.T) {
	hurt := func(change bool) float32 {
		s := newScene(t).floor()
		s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1, Z: 0.5})
		s.put(p3(0, 9, 0), "anvil")
		for range 60 {
			s.run(1)
			for _, e := range s.l.bodies {
				if change {
					renew(e)
				}
			}
		}
		return s.crowd.hurt["minecraft:falling_anvil"]
	}
	if with, without := hurt(true), hurt(false); with != without || with < 8 {
		t.Errorf("it hurts with %v, without new data with %v", with, without)
	}
}

// TestAnvilsHurtFromEveryHeight rests on the answers of Paper 1.21.11 and 26.1.2, where the errors of rounding are the same at every place. In newer
// versions they depend on the height of the ground.
func TestAnvilsHurtFromEveryHeight(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for i, want := range []float32{2, 4, 6, 8, 10, 12, 16, 16, 18, 22, 24, 26, 28} {
			s := sceneOf(t, d, "minecraft:overworld").floor()
			s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1, Z: 0.5})
			s.put(p3(0, int32(i)+3, 0), "anvil")
			s.run(60)
			got, whole := s.crowd.hurt["minecraft:falling_anvil"], float32(2*i+2)
			if d.Version.Protocol < fallsExactly && got != want || got != whole && got != whole+2 {
				t.Errorf("an anvil from %d blocks hurts with %v, want %v", i+2, got, want)
			}
		}
	})
}

// Clients are told what falls even where nothing moves.
func TestNewDataWhereNothingMoves(t *testing.T) {
	moves := true
	s := newScene(t, func(env *Env) { env.Active = func(*tick.Level, geom.ChunkPos) bool { return moves } }).floor()
	s.put(p3(0, 12, 0), "sand")
	s.run(4)
	if len(s.l.bodies) != 1 {
		t.Fatalf("%d bodies", len(s.l.bodies))
	}
	e := s.l.bodies[0]
	moves = false
	renew(e)
	was := e.Body
	s.run(1)
	if f, ok := e.Logic.(*Falling); !ok || f.State != s.state("sand") || e.Body != was {
		t.Errorf("the logic is %+v at %v, was at %v", e.Logic, e.Body.Pos, was.Pos)
	}
}

// A still happy ghast in the air catches blocks and TNT. Blocks have no place there and turn into items.
func TestBodiesLandOnSolidBeings(t *testing.T) {
	s := newScene(t).floor()
	s.crowd.store.Solid = []geom.AABB{{Min: geom.Vec3{X: -2, Y: 4, Z: -2}, Max: geom.Vec3{X: 2, Y: 8, Z: 2}}}
	s.put(p3(0, 12, 0), "sand")
	s.run(40)
	if s.crowd.dropped["sand"] != 1 || len(s.l.bodies) != 0 {
		t.Errorf("dropped %v, %d bodies", s.crowd.dropped, len(s.l.bodies))
	}
	if s.l.prime(p3(0, 10, 0), nil, 80) == nil {
		t.Fatal("no TNT")
	}
	if s.run(30); len(s.l.bodies) != 1 || s.l.bodies[0].Body.Pos.Y != 8 {
		t.Errorf("the TNT is not on top: %d bodies", len(s.l.bodies))
	}
}

// Sand that falls onto a boat on the ground takes the place of the block that the boat is in, and TNT stays on top.
func TestBodiesLandOnBoats(t *testing.T) {
	s := newScene(t).floor()
	x := s.crowd.store
	x.Firm = entity.KindsOf([]registry.ID{s.crowd.types.ID("minecraft:oak_boat")})
	x.Stops = func(_, o *entity.Entity) (geom.AABB, bool) { return o.Body.Box(), true }
	boat := s.crowd.add("oak_boat", geom.Vec3{X: 0.5, Y: 1, Z: 0.5})
	boat.Body.Size = entity.Size{Width: 1.375, Height: 0.5625}
	s.put(p3(0, 12, 0), "sand")
	if s.run(40); len(s.l.bodies) != 0 || s.crowd.dropped["sand"] != 0 {
		t.Errorf("dropped %v, %d bodies", s.crowd.dropped, len(s.l.bodies))
	}
	s.expect(p3(0, 1, 0), "sand")
	s.put(p3(0, 1, 0), "air")
	if s.l.prime(p3(0, 6, 0), nil, 80) == nil {
		t.Fatal("no TNT")
	}
	if s.run(30); len(s.l.bodies) != 1 || s.l.bodies[0].Body.Pos.Y != 1.5625 {
		t.Errorf("the TNT is not on top: %d bodies", len(s.l.bodies))
	}
}

func TestAnvilHurtsAndConcreteHardens(t *testing.T) {
	s := newScene(t).floor()
	cow := s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1, Z: 0.5})
	s.put(p3(0, 9, 0), "anvil")
	s.run(60)
	if s.crowd.hurt["minecraft:falling_anvil"] < 8 || cow.Removed != entity.Alive {
		t.Errorf("the anvil hurt with %v", s.crowd.hurt)
	}
	s.put(p3(3, 1, 3), "water")
	s.put(p3(3, 6, 3), "white_concrete_powder")
	s.run(40)
	s.expect(p3(3, 1, 3), "white_concrete")
	s.put(p3(8, 1, 8), "white_concrete_powder")
	s.put(p3(9, 1, 8), "water")
	s.expect(p3(8, 1, 8), "white_concrete")
}

func TestTntExplodesAfterFourSeconds(t *testing.T) {
	s := newScene(t).floor()
	s.fill(p3(-10, -10, -10), p3(10, 0, 10), "dirt")
	s.put(p3(0, 1, 0), "tnt")
	s.put(p3(0, 1, 3), "tnt")
	s.put(p3(1, 1, 0), "redstone_block")
	s.expect(p3(0, 1, 0), "air")
	if len(s.l.bodies) != 1 {
		t.Fatalf("%d lit blocks of TNT", len(s.l.bodies))
	}
	s.run(79)
	if s.crowd.blasts != 0 {
		t.Fatal("too early")
	}
	s.run(1)
	if s.crowd.blasts != 1 {
		t.Fatal("too late")
	}
	s.expect(p3(0, 0, 0), "air")
	s.expect(p3(0, 1, 3), "air")
	s.expect(p3(0, -8, 0), "dirt")
	s.run(35)
	if s.crowd.blasts != 2 {
		t.Errorf("%d explosions, want 2", s.crowd.blasts)
	}
	lost := 0
	for x := int32(-10); x <= 10; x++ {
		for y := int32(-10); y <= 0; y++ {
			for z := int32(-10); z <= 10; z++ {
				if s.l.air(p3(x, y, z)) {
					lost++
				}
			}
		}
	}
	if lost < 60 || lost > 400 {
		t.Errorf("the craters have %d blocks", lost)
	}
}

func TestExplosionAndToughBlocks(t *testing.T) {
	s := newScene(t)
	s.fill(p3(-4, 0, -4), p3(4, 8, 4), "obsidian")
	s.fill(p3(-3, 1, -3), p3(3, 7, 3), "air")
	s.fill(p3(-3, 1, -3), p3(3, 1, 3), "water")
	if !s.b.Explode(s.l.Level, Explosion{At: geom.Vec3{X: 0.5, Y: 4, Z: 0.5}, Power: 6}) {
		t.Fatal("nothing exploded")
	}
	for x := int32(-4); x <= 4; x++ {
		for z := int32(-4); z <= 4; z++ {
			s.expect(p3(x, 0, z), "obsidian")
		}
	}
	s.expect(p3(0, 1, 0), "water")
	cow := s.crowd.add("cow", geom.Vec3{X: 2.5, Y: 2, Z: 0.5})
	s.b.Explode(s.l.Level, Explosion{At: geom.Vec3{X: 0.5, Y: 2, Z: 0.5}, Power: 2, Spares: true})
	hurt := s.crowd.hurt["minecraft:explosion"]
	if hurt <= 0 || cow.Body.Vel.X <= 0 {
		t.Errorf("the cow lost %v and flies with %v", hurt, cow.Body.Vel)
	}
	// Behind a wall nothing happens.
	s.fill(p3(1, 1, -3), p3(1, 7, 3), "stone")
	s.crowd.hurt = nil
	s.b.Explode(s.l.Level, Explosion{At: geom.Vec3{X: -0.5, Y: 2, Z: 0.5}, Power: 2, Spares: true})
	if hurt := s.crowd.hurt["minecraft:explosion"]; hurt > 1 {
		t.Errorf("the cow lost %v behind a wall", hurt)
	}
}

func TestGustsWorkBlocks(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		w := &heardBlast{}
		s := sceneOf(t, d, "minecraft:overworld", func(e *Env) { e.Listener = w }).floor()
		s.put(p3(2, 1, 0), "oak_door[half=lower,facing=east]")
		s.put(p3(2, 2, 0), "oak_door[half=upper,facing=east]")
		s.put(p3(-2, 1, 0), "lever[face=floor]")
		s.put(p3(0, 1, 2), "oak_button[face=floor]")
		s.put(p3(0, 1, -2), "candle[lit=true]")
		s.put(p3(1, 1, 1), "short_grass")
		s.b.Explode(s.l.Level, Explosion{At: geom.Vec3{X: 0.5, Y: 1.5, Z: 0.5}, Power: 3, Spares: true, Gust: 1, Works: true, Walls: []registry.ID{d.ID("minecraft:block", "minecraft:bedrock")}})
		got := [6]bool{s.is(p3(2, 1, 0), block.Open), s.is(p3(2, 2, 0), block.Open), s.is(p3(-2, 1, 0), block.Powered), s.is(p3(0, 1, 2), block.Powered), s.is(p3(0, 1, -2), block.Lit), s.name(p3(1, 1, 1)) == "short_grass"}
		if want := [6]bool{true, true, true, true, false, true}; got != want {
			t.Errorf("door, lever, button, candle and grass are %v, want %v", got, want)
		}
		if w.how != WorksBlocks {
			t.Errorf("the listener hears of the kind %d", w.how)
		}
	})
}

// One of an enchantment that names no blocks is held up by all of them, as much as a real explosion.
func TestGustsBehindWalls(t *testing.T) {
	s := newScene(t).floor()
	glass := []registry.ID{s.data.ID("minecraft:block", "minecraft:glass")}
	for _, c := range []struct {
		wall    string
		walls   []registry.ID
		reaches bool
	}{{"obsidian", nil, false}, {"air", nil, true}, {"obsidian", glass, true}, {"glass", glass, false}} {
		s.put(p3(2, 1, 0), "lever[face=floor]")
		s.fill(p3(1, 0, -3), p3(1, 7, 3), c.wall)
		s.b.Explode(s.l.Level, Explosion{At: geom.Vec3{X: -0.5, Y: 1.5, Z: 0.5}, Power: 3, Spares: true, Gust: 1, Works: true, Walls: c.walls})
		if got := s.is(p3(2, 1, 0), block.Powered); got != c.reaches {
			t.Errorf("behind %s, held up by %v: reaches the lever %t", c.wall, c.walls, got)
		}
	}
}

// An enchantment can let something explode that breaks blocks and pushes, but hurts nobody.
func TestGustsBreakBlocks(t *testing.T) {
	s := newScene(t).floor()
	s.fill(p3(-3, -2, -3), p3(3, 0, 3), "obsidian")
	s.put(p3(2, 1, 0), "glass")
	cow := s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 2, Z: 0.5})
	at := Explosion{At: geom.Vec3{X: 0.5, Y: 1.2, Z: 0.5}, Power: 3, Gust: 1}
	s.b.Explode(s.l.Level, at)
	s.expect(p3(2, 1, 0), "air")
	s.expect(p3(0, 0, 0), "obsidian")
	if up := cow.Body.Vel.Y; len(s.crowd.hurt) != 0 || up <= 0 {
		t.Errorf("the cow lost %v and flies up with %v", s.crowd.hurt, up)
	}
	at.Walls = []registry.ID{s.data.ID("minecraft:block", "minecraft:glass")}
	s.put(p3(2, 1, 0), "glass")
	s.b.Explode(s.l.Level, at)
	s.expect(p3(2, 1, 0), "glass")
	s.expect(p3(0, 0, 0), "air")

	// One that pulls.
	cow.Body.Vel, at.Gust, at.Spares = geom.Vec3{}, -2, true
	s.b.Explode(s.l.Level, at)
	if up := cow.Body.Vel.Y; len(s.crowd.hurt) != 0 || up >= 0 {
		t.Errorf("the cow lost %v and is pulled with %v", s.crowd.hurt, up)
	}
}

// litCart is a minecart with TNT.
type litCart bool

func (x litCart) SparesRails() bool { return bool(x) }

func TestLitCartsSpareRails(t *testing.T) {
	for _, name := range []string{"rail", "powered_rail", "detector_rail"} {
		for _, lit := range []bool{true, false} {
			s := newScene(t)
			s.fill(p3(-5, -3, -5), p3(5, 0, 5), "dirt")
			s.fill(p3(-5, 1, 0), p3(5, 1, 0), name)
			s.fill(p3(-5, 1, 2), p3(5, 1, 2), name)
			cart := s.crowd.add("tnt", geom.Vec3{X: 0.5, Y: 1.1, Z: 0.5})
			cart.Logic = litCart(lit)
			s.b.Explode(s.l.Level, Explosion{At: cart.Body.Pos, Power: 4, Source: cart})
			for _, z := range []int32{0, 2} {
				for y, want := range map[int32]string{0: "dirt", 1: name} {
					if left := s.name(p3(0, y, z)) == want; left != lit {
						t.Errorf("lit %t: %s is left at the track %d: %t", lit, want, z, left)
					}
				}
			}
			s.expect(p3(0, 0, 1), "air")
			s.expect(p3(0, -1, 0), "air")
		}
	}
}

type heardBlast struct {
	Quiet
	how BlastKind
}

func (w *heardBlast) Exploding(b *Blast) bool {
	w.how = b.How
	return true
}

type watcher struct {
	Quiet
	blast *Blast
}

func (w *watcher) Exploding(b *Blast) bool {
	b.Blocks = b.Blocks[:0]
	w.blast = b
	return true
}

type heardSource struct {
	Quiet
	alive bool
}

func (w *heardSource) Exploding(b *Blast) bool {
	w.alive = b.Source != nil && b.Source.Removed == entity.Alive
	return true
}

// Plugins ask the TNT where it is and what it is while they hear of the explosion.
func TestTntIsThereWhileItExplodes(t *testing.T) {
	w := &heardSource{}
	s := newScene(t, func(e *Env) { e.Listener = w }).floor()
	s.l.prime(p3(0, 1, 0), nil, 2)
	s.run(3)
	if !w.alive {
		t.Error("the TNT had gone before the listener heard of it")
	}
	if len(s.l.bodies) != 0 {
		t.Errorf("%d bodies are left", len(s.l.bodies))
	}
}

func TestListenerSavesBlocks(t *testing.T) {
	w := &watcher{}
	s := newScene(t, func(e *Env) { e.Listener = w }).floor()
	s.b.Explode(s.l.Level, Explosion{At: geom.Vec3{X: 0.5, Y: 1.5, Z: 0.5}, Power: 4, Decay: true})
	if w.blast == nil || w.blast.Yield != 0.25 {
		t.Fatalf("the listener saw %+v", w.blast)
	}
	s.expect(p3(0, 0, 0), "stone")
}

func TestFire(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	p.stand(0.5, 1, 0.5, 0, 0)
	p.hold("flint_and_steel", 1)
	p.click(p3(2, 0, 2), geom.Up)
	s.expect(p3(2, 1, 2), "fire")
	s.run(400)
	s.expect(p3(2, 1, 2), "air")
	s.fill(p3(-10, 1, -10), p3(-5, 6, -5), "oak_planks")
	s.put(p3(-4, 1, -7), "fire")
	left := func() (n int) {
		for x := int32(-10); x <= -5; x++ {
			for y := int32(1); y <= 6; y++ {
				for z := int32(-10); z <= -5; z++ {
					if s.name(p3(x, y, z)) == "oak_planks" {
						n++
					}
				}
			}
		}
		return n
	}
	s.until(20000, "a burned house", func() bool {
		if s.ticks%500 == 0 {
			s.put(p3(-4, 1, -7), "fire") // it may have gone out before the house caught it
		}
		return left() < 40
	})
	s.put(p3(5, 0, 5), "netherrack")
	s.put(p3(5, 1, 5), "fire")
	s.run(3000)
	s.expect(p3(5, 1, 5), "fire")
	s.put(p3(5, 0, 5), "soul_sand")
	s.put(p3(5, 1, 5), "fire")
	s.expect(p3(5, 1, 5), "soul_fire")
}

// Nobody is told that a fire grows older.
func TestFireAgesInSilence(t *testing.T) {
	s := newScene(t).floor()
	p := p3(0, 1, 0)
	s.put(p3(0, 0, 0), "netherrack")
	s.put(p, "fire")
	steps, age := 0, 0
	s.until(5000, "an old fire", func() bool {
		s.l.world.ClearChanges()
		if now := s.b.table.Get(s.l.get(p), block.Age); now != age {
			age = now
			steps++
		}
		return age == 15
	})
	if got := s.news.hushed; len(got) != steps || slices.ContainsFunc(got, func(at pos) bool { return at != p }) {
		t.Errorf("%d of %d steps are kept from clients", len(got), steps)
	}

	s.news.hushed = nil
	for range 50 {
		s.put(p, "air")
		s.put(p, "fire")
		tickFire(s.l, p, s.l.get(p))
	}
	if len(s.news.hushed) > 0 {
		t.Error("clients are not told of a fire that ages in its first tick")
	}
}

// Fire of an explosion does not need a block that breaks.
func TestExplosionsLeaveFireInTheAir(t *testing.T) {
	for _, c := range []struct {
		name, ground string
		x            Explosion
		least, most  int
	}{
		{"fireball", "bedrock", Explosion{Fire: true}, 250, 350},
		{"on barriers", "barrier", Explosion{Fire: true}, 0, 0},
		{"gust", "bedrock", Explosion{Fire: true, Works: true}, 250, 350},
		{"without fire", "bedrock", Explosion{}, 0, 0},
		{"that breaks nothing", "bedrock", Explosion{Fire: true, Spares: true}, 250, 350},
	} {
		s := newScene(t)
		s.fill(p3(-8, 0, -8), p3(8, 0, 8), c.ground)
		x, fires := c.x, 0
		x.At, x.Power = geom.Vec3{X: 0.5, Y: 1.5, Z: 0.5}, 3
		for range 100 {
			s.b.Explode(s.l.Level, x)
			for i := range int32(9) {
				p := p3(i%3-1, 1, i/3-1)
				if s.name(p) == "fire" {
					fires++
				}
				s.put(p, "air")
			}
			s.fill(p3(-8, 1, -8), p3(8, 1, 8), "air")
		}
		if fires < c.least || fires > c.most {
			t.Errorf("%s: %d fires at 900 places, want %d to %d", c.name, fires, c.least, c.most)
		}
	}
}

func TestFireStaysWhenTheRuleForbidsSpreading(t *testing.T) {
	s := newScene(t).floor()
	s.rules["minecraft:fire_spread_radius_around_player"] = 0
	s.fill(p3(-10, 1, -10), p3(-5, 6, -5), "oak_planks")
	s.put(p3(-4, 1, -7), "fire")
	s.run(4000)
	s.expect(p3(-4, 1, -7), "fire")
	s.expect(p3(-5, 1, -7), "oak_planks")
}

func TestPortal(t *testing.T) {
	s := newScene(t).floor()
	s.fill(p3(0, 1, 0), p3(3, 5, 0), "obsidian")
	s.fill(p3(1, 2, 0), p3(2, 4, 0), "air")
	p := s.player()
	p.stand(1.5, 2, 2.5, north, 0)
	p.hold("flint_and_steel", 1)
	p.click(p3(1, 1, 0), geom.Up)
	for x := int32(1); x <= 2; x++ {
		for y := int32(2); y <= 4; y++ {
			s.expect(p3(x, y, 0), "nether_portal[axis=x]")
		}
	}
	s.put(p3(0, 3, 0), "air")
	s.expect(p3(1, 2, 0), "air")
	s.expect(p3(2, 4, 0), "air")
	// A frame with a hole does not light.
	p.click(p3(1, 1, 0), geom.Up)
	s.expect(p3(1, 2, 0), "fire")
}

func TestTntFromElsewhereLeavesPortals(t *testing.T) {
	for _, travels := range []bool{false, true} {
		s := newScene(t).floor()
		s.fill(p3(2, 1, -1), p3(2, 5, 2), "obsidian")
		s.fill(p3(2, 2, 0), p3(2, 4, 1), "nether_portal[axis=z]")
		s.put(p3(-2, 1, 0), "dirt")
		s.l.prime(p3(0, 2, 0), nil, 1)
		tnt := s.l.bodies[0]
		if travels {
			tnt.Logic.(*Primed).Travels()
		}
		s.run(3)
		if left := s.name(p3(2, 2, 0)) == "nether_portal"; left != travels {
			t.Errorf("from elsewhere: %t, the portal is there: %t", travels, left)
		}
		s.expect(p3(-2, 1, 0), "air")
	}
}

func TestEndPortal(t *testing.T) {
	s := newScene(t).floor()
	p := s.player()
	p.creative = true
	p.hold("ender_eye", 1)
	p.stand(1.5, 1, 1.5, 0, 0)
	for i := int32(0); i < 3; i++ {
		s.put(p3(i, 1, -1), "end_portal_frame[facing=south,eye=true]")
		s.put(p3(i, 1, 3), "end_portal_frame[facing=north,eye=true]")
		s.put(p3(-1, 1, i), "end_portal_frame[facing=east,eye=true]")
		s.put(p3(3, 1, i), "end_portal_frame[facing=west]")
	}
	p.click(p3(3, 1, 0), geom.Up)
	p.click(p3(3, 1, 1), geom.Up)
	s.expect(p3(1, 1, 1), "air")
	p.click(p3(3, 1, 2), geom.Up)
	for x := int32(0); x < 3; x++ {
		for z := int32(0); z < 3; z++ {
			s.expect(p3(x, 1, z), "end_portal")
		}
	}
}

func TestEndPortalsHaveATop(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 1, 0), "end_portal")
	for height, want := range map[float64]int{0: 1, 0.74: 1, 0.75: 0, 0.9: 0} {
		s.crowd.portals = 0
		if s.b.Inside(s.l.Level, s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1 + height, Z: 0.5})); s.crowd.portals != want {
			t.Errorf("a portal takes a cow %v above the ground %d times, want %d", height, s.crowd.portals, want)
		}
	}
}

func TestGatewaysRest(t *testing.T) {
	whereKnown(t, "minecraft:end_gateway", func(t *testing.T, s *scene) {
		at := p3(0, 1, 0)
		s.put(at, "end_gateway")
		cow, falling := s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1, Z: 0.5}), s.crowd.add("falling_block", geom.Vec3{X: 0.5, Y: 1, Z: 0.5})
		s.news.events, s.crowd.portals = nil, 0
		s.run(1)
		if s.b.GatewayRests(s.l.Level, at) || len(s.news.events) != 0 {
			t.Error("a new gateway rests")
		}
		if age, ok := s.l.entity(at).Data.(*gateway).ClientData().Int64("Age"); !ok || age != 1 {
			t.Errorf("clients hear that it is %d ticks old", age)
		}
		var uses []int
		for i := range 2*gatewayRests + 1 {
			if !s.b.GatewayRests(s.l.Level, at) {
				uses = append(uses, i)
			}
			s.b.Inside(s.l.Level, cow)
			s.l.feel(falling)
			s.run(1)
		}
		beam := out.BlockEvent{Pos: at, A: 1, Block: s.data.ID("minecraft:block", "minecraft:end_gateway")}
		if !slices.Equal(uses, []int{0, gatewayRests, 2 * gatewayRests}) || !slices.Equal(s.news.events, []out.BlockEvent{beam, beam, beam}) {
			t.Errorf("uses in the ticks %v, beams %+v", uses, s.news.events)
		}
		if want := 2 * (2*gatewayRests + 1); s.crowd.portals != want { // or who stands in a gateway that rests would count as gone
			t.Errorf("touches in %d ticks, want %d", s.crowd.portals, want)
		}
		s.l.feel(falling)
		if !s.b.GatewayRests(s.l.Level, at) {
			t.Error("a falling block is not noticed")
		}
		s.put(at, "air")
		s.put(at, "end_gateway")
		if s.b.GatewayRests(s.l.Level, at) {
			t.Error("the next one at the place rests")
		}

		s.run(1)
		s.b.SetEntityData(s.l.Level, at, nbt.NewCompound().Put("Age", int64(gatewayShows-2)).PutBool("ExactTeleport", true))
		s.news.events = nil
		if s.run(1); len(s.news.events) != 0 {
			t.Error("a beam too early")
		}
		s.run(1)
		rests := 0
		for ; s.b.GatewayRests(s.l.Level, at); rests++ {
			s.run(1)
		}
		saved := s.b.EntityData(s.l.Level, at)
		age, _ := saved.Int64("Age")
		if exact, _ := saved.Bool("ExactTeleport"); !slices.Equal(s.news.events, []out.BlockEvent{beam}) || rests != gatewayRests+1 || age != gatewayShows+gatewayRests+1 || !exact {
			t.Errorf("beams %+v, a rest of %d ticks, saved %v", s.news.events, rests, saved)
		}

		s.b.SetEntityData(s.l.Level, at, nbt.NewCompound().Put("Age", int64(gatewayYoung-2)))
		s.run(1)
		c := s.l.world.Column(at.Chunk())
		for _, want := range []bool{false, true, false} {
			if c.Dirty = false; want {
				s.run(1)
			}
			if c.Dirty != want {
				age, _ := s.b.EntityData(s.l.Level, at).Int64("Age")
				t.Errorf("at an age of %d the chunk has to be saved: %t", age, c.Dirty)
			}
		}
	})
}

func TestBedsExplodeInTheNether(t *testing.T) {
	s := sceneOf(t, newScene(t).data, "minecraft:the_nether").floor()
	p := s.player()
	s.raw(p3(2, 1, 0), "white_bed[part=foot,facing=south]")
	s.raw(p3(2, 1, 1), "white_bed[part=head,facing=south]")
	if _, ok := s.b.BedAt(s.l.Level, p3(2, 1, 0)); ok {
		t.Error("there is a bed to sleep in")
	}
	if bed, ok := s.b.AnyBedAt(s.l.Level, p3(2, 1, 0)); !ok || bed.Head != p3(2, 1, 1) { // for a plugin that insists
		t.Errorf("there is no bed at all: %+v", bed)
	}
	p.click(p3(2, 1, 0), geom.Up)
	if s.crowd.blasts != 1 || len(p.slept) != 0 {
		t.Errorf("%d explosions", s.crowd.blasts)
	}
	s.put(p3(5, 1, 5), "respawn_anchor[charges=1]")
	p.stand(4.5, 1, 4.5, 0, 0)
	p.click(p3(5, 1, 5), geom.Up)
	if p.home != p3(5, 1, 5) {
		t.Errorf("home is %v", p.home)
	}
}

// Plugins are asked while the bed is still there. Nothing but the swing is seen of a bed that they spare.
func TestPluginsSpareBedsInTheNether(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, name := range []string{"white_bed", "straw_bed"} {
			if d.ID("minecraft:block", key.MC(name)) == registry.None {
				continue
			}
			for _, refuses := range []bool{true, false} {
				x := &rude{}
				s := sceneOf(t, d, "minecraft:the_nether", func(e *Env) { e.Listener = x }).floor()
				p := s.player()
				s.raw(p3(2, 1, 0), name+"[part=foot,facing=south]")
				s.raw(p3(2, 1, 1), name+"[part=head,facing=south]")
				foot, head, asked := s.l.get(p3(2, 1, 0)), s.l.get(p3(2, 1, 1)), 0
				x.do = func(what string, at Place, _ *entity.Entity) {
					if x.refuses = refuses && what == "Bursting"; what == "Bursting" {
						if asked++; at.Pos != p3(2, 1, 1) || at.State != head || s.l.get(at.Pos) != head {
							t.Errorf("%s: asked about %+v", name, at)
						}
					}
				}
				p.click(p3(2, 1, 0), geom.Up)
				if spared := s.l.get(p3(2, 1, 0)) == foot && s.l.get(p3(2, 1, 1)) == head; asked != 1 || spared != refuses || len(p.slept) != 0 {
					t.Errorf("%s: refused %t, asked %d times, and the bed is still there: %t", name, refuses, asked, spared)
				}
			}
		}
	})
}

// What a listener has put in the place of one half stays there.
func TestHalfABedDoesNotBurst(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, name := range []string{"white_bed", "straw_bed"} {
			if d.ID("minecraft:block", key.MC(name)) == registry.None {
				continue
			}
			x := &rude{}
			s := sceneOf(t, d, "minecraft:the_nether", func(e *Env) { e.Listener = x }).floor()
			s.raw(p3(2, 1, 0), name+"[part=foot,facing=south]")
			s.raw(p3(2, 1, 1), name+"[part=head,facing=south]")
			x.once("Bursting", func() { s.raw(p3(2, 1, 1), "stone") })
			s.player().click(p3(2, 1, 0), geom.Up)
			if s.expect(p3(2, 1, 1), "stone"); s.crowd.blasts != 0 {
				t.Errorf("half a %s bursts", name)
			}
		}
	})
}

// The foot breaks with pieces while the head bursts, and clients learn where the blow came from.
func TestPiecesOfBedsThatBurst(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for name, event := range map[string]string{"white_bed": "PARTICLES_AND_SOUND_DESTROY_BLOCK", "straw_bed": "PARTICLES_DESTROY_BLOCK"} {
			if d.ID("minecraft:block", key.MC(name)) == registry.None || d.LevelEvents[event].Number == 0 {
				continue
			}
			for _, at := range []geom.BlockPos{p3(2, 1, 0), p3(2, 1, 1)} {
				s := sceneOf(t, d, "minecraft:the_nether").floor()
				p := s.player()
				s.raw(p3(2, 1, 0), name+"[part=foot,facing=south]")
				s.raw(p3(2, 1, 1), name+"[part=head,facing=south]")
				foot := s.l.get(p3(2, 1, 0))
				p.click(at, geom.Up)
				if want := (out.WorldEvent{Code: d.LevelEvents[event], Pos: p3(2, 1, 0), Data: int32(foot)}); len(s.news.happens) != 1 || s.news.happens[0] != want {
					t.Errorf("%s clicked at %v: %+v, want %+v", name, at, s.news.happens, want)
				}
				if !p.swings() {
					t.Errorf("%s clicked at %v: no swing", name, at)
				}
				if name == "white_bed" && (s.crowd.burst == nil || *s.crowd.burst != block.Middle(p3(2, 1, 1))) {
					t.Errorf("%s clicked at %v: hurts from %v", name, at, s.crowd.burst)
				}
				if s.crowd.dropped[name] != 0 {
					t.Errorf("%s clicked at %v: the bed is an item, too", name, at)
				}
			}
		}
	})
}

// Whoever uses them is no killer, not even his own.
func TestNobodyIsToBlameForBedsAndAnchors(t *testing.T) {
	for where, what := range map[key.Key]string{"minecraft:the_nether": "white_bed[part=head,facing=south]", "minecraft:overworld": "respawn_anchor[charges=1]"} {
		s := sceneOf(t, newScene(t).data, where).floor()
		p := s.player()
		s.raw(p3(2, 1, 0), "white_bed[part=foot,facing=south]")
		s.raw(p3(2, 1, 1), what)
		p.click(p3(2, 1, 1), geom.Up)
		if _, ok := s.crowd.hurt["minecraft:bad_respawn_point"]; !ok || len(s.crowd.hurt) != 1 {
			t.Errorf("%s: the player is hurt by %v", what, s.crowd.hurt)
		}
	}
}

func TestLongChainsAreCut(t *testing.T) {
	r := &endless{}
	s := newScene(t, func(e *Env) { e.Listener, e.Chained = r, 5000 }).floor()
	r.scene = s
	s.b.hot = Updates
	s.put(p3(0, 1, 0), "stone")
	if r.calls == 0 || r.calls > 5000 {
		t.Errorf("the listener was called %d times", r.calls)
	}
	if s.l.updates.count != 0 || len(s.l.updates.stack) != 0 || len(s.l.updates.fresh) != 0 {
		t.Error("the queue is not empty")
	}
	for range 50 {
		s.put(p3(0, 1, 0), "glass")
		s.put(p3(0, 1, 0), "stone")
	}
	said := slices.DeleteFunc(*s.b.env.Log.(logs).warns, func(line string) bool { return !strings.Contains(line, "chained") })
	if len(said) != 1 {
		t.Errorf("warnings in one tick: %q", said)
	}
	// The next change works as always.
	r.scene = nil
	s.put(p3(0, 1, 0), "redstone_block")
	s.put(p3(1, 1, 0), "redstone_lamp")
	s.put(p3(5, 1, 0), "redstone_lamp")
	s.put(p3(6, 1, 0), "redstone_block")
	s.expect(p3(5, 1, 0), "redstone_lamp[lit=true]")
}

// endless changes a block again and again whenever it hears about a change.
type endless struct {
	Quiet
	scene *scene
	calls int
}

func (*endless) Wants() Frequent { return Updates }

func (e *endless) Updating(at Place, _ geom.BlockPos) bool {
	if e.scene != nil {
		e.calls++
		to := registry.State(e.scene.state("dirt"))
		if e.calls%2 == 0 {
			to = e.scene.state("sand")
		}
		e.scene.b.Set(at.Level, p3(0, 5, 0), to, true)
	}
	return true
}

// shield saves the blocks from every explosion.
type shield struct {
	Quiet
	blocks, asked int
}

func (h *shield) Exploding(b *Blast) bool {
	h.asked++
	h.blocks = len(b.Blocks)
	for _, p := range b.Blocks {
		if s, _ := b.Level.Blocks.Get(p); s == block.Air {
			h.blocks = -1
		}
	}
	return false
}

func TestForbiddenExplosionStillHurts(t *testing.T) {
	h := &shield{}
	s := newScene(t, func(e *Env) { e.Listener = h }).floor()
	s.crowd.add("cow", geom.Vec3{X: 2.5, Y: 1, Z: 0.5})
	s.b.Explode(s.l.Level, Explosion{At: geom.Vec3{X: 0.5, Y: 1.5, Z: 0.5}, Power: 4, Fire: true})
	s.expect(p3(0, 0, 0), "stone")
	if s.crowd.hurt["minecraft:explosion"] == 0 {
		t.Error("the cow is not hurt")
	}
	if h.blocks <= 0 {
		t.Errorf("the listener heard of %d blocks", h.blocks)
	}
}

// TestNobodyIsAskedAboutExplosionsThatBreakNothing, as on Paper, where mobs may not grief.
func TestNobodyIsAskedAboutExplosionsThatBreakNothing(t *testing.T) {
	h := &shield{}
	s := newScene(t, func(e *Env) { e.Listener = h }).floor()
	s.crowd.add("cow", geom.Vec3{X: 2.5, Y: 1, Z: 0.5})
	if !s.b.Explode(s.l.Level, Explosion{At: geom.Vec3{X: 0.5, Y: 1.5, Z: 0.5}, Power: 4, Spares: true}) || h.asked != 0 || s.crowd.hurt["minecraft:explosion"] == 0 {
		t.Errorf("the listener is asked %d times, the cow is hurt with %v", h.asked, s.crowd.hurt)
	}
	s.expect(p3(0, 0, 0), "stone")
}

func TestDropsOfExplosionsLieInHeaps(t *testing.T) {
	s := newScene(t).floor()
	s.fill(p3(-8, -8, -8), p3(8, 0, 8), "dirt")
	air := func() (n int32) {
		for x := int32(-8); x <= 8; x++ {
			for y := int32(-8); y <= 0; y++ {
				for z := int32(-8); z <= 8; z++ {
					if s.l.air(p3(x, y, z)) {
						n++
					}
				}
			}
		}
		return n
	}
	s.crowd.popped = 0
	s.b.Explode(s.l.Level, Explosion{At: geom.Vec3{X: 0.5, Y: 0.5, Z: 0.5}, Power: 4})
	n := air()
	if n < 50 || s.crowd.dropped["dirt"] != n {
		t.Errorf("%d blocks are gone, %v lie there", n, s.crowd.dropped)
	}
	if want := int(n+mostInHeap-1) / mostInHeap; s.crowd.popped != want {
		t.Errorf("%d stacks lie there, want %d", s.crowd.popped, want)
	}
	// What does not stack stays apart.
	heaps := s.l.pile(nil, pos{}, item.Stack{Item: 1, Count: 40})
	if heaps = s.l.pile(heaps, pos{}, item.Stack{Item: 1, Count: 3}); len(heaps) != 2 {
		t.Errorf("heaps %v", heaps)
	}
}

func TestPlayersEarnTheExperienceOfBlownBlocks(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.ID("minecraft:block", "minecraft:diamond_ore") == registry.None {
			t.Skip("no ores")
		}
		for _, c := range []struct {
			name, source, by, ore string
			drops, least, most    int32
		}{
			{"TNT of a player", "tnt", "player", "diamond_ore", 1, 27, 63},
			{"TNT of a player, no drops", "tnt", "player", "diamond_ore", 0, 0, 0},
			{"TNT of a cow", "tnt", "cow", "diamond_ore", 1, 0, 0},
			{"TNT of nobody", "tnt", "", "diamond_ore", 1, 0, 0},
			{"crystal hit by a player", "end_crystal", "player", "diamond_ore", 1, 0, 0},
			{"explosion of no being for a player", "", "player", "diamond_ore", 1, 0, 0},
			{"heart of a creaking", "tnt", "player", "creaking_heart[natural=true]", 1, 0, 0},
		} {
			s := sceneOf(t, d, "minecraft:overworld")
			s.fill(p3(-1, 0, -1), p3(1, 0, 1), c.ore)
			s.rules["minecraft:block_drops"] = c.drops
			x := Explosion{At: geom.Vec3{X: 0.5, Y: 2, Z: 0.5}, Power: 6, Decay: true}
			if c.source != "" {
				x.Source = s.crowd.add(c.source, x.At)
			}
			if c.by != "" {
				x.By = s.crowd.add(c.by, geom.Vec3{X: 40, Y: 2, Z: 0.5})
			}
			s.b.Explode(s.l.Level, x)
			s.expect(p3(0, 0, 0), "air")
			if n := s.crowd.points; n < c.least || n > c.most {
				t.Errorf("%s: %d points, want %d to %d", c.name, n, c.least, c.most)
			}
		}
	})
}

// The next blast is the deed of whoever is to blame for the first one.
func TestChainedTntKeepsItsOwner(t *testing.T) {
	for _, c := range []struct {
		source, by string
		same       bool
	}{{"tnt", "player", true}, {"tnt", "cow", true}, {"cow", "", true}, {"tnt", "", false}} {
		s := newScene(t).floor()
		s.put(p3(0, 1, 0), "tnt")
		x := Explosion{At: geom.Vec3{X: 2.5, Y: 1.5, Z: 0.5}, Power: 4, Source: s.crowd.add(c.source, geom.Vec3{X: 2.5, Y: 1, Z: 0.5})}
		want := x.Source.UUID
		if c.by != "" {
			x.By = s.crowd.add(c.by, geom.Vec3{X: 40, Y: 1, Z: 0.5})
			want = x.By.UUID
		}
		if !c.same {
			want = entity.UUID{}
		}
		s.b.Explode(s.l.Level, x)
		if len(s.l.bodies) != 1 {
			t.Fatalf("%d lit blocks of TNT", len(s.l.bodies))
		}
		if got := s.l.bodies[0].Logic.(*Primed).By; got != want {
			t.Errorf("%s of %q: the next one belongs to %v, want %v", c.source, c.by, got, want)
		}
	}
}

func TestLimitOfTnt(t *testing.T) {
	s := newScene(t, func(e *Env) { e.Settings = decided(func(set *Settings) { set.MostTNT = 10 }) }).floor()
	for x := range int32(5) {
		for z := range int32(5) {
			s.l.prime(p3(x, 20, z), nil, 1)
		}
	}
	for _, want := range []int{10, 20, 25} {
		if s.run(1); s.crowd.blasts != want {
			t.Fatalf("%d explosions, want %d", s.crowd.blasts, want)
		}
	}
}

func TestBurningArrowLightsTnt(t *testing.T) {
	s := newScene(t).floor()
	at := p3(0, 1, 0)
	arrow := s.crowd.add("arrow", block.Middle(at))
	for _, burns := range []bool{false, true} {
		s.put(at, "tnt")
		s.crowd.burning = burns
		s.b.Strike(s.l.Level, at, geom.Up, block.Middle(at), arrow)
		if lit := len(s.l.bodies) == 1; lit != burns || (s.name(at) == "air") != burns {
			t.Errorf("an arrow that burns: %t, lit TNT: %t, %s is left", burns, lit, s.name(at))
		}
	}
}

func TestStalactitesHurt(t *testing.T) {
	s := newScene(t).floor()
	s.put(p3(0, 12, 0), "stone")
	for y, form := range []string{"tip", "frustum", "base"} {
		s.raw(p3(0, 9+int32(y), 0), "pointed_dripstone[vertical_direction=down,thickness="+form+"]")
	}
	s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1, Z: 0.5})
	s.put(p3(0, 12, 0), "air")
	s.run(60)
	if n := s.crowd.hurt["minecraft:falling_stalactite"]; n < 6 || n > 40 {
		t.Errorf("the stalactite hurts with %v", n)
	}
}

// Since 26.4 clients are told of everything that breaks, but not of what a blast takes along.
func TestWhoHearsOfBrokenFire(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct {
			name, what string
			change     func(s *scene, at pos)
			before     bool // before 26.4
			since      bool
		}{
			{"torch without its block", "torch", func(s *scene, at pos) { s.put(block.Next(at, geom.Down), "air") }, true, true},
			{"fire without its block", "fire", func(s *scene, at pos) { s.put(block.Next(at, geom.Down), "air") }, false, true},
			{"torch in water", "torch", func(s *scene, at pos) { s.put(p3(at.X-1, at.Y, at.Z), "water") }, false, true},
			{"fire in water", "fire", func(s *scene, at pos) { s.put(p3(at.X-1, at.Y, at.Z), "water") }, false, true},
			{"grass in lava", "short_grass", func(s *scene, at pos) { s.put(p3(at.X-1, at.Y, at.Z), "lava") }, false, true},
			{"torch before a piston", "torch", func(s *scene, at pos) {
				s.put(p3(at.X-1, at.Y, at.Z), "piston[facing=east]")
				s.put(p3(at.X-2, at.Y, at.Z), "redstone_block")
			}, false, false},
			{"fire in a blast", "fire", func(s *scene, at pos) {
				s.b.Explode(s.l.Level, Explosion{At: geom.Vec3{X: 0.5, Y: 2.5, Z: 0.5}, Power: 2})
			}, false, false},
		} {
			s := sceneOf(t, d, "minecraft:overworld").floor()
			at := p3(0, 2, 0)
			ground := "netherrack"
			if d.ID("minecraft:block", "minecraft:"+key.Key(c.what)) == registry.None {
				continue
			}
			switch c.name {
			case "grass in lava":
				ground = "dirt"
			case "fire in a blast":
				ground = "bedrock"
			}
			s.fill(p3(-8, 1, -8), p3(8, 1, 8), "stone")
			s.put(p3(0, 1, 0), ground)
			s.put(at, c.what)
			was := s.l.get(at)
			s.news.happens = nil
			c.change(s, at)
			s.run(60)
			if s.l.get(at) == was {
				t.Fatalf("%s: it is still there", c.name)
			}
			told := slices.ContainsFunc(s.news.happens, func(m out.WorldEvent) bool {
				return m.Code == d.LevelEvents["PARTICLES_AND_SOUND_DESTROY_BLOCK"] && m.Pos == at && m.Data == int32(was)
			})
			if want := c.before && d.Version.Protocol < 779 || c.since && d.Version.Protocol >= 779; told != want {
				t.Errorf("%s: clients hear of it: %t", c.name, told)
			}
		}
	})
}

func TestExplosionsCountTheAirToo(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld")
		for _, spares := range []bool{false, true} {
			s.fill(p3(-8, -2, -8), p3(8, 0, 8), "dirt")
			s.fill(p3(-8, -3, -8), p3(8, -3, 8), "bedrock")
			s.b.Explode(s.l.Level, Explosion{At: geom.Vec3{X: 0.5, Y: 1.06125, Z: 0.5}, Power: 3, Spares: spares})
			if n := s.crowd.blast.Blocks; n < 250 { // the ground alone is about 100
				t.Errorf("spares blocks: %v, reaches %d of them", spares, n)
			}
			if broken := s.name(p3(0, 0, 0)) != "dirt"; broken == spares {
				t.Errorf("spares blocks: %v, the ground is broken: %v", spares, broken)
			}
		}
	})
}

// lookPlainly is uncovered without the look whether anything is there at all.
func (l *level) lookPlainly(from geom.Vec3, b geom.AABB) float64 {
	dx, dy, dz := 1/((b.Max.X-b.Min.X)*2+1), 1/((b.Max.Y-b.Min.Y)*2+1), 1/((b.Max.Z-b.Min.Z)*2+1)
	ox, oz := (1-math.Floor(1/dx)*dx)/2, (1-math.Floor(1/dz)*dz)/2
	seen, all := 0, 0
	for i := 0.0; i <= 1; i += dx {
		for j := 0.0; j <= 1; j += dy {
			for k := 0.0; k <= 1; k += dz {
				if !l.blocked(geom.Vec3{X: b.Min.X + (b.Max.X-b.Min.X)*i + ox, Y: b.Min.Y + (b.Max.Y-b.Min.Y)*j, Z: b.Min.Z + (b.Max.Z-b.Min.Z)*k + oz}, from) {
					seen++
				}
				all++
			}
		}
	}
	return float64(seen) / float64(all)
}

// Where nothing solid is near the lines, nobody has to follow them. Places and boxes often lie exactly on the borders of blocks, where a line touches what is beside it.
func TestOpenPlacesAreSeenWhole(t *testing.T) {
	s := newScene(t).floor()
	r := dice(12)
	for range 60 {
		s.put(p3(r.Int32N(17)-8, 1+r.Int32N(6), r.Int32N(17)-8), []string{"stone", "oak_slab", "oak_fence", "oak_slab[type=top]", "ladder[facing=north]", "short_grass"}[r.IntN(6)])
	}
	number := func(low, high float64) float64 {
		v := low + r.Float64()*(high-low)
		switch r.IntN(4) {
		case 0:
			return math.Floor(v)
		case 1:
			return math.Floor(v*16) / 16
		case 2:
			return math.Nextafter(math.Floor(v), []float64{-99, 99}[r.IntN(2)])
		}
		return v
	}
	open, whole := 0, 0
	for range 60000 {
		from := geom.Vec3{X: number(-8, 8), Y: number(0, 9), Z: number(-8, 8)}
		w, h := []float64{0.98, 0.25, 0.6, 1.9, 0.01, 1}[r.IntN(6)], []float64{0.98, 0.25, 1.8, 3, 0.5, 1}[r.IntN(6)]
		at := geom.Vec3{X: number(-8, 8), Y: number(0, 9), Z: number(-8, 8)}
		b := geom.AABB{Min: at, Max: geom.Vec3{X: at.X + w, Y: at.Y + h, Z: at.Z + w}}
		want := s.l.lookPlainly(from, b)
		if got, lines := s.l.exposure(from, b), s.l.uncovered(from, b); got != want || lines != want {
			t.Fatalf("from %v %v of %v is seen, want %v", from, got, b, want)
		}
		if want == 1 {
			whole++
		}
		if s.l.unhidden(from, b) {
			open++
		}
	}
	if open < 5000 || open > whole || whole > 50000 {
		t.Errorf("%d of 60000 boxes are seen whole, and %d of them have nothing around the lines: that is no good test", whole, open)
	}
}

// Explosions remember how much they see of a box, and look again as soon as a block has changed, however it did.
func TestExplosionsSeeWhatIsThere(t *testing.T) {
	s := newScene(t).floor()
	r := rand.New(rand.NewPCG(8, 9))
	from := []geom.Vec3{{X: 0.5, Y: 1.5, Z: 0.5}, {X: 2.25, Y: 1.0625, Z: -1.5}, {X: -3.5, Y: 2.5, Z: 0.5}}
	var boxes []geom.AABB
	for range 12 {
		at := geom.Vec3{X: math.Round(r.Float64()*40-20) / 4, Y: 1 + math.Round(r.Float64()*8)/4, Z: math.Round(r.Float64()*40-20) / 4}
		w, h := []float64{0.49, 0.3, 0.125}[r.IntN(3)], []float64{0.98, 1.8, 0.25}[r.IntN(3)]
		boxes = append(boxes, geom.AABB{Min: geom.Vec3{X: at.X - w, Y: at.Y, Z: at.Z - w}, Max: geom.Vec3{X: at.X + w, Y: at.Y + h, Z: at.Z + w}})
	}
	shares := map[float64]int{}
	remembered := 0
	for round := range 300 {
		for range 40 {
			f, b := from[r.IntN(len(from))], boxes[r.IntN(len(boxes))]
			if _, ok := s.l.views.seen[vantage{f, b}]; ok && s.l.views.edits == s.l.world.Edits() {
				remembered++
			}
			got, want := s.l.exposure(f, b), s.l.uncovered(f, b)
			if got != want {
				t.Fatalf("round %d: an explosion at %v sees %v of %v, a fresh look %v", round, f, got, b, want)
			}
			shares[got]++
		}
		p := p3(r.Int32N(9)-4, 1+r.Int32N(3), r.Int32N(9)-4)
		wall := []string{"stone", "air", "oak_slab", "air", "oak_fence"}[r.IntN(5)]
		switch round % 3 {
		case 0:
			s.put(p, wall)
		case 1:
			s.raw(p, wall) // as a plugin does it, past everything that blocks do
		case 2:
			s.l.set(p, s.state(wall), 0)
		}
	}
	if len(shares) < 6 || remembered < 1000 {
		t.Errorf("%d different shares were seen, %d looks were remembered: that is no good test", len(shares), remembered)
	}
	if len(s.l.views.seen) > mostViews {
		t.Errorf("%d views are remembered, more than %d", len(s.l.views.seen), mostViews)
	}
}

// The speeds were measured on the official servers, after a fall of three blocks.
func TestLitTNTOnSlime(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		want := map[string]float64{"1.21.11": -0.18109, "26.1.2": -0.18109, "26.2": -0.18362, "26.3": -0.18362, "26.4.1": -0.18362}[d.Version.Name]
		if want == 0 {
			t.Skip("not measured")
		}
		s := sceneOf(t, d, "minecraft:overworld").floor()
		s.put(p3(0, 1, 0), "slime_block")
		e := s.crowd.Spawn(nil, s.b.known.primed, geom.Vec3{X: 0.5, Y: 5, Z: 0.5}, geom.Vec3{}, &Primed{Fuse: 60, State: s.b.known.tnt})
		s.b.Track(s.l.Level, e)
		for i := 0; i < 40 && !e.Body.OnGround; i++ {
			s.run(1)
		}
		if got := e.Body.Vel.Y; math.Abs(got-want) > 1e-5 {
			t.Errorf("it is thrown back with %.5f, not %.5f", got, want)
		}
	})
}
