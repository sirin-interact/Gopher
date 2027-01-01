package chart

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestTiles(t *testing.T) {
	for _, c := range []struct {
		x, z  float64
		scale uint8
		wantX int32
		wantZ int32
	}{{0, 0, 0, 0, 0}, {63.9, -64, 0, 0, 0}, {64, -64.1, 0, 128, -128}, {0, 0, 1, 64, 64}, {0, 0, 4, 960, 960}, {-65, 2000, 3, -576, 2496}} {
		if m := New(1, "minecraft:overworld", c.x, c.z, c.scale); m.X != c.wantX || m.Z != c.wantZ {
			t.Errorf("%v,%v with scale %d lies on the map around %d,%d, want %d,%d", c.x, c.z, c.scale, m.X, m.Z, c.wantX, c.wantZ)
		}
	}
	m := New(1, "minecraft:overworld", 300, 300, 0)
	m.Unlimited = true
	if z := m.Zoomed(2); z.ID != 2 || z.Scale != 1 || z.X != 320 || !z.Tracking || !z.Unlimited || z.Locked {
		t.Errorf("a larger map is %d %d %d", z.ID, z.Scale, z.X)
	}
}

func TestAreasCoverAllChanges(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 500 {
		var c Changes
		var changed [Side][Side]bool
		for range 1 + r.IntN(60) {
			x, y := r.IntN(Side), r.IntN(Side)
			if r.IntN(3) == 0 {
				a := Area{X: uint8(x), Y: uint8(y), W: uint8(1 + r.IntN(Side-x)), H: uint8(1 + r.IntN(Side-y))}
				c.AddArea(a)
				for dx := range int(a.W) {
					for dy := range int(a.H) {
						changed[x+dx][y+dy] = true
					}
				}
				continue
			}
			c.Add(x, y)
			changed[x][y] = true
		}
		for _, a := range c.Areas(nil) {
			for x := int(a.X); x < int(a.X)+int(a.W); x++ {
				for y := int(a.Y); y < int(a.Y)+int(a.H); y++ {
					changed[x][y] = false
				}
			}
		}
		for x := range changed {
			if slices.Contains(changed[x][:], true) {
				t.Fatalf("a change in column %d is not covered", x)
			}
		}
		if c.Clear(); c.Any() || len(c.Areas(nil)) > 0 {
			t.Fatal("changes stay after they were cleared")
		}
	}
	// Columns far from each other do not drag everything between them along.
	var c Changes
	for x := 3; x < Side; x += 16 {
		c.AddArea(Area{X: uint8(x), W: 1, H: Side})
	}
	sent := 0
	for _, a := range c.Areas(nil) {
		sent += int(a.W) * int(a.H)
	}
	if sent != 8*Side {
		t.Errorf("%d pixels for 8 columns", sent)
	}
}

func saved() *nbt.Compound {
	colors := make([]byte, Side*Side)
	colors[Side+2] = 201
	banner := nbt.NewCompound().Put("pos", []int32{10, 70, -20}).Put("color", "red").Put("name", nbt.NewCompound().Put("text", "Home"))
	return nbt.NewCompound().Put("zCenter", int32(-64)).Put("dimension", "minecraft:overworld").Put("xCenter", int32(64)).Put("scale", int8(1)).Put("UUIDMost", int64(5)).
		Put("colors", colors).PutBool("unlimitedTracking", true).PutBool("locked", true).
		Put("banners", nbt.NewList(nbt.CompoundKind, banner)).Put("frames", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("pos", []int32{1, 2, 3}).Put("rotation", int32(90)).Put("entity_id", int32(7))))
}

func TestFilesKeepEverything(t *testing.T) {
	m, err := Read(3, saved())
	if err != nil {
		t.Fatal(err)
	}
	if m.ID != 3 || m.X != 64 || m.Z != -64 || m.Scale != 1 || !m.Tracking || !m.Unlimited || !m.Locked || m.Pixels[Side+2] != 201 || len(m.Banners) != 1 || len(m.Frames) != 1 {
		t.Fatalf("read %+v", m.Banners)
	}
	want := saved().PutBool("trackingPosition", true)
	got := m.Save()
	for name, v := range want.All() {
		if x, _ := got.Get(name); !nbt.Equal(x, v) {
			t.Errorf("%s is %v, want %v", name, x, v)
		}
	}
	if got.Len() != want.Len() {
		t.Errorf("%d entries, want %d", got.Len(), want.Len())
	}
	m.Paint(0, 0, 9)
	if v, _ := got.Get("colors"); v.([]byte)[0] != 0 {
		t.Error("the saved form changes with the map")
	}
	for _, broken := range []*nbt.Compound{nil, nbt.NewCompound(), saved().Put("colors", []byte{1}), saved().Put("dimension", int8(0))} {
		if _, err := Read(1, broken); err == nil {
			t.Errorf("a broken map was read: %d entries", broken.Len())
		}
	}
}

