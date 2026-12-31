// Command changes shows what one kind of feature does to the ground, only from
// the chunks that the game made: changes overworld-ore [-reach 2] [-show 5].
// With -all it prints a section of every kind, and with -out a file holds the
// survey: changes -all -show 2 -out internal/domain/worldgen/measure/survey.txt
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/measure"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// groundFile gives the file of the ground of a chunk file: the file of the same
// name in the folder g of the same version, and nothing else. The error names
// the file, so that a ground that is missing says which one it is.
func groundFile(where, version, kind string, seed int) (string, error) {
	name := fmt.Sprintf("%s-%d.bin", kind, seed)
	path := filepath.Join([]string{where, "out", version, "g", name}...)
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("%s has no ground: %w", name, err)
	}
	return path, nil
}

// kindOfName gives the kind of one file the game made: the name of the file
// without its last - and number, and without the ending. overworld-ore-0.bin
// is of the kind overworld-ore, nether-delta_feature-2.bin of
// nether-delta_feature. The second result is false when the name holds no
// number behind a -.
func kindOfName(file string) (string, bool) {
	name := strings.TrimSuffix(filepath.Base(file), ".bin")
	cut, number, some := strings.LastIndexByte(name, '-'), "", false
	if cut >= 0 {
		number, some = name[cut+1:], true
		for i := range len(number) {
			if number[i] < '0' || number[i] > '9' {
				some = false
				break
			}
		}
	}
	if !some || number == "" {
		return "", false
	}
	return name[:cut], true
}

// marks are the characters of a picture, one for each pair of states of a group.
const marks = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789@#%&*+=:/\\"

func main() {
	reach := flag.Int("reach", 2, "how many places apart two changes may be and still be one group")
	show := flag.Int("show", 5, "how many of the first groups are drawn")
	all := flag.Bool("all", false, "print a section of every kind, meant to be joined into one survey")
	out := flag.String("out", "", "write the survey into this file instead of the output")
	flag.Parse()
	var err error
	if *all {
		err = surveyKind(*reach, *show, *out)
	} else {
		err = run(flag.Arg(0), *reach, *show)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "changes:", err)
		os.Exit(1)
	}
}

// data holds what the files of one folder say. It is read once, before any
// chunk is compared.
type data struct {
	where   string
	version string // the one version folder of the output
	palette *oracle.Palette
	pack    []packFeature // the features of the biomes of the pack of the kind
	packAt  string        // the folder of the pack, as the variable names it
}

// open reads what the folders of the oracle hold: the states of the one version,
// and the features of the biomes of the pack that was switched on for the kind.
// The ground is read by measureIt, from the file of each chunk.
func open(kind string) (*data, error) {
	if kind == "" {
		return nil, fmt.Errorf("a kind is needed, such as overworld-ore")
	}
	where := os.Getenv("GOPHER_WORLDGEN_ORACLE")
	if where == "" {
		return nil, fmt.Errorf("GOPHER_WORLDGEN_ORACLE is not set")
	}

	version, err := versionOf(where)
	if err != nil {
		return nil, err
	}
	palette, err := states(filepath.Join(where, "out", version, "states.txt"))
	if err != nil {
		return nil, err
	}

	// The pack of a kind is the folder that holds the features that were switched
	// on for it; nothing else made the changes in f.
	packAt := filepath.Join(where, "packs", "f-"+kind)
	pack, err := packFeatures(packAt, filepath.Join(where, version))
	if err != nil {
		return nil, err
	}
	return &data{where: where, version: version, palette: palette, pack: pack, packAt: packAt}, nil
}

// measurement is what one kind did to the ground.
type measurement struct {
	kind    string
	files   int // files of the kind in f
	chunks  int // chunks compared with their ground
	changes []measure.Change

	// the heights of the changes: the lowest, the middle and the highest one
	low, middle, high int32
}

