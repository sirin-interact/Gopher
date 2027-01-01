package chart

import "testing"

// TestOutline draws a round sea, which has every colour that depends on how much water is around a pixel. The pictures of the game itself are
// compared in the package landmaker, where there is land to draw.
func TestOutline(t *testing.T) {
	sea := func(x, y int) bool { x, y = x-64, y-64; return x*x+y*y < 40*40 }
	p := Outline(sea)
	if len(p) != Side*Side {
		t.Fatalf("%d pixels", len(p))
	}
	at := func(x, y int) byte { return p[y*Side+x] }
	for _, c := range []struct {
		what string
		x, y int
		want byte
	}{
		{"land far from the sea", 5, 5, 0}, {"land beside the sea", 64 + 40, 64, shore}, {"water at the shore", 64 + 39, 64, shallow},
		{"open water in an odd row", 64, 65, 0}, {"open water in an even row", 64, 64, deep},
	} {
		if got := at(c.x, c.y); got != c.want {
			t.Errorf("%s at %d %d has the colour %d, want %d", c.what, c.x, c.y, got, c.want)
		}
	}
	all := Outline(func(int, int) bool { return true })
	for i := range Side {
		for _, edge := range []int{i, i * Side, i*Side + Side - 1, (Side-1)*Side + i} {
			if all[edge] != 0 {
				t.Fatalf("the pixel %d at the edge has a colour", edge)
			}
		}
	}
	lone := Outline(func(x, y int) bool { return x == 9 && y == 9 })
	if lone[9*Side+9] != puddle || lone[9*Side+8] != shore || lone[9*Side+7] != 0 {
		t.Errorf("a single wet pixel is %d, beside it is %d and then %d", lone[9*Side+9], lone[9*Side+8], lone[9*Side+7])
	}
}
