package cartography

import (
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/chart"
)

// Cover lets plugins draw a map in place of the server. With land the server goes on with drawing the land on the map itself. A private
// picture is another one for every player: those are not kept here.
func (a *Atlas) Cover(id int32, land, private bool) bool {
	if a.Map(id) == nil {
		return false
	}
	s := a.sheets[id]
	if c := s.cover; c != nil && c.private == private {
		c.land, s.asks, s.stale = land, true, true
		return true
	}
	s.cover = &cover{land: land, private: private}
	s.unknown()
	return true
}

// Uncover gives a map back to the server.
func (a *Atlas) Uncover(id int32) {
	if s := a.sheets[id]; s != nil && s.cover != nil {
		s.cover = nil
		s.unknown()
	}
}

// Reset gives all maps back.
func (a *Atlas) Reset() {
	for id := range a.sheets {
		a.Uncover(id)
	}
}

// unknown makes everybody get the whole map again.
func (s *sheet) unknown() {
	s.release()
	for _, at := range s.order {
		at.knows = false
	}
	s.waiting, s.stale = len(s.order), true
}

// Paint changes a part of what plugins show to everybody. pixels are those of the area alone. marks replace the ones from before when marked is
// set. It returns false for a map that no plugin has taken over.
func (a *Atlas) Paint(id int32, area chart.Area, pixels []byte, marked bool, marks []chart.Mark) bool {
	s := a.sheets[id]
	if s == nil || s.cover == nil || s.cover.private {
		return false
	}
	c := s.cover
	for y := range int(area.H) {
		copy(c.pixels[(int(area.Y)+y)*chart.Side+int(area.X):][:area.W], pixels[y*int(area.W):])
	}
	c.fresh.AddArea(area)
	if marked {
		c.marks, s.stale = marks, true
	}
	c.painted = true
	return true
}

// Show sends the picture that everybody sees to one player at once.
func (a *Atlas) Show(body *entities.Player, id int32) {
	r := a.byBody[body.ID]
	if r == nil || a.Map(id) == nil {
		return
	}
	s := a.sheets[id]
	marks, owners := a.marksOf(s)
	pixels, _ := s.shown()
	r.client.Send(s.message(pixels, wholeArea[:], true, visible(r, marks, owners)))
}

// PaintFor sends one player an area of a picture that only he sees.
func (a *Atlas) PaintFor(body *entities.Player, id int32, area chart.Area, pixels []byte, marked bool, marks []chart.Mark) {
	r, m := a.byBody[body.ID], a.Map(id)
	if r == nil || m == nil {
		return
	}
	d := &out.MapData{ID: id, Scale: m.Scale, Locked: m.Locked, Marked: marked, Marks: marks}
	if area.W > 0 && area.H > 0 {
		var all chart.Pixels
		for y := range int(area.H) {
			copy(all[(int(area.Y)+y)*chart.Side+int(area.X):], pixels[y*int(area.W):][:area.W])
		}
		d.Areas, d.Pixels = []chart.Area{area}, &all
	}
	r.client.Send(d)
}

// Land returns what the server itself draws of a map, and its marks. It is nil for a map that does not exist.
func (a *Atlas) Land(id int32) (*chart.Map, []chart.Mark) {
	m := a.Map(id)
	if m == nil {
		return nil, nil
	}
	s := a.sheets[id]
	c := s.cover
	s.cover = nil
	marks, _ := a.marksOf(s)
	s.cover = c
	return m, marks
}
