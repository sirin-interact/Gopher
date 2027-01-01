package blocks

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func placedHopper(l *level, p pos, s, old state, _ bool) {
	if l.kind(s) != l.kind(old) {
		updateHopper(l, p, s, registry.None, false)
	}
}

func updateHopper(l *level, p pos, s state, _ registry.ID, _ bool) {
	if on := !l.powered(p); on != l.b.table.Is(s, block.Enabled) {
		l.set(p, l.b.table.Put(s, block.Enabled, on), 0)
	}
}

func runHopper(l *level, p pos, s state, e blockEntity) {
	d, ok := e.Data.(*Storage)
	if !ok {
		return
	}
	d.ticked = l.world.Time
	if d.cooldown > 0 {
		d.cooldown--
	}
	if d.cooldown > 0 {
		return
	}
	if !l.b.table.Is(s, block.Enabled) {
		l.idle = true
		return
	}
	l.tried = false
	if d = l.storageAt(p); d == nil {
		return
	}
	l.own = allPorts(l.own[:0], d.Inventory, nil)
	own := l.own
	moved, full := false, false
	if !isEmpty(d.Inventory) {
		moved, full = l.push(p, s, own)
	}
	if !isFull(l, d.Inventory) {
		moved = l.pull(block.Next(p, geom.Up), block.Placed(suction, p), own, l.place(p, s)) || moved
	}
	if moved || full && l.settings.HopperWaits {
		d.cooldown = l.settings.HopperPause
	} else if l.settings.HopperCheck > 1 {
		d.cooldown = l.settings.HopperCheck
	}
	l.idle = !moved && !l.tried
}

func isEmpty(v Inventory) bool {
	for i := range v.Len() {
		if !empty(v.Get(i)) {
			return false
		}
	}
	return true
}

func isFull(l *level, v Inventory) bool {
	for i := range v.Len() {
		if s := v.Get(i); empty(s) || s.Count < l.b.env.Items.StackSize(s) {
			return false
		}
	}
	return true
}

// push moves one item into the container the hopper points at. full says that there is no room for any.
func (l *level) push(p pos, s state, own []Port) (moved, full bool) {
	way := l.b.table.Facing(s)
	at := block.Next(p, way)
	me := l.place(p, s)
	to, whose := l.search(me, at, block.Opposite(way), false)
	if len(to) == 0 {
		return false, false
	}
	next := l.emptyHopper(at)
	if whose.Stash != 0 {
		next = nil
	}
	own = l.offered(own, me, whose, false)
	if !l.moveOne(own, me, to, whose, false) {
		return false, !slices.ContainsFunc(own, func(port Port) bool {
			stack := port.Inventory.Get(port.Index)
			return !empty(stack) && l.roomFor(to, stack)
		})
	}
	l.pause(next)
	return true, false
}

// emptyHopper returns the hopper at p, or nil when there is none or it holds something.
func (l *level) emptyHopper(p pos) *Storage {
	if d := l.peek(p); d != nil && l.kind(l.get(p)).is(hopper) && isEmpty(d.Inventory) {
		return d
	}
	return nil
}

// pause lets a hopper wait that was empty until something was pushed into it. It does nothing for nil.
func (l *level) pause(d *Storage) {
	if d == nil || d.transferCooldown() > l.settings.HopperPause {
		return
	}
	if d.sleeping != nil {
		l.rouse(d.sleeping)
	}
	// A chain of hoppers keeps its pace, whichever of them ticks first.
	d.cooldown = l.settings.HopperPause
	if d.ticked >= l.world.Time {
		d.cooldown--
	}
}

// suction is where a hopper at the origin finds items.
var suction = geom.AABB{Min: geom.Vec3{Y: 0.6875}, Max: geom.Vec3{X: 1, Y: 2, Z: 1}}

// reach returns the slots that a hopper can use at a side of a place, those of a block or else of a vehicle, and whose they are.
func (l *level) reach(list []Port, at pos, side face) ([]Port, Place) {
	whose := l.place(at, l.get(at))
	if list = l.ports(list, at, side); len(list) > 0 {
		return list, whose
	}
	if l.settings.HopperShortens && l.b.table.Any(whose.State, registry.Conducts) {
		return list, whose
	}
	if cart, v := l.b.env.Beings.CargoIn(l.Level, block.Placed(fullBlock, at)); cart != nil {
		whose.Cart = cart
		return allPorts(list, v, nil), whose
	}
	return list, whose
}

// search is reach for a hopper. A listener may name another container.
func (l *level) search(me Place, at pos, side face, pull bool) ([]Port, Place) {
	list, whose := l.reach(l.beside[:0], at, side)
	if l.b.hot&Searches != 0 && me.Cart == nil {
		l.tried = true
		at := whose // only a listener needs a pointer that escapes
		slots, other := l.b.env.Listener.Searching(me, &at, pull, len(list) > 0)
		whose = at
		if other {
			list = list[:0]
			for _, v := range slots {
				list = allPorts(list, v, nil)
			}
		}
	}
	l.beside = list
	return list, whose
}

