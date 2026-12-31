package blocks

import (
	"cmp"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	narrowestPortal, widestPortal = 2, 21
	lowestPortal, highestPortal   = 3, 21
)

// portalFrame is an opening inside of a frame.
type portalFrame struct {
	corner        pos
	along         face // from the corner to the other side
	width, height int32
	filled        int // places that are a portal already
}

func (l *level) framed(p pos) bool { return l.b.is(l.get(p), l.b.known.obsidian) }

func (l *level) fillable(s state) bool {
	return l.b.table.Any(s, registry.Air) || l.kind(s).is(fire|portal)
}

// findFrame looks for the frame around a place, with the opening running along an axis.
func (l *level) findFrame(p pos, along face) (portalFrame, bool) {
	f := portalFrame{along: along}
	lowest := max(p.Y-highestPortal, l.Dim.MinY)
	for p.Y > lowest && l.fillable(l.get(block.Next(p, geom.Down))) {
		p.Y--
	}
	back := block.Opposite(along)
	// reach counts the open places from p on, as long as they stand on the frame.
	reach := func(way face) int32 {
		for i := int32(0); i <= widestPortal; i++ {
			at := block.Far(p, way, i)
			if !l.fillable(l.get(at)) {
				if l.framed(at) {
					return i
				}
				return 0
			}
			if !l.framed(block.Next(at, geom.Down)) {
				return 0
			}
		}
		return 0
	}
	left := reach(back)
	if left == 0 {
		return f, false
	}
	f.corner = block.Far(p, back, left-1)
	p = f.corner
	if f.width = reach(along); f.width < narrowestPortal || f.width > widestPortal {
		return f, false
	}
	for ; f.height < highestPortal; f.height++ {
		row := block.Add(f.corner, 0, f.height, 0)
		if !l.framed(block.Next(row, back)) || !l.framed(block.Far(row, along, f.width)) || !l.openRow(row, &f) {
			break
		}
	}
	if f.height < lowestPortal {
		return f, false
	}
	for i := range f.width {
		if !l.framed(block.Far(block.Add(f.corner, 0, f.height, 0), along, i)) {
			return f, false
		}
	}
	return f, true
}

func (l *level) openRow(row pos, f *portalFrame) bool {
	portals := 0
	for i := range f.width {
		s := l.get(block.Far(row, f.along, i))
		if !l.fillable(s) {
			return false
		}
		if l.kind(s).is(portal) {
			portals++
		}
	}
	f.filled += portals
	return true
}

func (l *level) hasPortals() bool {
	return l.Dim.Key == "minecraft:overworld" || l.Dim.Key == "minecraft:the_nether"
}

// portalFits reports whether fire at a place would light an empty frame.
func (l *level) portalFits(p pos, first face) bool {
	if !l.hasPortals() {
		return false
	}
	_, ok := l.emptyFrame(p, first)
	return ok
}

func (l *level) emptyFrame(p pos, first face) (portalFrame, bool) {
	axis := first
	if first == geom.North || first == geom.South {
		axis = geom.South
	} else {
		axis = geom.East
	}
	for _, along := range [2]face{axis, geom.East + geom.South - axis} {
		if f, ok := l.findFrame(p, along); ok && f.filled == 0 {
			return f, true
		}
	}
	return portalFrame{}, false
}

// lightPortal fills the frame around a place.
func (l *level) lightPortal(p pos) bool {
	if !l.hasPortals() || l.b.known.portal == block.Air {
		return false
	}
	f, ok := l.emptyFrame(p, geom.East)
	if !ok {
		return false
	}
	s := l.b.table.With(l.b.known.portal, block.Axis, block.AxisOf(f.along))
	changes := make([]Change, 0, f.width*f.height)
	for y := range f.height {
		for i := range f.width {
			changes = append(changes, Change{Pos: block.Far(block.Add(f.corner, 0, y, 0), f.along, i), State: s})
		}
	}
	return l.openPortal(changes, false)
}

func (l *level) openPortal(changes []Change, paired bool) bool {
	if !l.b.env.Listener.Opening(l.Level, nil, paired, &changes) {
		return false
	}
	for _, c := range changes {
		flags := notify
		if l.kind(c.State).is(portal) {
			flags = rigid
		}
		l.set(c.Pos, c.State, flags)
	}
	return true
}