// measureIt compares the chunks of every file of a kind with its ground, which
// is the file of the same name in g. A file without its ground is an error that
// names the file.
func measureIt(d *data, kind string) (*measurement, error) {
	built, err := files(filepath.Join(d.where, "out", d.version, "f", kind+"-*.bin"))
	if err != nil {
		return nil, err
	}
	if len(built) == 0 {
		return nil, fmt.Errorf("no file of %s in f", kind)
	}

	m := &measurement{kind: kind, files: len(built), low: math.MaxInt32, high: math.MinInt32}
	groundFiles := make([]string, 0, len(built))
	for _, b := range built {
		seed, err := seedOf(b)
		if err != nil {
			return nil, err
		}
		name, ok := kindOfName(b)
		if !ok {
			return nil, fmt.Errorf("%s names no kind", filepath.Base(b))
		}
		one, err := groundFile(d.where, d.version, name, seed)
		if err != nil {
			return nil, err
		}
		groundFiles = append(groundFiles, one)
	}
	ground, at, err := groundChunks(groundFiles)
	if err != nil {
		return nil, err
	}

	for _, b := range built {
		after, err := oracle.ReadChunks(b)
		if err != nil {
			return nil, err
		}
		for _, c := range after {
			if !at[[2]int32{c.X, c.Z}] {
				return nil, fmt.Errorf("%s has a chunk at %d %d that the ground has not", filepath.Base(b), c.X, c.Z)
			}
		}
		m.chunks += len(after)

		found := measure.Compare(ground, after)
		m.changes = append(m.changes, found...)
		for _, c := range found {
			m.low, m.high = min(m.low, c.Y), max(m.high, c.Y)
		}
	}
	if len(m.changes) > 0 {
		m.middle = m.low + (m.high-m.low)/2
	}
	return m, nil
}

// seedOf gives the number behind the last - of a file of a kind.
func seedOf(path string) (int, error) {
	name := filepath.Base(path)
	cut, number := strings.LastIndexByte(name, '-'), ""
	if cut >= 0 {
		number = name[cut+1:]
	}
	seed, err := strconv.Atoi(strings.TrimSuffix(number, ".bin"))
	if cut < 0 || err != nil {
		return 0, fmt.Errorf("%s names no number", name)
	}
	return seed, nil
}

// pairCounts counts the pairs of states of changes, most often first.
func pairCounts(changes []measure.Change) []measure.Pair {
	counts := map[uint32]int{}
	for _, c := range changes {
		counts[uint32(c.From)<<16|uint32(c.To)]++
	}
	pairs := make([]measure.Pair, 0, len(counts))
	for key, count := range counts {
		pairs = append(pairs, measure.Pair{From: uint16(key >> 16), To: uint16(key), Count: count})
	}
	sort.Slice(pairs, func(a, b int) bool { return moreCommon(pairs[a], pairs[b]) })
	return pairs
}

// moreCommon holds that a pair comes before another when it occurs more often,
// and then by the states.
func moreCommon(a, b measure.Pair) bool {
	if a.Count != b.Count {
		return a.Count > b.Count
	}
	if a.From != b.From {
		return a.From < b.From
	}
	return a.To < b.To
}

// mostSamples is the number of groups of a kind below which the section says
// that more samples are needed.
const mostSamples = 20

