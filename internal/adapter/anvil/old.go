package anvil

import (
	"bytes"
	"context"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// oldChunk is a chunk of which at least a part was saved by an older version.
type oldChunk struct {
	store    *Store
	dim      *world.Dimension
	pos      geom.ChunkPos
	blocks   []byte
	entities []byte // nil without any
	renewed  bool   // the entities were upgraded
}

// setAside copies what buffers hold and are about to hold.
func (s *Store) setAside(d *world.Dimension, p geom.ChunkPos, raw []byte, b *buffers) (*oldChunk, error) {
	o := &oldChunk{store: s, dim: d, pos: p, blocks: bytes.Clone(raw)}
	entities, _, _, err := s.readEntities(d, p, b)
	o.entities = bytes.Clone(entities)
	return o, err
}

// upgrade leaves the chunk as it is when it fails, so that it can be repeated.
func (o *oldChunk) upgrade(ctx context.Context) error {
	s := o.store
	blocks, _, err := s.renew(o.blocks, func(from int32, raw []byte) ([]byte, error) { return s.upgrader.Chunk(ctx, o.dim.Key, from, raw) })
	entities, renewed := o.entities, false
	if err == nil && entities != nil {
		u := s.upgrader.(EntityUpgrader)
		entities, renewed, err = s.renew(entities, func(from int32, raw []byte) ([]byte, error) { return u.Entities(ctx, from, raw) })
	}
	if err != nil {
		return err
	}
	o.blocks, o.entities, o.renewed = blocks, entities, renewed
	return nil
}

func (s *Store) renew(raw []byte, upgrade func(from int32, raw []byte) ([]byte, error)) (now []byte, old bool, err error) {
	t, old, err := s.inspect(raw)
	if err != nil || !old {
		return raw, false, err
	}
	now, err = upgrade(t.version, raw)
	if kept := t.find(keyPluginValues); err == nil && kept != nil {
		now, err = putBack(now, kept)
	}
	return now, true, err
}

// halfway reports whether a chunk was finished in an older version and lacks steps that are new since then. The game and Paper save the
// neighbours of the chunks that they load like that. Unlike a chunk that is only begun, such a one has entities and data of plugins.
func (t *tree) halfway() bool {
	if status := t.status(); status == "" || status == statusFull {
		return false
	}
	for _, name := range [...]string{"retrogen", "below_zero_retrogen"} {
		if e := t.find(name); e != nil {
			v, _ := e.value()
			record, _ := v.(*nbt.Compound)
			if target, _ := record.String("target_status"); target == statusFull || target == statusLast {
				return true
			}
		}
	}
	return false
}

// keyPluginValues is what plugins keep with a chunk. Some old chunks go through the generator of Mojang, which drops it.
const keyPluginValues = "ChunkBukkitValues"

// putBack adds something to a saved compound that has lost it.
func putBack(saved []byte, lost *entry) ([]byte, error) {
	t, err := readTree(saved)
	if err != nil || t.find(string(lost.name)) != nil {
		return saved, err
	}
	end := len(saved) - 1
	head := nbt.AppendHeader(nil, lost.raw.Kind, string(lost.name))
	return slices.Concat(saved[:end], head, lost.raw.Data, saved[end:]), nil
}

// finish builds the chunk, which is saved in its new form as soon as the world is.
func (o *oldChunk) finish() (*world.Column, []*nbt.Compound, error) {
	s := o.store
	c, entities, err := o.build()
	return s.conclude(o.dim, o.pos, c, entities, err)
}

func (o *oldChunk) build() (*world.Column, []*nbt.Compound, error) {
	s := o.store
	t, err := readTree(o.blocks)
	if err != nil {
		return nil, nil, err
	}
	c, entities, err := s.dialect.column(t, o.dim, o.pos)
	if err != nil {
		return nil, nil, err
	}
	c.BuildHeights() // tools that edit worlds spoil them, and older versions counted other blocks
	c.Dirty = true
	if o.entities == nil {
		return c, entities, nil
	}
	saved, err := s.entities(o.dim, o.pos, o.entities)
	if err != nil {
		c.Release()
		return nil, nil, err
	}
	if o.renewed {
		dropLegacy(saved)
	}
	return c, append(entities, saved...), nil
}
