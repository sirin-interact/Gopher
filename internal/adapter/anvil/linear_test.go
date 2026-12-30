package anvil

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

// linearFile writes chunks as the description of the format says.
func linearFile(tb testing.TB, name string, version byte, chunks map[int]string, times map[int]uint32) {
	tb.Helper()
	var sizes, all []byte
	for i := range perRegion {
		sizes = binary.BigEndian.AppendUint32(sizes, uint32(len(chunks[i])))
		sizes = binary.BigEndian.AppendUint32(sizes, times[i])
		all = append(all, chunks[i]...)
	}
	w, err := zstd.NewWriter(nil)
	if err != nil {
		tb.Fatal(err)
	}
	stream := w.EncodeAll(append(sizes, all...), nil)
	b := binary.BigEndian.AppendUint64(nil, linearMark)
	b = binary.BigEndian.AppendUint64(append(b, version), 5)
	b = binary.BigEndian.AppendUint16(append(b, 6), uint16(len(chunks)))
	b = binary.BigEndian.AppendUint32(b, uint32(len(stream)))
	b = append(append(b, make([]byte, 8)...), stream...)
	b = binary.BigEndian.AppendUint64(b, linearMark)
	if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o755), os.WriteFile(name, b, 0o644)); err != nil {
		tb.Fatal(err)
	}
}

// gridFile writes chunks in the second kind, with side streams on a side.
func gridFile(tb testing.TB, name string, side int, chunks map[int]string, times map[int]uint32) {
	tb.Helper()
	w, err := zstd.NewWriter(nil)
	if err != nil {
		tb.Fatal(err)
	}
	b := binary.BigEndian.AppendUint64(nil, linearMark)
	b = append(binary.BigEndian.AppendUint64(append(b, 3), 5), byte(side))
	b = append(b, make([]byte, 4+4+128)...)
	b = append(append(append(b, 4), "size"...), 0, 0, 0, 9, 0) // one feature
	var streams []byte
	width := 32 / side
	for gx := range side {
		for gz := range side {
			var raw []byte
			for x := range width {
				for z := range width {
					i := gx*width + x + (gz*width+z)*32
					size := len(chunks[i])
					if size > 0 {
						size += 8
					}
					raw = binary.BigEndian.AppendUint32(raw, uint32(size))
					raw = append(binary.BigEndian.AppendUint64(raw, uint64(times[i])), chunks[i]...)
				}
			}
			stream := w.EncodeAll(raw, nil)
			b = append(binary.BigEndian.AppendUint32(b, uint32(len(stream))), 6)
			b = binary.BigEndian.AppendUint64(b, xxh64(stream))
			streams = append(streams, stream...)
		}
	}
	b = binary.BigEndian.AppendUint64(append(b, streams...), linearMark)
	if err := os.WriteFile(name, b, 0o644); err != nil {
		tb.Fatal(err)
	}
}

func TestXXH64(t *testing.T) {
	for in, want := range map[string]uint64{
		"": 0xef46db3751d8e999, "a": 0xd24ec4f1a98c6e5b, "abc": 0x44bc2cf5ad770999,
		"Nobody inspects the spammish repetition": 0xfbcea83c8a378bf1,
	} {
		if got := xxh64([]byte(in)); got != want {
			t.Errorf("%q: got %x instead of %x", in, got, want)
		}
	}
}

func chunkText(text string) string { return "\x0a\x00\x00" + text }

func readBack(t *testing.T, dir string, x, z int32, i int) (string, uint32) {
	t.Helper()
	r, err := openRegion(osDisk{}, dir, x, z, false, false)
	if err != nil {
		t.Fatal(err)
	}
	defer r.close()
	var stored, raw []byte
	kind, payload, err := r.read(i, &stored)
	if err != nil {
		t.Fatal(err)
	}
	if payload == nil {
		return "", 0
	}
	content, err := unpackChunk(kind, payload, &raw)
	if err != nil {
		t.Fatal(err)
	}
	return string(content), r.times[i]
}

func TestFromLinear(t *testing.T) {
	for version := range byte(7) {
		from, to := t.TempDir(), t.TempDir()
		name := filepath.Join(from, "r.-1.2.linear")
		noise := make([]byte, 2<<20) // does not become smaller, so it needs a file of its own
		for i := range noise {
			noise[i] = byte(i * i >> 7 * 31 >> 3)
		}
		chunks := map[int]string{0: chunkText("first"), 77: chunkText(strings.Repeat("large ", 1<<20)), 78: chunkText(string(noise)), 1023: chunkText("last")}
		times := map[int]uint32{0: 10, 77: 20, 78: 25, 1023: 30}
		if version == 0 {
			linearFile(t, name, 1, chunks, times)
		} else {
			gridFile(t, name, 1<<(version-1), chunks, times)
		}
		if known, err := KnownLinear(name); !known || err != nil {
			t.Fatalf("version %d is not known, %v", version, err)
		}
		if err := FromLinear(name, to); err != nil {
			t.Fatal(err)
		}
		for i, want := range chunks {
			if got, _ := readBack(t, to, -1, 2, i); got != want {
				t.Errorf("version %d: chunk %d has %d bytes instead of %d", version, i, len(got), len(want))
			}
		}
		if _, at := readBack(t, to, -1, 2, 1023); at != 30 {
			t.Errorf("the last chunk was saved at %d", at)
		}
		if got, _ := readBack(t, to, -1, 2, 500); got != "" {
			t.Errorf("a chunk that nobody saved is %q", got)
		}
	}
}

