package entities

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// spotted writes a place as testdata/standup.txt does.
func spotted(from geom.BlockPos, at geom.Vec3, rot geom.Rot, ok bool) string {
	if !ok {
		return "null"
	}
	round := func(v float64) string { return fmt.Sprint(math.Round(v*100)/100 + 0) }
	yaw := math.Round(math.Remainder(float64(rot.Yaw), 360)*10) / 10
	return strings.Join([]string{round(at.X - float64(from.X)), round(at.Y - float64(from.Y)), round(at.Z - float64(from.Z)), round(yaw)}, " ")
}

// TestPlacesAroundBeds fills one place after the other, which shows in which order they are taken.
func TestPlacesAroundBeds(t *testing.T) {
	b := newLab(t, nil)
	head := geom.BlockPos{X: 8, Y: 70, Z: 8}
	for _, c := range []struct {
		name string
		yaw  float32
		want []string
	}{
		{"a bed that points to the north", 30, []string{"1.5 0 0.5 90", "1.5 0 1.5 135", "1.5 0 2.5 153.4", "0.5 0 2.5 180", "-0.5 0 2.5 -153.4", "-0.5 0 1.5 -135", "-0.5 0 0.5 -90", "-0.5 0 -0.5 -45", "0.5 0 -0.5 0", "1.5 0 -0.5 45",
			"0.5 0 0.5 -90", "0.5 0 1.5 180", "null"}},
		{"a bed for who looks to the east", -90, []string{"-0.5 0 0.5 -90", "-0.5 0 1.5 -135", "-0.5 0 2.5 -153.4", "0.5 0 2.5 180", "1.5 0 2.5 153.4", "1.5 0 1.5 135", "1.5 0 0.5 90", "1.5 0 -0.5 45", "0.5 0 -0.5 0", "-0.5 0 -0.5 -45",
			"0.5 0 0.5 -90", "0.5 0 1.5 180", "null"}},
		{"an anchor", 0, []string{"0.5 0 -0.5 0", "-0.5 0 0.5 -90", "0.5 0 1.5 180", "1.5 0 0.5 90", "-0.5 0 -0.5 -45", "1.5 0 -0.5 45", "-0.5 0 1.5 -135", "1.5 0 1.5 135", "0.5 1 0.5 -90", "null"}},
	} {
		b.place(3, 66, 3, 13, 74, 13, "air")
		b.place(3, 69, 3, 13, 69, 13, "stone")
		if c.name == "an anchor" {
			b.place(8, 70, 8, 8, 70, 8, "stone")
		}
		for i, want := range c.want {
			at, rot, ok := b.BesideBed(0, Bed{Head: head, Foot: block.Add(head, 0, 0, 1)}, c.yaw)
			if c.name == "an anchor" {
				at, rot, ok = b.BesideAnchor(0, head)
			}
			got := strings.ReplaceAll(spotted(head, at, rot, ok), "-180", "180")
			if got != want {
				t.Errorf("place %d of %s is %s, not %s", i, c.name, got, want)
			}
			if p := blockAt(at); ok {
				b.place(p.X, p.Y, p.Z, p.X, p.Y+1, p.Z, "stone")
			}
		}
	}
}

// TestGettingUpWithoutRoom: without any room one is above the head of the bed, in whatever is there, and looks the same way however the bed lies.
func TestGettingUpWithoutRoom(t *testing.T) {
	head := geom.BlockPos{X: 8, Y: 70, Z: 8}
	for way, foot := range map[geom.Face]geom.BlockPos{geom.East: {X: 7, Y: 70, Z: 8}, geom.South: {X: 8, Y: 70, Z: 7}} {
		b := newLab(t, nil)
		p, _ := b.join("Anna", 8.5, 70, 8.5)
		equal(t, "goes to bed", b.GoToBed(p, Bed{Head: head, Foot: foot, Way: way}, Sleeps), Sleeps)
		b.place(3, 66, 3, 13, 74, 13, "stone")
		b.WakeUp(p)
		equal(t, "place", p.Body.Pos, geom.Vec3{X: 8.5, Y: 71.1, Z: 8.5})
		equal(t, "turn", p.Body.Rot, geom.Rot{Yaw: -90})
	}
}

