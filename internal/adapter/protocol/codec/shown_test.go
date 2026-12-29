package codec

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// TestOthersGetLightItems: a box of long books must not reach everybody around it.
func TestOthersGetLightItems(t *testing.T) {
	eachRelease(t, func(t *testing.T, r release, c *Codec) {
		box := func(words int) item.Stack {
			slots := nbt.NewList(nbt.CompoundKind)
			for i := range int32(27) {
				named := nbt.NewCompound().Put("minecraft:custom_name", strings.Repeat("word ", words))
				slots.Append(nbt.NewCompound().Put("slot", i).Put("item", nbt.NewCompound().Put("id", "minecraft:stone").Put("count", int32(1)).Put("components", named)))
			}
			return item.Stack{Item: c.data.ID(items, "minecraft:shulker_box"), Count: 1, Patch: &item.Patch{Set: []item.Value{{Type: c.data.ID(componentTypes, "minecraft:container"), Data: slots}}}}
		}
		size := func(s item.Stack, write func(*Encoder, item.Stack)) int {
			b, err := encoded(c, func(e *Encoder) { write(e, s) })
			if err != nil {
				t.Fatal(err)
			}
			return len(b)
		}
		if small := box(5); size(small, (*Encoder).Shown) != size(small, (*Encoder).Item) {
			t.Error("a small box has lost something")
		}
		large := box(500)
		if got := size(large, (*Encoder).Shown); got > 300 || got < 27 {
			t.Errorf("others get %d bytes of %d", got, size(large, (*Encoder).Item))
		}
		c.bags = nil // as the settings say
		if size(large, (*Encoder).Shown) != size(large, (*Encoder).Item) {
			t.Error("the settings do not count")
		}
	})
}
