package entities

import (
	"cmp"
	"iter"
	"math"
	"math/bits"
	"slices"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	spawnReach   = 8       // chunks around a player in which beings appear
	limitChunks  = 17 * 17 // for which the limits are meant
	spawnTurns   = 4       // each chunk has its turn once in so many ticks, and makes up for the others then. See inTurn.
	countEvery   = 4       // ticks after which the census learns who has walked where. It hears at once of those who come and go.
	surveyEvery  = 20
	animalsEvery = 400 // ticks between the attempts of categories that never vanish
	spawnGroups  = 3
	mostInGroup  = 4
	spawnSide    = 6
	leastFar     = 24.0 // blocks from the nearest player
	eyesight     = 128.0
	animalLight  = 8
	surfaceSlime = 7
	deepSlime    = 40
	slimeSalt    = 987234911
	caveSky      = 32
)

// flock is the players of one chunk, so that looking for the nearest player does not take longer with many of them.
type flock struct {
	home     geom.ChunkPos
	box      geom.AABB // around their feet
	from, to int32     // in zone.feet
	reach    int32     // beings appear up to so many times 16 blocks from them, 0 for never
	runs     int32     // chunks around them that run
	spawn    int32     // and that are far enough inside for beings to appear
}

// reaches reports whether the middle of a chunk is, however high, within so many chunks of blocks of the players.
func (f *flock) reaches(p geom.ChunkPos, chunks int32) bool {
	const half = 8
	x, z, most := float64(p.X<<4+half), float64(p.Z<<4+half), float64(chunks<<4)
	x -= min(max(x, f.box.Min.X), f.box.Max.X)
	z -= min(max(z, f.box.Min.Z), f.box.Max.Z)
	return x*x+z*z < most*most
}

// within reports whether a chunk is in a square of so many chunks around the players.
func (f *flock) within(p geom.ChunkPos, chunks int32) bool {
	return max(abs(p.X-f.home.X), abs(p.Z-f.home.Z)) <= chunks
}

// draws reports whether beings appear in a chunk because of the players.
func (f *flock) draws(p geom.ChunkPos) bool { return f.within(p, f.spawn) && f.reaches(p, f.reach) }

// ring is the chunks around a home.
type ring struct {
	home  geom.ChunkPos
	reach int32
}

// area is 2 x 2 regions of a zone. Its key is that of the first one.
type area struct {
	at     int // in zone.list
	chunks int32
	near   [1 << (2 * patchShift)]int32 // for each chunk, by rows, how many homes are close
}

// zone is the part of a level in which beings appear by themselves.
type zone struct {
	feet    []geom.Vec3 // of all players but spectators, by home
	flocks  []flock
	patches patches                  // of the flocks
	homes   []ring                   // of players, each one once
	chunks  int32                    // that belong to it
	areas   map[tick.RegionKey]*area // those with any of them
	list    []*area
	blocks  []tick.RegionKey // of the same ones
	spare   []*area
	next    []ring // buffer

	around int32             // chunks up to spawnReach away from players, as of the last survey
	reach  int32             // chunks around a player in which beings appear
	own    map[*Player]int32 // the same for those to whom a plugin gives another reach
	runs   func(*Player) (all, spawn int32)
}

func (z *zone) gather(players []*Player, by *whereabouts) {
	z.feet, z.flocks, z.patches = z.feet[:0], z.flocks[:0], z.patches[:0]
	for i := range by.list {
		x := &by.list[i]
		p := players[x.who]
		if !x.seen || p.Unnoticed {
			continue
		}
		reach, ok := z.own[p]
		if !ok {
			reach = z.reach
		}
		runs, spawn := int32(spawnReach), int32(spawnReach)
		if z.runs != nil {
			runs, spawn = z.runs(p)
		}
		if n := len(z.flocks); n == 0 || z.flocks[n-1].home != x.home {
			z.flocks = append(z.flocks, flock{home: x.home, box: geom.AABB{Min: x.at, Max: x.at}, from: int32(len(z.feet))})
			z.patches = z.patches.add(x.home)
		}
		z.feet = append(z.feet, x.at)
		k := &z.flocks[len(z.flocks)-1]
		k.box, k.to = geom.AABB{
			Min: geom.Vec3{X: min(k.box.Min.X, x.at.X), Y: min(k.box.Min.Y, x.at.Y), Z: min(k.box.Min.Z, x.at.Z)},
			Max: geom.Vec3{X: max(k.box.Max.X, x.at.X), Y: max(k.box.Max.Y, x.at.Y), Z: max(k.box.Max.Z, x.at.Z)},
		}, int32(len(z.feet))
		k.reach, k.runs, k.spawn = max(k.reach, reach), max(k.runs, runs), max(k.spawn, spawn)
	}
}

// inReach appends those of some flocks that may be within the given distance of a place along both axes.
func inReach(dst, flocks []flock, at geom.Vec3, reach float64) []flock {
	for i := range flocks {
		if f := &flocks[i]; f.box.Min.X < at.X+reach && f.box.Max.X > at.X-reach && f.box.Min.Z < at.Z+reach && f.box.Max.Z > at.Z-reach {
			dst = append(dst, *f)
		}
	}
	return dst
}

