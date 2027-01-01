package plugapi

import (
	"context"
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// pluginThread serves threads of the plugin host other than the server thread. Its ops run whenever the tick goroutine waits,
// so they never wait themselves: what is not loaded is read on another goroutine and stays out of the world.
type pluginThread struct {
	ops
	voice
	retry *Retry
}

func (t pluginThread) BlockGet(w int32, p geom.BlockPos) (registry.State, error) {
	if !t.ops.api.loaded(w, p.Chunk()) {
		return 0, t.retry
	}
	return t.ops.BlockGet(w, p)
}

func (t pluginThread) BlockView(w int32, p geom.BlockPos) (BlockView, error) {
	if !t.ops.api.loaded(w, p.Chunk()) {
		return BlockView{}, t.retry
	}
	return t.ops.BlockView(w, p)
}

func (t pluginThread) BlockSection(w, x, y, z int32) ([]byte, error) {
	if !t.ops.api.loaded(w, geom.ChunkPos{X: x, Z: z}) {
		return nil, t.retry
	}
	return t.ops.BlockSection(w, x, y, z)
}

func (t pluginThread) BlockLight(w, x, y, z int32) ([]byte, error) {
	if !t.ops.api.loaded(w, geom.ChunkPos{X: x, Z: z}) {
		return nil, t.retry
	}
	return t.ops.BlockLight(w, x, y, z)
}

func (t pluginThread) BlockBiomes(w, x, y, z int32) ([]byte, error) {
	if !t.ops.api.loaded(w, geom.ChunkPos{X: x, Z: z}) {
		return nil, t.retry
	}
	return t.ops.BlockBiomes(w, x, y, z)
}

func (t pluginThread) WorldTiles(w, x, z int32) ([]geom.BlockPos, error) {
	if !t.ops.api.loaded(w, geom.ChunkPos{X: x, Z: z}) {
		return nil, t.retry
	}
	return t.ops.WorldTiles(w, x, z)
}

func (t pluginThread) WorldHighest(w, x, z int32, kind uint8) (int32, error) {
	if !t.ops.api.loaded(w, geom.ChunkPos{X: x >> 4, Z: z >> 4}) {
		return 0, t.retry
	}
	return t.ops.WorldHighest(w, x, z, kind)
}

func (t pluginThread) WorldHeightMap(w, x, z int32, kind uint8) ([]int32, error) {
	if !t.ops.api.loaded(w, geom.ChunkPos{X: x, Z: z}) {
		return nil, t.retry
	}
	return t.ops.WorldHeightMap(w, x, z, kind)
}

func (t pluginThread) WorldGet(w int32, field string) (any, error) {
	if at, ok := generatedAt(field); ok && !t.ops.api.loaded(w, at) {
		return nil, t.retry
	}
	return t.ops.WorldGet(w, field)
}

// WorldSpawnPoint does not hold up the ticks for the spawn of a new world.
func (t pluginThread) WorldSpawnPoint(w int32) (Loc, error) {
	l, err := t.ops.api.level(w)
	if err != nil {
		return Loc{}, err
	}
	known := t.ops.api.game.Worlds.Seeking(l)
	if known == nil {
		return t.ops.WorldSpawnPoint(w)
	}
	return Loc{}, &Retry{With: prepared{spawn: func() (Loc, error) { return t.ops.spawnOnce(known, w) }}}
}

func (t pluginThread) WorldChunkData(w, x, z int32) (any, error) {
	if !t.ops.api.loaded(w, geom.ChunkPos{X: x, Z: z}) {
		return nil, t.retry
	}
	return t.ops.WorldChunkData(w, x, z)
}

// BlockInventory gives out nothing for a chunk that is not loaded, because its containers are not in the world.
func (t pluginThread) BlockInventory(w int32, p geom.BlockPos, whole bool) (int32, error) {
	if !t.ops.api.loaded(w, p.Chunk()) {
		return noShelf, ErrUnloaded
	}
	return t.ops.BlockInventory(w, p, whole)
}

// InvSet and InvSetAll fail for a container whose chunk has left the world, because nobody would save what they put in.
func (t pluginThread) InvSet(id, slot int32, it item.Stack) error {
	if x := t.ops.api.shelves.byID[id]; x != nil && x.away() {
		return ErrUnloaded
	}
	return t.ops.InvSet(id, slot, it)
}

func (t pluginThread) InvSetAll(id int32, items []item.Stack) error {
	if x := t.ops.api.shelves.byID[id]; x != nil && x.away() {
		return ErrUnloaded
	}
	return t.ops.InvSetAll(id, items)
}

func (t pluginThread) ServerOffline(id [16]byte) (any, error) {
	if c, ok := t.ops.api.savedPlayer(id); ok {
		return c, nil
	}
	return nil, t.retry
}

func (t pluginThread) ServerKnown() ([]Profile, error) { return nil, t.retry }

// spawnOnce waits until the spawn of a world is known, but not on the tick goroutine.
func (o ops) spawnOnce(known <-chan struct{}, w int32) (Loc, error) {
	type answer struct {
		at  Loc
		err error
	}
	ctx, cancel := context.WithTimeout(context.Background(), landLimit)
	defer cancel()
	asked := make(chan answer, 1)
	select {
	case <-known:
	case <-ctx.Done():
		return Loc{}, missing(ctx.Err())
	}
	if !o.api.opt.Loop.TryReenter(func() {
		at, err := o.WorldSpawnPoint(w)
		asked <- answer{at, err}
	}) {
		return Loc{}, fmt.Errorf("%w: too many calls are waiting", ErrInternal)
	}
	select {
	case a := <-asked:
		return a.at, a.err
	case <-ctx.Done():
		return Loc{}, missing(ctx.Err())
	}
}

// detached answers ops on a goroutine that may block.
type detached struct{ ops }

// tries is how often a chunk may come and go while somebody looks for it.
const tries = 3

// read calls f with a chunk, in the world or not. In the world f runs on the tick goroutine.
func (d detached) read(w int32, p geom.ChunkPos, create bool, f func(*world.Column)) error {
	l, err := d.api.level(w)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	for range tries {
		var c *world.Column
		if c, err = d.api.game.Chunks.Peek(ctx, l, p, create); err == nil {
			defer c.Release()
			f(c)
			return nil
		}
		found, asked := false, make(chan struct{})
		if !d.api.opt.Loop.TryReenter(func() {
			defer close(asked)
			if c := l.Blocks.Column(p); c != nil {
				found = true
				f(c)
			}
		}) {
			return fmt.Errorf("%w: too many calls are waiting", ErrInternal)
		}
		select {
		case <-asked:
		case <-ctx.Done():
			return missing(ctx.Err())
		}
		if found {
			return nil
		}
	}
	return missing(err)
}

func (d detached) BlockGet(w int32, p geom.BlockPos) (s registry.State, err error) {
	err = d.read(w, p.Chunk(), true, func(c *world.Column) { s = c.Get(p.X, p.Y, p.Z) })
	return s, err
}

func (d detached) BlockView(w int32, p geom.BlockPos) (v BlockView, err error) {
	err = d.read(w, p.Chunk(), true, func(c *world.Column) {
		v = viewIn(c, p)
		if e := c.Entity(p); e != nil && e.Extra != nil {
			v.Data = e.Extra.Clone()
		}
	})
	return v, err
}

func (d detached) BlockSection(w, x, y, z int32) ([]byte, error) {
	return d.section(w, x, y, z, (*section).blocks)
}
func (d detached) BlockLight(w, x, y, z int32) ([]byte, error) {
	return d.section(w, x, y, z, (*section).light)
}
func (d detached) BlockBiomes(w, x, y, z int32) ([]byte, error) {
	return d.section(w, x, y, z, (*section).biomes)
}

func (d detached) section(w, x, y, z int32, part func(*section, *world.Column, int32) []byte) (b []byte, err error) {
	var s section
	err = d.read(w, geom.ChunkPos{X: x, Z: z}, true, func(c *world.Column) { b = part(&s, c, y) })
	return b, err
}

func (d detached) WorldTiles(w, x, z int32) (list []geom.BlockPos, err error) {
	err = d.read(w, geom.ChunkPos{X: x, Z: z}, true, func(c *world.Column) { list = tilesOf(c) })
	return list, err
}

func (d detached) WorldHighest(w, x, z int32, kind uint8) (y int32, err error) {
	at, err := heightmap(kind)
	if err != nil {
		return 0, err
	}
	err = d.read(w, geom.ChunkPos{X: x >> 4, Z: z >> 4}, true, func(c *world.Column) { y = c.Height(at, x, z) - 1 })
	return y, err
}

func (d detached) WorldHeightMap(w, x, z int32, kind uint8) (heights []int32, err error) {
	at, err := heightmap(kind)
	if err != nil {
		return nil, err
	}
	err = d.read(w, geom.ChunkPos{X: x, Z: z}, true, func(c *world.Column) { heights = columnHeights(c, at) })
	return heights, err
}

func (d detached) WorldGet(w int32, field string) (any, error) {
	at, _ := generatedAt(field)
	return truth(d.generated(w, at)), nil
}

// generated takes every failure for a chunk that is not there.
func (d detached) generated(w int32, at geom.ChunkPos) bool {
	return d.read(w, at, false, func(*world.Column) {}) == nil
}

func (d detached) WorldChunkData(w, x, z int32) (data any, err error) {
	err = d.read(w, geom.ChunkPos{X: x, Z: z}, true, func(c *world.Column) { data = chunkValues(c).Clone() })
	return data, err
}

func (d detached) ServerOffline(id [16]byte) (any, error) {
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	return d.api.offline(ctx, id)
}

func (d detached) ServerKnown() ([]Profile, error) {
	ctx, cancel := context.WithTimeout(context.Background(), patience)
	defer cancel()
	return d.api.everybody(ctx)
}
