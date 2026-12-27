package blocks

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// hopperPause is how many ticks a hopper waits after it moved something.
const hopperPause = 8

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
	if d.cooldown > 0 || !l.b.table.Is(s, block.Enabled) {
		return
	}
	d = l.storageAt(p)
	l.own = allPorts(l.own[:0], d.Inventory)
	own := l.own
	moved := !isEmpty(d.Inventory) && l.push(p, s, own)
	if !isFull(l, d.Inventory) {
		moved = l.pull(p, own) || moved
	}
	if moved {
		d.cooldown = hopperPause
		l.touched(p)
	}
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

// push moves one item into the container the hopper points at.
func (l *level) push(p pos, s state, own []Port) bool {
	way := l.b.table.Facing(s)
	at := block.Next(p, way)
	l.beside = l.ports(l.beside[:0], at, block.Opposite(way))
	to := l.beside
	if len(to) == 0 {
		return false
	}
	var next *Storage
	if e := l.entity(at); e != nil && l.kind(l.get(at)).is(hopper) {
		if d, ok := e.Data.(*Storage); ok && isEmpty(d.Inventory) {
			next = d
		}
	}
	if !l.moveOne(own, to, l.transfer(p, at, false)) {
		return false
	}
	if next != nil && next.cooldown <= hopperPause {
		// A chain of hoppers keeps its pace, whichever of them ticks first.
		next.cooldown = hopperPause
		if next.ticked >= l.world.Time {
			next.cooldown--
		}
	}
	l.touched(at)
	return true
}

func (l *level) transfer(from, to pos, pull bool) func(item.Stack) bool {
	return func(s item.Stack) bool {
		return l.b.env.Listener.Transferring(l.place(from, l.get(from)), l.place(to, l.get(to)), s, pull)
	}
}

// pull takes one item from the container above, or one of the items that lie there.
func (l *level) pull(p pos, own []Port) bool {
	up := block.Next(p, geom.Up)
	if l.entity(up) != nil && l.storageAt(up) != nil || l.kind(l.get(up)).is(composter) {
		l.beside = l.ports(l.beside[:0], up, geom.Down)
		if !l.moveOne(l.beside, own, l.transfer(up, p, true)) {
			return false
		}
		l.touched(up)
		return true
	}
	above := l.get(up)
	if l.b.table.Any(above, registry.FullCollision) && !l.b.table.In(above, l.b.tags.NoHopperBlock) {
		return false
	}
	area := block.Placed(geom.AABB{Min: geom.Vec3{Y: 0.6875}, Max: geom.Vec3{X: 1, Y: 2, Z: 1}}, p)
	var lying []being
	l.Ents.InBox(area, func(e being) bool {
		if s := l.b.env.Beings.Stack(e); !empty(s) {
			lying = append(lying, e)
		}
		return true
	})
	for _, e := range lying {
		if l.collect(p, own, e) {
			return true
		}
	}
	return false
}

// collect takes as much of an item on the ground as fits.
func (l *level) collect(p pos, own []Port, e being) bool {
	s := l.b.env.Beings.Stack(e)
	if !l.b.env.Listener.Collecting(l.place(p, l.get(p)), e) {
		return false
	}
	left := s
	for left.Count > 0 && l.insert(own, left) {
		left.Count--
	}
	if left.Count == s.Count {
		return false
	}
	if left.Count == 0 {
		left = item.Stack{}
	}
	l.b.env.Beings.SetStack(l.Level, e, left)
	return true
}

func insideHopper(l *level, p pos, s state, e being) {
	if empty(l.b.env.Beings.Stack(e)) || !l.b.table.Is(s, block.Enabled) {
		return
	}
	d := l.storageAt(p)
	if d == nil || d.cooldown > 0 || l.boxOf(e).Min.Y > float64(p.Y)+1 {
		return
	}
	if l.collect(p, allPorts(nil, d.Inventory), e) {
		d.cooldown = hopperPause
		l.touched(p)
	}
}
