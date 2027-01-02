package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

const userCheck = 5 // ticks between two looks whether somebody who opened a chest is still there

// OpenChest lets a being that is no player look into a chest, or stop to. Only one can do that at a time.
func (b *Blocks) OpenChest(l *tick.Level, at geom.BlockPos, by *entity.Entity, open bool) bool {
	lvl := b.of(l)
	s := lvl.get(at)
	first, second, double := lvl.halves(at, s)
	d := lvl.peek(first)
	if d == nil || !lvl.kind(s).is(chest) {
		return false
	}
	if !open {
		for _, p := range [2]pos{first, second} { // it may have become a double chest
			if d := lvl.peek(p); d != nil && d.user == by {
				lvl.leaveChest(p, d)
			}
		}
		return true
	}
	if d.user != nil && d.user.Removed == entity.Alive || lvl.lidBlocked(first) || double && lvl.lidBlocked(second) {
		return false
	}
	if d.user == nil {
		lvl.look(first, 1, false)
	}
	d.user = by
	lvl.schedule(first, lvl.get(first), userCheck)
	return true
}

// ChestTaken reports whether another being looks into a chest.
func (b *Blocks) ChestTaken(l *tick.Level, at geom.BlockPos, by *entity.Entity) bool {
	lvl := b.of(l)
	first, _, _ := lvl.halves(at, lvl.get(at))
	d := lvl.peek(first)
	return d != nil && d.user != nil && d.user != by && d.user.Removed == entity.Alive
}

func (l *level) leaveChest(p pos, d *Storage) {
	d.user = nil
	l.look(p, -1, false)
}

// tickChest shuts a chest whose user is gone.
func tickChest(l *level, p pos, s state) {
	d := l.peek(p)
	switch {
	case d == nil || d.user == nil:
	case d.user.Removed != entity.Alive:
		l.leaveChest(p, d)
	default:
		l.schedule(p, s, userCheck)
	}
}

// ChestSlots counts the slots of a chest with its other half. It is 0 for all other blocks.
func (b *Blocks) ChestSlots(l *tick.Level, at geom.BlockPos) (n int) {
	if lvl := b.of(l); lvl.kind(lvl.get(at)).is(chest) {
		for _, v := range b.Inventories(l, at, true) {
			n += v.Len()
		}
	}
	return n
}

func (b *Blocks) ChestSlot(l *tick.Level, at geom.BlockPos, slot int) item.Stack {
	if v, i := b.chestSlot(l, at, slot); v != nil {
		return v.Get(i)
	}
	return item.Stack{}
}

// SwapChestSlot replaces what a slot holds, unless that is something else by now.
func (b *Blocks) SwapChestSlot(l *tick.Level, at geom.BlockPos, slot int, was, now item.Stack) bool {
	v, i := b.chestSlot(l, at, slot)
	if v == nil || !item.Equal(v.Get(i), was) {
		return false
	}
	v.Set(i, now)
	return true
}

func (b *Blocks) chestSlot(l *tick.Level, at geom.BlockPos, slot int) (Inventory, int) {
	for _, v := range b.Inventories(l, at, true) {
		if slot < v.Len() {
			return v, slot
		}
		slot -= v.Len()
	}
	return nil, 0
}