// shapePortal breaks a portal whose frame is not whole any more.
func shapePortal(l *level, p pos, s state, side face, beside state) state {
	axis := l.b.table.Get(s, block.Axis)
	if block.Horizontal(side) && block.AxisOf(side) != axis || l.kind(beside) == l.kind(s) {
		return s
	}
	along := geom.East
	if axis == block.AxisZ {
		along = geom.South
	}
	if f, ok := l.findFrame(p, along); ok && int32(f.filled) == f.width*f.height {
		return s
	}
	return block.Air
}

const spectatorsTravel = 777 // first protocol in which a click on a portal takes spectators along, which is that of 26.3

const portalLeaks = 2000 // one random tick in so many lets somebody out, for each step of the difficulty

// randomPortal lets a zombified piglin out at the foot of a portal.
func randomPortal(l *level, p pos, s state) {
	if l.settings.TightPortals || l.b.rand.IntN(portalLeaks) >= int(l.b.env.Rules.Difficulty(l.Level)) || !l.grants(l.b.says.portals, p) || !l.flag("minecraft:spawn_mobs") || !l.flag("minecraft:spawn_monsters") {
		return
	}
	for l.kind(l.get(p)) == l.kind(s) {
		p = block.Next(p, geom.Down)
	}
	const who = "minecraft:zombified_piglin"
	kind, floor := l.b.entityNamed(who), l.b.data.States[l.get(p)].SpawnRule
	if _, may := slices.BinarySearch(l.b.data.Spawns[floor], kind); may {
		l.b.env.Beings.Hatch(l.Level, who, geom.Vec3{X: float64(p.X) + 0.5, Y: float64(p.Y) + 1, Z: float64(p.Z) + 0.5}, ByPortal)
	}
}

// ByPortal is why somebody appears in a portal, in the words of the plugin API.
const ByPortal = "NETHER_PORTAL"

func insidePortal(l *level, p pos, s state, e being) {
	if e.Vehicle == 0 && l.b.env.Listener.Entering(e, l.place(p, s)) && e.Removed == entity.Alive {
		l.b.env.Beings.InPortal(e, l.place(p, s))
	}
}

// endPortalTop is the height of its upper face.
const endPortalTop = 0.75

func insideEndPortal(l *level, p pos, s state, e being) {
	if e.Body.Box().Min.Y < float64(p.Y)+endPortalTop {
		insidePortal(l, p, s, e)
	}
}

const (
	gatewayRests = 40   // ticks
	gatewayShows = 2400 // ticks between two beams
	gatewayYoung = 200  // ticks in which clients show the beam of a new one
)

// gateway knows for how long an end gateway has been there. Clients show a beam while it is new.
type gateway struct {
	saved *nbt.Compound
	age   int64
}

func newGateway(l *level, p pos, _ state) entityData {
	delete(l.resting, p) // it belongs to the one before
	return &gateway{saved: nbt.NewCompound()}
}

func readGateway(_ *Blocks, saved *nbt.Compound) entityData {
	age, _ := saved.Int64("Age")
	return &gateway{saved, age}
}

func (d *gateway) Save(into *nbt.Compound) { into.Put("Age", d.age) }

func (d *gateway) ClientData() *nbt.Compound {
	all := d.saved.Clone()
	d.Save(all)
	return visible(all)
}

func runGateway(l *level, p pos, s state, e *world.BlockEntity) {
	d, ok := e.Data.(*gateway)
	if !ok {
		return
	}
	switch d.age++; {
	case d.age%gatewayShows == 0:
		l.restGateway(p, s, gatewayRests)
	case d.age == gatewayYoung: // or it would be a new one again when the chunk comes back
		l.touched(p)
	}
}

// insideGateway leads the first one away that touches a gateway. For the next ones it has to rest, also when it leads nowhere.
func insideGateway(l *level, p pos, s state, e being) {
	insidePortal(l, p, s, e)
	if e.Vehicle == 0 && !l.gatewayRests(p) {
		l.restGateway(p, s, gatewayRests-1)
	}
}

// restGateway closes a gateway for some ticks after this one. Clients show a beam then.
func (l *level) restGateway(p pos, s state, ticks int64) {
	if l.resting == nil {
		l.resting = map[pos]int64{}
	}
	l.resting[p] = l.world.Time + ticks
	l.announce(p, s, 1, 0)
	l.touched(p)
}

func (l *level) gatewayRests(p pos) bool {
	until, ok := l.resting[p]
	return ok && l.world.Time <= until
}

// GatewayRests reports whether a gateway leads nobody away now.
func (b *Blocks) GatewayRests(l *tick.Level, at geom.BlockPos) bool { return b.of(l).gatewayRests(at) }

