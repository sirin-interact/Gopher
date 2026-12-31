// Command changes shows what one kind of feature does to the ground, only from
// the chunks that the game made: changes overworld-ore [-reach 2] [-show 5].
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/measure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// marks are the characters of a picture, one for each pair of states of a group.
const marks = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789@#%&*+=:/\\"

func main() {
	reach := flag.Int("reach", 2, "how many places apart two changes may be and still be one group")
	show := flag.Int("show", 5, "how many of the first groups are drawn")
	flag.Parse()
	if err := run(flag.Arg(0), *reach, *show); err != nil {
		fmt.Fprintln(os.Stderr, "changes:", err)
		os.Exit(1)
	}
}

func run(kind string, reach, show int) error {
	if kind == "" {
		return fmt.Errorf("a kind is needed, such as overworld-ore")
	}
	where := os.Getenv("GOPHER_WORLDGEN_ORACLE")
	if where == "" {
		return fmt.Errorf("GOPHER_WORLDGEN_ORACLE is not set")
	}

	palette, err := states(filepath.Join(where, "out", "*", "states.txt"))
	if err != nil {
		return err
	}

	built, err := files(filepath.Join(where, "out", "*", "f", kind+"-*.bin"))
	if err != nil {
		return err
	}
	if len(built) == 0 {
		return fmt.Errorf("no file of %s in f", kind)
	}

	// The ground of the same places is in t, in the files the chunks tests take
	// as the ground of this dimension. The areas of one kind are not named in t,
	// so the chunks are matched by the place they are at.
	dimension, _, _ := strings.Cut(kind, "-")
	pattern, ok := map[string]string{"overworld": "[fw]*-*.bin", "nether": "nether-*.bin", "end": "end-*.bin"}[dimension]
	if !ok {
		return fmt.Errorf("the ground of %s in t is not known", kind)
	}
	ground, at, err := groundChunks(filepath.Join(where, "out", "*", "t", pattern))
	if err != nil {
		return err
	}

	var (
		changes                 []measure.Change
		pairs                   = map[uint32]int{}
		perBand                 = map[int32]int{}
		bands                   = [2]int32{math.MaxInt32, math.MinInt32}
		compared, withoutGround int
	)
	for _, b := range built {
		after, err := oracle.ReadChunks(b)
		if err != nil {
			return err
		}
		have := 0
		for _, c := range after {
			if _, ok := at[[2]int32{c.X, c.Z}]; ok {
				have++
			} else {
				withoutGround++
			}
		}
		if have == 0 {
			fmt.Printf("%s has no ground at any of its %d chunks\n", filepath.Base(b), len(after))
			continue
		}
		compared += have

		found := measure.Compare(ground, after)
		changes = append(changes, found...)
		for _, c := range found {
			pairs[uint32(c.From)<<16|uint32(c.To)]++
			band := floorDiv(int32(c.Y), 8)
			perBand[band]++
			bands[0], bands[1] = min(bands[0], band), max(bands[1], band)
		}
	}

	fmt.Printf("%s: %d built files, %d chunks compared, %d chunks without ground, %d changes\n", kind, len(built), compared, withoutGround, len(changes))
	if len(changes) == 0 {
		return nil
	}

	fmt.Println()
	fmt.Printf("pairs of states, the %d most common of %d:\n", min(30, len(pairs)), len(pairs))
	list := make([]measure.Pair, 0, len(pairs))
	for key, count := range pairs {
		list = append(list, measure.Pair{From: uint16(key >> 16), To: uint16(key), Count: count})
	}
	sort.Slice(list, func(a, b int) bool {
		if list[a].Count != list[b].Count {
			return list[a].Count > list[b].Count
		}
		if list[a].From != list[b].From {
			return list[a].From < list[b].From
		}
		return list[a].To < list[b].To
	})
	for _, p := range list[:min(30, len(list))] {
		fmt.Printf("  %-46s -> %-46s %8d %6.2f%%\n", name(palette, p.From), name(palette, p.To), p.Count, 100*float64(p.Count)/float64(len(changes)))
	}

	fmt.Println()
	fmt.Println("changes by height, in steps of 8:")
	for b := bands[0]; b <= bands[1]; b++ {
		count := perBand[b]
		fmt.Printf("  %6d..%-6d %8d %s\n", b*8, b*8+7, count, strings.Repeat("#", min(60, count/1000)))
	}

	groups := measure.Groups(changes, int32(reach))
	fmt.Println()
	fmt.Printf("groups: %d\n", len(groups))
	sizes := make([]int, len(groups))
	boxes := make([]measure.Box, len(groups))
	sums := make([]measure.Summary, len(groups))
	for i, g := range groups {
		sums[i] = measure.Summarise(g)
		boxes[i], sizes[i] = sums[i].Box, sums[i].Count
	}
	widths, heights, depths := make([]int, len(groups)), make([]int, len(groups)), make([]int, len(groups))
	for i := range groups {
		widths[i], heights[i], depths[i] = int(boxes[i].Width()), int(boxes[i].Height()), int(boxes[i].Depth())
	}
	fmt.Println()
	fmt.Printf("%-8s %10s %10s %10s %10s %10s\n", "", "0%", "25%", "50%", "75%", "100%")
	rows := []struct {
		name  string
		value []int
	}{
		{"size", sizes}, {"width", widths}, {"height", heights}, {"depth", depths},
	}
	for _, r := range rows {
		fmt.Printf("%-8s %10d %10d %10d %10d %10d\n", r.name, quantile(r.value, 0), quantile(r.value, 25), quantile(r.value, 50), quantile(r.value, 75), quantile(r.value, 100))
	}

	for i := range groups[:min(show, len(groups))] {
		draw(palette, i, groups[i], sums[i])
	}
	return nil
}