// distance returns the squared distance to the nearest player of some flocks, or any that is not above enough when there is one.
func (z *zone) distance(flocks []flock, at geom.Vec3, enough float64) float64 {
	far := math.Inf(1)
	for i := range flocks {
		f := &flocks[i]
		closest := geom.Vec3{X: min(max(at.X, f.box.Min.X), f.box.Max.X), Y: min(max(at.Y, f.box.Min.Y), f.box.Max.Y), Z: min(max(at.Z, f.box.Min.Z), f.box.Max.Z)}
		if between(closest, at) >= far {
			continue
		}
		for _, p := range z.feet[f.from:f.to] {
			far = min(far, between(p, at))
		}
		if far <= enough {
			return far
		}
	}
	return far
}

// gauge knows how far the nearest of some players is from one place, and that says enough about most places around it.
type gauge struct {
	*zone
	flocks []flock
	from   geom.Vec3
	far    float64

	at          geom.Vec3 // the place in question
	least, most float64   // from there
}

func (g *gauge) ask(at geom.Vec3) {
	const unsure = 1e-3
	way := math.Sqrt(between(at, g.from)) + unsure
	g.at, g.least, g.most = at, g.far-way, g.far+way
}

// beyond reports whether all of them are more than some blocks away.
func (g *gauge) beyond(blocks float64) bool {
	return g.least > blocks || g.most > blocks && g.distance(g.flocks, g.at, blocks*blocks) > blocks*blocks
}

// move follows the players.
func (z *zone) move(r *room) {
	z.reach = r.set.SpawnReach
	r.where.follow(r.players)
	z.gather(r.players, &r.where)
	z.next = z.next[:0]
	for _, f := range z.flocks {
		z.next = append(z.next, ring{f.home, min(max(f.reach, z.reach), f.runs)})
	}
	if slices.Equal(z.next, z.homes) {
		return
	}
	for i, j := 0, 0; i < len(z.next) || j < len(z.homes); {
		order := 0
		switch {
		case j == len(z.homes):
			order = -1
		case i == len(z.next):
			order = 1
		default:
			order = byRing(z.next[i], z.homes[j])
		}
		if order < 0 {
			z.cover(r, z.next[i], 1)
		} else if order > 0 {
			z.cover(r, z.homes[j], -1)
		}
		if order <= 0 {
			i++
		}
		if order >= 0 {
			j++
		}
	}
	z.homes = append(z.homes[:0], z.next...)
}

const (
	dwellsEvery = 200   // ticks after which the time of a chunk grows by as many
	worthSaving = 36000 // ticks for which alone a chunk is saved, a hundredth of what matters
)

// dwell counts how long players have been near the chunks of the zone, a part of them in each tick.
func (r *room) dwell(now uint64) {
	if r.set.Lived >= 0 {
		return
	}
	for i, k := range r.zone.blocks {
		for n := range int32(4) {
			x, z := k.X+n&1, k.Z+n>>1
			if (uint64(uint32(x*31+z))+now)%dwellsEvery == 0 {
				r.dwellIn(r.zone.list[i], geom.ChunkPos{X: x << tick.RegionShift, Z: z << tick.RegionShift})
			}
		}
	}
}

// dwellIn lets the chunks of a region grow older that belong to the zone.
func (r *room) dwellIn(a *area, first geom.ChunkPos) {
	for i := range int32(16) {
		p := geom.ChunkPos{X: first.X + i&3, Z: first.Z + i>>2}
		if a.near[spotIn(p)] == 0 {
			continue
		}
		if c := r.Blocks.Column(p); c != nil {
			before := c.Inhabited / worthSaving
			c.Inhabited += dwellsEvery
			c.Dirty = c.Dirty || c.Inhabited/worthSaving != before
		}
	}
}

// spotIn is the place of a chunk in its patch, by rows.
func spotIn(p geom.ChunkPos) int32 {
	const last = 1<<patchShift - 1
	return p.Z&last<<patchShift | p.X&last
}

// Lived returns how many ticks players have spent near a chunk.
func (s *Entities) Lived(l *tick.Level, c *world.Column) int64 {
	if fixed := s.rooms[l.Index].set.Lived; fixed >= 0 {
		return fixed
	}
	return c.Inhabited
}

// Slimes reports whether slimes live deep below a chunk.
func (s *Entities) Slimes(l *tick.Level, p geom.ChunkPos) bool {
	r := s.rooms[l.Index]
	set := &r.set.Slimes
	return set.Everywhere || slimy(r.seed, set.Salt, p.X, p.Z)
}

func byPlace(a, b geom.ChunkPos) int {
	if a.Z != b.Z {
		return int(a.Z) - int(b.Z)
	}
	return int(a.X) - int(b.X)
}

func byRing(a, b ring) int { return cmp.Or(byPatch(a.home, b.home), cmp.Compare(a.reach, b.reach)) }