// section writes the part of the survey of one kind: what was counted, and
// nothing else.
func (d *data) section(m *measurement, reach, show int, out io.Writer) error {
	groups := measure.Groups(m.changes, int32(reach))
	pairs := pairCounts(m.changes)

	sums := make([]measure.Summary, len(groups))
	for i, g := range groups {
		sums[i] = measure.Summarise(g)
	}
	say := func(format string, a ...any) { fmt.Fprintf(out, format+"\n", a...) }

	say("== %s", m.kind)
	say("chunks compared: %d (of %d files)", m.chunks, m.files)
	say("changes: %d", len(m.changes))
	say("groups: %d (two changes are in one group when a chain of them links, each step at most %d apart)", len(groups), reach)
	if len(m.changes) == 0 {
		say("no change at all in the chunks")
	}
	if len(groups) < mostSamples {
		say("more samples are needed")
	}

	say("")
	say("features of the biomes of the pack %s:", d.packAt)
	for _, f := range d.pack {
		say("  %s: %s", f.Name, f.Type)
	}
	if len(d.pack) == 0 {
		say("  none")
	}

	say("")
	say("pairs of states, the %d most common of %d:", min(12, len(pairs)), len(pairs))
	for _, p := range pairs[:min(12, len(pairs))] {
		say("  %-46s -> %-46s %8d %6.2f%%", name(d.palette, p.From), name(d.palette, p.To), p.Count, 100*float64(p.Count)/float64(len(m.changes)))
	}

	say("")
	if len(m.changes) == 0 {
		say("no height of a change")
	} else {
		say("height of a change: lowest %d, middle %d, highest %d", m.low, m.middle, m.high)
	}
	say("")
	say("%-8s %10s %10s %10s %10s %10s", "", "0%", "25%", "50%", "75%", "100%")
	rows := []struct {
		name  string
		value []int
	}{
		{"size", sizes(sums)}, {"width", boxes(sums, func(b measure.Box) int { return int(b.Width()) })},
		{"height", boxes(sums, func(b measure.Box) int { return int(b.Height()) })},
		{"depth", boxes(sums, func(b measure.Box) int { return int(b.Depth()) })},
	}
	for _, r := range rows {
		say("%-8s %10d %10d %10d %10d %10d", r.name, quantile(r.value, 0), quantile(r.value, 25), quantile(r.value, 50), quantile(r.value, 75), quantile(r.value, 100))
	}

	for i := range groups[:min(show, len(groups))] {
		picture(out, d.palette, i, groups[i], sums[i])
	}
	say("")
	return nil
}

// picture writes one group as a cut: the layers in the middle of it are cut
// away when it is higher than cutLines, and a line says so.
func picture(out io.Writer, palette *oracle.Palette, i int, group []measure.Change, s measure.Summary) {
	const cutLines = 40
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

	// the whole picture first, then the layers of it that stay
	type layer struct {
		y    int32
		line []byte
	}
	var all []layer
	for y := b.MinY; y <= b.MaxY; y++ {
		line := make([]byte, 0, w)
		for z := b.MinZ; z <= b.MaxZ; z++ {
			for x := b.MinX; x <= b.MaxX; x++ {
				k := seen[int(y-b.MinY)*w*d+int(z-b.MinZ)*w+int(x-b.MinX)]
				if k == 0 {
					line = append(line, '.')
					continue
				}
				line = append(line, marks[(int(k)-1)%len(marks)])
			}
		}
		all = append(all, layer{y: y, line: line})
	}
	// the layers that stay: half of them at the bottom and half at the top, and
	// a layer of the cut is not shown, so that the line about the cut stays within
	// the cutLines
	cut := all
	if n := len(all); n > cutLines {
		half := cutLines / 2
		cut = make([]layer, 0, cutLines-1)
		cut = append(cut, all[:half-1]...)
		cut = append(cut, all[n-half:]...)
	}

	say := func(format string, a ...any) { fmt.Fprintf(out, format+"\n", a...) }
	say("")
	say("group %d: %d changes, %dx%dx%d at %d %d .. %d %d .. %d %d",
		i+1, s.Count, w, h, d, b.MinX, b.MinY, b.MaxX, b.MaxY, b.MinZ, b.MaxZ)
	for _, p := range s.Pairs {
		mark := byte('.')
		if k := pair[uint32(p.From)<<16|uint32(p.To)]; k > 0 && int(k)-1 < len(marks) {
			mark = marks[k-1]
		}
		say("  %c %s -> %s", mark, name(palette, p.From), name(palette, p.To))
	}
	say("  %s", strings.Repeat("+", w))
	for k, l := range cut {
		if k > 0 && cut[k-1].y+1 != l.y {
			say("  --- %d layers cut away, y=%d .. y=%d", int(l.y-cut[k-1].y-1), cut[k-1].y+1, int(l.y)-1)
			continue
		}
		say("y=%d", l.y)
		say(" %s", l.line)
	}
}

