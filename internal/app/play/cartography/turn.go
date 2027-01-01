package cartography

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/chart"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Turn finds out who looks at which map and lets plugins draw theirs. It runs once per tick, before the publish phase.
func (a *Atlas) Turn(t *tick.Tick) {
	a.now = t.Number
	a.announce()
	a.pens = a.pens[:0]
	for _, r := range a.readers {
		for _, c := range r.carries(a) {
			s := a.sheet(c.id)
			if s.Map == nil {
				a.want(s)
				continue
			}
			if q := s.Quest; q != nil && q.Done && c.marks == nil {
				a.settle(r, c, q)
				break // the slots are others now
			}
			at := a.look(s, r)
			if at.carried+1 < a.now {
				s.stale = true
			}
			at.carried, s.carried = a.now, a.now
			s.note(c.marks)
			if r.holds(c.slot) && a.draws(s, at) {
				a.pens = append(a.pens, pen{at, s})
			}
		}
	}
	a.visitFrames()
	a.handOutPens()
	a.askPlugins()
	a.plan()
	a.sweep()
}

// takes reports whether a client may get one more whole map in this tick, and counts it.
func (r *Reader) takes(now uint64) bool {
	if r.asked != now {
		if r.asked, r.whole = now, mostWhole; r.client.Pending() > farBehind {
			r.whole = 0
		}
	}
	r.whole--
	return r.whole >= 0
}

// draws reports whether somebody who holds a map adds to it in this tick.
func (a *Atlas) draws(s *sheet, at *seat) bool {
	if s.Locked || s.cover != nil && !s.cover.land || at.r.body.Dim != s.Dim || at.r.body.Removed != entity.Alive || a.opt.Level(s.Dim) == nil {
		return false
	}
	return !at.hand.Rests() || (a.now+uint64(at.r.body.ID))%restingEvery == 0
}

// handOutPens lets some draw when there are more than a tick has time for. The others have their turn in the next ones.
func (a *Atlas) handOutPens() {
	n := min(len(a.pens), mostPens)
	if n < len(a.pens) {
		a.turn %= len(a.pens)
	} else {
		a.turn = 0
	}
	for i := range n {
		p := a.pens[(a.turn+i)%len(a.pens)]
		if !slices.Contains(p.s.pens, p.at) { // the same map may be in both hands
			p.s.pens = append(p.s.pens, p.at)
		}
	}
	a.turn += n
}

func (a *Atlas) visitFrames() {
	for i := len(a.frames) - 1; i >= 0; i-- {
		if i >= len(a.frames) {
			continue
		}
		set := UsualFrames
		if a.opt.Frames != nil {
			set = a.opt.Frames(a.frames[i].e.Dim)
		}
		if (a.now+a.frames[i].phase)%uint64(max(set.Every, 1)) == 0 {
			a.visit(a.frames[i], set.Marks)
		}
	}
}

func (a *Atlas) visit(f *frame, marks int) {
	if f.e.Removed != entity.Alive {
		a.unframe(f, f.e.Removed != entity.Unloaded)
		return
	}
	var s *sheet
	a.opt.Watchers(f.e, func(id entity.ID) {
		r := a.byBody[id]
		if r == nil {
			return
		}
		if s == nil {
			s = a.sheet(f.id)
			a.want(s)
		}
		if s.Map != nil {
			a.look(s, r)
		}
	})
	if s == nil || s.Map == nil {
		return
	}
	s.note(f.marks)
	if h, ok := f.e.Logic.(*entities.Hanging); ok && s.Tracking && f.e.Dim == s.Dim && (len(s.Frames) < marks || s.Marks(h.At)) &&
		s.SetFrame(chart.Frame{At: h.At, Turn: turnOf(h.Side), Entity: int32(f.e.ID)}) {
		s.stale = true
	}
}

// turnOf is the angle of the mark of a frame that looks to a side.
func turnOf(side geom.Face) int32 {
	return [...]int32{geom.Down: -90, geom.Up: -90, geom.North: 180, geom.South: 0, geom.West: 90, geom.East: 270}[side]
}

const mostNotes = 16

// note remembers the marks that an item brings along. The first one with a name stays.
func (s *sheet) note(marks *nbt.Compound) {
	if marks.Len() > 0 && len(s.extra) < mostNotes && !slices.ContainsFunc(s.extra, func(o *nbt.Compound) bool { return o == marks || nbt.Equal(o, marks) }) {
		s.extra = append(s.extra, marks)
		if s.brought == nil {
			s.brought = nbt.NewCompound()
		}
		for name, v := range marks.All() {
			if !s.brought.Has(name) {
				s.brought.Put(name, v)
			}
		}
		s.stale = true
	}
}

