package entities

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/path"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// inEverySky runs a test on a meadow of each version that has a type.
func inEverySky(t *testing.T, name string, f func(t *testing.T, b *lab, sky *testSky)) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			sky := &testSky{}
			if b := newPackLab(t, version, sky); b.has(key.MC(name)) {
				f(t, b, sky)
			}
		})
	}
}

// twice saves a being, loads that and saves it again.
func (b *lab) skyTwice(e *entity.Entity) (saved *nbt.Compound, again *entity.Entity) {
	b.t.Helper()
	saved = b.Save(e)
	again, err := b.Load(saved.Clone())
	if err != nil {
		b.t.Fatal(err)
	}
	if other := b.Save(again); !nbt.Equal(saved, other) {
		b.t.Errorf("changes when it is saved twice:\n%s\n%s", nbt.Format(saved), nbt.Format(other))
	}
	return saved, again
}

// newSkies is a pack lab with a real world: a plain of grass up to y 63.
func newSkies(t *testing.T, version string, sky *testSky) *lab {
	b, _ := newSkiesOn(t, version, sky)
	return b
}

func newSkiesOn(t *testing.T, version string, sky *testSky) (*lab, world.Slots) {
	b := newPackLab(t, version, sky)
	arena, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { arena.Close() })
	states, err := world.NewStates(b.data)
	if err != nil {
		t.Fatal(err)
	}
	dim := &world.Dimension{Key: "minecraft:overworld", Type: b.data.ID("minecraft:dimension_type", "minecraft:overworld"), MinY: -64, Sections: 24, SkyLight: true}
	if err := dim.Bind(arena, states); err != nil {
		t.Fatal(err)
	}
	w := world.New(dim)
	for x := int32(-3); x < 3; x++ {
		for z := int32(-3); z < 3; z++ {
			if err := w.Add(dim.NewColumn(geom.ChunkPos{X: x, Z: z})); err != nil {
				t.Fatal(err)
			}
		}
	}
	b.level = &tick.Level{Dim: dim, Blocks: w}
	b.AddLevel(b.level)
	b.place(-48, 62, -48, 47, 63, 47, "grass_block")
	b.light(64)
	return b, arena
}

func (b *lab) skyEvent(name string) bool {
	return slices.ContainsFunc(b.audience.near, func(m out.Message) bool {
		x, ok := m.(*out.WorldEvent)
		return ok && x.Code == b.data.LevelEvents[name]
	})
}

func (b *lab) skySound(name string) *out.Sound {
	for _, m := range b.audience.near {
		if x, ok := m.(*out.Sound); ok && x.Name == key.MC(name) {
			return x
		}
	}
	return nil
}

func (b *lab) skyBy(p *Player) Source {
	return Source{Type: b.Damage(playerAttack).Type, By: p.Entity, Direct: p.Entity}
}

func TestBats(t *testing.T) {
	inEverySky(t, "bat", func(t *testing.T, b *lab, sky *testSky) {
		b.blocks.Fill(-8, 70, -8, 8, 70, 8, "stone")
		b.join("Far", 40.5, 64, 40.5)
		p, _ := b.join("Anna", 12.5, 64, 0.5)
		c := nbt.NewCompound().Put("id", "minecraft:bat").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 69.2, Z: 0.5})).Put("BatFlags", int8(1))
		e, err := b.Load(c)
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Enter(e, b.level); err != nil {
			t.Fatal(err)
		}
		x, slot := e.Logic.(*Mob).Nature.(*Bat), b.Types.Of(e.Type, "Bat", "DATA_ID_FLAGS")
		b.pass(100)
		equal(t, "hangs", [2]bool{x.Hangs, e.Flag(slot, 1)}, [2]bool{true, true})
		near(t, "top of its head", e.Body.Pos.Y+float64(e.Body.Size.Height), 70)
		near(t, "way", flat(e, e), 0)
		b.skyTwice(e)

		b.audience.near = nil
		b.setPlace(p.Entity, geom.Vec3{X: 3.5, Y: 68, Z: 0.5}, geom.Rot{})
		p.SetFlag(b.known.flags, flagInvisible, true)
		b.pass(5)
		equal(t, "hangs next to somebody invisible", x.Hangs, true)
		p.SetFlag(b.known.flags, flagInvisible, false)
		b.pass(1)
		equal(t, "hangs next to a player", [2]bool{x.Hangs, e.Flag(slot, 1)}, [2]bool{false, false})
		equal(t, "takes off", b.skyEvent("SOUND_BAT_LIFTOFF"), true)
		b.setPlace(p.Entity, geom.Vec3{X: 12.5, Y: 64, Z: 0.5}, geom.Rot{})
		from := e.Body.Pos
		b.until("it is elsewhere", 100, func() bool { return between(from, e.Body.Pos) > 4 })
		b.setPlace(e, geom.Vec3{X: 0.5, Y: 84, Z: 0.5}, geom.Rot{})
		x.flies, x.to = true, geom.BlockPos{X: 0, Y: 60, Z: 0}
		fallen := 0.0
		for range 200 {
			b.pass(1)
			fallen = max(fallen, e.Logic.(*Mob).Fallen)
		}
		equal(t, "counts its way down as a fall", fallen > 0.5, false)

		x.Hangs = true
		b.setPlace(e, geom.Vec3{X: 0.5, Y: 69.1, Z: 0.5}, geom.Rot{})
		b.pass(5)
		equal(t, "hangs again", x.Hangs, true)
		b.blocks.Put(0, 70, 0, "air")
		b.pass(1)
		equal(t, "hangs from nothing", x.Hangs, false)
		x.Hangs = true
		b.Hurt(e, b.Damage(anything), 1)
		equal(t, "hangs after a hit", x.Hangs, false)
	})
}

// A bat flies to a place that is rather close, until it is 2 blocks from the middle of that block.
// Bats that nobody is near rest, and hang in the air meanwhile.
func TestRestingBatsStayUp(t *testing.T) {
	b := drowsyLab(t, "26.4.1")
	b.join("Anna", 91, 64, 0.5)
	e, m := b.put("bat", 0.5, 74, 0.5)
	b.pass(200)
	equal(t, "rests", b.rests(m), true)
	at := e.Body.Pos.Y
	b.pass(400)
	equal(t, "height", e.Body.Pos.Y, at)
}

func TestWhereBatsFly(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("bat", 0.5, 80, 0.5)
	x := m.Nature.(*Bat)
	flies := func(y float64, to int32) (stays, rises bool) {
		b.setPlace(e, geom.Vec3{X: 0.5, Y: y, Z: 0.5}, geom.Rot{})
		b.SetVelocity(e, geom.Vec3{})
		aim := geom.BlockPos{Y: to}
		x.flies, x.to = true, aim
		b.pass(1)
		return x.to == aim, e.Body.Vel.Y > -0.06
	}
	close, picked := 0, 0
	for range 2000 {
		flies(80, 80)
		if picked++; x.to.X >= -1 && x.to.X <= 1 {
			close++
		}
	}
	if share := float64(close) / float64(picked); math.Abs(share-19.0/49) > 0.05 {
		t.Errorf("%.2f of them close by", share)
	}
	for y, want := range map[float64][2]float64{78.4: {1, 1}, 78.6: {0, 0.5}, 82.4: {0, 0.5}, 82.6: {1, 0}} {
		kept, up := 0.0, 0.0
		for range 600 {
			stays, rises := flies(y, 80)
			if stays {
				kept++
				if rises {
					up++
				}
			}
		}
		if math.Abs(kept/600-want[0]) > 0.08 || want[0] == 1 && math.Abs(up/kept-want[1]) > 0.01 {
			t.Errorf("at %v: keeps its place in %.2f, rises in %.2f of them", y, kept/600, up/kept)
		}
	}
	for y, want := range map[float64]bool{80.05: true, 80.15: false} {
		b.setPlace(e, geom.Vec3{X: 0.5, Y: y, Z: 0.5}, geom.Rot{})
		for stays := false; !stays; {
			b.setPlace(e, geom.Vec3{X: 0.5, Y: y, Z: 0.5}, geom.Rot{})
			b.SetVelocity(e, geom.Vec3{})
			x.flies, x.to = true, geom.BlockPos{X: 4, Y: 80}
			b.pass(1)
			stays = x.to == geom.BlockPos{X: 4, Y: 80}
		}
		equal(t, "rises", e.Body.Pos.Y > y, want)
	}
}

// The head of a bat follows its body slowly, but never stays behind by more than others turn it.
func TestBatsTurnTheirHeads(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 0.5)
	e, _ := b.put("bat", 0.5, 80, 0.5)
	most := float32(0)
	for range 2000 {
		b.pass(1)
		most = max(most, between180(e.Body.HeadYaw-e.Body.Rot.Yaw))
	}
	if most < 60 || most > mostHeadTurn+0.01 {
		t.Errorf("its head is up to %v degrees aside", most)
	}
}

func TestBatsKeepToThemselves(t *testing.T) {
	for name, takes := range map[string]bool{"bat": false, "chicken": true} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.join("Anna", 20.5, 64, 0.5)
		e, m := b.put(name, 0.4, 64, 0.5)
		m.kind = &species{hooks: hooks{eludes: m.kind.eludes}}
		cow, k := b.put("cow", 0.5, 64, 0.5)
		k.kind = &species{}
		b.pass(5)
		equal(t, name+" pushes", cow.Body.Pos.X != 0.5, takes)
		b.exit(cow, entity.Discarded)
		cart := b.Launch(b.level, b.Types.ID("minecraft:minecart"), geom.Vec3{X: -0.5, Y: 64, Z: 0.5}, 0)
		b.setPlace(e, cart.Body.Pos, geom.Rot{})
		b.SetVelocity(cart, geom.Vec3{X: 0.3})
		for range 20 {
			b.pass(1)
			b.tickVehicles(nil)
		}
		equal(t, name+" rides", e.Vehicle == cart.ID, takes)
	}
}

func TestBatsFindARoost(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.blocks.Fill(-5, 64, -5, 5, 70, 5, "stone")
	b.blocks.Fill(-4, 64, -4, 4, 69, 4, "air")
	b.join("Anna", 30.5, 64, 0.5)
	var hung int
	for range 5 {
		e, m := b.put("bat", 0.5, 66, 0.5)
		for range 12000 {
			b.pass(1)
			if p := e.Body.Pos; p.Y < 64 || p.Y > 69.2 || math.Abs(p.X-0.5) > 4.5 || math.Abs(p.Z-0.5) > 4.5 {
				t.Fatalf("a bat got through the wall to %v", p)
			}
			if m.Nature.(*Bat).Hangs {
				hung++
				break
			}
		}
		b.exit(e, entity.Discarded)
	}
	equal(t, "bats that hang", hung, 5)
}

// What the official server does with bats that hang below these blocks.
func TestWhereBatsHang(t *testing.T) {
	inEverySky(t, "bat", func(t *testing.T, b *lab, _ *testSky) {
		b.join("Anna", 30.5, 64, 0.5)
		e, m := b.put("bat", 0.5, 69.1, 0.5)
		for name, want := range map[string]bool{
			"stone": true, "packed_ice": true, "slime_block": true, "oak_slab[type=double]": true, "soul_sand": true, "spawner": true, "melon": true,
			"glass": false, "tinted_glass": false, "ice": false, "oak_leaves": false, "sea_lantern": false, "glowstone": false, "redstone_block": false,
			"observer": false, "piston": false, "copper_grate": false, "beacon": false, "tnt": false, "oak_slab[type=top]": false, "dirt_path": false,
		} {
			b.place(0, 70, 0, 0, 70, 0, name)
			b.setPlace(e, geom.Vec3{X: 0.5, Y: 69.1, Z: 0.5}, geom.Rot{})
			m.Nature.(*Bat).Hangs = true
			b.pass(1)
			equal(t, "hangs below "+name, m.Nature.(*Bat).Hangs, want)
		}
	})
}

func TestBatsLeaveNothing(t *testing.T) {
	inEverySky(t, "bat", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, _ := b.put("bat", 2.5, 64, 0.5)
		b.Hurt(e, b.skyBy(p), 100)
		b.pass(25)
		items, points := b.things()
		equal(t, "left", [2]int{len(items), int(points + p.XP.Total)}, [2]int{0, 0})
		equal(t, "is led", b.Lead(e, p.Entity), false)
	})
}

func TestBatsSqueak(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("bat", 2.5, 64, 0.5)
	calls := func() (n int) {
		for range 1000 {
			b.audience.near = nil
			b.call(e, "ambient")
			if x, ok := last[*out.Sound](b.audience.near); ok {
				n++
				if x.Volume != 0.1 || x.Pitch < 0.759 || x.Pitch > 1.141 {
					t.Fatalf("volume %v and pitch %v", x.Volume, x.Pitch)
				}
			}
		}
		return n
	}
	equal(t, "calls in the air", calls(), 1000)
	m.Nature.(*Bat).Hangs = true
	if n := calls(); n < 1000/batSqueaks-60 || n > 1000/batSqueaks+60 {
		t.Errorf("%d calls of 1000 while it hangs", n)
	}
}

func TestWhereBatsAppear(t *testing.T) {
	for _, version := range versions {
		b := newSkies(t, version, &testSky{})
		w, at := &b.workers[0], geom.BlockPos{X: 0, Y: 64, Z: 0}
		w.enter(b.Entities, b.rooms[0])
		often := func(ground string) (n int) {
			b.place(0, 63, 0, 0, 63, 0, ground)
			b.look(b.rooms[0])
			for i := range 1000 {
				if batAppears(w, dice(i), at) {
					n++
				}
			}
			return n
		}
		b.env.Sky.(*testSky).darkness = 15
		equal(t, "below the sky", often("stone"), 0)
		c := b.level.Blocks.Column(at.Chunk())
		lit := func(glow uint8) {
			var levels world.Levels
			for i := range levels {
				levels[i] = glow<<4 | glow
			}
			i := int(at.Y-c.Dim.MinY)>>4 + 1
			if err := errors.Join(c.SetLevels(world.Sky, i, world.Uniform(false)), c.SetLevels(world.Glow, i, &levels)); err != nil {
				t.Fatal(err)
			}
		}
		for light, want := range map[uint8]int{0: 1000, 1: 750, 2: 500, 3: 250, 4: 0, 9: 0} {
			lit(light)
			if n := often("deepslate"); n < want-60 || n > want+60 {
				t.Errorf("%s: %d of 1000 at light %d, want %d", version, n, light, want)
			}
		}
		lit(0)
		equal(t, "on dirt", often("dirt"), 0)
	}
}

func TestPhantomSizes(t *testing.T) {
	inEverySky(t, "phantom", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, size := range []int32{0, 1, 5, 20, 64} {
			for _, name := range []string{"size", "Size"} {
				e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:phantom").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 80, Z: 0.5})).Put(name, size).Put("AX", int32(3)).Put("AY", int32(90)).Put("AZ", int32(-4)))
				if err != nil {
					t.Fatal(err)
				}
				m := e.Logic.(*Mob)
				near(t, "width", float64(e.Body.Size.Width), 0.9+0.135*float64(size))
				near(t, "height", float64(e.Body.Size.Height), 0.5+0.075*float64(size))
				damage := float32(6 + size)
				if size == 0 {
					damage = 2
				}
				equal(t, "damage", b.hitsFor(e, m, p.Entity), damage)
				shown, _ := e.Meta[b.Types.Of(e.Type, "Phantom", "ID_SIZE")].(int32)
				equal(t, "shown size", shown, size)
				equal(t, "anchor", m.Nature.(*Phantom).Anchor, geom.BlockPos{X: 3, Y: 90, Z: -4})
				b.skyTwice(e)
			}
		}
		e := b.Spawn(b.level, b.Types.ID("minecraft:phantom"), geom.Vec3{X: 0.5, Y: 80, Z: 0.5}, Naturally)
		equal(t, "size of a new one", e.Logic.(*Mob).Nature.(*Phantom).Size, int32(0))
		equal(t, "its damage", b.hitsFor(e, e.Logic.(*Mob), p.Entity), float32(2))
		m := e.Logic.(*Mob)
		m.Nature.(*Phantom).Size = 5
		m.SetBase(b.known.attackDamage, 12)
		equal(t, "damage that somebody has set", b.hitsFor(e, m, p.Entity), float32(12))
		b.skyTwice(e)
	})
}

func TestPhantomsSwoop(t *testing.T) {
	inEverySky(t, "phantom", func(t *testing.T, b *lab, sky *testSky) {
		sky.darkness = night
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.join("Low", 3.5, 64, 0.5)
		b.blocks.Fill(-1, 66, -1, 1, 66, 1, "stone")
		b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: 67, Z: 0.5}, geom.Rot{})
		e, m := b.put("phantom", 0.5, 95, 0.5)
		x := m.Nature.(*Phantom)
		b.pass(phantomFirst - 2)
		equal(t, "its target right after its birth", m.mind.target, 0)
		b.until("it has a target", 6, func() bool { return m.mind.target != 0 })
		equal(t, "its target is the highest", m.mind.target, p.ID)
		b.until("it swoops", phantomWaits+2, func() bool { return x.swoops })
		if s := b.skySound("entity.phantom.swoop"); s == nil || s.Volume != phantomLoud || s.ID == registry.None {
			t.Errorf("sound %v", s)
		}
		b.until("it bites", 200, func() bool { return p.Health < 20 })
		bitten := e.Age
		equal(t, "health", p.Health, float32(18))
		equal(t, "bite", b.skyEvent("SOUND_PHANTOM_BITE"), true)
		equal(t, "swoops on", x.swoops, false)
		b.until("it swoops again", 100, func() bool { return x.swoops })
		equal(t, "ticks until it swoops again", e.Age-bitten, 72)
		equal(t, "health of the other", b.players[1].Health, float32(20))
	})
}

// They find those who are at most 64 blocks away, and not more than 16 blocks and half of their own width beside them.
func TestPhantomsFindWhoIsBelow(t *testing.T) {
	inEverySky(t, "phantom", func(t *testing.T, b *lab, sky *testSky) {
		sky.darkness = night
		b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("phantom", 0.5, 92, 0.5)
		x := m.Nature.(*Phantom)
		b.pass(1)
		for _, size := range []int32{0, 20} {
			x.Size = size
			b.resize(e, m)
			most := 16 + float64(e.Body.Size.Width)/2
			for _, c := range []struct {
				x, y, z float64
				finds   bool
			}{
				{most - 0.05, 20, 0.05 - most, true}, {0.05 - most, 20, 0, true}, {most + 0.05, 20, 0, false}, {0, 20, -most - 0.05, false}, {0, 20, most + 0.05, false},
				{0, 63.9, 0, true}, {0, 64.1, 0, false}, {10, 63.5, 0, false},
			} {
				x.looks, e.Age = 0, 100
				b.setPlace(e, geom.Vec3{X: 0.5 + c.x, Y: 64 + c.y, Z: 0.5 + c.z}, geom.Rot{})
				th := b.skyThought(e)
				th.w.space = b.rooms[0].space
				if found := phantomHunts(1).begin(th); found != c.finds {
					t.Errorf("a phantom of size %d that is %v, %v, %v away finds somebody: %v, want %v", size, c.x, c.y, c.z, found, c.finds)
				}
			}
		}
	})
}

// Up to 26.3 a phantom that touches somebody around a corner bites, although it sees nobody.
func TestPhantomsBiteThroughCorners(t *testing.T) {
	inEverySky(t, "phantom", func(t *testing.T, b *lab, sky *testSky) {
		sky.darkness = night
		p, _ := b.join("Anna", 0.69, 64, 0.31)
		b.blocks.Fill(0, 64, -1, 0, 67, -1, "stone")
		b.blocks.Fill(1, 64, 0, 1, 67, 0, "stone")
		e, m := b.put("phantom", 1.46, 64.8, -0.46)
		x := m.Nature.(*Phantom)
		b.pass(1)
		b.setPlace(e, geom.Vec3{X: 1.46, Y: 64.8, Z: -0.46}, geom.Rot{})
		bites := func() bool {
			e.Age, m.mind.target, x.dives, x.swoops = 0, p.ID, true, true
			th := b.skyThought(e)
			th.w.space = b.rooms[0].space
			phantomActs(th)
			return slices.ContainsFunc(m.deeds, func(d deed) bool { return d.other == p.ID })
		}
		equal(t, "bites through a corner", bites(), b.data.Version.Data <= phantomWalls)
		b.blocks.Fill(0, 64, -1, 1, 67, 0, "air")
		m.deeds = m.deeds[:0]
		equal(t, "bites without walls", bites(), true)
	})
}

func TestPhantomsBurn(t *testing.T) {
	inEverySky(t, "phantom", func(t *testing.T, b *lab, sky *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.SetMode(p, Creative)
		e, m := b.put("phantom", 0.5, 90, 0.5)
		sky.darkness = night
		b.pass(200)
		equal(t, "burns at night", m.Fire > 0, false)
		equal(t, "hunts in creative mode", m.mind.target, entity.ID(0))
		sky.darkness = 0
		b.until("it burns", 400, func() bool { return m.Fire > 0 })
		b.blocks.Fill(-40, 80, -40, 40, 105, 40, "water")
		b.pass(400)
		equal(t, "drowns", alive(e) && m.Air > 0, true)
		b.SetHealth(e, 20)
		b.Hurt(e, b.skyBy(p), 100)
		b.pass(25)
		_, points := b.things()
		equal(t, "experience", points+p.XP.Total, int32(5))
	})
}

// tamed puts a parrot of a player into the world.
func (b *lab) skyTamed(p *Player, x, y, z float64) (*entity.Entity, *Parrot) {
	b.t.Helper()
	e, m := b.put("parrot", x, y, z)
	b.t.Helper()
	if !b.befriend(e, m, p) {
		b.t.Fatal("cannot be tamed")
	}
	return e, m.Nature.(*Parrot)
}

func TestParrots(t *testing.T) {
	inEverySky(t, "parrot", func(t *testing.T, b *lab, _ *testSky) {
		p, c := b.join("Anna", 0.5, 64, 0.5)
		q, other := b.join("Ben", 1.5, 64, 0.5)
		looks := map[int32]int{}
		for range 200 {
			e := b.Spawn(b.level, b.Types.ID("minecraft:parrot"), geom.Vec3{X: 30.5, Y: 64, Z: 0.5}, Summoned)
			look, _ := e.Extra.Int32("Variant")
			equal(t, "shown look", e.Meta[b.Types.Of(e.Type, "Parrot", "DATA_VARIANT_ID")], any(look))
			looks[look]++
			b.exit(e, entity.Discarded)
		}
		equal(t, "looks", len(looks), 5)

		e, x := b.skyTamed(p, 2.5, 64, 0.5)
		m := e.Logic.(*Mob)
		equal(t, "sits after it was tamed", x.Sits, false)
		equal(t, "has a love life", m.kind.breeds, false)
		b.hold(p, "stick", 1)
		equal(t, "click of the off hand", b.Interact(p, e, Touch{Off: true}), false)
		equal(t, "click", b.Interact(p, e, Touch{}), true)
		equal(t, "sits", x.Sits, true)
		b.Interact(q, e, Touch{})
		equal(t, "obeys only its owner", x.Sits, true)
		b.hold(p, "wheat_seeds", 2)
		equal(t, "click with seeds", b.Interact(p, e, Touch{}), true)
		equal(t, "seeds left", p.Inventory.Get(p.Held).Count, int32(2))
		equal(t, "gets up", x.Sits, false)
		b.mark(e, "TamableAnimal", "DATA_FLAGS_ID", int8(sitting|belonging))
		b.pass(1)
		equal(t, "sits because a plugin says so", x.Sits, true)
		b.skyTwice(e)
		b.Hurt(e, b.skyBy(q), 1)
		b.pass(1)
		equal(t, "sits after it was hurt", x.Sits, false)

		c.got, other.got = nil, nil
		b.SetHealth(e, 6)
		b.Die(e)
		message, _ := last[*out.SystemChat](c.got)
		equal(t, "dies of the last hit", strings.Contains(nbt.Format(message.Text.Value), "death.attack.player"), true)
		b.SetHealth(e, 6)
		m.pause = 0

		c.got = nil
		b.hold(q, "cookie", 2)
		equal(t, "click with a cookie", b.Interact(q, e, Touch{}), true)
		equal(t, "cookies left", q.Inventory.Get(q.Held).Count, int32(1))
		equal(t, "dead", m.Dead(), true)
		equal(t, "poison", m.Effect(b.known.poison), int32(1))
		equal(t, "by a player", m.byPlayer, true)
		message, told := last[*out.SystemChat](c.got)
		equal(t, "names what did it", strings.Contains(nbt.Format(message.Text.Value), "death.attack.player"), true)
		_, others := last[*out.SystemChat](other.got)
		equal(t, "messages", [2]bool{told, others}, [2]bool{true, false})
	})
}

