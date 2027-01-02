package client

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

// chunkMargin is how far outside of the view distance a client still accepts chunks.
const chunkMargin = 3

func (b *Bot) onCenter(r *layout.Reader) error {
	b.center, b.centered = geom.ChunkPos{X: r.VarInt(), Z: r.VarInt()}, true
	if b.revived {
		b.revived = false
		maps.DeleteFunc(b.world.columns, func(p geom.ChunkPos, _ *column) bool { return b.inView(p) != nil })
	}
	return nil
}

func (b *Bot) onRadius(r *layout.Reader) error {
	b.view = r.VarInt()
	return nil
}

func (b *Bot) onBatchStart(*layout.Reader) error {
	if b.batch >= 0 {
		return fmt.Errorf("%w: the previous batch is still open", errOrder)
	}
	b.batched, b.batch, b.batchStarted = true, 0, time.Now()
	return nil
}

func (b *Bot) onBatchEnd(r *layout.Reader) error {
	n := r.VarInt()
	if !b.awake && !b.options.Lenient { // a real client loses the connection when it has to answer now
		return fmt.Errorf("%w: a batch ends before the client has said anything", errOrder)
	}
	if b.batch < 0 {
		return fmt.Errorf("%w: no batch is open", errOrder)
	}
	if int(n) != b.batch && !b.options.Lenient { // plugins that work on chunks in the background let the start of the next batch pass
		return fmt.Errorf("announces %d chunks after %d", n, b.batch)
	}
	if n > 0 {
		mean := time.Since(b.batchStarted) / time.Duration(n)
		if b.chunkTime == 0 {
			b.chunkTime = mean
		}
		b.chunkTime = (3*b.chunkTime + mean) / 4
	}
	b.batch = -1
	for p := range b.world.columns {
		if err := b.inView(p); err != nil {
			if b.world.leftovers[p] {
				delete(b.world.columns, p)
				delete(b.world.leftovers, p)
				continue
			}
			return fmt.Errorf("%w, but the server never took it back", err)
		}
	}
	rate := float32(maxChunkRate)
	if b.chunkTime > 0 {
		rate = min(rate, float32(batchBudget)/float32(b.chunkTime))
	}
	b.send("chunk_batch_received", func(w *wire.Writer) { w.F32(rate) })
	return nil
}

func (b *Bot) inView(p geom.ChunkPos) error {
	if !b.centered {
		return fmt.Errorf("%w: chunk %d %d before the center of the view", errOrder, p.X, p.Z)
	}
	if reach := max(b.view, 2) + chunkMargin; abs(p.X-b.center.X) > reach || abs(p.Z-b.center.Z) > reach {
		return fmt.Errorf("chunk %d %d is too far from the center %d %d for a view distance of %d", p.X, p.Z, b.center.X, b.center.Z, b.view)
	}
	return nil
}

func (b *Bot) onChunk(r *layout.Reader) error {
	p := geom.ChunkPos{X: r.I32(), Z: r.I32()}
	switch {
	case b.batch >= 0:
		b.batch++
	case b.batched && !b.options.Lenient: // Paper sends some chunks on their own
		return fmt.Errorf("%w: outside of a batch", errOrder)
	}
	if err := b.inView(p); err != nil {
		return err
	}
	chunk, err := b.game.chunks.read(r, b.world.dim)
	if err != nil {
		return fmt.Errorf("chunk %d %d: %w", p.X, p.Z, err)
	}
	b.world.columns[p] = &column{chunk: chunk}
	delete(b.world.leftovers, p)
	b.stats.Chunks++
	return nil
}

// Settle waits for the inventory, the chunks within the view distance
// and the end of any open batch or bundle.
func (b *Bot) Settle(ctx context.Context) error {
	_, err := b.settle(ctx, false)
	return err
}

