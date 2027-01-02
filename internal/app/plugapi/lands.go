package plugapi

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/sirin-interact/gopher/internal/app/chunks"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

var _ chunks.Listener = Lands{}

const (
	// landLimit is how long a plugin waits for a chunk, which another process may have to make. The watchdog ends plugins that take
	// a minute.
	landLimit = 40 * time.Second
	// startLimit is the same before the first tick, when no watchdog is there. Plugins that open worlds then cannot do without the
	// chunk, and the process that makes it may only begin to start.
	startLimit = 2 * time.Minute
)

// ChunksOf adapts the chunk service for the API.
func ChunksOf(s *chunks.Service) Chunks {
	return keeper{s, func() time.Duration {
		if s.Began() {
			return landLimit
		}
		return startLimit
	}}
}

type keeper struct {
	*chunks.Service
	limit func() time.Duration
}

func (k keeper) Load(ctx context.Context, l *tick.Level, p geom.ChunkPos, create bool) (*world.Column, error) {
	ctx, cancel := context.WithTimeout(ctx, k.limit())
	defer cancel()
	return k.Service.Load(ctx, l, p, create)
}

// Hold also loads the chunks around, without which nothing moves in a chunk.
func (k keeper) Hold(l *tick.Level, p geom.ChunkPos) (release func()) {
	return k.Ticket(l, p, 1, 0).Release
}

// Lands tells the plugins about worlds and chunks. Hand it to the chunk service as its listener.
type Lands struct{ api *API }

func (a *API) Lands() Lands { return Lands{a} }

// WorldAdded comes before the first chunk of a world, and once more for every new plugin host.
func (l Lands) WorldAdded(w *tick.Level) {
	a := l.api
	levels := slices.Clone(*a.levels.Load())
	for len(levels) <= int(w.Index) {
		levels = append(levels, nil)
	}
	if levels[w.Index] != w {
		levels[w.Index] = w
		a.levels.Store(&levels)
		a.countWrites(w)
	} else {
		// Only the previous JVM knows these IDs. Send their descriptions in
		// the first query again, without a separate request per entity.
		w.Ents.InBox(geom.AABB{Min: everywhere.Min, Max: everywhere.Max}, func(e *entity.Entity) bool {
			e.Seen = false
			return true
		})
	}
	a.reportCounts(w)
	info := a.worldInfo(w)
	if err := a.opt.Host().WorldAdded(info); err != nil {
		a.log.Errorf("The plugins were not told about the world %s: %v", info.Name, err)
	}
}

// forgetWorld comes after everything in a world has gone.
func (a *API) forgetWorld(w int32) {
	for k := range a.tickets {
		if k.w == w {
			a.letGo(k)
		}
	}
	a.guests.forgetWorld(w)
	a.forgetChunks(w)
	levels := slices.Clone(*a.levels.Load())
	levels[w] = nil
	a.levels.Store(&levels)
	a.clearCounts(w)
	if err := a.opt.Host().WorldRemoved(w); err != nil {
		a.log.Errorf("The plugins were not told that a world is gone: %v", err)
	}
}

// Generator asks which plugin makes the chunks of a world that the settings want one for. It returns the generator underneath.
func (a *API) Generator(key, name, wanted string) (under string, err error) {
	found, err := a.opt.Host().Generator(key, name, wanted)
	switch {
	case err != nil:
		return "", fmt.Errorf("generator %s: %w", wanted, err)
	case found == nil:
		return "", fmt.Errorf("no plugin has the generator %s", wanted)
	}
	return *found, nil
}

func (l Lands) WorldLoaded(w *tick.Level) {
	if l.api.bus.Wants(event.KindWorldLoad) {
		l.api.bus.Fire(&event.WorldLoad{W: int32(w.Index)})
	}
}

// WorldSaving comes before the data of a world is written.
func (l Lands) WorldSaving(w *tick.Level) {
	if l.api.bus.Wants(event.KindWorldSave) {
		l.api.bus.Fire(&event.WorldSave{W: int32(w.Index)})
	}
}

func (l Lands) ChunkLoaded(w *tick.Level, p geom.ChunkPos, fresh bool) {
	if l.api.bus.Wants(event.KindChunkLoad) {
		l.api.bus.Fire(&event.ChunkLoad{W: int32(w.Index), X: p.X, Z: p.Z, Fresh: fresh})
	}
}

// ChunkUnloading returns whether the chunk is saved. A plugin may only choose not to.
func (l Lands) ChunkUnloading(w *tick.Level, p geom.ChunkPos, save bool) bool {
	if !l.api.bus.Wants(event.KindChunkUnload) {
		return save
	}
	e := event.ChunkUnload{W: int32(w.Index), X: p.X, Z: p.Z, Save: save}
	if l.api.bus.Fire(&e); save && !e.Save {
		l.api.discarded = append(l.api.discarded, chunkOf(int32(w.Index), p))
	}
	return e.Save
}