func TestParrotsAreTamed(t *testing.T) {
	inEverySky(t, "parrot", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		food := b.data.Tags[itemTypes][parrotFood]
		if len(food) < 4 {
			t.Fatalf("%d kinds of seeds", len(food))
		}
		for _, id := range food {
			equal(t, "poison", b.data.Tagged(itemTypes, parrotPoison, id), false)
		}
		const tries = 3000
		tame := 0
		for i := range tries {
			e, m := b.put("parrot", 1.5, 64, 0.5)
			p.Inventory.Set(p.Held, b.stack("wheat_seeds", 1))
			if i%100 == 0 {
				p.Inventory.Set(p.Held, item.Stack{Item: food[i/100%len(food)], Count: 1})
			}
			b.Interact(p, e, Touch{})
			equal(t, "seeds left", p.Inventory.Get(p.Held).Count, int32(0))
			if m.Nature.(*Parrot).Owner == p.UUID {
				tame++
			}
			b.exit(e, entity.Discarded)
		}
		if want, spread := tries/10.0, math.Sqrt(tries*0.1*0.9); math.Abs(float64(tame)-want) > 4*spread {
			t.Errorf("%d of %d are tame", tame, tries)
		}
	})
}

func (b *lab) shoulders(p *Player) (looks [2]int32, taken int) {
	for i, x := range shoulders {
		looks[i], _ = p.Meta[b.Types.Slot("Player", x.field)].(int32)
		if c, _ := p.Kept().Compound(x.saved); c.Len() > 0 {
			taken++
		}
	}
	return looks, taken
}

// perch puts a parrot on a shoulder of a player.
func (b *lab) perch(p *Player, look int32) {
	b.t.Helper()
	e, _ := b.skyTamed(p, p.Body.Pos.X, p.Body.Pos.Y, p.Body.Pos.Z)
	e.Extra.Put("Variant", look)
	e.Age = parrotStays
	for range 5 {
		b.pass(1)
		b.turnShoulders()
	}
	if alive(e) {
		b.t.Fatal("not on a shoulder")
	}
}

func TestParrotsOnShoulders(t *testing.T) {
	inEverySky(t, "parrot", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.turnShoulders()
		looks, taken := b.shoulders(p)
		equal(t, "empty", looks, [2]int32{-1, -1})
		equal(t, "nobody there", taken, 0)
		e, x := b.skyTamed(p, 0.5, 64, 0.5)
		e.Age, x.Sits = parrotStays, true
		b.pass(20)
		equal(t, "stays where it was told to", alive(e), true)
		b.exit(e, entity.Discarded)

		b.perch(p, 3)
		looks, _ = b.shoulders(p)
		equal(t, "left first", looks, [2]int32{3, -1})
		p.Fallen = 2
		b.turnShoulders()
		_, taken = b.shoulders(p)
		equal(t, "stays for a moment", taken, 1)
		p.Fallen = 0
		b.perch(p, 1)
		looks, taken = b.shoulders(p)
		equal(t, "then right", looks, [2]int32{3, 1})
		equal(t, "both", taken, 2)
		third, _ := b.skyTamed(p, 0.5, 64, 0.5)
		third.Age = parrotStays
		b.pass(20)
		equal(t, "no room for a third", alive(third), true)
		b.exit(third, entity.Discarded)

		q, _ := b.join("Ben", 20.5, 64, 0.5)
		loaded, _ := b.skyTamed(q, 20.5, 64, 0.5)
		loaded.Age = parrotStays
		hen, _ := b.put("chicken", 20.5, 64, 0.5)
		equal(t, "mounted", b.Mount(hen, loaded), true)
		for range 50 {
			b.pass(1)
			b.setPlace(q.Entity, loaded.Body.Pos, geom.Rot{})
		}
		equal(t, "stays while somebody rides it", alive(loaded), true)
		b.exit(loaded, entity.Discarded)
		for name, change := range map[string]func(e *entity.Entity){
			"while it rides itself": func(e *entity.Entity) {
				b.Mount(e, b.Launch(b.level, b.Types.ID("minecraft:oak_boat"), e.Body.Pos, 0))
			},
			"on a lead":             func(e *entity.Entity) { b.Lead(e, q.Entity) },
			"right after it landed": func(e *entity.Entity) { e.Age = 0 },
		} {
			e, _ := b.skyTamed(q, 20.5, 64, 0.5)
			e.Age = parrotStays
			change(e)
			for range parrotStays / 2 {
				b.pass(1)
				b.setPlace(q.Entity, e.Body.Pos, geom.Rot{})
			}
			equal(t, name, alive(e), true)
			b.exit(e, entity.Discarded)
		}

		again := b.NewPlayer(p.UUID, "Anna", &testInventory{s: b.Entities}, Survival)
		b.LoadPlayer(again, b.SavePlayer(p).Clone())
		b.Leave(p)
		b.Join(again, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
		b.pass(30)
		b.turnShoulders()
		looks, taken = b.shoulders(again)
		equal(t, "after joining again", looks, [2]int32{3, 1})
		equal(t, "both are still there", taken, 2)
		equal(t, "none in the world", len(b.of("parrot")), 0)
	})
}

func TestParrotsTalkOnShoulders(t *testing.T) {
	inEverySky(t, "parrot", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		const ticks = 80_000
		var calls, creepers, mistakes int
		listen := func(times int, does func()) {
			calls, creepers, mistakes = 0, 0, 0
			for range times {
				b.quiet()
				does()
				for _, m := range b.audience.near {
					x, ok := m.(*out.Sound)
					if !ok || !strings.HasPrefix(string(x.Name), "minecraft:entity.parrot.") {
						continue
					}
					switch {
					case x.Name == "minecraft:entity.parrot.ambient" && x.Volume == 1:
						calls++
					case x.Name == "minecraft:entity.parrot.imitate.creeper" && x.Volume == 0.7:
						creepers++
					case strings.HasPrefix(string(x.Name), "minecraft:entity.parrot.imitate.") && x.Volume == 1:
						mistakes++
					default:
						t.Fatalf("sound %+v", x)
					}
					if x.Source != sourcePlayers || x.Pitch < 0.8 || x.Pitch > 1.2 {
						t.Fatalf("sound %+v", x)
					}
				}
			}
		}
		hear := func() { listen(ticks, func() { b.turnShoulders() }) }
		between := func(what string, n, least, most int) {
			if n < least || n > most {
				t.Errorf("%s: %d, not from %d to %d", what, n, least, most)
			}
		}
		hear()
		equal(t, "calls without a parrot", calls+creepers+mistakes, 0)
		b.perch(p, 3)
		hear()
		between("calls", calls, 300, 500) // one in 200 ticks
		equal(t, "creepers that are not there", creepers, 0)
		listen(40_000, func() { b.shoulderSings(p) })
		between("mistakes", mistakes, 15, 75) // one of 1000 calls
		e, m := b.put("creeper", 5.5, 64, 0.5)
		m.Still = true
		hear()
		between("calls next to a creeper", calls, 130, 270)
		between("creepers", creepers, 130, 270)
		e.Set(b.known.silent, true)
		hear()
		equal(t, "a silent creeper", creepers, 0)
		e.Set(b.known.silent, false)
		b.rules.difficulty = peaceful
		b.pass(1)
		hear()
		equal(t, "monsters in a peaceful world", creepers+mistakes, 0)
		parrot, _ := p.data.Compound(shoulders[0].saved)
		parrot.PutBool("Silent", true)
		hear()
		equal(t, "calls of a silent parrot", calls+creepers+mistakes, 0)
	})
}

func TestParrotsLeaveShoulders(t *testing.T) {
	for _, x := range []struct {
		name  string
		does  func(b *lab, p *Player)
		stays bool
	}{
		{"nothing", func(*lab, *Player) {}, true},
		{"a small fall", func(_ *lab, p *Player) { p.Fallen = shoulderFall }, true},
		{"a fall", func(_ *lab, p *Player) { p.Fallen = shoulderFall + 0.01 }, false},
		{"a hit", func(b *lab, p *Player) { b.Hurt(p.Entity, b.Damage(anything), 1) }, false},
		{"water", func(b *lab, _ *Player) { b.blocks.Put(0, 64, 0, "water") }, false},
		{"powder snow", func(b *lab, _ *Player) { b.blocks.Put(0, 64, 0, "powder_snow") }, false},
		{"flying", func(b *lab, p *Player) {
			b.SetMode(p, Creative)
			p.Abilities.Flying = true
		}, false},
		{"creative mode", func(b *lab, p *Player) { b.SetMode(p, Creative) }, true},
		{"watching", func(b *lab, p *Player) { b.SetMode(p, Spectator) }, false},
		{"gliding", func(b *lab, p *Player) {
			p.Inventory.Set(inventorySlots[Chest], b.stack("elytra", 1))
			p.wear(b.Entities)
			b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: 80, Z: 0.5}, geom.Rot{})
			p.Body.OnGround = false
			p.SetFlag(b.known.flags, flagGliding, true)
		}, false},
		{"sleep", func(_ *lab, p *Player) { p.sleeps = true }, false},
		{"fire", func(_ *lab, p *Player) { p.Fire = 20 }, false},
		{"lava", func(b *lab, _ *Player) { b.blocks.Put(0, 64, 0, "lava") }, false},
		{"death", func(b *lab, p *Player) { b.Kill(p.Entity) }, false},
	} {
		t.Run(x.name, func(t *testing.T) {
			b := newPackLab(t, "26.4.1", &testSky{})
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			b.perch(p, 2)
			b.perch(p, 4)
			b.pass(shoulderRests)
			x.does(b, p)
			b.tickPlayers(&tick.Tick{})
			b.turnShoulders()
			_, taken := b.shoulders(p)
			equal(t, "stay", taken == 2, x.stays)
			equal(t, "all are somewhere", taken+len(b.of("parrot")), 2)
			for _, e := range b.of("parrot") {
				equal(t, "owner", e.Logic.(*Mob).Nature.(*Parrot).Owner, p.UUID)
			}
		})
	}
}

func TestEngineRunsShouldersAndVisitors(t *testing.T) {
	b, slots := newSkiesOn(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.perch(p, 2)
	b.pass(shoulderRests)
	p.sleeps = true
	pool := work.NewPool(1)
	defer pool.Close()
	e := tick.New(tick.Options{Clock: noWait(), Pool: pool, Plugins: &fake.Plugins{}, Slots: slots, Online: func() int { return 1 }, Log: testLog{t}})
	e.AddLevel(b.level)
	b.Install(e, 1)
	done := 0
	e.AddEnd(system{"count", func(*tick.Tick) {
		if done++; done == 2 {
			e.Stop("done")
		}
	}})
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	equal(t, "parrots that have left a shoulder", len(b.of("parrot")), 1)
	equal(t, "somebody counts the days until a trader comes", len(b.visits) > 0 && b.visits[0].trader != arrivals{}, true)
}

// skyless is a listener that lets nothing appear.
type skyless struct{ Listener }

func (skyless) Spawning(*entity.Entity, *tick.Level, Reason) bool { return false }

func TestParrotsStayWhenSomebodyObjects(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.perch(p, 2)
	b.pass(shoulderRests)
	was := b.env.Listener
	b.env.Listener = skyless{was}
	p.Abilities.Flying = true
	for range 2 * shoulderRests {
		b.pass(1)
		b.turnShoulders()
	}
	_, taken := b.shoulders(p)
	equal(t, "stays up", [2]int{taken, len(b.of("parrot"))}, [2]int{1, 0})
	b.env.Listener = was
	b.pass(shoulderRests)
	b.turnShoulders()
	_, taken = b.shoulders(p)
	equal(t, "leaves", [2]int{taken, len(b.of("parrot"))}, [2]int{0, 1})
}

// skyMidst is a listener that does something while a being appears.
type skyMidst struct {
	Listener
	does func()
}

func (x skyMidst) Spawning(*entity.Entity, *tick.Level, Reason) bool {
	x.does()
	return true
}

func TestParrotsStayWithTheirPlayer(t *testing.T) {
	for name, does := range map[string]func(b *lab, p *Player){
		"it is sent away":      func(b *lab, p *Player) { b.Leave(p) },
		"it is somewhere else": func(b *lab, p *Player) { b.Move(p.Entity, Place{Level: b.rooms[1].Level, Pos: p.Body.Pos}) },
	} {
		t.Run(name, func(t *testing.T) {
			b := newPackLab(t, "26.4.1", &testSky{})
			b.addLevel("minecraft:the_end", 1)
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			q, _ := b.join("Ben", 20.5, 64, 0.5)
			b.perch(p, 2)
			b.perch(q, 2)
			b.pass(shoulderRests)
			p.Fallen, q.Fallen = 2, 2
			was := b.env.Listener
			b.env.Listener = skyMidst{was, func() {
				b.env.Listener = was
				does(b, p)
			}}
			b.turnShoulders()
			_, taken := b.shoulders(p)
			_, other := b.shoulders(q)
			equal(t, "with its player, with the other one and in the world", [3]int{taken, other, len(b.of("parrot"))}, [3]int{1, 0, 1})
		})
	}
}

// A plugin that hears of one parrot may set another one on somebody whose turn is later in the same tick.
func TestParrotForSomebodyElse(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	q, _ := b.join("Ben", 20.5, 64, 0.5)
	b.perch(p, 2)
	c, was := p.Perched(0), b.env.Listener
	b.pass(shoulderRests)
	p.Fallen = 2
	b.env.Listener = skyMidst{was, func() {
		b.env.Listener = was
		q.Perch(0, c)
	}}
	b.turnShoulders()
	looks, taken := b.shoulders(q)
	equal(t, "the other shoulder", [2]int32{looks[0], int32(taken)}, [2]int32{2, 1})
}

func TestSkiesComeBack(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	e, _ := b.put("parrot", 0.5, 64, 0.5)
	e.Body.Vel = geom.Vec3{X: 1}
	saved := b.Save(e)
	at := geom.Vec3{X: 3, Y: 70, Z: 3}
	again := b.skyReturns(b.level, at, saved)
	equal(t, "place and speed", [2]geom.Vec3{again.Body.Pos, again.Body.Vel}, [2]geom.Vec3{at, {}})
	equal(t, "shares its id with the other one", again.UUID == e.UUID, false)
	b.exit(e, entity.Discarded)
	equal(t, "keeps its id", b.skyReturns(b.level, at, saved).UUID, e.UUID)
	equal(t, "the file", nbt.Equal(saved, b.Save(e)), true)
}

func TestParrotsSit(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, x := b.skyTamed(p, 3.5, 64, 0.5)
	const sits = 1 << 3
	x.Sits = true
	b.pass(2)
	goals := &e.Logic.(*Mob).mind.goals
	equal(t, "sits", *goals&sits != 0, true)
	x.Sits = false
	b.pass(2)
	hunter, _ := b.put("zombie", 1.5, 64, 0.5)
	b.Hurt(p.Entity, Source{Type: b.Damage("minecraft:mob_attack").Type, By: hunter}, 1)
	x.Sits = true
	b.pass(2)
	equal(t, "sits while its owner is attacked", *goals&sits != 0, false)
	b.exit(hunter, entity.Discarded)
	b.pass(2)
	equal(t, "sits afterwards", *goals&sits != 0, true)
	b.blocks.Fill(2, 60, -2, 6, 66, 2, "water")
	b.setPlace(e, geom.Vec3{X: 4.5, Y: 61, Z: 0.5}, geom.Rot{})
	e.Logic.(*Mob).kind, *goals = &species{goals: []goal{parrotSits(0)}}, 0
	b.pass(3)
	equal(t, "sits in water", *goals != 0, false)
}

func TestParrotsFleeUpwards(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	up := 0
	for range 40 {
		e, m := b.put("parrot", 5.5, 74, 0.5)
		b.Hurt(e, b.skyBy(p), 1)
		b.pass(4)
		if m.mind.goal.Y >= 74 {
			up++
		}
		b.exit(e, entity.Discarded)
	}
	if up < 32 {
		t.Errorf("only %d of 40 flee upwards", up)
	}
}

func TestParrotsLikeTrees(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 0.5)
	b.blocks.Fill(-30, 66, -30, 30, 66, 30, "oak_leaves")
	ways, trees := 0, 0
	for range 4 { // one alone would get too far away from Anna
		e, m := b.put("parrot", 0.5, 67, 0.5)
		m.kind = &species{goals: []goal{parrotStroll(4, 1)}, costs: path.Airy, hooks: hooks{roams: flies, wings: parrotKind().wings}}
		was := geom.Vec3{}
		for range 1500 {
			b.pass(1)
			if m.mind.goal == was {
				continue
			}
			was = m.mind.goal
			if ways++; was.Y == 67 {
				trees++
			}
			b.setPlace(e, geom.Vec3{X: 0.5, Y: 68, Z: 0.5}, geom.Rot{})
		}
		b.exit(e, entity.Discarded)
	}
	if ways < 10 || trees*2 < ways {
		t.Errorf("%d of %d ways to a branch", trees, ways)
	}
}

// They fly to the first branch around them, stop a block before it, and come down again when nothing is below them there.
func TestWhichBranchParrotsTake(t *testing.T) {
	for at, want := range map[geom.BlockPos]geom.BlockPos{
		{X: 1, Y: 67}:        {Y: 69}, // beside them, so they go up the edge
		{X: 1, Y: 64, Z: -5}: {X: 1, Y: 66, Z: -3},
	} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.join("Anna", 0.5, 64, 10.5)
		b.blocks.Fill(at.X, at.Y, at.Z, at.X+4, at.Y+1, at.Z+4, "oak_leaves")
		e, m := b.put("parrot", 0.5, 64, 0.5)
		m.kind = &species{goals: []goal{parrotStroll(4, 1)}, costs: path.Airy, hooks: hooks{roams: flies, wings: parrotKind().wings}}
		b.until("it flies off", 2000, func() bool { return len(m.mind.way) > 0 })
		if end := m.mind.way[len(m.mind.way)-1]; end != want {
			t.Errorf("to %v, want %v", end, want)
		}
		b.exit(e, entity.Discarded)
	}
}

func TestParrotsJoinOthers(t *testing.T) {
	for name, want := range map[string]bool{"cow": true, "zombie": true, "enderman": true, "parrot": false} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.join("Anna", 0.5, 64, 20.5)
		e, m := b.put("parrot", 0.5, 66, 0.5)
		m.kind = &species{goals: []goal{parrotJoins(5, 1)}, costs: path.Airy, hooks: hooks{roams: flies, wings: parrotKind().wings}}
		o, k := b.put(name, 6.5, 65, 0.5)
		k.Still = true
		b.pass(300)
		equal(t, "joins a "+name, between(e.Body.Pos, o.Body.Pos) < 4*4, want)
	}
}

func TestShouldersCostNothing(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	for i := range 50 {
		b.join(fmt.Sprint(i), float64(i), 64, 0.5)
	}
	b.turnShoulders()
	if n := testing.AllocsPerRun(20, func() { b.turnShoulders() }); n > 5 {
		t.Errorf("%v allocations for 50 players without parrots", n)
	}
}

func TestParrotsFlap(t *testing.T) {
	for name, x := range map[string]struct {
		pace   float64
		change func(b *lab, e *entity.Entity)
		want   int
	}{
		"flying":   {0.1, func(*lab, *entity.Entity) {}, 2},
		"slowly":   {0.02, func(*lab, *entity.Entity) {}, 0},
		"hovering": {0, func(*lab, *entity.Entity) {}, 0},
		"far from everybody": {0.1, func(b *lab, _ *entity.Entity) {
			b.setPlace(b.players[0].Entity, geom.Vec3{X: 25.5, Y: 64, Z: 0.5}, geom.Rot{})
		}, 0},
		"in water": {0.1, func(b *lab, _ *entity.Entity) { b.blocks.Fill(-2, 64, -2, 2, 72, 2, "water") }, 0},
		"in a boat": {0.1, func(b *lab, e *entity.Entity) {
			b.Mount(e, b.Launch(b.level, b.Types.ID("minecraft:oak_boat"), geom.Vec3{X: 0.5, Y: 66, Z: 0.5}, 0))
		}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			b := newPackLab(t, "26.4.1", &testSky{})
			b.join("Anna", 5.5, 64, 0.5)
			e, m := b.put("parrot", 0.5, 66, 0.5)
			x.change(b, e)
			m.kind = &species{voice: "parrot", hooks: hooks{roams: flies, wings: &wings{light: true}, moved: parrotFlown}}
			for range 20 { // 2 blocks at most
				e.Body.Vel = geom.Vec3{X: x.pace}
				b.pass(1)
			}
			equal(t, "flaps", b.heard("minecraft:entity.parrot.fly"), x.want)
		})
	}
}

func TestParrotsImitate(t *testing.T) {
	inEverySky(t, "parrot", func(t *testing.T, b *lab, _ *testSky) {
		names := map[key.Key]bool{}
		for _, name := range b.data.Reg[sounds].Keys {
			if of, ok := strings.CutPrefix(string(name), "minecraft:entity.parrot.imitate."); ok {
				names[name] = true
				if of != "ender_dragon" && !b.has(key.MC(of)) {
					t.Errorf("%s imitates nobody", name)
				}
			}
		}
		equal(t, "frostbite", names["minecraft:entity.parrot.imitate.frostbite"], b.has("minecraft:frostbite"))
		b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("parrot", 0.5, 64, 4.5)
		m.kind = &species{act: m.kind.act, voice: "parrot"}
		spider, k := b.put("cave_spider", 3.5, 64, 4.5)
		k.Still = true
		heard := 0
		for range 16_000 {
			b.quiet()
			b.pass(1)
			for _, x := range b.audience.near {
				x, ok := x.(*out.Sound)
				if !ok || !names[x.Name] {
					continue
				}
				heard++
				near := x.Name == "minecraft:entity.parrot.imitate.spider" && x.Volume == 0.7
				if x.Pitch < 0.8 || x.Pitch > 1.2 || !near && x.Volume != 1 {
					t.Errorf("%s with a pitch of %v and a volume of %v", x.Name, x.Pitch, x.Volume)
				}
			}
		}
		if heard < 3 {
			t.Errorf("%d sounds", heard)
		}
		// Those that are not there are heard at full volume.
		calls := func(ticks int) (near, mistakes int) {
			th := b.skyThought(e)
			for range ticks {
				m.deeds = m.deeds[:0]
				m.kind.act(th)
				for _, d := range m.deeds {
					switch {
					case !names[d.name]:
					case d.n == 1:
						mistakes++
					default:
						near++
					}
				}
			}
			m.deeds = m.deeds[:0]
			return near, mistakes
		}
		if n, _ := calls(160_000); n < 140 || n > 270 { // one in 800 ticks
			t.Errorf("%d spiders", n)
		}
		b.exit(spider, entity.Discarded)
		if n, mistakes := calls(2_400_000); n != 0 || mistakes < 5 || mistakes > 45 { // one in 120 000 ticks
			t.Errorf("%d spiders and %d mistakes without a spider", n, mistakes)
		}
		b.rules.difficulty = peaceful
		b.pass(1)
		n, mistakes := calls(600_000)
		equal(t, "calls in a peaceful world", n+mistakes, 0)
	})
}

// The pitches and volumes that the official server sends.
func TestVoicesOfTheSkies(t *testing.T) {
	inEverySky(t, "bee", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		bee, m := b.put("bee", 3.5, 65, 0.5)
		parrot, _ := b.put("parrot", 3.5, 65, 2.5)
		phantom, _ := b.put("phantom", 3.5, 65, 4.5)
		for name, x := range map[string]struct {
			does         func()
			volume       float32
			lowest, most float32
		}{
			"entity.bee.sting": {func() {
				m.Nature.(*Bee).Stung, p.pause = false, 0
				beeStrikes(b.Entities, bee, m, &deed{other: p.ID})
				b.SetHealth(p.Entity, 20)
			}, 1, 1, 1},
			"entity.bee.pollinate":  {func() { beeHumming(b.Entities, bee, nil, nil) }, 1, 1, 1},
			"entity.parrot.fly":     {func() { parrotBeats(b.Entities, parrot, nil, nil) }, 0.15, 1, 1},
			"entity.parrot.ambient": {func() { b.call(parrot, "ambient") }, 1, 0.8, 1.2},
			"entity.phantom.swoop":  {func() { phantomCries(b.Entities, phantom, nil, nil) }, 10, 0.95, 1.05},
		} {
			least, most := float32(9), float32(0)
			for range 100 {
				b.quiet()
				x.does()
				s := b.skySound(name)
				if s == nil || s.Volume != x.volume {
					t.Fatalf("%s: %+v", name, s)
				}
				least, most = min(least, s.Pitch), max(most, s.Pitch)
			}
			if least < x.lowest || most > x.most || x.lowest != x.most && most-least < 0.01 {
				t.Errorf("%s with a pitch from %v to %v", name, least, most)
			}
		}
	})
}

