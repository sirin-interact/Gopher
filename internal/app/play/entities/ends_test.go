package entities

import (
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// endsHere is the border of the recordings, 40.5 wide around 0.3 0.7. In whole blocks it goes from -20 to 21.
var endsHere = entity.Border{West: -19.95, North: -19.55, East: 20.55, South: 20.95}

// bounded gives all levels a border, which tests may move.
func (b *lab) bounded() *entity.Border {
	ends := endsHere
	b.env.Edges = func(*tick.Level) (west, north, east, south float64) {
		return ends.West, ends.North, ends.East, ends.South
	}
	b.findEnds(nil)
	return &ends
}

// wherever runs f with the small version, and with all versions where their data is there.
func wherever(t *testing.T, f func(t *testing.T, b *lab)) {
	t.Run("small version", func(t *testing.T) {
		b := newLabWith(t, entitytest.New(), nil)
		b.blocks.Fill(-48, 63, -48, 48, 63, 48, "stone")
		f(t, b)
	})
	everyVersion(t, f)
}

func (b *lab) throw(name string, x float64, speed geom.Vec3) *entity.Entity {
	at := geom.Vec3{X: x, Y: 70, Z: 0.5}
	if name == "item" {
		return b.DropItem(b.level, at, speed, b.stack("stone", 1), 1000)
	}
	return b.load(b.t.(*testing.T), name, at, "Motion", doubles(speed), "NoGravity", int8(1))
}

func TestBorderStopsEntities(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.bounded()
		for name, want := range map[string]float64{"item": 20.875, "pig": 20.55, "pillager": 20.7, "oak_boat": 20.3125, "minecart": 20.51, "hopper_minecart": 20.51, "experience_orb": 20.75} {
			e := b.throw(name, 19.5, geom.Vec3{X: 3})
			if b.pass(5); math.Abs(e.Body.Pos.X-want) > 1e-3 {
				t.Errorf("%s stops at %v, want %v", name, e.Body.Pos.X, want)
			}
			b.exit(e, entity.Discarded)
		}
		e := b.throw("vex", 19.5, geom.Vec3{X: 3})
		if b.pass(1); e.Body.Pos.X < 21.5 {
			t.Errorf("a vex, which flies through everything, stops at %v", e.Body.Pos.X)
		}
	})
}

