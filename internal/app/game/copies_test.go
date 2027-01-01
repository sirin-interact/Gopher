package game

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

var everywhere = geom.AABB{Min: geom.Vec3{X: -1e6, Y: -1e6, Z: -1e6}, Max: geom.Vec3{X: 1e6, Y: 1e6, Z: 1e6}}

var usedOn = geom.BlockPos{X: 8, Y: 4, Z: 9}

// deed is what a player does with an item, the name of what is counted, and how it uses it.
type deed struct {
	give, counts, scene string
	how                 string // "air", "block", "cow", "hold", "drop", "hand", "bag" or "feeds"
	as                  key.Key
	makes               int  // of what is counted, at most
	sheds               bool // the animal leaves the same when it dies
}

// mine is what a pet of Alice has saved.
var mine = func() string {
	id := idOf("Alice")
	return fmt.Sprintf("Owner:[I;%d,%d,%d,%d],Tame:1b", int32(binary.BigEndian.Uint32(id[:])), int32(binary.BigEndian.Uint32(id[4:])), int32(binary.BigEndian.Uint32(id[8:])), int32(binary.BigEndian.Uint32(id[12:])))
}()

// herd is what players do with mobs. A scene that begins with an @ is one of them.
var herd = []deed{
	{give: "chest", scene: "@donkey{NoAI:1b," + mine + "}"}, {give: "saddle", scene: "@horse{NoAI:1b," + mine + "}"}, {give: "iron_horse_armor", scene: "@horse{NoAI:1b," + mine + "}"},
	{give: "white_carpet", scene: "@llama{NoAI:1b,Strength:3," + mine + "}"}, {give: "white_harness", scene: "@happy_ghast{NoAI:1b}"}, {give: "saddle", scene: "@nautilus{NoAI:1b," + mine + "}"},
	{give: "wolf_armor", scene: "@wolf{NoAI:1b," + mine + "}"}, {give: "armadillo_scute", scene: "@wolf{NoAI:1b," + mine + `,equipment:{body:{id:"minecraft:wolf_armor",count:1,components:{damage:60}}}}`},
	{give: "saddle", scene: "@strider{NoAI:1b}"}, {give: "saddle", scene: "@camel{NoAI:1b}"},
	{give: "shears", counts: "saddle", scene: "@horse{NoAI:1b," + mine + `,equipment:{saddle:{id:"minecraft:saddle",count:1}}}`}, {give: "shears", counts: "wolf_armor", scene: "@wolf{NoAI:1b," + mine + `,equipment:{body:{id:"minecraft:wolf_armor",count:1}}}`},
	{give: "shears", counts: "white_harness", scene: `@happy_ghast{NoAI:1b,equipment:{body:{id:"minecraft:white_harness",count:1}}}`}, {give: "shears", counts: "poppy", scene: `@copper_golem{NoAI:1b,equipment:{saddle:{id:"minecraft:poppy",count:1}}}`},
	{give: "shears", counts: "white_carpet", scene: "@llama{NoAI:1b," + mine + `,equipment:{body:{id:"minecraft:white_carpet",count:1}}}`},
	{give: "shears", counts: "carved_pumpkin", scene: "@snow_golem{NoAI:1b}", makes: 1}, {give: "shears", counts: "red_mushroom", scene: "@mooshroom{NoAI:1b}", makes: 5}, {give: "shears", counts: "oak_planks", scene: `@sulfur_cube{NoAI:1b,Size:1,equipment:{body:{id:"minecraft:oak_planks",count:1}}}`},
	{give: "cookie", scene: "@allay{NoAI:1b}"}, {give: "stick", counts: "cookie", scene: `@allay{NoAI:1b,Inventory:[{id:"minecraft:cookie",count:12}],drop_chances:{mainhand:2f},equipment:{mainhand:{id:"minecraft:cookie",count:1}}}`, how: "hand"},
	{give: "stick", counts: "dirt", scene: `@copper_golem{NoAI:1b,drop_chances:{mainhand:2f},equipment:{mainhand:{id:"minecraft:dirt",count:9}}}`, how: "hand"}, {give: "honeycomb", scene: "@copper_golem{NoAI:1b}"},
	{give: "gold_ingot", scene: "@piglin{IsImmuneToZombification:1b}"}, {give: "golden_apple", scene: `@zombie_villager{NoAI:1b,active_effects:[{id:"minecraft:weakness",duration:9999}]}`},
	{give: "water_bucket", counts: "axolotl_bucket", scene: "@axolotl{NoAI:1b}", as: "minecraft:axolotl"}, {give: "water_bucket", counts: "tadpole_bucket", scene: "@tadpole{NoAI:1b}", as: "minecraft:tadpole"},
	{give: "water_bucket", counts: "salmon_bucket", scene: "@salmon{NoAI:1b}", as: "minecraft:salmon", sheds: true}, {give: "bucket", counts: "sulfur_cube_bucket", scene: "@sulfur_cube{NoAI:1b,Size:1}", as: "minecraft:sulfur_cube", sheds: true},
	{give: "tropical_fish_bucket", scene: "@axolotl{NoAI:1b}", as: "minecraft:tropical_fish"}, {give: "pufferfish_bucket", scene: "@nautilus{NoAI:1b}", as: "minecraft:pufferfish"},
	{give: "iron_ingot", scene: "@iron_golem{NoAI:1b,Health:10f}", sheds: true}, {give: "bone", scene: "@wolf{NoAI:1b}"}, {give: "cod", scene: "@cat{NoAI:1b}"}, {give: "wheat_seeds", scene: "@parrot{NoAI:1b}"}, {give: "cookie", scene: "@parrot{NoAI:1b}"},
	{give: "sweet_berries", scene: "@fox{NoAI:1b}"}, {give: "golden_apple", scene: "@horse{NoAI:1b,Health:3f," + mine + "}"}, {give: "hay_block", scene: "@llama{NoAI:1b," + mine + "}"}, {give: "poppy", scene: `@mooshroom{NoAI:1b,Type:"brown"}`},
	{give: "bowl", counts: "suspicious_stew", scene: `@mooshroom{NoAI:1b,Type:"brown",stew_effects:[{id:"minecraft:saturation",duration:7}]}`, makes: 1}, {give: "bowl", counts: "mushroom_stew", scene: "@mooshroom{NoAI:1b}", makes: 1},
	{give: "snowball", scene: "@happy_ghast{NoAI:1b,Age:-9000}"}, {give: "white_dye", scene: "@wolf{NoAI:1b," + mine + "}"}, {give: "golden_dandelion", scene: "@cow{NoAI:1b,Age:-9000}"}, {give: "oak_planks", scene: "@sulfur_cube{NoAI:1b,Size:1}"},
	{give: "brush", counts: "armadillo_scute", scene: "@armadillo{NoAI:1b}", makes: 1}, {give: "bamboo", scene: "@panda{NoAI:1b}", sheds: true}, {give: "slime_ball", scene: "@frog{NoAI:1b}"}, {give: "torchflower_seeds", scene: "@sniffer{NoAI:1b}"},
	{give: "warped_fungus", scene: "@strider{NoAI:1b}"}, {give: "cactus", scene: "@camel{NoAI:1b}"}, {give: "carrot", scene: "@rabbit{NoAI:1b}"}, {give: "lead", scene: "@camel{NoAI:1b}"}, {give: "flint_and_steel", scene: "@creeper{NoAI:1b}"},
	{give: "saddle", scene: "@donkey{NoAI:1b,ChestedHorse:1b," + mine + "}", how: "bag"}, {give: "saddle", scene: "@horse{NoAI:1b," + mine + "}", how: "bag"}, {give: "stone", scene: "@llama{NoAI:1b,ChestedHorse:1b,Strength:2," + mine + "}", how: "bag"},
	{give: "saddle", scene: "@nautilus{NoAI:1b," + mine + "}", how: "bag"}, {give: "stone", scene: "@donkey{NoAI:1b,ChestedHorse:1b," + mine + "}", how: "bag"},
	{give: "gold_nugget", scene: "@piglin{IsImmuneToZombification:1b,CanPickUpLoot:1b}", how: "feeds"}, {give: "golden_helmet", scene: "@piglin{IsImmuneToZombification:1b,CanPickUpLoot:1b}", how: "feeds"}, {give: "gold_block", scene: "@piglin{IsImmuneToZombification:1b,CanPickUpLoot:1b}", how: "feeds"},
	{give: "cookie", scene: `@allay{drop_chances:{mainhand:2f},equipment:{mainhand:{id:"minecraft:cookie",count:1}}}`, how: "feeds"}, {give: "emerald", scene: "@fox{CanPickUpLoot:1b}", how: "feeds"}, {give: "iron_sword", scene: "@zombie{CanPickUpLoot:1b,Silent:1b}", how: "feeds"},
	{give: "bread", scene: "@villager{}", how: "feeds"}, {give: "bamboo", scene: "@panda{CanPickUpLoot:1b}", how: "feeds", sheds: true}, {give: "stone", scene: "@dolphin{CanPickUpLoot:1b}", how: "feeds"}, {give: "oak_planks", scene: "@sulfur_cube{Size:1}", how: "feeds"},
}

