package anvil

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

const (
	sector     = 4096
	tables     = 2 // sectors in front: where the chunks are and when they were saved
	perRegion  = 1024
	recordHead = 5 // length and compression in front of the payload
	mostParts  = 255
	mostSector = 1<<24 - 1
	external   = 0x80 // the payload is in a file of its own
)

// errDamaged marks content that this server cannot use, in contrast to a disk that does not answer.
var errDamaged = errors.New("unreadable")

func damaged(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errDamaged, fmt.Sprintf(format, args...))
}

// region is complete after every single write: new data goes to free sectors, then the table changes, then old sectors get free.
type region struct {
	disk    disk
	dir     string
	x, z    int32
	durable bool

	saving  sync.Mutex // held while chunks are stored in this file and in those that go with it
	writing sync.Mutex // guards the fields down to mu and is held for the whole of a write
	used    bitmap
	claimed [perRegion]bool // entries whose sectors are marked in used
	shared  bitmap          // sectors that several entries claim, which are never given away
	dirty   bool

	mu     sync.RWMutex // readers hold it while they look up and read sectors
	file   file
	places [perRegion]uint32
	times  [perRegion]uint32
}

// record is the new content of a chunk: recordHead free bytes, then the payload. Without data the chunk is removed.
type record struct {
	index int
	kind  byte
	data  []byte
}

func indexOf(p geom.ChunkPos) int { return int(p.X&31) + int(p.Z&31)*32 }

func openRegion(d disk, dir string, x, z int32, durable, create bool) (*region, error) {
	r := &region{disk: d, dir: dir, x: x, z: z, durable: durable}
	f, size, err := d.open(r.name(), create)
	if err != nil {
		return nil, err
	}
	head := make([]byte, tables*sector)
	if _, err := f.ReadAt(head, 0); err != nil && err != io.EOF {
		_ = f.Close()
		return nil, err
	}
	r.file = f
	r.used.set(0, tables)
	for i := range perRegion {
		r.places[i] = binary.BigEndian.Uint32(head[4*i:])
		r.times[i] = binary.BigEndian.Uint32(head[sector+4*i:])
		at, n := split(r.places[i])
		if at < tables || n == 0 || int64(at)*sector >= size {
			continue
		}
		for s := at; s < at+n; s++ {
			if r.used.has(s) {
				r.shared.set(s, 1)
			}
		}
		r.used.set(at, n)
		r.claimed[i] = true
	}
	return r, nil
}

func (r *region) name() string { return filepath.Join(r.dir, fmt.Sprintf("r.%d.%d.mca", r.x, r.z)) }

func (r *region) externalName(i int) string {
	return filepath.Join(r.dir, fmt.Sprintf("c.%d.%d.mcc", r.x*32+int32(i&31), r.z*32+int32(i>>5)))
}

func split(place uint32) (at, n int) { return int(place >> 8), int(place & 0xFF) }

func (r *region) has(i int) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.places[i] != 0
}

// savedAt returns when a chunk was saved, in seconds since 1970.
func (r *region) savedAt(i int) uint32 {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.times[i]
}

// tree reads a chunk that there is. The tree refers to raw, which may lie in the buffers.
func (r *region) tree(i int, b *buffers) (t *tree, raw []byte, err error) {
	kind, payload, err := r.read(i, &b.stored)
	if err == nil {
		raw, err = unpackChunk(kind, payload, &b.raw)
	}
	if err == nil {
		t, err = readTree(raw)
	}
	return t, raw, err
}

// read returns the compression with the external bit and the payload, nil when there is no chunk. The payload may lie in buf.
func (r *region) read(i int, buf *[]byte) (kind byte, payload []byte, err error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.places[i] == 0 {
		return 0, nil, nil
	}
	at, n := split(r.places[i])
	if at < tables || n == 0 {
		return 0, nil, damaged("the table refers to %d sectors at %d", n, at)
	}
	*buf = slices.Grow((*buf)[:0], n*sector)[:n*sector]
	got, err := r.file.ReadAt(*buf, int64(at)*sector)
	if err != nil && err != io.EOF {
		return 0, nil, err
	}
	if got < recordHead {
		return 0, nil, damaged("sector %d is outside of the file", at)
	}
	b := (*buf)[:got]
	length := int64(binary.BigEndian.Uint32(b)) - 1
	kind = b[4]
	if kind&external != 0 {
		payload, err = r.disk.read(r.externalName(i))
		if errors.Is(err, fs.ErrNotExist) {
			return 0, nil, damaged("%s is missing", r.externalName(i))
		}
		return kind, payload, err
	}
	if length < 0 || length > int64(got-recordHead) {
		return 0, nil, damaged("%d bytes in %d sectors", length, n)
	}
	return kind, b[recordHead : recordHead+length], nil
}

