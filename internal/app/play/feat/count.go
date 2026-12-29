package feat

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Kinds of statistics.
const (
	Custom  key.Key = "minecraft:custom"
	Used    key.Key = "minecraft:used"
	Crafted key.Key = "minecraft:crafted"
	Broken  key.Key = "minecraft:broken"
)

// Count adds to a statistic. by may be somebody who is no player, and is ignored then.
type Count func(by *entity.Entity, kind, name key.Key, n int64)

// Add calls c if there is one and something to add.
func (c Count) Add(by *entity.Entity, kind, name key.Key, n int64) {
	if c != nil && by != nil && n > 0 {
		c(by, kind, name, n)
	}
}

// Once counts something that a player has done.
func (c Count) Once(by *entity.Entity, name key.Key) { c.Add(by, Custom, name, 1) }
