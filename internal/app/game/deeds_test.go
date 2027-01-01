package game

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// proud is a player with what a player does with its hands to earn something. All of them happen around the same place.
type proud struct {
	*rig
	a  *client
	at geom.BlockPos
}

func (d *proud) place(dx, dy, dz int32) string {
	return fmt.Sprintf("%d %d %d", d.at.X+dx, d.at.Y+dy, d.at.Z+dz)
}

func (d *proud) spot(dx, dy, dz float64) geom.Vec3 {
	return geom.Vec3{X: float64(d.at.X) + 0.5 + dx, Y: float64(d.at.Y) + dy, Z: float64(d.at.Z) + 0.5 + dz}
}

func (d *proud) has(name string) (done bool) {
	d.do(func() { done = d.progress.Has(d.a.personHere().body.Entity, key.MC(name), "") })
	return done
}

func (d *proud) hold(what string) {
	d.must("item replace entity Alice weapon.mainhand with minecraft:" + what)
}

func (d *proud) block(dx, dy, dz int32, what string) {
	d.must("setblock " + d.place(dx, dy, dz) + " minecraft:" + what)
}

func (d *proud) click(dx, dy, dz int32) {
	d.a.push(in.UseOn{Pos: geom.BlockPos{X: d.at.X + dx, Y: d.at.Y + dy, Z: d.at.Z + dz}, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}})
	d.a.settle()
}

// calls brings a being that stands still.
func (d *proud) calls(kind, data string, dx, dz float64) *entity.Entity {
	return d.summon(key.MC(kind), d.spot(dx, 0, dz), "{NoAI:1b,PersistenceRequired:1b"+data+"}")
}

func (d *proud) touch(e *entity.Entity) {
	d.a.push(in.Interact{Entity: int32(e.ID)})
	d.a.settle()
}

// shoots lets something fly that Alice has shot.
func (d *proud) shoots(kind, weapon string, from geom.Vec3, to *entity.Entity, damage float64) {
	d.do(func() {
		goal := to.Body.Pos
		goal.Y += float64(to.Body.Size.Height) / 2
		way := geom.Vec3{X: goal.X - from.X, Y: goal.Y - from.Y, Z: goal.Z - from.Z}
		d.entities.Shoot(d.main().level, entities.Shot{Kind: d.data.ID("minecraft:entity_type", key.MC(kind)), Item: item.Stack{Item: max(d.items.Item(key.MC(kind)), 0), Count: 1},
			Weapon: item.Stack{Item: d.items.Item(key.MC(weapon)), Count: 1}, By: d.a.personHere().body.Entity, At: from, Way: way, Force: 2, Damage: damage})
	})
}

// lasts holds the use button for so many ticks.
func (d *proud) lasts(ticks uint64) {
	d.a.push(in.Use{})
	d.a.wait(ticks)
	d.a.push(in.Dig{Action: in.ReleaseUse})
	d.a.settle()
}

