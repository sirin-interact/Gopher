package anvil

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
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

	saving sync.RWMutex        // held for reading by who saves, and for writing by who takes something back
	orders map[key.Key]*orders // guarded by saving
	begins sync.Mutex          // held by who puts the first chunk of an area aside
	begun  uint64              // how many areas were begun, guarded by begins, and by saving for who has all of it

	mu   sync.RWMutex // comes after the others, and is held while a chunk is read
	full map[area]hoard
}

// orders are those of a dimension that Return has heard of.
type orders struct {
	done uint64            // the last one that it has carried out
	upTo map[uint64]uint64 // what begun was when each of the others came
}

// hoard is about the files aside of an area.
type hoard struct {
	begun   uint64 // the number of the area, 0 for one that another process has left
	foreign bool   // another process has left them
	moved   bool   // the files of the world may have a part of it, so the note about them is out of date
}

// area is a region of a dimension.
type area struct {
	dim  key.Key
	x, z int32
}

func areaOf(d key.Key, p geom.ChunkPos) area { return area{d, p.X >> 5, p.Z >> 5} }

func (a area) in(dir string) regionKey { return regionKey{dir, a.x, a.z} }

func (a area) chunk(i int) geom.ChunkPos {
	return geom.ChunkPos{X: a.x<<5 | int32(i&31), Z: a.z<<5 | int32(i>>5)}
}

var flatNames = strings.NewReplacer(":", "+", "/", "=") // no name of a dimension has one of these

func (a *aside) folder(d key.Key) string { return filepath.Join(a.dir, flatNames.Replace(string(d))) }

func (a *aside) file(at area, kind string) regionKey {
	return at.in(filepath.Join(a.folder(at.dim), kind))
}

// note is a file that says to which files the chunks of an area belong.
func (a *aside) note(at area) string { return a.file(at, regionDir).name() + noteEnding }

const noteEnding = ".before"

func (a *aside) holds(d key.Key) bool {
	_, on := a.on.Load(d)
	return on
}

func (a *aside) of(at area) (h hoard, some bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	h, some = a.full[at]
	return h, some
}

func (a *aside) has(at area) bool {
	_, some := a.of(at)
	return some
}

func (a *aside) put(at area, h hoard) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.full[at] = h
}

func (a *aside) drop(at area) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.full, at)
}

// next returns any area of a dimension that has something and is not newer.
func (a *aside) next(d key.Key, upTo uint64) (at area, some bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	for at, h := range a.full {
		if at.dim == d && h.begun <= upTo {
			return at, true
		}
	}
	return at, false
}

