package entities

import (
	"cmp"
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	spawnReach   = 8       // chunks around a player in which beings appear
	limitChunks  = 17 * 17 // for which the limits are meant
	spawnTurns   = 4       // each region has its turn once in so many ticks, and makes up for the others then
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
	from, to int       // in zone.feet
	reach    int32     // chunks around them in which beings appear, 0 for none
	more     int32     // chunks beyond those of the census that count for them
}

// reaches reports whether the middle of a chunk is, however high, within so many chunks of blocks of the players.
func (f *flock) reaches(p geom.ChunkPos, chunks int32) bool {
	const half = 8
	x, z, most := float64(p.X<<4+half), float64(p.Z<<4+half), float64(chunks<<4)
	x -= min(max(x, f.box.Min.X), f.box.Max.X)
	z -= min(max(z, f.box.Min.Z), f.box.Max.Z)
	return x*x+z*z < most*most
}

// foot is where a player is.
type foot struct {
	home  geom.ChunkPos
	at    geom.Vec3
	reach int32
}

// ring is the chunks around a home.
type ring struct {
	home  geom.ChunkPos
	reach int32
}

// zone is the part of a level in which beings appear by themselves.
type zone struct {
	feet    []foot // of all players but spectators, by home
	flocks  []flock
	homes   []ring                   // of players, each one once
	chunks  map[geom.ChunkPos]int32  // number of homes that are close
	regions map[tick.RegionKey]int32 // number of its chunks in the zone
	list    []tick.RegionKey
	next    []ring // buffer

	living int32             // chunks up to spawnReach away from players in which something can live, as of the last survey
	reach  int32             // chunks around a player in which beings appear
	own    map[*Player]int32 // the same for those to whom a plugin gives another reach
}

func (z *zone) gather(players []*Player) {
	z.feet, z.flocks = z.feet[:0], z.flocks[:0]
	for _, p := range players {
		if p.Mode != Spectator && !p.Unnoticed {
			reach, ok := z.own[p]
			if !ok {
				reach = z.reach
			}
			z.feet = append(z.feet, foot{entity.ChunkAt(p.Body.Pos), p.Body.Pos, reach})
		}
	}
	slices.SortFunc(z.feet, func(a, b foot) int { return byPlace(a.home, b.home) })
	for i, f := range z.feet {
		if i == 0 || f.home != z.feet[i-1].home {
			z.flocks = append(z.flocks, flock{home: f.home, box: geom.AABB{Min: f.at, Max: f.at}, from: i, reach: f.reach})
		}
		k := &z.flocks[len(z.flocks)-1]
		k.box, k.to = geom.AABB{
			Min: geom.Vec3{X: min(k.box.Min.X, f.at.X), Y: min(k.box.Min.Y, f.at.Y), Z: min(k.box.Min.Z, f.at.Z)},
			Max: geom.Vec3{X: max(k.box.Max.X, f.at.X), Y: max(k.box.Max.Y, f.at.Y), Z: max(k.box.Max.Z, f.at.Z)},
		}, i+1
		k.reach = max(k.reach, f.reach)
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
			far = min(far, between(p.at, at))
		}
		if far <= enough {
			return far
		}
	}
	return far
}

