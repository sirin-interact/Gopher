package cmds

import (
	"cmp"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// wrap returns a copy of t that can take a style.
func wrap(t text.Text) *nbt.Compound {
	switch v := t.Value.(type) {
	case string:
		return nbt.NewCompound().Put("text", v)
	case *nbt.Compound:
		return v.Clone()
	}
	c, _ := command.Join(t).Value.(*nbt.Compound)
	return c
}

// sameText compares texts, for which it does not matter whether a plain one is written as a compound.
func sameText(a, b text.Text) bool { return nbt.Equal(wrap(a), wrap(b)) }

func styled(t text.Text, color string, italic bool) text.Text {
	c := wrap(t).Put("color", color)
	if italic {
		c.PutBool("italic", true)
	}
	return text.Text{Value: c}
}

// labelFor makes a text for what is told to src. It is empty when nobody will read it, because functions run in every tick and
// may be about hundreds of beings. A trace has the failures also of who hears nothing.
func labelFor[T any](c *Commands, src *Source, label func(T) text.Text, of T) text.Text {
	if src.mute && c.trace == nil {
		return text.Text{}
	}
	return label(of)
}

// nameOf is the name of an entity with what the client shows when the mouse is over it.
func (c *Commands) nameOf(e *entity.Entity) text.Text {
	kind := c.env.Data.Entities[e.Type].Key
	name := wrap(c.decorated(e))
	insertion := entity.UUID(e.UUID).String()
	if p, ok := c.env.Players.Of(e); ok {
		insertion = p.Login()
		name.Put("click_event", nbt.NewCompound().Put("action", "suggest_command").Put("command", "/tell "+insertion+" "))
	}
	hover := nbt.NewCompound().Put("action", "show_entity").Put("id", string(kind)).Put("uuid", entity.UUID(e.UUID).Ints()).Put("name", c.plainName(e).Value)
	return text.Text{Value: name.Put("insertion", insertion).Put("hover_event", hover)}
}

// nameFor is nameOf for what is told to src.
func (c *Commands) nameFor(src *Source, e *entity.Entity) text.Text {
	return labelFor(c, src, c.nameOf, e)
}

// decorated is the name of an entity with what its team adds. Players have it anyway.
func (c *Commands) decorated(e *entity.Entity) text.Text {
	if p, ok := c.env.Players.Of(e); ok {
		return p.Name()
	}
	return c.teamed(e, c.plainName(e))
}

func (c *Commands) teamed(e *entity.Entity, name text.Text) text.Text {
	if c.env.Scoreboard != nil {
		if t := c.board().Team(c.env.Entities.Team(e)); t != nil {
			return t.Decorate(name)
		}
	}
	return name
}

func (c *Commands) plainName(e *entity.Entity) text.Text {
	if p, ok := c.env.Players.Of(e); ok {
		return text.Plain(p.Login())
	}
	if name, ok := c.env.Entities.CustomName(e); ok {
		return name
	}
	if c.env.Slots != nil && c.env.Data.Entities[e.Type].Key == "minecraft:item" {
		if s, ok := c.env.Slots.Slot(e, 0); ok {
			return c.givenName(s)
		}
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
	if t, ok := c.named("custom_name")(s); ok {
		return t
	}
	return c.givenName(s)
}

// givenName is the name of a stack without the one that a player gave it.
func (c *Commands) givenName(s item.Stack) text.Text {
	for _, given := range [...]func(item.Stack) (text.Text, bool){c.filledName, c.named("item_name")} {
		if t, ok := given(s); ok {
			return t
		}
	}
	it := c.env.Data.Items[s.Item].Key
	name := command.DescriptionKey("item", it)
	if !c.env.Lang.Has(name) { // most items that place a block have only the name of the block
		name = command.DescriptionKey("block", it)
	}
	return command.Translate(name)
}

func (c *Commands) named(component string) func(item.Stack) (text.Text, bool) {
	return func(s item.Stack) (text.Text, bool) {
		switch v, _ := c.component(s, component); v.(type) {
		case string, *nbt.Compound, *nbt.List:
			return text.Text{Value: v}, true
		}
		return text.Text{}, false
	}
}

// filledName is the name of a stack that is called after what is in it, such as a potion.
func (c *Commands) filledName(s item.Stack) (text.Text, bool) {
	// part returns a field of a component, which has a shorter spelling when it has no other field.
	part := func(component, field string) string {
		switch v, _ := c.component(s, component); v := v.(type) {
		case string:
			return v
		case *nbt.Compound:
			if inner, ok := v.Compound(field); ok {
				v, field = inner, "raw"
			}
			word, _ := v.String(field)
			return word
		}
		return ""
	}
	if title := part("written_book_content", "title"); title != "" {
		return text.Plain(title), true
	}
	it := c.env.Data.Items[s.Item].Key
	name, with := command.DescriptionKey("item", it), []any(nil)
	switch it {
	case "minecraft:potion", "minecraft:splash_potion", "minecraft:lingering_potion", "minecraft:tipped_arrow":
		kind := strings.TrimPrefix(part("potion_contents", "potion"), "minecraft:")
		kind = strings.TrimPrefix(strings.TrimPrefix(kind, "long_"), "strong_")
		name += ".effect." + cmp.Or(part("potion_contents", "custom_name"), kind, "empty")
	case "minecraft:shield":
		name += "." + part("base_color", "")
	case "minecraft:compass":
		if _, ok := c.component(s, "lodestone_tracker"); ok {
			name = "item.minecraft.lodestone_compass"
		}
	case "minecraft:player_head":
		if owner := part("profile", "name"); owner != "" {
			name, with = "block.minecraft.player_head.named", []any{owner}
		}
	default:
		return text.Text{}, false
	}
	return command.Translate(name, with...), c.env.Lang.Has(name)
}

var (
	rarityColors = map[string]string{"common": "white", "uncommon": "yellow", "rare": "aqua", "epic": "light_purple"}
	// enchantedRarity is what enchantments make of the others.
	enchantedRarity = map[string]string{"common": "rare", "uncommon": "rare", "rare": "epic"}
)

// itemLabel is the name of a stack in brackets, in the colour of its rarity.
func (c *Commands) itemLabel(s item.Stack) text.Text {
	if s.Empty() {
		return command.Translate("chat.square_brackets", command.Translate("block.minecraft.air"))
	}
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
