package loot

import "testing"

func TestLucky(t *testing.T) {
	for _, x := range []struct {
		weight, luck float32
		want         int32
	}{{1, 0, 100}, {1, 10, 100}, {3, 0, 300}, {3, 10, 294}, {3, 100, 294}, {85, 5, 4930}, {0, 1, 0}, {-3, 1, 0}, {200, 10, 0}} {
		if got := lucky(x.weight, x.luck); got != x.want {
			t.Errorf("weight %v with luck %v: %d, want %d", x.weight, x.luck, got, x.want)
		}
	}
}
