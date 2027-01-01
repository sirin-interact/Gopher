package world

import (
	"fmt"
	"math/rand/v2"
	"testing"
)

// packedOf makes a view of random cells with so many bits for each.
func packedOf(r *rand.Rand, bits uint8, cells int) (Packed, []uint16) {
	p, want := Packed{Bits: bits}, make([]uint16, cells)
	switch bits {
	case 0:
		p.Single = uint16(r.Uint32())
		for i := range want {
			want[i] = p.Single
		}
		return p, want
	case 2, 4, 8:
		for range 1<<bits - 1 { // one place less than there may be
			p.Palette = append(p.Palette, uint16(r.Uint32()))
		}
	}
	p.Words = make([]uint64, cells*int(bits)/64)
	for i := range want {
		v := uint16(r.Uint32())
		want[i] = v
		if p.Palette != nil {
			v %= uint16(len(p.Palette))
			want[i] = p.Palette[v]
		}
		per := 64 / int(bits)
		p.Words[i/per] |= uint64(v) << (i % per * int(bits))
	}
	return p, want
}

func TestUnpack(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for _, bits := range []uint8{0, 2, 4, 8, 16} {
		for _, cells := range []int{Volume, 64} {
			p, want := packedOf(r, bits, cells)
			got := make([]uint16, cells)
			p.Unpack(got)
			for i := range want {
				if got[i] != want[i] {
					t.Errorf("%d bits, %d cells: cell %d is %d, want %d", bits, cells, i, got[i], want[i])
					break
				}
			}
		}
	}
	Packed{Single: 7}.Unpack(nil)
}

func BenchmarkUnpack(b *testing.B) {
	for _, bits := range []uint8{0, 4, 8, 16} {
		b.Run(fmt.Sprint(bits, " bits"), func(b *testing.B) {
			p, cells := packedOf(rand.New(rand.NewPCG(1, 2)), bits, Volume)
			for b.Loop() {
				p.Unpack(cells)
			}
		})
	}
}
