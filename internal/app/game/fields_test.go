package game

import (
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// savedByAll is what the files of all mobs can say.
const savedByAll = `CustomName:{text:"Rex",color:"red"},CustomNameVisible:1b,PersistenceRequired:1b,Silent:1b,Glowing:1b,Tags:["a","b"],Invulnerable:1b,NoGravity:1b,` +
	`TicksFrozen:20,PortalCooldown:17,CanPickUpLoot:1b,LeftHanded:1b,DeathLootTable:"minecraft:entities/pig",DeathLootTableSeed:77L,Team:"reds",` +
	`drop_chances:{mainhand:0.5f,head:2.0f},active_effects:[{id:"minecraft:speed",amplifier:3b,duration:900,ambient:1b,show_particles:0b,show_icon:0b,hidden_effect:{amplifier:1b,duration:4000}},{id:"minecraft:glowing",duration:-1}],` +
	`BukkitValues:{"plug:key":"v"},"Bukkit.Aware":0b,"Bukkit.updateLevel":2,"Paper.Origin":[1.0d,2.0d,3.0d],"Paper.SpawnReason":"BREEDING","Paper.FreezeLock":1b,"Paper.FromMobSpawner":1b,"Paper.ShouldBurnInDay":0b,` +
	`"Spigot.ticksLived":5000,WorldUUIDLeast:5L,WorldUUIDMost:6L,data:{x:1b},home_radius:12,home_pos:[I;1,2,3],last_hurt_by_mob:[I;9,8,7,6],ticks_since_last_hurt_by_mob:3,` +
	`HurtTime:0s,HasVisualFire:1b,fall_distance:0.0d,locator_bar_icon:{style:"minecraft:bowtie",color:255},current_impulse_context_reset_grace_time:5,Fire:-1s,` +
	`leash:[I;5,6,7],unknown_of_tomorrow:{a:[1,2,3]}`

const savedGear = `equipment:{mainhand:{id:"minecraft:iron_sword",count:1,components:{"minecraft:damage":7,"minecraft:custom_name":"Edge"}},offhand:{id:"minecraft:shield",count:1},head:{id:"minecraft:iron_helmet",count:1},chest:{id:"minecraft:iron_chestplate",count:1},legs:{id:"minecraft:iron_leggings",count:1},feet:{id:"minecraft:iron_boots",count:1}}`

const savedOffers = `Offers:{Recipes:[{buy:{id:"minecraft:emerald",count:3},sell:{id:"minecraft:bread",count:6},maxUses:16,uses:5,xp:2,priceMultiplier:0.05f,demand:4,specialPrice:-2,rewardExp:0b,"Paper.IgnoreDiscounts":1b},{buy:{id:"minecraft:wheat",count:20},buyB:{id:"minecraft:book",count:1},sell:{id:"minecraft:emerald",count:1},maxUses:12,uses:0,xp:1,priceMultiplier:0.05f,demand:0,specialPrice:0,rewardExp:1b}]}`

const savedGossip = `Gossips:[{Type:"major_negative",Value:25,Target:[I;1,2,3,4]},{Type:"trading",Value:5,Target:[I;1,2,3,5]}],LastGossipDecay:900L`

const (
	savedAnger = `anger_end_time:9000000L,angry_at:[I;1,2,3,4]`
	savedRaid  = `CanJoinRaid:1b,PatrolLeader:1b,Patrolling:1b,patrol_target:[I;100,64,100],Wave:3,RaidId:7`
	savedYoung = `Age:-3000,ForcedAge:40,AgeLocked:1b`
	savedLove  = `Age:0,InLove:300,LoveCause:[I;1,2,3,4]`
)

// savedFields is what the files of each kind of mob can say besides that. A | stands between several of them.
var savedFields = map[string]string{
	"allay":            `DuplicationCooldown:500L,Inventory:[{id:"minecraft:cookie",count:12}],Brain:{memories:{"minecraft:liked_player":{value:[I;1,2,3,4]},"minecraft:liked_noteblock":{value:{dimension:"minecraft:overworld",pos:[I;1,2,3]}},"minecraft:liked_noteblock_cooldown_ticks":{value:400}}},listener:{selector:{tick:-1L},event_delay:0},equipment:{mainhand:{id:"minecraft:cookie",count:1}}`,
	"armadillo":        savedLove + `,state:"scared",scute_time:4000|` + savedYoung,
	"axolotl":          `Variant:4,FromBucket:1b,Age:-500,Air:5000s,Brain:{memories:{"minecraft:has_hunting_cooldown":{value:1b,ttl:1500L}}}`,
	"bat":              `BatFlags:1b`,
	"bee":              savedAnger + `,HasNectar:1b,HasStung:0b,TicksSincePollination:55,CannotEnterHiveTicks:33,CropsGrownSincePollination:4,flower_pos:[I;4,5,6],hive_pos:[I;7,8,9],Age:-900`,
	"blaze":            savedGear,
	"bogged":           savedGear + `,sheared:1b`,
	"camel":            savedLove + `,Tame:1b,Bred:1b,Temper:0,EatingHaystack:0b,LastPoseTick:-55L,equipment:{saddle:{id:"minecraft:saddle",count:1}}`,
	"camel_husk":       `Tame:1b,Bred:1b,LastPoseTick:-55L,equipment:{saddle:{id:"minecraft:saddle",count:1}}`,
	"cat":              `Owner:[I;1,2,3,4],Sitting:1b,CollarColor:3b,variant:"minecraft:calico",sound_variant:"minecraft:classic",Age:-100`,
	"chicken":          `EggLayTime:4321,IsChickenJockey:1b,variant:"minecraft:cold",sound_variant:"minecraft:classic",` + savedYoung,
	"cod":              `FromBucket:1b`,
	"copper_golem":     `next_weather_age:700000L,weather_state:"weathered",equipment:{mainhand:{id:"minecraft:dirt",count:16},saddle:{id:"minecraft:poppy",count:1}},Brain:{memories:{"minecraft:visited_block_positions":{value:[{dimension:"minecraft:overworld",pos:[I;1,2,3]}],ttl:400L},"minecraft:transport_items_cooldown_ticks":{value:77}}}|next_weather_age:-2L,weather_state:"oxidized"|next_weather_age:-1L`,
	"cow":              `variant:"minecraft:warm",sound_variant:"minecraft:moody",` + savedLove,
	"creaking":         savedGear,
	"creeper":          `Fuse:25s,ExplosionRadius:7b,ignited:0b,powered:1b`,
	"dolphin":          `Moistness:1200,GotFish:1b,Air:2000s,Age:-20`,
	"donkey":           `Tame:1b,Bred:1b,Temper:12,EatingHaystack:1b,ChestedHorse:1b,Owner:[I;1,2,3,4],Items:[{Slot:2b,id:"minecraft:diamond",count:7},{Slot:14b,id:"minecraft:stone",count:64,components:{"minecraft:custom_name":"S"}}],equipment:{saddle:{id:"minecraft:saddle",count:1}},Age:0`,
	"drowned":          savedGear + `,IsBaby:1b,CanBreakDoors:1b,InWaterTime:-1,DrownedConversionTime:-1`,
	"enderman":         savedAnger + `,carriedBlockState:{Name:"minecraft:grass_block",Properties:{snowy:"true"}}`,
	"endermite":        `Lifetime:700,PlayerSpawned:1b`,
	"evoker":           savedRaid + `,SpellTicks:20,` + savedGear,
	"fox":              `Sitting:1b,Crouching:0b,Sleeping:0b,Trusted:[[I;1,2,3,4],[I;5,6,7,8],[I;9,10,11,12]],Type:"snow",equipment:{mainhand:{id:"minecraft:emerald",count:1}},` + savedYoung,
	"frog":             `variant:"minecraft:warm",Brain:{memories:{"minecraft:is_pregnant":{value:{}}}},Age:0`,
	"ghast":            `ExplosionPower:4b`,
	"goat":             `HasLeftHorn:0b,HasRightHorn:1b,IsScreamingGoat:1b,Brain:{memories:{"minecraft:long_jump_cooling_down":{value:300},"minecraft:ram_cooldown_ticks":{value:200}}},` + savedYoung,
	"happy_ghast":      `still_timeout:5,equipment:{body:{id:"minecraft:blue_harness",count:1}},Age:0|Age:-7000`,
	"hoglin":           `CannotBeHunted:1b,IsImmuneToZombification:1b,TimeInOverworld:0,Age:-99`,
	"horse":            `Tame:1b,Bred:1b,Temper:12,EatingHaystack:0b,Variant:771,Owner:[I;1,2,3,4],equipment:{saddle:{id:"minecraft:saddle",count:1},body:{id:"minecraft:diamond_horse_armor",count:1}},attributes:[{id:"minecraft:max_health",base:27.0d},{id:"minecraft:movement_speed",base:0.31d},{id:"minecraft:jump_strength",base:0.88d}],Health:26.0f,"Bukkit.MaxDomestication":77`,
	"husk":             savedGear + `,IsBaby:1b,CanBreakDoors:1b,InWaterTime:50,DrownedConversionTime:-1`,
	"illusioner":       savedRaid + `,SpellTicks:20,` + savedGear,
	"iron_golem":       savedAnger + `,PlayerCreated:1b,Health:33.0f`,
	"llama":            `Tame:1b,Bred:1b,Temper:12,ChestedHorse:1b,Strength:4,Variant:2,Owner:[I;1,2,3,4],Items:[{Slot:0b,id:"minecraft:diamond",count:7},{Slot:11b,id:"minecraft:stone",count:64}],equipment:{body:{id:"minecraft:red_carpet",count:1}}`,
	"magma_cube":       `Size:3,wasOnGround:1b`,
	"mooshroom":        `Type:"brown",stew_effects:[{id:"minecraft:saturation",duration:7}],` + savedYoung,
	"mule":             `Tame:1b,Bred:1b,ChestedHorse:1b,Items:[{Slot:2b,id:"minecraft:diamond",count:7}],Owner:[I;1,2,3,4]`,
	"nautilus":         `Owner:[I;1,2,3,4],Sitting:0b,equipment:{saddle:{id:"minecraft:saddle",count:1},body:{id:"minecraft:iron_nautilus_armor",count:1}},Age:0`,
	"ocelot":           `Trusting:1b,Age:-20`,
	"panda":            `MainGene:"brown",HiddenGene:"lazy",equipment:{mainhand:{id:"minecraft:bamboo",count:1}},Age:0`,
	"parched":          savedGear,
	"parrot":           `Owner:[I;1,2,3,4],Sitting:1b,Variant:4`,
	"phantom":          `size:5,anchor_pos:[I;7,90,7]`,
	"pig":              `variant:"minecraft:cold",sound_variant:"minecraft:classic",equipment:{saddle:{id:"minecraft:saddle",count:1}},Age:0`,
	"piglin":           `CannotHunt:1b,IsImmuneToZombification:1b,TimeInOverworld:0,Inventory:[{id:"minecraft:gold_nugget",count:12},{id:"minecraft:stone",count:64}],equipment:{mainhand:{id:"minecraft:crossbow",count:1},offhand:{id:"minecraft:gold_ingot",count:1}},Brain:{memories:{"minecraft:admiring_item":{value:1b,ttl:99L},"minecraft:universal_anger":{value:1b,ttl:300L},"minecraft:angry_at":{value:[I;1,2,3,4],ttl:300L},"minecraft:hunted_recently":{value:1b,ttl:1200L}}}|IsBaby:1b,IsImmuneToZombification:0b,TimeInOverworld:100`,
	"piglin_brute":     `IsImmuneToZombification:1b,Brain:{memories:{"minecraft:home":{value:{dimension:"minecraft:the_nether",pos:[I;1,2,3]}}}},` + savedGear,
	"pillager":         savedRaid + `,Inventory:[{id:"minecraft:arrow",count:3}],` + savedGear,
	"polar_bear":       savedAnger + `,` + savedYoung,
	"pufferfish":       `PuffState:2,FromBucket:1b`,
	"rabbit":           `RabbitType:5,MoreCarrotTicks:33,Age:-60|RabbitType:99`,
	"ravager":          savedRaid + `,AttackTick:3,RoarTick:4,StunTick:5`,
	"salmon":           `type:"large",FromBucket:1b`,
	"sheep":            `Color:5b,Sheared:1b,` + savedYoung,
	"shulker":          `AttachFace:3b,Peek:0b,Color:4b,APX:1`,
	"skeleton":         savedGear + `,StrayConversionTime:-1|StrayConversionTime:200`,
	"skeleton_horse":   `SkeletonTrap:0b,SkeletonTrapTime:0,Tame:1b,Owner:[I;1,2,3,4],equipment:{saddle:{id:"minecraft:saddle",count:1}}`,
	"slime":            `Size:3,wasOnGround:1b`,
	"sniffer":          `Age:-40,Brain:{memories:{"minecraft:sniffer_explored_positions":{value:[{dimension:"minecraft:overworld",pos:[I;1,2,3]},{dimension:"minecraft:overworld",pos:[I;4,2,3]}]},"minecraft:sniff_cooldown":{value:{},ttl:3000L}}}`,
	"snow_golem":       `Pumpkin:0b`,
	"squid":            `Age:-10`,
	"glow_squid":       `DarkTicksRemaining:0,Age:-10`,
	"strider":          `equipment:{saddle:{id:"minecraft:saddle",count:1}},Age:0`,
	"sulfur_cube":      `Size:1,wasOnGround:1b,pickup_timer:50,fuse:-1,from_bucket:1b,Age:0,equipment:{body:{id:"minecraft:oak_planks",count:1}}`,
	"tadpole":          `Age:300,FromBucket:1b,AgeLocked:1b`,
	"trader_llama":     `Tame:1b,Strength:3,ChestedHorse:1b,Variant:1,DespawnDelay:30000,Owner:[I;1,2,3,4],Items:[{Slot:0b,id:"minecraft:diamond",count:7}]`,
	"tropical_fish":    `Variant:67371265,FromBucket:1b`,
	"turtle":           `has_egg:1b,Age:0`,
	"vex":              `bound_pos:[I;3,4,5],life_ticks:900,owner:[I;1,2,3,4],` + savedGear,
	"villager":         `VillagerData:{type:"minecraft:snow",profession:"minecraft:farmer",level:3},Xp:88,FoodLevel:5b,LastRestock:77L,RestocksToday:1,Inventory:[{id:"minecraft:bread",count:9},{id:"minecraft:wheat_seeds",count:3}],Brain:{memories:{"minecraft:home":{value:{dimension:"minecraft:overworld",pos:[I;1,2,3]}},"minecraft:job_site":{value:{dimension:"minecraft:overworld",pos:[I;4,2,3]}},"minecraft:last_slept":{value:12000L}}},` + savedOffers + `,` + savedGossip + `|VillagerData:{type:"minecraft:desert",profession:"minecraft:none",level:1},Age:-6000`,
	"vindicator":       savedRaid + `,Johnny:1b,` + savedGear,
	"wandering_trader": `DespawnDelay:33000,wander_target:[I;5,6,7],Inventory:[{id:"minecraft:apple",count:9}],Age:0,` + savedOffers,
	"warden":           `anger:{suspects:[{uuid:[I;1,2,3,4],anger:79},{uuid:[I;4,2,3,4],anger:30}]},listener:{selector:{tick:-1L},event_delay:0},Brain:{memories:{"minecraft:dig_cooldown":{value:{},ttl:1200L},"minecraft:is_emerging":{value:{},ttl:100L}}}`,
	"witch":            savedRaid,
	"wither":           `Invul:100`,
	"ender_dragon":     `DragonPhase:3,DragonDeathTime:0,Health:77.0f`,
	"wither_skeleton":  savedGear,
	"wolf":             `Owner:[I;1,2,3,4],Sitting:1b,CollarColor:3b,variant:"minecraft:ashen",sound_variant:"minecraft:grumpy",equipment:{body:{id:"minecraft:wolf_armor",count:1,components:{"minecraft:damage":9,"minecraft:dyed_color":255}}},` + savedAnger + `,` + savedLove,
	"zoglin":           `IsBaby:1b,` + savedGear,
	"zombie":           savedGear + `,IsBaby:1b,CanBreakDoors:1b,InWaterTime:20,DrownedConversionTime:-1`,
	"zombie_horse":     `Tame:1b,Bred:1b,equipment:{saddle:{id:"minecraft:saddle",count:1}}`,
	"zombie_nautilus":  `Owner:[I;1,2,3,4],equipment:{saddle:{id:"minecraft:saddle",count:1}}`,
	"zombie_villager":  `ConversionTime:2500,ConversionPlayer:[I;1,2,3,4],VillagerData:{type:"minecraft:snow",profession:"minecraft:farmer",level:3},Xp:88,VillagerDataFinalized:1b,` + savedOffers + `,` + savedGossip + `,` + savedGear,
	"zombified_piglin": savedAnger + `,IsBaby:1b,CanBreakDoors:1b,InWaterTime:-1,DrownedConversionTime:-1,` + savedGear,
}

// lost lists what is in one saved form and not, or something else, in another one. Lists may have another order.
func lost(path string, a, b any) (list []string) {
	switch x := a.(type) {
	case *nbt.Compound:
		if y, ok := b.(*nbt.Compound); ok {
			for name, v := range x.All() {
				if w, has := y.Get(name); !has {
					list = append(list, path+"."+name)
				} else {
					list = append(list, lost(path+"."+name, v, w)...)
				}
			}
			return list
		}
	case *nbt.List:
		if y, ok := b.(*nbt.List); ok && x.Len() == y.Len() {
			for _, v := range x.Items {
				if !slices.ContainsFunc(y.Items, func(w any) bool { return lost("", v, w) == nil }) {
					list = append(list, path)
				}
			}
			return list
		}
	}
	if !nbt.Equal(a, b) {
		return []string{path}
	}
	return nil
}

// TestMobsComeBackFromTheDisk loads and saves every kind of mob with everything that it can have, twice.
func TestMobsComeBackFromTheDisk(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		r.do(func() {
			for i := range r.data.Entities {
				if !r.data.Entities[i].Is("Mob") {
					continue
				}
				id := string(r.data.Entities[i].Key)
				for _, own := range strings.Split(savedFields[id[len("minecraft:"):]], "|") {
					v, err := nbt.Parse("{" + savedByAll + "," + own + "}")
					if err != nil {
						t.Fatalf("%s: %v", id, err)
					}
					saved := v.(*nbt.Compound).Put("id", id).Put("UUID", []int32{int32(registry.ID(i)), 7, 7, 7}).Put("Pos", nbt.NewList(nbt.Double, 0.5, 4.0, 0.5))
					for _, time := range []string{"first", "second"} {
						e, err := r.entities.Load(saved.Clone())
						if err != nil {
							t.Fatalf("%s: %v", id, err)
						}
						again := r.entities.Save(e)
						for _, name := range lost("", saved, again) {
							if !strings.HasPrefix(name, ".carriedBlockState") { // newer versions write states in another way
								t.Errorf("%s has not kept %s the %s time", id, name[1:], time)
							}
						}
						saved = again
					}
				}
			}
		})
	})
}