func TestParrotsFly(t *testing.T) {
	inEverySky(t, "parrot", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, x := b.skyTamed(p, 0.5, 74, 6.5)
		x.Sits = true
		speed := 0.0
		b.until("it has come down", 400, func() bool {
			speed = max(speed, -e.Body.Vel.Y)
			return e.Body.OnGround
		})
		if speed > 0.3 {
			t.Errorf("falls by %v blocks per tick", speed)
		}
		equal(t, "health", e.Logic.(*Mob).Health, float32(6))
		at := e.Body.Pos
		b.pass(100)
		near(t, "way while it sits", math.Sqrt(between(at, e.Body.Pos)), 0)
		x.Sits = false
		b.setPlace(e, geom.Vec3{X: 0.5, Y: 72, Z: 8.5}, geom.Rot{})
		b.until("it is with its owner", 400, func() bool { return between(e.Body.Pos, p.Body.Pos) < 9 })

		b.blocks.Fill(20, 60, 20, 24, 63, 24, "water")
		b.setPlace(e, geom.Vec3{X: 22.5, Y: 61, Z: 22.5}, geom.Rot{})
		p.Mode = Spectator
		b.until("it is out of the water", 400, func() bool { return e.Body.Pos.Y > 63 })
	})
}

// TestBeesWaitForWhoLeadsThem has a bee whose lead names somebody who is away.
func TestBeesWaitForWhoLeadsThem(t *testing.T) {
	b := newSkies(t, "26.4.1", &testSky{darkness: night})
	h := b.hives()
	b.place(4, 65, 0, 4, 65, 0, "beehive")
	leash := nbt.NewCompound().Put("UUID", uuidInts(b.newUUID()))
	e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:bee").Put("Pos", doubles(geom.Vec3{X: 3.5, Y: 65, Z: 0.5})).Put("leash", leash))
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Enter(e, b.level); err != nil {
		t.Fatal(err)
	}
	b.until("it goes home", 2*leadWaits, func() bool { return h.inside() == 1 })
	h.open(true, nil)
	b.pass(leadWaits + 10)
	items, _ := b.things()
	equal(t, "leads on the ground", items["minecraft:lead"], 1)
}

// testHives keeps bees the way the blocks are going to.
type testHives struct {
	struckGround
	b      *lab
	guests map[geom.BlockPos][]*testGuest
	honey  map[geom.BlockPos]int
	music  bool // whether jukeboxes play
}

type testGuest struct {
	bee   *nbt.Compound
	stays int32
}

func (h *testHives) EnterHive(l *tick.Level, at geom.BlockPos, bee *nbt.Compound, stays int32) bool {
	state, _ := l.Blocks.Get(at)
	if h.b.data.BlockOf(state).Class != "BeehiveBlock" || len(h.guests[at]) == 3 {
		return false
	}
	h.guests[at] = append(h.guests[at], &testGuest{bee.Clone(), stays})
	return true
}

func (h *testHives) Plays(*tick.Level, geom.BlockPos) bool { return h.music }

func (h *testHives) inside() (n int) {
	for _, list := range h.guests {
		n += len(list)
	}
	return n
}

// open lets out who has been in a hive for long enough, or all of them. The front is to the south.
func (h *testHives) open(all bool, angryAt *entity.Entity) {
	for at, list := range h.guests {
		h.guests[at] = slices.DeleteFunc(list, func(x *testGuest) bool {
			nectar, _ := x.bee.Bool("HasNectar")
			bee := x.bee.Clone().PutBool("HasNectar", all && nectar)
			if x.stays--; x.stays > 0 && !all || !h.b.LeaveHive(h.b.level, geom.BlockPos{X: at.X, Y: at.Y, Z: at.Z + 1}, bee, angryAt) {
				return false
			}
			if nectar {
				h.honey[at]++
			}
			return true
		})
	}
}

func (b *lab) hives() *testHives {
	h := &testHives{b: b, guests: map[geom.BlockPos][]*testGuest{}, honey: map[geom.BlockPos]int{}}
	b.SetFeeling(h)
	return h
}

// TestHowSoonBeesAreAtHome has a new bee 2 blocks away from its hive. On the official server it gets in in its 3rd or 4th tick.
func TestHowSoonBeesAreAtHome(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		h, hive := b.hives(), geom.BlockPos{X: 12, Y: 65}
		b.join("Anna", 20.5, 64, 20.5)
		b.place(12, 65, 0, 12, 65, 0, "beehive")
		for _, want := range []int{3, 4, 3} {
			if b.NewID()%2 != entity.ID(want%2) { // those with even numbers look for it in their 3rd tick
				b.NewID()
			}
			e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:bee").PutBool("HasNectar", true).Put("hive_pos", []int32{12, 65, 0}).Put("Pos", doubles(geom.Vec3{X: 10.5, Y: 65.2, Z: 0.5})))
			if err == nil {
				err = b.Enter(e, b.level)
			}
			if err != nil {
				t.Fatal(err)
			}
			ticks := 0
			for ; alive(e) && ticks < 20; ticks++ {
				b.pass(1)
			}
			equal(t, "ticks until it is at home", ticks, want)
			equal(t, "bees at home", len(h.guests[hive]), 1)
			delete(h.guests, hive)
		}
	})
}

func TestBeesMakeHoney(t *testing.T) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			b := newSkies(t, v, &testSky{})
			h, hive := b.hives(), geom.BlockPos{X: 6, Y: 66, Z: 0}
			b.join("Anna", 20.5, 64, 20.5)
			b.place(0, 64, 0, 0, 64, 0, "poppy")
			b.place(6, 66, 0, 6, 66, 0, "bee_nest")
			e, m := b.put("bee", 2.5, 65, 1.5)
			x := m.Nature.(*Bee)
			start := b.until("it has nectar", 3*beeNectar, func() bool { return x.Nectar })
			if start < beeNectar/2 {
				t.Errorf("nectar after %d ticks", start)
			}
			equal(t, "flower", [2]any{x.Likes, x.Flower}, [2]any{true, geom.BlockPos{Y: 64}})
			equal(t, "shows its nectar", e.Flag(b.Types.Of(e.Type, "Bee", "DATA_FLAGS_ID"), 8), true)
			b.skyTwice(e)
			b.until("it is at home", 1200, func() bool { return !alive(e) })
			equal(t, "guests", len(h.guests[hive]), 1)
			equal(t, "stays", h.guests[hive][0].stays, int32(beeWorks))
			if s := b.skySound("block.beehive.enter"); s == nil || s.At != (geom.Vec3{X: 6, Y: 66}) {
				t.Errorf("sound %+v", s)
			}
			left := 0
			for ; h.inside() > 0; left++ {
				h.open(false, nil)
				b.pass(1)
			}
			equal(t, "ticks at home", left, beeWorks)
			equal(t, "honey", h.honey[hive], 1)
			again := b.of("bee")[0].Logic.(*Mob).Nature.(*Bee)
			equal(t, "id", b.of("bee")[0].UUID, e.UUID)
			equal(t, "shows no nectar", b.of("bee")[0].Flag(b.Types.Of(e.Type, "Bee", "DATA_FLAGS_ID"), 8), false)
			equal(t, "after its work", [3]any{again.Nectar, again.Lives, again.Hive}, [3]any{false, true, hive})
			equal(t, "sound", b.skySound("block.beehive.exit") != nil, true)
			again.woke, again.seeks = true, 0
			b.setPlace(b.of("bee")[0], geom.Vec3{X: 2.5, Y: 65, Z: 0.5}, geom.Rot{})
			b.until("it goes on", 3*beeNectar, func() bool { return again.Nectar })
		})
	}
}

func TestBeesGoHome(t *testing.T) {
	for _, x := range []struct {
		name           string
		night, rain    bool
		dim            key.Key
		change         func(b *lab, e *entity.Entity, x *Bee)
		blocks, enters bool
	}{
		{name: "day", blocks: true},
		{name: "night", night: true, blocks: true, enters: true},
		{name: "rain", rain: true, blocks: true, enters: true},
		{name: "nobody knows hives", night: true},
		{name: "night in the End", night: true, dim: "minecraft:the_end", blocks: true},
		{name: "tired", blocks: true, enters: true, change: func(_ *lab, _ *entity.Entity, x *Bee) { x.Fed = beeTired }},
		{name: "nectar in the End", dim: "minecraft:the_end", blocks: true, enters: true, change: func(_ *lab, _ *entity.Entity, x *Bee) { x.Nectar = true }},
		{name: "has stung", night: true, blocks: true, change: func(_ *lab, _ *entity.Entity, x *Bee) { x.Stung = true }},
		{name: "not allowed", night: true, blocks: true, change: func(_ *lab, _ *entity.Entity, x *Bee) { x.Barred = 400 }},
		{name: "in a boat", night: true, blocks: true, change: func(b *lab, e *entity.Entity, _ *Bee) {
			b.setPlace(e, geom.Vec3{X: 4.5, Y: 64, Z: 1.8}, geom.Rot{})
			b.Mount(e, b.Launch(b.level, b.Types.ID("minecraft:oak_boat"), e.Body.Pos, 0))
		}},
		{name: "with a rider", night: true, blocks: true, change: func(b *lab, e *entity.Entity, _ *Bee) {
			hen, _ := b.put("chicken", 0.5, 65, 0.5)
			b.Mount(hen, e)
		}},
		{name: "on a lead", night: true, blocks: true, change: func(b *lab, e *entity.Entity, _ *Bee) {
			p, _ := b.join("Anna", 2.5, 64, 2.5)
			b.Lead(e, p.Entity)
		}},
	} {
		t.Run(x.name, func(t *testing.T) {
			sky := &testSky{raining: x.rain}
			if x.night {
				sky.darkness = night
			}
			b := newSkies(t, "26.4.1", sky)
			if x.dim != "" {
				b.level.Dim.Type = b.data.ID("minecraft:dimension_type", x.dim)
			}
			h := b.hives()
			if !x.blocks {
				b.SetFeeling(struct{ Feeling }{h})
			}
			b.place(4, 65, 0, 4, 65, 0, "beehive")
			e, m := b.put("bee", 0.5, 65, 0.5)
			if x.change != nil {
				x.change(b, e, m.Nature.(*Bee))
			}
			b.pass(300)
			equal(t, "in the hive", h.inside() == 1, x.enters)
			equal(t, "in the world", len(b.of("bee")) == 1, !x.enters)
		})
	}
}

// They never fly level, and look for a way again two blocks before their hive.
func TestHowBeesFlyHome(t *testing.T) {
	flies := func(others int) (*lab, *entity.Entity) {
		b := newSkies(t, "26.4.1", &testSky{darkness: night})
		b.hives()
		b.place(5, 65, 0, 5, 65, 0, "beehive")
		for range others {
			b.put("cow", 20.5, 64, 0.5)
		}
		e, _ := b.put("bee", 0.5, 65, 0.5)
		return b, e
	}
	for n, at := range map[int][2]float64{1: {0.512, -0.012}, 4: {0.6097, 0}, 29: {3.1063, -0.012}, 30: {3.2194, -0.0229}} {
		b, e := flies(0)
		b.pass(n)
		if x := e.Body.Pos; math.Abs(x.X-at[0]) > 1e-3 || math.Abs(x.Y-65-at[1]) > 1e-3 {
			t.Errorf("after %d ticks at %v", n, x)
		}
	}
	for others := range 2 { // it thinks in even or in odd ticks
		b, e := flies(others)
		if n := b.until("it is at home", 60, func() bool { return !alive(e) }); n < 35 || n > 36 {
			t.Errorf("at home after %d ticks", n)
		}
	}
}

