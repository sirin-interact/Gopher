package bind

import (
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
)

// Aside is a bus whose listeners act for themselves: what they break in the middle of something else drops what it drops, also when nothing falls out
// of the block that breaks just then.
type Aside struct {
	event.Bus
	Blocks func() *blocks.Blocks // nil until there are any
}

func (x Aside) Fire(e event.Event) {
	b := x.Blocks()
	if b == nil {
		x.Bus.Fire(e)
		return
	}
	was := b.Barren(false)
	x.Bus.Fire(e)
	b.Barren(was)
}