func TestBorderStopsCartsOnRails(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.bounded()
		b.blocks.Fill(10, 64, 0, 30, 64, 0, "powered_rail[shape=east_west,powered=true]")
		for _, name := range []string{"minecart", "furnace_minecart"} {
			e := b.load(t, name, geom.Vec3{X: 16.5, Y: 64.0625, Z: 0.5}, "Motion", doubles(geom.Vec3{X: 0.4}))
			farthest := 0.
			for range 80 {
				b.pass(1)
				farthest = max(farthest, e.Body.Pos.X)
			}
			if math.Abs(farthest-20.51) > 1e-3 {
				t.Errorf("a %s gets to %v", name, farthest)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestBorderStopsWhatPlayersSteer(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		ends := b.bounded()
		p, _ := b.join("Anna", 18.5, 64, 2.5)
		for name, wall := range map[string]float64{"oak_boat": 20.3125, "horse": 20.3018} {
			var e *entity.Entity
			if name == "horse" {
				e, _ = b.tamely(name, 19.5, 0.5)
			} else {
				e = b.launch(name, 19.5, 64, 0.5)
			}
			equal(t, name+": carries", b.Mount(p.Entity, e), true)
			for e.Body.Pos.X < wall-1e-3 {
				if b.pass(1); !b.ride(p, min(wall-e.Body.Pos.X, 0.1), 0, 0) {
					t.Fatalf("a %s is held at %v already", name, e.Body.Pos.X)
				}
			}
			b.pass(1)
			equal(t, name+": along the border", b.ride(p, 0, 0, 0.1), true)
			b.pass(1)
			equal(t, name+": through the border", b.ride(p, 0.4, 0, 0), false)
			ends.East = 40
			b.pass(1)
			equal(t, name+": after the border has grown", b.ride(p, 0.4, 0, 0), true)
			ends.East = endsHere.East
			b.exit(e, entity.Discarded)
		}
	})
}

func TestBorderMoves(t *testing.T) {
	wherever(t, func(t *testing.T, b *lab) {
		ends := b.bounded()
		e := b.throw("pig", 19.5, geom.Vec3{X: 3})
		b.pass(1)
		inside := e.Body.Pos.X
		ends.East = 40
		e.Body.Vel = geom.Vec3{X: 3}
		e.Next = e.Body
		if b.pass(1); math.Abs(inside-20.55) > 1e-6 || e.Body.Pos.X < 23 {
			t.Errorf("it came to %v, and to %v after the border had grown", inside, e.Body.Pos.X)
		}
		ends.East = 10
		e.Body.Vel = geom.Vec3{X: 1}
		e.Next = e.Body
		before := e.Body.Pos.X
		if b.pass(1); e.Body.Pos.X < before+.5 {
			t.Errorf("whoever is outside is held at %v", e.Body.Pos.X)
		}
	})
}

func TestItemsInTheBorderAreStuck(t *testing.T) {
	wherever(t, func(t *testing.T, b *lab) {
		b.bounded()
		for x, stuck := range map[float64]bool{20.86: false, 20.95: true, 21.4: true, 21.54: true, 21.56: false, 23: false, -19.86: false, -20.3: true, -20.94: true, -20.96: false} {
			e := b.throw("item", x, geom.Vec3{})
			e.Set(b.known.noGravity, true)
			if b.pass(1); (e.Body.Vel.X != 0 || e.Body.Vel.Z != 0 || e.Body.Vel.Y != 0) != stuck {
				t.Errorf("an item at %v moves with %v", x, e.Body.Vel)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestSpidersClimbTheBorder(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.bounded()
		for _, c := range []struct {
			name  string
			slick bool
			climb bool
		}{{"spider", false, true}, {"cave_spider", false, true}, {"zombie", false, false}, {"spider", true, false}, {"cave_spider", true, false}} {
			b.rooms[0].set.SlickBorder = c.slick
			e, m := b.put(c.name, 19.5, 64, 0.5)
			highest := 64.
			for range 60 {
				m.mind.want = steering{to: geom.Vec3{X: 30, Y: 64, Z: 0.5}, pace: 1, on: true}
				b.pass(1)
				highest = max(highest, e.Body.Pos.Y)
				if e.Body.Pos.X > 21 {
					t.Fatalf("%s got through", c.name)
				}
			}
			if (highest > 65.5) != c.climb {
				t.Errorf("%s gets up to %v, without climbing: %v", c.name, highest, c.slick)
			}
			b.exit(e, entity.Discarded)
		}
		// Walls of blocks are still for climbing.
		b.blocks.Fill(10, 64, -3, 10, 70, 3, "stone")
		e, m := b.put("spider", 8.5, 64, 0.5)
		highest := 64.
		for range 60 {
			m.mind.want = steering{to: geom.Vec3{X: 30, Y: 64, Z: 0.5}, pace: 1, on: true}
			b.pass(1)
			highest = max(highest, e.Body.Pos.Y)
		}
		if highest < 65.5 {
			t.Errorf("a spider gets up a wall to %v", highest)
		}
	})
}

func TestNobodyAppearsOutside(t *testing.T) {
	count := func(ends *entity.Border) (inside, outside int) {
		b, _ := newPlain(t)
		b.populate(0, 20)
		b.nightfall()
		if ends != nil {
			b.env.Edges = func(*tick.Level) (west, north, east, south float64) {
				return ends.West, ends.North, ends.East, ends.South
			}
			b.findEnds(nil)
		}
		b.appearFor(200)
		half := entity.Border{West: 0, North: 0, East: herdRegionsX * 32, South: 1e6}
		for e := range b.rooms[0].ents.All() {
			if isPlayer(e) {
				continue
			}
			if half.Holds(blockAt(e.Body.Pos)) {
				inside++
			} else {
				outside++
			}
		}
		return inside, outside
	}
	if in, out := count(nil); in == 0 || out == 0 {
		t.Fatalf("without a border %d appear on one side and %d on the other", in, out)
	}
	if in, out := count(&entity.Border{West: 0, North: 0, East: herdRegionsX * 32, South: 1e6}); in == 0 || out != 0 {
		t.Errorf("%d appeared inside and %d outside", in, out)
	}
}

func TestNoVisitorsOutside(t *testing.T) {
	for _, v := range versions {
		b, p := newVisitorLab(t, v, &testSky{darkness: night})
		b.setPlace(p.Entity, geom.Vec3{X: 5.5, Y: 70, Z: -7.5}, geom.Rot{})
		b.rules.difficulty = hard
		b.env.Rested = func(*Player) int64 { return 1 << 50 }
		ends := b.bounded()
		inside := len(b.visitorTries(300, b.phantomsCome))
		ends.East = -100
		ends.West = -200
		if b.findEnds(nil); inside == 0 {
			t.Errorf("%s: no phantoms with a border far away", v)
		}
		if n := len(b.visitorTries(300, b.phantomsCome)); n != 0 {
			t.Errorf("%s: phantoms came %d times outside", v, n)
		}
		r, zombie := b.rooms[b.level.Index], b.Types.ID("minecraft:zombie")
		if _, _, ok := b.visitorSpot(r, zombie, 3, 3, 1); ok {
			t.Errorf("%s: there is a place for a trader outside", v)
		}
		*ends = endsHere
		b.findEnds(nil)
		if _, _, ok := b.visitorSpot(r, zombie, 3, 3, 1); !ok {
			t.Errorf("%s: there is no place for a trader inside", v)
		}
	}
}

// An end portal is between 3/8 and 3/4 of its block high. The heights and speeds were tried on the official servers, too.
func TestEndPortalsLeaveWhatLiesBelow(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		feels := &bobberFeels{asks: b.data.ID("minecraft:block", "minecraft:end_portal")}
		b.SetFeeling(feels)
		b.blocks.Fill(-3, 63, -3, 3, 63, 3, "obsidian")
		b.blocks.Fill(-3, 64, -3, 3, 64, 3, "end_portal")
		for _, c := range []struct {
			height, down float64
			want         bool
		}{
			{0, 0, false}, {0.12, 0, false}, {0.14, 0, true}, {0.74, 0, true}, {0.75, 0, false},
			{0.9, 0.4, true}, {0.9, 0.9, true}, {2, 2, true}, {3, 3, true}, {0.9, -0.1, false}, // the way of the whole tick counts
		} {
			e := b.DropItem(b.level, geom.Vec3{X: 0.5, Y: 64 + c.height, Z: 0.5}, geom.Vec3{Y: -c.down}, b.stack("stone", 1), 1000)
			e.Set(b.known.noGravity, true)
			feels.inside = nil
			if b.pass(1); (len(feels.inside) > 0) != c.want {
				t.Errorf("%v above the ground and %v down in a tick: %d calls", c.height, c.down, len(feels.inside))
			}
			b.Erase(e, Erased)
		}

		// Nothing is below a portal that hangs in the air.
		b.blocks.Fill(-3, 60, -3, 3, 63, 3, "air")
		for _, down := range []float64{0.3, 1, 1.3, 3} {
			e := b.DropItem(b.level, geom.Vec3{X: 0.5, Y: 64.8, Z: 0.5}, geom.Vec3{Y: -down}, b.stack("stone", 1), 1000)
			feels.inside = nil
			b.pass(3)
			if len(feels.inside) == 0 || feels.inside[0].Y+0.25 <= 64 || e.Body.Pos.Y > 64 {
				t.Errorf("with %v down in a tick it is noticed at %v, and at %v after 3 ticks", down, feels.inside, e.Body.Pos.Y)
			}
			b.Erase(e, Erased)
		}
	})
}

// A pearl stops in the portal, not above it, however fast it falls and wherever its ticks begin and end.
func TestPearlsFallIntoEndPortals(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		feels := &bobberFeels{asks: b.data.ID("minecraft:block", "minecraft:end_portal")}
		b.SetFeeling(feels)
		b.blocks.Fill(-3, 63, -3, 3, 63, 3, "obsidian")
		b.blocks.Fill(-3, 64, -3, 3, 64, 3, "end_portal")
		for i := range 60 {
			feels.inside = nil
			pearl := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:ender_pearl"), At: geom.Vec3{X: 0.5, Y: 66 + float64(i)/20, Z: 0.5}, Way: geom.Vec3{Y: -1}, Force: float32(i%4)/2 + 0.1})
			for n := 0; n < 60 && len(feels.inside) == 0 && alive(pearl); n++ {
				b.pass(1)
			}
			if len(feels.inside) == 0 || !inEndPortal(geom.BlockPos{Y: 64}, feels.inside[0].Y, feels.inside[0].Y+0.25) {
				t.Errorf("a pearl from %v is noticed at %v", 66+float64(i)/20, feels.inside)
			}
			if alive(pearl) {
				b.Erase(pearl, Erased)
			}
		}
	})
}

