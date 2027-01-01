package building

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"os"
	"strings"
	"testing"
)

// TestOrderIsThatOfTheTable compares sets of starts with the order in which LongOpenHashSet of fastutil went through them, which
// src/measure/TemTable.java of the oracle wrote down: 260 sets of 2 to 71 starts, every third around the middle of the world.
func TestOrderIsThatOfTheTable(t *testing.T) {
	f, err := os.Open("testdata/table.txt.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for in := bufio.NewScanner(z); in.Scan(); n++ {
		put, want, _ := strings.Cut(in.Text(), "|")
		var l []*Start
		for i, one := range strings.Fields(put) {
			s := &Start{ID: "a"}
			fmt.Sscanf(one, "%d,%d", &s.X, &s.Z)
			l = append(l, s)
			if i%3 == 1 {
				l = append(l, &Start{ID: "b", X: s.X, Z: s.Z}) // of another kind, in between
			}
		}
		Order(l)
		for _, id := range []string{"a", "b"} {
			var got []string
			for _, s := range l {
				if s.ID == id {
					got = append(got, fmt.Sprintf("%d,%d", s.X, s.Z))
				}
			}
			if id == "a" && strings.Join(got, " ") != strings.TrimSpace(want) {
				t.Fatalf("line %d:\nwant%s\n got %s", n+1, want, strings.Join(got, " "))
			}
			if id == "b" && len(got) != (len(strings.Fields(put))+1)/3 {
				t.Fatalf("line %d: %d of the other kind", n+1, len(got))
			}
		}
	}
	if n != 260 {
		t.Fatalf("%d sets", n)
	}
}