var deeds = []deed{
	{give: "oak_boat", how: "air"}, {give: "minecart", scene: "rail", how: "block"}, {give: "end_crystal", scene: "obsidian", how: "block"}, {give: "armor_stand", how: "block"},
	{give: "item_frame", how: "block"}, {give: "painting", scene: "stone", how: "north"}, {give: "white_cushion", how: "block", as: "minecraft:cushion"}, {give: "cow_spawn_egg", how: "block", as: "minecraft:pig"},
	{give: "ender_eye", scene: "end_portal_frame", how: "block"}, {give: "snowball", how: "air"}, {give: "egg", how: "air"},
	{give: "ender_pearl", how: "air"}, {give: "splash_potion", how: "air"}, {give: "wind_charge", how: "air"}, {give: "trident", how: "hold"}, {give: "bread", how: "hold"}, {give: "potion", how: "hold"},
	{give: "bow", counts: "arrow", how: "hold"}, {give: "crossbow", counts: "arrow", how: "hold"}, {give: "firework_rocket", how: "block"}, {give: "compass", scene: "lodestone", how: "block"},
	{give: "water_bucket", how: "block", as: "minecraft:water"}, {give: "bucket", scene: "water", how: "block"}, {give: "cod_bucket", how: "block", as: "minecraft:cod"}, {give: "glass_bottle", scene: "water", how: "block"},
	{give: "bucket", counts: "water_bucket", scene: "water_cauldron[level=3]", how: "block"}, {give: "lava_bucket", scene: "cauldron", how: "block", as: "minecraft:lava_cauldron"},
	{give: "music_disc_13", scene: "jukebox", how: "block"}, {give: "writable_book", scene: "lectern", how: "block"},
	{give: "book", scene: "chiseled_bookshelf[facing=north]", how: "north"}, {give: "oak_planks", scene: "decorated_pot", how: "block"}, {give: "beef", scene: "campfire", how: "block"},
	{give: "glowstone", scene: "respawn_anchor", how: "block"}, {give: "iron_helmet", how: "air"}, {give: "shield", how: "swap"}, {give: "poppy", scene: "flower_pot", how: "block", as: "minecraft:potted_poppy"},
	{give: "oak_planks", how: "block"}, {give: "oak_planks", how: "drop"}, {give: "oak_planks", how: "stack"}, {give: "lily_pad", scene: "water", how: "air"}, {give: "scaffolding", how: "block"},
	{give: "bundle[bundle_contents=[{id:\"stone\",count:3},{id:\"dirt\",count:3}]]", counts: "stone", how: "hold"}, {give: "saddle", how: "cow"}, {give: "name_tag[custom_name=\"a\"]", counts: "name_tag", how: "cow"},
	{give: "bucket", counts: "milk_bucket", how: "cow"}, {give: "lead", how: "cow"}, {give: "stone", scene: "frame", how: "cow"}, {give: "iron_chestplate", scene: "stand", how: "cow"},
	{give: "bone_meal", scene: "grass_block", how: "block"}, {give: "bone_meal", scene: "oak_sapling[stage=1]", how: "block"}, {give: "bone_meal", scene: "wheat", how: "block"}, {give: "bone_meal", scene: "flood", how: "block"},
	{give: "honeycomb", scene: "copper_block", how: "block"}, {give: "fire_charge", how: "block"}, {give: "fire_charge", scene: "tnt", how: "block"}, {give: "potion[potion_contents={potion:water}]", counts: "potion", scene: "dirt", how: "block"},
	{give: "wheat_seeds", scene: "composter", how: "block"}, {give: "cow_spawn_egg", scene: "spawner", how: "block"}, {give: "glass_bottle", scene: "beehive[honey_level=5]", how: "block"}, {give: "stone", scene: "oak_shelf[facing=north]", how: "north"},
	{give: "glow_ink_sac", scene: "oak_sign[rotation=8]{front_text:{messages:[\"a\",\"b\",\"c\",\"d\"]}}", how: "north"}, {give: "trial_key", scene: "vault[vault_state=active]", how: "block"}, {give: "coal", scene: "furnace_minecart", how: "cow"},
	{give: "wheat", scene: "cow", how: "cow"}, {give: "black_dye", scene: "sheep", how: "cow"}, {give: "cow_spawn_egg", scene: "cow", how: "cow", as: "minecraft:pig"}, {give: "map", how: "air", as: "minecraft:filled_map"},
	{give: "bucket", counts: "bucket", scene: "water", how: "air", as: "minecraft:water_bucket"}, {give: "glass_bottle", scene: "water", how: "air", as: "minecraft:potion"},
	{give: "glass_bottle", scene: "beehive[honey_level=5]", how: "block", as: "minecraft:honey_bottle"}, {give: "bucket", scene: "cow", how: "cow", as: "minecraft:milk_bucket"},
	{give: "water_bucket", counts: "cod_bucket", scene: "cod", how: "cow", as: "minecraft:cod", sheds: true}, {give: "chest_minecart", scene: "rail", how: "block"}, {give: "white_candle", scene: "cake", how: "block", as: "minecraft:white_candle_cake"},
}

