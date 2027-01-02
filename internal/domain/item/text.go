package item

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// content is a kind of text, by the field that says what is shown.
type content struct {
	kind, field string
	others      []string
}

var (
	contents = [...]content{{"text", "text", nil}, {"translatable", "translate", []string{"fallback", "with"}}, {"keybind", "keybind", nil}}
	foreign  = [...]string{"score", "selector", "nbt", "sprite", "player"} // the fields of the kinds that have no shape here
	styles   = [...]string{
		"bold", "italic", "underlined", "strikethrough", "obfuscated", "extra", "color", "shadow_color", "insertion", "font", "click_event", "hover_event",
	}
)

var textColors = map[string]string{
	"black": "#000000", "dark_blue": "#0000AA", "dark_green": "#00AA00", "dark_aqua": "#00AAAA", "dark_red": "#AA0000", "dark_purple": "#AA00AA",
	"gold": "#FFAA00", "gray": "#AAAAAA", "dark_gray": "#555555", "blue": "#5555FF", "green": "#55FF55", "aqua": "#55FFFF", "red": "#FF5555",
	"light_purple": "#FF55FF", "yellow": "#FFFF55", "white": "#FFFFFF",
}

// chatText is the text of a chat message. A text with anything else in it, such as a selector, has no shape here.
var chatText = textShape()

// Text returns a text as it is saved. It is false for one that has no shape.
func Text(v any) (any, bool) {
	_, saved, ok := chatText(v, true)
	return saved, ok
}

// Foreign reports whether a text, or a part of it, shows something that has no shape here.
func Foreign(v any) bool {
	if c, ok := v.(*nbt.Compound); ok {
		if contentOf(c) == nil && slices.ContainsFunc(foreign[:], c.Has) {
			return true
		}
		hover, _ := c.Compound("hover_event")
		if action, _ := hover.String("action"); action == "show_item" || action == "show_entity" {
			return true
		}
		return slices.ContainsFunc([]string{"extra", "with"}, func(name string) bool { x, _ := c.Get(name); return Foreign(x) })
	}
	for i := range Length(v) {
		if Foreign(Element(v, i)) {
			return true
		}
	}
	return false
}

// Tidied is Text for all texts, also for those that have no shape here. It is false for what is no text.
func Tidied(v any) (any, bool) {
	if saved, ok := Text(v); ok {
		return saved, true
	}
	if !Foreign(v) {
		return nil, false
	}
	return tidied(v), true
}

// tidied writes a text in the form in which it is saved, whatever it shows: a list as its first text with the others behind it, and plain words
// as a string.
func tidied(v any) any {
	if Length(v) >= 0 {
		whole, ok := joined(v)
		if !ok {
			return v
		}
		v = whole
	}
	c, ok := v.(*nbt.Compound)
	if !ok {
		return v
	}
	if s, plain := c.String("text"); plain && c.Len() == 1 {
		return s
	}
	c = c.Copy()
	for _, name := range [...]string{"extra", "with"} {
		if list, ok := c.Get(name); ok && Length(list) > 0 {
			parts := make([]any, Length(list))
			for i := range parts {
				parts[i] = tidied(Element(list, i))
			}
			c.Put(name, Pack(parts))
		}
	}
	return c
}

// contentOf returns what a text shows. Without a type it is the first one that is there. It is nil when there is none.
func contentOf(c *nbt.Compound) *content {
	kind, typed := c.String("type")
	for i := range contents {
		x := &contents[i]
		if _, there := c.String(x.field); there && (!typed || kind == x.kind) {
			return x
		}
	}
	return nil
}

// joined makes one text of a list: the others follow the first one.
func joined(v any) (any, bool) {
	n := Length(v)
	if n < 1 {
		return nil, false
	}
	first := Element(v, 0)
	if Length(first) >= 0 {
		var ok bool
		if first, ok = joined(first); !ok {
			return nil, false
		}
	}
	if n == 1 {
		return first, true
	}
	whole, ok := first.(*nbt.Compound)
	if s, plain := first.(string); plain {
		whole, ok = nbt.NewCompound().Put("text", s), true
	}
	if !ok {
		return nil, false
	}
	whole = whole.Copy()
	var parts []any
	if extra, has := whole.Get("extra"); has {
		if Length(extra) < 1 {
			return nil, false
		}
		for i := range Length(extra) {
			parts = append(parts, Element(extra, i))
		}
	}
	for i := 1; i < n; i++ {
		parts = append(parts, Element(v, i))
	}
	return whole.Put("extra", Pack(parts)), true
}