func TestAngryBeesHuntOnceTheyAreLoaded(t *testing.T) {
	for range 5 {
		b := newSkies(t, "26.4.1", &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.env.Clock = func(*tick.Level) int64 { return 1000 }
		e, _ := b.put("bee", 6.5, 65, 0.5)
		b.beeProvoked(e, p.Entity)
		_, again := b.skyTwice(e)
		b.exit(e, entity.Discarded)
		if err := b.Enter(again, b.level); err != nil {
			t.Fatal(err)
		}
		b.pass(2)
		equal(t, "its victim", TargetOf(again), p.ID)
	}
}

// The way to somebody close by leads along the ground, and a longer one a block above it.
func TestHowBeesComeToSting(t *testing.T) {
	for off, want := range map[geom.Vec3]int{{X: 2.175, Y: 0.25}: 9, {X: 1, Y: 3}: 17} {
		b := newSkies(t, "26.4.1", &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("bee", 0.5+off.X, 64+off.Y, 0.5)
		b.beeProvoked(e, p.Entity)
		m.Nature.(*Bee).recalls = true
		if n := b.until("it stings", 60, func() bool { return m.Nature.(*Bee).Stung }); n < want-1 || n > want+1 {
			t.Errorf("from %v it stings after %d ticks, want %d", off, n, want)
		}
	}
}

// A bee looks every 20 ticks from its first one on whether it can attack.
func TestWhenBeesSetOut(t *testing.T) {
	for _, hit := range []int{5, 12, 30} {
		b := newSkies(t, "26.4.1", &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, _ := b.put("bee", 4.5, 64, 0.5)
		b.pass(hit)
		b.Hurt(e, b.skyBy(p), 1)
		want := 21
		if hit > 21 {
			want = 41
		}
		if n := hit + b.until("it threatens", 60, func() bool { return e.Flag(b.known.mobFlags, mobAngry) }); n < want || n > want+1 {
			t.Errorf("hit after %d ticks it sets out after %d", hit, n)
		}
	}
}

// The first of three at one place is pushed on, and the last one back.
func TestBeesAtOnePlacePart(t *testing.T) {
	b := newSkies(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	var all []*Bee
	for range 3 {
		e, m := b.put("bee", 5, 65.25, 0.5)
		b.beeProvoked(e, p.Entity)
		x := m.Nature.(*Bee)
		x.recalls = true
		all = append(all, x)
	}
	stung := func() (n int) {
		for _, x := range all {
			n += int(switched(x.Stung))
		}
		return n
	}
	first := b.until("the first one stings", 30, func() bool { return stung() > 0 })
	if second := first + b.until("the second one stings", 30, func() bool { return stung() > 1 }); first < 13 || first > 23 || second < 27 || second > 36 {
		t.Errorf("they sting after %d and %d ticks", first, second)
	}
}

func TestBeingsWithWingsKeepOffTheGround(t *testing.T) {
	for _, kind := range []string{"bee", "allay", "parrot"} {
		for far, want := range map[float64][2]float64{2: {0, 0.1}, 3: {0.1, 0.6}, 4: {1.1, 1.4}, 8: {1.1, 1.4}} {
			b := newPackLab(t, "26.4.1", &testSky{})
			b.join("Anna", 0.5, 64, 10.5)
			e, m := b.put(kind, 0.5, 64, 0.5)
			to := geom.Vec3{X: 0.5 + far, Y: 64, Z: 0.5}
			walks := goal{rank: 1, uses: walks, begin: func(t *thought) bool { return t.walk(to, 1, 0) }, stay: (*thought).walking}
			m.kind = &species{goals: []goal{walks}, costs: path.Airy, hooks: hooks{roams: flies, wings: m.kind.wings}}
			top, lands := 0.0, 0.0
			for range 120 {
				b.pass(1)
				if top = max(top, e.Body.Pos.Y-64); lands == 0 && e.Body.OnGround && e.Body.Pos.X > 1.5 {
					lands = to.X - e.Body.Pos.X
				}
			}
			if top < want[0] || top > want[1] || far == 8 && (lands <= 0 || lands > 2) {
				t.Errorf("%s flies %v blocks up to %.2f above the ground, and lands %.2f before its end", kind, far, top, lands)
			}
		}
	}
}

func TestFarWaysOfWingsAreShort(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.join("Anna", 0.5, 80, 10.5)
	b.hives()
	for far, most := range map[int32]int{20: 21, 1000: 1, 100_000: 1, 29_999_000: 1, math.MaxInt32: 1, math.MinInt32: 1} {
		e, m := b.put("bee", 0.5, 80, 0.5)
		x := m.Nature.(*Bee)
		x.Hive, x.Lives = geom.BlockPos{X: far, Y: 80}, true
		b.until("it is on its way", 20, func() bool { return len(m.mind.way) > 0 })
		if way := m.mind.way; len(way) > most || way[len(way)-1] != x.Hive {
			t.Errorf("a hive at %d: %d places, the last one at %v", far, len(way), way[len(way)-1])
		}
		b.pass(20)
		if (e.Body.Pos.X > 0.5) != (far > 0) {
			t.Errorf("a hive at %d: it flies to %v", far, e.Body.Pos)
		}
		b.exit(e, entity.Discarded)
	}
}

// Those that come out together push each other apart, but not all of them on.
func TestBeesComeOutTogether(t *testing.T) {
	b := newSkies(t, "26.4.1", &testSky{})
	b.place(2, 67, 0, 2, 67, 0, "bee_nest")
	p, _ := b.join("Anna", -0.5, 67, 0.5)
	b.hives()
	for range 3 {
		equal(t, "leaves", b.LeaveHive(b.level, geom.BlockPos{X: 1, Y: 67}, nbt.NewCompound().Put("id", "minecraft:bee").Put("hive_pos", []int32{2, 67, 0}), p.Entity), true)
	}
	b.pass(5)
	sum, least, most := 0.0, 1.0, -1.0
	for _, e := range b.of("bee") {
		v := e.Body.Vel.X
		sum, least, most = sum+v/3, min(least, v), max(most, v)
	}
	if sum > -0.05 || sum < -0.06 || most-least < 0.2 {
		t.Errorf("they fly by %v on average, from %v to %v", sum, least, most)
	}
}

func TestBeesTakeTheirTimeAgain(t *testing.T) {
	b := newSkies(t, "26.4.1", &testSky{darkness: night})
	h := b.hives()
	b.place(12, 65, 0, 12, 65, 0, "beehive")
	_, m := b.put("bee", 0.5, 65, 0.5)
	x := m.Nature.(*Bee)
	x.Hive, x.Lives, x.travels = geom.BlockPos{X: 12, Y: 65}, true, beeLost
	b.until("it is at home", 600, func() bool { return h.inside() == 1 })
}

func TestBeesGiveUpHives(t *testing.T) {
	b := newSkies(t, "26.4.1", &testSky{darkness: night})
	h := b.hives()
	b.place(4, 64, -3, 10, 68, 3, "stone")
	b.place(7, 65, 0, 7, 65, 0, "beehive")
	b.place(0, 65, -8, 0, 65, -8, "beehive")
	_, m := b.put("bee", 0.5, 65, 0.5)
	b.until("it tries the walled one", 20, func() bool { return m.Nature.(*Bee).Hive == geom.BlockPos{X: 7, Y: 65} })
	b.until("it is in the other one", beeLost+600, func() bool { return len(h.guests[geom.BlockPos{Y: 65, Z: -8}]) == 1 })
}

func TestBeesShunFire(t *testing.T) {
	for name, goes := range map[string]bool{"bee": false, "parrot": false, "allay": true} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.join("Anna", 20.5, 64, 0.5)
		b.blocks.Fill(-1, 63, -1, 6, 65, 6, "glass")
		b.blocks.Fill(0, 64, 0, 5, 64, 0, "air")
		b.blocks.Fill(5, 64, 0, 5, 64, 5, "air")
		b.blocks.Put(5, 64, 0, "fire")
		_, m := b.put(name, 0.5, 64, 0.5)
		found := false
		ahead := goal{uses: walks, begin: func(t *thought) bool {
			found = t.walk(geom.Vec3{X: 5.5, Y: 64, Z: 5.5}, 1, 0)
			return true
		}, stay: walking}
		m.kind = &species{goals: []goal{ahead}, costs: m.kind.costs, hooks: hooks{roams: flies}}
		b.pass(1)
		equal(t, name+" finds a way through fire", found, goes)
	}
}

func TestTiredBeesFinishTheirWork(t *testing.T) {
	b := newSkies(t, "26.4.1", &testSky{})
	h := b.hives()
	b.join("Anna", 20.5, 64, 0.5)
	b.place(0, 64, 0, 0, 64, 0, "poppy")
	b.place(1, 65, 0, 1, 65, 0, "beehive")
	_, m := b.put("bee", 0.5, 65, 1.5)
	x := m.Nature.(*Bee)
	x.Fed, x.woke = beeTired-100, true
	b.until("it gathers", 5, func() bool { return x.gathers })
	equal(t, "ticks since its last nectar", x.Fed < 5, true)
	x.Hive, x.Lives = geom.BlockPos{X: 1, Y: 65}, true
	b.until("it is at home", 1500, func() bool { return h.inside() == 1 })
	nectar, _ := h.guests[x.Hive][0].bee.Bool("HasNectar")
	equal(t, "brings nectar", nectar, true)
}

func TestBeesForgetWhatIsGone(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	_, m := b.put("bee", 0.5, 65, 0.5)
	b.hives()
	x := m.Nature.(*Bee)
	b.blocks.Put(9, 64, 9, "poppy")
	b.blocks.Put(9, 66, 9, "beehive")
	x.Flower, x.Likes, x.Hive, x.Lives = geom.BlockPos{X: 9, Y: 64, Z: 9}, true, geom.BlockPos{X: 9, Y: 66, Z: 9}, true
	b.pass(2 * beeChecks)
	equal(t, "knows both", [2]bool{x.Likes, x.Lives}, [2]bool{true, true})
	b.blocks.Fill(9, 64, 9, 9, 66, 9, "air")
	b.pass(beeChecks)
	equal(t, "knows them no more", [2]bool{x.Likes, x.Lives}, [2]bool{false, false})
	b.pass(4)
	equal(t, "rests before it looks again", x.search > 0, true)
}

func TestWhenBeesGather(t *testing.T) {
	for name, x := range map[string]struct {
		sky    testSky
		flower string
		change func(b *lab, e *entity.Entity)
		want   bool
	}{
		"day": {want: true}, "night": {sky: testSky{darkness: night}}, "rain": {sky: testSky{raining: true}},
		"after a hit": {change: func(b *lab, e *entity.Entity) { b.Hurt(e, b.Damage(anything), 1) }},
		"has stung":   {change: func(_ *lab, e *entity.Entity) { beeOf(e).Stung = true }},
		"has nectar":  {change: func(_ *lab, e *entity.Entity) { beeOf(e).Nectar = true }},
		"golden":      {flower: "golden_dandelion"},
		"with thorns": {flower: "wither_rose", want: true},
		"eyeblossom":  {flower: "open_eyeblossom", want: true},
		"closed one":  {flower: "closed_eyeblossom"},
		"below water": {flower: "mangrove_propagule[hanging=true,waterlogged=true]"},
		"lower half":  {flower: "sunflower[half=lower]"},
		"upper half":  {flower: "sunflower[half=upper]", want: true},
		"low lilac":   {flower: "lilac[half=lower]", want: true},
		"no flower":   {flower: "wheat"},
		"no way to it": {flower: "poppy", want: true, change: func(b *lab, _ *entity.Entity) {
			b.place(-1, 64, 2, 1, 66, 4, "glass")
			b.place(0, 65, 3, 0, 65, 3, "poppy")
		}},
	} {
		t.Run(name, func(t *testing.T) {
			b := newSkies(t, "26.4.1", &x.sky)
			b.join("Anna", 20.5, 64, 0.5)
			b.place(0, 65, 3, 0, 65, 3, cmp.Or(x.flower, "poppy"))
			e, m := b.put("bee", 0.5, 65.5, 0.5)
			if x.change != nil {
				x.change(b, e)
			}
			most := 0
			for range beePause - 10 {
				b.pass(1)
				b.setPlace(e, geom.Vec3{X: 0.5, Y: 65.5, Z: 0.5}, geom.Rot{})
				if beeOf(e).gathers {
					most++
				}
			}
			equal(t, "gathers", most > 0, x.want)
			_, sick := m.effect(b.known.poison)
			equal(t, "poison", sick, false)
		})
	}
}

func TestBeesGiveUpFlowers(t *testing.T) {
	b := newSkies(t, "26.4.1", &testSky{})
	b.join("Anna", 20.5, 64, 0.5)
	b.place(2, 64, -1, 4, 66, 1, "glass")
	b.place(3, 65, 0, 3, 65, 0, "poppy")
	e, m := b.put("bee", 0.5, 65, 0.5)
	x := m.Nature.(*Bee)
	b.until("it tries", 400, func() bool {
		b.setPlace(e, geom.Vec3{X: 0.5, Y: 65, Z: 0.5}, geom.Rot{})
		return x.gathers
	})
	b.until("it gives up", beeGivesUp+5, func() bool { return !x.Likes && !x.gathers })
	equal(t, "tries at once again", x.pause > beePause-5, true)
}

func TestBeesFlyToFlowersTheyKnow(t *testing.T) {
	b := newSkies(t, "26.4.1", &testSky{})
	b.join("Anna", 20.5, 64, 0.5)
	b.place(14, 64, 0, 14, 64, 0, "dandelion")
	flies, there := map[entity.ID]bool{}, map[entity.ID]bool{}
	var bees []*entity.Entity
	for i := range 12 {
		e, m := b.put("bee", 0.5, 65, float64(i-6)+0.5)
		x := m.Nature.(*Bee)
		x.Flower, x.Likes = geom.BlockPos{X: 14, Y: 64}, true
		bees = append(bees, e)
	}
	for range 1200 {
		b.pass(1)
		for _, e := range bees {
			if slices.ContainsFunc(b.Wishes(e), func(w Wish) bool { return w.Name == "bee_go_to_known_flower" && w.Running }) {
				flies[e.ID] = true
			}
			if flies[e.ID] && between(e.Body.Pos, geom.Vec3{X: 14.5, Y: 64, Z: 0.5}) < beeFlowers*beeFlowers {
				there[e.ID] = true
			}
		}
	}
	equal(t, "set out and get there", [2]int{len(flies), len(there)}, [2]int{12, 12})
}

func TestBittersweetBees(t *testing.T) {
	b := newSkies(t, "26.4.1", &testSky{})
	b.join("Anna", 20.5, 64, 0.5)
	b.place(0, 64, 0, 0, 64, 0, "open_eyeblossom")
	_, m := b.put("bee", 0.5, 65, 1.5)
	m.Nature.(*Bee).woke = true
	b.until("it is poisoned", 300, func() bool { return m.Effect(b.known.poison) > 0 })
}

func TestBeesStayAroundTheirHive(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 30.5)
	b.blocks.Put(0, 66, 0, "beehive")
	e, m := b.put("bee", 34.5, 66, 0.5)
	x := m.Nature.(*Bee)
	x.Hive, x.Lives = geom.BlockPos{Y: 66}, true
	b.until("it is near", 3000, func() bool { return math.Hypot(e.Body.Pos.X, e.Body.Pos.Z) < beeRange })
	for range 200 {
		b.pass(50)
		if far := math.Hypot(e.Body.Pos.X, e.Body.Pos.Z); far > beeRange+2*beeSide {
			t.Fatalf("%v blocks from its hive", far)
		}
	}
}

func TestBeesHuntTheLastOne(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.rules.off["minecraft:universal_anger"] = true
	e, _ := b.put("bee", 12.5, 65, 0.5)
	o, m := b.put("bee", 12.5, 65, 4.5)
	for x, name := range map[float64]string{0.5: "Anna", 24.5: "Ben", 12.5: "Cleo"} {
		p, _ := b.join(name, x, 64, 0.5)
		e.Logic.(*Mob).pause, m.mind.target = 0, 0
		b.Hurt(e, b.skyBy(p), 1)
		b.until("the other one hunts "+name, 200, func() bool {
			b.setPlace(e, geom.Vec3{X: 12.5, Y: 65, Z: 0.5}, geom.Rot{})
			b.setPlace(o, geom.Vec3{X: 12.5, Y: 65, Z: 4.5}, geom.Rot{})
			return m.mind.target == p.ID
		})
	}
}

// The places of the official server for a bee and a child that leave a hive to the south, or the hive itself.
func TestWhereBeesLeaveTheirHives(t *testing.T) {
	inEverySky(t, "bee", func(t *testing.T, b *lab, _ *testSky) {
		b.join("Anna", 20.5, 64, 0.5)
		hive := geom.BlockPos{X: 4, Y: 66, Z: 4}
		b.place(4, 66, 4, 4, 66, 4, "beehive")
		adult, child := [2]float64{66.2, 5.4}, [2]float64{66.35, 5.225}
		if b.data.Version.Data >= 4903 { // they are smaller since 26.2
			adult, child = [2]float64{66.25, 5.325}, [2]float64{66.375, 5.1875}
		}
		for _, c := range []struct {
			growth int32
			front  geom.BlockPos
			y, z   float64
		}{
			{0, geom.BlockPos{X: 4, Y: 66, Z: 5}, adult[0], adult[1]}, {-childhood, geom.BlockPos{X: 4, Y: 66, Z: 5}, child[0], child[1]},
			{0, hive, adult[0], 4.5}, {-childhood, hive, child[0], 4.5},
		} {
			bee := nbt.NewCompound().Put("id", "minecraft:bee").Put("hive_pos", []int32{4, 66, 4}).Put("Age", c.growth)
			b.quiet()
			equal(t, "leaves", b.LeaveHive(b.level, c.front, bee, nil), true)
			e := b.of("bee")[0]
			if at := e.Body.Pos; math.Abs(at.X-4.5) > 1e-6 || math.Abs(at.Y-c.y) > 1e-6 || math.Abs(at.Z-c.z) > 1e-6 {
				t.Errorf("%+v is at %v", c, at)
			}
			if s := b.skySound("block.beehive.exit"); s == nil || s.At != (geom.Vec3{X: 4.5, Y: 66.5, Z: 4.5}) {
				t.Errorf("sound %+v", s)
			}
			b.exit(e, entity.Discarded)
		}
		b.place(4, 65, 5, 4, 65, 5, "oak_fence")
		for front, free := range map[string]bool{
			"air": true, "cobweb": true, "torch": true, "powder_snow": true, "snow[layers=1]": true, "oak_fence_gate[open=true]": true,
			"stone": false, "scaffolding": false, "white_carpet": false, "snow[layers=2]": false, "stone_slab[type=top]": false, "oak_trapdoor[open=true]": false, "lily_pad": false,
		} {
			b.place(4, 66, 5, 4, 66, 5, front)
			for at, leaves := range map[geom.BlockPos]bool{{X: 4, Y: 66, Z: 5}: free, hive: true} {
				bee := nbt.NewCompound().Put("id", "minecraft:bee").Put("hive_pos", []int32{4, 66, 4})
				if got := b.LeaveHive(b.level, at, bee, nil); got != leaves {
					t.Errorf("%s in front: a bee gets to %v: %v", front, at, got)
				}
			}
		}
	})
}

func TestBeesFindRoom(t *testing.T) {
	b := newSkies(t, "26.4.1", &testSky{darkness: night})
	h := b.hives()
	b.place(4, 65, 0, 4, 65, 0, "beehive")
	for i := range 4 {
		b.put("bee", 0.5, 65, float64(i)+0.5)
	}
	b.pass(600)
	equal(t, "in the hive and outside", [2]int{h.inside(), len(b.of("bee"))}, [2]int{3, 1})
	at := blockAt(b.of("bee")[0].Body.Pos)
	b.place(at.X, at.Y+2, at.Z, at.X, at.Y+2, at.Z, "beehive")
	b.until("the fourth has a home, too", 1200, func() bool { return h.inside() == 4 })
	b.place(4, 65, 1, 4, 65, 1, "stone")
	p, _ := b.join("Anna", 20.5, 64, 0.5)
	h.open(true, p.Entity)
	equal(t, "one way out is blocked", [2]int{h.inside(), len(b.of("bee"))}, [2]int{3, 1})
	out := b.of("bee")[0]
	equal(t, "angry", beeOf(out).At, p.UUID)
}

// Nectar, the night or rain would call them home again.
func TestRobbedBeesAttack(t *testing.T) {
	for _, mode := range []Mode{Survival, Creative} {
		b := newSkies(t, "26.4.1", &testSky{darkness: night})
		h := b.hives()
		b.place(4, 65, 0, 4, 65, 0, "beehive")
		for i := range 3 {
			b.put("bee", 0.5, 65, float64(i)+0.5)
		}
		b.until("all are in the hive", 600, func() bool { return h.inside() == 3 })
		p, _ := b.join("Anna", 4.5, 64, 5.5)
		b.SetMode(p, mode)
		h.open(true, p.Entity)
		b.pass(5)
		hunting := 0
		for _, e := range b.of("bee") {
			if TargetOf(e) == p.ID {
				hunting++
			}
		}
		if mode == Survival {
			equal(t, "hunting and at home", [2]int{hunting, h.inside()}, [2]int{3, 0})
			b.until("one stings", 400, func() bool { return p.Health < 20 })
		} else {
			equal(t, "hunting a creative player and at home", [2]int{hunting, h.inside()}, [2]int{0, 3})
		}
	}
}

func TestBeesAreNeverLost(t *testing.T) {
	sky := &testSky{}
	b := newSkies(t, "26.4.1", sky)
	h, r := b.hives(), rand.New(rand.NewPCG(1, 2))
	p, _ := b.join("Anna", 8.5, 64, 8.5)
	b.place(-8, 64, -8, -6, 64, -8, "poppy")
	const bees = 12
	for range bees {
		_, m := b.put("bee", r.Float64()*16-8, 66, r.Float64()*16-8)
		m.Invulnerable = true
	}
	spot := func() geom.BlockPos {
		return geom.BlockPos{X: r.Int32N(16) - 8, Y: 64 + r.Int32N(3), Z: r.Int32N(16) - 8}
	}
	was := b.env.Listener
	for step := range 400 {
		sky.raining, sky.darkness = r.IntN(4) == 0, uint8(r.IntN(2)*night)
		switch at := spot(); r.IntN(5) {
		case 0:
			b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "beehive")
		case 1:
			b.place(at.X, at.Y, at.Z, at.X, at.Y, at.Z, "stone")
		case 2:
			h.open(true, p.Entity)
		case 3:
			b.env.Listener = skyless{was}
		case 4:
			b.env.Listener = was
		}
		h.open(false, nil)
		b.pass(5)
		if got := h.inside() + len(b.of("bee")); got != bees {
			t.Fatalf("%d bees after step %d", got, step)
		}
	}
	if len(h.guests) < 3 {
		t.Errorf("only %d hives had guests", len(h.guests))
	}
}

func skyLeft(l *Living, effect registry.ID) int32 {
	x, _ := l.effect(effect)
	return x.Ticks
}

func TestBeesSting(t *testing.T) {
	for _, v := range versions {
		for _, c := range []struct {
			difficulty uint8
			damage     float32
			poison     int32 // seconds
		}{{easy, 2, 0}, {normal, 2, 10}, {hard, 3, 18}} {
			b := newPackLab(t, v, &testSky{})
			b.env.Clock = func(*tick.Level) int64 { return 1000 }
			b.rules.difficulty = c.difficulty
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			e, m := b.put("bee", 3.5, 65, 0.5)
			other, o := b.put("bee", 5.5, 65, 0.5)
			x, y := m.Nature.(*Bee), o.Nature.(*Bee)
			anger := func(e *entity.Entity) any { return e.Meta[b.Types.Of(e.Type, "Bee", "DATA_ANGER_END_TIME")] }
			equal(t, "calm", anger(e), nil)
			b.Hurt(e, b.skyBy(p), 1)
			for _, n := range []*Bee{x, y} {
				if n.At != p.UUID || n.Until < 1000+20*perSecond || n.Until > 1000+39*perSecond {
					t.Errorf("angry until %d at %v", n.Until, n.At)
				}
			}
			equal(t, "shows its anger", anger(e), any(x.Until))
			b.skyTwice(e)
			o.Still = true
			b.setPlace(other, geom.Vec3{X: 30.5, Y: 65, Z: 0.5}, geom.Rot{})
			flags, rolled, threatened := b.Types.Of(e.Type, "Bee", "DATA_FLAGS_ID"), false, false
			b.until("it stings", 200, func() bool {
				rolled, threatened = rolled || e.Flag(flags, 2), threatened || e.Flag(b.known.mobFlags, mobAngry)
				return x.Stung
			})
			equal(t, "rolls and threatens before", [2]bool{rolled, threatened}, [2]bool{true, true})
			swung, _ := last[*out.Animation](b.audience.watchers)
			equal(t, "shows its hit", swung != nil && swung.ID == int32(e.ID) && swung.Code == out.SwingMain, true)
			equal(t, "damage", 20-p.Health, c.damage)
			if got := skyLeft(&p.Living, b.known.poison); got != c.poison*perSecond && got != c.poison*perSecond-1 {
				t.Errorf("poison for %d ticks", got)
			}
			equal(t, "flags", e.Meta[flags], any(int8(4)))
			equal(t, "calm again", anger(e), any(int64(-1)))
			b.pass(3)
			equal(t, "threatens no longer", e.Flag(b.known.mobFlags, mobAngry), false)
			equal(t, "stingers", p.Meta[b.Types.Of(p.Type, "LivingEntity", "DATA_STINGER_COUNT_ID")], any(int32(1)))
			equal(t, "sound", b.skySound("entity.bee.sting") != nil, true)
			b.ClearEffects(p.Entity, ByOrder)
			health := p.Health
			b.until("it dies of it", beeLives+1, m.Dead)
			equal(t, "stings only once", p.Health >= health, true)
		}
	}
}

func TestArrowsAndStingersCountDown(t *testing.T) {
	b, _, _ := newGallery(t)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	cow, m := b.put("cow", 3.5, 64, 0.5)
	m.Still = true
	stand, _ := b.stand(t, geom.Vec3{X: 5.5, Y: 64, Z: 0.5}, "NoGravity", int8(1))
	all := []*entity.Entity{p.Entity, cow, stand}
	set := func(arrows, stingers int32) {
		for _, e := range all {
			e.SetInt(b.known.arrows, arrows)
			e.SetInt(b.known.stingers, stingers)
		}
	}
	check := func(n int, arrows, arrowTime, stingers, stingTime int32) {
		t.Helper()
		for range n {
			b.pass(1)
			b.turnShoulders()
		}
		for _, e := range all {
			l := LivingOf(e)
			if e.Meta[b.known.arrows] != any(arrows) || l.ArrowCooldown != arrowTime ||
				e.Meta[b.known.stingers] != any(stingers) || l.StingerCooldown != stingTime {
				t.Errorf("%T has arrows %v (%d), stingers %v (%d)", e.Logic, e.Meta[b.known.arrows], l.ArrowCooldown,
					e.Meta[b.known.stingers], l.StingerCooldown)
			}
		}
	}
	for _, e := range all {
		l := LivingOf(e)
		l.ArrowCooldown, l.StingerCooldown = 4, 6
	}
	set(2, 3)
	check(2, 2, 2, 3, 4)
	set(0, 0)
	check(3, 0, 2, 0, 4)
	set(2, 3)
	check(2, 1, 0, 3, 2)
	check(1, 1, 579, 3, 1)
	check(1, 1, 578, 2, 0)
	check(1, 1, 577, 2, 559)

	for _, e := range all {
		l := LivingOf(e)
		l.ArrowCooldown, l.StingerCooldown = 0, 0
	}
	set(31, 30)
	check(1, 30, -21, 29, -1)
	check(1, 29, -1, 29, 19)
	check(1, 29, 19, 29, 18)
}

type arrowListener struct {
	Quiet
	heard int
}

func (a *arrowListener) Lodging(_ *entity.Entity, _ int32, count *int32, _ bool) bool {
	a.heard++
	*count = 3
	return a.heard > 1
}

func TestOnlyTheTickThreadDropsArrows(t *testing.T) {
	b, _, _ := newGallery(t)
	listener := &arrowListener{}
	b.env.Listener = listener
	e, m := b.put("cow", 3.5, 64, 0.5)
	m.Still = true
	e.SetInt(b.known.arrows, 2)
	expire := func() func(*tick.Tick) {
		t.Helper()
		m.ArrowCooldown = 1
		n := listener.heard
		work := b.pluckLater(b.roomOf(e), e, &m.Living, nil)
		equal(t, "pending", len(work), 1)
		equal(t, "asked on a worker", listener.heard, n)
		return work[0].Do
	}
	do := expire()
	m.ArrowCooldown = 7
	do(nil)
	equal(t, "clock restarted", listener.heard, 0)
	do = expire()
	e.SetInt(b.known.arrows, 5)
	do(nil)
	equal(t, "new arrows", listener.heard, 0)
	expire()(nil)
	equal(t, "cancelled", e.Meta[b.known.arrows], any(int32(5)))
	expire()(nil)
	equal(t, "changed", e.Meta[b.known.arrows], any(int32(3)))
}

func TestStingersFallOff(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	slot := b.Types.Of(p.Type, "LivingEntity", "DATA_STINGER_COUNT_ID")
	falls := func(from, most int) {
		b.pass(1)
		p.SetInt(slot, int32(from))
		b.until("one falls off", most, func() bool {
			b.turnShoulders()
			return p.Meta[slot] != any(int32(from))
		})
	}
	falls(1, perSecond*fallAtOnce)
	equal(t, "left", p.Meta[slot], any(int32(0)))
	for range 3 {
		falls(fallAtOnce, perSecond+1)
	}
	b.Kill(p.Entity)
	b.turnShoulders()
	equal(t, "on a dead player", p.Meta[slot], any(int32(0)))
}

func TestBeesCalmDown(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	now := int64(0)
	b.env.Clock = func(*tick.Level) int64 { return now }
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("bee", 12.5, 65, 0.5)
	x := m.Nature.(*Bee)
	rage := func() {
		b.Hurt(e, b.skyBy(p), 1)
		m.pause = 0
		b.until("it hunts", 10, func() bool { return m.mind.target == p.ID })
	}
	rage()
	now = x.Until
	b.pass(3)
	equal(t, "after a while", [2]any{x.raging(now), m.mind.target}, [2]any{false, entity.ID(0)})

	b.SetHealth(e, 10)
	rage()
	beeCalms(b.Entities, e, m, &deed{n: 1})
	equal(t, "stays angry until it is over", x.raging(now), true)
	b.rules.off["minecraft:forgive_dead_players"] = true
	b.Kill(p.Entity)
	b.pass(1)
	equal(t, "does not forgive the dead", x.raging(now), true)
	b.rules.off["minecraft:forgive_dead_players"] = false
	b.pass(1)
	equal(t, "forgives the dead at once", x.raging(now), false)

	b.rules.off["minecraft:universal_anger"] = true
	b.SetHealth(e, 10)
	q, _ := b.join("Ben", 8.5, 64, 0.5)
	other, _ := b.join("Cleo", 14.5, 64, 0.5)
	x.rages(now, 400, p.Entity)
	b.pass(10)
	equal(t, "only at one", m.mind.target, entity.ID(0))
	b.rules.off["minecraft:universal_anger"] = false
	b.Hurt(e, b.skyBy(q), 1)
	b.setPlace(q.Entity, geom.Vec3{X: 300, Y: 64}, geom.Rot{})
	b.until("it hunts any player", 200, func() bool {
		b.setPlace(e, geom.Vec3{X: 12.5, Y: 65, Z: 0.5}, geom.Rot{})
		return m.mind.target == other.ID
	})

	b.SetMode(q, Creative)
	x.calmsDown()
	m.pause = 0
	equal(t, "hurt", b.Hurt(e, b.skyBy(q), 1), true)
	equal(t, "angry at a creative player", x.raging(now), false)
	x.Stung, m.pause, m.mind.target = true, 0, 0
	equal(t, "hurt", b.Hurt(e, b.skyBy(other), 1), true)
	b.pass(2)
	equal(t, "angry without a sting", [2]any{x.raging(now), m.mind.target}, [2]any{false, entity.ID(0)})
	b.Hurt(e, b.skyBy(other), 100)
	_, o := b.put("bee", 12.5, 65, 2.5)
	victim, k := b.put("bee", 12.5, 65, 1.5)
	b.Hurt(victim, b.skyBy(other), 100)
	equal(t, "killed at once", [2]bool{k.Dead(), o.Nature.(*Bee).raging(now)}, [2]bool{true, false})
	b.AngerBees(b.level, geom.BlockPos{X: 12, Y: 65})
	equal(t, "robbed", o.Nature.(*Bee).At, other.UUID)
}

func TestHowLongBeesStayAngry(t *testing.T) {
	inEverySky(t, "bee", func(t *testing.T, b *lab, _ *testSky) {
		now := int64(0)
		b.env.Clock = func(*tick.Level) int64 { return now }
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("bee", 8.5, 65, 0.5)
		x := m.Nature.(*Bee)
		waits := func() {
			for range (beeAngry + beeAngrier) * perSecond {
				now++
				b.pass(1)
				b.setPlace(e, geom.Vec3{X: 8.5, Y: 65, Z: 0.5}, geom.Rot{})
			}
		}
		b.Hurt(e, b.skyBy(p), 1)
		b.until("it hunts", 100, func() bool { return m.mind.target == p.ID })
		waits()
		equal(t, "angry at somebody in sight", x.raging(now), b.data.Version.Name == "1.21.11")
		b.exit(p.Entity, entity.Discarded)
		b.join("Ben", 30.5, 64, 0.5)
		b.pass(1)
		waits()
		equal(t, "angry at somebody who is gone", x.raging(now), false)
	})
}

// skyPeace is a listener that lets nobody be hunted and counts how often it was asked.
type skyPeace struct {
	Listener
	asked *int
}

func (x skyPeace) Targeting(_ *entity.Entity, to **entity.Entity, _ Aim) bool {
	if *to != nil {
		*x.asked++
	}
	return false
}

func TestBeesDoNotInsist(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	asked := 0
	b.env.Listener = skyPeace{b.env.Listener, &asked}
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("bee", 8.5, 65, 0.5)
	b.Hurt(e, b.skyBy(p), 1)
	const ticks = 300
	b.pass(ticks)
	equal(t, "stung", m.Nature.(*Bee).Stung, false)
	if asked < 5 || asked > ticks/4 {
		t.Errorf("a plugin was asked %d times in %d ticks", asked, ticks)
	}
}

func TestShieldsKeepStingersOff(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.env.Listener = skyUnharmed{b.env.Listener}
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("bee", 1.5, 64, 0.5)
	x := m.Nature.(*Bee)
	beeStrikes(b.Entities, e, m, &deed{other: p.ID})
	equal(t, "stung", x.Stung, false)
	b.env.Listener = b.env.Listener.(skyUnharmed).Listener
	beeStrikes(b.Entities, e, m, &deed{other: p.ID})
	equal(t, "stung", x.Stung, true)
	p.pause = 0
	health := p.Health
	beeStrikes(b.Entities, e, m, &deed{other: p.ID})
	equal(t, "health", p.Health, health)
}

// skyUnharmed is a listener that lets nobody be hurt.
type skyUnharmed struct{ Listener }

func (skyUnharmed) Hurting(*entity.Entity, *Hit) bool { return false }

func TestBeesFeedPlants(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		for _, id := range b.data.Tags[blocks][beePlants] {
			plant := &b.data.Blocks[id]
			state, steps := plant.Default, 0
			for ; steps < 10; steps++ {
				next, ok := b.beeGrown(state)
				if !ok {
					break
				}
				state = next
			}
			want := map[string]int{"CropBlock": 7, "StemBlock": 7, "BeetrootBlock": 3, "SweetBerryBushBlock": 3, "TorchflowerCropBlock": 2, "CaveVinesBlock": 1, "CaveVinesPlantBlock": 1}
			if n, ok := want[plant.Class]; !ok && plant.Class != "PitcherCropBlock" && steps < 3 || ok && n != steps {
				t.Errorf("%s: %s grows %d times", v, plant.Key, steps)
			}
		}
		b.join("Anna", 20.5, 64, 0.5)
		b.blocks.Fill(-3, 63, -3, 3, 63, 3, "wheat")
		e, m := b.put("bee", 0.5, 65, 0.5)
		m.kind = &species{act: m.kind.act, hooks: hooks{roams: flies}}
		x := m.Nature.(*Bee)
		x.Nectar = true
		b.until("ten plants", 100*beeFeeds, func() bool {
			b.setPlace(e, geom.Vec3{X: float64(x.Grown%3) + 0.5, Y: 65, Z: 0.5}, geom.Rot{})
			return x.Grown == beeFertile
		})
		equal(t, "particles", b.skyEvent("PARTICLES_BEE_GROWTH"), true)
		grown := 0
		for i := range int32(49) {
			state, _ := b.blocks.Get(geom.BlockPos{X: i%7 - 3, Y: 63, Z: i/7 - 3})
			age, _ := b.data.BlockOf(state).Value(state, "age")
			n, _ := strconv.Atoi(age)
			grown += n
		}
		equal(t, "stages", grown, beeFertile)
		b.pass(10 * beeFeeds)
		equal(t, "not one more", x.Grown, int32(beeFertile))
		b.skyTwice(e)
	}
}