// move follows the players.
func (z *zone) move(r *room) {
	z.reach = r.set.SpawnReach
	z.gather(r.players)
	z.next = z.next[:0]
	for _, f := range z.flocks {
		z.next = append(z.next, ring{f.home, max(f.reach, z.reach)})
	}
	if slices.Equal(z.next, z.homes) {
		return
	}
	if z.chunks == nil {
		z.chunks, z.regions = map[geom.ChunkPos]int32{}, map[tick.RegionKey]int32{}
	}
	for _, x := range z.next {
		if _, ok := slices.BinarySearchFunc(z.homes, x, byRing); !ok {
			z.cover(r, x, 1)
		}
	}
	for _, x := range z.homes {
		if _, ok := slices.BinarySearchFunc(z.next, x, byRing); !ok {
			z.cover(r, x, -1)
		}
	}
	z.homes = append(z.homes[:0], z.next...)
	z.list = z.list[:0]
	for k := range z.regions {
		z.list = append(z.list, k)
	}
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
	for _, k := range r.zone.list {
		if (uint64(uint32(k.X*31+k.Z))+now)%dwellsEvery != 0 {
			continue
		}
		for i := range int32(16) {
			p := geom.ChunkPos{X: k.X<<tick.RegionShift + i&3, Z: k.Z<<tick.RegionShift + i>>2}
			if r.zone.chunks[p] == 0 {
				continue
			}
			if c := r.Blocks.Column(p); c != nil {
				before := c.Inhabited / worthSaving
				c.Inhabited += dwellsEvery
				c.Dirty = c.Dirty || c.Inhabited/worthSaving != before
			}
		}
	}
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

func byRing(a, b ring) int { return cmp.Or(byPlace(a.home, b.home), cmp.Compare(a.reach, b.reach)) }

func (z *zone) cover(r *room, c ring, by int32) {
	for x := c.home.X - c.reach; x <= c.home.X+c.reach; x++ {
		for y := c.home.Z - c.reach; y <= c.home.Z+c.reach; y++ {
			p, k := geom.ChunkPos{X: x, Z: y}, tick.RegionKey{Dim: r.Index, X: x >> tick.RegionShift, Z: y >> tick.RegionShift}
			n := z.chunks[p] + by
			switch {
			case n == 0:
				delete(z.chunks, p)
				if z.regions[k]--; z.regions[k] == 0 {
					delete(z.regions, k)
				}
			case n == 1 && by > 0:
				z.chunks[p] = n
				z.regions[k]++
			default:
				z.chunks[p] = n
			}
		}
	}
}

// census counts the beings that share the limits of their category.
type census struct {
	total   []int32   // by category
	homes   []flock   // the players when it was taken, by row
	at      [][]int32 // by home and category
	charges []charge
	here    []tally // the beings of the chunk that is being counted
	reach   int32   // chunks around a home that count for it
	more    int32   // chunks beyond that which count for some of them
	open    uint64  // categories with room for more, one bit each
	before  []int32 // total as it was counted
	turn    uint64  // of the regions, from 0 to spawnTurns-1
	luck    float64 // rounds the share of a turn, so that no region has an advantage
}

// charge is a being that keeps others at a distance.
type charge struct {
	at     geom.Vec3
	amount float64
}

func (s *Entities) count(r *room) {
	c := &r.census
	c.reach, c.more = r.set.SpawnReach, 0
	c.total = append(c.total[:0], make([]int32, len(s.data.Categories))...)
	c.homes = append(c.homes[:0], r.zone.flocks...)
	c.at = slices.Grow(c.at[:0], len(c.homes))[:len(c.homes)]
	for i := range c.at {
		c.homes[i].more = max(c.homes[i].reach-c.reach, 0)
		c.more = max(c.more, c.homes[i].more)
		c.at[i] = append(c.at[i][:0], make([]int32, len(s.data.Categories))...)
	}
	c.charges = c.charges[:0]
	d := dice(s.env.Seed ^ s.clock*0x9E3779B97F4A7C15)
	c.luck = d.share()
	defer func() { c.before = append(c.before[:0], c.total...) }()
	for p := range r.ents.Chunks() {
		c.here = c.here[:0]
		for _, e := range r.ents.InChunk(p) {
			m, ok := e.Logic.(*Mob)
			if !ok || m.exempt(e) || !m.wild && !r.set.CountAll {
				continue
			}
			group := s.data.Entities[e.Type].Category
			c.total[group]++
			c.meet(group)
			if h := s.habitat(r, blockAt(e.Body.Pos)); h != nil && len(h.costs) > 0 {
				if cost, ok := h.costs[e.Type]; ok {
					c.charges = append(c.charges, charge{e.Body.Pos, cost.charge})
				}
			}
		}
		c.addAll(p)
	}
}

// add counts one more being of a category for everybody who lives around a chunk.
func (c *census) add(p geom.ChunkPos, group uint8) {
	for i, end := c.rows(p); i < end; i++ {
		if f := &c.homes[i]; f.reaches(p, c.reach+f.more) {
			c.at[i][group]++
		}
	}
}

// tally is how many beings of a category a chunk has.
type tally struct {
	group uint8
	n     int32
}

// meet counts one more being of a category in the chunk at hand.
func (c *census) meet(group uint8) {
	for i := range c.here {
		if c.here[i].group == group {
			c.here[i].n++
			return
		}
	}
	c.here = append(c.here, tally{group, 1})
}

// addAll counts the beings of a chunk for everybody who lives around it. It looks for them once for the chunk and not for each
// being, of which a farm has hundreds.
func (c *census) addAll(p geom.ChunkPos) {
	if len(c.here) == 0 {
		return
	}
	for i, end := c.rows(p); i < end; i++ {
		if f := &c.homes[i]; f.reaches(p, c.reach+f.more) {
			for _, t := range c.here {
				c.at[i][t.group] += t.n
			}
		}
	}
}

// follow takes over how far around the homes beings may appear in this tick. False means that more chunks matter than were counted.
func (c *census) follow(flocks []flock) bool {
	for i := range c.homes {
		h := &c.homes[i]
		k, ok := slices.BinarySearchFunc(flocks, h.home, func(f flock, p geom.ChunkPos) int { return byPlace(f.home, p) })
		if !ok {
			continue
		}
		if h.reach = flocks[k].reach; h.reach > c.reach+h.more {
			return false
		}
	}
	return true
}

// rows returns the range of the homes in the rows around a chunk.
func (c *census) rows(p geom.ChunkPos) (first, end int) {
	before := func(f flock, z int32) int { return int(f.home.Z) - int(z) }
	first, _ = slices.BinarySearchFunc(c.homes, p.Z-c.reach-c.more, before)
	n, _ := slices.BinarySearchFunc(c.homes[first:], p.Z+c.reach+c.more+1, before)
	return first, first + n
}

func abs(v int32) int32 { return max(v, -v) }

func (s *Entities) habitat(r *room, p geom.BlockPos) *habitat {
	list := s.habitats
	if r.habitats != nil {
		list = r.habitats
	}
	if id := r.Biome(p); id >= 0 && int(id) < len(list) {
		return &list[id]
	}
	return nil
}

// survey counts the chunks around players in which something can live. A short simulation distance leaves room for fewer beings.
func (s *Entities) survey(r *room) {
	z := &r.zone
	near := z.chunks
	if z.reach != spawnReach {
		near = map[geom.ChunkPos]int32{}
		for _, f := range z.flocks {
			for x := f.home.X - spawnReach; x <= f.home.X+spawnReach; x++ {
				for y := f.home.Z - spawnReach; y <= f.home.Z+spawnReach; y++ {
					near[geom.ChunkPos{X: x, Z: y}] = 1
				}
			}
		}
	}
	z.living = 0
	for p := range near {
		if s.active(r, p) || s.outermost(r, p) {
			z.living++
		}
	}
}

// outermost reports whether a chunk stands still only because it is at the edge of the land that is loaded.
func (s *Entities) outermost(r *room, p geom.ChunkPos) bool {
	if c := r.Blocks.Column(p); c == nil || c.Status != world.Full {
		return false
	}
	var around [9]geom.ChunkPos
	for i := range around {
		around[i] = geom.ChunkPos{X: p.X + int32(i%3) - 1, Z: p.Z + int32(i/3) - 1}
	}
	return slices.ContainsFunc(around[:], func(p geom.ChunkPos) bool { return r.Blocks.Column(p) == nil }) &&
		slices.ContainsFunc(around[:], func(p geom.ChunkPos) bool { return s.active(r, p) })
}

// limit is how many members of a category all players together may have.
func (r *room) limit(group int) int64 {
	return int64(r.groups[group].Cap) * int64(r.zone.living) / limitChunks
}

// full reports whether a category has as many members as all players together may have by now. Regions have their turns one after the
// other, and those of the first one leave their share of the room to the others.
func (r *room) full(group int) bool {
	c, limit := &r.census, r.limit(group)
	before := int64(c.before[group])
	if room := limit - before; room > 0 {
		limit = before + int64(float64(room)*float64(c.turn+1)/spawnTurns+c.luck)
	}
	return int64(c.total[group]) >= limit
}

// allows reports whether a category may grow around a chunk. One that no player reaches does not stop a group that comes there from another one.
func (s *Entities) allows(r *room, group uint8, p geom.ChunkPos) bool {
	limit := r.groups[group].Cap
	if r.full(int(group)) {
		return false
	}
	if r.set.Shared {
		return true
	}
	c, reached := &r.census, false
	for i, end := c.rows(p); i < end; i++ {
		switch f := &c.homes[i]; {
		case !f.reaches(p, c.reach+f.more):
		case c.at[i][group] >= limit:
			reached = true
		case f.reaches(p, f.reach):
			return true
		}
	}
	return !reached
}

// Share is how much of a limit a category of beings has used up.
type Share struct {
	Name        string
	Have, Limit int64
}

// Shares counts the beings of a level, for all players together, and says in how many chunks they may appear by themselves.
func (s *Entities) Shares(l *tick.Level) (list []Share, chunks int) {
	r := s.rooms[l.Index]
	s.survey(r)
	s.count(r)
	for i := range r.groups {
		if c := &r.groups[i]; c.Cap >= 0 {
			list = append(list, Share{c.Name, int64(r.census.total[i]), r.limit(i)})
		}
	}
	return list, len(r.zone.chunks)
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
		r.zone.move(r)
		r.dwell(t.Number)
		if r.census.open = 0; len(r.zone.homes) == 0 || r.set.NoArrivals || !s.rule(r.Level, "minecraft:spawn_mobs") {
			r.census.total = nil // many may be gone when it goes on
			continue
		}
		s.lookForStart(r)
		if t.Number%surveyEvery == 0 || r.zone.living == 0 {
			s.survey(r)
		}
		if t.Number%spawnTurns == 0 || r.census.total == nil || !r.census.follow(r.zone.flocks) {
			s.count(r)
		}
		r.census.turn = t.Number % spawnTurns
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
		for _, k := range r.zone.list {
			if turnOf(k) == t.Number%spawnTurns {
				dst = append(dst, k)
			}
		}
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

func turnOf(k tick.RegionKey) uint64 { return uint64(uint32(k.X*7+k.Z*3)) % spawnTurns }

func (x spawning) Compute(t *tick.Tick, n int, k tick.RegionKey, chunks []geom.ChunkPos, dst []tick.Intent) []tick.Intent {
	s := x.s
	w, r := &s.workers[n], s.rooms[k.Dim]
	w.enter(s, r)
	const half = 8 << tick.RegionShift
	middle := geom.Vec3{X: float64(k.X)*2*half + half, Z: float64(k.Z)*2*half + half}
	if w.around = inReach(w.around[:0], r.zone.flocks, middle, half+s.spawnSight()); len(w.around) == 0 {
		return dst
	}
	for _, p := range chunks {
		if !slices.ContainsFunc(w.around, func(f flock) bool { return f.reaches(p, f.reach) }) || !s.active(r, p) {
			continue
		}
		d := dice(s.env.Seed ^ t.Number*0x9E3779B97F4A7C15 ^ uint64(uint32(p.X))<<32 ^ uint64(uint32(p.Z)) ^ uint64(k.Dim)<<60)
		d = dice(d.next()) // otherwise the numbers of one tick are those of the last one, moved by a place
		for group := range s.data.Categories {
			if r.census.open>>group&1 == 0 || !s.allows(r, uint8(group), p) {
				continue
			}
			for range r.attempts(group, t.Number) {
				dst = w.attempt(&d, p, uint8(group), dst)
			}
		}
	}
	return dst
}

// spawnSight is how far from a chunk players matter for what appears there. A group may stray from the chunk where it begins.
func (s *Entities) spawnSight() float64 {
	return eyesight + spawnSide*float64(max(s.largest, mostInGroup))
}

// attempt tries to let a few beings of a category appear around a random place of a chunk.
func (w *worker) attempt(d *dice, p geom.ChunkPos, group uint8, dst []tick.Intent) []tick.Intent {
	r, s := w.room, w.s
	c := r.Blocks.Column(p)
	x, z := p.X<<4+d.below(16), p.Z<<4+d.below(16)
	y := r.Dim.MinY + d.below(c.Height(world.WorldSurface, x, z)-r.Dim.MinY+1)
	if state, _ := r.Blocks.Get(geom.BlockPos{X: x, Y: y, Z: z}); y <= r.Dim.MinY || s.data.States[state].Flags&registry.Conducts != 0 {
		return dst
	}
	const half = 8
	w.close = inReach(w.close[:0], w.around, geom.Vec3{X: float64(p.X<<4 + half), Z: float64(p.Z<<4 + half)}, half+s.spawnSight())
	made, order := 0, d.share()
	for range spawnGroups {
		var pick *spawn
		at := geom.BlockPos{X: x, Y: y, Z: z}
		size, lot := 1+d.below(mostInGroup), d.share()
		for i := int32(0); i < size; i++ {
			at.X += d.below(spawnSide) - d.below(spawnSide)
			at.Z += d.below(spawnSide) - d.below(spawnSide)
			spot := middle(at)
			far := r.zone.distance(w.close, spot, leastFar*leastFar)
			if far <= leastFar*leastFar || far > eyesight*eyesight || r.begins && between(r.start, spot) < leastFar*leastFar || at.Chunk() != p && !s.active(r, at.Chunk()) {
				continue
			}
			h := s.habitat(r, at)
			if h == nil {
				continue
			}
			lives := s.haunted(r, h, group, at)
			if pick == nil {
				if pick = lives.pick(d, group); pick == nil {
					break
				}
				size = pick.least + d.below(pick.most-pick.least+1)
			}
			if pick.kind == registry.None || !lives.has(group, pick.kind) || !w.suits(d, pick.kind, at, far) || !s.affords(r, h, pick.kind, spot) {
				continue
			}
			dst = append(dst, tick.Intent{Kind: tick.SpawnEntity, Pos: at, State: registry.State(pick.kind), Amount: lot, Vec: geom.Vec3{X: order}})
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
	if !r.ends.Holds(at) || !info.SpawnsFar && far > sq(about.Vanish) || !s.roomy(r, kind, at) || r.difficulty == peaceful && !about.Friendly && (k == nil || !k.gentle) {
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
		if info.Flags&(registry.FullCollision|registry.SignalSource) != 0 || s.data.Fluids[info.Fluid].Amount > 0 || s.data.Tagged(blocks, "minecraft:prevent_mob_spawning_inside", info.Block) {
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

// settleSpawns lets those appear that the chunks of a tick have found, one attempt after the other in random order. An attempt
// that begins below the limit is carried through.
func (s *Entities) settleSpawns(t *tick.Tick) {
	for _, r := range s.rooms {
		if r == nil || len(r.comers) == 0 {
			continue
		}
		slices.SortStableFunc(r.comers, func(a, b tick.Intent) int { return cmp.Compare(a.Vec.X, b.Vec.X) })
		open := false
		for i := range r.comers {
			in := &r.comers[i]
			if i == 0 || in.Vec.X != r.comers[i-1].Vec.X {
				open = s.allows(r, s.data.Entities[in.State].Category, in.Pos.Chunk())
			}
			if open {
				s.commitSpawn(t, r.Level, in)
			}
		}
		r.comers = r.comers[:0]
	}
}

// commitSpawn lets one being appear, if its place is still free.
func (s *Entities) commitSpawn(_ *tick.Tick, l *tick.Level, in *tick.Intent) {
	r, kind := s.rooms[l.Index], registry.ID(in.State)
	group := s.data.Entities[kind].Category
	if !s.roomy(r, kind, in.Pos) {
		return
	}
	at, h, crowded := middle(in.Pos), s.habitat(r, in.Pos), false
	if h == nil || !s.affords(r, h, kind, at) {
		return
	}
	r.ents.InBox(s.sizeOf(kind).At(at), func(o *entity.Entity) bool {
		crowded = pushes(o)
		return !crowded
	})
	if crowded || !s.isMob(kind) || r.stopped == (stopped{s.clock, in.Pos.Chunk(), group}) {
		return
	}
	ok, stop := s.env.Listener.Planning(l, at, kind, Naturally, nil)
	if stop {
		r.stopped = stopped{s.clock, in.Pos.Chunk(), group}
	}
	if !ok {
		return
	}
	e := s.newMob(kind, at)
	if s.finishOneOf(e, l, Naturally, in.Amount); !s.appear(e, l, Naturally) {
		return
	}
	r.census.total[group]++
	r.census.add(in.Pos.Chunk(), group)
	if cost, ok := h.costs[kind]; ok {
		r.census.charges = append(r.census.charges, charge{at, cost.charge})
	}
}
