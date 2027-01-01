package blocks

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Crafter is the machine of a crafter.
type Crafter interface {
	Machine
	// Power tells it whether it has a redstone signal.
	Power(on bool)
	// Craft uses up the ingredients of one recipe and returns what comes out, the result first. ask may change the result, or
	// refuse, and then ok is false.
	Craft(ask func(recipe key.Key, made *item.Stack) bool) (made []item.Stack, ok bool)
	// Crafted returns the recipe of the last craft, and all stacks as they were before it.
	Crafted() (recipe key.Key, of []item.Stack)
}

func (l *level) crafterAt(p pos) Crafter {
	if d := l.peek(p); d != nil {
		m, _ := d.Machine.(Crafter)
		return m
	}
	return nil
}

// placeCrafter shows the signal at the place from the start. One that a command puts there learns of it with the next change beside it.
func placeCrafter(l *level, c *placing, s state) (state, bool) {
	s, ok := placeOrientation(l, c, s)
	return l.b.table.Put(s, block.Triggered, l.powered(c.at)), ok
}

func followCrafter(l *level, p pos, s state, _ *placing) {
	if l.b.table.Is(s, block.Triggered) {
		l.schedule(p, s, dispenserDelay)
	}
}

// updateCrafter does not feel the block above, unlike a dispenser.
func updateCrafter(l *level, p pos, s state, _ registry.ID, _ bool) {
	fed := l.powered(p)
	if t := l.b.table; !fed && t.Is(s, block.Triggered) { // it stops to show the craft, too
		l.set(p, t.Put(t.Put(s, block.Triggered, false), block.Crafting, false), 0)
		return
	}
	l.trigger(p, s, fed, 0)
}

func runCrafter(l *level, p pos, s state, e blockEntity) {
	d, ok := e.Data.(*Storage)
	if !ok {
		return
	}
	m, ok := d.Machine.(Crafter)
	if !ok {
		return
	}
	m.Power(l.b.table.Is(s, block.Triggered))
	busy := m.Working() != 0
	if runMachine(l, p, s, e); busy && m.Working() == 0 {
		l.showCraft(p, m, false)
	}
}

func (l *level) showCraft(p pos, m Crafter, on bool) {
	if l.crafterAt(p) == m { // a listener may have broken the block
		l.set(p, l.b.table.Put(l.get(p), block.Crafting, on), notify)
	}
}

func tickCrafter(l *level, p pos, s state) {
	m := l.crafterAt(p)
	if m == nil {
		return
	}
	made, ok := m.Craft(func(recipe key.Key, made *item.Stack) bool {
		return l.b.env.Listener.Crafting(l.place(p, s), recipe, made)
	})
	if !ok {
		return
	}
	if len(made) == 0 {
		l.happen(p, "SOUND_CRAFTER_FAIL", 0, 0)
		return
	}
	// The ingredients are gone, so everything has to come out whatever a listener does.
	way, thrown := l.crafterFront(s), false
	recipe, of := m.Crafted()
	for _, x := range made {
		if l.crafterAt(p) == m { // a crafter that is gone moves nothing
			x = l.deliver(p, way, x)
		}
		if !empty(x) {
			used := &dispensing{l: l, at: p, state: s, way: way}
			used.speed = used.throwSpeed()
			used.throw(x)
			thrown = true
		}
	}
	l.showCraft(p, m, true)
	if thrown {
		l.feat(p, s, CrafterThrew, recipe, 0, of)
		l.happen(p, "SOUND_CRAFTER_CRAFT", 0, 0)
		l.happen(p, "PARTICLES_SHOOT_WHITE_SMOKE", int32(way), 0)
	}
}

// deliver puts a stack into the container in front of the block at p and returns what did not fit or was refused.
func (l *level) deliver(p pos, way face, s item.Stack) item.Stack {
	at, side := block.Next(p, way), block.Opposite(way)
	to, whose := l.reach(nil, at, side)
	given := s
	if len(to) == 0 || !l.b.env.Listener.Transferring(l.place(p, l.get(p)), whose, &given, false) {
		return s
	}
	s = given
	if whose.Cart == nil { // the listener may have changed the container
		to = l.ports(nil, at, side)
	}
	next, all := l.emptyHopper(at), s.Count
	for s.Count > 0 && insert(to, s) {
		if s.Count--; l.kind(l.get(at)).is(composter) {
			break // it takes only the first item of a stack, as in the real game
		}
	}
	if s.Count < all {
		l.pause(next)
	}
	return s
}

// crafterFront reads the first of the two directions in names such as north_up.
func (l *level) crafterFront(s state) face {
	name, _ := l.b.data.BlockOf(s).Value(s, "orientation")
	front, _, _ := strings.Cut(name, "_")
	for side, name := range faceNames {
		if name == front {
			return face(side)
		}
	}
	return geom.North
}
