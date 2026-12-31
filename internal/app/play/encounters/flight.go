package encounters

import (
	"math"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	dragonVaries = 20 // blocks
	dragonOver   = 15 // blocks above the ground
	dragonLowest = 73
	dragonAt     = 10 // blocks to a place that count as reached
	dragonSees   = 150
	dragonLost   = 130 // blocks to the closest place from which on it finds none, between 128 and 135 as measured
	dragonOuter  = 12  // places of the outer ring
	dragonInner  = 8
)

// dragonPlaces are where dragons fly to: a ring of twelve, 60 blocks wide, one of eight inside, and four near the middle. They
// need the outer ring only while there are crystals.
var dragonPlaces = [...]geom.BlockPos{
	{X: 60}, {X: 51, Z: 29}, {X: 29, Z: 51}, {Z: 60}, {X: -30, Z: 51}, {X: -52, Z: 29},
	{X: -60}, {X: -52, Z: -30}, {X: -30, Z: -52}, {Z: -60}, {X: 29, Z: -52}, {X: 51, Z: -30},
	{X: 40}, {X: 28, Z: 28}, {Z: 40}, {X: -29, Z: 28}, {X: -40}, {X: -29, Z: -29}, {Z: -40}, {X: 28, Z: -29},
	{X: 20}, {Z: 20}, {X: -20}, {Z: -20},
}

// dragonJoins reports whether a dragon flies straight from one place to another.
func dragonJoins(a, b int) bool {
	if a > b {
		a, b = b, a
	}
	switch {
	case b < dragonOuter:
		return b-a == 1 || b-a == dragonOuter-1
	case a < dragonOuter:
		return b-dragonOuter == (2*a+1)/3
	}
	if a, b = a-dragonOuter, b-dragonOuter; b < dragonInner {
		return b-a == 1 || b-a == dragonInner-1
	}
	if b -= dragonInner; a >= dragonInner {
		return true
	}
	by := (a - 2*b + dragonInner) % dragonInner
	return by <= 1 || by == dragonInner-1
}

// dragonRing are the places at the height of the ground below them, and those that a dragon needs now from the first one on.
type dragonRing struct {
	at    [len(dragonPlaces)]geom.Vec3
	first int
}

func (s *Service) dragonRing(l *land) *dragonRing {
	r := &dragonRing{}
	if s.dragonCrystals(l) == 0 {
		r.first = dragonOuter
	}
	for i, at := range dragonPlaces {
		if at.Y = dragonLowest; l.Blocks.Column(at.Chunk()) != nil {
			at.Y = max(at.Y, l.Blocks.Column(at.Chunk()).Height(world.MotionBlockingNoLeaves, at.X, at.Z)+dragonOver)
		}
		r.at[i] = geom.Vec3{X: float64(at.X), Y: float64(at.Y), Z: float64(at.Z)}
	}
	return r
}

// closest returns the first place of all to those who are far away from every place.
func (r *dragonRing) closest(at geom.Vec3) int {
	at = geom.Vec3{X: math.Floor(at.X), Y: math.Floor(at.Y), Z: math.Floor(at.Z)}
	best := r.first
	for i := r.first; i < len(r.at); i++ {
		if apart(r.at[i], at) < apart(r.at[best], at) {
			best = i
		}
	}
	if apart(r.at[best], at) > dragonLost {
		return 0
	}
	return best
}

// next returns the place of the ring after or before one.
func (r *dragonRing) next(from, by int) int {
	many := dragonOuter
	if r.first > 0 {
		many = dragonInner
	}
	return r.first + (from-r.first+by+2*many)%many
}

// way returns the shortest way between two places, without the first one.
func (r *dragonRing) way(from, to int) (way []geom.Vec3) {
	if from < r.first {
		return append([]geom.Vec3{r.at[r.first]}, r.way(r.first, to)...)
	}
	var far [len(dragonPlaces)]float64
	var next [len(dragonPlaces)]int
	var done [len(dragonPlaces)]bool
	for i := range far {
		far[i] = math.Inf(1)
	}
	for far[to] = 0; !done[from]; { // from its end on
		at := -1
		for i := r.first; i < len(far); i++ {
			if !done[i] && (at < 0 || far[i] < far[at]) {
				at = i
			}
		}
		done[at] = true
		for i := r.first; i < len(far); i++ {
			if d := far[at] + apart(r.at[at], r.at[i]); i != at && dragonJoins(at, i) && d < far[i] {
				far[i], next[i] = d, at
			}
		}
	}
	for from != to {
		from = next[from]
		way = append(way, r.at[from])
	}
	return way
}

// roundDragon sends a dragon on around the ring, now and then the other way round.
func (s *Service) roundDragon(l *land, e *entity.Entity, m *dragonMind) {
	ring := s.dragonRing(l)
	from, by := ring.closest(e.Body.Pos), -1
	if s.rand.IntN(dragonFlips) == 0 {
		m.back = !m.back
		by += 6
	}
	if m.back {
		by += 2
	}
	m.way = ring.way(from, ring.next(from, by))
	s.nextDragonPlace(m)
}

// nextDragonPlace returns false at the end of the way.
func (s *Service) nextDragonPlace(m *dragonMind) bool {
	if len(m.way) == 0 {
		return false
	}
	m.goal, m.way = m.way[0], m.way[1:]
	m.goal.Y += s.rand.Float64() * dragonVaries
	m.places++
	return true
}

// dragonArrives reports whether a dragon needs somewhere else to fly to.
func dragonArrives(e *entity.Entity, m *dragonMind) bool {
	far := apart(e.Body.Pos, m.goal)
	return far < dragonAt || far > dragonSees
}

// flyDragon moves a dragon towards its goal.
func (s *Service) flyDragon(l *land, e *entity.Entity, m *dragonMind, phase int32) {
	if dragonSits(phase) {
		s.restDragon(l, e, m, phase)
		return
	}
	from := e.Body
	b := s.steerDragon(from, m.goal, phase, m.stuck, &m.steer)
	m.bent = turned(0, b.Rot.Yaw-from.Rot.Yaw, 180)
	if s.known.dives {
		b.HeadYaw = turned(b.Rot.Yaw, b.HeadYaw, dragonHeadTurn)
	}
	if !s.move(l, e, b) { // nothing runs there, so it turns around
		b.Pos, b.Vel = from.Pos, geom.Vec3{}
		s.move(l, e, b)
		switch phase {
		case dragonCircles:
			m.goal = geom.Vec3{X: 0.5, Y: m.goal.Y, Z: 0.5}
		case dragonCharges: // it gets no closer
			m.passed = max(m.passed, 1)
		}
	}
}

// restDragon is a tick of a dragon that sits. It goes on with its velocity when it takes off.
func (s *Service) restDragon(l *land, e *entity.Entity, m *dragonMind, phase int32) {
	b := e.Body
	if phase == dragonLooks {
		b.Rot.Yaw = s.perchedYaw(b, m.goal, &m.steer)
		m.bent = turned(0, b.Rot.Yaw-e.Body.Rot.Yaw, 180)
	}
	if s.known.dives {
		b.HeadYaw = turned(b.Rot.Yaw, b.HeadYaw, dragonHeadTurn)
	}
	if !s.move(l, e, b) {
		b.Pos, b.Vel = e.Body.Pos, geom.Vec3{}
		s.move(l, e, b)
	}
}
