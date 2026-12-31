package progress

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// land has the same biome everywhere.
type land struct {
	*entitytest.Blocks
	column *world.Column
}

func (l land) Column(geom.ChunkPos) *world.Column { return l.column }

func (l land) become(biome registry.ID) {
	for i := range l.column.Sec {
		l.column.Sec[i].Biome = uint16(biome)
	}
}

func either[T any](first bool, a, b T) T {
	if first {
		return a
	}
	return b
}

// The advancements of every version are noticed when somebody does what they ask for, and not when it is almost that.
func TestPackNoticing(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		works := map[registry.ID]bool{}
		s := sceneOf(t, d, func(e *Env) {
			e.Effect = func(_ *entities.Player, id registry.ID) (Effect, bool) { return Effect{Ticks: 100}, works[id] }
		})
		if len(s.warned) > 0 {
			t.Fatal(s.warned)
		}
		s.rules["minecraft:fall_damage"] = 0
		kinds := d.Reg["minecraft:dimension_type"]
		below, last := s.addLevel(1, "a:below", kinds.ID(nether)), s.addLevel(2, end, kinds.ID(end))
		here := land{s.blocks, s.level.Dim.NewColumn(geom.ChunkPos{})}
		s.level.Blocks, below.Blocks, last.Blocks = here, here, here
		biome := func(name string) registry.ID { return d.ID("minecraft:worldgen/biome", key.MC(name)) }

		at := geom.BlockPos{X: 3, Y: 64, Z: 3}
		carry := func(name string) func(*person, bool) {
			return func(p *person, right bool) { p.inv.Set(5, s.stack(either(right, name, "stick"), 1)) }
		}
		use := func(before, after, with string) func(*person, bool) {
			return func(p *person, right bool) {
				s.blocks.Put(at.X, at.Y, at.Z, after)
				held := s.stack(either(right, with, "stick"), 1)
				s.Used(p.Player, at, s.state(before), held, held, blocks.ByItem)
			}
		}
		// react is a click for which the item is right, but it may be the block alone that does something.
		react := func(before, after, with string) func(*person, bool) {
			return func(p *person, right bool) {
				s.blocks.Put(at.X, at.Y, at.Z, after)
				s.Used(p.Player, at, s.state(before), s.stack(with, 1), s.stack(with, 1), either(right, blocks.ByItem, blocks.ByBlock))
			}
		}
		attack := func(kind, damage, through string, x float64) (*entity.Entity, func(p *person) entities.Source) {
			return s.spawn(kind, x, 64, 0), func(p *person) entities.Source {
				src := s.source(damage, p.Entity)
				if through != "" {
					src.Direct = s.spawn(through, x, 64, 0)
				}
				return src
			}
		}
		kill := func(kind, damage, through string, near, far float64) func(*person, bool) {
			return func(p *person, right bool) {
				e, by := attack(kind, damage, through, either(right, far, near))
				s.Beings(nil).Dying(e, &entities.Death{Source: by(p)})
			}
		}
		pick := func(taker *entity.Entity, thrower *entity.Entity, name string) {
			e := s.beings.DropItem(s.level, geom.Vec3{X: 1, Y: 64}, geom.Vec3{}, s.stack(name, 1), 0)
			e.Logic.(*entities.Item).Thrower = thrower.UUID
			s.Beings(nil).Picking(taker, e, 0)
		}

		for _, x := range []struct {
			name string
			do   func(p *person, right bool) // or almost
		}{
			{"recipes/decorations/crafting_table", func(p *person, right bool) { p.Health = either(right, p.Health, 0) }},
			{"adventure/adventuring_time", func(p *person, right bool) {
				here.become(biome(either(right, "cherry_grove", "nether_wastes")))
				s.turns(placeEvery, p)
			}},
			{"adventure/play_jukebox_in_meadows", func(p *person, right bool) {
				here.become(biome(either(right, "meadow", "plains")))
				use("jukebox[has_record=false]", "jukebox[has_record=true]", "music_disc_cat")(p, true)
			}},
			{"story/root", carry("crafting_table")},
			{"story/mine_stone", carry("cobblestone")},
			{"husbandry/obtain_netherite_hoe", carry("netherite_hoe")},
			{"story/enter_the_nether", func(p *person, right bool) {
				s.turns(1, p)
				s.move(p, either(right, below, last), 0, 64, 0)
			}},
			{"end/root", func(p *person, right bool) {
				s.turns(1, p)
				s.move(p, either(right, last, below), 0, 64, 0)
			}},
			{"nether/fast_travel", func(p *person, right bool) {
				s.turns(1, p)
				s.move(p, below, 0, 64, 0)
				s.turns(1, p)
				s.move(p, s.level, either(right, 7001.0, 6999.0), 64, 0)
			}},
			{"end/enter_end_gateway", func(p *person, right bool) {
				s.blocks.Put(5, 65, 5, either(right, "end_gateway", "end_portal"))
				s.move(p, s.level, 5.5, 64, 5.5)
			}},
			{"recipes/transportation/oak_boat", func(p *person, right bool) {
				s.blocks.Put(5, 64, 6, either(right, "water", "lava"))
				s.move(p, s.level, 5.5, 64, 6.5)
			}},
			{"end/levitate", func(p *person, right bool) {
				works[d.ID(effectTypes, levitationName)] = true
				s.turns(1, p)
				s.move(p, s.level, 0, either(right, 114.0, 113.0), 0)
				s.turns(1, p)
				clear(works)
			}},
			{"nether/all_potions", func(p *person, right bool) {
				for i := range d.Reg[effectTypes].Keys {
					works[registry.ID(i)] = true
				}
				works[d.ID(effectTypes, "minecraft:speed")] = right
				s.turns(1, p)
				clear(works)
			}},
			{"adventure/fall_from_world_height", func(p *person, right bool) {
				s.blocks.Put(0, -61, 0, "bedrock")
				for _, y := range []float64{either(right, 319.1, 319.0), either(right, 319.02, 318.92), 0} {
					s.beings.Walk(p.Player, geom.Vec3{X: 0.5, Y: y, Z: 0.5}, false)
					s.turns(1, p)
				}
				s.beings.Walk(p.Player, geom.Vec3{X: 0.5, Y: -60, Z: 0.5}, true)
			}},
			{"adventure/walk_on_powder_snow_with_leather_boots", func(p *person, right bool) {
				s.blocks.Put(5, 63, 0, "powder_snow")
				s.move(p, s.level, 5.5, 64, 0.5)
				p.Body.OnGround, p.Gear[entities.Feet] = right, s.stack("leather_boots", 1)
				s.turns(placeEvery, p)
			}},
			{"husbandry/ride_a_boat_with_a_goat", func(p *person, right bool) {
				boat := s.spawn("oak_boat", 0, 64, 0)
				s.mount(p.Entity, boat)
				s.turns(1, p)
				s.mount(s.spawn(either(right, "goat", "cow"), 0, 64, 0), boat)
			}},
			{"adventure/kill_a_mob", kill("zombie", "player_attack", "", 1, 1)},
			{"adventure/sniper_duel", kill("skeleton", "arrow", "arrow", 49, 51)},
			{"adventure/shoot_arrow", func(p *person, right bool) {
				e, by := attack("cow", "arrow", either(right, "arrow", "snowball"), 1)
				s.hits(nil, e, &entities.Hit{Source: by(p), Amount: 1})
			}},
			{"adventure/root", func(p *person, right bool) {
				src := s.source("mob_attack", nil)
				if right {
					src.By = s.spawn("zombie", 0, 64, 0)
				}
				s.Beings(nil).Dying(p.Entity, &entities.Death{Source: src})
			}},
			{"nether/distract_piglin", func(p *person, right bool) {
				if !right {
					p.Gear[entities.Head] = s.stack("golden_helmet", 1)
				}
				pick(s.spawn("piglin", 0, 64, 0), p.Entity, "gold_ingot")
			}},
			{"husbandry/allay_deliver_item_to_player", func(p *person, right bool) {
				pick(p.Entity, s.spawn(either(right, "allay", "fox"), 0, 64, 0), "stone")
			}},
			{"husbandry/plant_seed", func(p *person, right bool) {
				name := either(right, "wheat", "stone")
				s.blocks.Put(at.X, at.Y, at.Z, name)
				s.Ground(nil).Placing(&hand{p: p, main: s.stack("wheat_seeds", 1)}, blocks.Place{Level: s.level, Pos: at, State: s.state(name)}, 0, nil, at, false)
			}},
			{"husbandry/wax_on", use("copper_block", "waxed_copper_block", "honeycomb")},
			{"husbandry/wax_off", use("waxed_copper_block", "copper_block", "iron_axe")},
			{"nether/charge_respawn_anchor", use("respawn_anchor[charges=3]", "respawn_anchor[charges=4]", "glowstone")},
			{"husbandry/wax_on", react("copper_door[open=false]", "copper_door[open=true]", "honeycomb")},
			{"husbandry/wax_off", react("waxed_copper_trapdoor[open=false]", "waxed_copper_trapdoor[open=true]", "iron_axe")},
			{"nether/charge_respawn_anchor", react("respawn_anchor[charges=4]", "air", "glowstone")},
			{"adventure/use_lodestone", use("lodestone", "lodestone", "compass")},
			{"adventure/lighten_up", use("oxidized_copper_bulb[lit=true]", "weathered_copper_bulb[lit=true]", "iron_axe")},
			{"story/enchant_item", func(p *person, right bool) {
				if right {
					s.hooks(s.players[p.ID]).Enchanted(s.stack("iron_sword", 1), 1)
				}
			}},
			{"nether/brew_potion", func(p *person, right bool) {
				if right {
					s.hooks(s.players[p.ID]).Brewed(s.bottle("water"))
				}
			}},
			{"adventure/craft_decorated_pot_using_only_sherds", func(p *person, right bool) {
				used := slices.Repeat([]item.Stack{s.stack("angler_pottery_sherd", 1)}, 4)
				if !right {
					used[2] = s.stack("brick", 1)
				}
				s.hooks(s.players[p.ID]).Crafted("minecraft:decorated_pot", used)
			}},
		} {
			for _, right := range []bool{false, true} {
				here.become(biome("the_void"))
				p := s.join("Alice", nil)
				if s.tree.byName[key.MC(x.name)] == nil {
					t.Fatalf("there is no %s", x.name)
				}
				s.noticed(p)
				x.do(p, right)
				s.turns(1, p)
				if x.name == "adventure/kill_a_mob" {
					right = true // any distance is enough
				}
				if got := slices.Contains(s.noticed(p), "minecraft:"+x.name); got != right {
					t.Errorf("%s: noticed %v, want %v", x.name, got, right)
				}
				s.Service.Leave(p.Player)
				s.beings.Leave(p.Player)
			}
		}
	})
}