// cover counts a home for the chunks around it, or no longer.
func (z *zone) cover(r *room, c ring, by int32) {
	if z.areas == nil {
		z.areas = map[tick.RegionKey]*area{}
	}
	const side = 1 << patchShift
	west, north, east, south := c.home.X-c.reach, c.home.Z-c.reach, c.home.X+c.reach, c.home.Z+c.reach
	for v := north &^ (side - 1); v <= south; v += side {
		for u := west &^ (side - 1); u <= east; u += side {
			k := tick.RegionKey{Dim: r.Index, X: u >> tick.RegionShift, Z: v >> tick.RegionShift}
			a := z.area(k)
			for y := max(v, north); y <= min(v+side-1, south); y++ {
				for x := max(u, west); x <= min(u+side-1, east); x++ {
					n := &a.near[spotIn(geom.ChunkPos{X: x, Z: y})]
					if *n += by; *n == 0 {
						a.chunks--
						z.chunks--
					} else if *n == 1 && by > 0 {
						a.chunks++
						z.chunks++
					}
				}
			}
			if a.chunks == 0 {
				z.drop(k, a)
			}
		}
	}
}

// area returns the one of a key, which may be new.
func (z *zone) area(k tick.RegionKey) *area {
	a := z.areas[k]
	if a == nil {
		if n := len(z.spare); n > 0 {
			a, z.spare = z.spare[n-1], z.spare[:n-1]
		} else {
			a = &area{}
		}
		a.at, z.areas[k] = len(z.list), a
		z.list, z.blocks = append(z.list, a), append(z.blocks, k)
	}
	return a
}

// drop takes an area without chunks away.
func (z *zone) drop(k tick.RegionKey, a *area) {
	last := len(z.list) - 1
	z.list[a.at], z.blocks[a.at] = z.list[last], z.blocks[last]
	z.list[a.at].at = a.at
	z.list[last] = nil
	z.list, z.blocks = z.list[:last], z.blocks[:last]
	delete(z.areas, k)
	z.spare = append(z.spare, a)
}

// census counts the beings that share the limits of their category.
type census struct {
	total   []int32   // by category
	homes   []flock   // the players when it was taken
	patches patches   // of them
	at      [][]int32 // by home and category
	charges []charge
	parts   []headcount
	shared  bool   // the limit of all players together matters, too
	reach   int32  // then the chunks around a home that count for it, unless it has more of its own
	wide    int32  // the most chunks around any home that count for it
	open    uint64 // categories with room for more, one bit each
	stale   bool   // it must be taken again at once
}

// headcount is what one worker counts in some of the chunks.
type headcount struct {
	total   []int32
	charges []charge
	here    []tally // the beings of the chunk at hand
}

// charge is a being that keeps others at a distance.
type charge struct {
	at     geom.Vec3
	amount float64
}

// count takes the census of a level anew.
func (s *Entities) count(r *room) { s.countBy(r, nil) }

// countBy is count with the help of the workers, if somebody can call them.
func (s *Entities) countBy(r *room, together func()) {
	c := &r.census
	c.shared, c.reach, c.wide = r.set.Shared, r.set.SpawnReach, 0
	c.total = append(c.total[:0], make([]int32, len(s.data.Categories))...)
	c.homes, c.patches = append(c.homes[:0], r.zone.flocks...), append(c.patches[:0], r.zone.patches...)
	c.at = slices.Grow(c.at[:0], len(c.homes))[:len(c.homes)]
	for i := range c.at {
		if f := &c.homes[i]; c.shared {
			c.wide = max(c.wide, c.reach, f.reach)
		} else {
			c.wide = max(c.wide, f.runs)
		}
		c.at[i] = append(c.at[i][:0], make([]int32, len(s.data.Categories))...)
	}
	c.charges, c.stale = c.charges[:0], false
	const most = 256 // parts, each of at least as many chunks
	c.parts = slices.Grow(c.parts[:0], most)[:min(r.ents.Occupied()/most+1, most)]
	if s.counted = r; together != nil {
		together()
	} else {
		for i := range c.parts {
			s.countPart(r, i)
		}
	}
	for i := range c.parts {
		for group, n := range c.parts[i].total {
			c.total[group] += n
		}
		c.charges = append(c.charges, c.parts[i].charges...)
	}
}

// counting lets the workers take a census together.
type counting struct{ s *Entities }

func (counting) Name() string { return "spawning" }

func (x counting) Items(*tick.Tick) int { return len(x.s.counted.census.parts) }

func (x counting) Run(_ *tick.Tick, _, item int) { x.s.countPart(x.s.counted, item) }

func (s *Entities) countPart(r *room, part int) {
	c := &r.census
	x := &c.parts[part]
	x.total, x.charges = append(x.total[:0], make([]int32, len(c.total))...), x.charges[:0]
	for p, list := range r.ents.Part(part, len(c.parts)) {
		x.here = x.here[:0]
		for _, e := range list {
			if !r.counts(e) {
				continue
			}
			x.meet(s.data.Entities[e.Type].Category)
			if !s.spaced[e.Type] {
				continue
			}
			if h := s.habitat(r, blockAt(e.Body.Pos)); h != nil {
				if cost, ok := h.costs[e.Type]; ok {
					x.charges = append(x.charges, charge{e.Body.Pos, cost.charge})
				}
			}
		}
		if len(x.here) == 0 {
			continue
		}
		for _, t := range x.here {
			x.total[t.group] += t.n
		}
		for i := range c.holders(p) {
			for _, t := range x.here {
				atomic.AddInt32(&c.at[i][t.group], t.n) // others may count for the same home
			}
		}
	}
}

// counts reports whether a being fills the limit of its category.
func (r *room) counts(e *entity.Entity) bool {
	m, ok := e.Logic.(*Mob)
	return ok && !m.exempt(e) && (m.wild || r.set.CountAll)
}

