package plugapi

import (
	"slices"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// The host can be replaced while a level stays open. Wait for any
// in-flight write before releasing the old memory mapping.
type countReports struct {
	mu   sync.Mutex
	send func(world, entities, chunks int32)
}

// ReportWorldCounts connects the current host to changes in the two indexes.
func (s serverThread) ReportWorldCounts(send func(world, entities, chunks int32)) {
	a := s.ops.api
	r := &a.counts
	r.mu.Lock()
	defer r.mu.Unlock()
	r.send = send
	if send != nil {
		for _, l := range *a.levels.Load() {
			if l != nil {
				r.publish(l)
			}
		}
	}
}

// publish runs with mu held. Other stores continue to answer ordinary reads.
func (r *countReports) publish(l *tick.Level) {
	blocks, ok := l.Blocks.(*world.World)
	ents, indexed := l.Ents.(*entity.Index)
	if ok && indexed {
		r.send(int32(l.Index), int32(ents.Len()), int32(blocks.Len()))
	}
}

func (a *API) reportCounts(l *tick.Level) {
	r := &a.counts
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.send != nil && (*a.levels.Load())[l.Index] == l {
		r.publish(l)
	}
}

func (a *API) clearCounts(w int32) {
	r := &a.counts
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.send != nil {
		r.send(w, -1, -1)
	}
}

// Hold the lock until a write to the current host's mapping has finished.
type inventoryReports struct {
	mu   sync.Mutex
	send func(id int32)
}

func (s serverThread) ReportInventoryChanges(send func(int32)) {
	r := &s.ops.api.inventoryChanges
	r.mu.Lock()
	defer r.mu.Unlock()
	r.send = send
}

func (r *inventoryReports) touch(id int32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.send != nil {
		r.send(id)
	}
}

type sectionKey struct{ w, x, y, z int32 }

// revisions watches the counter of the one section whose copy in the plugin host a write is going to bring up to date.
type revisions struct {
	watching bool
	section  sectionKey
	last     uint32
	writes   int
}

func (a *API) touch(at sectionKey) uint32 { return a.opt.Touch(at.w, at.x, at.y, at.z) }

// presenceSection is the section whose counter also changes when its chunk comes or goes, so that the plugin host can keep the
// answer of world.loaded. Few blocks change that high up.
const presenceSection = 15

// countWrites makes every write to a level change the counter of its section. Workers write too, but never while an op runs.
func (a *API) countWrites(l *tick.Level) {
	w, ok := l.Blocks.(*world.World)
	if !ok {
		return
	}
	index := int32(l.Index)
	if entities, ok := l.Ents.(*entity.Index); ok {
		entities.WatchSize(func() { a.reportCounts(l) })
	}
	w.WatchChunks(func(p geom.ChunkPos) {
		a.reportCounts(l)
		a.opt.Touch(index, p.X, presenceSection, p.Z)
		if i := slices.Index(a.discarded, sectionKey{index, p.X, 0, p.Z}); i >= 0 {
			a.discarded = slices.Delete(a.discarded, i, i+1)
			for y := range l.Dim.Sections { // it may come back as it was before
				a.opt.Touch(index, p.X, l.Dim.MinY>>4+y, p.Z)
			}
		}
	})
	w.Watch(func(x, y, z int32) {
		revision := a.opt.Touch(index, x, y, z)
		if r := &a.revisions; r.watching && r.section == (sectionKey{index, x, y, z}) {
			r.last = revision
			r.writes++
		}
	})
}

// forgetChunks makes the plugin host ask again about every chunk of a world, whose number the next world may get.
func (a *API) forgetChunks(w int32) {
	for x := range int32(16) {
		for z := range int32(16) {
			a.opt.Touch(w, x, presenceSection, z)
		}
	}
}

// during runs write and returns the counter of a section after it and how often the section was written to.
func (a *API) during(at sectionKey, write func()) (revision uint32, writes int) {
	outer := a.revisions
	a.revisions = revisions{watching: true, section: at}
	write()
	revision, writes = a.revisions.last, a.revisions.writes
	a.revisions = outer
	return revision, writes
}

// unlike returns a counter that no copy can be brought up to date with.
func (a *API) unlike(at sectionKey) uint32 {
	a.touch(at)
	return a.touch(at)
}
