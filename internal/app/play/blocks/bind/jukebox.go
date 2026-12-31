package bind

import (
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

var (
	_ blocks.Jukebox = (*jukebox)(nil)
	_ blocks.Gauge   = (*jukebox)(nil)
)

type jukebox struct {
	*container.Jukebox
	reach [6][]blocks.Port
}

func newJukebox(c *item.Catalog) *jukebox {
	j := container.NewJukebox(c)
	return &jukebox{Jukebox: j, reach: reachOf(j.Reach)}
}

// turnOf returns the slot of its playlist that gave a jukebox the record, or -1. It is false for other block entities.
func turnOf(e *world.BlockEntity) (slot int, ok bool) {
	if e != nil {
		if d, _ := e.Data.(*blocks.Storage); d != nil {
			if j, _ := d.Machine.(*jukebox); j != nil {
				return j.Turn(), true
			}
		}
	}
	return -1, false
}

func (j *jukebox) Inventory() blocks.Inventory        { return j.Slots }
func (j *jukebox) Reach(side geom.Face) []blocks.Port { return j.reach[side] }
func (*jukebox) Experience() int32                    { return 0 }

// Queue makes a playlist of the content of another container.
func (j *jukebox) Queue(list blocks.Inventory) { j.Playlist, _ = list.(*inventory.Inventory) }

func (j *jukebox) Next(list blocks.Inventory) int {
	if v, _ := list.(*inventory.Inventory); v != nil {
		return j.Jukebox.Next(v)
	}
	return -1
}

func (j *jukebox) Tick() blocks.Work {
	was := j.Playing()
	begins, ends := j.Jukebox.Tick()
	return j.work(was, begins, ends)
}

func (j *jukebox) Changed() (w blocks.Work, ok bool) {
	was := j.Playing()
	begins, ends, ok := j.Jukebox.Changed()
	return j.work(was, begins, ends), ok
}

func (j *jukebox) work(was bool, begins registry.ID, ends bool) blocks.Work {
	w := blocks.Work{Changed: was || j.Playing(), Power: was != j.Playing()}
	switch {
	case begins != registry.None:
		w.Event, w.Data = "SOUND_PLAY_JUKEBOX_SONG", int32(begins)
	case ends:
		w.Event = "SOUND_STOP_JUKEBOX_SONG"
	}
	return w
}

func (j *jukebox) Working() int {
	if j.HasRecord() {
		return 1
	}
	return 0
}
