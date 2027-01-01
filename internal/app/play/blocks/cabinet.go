package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// --- blocks that hold things without a window -----------------------------------------------------------------------

// across returns how far to the right a click on the front of a block is, for somebody who looks at it, and how far up.
// It fails for the other sides.
func (l *level) across(s state, c *Click) (x, y float64, ok bool) {
	front := l.b.table.Facing(s)
	if c.Side != front {
		return 0, 0, false
	}
	switch front {
	case geom.North:
		x = 1 - c.Cursor.X
	case geom.South:
		x = c.Cursor.X
	case geom.West:
		x = c.Cursor.Z
	default:
		x = 1 - c.Cursor.Z
	}
	return x, c.Cursor.Y, true
}

// third returns the column of three that a place is in.
func third(x float64) int { return min(max(int(x*3), 0), 2) }

// cabinet tells what kind of such a block something is.
type cabinet uint8

const (
	noCabinet cabinet = iota
	bookcase
	ledge // a shelf
	pottery
)

const (
	bookSlots  = 6
	shelfSlots = 3
	hotbar     = 9
)

func (b *Blocks) isBook(s item.Stack) bool {
	return !empty(s) && b.data.Tagged("minecraft:item", "minecraft:bookshelf_books", s.Item)
}

// bookPorts are the slots of a bookshelf. Each takes one book.
func (l *level) bookPorts(list []Port, v Inventory) []Port {
	for i := range v.Len() {
		list = append(list, Port{Inventory: v, Index: i, Takes: func(s item.Stack) bool { return empty(v.Get(i)) && l.b.isBook(s) }})
	}
	return list
}

func useBooks(l *level, p pos, s state, c *Click) result {
	x, y, ok := l.across(s, c)
	d := l.storageAt(p)
	if !ok || d == nil || c.By.Spectator() {
		return passed
	}
	slot := third(x)
	if y < 0.5 {
		slot += bookSlots / 2
	}
	there, book := d.Inventory.Get(slot), c.Stack
	sounds := &l.b.sounds
	switch {
	case !empty(there):
		d.Inventory.Take(slot, there.Count)
		l.sound(p, oneOf(there.Item == l.b.known.magicBook, sounds.BookOutMagic, sounds.BookOut), 1, 1, 0)
		if off := c.Off; c.By.Gone() {
			l.toss(block.Next(p, c.Side), there)
		} else if empty(c.By.Held(off)) {
			c.By.SetHeld(off, there)
		} else {
			c.By.Give(there)
		}
		return ByBlock
	case l.b.isBook(book):
		if !l.spend(c) {
			return refused
		}
		d.Inventory.Set(slot, book.WithCount(1))
		l.sound(p, oneOf(book.Item == l.b.known.magicBook, sounds.BookInMagic, sounds.BookIn), 1, 1, 0)
	default:
		return passed
	}
	return done
}

func oneOf(first bool, a, b registry.ID) registry.ID {
	if first {
		return a
	}
	return b
}

// storedBook shows which slots of a bookshelf have a book.
func storedBook(l *level, p pos, s state, slot int) {
	d := l.peek(p)
	if d == nil {
		return
	}
	d.last = int32(slot) + 1
	next := s
	for i := range bookSlots {
		next = l.b.table.Put(next, block.Slot0+block.Property(i), !empty(d.Inventory.Get(i)))
	}
	if next != s {
		if d := l.b.deed; l.set(p, next, notify) && (d.by == nil || d.at != p) {
			l.noiseAt(noise.BlockChange, p, nil, next)
		}
	} else {
		l.measured(p, l.b.table.Block(s))
	}
}

func booksMeasure(l *level, p pos, _ state) int {
	if d := l.peek(p); d != nil {
		return int(d.last)
	}
	return 0
}

// --- pots -----------------------------------------------------------------------------------------------------------

const (
	potNods = iota
	potShakes
)

