package blocks

import (
	"math"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	bloomsFor     = 8 // ticks
	mostCharges   = 32
	mostCharge    = 1000
	growthCost    = 10 // of a sensor or shrieker
	growthRoom    = 4  // blocks around it without more than one other
	shriekerOdds  = 11
	chargeFades   = 10 // one of so many ticks
	calmRadius    = 4  // blocks around a catalyst in which a charge does not fade
	chargeLingers = 5  // ticks in a place without sculk
)

// charge is experience that wanders and turns the ground into sculk.
type charge struct {
	at     pos
	points int32
	wait   int32
	fades  int32 // ticks until it is gone when it finds no sculk
}

// catalyst is the data of a sculk catalyst.
type catalyst struct {
	at      pos
	entity  *world.BlockEntity
	charges []charge
	listed  bool
}

func newCatalyst(_ *level, p pos, _ state) entityData { return &catalyst{at: p} }

func readCatalyst(_ *Blocks, c *nbt.Compound) entityData {
	d := &catalyst{}
	list, _ := c.List("cursors")
	if list == nil {
		return d
	}
	for _, x := range list.Items {
		saved, _ := x.(*nbt.Compound)
		v, _ := saved.Get("pos")
		at, _ := v.([]int32)
		points, _ := saved.Int32("charge")
		if len(at) != 3 || points <= 0 || len(d.charges) == mostCharges {
			continue
		}
		wait, _ := saved.Int32("update_delay")
		fades, _ := saved.Int32("decay_delay")
		d.charges = append(d.charges, charge{at: pos{X: at[0], Y: at[1], Z: at[2]}, points: min(points, mostCharge), wait: wait, fades: fades})
	}
	return d
}

func (d *catalyst) Save(into *nbt.Compound) {
	list := nbt.NewList(nbt.CompoundKind)
	for _, c := range d.charges {
		list.Append(nbt.NewCompound().Put("pos", []int32{c.at.X, c.at.Y, c.at.Z}).Put("charge", c.points).Put("decay_delay", c.fades).Put("update_delay", c.wait))
	}
	into.Put("cursors", list)
}

func tickCatalyst(l *level, p pos, s state) {
	if l.b.table.Is(s, block.Bloom) {
		l.set(p, l.b.table.Put(s, block.Bloom, false), notify)
	}
}

// Dies lets the nearest catalyst take the experience of somebody who has died. It reports whether one did.
func (b *Blocks) Dies(l *tick.Level, at geom.Vec3, points int32) bool {
	lvl := b.of(l)
	if len(lvl.ears) == 0 {
		return false
	}
	here := block.At(at)
	var nearest *ear
	best := math.Inf(1)
	for z := here.Z>>4 - 1; z <= here.Z>>4+1; z++ {
		for x := here.X>>4 - 1; x <= here.X>>4+1; x++ {
			for _, e := range lvl.ears[geom.ChunkPos{X: x, Z: z}] {
				if _, ok := e.entity.Data.(*catalyst); !ok || lvl.entity(e.at) != e.entity || gap(e.at, here) > sensorReach*sensorReach {
					continue
				}
				if far := block.Middle(e.at).Minus(at).Squared(); far < best {
					nearest, best = e, far
				}
			}
		}
	}
	if nearest == nil {
		return false
	}
	lvl.bloom(nearest, block.At(geom.Vec3{X: at.X, Y: at.Y + 0.5, Z: at.Z}), points)
	return true
}

func (l *level) bloom(e *ear, from pos, points int32) {
	s := l.get(e.at)
	for i := 0; i < mostCharges && points > 0; i++ {
		d, ok := e.entity.Data.(*catalyst)
		if !ok || len(d.charges) >= mostCharges {
			break
		}
		n := min(points, mostCharge)
		points -= n
		if !l.b.env.Listener.Blooming(l.place(from, l.get(from)), &n) || n <= 0 {
			continue
		}
		if l.entity(e.at) != e.entity {
			return
		}
		if d, ok = e.entity.Data.(*catalyst); ok { // as the listener has left it
			d.charges = append(d.charges, charge{at: from, points: min(n, mostCharge), fades: 1})
			l.seethe(e.at, e.entity, d)
			l.touched(e.at)
		}
	}
	if l.get(e.at) != s || l.entity(e.at) != e.entity {
		return
	}
	l.set(e.at, l.b.table.Put(s, block.Bloom, true), notify)
	l.schedule(e.at, s, bloomsFor)
	m := block.Middle(e.at)
	l.smoke(geom.Vec3{X: m.X, Y: m.Y + 0.65, Z: m.Z}, "sculk_soul", 2, 0.2, 0)
	l.sound(e.at, l.b.sounds.CatalystBlooms, 2, 0.6+l.b.rand.Float32()*0.4, 0)
}

// seethe puts a catalyst with charges on the list of those that work.
func (l *level) seethe(p pos, e *world.BlockEntity, d *catalyst) {
	if d.at, d.entity = p, e; !d.listed && len(d.charges) > 0 {
		d.listed = true
		l.seething = append(l.seething, d)
	}
}