func TestBeesEat(t *testing.T) {
	inEverySky(t, "bee", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, c := range []struct {
			item, effect string
			ticks, love  int32
		}{{"poppy", "", 0, inLove}, {"wither_rose", "wither", 40, 0}, {"open_eyeblossom", "poison", 25, 0}} {
			e, m := b.put("bee", 1.5, 64, 0.5)
			b.hold(p, c.item, 2)
			equal(t, "click", b.Interact(p, e, Touch{}), true)
			equal(t, "left", p.Inventory.Get(p.Held).Count, int32(1))
			equal(t, "love", m.Love, c.love)
			if c.effect != "" {
				equal(t, c.effect, skyLeft(&m.Living, b.effect(c.effect)), c.ticks)
			}
			b.exit(e, entity.Discarded)
		}
		e, m := b.put("bee", 1.5, 64, 0.5)
		equal(t, "thorns", b.Hurt(e, b.Damage(berryBush), 1), false)
		equal(t, "size", [2]bool{e.Body.Size.Width == 0.7, e.Body.Size.Width == 0.55}, [2]bool{!b.has("minecraft:sulfur_cube"), b.has("minecraft:sulfur_cube")})
		equal(t, "calls", m.kind.calls, int32(0))
		b.blocks.Fill(-4, 64, -4, 4, 70, 4, "water")
		b.setPlace(e, geom.Vec3{X: 0.5, Y: 65, Z: 0.5}, geom.Rot{})
		m.kind = &species{act: m.kind.act, gills: true}
		b.pass(beeWet)
		equal(t, "health", m.Health, float32(10))
		b.pass(perSecond)
		if m.Health > 9 || m.Health < 7 {
			t.Errorf("health %v after two seconds in water", m.Health)
		}
	})
}

func TestWhenBeesRest(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		sky := b.env.Sky.(*testSky)
		var end *tick.Level
		for i, name := range []key.Key{"minecraft:the_nether", "minecraft:the_end"} {
			end = b.addLevel(name, int16(i+1))
		}
		for _, c := range []struct {
			day       int64
			rains     bool
			home, far bool // in the overworld and in the end
		}{{12541, false, false, false}, {12542, false, true, false}, {23459, false, true, false}, {23460, false, false, false}, {6000, true, true, true}} {
			sky.day, sky.raining = c.day, c.rains
			for l, want := range map[*tick.Level]bool{b.level: c.home, end: c.far} {
				r := b.rooms[l.Index]
				b.look(r)
				equal(t, fmt.Sprintf("%s at %d, rain %t: they stay in", l.Dim.Key, c.day, c.rains), r.grants(b.says.hives, geom.BlockPos{Y: 64}), want)
			}
		}
	})
}

// skyLoose returns the items in the world, the latest last.
func (b *lab) skyLoose() []*entity.Entity {
	list := b.of("item")
	slices.SortFunc(list, func(x, y *entity.Entity) int { return int(x.ID - y.ID) })
	return list
}

func (b *lab) skyStatus(e *entity.Entity, name string) bool {
	return slices.ContainsFunc(b.audience.watchers, func(m out.Message) bool {
		x, ok := m.(*out.EntityStatus)
		return ok && x.ID == int32(e.ID) && x.Code == b.data.EntityEvents[name]
	})
}

// skyHelper puts an allay next to a player who gives it an item.
func (b *lab) skyHelper(p *Player, id string) (*entity.Entity, *Mob, *Allay) {
	at := p.Body.Pos
	e, m := b.put("allay", at.X+1, at.Y, at.Z)
	b.hold(p, id, 1)
	equal(b.t, "takes it", b.Interact(p, e, Touch{}), true)
	b.hold(p, "dirt", 0)
	return e, m, m.Nature.(*Allay)
}

func TestAllaysHelp(t *testing.T) {
	inEverySky(t, "allay", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m, x := b.skyHelper(p, "cobblestone")
		equal(t, "holds", m.Gear[MainHand], b.stack("cobblestone", 1))
		equal(t, "likes", x.Player, p.UUID)
		equal(t, "sound", b.skySound("entity.allay.item_given") != nil, true)
		b.hold(p, "dirt", 1)
		equal(t, "takes a second one", b.Interact(p, e, Touch{}), false)
		b.hold(p, "dirt", 0)

		drop := func(id string, n int32, x float64) *entity.Entity {
			return b.DropItem(b.level, geom.Vec3{X: x, Y: 64, Z: 0.5}, geom.Vec3{}, b.stack(id, n), 0)
		}
		dirt, far := drop("dirt", 1, 12.5), drop("cobblestone", 1, 0.5+allaySeeks+14)
		first, second := drop("cobblestone", 40, 10.5), drop("cobblestone", 40, -10.5)
		b.until("it has found one", 600, func() bool { return b.Bag(e).Get(0).Count > 0 })
		equal(t, "bag", b.Bag(e).Get(0), b.stack("cobblestone", 40))
		equal(t, "one is left", alive(first) != alive(second), true)
		left := first
		if !alive(left) {
			left = second
		}
		b.setPlace(left, geom.Vec3{X: 0.5, Y: 64, Z: 0.5 + 3*allaySeeks}, geom.Rot{}) // or it takes that along
		b.skyTwice(e)
		b.until("it begins to throw", 600, func() bool { return b.Bag(e).Get(0).Count < 40 })
		had := b.Bag(e).Get(0).Count
		b.pass(5)
		equal(t, "bag after a throw in every tick", b.Bag(e).Get(0).Count, had-5)
		b.until("it has thrown all", 600, func() bool { return b.Bag(e).Get(0).Count == 0 })
		thrown := b.skyLoose()[len(b.skyLoose())-1]
		it := thrown.Logic.(*Item)
		equal(t, "thrown", [2]any{it.Stack.Item, it.Thrower}, [2]any{b.stack("cobblestone", 1).Item, e.UUID})
		if far := math.Sqrt(between(thrown.Body.Pos, p.Body.Pos)); far > allayThrows+1 {
			t.Errorf("thrown %v blocks away", far)
		}
		for _, o := range b.skyLoose() {
			if o.Logic.(*Item).Thrower == e.UUID {
				b.exit(o, entity.Discarded)
			}
		}
		b.pass(allayRests - 4)
		equal(t, "rests", b.Bag(e).Get(0).Count, int32(0))
		equal(t, "others", alive(dirt) && alive(far), true)
		b.setPlace(left, geom.Vec3{X: 10.5, Y: 64, Z: 0.5}, geom.Rot{})
		b.until("it has found the other", 900, func() bool { return b.Bag(e).Get(0).Count > 0 })

		b.Bag(e).Set(0, b.stack("cobblestone", 40))
		b.setPlace(e, geom.Vec3{X: 1.5, Y: 64, Z: 0.5}, geom.Rot{})
		b.hold(p, "dirt", 0)
		equal(t, "takes it back", b.Interact(p, e, Touch{}), true)
		equal(t, "hand of the player", p.Inventory.Get(p.Held), b.stack("cobblestone", 1))
		equal(t, "hand", m.Gear[MainHand], item.Stack{})
		equal(t, "likes", x.Player, entity.UUID{})
		equal(t, "bag", [2]any{b.Bag(e).Get(0), b.skyLoose()[len(b.skyLoose())-1].Logic.(*Item).Stack}, [2]any{item.Stack{}, b.stack("cobblestone", 40)})
		if a := b.skySound("entity.allay.item_taken"); a == nil || a.Pitch != allayTaken {
			t.Errorf("sound %+v", a)
		}
	})
}

func TestAllaysNeverMakeItems(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	p.Mode = Survival
	r := rand.New(rand.NewPCG(3, 4))
	e, m := b.put("allay", 2.5, 64, 0.5)
	b.hold(p, "cobblestone", 30)
	for i := range int32(6) {
		b.DropItem(b.level, geom.Vec3{X: 6 + float64(i), Y: 64, Z: 0.5}, geom.Vec3{}, b.stack("cobblestone", 30), 0)
	}
	was := b.env.Listener
	count := func() (n int32) {
		for i := range p.Inventory.(*testInventory).slots {
			n += p.Inventory.Get(i).Count
		}
		if alive(e) {
			n += m.Gear[MainHand].Count + b.Bag(e).Get(0).Count
		}
		for _, o := range b.skyLoose() {
			n += o.Logic.(*Item).Stack.Count
		}
		return n
	}
	for i := range 300 {
		switch r.IntN(6) {
		case 0:
			b.Interact(p, e, Touch{})
		case 1:
			p.Held = int(r.IntN(9))
		case 2:
			b.env.Listener = skyless{was}
		case 3:
			b.env.Listener = was
		case 4:
			b.rules.off["minecraft:mob_griefing"] = r.IntN(2) == 0
		}
		b.pass(10)
		if got := count(); got != 210 {
			t.Fatalf("%d items after step %d", got, i)
		}
	}
	b.env.Listener = was
	b.Kill(e)
	b.pass(1)
	equal(t, "after its death", count(), int32(210))
}

// skyEmpty is a listener that lets no item appear and counts them.
type skyEmpty struct {
	Listener
	asked *int
}

func (x skyEmpty) Appearing(*entity.Entity, item.Stack) bool {
	*x.asked++
	return false
}

func TestAllaysThrowOnce(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, _, _ := b.skyHelper(p, "cobblestone")
	b.Bag(e).Set(0, b.stack("cobblestone", 5))
	asked := 0
	b.env.Listener = skyEmpty{b.env.Listener, &asked}
	b.pass(200)
	equal(t, "asked, and items left", [2]int{asked, int(b.Bag(e).Get(0).Count)}, [2]int{5, 0})
}

func TestAllaysHelpTheLastOne(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	e, m := b.put("allay", 0.5, 65, 0.5)
	for x, name := range map[float64]string{-9.5: "Anna", 10.5: "Ben"} {
		p, _ := b.join(name, x, 64, 0.5)
		b.setPlace(e, geom.Vec3{X: x, Y: 64, Z: 1.5}, geom.Rot{})
		for _, st := range []item.Stack{b.stack("diamond", 1), {}} {
			p.Inventory.Set(p.Held, st)
			equal(t, "click", b.Interact(p, e, Touch{}), true)
			b.pass(2)
			if st.Count > 0 {
				at, _, _ := b.skyThought(e).allayHome(m.Nature.(*Allay))
				equal(t, "brings items to "+name, at, plus(p.Body.Pos, geom.Vec3{Y: float64(b.eye(p.Entity))}))
			}
		}
	}
}

// Allays and ghastlings hang in the air from their first tick on, bees and parrots only once they have flown.
func TestWhoFallsAtFirst(t *testing.T) {
	for name, falls := range map[string]bool{"allay": false, "happy_ghast": false, "bee": true, "parrot": true} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put(name, 5.5, 70, 0.5)
		b.SetGrowth(e, -childhood)
		m.kind = &species{costs: m.kind.costs, hooks: hooks{roams: flies, wings: m.kind.wings, moves: m.kind.moves}}
		b.pass(5)
		equal(t, name+" falls", e.Body.Pos.Y < 70, falls)
	}
}

// An allay looks for items every 20 ticks, and knows them while it rests.
func TestWhenAllaysLookForItems(t *testing.T) {
	kind := func() *species {
		return &species{goals: []goal{allayFetches(0, 1)}, act: allayActs, costs: path.Airy, hooks: hooks{roams: flies, wings: &wings{}}}
	}
	for off, want := range map[float64]bool{5: true, 31: true, 34: false} {
		b := newPackLab(t, "26.4.1", &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.DropItem(b.level, geom.Vec3{X: 1.5 + off, Y: 64, Z: 0.5}, geom.Vec3{}, b.stack("cobblestone", 3), 0)
		first := map[int]bool{}
		for range 30 {
			e, m, x := b.skyHelper(p, "cobblestone")
			m.kind = kind()
			n := 0
			for ; n < 25 && x.wants == 0; n++ {
				b.pass(1)
			}
			if first[n] = true; (n < 25) != want {
				t.Errorf("%v blocks away: known after %d ticks", off, n)
			}
			b.exit(e, entity.Discarded)
		}
		if want && len(first) < 6 {
			t.Errorf("it always looks at the same time: %v", first)
		}
	}

	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m, x := b.skyHelper(p, "cobblestone")
	m.kind, x.rests = kind(), allayRests
	b.setPlace(p.Entity, geom.Vec3{X: 10.5, Y: 64, Z: 0.5}, geom.Rot{})
	b.DropItem(b.level, plus(e.Body.Pos, geom.Vec3{X: 1}), geom.Vec3{}, b.stack("cobblestone", 3), 0)
	if n := b.until("it has it", 100, func() bool { return b.Bag(e).Get(0).Count > 0 }); n < allayRests-2 || n > allayRests+3 {
		t.Errorf("it takes it after %d ticks", n)
	}
}

// An allay glides on without a push once it throws, and what it throws can be taken after 10 ticks.
// An allay whose player has gone does not set out for the middle of the world.
func TestAllaysWithoutTheirPlayer(t *testing.T) {
	for wait := range 6 {
		b := newPackLab(t, "26.4.1", &testSky{})
		p, _ := b.join("Anna", 80.5, 64, 80.5)
		e, m := b.put("allay", 62.5, 64, 62.5)
		b.hold(p, "stone", 1)
		b.Interact(p, e, Touch{})
		b.Bag(e).Set(0, b.stack("stone", 20))
		b.pass(8 + wait)
		b.setPlace(p.Entity, geom.Vec3{X: 200.5, Y: 64, Z: 80.5}, geom.Rot{})
		b.pass(1)
		equal(t, "looks at the middle of the world", m.mind.look, geom.Vec3{})
		equal(t, "goes there", m.mind.goal == geom.Vec3{}, false)
	}
}

// Plugins can make a being younger. It must not wait until it is as old again.
func TestYoungerFliersDoNotWait(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	bee, m := b.put("bee", 5.5, 64, 0.5)
	allay, _, helper := b.skyHelper(p, "stone")
	b.pass(300)
	b.setPlace(allay, geom.Vec3{X: 2.5, Y: 65, Z: 0.5}, geom.Rot{})
	allay.Age = 1
	b.DropItem(b.level, geom.Vec3{X: 6.5, Y: 64, Z: 0.5}, geom.Vec3{}, b.stack("stone", 3), 0)
	b.until("the allay sees the stones", 60, func() bool { return helper.wants != 0 })
	b.setPlace(bee, geom.Vec3{X: 5.5, Y: 65, Z: 0.5}, geom.Rot{})
	bee.Age = 1
	b.Hurt(bee, b.skyBy(p), 1)
	b.until("the bee stings", 200, func() bool { return m.Nature.(*Bee).Stung })
}

func TestAllaysStopToThrow(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, _, _ := b.skyHelper(p, "cobblestone")
	b.setPlace(e, geom.Vec3{X: 12.5, Y: 65, Z: 0.5}, geom.Rot{})
	b.Bag(e).Put(0, b.stack("cobblestone", 20))
	has := func() (n int32) {
		for i := range mainSlots {
			if st := p.Inventory.Get(i); st.Item == b.stack("cobblestone", 1).Item {
				n += st.Count
			}
		}
		return n
	}
	b.until("it throws", 200, func() bool { return b.Bag(e).Get(0).Count < 20 })
	was := e.Body.Vel.X
	b.pass(3)
	if now := e.Body.Vel.X; was > -0.3 || now < was*0.76 || now > was*0.74 {
		t.Errorf("speed %v, 3 ticks later %v", was, now)
	}
	if n := 3 + b.until("the first one is taken", 60, func() bool { return has() > 0 }); n < 9 || n > 14 {
		t.Errorf("the first one is taken after %d ticks", n)
	}
}

func TestWhatAllaysFetch(t *testing.T) {
	asked, most := 0, 600/allayRests+1
	for name, x := range map[string]struct {
		at     float64
		delay  int32
		change func(b *lab)
		want   bool
		rests  bool
	}{
		"close": {at: 24.5, want: true}, "far from its player": {at: 38.5, want: true}, "not to be taken": {at: 24.5, delay: NeverPicked},
		"too slow":     {at: 31.5, rests: true, change: func(b *lab) { b.blocks.Fill(15, 64, -5, 35, 70, 8, "cobweb") }},
		"out of sight": {at: 24.5, change: func(b *lab) { b.blocks.Fill(23, 63, -1, 25, 66, 1, "glass"); b.blocks.Put(24, 64, 0, "air") }},
		"refused":      {at: 24.5, rests: true, change: func(b *lab) { b.env.Listener = skyGreedless{b.env.Listener, &asked} }},
	} {
		t.Run(name, func(t *testing.T) {
			b := newPackLab(t, "26.4.1", &testSky{})
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			e, _, y := b.skyHelper(p, "cobblestone")
			b.setPlace(e, geom.Vec3{X: 22.5, Y: 65, Z: 3.5}, geom.Rot{})
			o := b.DropItem(b.level, geom.Vec3{X: x.at, Y: 64, Z: 0.5}, geom.Vec3{}, b.stack("cobblestone", 3), x.delay)
			if x.change != nil {
				x.change(b)
			}
			rested := false
			for range 600 {
				b.pass(1)
				rested = rested || y.rests > 0
				if b.Bag(e).Get(0).Count > 0 {
					break
				}
			}
			equal(t, "has it", [2]any{b.Bag(e).Get(0).Count > 0, alive(o)}, [2]any{x.want, !x.want})
			equal(t, "takes a rest from it", rested, x.rests)
			if asked > most || name == "refused" && asked < 2 {
				t.Errorf("asked %d times", asked)
			}
		})
	}
}

// An allay that likes nobody takes what is like the item in its hand all the same.
func TestAllaysFetchForNobody(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, _, x := b.skyHelper(p, "cobblestone")
	x.Player = entity.UUID{}
	b.DropItem(b.level, plus(e.Body.Pos, geom.Vec3{X: 7}), geom.Vec3{}, b.stack("cobblestone", 5), 0)
	b.until("it has them", 120, func() bool { return b.Bag(e).Get(0).Count == 5 })
}

// An allay takes what is up to a block away from its body, also from above and askew.
func TestHowFarAllaysReach(t *testing.T) {
	for _, c := range []struct {
		to   geom.Vec3
		want bool
	}{
		{geom.Vec3{X: 1.29}, true}, {geom.Vec3{X: 1.29, Y: -1.24, Z: 1.29}, true}, {geom.Vec3{X: 1.31}, false}, {geom.Vec3{Y: -1.26}, false},
	} {
		b := newPackLab(t, "26.4.1", &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m, x := b.skyHelper(p, "cobblestone")
		b.setPlace(e, geom.Vec3{X: 6.5, Y: 70, Z: 0.5}, geom.Rot{})
		x.wants = b.DropItem(b.level, plus(e.Body.Pos, c.to), geom.Vec3{}, b.stack("cobblestone", 5), 0).ID
		m.mind.retry = 5 // it looks for no way yet
		allayFetches(2, 1.75).run(b.skyThought(e))
		equal(t, fmt.Sprintf("takes an item at %v", c.to), len(m.deeds) > 0, c.want)
	}
}

type skyGreedless struct {
	Listener
	asked *int
}

func (x skyGreedless) Picking(*entity.Entity, *entity.Entity, int32) bool {
	*x.asked++
	return false
}

func TestAllaysFillTheirBag(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m, _ := b.skyHelper(p, "cobblestone")
	m.kind = &species{goals: []goal{allayFetches(0, 1)}, costs: path.Airy, hooks: hooks{roams: flies, wings: &wings{}}}
	b.setPlace(e, geom.Vec3{X: 20.5, Y: 65, Z: 0.5}, geom.Rot{})
	b.Bag(e).Set(0, b.stack("cobblestone", 50))
	o := b.DropItem(b.level, geom.Vec3{X: 21.5, Y: 64, Z: 0.5}, geom.Vec3{}, b.stack("cobblestone", 30), 0)
	b.pass(300)
	equal(t, "bag and ground", [2]int32{b.Bag(e).Get(0).Count, o.Logic.(*Item).Stack.Count}, [2]int32{64, 16})
}

func TestAllaysRestAfterAThrow(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, _, _ := b.skyHelper(p, "cobblestone")
	b.Bag(e).Set(0, b.stack("cobblestone", 5))
	b.until("it throws", 100, func() bool { return b.Bag(e).Get(0).Count == 0 })
	b.exit(b.skyLoose()[0], entity.Discarded)
	b.setPlace(e, geom.Vec3{X: 8.5, Y: 64, Z: 0.5}, geom.Rot{})
	b.DropItem(b.level, e.Body.Pos, geom.Vec3{}, b.stack("cobblestone", 3), 0)
	b.pass(allayRests - 2)
	equal(t, "rests", b.Bag(e).Get(0).Count, int32(0))
	b.until("it goes on", 300, func() bool { return b.Bag(e).Get(0).Count == 3 })
}

func TestWhereAllaysBringItems(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m, x := b.skyHelper(p, "cobblestone")
	note := geom.BlockPos{X: 9, Y: 64, Z: 9}
	b.blocks.Put(note.X, note.Y, note.Z, "note_block")
	eyes := plus(p.Body.Pos, geom.Vec3{Y: float64(b.eye(p.Entity))})
	for name, c := range map[string]struct {
		dim       key.Key
		heeds     int32
		far       float64
		noted, ok bool
	}{
		"player": {ok: true}, "note block": {dim: b.level.Dim.Key, heeds: 5, noted: true, ok: true},
		"note block in another world": {dim: "minecraft:elsewhere", heeds: 5, ok: true},
		"nobody":                      {far: allayFollows + 1},
	} {
		x.Block, x.Heeds = Spot{c.dim, note}, c.heeds
		b.setPlace(e, geom.Vec3{X: 0.5 + c.far, Y: 64, Z: 0.5}, geom.Rot{})
		at, noted, ok := b.skyThought(e).allayHome(x)
		equal(t, name, [2]bool{noted, ok}, [2]bool{c.noted, c.ok})
		if want := map[bool]geom.Vec3{true: middle(geom.BlockPos{X: note.X, Y: note.Y + 1, Z: note.Z}), false: eyes}[noted]; ok && at != want {
			t.Errorf("%s: %v, want %v", name, at, want)
		}
	}
	b.blocks.Put(note.X, note.Y, note.Z, "air")
	b.setPlace(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
	x.Block, x.Heeds = Spot{b.level.Dim.Key, note}, 5
	if at, noted, ok := b.skyThought(e).allayHome(x); at != eyes || noted || !ok || x.Heeds != 0 {
		t.Errorf("it goes on to %v, where a note block was", at)
	}
	x.Heeds, m.Gear[MainHand] = 0, item.Stack{}
	b.setPlace(e, geom.Vec3{X: allayFar + 9, Y: 64, Z: 0.5}, geom.Rot{})
	equal(t, "follows without an item", allayStays(5, 1).begin(b.skyThought(e)), false)
}

func TestAllaysKeepForeignItems(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	e, m := b.put("allay", 0.5, 65, 0.5)
	list := nbt.NewList(nbt.CompoundKind)
	for i, name := range []string{"cobblestone", "dirt", "diamond"} {
		list.Append(b.env.Items.Encode(b.stack(name, int32(i+1))))
	}
	m.Gear[MainHand] = b.stack("cobblestone", 1)
	again, err := b.Load(b.Save(e).Put("Inventory", list))
	if err != nil {
		t.Fatal(err)
	}
	kept, _ := b.Save(again).List("Inventory")
	equal(t, "inventory", nbt.Format(nbt.NewCompound().Put("x", kept)), nbt.Format(nbt.NewCompound().Put("x", list)))
	b.exit(e, entity.Discarded)
	b.enter(again, b.level)
	b.Kill(again)
	equal(t, "drops of its own", [2]int{int(b.dropped()["minecraft:cobblestone"]), len(b.dropped())}, [2]int{2, 1})
}

func TestAllaysIgnoreSpectators(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, _, _ := b.skyHelper(p, "cobblestone")
	b.SetMode(p, Spectator)
	b.Bag(e).Set(0, b.stack("cobblestone", 5))
	b.setPlace(e, geom.Vec3{X: 1.5, Y: 65, Z: 0.5}, geom.Rot{})
	b.pass(60)
	equal(t, "keeps it", b.Bag(e).Get(0).Count, int32(5))
	b.SetMode(p, Creative)
	b.until("it brings it", 300, func() bool { return b.Bag(e).Get(0).Count == 0 })
}

func TestAllaysDoubleForAShard(t *testing.T) {
	for name, does := range map[string]func(b *lab, p *Player, e *entity.Entity){
		"the shard is gone": func(b *lab, p *Player, _ *entity.Entity) { b.hold(p, "dirt", 1) },
		"the allay is gone": func(b *lab, _ *Player, e *entity.Entity) { b.exit(e, entity.Discarded) },
		"it was doubled":    func(b *lab, p *Player, e *entity.Entity) { b.Interact(p, e, Touch{}) },
		"it costs nothing": func(b *lab, p *Player, e *entity.Entity) {
			b.SetMode(p, Creative)
			b.Interact(p, e, Touch{})
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := newPackLab(t, "26.4.1", &testSky{})
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			e, _ := b.put("allay", 1.5, 64, 0.5)
			b.allayDance(e, true)
			b.hold(p, "amethyst_shard", 5)
			was := b.env.Listener
			b.env.Listener = skyMidst{was, func() {
				b.env.Listener = was
				does(b, p, e)
			}}
			b.Interact(p, e, Touch{})
			doubled := 0
			if name == "it was doubled" || name == "it costs nothing" {
				doubled = 1
				equal(t, "shards", p.Inventory.Get(p.Held).Count, 5-int32(switched(name == "it was doubled")))
			}
			equal(t, "allays", len(b.of("allay")), int(switched(alive(e)))+doubled)
		})
	}
}

func TestAllaysTellItemsApart(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	potion := func(id string) item.Stack {
		return b.with(b.stack("potion", 1), "minecraft:potion_contents", nbt.NewCompound().Put("potion", id))
	}
	named := b.with(b.stack("stick", 1), "minecraft:custom_name", "Bob")
	m := &Mob{}
	for _, x := range []struct {
		hand, other item.Stack
		want        bool
	}{
		{b.stack("stick", 1), named, true}, {named, b.stack("stick", 3), true}, {b.stack("stick", 1), b.stack("bone", 1), false},
		{potion("minecraft:swiftness"), potion("minecraft:swiftness"), true}, {potion("minecraft:swiftness"), potion("minecraft:healing"), false},
		{potion("minecraft:swiftness"), b.stack("potion", 1), false}, {item.Stack{}, item.Stack{}, false},
	} {
		m.Gear[MainHand] = x.hand
		equal(t, "alike", b.allayLikes(m, x.other), x.want)
	}
	bag, empty := b.env.Stores.Hold(1), b.env.Stores.Hold(1)
	bag.Set(0, b.stack("stick", 10))
	equal(t, "room", [4]int32{b.allayRoom(bag, b.stack("stick", 1)), b.allayRoom(bag, named), b.allayRoom(empty, named), b.allayRoom(nil, named)}, [4]int32{54, 0, 64, 0})
}

func TestAllaysHearNotes(t *testing.T) {
	inEverySky(t, "allay", func(t *testing.T, b *lab, _ *testSky) {
		told := 0
		block, other := geom.BlockPos{X: 13, Y: 64}, geom.BlockPos{X: -6, Y: 64}
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.env.Feats = func(by *entity.Entity, h feat.Feat) {
			if h.Kind == "minecraft:allay_drop_item_on_block" {
				told++
				equal(t, "who and where", [2]any{by, *h.At}, [2]any{p.Entity, block})
				equal(t, "block", b.data.BlockOf(*h.State).Key, key.Key("minecraft:note_block"))
				equal(t, "item", h.Item, b.stack("cobblestone", 1))
			}
		}
		e, m, x := b.skyHelper(p, "cobblestone")
		b.setPlace(e, geom.Vec3{X: 0.5, Y: 65, Z: 0.5}, geom.Rot{})
		b.blocks.Put(block.X, block.Y, block.Z, "note_block")
		b.blocks.Put(other.X, other.Y, other.Z, "note_block")
		b.blocks.Fill(8, 60, -5, 8, 70, 5, "white_wool")
		b.HearNote(b.level, block)
		equal(t, "behind wool", x.Heeds, int32(0))
		b.blocks.Fill(8, 60, -5, 8, 70, 5, "air")
		b.HearNote(b.level, geom.BlockPos{X: 18, Y: 64})
		equal(t, "too far", x.Heeds, int32(0))
		b.audience.near = nil
		b.HearNote(b.level, block)
		equal(t, "heeds before the sound arrives", x.Heeds, int32(0))
		shown := false
		for _, a := range b.audience.near {
			a, ok := a.(*out.Particles)
			shown = shown || ok && a.Type == b.data.ID("minecraft:particle_type", "minecraft:vibration")
		}
		equal(t, "shows it", shown, true)
		equal(t, "ticks until it arrives", b.until("it arrives", 20, func() bool { return x.Heeds > 0 }), 13)
		equal(t, "heeds", [2]any{x.Heeds, x.Block.Pos}, [2]any{int32(allayHeeds), block})
		b.setPlace(e, geom.Vec3{X: 0.5, Y: 65, Z: 0.5}, geom.Rot{})
		b.HearNote(b.level, other)
		b.pass(10)
		equal(t, "ignores others", [2]any{x.Heeds, x.Block.Pos}, [2]any{int32(allayHeeds - 10), block})
		b.skyTwice(e)
		b.setPlace(e, geom.Vec3{X: 11.5, Y: 65, Z: 0.5}, geom.Rot{})
		b.HearNote(b.level, block)
		b.pass(3)
		equal(t, "starts again", x.Heeds > allayHeeds-3, true)
		b.Bag(e).Set(0, b.stack("cobblestone", 5))
		b.until("it throws", 300, func() bool { return b.Bag(e).Get(0).Count == 0 })
		equal(t, "told", told, 5)
		if far := math.Sqrt(between(e.Body.Pos, middle(block))); far > allayThrows+0.5 {
			t.Errorf("%v blocks from the note block", far)
		}
		x.Heeds, m.Still = 1, true
		b.setPlace(e, geom.Vec3{X: -3.5, Y: 65, Z: 0.5}, geom.Rot{})
		m.Still = false
		b.pass(2)
		b.HearNote(b.level, other)
		b.pass(5)
		equal(t, "another one later", x.Block.Pos, other)
	})
}

// TestAllaysHearTheNearestNote: of note blocks that play in one tick an allay hears the nearest, and the first of two that are equally far.
// A note that is on its way keeps it from hearing others.
func TestAllaysHearTheNearestNote(t *testing.T) {
	inEverySky(t, "allay", func(t *testing.T, b *lab, _ *testSky) {
		for _, c := range []struct {
			what  string
			first int32 // blocks away
			later int   // ticks until the next one plays
			next  int32
			hears int32
		}{{"the far one first", -9, 0, 4, 4}, {"the near one first", 4, 0, -9, 4}, {"equally far", -5, 0, 5, -5}, {"a tick later", -12, 1, 2, -12}, {"six ticks later", -12, 6, 2, -12}} {
			e, m := b.put("allay", 0.5, 64, 0.5)
			m.SetBase(b.known.airspeed, 0)
			at := func(x int32) geom.BlockPos { return geom.BlockPos{X: x, Y: 64} }
			for _, x := range []int32{c.first, c.next} {
				b.blocks.Put(x, 64, 0, "note_block")
			}
			b.HearNote(b.level, at(c.first))
			b.pass(c.later)
			b.HearNote(b.level, at(c.next))
			x := m.Nature.(*Allay)
			b.until(c.what, 20, func() bool { return x.Heeds > 0 })
			equal(t, c.what, x.Block.Pos, at(c.hears))
			b.exit(e, entity.Discarded)
			for _, x := range []int32{c.first, c.next} {
				b.blocks.Put(x, 64, 0, "air")
			}
		}
		_, m := b.put("allay", 0.5, 64, 0.5)
		b.blocks.Put(9, 64, 0, "note_block")
		b.HearNote(b.level, geom.BlockPos{X: 9, Y: 64})
		b.pass(2)
		b.blocks.Put(9, 64, 0, "air")
		for range 12 {
			b.pass(1)
			equal(t, "likes a block that is gone", m.Nature.(*Allay).Heeds, 0)
		}
	})
}

// TestAllaysThrowOnNoteBlocks has a player on a note block to whom an allay throws.
func TestAllaysThrowOnNoteBlocks(t *testing.T) {
	inEverySky(t, "allay", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.blocks.Put(0, 63, 0, "note_block")
		e, _, _ := b.skyHelper(p, "cake")
		for _, c := range []struct {
			high  float64
			above string // has to crawl below it
			later int32  // the height of the block since 26.3
		}{{64, "air", 64}, {64.375, "air", 64}, {64.4375, "air", 65}, {64, "stone", 63}} {
			told := []int32{}
			b.env.Feats = func(_ *entity.Entity, h feat.Feat) {
				if h.Kind == "minecraft:allay_drop_item_on_block" {
					told = append(told, h.At.Y)
					state, _ := b.level.Blocks.Get(*h.At)
					equal(t, "the block", *h.State, state)
				}
			}
			b.blocks.Put(0, 65, 0, c.above)
			b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: c.high, Z: 0.5}, geom.Rot{})
			b.pass(1)
			b.setPlace(e, geom.Vec3{X: 1.5, Y: c.high, Z: 0.5}, geom.Rot{})
			b.Bag(e).Set(0, b.stack("cake", 1))
			b.until("it throws", 300, func() bool { return b.Bag(e).Get(0).Count == 0 })
			want := int32(63)
			if b.data.Version.Data >= version263 {
				want = c.later
			}
			equal(t, fmt.Sprintf("below a player at %v with %s above", c.high, c.above), fmt.Sprint(told), fmt.Sprint([]int32{want}))
		}
	})
}

