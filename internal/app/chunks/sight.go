package chunks

import "fmt"

// sight is how far anybody may see while memory is short. Without it a server that is full gives nobody any land any more, also not to those who walk, and what lives in it grows until the process dies.
type sight struct {
	most  int32  // chunks in each direction, 0 for as many as everybody wants
	asked int32  // the most that anybody has asked for
	since uint64 // tick of the last change
	wider bool   // that was one to see more
	waits uint64 // ticks until the next one of that kind
}

const (
	leastSight = 3         // chunks. With fewer nobody can play
	narrowing  = 5 * 20    // ticks between two steps, so that the collector finds out what the last one has freed,
	longest    = 30 * 20   // or up to so many while chunks are still on their way out
	widening   = 30 * 20   // and until somebody sees more again, or longer when that was too much before,
	wideSlowly = 1200 * 20 // but never longer
)

func (g sight) String() string {
	if g.most == 0 {
		return ""
	}
	return fmt.Sprintf(". Until there is room nobody sees more than %d chunks far, and mobs, farms and machines farther away stand still", g.most)
}

// narrow lets everybody see one chunk less, unless that was done just now.
func (s *Service) narrow() {
	g := &s.sight
	from := g.most
	if from == 0 {
		from = g.asked
	}
	if s.opt.Narrow == nil || from <= leastSight || g.since > 0 && (s.now < g.since+narrowing || s.now < g.since+longest && s.parting()) {
		return
	}
	if g.waits = max(g.waits, widening); g.wider {
		g.waits = min(g.waits*2, wideSlowly)
	}
	g.most, g.since, g.wider = from-1, s.now, false
	s.opt.Narrow(g.most)
}

// parting reports whether many chunks are still on their way out, which is what the last step was for. Each has to be on the disk before its memory is free.
func (s *Service) parting() bool {
	n := 0
	for _, lv := range s.open {
		n += lv.leaving.len()
	}
	return n > 64 || s.writes.bytes.Load() > maxImages/8
}

// widen gives back one chunk when there has been room for a while.
func (s *Service) widen() {
	g := &s.sight
	if g.most == 0 || s.now < g.since+g.waits {
		return
	}
	if g.most, g.since, g.wider = g.most+1, s.now, true; g.most >= g.asked {
		g.most, g.asked = 0, 0
	}
	s.opt.Narrow(g.most)
}

// land has the chunks around a player come that he keeps in any case, although loading waits for memory. They take less than 3 MiB, and without them somebody who joins or is sent elsewhere would stand
// nowhere until others have lost theirs.
func (s *Service) land(t *Ticket) {
	if !s.pressed || s.empty || t.level.closed.Load() {
		return
	}
	for _, c := range t.waits {
		if c.request != nil && within(c.pos, t.at, leastSight) {
			s.loads.hurry(c.request)
		}
	}
}
