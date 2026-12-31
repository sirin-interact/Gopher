package item

import (
	"cmp"
	"unicode/utf16"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// TextLimits says how many characters the texts of an item may have, counted in UTF-16 units. 0 stands for the usual number.
type TextLimits struct {
	Author, Page, Title int // of books
	Name, Line          int // a line of lore
}

// UsualTexts are the defaults of Paper.
var UsualTexts = TextLimits{Author: 8192, Page: 16384, Title: 8192, Name: 8192, Line: 8192}

// longestKey is more than the name of any translation has. What is longer is only there to be shown as it is.
const longestKey = 256

// Shorten cuts the texts that are too long in an item and in the items inside of it.
func (c *Catalog) Shorten(s Stack, l TextLimits) Stack {
	if s.Empty() || s.Patch == nil {
		return s
	}
	for _, v := range s.Patch.Set {
		if data, cut := l.component(c.Name(componentRegistry, v.Type), v.Data); cut {
			s = c.With(s, v.Type, c.Exact(v.Type, data))
		}
	}
	return s
}

// ShortName cuts a name without formatting.
func (l TextLimits) ShortName(name string) string {
	b := budget(cmp.Or(l.Name, UsualTexts.Name))
	return b.take(name)
}

// ShortBook cuts the content of a book that is written or signed.
func (l TextLimits) ShortBook(content any) any {
	content, _ = l.component("minecraft:written_book_content", content)
	return content
}

// An edit returns what replaces a value, and whether that is something else.
type edit func(any) (any, bool)

func (l TextLimits) component(name key.Key, v any) (any, bool) {
	switch name {
	case "minecraft:custom_name", "minecraft:item_name":
		return upTo(l.Name, UsualTexts.Name)(v)
	case "minecraft:lore":
		return each(v, upTo(l.Line, UsualTexts.Line))
	case "minecraft:writable_book_content", "minecraft:written_book_content":
		return fields(v, map[string]edit{
			"author": upTo(l.Author, UsualTexts.Author), "title": filtered(upTo(l.Title, UsualTexts.Title)),
			"pages": func(v any) (any, bool) { return each(v, filtered(upTo(l.Page, UsualTexts.Page))) },
		})
	case "minecraft:container", "minecraft:bundle_contents", "minecraft:charged_projectiles", "minecraft:use_remainder", "minecraft:sulfur_cube_content",
		"minecraft:block_entity_data", "minecraft:entity_data", "minecraft:bees":
		return l.inside(v)
	}
	return v, false
}

// inside looks for items in saved data.
func (l TextLimits) inside(v any) (any, bool) {
	c, ok := v.(*nbt.Compound)
	if !ok {
		return each(v, l.inside)
	}
	edits := map[string]edit{}
	for name := range c.All() {
		edits[name] = l.inside
	}
	edits["components"] = func(v any) (any, bool) {
		components, ok := v.(*nbt.Compound)
		if !ok {
			return v, false
		}
		own := map[string]edit{}
		for name := range components.All() {
			own[name] = func(v any) (any, bool) { return l.component(key.Key(Canonical(name)), v) }
		}
		return fields(v, own)
	}
	return fields(v, edits)
}

func fields(v any, edits map[string]edit) (any, bool) {
	c, ok := v.(*nbt.Compound)
	if !ok {
		return v, false
	}
	out := c
	for name, f := range edits {
		if old, ok := c.Get(name); ok {
			if now, cut := f(old); cut {
				out = with(out, c, name, now)
			}
		}
	}
	return out, out != c
}

// with sets a field of out, which is a copy of c from the first change on.
func with(out, c *nbt.Compound, name string, v any) *nbt.Compound {
	if out == c {
		out = c.Copy()
	}
	return out.Put(name, v)
}

func each(v any, f edit) (any, bool) {
	list, ok := v.(*nbt.List)
	if !ok {
		return v, false
	}
	items, changed := make([]any, list.Len()), false
	for i := range items {
		now, cut := f(Element(list, i))
		items[i], changed = now, changed || cut
	}
	if !changed {
		return v, false
	}
	return Pack(items), true
}

// filtered edits both versions of a text that may have a censored one.
func filtered(f edit) edit {
	return func(v any) (any, bool) {
		if c, ok := v.(*nbt.Compound); ok && c.Has("raw") {
			return fields(v, map[string]edit{"raw": f, "filtered": f})
		}
		return f(v)
	}
}

func upTo(limit, usual int) edit {
	return func(v any) (any, bool) {
		b := budget(cmp.Or(limit, usual))
		return b.cut(v)
	}
}

// budget is how many characters a text may still have.
type budget int

func (b *budget) take(s string) string {
	for i, r := range s {
		n := budget(utf16.RuneLen(r))
		if n > *b {
			*b = 0
			return s[:i]
		}
		*b -= n
	}
	return s
}

// cut shortens a chat text and keeps its styles. Nothing is left for what follows the first change.
func (b *budget) cut(v any) (any, bool) {
	switch v := v.(type) {
	case string:
		short := b.take(v)
		return short, len(short) < len(v)
	case *nbt.List:
		for i := range v.Items {
			if last, cut := b.cut(Element(v, i)); cut {
				items := make([]any, i, i+1)
				for j := range items {
					items[j] = Element(v, j)
				}
				return Pack(append(items, last)), true
			}
		}
	case *nbt.Compound:
		out := v
		for _, name := range [...]string{"text", "translate", "keybind", "selector", "score", "fallback", "with", "extra"} {
			part, ok := v.Get(name)
			if !ok {
				continue
			}
			switch name {
			case "translate", "keybind":
				if b.whole(part) {
					continue
				}
			case "selector", "score":
				if !b.whole(part) { // a part of it could be invalid
					*b = 0
					out = with(out, v, "text", "")
					out.Delete(name)
				}
				continue
			}
			short, cut := b.cut(part)
			if !cut {
				continue
			}
			if n := Length(part); name == "with" && n >= 0 {
				short = padded(short, n)
			}
			out = with(out, v, name, short)
		}
		return out, out != v
	}
	return v, false
}

// whole takes a key or the words of a score that may stay as they are. Short ones may go beyond the limit, but nothing may follow them then.
func (b *budget) whole(v any) bool {
	n := 0
	switch v := v.(type) {
	case string:
		n = len(v)
	case *nbt.Compound:
		for _, x := range v.All() {
			word, _ := x.(string)
			n += len(word)
		}
	}
	if n > int(*b) && (n > longestKey || *b == 0) {
		return false
	}
	*b = max(*b-budget(n), 0)
	return true
}

// padded keeps the number of arguments, without which a translation shows only its name.
func padded(list any, n int) any {
	items := make([]any, n)
	for i := range items {
		items[i] = ""
		if i < Length(list) {
			items[i] = Element(list, i)
		}
	}
	return Pack(items)
}