func TestAllaysHearFastNotes(t *testing.T) {
	for _, every := range []int{1, 4, 8, 20} {
		b := newPackLab(t, "26.4.1", &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m, x := b.skyHelper(p, "cobblestone")
		block, shown := geom.BlockPos{X: 11, Y: 64}, 0
		b.blocks.Put(block.X, block.Y, block.Z, "note_block")
		for i := range 700 {
			if i < 12 {
				b.setPlace(e, geom.Vec3{X: 0.5, Y: 65, Z: 0.5}, geom.Rot{})
			}
			if i == 12 {
				equal(t, fmt.Sprintf("heeds a note every %d ticks", every), x.Heeds > 0, true)
			}
			if i%every == 0 {
				b.audience.near = nil
				late := x.due > 0
				b.HearNote(b.level, block)
				for _, a := range b.audience.near {
					if a, ok := a.(*out.Particles); ok && a.Type == b.data.ID("minecraft:particle_type", "minecraft:vibration") {
						shown++
						equal(t, "shows a note that it does not hear", late, false)
					}
				}
			}
			b.pass(1)
		}
		if shown == 0 || x.Heeds < allayHeeds-50 || m.Dead() {
			t.Errorf("a note every %d ticks: %d shown, and it stays for %d more ticks", every, shown, x.Heeds)
		}
	}
}

func TestAllaysDance(t *testing.T) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			b := newSkies(t, v, &testSky{})
			h := b.hives()
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			b.place(4, 64, 0, 4, 64, 0, "jukebox")
			state, _ := b.level.Blocks.Get(geom.BlockPos{X: 4, Y: 64})
			full, ok := b.data.BlockOf(state).With(state, "has_record", "true")
			if !ok {
				t.Fatal("no jukebox with a record")
			}
			e, m := b.put("allay", 0.5, 65, 2.5)
			x := m.Nature.(*Allay)
			dances, can := b.Types.Of(e.Type, "Allay", "DATA_DANCING"), b.Types.Of(e.Type, "Allay", "DATA_CAN_DUPLICATE")
			box := geom.BlockPos{X: 4, Y: 64}
			h.music = true
			b.level.Blocks.Set(box, full)
			b.setPlace(e, geom.Vec3{X: 12.5, Y: 70, Z: 6.5}, geom.Rot{})
			b.HearMusic(b.level, box)
			equal(t, "hears it too far away", b.allayDances(e), false)
			b.setPlace(e, geom.Vec3{X: 0.5, Y: 65, Z: 2.5}, geom.Rot{})
			b.HearMusic(b.level, box)
			equal(t, "dances", b.allayDances(e), true)
			equal(t, "shows it", e.Meta[dances], any(true))
			b.pass(10 * allayStrolls)
			if far := between(e.Body.Pos, geom.Vec3{X: 4.5, Y: 64, Z: 0.5}); far > allayMusic*allayMusic {
				t.Errorf("%v blocks away", math.Sqrt(far))
			}

			e.Replace(b.known.customName, &text.Text{Value: "Bob"})
			b.setPlace(e, geom.Vec3{X: 1.5, Y: 65, Z: 0.5}, geom.Rot{})
			b.hold(p, "amethyst_shard", 3)
			b.audience.near = nil
			b.env.Listener = skyless{b.env.Listener}
			equal(t, "a plugin refuses", b.Interact(p, e, Touch{}), false)
			equal(t, "allays and shards", [2]int32{int32(len(b.of("allay"))), p.Inventory.Get(p.Held).Count}, [2]int32{1, 3})
			b.env.Listener = b.env.Listener.(skyless).Listener
			equal(t, "click", b.Interact(p, e, Touch{}), true)
			equal(t, "allays and shards", [2]int32{int32(len(b.of("allay"))), p.Inventory.Get(p.Held).Count}, [2]int32{2, 2})
			equal(t, "event", b.skyStatus(e, "IN_LOVE_HEARTS"), true)
			equal(t, "sound", b.skySound("block.amethyst_block.chime") != nil, true)
			for _, o := range b.of("allay") {
				equal(t, "waits", [2]any{o.Logic.(*Mob).Nature.(*Allay).Wait > allayWaits-2, o.Meta[can]}, [2]any{true, any(false)})
				if o != e {
					equal(t, "has a name", o.Meta[b.known.customName] != nil, false)
					equal(t, "place", o.Body.Pos, e.Body.Pos)
				}
			}
			b.skyTwice(e)
			b.hold(p, "amethyst_shard", 2)
			b.Interact(p, e, Touch{})
			equal(t, "not again", len(b.of("allay")), 2)
			equal(t, "takes the shard", m.Gear[MainHand], b.stack("amethyst_shard", 1))
			x.Wait = 2
			b.pass(2)
			equal(t, "can again", [2]any{x.Wait, e.Meta[can]}, [2]any{int64(0), any(true)})
			h.music = false
			b.pass(1)
			equal(t, "dances after the end", [2]any{b.allayDances(e), e.Meta[dances]}, [2]any{false, any(false)})
			h.music = true
			b.HearMusic(b.level, box)
			b.setPlace(e, geom.Vec3{X: 15.5, Y: 65, Z: 0.5}, geom.Rot{})
			b.pass(allayChecks)
			equal(t, "dances far away", b.allayDances(e), false)
			b.allayDance(e, true)
			b.pass(100)
			equal(t, "dances for a plugin", b.allayDances(e), true)
		})
	}
}

func TestAllaysAreFriends(t *testing.T) {
	inEverySky(t, "allay", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		q, _ := b.join("Ben", 3.5, 64, 0.5)
		e, m, _ := b.skyHelper(p, "cobblestone")
		equal(t, "its player", b.Hurt(e, b.skyBy(p), 5), false)
		equal(t, "another one", b.Hurt(e, b.skyBy(q), 5), true)
		equal(t, "health", m.Health, float32(15))
		start, far := e.Body.Pos, 0.0
		for range perSecond {
			b.pass(1)
			far = max(far, between(start, e.Body.Pos))
		}
		equal(t, "a second later", m.Health, float32(17))
		if far < 4 {
			t.Errorf("flees only %v blocks", math.Sqrt(far))
		}

		name, _, _ := allaySounds(m, "ambient")
		equal(t, "with", name, key.Key("minecraft:entity.allay.ambient_with_item"))
		b.Bag(e).Set(0, b.stack("cobblestone", 7))
		before := len(b.skyLoose())
		m.pause = 0
		b.Hurt(e, b.skyBy(q), 100)
		equal(t, "dead", m.Dead(), true)
		n := int32(0)
		for _, o := range b.skyLoose()[before:] {
			n += o.Logic.(*Item).Stack.Count
		}
		equal(t, "drops", n, int32(8))
		equal(t, "experience", len(b.of("experience_orb")), 0)
		name, _, _ = allaySounds(&Mob{kind: m.kind}, "ambient")
		equal(t, "without", name, key.Key("minecraft:entity.allay.ambient_without_item"))
	})
}

func TestAllaysStayClose(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, _, x := b.skyHelper(p, "cobblestone")
	b.setPlace(e, geom.Vec3{X: 40.5, Y: 66, Z: 0.5}, geom.Rot{})
	b.until("it is back", 600, func() bool { return between(e.Body.Pos, p.Body.Pos) < allayFar*allayFar })
	for range 60 {
		b.pass(20)
		if far := math.Sqrt(between(e.Body.Pos, p.Body.Pos)); far > allayFar+8 {
			t.Fatalf("%v blocks away", far)
		}
	}
	b.setPlace(e, geom.Vec3{X: allayFollows + 40, Y: 66, Z: 0.5}, geom.Rot{})
	b.pass(200)
	equal(t, "too far to follow", between(e.Body.Pos, p.Body.Pos) > allayFollows*allayFollows, true)
	equal(t, "still likes it", x.Player, p.UUID)
}

// skyGhast puts a grown happy ghast into the world, with a harness when somebody is to put it on.
func (b *lab) skyGhast(p *Player, x, y, z float64) (*entity.Entity, *Mob, *HappyGhast) {
	e, m := b.put("happy_ghast", x, y, z)
	if p != nil {
		m.Gear[BodyArmor] = b.stack("blue_harness", 1)
	}
	b.pass(1)
	return e, m, m.Nature.(*HappyGhast)
}

func TestHappyGhastsComeBack(t *testing.T) {
	for _, rides := range []bool{false, true} {
		b := newPackLab(t, "26.4.1", &testSky{})
		p, _ := b.join("Anna", 4.5, 66, 0.5)
		e, m := b.put("happy_ghast", 0.5, 66, 0.5)
		m.Gear[BodyArmor] = b.stack("blue_harness", 1)
		x := m.Nature.(*HappyGhast)
		x.Home, x.Lives, x.reach = geom.BlockPos{X: 9, Y: 66}, true, happyCloser
		if rides {
			b.Mount(p.Entity, e)
		}
		b.pass(3)
		equal(t, "home", x.Home, geom.BlockPos{X: 9, Y: 66})
		equal(t, "silent", b.skySound("entity.happy_ghast.harness_goggles_down") == nil && b.skySound("entity.happy_ghast.harness_goggles_up") == nil, true)
	}
}

func TestHappyGhastsReturn(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 60.5, 64, 0.5)
	e, m := b.put("happy_ghast", 0.5, 66, 0.5)
	x := m.Nature.(*HappyGhast)
	x.Home, x.Lives = geom.BlockPos{Y: 66}, true
	b.setPlace(e, geom.Vec3{X: happyRoam + 6, Y: 66, Z: 0.5}, geom.Rot{})
	b.until("it flies", 2000, func() bool { return x.roams })
	equal(t, "back home", between(x.to, middle(x.Home)) <= happyRoam*happyRoam, true)
	equal(t, "home", x.Home, geom.BlockPos{Y: 66})
}

func TestHappyGhastsStayOutOfWalls(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 91, 0.5)
	b.blocks.Fill(-20, 55, -20, 20, 90, 20, "stone")
	b.blocks.Fill(-7, 64, -7, 7, 72, 7, "air")
	e, m := b.put("happy_ghast", 0.5, 66, 0.5)
	x := m.Nature.(*HappyGhast)
	was, ways := x.to, 0
	for range 4000 {
		b.pass(1)
		if x.roams && x.to != was {
			was = x.to
			ways++
			equal(t, "free", b.rooms[0].space.Free(e.Body.Size.At(was), entity.Stance{}), true)
		}
	}
	if ways < 5 {
		t.Errorf("only %d ways", ways)
	}
}

// A happy ghast goes to places that have a block within 15 straight above, below or beside them, and sinks where nothing is near.
func TestWhereHappyGhastsGo(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, _, x := b.skyGhast(p, 0.5, 72, 0.5)
	spots := func(y float64) (least, most float64) {
		b.setPlace(e, geom.Vec3{X: 0.5, Y: y, Z: 0.5}, geom.Rot{})
		x.Home, x.Lives = blockAt(e.Body.Pos), true
		o := b.skyThought(e)
		o.w.space = b.rooms[0].space
		least, most = math.Inf(1), math.Inf(-1)
		for range 2000 {
			to := o.happySpot()
			if y < 100 || to.Y < 79 {
				least = min(least, to.Y)
			}
			most = max(most, to.Y)
		}
		return least, most
	}
	if least, most := spots(74); least < 58 || least > 65.2 || most < 78.5 || most >= 79 {
		t.Errorf("on flat land from %.2f to %.2f", least, most)
	}
	if _, most := spots(108); most > 108 {
		t.Errorf("high up it goes up to %.2f", most)
	}
	b.place(5, 64, 0, 8, 140, 3, "stone")
	if _, most := spots(108); most < 120 {
		t.Errorf("beside a tower it goes up to %.2f only", most)
	}
}

// TestFliersGetStraightDown has places and an item right below those that fly, where walkers would only have to fall.
func TestFliersGetStraightDown(t *testing.T) {
	inEverySky(t, "bee", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for i, name := range []string{"bee", "allay", "vex"} {
			if !b.has(key.MC(name)) {
				continue
			}
			to := geom.Vec3{X: 8.5 + 8*float64(i), Y: 64, Z: 0.5}
			e, m := b.put(name, to.X, 72, to.Z)
			k := *m.kind
			k.goals, k.hunts = []goal{{uses: walks, begin: func(t *thought) bool { return t.walk(to, 1, 0) }, stay: walking, end: halts}}, nil
			m.kind = &k
			b.until("the "+name+" is down", 100, func() bool { return e.Body.Pos.Y < 65 })
			b.exit(e, entity.Discarded)
		}
		if b.has(key.MC("allay")) {
			e, _, _ := b.skyHelper(p, "cobblestone")
			at := geom.Vec3{X: 0.5, Y: 64, Z: 8.5}
			b.setPlace(e, geom.Vec3{X: at.X, Y: 70, Z: at.Z}, geom.Rot{})
			b.DropItem(b.level, at, geom.Vec3{}, b.stack("cobblestone", 1), 0)
			b.until("the allay has the item", 150, func() bool { return b.Bag(e).Get(0).Count > 0 })
		}
	})
}

func TestSpeedOfHappyGhasts(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m, x := b.skyGhast(p, 0.5, 80, 0.5)
	flying := b.data.ID("minecraft:attribute", "minecraft:flying_speed")
	pace := func() float64 { return m.kind.rides.pace(b.Entities, nil, m) }
	pushed := func() float64 {
		e.Body.Vel, x.push = geom.Vec3{}, 0
		b.setPlace(e, geom.Vec3{X: 0.5, Y: 80, Z: 0.5}, geom.Rot{})
		o := b.skyThought(e)
		o.w.space = b.rooms[0].space
		x.to, x.roams = geom.Vec3{X: 20.5, Y: 80, Z: 0.5}, true
		o.ghastRoams(&x.drifter, nil)
		return e.Body.Vel.X
	}
	rides, flies := pace(), pushed()
	near(t, "push", flies, ghastPush*m.Base(flying))
	m.SetBase(flying, 2*m.Base(flying))
	equal(t, "ridden", pace(), 2*rides)
	near(t, "push with twice the speed", pushed(), 2*flies)
}

