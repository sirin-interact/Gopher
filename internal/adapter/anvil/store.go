// Package anvil stores chunks, their entities and their points of interest in region files.
package anvil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
	"github.com/sirin-interact/gopher/internal/platform/log"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

const (
	regionDir = "region"
	entityDir = "entities"
	poiDir    = "poi"
)

const (
	// batch is how many chunks of a region file are written together.
	batch = 128
	// fewChunks are compressed one after the other. More only come together when nothing matters but the disk, and then on all processors.
	fewChunks = 8
	// scarce is more than all lots that are written at the same time can take, so that there is room for other files.
	scarce = 256 << 20 // bytes
)

type Options struct {
	Data *registry.Data
	// Folder returns the directory in which region, entities and poi of a dimension are.
	Folder func(key.Key) string
	// Aside is where chunks go while Hold protects the files of their dimension. Without it Hold does nothing.
	Aside string
	// WorldID tells the world of a dimension from another one that gets its name and its folder. May be nil.
	WorldID func(key.Key) ([16]byte, error)
	// Settle runs before chunks of a dimension are written, which fails when it does. May be nil.
	Settle      func(key.Key) error
	Compression Compression // Deflate when it is 0
	// Durable (sync-chunk-writes) also protects saved chunks from a power loss, not only from a killed process.
	Durable bool
	// Upgrader converts chunks of older versions, which otherwise load as world.Partial.
	Upgrader port.Upgrader
	Log      log.Logger
}

// EntityUpgrader is what an Upgrader has to implement as well for chunks with entities of an older version.
type EntityUpgrader interface {
	Entities(ctx context.Context, from int32, data []byte) ([]byte, error)
}

// Store implements port.ChunkStore for all supported versions.
type Store struct {
	dialect  *dialect
	folder   func(key.Key) string
	settle   func(key.Key) error
	compress Compression
	upgrader port.Upgrader
	log      log.Logger
	files    files
	free     func(dir string) (int64, error)
	pending  pending
	aside    aside
	ruins    ruins
	tellOld  sync.Once
	saving   sync.RWMutex // held for reading by Save, so that Close waits for it
	whole    bool         // closed, and everything is on the disk

	copying sync.Mutex
	copied  map[string]bool // files that were copied because of damage
}

var _ port.StagedStore = (*Store)(nil)

func New(o Options) (*Store, error) { return newStore(o, osDisk{}) }

func newStore(o Options, d disk) (*Store, error) {
	c, err := newDialect(o.Data)
	if err != nil {
		return nil, fmt.Errorf("chunk store: %w", err)
	}
	c.log = o.Log
	if o.Compression == 0 {
		o.Compression = Deflate
	}
	return &Store{
		dialect:  c,
		folder:   o.Folder,
		settle:   o.Settle,
		compress: o.Compression,
		upgrader: o.Upgrader,
		log:      o.Log,
		files:    files{disk: d, durable: o.Durable, limit: mostOpen, open: map[regionKey]*openFile{}},
		free:     filesys.Free,
		pending:  pending{chunks: map[chunkKey]*waiting{}},
		aside:    aside{dir: o.Aside, worldID: o.WorldID, orders: map[key.Key]*orders{}, full: map[area]hoard{}},
		copied:   map[string]bool{},
	}, nil
}

type buffers struct{ stored, raw, more []byte }

const keepBuffer = 4 << 20

var bufferPool = sync.Pool{New: func() any { return new(buffers) }}

func (b *buffers) free() {
	if cap(b.stored)+cap(b.raw)+cap(b.more) <= keepBuffer {
		bufferPool.Put(b)
	}
}

func (s *Store) region(d key.Key, kind string, p geom.ChunkPos) regionKey {
	return s.home(areaOf(d, p), kind)
}

func (s *Store) home(at area, kind string) regionKey {
	return at.in(filepath.Join(s.folder(at.dim), kind))
}

// read returns the NBT of a chunk from one of the three kinds of files, nil when there is none.
func (s *Store) read(k regionKey, p geom.ChunkPos, b *buffers) ([]byte, error) {
	r, done, err := s.files.use(k, false)
	if r == nil {
		return nil, err
	}
	defer done()
	kind, payload, err := r.read(indexOf(p), &b.stored)
	if err != nil || payload == nil {
		return nil, err
	}
	return unpackChunk(kind, payload, &b.raw)
}

