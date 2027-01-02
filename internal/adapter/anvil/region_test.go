package anvil

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"maps"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// logDisk keeps files in memory and remembers every change.
type logDisk struct {
	files map[string][]byte
	log   []change
	fail  int // the change with this number and those after it fail, 0 for never
	blind error
	moved map[string]uint64 // added to the numbers of everything below a folder, as they are others in a copy
}

type change struct {
	name    string
	at      int64
	data    []byte
	sync    bool
	replace bool
	remove  bool
}

var errFull = errors.New("no space left")

func newLogDisk() *logDisk { return &logDisk{files: map[string][]byte{}} }

func (d *logDisk) add(c change) error {
	if d.fail > 0 {
		if d.fail--; d.fail == 0 {
			d.fail = -1
		}
	}
	if d.fail < 0 {
		if !c.sync && !c.remove && !c.replace { // half of it arrives
			c.data = c.data[:len(c.data)/2]
			d.log = append(d.log, c)
			c.apply(d.files)
		}
		return errFull
	}
	d.log = append(d.log, c)
	c.apply(d.files)
	return nil
}

func (c change) apply(files map[string][]byte) {
	switch {
	case c.sync:
	case c.remove:
		delete(files, c.name)
	case c.replace:
		files[c.name] = c.data
	default:
		b := files[c.name]
		if grow := int(c.at) + len(c.data) - len(b); grow > 0 {
			b = append(slices.Clone(b), make([]byte, grow)...)
		} else {
			b = slices.Clone(b)
		}
		copy(b[c.at:], c.data)
		files[c.name] = b
	}
}

func (d *logDisk) open(name string, create bool) (file, int64, error) {
	b, ok := d.files[name]
	if !ok {
		if !create {
			return nil, 0, fs.ErrNotExist
		}
		d.files[name] = nil
	}
	return logFile{d, name}, int64(len(b)), nil
}

func (d *logDisk) read(name string) ([]byte, error) {
	b, ok := d.files[name]
	if !ok {
		return nil, fs.ErrNotExist
	}
	return b, nil
}

func (d *logDisk) replace(name string, data []byte, _ bool) error {
	return d.add(change{name: name, data: slices.Clone(data), replace: true})
}

func (d *logDisk) remove(name string) error { return d.add(change{name: name, remove: true}) }

func (*logDisk) mkdir(string) error { return nil }

func (d *logDisk) number(name string) (uint64, error) {
	if _, ok := d.files[name]; !ok && filepath.Ext(name) != "" {
		return 0, nil
	}
	h := fnv.New64a()
	_, _ = io.WriteString(h, name)
	n := h.Sum64()
	for folder, more := range d.moved {
		if strings.HasPrefix(name, folder) {
			n += more
		}
	}
	return n, nil
}

func (d *logDisk) list(dir string) (names []string, err error) {
	for name := range d.files {
		if filepath.Dir(name) == filepath.Clean(dir) {
			names = append(names, filepath.Base(name))
		}
	}
	return names, d.blind
}

type logFile struct {
	disk *logDisk
	name string
}

func (f logFile) ReadAt(p []byte, at int64) (int, error) {
	b := f.disk.files[f.name]
	if at >= int64(len(b)) {
		return 0, io.EOF
	}
	n := copy(p, b[at:])
	if n < len(p) {
		return n, io.EOF
	}
	return n, nil
}