// draw prints the changes of one group, one layer at a time, one character per
// place of the layer.
func draw(palette *oracle.Palette, i int, group []measure.Change, s measure.Summary) {
	b := s.Box
	w, h, d := int(b.Width()), int(b.Height()), int(b.Depth())
	seen := make([]uint16, w*h*d)
	pair := map[uint32]uint16{}
	for _, p := range s.Pairs {
		pair[uint32(p.From)<<16|uint32(p.To)] = uint16(len(pair) + 1)
	}
	for _, c := range group {
		seen[int(c.Y-b.MinY)*w*d+int(c.Z-b.MinZ)*w+int(c.X-b.MinX)] = pair[uint32(c.From)<<16|uint32(c.To)]
	}
	fmt.Printf("\ngroup %d: %d changes, %dx%dx%d at %d %d .. %d %d .. %d %d\n",
		i+1, s.Count, w, h, d, b.MinX, b.MinY, b.MaxX, b.MaxY, b.MinZ, b.MaxZ)
	for _, p := range s.Pairs {
		mark := byte('.')
		if k := pair[uint32(p.From)<<16|uint32(p.To)]; k > 0 && int(k)-1 < len(marks) {
			mark = marks[k-1]
		}
		fmt.Printf("  %c %s -> %s\n", mark, name(palette, p.From), name(palette, p.To))
	}
	fmt.Printf("  %s\n", strings.Repeat("+", w))
	for y := b.MinY; y <= b.MaxY; y++ {
		fmt.Printf("y=%d\n", y)
		for z := b.MinZ; z <= b.MaxZ; z++ {
			var line strings.Builder
			for x := b.MinX; x <= b.MaxX; x++ {
				k := seen[int(y-b.MinY)*w*d+int(z-b.MinZ)*w+int(x-b.MinX)]
				if k == 0 {
					line.WriteByte('.')
					continue
				}
				line.WriteByte(marks[(int(k)-1)%len(marks)])
			}
			fmt.Println(" ", line.String())
		}
	}
}

// name returns a state by its number, or its number when it is unknown.
func name(palette *oracle.Palette, state uint16) string {
	if int(state) < len(palette.Names) {
		return palette.Names[state]
	}
	return fmt.Sprintf("state %d", state)
}

// files returns the files of a pattern, sorted by name.
func files(pattern string) ([]string, error) {
	found, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	sort.Strings(found)
	return found, nil
}

// groundChunks returns every ground chunk of the files of a pattern, and the
// places they are at.
func groundChunks(pattern string) ([]*oracle.Chunk, map[[2]int32]bool, error) {
	found, err := files(pattern)
	if err != nil {
		return nil, nil, err
	}
	var (
		all []*oracle.Chunk
		at  = map[[2]int32]bool{}
	)
	for _, f := range found {
		chunks, err := oracle.ReadChunks(f)
		if err != nil {
			return nil, nil, err
		}
		for _, c := range chunks {
			if at[[2]int32{c.X, c.Z}] {
				continue // the same place twice, the first one is the ground
			}
			at[[2]int32{c.X, c.Z}] = true
			all = append(all, c)
		}
	}
	return all, at, nil
}

func floorDiv(v, step int32) int32 {
	q := v / step
	if v < 0 && q*step != v {
		q--
	}
	return q
}

// states reads the states of the one version folder that the pattern finds.
func states(pattern string) (*oracle.Palette, error) {
	found, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, fmt.Errorf("no states.txt in %s", pattern)
	}
	return oracle.ReadStates(found[0])
}

// quantile returns the value at a percent of the sorted values.
func quantile(values []int, percent int) int {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]int(nil), values...)
	sort.Ints(sorted)
	i := int(math.Round(float64(percent) / 100 * float64(len(sorted)-1)))
	return sorted[min(i, len(sorted)-1)]
}
