package bind

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// witness notes what blocks leave behind.
type witness struct {
	blocks.Beings
	points             int32
	silverfish, stings int
}

func (w *witness) Award(_ *tick.Level, _ geom.Vec3, points int32)     { w.points += points }
func (w *witness) AngerBees(*tick.Level, geom.BlockPos)               { w.stings++ }
func (w *witness) Hatch(*tick.Level, key.Key, geom.Vec3, string) bool { w.silverfish++; return true }

// charms are enchantments as datapacks bring them. The keys are their slot, their effect and what that does to the number.
var charms = map[string]string{
	"three":    `mainhand item_damage {type:"minecraft:set",value:3}`,
	"more":     `mainhand item_damage {type:"minecraft:add",value:{type:"minecraft:linear",base:2,per_level_above_first:1}}`,
	"bit":      `mainhand item_damage {type:"minecraft:add",value:0.6}`,
	"none":     `mainhand item_damage {type:"minecraft:set",value:0}`,
	"heals":    `mainhand item_damage {type:"minecraft:set",value:-2}`,
	"chest":    `chest item_damage {type:"minecraft:set",value:4}`,
	"seven":    `mainhand block_experience {type:"minecraft:add",value:7}`,
	"two":      `mainhand block_experience {type:"minecraft:set",value:2}`,
	"half":     `mainhand block_experience {type:"minecraft:multiply",factor:1.5}`,
	"takes":    `mainhand block_experience {type:"minecraft:set",value:-5}`,
	"eleven":   `chest block_experience {type:"minecraft:add",value:11}`,
	"stupid":   `mainhand block_experience {type:"minecraft:set",value:0}`,
	"touching": ``,
}

func charm(t *testing.T, d *registry.Data) {
	r, files := d.Reg[enchant.Registry], d.Files
	docs := map[string]string{}
	for name, about := range charms {
		text := `{description:"x",supported_items:"#minecraft:enchantable/durability",weight:1,max_level:5,min_cost:{base:1,per_level_above_first:0},max_cost:{base:9,per_level_above_first:0},anvil_cost:1,`
		if part := strings.SplitN(about, " ", 3); len(part) == 3 {
			text += `slots:["` + part[0] + `"],effects:{"minecraft:` + part[1] + `":[{effect:` + part[2] + `}]}}`
		} else {
			text += `slots:["mainhand"]}`
		}
		id := registry.ID(len(r.Keys))
		r.Keys = append(r.Keys, key.Key("own:"+name))
		r.ByKey[key.Key("own:"+name)] = id
		for len(r.Values) < len(r.Keys) {
			r.Values = append(r.Values, nil)
		}
		v := parsed(t, text)
		r.Values[id] = v
		docs["data/own/enchantment/"+name+".json"] = asJSON(v)
		if about == "" {
			for tag, ids := range d.Tags[enchant.Registry] {
				if strings.HasPrefix(string(tag), "minecraft:prevents_") {
					d.Tags[enchant.Registry][tag] = append(ids[:len(ids):len(ids)], id)
				}
			}
		}
	}
	d.Files = func(path string) ([]byte, bool) {
		if doc, ok := docs[path]; ok {
			return []byte(doc), true
		}
		return files(path)
	}
}

func asJSON(v any) string {
	switch v := v.(type) {
	case *nbt.Compound:
		var parts []string
		for name, x := range v.All() {
			parts = append(parts, `"`+name+`":`+asJSON(x))
		}
		return "{" + strings.Join(parts, ",") + "}"
	case *nbt.List:
		var parts []string
		for _, x := range v.Items {
			parts = append(parts, asJSON(x))
		}
		return "[" + strings.Join(parts, ",") + "]"
	case string:
		return `"` + v + `"`
	}
	return strings.TrimRight(nbt.Format(v), "dfbsL")
}