// TestForcedPlacesNeedRoom: a place without a bed is no good any more once a block is in it.
func TestForcedPlacesNeedRoom(t *testing.T) {
	b := newLab(t, nil)
	p := geom.BlockPos{X: 8, Y: 70, Z: 8}
	b.place(3, 66, 3, 13, 74, 13, "air")
	if at, ok := b.Forced(0, p); !ok || at != (geom.Vec3{X: 8.5, Y: 70.1, Z: 8.5}) {
		t.Errorf("in the air: %v, %v", at, ok)
	}
	for y, want := range map[int32]bool{69: true, 70: false, 71: false, 72: true} {
		b.place(8, y, 8, 8, y, 8, "stone")
		if _, ok := b.Forced(0, p); ok != want {
			t.Errorf("with a stone at %d: %v", y, ok)
		}
		b.place(8, y, 8, 8, y, 8, "air")
	}
}

// TestPlacesPaperChose asks the same as testdata/standup.txt.
func TestPlacesPaperChose(t *testing.T) {
	content, err := os.ReadFile("testdata/standup.txt")
	if err != nil {
		t.Fatal(err)
	}
	everyVersion(t, func(t *testing.T, b *lab) {
		names := map[byte]string{'.': "air"}
		center := geom.BlockPos{X: 8, Y: 70, Z: 8}
		n := 0
		for line := range strings.Lines(string(content)) {
			line = strings.TrimSpace(line)
			w := strings.Fields(line)
			switch {
			case len(w) == 0 || line[0] == '#':
				continue
			case len(w) == 2 && len(w[0]) == 1:
				names[line[0]] = w[1]
				continue
			}
			for x, slab := range strings.Split(w[len(w)-1], "/") {
				for y, row := range strings.Split(slab, ",") {
					for z := range len(row) {
						p := block.Add(center, int32(x)-2, int32(y)-2, int32(z)-2)
						b.place(p.X, p.Y, p.Z, p.X, p.Y, p.Z, names[row[z]])
					}
				}
			}
			var yaw float32
			fmt.Sscan(w[1], &yaw)
			var got string
			if w[0] == "anchor" {
				b.place(8, 70, 8, 8, 70, 8, "respawn_anchor[charges=1]")
				at, rot, ok := b.BesideAnchor(0, center)
				got = spotted(center, at, rot, ok)
			} else {
				way := map[string]geom.Face{"north": geom.North, "east": geom.East, "south": geom.South, "west": geom.West}[w[0]]
				foot := block.Next(center, block.Opposite(way))
				b.place(foot.X, foot.Y, foot.Z, foot.X, foot.Y, foot.Z, "red_bed[part=foot,facing="+w[0]+"]")
				b.place(8, 70, 8, 8, 70, 8, "red_bed[part=head,facing="+w[0]+"]")
				at, rot, ok := b.BesideBed(0, Bed{Head: center, Foot: foot, Way: way}, yaw)
				got = spotted(center, at, rot, ok)
			}
			want := "null"
			if len(w) == 7 {
				var at geom.Vec3
				var turn float32
				fmt.Sscan(strings.Join(w[2:6], " "), &at.X, &at.Y, &at.Z, &turn)
				want = spotted(geom.BlockPos{}, at, geom.Rot{Yaw: turn}, true)
			}
			if strings.ReplaceAll(got, " 180", " -180") != strings.ReplaceAll(want, " 180", " -180") {
				t.Errorf("%s with yaw %v: %s, on Paper %s\n%s", w[0], yaw, got, want, w[len(w)-1])
			}
			n++
		}
		if n != 50 {
			t.Errorf("%d places were asked for", n)
		}
	})
}