// askPlugins lets plugins draw the maps that they have taken over.
func (a *Atlas) askPlugins() {
	a.looks = a.looks[:0]
	if a.opt.Listener == nil {
		return
	}
	pairs := 0
	for i := range a.live {
		s := a.live[(i+int(a.now))%len(a.live)]
		c := s.cover
		if c == nil {
			continue
		}
		every := uint64(framesEvery)
		if s.carried == a.now {
			every = marksEvery
		}
		if (a.now+uint64(uint32(s.id)))%every == 0 || !c.painted || c.private && s.waiting > 0 {
			s.asks = true
		}
		if !s.asks || len(s.order) == 0 || pairs >= mostLooks {
			continue
		}
		s.asks = false
		look := Look{ID: s.id}
		if !c.private {
			look.All = append(look.All, s.order[int(a.now/marksEvery)%len(s.order)].r.body.ID)
			pairs++
			a.looks = append(a.looks, look)
			continue
		}
		for _, at := range s.order {
			look.All = append(look.All, at.r.body.ID)
			if !at.knows {
				at.knows = true
				look.Fresh = append(look.Fresh, at.r.body.ID)
			}
		}
		s.waiting = 0
		pairs += len(look.All)
		a.looks = append(a.looks, look)
	}
	if len(a.looks) > 0 {
		a.opt.Listener.Render(a.looks)
	}
}

// plan lists the maps with something to do.
func (a *Atlas) plan() {
	a.work = a.work[:0]
	encoded := 0
	for i := range a.live {
		s := a.live[(i+int(a.now))%len(a.live)]
		if s.cover != nil && (s.cover.private || !s.cover.painted) {
			if len(s.pens) > 0 {
				a.work = append(a.work, s) // plugins draw on the land
			}
			continue
		}
		if s.waiting > 0 && encoded < mostEncoded {
			for _, at := range s.order {
				if !at.knows && at.r.takes(a.now) {
					s.first = append(s.first, at)
				}
			}
			if len(s.first) > 0 && s.whole == nil {
				encoded++
			}
		}
		if (a.now+uint64(uint32(s.id)))%marksEvery == 0 && s.carried == a.now {
			s.stale = true
		}
		if _, fresh := s.shown(); len(s.pens)+len(s.first) > 0 || s.stale || s.renewed || fresh.Any() {
			a.work = append(a.work, s)
		}
	}
}

// Steps are the parts of the publish phase.
func (a *Atlas) Steps() []tick.Batch {
	return []tick.Batch{
		step{"maps: draw", func() int { return len(a.work) }, func(worker, i int) { a.prepare(worker, a.work[i]) }},
		step{"maps: send", a.deliver, nil},
	}
}

type step struct {
	name  string
	items func() int
	run   func(worker, item int)
}

func (s step) Name() string                       { return s.name }
func (s step) Items(*tick.Tick) int               { return s.items() }
func (s step) Run(_ *tick.Tick, worker, item int) { s.run(worker, item) }

// prepare draws on one map and encodes what is new. It must not change anything but the map.
func (a *Atlas) prepare(worker int, s *sheet) {
	if l := a.opt.Level(s.Dim); l != nil {
		for _, at := range s.pens {
			a.painter.Draw(s.Map, l.Blocks, a.roofed[l.Dim.Type], at.r.body.Body.Pos, &at.hand)
		}
	}
	s.pens = s.pens[:0]
	if s.cover != nil {
		if s.Fresh.Clear(); s.cover.private || !s.cover.painted {
			return
		}
	}
	if s.stale {
		s.stale = false
		a.checkBanners(s)
		marks, owners := a.marksOf(s)
		s.remarked = !slices.EqualFunc(s.marks, marks, func(x, y chart.Mark) bool {
			return x.Type == y.Type && x.X == y.X && x.Y == y.Y && x.Turn == y.Turn && nbt.Equal(x.Name, y.Name)
		})
		s.marks, s.owners = marks, owners
	}
	pixels, fresh := s.shown()
	s.areas = s.areas[:0]
	if fresh.Any() || s.remarked || s.renewed {
		s.release()
		if s.renewed {
			s.areas, s.remarked = append(s.areas, chart.Area{W: chart.Side, H: chart.Side}), true
		} else {
			s.areas = fresh.Areas(s.areas)
		}
		if len(s.order) > s.waiting {
			s.news = a.opt.Encode(worker, s.message(pixels, s.areas, s.remarked, s.marks))
		}
		fresh.Clear()
		s.renewed = false
	}
	if len(s.first) > 0 && s.whole == nil {
		s.whole = a.opt.Encode(worker, s.message(pixels, wholeArea[:], true, s.marks))
	}
}

