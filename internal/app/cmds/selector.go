package cmds

import (
	"cmp"
	"iter"
	"math"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Players knows who is online.
type Players interface {
	Online() []Player // in the order they joined, valid until somebody joins or leaves
	Of(*entity.Entity) (Player, bool)
	Max() int
	// Sees reports whether viewer may know that other is online. Plugins can hide players from each other.
	Sees(viewer, other Player) bool
}

// Entities answers what selectors ask about entities.
type Entities interface {
	// Each visits every entity of a level, players included.
	Each(l *tick.Level, visit func(*entity.Entity) bool)
	// Alive is false for a being whose health has run out, although it may lie there for a while.
	Alive(*entity.Entity) bool
	CustomName(*entity.Entity) (text.Text, bool)
	TypeName(*entity.Entity) text.Text // without a name of its own
	Team(*entity.Entity) string
	Score(e *entity.Entity, objective string) (int32, bool)
	// Advanced reports whether a player has an advancement, or one of its criteria unless criterion is "".
	Advanced(p Player, advancement key.Key, criterion string) bool
	// Passes checks a predicate of a datapack. An unknown predicate never passes.
	Passes(e *entity.Entity, predicate key.Key) (passes, known bool)
	Save(*entity.Entity) *nbt.Compound
}

// search is one run of a selector.
type search struct {
	*command.Selector
	c      *Commands
	at     geom.Vec3
	box    geom.AABB // has to touch the entity, only used when dx, dy or dz were given
	touch  bool
	single *tick.Level // the only level to look at, nil for all
	asks   int         // about each entity
	found  []*entity.Entity
}

const (
	asksPerWork = 1 << 4 // conditions of a selector that are asked with the effort of one step
	tagsPerWork = 1 << 6 // tags that are compared with it
)

func (c *Commands) search(src *Source, s *command.Selector) *search {
	q := &search{Selector: s, c: c, at: src.Pos}
	q.asks = len(s.Types) + len(s.Tags) + len(s.Names) + len(s.Teams) + len(s.Modes) + len(s.Scores) + len(s.Predicates) + len(s.Data)
	for _, a := range s.Advancements {
		q.asks += 1 + len(a.Criteria)
	}
	bounded := false
	for _, axis := range [...]struct {
		from *float64
		to   *float64
	}{{s.X, &q.at.X}, {s.Y, &q.at.Y}, {s.Z, &q.at.Z}} {
		if axis.from != nil {
			*axis.to = *axis.from
			bounded = true
		}
	}
	if s.DX != nil || s.DY != nil || s.DZ != nil {
		q.touch, bounded = true, true
		q.box.Min.X, q.box.Max.X = span(q.at.X, s.DX)
		q.box.Min.Y, q.box.Max.Y = span(q.at.Y, s.DY)
		q.box.Min.Z, q.box.Max.Z = span(q.at.Z, s.DZ)
	}
	bounded = bounded || !s.Distance.Open()
	if bounded {
		q.single = src.Level
	}
	return q
}

// span is one side of the volume behind dx: the blocks from the start to the end.
func span(at float64, size *float64) (float64, float64) {
	if size == nil {
		return at, at + 1
	}
	return at + min(*size, 0), at + max(*size, 0) + 1
}

const (
	// largest is more than any entity reaches from its position.
	largest = 16
	// widest is the side of the largest box to look through. Beyond it, visiting every entity is less work than every chunk.
	widest = 512
)

// near returns where to look for entities. ok is false when that is not worth it.
func (q *search) near() (b geom.AABB, ok bool) {
	reach := func(low, high geom.Vec3, by float64) geom.AABB {
		return geom.AABB{Min: geom.Vec3{X: low.X - by, Y: low.Y - by, Z: low.Z - by}, Max: geom.Vec3{X: high.X + by, Y: high.Y + by, Z: high.Z + by}}
	}
	switch {
	case q.Distance.Max != nil:
		b = reach(q.at, q.at, *q.Distance.Max)
	case q.touch:
		b = reach(q.box.Min, q.box.Max, largest)
	default:
		return b, false
	}
	return b, narrow(b.Min.X, b.Max.X) && narrow(b.Min.Y, b.Max.Y) && narrow(b.Min.Z, b.Max.Z)
}

func narrow(low, high float64) bool {
	return low > -2*farthest && high < 2*farthest && high-low <= widest
}

// matches does not allocate, except for the options that need the saved form of an entity.
func (q *search) matches(e *entity.Entity, p Player) bool {
	if (q.Variable == 'e' || q.Variable == 'n') && (e.Removed != entity.Alive || !q.c.env.Entities.Alive(e)) {
		return false
	}
	if q.single != nil && e.Dim != q.single.Dim.Key {
		return false
	}
	if q.touch && !overlap(q.box, q.c.bounds(e)) {
		return false
	}
	if !q.Distance.Open() && !q.Distance.Contains(math.Sqrt(distance(q.at, e.Body.Pos))) {
		return false
	}
	return turned(q.Pitch, e.Body.Rot.Pitch) && turned(q.Yaw, e.Body.Rot.Yaw) &&
		q.kind(e) && q.tagged(e) && q.asPlayer(p) && q.named(e, p) && q.scored(e) && q.rare(e)
}

func distance(a, b geom.Vec3) float64 {
	x, y, z := a.X-b.X, a.Y-b.Y, a.Z-b.Z
	return x*x + y*y + z*z
}

func overlap(a, b geom.AABB) bool {
	return a.Min.X < b.Max.X && a.Max.X > b.Min.X && a.Min.Y < b.Max.Y && a.Max.Y > b.Min.Y && a.Min.Z < b.Max.Z && a.Max.Z > b.Min.Z
}

func (c *Commands) bounds(e *entity.Entity) geom.AABB {
	t := &c.env.Data.Entities[e.Type]
	half, p := float64(t.Width)/2, e.Body.Pos
	return geom.AABB{
		Min: geom.Vec3{X: p.X - half, Y: p.Y, Z: p.Z - half},
		Max: geom.Vec3{X: p.X + half, Y: p.Y + float64(t.Height), Z: p.Z + half},
	}
}

func turned(b command.Bounds[float64], angle float32) bool {
	if b.Open() {
		return true
	}
	low, high, a := 0.0, 359.0, wrapDegrees(float64(angle))
	if b.Min != nil {
		low = *b.Min
	}
	if b.Max != nil {
		high = *b.Max
	}
	low, high = wrapDegrees(low), wrapDegrees(high)
	if low > high {
		return a >= low || a <= high
	}
	return a >= low && a <= high
}

// wrapDegrees returns the same angle between -180 and 180, or 0 for an infinite one.
func wrapDegrees(a float64) float64 {
	if a = math.Mod(a+180, 360); math.IsNaN(a) {
		return 0
	}
	if a < 0 {
		a += 360
	}
	return a - 180
}

func (q *search) kind(e *entity.Entity) bool {
	for i := range q.Types {
		t := &q.Types[i]
		is := e.Type == t.Value.Type
		if t.Value.Type == registry.None {
			_, is = slices.BinarySearch(q.c.env.Data.TagsOf("minecraft:entity_type")[t.Value.Tag], e.Type)
		}
		if is == t.Not {
			return false
		}
	}
	return true
}

func (q *search) tagged(e *entity.Entity) bool {
	if !q.c.work(len(q.Tags) * len(e.Tags) / tagsPerWork) {
		return false
	}
	for _, t := range q.Tags {
		has := slices.Contains(e.Tags, t.Value)
		if t.Value == "" {
			has = len(e.Tags) == 0
		}
		if has == t.Not {
			return false
		}
	}
	return true
}

func (q *search) asPlayer(p Player) bool {
	if p == nil {
		return !q.Players
	}
	for _, m := range q.Modes {
		if (p.Mode() == m.Value) == m.Not {
			return false
		}
	}
	if !q.Level.Open() && !q.Level.Contains(p.Level()) {
		return false
	}
	for i := range q.Advancements {
		a := &q.Advancements[i]
		if a.Criteria == nil && q.c.env.Entities.Advanced(p, a.Key, "") != a.Done {
			return false
		}
		for criterion, done := range a.Criteria {
			if q.c.env.Entities.Advanced(p, a.Key, criterion) != done {
				return false
			}
		}
	}
	return true
}

func (q *search) named(e *entity.Entity, p Player) bool {
	if len(q.Names) == 0 {
		return true
	}
	name := q.c.kinds[e.Type]
	if p != nil {
		name = p.Login()
	} else if custom, ok := q.c.env.Entities.CustomName(e); ok {
		if !q.c.work(command.Size(custom.Value) / copiedPerWork) {
			return false
		}
		name = q.c.env.Lang.Plain(custom)
	}
	for _, n := range q.Names {
		if (n.Value == name) == n.Not {
			return false
		}
	}
	return true
}

func (q *search) scored(e *entity.Entity) bool {
	for _, t := range q.Teams {
		if (q.c.env.Entities.Team(e) == t.Value) == t.Not {
			return false
		}
	}
	for objective, b := range q.Scores {
		if score, ok := q.c.env.Entities.Score(e, objective); !ok || !b.Contains(score) {
			return false
		}
	}
	return true
}

func (q *search) rare(e *entity.Entity) bool {
	for _, p := range q.Predicates {
		if passes, known := q.c.env.Entities.Passes(e, p.Value); !known || passes == p.Not {
			return false
		}
	}
	if len(q.Data) == 0 {
		return true
	}
	saved := q.c.savedEntity(e)
	if q.c.weigh(saved) != nil {
		return false
	}
	for _, d := range q.Data {
		if !q.c.work(command.Effort(saved, d.Value)/reachedPerWork) || command.Covers(saved, d.Value) == d.Not {
			return false
		}
	}
	return true
}

// enough reports whether more entities cannot change the answer.
func (q *search) enough() bool {
	return q.Limit > 0 && q.Order == command.Arbitrary && len(q.found) >= q.Limit
}

func (q *search) consider(e *entity.Entity, p Player) {
	if !q.enough() && q.c.work(q.asks/asksPerWork) && q.matches(e, p) {
		q.found = append(q.found, e)
	}
}

// run finds nobody when it was too much work to look at all of them.
func (q *search) run(src *Source) []*entity.Entity {
	players := q.c.env.Players
	switch {
	case q.Variable == 's':
		if src.Body != nil {
			q.consider(src.Body, src.Player)
		}
	case q.UUID != nil:
		for _, l := range q.c.env.Levels() {
			if e := l.Ents.ByUUID(*q.UUID); e != nil {
				return []*entity.Entity{e}
			}
		}
	case q.Variable == 0:
		for _, p := range players.Online() {
			if strings.EqualFold(p.Login(), q.Name) {
				return []*entity.Entity{p.Body()}
			}
		}
	case q.Players:
		for _, p := range players.Online() {
			q.consider(p.Body(), p)
		}
	default:
		area, bounded := q.near()
		visit := func(e *entity.Entity) bool {
			p, ok := players.Of(e)
			if !ok {
				p = nil // it may hold a nil pointer
			}
			q.consider(e, p)
			return !q.enough()
		}
		for _, l := range q.c.env.Levels() {
			if q.single != nil && l != q.single {
				continue
			}
			if bounded {
				l.Ents.InBox(area, visit)
			} else {
				q.c.env.Entities.Each(l, visit)
			}
		}
	}
	if q.c.effort < 0 {
		return nil
	}
	return q.order()
}

// order sorts what was found and cuts it to the limit.
func (q *search) order() []*entity.Entity {
	nearer := func(a, b *entity.Entity) int {
		return cmp.Compare(distance(q.at, a.Body.Pos), distance(q.at, b.Body.Pos))
	}
	if q.Order == command.Furthest {
		near := nearer
		nearer = func(a, b *entity.Entity) int { return near(b, a) }
	}
	switch q.Order {
	case command.Random:
		rand.Shuffle(len(q.found), func(i, j int) { q.found[i], q.found[j] = q.found[j], q.found[i] })
	case command.Nearest, command.Furthest:
		if q.Limit == 1 && len(q.found) > 1 {
			q.found[0] = slices.MinFunc(q.found, nearer)
		} else {
			slices.SortStableFunc(q.found, nearer)
		}
	}
	if q.Limit > 0 && len(q.found) > q.Limit {
		return q.found[:q.Limit]
	}
	return q.found
}

// entities resolves the argument name. Finding nothing is a failure.
func (c *Commands) entities(src *Source, line *command.Context, name string) ([]*entity.Entity, error) {
	s := command.Value[*command.Selector](line, name)
	found := c.search(src, s).run(src)
	switch {
	case len(found) > 0:
		return found, nil
	case s.Players:
		return nil, command.Fail("argument.entity.notfound.player")
	}
	return nil, command.Fail("argument.entity.notfound.entity")
}

func (c *Commands) entity(src *Source, line *command.Context, name string) (*entity.Entity, error) {
	found, err := c.entities(src, line, name)
	if err != nil {
		return nil, err
	}
	return found[0], nil
}

// players resolves the argument name to the players in it.
func (c *Commands) players(src *Source, line *command.Context, name string) ([]Player, error) {
	found := c.selected(src, command.Value[*command.Selector](line, name))
	if len(found) == 0 {
		return nil, command.Fail("argument.entity.notfound.player")
	}
	return found, nil
}

func (c *Commands) selected(src *Source, s *command.Selector) []Player {
	var list []Player
	for _, e := range c.search(src, s).run(src) {
		if p, ok := c.env.Players.Of(e); ok {
			list = append(list, p)
		}
	}
	return list
}

// present yields the entities that are still there when their turn comes: plugins may remove some while a command runs,
// or send players to another world, where they have a new body. Who was gone before, which only @s can be, still counts, as in the game.
func (c *Commands) present(targets []*entity.Entity) iter.Seq[*entity.Entity] {
	gone := len(targets) == 1 && targets[0].Removed != entity.Alive
	return func(yield func(*entity.Entity) bool) {
		for _, e := range targets {
			if e.Removed != entity.Alive {
				p, player := c.env.Players.Of(e)
				if !player {
					if gone {
						yield(e)
					}
					continue
				}
				if e = p.Body(); e.Removed == entity.Quit {
					continue
				}
			}
			if !yield(e) {
				return
			}
		}
	}
}

// playing is present for players. Dead ones are still there.
func playing(targets []Player) iter.Seq[Player] {
	return func(yield func(Player) bool) {
		for _, p := range targets {
			if !gone(p) && !yield(p) {
				return
			}
		}
	}
}

// gone reports whether a player has left the game. Ask it again between the parts of what somebody gets, which plugins hear of.
func gone(p Player) bool { return p.Body().Removed == entity.Quit }
