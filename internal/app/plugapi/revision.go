package plugapi

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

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
	w.WatchChunks(func(p geom.ChunkPos) {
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