// sizes returns how many changes each group holds.
func sizes(sums []measure.Summary) []int {
	out := make([]int, len(sums))
	for i, s := range sums {
		out[i] = s.Count
	}
	return out
}

// boxes returns one measure of the box of each group.
func boxes(sums []measure.Summary, of func(measure.Box) int) []int {
	out := make([]int, len(sums))
	for i, s := range sums {
		out[i] = of(s.Box)
	}
	return out
}

// kinds lists every kind the game made chunks of: the name of each file of f
// without the number and the ending.
func kinds(where, version string) ([]string, error) {
	found, err := files(filepath.Join(where, "out", version, "f", "*.bin"))
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, path := range found {
		kind, ok := kindOfName(path)
		if !ok {
			return nil, fmt.Errorf("%s names no kind", filepath.Base(path))
		}
		if seen[kind] {
			continue
		}
		seen[kind] = true
		out = append(out, kind)
	}
	sort.Strings(out)
	return out, nil
}

// surveyKind writes the sections of the whole survey, one after another, into
// the file the name gives, or into the output when it is empty.
func surveyKind(reach, show int, path string) error {
	out := os.Stdout
	if path != "" {
		file, err := os.Create(path)
		if err != nil {
			return err
		}
		defer file.Close()
		out = file
	}
	where := os.Getenv("GOPHER_WORLDGEN_ORACLE")
	if where == "" {
		return fmt.Errorf("GOPHER_WORLDGEN_ORACLE is not set")
	}
	version, err := versionOf(where)
	if err != nil {
		return err
	}
	list, err := kinds(where, version)
	if err != nil {
		return err
	}
	for _, kind := range list {
		one, err := open(kind)
		if err != nil {
			return err
		}
		m, err := measureIt(one, kind)
		if err != nil {
			return err
		}
		if err := one.section(m, reach, show, out); err != nil {
			return err
		}
	}
	return nil
}

func run(kind string, reach, show int) error {
	d, err := open(kind)
	if err != nil {
		return err
	}
	m, err := measureIt(d, kind)
	if err != nil {
		return err
	}

	fmt.Printf("%s: %d files, %d chunks compared, %d changes\n", kind, m.files, m.chunks, len(m.changes))
	if len(m.changes) == 0 {
		return nil
	}

	fmt.Println()
	pairs := pairCounts(m.changes)
	fmt.Printf("pairs of states, the %d most common of %d:\n", min(30, len(pairs)), len(pairs))
	for _, p := range pairs[:min(30, len(pairs))] {
		fmt.Printf("  %-46s -> %-46s %8d %6.2f%%\n", name(d.palette, p.From), name(d.palette, p.To), p.Count, 100*float64(p.Count)/float64(len(m.changes)))
	}

	fmt.Println()
	fmt.Println("changes by height, in steps of 8:")
	perBand, bands := heightBands(m.changes)
	for b := bands[0]; b <= bands[1]; b++ {
		count := perBand[b]
		fmt.Printf("  %6d..%-6d %8d %s\n", b*8, b*8+7, count, strings.Repeat("#", min(60, count/1000)))
	}

	groups := measure.Groups(m.changes, int32(reach))
	fmt.Println()
	fmt.Printf("groups: %d\n", len(groups))
	sums := make([]measure.Summary, len(groups))
	for i, g := range groups {
		sums[i] = measure.Summarise(g)
	}
	fmt.Println()
	fmt.Printf("%-8s %10s %10s %10s %10s %10s\n", "", "0%", "25%", "50%", "75%", "100%")
	rows := []struct {
		name  string
		value []int
	}{
		{"size", sizes(sums)}, {"width", boxes(sums, func(b measure.Box) int { return int(b.Width()) })},
		{"height", boxes(sums, func(b measure.Box) int { return int(b.Height()) })},
		{"depth", boxes(sums, func(b measure.Box) int { return int(b.Depth()) })},
	}
	for _, r := range rows {
		fmt.Printf("%-8s %10d %10d %10d %10d %10d\n", r.name, quantile(r.value, 0), quantile(r.value, 25), quantile(r.value, 50), quantile(r.value, 75), quantile(r.value, 100))
	}

	for i := range groups[:min(show, len(groups))] {
		draw(d.palette, i, groups[i], sums[i])
	}
	return nil
}

