package anvil

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/klauspost/compress/zstd"
)

// The Linear format keeps all chunks of a region in one stream. Its numbers are big endian.
const (
	linearMark    = 0xc3ff13183cca9d9a // the first and the last eight bytes of a file
	linearHead    = 32                 // mark, version, newest time, level of compression, chunks, length of the stream, reserved
	linearTail    = 8
	linearEntry   = 8 // size and time of a chunk, in front of all chunks
	linearLargest = 2 << 30
	linearSuffix  = ".linear"
)

// LinearFile returns the region of a file in the Linear format, going by its name.
func LinearFile(name string) (x, z int32, ok bool) {
	name = filepath.Base(name)
	_, err := fmt.Sscanf(name, "r.%d.%d.linear", &x, &z)
	return x, z, err == nil && name == fmt.Sprintf("r.%d.%d%s", x, z, linearSuffix)
}

// KnownLinear reports whether FromLinear can read a file, going by its first bytes. An empty file has no chunks, as with .mca files.
func KnownLinear(name string) (bool, error) {
	if _, _, ok := LinearFile(name); !ok {
		return false, nil
	}
	f, err := os.Open(name)
	if err != nil {
		return false, err
	}
	defer f.Close()
	var head [linearHead]byte
	n, err := io.ReadFull(f, head[:])
	if n == 0 && errors.Is(err, io.EOF) {
		return true, nil
	}
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return false, err
	}
	return err == nil && knownHead(head[:]), nil
}

func knownHead(head []byte) bool {
	return binary.BigEndian.Uint64(head) == linearMark && (head[8] == 1 || head[8] == 2)
}

// linearRegion is what such a file holds.
type linearRegion struct {
	chunks [perRegion][]byte
	times  [perRegion]uint32
}

func readLinear(content []byte) (*linearRegion, error) {
	r := &linearRegion{}
	if len(content) == 0 {
		return r, nil
	}
	if len(content) < linearHead+linearTail || !knownHead(content) {
		return nil, damaged("it is not in the Linear format")
	}
	if binary.BigEndian.Uint64(content[len(content)-linearTail:]) != linearMark {
		return nil, damaged("its end is missing")
	}
	d, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(linearLargest))
	if err != nil {
		return nil, err
	}
	defer d.Close()
	raw, err := d.DecodeAll(content[linearHead:len(content)-linearTail], nil)
	if err != nil {
		return nil, damaged("%v", err)
	}
	if len(raw) < perRegion*linearEntry {
		return nil, damaged("%d bytes are too few", len(raw))
	}
	at := uint64(perRegion * linearEntry)
	for i := range perRegion {
		size := uint64(binary.BigEndian.Uint32(raw[i*linearEntry:]))
		r.times[i] = binary.BigEndian.Uint32(raw[i*linearEntry+4:])
		if at+size > uint64(len(raw)) {
			return nil, damaged("chunk %d has %d bytes, but only %d are left", i, size, uint64(len(raw))-at)
		}
		if size > 0 {
			r.chunks[i] = raw[at : at+size]
		}
		at += size
	}
	return r, nil
}

// FromLinear makes a region file in the folder to of one in the Linear format. A server that has changed its format has both kinds next to each
// other, so the newer one of two chunks counts.
func FromLinear(name, to string) (err error) {
	content, err := readFile(name)
	if err != nil {
		return err
	}
	from, err := readLinear(content)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	x, z, _ := LinearFile(name)
	other, err := openRegion(osDisk{}, filepath.Dir(name), x, z, false, false)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if other != nil {
		defer func() { err = errors.Join(err, other.file.Close()) }()
	}
	made, err := openRegion(osDisk{}, to, x, z, false, true)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, made.file.Close()) }()
	records, times := make([]record, 0, perRegion), [perRegion]uint32{}
	var mu sync.Mutex
	err = share(perRegion, func(i int) error {
		rec, at, err := record{index: i, kind: byte(Deflate)}, from.times[i], error(nil)
		if other != nil && other.has(i) && (from.chunks[i] == nil || other.times[i] > at) {
			var buffer []byte
			if rec.kind, rec.data, err = other.read(i, &buffer); errors.Is(err, errDamaged) && from.chunks[i] != nil {
				rec.kind, rec.data, err = byte(Deflate), nil, nil // the other one is all that is left
			} else if err != nil {
				return fmt.Errorf("%s: %w", other.name(), err)
			} else {
				rec.kind, rec.data, at = rec.kind&^external, append(make([]byte, recordHead), rec.data...), other.times[i]
			}
		}
		if rec.data == nil && from.chunks[i] != nil {
			rec.data = Deflate.compress(make([]byte, recordHead), from.chunks[i])
		}
		if rec.data != nil {
			mu.Lock()
			defer mu.Unlock()
			records, times[i] = append(records, rec), at
		}
		return nil
	})
	if err != nil {
		return err
	}
	slices.SortFunc(records, func(a, b record) int { return a.index - b.index })
	if err := made.put(records); err != nil {
		return err
	}
	return made.writeTable(sector, times[:], 0) // when the chunks were saved, not when they were converted
}

// share calls do for every number below n, from several goroutines, until one fails.
func share(n int, do func(int) error) error {
	var next atomic.Int64
	var all sync.WaitGroup
	var once sync.Once
	var failed error
	for range min(runtime.GOMAXPROCS(0), 4) {
		all.Go(func() {
			for i := next.Add(1) - 1; i < int64(n); i = next.Add(1) - 1 {
				if err := do(int(i)); err != nil {
					once.Do(func() { failed = err })
					next.Store(int64(n))
				}
			}
		})
	}
	all.Wait()
	return failed
}

// IsLinear is also true for relatives of the Linear format, which only some servers can read.
func IsLinear(name string) bool {
	name = filepath.Base(name)
	return strings.HasPrefix(name, "r.") && strings.HasSuffix(filepath.Ext(name), "linear")
}
