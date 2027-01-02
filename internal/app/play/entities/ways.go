package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// Way is where a being is about to walk.
type Way struct {
	Places  []geom.BlockPos
	Next    int  // the place it goes to now
	Reaches bool // it ends where the being wanted to go
}

const wayClose = 1.5 // blocks from the end of a way to its goal

// scouts returns a thought about a being outside of its turn. It is nil for one that cannot look for ways.
func (s *Entities) scouts(e *entity.Entity) *thought {
	r := s.roomOf(e)
	m, ok := e.Logic.(*Mob)
	if !ok || r == nil || r.ents.ByID(e.ID) != e || m.kind == nil || m.Dead() || m.Still {
		return nil
	}
	w := &s.scout
	w.enter(s, r)
	w.now = thought{w: w, e: e, m: m, b: &e.Body, quiet: true}
	w.now.bridles()
	return &w.now
}

// Send lets a being walk to a place, or as close as it gets. So many blocks away from there are close enough. It returns false when there is no way
// at all. Its own wishes may take it elsewhere later.
func (s *Entities) Send(e *entity.Entity, to geom.Vec3, pace float64, reach int32) bool {
	t := s.scouts(e)
	if t == nil {
		return false
	}
	t.walk(to, pace, reach)
	return t.looked && t.walking() && s.mayGo(e, t.m, nil, to)
}

// mayGo asks others whether a being may go the way that it has.
func (s *Entities) mayGo(e *entity.Entity, m *Mob, after *entity.Entity, to geom.Vec3) bool {
	m.mind.unsure = false
	if s.hears&Ways == 0 || s.env.Listener.Routing(e, after, to) && e.Logic == m {
		return true
	}
	s.Stay(e)
	return false
}

func asksForWay(s *Entities, e *entity.Entity, m *Mob, d *deed) {
	var after *entity.Entity
	if d.n > 0 {
		after = s.roomOf(e).ents.ByID(d.other)
	}
	s.mayGo(e, m, after, d.at)
}

// Stay ends the way of a being.
func (s *Entities) Stay(e *entity.Entity) {
	if m, ok := e.Logic.(*Mob); ok {
		m.mind.way, m.mind.at, m.mind.since, m.mind.pursuit.climbs = m.mind.way[:0], 0, s.clock, false
	}
}

// WayOf returns the way of a being that walks.
func (s *Entities) WayOf(e *entity.Entity) (x Way, ok bool) {
	m, isMob := e.Logic.(*Mob)
	if !isMob || m.mind.at >= len(m.mind.way) {
		return x, false
	}
	return Way{Places: slices.Clone(m.mind.way), Next: m.mind.at, Reaches: m.mind.arrives()}, true
}

// Walks reports whether a being has a way to go.
func (s *Entities) Walks(e *entity.Entity) bool {
	m, ok := e.Logic.(*Mob)
	return ok && m.mind.at < len(m.mind.way)
}

const longestWay = 1 << 10 // places of a way that somebody else has found

// Follow lets a being go a way that somebody else has found for it.
func (s *Entities) Follow(e *entity.Entity, way Way, to geom.Vec3, pace float64) bool {
	t := s.scouts(e)
	if t == nil || len(way.Places) == 0 || len(way.Places) > longestWay || way.Next < 0 || way.Next >= len(way.Places) {
		return false
	}
	m := &t.m.mind
	t.setsOut()
	m.way, m.at, m.pace = append(m.way[:0], way.Places...), way.Next, pace
	m.origin, m.slow, m.goal, m.pursuit.climbs = t.b.Pos, 0, to, false
	m.rule.straightens()
	return s.mayGo(e, t.m, nil, to)
}

// Hurry lets a being go on with its way at another pace, and not straight to the place that Head has named.
func (s *Entities) Hurry(e *entity.Entity, pace float64) {
	if m, ok := e.Logic.(*Mob); ok {
		m.mind.pace = pace
		m.mind.rule.straightens()
	}
}

func (x *rule) straightens() {
	if x != nil {
		x.heads = nil
	}
}

func (m *mind) arrives() bool {
	end := m.way[len(m.way)-1]
	return math.Abs(float64(end.X)+0.5-m.goal.X) < wayClose && math.Abs(float64(end.Z)+0.5-m.goal.Z) < wayClose && math.Abs(float64(end.Y)-m.goal.Y) < wayClose
}

