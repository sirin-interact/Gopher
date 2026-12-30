package entities

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// rowsOf is the matrix that a rotation stands for.
func rowsOf(q [4]float32) matrix {
	x, y, z, w := float64(q[0]), float64(q[1]), float64(q[2]), float64(q[3])
	return matrix{
		{1 - 2*(y*y+z*z), 2 * (x*y - z*w), 2 * (x*z + y*w)}, {2 * (x*y + z*w), 1 - 2*(x*x+z*z), 2 * (y*z - x*w)}, {2 * (x*z - y*w), 2 * (y*z + x*w), 1 - 2*(x*x+y*y)},
	}
}

func TestPosesOfMatrices(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	list := [][]float64{
		{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}, {2, 0, 0, 5, 0, 3, 0, 6, 0, 0, 4, 7, 0, 0, 0, 2}, {0, 0, 1, 0, 0, 1, 0, 0, -1, 0, 0, 0, 0, 0, 0, 1},
		{-1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}, {1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1}, make([]float64, 16), {1, 1, 0, 0, 1, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1},
	}
	for range 2000 {
		m := make([]float64, 16)
		for i := range m {
			m[i] = r.Float64()*4 - 2
		}
		m[15] = 1
		list = append(list, m)
	}
	for _, m := range list {
		p, ok := posed(m)
		if !ok {
			t.Fatalf("%v cannot be taken apart: %+v", m, p)
		}
		left, right := rowsOf(p.left), rowsOf(p.right)
		stretch := matrix{{float64(p.scale[0])}, {1: float64(p.scale[1])}, {2: float64(p.scale[2])}}
		got := left.times(&stretch)
		got = got.times(&right)
		unit := m[15]
		if unit == 0 {
			unit = 1
		}
		for i := range 3 {
			for j := range 3 {
				if math.Abs(got[i][j]-m[4*i+j]/unit) > 1e-4 {
					t.Fatalf("%v became %v with %+v", m, got, p)
				}
			}
			if math.Abs(float64(p.move[i])-m[4*i+3]/unit) > 1e-4 {
				t.Fatalf("%v is moved by %v", m, p.move)
			}
		}
	}
}

func TestSavedDisplays(t *testing.T) {
	for _, version := range versions {
		b := newPackLab(t, version, &testSky{})
		for kind, saved := range map[key.Key]string{
			"minecraft:text_display":  `{text:{text:"a",color:"red"},billboard:"center",line_width:50,background:-1,text_opacity:9b,shadow:1b,see_through:0b,default_background:1b,alignment:"left",brightness:{block:3,sky:15},view_range:2f}`,
			"minecraft:item_display":  `{item:{id:"minecraft:stone",count:1},item_display:"head",transformation:{translation:[1f,2f,3f],scale:[2f,2f,2f],left_rotation:[0f,1f,0f,0f],right_rotation:[0f,0f,0f,1f]},interpolation_duration:5,teleport_duration:3}`,
			"minecraft:block_display": `{shadow_radius:1f,shadow_strength:2f,width:3f,height:4f,glow_color_override:255}`,
			"minecraft:interaction":   `{width:3f,height:2f,response:1b}`,
		} {
			x, err := nbt.Parse(saved)
			if err != nil {
				t.Fatal(err)
			}
			want := x.(*nbt.Compound)
			e, err := b.Load(want.Clone().Put("id", string(kind)).Put("Pos", doubles(geom.Vec3{X: 1.5, Y: 70, Z: 1.5})))
			if err != nil {
				t.Fatal(err)
			}
			e.Extra = nbt.NewCompound() // everything has to be in what clients see
			c := b.Save(e)
			for name, v := range want.All() {
				if got, _ := c.Get(name); !nbt.Equal(got, v) {
					t.Errorf("%s, %s: %s became %s, not %s", version, kind, name, nbt.Format(got), nbt.Format(v))
				}
			}
		}
	}
}

// Entities round fractions down, and too large ones become the closest number.
func TestNumbersOfDisplays(t *testing.T) {
	b := newPackLab(t, versions[0], &testSky{})
	base := dyed("tropical_fish/base_color", "Variant", 16, false)
	for in, want := range map[any]int32{3e9: math.MaxInt32, 1e30: math.MaxInt32, float32(3e9): math.MaxInt32, -1.5: -2, -0.5: -1, int64(3e9): -1294967296} {
		e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:text_display").Put("Pos", doubles(geom.Vec3{Y: 70})).Put("glow_color_override", in).Put("text_opacity", in))
		if err != nil {
			t.Fatal(err)
		}
		c := b.Save(e)
		if got, _ := c.Get("glow_color_override"); got != want {
			t.Errorf("%v is the color %v, want %d", in, got, want)
		}
		if got, _ := c.Get("text_opacity"); got != int8(want) {
			t.Errorf("%v is the opacity %v, want %d", in, got, int8(want))
		}
		if got := base.put(b.Entities, "no color", in); got != want {
			t.Errorf("%v is the variant %v, want %d", in, got, want)
		}
	}
}

// What the official servers made of numbers that do not fit into a byte.
func TestBytesOfDisplays(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			for in, want := range map[any][2]int8{300.7: {44, 127}, -300.7: {-45, -128}, 3e9: {-1, 127}, -1.5: {-2, -2}, int32(300): {44, 44}} {
				e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:text_display").Put("Pos", doubles(geom.Vec3{Y: 70})).Put("text_opacity", in))
				if err != nil {
					t.Fatal(err)
				}
				which := 0
				if version == "26.4.1" {
					which = 1
				}
				if got, _ := b.Save(e).Get("text_opacity"); got != want[which] {
					t.Errorf("%v is the opacity %v, want %d", in, got, want[which])
				}
			}
		})
	}
}

func TestBrokenDisplays(t *testing.T) {
	for _, v := range []any{nil, "x", nbt.NewCompound(), nbt.NewList(nbt.Float, float32(1)), nbt.NewCompound().Put("translation", nbt.NewList(nbt.String, "a", "b", "c"))} {
		if p, ok := readPose(v); ok {
			t.Errorf("%v became %+v", v, p)
		}
	}
	around := nbt.NewCompound().Put("q", nbt.NewCompound().Put("angle", float32(math.Pi)).Put("axis", nbt.NewList(nbt.Float, float32(0), float32(1), float32(0))))
	if q, ok := turn(around, "q"); !ok || math.Abs(float64(q[1])-1) > 1e-6 {
		t.Errorf("half a turn is %v", q)
	}
}