// TestJumpsEndAtTheBorder has a border that is so close that most jumps would lead outside.
func TestJumpsEndAtTheBorder(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		west, east := 1., 16.
		b.env.Edges = func(*tick.Level) (float64, float64, float64, float64) { return west, west, east, east }
		later, latest := b.data.Version.Data >= version263, b.data.Version.Data > version263
		for _, edge := range []float64{1, 0.5} {
			west, east = edge, edge+15
			b.pass(1)
			outside, onEdge, hangs := 0, 0, 0
			for range 200 {
				e, _ := b.put("enderman", 8.5, 64, 8.5)
				if b.flees(e) {
					x, z := e.Body.Pos.X, e.Body.Pos.Z
					gap := min(x-west, east-x, z-west, east-z)
					if gap < 0 {
						outside++
					} else if gap < 1e-4 {
						onEdge++
					} else if gap < 0.3 {
						hangs++
					}
				}
				b.exit(e, entity.Discarded)
			}
			equal(t, "some land outside", outside > 0, !later)
			equal(t, "some land right on the edge", onEdge > 0, later && (!latest || edge == 0.5))
			if latest && edge == 1 {
				equal(t, "bodies that reach into the border", hangs, 0)
			}
		}
	})
}

func TestEatersStayWithinTheBorder(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.env.Edges = func(*tick.Level) (float64, float64, float64, float64) { return 5, 5, 12, 12 }
		b.pass(1)
		p, _ := b.join("Anna", 8.5, 64, 8.5)
		outside := 0
		for range 40 {
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 8.5, Y: 64, Z: 8.5}})
			b.scatter(p.Entity, 16)
			if at := p.Body.Pos; at.X < 5 || at.X > 12 || at.Z < 5 || at.Z > 12 {
				outside++
			}
		}
		equal(t, "some land outside", outside > 0, b.data.Version.Data < version263)
	})
}

