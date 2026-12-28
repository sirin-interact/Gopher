package blocktest

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
)

func TestDataIsComplete(t *testing.T) {
	d := New()
	table, err := block.New(d)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.States) < 2000 || d.States[0].Block != 0 {
		t.Fatalf("%d states", len(d.States))
	}
	for i := range d.Blocks {
		b := &d.Blocks[i]
		if b.Default < b.First || b.Default >= b.First+b.Count() {
			t.Errorf("default of %s is %d", b.Key, b.Default)
		}
	}
	for _, text := range []string{"minecraft:oak_stairs[facing=west,half=top]", "minecraft:redstone_wire[power=7]", "minecraft:rail[shape=south_east]"} {
		s, err := d.ParseState(text)
		if err != nil {
			t.Fatal(err)
		}
		if back := table.Copy(s, d.BlockOf(s).Default); back != s {
			t.Errorf("%s comes back as %s", text, d.AppendState(nil, back))
		}
	}
}
