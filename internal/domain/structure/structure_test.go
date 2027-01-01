package structure

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func at(x, y, z int32) geom.BlockPos { return geom.BlockPos{X: x, Y: y, Z: z} }

func TestPoses(t *testing.T) {
	for _, c := range []struct {
		pose  Pose
		block geom.BlockPos
		point geom.Vec3
		yaw   float32
		north geom.Face
	}{
		{Pose{}, at(1, 2, 3), geom.Vec3{X: 1.25, Y: 2, Z: 3.5}, 30, geom.North},
		{Pose{Turn: Clockwise}, at(-3, 2, 1), geom.Vec3{X: -2.5, Y: 2, Z: 1.25}, 120, geom.East},
		{Pose{Turn: Half}, at(-1, 2, -3), geom.Vec3{X: -0.25, Y: 2, Z: -2.5}, 210, geom.South},
		{Pose{Turn: Counterclockwise}, at(3, 2, -1), geom.Vec3{X: 3.5, Y: 2, Z: -0.25}, 300, geom.West},
		{Pose{Mirror: LeftRight}, at(1, 2, -3), geom.Vec3{X: 1.25, Y: 2, Z: -2.5}, 150, geom.South},
		{Pose{Mirror: FrontBack}, at(-1, 2, 3), geom.Vec3{X: -0.25, Y: 2, Z: 3.5}, -30, geom.North},
		{Pose{Mirror: FrontBack, Turn: Clockwise}, at(-3, 2, -1), geom.Vec3{X: -2.5, Y: 2, Z: -0.25}, 60, geom.East},
	} {
		if got := c.pose.Block(at(1, 2, 3)); got != c.block {
			t.Errorf("%v: block at %v, want %v", c.pose, got, c.block)
		}
		if got := c.pose.Point(geom.Vec3{X: 1.25, Y: 2, Z: 3.5}); got != c.point {
			t.Errorf("%v: entity at %v, want %v", c.pose, got, c.point)
		}
		if got := c.pose.Look(geom.Rot{Yaw: 30}).Yaw; got != c.yaw {
			t.Errorf("%v: looks to %v, want %v", c.pose, got, c.yaw)
		}
		if got := c.pose.Face(geom.North); got != c.north {
			t.Errorf("%v: north becomes %v, want %v", c.pose, got, c.north)
		}
	}
	low, high := Pose{Turn: Clockwise}.Box(at(3, 4, 5))
	if low != at(-4, 0, 0) || high != at(0, 3, 2) {
		t.Errorf("the box is %v to %v", low, high)
	}
}

func world(version int32) *registry.Data {
	return &registry.Data{
		Version: registry.Version{Data: version},
		Reg:     map[key.Key]*registry.Registry{"minecraft:block": {Keys: []key.Key{"minecraft:air", "minecraft:log"}, ByKey: map[key.Key]registry.ID{"minecraft:air": 0, "minecraft:log": 1}}},
		Blocks: []registry.Block{{Key: "minecraft:air"}, {Key: "minecraft:log", First: 1, Default: 2,
			Props: []registry.Property{{Name: "axis", Values: []string{"x", "y", "z"}, Stride: 1}}}},
		States: []registry.StateInfo{{}, {Block: 1}, {Block: 1}, {Block: 1}},
	}
}

func TestFiles(t *testing.T) {
	want := &Structure{
		Size: at(1, 2, 1), Palettes: [][]registry.State{{2, 3, 0}, {1, 1, 2}},
		Cells:  []Cell{{At: at(0, 0, 0), Kind: 1, Data: nbt.NewCompound().Put("a", int32(1))}, {At: at(0, 1, 0), Kind: 0}},
		Bodies: []Body{{At: geom.Vec3{X: 0.5, Y: 1, Z: 0.5}, Data: nbt.NewCompound().Put("id", "minecraft:pig")}},
	}
	for _, version := range []int32{4671, 5141} {
		d := world(version)
		file, err := Pack(Write(d, want, "Alice"))
		if err != nil {
			t.Fatal(err)
		}
		c, err := Unpack(file)
		if err != nil || Version(c) != version {
			t.Fatalf("version %d, %v", Version(c), err)
		}
		if got, err := Read(d, c); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%d: %+v, %v", version, got, err)
		}
		if got, err := Load(d, file); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("loaded at once, %d: %+v, %v", version, got, err)
		}
	}
}