func TestChorusFruitEndsBelowTheRoof(t *testing.T) {
	b := newMeadow(t, nil)
	b.rooms[0].Dim.Logical = 70 - b.rooms[0].Dim.MinY // as below the roof of the nether
	b.blocks.Fill(-20, 69, -20, 20, 69, 20, "stone")
	b.blocks.Fill(-20, 81, -20, 20, 81, 20, "stone")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	for _, x := range []struct {
		name string
		y    float64
	}{{"in the hall", 64}, {"on its roof", 70}, {"far above", 82}} {
		for range 50 {
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: x.y, Z: 0.5}})
			if b.scatter(p.Entity, 16); p.Body.Pos.Y < 64 || p.Body.Pos.Y >= 65 {
				t.Fatalf("who eats %s ends at %g", x.name, p.Body.Pos.Y)
			}
		}
	}
	b.blocks.Fill(-20, 64, -20, 20, 68, 20, "stone")
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 70, Z: 0.5}})
	b.scatter(p.Entity, 16)
	equal(t, "on solid stone", p.Body.Pos, geom.Vec3{X: 0.5, Y: 70, Z: 0.5})
}

func TestChorusFruitEndsBelowTheTopOfTheWorld(t *testing.T) {
	b := newMeadow(t, nil)
	top := b.rooms[0].Dim.MinY + b.rooms[0].Dim.Height()
	b.rooms[0].Dim.Logical = b.rooms[0].Dim.Height()
	b.blocks.Fill(-20, top-9, -20, 20, top-9, 20, "stone")
	b.blocks.Fill(-20, top-1, -20, 20, top-1, 20, "stone")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	for range 50 {
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: float64(top), Z: 0.5}})
		b.scatter(p.Entity, 16)
		equal(t, "height of the place", math.Floor(p.Body.Pos.Y), float64(top-8))
	}
}