// Load returns nil when there is no chunk, and world.Partial when it is unreadable or unfinished. Extra then has the status of an unfinished one.
func (s *Store) Load(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
	c, entities, later, err := s.Begin(ctx, d, p)
	if err != nil || later == nil {
		return c, entities, err
	}
	if err := later.Wait(ctx); err != nil {
		return nil, nil, fmt.Errorf("load chunk %d,%d of %s: %w", p.X, p.Z, d.Key, err)
	}
	return later.Finish()
}

// Begin leaves the upgrade of a chunk from an older version to the caller.
func (s *Store) Begin(ctx context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, *port.Later, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, nil, err
	}
	if im := s.pending.newest(chunkKey{d.Key, p}); im != nil {
		c, entities, err := s.thaw(im, d)
		if err == nil {
			s.teach(c)
		}
		return c, entities, nil, err
	}
	if err := s.find(ctx, d.Key); err != nil {
		return nil, nil, nil, fmt.Errorf("load chunk %d,%d of %s: %w", p.X, p.Z, d.Key, err)
	}
	b := bufferPool.Get().(*buffers)
	defer b.free()
	c, entities, old, err := s.load(d, p, b)
	if err == nil && old != nil {
		return nil, nil, &port.Later{Wait: old.upgrade, Finish: old.finish}, nil
	}
	c, entities, err = s.conclude(d, p, c, entities, err)
	return c, entities, nil, err
}

// Parallel is how many chunks can be upgraded at once.
func (s *Store) Parallel() int {
	if u, ok := s.upgrader.(interface{ Parallel() int }); ok {
		return u.Parallel()
	}
	return 1
}

// conclude adds the taken places to a chunk, and turns what is wrong with one into a chunk that stays as it is.
func (s *Store) conclude(d *world.Dimension, p geom.ChunkPos, c *world.Column, entities []*nbt.Compound, err error) (*world.Column, []*nbt.Compound, error) {
	var extra *nbt.Compound
	var status unfinished
	if err == nil && c != nil {
		if err = s.loadInterest(d, c); err != nil {
			c.Release()
		}
	}
	switch {
	case err == nil:
		if c != nil {
			s.teach(c)
		}
		return c, entities, nil
	case errors.As(err, &status):
		extra = nbt.NewCompound().Put("status", string(status))
	case errors.Is(err, errOld):
		s.tellOld.Do(func() {
			s.log.Warnf("Chunks of %s were saved by an older version and stay as they are until the world is upgraded", d.Key)
		})
	case errors.Is(err, errDamaged):
		s.log.Errorf("Chunk %d,%d of %s is left alone: %v", p.X, p.Z, d.Key, err)
	default:
		return nil, nil, fmt.Errorf("load chunk %d,%d of %s: %w", p.X, p.Z, d.Key, err)
	}
	c = d.NewColumn(p)
	c.Status, c.Extra = world.Partial, extra
	return c, nil, nil
}

func (s *Store) load(d *world.Dimension, p geom.ChunkPos, b *buffers) (*world.Column, []*nbt.Compound, *oldChunk, error) {
	raw, err := s.readNewest(d.Key, regionDir, p, b)
	if err != nil || raw == nil {
		return nil, nil, nil, err
	}
	t, old, err := s.inspect(raw)
	if err != nil {
		return nil, nil, nil, err
	}
	if old {
		o, err := s.setAside(d, p, raw, b)
		return nil, nil, o, err
	}
	c, entities, err := s.dialect.column(t, d, p)
	if err != nil {
		return nil, nil, nil, err
	}
	raw, t, old, err = s.readEntities(d, p, b)
	var saved []*nbt.Compound
	if err == nil && raw != nil && !old {
		if saved, err = readEntities(t, p); err != nil {
			saved, err = nil, s.loseEntities(d, p, err)
		}
	}
	if err != nil || old {
		c.Release()
	}
	if err == nil && old {
		var o *oldChunk
		if raw, err = s.readNewest(d.Key, regionDir, p, b); err == nil {
			o, err = s.setAside(d, p, raw, b)
		}
		return nil, nil, o, err
	}
	return c, append(entities, saved...), nil, err
}

// errOld marks data that nobody here can upgrade.
var errOld = errors.New("saved by an older version")

