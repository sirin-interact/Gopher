package anvil

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

const adoptedAtOnce = 16 // region files, which mostly wait for the disk

// statusLast is the last step before a chunk is finished. Chunks from 1.12 that are finished can have it as well, and players were in those.
const statusLast = "minecraft:spawn"

// Adopt moves chunks that are only begun from another folder of region files into the world, where every server looks for them, and returns how
// many. What the world has finished, has saved since or cannot read is never replaced. It comes after Close, and does nothing when that failed.
// A dimension of which something is still aside has to wait: that may have finished these chunks, and belongs to the files as they are.
func (s *Store) Adopt(ctx context.Context, d key.Key, from string) (moved int, err error) {
	s.saving.RLock()
	whole := s.whole
	s.saving.RUnlock()
	if !whole {
		return 0, nil
	}
	there, err := os.Stat(from)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	here, err := os.Stat(filepath.Join(s.folder(d), regionDir))
	if errors.Is(err, fs.ErrNotExist) { // the world is gone, or has no land that would need its surroundings
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if os.SameFile(here, there) {
		return 0, fmt.Errorf("%s is the folder of the world itself", from)
	}
	found, err := RegionFiles(from)
	if err != nil || len(found) == 0 {
		return 0, err
	}
	if err := s.nothingAside(d); err != nil {
		return 0, err
	}
	all := slices.Collect(maps.Keys(found))
	counts, errs := make([]int, len(all)), make([]error, len(all)+1)
	errs[len(all)] = work.Each(ctx, adoptedAtOnce, len(all), func(i int) error {
		again := &Store{ // for each file, so that nobody else hears that its device has failed
			dialect: s.dialect, folder: s.folder, compress: s.compress, log: s.log,
			files: files{disk: s.files.disk, durable: s.files.durable, limit: mostOpen, open: map[regionKey]*openFile{}},
		}
		at := all[i]
		n, err := again.adopt(ctx, d, from, at[0], at[1])
		if counts[i] = n; err != nil {
			err = fmt.Errorf("move chunks of %s: %w", filepath.Join(from, found[at]), err)
		}
		errs[i] = errors.Join(err, again.files.close())
		return nil
	})
	for _, n := range counts {
		moved += n
	}
	return moved, errors.Join(errs...)
}

// adopt empties a region file as far as it can, and removes it when nothing is left.
func (s *Store) adopt(ctx context.Context, d key.Key, from string, x, z int32) (moved int, err error) {
	old, err := openRegion(s.files.disk, from, x, z, false, false)
	if err != nil {
		return 0, err
	}
	moved, empty, err := s.empty(ctx, d, old)
	if err = errors.Join(err, old.close()); err == nil && empty {
		err = s.files.disk.remove(old.name())
	}
	return moved, err
}

func (s *Store) empty(ctx context.Context, d key.Key, old *region) (moved int, empty bool, err error) {
	var all []int
	for i := range perRegion {
		if old.has(i) {
			all = append(all, i)
		}
	}
	var over []record
	for part := range slices.Chunk(all, batch) {
		chunks, useless := make([]packed, len(part)), make([]bool, len(part))
		if err := work.Each(ctx, runtime.GOMAXPROCS(0), len(part), func(n int) (err error) {
			chunks[n], useless[n], err = s.judge(d, old, part[n])
			return err
		}); err != nil {
			return moved, false, err
		}
		for n, i := range part {
			if useless[n] || chunks[n].chunk != nil {
				over = append(over, record{index: i})
			}
		}
		chunks = slices.DeleteFunc(chunks, func(c packed) bool { return c.chunk == nil })
		if err := s.settleIn(d, chunks); err != nil {
			return moved, false, err
		}
		moved += len(chunks)
	}
	if moved > 0 { // the device needs them before the other file forgets them
		dir := s.folder(d)
		if err := s.files.sync(filepath.Join(dir, regionDir), filepath.Join(dir, poiDir)); err != nil {
			return moved, false, err
		}
	}
	if err := old.put(over); err != nil {
		return moved, false, err
	}
	return moved, len(over) == len(all), nil
}

// judge returns a chunk of another region file in the form for the world when it is to go there. It is useless when the world has a better one.
// Everything else stays in the other file.
func (s *Store) judge(d key.Key, old *region, i int) (c packed, useless bool, err error) {
	p := geom.ChunkPos{X: old.x<<5 + int32(i&31), Z: old.z<<5 + int32(i>>5)}
	b := bufferPool.Get().(*buffers)
	defer b.free()
	r, done, err := s.files.use(s.region(d, regionDir, p), false)
	if err != nil {
		return c, false, err
	}
	if r != nil {
		defer done()
	}
	last := false // the world has all but the last step
	if r != nil && r.has(i) {
		if r.savedAt(i) >= old.savedAt(i) {
			return c, true, nil
		}
		t, _, err := r.tree(i, b)
		if errors.Is(err, errDamaged) {
			return c, false, nil
		}
		if err != nil {
			return c, false, err
		}
		if t.status() == statusFull {
			return c, true, nil
		}
		lived, _ := t.number(keyInhabited)
		if last = t.status() == statusLast; !t.begun() || last && lived > 0 {
			return c, false, nil
		}
	}
	t, raw, err := old.tree(i, b)
	if errors.Is(err, errDamaged) {
		return c, false, nil
	}
	if err != nil {
		return c, false, err
	}
	x, _ := t.number(keyX)
	z, _ := t.number(keyZ)
	if t.version != s.dialect.version || x != int64(p.X) || z != int64(p.Z) || !t.begun() || last && t.status() != statusLast {
		return c, false, nil
	}
	return packed{image: &world.Image{Pos: p}, chunk: s.record(raw, b)}, false, nil
}

func (s *Store) settleIn(d key.Key, chunks []packed) error {
	if len(chunks) == 0 {
		return nil
	}
	b := bufferPool.Get().(*buffers)
	defer b.free()
	r, done, err := s.files.use(s.region(d, regionDir, chunks[0].image.Pos), true)
	if err != nil {
		return err
	}
	defer done()
	return s.putChunks(r, d, chunks, b)
}

// begun reports whether a generator has only begun with a chunk of any version. It does not with those from before 1.18, which say so in
// another place, and with those that were finished in a world that has become deeper.
func (t *tree) begun() bool {
	status := t.status()
	return status != "" && status != statusFull && t.find("below_zero_retrogen") == nil && t.find("retrogen") == nil
}
