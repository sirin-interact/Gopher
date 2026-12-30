package cmds

import (
	"cmp"
	"encoding/binary"
	"encoding/hex"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// wrap returns a compound around t that can take a style.
func wrap(t text.Text) *nbt.Compound {
	c, _ := command.Join(t).Value.(*nbt.Compound)
	return c
}

func styled(t text.Text, color string, italic bool) text.Text {
	c := wrap(t).Put("color", color)
	if italic {
		c.PutBool("italic", true)
	}
	return text.Text{Value: c}
}

func formatUUID(id [16]byte) string {
	h := hex.EncodeToString(id[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func uuidTag(id [16]byte) []int32 {
	v := make([]int32, 4)
	for i := range v {
		v[i] = int32(binary.BigEndian.Uint32(id[4*i:]))
	}
	return v
}

// nameOf is the name of an entity with what the client shows when the mouse is over it.
func (c *Commands) nameOf(e *entity.Entity) text.Text {
	kind := c.env.Data.Entities[e.Type].Key
	name := wrap(c.decorated(e))
	insertion := formatUUID(e.UUID)
	if p, ok := c.env.Players.Of(e); ok {
		insertion = p.Login()
		name.Put("click_event", nbt.NewCompound().Put("action", "suggest_command").Put("command", "/tell "+insertion+" "))
	}
	hover := nbt.NewCompound().Put("action", "show_entity").Put("id", string(kind)).Put("uuid", uuidTag(e.UUID)).Put("name", c.plainName(e).Value)
	return text.Text{Value: name.Put("insertion", insertion).Put("hover_event", hover)}
}

// decorated is the name of an entity with what its team adds. Players have it anyway.
func (c *Commands) decorated(e *entity.Entity) text.Text {
	name := c.plainName(e)
	if _, player := c.env.Players.Of(e); !player && c.env.Scoreboard != nil {
		if t := c.board().Team(c.env.Entities.Team(e)); t != nil {
			return t.Decorate(name)
		}
	}
	return name
}

func (c *Commands) plainName(e *entity.Entity) text.Text {
	if p, ok := c.env.Players.Of(e); ok {
		return p.Name()
	}
	if name, ok := c.env.Entities.CustomName(e); ok {
		return name
	}
	return c.env.Entities.TypeName(e)
}

func (c *Commands) kindName(kind registry.ID) text.Text {
	return command.Translate(command.DescriptionKey("entity", c.env.Data.Entities[kind].Key))
}

func (c *Commands) component(s item.Stack, name string) (any, bool) {
	id := c.id("minecraft:data_component_type", key.MC(name))
	if id == registry.None {
		return nil, false
	}
	return c.env.Components.Get(s, id)
}

func (c *Commands) itemName(s item.Stack) text.Text {
	for _, name := range [...]string{"custom_name", "item_name"} {
		switch v, _ := c.component(s, name); v.(type) {
		case string, *nbt.Compound, *nbt.List:
			return text.Text{Value: v}
		}
	}
	it := c.env.Data.Items[s.Item].Key
	name := command.DescriptionKey("item", it)
	if !c.env.Lang.Has(name) { // most items that place a block have only the name of the block
		name = command.DescriptionKey("block", it)
	}
	return command.Translate(name)
}

var (
	rarityColors = map[string]string{"common": "white", "uncommon": "yellow", "rare": "aqua", "epic": "light_purple"}
	// enchantedRarity is what enchantments make of the others.
	enchantedRarity = map[string]string{"common": "rare", "uncommon": "rare", "rare": "epic"}
)

// itemLabel is the name of a stack in brackets, in the colour of its rarity.
func (c *Commands) itemLabel(s item.Stack) text.Text {
	name := c.itemName(s)
	if _, own := c.component(s, "custom_name"); own {
		name = text.Text{Value: wrap(name).PutBool("italic", true)}
	}
	label := wrap(command.Translate("chat.square_brackets", name))
	v, _ := c.component(s, "rarity")
	rarity, ok := v.(string)
	if !ok {
		rarity = "common"
	}
	v, _ = c.component(s, "enchantments")
	if on, ok := v.(interface{ Len() int }); ok && on.Len() > 0 {
		rarity = cmp.Or(enchantedRarity[rarity], rarity)
	}
	label.Put("color", cmp.Or(rarityColors[rarity], "white"))
	hover := nbt.NewCompound().Put("action", "show_item").Put("id", string(c.env.Data.Items[s.Item].Key)).Put("count", s.Count)
	return text.Text{Value: label.Put("hover_event", hover)}
}