func TestHarnesses(t *testing.T) {
	inEverySky(t, "happy_ghast", func(t *testing.T, b *lab, _ *testSky) {
		told := 0
		b.env.Feats = func(_ *entity.Entity, h feat.Feat) {
			if h.Kind == "minecraft:player_sheared_equipment" && h.Item.Count == 1 && h.Entity != nil {
				told++
			}
		}
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m, x := b.skyGhast(nil, 4.5, 64, 0.5)
		x.Home = geom.BlockPos{X: 20, Y: 64}
		b.hold(p, "blue_harness", 2)
		equal(t, "put on", b.Interact(p, e, Touch{}), true)
		equal(t, "worn and left", [2]any{m.Gear[BodyArmor], p.Inventory.Get(p.Held).Count}, [2]any{b.stack("blue_harness", 1), int32(1)})
		equal(t, "sound", b.skySound("entity.happy_ghast.equip") != nil, true)
		b.pass(1)
		equal(t, "new home", x.Home, blockAt(e.Body.Pos))
		b.skyTwice(e)

		x.Home = geom.BlockPos{X: 20, Y: 64}
		b.hold(p, "shears", 1)
		b.env.Listener = skyUnshorn{b.env.Listener}
		b.Shear(e, &Shears{By: p, Tool: p.Gear[MainHand]})
		equal(t, "a plugin refuses", m.Gear[BodyArmor].Count, int32(1))
		b.env.Listener = b.env.Listener.(skyUnshorn).Listener
		other, _ := b.join("Ben", 1.5, 64, 0.5)
		b.Mount(other.Entity, e)
		equal(t, "somebody rides", b.Shear(e, &Shears{By: p, Tool: p.Gear[MainHand]}), false)
		b.Dismount(other.Entity)
		b.setPlace(other.Entity, geom.Vec3{X: 100, Y: 64}, geom.Rot{})
		equal(t, "shear", b.Interact(p, e, Touch{}), true)
		equal(t, "bare, and one lies there", [2]any{m.Gear[BodyArmor].Count, b.dropped()["minecraft:blue_harness"]}, [2]any{int32(0), int32(1)})
		equal(t, "sound", b.skySound("entity.happy_ghast.unequip") != nil, true)
		equal(t, "told", told, 1)
		b.pass(1)
		equal(t, "new home", x.Home, blockAt(e.Body.Pos))
		equal(t, "again", b.Shear(e, &Shears{By: p, Tool: p.Gear[MainHand]}), false)

		at := blockAt(e.Body.Pos)
		d := Dispenser{Level: b.level, At: geom.BlockPos{X: at.X, Y: at.Y, Z: at.Z - 4}, Way: geom.South, Item: b.stack("red_harness", 1)}
		d.At.Z = at.Z - 1
		b.SetGrowth(e, -childhood)
		b.pass(1)
		_, ok := b.Dispense("equip", d)
		equal(t, "a ghastling", ok, false)
		b.hold(p, "red_harness", 1)
		b.setPlace(p.Entity, geom.Vec3{X: e.Body.Pos.X + 1, Y: 64, Z: 0.5}, geom.Rot{})
		b.Interact(p, e, Touch{})
		equal(t, "a ghastling", m.Gear[BodyArmor].Count, int32(0))
		b.SetGrowth(e, 0)
		_, ok = b.Dispense("equip", d)
		equal(t, "dispensed", [2]any{ok, m.Gear[BodyArmor]}, [2]any{true, b.stack("red_harness", 1)})
		b.pass(1)
		b.Hurt(e, b.Damage(playerAttack), 100)
		equal(t, "drops it", b.dropped()["minecraft:red_harness"], int32(1))
	})
}

// skyUnshorn is a listener that lets nothing be shorn.
type skyUnshorn struct{ Listener }

func (skyUnshorn) Shearing(*entity.Entity, *Shears) bool { return false }

func TestRidingHappyGhasts(t *testing.T) {
	inEverySky(t, "happy_ghast", func(t *testing.T, b *lab, _ *testSky) {
		var all []*Player
		for i := range 5 {
			p, _ := b.join(string(rune('A'+i))+"nna", 3.5, 80, float64(i))
			all = append(all, p)
		}
		bare, _, _ := b.skyGhast(nil, 40.5, 80, 0.5)
		b.setPlace(all[0].Entity, geom.Vec3{X: 38, Y: 80, Z: 0.5}, geom.Rot{})
		b.Interact(all[0], bare, Touch{})
		equal(t, "without a harness", all[0].Vehicle, entity.ID(0))
		b.exit(bare, entity.Discarded)
		b.setPlace(all[0].Entity, geom.Vec3{X: 3.5, Y: 80, Z: 0}, geom.Rot{})

		e, m, x := b.skyGhast(all[0], 0.5, 80, 0.5)
		equal(t, "sneaking", b.Interact(all[0], e, Touch{Sneaks: true}), false)
		for i, p := range all {
			b.hold(p, "shears", int32(switched(i == 1)))
			equal(t, "click", b.Interact(p, e, Touch{}), true)
			equal(t, "rides", p.Vehicle == e.ID, i < happySeats)
			b.pass(1)
		}
		equal(t, "goggles", b.skySound("entity.happy_ghast.harness_goggles_down") != nil, true)
		equal(t, "not yet", b.skySound("entity.happy_ghast.harness_goggles_up") == nil, true)
		b.setPlace(all[4].Entity, geom.Vec3{X: 300, Y: 64}, geom.Rot{})
		yaw := e.Body.Rot.Yaw
		sin, cos := math.Sincos(float64(yaw) * math.Pi / 180)
		for i, seat := range [happySeats][2]float64{{0, 1.7}, {-1.7, 0}, {0, -1.7}, {1.7, 0}} {
			at := all[i].Body.Pos
			want := geom.Vec3{X: e.Body.Pos.X + seat[0]*cos - seat[1]*sin, Y: at.Y, Z: e.Body.Pos.Z + seat[1]*cos + seat[0]*sin}
			if far := between(at, want); far > 0.01 || at.Y < e.Body.Pos.Y+3 {
				t.Errorf("rider %d is at %v, want %v", i, at, want)
			}
		}

		equal(t, "the second cannot steer", b.Drive(all[1], geom.Vec3{X: e.Body.Pos.X + 0.1, Y: 80, Z: e.Body.Pos.Z}, geom.Rot{}, false), false)
		from := e.Body.Pos
		for range 100 {
			b.pass(1)
			at := e.Body.Pos
			equal(t, "steers", b.Drive(all[0], geom.Vec3{X: at.X + 0.15, Y: at.Y + 0.09, Z: at.Z}, geom.Rot{}, false), true)
		}
		equal(t, "way", between(from, e.Body.Pos) > 17*17, true)
		at := e.Body.Pos
		equal(t, "too fast", b.Drive(all[0], geom.Vec3{X: at.X + 4, Y: at.Y, Z: at.Z}, geom.Rot{}, false), false)
		b.setPlace(all[4].Entity, geom.Vec3{X: at.X, Y: at.Y + 4.1, Z: at.Z}, geom.Rot{})
		b.pass(1)
		equal(t, "somebody is on it", b.Drive(all[0], geom.Vec3{X: at.X, Y: at.Y, Z: at.Z + 0.1}, geom.Rot{}, false), false)
		b.setPlace(all[4].Entity, geom.Vec3{X: 300, Y: 64}, geom.Rot{})

		m.Fallen = 0
		b.Dismount(all[0].Entity)
		b.setPlace(all[0].Entity, geom.Vec3{X: 300, Y: 64}, geom.Rot{})
		b.pass(1)
		equal(t, "new home", x.Home, blockAt(e.Body.Pos))
		equal(t, "the second moves up", e.Riders[0], all[1].ID)
		for _, p := range all[1:4] {
			b.Dismount(p.Entity)
			b.setPlace(p.Entity, geom.Vec3{X: 300, Y: 64}, geom.Rot{})
		}
		b.pass(1)
		equal(t, "goggles", b.skySound("entity.happy_ghast.harness_goggles_up") != nil, true)
		equal(t, "unhurt", m.Health, float32(20))

		p := all[1]
		for _, y := range []float64{64, 65, 80} {
			b.setPlace(e, geom.Vec3{X: 0.5, Y: y, Z: 0.5}, geom.Rot{})
			b.setPlace(p.Entity, geom.Vec3{X: 3.5, Y: y}, geom.Rot{})
			b.Mount(p.Entity, e)
			b.Dismount(p.Entity)
			equal(t, "gets off on top", p.Body.Pos, geom.Vec3{X: 0.5, Y: y + float64(e.Body.Size.Height), Z: 0.5})
		}
		b.blocks.Fill(-8, 70, -8, 8, 70, 8, "stone")
		b.setPlace(e, geom.Vec3{X: 0.5, Y: 65, Z: 0.5}, geom.Rot{})
		b.setPlace(p.Entity, geom.Vec3{X: 3.5, Y: 65}, geom.Rot{})
		b.Mount(p.Entity, e)
		b.Dismount(p.Entity)
		equal(t, "gets off on top, also into a ceiling", p.Body.Pos, geom.Vec3{X: 0.5, Y: 65 + float64(e.Body.Size.Height), Z: 0.5})
	})
}

func TestStillHappyGhastsAreSolid(t *testing.T) {
	inEverySky(t, "happy_ghast", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 20.5, 64, 20.5)
		e, m, x := b.skyGhast(nil, 0.5, 80, 0.5)
		kinds := []string{"cow", "zombie", "chicken", "armor_stand", "minecart", "oak_boat", "item", "experience_orb"}
		drop := func(still int32) string {
			var high []string
			for _, kind := range kinds {
				b.setPlace(e, geom.Vec3{X: 0.5, Y: 80, Z: 0.5}, geom.Rot{})
				x.Still = still
				c := nbt.NewCompound().Put("id", "minecraft:"+kind).Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 84.5, Z: 0.5}))
				if kind == "item" {
					c.Put("Item", nbt.NewCompound().Put("id", "minecraft:stone").Put("count", int32(1)))
				}
				o, err := b.Load(c)
				if err != nil {
					t.Fatal(err)
				}
				b.enter(o, b.level)
				b.pass(12)
				if o.Body.Pos.Y == 84 && o.Body.OnGround {
					high = append(high, kind)
				}
				b.exit(o, entity.Discarded)
			}
			return strings.Join(high, " ")
		}
		equal(t, "stand on a still one", drop(100), strings.Join(kinds, " "))
		equal(t, "stand on a moving one", drop(0), "")
		b.SetGrowth(e, -childhood)
		equal(t, "stand on a still ghastling", drop(100), "")
		b.SetGrowth(e, 0)
		b.setPlace(e, geom.Vec3{X: 0.5, Y: 80, Z: 0.5}, geom.Rot{})
		x.Still = 100
		b.pass(2)
		equal(t, "solid", len(b.rooms[0].ents.Solid), 1)
		pearl := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:ender_pearl"), By: p.Entity, At: geom.Vec3{X: 0.5, Y: 90, Z: 0.5}, Way: geom.Vec3{Y: -1}, Force: 1})
		b.until("the pearl lands", 40, func() bool { return !alive(pearl) })
		if y := p.Body.Pos.Y; y < 84 || y > 85 {
			t.Errorf("the pearl takes its thrower to %v", p.Body.Pos)
		}
		m.Health = 0
		b.pass(1)
		equal(t, "solid after its death", len(b.rooms[0].ents.Solid), 0)
	})
}

func TestStandingOnHappyGhasts(t *testing.T) {
	inEverySky(t, "happy_ghast", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 84, 0.5)
		e, m, x := b.skyGhast(nil, 0.5, 80, 0.5)
		slot := b.Types.Of(e.Type, "HappyGhast", "STAYS_STILL")
		e.Body.Rot.Yaw, m.Health = 130, 10
		b.pass(3)
		equal(t, "stands still", [3]any{x.Still, e.Meta[slot], e.Body.Rot.Yaw}, [3]any{int32(happyStands), any(true), float32(90)})
		from := e.Body.Pos
		for i := range 400 {
			b.setPlace(p.Entity, geom.Vec3{X: from.X + 1.9, Y: from.Y + 4 + float64(i%20)*0.09, Z: from.Z - 1.9}, geom.Rot{})
			b.pass(1)
		}
		equal(t, "place", e.Body.Pos, from)
		b.skyTwice(e)
		b.setPlace(p.Entity, geom.Vec3{X: from.X, Y: from.Y + 4 + happyAbove, Z: from.Z}, geom.Rot{})
		b.pass(happyStands - 1)
		equal(t, "a bit later", x.Still, int32(1))
		b.pass(1)
		equal(t, "moves again", [2]any{x.Still, e.Meta[slot]}, [2]any{int32(0), any(false)})
		for _, at := range []geom.Vec3{{X: from.X + 2.4, Y: from.Y + 4, Z: from.Z}, {X: from.X, Y: from.Y + 3, Z: from.Z}} {
			b.setPlace(e, from, geom.Rot{})
			b.setPlace(p.Entity, at, geom.Rot{})
			b.pass(1)
			equal(t, "next to it", x.Still, int32(0))
		}
		b.SetMode(p, Spectator)
		b.setPlace(p.Entity, geom.Vec3{X: from.X, Y: from.Y + 4, Z: from.Z}, geom.Rot{})
		b.pass(1)
		equal(t, "a spectator", x.Still, int32(0))
		b.SetMode(p, Creative)
		b.SetGrowth(e, -childhood)
		b.setPlace(p.Entity, geom.Vec3{X: e.Body.Pos.X, Y: e.Body.Pos.Y + float64(e.Body.Size.Height), Z: e.Body.Pos.Z}, geom.Rot{})
		b.pass(1)
		equal(t, "on a ghastling", x.Still, int32(0))
	})
}

func TestHomesOfHappyGhasts(t *testing.T) {
	for _, c := range []struct {
		name    string
		harness bool
		growth  int32
		reach   float64
	}{{"bare", false, 0, 64}, {"with a harness", true, 0, 32}, {"ghastling", false, forever, 32}} {
		t.Run(c.name, func(t *testing.T) {
			b := newPackLab(t, "26.4.1", &testSky{})
			b.join("Anna", 30.5, 64, 0.5)
			e, m := b.put("happy_ghast", 0.5, 66, 0.5)
			b.SetGrowth(e, c.growth)
			if c.harness {
				m.Gear[BodyArmor] = b.stack("blue_harness", 1)
			}
			b.pass(1)
			x, far, way := m.Nature.(*HappyGhast), 0.0, 0.0
			home := x.Home
			equal(t, "home", home, geom.BlockPos{Y: 66})
			for range 6000 {
				was := e.Body.Pos
				b.pass(1)
				way += math.Sqrt(between(was, e.Body.Pos))
				if c.growth == 0 {
					far = max(far, math.Sqrt(between(e.Body.Pos, middle(home))))
				}
			}
			if far > c.reach+2 || way < 60 {
				t.Errorf("%.1f blocks from home, flew %.1f", far, way)
			}
			if c.growth == 0 {
				equal(t, "home", x.Home, home)
			}
			saved := b.Save(e)
			equal(t, "radius", number(saved, "home_radius", 0), int32(c.reach))
			b.setPlace(e, geom.Vec3{X: float64(x.Home.X) + c.reach + happyMoved + 3, Y: 66, Z: float64(x.Home.Z)}, geom.Rot{})
			b.pass(1)
			if far := between(middle(x.Home), e.Body.Pos); far > 4 {
				t.Errorf("after a move %v blocks from home", math.Sqrt(far))
			}
		})
	}
}

func TestHappyGhastsHeal(t *testing.T) {
	for _, c := range []struct {
		name  string
		rain  bool
		y     float64
		dim   key.Key
		water int32 // blocks from one side
		roof  string
		biome key.Key // plains when empty
		want  float32 // after 30 seconds, 19 is all there is
	}{
		{name: "usual", y: 70, want: 1}, {name: "rain", rain: true, y: 70, want: 19},
		{name: "snow", rain: true, y: 70, biome: "minecraft:snowy_plains", want: 19}, {name: "desert", rain: true, y: 70, biome: "minecraft:desert", want: 19},
		{name: "rain below a roof", rain: true, y: 70, roof: "stone", want: 1},
		{name: "rain below iron bars", rain: true, y: 70, roof: "iron_bars", want: 1}, {name: "rain and water", rain: true, y: 70, water: 17, want: 1},
		{name: "rain and water at one side", rain: true, y: 70, water: 8, want: 19},
		{name: "clouds", y: 188.5, want: 19}, {name: "clouds", y: 196, want: 19}, {name: "below the clouds", y: 187.5, want: 1}, {name: "above the clouds", y: 197, want: 1},
		{name: "same height in the End", y: 190, dim: "minecraft:the_end", want: 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newSkies(t, "26.4.1", &testSky{raining: c.rain})
			if c.dim != "" {
				b.level.Dim.Type = b.data.ID("minecraft:dimension_type", c.dim)
			}
			biome := b.data.ID(biomes, cmp.Or(c.biome, "minecraft:plains"))
			equal(t, "biome", b.level.Blocks.Column(geom.ChunkPos{}).SetBiome(0, int32(c.y), 0, biome), true)
			b.join("Anna", 20.5, 64, 0.5)
			if c.roof != "" {
				b.place(-8, 90, -8, 8, 90, 8, c.roof)
			}
			if c.water > 0 {
				b.place(9-c.water, 70, -8, 8, 71, 8, "water")
			}
			e, m := b.put("happy_ghast", 0.5, c.y, 0.5)
			m.kind = &species{act: m.kind.act, hooks: hooks{roams: flies, airs: happyAirs}}
			m.Health = 1
			for range happyMends {
				b.setPlace(e, geom.Vec3{X: 0.5, Y: c.y, Z: 0.5}, geom.Rot{})
				b.pass(1)
			}
			equal(t, "healed", m.Health-1, c.want)
		})
	}
}

func TestGhastlings(t *testing.T) {
	inEverySky(t, "happy_ghast", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("happy_ghast", 2.5, 64, 0.5)
		b.SetGrowth(e, -childhood)
		b.hold(p, "snowball", 2)
		equal(t, "eats", b.Interact(p, e, Touch{}), true)
		equal(t, "a tenth less", [2]int32{m.Growth, p.Inventory.Get(p.Held).Count}, [2]int32{-childhood * 9 / 10, 1})
		name, volume, _ := happySounds(m, "hurt")
		equal(t, "voice", name, key.Key("minecraft:entity.ghastling.hurt"))
		equal(t, "volume", volume, 1)
		b.hold(p, "dirt", 0)

		b.setPlace(e, geom.Vec3{X: 14.5, Y: 66, Z: 0.5}, geom.Rot{})
		x := m.Nature.(*HappyGhast)
		follows, far := false, 0.0
		b.until("it follows until it is there", 8000, func() bool {
			did := follows
			follows, far = x.friend == p.ID && m.kind.goals[2].stay(b.skyThought(e)), math.Sqrt(between(e.Body.Pos, p.Body.Pos))
			return did && !follows && far < happySees/2 // it may also drift out of sight
		})
		if far > happyStops || far < 1.5 {
			t.Errorf("it comes to %.2f blocks", far)
		}
		b.setPlace(p.Entity, geom.Vec3{X: 300, Y: 64}, geom.Rot{})
		b.join("Ben", e.Body.Pos.X+40, 64, 0.5)
		calf, k := b.put("cow", e.Body.Pos.X, 64, 11.5)
		k.Still = true
		b.SetGrowth(calf, forever)
		b.pass(200)
		equal(t, "follows a calf", x.friend == calf.ID, false)
		b.SetGrowth(calf, 0)
		b.until("it follows a cow", 4000, func() bool {
			b.setPlace(calf, geom.Vec3{X: e.Body.Pos.X, Y: 64, Z: e.Body.Pos.Z + 11}, geom.Rot{})
			return x.friend == calf.ID
		})

		b.blocks.Fill(-60, 64, -60, 60, 90, 60, "water")
		b.setPlace(e, geom.Vec3{X: 0.5, Y: 70, Z: 0.5}, geom.Rot{})
		m.kind = &species{hooks: hooks{roams: flies, airs: happyAirs}}
		b.pass(500)
		equal(t, "a ghastling does not drown", m.Health, float32(20))
		b.SetGrowth(e, 0)
		b.pass(500)
		equal(t, "a grown one does", m.Health < 20, true)
	})
}

func (b *lab) skyThought(e *entity.Entity) *thought {
	r := b.rooms[0]
	return &thought{w: &worker{s: b.Entities, room: r}, e: e, b: &e.Body, m: e.Logic.(*Mob)}
}