func usePotted(l *level, p pos, s state, c *Click) result {
	d := l.storageAt(p)
	if d == nil || c.By.Spectator() {
		return passed
	}
	if !empty(c.Stack) && l.stow(c, []Port{{Inventory: d.Inventory}}) {
		held := d.Inventory.Get(0)
		l.sound(p, l.b.sounds.PotFill, 1, 0.7+0.5*float32(held.Count)/float32(max(l.b.env.Items.StackSize(held), 1)), 0)
		at := block.Middle(p)
		at.Y += 0.7
		l.smoke(at, "dust_plume", 7, 0, 0)
		l.announce(p, s, 1, potNods)
		return done
	}
	l.sound(p, l.b.sounds.PotFull, 1, 1, 0)
	l.announce(p, s, 1, potShakes)
	return ByBlock
}

// shatters reports whether a pot goes to pieces when it is broken with a tool.
func (b *Blocks) shatters(tool item.Stack) bool {
	return !empty(tool) && b.data.Tagged("minecraft:item", "minecraft:breaks_decorated_pots", tool.Item) && !b.gentle(tool, "minecraft:prevents_decorated_pot_shattering")
}

// smashes reports whether something that flies breaks a pot or a chorus flower. Rods, pearls and potions do not.
func (l *level) smashes(p pos, by being) bool {
	return by != nil && l.b.data.Tagged("minecraft:entity_type", "minecraft:impact_projectiles", by.Type) && l.fragile(p, by)
}

// fragile reports whether something that flies may break the block at a place.
func (l *level) fragile(p pos, by being) bool {
	return l.flag("minecraft:projectiles_can_break_blocks") && l.b.env.Beings.Smashes(by, func(s item.Stack) bool { return l.b.env.Items.Breaks(l.Level, s, p) })
}

func struckPot(l *level, p pos, s state, by being, _ face, _ geom.Vec3) {
	if !l.smashes(p, by) || !l.b.env.Listener.Touching(by, l.place(p, s), l.remains(s)) || l.get(p) != s {
		return
	}
	l.set(p, l.b.table.Put(s, block.Cracked, true), rigid)
	l.destroy(p, true)
}

// struckFlower breaks a chorus flower.
func struckFlower(l *level, p pos, s state, by being, _ face, _ geom.Vec3) {
	if l.smashes(p, by) && l.b.env.Listener.Touching(by, l.place(p, s), block.Air) && l.get(p) == s {
		l.destroy(p, true)
	}
}

// --- shelves --------------------------------------------------------------------------------------------------------

func useShelf(l *level, p pos, s state, c *Click) result {
	x, _, ok := l.across(s, c)
	d := l.storageAt(p)
	if !ok || d == nil || c.By.Spectator() || c.Off {
		return passed
	}
	if l.b.table.Is(s, block.Powered) {
		return l.swapHotbar(p, s, c)
	}
	slot := third(x)
	there, held := d.Inventory.Get(slot), c.By.Held(false)
	sounds := &l.b.sounds
	sound := sounds.ShelfSwap
	switch {
	case empty(there) && empty(held):
		return passed
	case empty(there):
		sound = sounds.ShelfPlace
	case empty(held):
		sound = sounds.ShelfTake
	}
	c.By.SetHeld(false, there) // before anybody hears of it
	d.Inventory.Set(slot, held)
	l.sound(p, sound, 1, 1, 0)
	return done
}

// swapHotbar trades the content of all shelves that belong together for the last slots of the hotbar.
func (l *level) swapHotbar(p pos, s state, c *Click) result {
	row := l.shelfRow(p, s)
	first := hotbar - len(row)*shelfSlots
	moved := false
	for i, at := range row {
		d := l.storageAt(at)
		if d == nil {
			continue
		}
		for slot := range shelfSlots {
			there, own := d.Inventory.Get(slot), c.By.Slot(first+i*shelfSlots+slot)
			if empty(there) && empty(own) {
				continue
			}
			moved = true
			c.By.SetSlot(first+i*shelfSlots+slot, there)
			if d.Inventory.Set(slot, own); c.By.Gone() || l.storageAt(at) != d {
				return done
			}
		}
	}
	if !moved {
		return passed
	}
	l.sound(p, l.b.sounds.ShelfSwapAll, 1, 1, 0)
	return done
}

