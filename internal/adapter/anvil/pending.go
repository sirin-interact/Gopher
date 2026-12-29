package anvil

import (
	"maps"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

type chunkKey struct {
	dim key.Key
	pos geom.ChunkPos
}

func keyOf(im *world.Image) chunkKey { return chunkKey{im.Dim.Key, im.Pos} }

func orderOf(im *world.Image) (int64, bool) { return im.NBT.Int64(frozenOrder) }

// pending knows the images that are not on disk yet, so that neither Load nor a late Save brings back an older state.
type pending struct {
	mu     sync.Mutex
	order  int64
	chunks map[chunkKey]*waiting
}

type waiting struct {
	image       *world.Image // the newest
	last, saved int64
}

func (p *pending) next() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.order++
	return p.order
}

func (p *pending) add(im *world.Image, order int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	w := p.chunks[keyOf(im)]
	if w == nil {
		w = &waiting{saved: order - 1}
		p.chunks[keyOf(im)] = w
	}
	w.image, w.last = im, order
}

func (p *pending) newest(k chunkKey) *world.Image {
	p.mu.Lock()
	defer p.mu.Unlock()
	if w := p.chunks[k]; w != nil {
		return w.image
	}
	return nil
}

// wants reports whether neither im nor a newer image of its chunk is on disk.
func (p *pending) wants(im *world.Image) bool {
	order, _ := orderOf(im)
	p.mu.Lock()
	defer p.mu.Unlock()
	w := p.chunks[keyOf(im)]
	return w != nil && order > w.saved
}

func (p *pending) done(im *world.Image) {
	order, _ := orderOf(im)
	p.mu.Lock()
	defer p.mu.Unlock()
	w := p.chunks[keyOf(im)]
	if w == nil {
		return
	}
	if w.saved = max(w.saved, order); w.saved >= w.last {
		delete(p.chunks, keyOf(im))
	}
}

func (p *pending) drop(dim key.Key) {
	p.mu.Lock()
	defer p.mu.Unlock()
	maps.DeleteFunc(p.chunks, func(k chunkKey, _ *waiting) bool { return k.dim == dim })
}

func (p *pending) len() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.chunks)
}
