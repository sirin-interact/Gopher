package blocks

import "github.com/sirin-interact/gopher/internal/domain/world"

// A cooldown counts active turns, not game time. A farm of sleeping
// hoppers can count them once per chunk. The wheel is a lower bound on
// when a hopper can be ready. If the chunk has rested, it parks again.
type hopperClock struct {
	owner                 *turns
	waiting               int
	active                bool
	turns, last, previous int64
}

func (a *turns) countDown(t *ticker) {
	c := a.cooling[t.column]
	if c == nil {
		if n := len(a.spare); n != 0 {
			c = a.spare[n-1]
			a.spare = a.spare[:n-1]
			*c = hopperClock{owner: a}
		} else {
			c = &hopperClock{owner: a}
		}
		if a.cooling == nil {
			a.cooling = make(map[*world.Column]*hopperClock)
		}
		a.cooling[t.column] = c
	}
	c.waiting++
	t.clock, t.passed, t.store.sleeping = c, c.turns, t
}

// A neighbour may wake a hopper either before or after its turn. Charge
// the current turn only if the cursor has passed, including for saves.
func (t *ticker) elapsed() (int32, int64) {
	c := t.clock
	n, last := c.turns, c.last
	if a := c.owner; c.active && a.running && t.slot >= a.cursor {
		n, last = n-1, c.previous
	}
	return int32(n - t.passed), last
}

func (d *Storage) transferCooldown() int32 {
	if d.sleeping != nil {
		n, _ := d.sleeping.elapsed()
		return d.cooldown - n
	}
	return d.cooldown
}

func (a *turns) stopCounting(t *ticker) {
	c, d := t.clock, t.store
	if n, last := t.elapsed(); n > 0 {
		d.cooldown -= n
		d.ticked = last
	}
	t.passed, t.clock, d.sleeping = d.ticked, nil, nil
	if c.waiting--; c.waiting == 0 {
		delete(a.cooling, t.column)
		a.spare = append(a.spare, c)
	}
}