// put stores chunks. After an error every chunk still has its old content on disk or already the new one.
func (r *region) put(records []record) error {
	if len(records) == 0 {
		return nil
	}
	r.writing.Lock()
	defer r.writing.Unlock()
	places := make([]uint32, len(records))
	giveUp := func(err error) error {
		for _, p := range places {
			r.used.clear(split(p))
		}
		return err
	}
	for i := range records {
		var err error
		if places[i], err = r.place(&records[i]); err != nil {
			return giveUp(err)
		}
	}
	r.dirty = true
	if r.durable {
		if err := r.file.Sync(); err != nil {
			return giveUp(err)
		}
	}
	var stale []string
	for _, rec := range records {
		if r.isExternal(rec.index) && (rec.data == nil || partsOf(rec.data) <= mostParts) {
			stale = append(stale, r.externalName(rec.index))
		}
	}
	old, err := r.publish(records, places)
	// From here on the table on disk may refer to old and new sectors alike after an error, so both stay reserved.
	if err != nil {
		return err
	}
	if r.durable {
		if err := r.file.Sync(); err != nil {
			return err
		}
		r.dirty = false
	}
	for i, rec := range records {
		if r.claimed[rec.index] {
			r.release(split(old[i]))
		}
		r.claimed[rec.index] = places[i] != 0
	}
	for _, name := range stale {
		_ = r.disk.remove(name) // nothing refers to it any more
	}
	return nil
}

func (r *region) release(at, n int) {
	for s := at; s < at+n; s++ {
		if !r.shared.has(s) {
			r.used.clear(s, 1)
		}
	}
}

func partsOf(data []byte) int { return (len(data) + sector - 1) / sector }

func (r *region) place(rec *record) (uint32, error) {
	if rec.data == nil {
		return 0, nil
	}
	data, kind, n := rec.data, rec.kind, partsOf(rec.data)
	if n > mostParts {
		if err := r.disk.replace(r.externalName(rec.index), data[recordHead:], r.durable); err != nil {
			return 0, err
		}
		data, kind, n = make([]byte, recordHead, sector), kind|external, 1
	}
	binary.BigEndian.PutUint32(data, uint32(len(data)-4))
	data[4] = kind
	at := r.used.take(n)
	if at+n > mostSector {
		r.used.clear(at, n)
		return 0, fmt.Errorf("%s is full", r.name())
	}
	size := len(data)
	data = slices.Grow(data, n*sector-size)[:n*sector]
	clear(data[size:])
	if _, err := r.file.WriteAt(data, int64(at)*sector); err != nil {
		r.used.clear(at, n)
		return 0, err
	}
	return uint32(at)<<8 | uint32(n), nil
}

// publish writes the table. Readers go on with the old one until then, whose sectors are still as they were, so a slow disk does not hold them up. The caller keeps other writers away.
func (r *region) publish(records []record, places []uint32) (old []uint32, err error) {
	r.mu.RLock()
	next, times := r.places, r.times
	r.mu.RUnlock()
	now := uint32(time.Now().Unix())
	first, last := perRegion, 0
	for i, rec := range records {
		old = append(old, next[rec.index])
		next[rec.index], times[rec.index] = places[i], now
		first, last = min(first, rec.index), max(last, rec.index)
	}
	if err := r.writeTable(0, next[first:last+1], first); err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.places = next
	r.mu.Unlock()
	if err := r.writeTable(sector, times[first:last+1], first); err != nil {
		return nil, err
	}
	r.mu.Lock()
	r.times = times
	r.mu.Unlock()
	return old, nil
}

func (r *region) writeTable(at int64, entries []uint32, first int) error {
	b := make([]byte, 0, 4*len(entries))
	for _, v := range entries {
		b = binary.BigEndian.AppendUint32(b, v)
	}
	_, err := r.file.WriteAt(b, at+4*int64(first))
	return err
}

func (r *region) isExternal(i int) bool {
	at, n := split(r.places[i])
	if n != 1 || !r.claimed[i] {
		return false
	}
	var head [recordHead]byte
	_, err := r.file.ReadAt(head[:], int64(at)*sector)
	return err == nil && head[4]&external != 0
}

func (r *region) sync() error {
	r.writing.Lock()
	defer r.writing.Unlock()
	if !r.dirty {
		return nil
	}
	if err := r.file.Sync(); err != nil {
		return err
	}
	r.dirty = false
	return nil
}

func (r *region) close() error {
	err := r.sync()
	r.mu.Lock()
	defer r.mu.Unlock()
	return errors.Join(err, r.file.Close())
}

// bitmap marks the sectors in use. Those behind its end are free.
type bitmap []uint64

func (b *bitmap) set(at, n int) {
	if words := (at+n+63)/64 - len(*b); words > 0 {
		*b = append(*b, make([]uint64, words)...)
	}
	for i := at; i < at+n; i++ {
		(*b)[i>>6] |= 1 << (i & 63)
	}
}

func (b bitmap) clear(at, n int) {
	for i := at; i < at+n; i++ {
		b[i>>6] &^= 1 << (i & 63)
	}
}

func (b bitmap) has(i int) bool { return i < 64*len(b) && b[i>>6]>>(i&63)&1 != 0 }

func (b *bitmap) take(n int) int {
	free := 0
	for i := 0; i < 64*len(*b); i++ {
		word := (*b)[i>>6]
		switch {
		case word == ^uint64(0):
			i |= 63
			free = 0
		case word>>(i&63)&1 != 0:
			free = 0
		default:
			if free++; free == n {
				b.set(i-n+1, n)
				return i - n + 1
			}
		}
	}
	at := 64*len(*b) - free
	b.set(at, n)
	return at
}