// lines reports whether two powered shelves may belong together.
func (l *level) lines(a, b state) bool {
	t := l.b.table
	return l.kind(b).cabinet == ledge && t.Is(b, block.Powered) && t.Facing(a) == t.Facing(b)
}

// shelfRow returns the shelves that belong to the one at p, from the left to the right of whoever looks at them.
func (l *level) shelfRow(p pos, s state) []pos {
	t := l.b.table
	right := block.Left(t.Facing(s))
	start := p
	for range shelfSlots - 1 {
		if part := t.Get(l.get(start), block.SideChain); part == block.Unconnected || part == block.ChainLeft {
			break
		}
		start = block.Next(start, block.Opposite(right))
	}
	row := []pos{start}
	for len(row) < shelfSlots {
		at := row[len(row)-1]
		if part := t.Get(l.get(at), block.SideChain); part == block.Unconnected || part == block.ChainRight {
			break
		}
		next := block.Next(at, right)
		if !l.lines(s, l.get(next)) {
			break
		}
		row = append(row, next)
	}
	return row
}

const longestRow = 32

// arrange puts the powered shelves of a row into groups of three, beginning at the left.
func (l *level) arrange(p pos, s state) {
	t := l.b.table
	right := block.Left(t.Facing(s))
	start := p
	for range longestRow {
		next := block.Next(start, block.Opposite(right))
		if !l.lines(s, l.get(next)) {
			break
		}
		start = next
	}
	var row []pos
	for at := start; len(row) < 2*longestRow && l.lines(s, l.get(at)); at = block.Next(at, right) {
		row = append(row, at)
	}
	for i, at := range row {
		part, size := block.ChainCenter, min(len(row)-i/shelfSlots*shelfSlots, shelfSlots)
		switch {
		case size == 1:
			part = block.Unconnected
		case i%shelfSlots == 0:
			part = block.ChainLeft
		case i%shelfSlots == size-1:
			part = block.ChainRight
		}
		l.set(at, t.With(l.get(at), block.SideChain, part), rigid)
	}
}

func updateShelf(l *level, p pos, s state, _ registry.ID, _ bool) {
	t := l.b.table
	on := l.powered(p)
	if on == t.Is(s, block.Powered) {
		return
	}
	next := t.With(t.Put(s, block.Powered, on), block.SideChain, block.Unconnected)
	l.set(p, next, notify)
	l.sound(p, oneOf(on, l.b.sounds.ShelfOn, l.b.sounds.ShelfOff), 1, 1, 0)
	if on {
		l.arrange(p, next)
		return
	}
	for _, side := range [2]face{block.Left(t.Facing(s)), block.Right(t.Facing(s))} {
		if at := block.Next(p, side); l.lines(s, l.get(at)) {
			l.arrange(at, l.get(at))
		}
	}
}

func removedShelf(l *level, p pos, s state, _ bool) {
	for _, side := range [2]face{block.Left(l.b.table.Facing(s)), block.Right(l.b.table.Facing(s))} {
		if at := block.Next(p, side); l.b.table.Is(s, block.Powered) && l.lines(s, l.get(at)) {
			l.arrange(at, l.get(at))
		}
	}
}

// storedShown shows players what a block holds now.
func storedShown(l *level, p pos, s state, _ int) {
	l.refresh(p)
	l.measured(p, l.b.table.Block(s))
}

func shelfMeasure(l *level, p pos, _ state) (bits int) {
	if d := l.peek(p); d != nil {
		for i := range min(d.Inventory.Len(), shelfSlots) {
			if !empty(d.Inventory.Get(i)) {
				bits |= 1 << i
			}
		}
	}
	return bits
}