// heightBands counts the changes in steps of 8 heights and gives the band of
// the lowest and of the highest change.
func heightBands(changes []measure.Change) (map[int32]int, [2]int32) {
	perBand := map[int32]int{}
	bands := [2]int32{math.MaxInt32, math.MinInt32}
	for _, c := range changes {
		band := floorDiv(c.Y, 8)
		perBand[band]++
		bands[0], bands[1] = min(bands[0], band), max(bands[1], band)
	}
	return perBand, bands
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

// packFeature is one feature of the biomes of a pack: its name and its type.
type packFeature struct {
	Name string // the name of the placed feature, or of the feature itself
	Type string // the type of its feature, as the JSON says it
}

// inlineType says that a feature was written into the placed feature instead of
// being named there.
const inlineType = " (written into the placed feature)"

// packFeatures gives every feature of the biomes of a pack, each once with the
// type of its feature, by the name of the placed feature. The folder holds the
// pack of the kind: its data/minecraft/worldgen/biome are the biomes, whose
// field features lists steps of names of placed features; the folder of the
// version holds the placed features, whose field feature names a feature, and
// the features themselves, whose field type is the type. A feature that is
// written into the placed feature instead of being named there has its type
// from there. A folder that holds nothing is no error.
func packFeatures(pack, version string) ([]packFeature, error) {
	names, err := placedNames(filepath.Join(pack, "data", "minecraft", "worldgen", "biome"))
	if err != nil {
		return nil, err
	}
	have := make(map[string]bool, len(names))
	ordered := make([]string, 0, len(names))
	for _, n := range names {
		if have[n] {
			continue
		}
		have[n], ordered = true, append(ordered, n)
	}
	sort.Strings(ordered)

	placed, err := placedFeatures(version)
	if err != nil {
		return nil, err
	}
	features, err := featureTypes(version)
	if err != nil {
		return nil, err
	}

	out := make([]packFeature, 0, len(ordered))
	for _, n := range ordered {
		inner, ok := placed[n]
		if !ok {
			return nil, fmt.Errorf("no placed feature %s in %s", n, version)
		}
		var typ string
		if feature, named := strings.CutPrefix(inner, placedWord); named {
			found, ok := features[feature]
			if !ok {
				return nil, fmt.Errorf("no feature %s in %s", feature, version)
			}
			typ = found
		} else { // the type of the feature that is written into the placed feature
			typ = strings.TrimPrefix(inner, inlineWord) + inlineType
		}
		out = append(out, packFeature{Name: n, Type: typ})
	}
	return out, nil
}

// placedNames returns the names of the placed features that the biomes of a
// folder name, in the order in which the steps of the biomes list them.
func placedNames(biomes string) ([]string, error) {
	found, err := jsonFiles(biomes)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, path := range found {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var j struct {
			Features [][]json.RawMessage `json:"features"`
		}
		if err := json.Unmarshal(raw, &j); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		for _, step := range j.Features {
			for _, name := range step {
				var n string
				if err := json.Unmarshal(name, &n); err != nil {
					return nil, fmt.Errorf("%s: %w", path, err)
				}
				out = append(out, n)
			}
		}
	}
	return out, nil
}

// placedWord and inlineWord say what is behind them: the name of a feature that
// the placed feature names, or the type of the feature that is written into it.
const (
	placedWord = "feature "
	inlineWord = "type "
)

// placedFeatures gives, by the name of a placed feature, what its field
// feature holds: the name of the feature it places, or the type of the feature
// that is written into it, each behind the word feature.
func placedFeatures(root string) (map[string]string, error) {
	found, err := jsonFiles(filepath.Join(root, "data/minecraft/worldgen/placed_feature"))
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(found))
	for _, path := range found {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var j struct {
			Feature json.RawMessage `json:"feature"`
		}
		if err := json.Unmarshal(raw, &j); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if len(j.Feature) == 0 {
			return nil, fmt.Errorf("%s names no feature", path)
		}
		var name string
		if err := json.Unmarshal(j.Feature, &name); err == nil {
			out[idOf(root, path)] = placedWord + name
			continue
		}
		var whole struct {
			Type json.RawMessage `json:"type"`
		}
		if err := json.Unmarshal(j.Feature, &whole); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		typ, err := typeName(whole.Type)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out[idOf(root, path)] = inlineWord + typ
	}
	return out, nil
}