// leave has the next world of that name look itself for what could not go to the files of this one, and whether that belongs to it.
func (a *aside) leave(d key.Key) {
	a.saving.Lock()
	defer a.saving.Unlock()
	if _, some := a.next(d, a.begun); !some {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	maps.DeleteFunc(a.full, func(at area, _ hoard) bool { return at.dim == d })
	a.looked.Delete(d)
}

// nothingAside returns an error while a dimension has anything aside, or may have, also what this server has not looked at.
func (s *Store) nothingAside(d key.Key) error {
	if s.aside.dir == "" {
		return nil
	}
	dir := s.aside.file(area{dim: d}, regionDir).dir
	names, err := s.files.disk.list(dir)
	if err == nil && len(names) > 0 {
		err = fmt.Errorf("%s still has chunks that were saved since save-off", dir)
	}
	return err
}

// Hold leaves the files of a dimension as they are from now on, or no longer. What is saved meanwhile is kept aside until Return.
func (s *Store) Hold(d *world.Dimension, on bool) {
	if on && s.aside.dir != "" {
		s.aside.on.Store(d.Key, true)
	} else {
		s.aside.on.Delete(d.Key)
	}
}

// accept says which areas are for an order. While players go on, the last ones would never come back otherwise.
func (a *aside) accept(d key.Key, order uint64) (upTo uint64, accepted bool) {
	if order == 0 {
		return a.begun, !a.holds(d)
	}
	o := a.orders[d]
	if o == nil {
		o = &orders{upTo: map[uint64]uint64{}}
		a.orders[d] = o
	}
	if order <= o.done {
		return 0, false
	}
	upTo, known := o.upTo[order]
	if !known {
		upTo = a.begun
		o.upTo[order] = upTo
	}
	return upTo, true
}

func (a *aside) carriedOut(d key.Key, order uint64) {
	if o := a.orders[d]; order > 0 {
		o.done = order
		maps.DeleteFunc(o.upTo, func(other, _ uint64) bool { return other <= order })
	}
}

// Return puts the chunks of one region that were kept aside into the files, also those of a server that was killed, and reports whether to
// call it again. While Hold is on it does so only for an order.
func (s *Store) Return(ctx context.Context, d *world.Dimension, order uint64) (more bool, err error) {
	if err := ctx.Err(); err != nil || s.aside.dir == "" {
		return false, err
	}
	s.saving.RLock()
	defer s.saving.RUnlock()
	if err := s.find(ctx, d.Key); err != nil {
		return false, err
	}
	s.aside.saving.Lock() // which also waits for those who began to save before the end of Hold
	defer s.aside.saving.Unlock()
	upTo, some := s.aside.accept(d.Key, order)
	if !some {
		return false, nil
	}
	at, some := s.aside.next(d.Key, upTo)
	if !some {
		s.aside.carriedOut(d.Key, order)
		return false, nil
	}
	if s.settle != nil {
		err = s.settle(d.Key)
	}
	if err == nil {
		err = s.takeBack(at)
	}
	if err != nil {
		return false, fmt.Errorf("region %d,%d of %s: %w", at.x, at.z, d.Key, err)
	}
	return true, nil
}

// put saves images of one region in its files, or aside while these have to stay as they are.
func (s *Store) put(ctx context.Context, k regionKey, images []*world.Image) error {
	at := areaOf(images[0].Dim.Key, images[0].Pos)
	if err := s.find(ctx, at.dim); err != nil {
		return err
	}
	s.aside.saving.RLock()
	hold := s.aside.holds(at.dim)
	for !hold && s.aside.has(at) { // that is older, so it goes there first
		s.aside.saving.RUnlock()
		if err := s.makeWay(at); err != nil {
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

func (s *Store) makeWay(at area) error {
	s.aside.saving.Lock()
	defer s.aside.saving.Unlock()
	if !s.aside.has(at) || s.aside.holds(at.dim) {
		return nil
	}
	return s.takeBack(at)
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
	h, some := s.aside.of(at)
	if some && !h.moved {
		return nil
	}
	if !some {
		if err := s.forget(at); err != nil { // what does not belong here must not come back
			return err
		}
		s.aside.begun++
		h.begun = s.aside.begun
	}
	if err := s.files.disk.mkdir(filepath.Dir(s.aside.note(at))); err != nil {
		return err
	}
	n, err := s.noteOf(at)
	if err != nil {
		return err
	}
	content, err := binary.Append(nil, binary.BigEndian, n)
	if err != nil {
		return err
	}
	if err := s.files.disk.replace(s.aside.note(at), content, s.files.durable); err != nil {
		return err
	}
	h.moved = false
	s.aside.put(at, h)
	return nil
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

// note is about the files to which chunks aside belong. A copy of either side has other numbers, and may have any part of the chunks aside,
// or be older than they are.
type note struct {
	World         [16]byte
	Folder        uint64            // the number of the folder in which the chunks aside are
	File          uint64            // and that of the file of the world with the blocks, 0 when there is none
	Places, Times [perRegion]uint32 // its tables, which every save changes
}

func (s *Store) noteOf(at area) (n note, err error) {
	if s.aside.worldID != nil {
		if n.World, err = s.aside.worldID(at.dim); err != nil {
			return n, err
		}
	}
	if n.Folder, err = s.files.disk.number(filepath.Dir(s.aside.note(at))); err != nil {
		return n, err
	}
	home := s.home(at, regionDir)
	if n.File, err = s.files.disk.number(home.name()); err != nil {
		return n, err
	}
	r, err := openRegion(s.files.disk, home.dir, home.x, home.z, false, false) // anew, because after an error the file may not have what we think
	if errors.Is(err, fs.ErrNotExist) {
		return n, nil
	}
	if err != nil {
		return n, err
	}
	n.Places, n.Times = r.places, r.times
	return n, r.file.Close()
}

// belongs reports whether the files of the world are still those for which the chunks of an area were kept aside. A server that was killed
// may have begun to put them there.
func (s *Store) belongs(at area) (bool, error) {
	content, err := s.files.disk.read(s.aside.note(at))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var then note
	if n, err := binary.Decode(content, binary.BigEndian, &then); err != nil || n != len(content) {
		return false, nil
	}
	now, err := s.noteOf(at)
	if err != nil || now.World != then.World || now.Folder != then.Folder || then.File != 0 && now.File != then.File {
		return false, err
	}
	for i := range perRegion {
		if now.Places[i] == then.Places[i] && now.Times[i] == then.Times[i] {
			continue
		}
		if same, err := s.isThere(at, i); err != nil || !same {
			return false, err
		}
	}
	return true, nil
}

// isThere reports whether the files of the world have a chunk as it is aside.
func (s *Store) isThere(at area, i int) (bool, error) {
	b := bufferPool.Get().(*buffers)
	defer b.free()
	p := at.chunk(i)
	kept, err := s.read(s.aside.file(at, regionDir), p, b)
	if err == nil && kept != nil {
		kept = bytes.Clone(kept)
		var now []byte
		if now, err = s.read(s.home(at, regionDir), p, b); err == nil {
			return bytes.Equal(kept, now), nil
		}
	}
	if errors.Is(err, errDamaged) {
		err = nil
	}
	return false, err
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

// takeBack puts the chunks that are aside of a region into its files. They replace all that is there of them. The caller holds saving.
func (s *Store) takeBack(at area) error {
	h, _ := s.aside.of(at)
	h.moved = true
	s.aside.put(at, h)
	all, err := s.indicesIn(s.aside.file(at, regionDir))
	if err != nil {
		return err
	}
	b := bufferPool.Get().(*buffers)
	defer b.free()
	for some := range slices.Chunk(all, 2*batch) {
		var records [len(kinds)][]record
		for _, i := range some {
			for k, kind := range kinds {
				rec, err := s.copyOf(s.aside.file(at, kind), i, h.foreign, b)
				if errors.Is(err, errDamaged) {
					p := at.chunk(i)
					s.log.Errorf("Not everything of chunk %d,%d in %s is as it was when it was saved last, because %s cannot be read: %v",
						p.X, p.Z, at.dim, s.aside.file(at, kind).name(), err)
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
	if err := s.forget(at); err != nil {
		s.aside.put(at, h)
		return err
	}
	return nil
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
// server tries it again. Nobody reads them any more, so nobody waits for that.
func (s *Store) forget(at area) error {
	s.aside.drop(at)
	for _, kind := range kinds { // the blocks first, because without them nobody looks for the rest
		all, err := s.indicesIn(s.aside.file(at, kind))
		if err != nil {
			return err
		}
		gone := make([]record, len(all))
		for i := range all {
			gone[i].index = all[i]
		}
		if err := s.store(s.aside.file(at, kind), gone); err != nil {
			return err
		}
	}
	for _, kind := range slices.Backward(kinds[:]) { // find looks for the blocks
		k := s.aside.file(at, kind)
		s.files.drop(k)
		_ = s.files.disk.remove(k.name())
	}
	_ = s.files.disk.remove(s.aside.note(at))
	if _, others := s.aside.next(at.dim, math.MaxUint64); !others {
		for _, kind := range kinds {
			_ = s.files.disk.remove(s.aside.file(at, kind).dir)
		}
		_ = s.files.disk.remove(s.aside.folder(at.dim))
	}
	return nil
}

// sweep deletes what is left of a dimension that has nothing aside, such as files of large chunks that no table names.
func (s *Store) sweep(d key.Key) {
	for _, kind := range kinds {
		dir := s.aside.file(area{dim: d}, kind).dir
		names, _ := s.files.disk.list(dir)
		for _, name := range names {
			_ = s.files.disk.remove(filepath.Join(dir, name))
		}
		_ = s.files.disk.remove(dir)
	}
	_ = s.files.disk.remove(s.aside.folder(d))
}

// find looks once for chunks of a dimension that are aside because the server before this one was killed. They are newer than what the world
// has, unless somebody has changed or replaced that since. Until it can tell, nobody may use the files of the world.
func (s *Store) find(ctx context.Context, d key.Key) error {
	if _, looked := s.aside.looked.Load(d); looked || s.aside.dir == "" {
		return nil
	}
	s.aside.saving.Lock()
	defer s.aside.saving.Unlock()
	if _, looked := s.aside.looked.Load(d); looked {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	names, err := s.files.disk.list(s.aside.file(area{dim: d}, regionDir).dir)
	if err != nil {
		return fmt.Errorf("look for chunks that were kept aside: %w", err)
	}
	var kept []area
	outdated, seen := 0, map[area]bool{}
	for _, name := range names {
		at := area{dim: d}
		name = strings.TrimSuffix(name, noteEnding)
		if _, wrong := fmt.Sscanf(name, "r.%d.%d.mca", &at.x, &at.z); wrong != nil || filepath.Base(s.aside.file(at, regionDir).name()) != name || seen[at] {
			continue
		}
		seen[at] = true
		some, err := s.indicesIn(s.aside.file(at, regionDir))
		ours := false
		if err == nil && len(some) > 0 {
			ours, err = s.belongs(at)
		}
		if err != nil {
			return fmt.Errorf("look at chunks that were kept aside: %w", err)
		}
		if ours {
			kept = append(kept, at)
			continue
		}
		if len(some) > 0 {
			outdated++
		}
		if err := s.forget(at); err != nil {
			s.log.Warnf("%s stays, but nobody uses it: %v", s.aside.file(at, regionDir).name(), err)
		}
	}
	for _, at := range kept {
		s.aside.put(at, hoard{foreign: true, moved: true})
	}
	if len(kept) == 0 {
		s.sweep(d)
	}
	if len(kept) > 0 {
		s.log.Infof("The last server ended before it could put what it had kept aside of %s since save-off into the world. That happens now, for %d region files", d, len(kept))
	}
	if outdated > 0 {
		s.log.Warnf("Chunks of %s that a server kept aside are left out, because %d region files are not the ones to which they belong. That is right after the world or the server was put back from a copy", d, outdated)
	}
	s.aside.looked.Store(d, true)
	return nil
}