// FinalStats waits as Settle does, including the outer chunks Gopher sends.
// It takes the snapshot under the same lock as the final check. On error
// it returns the partial counts for the report.
func (b *Bot) FinalStats(ctx context.Context) (Stats, error) {
	return b.settle(ctx, true)
}

func (b *Bot) settle(ctx context.Context, fullView bool) (Stats, error) {
	var stats Stats
	var missing error
	err := b.await(ctx, func() (bool, error) {
		if missing = b.owed(fullView); missing != nil {
			return false, nil
		}
		stats = b.stats
		return true, nil
	})
	if err != nil {
		if ctx.Err() != nil && missing != nil {
			err = fmt.Errorf("%w: %w", err, missing)
		}
		return b.Stats(), err
	}
	return stats, nil
}

func (b *Bot) owed(fullView bool) error {
	at := blockAt(b.body.pos).Chunk()
	switch {
	case !b.spawned:
		return errors.New("the bot is not in the world")
	case !b.windows.known:
		return errors.New("the inventory is missing")
	case b.batch >= 0:
		return errors.New("the last batch of chunks has no end")
	case b.bundle >= 0:
		return errors.New("the last bundle has no end")
	case abs(at.X-b.center.X) > 1 || abs(at.Z-b.center.Z) > 1:
		return fmt.Errorf("the center of the view is chunk %d %d, the bot is in %d %d", b.center.X, b.center.Z, at.X, at.Z)
	}
	view := min(b.view, int32(b.options.View))
	for x := -view; x <= view; x++ {
		for z := -view; z <= view; z++ {
			if !expectedChunk(x, z, view, fullView) {
				continue
			}
			p := geom.ChunkPos{X: b.center.X + x, Z: b.center.Z + z}
			if b.world.columns[p] == nil {
				return fmt.Errorf("chunk %d %d is missing", p.X, p.Z)
			}
		}
	}
	return nil
}

func expectedChunk(x, z, view int32, fullView bool) bool {
	if !fullView {
		return x*x+z*z <= view*view
	}
	// Match publish.area.has. A closed batch can still leave another
	// batch of chunks at the edge of the view on its way.
	dx, dz := max(0, abs(x)-1), max(0, abs(z)-1)
	return dx*dx+dz*dz < view*view
}

// Around counts the chunks within a distance of the one where the bot is, and those of them that it has. The edge of the view does not count.
func (b *Bot) Around(distance int32) (there, all int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.around(distance)
}

func (b *Bot) around(distance int32) (there, all int) {
	at := blockAt(b.body.pos).Chunk()
	distance = min(distance, b.view-1)
	for x := at.X - distance; x <= at.X+distance; x++ {
		for z := at.Z - distance; z <= at.Z+distance; z++ {
			if all++; b.world.columns[geom.ChunkPos{X: x, Z: z}] != nil {
				there++
			}
		}
	}
	return there, all
}

// Arrive waits until the server has moved the bot to a place, whatever the height, and has sent all chunks within a distance of it.
func (b *Bot) Arrive(ctx context.Context, x, z float64, distance int32) error {
	return b.await(ctx, func() (bool, error) {
		if b.body.pos.X != x || b.body.pos.Z != z {
			return false, nil
		}
		there, all := b.around(distance)
		return there == all, nil
	})
}

func (b *Bot) loaded(p geom.ChunkPos) (*column, error) {
	c := b.world.columns[p]
	if c == nil {
		return nil, fmt.Errorf("%w: chunk %d %d is not loaded", errOrder, p.X, p.Z)
	}
	return c, nil
}

func (b *Bot) onLight(r *layout.Reader) error {
	if _, err := b.loaded(geom.ChunkPos{X: r.VarInt(), Z: r.VarInt()}); err != nil {
		return err
	}
	return r.ReadLight(b.world.dim)
}

func (b *Bot) onBiomes(r *layout.Reader) error {
	for range r.VarInt() {
		if _, err := b.loaded(chunkPos(r)); err != nil {
			return err
		}
		if err := r.ReadBiomes(b.world.dim); err != nil {
			return err
		}
	}
	return nil
}