// TestFromLinearBesideAnvil: the server has changed its format and later went back for a while.
func TestFromLinearBesideAnvil(t *testing.T) {
	from, to := t.TempDir(), t.TempDir()
	r, err := openRegion(osDisk{}, from, 0, 0, false, true)
	if err != nil {
		t.Fatal(err)
	}
	var records []record
	for i := range 3 {
		records = append(records, record{index: i, kind: byte(Deflate), data: Deflate.compress(make([]byte, recordHead), []byte(chunkText(fmt.Sprintf("anvil %d", i))))})
	}
	if err := errors.Join(r.put(records), r.writeTable(sector, []uint32{100, 100, 100}, 0), r.close()); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(from, "r.0.0.mca"))
	if err != nil {
		t.Fatal(err)
	}
	linearFile(t, filepath.Join(from, "r.0.0.linear"), 1, map[int]string{1: chunkText("linear 1"), 2: chunkText("linear 2"), 3: chunkText("linear 3")}, map[int]uint32{1: 99, 2: 101, 3: 1})
	if err := FromLinear(filepath.Join(from, "r.0.0.linear"), to); err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"anvil 0", "anvil 1", "linear 2", "linear 3"} {
		if got, _ := readBack(t, to, 0, 0, i); got != chunkText(want) {
			t.Errorf("chunk %d is %q instead of %q", i, got, want)
		}
	}
	if after, err := os.ReadFile(filepath.Join(from, "r.0.0.mca")); err != nil || !bytes.Equal(before, after) {
		t.Errorf("the old file has changed, %v", err)
	}
}

func TestDamagedLinear(t *testing.T) {
	name := filepath.Join(t.TempDir(), "r.0.0.linear")
	linearFile(t, name, 1, map[int]string{1: chunkText(strings.Repeat("something ", 100))}, nil)
	good, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	later := bytes.Clone(good)
	later[8] = 4
	broken := bytes.Clone(good)
	broken[len(broken)/2] ^= 0xFF
	for what, content := range map[string][]byte{"cut": good[:len(good)-9], "short": good[:20], "broken": broken, "later version": later} {
		if err := os.WriteFile(name, content, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := FromLinear(name, t.TempDir()); !errors.Is(err, errDamaged) {
			t.Errorf("%s: got %v", what, err)
		}
		if known, err := KnownLinear(name); err != nil || known != (what == "cut" || what == "broken") {
			t.Errorf("%s: known is %v, %v", what, known, err)
		}
	}
	if err := os.WriteFile(name, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := FromLinear(name, t.TempDir()); err != nil {
		t.Errorf("an empty file: %v", err)
	}
}

// FuzzLinear makes files whose sums are right, whatever is in them.
func FuzzLinear(f *testing.F) {
	sizes := make([]byte, perRegion*linearEntry)
	sizes[3], sizes[linearEntry+3] = 5, 3
	f.Add(uint8(1), []byte{}, append(sizes, "abcdefgh"...))
	f.Add(uint8(32), []byte{4, 's', 'i', 'z', 'e', 0, 0, 0, 9, 0}, append([]byte{0, 0, 0, 11}, "12345678abc"...))
	f.Add(uint8(2), []byte{0}, make([]byte, gridChunk*perRegion))
	w, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithEncoderLevel(zstd.SpeedFastest))
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, side uint8, middle, raw []byte) {
		stream := w.EncodeAll(raw, nil)
		b := binary.BigEndian.AppendUint64(nil, linearMark)
		if side <= 1 {
			b = append(append(b, 1), make([]byte, linearHead-len(b)-1)...)
			b = append(b, stream...)
		} else {
			b = append(append(b, gridVersion), make([]byte, 8)...)
			b = append(append(b, side), make([]byte, gridHead-gridSize-1+gridBits)...)
			b = append(b, middle...)
			var streams []byte
			for range min(int(side)*int(side), perRegion) {
				b = append(binary.BigEndian.AppendUint32(b, uint32(len(stream))), 1)
				b = binary.BigEndian.AppendUint64(b, xxh64(stream))
				streams = append(streams, stream...)
			}
			b = append(b, streams...)
		}
		r, err := readLinear(binary.BigEndian.AppendUint64(b, linearMark))
		if err != nil {
			if !errors.Is(err, errDamaged) {
				t.Error(err)
			}
			return
		}
		held := 0
		for _, c := range r.chunks {
			held += len(c)
		}
		if held > len(raw)*perRegion {
			t.Errorf("%d bytes of chunks out of %d", held, len(raw))
		}
	})
}
