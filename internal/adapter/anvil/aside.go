package anvil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

var kinds = [...]string{regionDir, entityDir, poiDir}

// aside has what is saved of a dimension while its files have to stay as they are, for example because somebody copies them. That goes to
// region files of its own. What they have of a chunk is all of it.
type aside struct {
	dir     string // nothing is kept aside without one
	worldID func(key.Key) ([16]byte, error)
	on      sync.Map // the dimensions whose files stay as they are
	looked  sync.Map // those for which find was there

	saving sync.RWMutex // held for reading by who saves, and for writing by who takes something back
	begins sync.Mutex   // held by who puts the first chunk of an area aside

	mu   sync.RWMutex  // comes after the others, and is held while a chunk is read
	full map[area]bool // true for what another process has left
}

// area is a region of a dimension.
type area struct {
	dim  key.Key
	x, z int32
}

func areaOf(d key.Key, p geom.ChunkPos) area { return area{d, p.X >> 5, p.Z >> 5} }

func (a area) in(dir string) regionKey { return regionKey{dir, a.x, a.z} }

var flatNames = strings.NewReplacer(":", "+", "/", "=") // no name of a dimension has one of these

func (a *aside) folder(d key.Key) string { return filepath.Join(a.dir, flatNames.Replace(string(d))) }

func (a *aside) file(at area, kind string) regionKey {
	return at.in(filepath.Join(a.folder(at.dim), kind))
}

// before is a file that says to which world and to which state of its files the chunks of an area belong. It is empty once they go there.
func (a *aside) before(at area) string { return a.file(at, regionDir).name() + beforeEnding }

const beforeEnding = ".before"

func (a *aside) holds(d key.Key) bool {
	_, on := a.on.Load(d)
	return on
}

func (a *aside) has(at area) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	_, some := a.full[at]
	return some
}

func (a *aside) put(at area, foreign bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.full[at] = foreign
}

func (a *aside) areas(d key.Key) (all []area) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for at := range a.full {
		if at.dim == d {
			all = append(all, at)
		}
	}
	return all
}

// Hold leaves the files of a dimension as they are from now on, or no longer. What is saved meanwhile is kept aside until Return.
func (s *Store) Hold(d *world.Dimension, on bool) {
	if on && s.aside.dir != "" {
		s.aside.on.Store(d.Key, true)
	} else {
		s.aside.on.Delete(d.Key)
	}
}

// Return puts what was kept aside of a dimension into its files, also what a server has left that was killed. Without held it stops when
// Hold is on again. After an error the rest stays aside, where Load finds it.
func (s *Store) Return(ctx context.Context, d *world.Dimension, held bool) error {
	if s.aside.dir == "" {
		return nil
	}
	s.saving.RLock()
	defer s.saving.RUnlock()
	s.find(d.Key)
	s.aside.saving.Lock() // somebody may still save something aside who began before the end of Hold
	all := s.aside.areas(d.Key)
	s.aside.saving.Unlock()
	var failed error
	for _, at := range all {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.takeBack(at, held); err != nil && failed == nil {
			failed = fmt.Errorf("region %d,%d of %s: %w", at.x, at.z, d.Key, err)
		}
	}
	return failed
}

// put saves images of one region in its files, or aside while these have to stay as they are.
func (s *Store) put(k regionKey, images []*world.Image) error {
	at := areaOf(images[0].Dim.Key, images[0].Pos)
	s.find(at.dim)
	s.aside.saving.RLock()
	hold := s.aside.holds(at.dim)
	for !hold && s.aside.has(at) { // that is older, so it goes there first
		s.aside.saving.RUnlock()
		if err := s.takeBack(at, false); err != nil {
			return err
		}
		s.aside.saving.RLock()
		hold = s.aside.holds(at.dim)
	}
	defer s.aside.saving.RUnlock()
	if hold {
		return s.saveAside(at, images)
	}
	return s.saveRegion(k, images)
}

func (s *Store) saveAside(at area, images []*world.Image) error {
	if !slices.ContainsFunc(images, s.pending.wants) {
		return nil
	}
	if err := s.begin(at); err != nil {
		return err
	}
	b := bufferPool.Get().(*buffers)
	defer b.free()
	blocks, done, err := s.files.use(s.aside.file(at, regionDir), true)
	if err != nil {
		return err
	}
	defer done()
	blocks.saving.Lock()
	defer blocks.saving.Unlock()
	var records [len(kinds)][]record
	var saved []*world.Image
	for _, im := range images {
		if !s.pending.wants(im) {
			continue
		}
		c := s.pack(im, b)
		places, err := s.allPlaces(at.dim, c, b)
		if err != nil {
			return err
		}
		for i, data := range [...][]byte{c.chunk, c.entities, places} {
			records[i] = append(records[i], record{index: indexOf(im.Pos), kind: byte(s.compress), data: data})
		}
		saved = append(saved, im)
	}
	for i, kind := range slices.Backward(kinds[:]) { // the blocks come last, because with them the chunk is there
		if err := s.store(s.aside.file(at, kind), records[i]); err != nil {
			return err
		}
	}
	for _, im := range saved {
		s.pending.done(im)
	}
	return nil
}