// FindWay looks for a way without going it.
func (s *Entities) FindWay(e *entity.Entity, to geom.Vec3, reach int32) (x Way, ok bool) {
	t := s.scouts(e)
	if t == nil {
		return x, false
	}
	before := t.m.mind
	t.m.mind.way = nil
	if t.walk(to, 1, reach); t.looked && t.walking() {
		x, ok = Way{Places: t.m.mind.way, Reaches: t.m.mind.arrives()}, true
	}
	t.m.mind = before
	return x, ok
}

// --- goals of plugins ---------------------------------------------------------------------------------------------------

// Limbs are the parts of the body that a goal can need, one bit each, in the order of the plugin API.
type Limbs uint8

const (
	Walks = Limbs(walks)
	Looks = Limbs(looks)
	Jumps = Limbs(jumps)
	Aims  = Limbs(aims)

	// Unruled is the rank of a limb that no plugin needs.
	Unruled int8 = math.MaxInt8
)

// rule is what plugins have decided about a being.
type rule struct {
	ranks        [parts]int8 // of the goals of plugins that use a limb now
	muted        Limbs       // own goals with one of these never begin
	dull         bool        // no own goal ever does
	goals, hunts uint32      // own goals that never begin either, one bit each

	// What a plugin wants of it in the next tick. It ends with that.
	hops  bool
	heads *steering
	gaze  *geom.Vec3
	turn  float32 // how fast it looks there
	lift  float32 // how far up or down, see Gaze
}

// Rule tells a being which of its limbs goals of plugins use now, and how important those are. Its own goals leave them alone unless they are more important.
func (s *Entities) Rule(e *entity.Entity, ranks [parts]int8) {
	if m, ok := e.Logic.(*Mob); ok {
		m.ruled().ranks = ranks
	}
}

// Unrule takes back everything that plugins have ever done to the goals of a being.
func (s *Entities) Unrule(e *entity.Entity) {
	if m, ok := e.Logic.(*Mob); ok {
		m.mind.rule = nil
	}
}

// Mute takes goals away from a being: those that need one of these limbs, or all of them.
func (s *Entities) Mute(e *entity.Entity, which Limbs, all bool) {
	if m, ok := e.Logic.(*Mob); ok {
		x := m.ruled()
		x.muted, x.dull = x.muted|which, x.dull || all
	}
}

// Wish is a goal of the game that a being has.
type Wish struct {
	Name    string // in the words of the plugin API
	Rank    int8   // the lowest is the most important
	Uses    Limbs
	Hunts   bool // it chooses whom to attack
	Running bool
	Taken   bool // a plugin has taken it away
}

// Wishes returns the goals of a being that the plugin API has a name for.
func (s *Entities) Wishes(e *entity.Entity) (list []Wish) {
	m, ok := e.Logic.(*Mob)
	if !ok || m.kind == nil {
		return nil
	}
	x := m.mind.rule
	if x == nil {
		x = &rule{}
	}
	for _, of := range m.wills(x) {
		for i := range of.list {
			if g := &of.list[i]; g.name != "" {
				list = append(list, Wish{
					Name: s.titleOf(e, g), Rank: g.rank, Uses: Limbs(g.uses), Hunts: of.hunts, Running: *of.running>>i&1 != 0,
					Taken: x.dull || *of.taken>>i&1 != 0 || Limbs(g.uses)&x.muted != 0,
				})
			}
		}
	}
	return list
}

// will is one of the two lists of goals of a being, and what is known about them.
type will struct {
	list    []goal
	running *uint32
	taken   *uint32
	hunts   bool
}

func (m *Mob) wills(x *rule) [2]will {
	return [...]will{{m.kind.goals, &m.mind.goals, &x.goals, false}, {m.kind.hunts, &m.mind.hunts, &x.hunts, true}}
}

// Take takes goals away from a being, or gives them back: those with a name, or all that hunt or do not when the name is empty. It returns how many
// that were. Those that need a muted limb stay away.
func (s *Entities) Take(e *entity.Entity, name string, hunts, away bool) (count int) {
	m, ok := e.Logic.(*Mob)
	if !ok || m.kind == nil {
		return 0
	}
	x := m.ruled()
	if x.dull { // from now on they count one by one
		x.dull, x.goals, x.hunts = false, math.MaxUint32, math.MaxUint32
	}
	for _, of := range m.wills(x) {
		if name == "" && of.hunts == hunts {
			if *of.taken = 0; away {
				*of.taken = math.MaxUint32
			}
			count += len(of.list)
		}
	}
	if name == "" {
		return count
	}
	if count = m.takeNamed(x, away, func(g *goal) bool { return s.titleOf(e, g) == name }); count == 0 {
		count = m.takeNamed(x, away, func(g *goal) bool { return g.name == name }) // what others of its kind would call it
	}
	return count
}

