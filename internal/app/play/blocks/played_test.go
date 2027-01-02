package blocks

import (
	"bufio"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// played is a room that a plugin has built on Paper, and what happened there. The files in testdata/played have lines like these:
//
//	scene NAME TICKS        a new room with a floor of bedrock at 0 and barriers around 1 to 14
//	set 7 1 7 7 1 7 stone   fills a box from one corner to the other. That builds the room, nobody reacts
//	at 40                   and what follows is done after that many ticks, with physics
//	quiet 7 1 7 7 1 7 air   the same as set, but nobody reacts
//	is 20 7 2 7 7 9 7 water[level=0]   Paper: what has changed there in this tick
//
// "shift N" before the first scene puts the rooms across the border of chunks. "real" after the ticks of a scene: the small version of the tests lacks a block or a
// shape of it, so that it needs the packs of GOPHER_PACK_DIR.
type played struct {
	name  string
	ticks int
	real  bool
	build []filled
	does  map[int][]filled
	is    map[int][]filled
}

type filled struct {
	from, to pos
	state    string
	quiet    bool
}

// each visits the box in the order of the plugin, which decides what flows first.
func (b filled) each(shift int32, visit func(pos)) {
	for y := b.from.Y; y <= b.to.Y; y++ {
		for z := b.from.Z; z <= b.to.Z; z++ {
			for x := b.from.X; x <= b.to.X; x++ {
				visit(p3(x+shift, y, z+shift))
			}
		}
	}
}

func readPlayed(t *testing.T, name string) (rooms []*played, shift int32) {
	t.Helper()
	f, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	number := func(s string) int {
		n, err := strconv.Atoi(s)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return n
	}
	parse := func(w []string) filled {
		var n [6]int32
		for i := range n {
			n[i] = int32(number(w[i]))
		}
		return filled{p3(n[0], n[1], n[2]), p3(n[3], n[4], n[5]), w[6], false}
	}
	at := -1
	in := bufio.NewScanner(f)
	for in.Scan() {
		w := strings.Fields(in.Text())
		if len(w) == 0 || w[0] == "#" {
			continue
		}
		var r *played
		if len(rooms) > 0 {
			r = rooms[len(rooms)-1]
		}
		switch w[0] {
		case "shift":
			shift = int32(number(w[1]))
		case "scene":
			rooms, at = append(rooms, &played{name: w[1], ticks: number(w[2]), real: len(w) > 3 && w[3] == "real", does: map[int][]filled{}, is: map[int][]filled{}}), -1
		case "at":
			at = number(w[1])
		case "set", "quiet":
			b := parse(w[1:])
			if b.quiet = w[0] == "quiet"; at < 0 {
				r.build = append(r.build, b)
			} else {
				r.does[at] = append(r.does[at], b)
			}
		case "is":
			r.is[number(w[1])] = append(r.is[number(w[1])], parse(w[2:]))
		default:
			t.Fatalf("%s: what is %q", name, in.Text())
		}
	}
	if err := in.Err(); err != nil {
		t.Fatal(err)
	}
	return rooms, shift
}

// TestPlayed holds every block of every tick against what Paper did in the same rooms.
func TestPlayed(t *testing.T) {
	const version = "26.4.1"
	files, err := filepath.Glob(filepath.Join("testdata", "played", "*.txt"))
	if err != nil || len(files) == 0 {
		t.Fatal("no scenes", err)
	}
	play := func(t *testing.T, d *registry.Data, all bool) {
		for _, file := range files {
			rooms, shift := readPlayed(t, file)
			for _, r := range rooms {
				if all || !r.real {
					t.Run(strings.TrimSuffix(filepath.Base(file), ".txt")+"/"+r.name, func(t *testing.T) { r.play(t, d, shift) })
				}
			}
		}
	}
	t.Run("test", func(t *testing.T) { play(t, usualVersion(t), false) })
	if dir := os.Getenv("GOPHER_PACK_DIR"); dir != "" {
		t.Run(version, func(t *testing.T) { play(t, readPack(t, filepath.Join(dir, version)), true) })
	}
}

func (r *played) play(t *testing.T, d *registry.Data, shift int32) {
	s := sceneOf(t, d, "minecraft:overworld")
	s.rules["minecraft:block_drops"] = 0
	high := int32(0)
	for _, b := range r.build {
		high = max(high, b.to.Y)
	}
	high += 8
	for _, b := range append([]filled{
		{p3(0, 0, 0), p3(15, 0, 15), "bedrock", true},
		{p3(0, 1, 0), p3(15, high, 0), "barrier", true}, {p3(0, 1, 15), p3(15, high, 15), "barrier", true},
		{p3(0, 1, 1), p3(0, high, 14), "barrier", true}, {p3(15, 1, 1), p3(15, high, 14), "barrier", true},
	}, r.build...) {
		s.fill(block.Add(b.from, shift, 0, shift), block.Add(b.to, shift, 0, shift), b.state)
	}
	now := map[pos]state{}
	look := func() map[pos]state {
		changed := map[pos]state{}
		filled{p3(0, 0, 0), p3(15, high, 15), "", true}.each(shift, func(p pos) {
			if is := s.l.get(p); is != now[p] {
				now[p], changed[p] = is, is
			}
		})
		return changed
	}
	look()
	does := func(tick int) {
		for _, b := range r.does[tick] {
			to := s.state(b.state)
			b.each(shift, func(p pos) { s.b.Set(s.l.Level, p, to, !b.quiet) })
		}
	}
	for tick := 0; tick <= r.ticks; tick++ {
		if tick == 0 {
			does(0)
		} else {
			s.run(1)
		}
		want := map[pos]state{}
		for _, b := range r.is[tick] {
			to := s.state(b.state)
			b.each(shift, func(p pos) { want[p] = to })
		}
		if got := look(); !maps.Equal(got, want) {
			t.Fatalf("tick %d, room %d blocks into its chunk:\n  Paper has %s\n  here      %s", tick, shift, s.list(want, got), s.list(got, want))
		}
		if tick > 0 {
			does(tick)
		}
	}
}

// list tells of up to eight blocks that are not the same in the other map.
func (s *scene) list(a, other map[pos]state) string {
	var lines []string
	for p, is := range a {
		if was, ok := other[p]; !ok || was != is {
			lines = append(lines, fmt.Sprintf("%v %s", p, strings.TrimPrefix(string(s.data.AppendState(nil, is)), "minecraft:")))
		}
	}
	slices.Sort(lines)
	if len(lines) > 8 {
		lines = append(lines[:8], fmt.Sprintf("and %d more", len(lines)-8))
	}
	if len(lines) == 0 {
		return "no more than that"
	}
	return strings.Join(lines, ", ")
}
