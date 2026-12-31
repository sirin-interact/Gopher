package path

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// A section with too many kinds of blocks for a list may hold anything.
func TestSectionsWithoutAList(t *testing.T) {
	d := entitytest.New()
	terrain := NewTerrain(d)
	water, err := d.ParseState("water")
	if err != nil {
		t.Fatal(err)
	}
	if got := terrain.kindsIn(world.Packed{Bits: 16, Words: make([]uint64, 1024)}); got != anyKind {
		t.Errorf("a section without a list holds the kinds %b, want all of them", got)
	}
	if got := terrain.kindsIn(world.Packed{Single: uint16(water)}); got != 1<<Water {
		t.Errorf("a section of water holds the kinds %b", got)
	}
	if got := terrain.kindsIn(world.Packed{Bits: 4, Palette: []uint16{0, uint16(water)}, Words: make([]uint64, 256)}); got != 1<<Open|1<<Water {
		t.Errorf("a section of air and water holds the kinds %b", got)
	}
}