// recount tells the census of a being that comes, or leaves with a by of -1.
func (s *Entities) recount(r *room, e *entity.Entity, by int32) {
	c := &r.census
	if len(c.homes) == 0 || !r.counts(e) {
		return
	}
	c.add(entity.ChunkAt(e.Body.Pos), s.data.Entities[e.Type].Category, by)
	if by < 0 && s.spaced[e.Type] {
		if h := s.habitat(r, blockAt(e.Body.Pos)); h != nil {
			_, charged := h.costs[e.Type]
			c.stale = c.stale || charged
		}
	}
}

// holds reports whether what lives in a chunk fills the limits of the players of a home.
func (c *census) holds(f *flock, p geom.ChunkPos) bool {
	if c.shared {
		return f.reaches(p, max(c.reach, f.reach))
	}
	return f.within(p, f.runs)
}

// add counts more beings of a category for everybody who lives around a chunk.
func (c *census) add(p geom.ChunkPos, group uint8, n int32) {
	c.total[group] += n
	for i := range c.holders(p) {
		c.at[i][group] += n
	}
}

// tally is how many beings of a category a chunk has.
type tally struct {
	group uint8
	n     int32
}

// meet counts one more being of a category in the chunk at hand.
func (x *headcount) meet(group uint8) {
	for i := range x.here {
		if x.here[i].group == group {
			x.here[i].n++
			return
		}
	}
	x.here = append(x.here, tally{group, 1})
}

// follows reports whether as many chunks run and draw beings around the homes as when the census was taken.
func (c *census) follows(flocks []flock) bool {
	i := 0
	for n := range c.homes {
		h := &c.homes[n]
		for i < len(flocks) && byPatch(flocks[i].home, h.home) < 0 {
			i++
		}
		if i == len(flocks) {
			break
		}
		if f := &flocks[i]; f.home == h.home && (f.reach != h.reach || f.runs != h.runs || f.spawn != h.spawn) {
			return false
		}
	}
	return true
}

// holders yields the homes whose limits are filled by what lives in a chunk.
func (c *census) holders(p geom.ChunkPos) iter.Seq[int] {
	return func(yield func(int) bool) {
		for from, to := range c.patches.near(geom.ChunkPos{X: p.X - c.wide, Z: p.Z - c.wide}, geom.ChunkPos{X: p.X + c.wide, Z: p.Z + c.wide}) {
			for i := from; i < to; i++ {
				if c.holds(&c.homes[i], p) && !yield(i) {
					return
				}
			}
		}
	}
}

func abs(v int32) int32 { return max(v, -v) }

func (s *Entities) habitat(r *room, p geom.BlockPos) *habitat {
	return s.habitatIn(r, r.Blocks.Column(p.Chunk()), p)
}

// habitatIn is habitat for somebody who has the chunk at hand, or nil.
func (s *Entities) habitatIn(r *room, c *world.Column, p geom.BlockPos) *habitat {
	list := s.habitatsOf(r)
	if c == nil || !r.Inside(p.Y) {
		return nil
	}
	if id := c.Biome(p.X, p.Y, p.Z); int(id) < len(list) {
		return &list[id]
	}
	return nil
}

func (s *Entities) habitatsOf(r *room) []habitat {
	if r.habitats != nil {
		return r.habitats
	}
	return s.habitats
}

// survey counts the chunks up to spawnReach away from players, whether they run or not.
func (z *zone) survey() {
	if z.around = z.chunks; z.reach == spawnReach && !slices.ContainsFunc(z.flocks, func(f flock) bool { return f.runs < spawnReach }) {
		return
	}
	near := map[geom.ChunkPos]struct{}{}
	for _, f := range z.flocks {
		for x := f.home.X - spawnReach; x <= f.home.X+spawnReach; x++ {
			for y := f.home.Z - spawnReach; y <= f.home.Z+spawnReach; y++ {
				near[geom.ChunkPos{X: x, Z: y}] = struct{}{}
			}
		}
	}
	z.around = int32(len(near))
}

// limit is how many members of a category all players together may have.
func (r *room) limit(group int) int64 {
	return int64(r.groups[group].Cap) * int64(r.zone.around) / limitChunks
}

// full reports whether no more members of a category may appear anywhere in this tick.
func (r *room) full(group int) bool {
	c := &r.census
	if c.shared {
		return int64(c.total[group]) >= r.limit(group)
	}
	return !slices.ContainsFunc(c.at, func(n []int32) bool { return n[group] < r.groups[group].Cap })
}

// vacancies returns how many more members of a category may appear in a chunk. Everybody whose limits it fills must have room for
// them. When all players share a limit, one of them is enough, and a group that begins below it is carried through.
func (s *Entities) vacancies(r *room, group uint8, p geom.ChunkPos) (left int64) {
	c, limit := &r.census, int64(r.groups[group].Cap)
	for i := range c.holders(p) {
		switch room := limit - int64(c.at[i][group]); {
		case !c.shared && room <= 0:
			return 0
		case !c.shared && (left == 0 || room < left):
			left = room
		case c.shared && room > 0 && c.homes[i].draws(p):
			return math.MaxInt64
		}
	}
	return left
}