func signs() *Signs {
	r := &registry.Registry{ByKey: map[key.Key]registry.ID{}}
	for i, name := range []key.Key{"player", "frame", "player_off_map", "player_off_limits", "banner_red", "red_x"} {
		r.Keys = append(r.Keys, "minecraft:"+name)
		r.ByKey["minecraft:"+name] = registry.ID(i)
	}
	return NewSigns(&registry.Data{Reg: map[key.Key]*registry.Registry{markTypes: r}})
}

func TestMarks(t *testing.T) {
	s, m := signs(), New(1, "minecraft:overworld", 0, 0, 0)
	for _, c := range []struct {
		x, z float64
		yaw  float32
		want Mark
		ok   bool
	}{
		{0.5, -10, 0, Mark{Type: 0, X: 1, Y: -19}, true},
		{10, 10, 90, Mark{Type: 0, X: 20, Y: 20, Turn: 4}, true},
		{10, 10, -90, Mark{Type: 0, X: 20, Y: 20, Turn: 12}, true},
		{10, 10, 355, Mark{Type: 0, X: 20, Y: 20, Turn: 0}, true},
		{100, -100, 0, Mark{Type: 2, X: 127, Y: -128}, true},
		{319, 0, 0, Mark{Type: 2, X: 127}, true},
		{320, 0, 0, Mark{}, false},
	} {
		if got, ok := m.Walker(s, geom.Vec3{X: c.x, Z: c.z}, c.yaw, 0); got != c.want || ok != c.ok {
			t.Errorf("somebody at %v,%v is %+v %v, want %+v", c.x, c.z, got, ok, c.want)
		}
	}
	m.Unlimited = true
	if got, ok := m.Walker(s, geom.Vec3{X: 5000}, 0, 0); !ok || got.Type != 3 {
		t.Errorf("somebody far away is %+v", got)
	}
	if got, ok := m.Place(5, 5000, 0, 180, nil); !ok || got.X != 127 || got.Turn != 8 {
		t.Errorf("a treasure far away is %+v %v", got, ok)
	}

	banner := Banner{At: geom.BlockPos{X: 10, Y: 64, Z: 10}, Color: "red", Name: "Home"}
	if !m.SetBanner(banner, 0) || len(m.Fixed(s, nil, 0)) != 1 {
		t.Error("the banner is not on the map")
	}
	if m.SetFrame(Frame{At: geom.BlockPos{X: -5}, Turn: 180, Entity: 1}); len(m.Fixed(s, nil, 0)) != 2 {
		t.Error("the frame is not on the map")
	}
	edition := m.Edition
	if m.SetFrame(Frame{At: geom.BlockPos{X: -5}, Turn: 180, Entity: 2}) || m.Edition != edition || m.Frames[0].Entity != 2 {
		t.Error("the same frame with another number changes the map")
	}
	if !m.SetBanner(banner, 0) || !m.DropFrame(geom.BlockPos{X: -5}) || len(m.Fixed(s, nil, 0)) != 0 {
		t.Error("the marks stay")
	}
	if m.SetBanner(Banner{At: geom.BlockPos{X: 1000}}, 0) {
		t.Error("a banner beside the map is on it")
	}
	for i := range mostSet + 5 {
		m.SetFrame(Frame{At: geom.BlockPos{Y: int32(i)}})
	}
	if len(m.Frames) != mostSet || m.SetBanner(banner, 0) {
		t.Errorf("%d frames on a map", len(m.Frames))
	}
}

// TestPointersInTheNether has pointers that turn without an end, all of them alike, while banners keep what they got when they were marked.
func TestPointersInTheNether(t *testing.T) {
	s, m := signs(), New(1, "minecraft:the_nether", 0, 0, 0)
	m.SetFrame(Frame{At: geom.BlockPos{X: -5}, Turn: 180, Entity: 1})
	const marked = 70
	m.SetBanner(Banner{At: geom.BlockPos{X: 10}, Color: "red"}, marked)
	then, _ := m.Walker(s, geom.Vec3{}, 0, marked)
	seen, last := map[uint8]bool{}, uint8(0)
	for now := range uint64(1000) {
		one, _ := m.Walker(s, geom.Vec3{X: 3}, 0, now)
		other, _ := m.Walker(s, geom.Vec3{X: 9}, 90, now)
		fixed := m.Fixed(s, nil, now)
		if one.Turn != other.Turn || one.Turn != fixed[1].Turn || fixed[0].Turn != then.Turn || one.Turn > 15 {
			t.Fatalf("directions %d and %d, a frame %d, a banner %d in tick %d", one.Turn, other.Turn, fixed[1].Turn, fixed[0].Turn, now)
		}
		if now%10 != 0 && one.Turn != last {
			t.Fatalf("another direction in tick %d", now)
		}
		seen[one.Turn], last = true, one.Turn
	}
	if len(seen) < 12 {
		t.Errorf("only %d directions", len(seen))
	}
	if then.Turn == 8 {
		t.Fatal("the pointers were upright, too")
	}
	again, err := Read(1, m.Save())
	if err != nil {
		t.Fatal(err)
	}
	if got, was := again.Fixed(s, nil, marked)[0], m.Fixed(s, nil, marked)[0]; got.Turn != 8 || got.X != was.X-1 || got.Y != was.Y-1 {
		t.Errorf("after a restart the banner is %+v, before %+v", got, was)
	}
}
