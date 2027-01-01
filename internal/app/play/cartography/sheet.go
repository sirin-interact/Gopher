package cartography

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/chart"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

type state uint8

const (
	unread state = iota
	reading
	missing
	ready
)

// sheet is a map with those who look at it.
type sheet struct {
	*chart.Map // nil unless it is ready
	id         int32
	state      state
	live       bool
	used       uint64
	saved      uint64 // edition in the file
	seats      map[*Reader]*seat
	order      []*seat
	waiting    int             // seats that lack the picture
	extra      []*nbt.Compound // marks of items that show it
	brought    *nbt.Compound   // all of these by their names
	cover      *cover          // what plugins draw

	stale   bool // the marks have to be found again
	marks   []chart.Mark
	owners  []entity.UUID // of the marks, zero for those of nobody
	renewed bool          // more than the picture has changed
	asks    bool          // plugins have to draw
	whole   *buf.Frame    // everything, as it is now

	// For the present tick.
	carried  uint64 // the last one in which somebody had it with him
	pens     []*seat
	first    []*seat // that get the whole picture
	remarked bool    // the marks are others than before
	areas    []chart.Area
	news     *buf.Frame
}

// seat is somebody who looks at a map.
type seat struct {
	r       *Reader
	last    uint64
	carried uint64 // tick in which he had it with him
	hand    chart.Hand
	knows   bool       // his client has the picture
	mark    chart.Mark // in the world of the map, the last one
	marked  bool
}

// cover is the picture that plugins draw in place of the land or on top of it.
type cover struct {
	land    bool // the server goes on with drawing the land
	private bool // everybody sees something else
	pixels  chart.Pixels
	fresh   chart.Changes
	marks   []chart.Mark
	painted bool // at least once
}

// pen is somebody who holds a map and adds the land around him to it.
type pen struct {
	at *seat
	s  *sheet
}

// look seats somebody who sees the map in this tick.
func (a *Atlas) look(s *sheet, r *Reader) *seat {
	at := s.seats[r]
	if at == nil {
		if s.seats == nil {
			s.seats = map[*Reader]*seat{}
		}
		at = &seat{r: r}
		s.seats[r] = at
		s.order = append(s.order, at)
		s.waiting++
		if !s.live {
			s.live = true
			a.live = append(a.live, s)
		}
	}
	at.last, s.used = a.now, a.now
	return at
}

func (s *sheet) recall(at *seat) {
	if at.knows {
		at.knows = false
		s.waiting++
	}
}

func (s *sheet) unseat(r *Reader) {
	at := s.seats[r]
	if at == nil {
		return
	}
	if !at.knows {
		s.waiting--
	}
	delete(s.seats, r)
	s.order = slices.DeleteFunc(s.order, func(o *seat) bool { return o == at })
	s.stale = s.stale || at.carried > 0
}

func (s *sheet) dropSeats(now uint64) {
	for _, at := range slices.Clone(s.order) {
		if at.last+forgotten < now {
			s.unseat(at.r)
		}
	}
}

func (s *sheet) release() {
	if s.whole != nil {
		s.whole.Release()
		s.whole = nil
	}
}

// renew shows a map again to all who see it.
func (s *sheet) renew() {
	s.stale, s.renewed = true, true
	s.release()
}

// shown returns the picture that everybody sees, and what is new in it.
func (s *sheet) shown() (*chart.Pixels, *chart.Changes) {
	if s.cover != nil {
		return &s.cover.pixels, &s.cover.fresh
	}
	return &s.Pixels, &s.Fresh
}
