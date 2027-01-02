package helper

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	twinFolder = "new"
	twinPrefix = "gopher:" + twinFolder + "/" // of their names
	twinRest   = time.Minute                  // without use, after which it goes
)

// twins are worlds like others in which nobody has ever been.
type twins struct {
	mu    sync.Mutex
	known map[twinKey]*twin
	last  int
}

type twinKey struct {
	of     *opened
	seeded bool
	seed   int64
	dim    key.Key
}

type twin struct {
	name  key.Key
	users int
	uses  int
}

// Remake makes a chunk as it was when it was new.
func (h *Helper) Remake(ctx context.Context, d *world.Dimension, seed *int64, p geom.ChunkPos) (*world.Column, error) {
	name, leave, err := h.twin(d.Key, seed)
	if err != nil {
		return nil, err
	}
	defer leave()
	c, _, err := h.generate(ctx, name, d, p, nil)
	return c, err
}

func (h *Helper) twin(dim key.Key, seed *int64) (name key.Key, leave func(), err error) {
	h.mu.Lock()
	k := twinKey{of: h.places[dim], dim: dim}
	h.mu.Unlock()
	if k.of == nil {
		return "", nil, ErrNoWorld
	}
	if seed != nil {
		k.seeded, k.seed = true, *seed
	}
	h.twins.mu.Lock()
	defer h.twins.mu.Unlock()
	t := h.twins.known[k]
	if t == nil {
		if t, err = h.newTwin(k); err != nil {
			return "", nil, err
		}
	}
	t.users++
	t.uses++
	return t.name, func() { h.leaveTwin(k, t) }, nil
}

func (h *Helper) newTwin(k twinKey) (*twin, error) {
	h.twins.last++
	number := strconv.Itoa(h.twins.last)
	t := &twin{name: key.Key(twinPrefix + number)}
	w, folder := k.of.world, filepath.Join(h.o.Dir, twinFolder, number) // which nobody makes
	if w.Name == "" {
		w.Kind = k.dim
	}
	w.Name, w.Folder = t.name, func(key.Key) string { return folder }
	if k.seeded {
		w.Settings = w.Settings.Clone().Put("seed", k.seed)
	}
	if seeds := w.Seeds; seeds != nil {
		w.Seeds = func(key.Key) Seeds { return seeds(k.dim) }
	}
	if err := h.Open(w); err != nil {
		return nil, fmt.Errorf("a new world like %s: %w", k.dim, err)
	}
	if h.twins.known == nil {
		h.twins.known = map[twinKey]*twin{}
	}
	h.twins.known[k] = t
	return t, nil
}

// leaveTwin keeps a twin for a while, because it takes seconds until the first chunk is there.
func (h *Helper) leaveTwin(k twinKey, t *twin) {
	h.twins.mu.Lock()
	defer h.twins.mu.Unlock()
	if t.users--; t.users > 0 {
		return
	}
	uses := t.uses
	time.AfterFunc(twinRest, func() {
		h.twins.mu.Lock()
		old := t.uses == uses
		if old {
			delete(h.twins.known, k)
		}
		h.twins.mu.Unlock()
		if old {
			h.dropTwin(t)
		}
	})
}

func (h *Helper) dropTwin(t *twin) {
	h.mu.Lock()
	w := h.places[t.name]
	h.mu.Unlock()
	if w == nil {
		return
	}
	h.Drop(t.name)
	h.ended(w.begun)
	if err := os.RemoveAll(w.begun); err != nil {
		h.o.Log.Warn("Cannot remove the begun chunks of a world that is gone", "error", err)
	}
}