// Enchantments of datapacks count for tools that dig or work and for the experience in blocks, whatever their slot is.
func TestEnchantmentsOfDatapacks(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" {
			t.Skip("needs a real version")
		}
		charm(t, d)
		w := &witness{}
		s := openShop(t, d, func(e *blocks.Env) { w.Beings, e.Beings = e.Beings, w })
		s.ents.Players()[0].Mode = entities.Survival
		with := func(tool, spell string, level int32) item.Stack {
			st := s.made(tool, "", 1)
			if spell == "" {
				return st
			}
			id := d.ID(enchant.Registry, key.Key(item.Canonical(spell)))
			if id == registry.None {
				t.Fatalf("no enchantment %s", spell)
			}
			return s.goods.Enchants.With(st, []enchant.Level{{ID: id, Level: level}})
		}
		for _, c := range []struct {
			spell, tool, block string
			level              int32
			damage, low, high  int32
		}{
			{"", "diamond_pickaxe", "sculk_catalyst", 1, 1, 5, 5}, {"own:three", "diamond_pickaxe", "stone", 1, 3, 0, 0},
			{"own:more", "diamond_pickaxe", "stone", 1, 3, 0, 0}, {"own:more", "diamond_pickaxe", "stone", 3, 5, 0, 0},
			{"own:more", "diamond_sword", "stone", 1, 4, 0, 0}, {"own:three", "diamond_sword", "stone", 1, 3, 0, 0},
			{"own:bit", "diamond_pickaxe", "stone", 1, 1, 0, 0}, {"own:none", "diamond_pickaxe", "stone", 1, 0, 0, 0},
			{"own:heals", "diamond_pickaxe", "stone", 1, 0, 0, 0}, {"own:chest", "diamond_pickaxe", "stone", 1, 4, 0, 0},
			{"own:seven", "diamond_pickaxe", "sculk_catalyst", 1, 1, 12, 12}, {"own:two", "diamond_pickaxe", "sculk_catalyst", 1, 1, 2, 2},
			{"own:half", "diamond_pickaxe", "sculk_catalyst", 1, 1, 7, 7}, {"own:half", "diamond_pickaxe", "sculk", 1, 1, 1, 1},
			{"own:takes", "diamond_pickaxe", "sculk_catalyst", 1, 1, 0, 0}, {"own:eleven", "diamond_pickaxe", "sculk_catalyst", 1, 1, 16, 16},
			{"own:seven", "diamond_pickaxe", "stone", 1, 1, 0, 0}, {"own:seven", "diamond_pickaxe", "iron_ore", 1, 1, 7, 7},
			{"own:two", "diamond_pickaxe", "coal_ore", 1, 1, 2, 2}, {"own:two", "diamond_pickaxe", "spawner", 1, 1, 15, 43},
			{"own:seven", "wooden_pickaxe", "diamond_ore", 1, 1, 0, 0}, {"silk_touch", "diamond_pickaxe", "sculk_catalyst", 1, 1, 0, 0},
			{"silk_touch", "diamond_pickaxe", "spawner", 1, 1, 15, 43},
		} {
			s.put(at, c.block)
			s.me.SetHeld(false, with(c.tool, c.spell, c.level))
			w.points = 0
			s.dig(at)
			if got := s.goods.Items.Damage(s.me.Held(false)); got != c.damage {
				t.Errorf("%s with %s %d loses %d points on %s, want %d", c.tool, c.spell, c.level, got, c.block, c.damage)
			}
			if w.points < c.low || w.points > c.high {
				t.Errorf("%s with %s gets %d points of experience out of %s, want %d to %d", c.tool, c.spell, w.points, c.block, c.low, c.high)
			}
		}
		for spell, want := range map[string]int32{"own:three": 3, "own:more": 3, "own:none": 0, "own:chest": 4} {
			for tool, on := range map[string]string{"diamond_axe": "oak_log", "diamond_hoe": "dirt", "shears": "pumpkin", "flint_and_steel": "stone"} {
				s.put(block.Next(at, geom.Up), "air")
				s.put(at, on)
				s.me.SetHeld(false, with(tool, spell, 1))
				s.clickSide(at, geom.North)
				if got := s.goods.Items.Damage(s.me.Held(false)); got != want {
					t.Errorf("%s with %s loses %d points at %s, want %d", tool, spell, got, on, want)
				}
				s.put(block.Next(at, geom.North), "air")
			}
			power := block.Next(at, geom.Up)
			s.put(at, "dispenser[facing=south]")
			s.entity(at).Data.(*blocks.Storage).Inventory.Set(0, with("flint_and_steel", spell, 1))
			s.put(power, "redstone_block")
			s.ticks(8)
			if got := s.goods.Items.Damage(s.entity(at).Data.(*blocks.Storage).Inventory.Get(0)); got != want {
				t.Errorf("in a dispenser a lighter with %s loses %d points, want %d", spell, got, want)
			}
			s.put(power, "air")
			s.put(block.Next(at, geom.South), "air")
		}
		// Only tags keep silverfish, ice, pots and bees calm, and not that a tool finds no experience.
		for spell, calm := range map[string]bool{"": false, "own:stupid": false, "own:touching": true, "silk_touch": true} {
			for _, c := range []struct{ tool, block string }{{"diamond_pickaxe", "infested_stone"}, {"diamond_pickaxe", "ice"}, {"diamond_pickaxe", "decorated_pot"}, {"diamond_axe", "bee_nest"}} {
				s.clean()
				s.put(at, "air")
				if s.put(at, c.block); c.block == "decorated_pot" {
					s.lay(s.made(c.block, "", 1)) // one of a command has no bricks
				}
				w.silverfish, w.stings = 0, 0
				s.me.SetHeld(false, with(c.tool, spell, 1))
				s.dig(at)
				quiet := true
				switch c.block {
				case "infested_stone":
					quiet = w.silverfish == 0
				case "ice":
					quiet = s.name(at) == "minecraft:air"
				case "decorated_pot":
					quiet = s.lying()["brick"] == 0
				case "bee_nest":
					quiet = w.stings == 0
				}
				if quiet != calm {
					t.Errorf("%s with %q leaves %s calm: %t", c.tool, spell, c.block, quiet)
				}
			}
		}
	})
}

func TestUnbreakingInEveryVersion(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		for tool, want := range map[string][2]int32{"diamond_pickaxe": {2300, 2700}, "iron_boots": {6700, 7300}} { // a quarter, and 70 of 100
			st := s.goods.Enchants.With(s.made(tool, "", 1), []enchant.Level{{ID: s.d.ID(enchant.Registry, "minecraft:unbreaking"), Level: 3}})
			lost := int32(0)
			for range 10000 {
				lost += s.goods.Wear(st, 1)
			}
			if lost < want[0] || lost > want[1] {
				t.Errorf("%s loses %d of 10000 points", tool, lost)
			}
			if many := s.goods.Wear(st, 1<<30); many < 1<<27 || many > 1<<30 {
				t.Errorf("%s loses %d of 2^30 points", tool, many)
			}
		}
	})
}