// FindPortal returns the lowest block of the closest nether portal within a distance in the loaded chunks.
func (b *Blocks) FindPortal(l *tick.Level, near geom.BlockPos, distance int32) (geom.BlockPos, bool) {
	lvl := b.of(l)
	var best pos
	closest := int64(-1)
	// away is how far the nearest place of a chunk is along one axis.
	away := func(chunk, at int32) int64 { return max(int64(chunk)<<4-int64(at), int64(at)-int64(chunk)<<4-15, 0) }
	for c := range lvl.world.All() {
		if c.Status != world.Full || max(away(c.Pos.X, near.X), away(c.Pos.Z, near.Z)) > int64(distance) {
			continue
		}
		for i := 1; i <= int(l.Dim.Sections); i++ {
			if !lvl.mayHold(c, i, b.known.portal) {
				continue
			}
			lvl.eachIn(c, i, b.known.portal, func(p pos) {
				dx, dy, dz := int64(p.X)-int64(near.X), int64(p.Y)-int64(near.Y), int64(p.Z)-int64(near.Z)
				if max(dx, -dx, dz, -dz) > int64(distance) {
					return
				}
				d := dx*dx + dy*dy + dz*dz
				if closest < 0 || cmp.Or(cmp.Compare(d, closest), cmp.Compare(p.Y, best.Y), cmp.Compare(p.X, best.X), cmp.Compare(p.Z, best.Z)) < 0 {
					closest, best = d, p
				}
			})
		}
	}
	if closest < 0 {
		return best, false
	}
	for lvl.kind(lvl.get(block.Next(best, geom.Down))).is(portal) {
		best = block.Next(best, geom.Down)
	}
	return best, true
}

// PortalsIn calls f for every block of a nether portal in a chunk, which does not have to be part of the level. Any goroutine that
// owns the chunk may call it.
func (b *Blocks) PortalsIn(l *tick.Level, c *world.Column, f func(geom.BlockPos)) {
	lvl := b.of(l)
	for i := 1; i <= int(l.Dim.Sections); i++ {
		if lvl.mayHold(c, i, b.known.portal) {
			lvl.eachIn(c, i, b.known.portal, f)
		}
	}
}

// PortalAt describes the nether portal that a block belongs to: its lowest corner, whether it runs along the x axis, and its width.
func (b *Blocks) PortalAt(l *tick.Level, at geom.BlockPos) (corner geom.BlockPos, alongX bool, width int32, ok bool) {
	lvl := b.of(l)
	s := lvl.get(at)
	if !lvl.kind(s).is(portal) || !b.table.Has(s, block.Axis) {
		return at, false, 0, false
	}
	way := geom.East
	if alongX = b.table.Get(s, block.Axis) != block.AxisZ; !alongX {
		way = geom.South
	}
	same := func(p pos) bool { return lvl.kind(lvl.get(p)).is(portal) }
	for n := 0; n < highestPortal && same(block.Next(at, geom.Down)); n++ {
		at = block.Next(at, geom.Down)
	}
	for n := 0; n < widestPortal && same(block.Next(at, block.Opposite(way))); n++ {
		at = block.Next(at, block.Opposite(way))
	}
	for width = 1; width < widestPortal && same(block.Far(at, way, width)); {
		width++
	}
	return at, alongX, width, true
}

// mayHold looks into the palette of a section, which is much shorter than the section.
func (l *level) mayHold(c *world.Column, section int, of state) bool {
	id := l.b.table.Block(of)
	packed := c.Blocks(section)
	if packed.Bits == 0 {
		return l.b.table.Block(state(packed.Single)) == id
	}
	return packed.Palette == nil || slices.ContainsFunc(packed.Palette, func(s uint16) bool { return l.b.table.Block(state(s)) == id })
}

func (l *level) eachIn(c *world.Column, section int, of state, f func(pos)) {
	id := l.b.table.Block(of)
	for cell := range world.Volume {
		if l.b.table.Block(c.StateAt(section, cell)) == id {
			f(pos{X: c.Pos.X<<4 | int32(cell&15), Y: l.Dim.MinY + int32(section-1)<<4 + int32(cell>>8), Z: c.Pos.Z<<4 | int32(cell>>4&15)})
		}
	}
}

const (
	platformRoom = 4 // blocks that a portal without ground stays below the highest place
)

