package game

import (
	"flag"
	"fmt"
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

var everyOddItem = flag.Bool("odd-items", false, "try all odd items, which takes minutes for each version")

// absurd returns v with some of its numbers replaced by ones without any sense, and some lists made long.
func absurd(r *rand.Rand, v any) any {
	if r.IntN(3) == 0 {
		switch v.(type) {
		case int8:
			return []int8{-1, 0, 127, -128}[r.IntN(4)]
		case int32:
			return []int32{-1, 0, 1, math.MaxInt32, math.MinInt32, 1 << 20}[r.IntN(6)]
		case int64:
			return []int64{-1, 0, math.MaxInt64, math.MinInt64}[r.IntN(4)]
		case float32:
			return float32([]float64{math.NaN(), math.Inf(1), math.Inf(-1), -1, 0, 1e-40, 3e38, -3e38}[r.IntN(8)])
		case float64:
			return []float64{math.NaN(), math.Inf(1), math.Inf(-1), -1, 0, 1e-300, 1e300, -1e300}[r.IntN(8)]
		}
	}
	switch v := v.(type) {
	case *nbt.Compound:
		c := nbt.NewCompound()
		for k, x := range v.All() {
			c.Put(k, absurd(r, x))
		}
		return c
	case *nbt.List:
		l := &nbt.List{}
		times := 1
		if _, nested := first(v.Items).(*nbt.Compound); nested && r.IntN(4) == 0 {
			times = 200
		}
		for range times {
			for _, x := range v.Items {
				l.Append(absurd(r, x))
			}
		}
		return l
	}
	return v
}

func first(list []any) any {
	if len(list) == 0 {
		return nil
	}
	return list[0]
}

// oddities are items that have what no item has from the start.
var oddities = []string{
	`crossbow[charged_projectiles=[{id:"arrow",count:1},{id:"firework_rocket",count:1,components:{fireworks:{flight_duration:3b,explosions:[{shape:"star",colors:[I;1,2]}]}}}]]`,
	`crossbow[enchantments={multishot:255,quick_charge:255,piercing:255}]`,
	`bow[enchantments={power:255,punch:255,flame:255,infinity:255}]`,
	`iron_sword[enchantments={sharpness:255,knockback:255,fire_aspect:255,looting:255,sweeping_edge:255}]`,
	`mace[enchantments={density:255,breach:255,wind_burst:255}]`,
	`iron_pickaxe[enchantments={efficiency:255,fortune:255,unbreaking:255}]`,
	`iron_boots[enchantments={feather_falling:255,depth_strider:255,frost_walker:255,soul_speed:255,protection:255}]`,
	`iron_chestplate[enchantments={thorns:255,blast_protection:255}]`,
	`trident[enchantments={riptide:255,loyalty:255,channeling:255}]`, `trident[enchantments={riptide:255}]`,
	`firework_rocket[fireworks={flight_duration:3b,explosions:[{shape:"star",colors:[I;1,2],has_trail:1b}]}]`,
	`potion[potion_contents={potion:"swiftness",custom_effects:[{id:"speed",amplifier:5b,duration:9}]}]`,
	`splash_potion[potion_contents={custom_effects:[{id:"instant_damage",amplifier:5b,duration:9},{id:"levitation",amplifier:-1b,duration:900}]}]`,
	`lingering_potion[potion_contents={custom_effects:[{id:"instant_health",amplifier:5b,duration:9}]},potion_duration_scale=1f]`,
	`tipped_arrow[potion_contents={custom_effects:[{id:"poison",amplifier:5b,duration:9}]}]`,
	`suspicious_stew[suspicious_stew_effects=[{id:"blindness",duration:20}]]`,
	`bundle[bundle_contents=[{id:"stone",count:3},{id:"bundle",count:1,components:{bundle_contents:[{id:"dirt",count:9}]}}]]`,
	`shulker_box[container=[{slot:0,item:{id:"stone",count:3}},{slot:9,item:{id:"shulker_box",count:1}}]]`,
	`chest[container=[{slot:0,item:{id:"stone",count:3}}],block_entity_data={id:"chest",Items:[{Slot:3b,id:"stone",count:9}],CustomName:"a"}]`,
	`furnace[block_entity_data={id:"furnace",cooking_time_spent:3s,cooking_total_time:4s,lit_time_remaining:5s,Items:[{Slot:0b,id:"stone",count:9}]}]`,
	`hopper[block_entity_data={id:"hopper",TransferCooldown:8,Items:[{Slot:0b,id:"stone",count:9}]}]`,
	`brewing_stand[block_entity_data={id:"brewing_stand",BrewTime:3s,Fuel:3b}]`,
	`beacon[block_entity_data={id:"beacon",Levels:4,primary_effect:"speed"}]`,
	`campfire[block_entity_data={id:"campfire",CookingTimes:[I;1,2,3,4],CookingTotalTimes:[I;1,2,3,4],Items:[{Slot:0b,id:"beef",count:1}]}]`,
	`beehive[bees=[{entity_data:{id:"bee",Health:3f},ticks_in_hive:3,min_ticks_in_hive:4}]]`,
	`spawner[block_entity_data={id:"mob_spawner",Delay:3s,SpawnCount:4s,SpawnRange:4s,MinSpawnDelay:3s,MaxSpawnDelay:4s,MaxNearbyEntities:6s,RequiredPlayerRange:16s,SpawnData:{entity:{id:"cow"}}}]`,
	`oak_sign[block_entity_data={id:"sign",front_text:{messages:["a","b","c","d"]}}]`,
	`oak_door[block_state={half:"upper",open:"true"}]`, `oak_slab[block_state={type:"double"}]`, `chest[block_state={type:"left",facing:"north"}]`,
	`cow_spawn_egg[entity_data={id:"cow",Health:3f,Age:-4,Motion:[1d,2d,3d],Rotation:[1f,2f],fall_distance:3d,attributes:[{id:"max_health",base:20d}],active_effects:[{id:"speed",duration:5,amplifier:1b}]}]`,
	`cow_spawn_egg[entity_data={id:"slime",Size:3}]`, `cow_spawn_egg[entity_data={id:"tnt",fuse:3s,explosion_power:4f}]`,
	`cow_spawn_egg[entity_data={id:"creeper",ExplosionRadius:3b,Fuse:3s,ignited:1b}]`, `cow_spawn_egg[entity_data={id:"area_effect_cloud",Radius:3f,Duration:60,RadiusPerTick:0.1f,WaitTime:0}]`,
	`cow_spawn_egg[entity_data={id:"item",Item:{id:"stone",count:3},Age:3s}]`, `cow_spawn_egg[entity_data={id:"falling_block",Time:3,BlockState:{Name:"sand"}}]`,
	`cow_spawn_egg[entity_data={id:"fireball",ExplosionPower:3b,acceleration_power:0.1d}]`, `cow_spawn_egg[entity_data={id:"experience_orb",Value:3s,Count:4}]`,
	`cow_spawn_egg[entity_data={id:"cow",Passengers:[{id:"cow",Passengers:[{id:"pig"}]}]}]`,
	`armor_stand[entity_data={id:"armor_stand",Pose:{Head:[1f,2f,3f]},Small:1b,equipment:{head:{id:"stone",count:1}}}]`,
	`painting[entity_data={id:"painting",variant:"kebab",facing:2b}]`, `item_frame[entity_data={id:"item_frame",ItemRotation:3b,ItemDropChance:1f,Item:{id:"stone",count:3}}]`,
	`oak_boat[entity_data={id:"oak_boat",Passengers:[{id:"cow"}]}]`, `minecart[entity_data={id:"furnace_minecart",Fuel:30s,PushX:1d,PushZ:1d}]`,
	`cod_bucket[bucket_entity_data={Health:3f,Age:3}]`, `player_head[profile={name:"a",properties:[{name:"textures",value:"x"}]}]`,
	`filled_map[map_id=3,map_decorations={a:{type:"player",x:1d,z:2d,rotation:3f}}]`, `compass[lodestone_tracker={target:{dimension:"overworld",pos:[I;1,2,3]},tracked:1b}]`,
	`written_book[written_book_content={title:"a",author:"b",generation:2,pages:["a","b"]}]`, `writable_book[writable_book_content={pages:["a","b"]}]`,
	`white_banner[banner_patterns=[{pattern:"creeper",color:"red"}]]`, `decorated_pot[container=[{slot:0,item:{id:"stone",count:3}}]]`,
	`ominous_bottle[ominous_bottle_amplifier=3]`, `stone[lore=["a","b"],custom_name="a",repair_cost=3,max_stack_size=64]`, `iron_sword[max_damage=3,damage=2]`,
	`stick[use_remainder={id:"stick",count:3},consumable={consume_seconds:0.05f},food={nutrition:3,saturation:3f,can_always_eat:1b}]`,
	`stick[consumable={consume_seconds:0.05f,on_consume_effects:[{type:"teleport_randomly",diameter:16f},{type:"apply_effects",effects:[{id:"speed",duration:9}],probability:1f},{type:"clear_all_effects"}]}]`,
	`stick[equippable={slot:"head"},glider={},attribute_modifiers=[{type:"max_health",id:"a:b",amount:4d,operation:"add_value"},{type:"scale",id:"a:c",amount:4d,operation:"add_value"},{type:"movement_speed",id:"a:d",amount:4d,operation:"add_multiplied_total"},{type:"gravity",id:"a:e",amount:4d,operation:"add_value"},{type:"step_height",id:"a:f",amount:4d,operation:"add_value"},{type:"block_interaction_range",id:"a:g",amount:4d,operation:"add_value"},{type:"entity_interaction_range",id:"a:h",amount:4d,operation:"add_value"}]]`,
	`stick[tool={rules:[{blocks:"stone",speed:3f,correct_for_drops:1b}],default_mining_speed:2f,damage_per_block:3},max_damage=9,damage=3,max_stack_size=1]`,
	`stick[weapon={item_damage_per_attack:3,disable_blocking_for_seconds:3f},max_damage=9,damage=3,max_stack_size=1]`, `stick[blocks_attacks={block_delay_seconds:0.1f,damage_reductions:[{base:1f,factor:1f,horizontal_blocking_angle:90f}]}]`,
	`stick[attack_range={min_reach:0f,max_reach:3f,hitbox_margin:0.3f}]`, `stick[piercing_weapon={}]`, `stick[kinetic_weapon={delay_ticks:3,forward_movement:0.3f,damage_multiplier:2f,damage_conditions:{max_duration_ticks:30}}]`,
	`knowledge_book[recipes=["stick","oak_planks"]]`, `debug_stick[debug_stick_state={"minecraft:chest":"facing"}]`, `iron_spear[enchantments={lunge:255}]`, `trident[enchantments={impaling:255,channeling:255}]`,
	`stick[cooking_fuel={burn_time:3,speed_multiplier:2f}]`, `stick[brewing_fuel={uses:3,speed_multiplier:2f}]`, `stick[compostable={layers:3}]`, `chest[lock={items:"stick"}]`, `stick[dispense_behavior="spawn_egg"]`, `stick[block_transformer="axe"]`,
	`axolotl_bucket[bucket_entity_data={Health:3f,Age:3},axolotl/variant="gold"]`, `tropical_fish_bucket[tropical_fish/pattern="betty",tropical_fish/base_color="red"]`,
	`cow_spawn_egg[entity_data={id:"horse",Variant:3,equipment:{body:{id:"stone",count:3}}}]`, `cow_spawn_egg[entity_data={id:"villager",VillagerData:{type:"desert",profession:"farmer",level:3},Offers:{Recipes:[{buy:{id:"stone",count:1},sell:{id:"stone",count:9},maxUses:9,uses:0}]}}]`,
	`cow_spawn_egg[entity_data={id:"rabbit",RabbitType:3,TicksFrozen:130,Fire:30s,Air:30s}]`, `end_crystal[entity_data={id:"end_crystal",beam_target:[I;1,2,3],ShowBottom:1b}]`, `ender_eye[custom_name="a"]`,
	`shield[blocks_attacks={block_delay_seconds:0f,disable_cooldown_scale:1f,item_damage:{threshold:0f,base:1f,factor:1f},damage_reductions:[{base:1f,factor:0.5f,horizontal_blocking_angle:180f},{base:1f,factor:0.5f,horizontal_blocking_angle:180f,type:"mob_attack"}],bypassed_by:"#bypasses_shield"},damage=3]`,
	`stick[use_cooldown={seconds:3f,cooldown_group:"a:b"},consumable={}]`, `stick[death_protection={death_effects:[{type:"teleport_randomly",diameter:16f}]}]`, `stick[use_effects={speed_multiplier:0.3f}]`,
}

// TestOddItems gives a creative player what a changed client can make up, and lets it do everything with that.
func TestOddItems(t *testing.T) {
	inHaste(t, 10, func(t *testing.T, r *rig, _ *host) {
		random := rand.New(rand.NewPCG(1, 2))
		a, b := r.join("Alice"), r.join("Bob")
		r.run("gamerule minecraft:mob_griefing false")
		alice := a.person()
		types := r.disk.data.Reg["minecraft:data_component_type"].Keys
		var made []item.Stack
		keep := func(st item.Stack) {
			if st.Patch == nil {
				return
			}
			for range 6 {
				odd := st
				odd.Patch = &item.Patch{Removed: st.Patch.Removed}
				for _, v := range st.Patch.Set {
					odd.Patch.Set = append(odd.Patch.Set, item.Value{Type: v.Type, Data: absurd(random, v.Data)})
				}
				made = append(made, odd)
			}
		}
		r.do(func() {
			for i := range r.disk.data.Items {
				st := item.Stack{Item: registry.ID(i), Count: 1}
				if random.IntN(6) > 0 {
					continue
				}
				for at := range types {
					if v, ok := r.items.Default(st.Item, registry.ID(at)); ok {
						if _, opaque := v.(item.Opaque); !opaque && random.IntN(3) == 0 {
							st = r.items.With(st, registry.ID(at), absurd(random, v))
						}
					}
				}
				if st.Patch != nil {
					made = append(made, st)
				}
			}
		})
		for _, line := range oddities {
			r.run("clear Alice")
			if said := r.run("give Alice " + line); a.holds(0).Patch == nil {
				t.Logf("%s: %s", line, said)
				continue
			}
			keep(a.holds(0))
		}
		random.Shuffle(len(made), func(i, j int) { made[i], made[j] = made[j], made[i] })
		if !*everyOddItem {
			made = made[:40]
		}
		spot := geom.BlockPos{X: 8, Y: 3, Z: 8}
		for i, st := range made {
			if random.IntN(4) == 0 {
				st.Count = r.items.StackSize(st)
			}
			mode := []string{"creative", "survival"}[i%2]
			for _, line := range []string{"kill @e[type=!player]", "fill 4 4 4 12 8 12 air", "gamemode " + mode + " Alice", "gamemode survival Bob", "tp Alice 8.5 4 8.5", "tp Bob 9.5 4 10.5", "summon cow 7.5 4 9.5",
				"effect clear @a", "effect give @a resistance 9 9 true", "setblock 10 4 8 chest", "setblock 6 4 8 dispenser[facing=up]", "setblock 9 5 6 hopper", "setblock 9 4 6 furnace"} {
				r.Execute(line)
			}
			a.confirm()
			b.confirm()
			a.got, b.got = nil, nil
			var cow int32
			for _, e := range r.of("minecraft:cow") {
				cow = int32(e.ID)
			}
			r.do(func() {
				for slot := range 5 {
					alice.screen.Inv.Set(slot, st)
				}
				alice.body.Inventory.Set(36+random.IntN(5), st)
				for _, at := range []geom.BlockPos{{X: 6, Y: 4, Z: 8}, {X: 9, Y: 5, Z: 6}, {X: 9, Y: 4, Z: 6}} {
					for _, box := range r.blocks.Inventories(r.main().level, at, false) {
						box.Set(0, st)
					}
				}
			})
			start := time.Now()
			up := in.UseOn{Pos: spot, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}, Seq: 1}
			for _, m := range []in.Message{
				in.HeldSlot{Slot: 0}, in.Use{Seq: 1, Rot: geom.Rot{Pitch: 90}}, up, in.HeldSlot{Slot: 1}, in.Interact{Entity: cow}, in.Attack{Entity: cow}, in.Attack{Entity: int32(b.person().body.ID)},
				in.UseOn{Pos: geom.BlockPos{X: 10, Y: 4, Z: 8}, Face: geom.West, Seq: 2}, in.Click{Container: 1, Slot: 54, Mode: in.QuickMove}, in.CloseContainer{},
				in.UseOn{Pos: geom.BlockPos{X: 9, Y: 3, Z: 9}, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}, Seq: 3}, in.HeldSlot{Slot: 2}, in.Use{Seq: 4, Rot: geom.Rot{Pitch: -20}},
				in.Dig{Action: in.StartDig, Pos: geom.BlockPos{X: 8, Y: 3, Z: 10}, Face: geom.Up, Seq: 5}, in.Dig{Action: in.FinishDig, Pos: geom.BlockPos{X: 8, Y: 3, Z: 10}, Face: geom.Up, Seq: 6},
				in.HeldSlot{Slot: 3}, in.Dig{Action: in.SwapHands}, in.Dig{Action: in.Stab}, in.Command{Action: in.StartGliding}, in.Use{Off: true, Seq: 7},
			} {
				if a.inbox.Push(m) != nil {
					t.Fatalf("%s is gone after %s", a.name, r.describe(st))
				}
			}
			r.Execute("setblock 6 5 7 redstone_block")
			r.Execute("setblock 6 4 7 redstone_block")
			a.wait(4)
			_ = a.inbox.Push(in.Dig{Action: in.ReleaseUse})
			_ = a.inbox.Push(in.Dig{Action: in.DropOne})
			_ = a.inbox.Push(in.HeldSlot{Slot: 4})
			_ = a.inbox.Push(in.Dig{Action: in.DropStack})
			_ = a.inbox.Push(in.Dig{Action: in.StartDig, Pos: geom.BlockPos{X: 8, Y: 4, Z: 8}, Face: geom.Up, Seq: 8})
			a.wait(3)
			r.Execute("execute as @e[type=item] run damage @s 1000 minecraft:in_fire")
			a.wait(3)
			took := time.Since(start)
			r.do(func() {
				n := 0
				r.main().level.Ents.InBox(geom.AABB{Min: geom.Vec3{X: -1e9, Y: -1e9, Z: -1e9}, Max: geom.Vec3{X: 1e9, Y: 1e9, Z: 1e9}}, func(e *entity.Entity) bool {
					if r.data.Entities[e.Type].Key != "minecraft:slime" { // the largest falls apart into hundreds
						n++
					}
					if v := e.Body.Pos.X + e.Body.Pos.Y + e.Body.Pos.Z + e.Body.Vel.X + e.Body.Vel.Y + e.Body.Vel.Z; math.IsNaN(v) || math.IsInf(v, 0) {
						t.Errorf("an entity is at %v and moves by %v after %s", e.Body.Pos, e.Body.Vel, r.describe(st))
					}
					return true
				})
				if n > 700 {
					t.Errorf("%d entities after %s", n, r.describe(st))
				}
				for _, p := range []*person{alice, r.personOf(r.sessions.ByName("Bob").Body())} {
					l := &p.body.Living
					if v := float64(l.Health) + float64(l.Absorption) + float64(p.body.Food.Saturation); math.IsNaN(v) || math.IsInf(v, 0) || l.Health < 0 {
						t.Errorf("%s has %v health, %v absorption and %+v after %s", p.body.Name, l.Health, l.Absorption, p.body.Food, r.describe(st))
					}
				}
			})
			if took > time.Second { // or everything is slow at the moment
				r.Execute("kill @e[type=!player]")
				start = time.Now()
				a.wait(10)
				if usual := time.Since(start); took > 5*usual {
					t.Errorf("20 ticks take %v after %s, and half of them %v without it", took, r.describe(st), usual)
				}
			}
			for n := r.log.count("ERROR "); n > 0; n = 0 {
				t.Errorf("%d errors after %s: %.3000s", n, r.describe(st), fmt.Sprint(r.log.lines))
				r.log.mu.Lock()
				r.log.lines = nil
				r.log.mu.Unlock()
			}
			if r.sessions.ByName("Alice") == nil || t.Failed() && i > 400 {
				t.Fatalf("Alice is gone after %s", r.describe(st))
			}
		}
		r.stop(server.ExitOK)
	})
}

func (c *client) holds(slot int) (st item.Stack) {
	who := c.person()
	c.r.do(func() { st = who.screen.Inv.Get(slot) })
	return st
}

func (r *rig) describe(st item.Stack) string {
	text := nbt.Format(r.items.Encode(st))
	if len(text) > 600 {
		text = text[:600] + "..."
	}
	return text
}