func TestDamagedFiles(t *testing.T) {
	d := world(5141)
	cell := func(kind int32) *nbt.List {
		return nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("pos", nbt.NewList(nbt.Int, int32(0), int32(0), int32(0))).Put("state", kind))
	}
	size := nbt.NewList(nbt.Int, int32(1), int32(1), int32(1))
	palette := nbt.NewList(nbt.String, "minecraft:log")
	for name, c := range map[string]*nbt.Compound{
		"it has no valid size": nbt.NewCompound(),
		"but no palette":       nbt.NewCompound().Put("size", size).Put("blocks", cell(0)),
		"block 0 is damaged":   nbt.NewCompound().Put("size", size).Put("palette", palette).Put("blocks", cell(1)),
		"block 0 is damaged ":  nbt.NewCompound().Put("size", size).Put("palette", palette).Put("blocks", cell(-1)),
	} {
		if _, err := Read(d, c); err == nil || !strings.Contains(err.Error(), strings.TrimSpace(name)) {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := Load(d, nbt.Encode(nil, "", c)); err == nil || !strings.Contains(err.Error(), strings.TrimSpace(name)) {
			t.Errorf("loaded at once, %s: %v", name, err)
		}
	}
	for _, file := range [][]byte{nil, {0x1F, 0x8B, 1}, []byte("no file")} {
		if _, err := Unpack(file); err == nil {
			t.Errorf("%q was read", file)
		}
		if _, err := Load(d, file); err == nil {
			t.Errorf("%q was loaded", file)
		}
	}
	// Blocks that are written in another way, and files that end anywhere: Load says the same as Read.
	block := func() *nbt.Compound {
		return nbt.NewCompound().Put("pos", nbt.NewList(nbt.Int, int32(0), int32(0), int32(0))).Put("state", int32(0))
	}
	for _, one := range []*nbt.Compound{
		block(), block().Put("pos", []int32{0, 0, 0}), block().Put("pos", nbt.NewList(nbt.Short, int16(0), int16(0), int16(0))), block().Put("pos", nbt.NewList(nbt.Int, int32(0))),
		block().Put("state", int8(0)), block().Put("state", "none"), block().Put("nbt", "none"), block().Put("nbt", nbt.NewCompound().Put("a", int8(1))), block().Put("more", int8(1)), nbt.NewCompound(),
	} {
		file := nbt.Encode(nil, "", nbt.NewCompound().Put("size", size).Put("palette", palette).Put("blocks", nbt.NewList(nbt.CompoundKind, block(), one)).Put("DataVersion", int32(1)))
		for end := len(file); end >= 0; end-- {
			var want *Structure
			c, err := Unpack(file[:end])
			if err == nil {
				want, err = Read(d, c)
			}
			got, wrong := Load(d, file[:end])
			if (err == nil) != (wrong == nil) || err != nil && err.Error() != wrong.Error() || !reflect.DeepEqual(got, want) {
				t.Errorf("%v, %d of %d bytes: %+v, %v; want %+v, %v", one, end, len(file), got, wrong, want, err)
			}
		}
	}
	if s, err := Read(d, nbt.NewCompound().Put("size", size).Put("palette", nbt.NewList(nbt.String, "minecraft:chain")).Put("blocks", cell(0))); err != nil || s.Unknown != 1 {
		t.Errorf("a block with a new name that this version lacks: %+v, %v", s, err)
	}
	s, err := Read(d, nbt.NewCompound().Put("size", size).Put("palette", nbt.NewList(nbt.String, "minecraft:gone")).Put("blocks", cell(0)))
	if err != nil || s.Unknown != 1 || s.Palettes[0][0] != 0 {
		t.Errorf("an unknown block: %+v, %v", s, err)
	}
}

// The structures of the game itself are understood without anything missing.
func TestStructuresOfTheGame(t *testing.T) {
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	packs, _ := filepath.Glob(filepath.Join(dir, "*.gvp"))
	for _, pack := range packs {
		d, err := versionpack.Load(versionpack.Options{Pack: pack, Bundle: pack + "d"})
		if err != nil {
			t.Fatal(err)
		}
		n, blocks, slow := 0, 0, 0
		for _, path := range d.Dir("data/minecraft/structure/") {
			file, _ := d.Files(path)
			c, err := Unpack(file)
			if err != nil {
				t.Fatalf("%s: %v", path, err)
			}
			s, err := Read(d, c)
			if err != nil || s.Unknown > 0 {
				t.Errorf("%s %s: %v, %d unknown", d.Version.Name, path, err, s.Unknown)
				continue
			}
			if quick, err := Load(d, file); err != nil || !reflect.DeepEqual(quick, s) {
				t.Errorf("%s %s is another one when it is loaded at once: %v", d.Version.Name, path, err)
			}
			if _, _, plain := plainCells(unpacked(t, file)); !plain {
				slow++
			}
			again, err := Read(d, Write(d, s, ""))
			if err != nil || len(again.Cells) != len(s.Cells) || !reflect.DeepEqual(again.Palettes, s.Palettes) {
				t.Errorf("%s changes when it is written: %v", path, err)
			}
			n, blocks = n+1, blocks+len(s.Cells)
		}
		t.Logf("%s: %d structures with %d blocks", d.Version.Name, n, blocks)
		if slow > 0 {
			t.Errorf("%s: %d structures have blocks in another form than expected", d.Version.Name, slow)
		}
		if n < 1000 {
			t.Errorf("%s has only %d structures", d.Version.Name, n)
		}
	}
}

func unpacked(t *testing.T, file []byte) []byte {
	t.Helper()
	plain, err := gunzip(file)
	if err != nil {
		t.Fatal(err)
	}
	return plain
}
