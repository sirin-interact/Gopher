package main

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// stack is an item as a creative client sends it.
type stack struct {
	what           string
	count          int32
	item           string
	added, removed int // more or fewer than there are
	set            []sample
	drop           []string
	id             int32 // instead of the item
}

func (s shop) pack(w *wire.Writer, x stack) {
	w.VarInt(x.count)
	if x.item == "" {
		w.VarInt(x.id)
	} else {
		w.VarInt(s.id("item", x.item))
	}
	w.VarInt(int32(len(x.set) + x.added))
	w.VarInt(int32(len(x.drop) + x.removed))
	for _, c := range x.set {
		var v wire.Writer
		s.write(&v, c.parts)
		w.VarInt(s.id("data_component_type", c.component))
		w.Bytes(v.B)
	}
	for _, c := range x.drop {
		w.VarInt(s.id("data_component_type", c))
	}
}

// stacks has whole items whose counts and components do not go together, and some with much inside.
func (s shop) stacks() (list []stack) {
	p := func(parts ...part) []part { return parts }
	add := func(x stack, format string, args ...any) {
		x.what = fmt.Sprintf(format, args...)
		list = append(list, x)
	}
	since := func(protocol int32) bool { return s.d.Version.Protocol >= protocol }
	size := int32(s.size("item"))
	for _, n := range []int32{-1 << 31, -1, 0, 1, 16, 17, 64, 65, 98, 99, 100, 101, 127, 128, 1<<31 - 1} {
		add(stack{count: n, item: "stone"}, "%d stone", n)
		add(stack{count: n, item: "diamond_sword"}, "%d swords", n)
		add(stack{count: n, item: "ender_pearl"}, "%d pearls", n)
		add(stack{count: n, item: "stone", set: []sample{{"max_stack_size", p(99)}}}, "%d stone in stacks of 99", n)
		add(stack{count: n, item: "stone", set: []sample{{"max_stack_size", p(16)}}}, "%d stone in stacks of 16", n)
		add(stack{count: n, item: "stone", drop: []string{"max_stack_size"}}, "%d stone without a size of stacks", n)
	}
	for _, id := range []int32{-1, 0, size - 1, size, size + 1, 1<<31 - 1} {
		add(stack{count: 1, id: id}, "item %d", id)
		add(stack{count: 0, id: id}, "no item %d", id)
		add(stack{count: 1, id: id, set: []sample{{"damage", p(1)}}}, "item %d with damage", id)
	}
	limited := func(n int) sample { return sample{"max_stack_size", p(n)} }
	worn := func(n int) sample { return sample{"max_damage", p(n)} }
	hurt := func(n int) sample { return sample{"damage", p(n)} }
	add(stack{count: 1, item: "stone", set: []sample{worn(5)}}, "stone that wears off")
	add(stack{count: 1, item: "stone", set: []sample{limited(1), worn(5)}}, "single stone that wears off")
	add(stack{count: 1, item: "stone", set: []sample{limited(2), worn(5)}}, "two stones that wear off")
	add(stack{count: 1, item: "stone", set: []sample{limited(2), worn(5), hurt(1)}}, "two stones that have worn off")
	add(stack{count: 1, item: "stone", set: []sample{worn(5)}, drop: []string{"max_stack_size"}}, "stone without a size that wears off")
	add(stack{count: 1, item: "diamond_sword", set: []sample{limited(1)}}, "single sword")
	add(stack{count: 1, item: "diamond_sword", set: []sample{limited(2)}}, "double sword")
	add(stack{count: 2, item: "diamond_sword", set: []sample{limited(2)}, drop: []string{"max_damage"}}, "double sword for ever")
	add(stack{count: 2, item: "diamond_sword", set: []sample{limited(2)}, drop: []string{"damage"}}, "double sword without damage")
	add(stack{count: 1, item: "diamond_sword", set: []sample{hurt(1 << 30)}}, "broken sword")
	add(stack{count: 1, item: "diamond_sword", set: []sample{hurt(5), hurt(6)}}, "damage twice")
	add(stack{count: 1, item: "diamond_sword", set: []sample{hurt(-5), hurt(6)}}, "impossible damage and then another")
	add(stack{count: 1, item: "diamond_sword", set: []sample{hurt(6), hurt(-5)}}, "damage and then impossible one")
	add(stack{count: 1, item: "diamond_sword", set: []sample{hurt(5)}, drop: []string{"damage"}}, "damage and none")
	add(stack{count: 1, item: "diamond_sword", drop: []string{"damage", "damage"}}, "no damage twice")
	add(stack{count: 1, item: "diamond_sword", drop: []string{"lore"}}, "no lore")
	for _, n := range []int{-1 << 31, -5, -1, 1, 2, 200, 70000, 1<<31 - 1} {
		add(stack{count: 1, item: "stone", added: n}, "%d components more", n)
		add(stack{count: 1, item: "stone", removed: n}, "%d components less", n)
		add(stack{count: 1, item: "stone", removed: n, drop: []string{"damage"}}, "%d components less than there are", n)
	}
	template := func(item string, n int, rest ...part) []part {
		if len(rest) == 0 {
			rest = p(0, 0)
		}
		if since(775) {
			return append(p(entry{"item", item}, n), rest...)
		}
		return append(p(n, entry{"item", item}), rest...)
	}
	slot := func(x []part) []part {
		if since(775) {
			return append(p(true), x...)
		}
		return x
	}
	kind := func(name string) entry { return entry{"data_component_type", name} }
	for _, holder := range []string{"bundle_contents", "container", "charged_projectiles", "use_remainder"} {
		inside := func(x []part) []sample {
			switch holder {
			case "container":
				return []sample{{holder, p(one(slot(x)...))}}
			case "use_remainder":
				return []sample{{holder, x}}
			}
			return []sample{{holder, p(one(x...))}}
		}
		for _, n := range []int{1, 2, 16, 17, 64, 65, 99, 100} {
			add(stack{count: 1, item: "stone", set: inside(template("stone", n))}, "%s with %d stone", holder, n)
			add(stack{count: 1, item: "stone", set: inside(template("diamond_sword", n))}, "%s with %d swords", holder, n)
			add(stack{count: 1, item: "stone", set: inside(template("stone", n, 1, 0, kind("max_stack_size"), 99))}, "%s with %d stone in stacks of 99", holder, n)
			add(stack{count: 1, item: "stone", set: inside(template("stone", n, 0, 1, kind("max_stack_size")))}, "%s with %d stone without a size of stacks", holder, n)
		}
		add(stack{count: 1, item: "stone", set: inside(template("stone", 1, 1, 0, kind("max_damage"), 5))}, "%s with stone that wears off", holder)
		add(stack{count: 1, item: "stone", set: inside(template("stone", 1, 2, 0, kind("damage"), 5, kind("damage"), 6))}, "%s with damage twice", holder)
		add(stack{count: 1, item: "stone", set: inside(template("stone", 1, 1, 1, kind("damage"), 5, kind("damage")))}, "%s with damage and none", holder)
		add(stack{count: 1, item: "stone", set: inside(template("stone", 1, 0, 2, kind("damage"), kind("damage")))}, "%s with no damage twice", holder)
		add(stack{count: 1, item: "stone", set: inside(template("air", 1))}, "%s with air", holder)
		for _, depth := range []int{1, 2, 8, 15, 16, 17, 31, 32, 33, 62, 63, 64, 65, 66, 100, 127, 128, 200, 255, 256, 257, 300} {
			x := template("stone", 1)
			for range depth - 1 {
				inner := x
				switch holder {
				case "container":
					inner = append(p(1), slot(x)...)
				case "use_remainder":
				default:
					inner = append(p(1), x...)
				}
				x = template("stone", 1, append(p(1, 0, kind(holder)), inner...)...)
			}
			add(stack{count: 1, item: "stone", set: inside(x)}, "%s %d deep", holder, depth)
		}
	}
	effect := func(n int) []part {
		x := p(entry{"mob_effect", "speed"})
		for range n - 1 {
			x = append(x, 1, 600, false, true, true, true)
		}
		return append(x, 1, 600, false, true, true, false)
	}
	for _, depth := range []int{1, 2, 10, 62, 63, 64, 65, 66, 100, 200, 400, 500, 511, 512, 513, 600, 1000, 2000} {
		add(stack{count: 1, item: "stone", set: []sample{{"potion_contents", p(false, false, one(effect(depth)...), false)}}}, "effects %d deep", depth)
		add(stack{count: 1, item: "stone", set: []sample{{"custom_data", p(raw(nested(depth)))}}}, "compounds %d deep", depth)
		named := func(what string, wrap func(any) any) {
			v := any("b")
			for range depth - 1 {
				v = wrap(v)
			}
			add(stack{count: 1, item: "stone", set: []sample{{"custom_name", p(built{v})}}}, "%s %d deep", what, depth)
		}
		list := func(v any) *nbt.List { k, _ := nbt.KindOf(v); return nbt.NewList(k, v) }
		named("texts", func(v any) any { return compound("text", "a", "extra", list(v)) })
		named("hints", func(v any) any {
			return compound("text", "a", "hover_event", compound("action", "show_text", "value", v))
		})
		named("lists of texts", func(v any) any { return list(v) })
		named("arguments", func(v any) any { return compound("translate", "a", "with", list(v)) })
	}
	for _, n := range []int{1000, 250_000, 2_000_000, 2_097_000, 2_097_100, 2_097_152, 2_200_000} {
		b := append([]byte{10, 7, 0, 1, 'a', byte(n / 2 >> 24), byte(n / 2 >> 16), byte(n / 2 >> 8), byte(n / 2)}, make([]byte, n/2+1)...)
		add(stack{count: 1, item: "stone", set: []sample{{"custom_data", p(raw(b))}}}, "%d bytes in an array", n/2)
		k := n / 40
		b = append([]byte{10, 9, 0, 1, 'a', 8, byte(k >> 24), byte(k >> 16), byte(k >> 8), byte(k)}, make([]byte, 2*k+1)...)
		add(stack{count: 1, item: "stone", set: []sample{{"custom_data", p(raw(b))}}}, "%d empty strings", k)
	}
	return list
}

// nested returns a compound with others inside.
func nested(depth int) []byte {
	b := []byte{10}
	for range depth - 1 {
		b = append(b, 10, 0, 1, 'a')
	}
	return append(b, make([]byte, depth)...)
}