// inspect reads NBT and tells whether it needs an upgrade, because an older version saved it or because its upgrade is only half done.
func (s *Store) inspect(raw []byte) (t *tree, old bool, err error) {
	t, err = readTree(raw)
	switch {
	case err != nil || t.version == s.dialect.version && !t.halfway():
		return t, false, err
	case t.version > s.dialect.version:
		return nil, false, damaged("saved by a newer version, data version %d", t.version)
	case s.upgrader == nil:
		return nil, false, errOld
	}
	return t, true, nil
}

// readEntities returns the NBT with the entities of a chunk and its tree, nil when there are none that anybody can read.
func (s *Store) readEntities(d *world.Dimension, p geom.ChunkPos, b *buffers) (raw []byte, t *tree, old bool, err error) {
	if raw, err = s.readNewest(d.Key, entityDir, p, b); err == nil && raw != nil {
		t, old, err = s.inspect(raw)
	}
	if _, able := s.upgrader.(EntityUpgrader); old && !able {
		return nil, nil, false, errOld
	}
	if err != nil {
		return nil, nil, false, s.loseEntities(d, p, err)
	}
	return raw, t, old, nil
}

func (s *Store) entities(d *world.Dimension, p geom.ChunkPos, raw []byte) (list []*nbt.Compound, err error) {
	t, err := readTree(raw)
	if err == nil {
		list, err = readEntities(t, p)
	}
	if err != nil {
		return nil, s.loseEntities(d, p, err)
	}
	return list, nil
}

// loseEntities returns all errors but damage. The blocks are fine then, so the chunk is used and will be saved again. That would lose
// what is left of the entities.
func (s *Store) loseEntities(d *world.Dimension, p geom.ChunkPos, err error) error {
	if !errors.Is(err, errDamaged) {
		return err
	}
	s.log.Errorf("The entities of chunk %d,%d in %s are lost, a copy of the file is kept: %v", p.X, p.Z, d.Key, err)
	k := s.region(d.Key, entityDir, p)
	r := region{dir: k.dir, x: k.x, z: k.z}
	return errors.Join(s.keepCopy(r.name()), s.keepCopy(r.externalName(indexOf(p))))
}

// loadInterest adds which places are taken. It returns all errors but damage, without which a chunk is used.
func (s *Store) loadInterest(d *world.Dimension, c *world.Column) error {
	b := bufferPool.Get().(*buffers)
	defer b.free()
	raw, err := s.readNewest(d.Key, poiDir, c.Pos, b)
	if err == nil && raw == nil || err != nil && !errors.Is(err, errDamaged) {
		return err
	}
	var poi *nbt.Compound
	if err == nil {
		_, poi, err = nbt.Decode(raw)
	}
	if err != nil {
		s.log.Warnf("The points of interest of chunk %d,%d in %s are lost, so beds and workplaces there count as free: %v", c.Pos.X, c.Pos.Z, d.Key, err)
		return nil
	}
	c.Extra.Put(world.InterestKey, readInterest(poi, c.Extra, c.Pos))
	return nil
}

