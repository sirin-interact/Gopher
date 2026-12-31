package climate

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// TestLikeTheGame replays the biomes the real game found for targets it drew.
// Every file is relative to the folder GOPHER_WORLDGEN_ORACLE names.
func TestLikeTheGame(t *testing.T) {
	points, names := goldenPoints(t)
	tree := NewTree(points)

	t.Run("ties", func(t *testing.T) {
		// The game looked at every target three times in a row, each time
		// starting from what the look before it returned, and it went on from
		// one target to the next with what the last look had found. It printed
		// four names, the second of which is the one it took.
		targets := goldenTargets(t, "ties.txt")
		want := goldenColumn(t, filepath.Join("out", "26.4.1", "ties.txt"), 1)
		if len(want) != len(targets) {
			t.Fatalf("the game printed %d names for %d targets", len(want), len(targets))
		}

		last := -1
		differ, first := 0, ""
		for i, target := range targets {
			p := target
			for range 3 {
				last = tree.Find(&p, last)
			}
			if names[last] == want[i] {
				continue
			}
			if differ == 0 {
				first = fmt.Sprintf("%d: want %s, got %s", i, want[i], names[last])
			}
			differ++
		}
		if differ > 0 {
			t.Errorf("%d of %d differ, the first one at %s", differ, len(targets), first)
		}
	})

	t.Run("targets", func(t *testing.T) {
		// Without memory here, so that a difference can only be a tie.
		targets := goldenTargets(t, "targets.txt")
		want := goldenColumn(t, "targets-want.txt", 0)
		if len(want) != len(targets) {
			t.Fatalf("the game printed %d names for %d targets", len(want), len(targets))
		}

		differ, first, notTie := 0, "", 0
		for i, target := range targets {
			p := target
			got := tree.Find(&p, -1)
			if names[got] == want[i] {
				continue
			}
			if differ == 0 {
				first = fmt.Sprintf("%d: want %s, got %s", i, want[i], names[got])
			}
			differ++
			if near := countAt(t, points, target); near < 2 {
				notTie++
				if notTie == 1 {
					t.Errorf("%d: %s is alone at its distance", i, names[got])
				}
			}
		}
		t.Logf("%d of %d differ, all of them ties: %s", differ, len(targets), first)
		if differ > 4 {
			t.Errorf("more than 4 differ, the first one at %s", first)
		}
		if notTie > 0 {
			t.Errorf("%d of %d differences are not ties", notTie, differ)
		}
	})
}

// countAt says how many points are nearest to a target.
func countAt(tb testing.TB, points []Point, target [6]int64) int {
	tb.Helper()

	best := far(points[0], target)
	count := 0
	for _, p := range points {
		switch d := far(p, target); {
		case d < best:
			best, count = d, 1
		case d == best:
			count++
		}
	}
	return count
}

// far is the squared distance of a point to a target.
func far(p Point, target [6]int64) int64 {
	var sum int64
	for i, v := range target {
		if v >= p.Max[i] {
			d := v - p.Max[i] + 1
			sum += d * d
		} else if v < p.Min[i] {
			d := p.Min[i] - v
			sum += d * d
		}
	}
	return sum + p.Min[6]*p.Min[6]
}

// goldenPoints reads the climates the game printed: twelve numbers min max for
// the six spans, the offset, the name.
func goldenPoints(tb testing.TB) ([]Point, []string) {
	tb.Helper()

	var points []Point
	var names []string
	for _, line := range oracle.Lines(tb, filepath.Join("out", "26.4.1", "parameters-overworld.txt")) {
		w := strings.Fields(line)
		number := func(i int) int64 {
			v, err := strconv.ParseInt(w[i], 10, 64)
			if err != nil {
				tb.Fatalf("%s: field %d: %v", line, i, err)
			}
			return v
		}
		var p Point
		for i := range 6 {
			p.Min[i], p.Max[i] = number(i*2), number(i*2+1)
		}
		p.Min[6], p.Max[6] = number(12), number(12)
		points = append(points, p)
		names = append(names, w[13])
	}
	if len(points) == 0 {
		tb.Fatal("no climates")
	}
	return points, names
}

// goldenTargets reads the targets, six whole numbers per line.
func goldenTargets(tb testing.TB, name string) [][6]int64 {
	tb.Helper()

	lines := oracle.Lines(tb, name)
	var targets [][6]int64
	for _, line := range lines {
		w := strings.Fields(line)
		var target [6]int64
		for i := range target {
			v, err := strconv.ParseInt(w[i], 10, 64)
			if err != nil {
				tb.Fatalf("%s: %q: %v", name, line, err)
			}
			target[i] = v
		}
		targets = append(targets, target)
	}
	if len(targets) == 0 {
		tb.Fatalf("%s: no targets", name)
	}
	return targets
}

// goldenColumn reads one field of every line.
func goldenColumn(tb testing.TB, name string, i int) []string {
	tb.Helper()

	var out []string
	for _, line := range oracle.Lines(tb, name) {
		w := strings.Fields(line)
		if len(w) <= i {
			tb.Fatalf("%s: %q has no field %d", name, line, i)
		}
		out = append(out, w[i])
	}
	return out
}