// MakePortal builds a nether portal near a place: on free ground, or on a platform of its own when there is none. It
// returns the lowest block of the portal.
func (b *Blocks) MakePortal(l *tick.Level, near geom.BlockPos, axis int) (geom.BlockPos, bool) {
	lvl := b.of(l)
	if b.known.portal == block.Air || b.known.obsidian == block.Air {
		return near, false
	}
	along := geom.East
	if axis == block.AxisZ {
		along = geom.South
	}
	height := l.Dim.Height()
	if l.Dim.Logical > 0 {
		height = min(height, l.Dim.Logical)
	}
	low, high := l.Dim.MinY+1, l.Dim.MinY+height-6
	near.Y = min(max(near.Y, low), high)
	var changes []Change
	put := func(p pos, s state) { changes = append(changes, Change{Pos: p, State: s}) }
	site, found := lvl.portalSite(near, along, low, high)
	if !found {
		site = near
		site.Y = min(max(near.Y, 70), high-platformRoom)
		if !lvl.loaded(site) {
			return near, false
		}
		// A platform with room to step out.
		for i := int32(0); i < 2; i++ {
			for out := int32(-1); out <= 1; out++ {
				at := block.Far(block.Far(site, along, i), block.Right(along), out)
				put(block.Next(at, geom.Down), b.known.obsidian)
				for y := range int32(3) {
					put(block.Add(at, 0, y, 0), block.Air)
				}
			}
		}
	}
	for i := int32(-1); i <= 2; i++ {
		for y := int32(-1); y <= 3; y++ {
			if i == -1 || i == 2 || y == -1 || y == 3 {
				put(block.Add(block.Far(site, along, i), 0, y, 0), b.known.obsidian)
			}
		}
	}
	s := b.table.With(b.known.portal, block.Axis, axis)
	for i := range int32(2) {
		for y := range int32(3) {
			put(block.Add(block.Far(site, along, i), 0, y, 0), s)
		}
	}
	return site, lvl.openPortal(changes, true)
}

// portalSite looks for the closest ground with room for a portal, and rather one where a player can also step out.
func (l *level) portalSite(near pos, along face, low, high int32) (site pos, found bool) {
	best := [2]int64{-1, -1}
	var sites [2]pos
	for x := -l.settings.PortalReach; x <= l.settings.PortalReach; x++ {
		for z := -l.settings.PortalReach; z <= l.settings.PortalReach; z++ {
			c := l.world.Column(block.Add(near, x, 0, z).Chunk())
			if c == nil {
				continue
			}
			for y := min(high, c.Height(world.MotionBlocking, near.X+x, near.Z+z)); y >= low; y-- {
				p := pos{X: near.X + x, Y: y, Z: near.Z + z}
				if !l.air(p) || l.air(block.Next(p, geom.Down)) {
					continue
				}
				dx, dy, dz := int64(x), int64(y-near.Y), int64(z)
				d := dx*dx + dy*dy + dz*dz
				if (best[0] < 0 || d < best[0]) && l.portalRoom(p, along, 1) {
					best[0], sites[0] = d, p
				}
				if best[0] < 0 && (best[1] < 0 || d < best[1]) && l.portalRoom(p, along, 0) {
					best[1], sites[1] = d, p
				}
			}
		}
	}
	if best[0] >= 0 {
		return sites[0], true
	}
	return sites[1], best[1] >= 0
}

// portalRoom checks the place of the frame, and side rows of blocks before and behind it.
func (l *level) portalRoom(p pos, along face, side int32) bool {
	for out := -side; out <= side; out++ {
		for i := int32(-1); i <= 2; i++ {
			for y := int32(-1); y <= 3; y++ {
				s := l.get(block.Add(block.Far(block.Far(p, along, i), block.Right(along), out), 0, y, 0))
				if y < 0 != l.b.table.Any(s, registry.Solid) || y >= 0 && !l.b.table.Any(s, registry.Air|registry.Replaceable) {
					return false
				}
			}
		}
	}
	return true
}

// EndPlatform clears the place where everybody arrives in the End and puts obsidian below it.
func (b *Blocks) EndPlatform(l *tick.Level) geom.BlockPos {
	lvl := b.of(l)
	middle := pos{X: 100, Y: 49, Z: 0}
	for x := int32(-2); x <= 2; x++ {
		for z := int32(-2); z <= 2; z++ {
			lvl.set(block.Add(middle, x, -1, z), b.known.obsidian, notify)
			for y := range int32(3) {
				if at := block.Add(middle, x, y, z); !lvl.air(at) {
					lvl.destroy(at, true)
				}
			}
		}
	}
	return middle
}
