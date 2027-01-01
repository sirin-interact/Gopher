// Package publishtest helps to test what players are sent.
package publishtest

import (
	"encoding/binary"
	"maps"
	"reflect"
	"slices"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// Tape is a codec that keeps a copy of every message and writes only its number.
type Tape struct {
	Protocol int32
	// Refuse makes messages fail that it returns an error for.
	Refuse func(out.Message) error

	mu     sync.Mutex
	record []out.Message
	last   map[geom.ChunkPos]map[geom.BlockPos]registry.State // blocks of the chunks as they were sent last
}

// Chunk is what Tape records for a whole chunk.
type Chunk struct {
	out.Raw
	Pos    geom.ChunkPos
	Blocks map[geom.BlockPos]registry.State
}

var (
	_ port.Codec  = (*Tape)(nil)
	_ port.Framer = Plain{}
)

func (t *Tape) Version() registry.Version {
	return registry.Version{Name: "test", Protocol: t.Protocol}
}
func (t *Tape) Decode([]byte) (in.Message, error) { return in.Ignored{}, nil }

func (t *Tape) Append(dst []byte, m out.Message) ([]byte, error) {
	if t.Refuse != nil {
		if err := t.Refuse(m); err != nil {
			return dst, err
		}
	}
	return t.add(dst, copyOf(m)), nil
}

func (t *Tape) add(dst []byte, m out.Message) []byte {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.record = append(t.record, m)
	return binary.LittleEndian.AppendUint32(dst, uint32(len(t.record)-1))
}

func (t *Tape) AppendChunk(dst []byte, c *world.Column) ([]byte, error) {
	m := &Chunk{Pos: c.Pos, Blocks: map[geom.BlockPos]registry.State{}}
	for i := 1; i < len(c.Sec)-1; i++ {
		if c.Sec[i].NonAir == 0 {
			continue
		}
		for at := range world.Volume {
			if s := c.StateAt(i, at); s != 0 {
				y := c.Dim.MinY + int32(i-1)<<4 + int32(at>>8)
				m.Blocks[geom.BlockPos{X: c.Pos.X<<4 | int32(at&15), Y: y, Z: c.Pos.Z<<4 | int32(at>>4&15)}] = s
			}
		}
	}
	if t.Refuse != nil {
		if err := t.Refuse(m); err != nil {
			return dst, err
		}
	}
	m.Blocks = t.share(c.Pos, m.Blocks)
	return t.add(dst, m), nil
}

// share keeps the blocks of a chunk only once while it is sent again and again as it is, or long tests need gigabytes.
func (t *Tape) share(p geom.ChunkPos, blocks map[geom.BlockPos]registry.State) map[geom.BlockPos]registry.State {
	t.mu.Lock()
	defer t.mu.Unlock()
	if old, ok := t.last[p]; ok && maps.Equal(old, blocks) {
		return old
	}
	if t.last == nil {
		t.last = map[geom.ChunkPos]map[geom.BlockPos]registry.State{}
	}
	t.last[p] = blocks
	return blocks
}

// Read returns the messages that a client got.
func (t *Tape) Read(frames ...[]byte) (list []out.Message) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, b := range frames {
		for ; len(b) >= 4; b = b[4:] {
			list = append(list, t.record[binary.LittleEndian.Uint32(b)])
		}
	}
	return list
}

// Record returns everything that was encoded so far.
func (t *Tape) Record() []out.Message {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Clone(t.record)
}

// copyOf also copies the slices, because those who send messages reuse them.
func copyOf(m out.Message) out.Message {
	from := reflect.ValueOf(m).Elem()
	to := reflect.New(from.Type())
	to.Elem().Set(from)
	if b, ok := to.Interface().(*out.Bundle); ok {
		b.Items = slices.Clone(b.Items)
		for i := range b.Items {
			b.Items[i] = copyOf(b.Items[i])
		}
		return b
	}
	for i := range from.NumField() {
		if f := to.Elem().Field(i); f.Kind() == reflect.Slice && f.CanSet() && !f.IsNil() {
			f.Set(reflect.AppendSlice(reflect.MakeSlice(f.Type(), 0, f.Len()), f))
		}
	}
	return to.Interface().(out.Message)
}

// Plain is a framer that adds nothing.
type Plain struct{}

func (Plain) Append(_ int, dst, packet []byte) ([]byte, error) { return append(dst, packet...), nil }

func (Plain) Shared(_ int, packet []byte) (*buf.Frame, error) {
	f := buf.Get(len(packet))
	f.B = append(f.B, packet...)
	return f, nil
}

// Store is an entity.Store of maps. All entities are one block high and wide.
type Store struct {
	Entities map[entity.ID]*entity.Entity
	chunks   map[geom.ChunkPos][]*entity.Entity
	at       map[entity.ID]geom.ChunkPos
}

var _ entity.Store = (*Store)(nil)

func NewStore() *Store {
	return &Store{map[entity.ID]*entity.Entity{}, map[geom.ChunkPos][]*entity.Entity{}, map[entity.ID]geom.ChunkPos{}}
}

func (s *Store) ByID(id entity.ID) *entity.Entity         { return s.Entities[id] }
func (s *Store) InChunk(p geom.ChunkPos) []*entity.Entity { return s.chunks[p] }
func (s *Store) InBox(b geom.AABB, f func(*entity.Entity) bool) {
	for _, e := range s.Entities {
		if p := e.Body.Pos; p.X+0.5 > b.Min.X && p.X-0.5 < b.Max.X && p.Y+1 > b.Min.Y && p.Y < b.Max.Y && p.Z+0.5 > b.Min.Z && p.Z-0.5 < b.Max.Z && !f(e) {
			return
		}
	}
}

func (s *Store) ByUUID(id entity.UUID) *entity.Entity {
	for _, e := range s.Entities {
		if e.UUID == id {
			return e
		}
	}
	return nil
}

func (s *Store) Add(e *entity.Entity) {
	if s.Entities[e.ID] != nil {
		panic("publishtest: the entity is in the store already")
	}
	e.Removed = entity.Alive
	s.Entities[e.ID] = e
	s.put(e)
}

func (s *Store) Remove(id entity.ID, why entity.Removal) {
	e := s.Entities[id]
	e.Removed = why
	s.take(e)
	delete(s.Entities, id)
	delete(s.at, id)
}

func (s *Store) Moved(e *entity.Entity) {
	if s.at[e.ID] != e.Body.Pos.Chunk() {
		s.take(e)
		s.put(e)
	}
}

func (s *Store) put(e *entity.Entity) {
	p := e.Body.Pos.Chunk()
	s.at[e.ID] = p
	s.chunks[p] = append(s.chunks[p], e)
}

func (s *Store) take(e *entity.Entity) {
	p := s.at[e.ID]
	list := slices.DeleteFunc(slices.Clone(s.chunks[p]), func(o *entity.Entity) bool { return o == e })
	if s.chunks[p] = list; len(list) == 0 {
		delete(s.chunks, p)
	}
}
