package cartography

import (
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/chart"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Lead turns an item into a map that leads somewhere. The map stays empty until the place is found. When there is none, whoever carries it
// has an empty map again.
func (a *Atlas) Lead(st item.Stack, dim key.Key, zoom uint8, q chart.Quest) item.Stack {
	if a.opt.Seek == nil {
		return st
	}
	m := chart.New(a.next(), dim, float64(q.From.X), float64(q.From.Z), zoom)
	m.Unlimited, m.Quest = true, &q
	if a.opt.Data.Items[st.Item].Key == "minecraft:map" {
		st = a.opt.Items.Transmute(st, a.filled, st.Count)
	}
	return a.opt.Items.With(st, a.opt.Items.Types.MapID, a.add(m).ID)
}

func (a *Atlas) reach(s *sheet, found *port.Found) {
	if s.Map == nil || s.Quest == nil || s.Quest.Done {
		return
	}
	if s.Quest.Done = true; found == nil {
		s.Touched()
		return
	}
	s.Reach(found.At.X, found.At.Z, found.X, found.Z, found.Pixels)
	s.note(s.Quest.Goal)
	s.renew()
}

// settle gives an item what its map leads to, once that is known.
func (a *Atlas) settle(r *Reader, c carried, q *chart.Quest) {
	st := r.goods.Get(c.slot)
	if q.Goal != nil {
		r.goods.Set(c.slot, a.opt.Items.With(st, a.opt.Items.Types.MapDecorations, q.Goal))
	} else if blank := a.opt.Items.Item("minecraft:map"); blank != registry.None {
		r.goods.Set(c.slot, item.Stack{Item: blank, Count: st.Count})
	}
}

// Point is Lead to a place that somebody has named. The map is empty but for the mark.
func (a *Atlas) Point(st item.Stack, dim key.Key, zoom uint8, q chart.Quest, to geom.BlockPos) item.Stack {
	var found port.Found
	found.At.X, found.At.Z = to.X, to.Z
	return a.Reveal(st, dim, zoom, q, found)
}

// Reveal is Lead to a place that has been found already. Without pixels the map is empty but for the mark.
func (a *Atlas) Reveal(st item.Stack, dim key.Key, zoom uint8, q chart.Quest, to port.Found) item.Stack {
	m := chart.New(a.next(), dim, float64(to.At.X), float64(to.At.Z), zoom)
	if to.Pixels == nil {
		to.X, to.Z = m.X, m.Z
	}
	m.Unlimited, m.Quest = true, &q
	m.Reach(to.At.X, to.At.Z, to.X, to.Z, to.Pixels)
	if a.opt.Data.Items[st.Item].Key == "minecraft:map" {
		st = a.opt.Items.Transmute(st, a.filled, st.Count)
	}
	st = a.opt.Items.With(st, a.opt.Items.Types.MapID, a.add(m).ID)
	return a.opt.Items.With(st, a.opt.Items.Types.MapDecorations, m.Quest.Goal)
}
