package anvil

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/bits"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/klauspost/compress/zstd"

	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

// The Linear format keeps many chunks of a region in one stream. Its numbers are big endian.
const (
	linearMark    = 0xc3ff13183cca9d9a // the first and the last eight bytes of a file
	linearVersion = 8                  // where it is
	linearHead    = 32                 // mark, version, newest time, level of compression, chunks, length of the stream, reserved
	linearTail    = 8
	linearEntry   = 8 // size and time of a chunk, in front of all chunks
	linearLargest = 2 << 30
	linearSuffix  = ".linear"
)

// The second kind has a grid of streams, each with the chunks of a square.
const (
	gridVersion = 3
	gridSize    = 17                   // where the streams on a side are, behind mark, version and newest time
	gridHead    = gridSize + 1 + 4 + 4 // and the numbers of the region
	gridBits    = perRegion / 8        // which chunks there are, wrong in some files
	gridEntry   = 4 + 1 + 8            // size, level of compression and sum of a stream
	gridChunk   = 4 + 8                // size, which includes that of the time, and time of a chunk
	regionWidth = 32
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
	return binary.BigEndian.Uint64(head) == linearMark && head[linearVersion] >= 1 && head[linearVersion] <= gridVersion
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
	if content[linearVersion] == gridVersion {
		return r, r.readGrid(content[:len(content)-linearTail], d)
	}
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

func (r *linearRegion) readGrid(content []byte, d *zstd.Decoder) error {
	side := int(content[gridSize])
	if side == 0 || side > regionWidth || regionWidth%side != 0 {
		return damaged("it has %d streams on a side", side)
	}
	rest := cut(content, gridHead+gridBits)
	for len(rest) > 0 && rest[0] != 0 {
		rest = cut(rest, 1+int(rest[0])+4) // a name and a number about the server that wrote the file
	}
	heads := cut(rest, 1)
	streams := cut(heads, side*side*gridEntry)
	if streams == nil {
		return damaged("it ends too early")
	}
	width := regionWidth / side
	for i := range side * side {
		head := heads[i*gridEntry:]
		size, sum := uint64(binary.BigEndian.Uint32(head)), binary.BigEndian.Uint64(head[5:])
		if size == 0 {
			continue
		}
		if size > uint64(len(streams)) {
			return damaged("stream %d has %d bytes, but only %d are left", i, size, len(streams))
		}
		stream := streams[:size]
		streams = streams[size:]
		if xxh64(stream) != sum {
			return damaged("the sum of stream %d is wrong", i)
		}
		raw, err := d.DecodeAll(stream, nil)
		if err != nil {
			return damaged("%v", err)
		}
		for j := range width * width {
			if len(raw) < gridChunk {
				return damaged("stream %d has too few chunks", i)
			}
			at := i/side*width + j/width + (i%side*width+j%width)*regionWidth // along z first
			size := uint64(binary.BigEndian.Uint32(raw))
			r.times[at] = uint32(binary.BigEndian.Uint64(raw[4:]))
			raw = raw[gridChunk:]
			if size == 0 {
				continue
			}
			if size -= min(size, 8); size > uint64(len(raw)) {
				return damaged("chunk %d has %d bytes, but only %d are left", at, size, len(raw))
			}
			if size > 0 {
				r.chunks[at] = raw[:size]
			}
			raw = raw[size:]
		}
	}
	return nil
}

// xxh64 is the 64 bit xxHash without a seed.
func xxh64(b []byte) uint64 {
	const (
		p1 = 0x9E3779B185EBCA87
		p2 = 0xC2B2AE3D27D4EB4F
		p3 = 0x165667B19E3779F9
		p4 = 0x85EBCA77C2B2AE63
		p5 = 0x27D4EB2F165667C5
	)
	round := func(h, in uint64) uint64 { return bits.RotateLeft64(h+in*p2, 31) * p1 }
	h, size := uint64(p5), uint64(len(b))
	if len(b) >= 32 {
		v := [4]uint64{p1, p2, 0, 0}
		v[0] += p2
		v[3] -= p1
		for ; len(b) >= 32; b = b[32:] {
			for i := range v {
				v[i] = round(v[i], binary.LittleEndian.Uint64(b[8*i:]))
			}
		}
		h = bits.RotateLeft64(v[0], 1) + bits.RotateLeft64(v[1], 7) + bits.RotateLeft64(v[2], 12) + bits.RotateLeft64(v[3], 18)
		for i := range v {
			h = (h^round(0, v[i]))*p1 + p4
		}
	}
	h += size
	for ; len(b) >= 8; b = b[8:] {
		h = bits.RotateLeft64(h^round(0, binary.LittleEndian.Uint64(b)), 27)*p1 + p4
	}
	if len(b) >= 4 {
		h = bits.RotateLeft64(h^uint64(binary.LittleEndian.Uint32(b))*p1, 23)*p2 + p3
		b = b[4:]
	}
	for _, c := range b {
		h = bits.RotateLeft64(h^uint64(c)*p5, 11) * p1
	}
	h = (h ^ h>>33) * p2
	h = (h ^ h>>29) * p3
	return h ^ h>>32
}

// cut returns what is behind the first n bytes, or nil when there are fewer.
func cut(b []byte, n int) []byte {
	if len(b) < n {
		return nil
	}
	return b[n:]
}

// FromLinear makes a region file in the folder to of one in the Linear format. A server that has changed its format has both kinds next to each
// other, so the newer one of two chunks counts.
func FromLinear(name, to string) (err error) {
	content, err := filesys.Read(name)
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