// amount counts an item in saved data, whatever it lies in. An entity with the name of the item is one, too.
func amount(v any, names ...key.Key) (n int) {
	switch v := v.(type) {
	case *nbt.Compound:
		for name, x := range v.All() {
			if name != "weapon" && name != "SelectedItem" {
				n += amount(x, names...)
			}
		}
		id, _ := v.String("id")
		if !slices.Contains(names, key.Key(id)) {
			return n
		}
		if count, ok := v.Int32("count"); ok {
			return n + int(count)
		}
		return max(n, 1)
	case *nbt.List:
		for _, x := range v.Items {
			n += amount(x, names...)
		}
	}
	return n
}

// TestPluginsCannotCopyItems changes the inventory in the middle of everything that a player does with an item. Whatever happens, there are not more of it afterwards.
func TestPluginsCannotCopyItems(t *testing.T) {
	inHaste(t, 20, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		alice := a.person()
		r.run("gamemode survival Alice")
		r.Execute("execute in minecraft:the_nether run gamerule minecraft:spawn_mobs false")
		meddle, at, fired, last := func(event.Event) {}, -1, 0, ""
		for kind := event.Kind(1); kind < 1000; kind++ { // more than there are
			h.On(kind, func(e event.Event) {
				if !r.server.Engine().OnTick() || at < 0 {
					return
				}
				if fired++; fired-1 == at {
					last = reflect.TypeOf(e).Elem().Name()
					meddle(e)
				}
			})
		}
		held := func() (item.Stack, int) { return alice.body.Inventory.Get(alice.body.Held), alice.body.Held }
		carries := func() (all [inventory.PlayerSize]item.Stack) {
			r.do(func() {
				for i := range all {
					all[i] = alice.body.Inventory.Get(i)
				}
			})
			return all
		}
		main := r.main().level
		var nether = r.landNamed(theNether).level
		clean := func() {
			for _, l := range [...]*tick.Level{main, nether} {
				var list []*entity.Entity
				l.Ents.InBox(everywhere, func(e *entity.Entity) bool {
					if e != alice.body.Entity {
						list = append(list, e)
					}
					return true
				})
				for _, e := range list {
					r.entities.Drop(e, entity.Discarded)
				}
			}
		}
		meddles := map[string]func(event.Event){
			"cancels": func(e event.Event) {
				if f := reflect.ValueOf(e).Elem().FieldByName("Cancelled"); f.IsValid() && f.Kind() == reflect.Bool {
					f.SetBool(true)
				}
			},
			"names the item": func(event.Event) {
				if st, slot := held(); st.Count > 0 {
					alice.screen.Inv.Set(slot, r.items.With(st, r.data.ID("minecraft:data_component_type", "minecraft:repair_cost"), int32(7)))
				}
			},
			"selects another": func(event.Event) { r.entities.Select(alice.body, 3) },
			"puts the item away": func(event.Event) {
				_, slot := held()
				alice.screen.Inv.Add(alice.screen.Inv.Take(slot, math.MaxInt32), inventory.HotbarSize, inventory.MainSize)
			},
			"puts one item away": func(event.Event) {
				_, slot := held()
				alice.screen.Inv.Add(alice.screen.Inv.Take(slot, 1), inventory.HotbarSize, inventory.MainSize)
			},
			"throws the item": func(event.Event) {
				if _, slot := held(); alice.body.Removed == entity.Alive && !alice.body.Dead() {
					r.entities.Throw(alice.body, alice.screen.Inv.Take(slot, math.MaxInt32))
				}
			},
			"takes the player away": func(event.Event) {
				if alice.body.Removed == entity.Alive && r.entities.Level(alice.body.Entity) == main {
					r.entities.Teleport(alice.body.Entity, entities.Place{Level: nether, Pos: geom.Vec3{X: 8.5, Y: 4, Z: 8.5}}, "PLUGIN")
				}
			},
			"kills the player":   func(event.Event) { r.entities.Kill(alice.body.Entity) },
			"removes everything": func(event.Event) { clean() },
			"kills the animal": func(event.Event) {
				main.Ents.InBox(everywhere, func(e *entity.Entity) bool {
					if e != alice.body.Entity && entities.LivingOf(e) != nil {
						defer r.entities.Kill(e)
					}
					return true
				})
			},
			"closes the window": func(event.Event) { alice.screen.Close(container.ByPlugin) },
			"kicks the player": func(event.Event) {
				if who := r.sessions.ByName("Alice"); who != nil {
					who.Kick(text.Plain("away"))
				}
			},
		}
		var ways []string
		for name := range meddles {
			ways = append(ways, name)
		}
		slices.Sort(ways)
		if one := os.Getenv("GOPHER_WAY"); one != "" { // to look at a single one
			ways = strings.Split(one, ",")
		}
		all := append(slices.Clone(deeds), herd...)
		some := slices.Clone(all)
		if !*everyOddItem {
			rand.Shuffle(len(some), func(i, j int) { some[i], some[j] = some[j], some[i] })
			some = some[:5]
		}
		if one := os.Getenv("GOPHER_DEED"); one != "" {
			some = slices.DeleteFunc(all, func(d deed) bool { return !regexp.MustCompile(one).MatchString(d.give + " " + d.scene + " " + d.how) })
		}
		for _, d := range some {
			name := d.counts
			if name == "" {
				name, _, _ = strings.Cut(d.give, "[")
			}
			mob, isMob := strings.CutPrefix(d.scene, "@")
			kind, data, _ := strings.Cut(mob, "{")
			if r.data.ID("minecraft:item", key.MC(name)) == registry.None || isMob && r.data.ID("minecraft:entity_type", key.MC(kind)) == registry.None {
				continue
			}
			r.run(fmt.Sprint("gamerule minecraft:mob_griefing ", d.how == "feeds")) // without it nobody picks anything up
			names := []key.Key{key.MC(name)}
			if d.as != "" {
				names = append(names, d.as)
			}
			total := func() (n int) {
				here := true
				r.do(func() { here = r.sessions.ByName("Alice") != nil })
				if !here { // what she gets when she comes back counts. The disk may still have an older file
					c, err := r.sessions.Saved(t.Context(), idOf("Alice"))
					if err != nil {
						t.Fatal(err)
					}
					n = amount(c, names...)
				}
				r.do(func() {
					if alice.body.Dead() && here {
						n += amount(population{r.Game}.Save(alice.body.Entity), names...)
					}
					for _, l := range []*tick.Level{main, nether} {
						l.Ents.InBox(everywhere, func(e *entity.Entity) bool {
							if x := entities.LivingOf(e); x == nil || !x.Dead() {
								c := population{r.Game}.Save(e)
								c.Delete("RootVehicle") // it is in the world too
								n += amount(c, names...)
							}
							return true
						})
					}
					for x := int32(4); x <= 12; x++ {
						for y := int32(3); y <= 9; y++ {
							for z := int32(4); z <= 12; z++ {
								p := geom.BlockPos{X: x, Y: y, Z: z}
								if s, _ := main.Blocks.Get(p); slices.Contains(names, r.data.BlockOf(s).Key) {
									if v, ok := r.data.BlockOf(s).Value(s, "level"); !ok || v == "0" || r.data.BlockOf(s).Key != "minecraft:water" {
										n++
									}
								}
								n += amount(r.blocks.EntityData(main, p), names...)
							}
						}
					}
				})
				return n
			}
			tries := 60
			if d.how == "feeds" { // it moves all the time
				tries = 10
			}
			for _, way := range ways {
				for i := range tries {
					gone := false
					r.do(func() { at, gone = -1, r.sessions.ByName("Alice") == nil })
					if gone {
						a = r.join("Alice")
						alice = a.person()
					}
					if !r.lives(alice) {
						a.push(in.Respawn{})
						a.settle()
					}
					a.push(in.CloseContainer{})
					r.do(clean)
					a.settle()
					r.do(clean) // what a lead leaves
					down := "60"
					if d.scene == "water" {
						down = "40"
					}
					for _, line := range []string{"effect clear Alice", "execute in minecraft:overworld run tp Alice 8.5 4 7.5 0 " + down, "fill 4 4 4 12 9 12 air", "fill 4 3 4 12 3 12 bedrock", "clear Alice"} {
						r.Execute(line)
					}
					on := usedOn
					on.Y--
					switch d.scene {
					case "":
					case "frame":
						r.Execute("summon item_frame 8 4 9 {Facing:1b}")
					case "stand":
						r.Execute("summon armor_stand 8.5 4 9.5")
					case "cod", "cow", "sheep", "furnace_minecart":
						r.Execute("summon " + d.scene + " 8.5 4 9.5 {NoAI:1b}")
					case "rail", "decorated_pot", "flower_pot", "cake", "campfire":
						r.Execute("setblock 8 4 9 " + d.scene)
						on.Y++
					case "stone":
						r.Execute("setblock 8 4 9 stone")
						on.Y++
					case "flood":
						r.Execute("setblock 8 4 9 water")
					case "wheat", "oak_sapling[stage=1]":
						r.Execute("setblock 8 3 9 farmland")
						r.Execute("setblock 8 4 9 " + d.scene)
						on.Y++
					default:
						if isMob {
							r.Execute("summon " + kind + " 8.5 4 9.5 {" + data)
						} else {
							r.Execute("setblock 8 3 9 " + d.scene)
						}
					}
					if d.how == "cow" && d.scene == "" {
						r.Execute("summon pig 8.5 4 9.5 {NoAI:1b}")
						if d.counts == "milk_bucket" {
							r.do(clean)
							r.Execute("summon cow 8.5 4 9.5 {NoAI:1b}")
						}
					}
					r.Execute("give Alice " + d.give + " 3")
					if d.counts == "arrow" {
						r.Execute("give Alice arrow 3")
					}
					a.confirm()
					a.got = nil
					r.do(func() {
						r.entities.Select(alice.body, 0)
						alice.body.Food.Level = 5
						r.entities.SetCooldown(alice.body, key.MC(name), 0)
					})
					before, carried := total(), carries()
					if before == 0 && d.counts == "" {
						t.Fatalf("no %s", d.give)
					}
					most := before + d.makes
					if d.counts == "milk_bucket" || d.counts == "water_bucket" {
						most = 3
					}
					var target int32
					r.do(func() {
						main.Ents.InBox(geom.AABB{Min: geom.Vec3{X: 7, Y: 3, Z: 8}, Max: geom.Vec3{X: 10, Y: 6, Z: 11}}, func(e *entity.Entity) bool {
							if e != alice.body.Entity {
								target = int32(e.ID)
							}
							return true
						})
						meddle, at, fired, last = meddles[way], i, 0, ""
					})
					does := func(list ...in.Message) {
						for _, m := range list {
							_ = a.inbox.Push(m) // it may be gone already
						}
					}
					ticks := uint64(4)
					switch d.how {
					case "air":
						does(in.Use{Seq: 1})
						ticks = 8
					case "hold":
						does(in.Use{Seq: 1})
						a.wait(42)
						does(in.Dig{Action: in.ReleaseUse})
						if strings.HasPrefix(d.give, "crossbow") {
							a.wait(2)
							does(in.Use{Seq: 2})
						}
					case "block", "north":
						face, cursor := geom.Up, [3]float32{0.5, 1, 0.5} // a cushion goes as high as one clicks
						if d.how == "north" {
							face, cursor = geom.North, [3]float32{0.5, 0.5, 0}
						}
						does(in.UseOn{Pos: on, Face: face, Cursor: cursor, Seq: 1}, in.Use{Seq: 2})
					case "cow", "":
						does(in.Interact{Entity: target})
					case "hand":
						r.do(func() { r.entities.Select(alice.body, 5) })
						does(in.Interact{Entity: target})
					case "bag":
						does(in.Interact{Entity: target, Sneaking: true})
						a.wait(2)
						var id int32
						click := func(slot int, mode in.ClickMode) {
							r.do(func() {
								w := alice.screen.Window()
								if id = w.ID(); slot < 0 {
									slot += len(w.Slots)
								}
							})
							does(in.Click{Container: id, Slot: int16(slot), Mode: mode})
							a.wait(2)
						}
						click(-9, in.QuickMove)
						first := 0
						if d.give != "saddle" {
							first = 2
						}
						click(first, in.Pickup)
						click(-3, in.Pickup)
						does(in.CloseContainer{Container: id})
					case "feeds":
						does(in.Dig{Action: in.DropStack})
						ticks = 25
					case "swap":
						does(in.Dig{Action: in.SwapHands})
					case "drop":
						does(in.Dig{Action: in.DropOne})
					case "stack":
						does(in.Dig{Action: in.DropStack})
					}
					a.wait(ticks)
					enough, where := false, ""
					r.do(func() { enough, at, where = fired <= i, -1, last })
					if after := total(); after > most && !(d.sheds && way == "kills the animal") {
						t.Errorf("%s (%s, %s): %d of %s became %d when a plugin %s in event %d %s", d.give, d.how, d.scene, most, name, after, way, i, where)
						break
					} else if after < min(before, most)-1 && way != "removes everything" && where != "ItemSpawn" && where != "EntitySheds" { // what may not appear is lost on Paper, too
						t.Errorf("%s (%s, %s): only %d of %d %s are left when a plugin %s in event %d %s", d.give, d.how, d.scene, after, before, name, way, i, where)
						break
					}
					if enough {
						if where == "" && carries() == carried && d.how != "hand" && d.how != "feeds" {
							t.Errorf("%s (%s, %s): nothing happens to it", d.give, d.how, d.scene)
						}
						break
					}
				}
			}
		}
		if n := r.log.count("ERROR "); n > 0 {
			t.Errorf("%d errors: %.3000s", n, strings.Join(r.log.lines, "\n"))
		}
		r.stop(server.ExitOK)
	})
}
