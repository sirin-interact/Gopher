package structure

import (
	"bytes"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/mem/memtest"
)

// FuzzRead reads files of structures that somebody has made, and those that it writes itself once more.
func FuzzRead(f *testing.F) {
	d := world(5141)
	good := &Structure{Size: at(1, 2, 1), Palettes: [][]registry.State{{2, 3, 0}}, Cells: []Cell{{At: at(0, 0, 0), Kind: 1, Data: nbt.NewCompound().Put("a", int32(1))}, {At: at(0, 1, 0)}},
		Bodies: []Body{{At: geom.Vec3{X: 0.5, Y: 1, Z: 0.5}, Data: nbt.NewCompound().Put("id", "minecraft:pig")}}}
	f.Add(nbt.Encode(nil, "", Write(d, good, "Alice")))
	good.Palettes = append(good.Palettes, []registry.State{1, 1, 2})
	f.Add(nbt.Encode(nil, "", Write(d, good, "")))
	packed, err := Pack(Write(d, good, ""))
	if err != nil {
		f.Fatal(err)
	}
	f.Add(packed)
	f.Add(nbt.Encode(nil, "", nbt.NewCompound().Put("size", nbt.NewList(nbt.Int, int32(1), int32(1), int32(1)))))
	f.Fuzz(func(t *testing.T, file []byte) {
		c, err := Unpack(file)
		if err != nil {
			return
		}
		size := uint64(len(nbt.Encode(nil, "", c)))
		var s *Structure
		if taken := memtest.Taken(func() { s, err = Read(d, c) }); taken > 1<<16+100*size {
			t.Errorf("%d bytes for a file of %d", taken, size)
		}
		if err != nil {
			return
		}
		written := nbt.Encode(nil, "", Write(d, s, ""))
		_, c, err = nbt.Decode(written)
		if err != nil {
			t.Fatal(err)
		}
		again, err := Read(d, c)
		if err != nil {
			t.Fatalf("not readable any more: %v", err)
		}
		if !bytes.Equal(nbt.Encode(nil, "", Write(d, again, "")), written) {
			t.Error("different after it was written")
		}
		for _, turn := range []Turn{0, Clockwise, Half, Counterclockwise} {
			Pose{Turn: turn}.Box(s.Size)
		}
	})
}