// begin has Load look aside for the chunks of an area from now on.
func (s *Store) begin(at area) error {
	s.aside.begins.Lock()
	defer s.aside.begins.Unlock()
	if s.aside.has(at) {
		return nil
	}
	if err := s.forget(at); err != nil { // what find could not use must not come back
		return err
	}
	now, err := s.stateOf(at)
	if err == nil {
		err = s.files.disk.replace(s.aside.before(at), now, s.files.durable)
	}
	if err == nil {
		s.aside.put(at, false)
	}
	return err
}

// allPlaces returns the record with the points of interest of a chunk, also when its image does not know them.
func (s *Store) allPlaces(d key.Key, c packed, b *buffers) ([]byte, error) {
	switch {
	case c.places != nil:
		return s.record(c.places, b), nil
	case c.known:
		return nil, nil
	}
	raw, err := s.readNewest(d, poiDir, c.image.Pos, b)
	if err != nil && !errors.Is(err, errDamaged) {
		return nil, err
	}
	_, poi, damage := nbt.Decode(raw)
	if err != nil || damage != nil {
		return nil, nil // the game then searches anyway
	}
	distrust(poi)
	b.raw = nbt.Encode(b.raw[:0], "", poi)
	return s.record(b.raw, b), nil
}

// store puts records into a file, which is made only when there is something for it.
func (s *Store) store(k regionKey, records []record) error {
	r, done, err := s.files.use(k, slices.ContainsFunc(records, func(rec record) bool { return rec.data != nil }))
	if r == nil {
		return err
	}
	defer done()
	return r.put(slices.DeleteFunc(records, func(rec record) bool { return rec.data == nil && !r.has(rec.index) }))
}

// stateOf returns the id of the world and the tables of the file with the blocks, which every save changes.
func (s *Store) stateOf(at area) ([]byte, error) {
	var state []byte
	if s.aside.worldID != nil {
		id, err := s.aside.worldID(at.dim)
		if err != nil {
			return nil, err
		}
		state = append(state, id[:]...)
	}
	r, done, err := s.files.use(s.home(at, regionDir), false)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return append(state, make([]byte, tables*sector)...), nil
	}
	defer done()
	return append(state, r.head()...), nil
}

// readNewest is read for the file that has the last state of a chunk.
func (s *Store) readNewest(d key.Key, kind string, p geom.ChunkPos, b *buffers) ([]byte, error) {
	s.aside.mu.RLock()
	defer s.aside.mu.RUnlock()
	at := areaOf(d, p)
	k := s.home(at, kind)
	if _, some := s.aside.full[at]; some {
		blocks, done, err := s.files.use(s.aside.file(at, regionDir), false)
		if err != nil {
			return nil, err
		}
		if blocks != nil {
			if blocks.has(indexOf(p)) {
				k = s.aside.file(at, kind)
			}
			done()
		}
	}
	return s.read(k, p, b)
}

// takeBack puts the chunks that are aside of a region into its files. They replace all that is there of them.
func (s *Store) takeBack(at area, held bool) error {
	s.aside.saving.Lock()
	defer s.aside.saving.Unlock()
	if !s.aside.has(at) || !held && s.aside.holds(at.dim) {
		return nil
	}
	s.aside.mu.RLock()
	foreign := s.aside.full[at]
	s.aside.mu.RUnlock()
	// From here on the files of the region change, so a server that is started after this one was killed cannot compare them any more.
	if err := s.files.disk.replace(s.aside.before(at), nil, s.files.durable); err != nil {
		return err
	}
	all, err := s.indicesIn(s.aside.file(at, regionDir))
	if err != nil {
		return err
	}
	b := bufferPool.Get().(*buffers)
	defer b.free()
	for some := range slices.Chunk(all, 4*batch) {
		var records [len(kinds)][]record
		for _, i := range some {
			for k, kind := range kinds {
				rec, err := s.copyOf(s.aside.file(at, kind), i, foreign, b)
				if errors.Is(err, errDamaged) {
					s.log.Errorf("Not everything of chunk %d,%d in %s is as it was when it was saved last, because %s cannot be read: %v",
						at.x<<5|int32(i&31), at.z<<5|int32(i>>5), at.dim, s.aside.file(at, kind).name(), err)
					if k == 0 {
						break
					}
					continue
				}
				if err != nil {
					return err
				}
				records[k] = append(records[k], rec)
			}
		}
		for _, k := range [...]int{2, 0, 1} { // as in saveRegion
			if err := s.store(s.home(at, kinds[k]), records[k]); err != nil {
				return err
			}
		}
	}
	return s.forget(at)
}

