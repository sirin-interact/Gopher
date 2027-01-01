package feature

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestOrderOfJava compares the order of places with what a java.util.HashSet of Java 25 gave for 140 sets of up to 140 places, half of them with long chains.
func TestOrderOfJava(t *testing.T) {
	f, err := os.Open("testdata/hashset.txt.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	a := &Area{}
	sets, trees := 0, 0
	s := bufio.NewScanner(z)
	s.Buffer(nil, 1<<20)
	for ; s.Scan(); sets++ {
		places, order, _ := strings.Cut(s.Text(), " | ")
		var l [][3]int32
		for _, p := range strings.Fields(places) {
			var q [3]int32
			if _, err := fmt.Sscanf(p, "%d,%d,%d", &q[0], &q[1], &q[2]); err != nil {
				t.Fatal(err)
			}
			l = append(l, q)
		}
		got := a.asInJava(append(l, l[0])) // a place that comes twice stays where it was first
		want := strings.Fields(order)
		if len(got) != len(want) {
			t.Fatalf("set %d has %d places instead of %d", sets, len(got), len(want))
		}
		if len(a.grown.table.nodes) > 0 {
			trees++
			a.grown.table.nodes = a.grown.table.nodes[:0]
		}
		for i, w := range want {
			if k, _ := strconv.Atoi(w); got[i] != l[k] {
				t.Errorf("set %d of %d places has another one at %d", sets, len(l), i)
				break
			}
		}
		if once := slices.Clone(a.onceInJava(l)); !slices.Equal(once, a.asInJava(l)) {
			t.Errorf("set %d of %d places has another order without sorting", sets, len(l))
		}
		a.grown.table.nodes = a.grown.table.nodes[:0]
	}
	if sets != 140 || trees == 0 {
		t.Errorf("%d sets, %d of them with trees", sets, trees)
	}
	t.Logf("%d of %d sets had trees", trees, sets)
}

func BenchmarkOrder(b *testing.B) {
	a := &Area{}
	var l [][3]int32
	for i := range int32(120) {
		l = append(l, [3]int32{i % 11, 70 + i%3, i / 11})
	}
	b.ReportAllocs()
	for b.Loop() {
		a.asInJava(l)
	}
}