func readTextColor(v any) (string, bool) {
	s, _ := v.(string)
	if hex, ok := strings.CutPrefix(s, "#"); ok {
		n, err := strconv.ParseUint(hex, 16, 24)
		return fmt.Sprintf("#%06X", n), err == nil
	}
	_, ok := textColors[s]
	return s, ok
}

func textShape() shape {
	var styled shape
	text := func(v any, keep bool) (uint32, any, bool) {
		if Length(v) >= 0 {
			var ok bool
			if v, ok = joined(v); !ok {
				return 0, nil, false
			}
		}
		c, ok := v.(*nbt.Compound)
		if !ok {
			return stringShape(v, keep)
		}
		shown := contentOf(c)
		if shown == nil {
			return 0, nil, false
		}
		s, _ := c.String(shown.field)
		known := nbt.NewCompound().Put(shown.field, s)
		for name, x := range c.All() {
			if slices.Contains(styles[:], name) || slices.Contains(shown.others, name) {
				known.Put(name, x)
			}
		}
		if known.Len() == 1 && known.Has("text") {
			return stringShape(s, keep)
		}
		return styled(known, keep)
	}
	flags := func(names ...string) []field {
		out := make([]field, len(names))
		for i, name := range names {
			out[i] = optional(name, boolShape)
		}
		return out
	}
	click := record(
		required("action", stringShape), optional("url", stringShape), optional("command", stringShape), optional("page", intShape),
		optional("value", stringShape), optional("path", stringShape),
	)
	argument := either(text, func(v any, keep bool) (uint32, any, bool) {
		if _, ok := nbt.AsFloat64(v); !ok {
			return 0, nil, false
		}
		return nbtShape(v, keep)
	})
	parts := listOf(text)
	styled = record(append(flags(styles[:5]...),
		optional("text", stringShape), optional("translate", stringShape), optional("fallback", stringShape), unless("with", listOf(argument), &nbt.List{}),
		optional("keybind", stringShape), optional("color", leaf(readTextColor, hashString)), optional("shadow_color", colorShape),
		optional("extra", func(v any, keep bool) (uint32, any, bool) {
			if Length(v) < 1 {
				return 0, nil, false
			}
			return parts(v, keep)
		}),
		optional("insertion", stringShape), optional("font", nameShape), optional("click_event", click),
		optional("hover_event", oneAction("show_text", record(required("action", stringShape), required("value", text)))),
	)...)
	return text
}

// oneAction accepts only events with the given action.
func oneAction(action string, s shape) shape {
	return func(v any, keep bool) (uint32, any, bool) {
		if c, _ := v.(*nbt.Compound); c == nil {
			return 0, nil, false
		} else if name, _ := c.String("action"); name != action {
			return 0, nil, false
		}
		return s(v, keep)
	}
}

// Alike reports whether two values of a component mean the same. A named color is the same as its number.
func Alike(kind key.Key, a, b any) bool {
	if equalData(a, b) {
		return true
	}
	switch kind {
	case "minecraft:custom_name", "minecraft:item_name", "minecraft:lore", "minecraft:written_book_content":
		return AlikeText(a, b)
	}
	return false
}

// AlikeText is Alike for texts and what is made of them.
func AlikeText(a, b any) bool { return nbt.Equal(numbered(a), numbered(b)) }

// numbered puts numbers in the place of the names of colors.
func numbered(v any) any {
	switch v := v.(type) {
	case *nbt.List:
		l := &nbt.List{Kind: v.Kind, Items: make([]any, v.Len())}
		for i, x := range v.Items {
			l.Items[i] = numbered(x)
		}
		return l
	case *nbt.Compound:
		c := nbt.NewCompound()
		for name, x := range v.All() {
			if s, _ := x.(string); name == "color" && textColors[s] != "" {
				x = textColors[s]
			}
			c.Put(name, numbered(x))
		}
		return c
	}
	return v
}