// indicesIn returns which chunks a file has.
func (s *Store) indicesIn(k regionKey) (all []int, err error) {
	r, done, err := s.files.use(k, false)
	if r == nil {
		return nil, err
	}
	defer done()
	for i := range perRegion {
		if r.has(i) {
			all = append(all, i)
		}
	}
	return all, nil
}

// copyOf returns what a file has of a chunk for another file, without data when that is nothing. It looks into what a process has written
// that was killed.
func (s *Store) copyOf(k regionKey, i int, foreign bool, b *buffers) (record, error) {
	rec := record{index: i}
	r, done, err := s.files.use(k, false)
	if r == nil {
		return rec, err
	}
	defer done()
	kind, payload, err := r.read(i, &b.stored)
	if err != nil || payload == nil {
		return rec, err
	}
	if !foreign {
		rec.kind, rec.data = kind&^external, append(make([]byte, recordHead, recordHead+len(payload)), payload...)
		return rec, nil
	}
	raw, err := unpackChunk(kind, payload, &b.raw)
	if err == nil && !isChunk(raw) {
		err = damaged("no chunk")
	}
	if err != nil {
		return rec, err
	}
	rec.kind, rec.data = byte(s.compress), s.record(raw, b)
	return rec, nil
}

// forget empties the files aside of a region and then deletes them. Where that does not work, their empty tables do no harm, and the next
// server tries it again.
func (s *Store) forget(at area) error {
	for _, kind := range kinds { // the blocks first, because without them nobody looks for the rest
		all, err := s.indicesIn(s.aside.file(at, kind))
		if err != nil {
			return err
		}
		gone := make([]record, len(all))
		for i := range all {
			gone[i].index = all[i]
		}
		s.aside.mu.Lock()
		err = s.store(s.aside.file(at, kind), gone)
		s.aside.mu.Unlock()
		if err != nil {
			return err
		}
	}
	s.aside.mu.Lock()
	delete(s.aside.full, at)
	s.aside.mu.Unlock()
	for _, kind := range slices.Backward(kinds[:]) { // find looks for the blocks
		k := s.aside.file(at, kind)
		s.files.drop(k)
		_ = s.files.disk.remove(k.name())
	}
	_ = s.files.disk.remove(s.aside.before(at))
	if len(s.aside.areas(at.dim)) == 0 {
		for _, kind := range kinds {
			_ = s.files.disk.remove(s.aside.file(at, kind).dir)
		}
		_ = s.files.disk.remove(s.aside.folder(at.dim))
	}
	return nil
}

// find looks once for chunks of a dimension that are aside because the server before this one was killed. They are newer than what the world
// has, unless somebody has changed or replaced that since.
func (s *Store) find(d key.Key) {
	if _, looked := s.aside.looked.Load(d); looked || s.aside.dir == "" {
		return
	}
	s.aside.saving.Lock()
	defer s.aside.saving.Unlock()
	if _, looked := s.aside.looked.Load(d); looked {
		return
	}
	defer s.aside.looked.Store(d, true)
	names, err := s.files.disk.list(s.aside.file(area{dim: d}, regionDir).dir)
	kept, outdated := 0, 0
	for _, name := range names {
		at := area{dim: d}
		name = strings.TrimSuffix(name, beforeEnding)
		if _, wrong := fmt.Sscanf(name, "r.%d.%d.mca", &at.x, &at.z); wrong != nil || filepath.Base(s.aside.file(at, regionDir).name()) != name || s.aside.has(at) {
			continue
		}
		before, problem := s.files.disk.read(s.aside.before(at))
		if errors.Is(problem, fs.ErrNotExist) { // all of it was taken back
			_ = s.forget(at)
			continue
		}
		var now []byte
		if problem == nil && len(before) > 0 {
			now, problem = s.stateOf(at)
		}
		switch {
		case problem != nil:
			err = errors.Join(err, problem)
		case bytes.Equal(before, now):
			s.aside.put(at, true)
			kept++
		default:
			problem = s.forget(at)
			err = errors.Join(err, problem)
			outdated++
		}
	}
	if kept > 0 {
		s.log.Infof("The last server ended before it could put what it had kept aside of %s since save-off into the world. That happens now, for %d region files", d, kept)
	}
	if outdated > 0 {
		s.log.Warnf("%d region files of %s have changed since a server kept chunks of them aside, so these chunks are left out", outdated, d)
	}
	if err != nil {
		s.log.Errorf("Chunks of %s that a server has kept aside since save-off may be missing: %v", d, err)
	}
}