func TestFoxesEndBelowTheRoof(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.rooms[0].Dim.Logical = 70 - b.rooms[0].Dim.MinY
		b.blocks.Fill(-20, 69, -20, 20, 69, 20, "stone")
		fox, _ := b.put("fox", 0.5, 64, 0.5)
		for range 50 {
			b.Move(fox, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
			if b.foxVanishes(fox, 16); fox.Body.Pos.Y < 64 || fox.Body.Pos.Y >= 65 {
				t.Fatalf("a fox ends at %v", fox.Body.Pos)
			}
		}
	})
}

func TestChorusFruitLeavesATrail(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.hold(p, "chorus_fruit", 1)
		b.UseItem(p, false)
		b.pass(31)
		b.quiet()
		b.pass(1)
		_, known := b.data.LevelEvents["PARTICLES_CONSUME_EFFECT_TELEPORT"]
		equal(t, "versions with a trail", known, b.data.Version.Data >= version263)
		equal(t, "trails", b.events("PARTICLES_CONSUME_EFFECT_TELEPORT"), map[bool]int{true: 1}[known])
		equal(t, "sight of the jump", b.shown("TELEPORT"), 1)
		sounds := b.soundsOf("item.chorus_fruit.teleport")
		equal(t, "sounds of the jump", len(sounds), 1)
		equal(t, "where it is heard", sounds[0].At, p.Body.Pos)
		if x, ok := last[*out.WorldEvent](b.audience.near); ok {
			way := geom.BlockPos{X: x.Data>>16&255 - 127, Y: x.Data>>8&255 - 127, Z: x.Data&255 - 127}
			equal(t, "where the trail starts", x.Pos, geom.BlockPos{Y: 64})
			equal(t, "where the trail ends", geom.BlockPos{X: x.Pos.X + way.X, Y: x.Pos.Y + way.Y, Z: x.Pos.Z + way.Z}, blockAt(p.Body.Pos))
		}
	})
}

// detour sends everybody who teleports to a place of its own.
type detour struct {
	Quiet
	to Place
}

func (c *detour) Teleporting(_ *entity.Entity, to *Place, _ string) bool {
	*to = c.to
	return true
}

func TestPluginsSendEatersElsewhere(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		c := &detour{}
		b.env.Listener = c
		trail := b.data.Version.Data >= version263
		for _, x := range []struct {
			name  string
			to    Place
			trail bool
		}{
			{"near", Place{Level: b.level, Pos: geom.Vec3{X: 9.5, Y: 64, Z: -5.5}}, trail}, {"far", Place{Level: b.level, Pos: geom.Vec3{X: 300.5, Y: 64, Z: 0.5}}, false},
			{"behind", Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: -300.5}}, false}, {"in another world", Place{Level: b.addLevel("minecraft:the_end", 1), Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}}, false},
		} {
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
			c.to = x.to
			b.quiet()
			b.scatter(p.Entity, 16)
			equal(t, x.name, p.Body.Pos, x.to.Pos)
			equal(t, x.name+": trails", b.events("PARTICLES_CONSUME_EFFECT_TELEPORT") > 0, x.trail)
			sounds := b.soundsOf("item.chorus_fruit.teleport")
			equal(t, x.name+": sounds", len(sounds), 1)
			equal(t, x.name+": where it is heard", sounds[0].At, x.to.Pos)
		}
	})
}