func (s *Store) keepCopy(name string) error {
	s.copying.Lock()
	defer s.copying.Unlock()
	if s.copied[name] {
		return nil
	}
	content, err := s.files.disk.read(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.files.disk.replace(fmt.Sprintf("%s_corrupted_%d", name, time.Now().Unix()), content, true); err != nil {
		return err
	}
	s.copied[name] = true
	return nil
}

// Freeze copies a column. Load returns that state until the image is saved, so every image must be given to Save.
func (s *Store) Freeze(c *world.Column, entities []*nbt.Compound) *world.Image {
	if c.Status != world.Full {
		return &world.Image{Pos: c.Pos, Dim: c.Dim, Rev: c.Rev}
	}
	order := s.pending.next()
	im := s.dialect.freeze(c, entities, order)
	s.pending.add(im, order)
	return im
}

func (s *Store) thaw(im *world.Image, d *world.Dimension) (*world.Column, []*nbt.Compound, error) {
	t, err := readTree(s.dialect.appendChunk(nil, im))
	if err != nil {
		return nil, nil, err
	}
	c, _, err := s.dialect.column(t, d, im.Pos)
	if err != nil {
		return nil, nil, fmt.Errorf("load unsaved chunk %d,%d of %s: %w", im.Pos.X, im.Pos.Z, d.Key, err)
	}
	var entities []*nbt.Compound
	if v, ok := im.NBT.Get(frozenEntities); ok {
		e := entry{raw: v.(nbt.Raw)}
		list, err := e.value()
		if err != nil {
			c.Release()
			return nil, nil, err
		}
		entities = nbt.Compounds(list)
	}
	taken, known, err := thawInterest(im)
	if err != nil {
		c.Release()
		return nil, nil, err
	}
	if known {
		c.Extra.Put(world.InterestKey, taken)
	}
	return c, entities, nil
}

func thawInterest(im *world.Image) (taken *nbt.Compound, known bool, err error) {
	v, ok := im.NBT.Get(frozenInterest)
	if !ok {
		return nil, false, nil
	}
	e := entry{raw: v.(nbt.Raw)}
	if v, err = e.value(); err != nil {
		return nil, false, err
	}
	return v.(*nbt.Compound), true, nil
}

// Save takes images in any order, from any goroutine, and again after an error.
func (s *Store) Save(ctx context.Context, images []*world.Image) error {
	s.saving.RLock()
	defer s.saving.RUnlock()
	newest := map[chunkKey]*world.Image{}
	for _, im := range images {
		if im.Data == nil {
			continue
		}
		order, ok := orderOf(im)
		if !ok {
			return fmt.Errorf("the image of chunk %d,%d was not made by Freeze", im.Pos.X, im.Pos.Z)
		}
		if other := newest[keyOf(im)]; other != nil {
			if last, _ := orderOf(other); last > order {
				continue
			}
		}
		newest[keyOf(im)] = im
	}
	groups := map[regionKey][]*world.Image{}
	for _, im := range newest {
		k := s.region(im.Dim.Key, regionDir, im.Pos)
		groups[k] = append(groups[k], im)
	}
	var errs []error
	for k, group := range groups {
		if s.settle != nil {
			if err := s.settle(group[0].Dim.Key); err != nil {
				errs = append(errs, err)
				continue
			}
		}
		for part := range slices.Chunk(group, s.together(k.dir, len(group))) {
			if err := ctx.Err(); err != nil {
				return errors.Join(append(errs, err)...)
			}
			if err := s.put(ctx, k, part); err != nil {
				errs = append(errs, fmt.Errorf("save %d chunks of %s: %w", len(part), part[0].Dim.Key, err))
			}
		}
	}
	return errors.Join(errs...)
}

// together returns how many of n chunks go to a region file at once. What they replace needs its room until they are there, so they come in
// small lots when the disk is almost full.
func (s *Store) together(dir string, n int) int {
	if n > fewChunks {
		if free, err := s.free(dir); err == nil && free < scarce {
			return fewChunks
		}
	}
	return batch
}

type packed struct {
	image           *world.Image
	chunk, entities []byte
	places          []byte // of interest, not compressed, because most saves find the same on the disk
	known           bool   // places are all that there is, even when they are nil
}

func (s *Store) pack(im *world.Image, b *buffers) packed {
	out := packed{image: im}
	b.raw = s.dialect.appendChunk(b.raw[:0], im)
	out.chunk = s.record(b.raw, b)
	if v, ok := im.NBT.Get(frozenEntities); ok {
		b.raw = s.dialect.appendEntities(b.raw[:0], im.Pos, v.(nbt.Raw))
		out.entities = s.record(b.raw, b)
	}
	taken, known, err := thawInterest(im)
	if out.known = known && err == nil; !out.known {
		return out
	}
	if poi := s.dialect.interest(taken); poi != nil {
		out.places = nbt.Encode(nil, "", poi)
	}
	return out
}

func (s *Store) record(raw []byte, b *buffers) []byte {
	b.more = s.compress.compress(append(b.more[:0], make([]byte, recordHead)...), raw)
	return append(make([]byte, 0, partsOf(b.more)*sector), b.more...)
}

// packAll packs the images that are not on the disk. One of many that is broken does not stop the others.
func (s *Store) packAll(images []*world.Image) ([]packed, error) {
	chunks, errs := make([]packed, len(images)), make([]error, len(images))
	pack := func(i int) error {
		if s.pending.wants(images[i]) {
			b := bufferPool.Get().(*buffers)
			defer b.free()
			chunks[i] = s.pack(images[i], b)
		}
		return nil
	}
	if len(images) <= fewChunks {
		for i := range images {
			_ = pack(i)
		}
	} else {
		_ = work.Each(context.Background(), runtime.GOMAXPROCS(0), len(images), func(i int) error {
			errs[i] = work.Protected(func() error { return pack(i) })
			return nil
		})
	}
	return slices.DeleteFunc(chunks, func(c packed) bool { return c.image == nil }), errors.Join(errs...)
}

func (s *Store) saveRegion(k regionKey, images []*world.Image) error {
	chunks, broken := s.packAll(images)
	b := bufferPool.Get().(*buffers)
	defer b.free()
	r, done, err := s.files.use(k, true)
	if err != nil {
		return err
	}
	defer done()
	r.saving.Lock()
	defer r.saving.Unlock()
	chunks = slices.DeleteFunc(chunks, func(c packed) bool { return !s.pending.wants(c.image) })
	if len(chunks) == 0 {
		return broken
	}
	first := chunks[0].image
	if err := s.putChunks(r, first.Dim.Key, chunks, b); err != nil {
		return err
	}
	if err := s.saveEntities(s.region(first.Dim.Key, entityDir, first.Pos), chunks); err != nil {
		return err
	}
	for _, c := range chunks {
		s.pending.done(c.image)
	}
	return broken
}

// putChunks begins with the points of interest, so that a crash cannot leave new blocks with some that still count as good.
func (s *Store) putChunks(r *region, d key.Key, chunks []packed, b *buffers) error {
	if err := s.saveInterest(s.region(d, poiDir, chunks[0].image.Pos), chunks, b); err != nil {
		return err
	}
	records := make([]record, len(chunks))
	for i, c := range chunks {
		records[i] = record{index: indexOf(c.image.Pos), kind: byte(s.compress), data: c.chunk}
	}
	return r.put(records)
}

func (s *Store) saveEntities(k regionKey, chunks []packed) error {
	records := make([]record, len(chunks))
	for i, c := range chunks {
		records[i] = record{index: indexOf(c.image.Pos), kind: byte(s.compress), data: c.entities}
	}
	return s.store(k, records)
}

func (s *Store) saveInterest(k regionKey, chunks []packed, b *buffers) error {
	some := slices.ContainsFunc(chunks, func(c packed) bool { return c.places != nil })
	r, done, err := s.files.use(k, some)
	if r == nil {
		return err
	}
	defer done()
	var records []record
	for _, c := range chunks {
		i := indexOf(c.image.Pos)
		if c.places == nil && !r.has(i) {
			continue
		}
		if c.known {
			if old, err := s.read(k, c.image.Pos, b); err == nil && c.places != nil && bytes.Equal(old, c.places) {
				continue
			}
			rec := record{index: i, kind: byte(s.compress)}
			if c.places != nil {
				rec.data = s.record(c.places, b)
			}
			records = append(records, rec)
			continue
		}
		raw, err := s.read(k, c.image.Pos, b)
		if errors.Is(err, errDamaged) {
			continue // vanilla then searches anyway
		}
		if err != nil {
			return err
		}
		if _, poi, err := nbt.Decode(raw); err == nil && distrust(poi) {
			b.raw = nbt.Encode(b.raw[:0], "", poi)
			records = append(records, record{index: i, kind: byte(s.compress), data: s.record(b.raw, b)})
		}
	}
	return r.put(records)
}

// Sync waits for the device and closes the files of a dimension that nobody uses, so that its folder can be deleted.
func (s *Store) Sync(ctx context.Context, d *world.Dimension) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.ruins.drop(d.Key)
	dir := s.folder(d.Key)
	return s.files.sync(filepath.Join(dir, regionDir), filepath.Join(dir, entityDir), filepath.Join(dir, poiDir))
}

// Abandon must come after the last Save and Return of the dimension. What is still aside stays on the disk until somebody opens that world again.
func (s *Store) Abandon(d *world.Dimension) {
	s.pending.drop(d.Key)
	s.aside.leave(d.Key)
}

// Close waits for Save, writes everything to the device and fails when an image from Freeze was never saved.
func (s *Store) Close() error {
	s.saving.Lock()
	defer s.saving.Unlock()
	err := s.files.close()
	if n := s.pending.len(); n > 0 {
		err = errors.Join(err, fmt.Errorf("%d chunks were not saved", n))
	}
	s.whole = err == nil
	return err
}
