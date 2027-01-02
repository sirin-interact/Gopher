package weather

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"testing"
)

var climates = map[string]Climate{
	"snowy_plains": {true, 0, false}, "windswept_hills": {true, 0.2, false}, "taiga": {true, 0.25, false}, "frozen_ocean": {true, 0, true},
}

const flatSea = -63 // of the flat worlds in which all this was measured

// lines reads a file whose lines begin with a biome and a place.
func lines(t *testing.T, name string, visit func(c Climate, x, y, z int32, rest string)) {
	t.Helper()
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	in := bufio.NewScanner(f)
	for in.Scan() {
		w := strings.Fields(in.Text())
		var at [3]int32
		for i := range at {
			n, err := strconv.Atoi(w[i+1])
			if err != nil {
				t.Fatal(err)
			}
			at[i] = int32(n)
		}
		visit(climates[w[0]], at[0], at[1], at[2], w[4])
	}
	if err := in.Err(); err != nil {
		t.Fatal(err)
	}
}

// TestToldByPaper: the temperatures that World.getTemperature gave on Paper 26.4.1.
func TestToldByPaper(t *testing.T) {
	n := 0
	lines(t, "testdata/told.txt", func(c Climate, x, y, z int32, rest string) {
		want, err := strconv.ParseFloat(rest, 64)
		if err != nil {
			t.Fatal(err)
		}
		if got := float64(c.At(x, y, z, flatSea)); got != want {
			t.Errorf("at %d %d %d it is %v, want %v", x, y, z, got, want)
		}
		n++
	})
	if n != 660 {
		t.Errorf("%d places", n)
	}
}

// TestSnowAndIceOfPaper: where snow fell in 20 seconds, and where water froze in a minute, with twenty times as many random ticks as usual, in every third of the rooms. At a place that is cold enough it may not have come yet.
func TestSnowAndIceOfPaper(t *testing.T) {
	var cold, late, warm int
	lines(t, "testdata/fell.txt", func(c Climate, x, y, z int32, rest string) {
		for i, is := range rest {
			snows := c.Snows(x+int32(i), y, z, flatSea)
			switch {
			case is == '_':
			case is == '#' && !snows:
				t.Errorf("at %d %d %d something froze at %v", x+int32(i), y, z, c.At(x+int32(i), y, z, flatSea))
			case is == '#':
				cold++
			case snows:
				late++
			default:
				warm++
			}
		}
	})
	if cold < 4000 || warm < 4000 || late > cold/5 {
		t.Errorf("%d places froze, %d are cold enough and did not yet, %d are too warm", cold, late, warm)
	}
}
