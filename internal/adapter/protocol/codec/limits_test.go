package codec

import (
	"encoding/hex"
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// wired writes VarInts, floats, booleans and strings one after the other.
func wired(parts ...any) []byte {
	var w wire.Writer
	for _, p := range parts {
		switch p := p.(type) {
		case int:
			w.VarInt(int32(p))
		case float64:
			w.F32(float32(p))
		case bool:
			w.Bool(p)
		case string:
			w.String(p)
		}
	}
	return w.B
}

var nan, inf, least = math.NaN(), math.Inf(1), float64(math.SmallestNonzeroFloat32)

// limits has numbers that the game takes from clients in creative mode, and numbers for which it ends the connection.
var limits = []struct {
	component   string
	first, last int32
	sample      func(x any) []byte
	fine, wrong []any
}{
	{"max_stack_size", 774, 779, func(x any) []byte { return wired(x) }, []any{1, 99}, []any{-1, 0, 100}},
	{"max_damage", 774, 779, func(x any) []byte { return wired(x) }, []any{1, math.MaxInt32}, []any{-1, 0}},
	{"damage", 774, 779, func(x any) []byte { return wired(x) }, []any{0, math.MaxInt32}, []any{-1, math.MinInt32}},
	{"repair_cost", 774, 779, func(x any) []byte { return wired(x) }, []any{0}, []any{-1}},
	{"use_effects", 774, 779, func(x any) []byte { return wired(true, true, x) }, []any{0.0, 1.0}, []any{math.Copysign(0, -1), 1.01, nan}},
	{"minimum_attack_charge", 774, 779, func(x any) []byte { return wired(x) }, []any{0.0, 1.0}, []any{-0.1, 1.01, nan}},
	{"enchantments", 774, 779, func(x any) []byte { return wired(1, 0, x) }, []any{1, 255}, []any{-1, 0, 256}},
	{"stored_enchantments", 774, 779, func(x any) []byte { return wired(1, 0, x) }, []any{1, 255}, []any{-1, 0, 256}},
	{"food", 774, 779, func(x any) []byte { return wired(x, -5.0, true) }, []any{0}, []any{-1}},
	{"villager_food", 777, 779, func(x any) []byte { return wired(x) }, []any{1}, []any{0}},
	{"consumable", 774, 777, func(x any) []byte { return wired(x, 1, 1, true, 0) }, []any{0.0, 1e30}, []any{-1.0, nan, inf}},
	{"consumable", 779, 779, func(x any) []byte { return wired(x, 1, false, true, 0) }, []any{0.0, 1e30}, []any{-1.0, nan, inf}},
	{"death_protection", 774, 779, func(x any) []byte { return wired(1, 0, 0, x) }, []any{0.0, 1.0}, []any{-1.0, 1.5, nan}},
	{"death_protection", 774, 776, func(x any) []byte { return wired(1, 3, x) }, []any{least, 1e30}, []any{-1.0, 0.0, nan, inf}},
	{"death_protection", 777, 779, func(x any) []byte { return wired(1, 3, x, true) }, []any{least, 1e30}, []any{-1.0, 0.0, nan, inf}},
	{"use_cooldown", 774, 779, func(x any) []byte { return wired(x, false) }, []any{least, 1e30}, []any{-1.0, 0.0, nan, inf}},
	{"tool", 774, 779, func(x any) []byte { return wired(1, 2, 1, true, x, false, 1.0, 1, true) }, []any{least}, []any{0.0, nan}},
	{"tool", 774, 779, func(x any) []byte { return wired(0, -3.0, x, true) }, []any{0}, []any{-1}},
	{"weapon", 774, 779, func(x any) []byte { return wired(x, 0.0) }, []any{0}, []any{-1}},
	{"weapon", 774, 779, func(x any) []byte { return wired(1, x) }, []any{0.0}, []any{-0.1}},
	{"attack_range", 774, 779, func(x any) []byte { return wired(x, 3.0, 0.0, 5.0, 0.3, 1.0) }, []any{0.0, 64.0}, []any{-0.1, 64.1}},
	{"attack_range", 774, 779, func(x any) []byte { return wired(0.0, x, 0.0, 5.0, 0.3, 1.0) }, []any{0.0, 64.0}, []any{-0.1, 64.1}},
	{"attack_range", 774, 779, func(x any) []byte { return wired(0.0, 3.0, x, 5.0, 0.3, 1.0) }, []any{0.0, 64.0}, []any{-0.1, 64.1}},
	{"attack_range", 774, 779, func(x any) []byte { return wired(0.0, 3.0, 0.0, x, 0.3, 1.0) }, []any{0.0, 64.0}, []any{-0.1, 64.1}},
	{"attack_range", 774, 779, func(x any) []byte { return wired(0.0, 3.0, 0.0, 5.0, x, 1.0) }, []any{0.0, 1.0}, []any{-0.1, 1.1}},
	{"attack_range", 774, 779, func(x any) []byte { return wired(0.0, 3.0, 0.0, 5.0, 0.3, x) }, []any{0.0, 2.0}, []any{-0.1, 2.1}},
	{"blocks_attacks", 774, 779, func(x any) []byte { return wired(x, 1.0, 0, 1.0, 0.0, 1.0, false, false, false) }, []any{0.0}, []any{-0.1, nan}},
	{"blocks_attacks", 774, 779, func(x any) []byte { return wired(0.0, x, 0, 1.0, 0.0, 1.0, false, false, false) }, []any{0.0}, []any{-0.1, nan}},
	{"blocks_attacks", 774, 779, func(x any) []byte { return wired(0.0, 1.0, 1, x, false, 1.0, 1.0, 1.0, 0.0, 1.0, false, false, false) }, []any{least}, []any{0.0}},
	{"blocks_attacks", 774, 779, func(x any) []byte { return wired(0.0, 1.0, 0, x, 0.0, 1.0, false, false, false) }, []any{0.0}, []any{-0.1}},
	{"kinetic_weapon", 774, 779, func(x any) []byte { return wired(x, 0, false, false, false, 0.0, 1.0, false, false) }, []any{0}, []any{-1}},
	{"kinetic_weapon", 774, 779, func(x any) []byte { return wired(0, x, false, false, false, 0.0, 1.0, false, false) }, []any{0}, []any{-1}},
	{"kinetic_weapon", 774, 779, func(x any) []byte { return wired(0, 0, true, x, -1.0, -1.0, false, false, 0.0, 1.0, false, false) }, []any{0}, []any{-1}},
	{"swing_animation", 774, 776, func(x any) []byte { return wired(1, x) }, []any{1}, []any{-1, 0}},
	{"attack_animation", 777, 779, func(x any) []byte { return wired(1, x) }, []any{0}, []any{-1}},
	{"interact_animation", 777, 779, func(x any) []byte { return wired(1, x) }, []any{0}, []any{-1}},
	{"enchantable", 774, 779, func(x any) []byte { return wired(x) }, []any{1}, []any{0}},
	{"potion_duration_scale", 774, 779, func(x any) []byte { return wired(x) }, []any{0.0}, []any{-0.1, nan}},
	{"ominous_bottle_amplifier", 774, 779, func(x any) []byte { return wired(x) }, []any{0, 4}, []any{-1, 5}},
	{"fireworks", 774, 779, func(x any) []byte { return wired(x, 0) }, []any{-1, 0, 255}, []any{256}},
	{"mob_visibility", 777, 779, func(x any) []byte { return wired(1, x) }, []any{0.0, 10.0}, []any{-0.1, 10.1}},
	{"instrument", 774, 774, func(x any) []byte { return wired(true, 0, 1, x, 1.0) }, nil, []any{0.0, -1.0, nan}},
	{"instrument", 777, 779, func(x any) []byte { return wired(0, 1, x, 1.0, 0) }, nil, []any{-1.0, nan}},
	{"use_remainder", 774, 774, func(x any) []byte { return wired(x, 1, 0, 0) }, []any{1, 99}, []any{0, 100}},
	{"use_remainder", 775, 779, func(x any) []byte { return wired(1, x, 0, 0) }, []any{1, 99}, []any{-1, 0, 100}},
	{"bundle_contents", 774, 774, func(x any) []byte { return wired(1, x, 1, 0, 0) }, []any{1, 99}, []any{0, 100}},
	{"bundle_contents", 775, 779, func(x any) []byte { return wired(1, 1, x, 0, 0) }, []any{1, 99}, []any{-1, 0, 100}},
	{"bundle_contents", 775, 779, func(x any) []byte { return wired(1, 1, 1, 1, 0, 3, x) }, []any{0}, []any{-1}},
	{"charged_projectiles", 775, 779, func(x any) []byte { return wired(1, 1, x, 0, 0) }, []any{1, 99}, []any{0, 100}},
	{"container", 774, 774, func(x any) []byte { return wired(1, x, 1, 0, 0) }, []any{-1, 0, 1, 99}, []any{100}},
	{"container", 775, 779, func(x any) []byte { return wired(1, true, 1, x, 0, 0) }, []any{1, 99}, []any{0, 100}},
	{"sulfur_cube_content", 776, 779, func(x any) []byte { return wired(1, x, 0, 0) }, []any{1, 99}, []any{0, 100}},
	{"pot_decorations", 777, 779, func(x any) []byte { return wired(true, 1, x, 0, 0, false, false, false) }, []any{1, 99}, []any{0, 100}},
	{"can_break", 774, 779, func(x any) []byte { return append(wired(x), make([]byte, 5*x.(int))...) }, []any{1, 2}, []any{0}},
	{"painting/variant", 774, 779, func(x any) []byte { return wired(x, 1, 1, "a:b", false, false) }, []any{1}, []any{-1, 0}},
}

func TestLimitsOfClients(t *testing.T) {
	for _, r := range releases {
		c := smallOf(t, r)
		for _, v := range limits {
			if r.protocol < v.first || r.protocol > v.last {
				continue
			}
			for _, x := range v.fine {
				if _, got := outcome(t, c, v.component, v.sample(x)); got != kept {
					t.Errorf("%s: %s with %v: outcome %d", r.name, v.component, x, got)
				}
			}
			for _, x := range v.wrong {
				if _, got := outcome(t, c, v.component, v.sample(x)); got != refused {
					t.Errorf("%s: %s with %v: outcome %d", r.name, v.component, x, got)
				}
			}
		}
	}
}

// TestSavedItemsKeepWhatClientsMayNotHave: whatever a world or a plugin has stays as it is and is shown, and only commands refuse to make it.
func TestSavedItemsKeepWhatClientsMayNotHave(t *testing.T) {
	c := small(t)
	for component, text := range map[string]string{
		"use_cooldown": "{seconds:0f}", "enchantments": `{"minecraft:sharpness":0}`, "max_stack_size": "500", "damage": "-1", "food": "{nutrition:-1,saturation:0f}",
		"use_remainder": `{id:"minecraft:stone",count:100}`, "can_break": "[]", "minimum_attack_charge": "2f", "weapon": "{disable_blocking_for_seconds:-1f}",
	} {
		saved, err := nbt.Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		id := must(c.lookup(componentTypes, component))
		b, err := c.Append(nil, &out.CursorItem{Item: item.Stack{Item: 1, Count: 1, Patch: &item.Patch{Set: []item.Value{{Type: id, Data: saved}}}}})
		if err != nil || len(b) < 7 {
			t.Errorf("%s %s is sent as %x, %v", component, text, b, err)
			continue
		}
		if back, err := c.Component(id, b[5+wire.VarIntSize(int32(id)):]); err != nil || !nbt.Equal(item.Plain(back), saved) {
			t.Errorf("%s %s comes back as %v, %v", component, text, back, err)
		}
		if c.CheckComponent(id, saved) == nil {
			t.Errorf("commands make %s %s", component, text)
		}
	}
}

func TestLastComponentCounts(t *testing.T) {
	c := small(t)
	damage := registry.ID(3)
	for packet, want := range map[string]*item.Patch{
		"02 00 03 01 05 03 01 06": {Set: []item.Value{{Type: damage, Data: int32(6)}}},
		"01 01 03 01 05 03":       {Removed: []registry.ID{damage}},
		"00 02 03 03":             {Removed: []registry.ID{damage}},
		"ffffffff0f 01 03":        {Removed: []registry.ID{damage}},
		"01 00 03 04 05 01 02 03": {Set: []item.Value{{Type: damage, Data: int32(5)}}},
		"02 00 04 00 03 01 05":    {Set: []item.Value{{Type: damage, Data: int32(5)}, {Type: 4, Data: item.Unit{}}}},
		"02 01 03 01 05 04 00 03": {Set: []item.Value{{Type: 4, Data: item.Unit{}}}, Removed: []registry.ID{damage}},
		"00 00":                   nil,
		"00 ffffffff0f":           nil,
		"ffffffff0f ffffffff0f":   nil,
		"8080808008 01 03":        nil,
	} {
		m, err := c.Decode(unhex(t, "39 0024 01 01"+packet))
		if want == nil && packet != "00 00" {
			if err == nil {
				t.Errorf("%s: read as %+v", packet, m)
			}
			continue
		}
		if err != nil || !m.(in.CreativeSlot).Item.Patch.Equal(want) {
			t.Errorf("%s: %+v, %v, want %+v", packet, m, err, want)
		}
	}
}

func TestPlainItemsDoNotAllocate(t *testing.T) {
	c := small(t)
	packet := unhex(t, "39 0024 40 01 00 00")
	if n := testing.AllocsPerRun(100, func() { c.Decode(packet) }); n > 1 { // the message itself
		t.Errorf("an item without components takes %v allocations", n)
	}
}

// TestManyComponents: a few bytes must not become a patch with a million entries.
func TestManyComponents(t *testing.T) {
	c := small(t)
	packet := append(unhex(t, "39 0024 01 01"), wire.AppendVarInt(nil, 500)...)
	packet = append(append(packet, 0), slices.Repeat([]byte{4, 0}, 500)...)
	if m, err := c.Decode(packet); err == nil {
		t.Errorf("%s was read as %+v", hex.EncodeToString(packet[:20]), m)
	}
}
