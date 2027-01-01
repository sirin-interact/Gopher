package anvil

import (
	"maps"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const keyStructures = "structures"

// mostRuins is how many chunks in which structures begin are remembered, a few kilobytes each.
const mostRuins = 256

// ruins are structures by the chunk in which they begin, which are read once for all the chunks that refer to them.
type ruins struct {
	mu     sync.Mutex
	chunks map[chunkKey][]world.Ruin
}

func (r *ruins) get(k chunkKey) []world.Ruin {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.chunks[k]
}

func (r *ruins) put(k chunkKey, all []world.Ruin) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.chunks == nil || len(r.chunks) >= mostRuins {
		r.chunks = map[chunkKey][]world.Ruin{}
	}
	r.chunks[k] = all
}

// drop forgets a dimension, of whose name there may be another one later.
func (r *ruins) drop(dim key.Key) {
	r.mu.Lock()
	defer r.mu.Unlock()
	maps.DeleteFunc(r.chunks, func(k chunkKey, _ []world.Ruin) bool { return k.dim == dim })
}

// teach tells a chunk about the structures that reach into it, because the chunks in which they begin may be far from everybody.
func (s *Store) teach(c *world.Column) {
	for _, p := range c.RuinsAround(nil) {
		if p == c.Pos {
			continue
		}
		if all := s.ruinsOf(c.Dim, p); all != nil {
			c.Learn(p, all)
		}
	}
}

// ruinsOf returns what begins in a chunk, also in an unfinished one or one of an older version. One that cannot be read has nothing: whoever
// loads it hears why.
func (s *Store) ruinsOf(d *world.Dimension, p geom.ChunkPos) []world.Ruin {
	k := chunkKey{d.Key, p}
	if all := s.ruins.get(k); all != nil {
		return all
	}
	b := bufferPool.Get().(*buffers)
	defer b.free()
	var raw []byte
	if im := s.pending.newest(k); im != nil {
		raw = s.dialect.appendChunk(nil, im)
	} else {
		raw, _ = s.readNewest(d.Key, regionDir, p, b)
	}
	if raw == nil {
		return nil
	}
	t, err := readTree(raw)
	if err != nil {
		return nil
	}
	e := t.find(keyStructures)
	if e == nil {
		return nil
	}
	v, err := e.value()
	if err != nil {
		return nil
	}
	all := (&world.Column{Extra: nbt.NewCompound().Put(keyStructures, v)}).Ruins()
	if len(all) > 0 {
		s.ruins.put(k, all)
	}
	return all
}