// offered returns those slots of a source that a listener lets a hopper take from.
func (l *level) offered(from []Port, a, b Place, pull bool) []Port {
	if l.b.hot&Offers == 0 || !slices.ContainsFunc(from, func(x Port) bool { return !empty(x.Inventory.Get(x.Index)) }) {
		return from
	}
	barred := uint64(0)
	if l.b.env.Listener.Offering(a, b, pull, &barred); barred == 0 {
		return from
	}
	l.tried = true
	var left []Port
	before, last := 0, from[0].Inventory
	for _, x := range from {
		if x.Inventory != last { // the second half of a large chest
			before, last = before+last.Len(), x.Inventory
		}
		if slot := before + x.Index; slot >= 64 || barred&(1<<slot) == 0 {
			left = append(left, x)
		}
	}
	return left
}

var fullBlock = geom.AABB{Max: geom.Vec3{X: 1, Y: 1, Z: 1}}

// pull takes one item from the container above, or one of the items in an area. me is the hopper, own are its slots.
func (l *level) pull(up pos, area geom.AABB, own []Port, me Place) bool {
	from, whose := l.search(me, up, geom.Down, true)
	if len(from) > 0 || l.kind(l.get(up)).is(composter) {
		return l.moveOne(l.offered(from, whose, me, true), whose, own, me, true)
	}
	above := l.get(up)
	if me.Cart == nil && l.b.table.Any(above, registry.FullCollision) && !l.b.table.In(above, l.b.tags.NoHopperBlock) {
		return false
	}
	return l.gather(area, own, me)
}

// gather takes one of the items that lie in an area.
func (l *level) gather(area geom.AABB, own []Port, me Place) bool {
	l.lying = l.lying[:0]
	l.within(area, l.findLying)
	for _, e := range l.lying {
		if l.collect(me, own, e) {
			return true
		}
	}
	return false
}

const (
	cartHopper = 0.5 // height of the hopper of a minecart
	cartGrip   = 0.25
)

// Siphon lets a minecart with a hopper take one item from the container above, or from the ground.
func (b *Blocks) Siphon(l *tick.Level, cart *entity.Entity) bool {
	v := b.env.Beings.Cargo(cart)
	if v == nil {
		return false
	}
	lvl, at := b.of(l), cart.Body.Pos
	if isFull(lvl, v) {
		return false
	}
	at.Y += cartHopper
	me := lvl.place(block.At(at), lvl.get(block.At(at)))
	me.Cart = cart
	area := geom.AABB{Min: geom.Vec3{X: at.X - 0.5, Y: at.Y - 0.5 + suction.Min.Y, Z: at.Z - 0.5}, Max: geom.Vec3{X: at.X + 0.5, Y: at.Y - 0.5 + suction.Max.Y, Z: at.Z + 0.5}}
	own := allPorts(nil, v, nil)
	return lvl.pull(block.At(geom.Vec3{X: at.X, Y: at.Y + 1, Z: at.Z}), area, own, me) || lvl.gather(entity.Grow(cart.Body.Box(), cartGrip, 0, cartGrip), own, me)
}

func (l *level) addLying(e being) bool {
	if !empty(l.b.env.Beings.Stack(e)) {
		l.lying = append(l.lying, e)
	}
	return true
}

// collect takes as much of an item on the ground as fits.
func (l *level) collect(me Place, own []Port, e being) bool {
	l.tried = true
	if e.Removed != entity.Alive || !l.b.env.Listener.Collecting(me, e) || e.Removed != entity.Alive {
		return false
	}
	moved := false
	for s := l.b.env.Beings.Stack(e); !empty(s) && l.roomFor(own, s); s = l.b.env.Beings.Stack(e) {
		// It leaves the ground first, because who hears of the change in the hopper may take what lies there.
		one, left := s.WithCount(1), s.WithCount(s.Count-1)
		if left.Count == 0 {
			left = item.Stack{}
		}
		l.b.env.Beings.SetStack(l.Level, e, left)
		if !insert(own, one) {
			l.toss(me.Pos, one)
			break
		}
		if moved = true; !l.has(e) {
			break
		}
	}
	return moved
}

func insideHopper(l *level, p pos, s state, e being) {
	if empty(l.b.env.Beings.Stack(e)) || !l.b.table.Is(s, block.Enabled) {
		return
	}
	d := l.storageAt(p)
	if d == nil || d.transferCooldown() > 0 || e.Body.Pos.Y > float64(p.Y)+1 {
		return
	}
	if l.collect(l.place(p, s), allPorts(nil, d.Inventory, nil), e) {
		d.cooldown = l.settings.HopperPause
	}
}
