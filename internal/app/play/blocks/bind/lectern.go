package bind

import (
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

var (
	_ blocks.Machine = (*lectern)(nil)
	_ blocks.Gauge   = (*lectern)(nil)
)

// lectern is out of reach for hoppers.
type lectern struct{ *container.Lectern }

func newLectern(c *item.Catalog) *lectern { return &lectern{container.NewLectern(c)} }

// LecternIn returns the lectern in a machine, or nil.
func LecternIn(m blocks.Machine) *container.Lectern {
	if l, ok := m.(*lectern); ok {
		return l.Lectern
	}
	return nil
}

func (l *lectern) Inventory() blocks.Inventory { return l.Slots }
func (*lectern) Reach(geom.Face) []blocks.Port { return nil }
func (*lectern) Experience() int32             { return 0 }

func (l *lectern) Tick() (w blocks.Work) {
	if l.Lectern.Tick() {
		w.Event, w.Power = "SOUND_PAGE_TURN", true
	}
	return w
}

func (l *lectern) Working() int {
	if l.HasBook() {
		return 1
	}
	return 0
}
