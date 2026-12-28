package plugapi

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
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

// countWrites makes every write to a level change the counter of its section. Workers write too, but never while an op runs.
func (a *API) countWrites(l *tick.Level) {
	w, ok := l.Blocks.(*world.World)
	if !ok {
		return
	}
	index := int32(l.Index)
	w.Watch(func(x, y, z int32) {
		revision := a.opt.Touch(index, x, y, z)
		if r := &a.revisions; r.watching && r.section == (sectionKey{index, x, y, z}) {
			r.last = revision
			r.writes++
		}
	})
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