var theDeeds = []struct {
	name string
	do   func(d *proud)
}{
	{"adventure/kill_a_mob", func(d *proud) {
		spider := d.calls("spider", ",Health:1f", 0, 2)
		d.hold("diamond_sword")
		d.a.push(in.Attack{Entity: int32(spider.ID)}, in.Swing{})
	}},
	{"husbandry/breed_an_animal", func(d *proud) {
		one, two := d.calls("pig", ",Age:0", 1, 1), d.calls("pig", ",Age:0", -1, 1)
		d.do(func() { one.Logic.(*entities.Mob).Still, two.Logic.(*entities.Mob).Still = false, false })
		d.hold("carrot 2")
		d.touch(one)
		d.touch(two)
	}},
	{"husbandry/tame_an_animal", func(d *proud) {
		cat := d.calls("cat", `,variant:"minecraft:tabby"`, 1, 1)
		d.hold("cod 64")
		for range 60 {
			d.touch(cat)
		}
	}},
	{"husbandry/plant_seed", func(d *proud) {
		d.block(2, -1, 0, "farmland[moisture=7]")
		d.hold("wheat_seeds")
		d.click(2, -1, 0)
	}},
	{"husbandry/plant_any_sniffer_seed", func(d *proud) {
		d.block(2, 0, 0, "air")
		d.block(2, -1, 0, "farmland[moisture=7]")
		d.hold("torchflower_seeds")
		d.click(2, -1, 0)
	}},
	{"husbandry/wax_on", func(d *proud) { d.block(2, 0, 1, "copper_block"); d.hold("honeycomb"); d.click(2, 0, 1) }},
	{"husbandry/wax_off", func(d *proud) { d.block(2, 0, 1, "waxed_copper_block"); d.hold("iron_axe"); d.click(2, 0, 1) }},
	{"adventure/lighten_up", func(d *proud) {
		d.block(2, 0, 1, "exposed_copper_bulb[lit=true]")
		d.hold("iron_axe")
		d.click(2, 0, 1)
	}},
	{"husbandry/make_a_sign_glow", func(d *proud) {
		d.block(2, 0, 1, `oak_sign[rotation=8]{front_text:{messages:["a","b","c","d"]}}`)
		d.hold("glow_ink_sac")
		d.click(2, 0, 1)
	}},
	{"adventure/use_lodestone", func(d *proud) { d.block(2, 0, 1, "lodestone"); d.hold("compass"); d.click(2, 0, 1) }},
	{"nether/charge_respawn_anchor", func(d *proud) { d.block(2, 0, 1, "respawn_anchor[charges=3]"); d.hold("glowstone"); d.click(2, 0, 1) }},
	{"adventure/under_lock_and_key", func(d *proud) {
		d.must("setblock " + d.place(2, 0, 1) + ` minecraft:vault{config:{key_item:{id:"minecraft:trial_key",count:1},loot_table:"minecraft:chests/trial_chambers/reward"}}`)
		d.a.wait(60)
		d.hold("trial_key")
		d.click(2, 0, 1)
	}},
	{"adventure/read_power_of_chiseled_bookshelf", func(d *proud) {
		d.block(2, 0, 1, "chiseled_bookshelf")
		d.block(2, 0, 2, "air")
		d.hold("comparator")
		d.a.look(0, 40) // to the south, away from the shelf
		d.click(2, -1, 2)
		d.block(2, 0, 2, "air")
	}},
	{"adventure/bullseye", func(d *proud) {
		d.block(0, 1, 32, "target")
		d.do(func() {
			d.entities.Shoot(d.main().level, entities.Shot{Kind: d.data.ID("minecraft:entity_type", "minecraft:arrow"), Item: item.Stack{Item: d.items.Item("minecraft:arrow"), Count: 1},
				By: d.a.personHere().body.Entity, At: d.spot(0, 1.5, 30.5), Way: geom.Vec3{Z: 1}, Force: 3, Damage: 1})
		})
	}},
	{"adventure/crafters_crafting_crafters", func(d *proud) {
		grid := ""
		for i, x := range []string{"iron_ingot", "iron_ingot", "iron_ingot", "iron_ingot", "crafting_table", "iron_ingot", "redstone", "dropper", "redstone"} {
			grid += fmt.Sprintf(`{Slot:%db,id:"minecraft:%s",count:1},`, i, x)
		}
		d.must("setblock " + d.place(3, 0, 1) + " minecraft:crafter[orientation=up_north]{Items:[" + grid[:len(grid)-1] + "]}")
		d.block(3, 0, 2, "redstone_block")
	}},
	{"adventure/salvage_sherd", func(d *proud) {
		d.must("setblock " + d.place(2, 0, 1) + ` minecraft:suspicious_sand{LootTable:"minecraft:archaeology/desert_well",LootTableSeed:1L}`)
		d.must("give Alice minecraft:arms_up_pottery_sherd")
		d.hold("brush")
		d.a.push(in.Move{Rot: geom.Rot{Yaw: -63, Pitch: 25}, HasRot: true, OnGround: true}, in.TickEnd{})
		d.click(2, 0, 1)
		d.a.wait(130)
	}},
	{"adventure/ol_betsy", func(d *proud) {
		d.hold(`crossbow[charged_projectiles=[{id:"minecraft:arrow",count:1}]]`)
		d.a.push(in.Use{})
	}},
	{"adventure/shoot_arrow", func(d *proud) { d.shoots("arrow", "bow", d.spot(0, 1.5, 3), d.calls("cow", "", 0, 6), 1) }},
	{"adventure/throw_trident", func(d *proud) { d.shoots("trident", "trident", d.spot(0, 1.5, 3), d.calls("cow", "", 0, 6), 1) }},
	{"adventure/sniper_duel", func(d *proud) { d.slays(d.calls("skeleton", ",Health:1f", 0, 54), "arrow", "arrow") }},
	{"adventure/blowback", func(d *proud) {
		d.shoots("breeze_wind_charge", "stick", d.spot(0, 1.5, 3), d.calls("breeze", ",Health:0.5f", 0, 6), 1)
	}},
	{"nether/return_to_sender", func(d *proud) { d.slays(d.calls("ghast", "", 0, 14), "mob_projectile", "fireball") }},
	{"adventure/overoverkill", func(d *proud) {
		cow := d.calls("iron_golem", "", 0, 2)
		d.hold("mace")
		d.do(func() { d.a.personHere().body.Fallen = 120 })
		d.a.push(in.Attack{Entity: int32(cow.ID)}, in.Swing{})
	}},
	{"adventure/trade", func(d *proud) {
		farmer := d.calls("villager", "", 1, 1)
		d.do(func() { d.entities.SetJob(farmer, d.data.ID("minecraft:villager_profession", "minecraft:farmer"), 1) })
		d.hold("air")
		d.touch(farmer)
		who, window := d.a.person(), int32(0)
		d.do(func() {
			window = who.screen.Window().ID()
			price := farmer.Logic.(*entities.Mob).Nature.(*entities.Villager).Trader.Offers[0].First
			who.screen.Inv.Set(9, price)
		})
		d.a.push(in.Trade{Index: 0})
		d.a.settle()
		d.a.push(in.Click{Container: window, Slot: 2, Mode: in.QuickMove}, in.CloseContainer{Container: window})
	}},
	{"adventure/spyglass_at_ghast", func(d *proud) {
		d.calls("ghast", "", 0, 14)
		d.hold("spyglass")
		d.a.look(0, -5)
		d.lasts(5)
	}},
	{"adventure/honey_block_slide", func(d *proud) {
		d.must("fill " + d.place(1, 0, 0) + " " + d.place(1, 8, 0) + " minecraft:honey_block")
		d.must(fmt.Sprintf("tp Alice %g %d %g", float64(d.at.X)+0.74, d.at.Y+6, float64(d.at.Z)+0.5))
		d.a.confirm()
		at := d.a.at()
		for range 30 {
			at.Y -= 0.13
			d.a.push(in.Move{Pos: at, HasPos: true}, in.TickEnd{})
			d.a.wait(1)
		}
		d.must("fill " + d.place(1, 0, 0) + " " + d.place(1, 8, 0) + " minecraft:air")
	}},
	{"adventure/walk_on_powder_snow_with_leather_boots", func(d *proud) {
		d.must("item replace entity Alice armor.feet with minecraft:leather_boots")
		d.block(0, -1, 0, "powder_snow")
		d.a.look(0, 0)
		d.a.wait(60)
	}},
	{"adventure/play_jukebox_in_meadows", func(d *proud) {
		d.must("fillbiome " + d.place(-4, 0, -4) + " " + d.place(4, 4, 4) + " minecraft:meadow")
		d.block(2, 0, 1, "jukebox")
		d.hold("music_disc_cat")
		d.click(2, 0, 1)
	}},
	{"husbandry/axolotl_in_a_bucket", func(d *proud) { e := d.calls("axolotl", "", 1, 1); d.hold("water_bucket"); d.touch(e) }},
	{"husbandry/tadpole_in_a_bucket", func(d *proud) { e := d.calls("tadpole", "", 1, 1); d.hold("water_bucket"); d.touch(e) }},
	{"husbandry/tactical_fishing", func(d *proud) { e := d.calls("cod", "", 1, 1); d.hold("water_bucket"); d.touch(e) }},
	{"husbandry/feed_snifflet", func(d *proud) { e := d.calls("sniffer", ",Age:-24000", 1, 2); d.hold("torchflower_seeds"); d.touch(e) }},
	{"adventure/brush_armadillo", func(d *proud) { e := d.calls("armadillo", "", 1, 1); d.hold("brush"); d.touch(e) }},
	{"husbandry/repair_wolf_armor", func(d *proud) {
		e := d.calls("wolf", fmt.Sprintf(`,Owner:%s,Tame:1b,Sitting:1b,equipment:{body:{id:"minecraft:wolf_armor",count:1,components:{"minecraft:damage":5}}}`, d.owner()), 1, 1)
		d.hold("armadillo_scute")
		d.touch(e)
	}},
	{"husbandry/remove_wolf_armor", func(d *proud) {
		e := d.calls("wolf", fmt.Sprintf(`,Owner:%s,Tame:1b,Sitting:1b,equipment:{body:{id:"minecraft:wolf_armor",count:1}}`, d.owner()), 1, 1)
		d.hold("shears")
		d.touch(e)
	}},
	{"husbandry/safely_harvest_honey", func(d *proud) {
		d.block(2, 0, 1, "campfire")
		d.block(2, 1, 1, "beehive[honey_level=5]")
		d.hold("glass_bottle")
		d.click(2, 1, 1)
		d.block(2, 1, 1, "air")
	}},
	{"husbandry/silk_touch_nest", func(d *proud) {
		bee := `{entity_data:{id:"minecraft:bee"},min_ticks_in_hive:9000,ticks_in_hive:0}`
		d.must("setblock " + d.place(2, 0, 1) + " minecraft:bee_nest{bees:[" + bee + "," + bee + "," + bee + "]}")
		d.hold("diamond_axe[enchantments={silk_touch:1}]")
		pos := geom.BlockPos{X: d.at.X + 2, Y: d.at.Y, Z: d.at.Z + 1}
		d.a.push(in.Dig{Action: in.StartDig, Pos: pos, Face: geom.Up})
		d.a.wait(30)
		d.a.push(in.Dig{Action: in.FinishDig, Pos: pos, Face: geom.Up})
	}},
	{"husbandry/ride_a_boat_with_a_goat", func(d *proud) {
		goat := d.calls("goat", "", 2, 2)
		d.must("summon minecraft:oak_boat " + d.place(2, 0, 0))
		boat := d.of("minecraft:oak_boat")[0]
		d.do(func() { d.entities.Mount(goat, boat) })
		d.hold("air")
		d.touch(boat)
		d.a.wait(10)
		d.a.push(in.Input{Flags: 32})
		d.a.settle()
		d.a.push(in.Input{})
	}},
	{"husbandry/place_dried_ghast_in_water", func(d *proud) {
		d.block(2, 0, 1, "water")
		d.hold("dried_ghast")
		d.click(2, -1, 1)
	}},
	{"husbandry/fishy_business", func(d *proud) {
		d.must("fill " + d.place(-2, -1, 2) + " " + d.place(2, -1, 5) + " minecraft:water")
		d.hold("fishing_rod")
		d.a.look(0, 30)
		for range 6 {
			d.a.push(in.Use{})
			d.a.wait(30)
			d.do(func() {
				if e := d.entities.Cast(d.a.personHere().body); e != nil {
					entities.Await(e, 1, true)
				}
			})
			d.a.wait(4)
			d.a.push(in.Use{})
			d.a.settle()
		}
	}},
	{"nether/brew_potion", func(d *proud) {
		d.must("setblock " + d.place(2, 0, 1) + ` minecraft:brewing_stand{Items:[{Slot:0b,id:"minecraft:potion",count:1,components:{"minecraft:potion_contents":"minecraft:swiftness"}}]}`)
		d.hold("air")
		d.click(2, 0, 1)
		who, window := d.a.person(), int32(0)
		d.do(func() { window = who.screen.Window().ID() })
		d.a.push(in.Click{Container: window, Slot: 0, Mode: in.QuickMove}, in.CloseContainer{Container: window})
	}},
	{"nether/distract_piglin", func(d *proud) {
		d.must("item replace entity Alice armor.feet with minecraft:air")
		e := d.calls("piglin", ",IsImmuneToZombification:1b", 1, 1)
		d.do(func() { e.Logic.(*entities.Mob).Still = false })
		d.hold("gold_ingot")
		d.touch(e)
	}},
	{"nether/ride_strider", func(d *proud) {
		e := d.calls("strider", `,equipment:{saddle:{id:"minecraft:saddle",count:1}}`, 1, 1)
		d.hold("air")
		d.touch(e)
		d.hold("warped_fungus_on_a_stick")
		d.a.push(in.Use{})
		d.a.wait(10)
		d.a.push(in.Input{Flags: 32})
		d.a.settle()
		d.a.push(in.Input{})
	}},
	{"nether/uneasy_alliance", func(d *proud) { d.slays(d.calls("ghast", "", 0, 14), "mob_projectile", "fireball") }},
	{"husbandry/allay_deliver_item_to_player", func(d *proud) {
		d.must(`summon minecraft:allay ` + d.place(3, 0, 3) + ` {PersistenceRequired:1b,equipment:{mainhand:{id:"minecraft:stone",count:1}},Inventory:[{id:"minecraft:stone",count:1}],Brain:{memories:{"minecraft:liked_player":{value:` + d.owner() + `}}}}`)
		d.a.wait(200)
	}},
	{"story/enchant_item", func(d *proud) {
		d.block(2, 0, 1, "enchanting_table")
		d.must("xp set Alice 30 levels")
		d.hold("air")
		d.click(2, 0, 1)
		who, window := d.a.person(), int32(0)
		d.do(func() {
			w := who.screen.Window()
			window = w.ID()
			w.Slots[0].Inv.Set(w.Slots[0].Index, item.Stack{Item: d.items.Item("minecraft:diamond_sword"), Count: 1})
			w.Slots[1].Inv.Set(w.Slots[1].Index, item.Stack{Item: d.items.Item("minecraft:lapis_lazuli"), Count: 3})
		})
		d.a.wait(5)
		d.a.push(in.ContainerButton{Container: window, Button: 0})
		d.a.settle()
		d.a.push(in.CloseContainer{Container: window})
	}},
	{"story/cure_zombie_villager", func(d *proud) {
		e := d.calls("zombie_villager", "", 1, 1)
		d.must("effect give @e[type=zombie_villager] minecraft:weakness 100")
		d.hold("golden_apple")
		d.touch(e)
		d.must("data merge entity @e[type=zombie_villager,limit=1] {ConversionTime:2}")
		d.do(func() { e.Logic.(*entities.Mob).Still = false })
		d.a.wait(20)
	}},
	{"story/deflect_arrow", func(d *proud) {
		d.must("gamemode survival Alice")
		d.hold("shield")
		d.a.look(0, 0)
		d.a.push(in.Use{})
		d.a.wait(10)
		sk := d.calls("skeleton", "", 0, 8)
		d.do(func() {
			d.entities.Shoot(d.main().level, entities.Shot{Kind: d.data.ID("minecraft:entity_type", "minecraft:arrow"), Item: item.Stack{Item: d.items.Item("minecraft:arrow"), Count: 1},
				By: sk, At: d.spot(0, 1.2, 5), Way: geom.Vec3{Z: -1}, Force: 2, Damage: 2})
		})
		d.a.wait(10)
		d.a.push(in.Dig{Action: in.ReleaseUse})
	}},
	{"adventure/very_very_frightening", func(d *proud) {
		v := d.calls("villager", "", 0, 7)
		d.do(func() { d.entities.Flash(d.main().level, v.Body.Pos, "TRIDENT", false, d.a.personHere().body.Entity) })
	}},
}

