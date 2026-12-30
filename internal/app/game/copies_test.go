package game

import (
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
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
	how                 string // "air", "block", "cow", "hold" or "drop"
	as                  key.Key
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
	{give: "water_bucket", counts: "cod_bucket", scene: "cod", how: "cow", as: "minecraft:cod"}, {give: "chest_minecart", scene: "rail", how: "block"}, {give: "white_candle", scene: "cake", how: "block", as: "minecraft:white_candle_cake"},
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
		r.run("gamerule minecraft:mob_griefing false")
		r.run("gamemode survival Alice")
		meddle, at, fired, last := func(event.Event) {}, -1, 0, ""
		for kind := event.Kind(1); kind < 400; kind++ {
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
			"takes the player away": func(event.Event) {
				if alice.body.Removed == entity.Alive && r.entities.Level(alice.body.Entity) == main {
					r.entities.Teleport(alice.body.Entity, entities.Place{Level: nether, Pos: geom.Vec3{X: 8.5, Y: 4, Z: 8.5}}, "PLUGIN")
				}
			},
			"kills the player":   func(event.Event) { r.entities.Kill(alice.body.Entity) },
			"removes everything": func(event.Event) { clean() },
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
		some := slices.Clone(deeds)
		if !*everyOddItem {
			rand.Shuffle(len(some), func(i, j int) { some[i], some[j] = some[j], some[i] })
			some = some[:5]
		}
		if one := os.Getenv("GOPHER_DEED"); one != "" {
			some = slices.DeleteFunc(slices.Clone(deeds), func(d deed) bool { return d.give+" "+d.scene != one })
		}
		for _, d := range some {
			name := d.counts
			if name == "" {
				name, _, _ = strings.Cut(d.give, "[")
			}
			if r.data.ID("minecraft:item", key.MC(name)) == registry.None {
				continue
			}
			names := []key.Key{key.MC(name)}
			if d.as != "" {
				names = append(names, d.as)
			}
			total := func() (n int) {
				here := true
				r.do(func() { here = r.sessions.ByName("Alice") != nil })
				if !here { // what was saved counts
					r.until("the inventory", func() bool {
						c, _ := r.disk.players.Load(t.Context(), idOf("Alice"))
						n = amount(c, names...)
						return c != nil
					})
				}
				r.do(func() {
					if alice.body.Dead() && here {
						n += amount(population{r.Game}.Save(alice.body.Entity), names...)
					}
					for _, l := range []*tick.Level{main, nether} {
						l.Ents.InBox(everywhere, func(e *entity.Entity) bool {
							if x := entities.LivingOf(e); x == nil || !x.Dead() {
								n += amount(population{r.Game}.Save(e), names...)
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
			for _, way := range ways {
				for i := range 60 {
					gone := false
					r.do(func() { at, gone = -1, r.sessions.ByName("Alice") == nil })
					if gone {
						a = r.join("Alice")
						alice = a.person()
					}
					_ = r.disk.players.Save(t.Context(), idOf("Alice"), nil)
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
						r.Execute("setblock 8 3 9 " + d.scene)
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
					most := before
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
						face := geom.Up
						if d.how == "north" {
							face = geom.North
						}
						does(in.UseOn{Pos: on, Face: face, Cursor: [3]float32{0.5, 0.5, 0.5}, Seq: 1}, in.Use{Seq: 2})
					case "cow":
						does(in.Interact{Entity: target})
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
					if after := total(); after > most {
						t.Errorf("%s (%s, %s): %d of %s became %d when a plugin %s in event %d %s", d.give, d.how, d.scene, most, name, after, way, i, where)
						break
					} else if after < min(before, most)-1 && way != "removes everything" && where != "ItemSpawn" { // what may not appear is lost on Paper, too
						t.Errorf("%s (%s, %s): only %d of %d %s are left when a plugin %s in event %d %s", d.give, d.how, d.scene, after, before, name, way, i, where)
						break
					}
					if enough {
						if where == "" && carries() == carried {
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
