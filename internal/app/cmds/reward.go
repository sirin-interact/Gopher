package cmds

import "github.com/sirin-interact/gopher/internal/domain/key"

const mostRewards = 1 << 13 // with one budget, also those without a function, and fewer than are paid at once, so that every chain ends

// rewards is what the functions of advancements have done in a tick.
type rewards struct {
	tick        uint64
	used        float64 // whole budgets
	whole, rest budget  // of the last reward, with everything it led to
	told        bool    // the console heard that some have to wait
}

// reward runs the function of an advancement. When a tick is full it waits, because most take their own advancement back and would never run again if they were dropped.
func (c *Commands) reward(tick uint64, function key.Key, first bool, run func()) (ran, over bool) {
	if c.running { // it belongs to a line
		run()
		return true, c.left < 0
	}
	r := &c.rewards
	if r.tick != tick {
		r.tick, r.used = tick, 0
	}
	if first {
		if r.used >= 1 {
			if !r.told {
				r.told = true
				c.env.Print("Some functions of advancements have to wait because others did too much in one tick, see the game rule " + short(sequenceRule))
			}
			return false, false
		}
		r.whole = c.unused(c.ConsoleSource(true))
		r.rest = r.whole
	}
	before := r.share()
	c.budget = r.rest
	if f := c.library.functions[function]; f != nil {
		c.blames = f
	}
	defer func() {
		c.running, r.rest = false, c.budget
		c.closeTrace()
		r.used += r.share() - before
	}()
	c.work(r.whole.effort / mostRewards)
	run()
	return true, c.left < 0
}

// share is how much of the budget is used, 1 for all of it.
func (r *rewards) share() float64 {
	return 1 - min(float64(r.rest.left)/float64(r.whole.left), float64(r.rest.effort)/float64(r.whole.effort))
}