// featureTypes gives the type of every feature of a folder, by its name.
func featureTypes(root string) (map[string]string, error) {
	found, err := jsonFiles(filepath.Join(root, "data/minecraft/worldgen/feature"))
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(found))
	for _, path := range found {
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var j struct {
			Type json.RawMessage `json:"type"`
		}
		if err := json.Unmarshal(raw, &j); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		typ, err := typeName(j.Type)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out[idOf(root, path)] = typ
	}
	return out, nil
}

// idOf names a JSON file of a pack: the folder after data is the namespace, the
// name of the file is the rest, and a : is between them. The folders in between
// are the folders of the data of the game, not part of a name.
func idOf(root, path string) string {
	folder := filepath.ToSlash(filepath.Dir(path))
	folder = strings.TrimPrefix(folder, filepath.ToSlash(root)+"/")
	folder = strings.TrimPrefix(folder, "data/")
	namespace, _, _ := strings.Cut(folder, "/")
	return namespace + ":" + strings.TrimSuffix(filepath.ToSlash(filepath.Base(path)), ".json")
}

// jsonFiles returns every JSON file of a folder, by its name. A folder that
// holds nothing is no error.
func jsonFiles(folder string) ([]string, error) {
	found, err := files(filepath.Join(folder, "*.json"))
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		if entries, err := os.ReadDir(folder); err == nil && len(entries) > 0 {
			return nil, fmt.Errorf("no JSON in %s, which holds %d files", folder, len(entries))
		} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	return found, nil
}

// baseName is the name of a JSON file without its ending.
func baseName(path string) string {
	return strings.TrimSuffix(filepath.Base(path), ".json")
}

// typeName gives the type of a feature as it lies in the JSON: a name, or the
// name with its properties, one property per line.
func typeName(raw json.RawMessage) (string, error) {
	var id string
	if json.Unmarshal(raw, &id) == nil {
		return id, nil
	}
	var props map[string]json.RawMessage
	if json.Unmarshal(raw, &props) == nil {
		keys := make([]string, 0, len(props))
		for k := range props {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var s strings.Builder
		for _, k := range keys {
			fmt.Fprintf(&s, "%s: %s\n  ", k, oneLine(props[k]))
		}
		return s.String()[:s.Len()-2], nil
	}
	return string(raw), nil
}

// oneLine puts a value of a property in one line.
func oneLine(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return strings.Join(strings.Fields(string(raw)), " ")
}

// groundChunks returns every ground chunk of the files that are named, and the
// places they are at.
func groundChunks(paths []string) ([]*oracle.Chunk, map[[2]int32]bool, error) {
	var (
		all []*oracle.Chunk
		at  = map[[2]int32]bool{}
	)
	for _, f := range paths {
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

// states reads the states of a version.
func states(path string) (*oracle.Palette, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	return oracle.ReadStates(path)
}

// versionOf gives the one version folder of the output of the oracle.
func versionOf(where string) (string, error) {
	found, err := os.ReadDir(filepath.Join(where, "out"))
	if err != nil {
		return "", err
	}
	names := make([]string, 0, len(found))
	for _, d := range found {
		if d.IsDir() {
			names = append(names, d.Name())
		}
	}
	if len(names) != 1 {
		return "", fmt.Errorf("the output of %s holds %d versions, %v; one is needed", where, len(names), names)
	}
	return names[0], nil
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