func (m *Mob) takeNamed(x *rule, away bool, fits func(*goal) bool) (count int) {
	for _, of := range m.wills(x) {
		for i := range of.list {
			if !fits(&of.list[i]) {
				continue
			}
			count++
			if away {
				*of.taken |= 1 << i
			} else {
				*of.taken &^= 1 << i
			}
		}
	}
	return count
}

// lame reports whether plugins have taken away all goals that would move a being.
func (x *rule) lame() bool {
	return x != nil && (x.dull || x.goals == math.MaxUint32 || x.muted&Walks != 0)
}

// Head lets a being go straight towards a place during the next tick, without looking for a way.
func (s *Entities) Head(e *entity.Entity, to geom.Vec3, pace float64) {
	if m, ok := e.Logic.(*Mob); ok {
		m.ruled().heads = &steering{to: to, pace: pace, on: true}
	}
}

// Gaze lets a being turn its head to a place, by no more than turn degrees per tick, and up or down by no more than lift. Some swimmers lift it by
// that many degrees per tick instead, however far that is.
func (s *Entities) Gaze(e *entity.Entity, at geom.Vec3, turn, lift float32) {
	m, ok := e.Logic.(*Mob)
	if !ok {
		return
	}
	turn, lift = max(turn, 0), max(lift, 0)
	if x := m.ruled(); m.kind != nil {
		x.gaze, x.turn, x.lift = &at, turn, lift
	} else if !m.Still && !m.Dead() && !s.Types.Info(e.Type).Is("EnderDragon") { // it never thinks
		d := geom.Vec3{X: at.X - e.Body.Pos.X, Y: at.Y - e.Body.Pos.Y - float64(s.eye(e)), Z: at.Z - e.Body.Pos.Z}
		edit(e, func(b *entity.Body) {
			b.HeadYaw, b.Rot.Pitch = towards(b.HeadYaw, yawTo(d), turn), min(max(pitchTo(d), -lift), lift)
		})
	}
}

// Hop lets a being jump as soon as it stands.
func (s *Entities) Hop(e *entity.Entity) {
	if m, ok := e.Logic.(*Mob); ok {
		m.ruled().hops = true
	}
}

// bends does what plugins want in this tick.
func (t *thought) bends(x *rule) {
	if x.heads != nil {
		x.heads.hopping = t.m.mind.want.hopping
		t.m.mind.want, x.heads = *x.heads, nil
	}
	if x.gaze != nil {
		t.lookAt(*x.gaze, x.turn)
		t.m.mind.lift = x.lift
		x.gaze = nil
	}
	if x.hops {
		x.hops, t.gait.jump = false, true
	}
}

func (m *Mob) ruled() *rule {
	if m.mind.rule == nil {
		m.mind.rule = &rule{ranks: [parts]int8{Unruled, Unruled, Unruled, Unruled}}
	}
	return m.mind.rule
}

// allows reports whether plugins leave a goal to a being.
func (x *rule) allows(g *goal) bool {
	if x == nil {
		return true
	}
	if x.dull || Limbs(g.uses)&x.muted != 0 {
		return false
	}
	for part, rank := range x.ranks {
		if g.uses>>part&1 != 0 && rank <= g.rank {
			return false
		}
	}
	return true
}

// Ranks returns how important the goals are that use each limb of a being now, Unruled for a limb that is free.
func (s *Entities) Ranks(e *entity.Entity) (ranks [parts]int8) {
	ranks = [parts]int8{Unruled, Unruled, Unruled, Unruled}
	m, ok := e.Logic.(*Mob)
	if !ok || m.kind == nil {
		return ranks
	}
	for _, x := range [...]struct {
		list    []goal
		running uint32
	}{{m.kind.goals, m.mind.goals}, {m.kind.hunts, m.mind.hunts}} {
		for i := range x.list {
			for part := range parts {
				if x.running>>i&1 != 0 && x.list[i].uses>>part&1 != 0 {
					ranks[part] = min(ranks[part], x.list[i].rank)
				}
			}
		}
	}
	return ranks
}
