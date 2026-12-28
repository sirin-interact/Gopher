package bind

import (
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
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

func (j *jukebox) Inventory() blocks.Inventory        { return j.Slots }
func (j *jukebox) Reach(side geom.Face) []blocks.Port { return j.reach[side] }
func (*jukebox) Experience() int32                    { return 0 }

func (j *jukebox) Tick() blocks.Work {
	was := j.Playing()
	begins, ends := j.Jukebox.Tick()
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
