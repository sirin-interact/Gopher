package container

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// Plain returns a window with the look of any menu over slots that only store items. They have to be as many as the menu shows.
func (s *Screen) Plain(menu key.Key, st Station, parts ...*inventory.Inventory) *Window {
	return s.storage(strings.TrimPrefix(string(menu), "minecraft:"), st, nil, parts...)
}
