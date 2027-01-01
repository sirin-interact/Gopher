package bind

import (
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
)

var (
	_ blocks.Crafter = (*crafter)(nil)
	_ blocks.Gauge   = (*crafter)(nil)
)

type crafter struct {
	*container.Crafter
	reach [6][]blocks.Port
}

func newCrafter(b *recipe.Book) *crafter {
	c := container.NewCrafter(b)
	return &crafter{Crafter: c, reach: reachOf(c.Reach)}
}

func (c *crafter) Inventory() blocks.Inventory        { return c.Slots }
func (c *crafter) Reach(side geom.Face) []blocks.Port { return c.reach[side] }
func (*crafter) Experience() int32                    { return 0 }
func (c *crafter) Tick() blocks.Work {
	changed := c.Crafter.Tick()
	return blocks.Work{Idle: !changed, Changed: changed}
}

func (c *crafter) Working() int {
	if c.Crafting() {
		return 1
	}
	return 0
}