func (f logFile) WriteAt(p []byte, at int64) (int, error) {
	if err := f.disk.add(change{name: f.name, at: at, data: slices.Clone(p)}); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (f logFile) Sync() error { return f.disk.add(change{name: f.name, sync: true}) }
func (logFile) Close() error  { return nil }

const chunksInUse = 24

// save is one call of put: the content of every chunk before and after, and how much had been written.
type save struct {
	before, after map[int][]byte
	first, last   int // changes made by it
}

// randomSaves stores changing chunks. Some need a file of their own, some disappear.
func randomSaves(t *testing.T, d *logDisk, durable bool, rounds int) (saves []save) {
	rng := rand.New(rand.NewPCG(1, 2))
	r, err := openRegion(d, "region", 0, 0, durable, true)
	must(t, err)
	content := map[int][]byte{}
	for range rounds {
		s := save{before: maps.Clone(content), first: len(d.log)}
		var records []record
		some := 1 + rng.IntN(6)
		if rng.IntN(6) == 0 {
			some = chunksInUse // a large lot, as when the server stops
		}
		for _, i := range rng.Perm(chunksInUse)[:some] {
			size := 1 + rng.IntN(5*sector)
			switch rng.IntN(12) {
			case 0:
				size = mostParts*sector + rng.IntN(2*sector) - recordHead
			case 1:
				records = append(records, record{index: i})
				delete(content, i)
				continue
			}
			payload := make([]byte, size)
			for k := range payload[:min(size, 64)] {
				payload[k] = byte(rng.Uint32())
			}
			payload[0] = compoundTag
			payload[size-1] = byte(rng.Uint32())
			content[i] = payload
			records = append(records, record{i, byte(None), append(make([]byte, recordHead), payload...)})
		}
		must(t, r.put(records))
		s.after, s.last = maps.Clone(content), len(d.log)
		saves = append(saves, s)
	}
	return saves
}

// checkChunks opens the file as another process would and accepts the content before or after a save, or only the one after.
func checkChunks(t *testing.T, files map[string][]byte, s save, done bool, when string) {
	t.Helper()
	r, err := openRegion(&logDisk{files: files}, "region", 0, 0, false, true)
	must(t, err)
	for i := range chunksInUse {
		var stored, raw []byte
		kind, got, err := r.read(i, &stored)
		if err == nil && got != nil {
			got, err = unpackChunk(kind, got, &raw)
		}
		if err != nil {
			t.Fatalf("%s: chunk %d: %v", when, i, err)
		}
		if !bytes.Equal(got, s.after[i]) && (done || !bytes.Equal(got, s.before[i])) {
			t.Fatalf("%s: chunk %d has %d bytes, before the save %d, after it %d", when, i, len(got), len(s.before[i]), len(s.after[i]))
		}
	}
}

func TestFileIsCompleteAfterEveryWrite(t *testing.T) {
	for _, durable := range []bool{false, true} {
		t.Run(fmt.Sprintf("durable=%v", durable), func(t *testing.T) {
			d := newLogDisk()
			saves := randomSaves(t, d, durable, 60)
			rng := rand.New(rand.NewPCG(5, 6))
			files := map[string][]byte{}
			for n, s := range saves {
				for i := s.first; i < s.last; i++ {
					c := d.log[i]
					if len(c.data) > 0 && !c.replace {
						cuts := []int{1, len(c.data) / 2, len(c.data) - 1, len(c.data) &^ 511}
						for range min(len(c.data)/sector, 8) { // and between its sectors
							cuts = append(cuts, rng.IntN(len(c.data)/sector)*sector)
						}
						for _, cut := range cuts {
							torn := maps.Clone(files)
							part := c
							part.data = c.data[:min(cut&^3, len(c.data))] // a process dies between two calls, a table entry is never half written
							part.apply(torn)
							checkChunks(t, torn, s, false, fmt.Sprintf("save %d, change %d, %d bytes", n, i, len(part.data)))
						}
					}
					c.apply(files)
					checkChunks(t, files, s, false, fmt.Sprintf("save %d, change %d", n, i))
				}
				checkChunks(t, files, s, true, fmt.Sprintf("save %d", n))
			}
		})
	}
}

// TestPowerLossKeepsSavedChunks drops or tears any of the writes since the last sync, in any combination.
func TestPowerLossKeepsSavedChunks(t *testing.T) {
	d := newLogDisk()
	saves := randomSaves(t, d, true, 40)
	rng := rand.New(rand.NewPCG(3, 4))
	files := map[string][]byte{}
	var open []change
	for n, s := range saves {
		for i := s.first; i <= s.last; i++ {
			for range 4 {
				lost := maps.Clone(files)
				for _, c := range open {
					for at := 0; at < len(c.data); at += 512 {
						if rng.IntN(2) == 0 {
							change{name: c.name, at: c.at + int64(at), data: c.data[at:min(at+512, len(c.data))]}.apply(lost)
						}
					}
					if c.remove && rng.IntN(2) == 0 {
						c.apply(lost)
					}
				}
				checkChunks(t, lost, s, i == s.last, fmt.Sprintf("save %d, change %d", n, i))
			}
			if i == s.last {
				break
			}
			switch c := d.log[i]; {
			case c.sync:
				for _, c := range open {
					c.apply(files)
				}
				open = nil
			case c.replace: // the directory is written to the device with it, and so are earlier removals
				open = slices.DeleteFunc(open, func(c change) bool {
					if c.remove {
						c.apply(files)
					}
					return c.remove
				})
				c.apply(files)
			default:
				open = append(open, c)
			}
		}
	}
}

func TestFailedWritesLoseNothing(t *testing.T) {
	for _, durable := range []bool{false, true} {
		for fail := 1; fail < 60; fail++ {
			d := newLogDisk()
			s := randomSaves(t, d, durable, 10)[9]
			s.before = s.after
			s.after = maps.Clone(s.before)
			r, err := openRegion(d, "region", 0, 0, durable, false)
			must(t, err)
			var records []record
			for i := range 12 {
				size := 3 * sector
				if i == 5 {
					size = 300 * sector
				}
				payload := bytes.Repeat([]byte{compoundTag, byte(i), byte(fail)}, size/3)
				s.after[i] = payload
				records = append(records, record{i, byte(None), append(make([]byte, recordHead), payload...)})
			}
			clean := func() []record {
				out := slices.Clone(records)
				for i := range out {
					out[i].data = slices.Clone(out[i].data)
				}
				return out
			}
			d.fail = fail
			err = r.put(clean())
			d.fail = 0
			checkChunks(t, d.files, s, err == nil, fmt.Sprintf("failure %d", fail))
			if err == nil {
				break
			}
			for i := range chunksInUse {
				var buf []byte
				if _, _, err := r.read(i, &buf); err != nil {
					t.Fatalf("failure %d, chunk %d: %v", fail, i, err)
				}
			}
			for i := 12; i < chunksInUse; i++ { // others must not get sectors that the table may refer to
				s.after[i] = bytes.Repeat([]byte{compoundTag, 0xEE}, sector)
				s.before[i] = s.after[i]
				must(t, r.put([]record{{i, byte(None), append(make([]byte, recordHead), s.after[i]...)}}))
			}
			checkChunks(t, d.files, s, false, fmt.Sprintf("others after failure %d", fail))
			must(t, r.put(clean()))
			checkChunks(t, d.files, s, true, fmt.Sprintf("after failure %d", fail))
		}
	}
}

func TestSectorsAreUsedAgain(t *testing.T) {
	for _, durable := range []bool{false, true} {
		d := newLogDisk()
		r, err := openRegion(d, "region", 0, 0, durable, true)
		must(t, err)
		for round := range 500 {
			i := round % 4
			must(t, r.put([]record{{i, byte(None), make([]byte, (1+round%7)*sector)}}))
		}
		if size := len(d.files[r.name()]) / sector; size > tables+5*7 {
			t.Errorf("4 chunks of at most 7 sectors take %d", size)
		}
	}
}

func table(entries map[int]uint32, sectors int) []byte {
	b := make([]byte, sectors*sector)
	for i, v := range entries {
		binary.BigEndian.PutUint32(b[4*i:], v)
	}
	return b
}

func TestDamagedFiles(t *testing.T) {
	const name = "region"
	stored := func(b []byte, at int, kind byte, payload string) {
		binary.BigEndian.PutUint32(b[at*sector:], uint32(len(payload)+1))
		b[at*sector+4] = kind
		copy(b[at*sector+5:], payload)
	}
	b := table(map[int]uint32{
		0: 2<<8 | 1, 1: 3<<8 | 1, // good
		2: 2<<8 | 2,  // overlaps both
		3: 90<<8 | 1, // outside
		4: 1<<8 | 1,  // inside of the table
		5: 5 << 8,    // no sectors
		6: 4<<8 | 1,  // longer than its sectors
		7: 5<<8 | 1,  // its file is missing
		8: 1<<32 - 1, // far outside
		9: 6<<8 | 1,  // no length
	}, 7)
	stored(b, 2, byte(None), "\nfirst")
	stored(b, 3, byte(None), "\nsecond")
	binary.BigEndian.PutUint32(b[4*sector:], 1<<30)
	stored(b, 5, byte(Deflate)|external, "")
	d := newLogDisk()
	d.files[filepath.Join(name, "r.0.0.mca")] = b
	r, err := openRegion(d, name, 0, 0, false, false)
	must(t, err)
	var buf []byte
	for i := range 10 {
		_, _, err := r.read(i, &buf)
		if (i < 3) != (err == nil) || err != nil && !errors.Is(err, errDamaged) {
			t.Errorf("chunk %d: %v", i, err)
		}
	}
	for i := range 40 {
		must(t, r.put([]record{{20 + i%3, byte(None), make([]byte, 2*sector)}, {2, byte(None), make([]byte, 9)}}))
	}
	for i, want := range []string{"\nfirst", "\nsecond"} {
		if _, got, err := r.read(i, &buf); err != nil || string(got) != want {
			t.Errorf("chunk %d is %q, %v", i, got, err)
		}
	}
}

func TestDamagedFilesDoNotGrow(t *testing.T) {
	d := newLogDisk()
	d.files[filepath.Join("region", "r.0.0.mca")] = table(map[int]uint32{0: 2<<8 | 2, 1: 3<<8 | 2, 2: 90<<8 | 1}, 5)
	r, err := openRegion(d, "region", 0, 0, false, false)
	must(t, err)
	for i := range 500 {
		must(t, r.put([]record{{20 + i%3, byte(None), make([]byte, 2*sector)}}))
	}
	if n := len(d.files[r.name()]) / sector; n > 5+4*2 {
		t.Errorf("3 chunks of 2 sectors made the file %d sectors long", n)
	}
}

// TestCutChunksStay is about a file that ends within a chunk. What is left of it may still be of use to somebody.
func TestCutChunksStay(t *testing.T) {
	b := table(map[int]uint32{0: 2<<8 | 3}, 4)
	copy(b[2*sector:], bytes.Repeat([]byte{0xAA}, 2*sector))
	want := bytes.Clone(b[2*sector:])
	d := newLogDisk()
	d.files[filepath.Join("region", "r.0.0.mca")] = b
	r, err := openRegion(d, "region", 0, 0, false, false)
	must(t, err)
	must(t, r.put([]record{{20, byte(None), make([]byte, sector)}, {21, byte(None), make([]byte, sector)}}))
	if !bytes.Equal(d.files[r.name()][2*sector:4*sector], want) {
		t.Error("another chunk was written over it")
	}
}

func TestShortFilesAreEmpty(t *testing.T) {
	for _, size := range []int{0, 1, 4096, 8191, 8192} {
		d := newLogDisk()
		d.files[filepath.Join("region", "r.0.0.mca")] = make([]byte, size)
		r, err := openRegion(d, "region", 0, 0, false, false)
		must(t, err)
		var buf []byte
		if _, got, err := r.read(5, &buf); got != nil || err != nil {
			t.Errorf("%d bytes: %v, %v", size, got, err)
		}
		must(t, r.put([]record{{5, byte(None), []byte("12345\nhi")}}))
		if _, got, err := r.read(5, &buf); string(got) != "\nhi" || err != nil {
			t.Errorf("%d bytes: %q, %v", size, got, err)
		}
	}
}

// TestOwnFileOfAnotherCompression covers a crash between the new file of a chunk and the table entry that belongs to it.
func TestOwnFileOfAnotherCompression(t *testing.T) {
	want := append([]byte{compoundTag}, "content"...)
	for _, noted := range []Compression{compressGzip, Deflate, None, LZ4} {
		for _, real := range []Compression{Deflate, None, LZ4} {
			var buf []byte
			got, err := unpackChunk(byte(noted)|external, real.compress(nil, want), &buf)
			if err != nil || !bytes.Equal(got, want) {
				t.Errorf("%d noted, %d written: %q, %v", noted, real, got, err)
			}
		}
	}
}

func FuzzRegionFile(f *testing.F) {
	d := newLogDisk()
	r, _ := openRegion(d, "region", 0, 0, false, true)
	_ = r.put([]record{{0, byte(None), []byte("12345\nhi")}, {1, byte(Deflate), Deflate.compress(make([]byte, recordHead), []byte("\nhello"))}})
	f.Add(d.files[r.name()], uint16(0))
	f.Add([]byte{0, 0, 2, 1}, uint16(0))
	f.Fuzz(func(t *testing.T, content []byte, at uint16) {
		d := newLogDisk()
		d.files[r.name()] = content
		r, err := openRegion(d, "region", 0, 0, false, false)
		must(t, err)
		i := int(at) % perRegion
		for _, i := range []int{0, 1, i} {
			var stored, raw []byte
			if kind, payload, err := r.read(i, &stored); err == nil && payload != nil {
				_, _ = unpackChunk(kind, payload, &raw)
			}
		}
		must(t, r.put([]record{{i, byte(None), []byte("12345\nnew")}}))
		var stored []byte
		if _, got, err := r.read(i, &stored); err != nil || string(got) != "\nnew" {
			t.Fatalf("%q, %v", got, err)
		}
	})
}

// tableDisk lets no write into one of the two tables of a file until it is released.
type tableDisk struct {
	*logDisk
	table         int64 // where it begins, or -1
	held, release chan struct{}
}

type tableFile struct {
	file
	disk *tableDisk
}

func (d *tableDisk) open(name string, create bool) (file, int64, error) {
	f, size, err := d.logDisk.open(name, create)
	return tableFile{f, d}, size, err
}

func (f tableFile) WriteAt(p []byte, at int64) (int, error) {
	if f.disk.table >= 0 && at/sector == f.disk.table/sector {
		f.disk.held <- struct{}{}
		<-f.disk.release
	}
	return f.file.WriteAt(p, at)
}

// TestReadersDoNotWaitForATable reads chunks while the disk takes its time with the table of their file. They are as before until the new ones are in the table.
func TestReadersDoNotWaitForATable(t *testing.T) {
	for _, table := range []int64{0, sector} {
		d := &tableDisk{newLogDisk(), -1, make(chan struct{}), make(chan struct{})}
		r, err := openRegion(d, "region", 0, 0, false, true)
		if err != nil {
			t.Fatal(err)
		}
		content := func(b byte) []byte { return append(make([]byte, recordHead), bytes.Repeat([]byte{b}, 3*sector)...) }
		if err := r.put([]record{{index: 1, kind: byte(None), data: content(1)}, {index: 2, kind: byte(None), data: content(2)}}); err != nil {
			t.Fatal(err)
		}
		d.table = table
		put := make(chan error, 1)
		go func() {
			put <- r.put([]record{{index: 1, kind: byte(None), data: content(3)}, {index: 3, kind: byte(None), data: content(4)}})
		}()
		<-d.held
		look := func(when string, want ...byte) {
			t.Helper()
			got := make(chan string, 1)
			go func() {
				s := ""
				for i := range want {
					var buf []byte
					_, b, err := r.read(i+1, &buf)
					if err != nil {
						s += err.Error()
					} else if b == nil {
						s += "nothing "
					} else {
						s += fmt.Sprint(b[0], len(b), " ")
					}
				}
				got <- s
			}()
			is := ""
			for _, b := range want {
				if b == 0 {
					is += "nothing "
				} else {
					is += fmt.Sprint(b, 3*sector, " ")
				}
			}
			select {
			case s := <-got:
				if s != is {
					t.Errorf("table at %d, %s: %s, not %s", table, when, s, is)
				}
			case <-time.After(10 * time.Second):
				t.Fatalf("table at %d, %s: readers wait for the disk", table, when)
			}
		}
		if table == 0 {
			look("while it is written", 1, 2, 0)
		} else { // that only says when chunks were saved
			look("while it is written", 3, 2, 4)
		}
		close(d.release)
		if err := <-put; err != nil {
			t.Fatal(err)
		}
		look("afterwards", 3, 2, 4)
	}
}