// slays kills a being with something that Alice has sent.
func (d *proud) slays(e *entity.Entity, damage, with string) {
	d.do(func() {
		src := d.entities.Damage(key.MC(damage))
		src.By, src.Direct = d.a.personHere().body.Entity, d.entities.Types.New(1<<20, entity.UUID{1}, d.data.ID("minecraft:entity_type", key.MC(with)))
		d.entities.Hurt(e, src, 1000)
	})
}

func (d *proud) owner() (list string) {
	d.do(func() {
		u := d.a.personHere().body.UUID
		n := [4]int32{}
		for i := range n {
			n[i] = int32(uint32(u[i*4])<<24 | uint32(u[i*4+1])<<16 | uint32(u[i*4+2])<<8 | uint32(u[i*4+3]))
		}
		list = fmt.Sprintf("[I;%d,%d,%d,%d]", n[0], n[1], n[2], n[3])
	})
	return list
}

func TestDeedsOfEveryVersion(t *testing.T) {
	inHaste(t, 10, func(t *testing.T, r *rig, _ *host) {
		d := &proud{rig: r, a: r.join("Alice")}
		r.must("difficulty normal")
		r.must("gamerule keep_inventory true")
		r.must("tp Alice 8 4 8")
		d.a.confirm()
		d.at = block.At(d.a.at())
		for _, x := range theDeeds {
			r.do(func() {
				p := d.a.personHere()
				r.entities.SetHealth(p.body.Entity, 20)
				p.body.Fallen = 0 // or the last deed might end with it
			})
			x.do(d)
			ok := false
			for range 20 {
				if ok = d.has(x.name); ok {
					break
				}
				d.a.wait(4)
			}
			if !ok {
				t.Errorf("%s: %s is not earned", r.data.Version.Name, x.name)
			}
			r.run("kill @e[type=!player]")
			r.must("clear Alice")
			r.must("fill " + d.place(-4, 0, -4) + " " + d.place(5, 9, 5) + " minecraft:air")
			r.must("fill " + d.place(-4, -1, -4) + " " + d.place(5, -1, 5) + " minecraft:stone")
			r.must("tp Alice 8 4 8 0 0")
			d.a.confirm()
		}
	})
}

// TestShearsOfPlugins lets a plugin shear a mooshroom. Nobody is asked about that, and the cow comes after the plugins know what becomes of it.
func TestShearsOfPlugins(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		e := r.put("minecraft:mooshroom", geom.Vec3{X: 8, Y: 4, Z: 8})
		var heard []string
		hear(h, func(*event.EntityShear) { heard = append(heard, "shear") })
		hear(h, func(*event.EntityTransform) { heard = append(heard, "turn") })
		hear(h, func(*event.CreatureSpawn) { heard = append(heard, "spawn") })
		r.do(func() {
			if _, err := h.core.EntityOrder(int32(e.ID), "shear", nil); err != nil || !slices.Equal(heard, []string{"turn", "spawn"}) || e.Removed == entity.Alive {
				t.Errorf("plugins heard %q, %v", heard, err)
			}
		})
	})
}