// tenant is a home near some regions, with the categories that have filled its limits, one bit each.
type tenant struct {
	home *flock
	full uint64
}

// tenants finds the homes whose limits matter in 2 x 2 regions, and the categories for which any of them has room.
func (w *worker) tenants(k tick.RegionKey) (open uint64) {
	const last = 2<<tick.RegionShift - 1
	r, c, x, z := w.room, &w.room.census, k.X<<tick.RegionShift, k.Z<<tick.RegionShift
	w.homes = w.homes[:0]
	for from, to := range c.patches.near(geom.ChunkPos{X: x - c.wide, Z: z - c.wide}, geom.ChunkPos{X: x + last + c.wide, Z: z + last + c.wide}) {
		for i := from; i < to; i++ {
			full := uint64(0)
			for left := c.open; left != 0; left &= left - 1 {
				if group := bits.TrailingZeros64(left); c.at[i][group] >= r.groups[group].Cap {
					full |= 1 << group
				}
			}
			open |= c.open &^ full
			w.homes = append(w.homes, tenant{&c.homes[i], full})
		}
	}
	return open
}

// roomIn returns those of some categories for which vacancies finds any in a chunk.
func (w *worker) roomIn(p geom.ChunkPos, open uint64) (room uint64) {
	c, held := &w.room.census, false
	for _, x := range w.homes {
		switch {
		case !c.holds(x.home, p):
		case !c.shared:
			if held, open = true, open&^x.full; open == 0 {
				return 0
			}
		case x.home.draws(p):
			room |= open &^ x.full
		}
	}
	if held {
		return open
	}
	return room
}

// Share is how much of a limit a category of beings has used up.
type Share struct {
	Name        string
	Have, Limit int64
}

// Shares counts the beings of a level, for all players together, and says in how many chunks they may appear by themselves.
func (s *Entities) Shares(l *tick.Level) (list []Share, chunks int) {
	r := s.rooms[l.Index]
	r.zone.survey()
	s.count(r)
	for i := range r.groups {
		if c := &r.groups[i]; c.Cap >= 0 {
			list = append(list, Share{c.Name, int64(r.census.total[i]), r.limit(i)})
		}
	}
	return list, int(r.zone.around)
}

// SharesOf counts the beings around a player.
func (s *Entities) SharesOf(p *Player) (list []Share) {
	r := s.roomOf(p.Entity)
	s.count(r)
	home := slices.IndexFunc(r.census.homes, func(f flock) bool { return f.home == blockAt(p.Body.Pos).Chunk() })
	for i := range r.groups {
		if c := &r.groups[i]; c.Cap >= 0 {
			have := int64(0)
			if home >= 0 {
				have = int64(r.census.at[home][i])
			}
			list = append(list, Share{c.Name, have, int64(c.Cap)})
		}
	}
	return list
}

// spawning lets beings appear by themselves.
type spawning struct{ s *Entities }

func (spawning) Name() string { return "spawning" }

func (x spawning) Regions(t *tick.Tick, dst []tick.RegionKey) []tick.RegionKey {
	s := x.s
	if len(s.habitats) == 0 {
		return dst
	}
	for _, r := range s.rooms {
		if r == nil {
			continue
		}
		s.look(r)
		r.zone.runs = s.env.Runs
		r.zone.move(r)
		r.dwell(t.Number)
		if r.census.open = 0; len(r.zone.homes) == 0 || r.set.NoArrivals || !s.rule(r.Level, "minecraft:spawn_mobs") {
			r.census.stale = true // when it goes on
			continue
		}
		s.lookForStart(r)
		if r.set.Shared && (t.Number%surveyEvery == 0 || r.zone.around == 0) {
			r.zone.survey()
		}
		if t.Number%countEvery == 0 || r.census.stale || r.census.total == nil || !r.census.follows(r.zone.flocks) {
			s.countBy(r, s.headcount)
		}
		monsters := (r.difficulty != peaceful || s.gentle()) && s.rule(r.Level, "minecraft:spawn_monsters")
		for i := range r.groups {
			c := &r.groups[i]
			if c.Cap < 0 || !c.Friendly && !monsters || c.Friendly && r.set.NoAnimals || r.attempts(i, t.Number) == 0 {
				continue
			}
			if !r.full(i) {
				r.census.open |= 1 << i
			}
		}
		if r.census.open == 0 {
			continue
		}
		s.findHabited(r)
		dst = append(dst, r.zone.blocks...)
	}
	return dst
}

// lookForStart remembers the middle of the block where players begin.
func (s *Entities) lookForStart(r *room) {
	if r.begins = false; s.env.Start == nil {
		return
	}
	at, ok := s.env.Start(r.Level)
	r.start, r.begins = plus(middle(at), geom.Vec3{Y: 0.5}), ok
}

// inTurn returns the chunk that has its turn in a tick in the place of one of a region. A region stands for the 2 x 2 regions that
// begin with it, and each tick takes every second chunk of every second row of them. So those of a tick lie all over the land.
func inTurn(k tick.RegionKey, p geom.ChunkPos, now uint64) geom.ChunkPos {
	return geom.ChunkPos{X: 2*p.X - k.X<<tick.RegionShift + int32(now&1), Z: 2*p.Z - k.Z<<tick.RegionShift + int32(now>>1&1)}
}

