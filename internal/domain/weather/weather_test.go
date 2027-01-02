package weather

import (
	"bufio"
	"fmt"
	"math"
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

// TestAskedOfTheGame: the class of the game that knows the temperature was asked for 1,200 places, up to 30 million blocks from the middle, with six
// bases, as a frozen sea and not, and with five heights of the sea. 26.4.1, 26.3, 26.2, 26.1.2 and 1.21.11 gave the same bits. A line has the base,
// 1 for a frozen sea, the place, the height of the sea, and the bits of the answer.
func TestAskedOfTheGame(t *testing.T) {
	f, err := os.ReadFile("testdata/asked.txt")
	if err != nil {
		t.Fatal(err)
	}
	wrong, all := 0, strings.Split(strings.TrimSpace(string(f)), "\n")
	for _, l := range all {
		var (
			base                 float32
			frozen, x, y, z, sea int32
			want                 uint32
		)
		if _, err := fmt.Sscanf(l, "%g %d %d %d %d %d %x", &base, &frozen, &x, &y, &z, &sea, &want); err != nil {
			t.Fatal(l, err)
		}
		if got := (Climate{Warmth: base, Frozen: frozen == 1}).At(x, y, z, sea); math.Float32bits(got) != want {
			if wrong++; wrong < 5 {
				t.Errorf("%s: it is %v, want %v", l, got, math.Float32frombits(want))
			}
		}
	}
	if wrong > 0 || len(all) != 1200 {
		t.Errorf("%d of %d are wrong", wrong, len(all))
	}
}

// TestEdgesOfWarmSpots: three answers of the noises with which a frozen sea is cold in the game, and three with which it is warm. Only one of them
// differs, by one float. 222 of these edges tell the ways of rounding apart.
func TestEdgesOfWarmSpots(t *testing.T) {
	f, err := os.ReadFile("testdata/edges.txt")
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Split(strings.TrimSpace(string(f)), "\n")
	for _, l := range all {
		var v [6]uint32
		if _, err := fmt.Sscanf(l, "%x %x %x %x %x %x", &v[0], &v[1], &v[2], &v[3], &v[4], &v[5]); err != nil {
			t.Fatal(l, err)
		}
		var n [6]float32
		for i := range n {
			n[i] = math.Float32frombits(v[i])
		}
		if open(n[0], n[1], n[2]) || !open(n[3], n[4], n[5]) {
			t.Errorf("%v has to be cold and %v warm", n[:3], n[3:])
		}
	}
	if len(all) != 282 {
		t.Errorf("%d edges", len(all))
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