func (b *Bot) onForget(r *layout.Reader) error {
	p := chunkPos(r)
	if b.world.columns[p] == nil && b.former.columns[p] == nil {
		return fmt.Errorf("%w: chunk %d %d is not loaded", errOrder, p.X, p.Z)
	}
	delete(b.world.columns, p)
	delete(b.former.columns, p)
	return nil
}

func chunkPos(r *layout.Reader) geom.ChunkPos {
	v := r.I64()
	return geom.ChunkPos{X: int32(v), Z: int32(v >> 32)}
}

func (b *Bot) onBlock(r *layout.Reader) error {
	p := blockPos(r)
	return b.setBlock(p, registry.State(r.VarInt()))
}

func (b *Bot) onBlocks(r *layout.Reader) error {
	section := r.I64()
	x, y, z := int32(section>>42)<<4, int32(section<<44>>44)<<4, int32(section<<22>>42)<<4
	for range r.VarInt() {
		v := r.VarLong()
		cell := int32(v & 0xFFF)
		if err := b.setBlock(geom.BlockPos{X: x | cell>>8, Y: y | cell&15, Z: z | cell>>4&15}, registry.State(v>>12)); err != nil {
			return err
		}
	}
	return nil
}

func (b *Bot) setBlock(p geom.BlockPos, s registry.State) error {
	c, err := b.loaded(p.Chunk())
	if err != nil {
		return err
	}
	y := p.Y - b.world.dim.MinY
	if y < 0 || y >= b.world.dim.Height() {
		return fmt.Errorf("block %v is outside of the world", p)
	}
	if c.edits == nil {
		c.edits = map[int32]registry.State{}
	}
	c.edits[cellOf(p, y)] = s
	b.stats.Blocks++
	return nil
}

func cellOf(p geom.BlockPos, y int32) int32 { return y<<8 | p.Z&15<<4 | p.X&15 }

// block returns the state at p, air above and below the world, and false when the chunk is not loaded.
func (b *Bot) block(p geom.BlockPos) (registry.State, bool) {
	c := b.world.columns[p.Chunk()]
	if c == nil {
		return 0, false
	}
	y := p.Y - b.world.dim.MinY
	if y < 0 || y >= b.world.dim.Height() {
		return 0, true
	}
	cell := cellOf(p, y)
	if s, ok := c.edits[cell]; ok {
		return s, true
	}
	return c.chunk.Sections[y>>4].At(int(cell & 0xFFF)), true
}

func (b *Bot) onBlockEntity(r *layout.Reader) error {
	p, kind := blockPos(r), registry.ID(r.VarInt())
	if _, err := b.loaded(p.Chunk()); err != nil {
		return err
	}
	s, _ := b.block(p)
	if block := b.game.data.BlockOf(s); block.Entity != kind {
		return fmt.Errorf("%s at %v has no block entity of type %d", block.Key, p, kind)
	}
	if b.world.written == nil {
		b.world.written = map[geom.BlockPos]string{}
	}
	b.world.written[p] = string(r.Rest())
	return nil
}

// Written returns the last data of the block entity at p that came in a packet of its own, as it was on the wire.
func (b *Bot) Written(p geom.BlockPos) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.world.written[p]
}

func (b *Bot) onBlockEvent(r *layout.Reader) error {
	_, err := b.loaded(blockPos(r).Chunk())
	return err
}

func (b *Bot) onAcknowledge(r *layout.Reader) error {
	n := r.VarInt()
	if n == 0 && b.aborted > 0 {
		b.aborted--
		return nil
	}
	if n <= b.oldSequence && n > b.sequence {
		return nil
	}
	if n <= b.acknowledged || n > b.sequence {
		return fmt.Errorf("%w: %d, the last ones were %d and sent %d", errOrder, n, b.acknowledged, b.sequence)
	}
	b.acknowledged = n
	return nil
}

func abs(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}