func (x spawning) Compute(t *tick.Tick, n int, k tick.RegionKey, chunks []geom.ChunkPos, dst []tick.Intent) []tick.Intent {
	s := x.s
	w, r := &s.workers[n], s.rooms[k.Dim]
	w.enter(s, r)
	open := w.tenants(k)
	if open == 0 {
		return dst
	}
	w.biomes.known = false
	const half = 16 << tick.RegionShift // of two regions
	at, sight := geom.Vec3{X: float64(k.X)*half + half, Z: float64(k.Z)*half + half}, half+s.spawnSight()
	w.around = w.around[:0]
	for from, to := range r.zone.patches.near(square(at.X, at.Z, sight)) {
		w.around = inReach(w.around, r.zone.flocks[from:to], at, sight)
	}
	for _, p := range chunks {
		p = inTurn(k, p, t.Number)
		if !slices.ContainsFunc(w.around, func(f flock) bool { return f.draws(p) }) {
			continue
		}
		some := w.native(k, p, w.roomIn(p, open))
		if some == 0 {
			continue
		}
		w.lands.first, w.lands.list = geom.ChunkPos{X: p.X - strays, Z: p.Z - strays}, [len(w.lands.list)]land{}
		if !w.land(p).runs {
			continue
		}
		seed := s.env.Seed ^ t.Number*0x9E3779B97F4A7C15 ^ uint64(uint32(p.X))<<32 ^ uint64(uint32(p.Z)) ^ uint64(k.Dim)<<60
		const middle = 8
		w.close = inReach(w.close[:0], w.around, geom.Vec3{X: float64(p.X<<4 + middle), Z: float64(p.Z<<4 + middle)}, middle+s.spawnSight())
		for ; some != 0; some &= some - 1 {
			group := bits.TrailingZeros64(some)
			d := dice(seed ^ uint64(group)<<54)
			d = dice(d.next()) // otherwise the numbers of one tick are those of the last one, moved by a place
			for range r.attempts(group, t.Number) {
				dst = w.attempt(&d, p, uint8(group), dst)
			}
		}
	}
	w.lands.list, w.lands.other = [len(w.lands.list)]land{}, land{} // or it would hold on to chunks that are gone
	return dst
}

// strays is how many chunks a group gets away from the one where it begins, as long as it is not an unusually large one.
const strays = 2

// land is what those who look for a place have to know about a chunk.
type land struct {
	*world.Column
	known, runs bool
	ruins       bool // structures reach into it
}

// land returns a chunk around the one at hand, of which each is looked up once.
func (w *worker) land(p geom.ChunkPos) *land {
	l := &w.lands.other
	if x, z := uint32(p.X-w.lands.first.X), uint32(p.Z-w.lands.first.Z); x <= 2*strays && z <= 2*strays {
		if l = &w.lands.list[z*(2*strays+1)+x]; l.known {
			return l
		}
	}
	*l = land{known: true, runs: w.s.active(w.room, p), Column: w.room.Blocks.Column(p)}
	if l.runs {
		saved, _ := l.Extra.Compound("structures")
		near, _ := saved.Compound("References")
		l.ruins = near.Len() > 0
	}
	return l
}

// native returns those of some categories of which any appear in the biomes around a chunk of 2 x 2 regions.
func (w *worker) native(k tick.RegionKey, p geom.ChunkPos, some uint64) uint64 {
	const side = 1<<patchShift + 2*strays
	r, first := w.room, geom.ChunkPos{X: k.X<<tick.RegionShift - strays, Z: k.Z<<tick.RegionShift - strays}
	if some == 0 {
		return 0
	}
	if !w.biomes.known {
		w.biomes.known = true
		for i := range int32(side * side) {
			w.biomes.list[i] = 0
			if c := r.Blocks.Column(geom.ChunkPos{X: first.X + i%side, Z: first.Z + i/side}); c != nil {
				w.biomes.list[i] = c.BiomeBits()
			}
		}
	}
	found := uint64(0)
	for z := range int32(2*strays + 1) {
		at := (p.Z-first.Z-strays+z)*side + p.X - first.X - strays
		for _, some := range w.biomes.list[at:][:2*strays+1] {
			found |= some
		}
	}
	for left := some; left != 0; left &= left - 1 {
		if group := bits.TrailingZeros64(left); r.habited[group]&found == 0 {
			some &^= 1 << group
		}
	}
	return some
}

// findHabited finds out in which biomes each category appears, as BiomeBits has them.
func (s *Entities) findHabited(r *room) {
	r.habited = append(r.habited[:0], make([]uint64, len(s.data.Categories))...)
	for i, h := range s.habitatsOf(r) {
		for group, n := range h.totals {
			if n > 0 {
				r.habited[group] |= 1 << (i & 63)
			}
		}
	}
	for _, h := range s.haunts { // nobody knows yet where those are
		for group, n := range h.totals {
			if n > 0 {
				r.habited[group] = ^uint64(0)
			}
		}
	}
}

// spawnSight is how far from a chunk players matter for what appears there. A group may stray from the chunk where it begins.
func (s *Entities) spawnSight() float64 {
	return eyesight + spawnSide*float64(max(s.largest, mostInGroup))
}

