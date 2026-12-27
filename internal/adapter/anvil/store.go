// Package anvil stores chunks, their entities and their points of interest in region files.
package anvil

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

const (
	regionDir = "region"
	entityDir = "entities"
	poiDir    = "poi"
)

// batch is how many chunks of a region file are written together.
const batch = 64

type Options struct {
	Data *registry.Data
	// Folder returns the directory in which region, entities and poi of a dimension are.
	Folder      func(key.Key) string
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
	compress Compression
	upgrader port.Upgrader
	log      log.Logger
	files    files
	pending  pending
	tellOld  sync.Once
	saving   sync.RWMutex // held for reading by Save, so that Close waits for it

	copying sync.Mutex
	copied  map[string]bool // files that were copied because of damage
}

var _ port.ChunkStore = (*Store)(nil)

func New(o Options) (*Store, error) { return newStore(o, osDisk{}) }

func newStore(o Options, d disk) (*Store, error) {
	c, err := newDialect(o.Data)
	if err != nil {
		return nil, fmt.Errorf("chunk store: %w", err)
	}
	if o.Compression == 0 {
		o.Compression = Deflate
	}
	return &Store{
		dialect:  c,
		folder:   o.Folder,
		compress: o.Compression,
		upgrader: o.Upgrader,
		log:      o.Log,
		files:    files{disk: d, durable: o.Durable, limit: mostOpen, open: map[regionKey]*openFile{}},
		pending:  pending{chunks: map[chunkKey]*waiting{}},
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

func (s *Store) region(d key.Key, folder string, p geom.ChunkPos) regionKey {
	return regionKey{filepath.Join(s.folder(d), folder), p.X >> 5, p.Z >> 5}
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
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if im := s.pending.newest(chunkKey{d.Key, p}); im != nil {
		return s.thaw(im, d)
	}
	b := bufferPool.Get().(*buffers)
	defer b.free()
	c, entities, err := s.load(ctx, d, p, b)
	var extra *nbt.Compound
	var status unfinished
	switch {
	case err == nil:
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

func (s *Store) load(ctx context.Context, d *world.Dimension, p geom.ChunkPos, b *buffers) (*world.Column, []*nbt.Compound, error) {
	raw, err := s.read(s.region(d.Key, regionDir, p), p, b)
	if err != nil || raw == nil {
		return nil, nil, err
	}
	t, err := s.current(raw, func(from int32) ([]byte, error) { return s.upgrader.Chunk(ctx, d.Key, from, raw) })
	if err != nil {
		return nil, nil, err
	}
	c, entities, err := s.dialect.column(t, d, p)
	if err != nil {
		return nil, nil, err
	}
	saved, err := s.loadEntities(ctx, d, p, b)
	if err != nil {
		c.Release()
		return nil, nil, err
	}
	return c, append(entities, saved...), nil
}

// errOld marks data that nobody here can upgrade.
var errOld = errors.New("saved by an older version")

// current reads NBT and has it upgraded when it is from an older version.
func (s *Store) current(raw []byte, upgrade func(from int32) ([]byte, error)) (*tree, error) {
	t, err := readTree(raw)
	if err != nil || t.version == s.dialect.version {
		return t, err
	}
	if t.version > s.dialect.version {
		return nil, damaged("saved by a newer version, data version %d", t.version)
	}
	if s.upgrader == nil {
		return nil, errOld
	}
	if raw, err = upgrade(t.version); err != nil {
		return nil, err
	}
	return readTree(raw)
}

func (s *Store) loadEntities(ctx context.Context, d *world.Dimension, p geom.ChunkPos, b *buffers) ([]*nbt.Compound, error) {
	k := s.region(d.Key, entityDir, p)
	raw, err := s.read(k, p, b)
	if raw == nil && err == nil {
		return nil, nil
	}
	upgraded := false
	var entities []*nbt.Compound
	if err == nil {
		var t *tree
		t, err = s.current(raw, func(from int32) ([]byte, error) {
			u, ok := s.upgrader.(EntityUpgrader)
			if !ok {
				return nil, errOld
			}
			upgraded = true
			return u.Entities(ctx, from, raw)
		})
		if err == nil {
			entities, err = readEntities(t, p)
		}
	}
	if errors.Is(err, errDamaged) {
		// The blocks are fine, so the chunk is used and will be saved again. That would lose what is left of the entities.
		s.log.Errorf("The entities of chunk %d,%d in %s are lost, a copy of the file is kept: %v", p.X, p.Z, d.Key, err)
		r := region{dir: k.dir, x: k.x, z: k.z}
		return nil, errors.Join(s.keepCopy(r.name()), s.keepCopy(r.externalName(indexOf(p))))
	}
	if upgraded {
		dropLegacy(entities)
	}
	return entities, err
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
		entities = compounds(list)
	}
	return c, entities, nil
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
		for part := range slices.Chunk(group, batch) {
			if err := ctx.Err(); err != nil {
				return errors.Join(append(errs, err)...)
			}
			if err := s.saveRegion(k, part); err != nil {
				errs = append(errs, fmt.Errorf("save %d chunks of %s: %w", len(part), part[0].Dim.Key, err))
			}
		}
	}
	return errors.Join(errs...)
}

type packed struct {
	image           *world.Image
	chunk, entities []byte
}

func (s *Store) pack(im *world.Image, b *buffers) packed {
	out := packed{image: im}
	b.raw = s.dialect.appendChunk(b.raw[:0], im)
	out.chunk = s.record(b.raw, b)
	if v, ok := im.NBT.Get(frozenEntities); ok {
		b.raw = s.dialect.appendEntities(b.raw[:0], im.Pos, v.(nbt.Raw))
		out.entities = s.record(b.raw, b)
	}
	return out
}

func (s *Store) record(raw []byte, b *buffers) []byte {
	b.more = s.compress.compress(append(b.more[:0], make([]byte, recordHead)...), raw)
	return append(make([]byte, 0, partsOf(b.more)*sector), b.more...)
}

func (s *Store) saveRegion(k regionKey, images []*world.Image) error {
	b := bufferPool.Get().(*buffers)
	defer b.free()
	var chunks []packed
	for _, im := range images {
		if s.pending.wants(im) {
			chunks = append(chunks, s.pack(im, b))
		}
	}
	r, done, err := s.files.use(k, true)
	if err != nil {
		return err
	}
	defer done()
	r.saving.Lock()
	defer r.saving.Unlock()
	chunks = slices.DeleteFunc(chunks, func(c packed) bool { return !s.pending.wants(c.image) })
	if len(chunks) == 0 {
		return nil
	}
	first := chunks[0].image
	// This comes first, so that a crash cannot leave new blocks with points of interest that still count as good.
	if err := s.saveInterest(s.region(first.Dim.Key, poiDir, first.Pos), chunks, b); err != nil {
		return err
	}
	records := make([]record, len(chunks))
	for i, c := range chunks {
		records[i] = record{index: indexOf(c.image.Pos), kind: byte(s.compress), data: c.chunk}
	}
	if err := r.put(records); err != nil {
		return err
	}
	if err := s.saveEntities(s.region(first.Dim.Key, entityDir, first.Pos), chunks); err != nil {
		return err
	}
	for _, c := range chunks {
		s.pending.done(c.image)
	}
	return nil
}

func (s *Store) saveEntities(k regionKey, chunks []packed) error {
	some := slices.ContainsFunc(chunks, func(c packed) bool { return c.entities != nil })
	r, done, err := s.files.use(k, some)
	if r == nil {
		return err
	}
	defer done()
	var records []record
	for _, c := range chunks {
		if i := indexOf(c.image.Pos); c.entities != nil || r.has(i) {
			records = append(records, record{index: i, kind: byte(s.compress), data: c.entities})
		}
	}
	return r.put(records)
}

func (s *Store) saveInterest(k regionKey, chunks []packed, b *buffers) error {
	r, done, err := s.files.use(k, false)
	if r == nil {
		return err
	}
	defer done()
	var records []record
	for _, c := range chunks {
		i := indexOf(c.image.Pos)
		if !r.has(i) {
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
	dir := s.folder(d.Key)
	return s.files.sync(filepath.Join(dir, regionDir), filepath.Join(dir, entityDir), filepath.Join(dir, poiDir))
}

// Close waits for Save, writes everything to the device and fails when an image from Freeze was never saved.
func (s *Store) Close() error {
	s.saving.Lock()
	defer s.saving.Unlock()
	err := s.files.close()
	if n := s.pending.len(); n > 0 {
		err = errors.Join(err, fmt.Errorf("%d chunks were not saved", n))
	}
	return err
}
