package terrain

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

const version = "26.4.1"

// open returns a world of the game with the seed that the files of the oracle were made with.
func open(tb testing.TB, dimension string) (*World, *oracle.Palette) {
	tb.Helper()
	palette := oracle.States(tb, version)
	w, err := Open(1234, "minecraft:"+dimension, density.Dir(oracle.Dir(tb)+"/"+version), palette)
	if err != nil {
		tb.Fatal(err)
	}
	return w, palette
}

func TestOpen(t *testing.T) {
	for name, want := range map[string][4]int32{"overworld": {-64, 320, 63}, "nether": {0, 128, 32}, "end": {0, 128, 0}} {
		w, palette := open(t, name)
		if got := [4]int32{w.Bottom, w.Top, w.SeaLevel}; got != want {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
		if fluid := palette.Names[w.Fluid]; name == "nether" && fluid != "minecraft:lava[level=0]" || name == "end" && fluid != "minecraft:air" {
			t.Errorf("the sea of %s is %s", name, fluid)
		}
	}
}