// attempt tries to let a few beings of a category appear around a random place of a chunk.
func (w *worker) attempt(d *dice, p geom.ChunkPos, group uint8, dst []tick.Intent) []tick.Intent {
	r, s := w.room, w.s
	x, z := p.X<<4+d.below(16), p.Z<<4+d.below(16)
	y := r.Dim.MinY + d.below(w.land(p).Height(world.WorldSurface, x, z)-r.Dim.MinY+1)
	if y <= r.Dim.MinY {
		return dst
	}
	if state, _ := r.Blocks.Get(geom.BlockPos{X: x, Y: y, Z: z}); s.data.States[state].Flags&registry.Conducts != 0 {
		return dst
	}
	near := gauge{zone: &r.zone, flocks: w.close, from: middle(geom.BlockPos{X: x, Y: y, Z: z})}
	near.far = math.Sqrt(near.distance(near.flocks, near.from, 0))
	made, order := 0, d.share()
	for range spawnGroups {
		var pick *spawn
		at := geom.BlockPos{X: x, Y: y, Z: z}
		size, lot := 1+d.below(mostInGroup), d.share()
		for i := int32(0); i < size; i++ {
			at.X += d.below(spawnSide) - d.below(spawnSide)
			at.Z += d.below(spawnSide) - d.below(spawnSide)
			spot := middle(at)
			if near.ask(spot); !near.beyond(leastFar) || near.beyond(eyesight) || r.begins && between(r.start, spot) < leastFar*leastFar {
				continue
			}
			l := w.land(at.Chunk())
			if !l.runs {
				continue
			}
			h := s.habitatIn(r, l.Column, at)
			if h == nil {
				continue
			}
			lives := h
			if l.ruins {
				lives = s.haunted(r, h, group, at)
			}
			if pick == nil {
				if pick = lives.pick(d, group); pick == nil {
					break
				}
				size = pick.least + d.below(pick.most-pick.least+1)
			}
			if pick.kind == registry.None || !lives.has(group, pick.kind) {
				continue
			}
			if info := &s.data.Entities[pick.kind]; !info.SpawnsFar && near.beyond(float64(r.groups[info.Category].Vanish)) {
				continue
			}
			if !w.suits(d, pick.kind, at, 0) || !s.affords(r, h, pick.kind, spot) {
				continue
			}
			dst = append(dst, tick.Intent{Kind: tick.SpawnEntity, Pos: at, State: registry.State(pick.kind), Amount: lot, Vec: geom.Vec3{X: order, Y: float64(p.X), Z: float64(p.Z)}})
			if made++; made >= s.flock(pick.kind) {
				return dst
			}
		}
	}
	return dst
}

func (h *habitat) pick(d *dice, group uint8) *spawn {
	if h.totals == nil || h.totals[group] == 0 {
		return nil
	}
	n := d.below(h.totals[group])
	for i := range h.spawns[group] {
		x := &h.spawns[group][i]
		if n -= x.weight; n < 0 {
			return x
		}
	}
	return nil
}

func (h *habitat) has(group uint8, kind registry.ID) bool {
	return h.spawns != nil && slices.ContainsFunc(h.spawns[group], func(x spawn) bool { return x.kind == kind })
}

// affords reports whether a being would be far enough from others of its kind, where a biome wants that.
func (s *Entities) affords(r *room, h *habitat, kind registry.ID, at geom.Vec3) bool {
	cost, ok := h.costs[kind]
	if !ok {
		return true
	}
	sum := 0.0
	for _, c := range r.census.charges {
		if d := math.Sqrt(between(c.at, at)); d > 0 {
			sum += c.amount / d
		} else {
			return false
		}
	}
	return sum*cost.charge <= cost.budget
}

// suits reports whether a place is good for a type.
func (w *worker) suits(d *dice, kind registry.ID, at geom.BlockPos, far float64) bool {
	s, r := w.s, w.room
	info := &s.data.Entities[kind]
	about, k := &r.groups[info.Category], s.kinds[kind]
	if !r.ends.Holds(at) || !info.SpawnsFar && far > sq(about.Vanish) || k != nil && k.hides && r.Open(at) || !s.roomy(r, kind, at) ||
		r.difficulty == peaceful && !about.Friendly && (k == nil || !k.gentle) {
		return false
	}
	switch {
	case k != nil && k.spawns != nil:
		if !k.spawns(w, *d, at) {
			return false
		}
		d.next()
	case info.Class == "Slime":
		if !w.slimes(d, at) || !w.cubeFits(info.Key, at, cubeLarge) { // there is room for a large one, whatever its size will be
			return false
		}
	case info.Is("Monster"):
		if !w.gloomy(d, at) {
			return false
		}
	case info.Is("Animal"):
		if !w.greets(at, usualGround) {
			return false
		}
	}
	return w.space.Free(s.sizeOf(kind).At(middle(at)), entity.Stance{})
}

func (s *Entities) sizeOf(kind registry.ID) entity.Size {
	info := &s.data.Entities[kind]
	return entity.Size{Width: info.Width, Height: info.Height}
}