// atWork is false when the block has gone or somebody has written other charges.
func (l *level) atWork(d *catalyst) bool {
	return l.entity(d.at) == d.entity && d.entity.Data == entityData(d)
}

// runCatalysts lets the charges wander.
func (l *level) runCatalysts() {
	if len(l.seething) == 0 {
		return
	}
	list := l.seething
	l.seething = nil // plugins may wake up more of them meanwhile
	for _, d := range list {
		if !l.atWork(d) {
			d.listed = false
			continue
		}
		if l.b.works(l.Level, d.at.Chunk()) && l.ends.Holds(d.at) {
			l.wander(d)
		}
		if len(d.charges) == 0 {
			d.listed = false
			continue
		}
		l.seething = append(l.seething, d)
	}
}

func (l *level) wander(d *catalyst) {
	n, left := len(d.charges), d.charges[:0]
	for _, c := range d.charges {
		if l.moveCharge(d, &c); !l.atWork(d) {
			return
		}
		if c.points <= 0 {
			l.happen(c.at, "PARTICLES_SCULK_CHARGE", 0, 0)
			continue
		}
		left = gather(left, c)
	}
	d.charges = append(left, d.charges[n:]...) // with what others have died for meanwhile
	if c := l.world.Column(d.at.Chunk()); c != nil {
		c.Dirty = true
	}
}

// gather adds a charge to the last one at the same place, or behind all others when there is none or both are too much for one.
func gather(left []charge, c charge) []charge {
	for i := len(left) - 1; i >= 0; i-- {
		if left[i].at != c.at {
			continue
		}
		if left[i].points+c.points > mostCharge {
			break
		}
		left[i].points += c.points
		return left
	}
	return append(left, c)
}

func (l *level) isSculk(s state) bool { return l.b.data.BlockOf(s).Class == "SculkBlock" }
func (l *level) isVein(s state) bool  { return l.b.data.BlockOf(s).Class == "SculkVeinBlock" }

// moveCharge is one tick of a charge: it grows sculk where it is, and moves on.
func (l *level) moveCharge(d *catalyst, c *charge) {
	if !l.loaded(c.at) {
		return
	}
	if c.wait > 0 {
		c.wait--
		return
	}
	r := l.b.rand
	s := l.get(c.at)
	switch {
	case l.isVein(s):
		if !l.sinkIn(d.at, s, c) && r.IntN(chargeFades) == 0 {
			c.points /= 2
		}
	case l.isSculk(s):
		if r.IntN(chargeFades) != 0 {
			break
		}
		calm := gap(c.at, d.at) <= calmRadius*calmRadius
		if !calm && l.growsSculk(d.at, c) {
			break
		}
		if !calm {
			c.points -= 1 + c.points/20
		}
	default:
		if !l.veins(d.at, c.at) {
			if c.fades--; c.fades < 0 {
				c.points = 0
			}
			return
		}
	}
	if c.points <= 0 {
		return
	}
	c.fades = chargeLingers
	if to, ok := l.nextSculk(c.at); ok {
		c.at = to
	}
	l.showCharge(c)
	c.wait = 1
}

func (l *level) showCharge(c *charge) {
	faces := int32(0)
	if s := l.get(c.at); l.isVein(s) {
		for side := geom.Down; side <= geom.East; side++ {
			if l.b.table.Is(s, block.SideProperty(side)) {
				faces |= 1 << side
			}
		}
	}
	l.happen(c.at, "PARTICLES_SCULK_CHARGE", (int32(math.Log1p(float64(c.points))*2.3)+1)<<6|faces, 0)
}

// sinkIn turns the ground under a vein into sculk, for one point of the charge of a catalyst.
func (l *level) sinkIn(by pos, s state, c *charge) bool {
	t, p := l.b.table, c.at
	sculk, ok := t.Find("minecraft:sculk")
	if !ok {
		return false
	}
	var sides [6]int
	for _, i := range shuffled(l.b.rand, sides[:]) {
		side := geom.Face(i)
		ground := block.Next(p, side)
		if was := l.get(ground); t.Is(s, block.SideProperty(side)) && t.In(was, l.b.tags.FeedsSculk) && l.turn(ground, was, sculk, Spreads, by) {
			c.points--
			l.ownSound(ground, sculk, placeSound, 0)
			l.fringe(by, ground)
			l.loosen(p)
			return true
		}
	}
	return false
}

// loosen takes the faces of a vein away that lie on sculk.
func (l *level) loosen(p pos) {
	s := l.get(p)
	if !l.isVein(s) {
		return
	}
	left := false
	for side := geom.Down; side <= geom.East; side++ {
		if has := block.SideProperty(side); l.b.table.Is(s, has) {
			if l.isSculk(l.get(block.Next(p, side))) {
				s = l.b.table.Put(s, has, false)
			} else {
				left = true
			}
		}
	}
	if !left {
		s = l.remains(s)
	}
	l.set(p, s, notify)
}

// fringe lets veins creep from a new sculk block over what is beside it.
func (l *level) fringe(by, p pos) {
	for out := geom.Down; out <= geom.East; out++ {
		for side := geom.Down; side <= geom.East; side++ {
			if side == out || side == block.Opposite(out) {
				continue
			}
			beside := block.Next(p, out)
			if !l.creep(by, beside, side) {
				l.creep(by, block.Next(beside, side), block.Opposite(out))
			}
		}
	}
}