var wholeArea = [1]chart.Area{{W: chart.Side, H: chart.Side}}

func (s *sheet) message(pixels *chart.Pixels, areas []chart.Area, marked bool, marks []chart.Mark) *out.MapData {
	return &out.MapData{ID: s.id, Scale: s.Scale, Locked: s.Locked, Marked: marked, Marks: marks, Areas: areas, Pixels: pixels}
}

// deliver queues what is new to everybody who has the rest, and all of it to those who have nothing yet.
func (a *Atlas) deliver() int {
	for _, s := range a.work {
		if s.news != nil {
			for _, at := range s.order {
				switch {
				case !at.knows:
				case at.r.client.Pending() > farBehind:
					s.recall(at)
				case s.remarked && s.hides(at.r):
					pixels, _ := s.shown()
					at.r.client.Send(s.message(pixels, s.areas, true, s.marksFor(at.r)))
				default:
					at.r.client.Queue(s.news)
				}
			}
			s.news.Release()
			s.news = nil
		}
		for _, at := range s.first {
			switch {
			case s.whole == nil || at.knows:
				continue
			case s.hides(at.r):
				pixels, _ := s.shown()
				at.r.client.Send(s.message(pixels, wholeArea[:], true, s.marksFor(at.r)))
			default:
				at.r.client.Queue(s.whole)
			}
			at.knows = true
			s.waiting--
		}
		clear(s.first)
		s.first, s.remarked = s.first[:0], false
	}
	return 0
}

// --- marks --------------------------------------------------------------------------------------------------------------

const (
	bannersEvery = 100 // ticks between two looks whether the banners are still there
	mostMarks    = 512
)

// checkBanners forgets banners that are gone or others by now.
func (a *Atlas) checkBanners(s *sheet) {
	level := a.opt.Level(s.Dim)
	if level == nil || len(s.Banners) == 0 || a.now/marksEvery%(bannersEvery/marksEvery) != 0 {
		return
	}
	s.DropBanners(func(b chart.Banner) bool {
		if level.Blocks.Column(b.At.Chunk()) == nil {
			return false
		}
		now, ok := a.Banner(level, b.At)
		return !ok || now.Color != b.Color || !nbt.Equal(now.Name, b.Name)
	})
}

// marksOf returns everything that is marked on a map now, and whom a mark stands for.
func (a *Atlas) marksOf(s *sheet) (marks []chart.Mark, owners []entity.UUID) {
	if s.cover != nil {
		marks = append(marks, s.cover.marks...)
	}
	if s.cover == nil || s.cover.land {
		marks = s.Fixed(a.signs, marks, a.now)
		for _, v := range s.brought.All() {
			marks = a.placed(s, marks, v)
		}
	}
	owners = make([]entity.UUID, len(marks), len(marks)+len(s.order))
	if s.cover == nil || s.cover.land {
		for _, at := range s.order {
			b := at.r.body
			if at.carried != a.now {
				at.marked = false
				continue
			}
			if b.Dim == s.Dim { // elsewhere the mark stays where it was
				at.mark, at.marked = s.Walker(a.signs, b.Body.Pos, b.Body.Rot.Yaw, a.now)
			}
			if !at.marked || !s.Tracking || b.Removed != entity.Alive || len(s.order) > 1 && a.masked(at.r) || len(marks) >= mostMarks {
				continue
			}
			marks, owners = append(marks, at.mark), append(owners, b.UUID)
		}
	}
	return marks, owners
}

// placed adds a mark that an item brings along.
func (a *Atlas) placed(s *sheet, marks []chart.Mark, v any) []chart.Mark {
	c, _ := v.(*nbt.Compound)
	name, _ := c.String("type")
	x, _ := c.Float64("x")
	z, _ := c.Float64("z")
	turn, _ := c.Float64("rotation")
	if m, ok := s.Place(a.signs.ID(key.Key(string(key.Named(name)))), x, z, turn, nil); ok {
		marks = append(marks, m)
	}
	return marks
}

// hides reports whether a map shows somebody whom one of its readers must not see.
func (s *sheet) hides(r *Reader) bool {
	return r.client.HidesAnybody() && slices.ContainsFunc(s.owners, func(id entity.UUID) bool { return id != entity.UUID{} && r.client.Hides(id) })
}

func (s *sheet) marksFor(r *Reader) []chart.Mark { return visible(r, s.marks, s.owners) }

// visible leaves out the marks of those whom somebody must not see.
func visible(r *Reader, marks []chart.Mark, owners []entity.UUID) (list []chart.Mark) {
	for i, m := range marks {
		if owners[i] == (entity.UUID{}) || !r.client.Hides(owners[i]) {
			list = append(list, m)
		}
	}
	return list
}
