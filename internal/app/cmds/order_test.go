package cmds

import (
	"slices"
	"testing"
)

// The lists as the official server showed them.
func TestScattered(t *testing.T) {
	same := func(s string) string { return s }
	for _, want := range [][]string{{"Eye1", "#t", "Eye0"}, {"#q", "#t", "Bob", "zed", "Eye0", "ann"}} {
		if got := scattered(slices.Sorted(slices.Values(want)), same); !slices.Equal(got, want) {
			t.Errorf("owners: got %v, want %v", got, want)
		}
	}
	for _, x := range [][2][]string{
		{{"lab", "beat", "age"}, {"beat", "lab", "age"}}, {{"lab", "beat", "age", "zz", "aa", "mm"}, {"mm", "beat", "lab", "age", "aa", "zz"}},
		{{"lab", "beat", "age", "a", "h", "tr", "dug", "tk"}, {"a", "tr", "beat", "lab", "tk", "age", "dug", "h"}},
	} {
		got := scattered(x[0], same)
		if slices.Reverse(got); !slices.Equal(got, x[1]) {
			t.Errorf("objectives: got %v, want %v", got, x[1])
		}
	}
	many := make([]string, 100)
	for i := range many {
		many[i] = string(rune('a'+i%7)) + string(rune('a'+i))
	}
	got := scattered(many, same)
	if slices.Sort(got); !slices.Equal(got, slices.Sorted(slices.Values(many))) {
		t.Error("lost some of many")
	}
}