// creep adds a vein at a side of a place when something is there to hold it.
func (l *level) creep(by, p pos, side face) bool {
	t := l.b.table
	vein, ok := t.Find("minecraft:sculk_vein")
	if !ok {
		return false
	}
	was := l.get(p)
	s := was
	ground := l.get(block.Next(p, side))
	if l.isSculk(ground) || l.b.data.BlockOf(ground).Class == "SculkCatalystBlock" || !t.Sturdy(ground, block.Opposite(side), block.Full) {
		return false
	}
	if !l.isVein(was) {
		water := l.b.is(was, l.b.known.water) && t.Fluid(was).Source
		if !water && !t.Any(was, registry.Air) {
			return false
		}
		s = t.Put(vein, block.Waterlogged, water)
		for f := geom.Down; f <= geom.East; f++ {
			s = t.Put(s, block.SideProperty(f), false)
		}
	}
	if t.Is(s, block.SideProperty(side)) {
		return false
	}
	return l.turn(p, was, t.Put(s, block.SideProperty(side), true), Spreads, by)
}

// veins covers every side of a place that holds a vein.
func (l *level) veins(by, p pos) (any bool) {
	for side := geom.Down; side <= geom.East; side++ {
		any = l.creep(by, p, side) || any
	}
	return any || l.isVein(l.get(p))
}

// nextSculk finds a place beside a charge that has sculk, preferably one with something left to change.
func (l *level) nextSculk(p pos) (best pos, found bool) {
	var around [27]int
	j := l.plannedAt(p)
	for _, i := range shuffled(l.b.rand, around[:]) {
		var at pos
		var open, hungry bool
		if j != nil && j.kind == checkSculk {
			at = sculkAt(p, i)
			open, hungry = j.value&(1<<i) != 0, j.spots&(1<<i) != 0
		} else {
			at, open, hungry = l.sculkStep(p, i)
		}
		if !open {
			continue
		}
		if best, found = at, true; hungry {
			return at, true
		}
	}
	return best, found
}

func sculkAt(p pos, i int) pos {
	return block.Add(p, int32(i%3-1), int32(i/9-1), int32(i/3%3-1))
}

func (l *level) sculkStep(p pos, i int) (at pos, open, hungry bool) {
	at = sculkAt(p, i)
	if i == 13 || at.X != p.X && at.Y != p.Y && at.Z != p.Z {
		return at, false, false
	}
	s := l.get(at)
	vein := l.isVein(s)
	open = (vein || l.isSculk(s)) && l.open(p, at)
	return at, open, open && vein && l.hungry(at, s)
}

// hungry reports whether a vein lies on something that can become sculk.
func (l *level) hungry(p pos, s state) bool {
	for side := geom.Down; side <= geom.East; side++ {
		if l.b.table.Is(s, block.SideProperty(side)) && l.b.table.In(l.get(block.Next(p, side)), l.b.tags.FeedsSculk) {
			return true
		}
	}
	return false
}

// open reports whether a charge gets around the corner between two places.
func (l *level) open(from, to pos) bool {
	d := pos{X: to.X - from.X, Y: to.Y - from.Y, Z: to.Z - from.Z}
	if d.X*d.X+d.Y*d.Y+d.Z*d.Z == 1 {
		return true
	}
	for _, step := range [...]pos{{X: d.X}, {Y: d.Y}, {Z: d.Z}} {
		if step != (pos{}) && !l.b.table.Any(l.get(block.Add(from, step.X, step.Y, step.Z)), registry.Occludes) {
			return true
		}
	}
	return false
}

// growsSculk puts a sensor or shrieker on top of sculk.
func (l *level) growsSculk(by pos, c *charge) bool {
	top := block.Next(c.at, geom.Up)
	was := l.get(top)
	water := l.b.is(was, l.b.known.water) && l.b.table.Fluid(was).Source
	r := l.b.rand
	if c.points < growthCost || !water && !l.b.table.Any(was, registry.Air) || l.crowdedSculk(c.at) {
		return false
	}
	name := "minecraft:sculk_sensor"
	if r.IntN(shriekerOdds) == 0 {
		name = "minecraft:sculk_shrieker"
	}
	grown, ok := l.b.table.Find(key.Key(name))
	if !ok || !l.turn(top, was, l.b.table.Put(grown, block.Waterlogged, water), Spreads, by) {
		return false
	}
	c.points -= growthCost
	l.ownSound(top, grown, placeSound, 0)
	return true
}

func (l *level) crowdedSculk(p pos) bool {
	n := 0
	for x := int32(-growthRoom); x <= growthRoom; x++ {
		for z := int32(-growthRoom); z <= growthRoom; z++ {
			for y := int32(0); y <= 2; y++ {
				if l.b.table.In(l.get(block.Add(p, x, y, z)), l.b.tags.CrowdsSculk) {
					if n++; n > 2 {
						return true
					}
				}
			}
		}
	}
	return false
}
