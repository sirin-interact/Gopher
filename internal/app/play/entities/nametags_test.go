package entities

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// TestNameTagsNameStands: whatever they look like, in adventure mode too, and mannequins as well.
func TestNameTagsNameStands(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Bert", 0.5, 64, 2.5)
		for _, c := range []struct {
			kind, data, tag string
			mode            Mode
			left            int32
			name            any
		}{
			{"armor_stand", "", "Anna", Survival, 1, "Anna"}, {"armor_stand", "", "Anna", Adventure, 1, "Anna"}, {"armor_stand", "", "Anna", Creative, 2, "Anna"}, {"armor_stand", "", "Anna", Spectator, 2, nil},
			{"armor_stand", "", "", Survival, 2, nil}, {"armor_stand", "Small", "Anna", Survival, 1, "Anna"}, {"armor_stand", "Marker", "Anna", Survival, 1, "Anna"}, {"armor_stand", "ShowArms", "Anna", Survival, 1, "Anna"},
			{"mannequin", "", "Anna", Survival, 1, "Anna"},
		} {
			what := fmt.Sprint(c.kind, " ", c.data, " in mode ", c.mode, " with ", c.tag)
			b.SetMode(p, c.mode)
			tag := b.stack("name_tag", 2)
			if c.tag != "" {
				tag = b.with(tag, "minecraft:custom_name", c.tag)
			}
			p.Inventory.Set(p.Held, tag)
			var more []any
			if c.data != "" {
				more = []any{c.data, int8(1)}
			}
			e := b.load(t, c.kind, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, more...)
			equal(t, what+": done", b.Interact(p, e, Touch{}), c.name != nil)
			equal(t, what+": tags that are left", p.Inventory.Get(p.Held).Count, c.left)
			var name any
			if v, ok := e.Meta[b.known.customName].(*text.Text); ok && v != nil {
				name = v.Value
			}
			equal(t, what+": name", name, c.name)
			if x, ok := e.Logic.(*Stand); ok {
				equal(t, what+": things on it", x.Gear, [gearSlots]item.Stack{})
			}
			b.exit(e, entity.Discarded)
		}
	})
}