// roomy reports whether the blocks at a place let a type stand there.
func (s *Entities) roomy(r *room, kind registry.ID, at geom.BlockPos) bool {
	if s.data.Entities[kind].Placement != "on_ground" {
		return s.data.Entities[kind].Placement == "no_restrictions" || s.floats(r, kind, at)
	}
	below, ok := r.Blocks.Get(geom.BlockPos{X: at.X, Y: at.Y - 1, Z: at.Z})
	if !ok {
		return false
	}
	if _, may := slices.BinarySearch(s.data.Spawns[s.data.States[below].SpawnRule], kind); !may {
		return false
	}
	for up := range int32(2) {
		state, _ := r.Blocks.Get(geom.BlockPos{X: at.X, Y: at.Y + up, Z: at.Z})
		info := &s.data.States[state]
		if info.Flags&(registry.FullCollision|registry.SignalSource) != 0 || s.data.Fluids[info.Fluid].Amount > 0 || s.touches[info.Block].bars {
			return false
		}
		switch s.touches[info.Block].kind {
		case flame:
			return false
		case bush, snow, wilts:
			if !s.unhurtBy(kind, info.Block) {
				return false
			}
		}
	}
	return true
}

// gloomy reports whether it is dark enough for monsters.
func (w *worker) gloomy(d *dice, at geom.BlockPos) bool {
	c := w.room.Blocks.Column(at.Chunk())
	if c == nil || !c.LightValid {
		return false
	}
	sky, g := c.LightAt(world.Sky, at.X, at.Y, at.Z), &w.room.gloom
	if int32(sky) > d.below(caveSky) || c.LightAt(world.Glow, at.X, at.Y, at.Z) > g.blocks {
		return false
	}
	darkness := w.room.darkness
	if w.room.storms {
		darkness = stormDark
	}
	return int32(w.room.litBy(at, darkness)) <= g.least+d.below(g.most-g.least+1)
}

// slimes reports whether a slime may appear: in swamps, and deep below some chunks.
func (w *worker) slimes(d *dice, at geom.BlockPos) bool {
	s, r := w.s, w.room
	if r.difficulty == peaceful {
		return false
	}
	set := &r.set.Slimes
	if y := float64(at.Y); y > set.Low && y < set.High && s.data.Tagged(biomes, "minecraft:allows_surface_slime_spawns", r.Biome(at)) && r.slimy(s, d, at) &&
		int32(r.brightness(at)) <= d.below(surfaceSlime+1) {
		return true
	}
	return float64(at.Y) < set.Deep && d.below(10) == 0 && s.Slimes(r.Level, at.Chunk())
}

// slimy draws whether the moon lets a slime appear in a swamp.
func (r *room) slimy(s *Entities, d *dice, at geom.BlockPos) bool {
	x := r.scene(at)
	return d.share() < s.says.slimes.Number(&x)
}

// stopped is a chunk where nothing of a category appears any more in a tick.
type stopped struct {
	clock uint64
	chunk geom.ChunkPos
	group uint8
}

// noteSpawn keeps a being until all chunks of the tick have been tried.
func (s *Entities) noteSpawn(_ *tick.Tick, l *tick.Level, in *tick.Intent) {
	r := s.rooms[l.Index]
	r.comers = append(r.comers, *in)
}

// settleSpawns lets those appear that the chunks of a tick have found, one attempt after the other in random order, as long as the
// chunk where it began has room.
func (s *Entities) settleSpawns(t *tick.Tick) {
	for _, r := range s.rooms {
		if r == nil || len(r.comers) == 0 {
			continue
		}
		slices.SortStableFunc(r.comers, func(a, b tick.Intent) int { return cmp.Compare(a.Vec.X, b.Vec.X) })
		left := int64(0)
		for i := range r.comers {
			in := &r.comers[i]
			if i == 0 || in.Vec.X != r.comers[i-1].Vec.X {
				left = s.vacancies(r, s.data.Entities[in.State].Category, geom.ChunkPos{X: int32(in.Vec.Y), Z: int32(in.Vec.Z)})
			}
			if left > 0 && s.commitSpawn(t, r.Level, in) {
				left--
			}
		}
		r.comers = r.comers[:0]
	}
}

// commitSpawn lets one being appear, if its place is still free, and reports whether it did.
func (s *Entities) commitSpawn(_ *tick.Tick, l *tick.Level, in *tick.Intent) bool {
	r, kind := s.rooms[l.Index], registry.ID(in.State)
	group := s.data.Entities[kind].Category
	if !s.roomy(r, kind, in.Pos) {
		return false
	}
	at, h, crowded := middle(in.Pos), s.habitat(r, in.Pos), false
	if h == nil || !s.affords(r, h, kind, at) {
		return false
	}
	r.ents.InBox(s.sizeOf(kind).At(at), func(o *entity.Entity) bool {
		crowded = pushes(o)
		return !crowded
	})
	if crowded || !s.isMob(kind) || r.stopped == (stopped{s.clock, in.Pos.Chunk(), group}) {
		return false
	}
	ok, stop := s.env.Listener.Planning(l, at, kind, Naturally, nil)
	if stop {
		r.stopped = stopped{s.clock, in.Pos.Chunk(), group}
	}
	if !ok {
		return false
	}
	e := s.newMob(kind, at)
	if s.finishOneOf(e, l, Naturally, in.Amount); !s.appear(e, l, Naturally) {
		return false
	}
	if cost, ok := h.costs[kind]; ok {
		r.census.charges = append(r.census.charges, charge{at, cost.charge})
	}
	return true
}