func TestLoudOnesAreHeardFarAway(t *testing.T) {
	inEverySky(t, "happy_ghast", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 100, 0.5)
		b.SetMode(p, Creative)
		for name, reach := range map[string]float64{"cow": 16, "ghast": 80, "happy_ghast": 64} {
			for _, far := range []float64{reach - 2, reach + 2} {
				e, m := b.put(name, 0.5+far, 100, 0.5)
				m.Stays = true
				b.quiet()
				for range 1000 {
					b.pin(e, 0.5+far, 100, 0.5)
					b.pass(1)
				}
				equal(t, fmt.Sprintf("a %s calls %v blocks away", name, far), b.heard(key.MC("entity."+name+".ambient")) > 0, far < reach)
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func TestTemptingHappyGhasts(t *testing.T) {
	for _, c := range []struct {
		name    string
		harness bool
		growth  int32
		item    string
		want    bool
	}{
		{"snowball", false, 0, "snowball", true}, {"harness", false, 0, "red_harness", true}, {"nothing", false, 0, "dirt", false},
		{"snowball for one with a harness", true, 0, "snowball", true}, {"a second harness", true, 0, "red_harness", false},
		{"snowball for a ghastling", false, forever, "snowball", true}, {"harness for a ghastling", false, forever, "red_harness", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newPackLab(t, "26.4.1", &testSky{})
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			b.hold(p, c.item, 1)
			e, m := b.put("happy_ghast", 14.5, 66, 0.5)
			b.SetGrowth(e, c.growth)
			if c.harness {
				m.Gear[BodyArmor] = b.stack("blue_harness", 1)
			}
			b.pass(3)
			equal(t, "tempted", m.mind.goals&(1<<1) != 0, c.want)
			if !c.want {
				return
			}
			b.until("it comes", 400, func() bool { return between(e.Body.Pos, p.Body.Pos) < sq(happyPulls+1) })
			b.pass(200)
			closest := happyPulls - 4
			if c.growth < 0 {
				closest = happyLures - 1
			}
			equal(t, "keeps away", between(e.Body.Pos, p.Body.Pos) > closest*closest, true)
			equal(t, "off the ground", e.Body.Pos.Y > 64.5, true)
			b.hold(p, "dirt", 1)
			old, near := m.Nature.(*HappyGhast).Home, map[geom.BlockPos]bool{}
			for range 3 {
				near[blockAt(e.Body.Pos)] = true
				b.pass(1)
			}
			near[blockAt(e.Body.Pos)] = true
			home := m.Nature.(*HappyGhast).Home
			equal(t, "new home", [2]bool{home != old, near[home]}, [2]bool{true, true})
		})
	}
}

// TestGhastlingsStayAbovePlants: where they come down they are as high above plants as above the ground. Every other place stays where it is.
func TestGhastlingsStayAbovePlants(t *testing.T) {
	inEverySky(t, "happy_ghast", func(t *testing.T, b *lab, _ *testSky) {
		e := b.load(t, "happy_ghast", geom.Vec3{X: 0.5, Y: 67, Z: 0.5}, "Age", int32(-24000))
		for _, c := range []struct {
			plant string
			low   int32
		}{{"air", 64}, {"short_grass", 65}, {"wither_rose", 65}} {
			b.blocks.Fill(0, 64, 0, 0, 64, 0, c.plant)
			got := map[int32]int{}
			for range 1000 {
				got[b.shoreThought(e).happyPerch(geom.BlockPos{Y: 72}).Y]++
			}
			for y, want := range map[int32]int{c.low: 250, c.low + 1: 250, 72: 500} {
				if got[y] < want-60 || got[y] > want+60 {
					t.Errorf("%s: %d of 1000 at %d, want about %d", c.plant, got[y], y, want)
				}
			}
		}
	})
}

// TestGhastlingsFlee: twice as fast as usual, from what their tag names and from nothing else. Grown ones do not care.
func TestGhastlingsFlee(t *testing.T) {
	inEverySky(t, "happy_ghast", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", -11.5, 64, 0.5)
		b.hold(p, "snowball", 1)
		for _, c := range []struct {
			name, harm string
			growth     int32
			want       bool
		}{{"withering", "wither", forever, true}, {"a blow", "player_attack", forever, true}, {"a fall", "fall", forever, false}, {"withering of a grown one", "wither", 0, false}} {
			e, m := b.put("happy_ghast", 0.5, 70, 0.5)
			b.SetGrowth(e, c.growth)
			b.pass(3)
			b.Hurt(e, b.Damage(key.MC(c.harm)), 1)
			pace, flees := 0.0, 0
			for range 250 {
				b.pass(1)
				if m.mind.goals&(1<<4) != 0 {
					pace, flees = max(pace, m.mind.want.pace), flees+1
				}
			}
			equal(t, c.name, pace, map[bool]float64{true: 2}[c.want])
			equal(t, c.name+": for a while", flees >= brainFear, c.want)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestWaysOfGhastlings: they go up or down at once and not step by step, and then on one block above the ground or the plants on it, but not
// above water.
func TestWaysOfGhastlings(t *testing.T) {
	inEverySky(t, "happy_ghast", func(t *testing.T, b *lab, _ *testSky) {
		e := b.load(t, "happy_ghast", geom.Vec3{X: 0.5, Y: 69, Z: 0.5}, "Age", int32(-24000))
		b.pass(1)
		for _, c := range []struct {
			ground     string
			from, goal int32
			way        [4]int32 // after 1, 2, 3 and 8 steps
		}{
			{"air", 69, 64, [4]int32{69, 68, 67, 65}}, {"short_grass", 69, 65, [4]int32{69, 68, 67, 66}},
			{"short_grass", 65, 65, [4]int32{65, 66, 66, 66}}, {"water", 65, 65, [4]int32{65, 65, 65, 65}},
		} {
			b.blocks.Fill(-1, 64, -1, 12, 64, 1, c.ground)
			b.setPlace(e, geom.Vec3{X: 0.5, Y: float64(c.from), Z: 0.5}, geom.Rot{})
			x := b.shoreThought(e)
			equal(t, "finds a way", x.leave(middle(geom.BlockPos{X: 10, Y: c.goal}), 1), true)
			way := x.m.mind.way
			equal(t, fmt.Sprintf("%+v", c), [4]int32{way[0].Y, way[1].Y, way[2].Y, way[7].Y}, c.way)
		}
	})
}

func TestHappyGhastsKeepCalm(t *testing.T) {
	inEverySky(t, "happy_ghast", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 6.5, 64, 0.5)
		e, m, x := b.skyGhast(p, 0.5, 70, 0.5)
		pace := m.kind.rides.pace(b.Entities, e, m)
		equal(t, "pace", math.Abs(pace-happyRide) < 1e-6, true)
		b.AddEffect(e, Effect{ID: b.effect("speed"), Level: 4, Ticks: 1000}, ByOrder, nil)
		equal(t, "pace with speed", m.kind.rides.pace(b.Entities, e, m), pace)
		b.Hurt(e, b.skyBy(p), 2)
		b.pass(2)
		equal(t, "health", m.Health, float32(18))
		b.hold(p, "snowball", 1)
		b.setPlace(p.Entity, geom.Vec3{X: 3.5, Y: 70, Z: 0.5}, geom.Rot{})
		b.Interact(p, e, Touch{})
		equal(t, "no love, but a ride", [2]any{m.Love, p.Vehicle}, [2]any{int32(0), e.ID})
		b.Dismount(p.Entity)
		x.Still = 0
		m.pause = 0
		b.Hurt(e, b.skyBy(p), 100)
		_, points := b.things()
		if points < 1 || points > 3 {
			t.Errorf("%d experience", points)
		}
		if got := b.dropped(); len(got) != 1 || got["minecraft:blue_harness"] != 1 {
			t.Errorf("drops %v", got)
		}
	})
}

func TestNamesOfTheSky(t *testing.T) {
	const sounds, attributes key.Key = "minecraft:sound_event", "minecraft:attribute"
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		for _, x := range []struct {
			registry key.Key
			names    string
		}{
			{sounds, "block.amethyst_block.chime block.beehive.enter block.beehive.exit entity.bat.ambient entity.bat.hurt entity.bat.death"},
			{sounds, "entity.allay.item_given entity.allay.item_taken entity.allay.item_thrown entity.allay.ambient_with_item entity.allay.ambient_without_item entity.allay.hurt entity.allay.death"},
			{sounds, "entity.bee.pollinate entity.bee.sting entity.bee.hurt entity.bee.death entity.bee.loop entity.phantom.swoop entity.phantom.ambient entity.phantom.hurt entity.phantom.death"},
			{sounds, "entity.happy_ghast.ambient entity.happy_ghast.hurt entity.happy_ghast.death entity.happy_ghast.equip entity.happy_ghast.unequip entity.happy_ghast.harness_goggles_down entity.happy_ghast.harness_goggles_up"},
			{sounds, "entity.ghastling.ambient entity.ghastling.hurt entity.ghastling.death entity.parrot.fly entity.parrot.ambient entity.parrot.hurt entity.parrot.death entity.parrot.eat"},
			{attributes, "flying_speed tempt_range"}, {"minecraft:damage_type", "sting"}, {"minecraft:particle_type", "vibration"},
			{"minecraft:mob_effect", "wither poison"}, {blocks, "wither_rose open_eyeblossom torchflower sweet_berry_bush"},
		} {
			for _, name := range strings.Fields(x.names) {
				if b.data.ID(x.registry, key.MC(name)) == registry.None {
					t.Errorf("%s: no %s in %s", v, name, x.registry)
				}
			}
		}
		for _, x := range []struct {
			registry key.Key
			names    string
		}{
			{blocks, "bats_spawnable_on parrots_spawnable_on bee_attractive bee_growables occludes_vibration_signals leaves logs"},
			{itemTypes, "bee_food parrot_food parrot_poisonous_food happy_ghast_food happy_ghast_tempt_items harnesses duplicates_allays"},
			{entityTypes, "followable_friendly_mobs"},
		} {
			for _, name := range strings.Fields(x.names) {
				if len(b.data.Tags[x.registry][key.MC(name)]) == 0 {
					t.Errorf("%s: no tag %s in %s", v, name, x.registry)
				}
			}
		}
		for _, x := range [][3]string{
			{"bat", "Bat", "DATA_ID_FLAGS"}, {"bee", "Bee", "DATA_FLAGS_ID"}, {"bee", "Bee", "DATA_ANGER_END_TIME"}, {"phantom", "Phantom", "ID_SIZE"},
			{"allay", "Allay", "DATA_DANCING"}, {"allay", "Allay", "DATA_CAN_DUPLICATE"}, {"happy_ghast", "HappyGhast", "STAYS_STILL"},
			{"player", "LivingEntity", "DATA_STINGER_COUNT_ID"}, {"player", "Player", "DATA_SHOULDER_PARROT_LEFT"}, {"player", "Player", "DATA_SHOULDER_PARROT_RIGHT"},
		} {
			if b.Types.Of(b.Types.ID(key.MC(x[0])), x[1], x[2]) == entity.NoSlot {
				t.Errorf("%s: no %s.%s", v, x[1], x[2])
			}
		}
		for _, name := range []string{"SOUND_PHANTOM_BITE", "PARTICLES_BEE_GROWTH"} {
			if _, ok := b.data.LevelEvents[name]; !ok {
				t.Errorf("%s: no level event %s", v, name)
			}
		}
		if _, ok := b.data.EntityEvents["IN_LOVE_HEARTS"]; !ok {
			t.Errorf("%s: no hearts", v)
		}
	}
}

func TestAllOfTheSkyIsKept(t *testing.T) {
	for _, v := range versions {
		b := newPackLab(t, v, &testSky{})
		b.join("Anna", 0.5, 64, 0.5)
		for i, name := range []string{"allay", "bat", "bee", "happy_ghast", "parrot", "phantom"} {
			for _, baby := range []bool{false, true} {
				e, m := b.put(name, float64(8*i-20), 70, 8.5)
				if baby {
					b.SetGrowth(e, -childhood)
				}
				if x, ok := m.Nature.(*Allay); ok {
					x.Player, x.Block, x.Heeds = b.players[0].UUID, Spot{b.level.Dim.Key, geom.BlockPos{Y: 64}}, 100
				}
				file := nbt.Format(b.Save(e))
				for range 20 {
					equal(t, "file", nbt.Format(b.Save(e)), file)
				}
				b.skyTwice(e)
				b.pass(40)
				b.skyTwice(e)
			}
		}
	}
}

func TestSkiesOnAnyNumberOfWorkers(t *testing.T) {
	const ticks, each = 120, 12
	scene := func(t *testing.T, workers int) (hash string) {
		b, slots := newSkiesOn(t, "26.4.1", &testSky{})
		h := b.hives()
		h.music = true
		b.place(-20, 64, -20, -14, 64, -14, "poppy")
		b.place(-10, 66, -20, -10, 66, -14, "beehive")
		b.place(8, 64, 8, 8, 67, 8, "stone")
		b.place(4, 64, 4, 4, 64, 4, "jukebox[has_record=true]")
		pool := work.NewPool(workers)
		defer pool.Close()
		e := tick.New(tick.Options{
			Clock: noWait(), Pool: pool, Plugins: &fake.Plugins{}, Slots: slots,
			Online: func() int { return 0 }, Log: testLog{t},
		})
		e.AddLevel(b.level)
		b.Install(e, workers)
		var players []*Player
		for i := range 4 {
			p, _ := b.join(fmt.Sprint("Player", i), float64(i*9-15), 64, float64(i*7-12))
			b.hold(p, []string{"snowball", "cobblestone", "wheat_seeds", "poppy"}[i], 1)
			players = append(players, p)
		}
		r := rand.New(rand.NewPCG(5, 6))
		for i := range each {
			for _, name := range []string{"allay", "bat", "bee", "happy_ghast", "parrot", "phantom"} {
				o, m := b.put(name, r.Float64()*60-30, 66+r.Float64()*8, r.Float64()*60-30)
				if x, ok := m.Nature.(*Allay); ok {
					x.Player, m.Gear[MainHand] = players[i%4].UUID, b.stack("cobblestone", 1)
				}
				if name == "bee" && i%4 == 0 {
					b.Hurt(o, b.skyBy(players[0]), 1)
				}
				if name == "happy_ghast" && i%3 == 0 {
					b.SetGrowth(o, -childhood)
				}
			}
			b.DropItem(b.level, geom.Vec3{X: r.Float64()*40 - 20, Y: 64, Z: r.Float64()*40 - 20}, geom.Vec3{}, b.stack("cobblestone", 3), 0)
		}
		done := 0
		e.AddEnd(system{"count", func(*tick.Tick) {
			h.open(false, nil)
			if done++; done == ticks {
				hash = b.hash()
				e.Stop("done")
			}
		}})
		if err := e.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		if n := b.level.Ents.(*entity.Index).Len(); n < 5*each {
			t.Errorf("only %d entities are left", n)
		}
		return hash
	}
	counts := []int{1, 2, 8}
	got := make([]string, len(counts))
	t.Run("group", func(t *testing.T) {
		for i, n := range counts {
			t.Run(fmt.Sprint(n), func(t *testing.T) {
				t.Parallel()
				got[i] = scene(t, n)
			})
		}
	})
	for i, n := range counts {
		equal(t, fmt.Sprint(n, " workers"), got[i], got[0])
	}
}

// Distances at which leads of the official server still hold and have broken. They count from the middle of a body.
func TestLeadsOfHappyGhasts(t *testing.T) {
	inEverySky(t, "happy_ghast", func(t *testing.T, b *lab, _ *testSky) {
		b.join("Anna", 0.5, 64, 9.5)
		for _, c := range []struct {
			led, holder   string
			child         bool // the happy ghast is a ghastling
			holds, breaks float64
		}{
			{led: "pig", holder: "cow", holds: 11.9, breaks: 12.1}, {led: "happy_ghast", holder: "pig", holds: 15.9, breaks: 16.1},
			{led: "happy_ghast", holder: "pig", child: true, holds: 15.9, breaks: 16.1}, {led: "pig", holder: "happy_ghast", holds: 10.1, breaks: 11.9},
			{led: "pig", holder: "happy_ghast", child: true, holds: 11.9, breaks: 12.1},
		} {
			for _, far := range []float64{c.holds, c.breaks} {
				e, m := b.put(c.led, 0.5+far, 80, 0.5)
				o, k := b.put(c.holder, 0.5, 80, 0.5)
				for x, m := range map[*entity.Entity]*Mob{e: m, o: k} {
					if m.Stays = true; happyOf(x) != nil && c.child {
						b.SetGrowth(x, -childhood)
					}
				}
				equal(t, "tied", b.Lead(e, o), true)
				b.tug(b.rooms[0], b.rooms[0].leads[e.ID])
				equal(t, fmt.Sprintf("%+v holds at %v", c, far), b.HolderOf(e) == o, far == c.holds)
				b.exit(e, entity.Discarded)
				b.exit(o, entity.Discarded)
			}
		}
	})
}

func TestGhastlingsHoldNoLeads(t *testing.T) {
	inEverySky(t, "happy_ghast", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		pig, _ := b.put("pig", 2.5, 64, 0.5)
		e, _ := b.put("happy_ghast", 0.5, 64, 4.5)
		b.Lead(pig, p.Entity)
		b.SetGrowth(e, -childhood)
		b.Interact(p, e, Touch{Sneaks: true})
		equal(t, "a ghastling holds it", b.HolderOf(pig) == e, false)
		b.SetGrowth(e, 0)
		b.Interact(p, e, Touch{Sneaks: true})
		equal(t, "a grown one holds it", b.HolderOf(pig) == e, true)
	})
}

func TestLedHappyGhastsSettle(t *testing.T) {
	inEverySky(t, "happy_ghast", func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, _, x := b.skyGhast(nil, 6.5, 66, 0.5)
		home := x.Home
		equal(t, "tied", b.Lead(e, p.Entity), true)
		b.pass(2)
		b.setPlace(p.Entity, geom.Vec3{X: -9.5, Y: 64, Z: 0.5}, geom.Rot{})
		b.setPlace(e, geom.Vec3{X: 0.5, Y: 66, Z: 0.5}, geom.Rot{})
		b.until("it follows", 200, func() bool { return e.Body.Pos.X < -3 })
		equal(t, "home on a lead", x.Home, home)
		b.Lead(e, nil)
		b.pass(1)
		if far := between(middle(x.Home), e.Body.Pos); far > 4 {
			t.Errorf("%v blocks from its new home", math.Sqrt(far))
		}
	})
}

// TestShutInBees has a bee whose hive has a block in front of it. It tries to get out in every tick, so that must not cost anything.
func TestShutInBees(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	e, _ := b.put("bee", 0.5, 65, 0.5)
	bee := b.Save(e)
	b.Vanish(e)
	left := false
	if n := testing.AllocsPerRun(20, func() { left = left || b.LeaveHive(b.level, geom.BlockPos{Y: 63}, bee, nil) }); left || n > 0 {
		t.Errorf("a bee gets into a block: %v, %v allocations", left, n)
	}
	equal(t, "leaves", b.LeaveHive(b.level, geom.BlockPos{Y: 64}, bee, nil), true)
}

// Bees, allays, parrots and ghastlings get up to speed little by little, and never fly level.
func TestHowWingsGetUpToSpeed(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 10.5)
	e, m := b.put("bee", 0.5, 70.25, 0.5)
	to := geom.Vec3{X: 5.5, Y: 69, Z: 0.5}
	heads := goal{uses: walks, each: true, begin: func(*thought) bool { return true }, stay: func(*thought) bool { return true }, run: func(t *thought) {
		t.m.mind.want = steering{to: to, pace: 1.4, on: true}
	}}
	m.kind = &species{goals: []goal{heads}, costs: path.Airy, hooks: hooks{roams: flies, wings: m.kind.wings}}
	for i, want := range []float64{0.0141, 0.0270, 0.0387, 0.0494, 0.0591} {
		was := e.Body.Pos
		b.pass(1)
		if d := minus(e.Body.Pos, was); math.Abs(d.X-want) > 0.0002 || math.Abs(d.Y+want) > 0.0002 {
			t.Errorf("tick %d: moves by %.4f %.4f, want %.4f", i+1, d.X, d.Y, want)
		}
	}
	for range 100 {
		if b.pass(1); e.Body.Vel.Y == 0 {
			t.Fatal("flies level")
		}
	}
}

func TestBeesInWater(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 0.5)
	b.blocks.Fill(3, 60, -4, 11, 90, 4, "water")
	e, m := b.put("bee", 7.5, 65, 0.5)
	var hurt []int
	health := m.Health
	for i := range 41 {
		if b.pass(1); m.Health < health {
			hurt, health = append(hurt, i+1), m.Health
		}
	}
	equal(t, "ticks in which it is hurt", fmt.Sprint(hurt), "[21 31 41]")
	equal(t, "gets up", e.Body.Pos.Y > 65, true)
}

func TestHowAllaysThrow(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m, _ := b.skyHelper(p, "cobblestone")
	b.setPlace(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
	b.audience.near = nil
	aim := b.allayAims(e, geom.Vec3{X: 2.5, Y: 64, Z: 2.5})
	if want := (geom.Vec3{X: 0.2 * 2 / 3, Y: 0.3 / 3, Z: 0.2 * 2 / 3}); between(aim, want) > 1e-12 {
		t.Errorf("speed %v, want %v", aim, want)
	}
	for range 1000 {
		b.Bag(e).Put(0, b.stack("cobblestone", 1))
		allayGives(b.Entities, e, m, &deed{at: geom.Vec3{X: 2.5, Y: 64, Z: 2.5}})
	}
	heard := b.soundsOf("entity.allay.item_thrown")
	for _, a := range heard {
		equal(t, "comes from", a.Entity, int32(e.ID))
	}
	if n := len(heard); n < 60 || n > 145 {
		t.Errorf("%d of 1000 throws are heard", n)
	}
}

// Whoever clicks hears it already, and an allay swings its arm when it gives something back.
func TestAllaysTellTheOthers(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, _ := b.put("allay", 1.5, 64, 0.5)
	b.hold(p, "cobblestone", 1)
	for i, name := range []string{"given", "taken"} {
		b.audience.near, b.audience.except = nil, nil
		equal(t, name, b.Interact(p, e, Touch{}), true)
		equal(t, "sounds", len(b.soundsOf("entity.allay.item_"+name)), 1)
		equal(t, "not told to the one who clicks", b.audience.except == p.Entity, true)
		swung, _ := last[*out.Animation](b.audience.watchers)
		equal(t, name+": swings", swung != nil && swung.ID == int32(e.ID), i == 1)
	}
}

func TestWhoHasSilentFeet(t *testing.T) {
	for name, want := range map[string]bool{"bee": false, "allay": false, "bat": false, "parrot": true} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.join("Anna", 0.5, 64, 0.5)
		e, _ := b.put(name, 5.5, 64, 0.5)
		for range 40 {
			b.SetVelocity(e, geom.Vec3{X: 0.4, Y: -0.4})
			b.pass(1)
		}
		equal(t, name+" is heard", len(b.soundsOf("block.stone.step"))+len(b.soundsOf("block.grass.step"))+len(b.soundsOf("entity.parrot.step")) > 0, want)
	}
}

// A ghastling goes somewhere at once, and an allay two of three times. Both give a place up that they do not reach, a parrot does not.
func TestWhenWingsSetOff(t *testing.T) {
	early := map[string]int{}
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 0.5)
	for _, name := range []string{"allay", "happy_ghast", "parrot"} {
		for range 90 {
			e, m := b.put(name, 5.5, 70, 0.5)
			if name != "allay" {
				b.SetGrowth(e, -childhood)
			}
			b.pass(4)
			early[name] += int(switched(len(m.mind.way) > 0))
			b.exit(e, entity.Discarded)
		}
	}
	if early["happy_ghast"] != 90 || early["allay"] < 42 || early["allay"] > 78 || early["parrot"] > 20 {
		t.Errorf("on their way at once: %v of 90", early)
	}

	for name, gives := range map[string]bool{"allay": true, "parrot": false} {
		b := newPackLab(t, "26.4.1", &testSky{})
		b.join("Anna", 0.5, 64, 0.5)
		_, m := b.put(name, 5.5, 70, 0.5)
		m.SetBase(b.known.airspeed, 0)
		m.SetBase(b.known.speed, 0)
		b.until("it is on its way", 2000, func() bool { return len(m.mind.way) > 0 && m.mind.at < len(m.mind.way) })
		n := 0
		for ; n < 400 && m.mind.at < len(m.mind.way); n++ {
			b.pass(1)
		}
		if n < 400 != gives || gives && (n < wingTires-2 || n > wingTires+wingVaries+2) {
			t.Errorf("%s gives up after %d ticks", name, n)
		}
	}
}

func TestPhantomsBiteWithoutArms(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("phantom", 0.5, 65, 0.5)
	phantomBites(b.Entities, e, m, &deed{other: p.ID})
	equal(t, "bites", p.Health < 20, true)
	equal(t, "swings", count[*out.Animation](b.audience.watchers), 0)
}

// A parrot goes on to somewhere in front of it.
func TestParrotsGoOnAhead(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("parrot", 5.5, 64, 0.5)
	ways, ahead := 0, 0
	for range 200 {
		m.mind.way, m.mind.at = nil, 0
		b.setPlace(e, geom.Vec3{X: 5.5, Y: 64, Z: 0.5}, geom.Rot{Yaw: -90})
		for n := 0; n < 40 && len(m.mind.way) == 0; n++ {
			b.pass(1)
		}
		if n := len(m.mind.way); n > 0 {
			ways++
			ahead += int(switched(m.mind.way[n-1].X >= 5))
		}
	}
	if ways < 20 || ahead < ways {
		t.Errorf("%d of %d places lie ahead", ahead, ways)
	}
}

// Clients are not told what they know, and those who ask for single values get them.
func TestWhatIsUsualInTheSky(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 0.5, 64, 0.5)
	for name, x := range map[string]struct {
		class, field string
		saved        []string
	}{
		"allay":   {"Allay", "DATA_CAN_DUPLICATE", []string{"DuplicationCooldown"}},
		"bat":     {"Bat", "DATA_ID_FLAGS", []string{"BatFlags"}},
		"bee":     {"Bee", "DATA_FLAGS_ID", []string{"HasNectar", "HasStung", "TicksSincePollination", "CannotEnterHiveTicks", "CropsGrownSincePollination"}},
		"phantom": {"Phantom", "ID_SIZE", nil},
	} {
		e, _ := b.put(name, 5.5, 70, 0.5)
		if name != "bat" {
			equal(t, name+": told", e.Meta[b.Types.Of(e.Type, x.class, x.field)], nil)
		}
		c := b.Describe(e)
		for _, field := range x.saved {
			if _, ok := c.Get(field); !ok {
				t.Errorf("%s: no %s", name, field)
			}
		}
	}
}

// tunnel is one block high up to where a player stands.
func (b *lab) tunnel() *Player {
	b.blocks.Fill(-12, 60, -12, 12, 63, 12, "stone")
	b.blocks.Fill(-9, 64, -3, 9, 68, 3, "stone")
	b.blocks.Fill(-8, 64, -1, 8, 64, 1, "air")
	b.blocks.Fill(3, 64, -1, 8, 66, 1, "air")
	p, _ := b.join("Anna", 4.5, 64, 0.5)
	return p
}

// TestBeesFlyOverLowRails has what the official servers show: a bee glides into the block of the rails and flies on at once.
func TestBeesFlyOverLowRails(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p := b.tunnel()
		b.blocks.Fill(0, 64, -1, 0, 64, 1, "rail")
		b.hold(p, "dandelion", 1)
		for range 20 {
			e, _ := b.put("bee", -3.5, 64, 0.5)
			if n := b.until("it is over the rails", 60, func() bool { return e.Body.Pos.X > 1.5 }); n > 32 {
				t.Errorf("it is over the rails after %d ticks", n)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestFliersHoverOverSnow has a parrot that follows its owner over powder snow. It is slowed down only in ticks that it begins inside of the snow.
func TestFliersHoverOverSnow(t *testing.T) {
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		p := b.tunnel()
		b.blocks.Fill(-1, 62, -1, 1, 63, 1, "powder_snow")
		e, m := b.put("parrot", -3.5, 64, 0.5)
		m.Nature.(pet).pet().Owner = p.UUID
		b.until("it is over the snow", 80, func() bool { return e.Body.Pos.X > -0.5 })
		from, low := e.Body.Pos.X, 64.0
		for range 90 {
			b.pass(1)
			low = min(low, e.Body.Pos.Y)
		}
		if far := e.Body.Pos.X - from; far < 0.9 || far > 1.1 || low < 63.9 {
			t.Errorf("it gets %.2f blocks far in 90 ticks and sinks to %.2f", far, low)
		}
	})
}
