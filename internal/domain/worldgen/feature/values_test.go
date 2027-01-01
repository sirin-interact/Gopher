package feature

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// provKind names the kind of a proof file, and reports whether it is one we test.
func provKind(file string) (kind string, base string, ok bool) {
	base = strings.TrimSuffix(file, ".json")
	if kind, _, found := strings.Cut(base, "-"); found {
		switch kind {
		case "int", "float", "height":
			return kind, base, kind != "int" || base != "int-trapbig"
		}
	}
	if strings.HasPrefix(base, "tz") {
		return "int", base, true
	}
	return "", base, false
}

// TestValuesLikeTheGame replays the lines the game wrote for every shape of numbers.
func TestValuesLikeTheGame(t *testing.T) {
	dir := oracle.Dir(t)
	folder := filepath.Join(dir, "df", "prov")

	files, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	compared := 0
	for _, file := range files {
		kind, base, ok := provKind(file.Name())
		if !ok {
			continue
		}
		compared++
		t.Run(base, func(t *testing.T) { replay(t, kind, filepath.Join(folder, file.Name()), base) })
	}
	if compared < 24 {
		t.Errorf("compared %d shapes, and there are at least 24", compared)
	}
}

// replay draws what the game drew, one number after the other, and stops at the first that differs.
func replay(t *testing.T, kind, file, base string) {
	t.Helper()

	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	want := oracle.Lines(t, filepath.Join("out", "26.4.1", "prov", base+".txt"))
	if len(want) < 2 {
		t.Fatalf("%s: the game wrote %d lines", base, len(want))
	}

	r := random.NewXoroshiro(1234)
	a := &Area{Bottom: -64, Top: 320, Roof: 320, SeaLevel: 63}

	var draw func(r random.Source) string
	switch kind {
	case "int":
		v, err := readInts(raw)
		if err != nil {
			t.Fatal(err)
		}
		draw = func(r random.Source) string { return strconv.FormatInt(int64(v.draw(r)), 10) }
	case "float":
		v, err := readFloats(raw)
		if err != nil {
			t.Fatal(err)
		}
		draw = func(r random.Source) string { return strconv.FormatUint(uint64(math.Float32bits(v.draw(r))), 16) }
	case "height":
		v, err := readHeights(raw)
		if err != nil {
			t.Fatal(err)
		}
		draw = func(r random.Source) string { return strconv.FormatInt(int64(v.draw(r, a)), 10) }
	default:
		t.Fatalf("%s is no kind of numbers", kind)
	}

	for i, line := range want[:len(want)-1] {
		if got := draw(r); got != line {
			t.Fatalf("line %d: want %s, got %s", i+1, line, got)
		}
	}
	if next := "next " + strconv.FormatInt(r.Long(), 10); want[len(want)-1] != next {
		t.Fatalf("the last line: want %s, got %s", want[len(want)-1], next)
	}
}

// TestValuesMistakes reports what this package cannot read.
func TestValuesMistakes(t *testing.T) {
	readers := map[string]func(raw json.RawMessage) error{
		"int":    func(raw json.RawMessage) error { _, err := readInts(raw); return err },
		"float":  func(raw json.RawMessage) error { _, err := readFloats(raw); return err },
		"height": func(raw json.RawMessage) error { _, err := readHeights(raw); return err },
		"anchor": func(raw json.RawMessage) error { _, err := readAnchor(raw); return err },
	}
	// A type nobody has, and a type with a field nobody can do without.
	for _, raw := range []string{`{"type":"nope"}`, `{"type":"uniform","min_inclusive":1}`, `[1,2]`, `"three"`} {
		for what, read := range readers {
			err := read(json.RawMessage(raw))
			if err == nil {
				t.Errorf("%s read as %s, and it should be a mistake", raw, what)
			} else if strings.HasPrefix(raw, `{"type":"nope"`) && !errors.Is(err, ErrUnsupported) {
				t.Errorf("%s read as %s gave %v, and an unknown type is %s", raw, what, err, ErrUnsupported)
			}
		}
	}

	// A range without a number leaves the land to the other generator, which only happens for ErrUnsupported.
	for what, raw := range map[string]string{
		"int":   `{"type":"uniform","min_inclusive":6,"max_inclusive":4}`,
		"float": `{"type":"uniform","min_inclusive":6,"max_exclusive":4}`,
	} {
		if err := readers[what](json.RawMessage(raw)); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s read as %s gave %v, want %v", raw, what, err, ErrUnsupported)
		}
	}

	// The methods on object take a field and keep its mistake.
	fields := map[string]func(o *object){
		"ints":    func(o *object) { o.ints("x") },
		"floats":  func(o *object) { o.floats("x") },
		"heights": func(o *object) { o.heights("x") },
		"anchor":  func(o *object) { o.anchor("x") },
	}
	for _, raw := range []string{`{"x":{"type":"nope"}}`, `{"x":{"type":"uniform","min_inclusive":1}}`} {
		for what, read := range fields {
			o := open(json.RawMessage(raw), "")
			read(o)
			if err := o.end(); err == nil {
				t.Errorf("%s read as %s, and it should be a mistake", raw, what)
			}
		}
	}
}

// TestAnchor measures the four forms against an area.
func TestAnchor(t *testing.T) {
	a := &Area{Bottom: -64, Top: 320, Roof: 320, SeaLevel: 63}
	for _, c := range []struct {
		kind  string
		value int32
		in    int32
	}{
		{"absolute", 12, 12},
		{"above_bottom", 6, -58},
		{"below_top", 8, 311},
		{"relative_to_sea_level", 3, 66},
	} {
		at, err := readAnchor(json.RawMessage(`{"` + c.kind + `": ` + strconv.Itoa(int(c.value)) + `}`))
		if err != nil {
			t.Error(c.kind, err)
		}
		if got := at.in(a); got != c.in {
			t.Errorf("the anchor %s: got %d, want %d", c.kind, got, c.in)
		}
	}
}
