package oracle

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

// seals are some seals with the shapes that matter: several areas, one of them empty, and hashes at the ends of the range.
func seals() []Seal {
	return []Seal{
		{Dimension: "minecraft:the_end", Seed: 1234, Structures: true, Areas: []Area{
			{Chunks: []Sealed{{X: 0, Z: 0, Hash: 14695981039346656037}, {X: -1, Z: 7, Hash: 18446744073709551615}}},
			{Name: "sets/end_s21-end_city-1.-2", Biomes: 7, Chunks: []Sealed{{X: 2147483647, Z: -2147483648, Hash: 4269565106663473405}}},
		}},
		{Dimension: "minecraft:the_nether", Seed: -5, Structures: false, Bare: true, Areas: []Area{
			{Things: 18446744073709551615, Chunks: []Sealed{{X: 30000000, Z: -40000000, Hash: 590684067820433389}}},
		}},
	}
}

// TestSealsAreTheSameAfterAWriteAndARead makes seals, writes them and reads them back.
func TestSealsAreTheSameAfterAWriteAndARead(t *testing.T) {
	want := seals()
	var buf bytes.Buffer
	if err := WriteSeals(&buf, want); err != nil {
		t.Fatal(err)
	}
	got, err := ReadSeals(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("%d seals came back, %d went in", len(got), len(want))
	}
	for i := range want {
		if got[i].Dimension != want[i].Dimension || got[i].Seed != want[i].Seed || got[i].Structures != want[i].Structures || got[i].Bare != want[i].Bare {
			t.Errorf("seal %d is %+v, want %+v", i, got[i], want[i])
			continue
		}
		if len(got[i].Areas) != len(want[i].Areas) {
			t.Errorf("seal %d has %d areas, want %d", i, len(got[i].Areas), len(want[i].Areas))
			continue
		}
		for a := range want[i].Areas {
			if !equal(got[i].Areas[a], want[i].Areas[a]) {
				t.Errorf("seal %d area %d is %v, want %v", i, a, got[i].Areas[a], want[i].Areas[a])
			}
		}
	}
}

func equal(a, b Area) bool {
	return a.Name == b.Name && a.Biomes == b.Biomes && a.Things == b.Things && slices.Equal(a.Chunks, b.Chunks)
}

// TestReadSealsIsReadable shows that a written seal is plain text: a line per chunk, with the hash in hexadecimal.
func TestReadSealsIsReadable(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteSeals(&buf, []Seal{{Dimension: "minecraft:the_end", Seed: 1234, Structures: true, Areas: []Area{{Chunks: []Sealed{{X: -1, Z: 2, Hash: 4269565106663473405}}}}}}); err != nil {
		t.Fatal(err)
	}
	z, err := readGzip(&buf)
	if err != nil {
		t.Fatal(err)
	}
	want := "seal minecraft:the_end 1234 true\narea\n-1 2 " + fmt.Sprintf("%x", 4269565106663473405) + "\n"
	if z != want {
		t.Errorf("the file is %q, want %q", z, want)
	}
}

// gunzip gzips plain text so that it can be given to ReadSeals.
func gunzip(tb testing.TB, text string) io.Reader {
	tb.Helper()
	var buf bytes.Buffer
	z := gzip.NewWriter(&buf)
	if _, err := z.Write([]byte(text)); err != nil {
		tb.Fatal(err)
	}
	if err := z.Close(); err != nil {
		tb.Fatal(err)
	}
	return bytes.NewReader(buf.Bytes())
}

// readGzip reads what was written, as plain text.
func readGzip(w *bytes.Buffer) (string, error) {
	z, err := gzip.NewReader(bytes.NewReader(w.Bytes()))
	if err != nil {
		return "", err
	}
	defer z.Close()
	var b bytes.Buffer
	if _, err := b.ReadFrom(z); err != nil {
		return "", err
	}
	return b.String(), nil
}

// TestSealFilesAreRead shows the errors of files that are not seals, with the line they were found on.
func TestSealFilesAreRead(t *testing.T) {
	bad := map[string]string{
		"1 2 3":                                           "line 1",
		"seal the_end":                                    "line 1",
		"seal the_end seven true":                         "line 1",
		"seal the_end 1234 sometimes":                     "line 1",
		"area":                                            "line 1",
		"seal the_end 1234 true\narea\n":                  "empty area",
		"seal the_end 1234 true\narea\nx 0 1":             "line 3",
		"seal the_end 1234 true\narea\n0 0 zz":            "line 3",
		"seal the_end 1234 true\n":                        "has no area",
		"seal the_end 1234 true\narea\n0 0":               "line 3",
		"seal the_end 1234 true dry":                      "line 1",
		"seal the_end 1234 true\nbiomes 1":                "line 2",
		"seal the_end 1234 true\narea a\n0 0 1\nthings 1": "line 4",
		"seal the_end 1234 true\narea a\nthings x":        "line 3",
	}
	for text, want := range bad {
		got, err := ReadSeals(gunzip(t, text))
		if err == nil {
			t.Errorf("%q gives %v and no error", text, got)
			continue
		}
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q gives %v, want it to say %q", text, err, want)
		}
	}
}

// TestEmptySealFile reads a file that holds nothing.
func TestEmptySealFile(t *testing.T) {
	for _, text := range []string{"", "\n\n", "# nothing yet\n"} {
		got, err := ReadSeals(gunzip(t, text))
		if err != nil {
			t.Errorf("%q gives %v", text, err)
		} else if len(got) != 0 {
			t.Errorf("%q gives %v, want nothing", text, got)
		}
	}
	if _, err := ReadSeals(bytes.NewReader([]byte("not gzip at all"))); err == nil {
		t.Error("a file that is not gzipped gives no error")
	}
}

// TestHashIsKnown checks Hash against the values that the definition of FNV-1a of 64 bits gives for a few states: the hash of
// nothing is the start of it, and every byte is mixed in with the step, the low byte of a state first.
func TestHashIsKnown(t *testing.T) {
	for _, c := range []struct {
		states []uint16
		want   uint64
	}{
		{nil, 14695981039346656037},
		{[]uint16{}, 14695981039346656037},
		{[]uint16{0}, 590684067820433389},
		{[]uint16{1}, 589727492704079044},
		{[]uint16{1, 2}, 12479921481467174326},
		{[]uint16{1, 2, 3}, 4269565106663473405},
		{[]uint16{0xffff}, 763862646787557219},
	} {
		if got := Hash(c.states); got != c.want {
			t.Errorf("Hash(%v) is %x, want %x", c.states, got, c.want)
		}
	}
}

// TestHashTakesNoMemory measures the hash of a chunk, which runs once per chunk and may take nothing.
func TestHashTakesNoMemory(t *testing.T) {
	states := make([]uint16, 4096*16)
	for i := range states {
		states[i] = uint16(i)
	}
	if n := testing.AllocsPerRun(20, func() { _ = Hash(states) }); n != 0 {
		t.Errorf("the hash of a chunk of 16 sections took %v allocations", n)
	}
}

// BenchmarkHash measures the hash of one chunk of the game.
func BenchmarkHash(b *testing.B) {
	states := make([]uint16, 4096*16)
	for i := range states {
		states[i] = uint16(i * 7)
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = Hash(states)
	}
}
