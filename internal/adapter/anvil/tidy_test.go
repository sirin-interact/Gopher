package anvil

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func TestTidy(t *testing.T) {
	dir := t.TempDir()
	r, err := openRegion(osDisk{}, dir, 1, -2, false, true)
	must(t, err)
	content := func(i, size int) []byte { return bytes.Repeat([]byte{byte(i)}, size) }
	want := map[int][]byte{}
	for round := range 3 {
		for i := range 40 {
			want[i*7] = content(i+round, 3000*(i%5+round)+1)
			must(t, r.put([]record{{index: i * 7, kind: 3, data: append(make([]byte, recordHead), want[i*7]...)}}))
		}
	}
	must(t, r.put([]record{{index: 7}}))
	delete(want, 7)
	large := content(9, mostParts*sector)
	want[1000] = large
	must(t, r.put([]record{{index: 1000, kind: 3, data: append(make([]byte, recordHead), large...)}}))
	times := r.times
	must(t, r.close())
	before, err := os.Stat(r.name())
	must(t, err)
	saved, err := Tidy(r.name())
	must(t, err)
	after, err := os.Stat(r.name())
	must(t, err)
	if saved < 1<<14 || before.Size()-after.Size() != saved {
		t.Errorf("%d bytes are now %d, and %d are said to be saved", before.Size(), after.Size(), saved)
	}
	if r, err = openRegion(osDisk{}, dir, 1, -2, false, false); err != nil {
		t.Fatal(err)
	}
	var buf []byte
	for i := range perRegion {
		if _, got, err := r.read(i, &buf); err != nil || !bytes.Equal(got, want[i]) {
			t.Errorf("chunk %d has %d bytes instead of %d, %v", i, len(got), len(want[i]), err)
		}
	}
	if r.times != times {
		t.Error("the times have changed")
	}
	must(t, r.close())
	if again, err := Tidy(r.name()); err != nil || again != 0 {
		t.Errorf("the second time saves %d, %v", again, err)
	}

	broken, err := os.ReadFile(r.name())
	must(t, err)
	binary.BigEndian.PutUint32(broken[4*21:], 9999<<8|1)
	must(t, os.WriteFile(r.name(), append(broken, make([]byte, 1<<20)...), 0o644))
	if _, err := Tidy(r.name()); err == nil {
		t.Error("a damaged file was written anew")
	}
	if now, err := os.Stat(r.name()); err != nil || now.Size() != int64(len(broken)+1<<20) {
		t.Errorf("a damaged file has changed, %v", err)
	}
	must(t, os.WriteFile(filepath.Join(dir, "r.1.-2.mca.tmp"), nil, 0o644))
	if files, err := RegionFiles(dir); err != nil || len(files) != 1 || files[[2]int32{1, -2}] != "r.1.-2.mca" {
		t.Errorf("the files are %v, %v", files, err)
	}
}
