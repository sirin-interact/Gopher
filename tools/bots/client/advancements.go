package client

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

const longestName = 1 << 15

func (b *Bot) onAdvancements(r *layout.Reader) error {
	if r.Bool() || b.advancements == nil {
		b.advancements = map[string]bool{}
	}
	var added []string
	for range r.VarInt() {
		added = append(added, r.String(longestName))
		r.SkipAdvancement()
	}
	for range r.VarInt() {
		delete(b.advancements, r.String(longestName))
	}
	for _, name := range added {
		b.advancements[name] = true
	}
	var met []string
	for range r.VarInt() {
		name, some := r.String(longestName), false
		for range r.VarInt() {
			if r.String(longestName); r.Bool() {
				r.I64()
				some = true
			}
		}
		if some {
			met = append(met, name)
		}
	}
	if r.Bool() {
		b.popped = append(b.popped, met...)
	}
	return nil
}

// Advancements returns the names of those that the client knows, in order, and of those that have popped up so far.
func (b *Bot) Advancements() (known, popped []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for name := range b.advancements {
		known = append(known, name)
	}
	slices.Sort(known)
	return known, slices.Clone(b.popped)
}

// Draft writes into the book in a slot of the hotbar.
func (b *Bot) Draft(slot int32, pages ...string) error {
	return b.act(func() error {
		b.send("edit_book", func(w *wire.Writer) {
			w.VarInt(slot)
			w.VarInt(int32(len(pages)))
			for _, page := range pages {
				w.String(page)
			}
			w.Bool(false)
		})
		return nil
	})
}

// OpenRecipes shows or hides the recipe book of a kind of window: 0 crafting, 1 furnace, 2 blast furnace, 3 smoker.
func (b *Bot) OpenRecipes(book int32, open, filtering bool) error {
	return b.act(func() error {
		b.send("recipe_book_change_settings", func(w *wire.Writer) {
			w.VarInt(book)
			w.Bool(open)
			w.Bool(filtering)
		})
		return nil
	})
}
