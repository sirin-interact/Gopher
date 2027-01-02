package game

import (
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"reflect"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// stampede lets players, operators and a plugin do anything to every kind of being, everywhere at once. It belongs to the tick goroutine
// but for what crowd has.
type stampede struct {
	*chaos
	*rig
	crowd   *stampede // the same with random numbers of its own, for the goroutine of the test
	h       *host
	kinds   []registry.ID // of all beings
	names   []string      // that are in their files
	ids     []int32       // of whom the plugin has heard
	depth   int
	players []*client
	last    [40]string
	done    int
	opened  int // arenas
	closing bool
	gone    map[string]string // events about somebody who is gone, and who told of them
	counts  bool              // every emerald has a number of its own, and nobody can copy things or close worlds
	marks   int32             // the last number
	where   map[int32]string  // who had which emerald
}

const (
	crowdSize = 24
	mostWild  = 350 // beings before some have to go
)

var stampedeGear = strings.Fields(`
	saddle lead wheat carrot bone cod salmon tropical_fish_bucket bucket water_bucket shears golden_apple gold_ingot diamond hay_block iron_ingot name_tag chest white_carpet iron_horse_armor
	wolf_armor white_harness copper_nautilus_armor golden_dandelion dandelion slime_ball spider_eye seagrass bamboo sweet_berries torchflower_seeds cactus warped_fungus crimson_fungus
	carrot_on_a_stick warped_fungus_on_a_stick amethyst_shard honeycomb iron_axe diamond_sword brush glass_bottle poppy wither_rose flint_and_steel red_dye rotten_flesh sugar apple
	splash_potion lingering_potion snowball ender_pearl wind_charge bow trident milk_bucket cookie red_mushroom rabbit_foot emerald
	zombie_spawn_egg cow_spawn_egg villager_spawn_egg horse_spawn_egg wither_skeleton_skull soul_sand end_crystal carved_pumpkin iron_block copper_block
`)

var stampedeBlocks = strings.Fields(`
	water lava stone air fire soul_sand magma_block powder_snow cobweb white_bed[part=head] bell composter bee_nest[honey_level=5] beehive infested_stone stone_bricks copper_chest chest
	sand turtle_egg sniffer_egg frogspawn lily_pad bamboo carrots[age=7] sweet_berry_bush[age=3] cave_vines[berries=true] campfire note_block jukebox sculk_shrieker[can_summon=true] sculk_sensor
	oak_door[half=lower] oak_leaves cactus wither_rose nether_portal end_portal tnt redstone_block target gold_block creaking_heart tripwire stone_pressure_plate oak_fence rail
	dispenser{Items:[{Slot:0b,id:"minecraft:zombie_spawn_egg",count:9}]} spawner{Delay:0s,MinSpawnDelay:1s,MaxSpawnDelay:5s,SpawnData:{entity:{id:"minecraft:silverfish"}}}
`)

func newStampede(r *rig, h *host, seed uint64) *stampede {
	x := &stampede{chaos: &chaos{Rand: rand.New(rand.NewPCG(seed, 11)), data: r.disk.data}, rig: r}
	x.crowd = &stampede{chaos: &chaos{Rand: rand.New(rand.NewPCG(seed, 12)), data: r.disk.data}, rig: r}
	for i := range r.data.Entities {
		if r.data.Entities[i].Is("Mob") {
			x.kinds = append(x.kinds, registry.ID(i))
		}
	}
	x.crowd.kinds = x.kinds
	x.counts, x.where, x.marks = (seed+seed>>32)%3 != 0, map[int32]string{}, int32(seed>>32)<<26
	x.crowd.marks = x.marks + 1<<25
	x.crowd.counts = x.counts
	x.names = strings.Fields(`
		Age Air AngerTime AngryAt AttachFace AttackTick Brain Bred CanJoinRaid CannotHunt CollarColor Color ConversionTime CropsGrownSincePollination DarkTicksRemaining DeathTime DespawnDelay
		DrownedConversionTime DuplicationCooldown EatingHaystack EggLayTime ExplosionPower ExplosionRadius Fire Fuse GotFish HasNectar HasStung Health InLove InWaterTime Inventory Invul Invulnerable
		IsBaby IsImmuneToZombification Items LastPoseTick Lifetime Moistness MoreCarrotTicks Motion NoAI NoGravity Offers Owner PatrolLeader Patrolling Peek PersistenceRequired PlayerCreated PuffState
		RaidId Wave RestocksToday RoarTick Rotation Sheared Sitting Size SpellTicks Strength StrayConversionTime StunTick Tame Temper TicksFrozen TicksSincePollination TimeInOverworld Trusted Variant
		VillagerData Xp anger anger_end_time angry_at attributes bound_pos carriedBlockState equipment fall_distance flower_pos fuse has_egg hive_pos home_pos home_radius ignited life_ticks next_weather_age
		owner patrol_target pickup_timer powered scute_time size state still_timeout type wander_target DragonPhase drop_chances CustomName AbsorptionAmount Tags
	`)
	x.meddles(h)
	return x
}

func (x *stampede) did(format string, a ...any) {
	x.last[x.done%len(x.last)] = strings.Repeat("> ", x.depth) + fmt.Sprintf(format, a...)
	x.done++
}

func one[T any](x *stampede, list []T) T { return list[x.IntN(len(list))] }

func (x *stampede) kind() string { return string(x.data().Entities[one(x, x.kinds)].Key) }

func (x *stampede) data() *registry.Data { return x.rig.disk.data }

// --- the plugin ---------------------------------------------------------------------------------------------------------

// meddles lets a plugin hear of everything and get in the way of it.
func (x *stampede) meddles(h *host) {
	x.h = h
	often := []event.Kind{event.KindEntityMove, event.KindPlayerMove, event.KindVehicleMove, event.KindBlockPhysics, event.KindInsideBlock, event.KindTracking, event.KindTickEnd, event.KindGameNoise, event.KindEntityInteract, event.KindClientTick, event.KindEntityAirChange, event.KindArrowBodyCount}
	for kind := range event.Kind(512) {
		switch kind {
		case event.KindPlayerLogin, event.KindAsyncPlayerPreLogin, event.KindAsyncChat, event.KindAsyncTabComplete, event.KindServerListPing, event.KindPlayerHandshake, event.KindPlayerConfigured, event.KindChunkGenerate,
			event.KindGuestArrival, event.KindGuestGone, event.KindGuestClick, event.KindGuestMessage, event.KindGuestPack, event.KindGuestSettings:
			continue
		}
		odds := 12
		if slices.Contains(often, kind) {
			odds = 3000
		}
		h.On(kind, func(e event.Event) {
			x.knows(e)
			x.overhears(e)
			if x.depth < 3 && x.IntN(odds) == 0 {
				x.depth++
				x.did("in %T", e)
				x.meddle()
				x.depth--
			}
			if c, ok := e.(interface{ SetCancelled(bool) }); ok && x.IntN(odds) == 0 {
				c.SetCancelled(true)
			}
			if c, ok := e.(*event.EntityTarget); ok && x.IntN(10) == 0 {
				c.Target = one(x, x.ids)
			}
		})
	}
}

// knows makes sure that plugins can ask about the beings that an event is about.
func (x *stampede) knows(e event.Event) {
	switch e.(type) {
	case *event.PlayerSpawnPlace, *event.Tracking, *event.EntityExplode: // not in the world yet, or no longer
		return
	}
	v := reflect.ValueOf(e).Elem()
	for _, name := range [...]string{"ID", "P", "Mother", "Father", "Holder", "Projectile", "Arrow", "Orb", "Hook", "Bolt", "Into", "Other", "It"} {
		f := v.FieldByName(name)
		if !f.IsValid() || f.Kind() != reflect.Int32 || f.Int() <= 0 {
			continue
		}
		if _, err := x.h.core.EntityInfo(int32(f.Int())); err != nil {
			if what := fmt.Sprintf("%T names somebody who is gone as %s", e, name); x.gone[what] == "" {
				if x.gone == nil {
					x.gone = map[string]string{}
				}
				who := "in no world"
				for i, l := range x.lands {
					if l != nil && l.level != nil && l.level.Ents != nil {
						if e := l.level.Ents.ByID(entity.ID(f.Int())); e != nil {
							who = fmt.Sprintf("%T in world %d %s, closed: %v", e.Logic, i, e.Dim, l.closed)
						}
					}
				}
				x.gone[what] = who + "\n" + string(debug.Stack())
			}
		}
	}
}

// overhears remembers whom an event is about. They come first.
func (x *stampede) overhears(e event.Event) {
	add := func(id int32) {
		if id > 0 {
			x.ids = append([]int32{id}, x.ids[:min(len(x.ids), 30)]...)
		}
	}
	v := reflect.ValueOf(e).Elem()
	for i := range v.NumField() {
		switch f := v.Field(i); f.Kind() {
		case reflect.Int32:
			add(int32(f.Int()))
		case reflect.Struct:
			if info, ok := f.Interface().(event.EntityInfo); ok {
				add(info.ID)
			}
		}
	}
}

func (x *stampede) anybody() int32 {
	if len(x.ids) == 0 {
		return 1
	}
	return x.ids[min(x.IntN(len(x.ids)), x.IntN(len(x.ids)))]
}

func (x *stampede) loc() plugapi.Loc {
	at := plugapi.Loc{W: x.Int32N(int32(len(x.lands))), X: float64(x.IntN(40)), Y: float64(4 + x.IntN(4)), Z: float64(x.IntN(40)), Yaw: 90}
	if x.IntN(5) == 0 {
		at.X = float64(x.IntN(4000) - 2000) // nobody has loaded that
	}
	return at
}

// meddle does something to somebody, on the tick goroutine.
func (x *stampede) meddle() {
	c, id, other := x.h.core, x.anybody(), x.anybody()
	what := x.IntN(20)
	if x.IntN(40) == 0 {
		what = 20
	}
	x.did("op %d on %d and %d", what, id, other)
	switch what {
	case 0, 1, 2:
		if p, _ := c.EntityInfo(id); p.Type != int32(x.data().ID("minecraft:entity_type", "minecraft:player")) {
			_ = c.EntityRemove(id)
		}
	case 3, 4, 5:
		_ = c.EntityDamage(id, 1e6, -1, other)
	case 6, 7, 8:
		_, _ = c.EntityTeleport(id, x.loc(), "PLUGIN", uint32(x.IntN(4)))
	case 9:
		_, _ = c.EntityRide(id, other, x.IntN(4) > 0)
	case 10:
		_, _ = c.EntityEject(id)
	case 11, 12:
		_ = c.EntityTarget(id, []int32{0, other, id}[x.IntN(3)])
	case 13:
		_ = c.EntitySetEquip(id, uint8(x.IntN(9)), x.stack(), 2)
	case 14:
		_, _ = c.EntityLead(id, []int32{0, other}[x.IntN(2)])
	case 15:
		_ = c.EntityVelocity(id, geom.Vec3{X: x.Float64()*8 - 4, Y: x.Float64()*8 - 4, Z: x.Float64()*8 - 4})
	case 16:
		_, _ = c.WorldSpawn(x.loc(), int32(one(x, x.kinds)), nil, "CUSTOM")
	case 17:
		_, _ = c.WorldExplode(x.loc(), 3, true, true, other)
	case 18:
		x.rewrites(entity.ID(id))
	case 19:
		_, _ = c.EntityEffectAdd(id, x.Int32N(33), 200, x.Int32N(3), 0)
	case 20:
		x.shutters()
	}
}

const arenaKey key.Key = "minecraft:arena"

// shutters closes the world that the plugin has made, whoever is in there, or makes it again.
func (x *stampede) shutters() {
	if x.closing || x.counts {
		return // it hears what goes with the world
	}
	x.closing = true
	defer func() { x.closing = false }()
	c := x.h.core
	for l := range x.all() {
		if l.level.Dim.Key != arenaKey {
			continue
		}
		players, _ := c.WorldPlayers(int32(l.level.Index))
		for _, id := range players {
			_, _ = c.EntityTeleport(id, plugapi.Loc{X: 8, Y: 5, Z: 8}, "PLUGIN", 0)
		}
		gone, err := c.WorldUnload(int32(l.level.Index), x.IntN(2) == 0)
		x.did("the arena closes: %v, %v", gone, err)
		return
	}
	w := arena(stoneFloor)
	w.Env = uint8(x.IntN(3))
	_, err := c.WorldCreate(w)
	x.did("the arena opens: %v", err)
	if err == nil {
		x.opened++
	}
}

func (x *stampede) find(id entity.ID) *entity.Entity {
	for l := range x.all() {
		if e := l.level.Ents.ByID(id); e != nil {
			return e
		}
	}
	return nil
}

func (x *stampede) rewrites(id entity.ID) {
	if e := x.find(id); e != nil {
		if _, ok := e.Logic.(*entities.Mob); ok {
			_ = x.entities.Rewrite(e, x.spoils(x.entities.Save(e)))
		}
	}
}

func (x *stampede) stack() item.Stack {
	if x.counts && x.IntN(3) == 0 {
		x.marks++
		return x.items.With(item.Stack{Item: x.data().ID("minecraft:item", "minecraft:emerald"), Count: 1}, x.data().ID("minecraft:data_component_type", "minecraft:custom_data"), nbt.NewCompound().Put(mark, x.marks))
	}
	id := x.data().ID("minecraft:item", key.MC(one(x, stampedeGear)))
	if id == registry.None {
		return item.Stack{}
	}
	return item.Stack{Item: id, Count: 1 + x.Int32N(5)}
}

const mark = "mark"

// gem is the saved form of an emerald.
func (x *stampede) gem(slot string) string {
	x.marks++
	return fmt.Sprintf(`{%sid:"minecraft:emerald",count:1,components:{"minecraft:custom_data":{%s:%d}}}`, slot, mark, x.marks)
}

// carriers are orders for beings with emeralds.
func (x *stampede) carriers(at string) []string {
	return []string{
		fmt.Sprintf("summon %s %s {ChestedHorse:1b,Tame:1b,Strength:5,Items:[%s,%s]}", one(x, []string{"donkey", "mule", "llama", "trader_llama"}), at, x.gem("Slot:0b,"), x.gem("Slot:9b,")),
		fmt.Sprintf("summon %s %s {CanPickUpLoot:1b,drop_chances:{mainhand:2f,head:2f,saddle:2f,body:2f},equipment:{mainhand:%s,head:%s}}", one(x, []string{"zombie", "fox", "piglin", "skeleton", "allay", "villager", "zombie_villager", "drowned", "husk"}), at, x.gem(""), x.gem("")),
		fmt.Sprintf("summon %s %s {drop_chances:{saddle:2f,body:2f},Tame:1b,equipment:{saddle:%s,body:%s}}", one(x, []string{"horse", "pig", "camel", "strider", "zombie_horse", "wolf"}), at, x.gem(""), x.gem("")),
		fmt.Sprintf("summon %s %s {CanPickUpLoot:1b,Inventory:[%s,%s]}", one(x, []string{"allay", "piglin", "villager", "pillager"}), at, x.gem(""), x.gem("")),
		fmt.Sprintf("summon %s %s {Items:[%s,%s]}", one(x, []string{"chest_minecart", "hopper_minecart", "oak_chest_boat"}), at, x.gem("Slot:0b,"), x.gem("Slot:4b,")),
		fmt.Sprintf("summon armor_stand %s {equipment:{mainhand:%s,feet:%s}}", at, x.gem(""), x.gem("")),
		fmt.Sprintf("summon item %s {Item:%s}", at, x.gem("")),
		fmt.Sprintf("summon item_frame %s {Facing:1b,Item:%s}", at, x.gem("")),
	}
}

// marked calls f for every emerald in saved data.
func marked(v any, f func(int32)) {
	switch v := v.(type) {
	case *nbt.Compound:
		for name, x := range v.All() {
			if n, ok := x.(int32); ok && name == mark {
				f(n)
			} else if name != "Passengers" && name != "RootVehicle" && name != "SelectedItem" {
				marked(x, f)
			}
		}
	case *nbt.List:
		for _, x := range v.Items {
			marked(x, f)
		}
	}
}

// tally wants every emerald to be in one place only.
func (x *stampede) tally(round int) {
	now := map[int32]string{}
	for l := range x.all() {
		for e := range l.level.Ents.(*entity.Index).All() {
			var c *nbt.Compound
			if p, ok := e.Logic.(*entities.Player); ok {
				c = x.entities.SavePlayer(p)
			} else {
				c = x.entities.Save(e)
			}
			who := fmt.Sprintf("round %d: %s %d in %s", round, x.data().Entities[e.Type].Key, e.ID, e.Dim)
			marked(c, func(n int32) {
				if other := now[n]; other != "" {
					x.Errorf("emerald %d is with %s and with %s, it was with %s\n%.1500s", n, who, other, x.where[n], nbt.Format(c))
				}
				now[n] = who
			})
		}
	}
	x.where = now
}

// --- files --------------------------------------------------------------------------------------------------------------

// spoils changes a few values of a saved being to what no player could make.
func (x *stampede) spoils(c *nbt.Compound) *nbt.Compound {
	values := []any{
		int8(-1), int8(1), int16(math.MinInt16), int32(math.MinInt32), int32(math.MaxInt32), int32(0), int32(1), int32(3), int64(math.MaxInt64), int64(math.MinInt64), math.NaN(), math.Inf(1), -1e300,
		float32(math.NaN()), float32(math.Inf(-1)), 0.5, "", "minecraft:stone", "Johnny", []int32{1, 2, 3, 4}, []int32{math.MaxInt32, math.MinInt32, math.MaxInt32}, []int32{8, 4, 8}, nbt.NewCompound(),
		nbt.NewList(nbt.CompoundKind), nbt.NewList(nbt.Double, math.NaN(), 1e300, 0.0), nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:scale").Put("base", 16.0)),
		nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:follow_range").Put("base", 2048.0)), nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:max_health").Put("base", math.NaN())),
	}
	for range 1 + x.IntN(6) {
		c.Put(one(x, x.names), one(x, values))
	}
	return c
}

// --- what is around -----------------------------------------------------------------------------------------------------

func (x *stampede) order(who string) string {
	at := fmt.Sprintf("%d %d %d", x.IntN(40), 4+x.IntN(3), x.IntN(40))
	some := fmt.Sprintf("@e[type=!player,sort=random,limit=%d]", 1+x.IntN(6))
	level := []string{"overworld", "the_nether", "the_end", "arena"}[x.IntN(4)]
	lines := []string{
		"summon " + x.kind() + " " + at, "summon " + x.kind() + " " + at, "summon " + x.kind() + " " + at, "summon " + x.kind() + " " + at + " {IsBaby:1b,Age:-20}",
		"summon " + x.kind() + " " + at + " {PersistenceRequired:1b,Tame:1b,Age:0,InLove:600,Owner:[I;" + strings.Trim(strings.ReplaceAll(fmt.Sprint(ints(idOf(who))), " ", ","), "[]") + "]}",
		fmt.Sprintf("summon %s %s {Passengers:[{id:\"%s\",Passengers:[{id:\"%s\"}]}]}", x.kind(), at, x.kind(), x.kind()),
		"setblock " + at + " " + one(x, stampedeBlocks), "setblock " + at + " " + one(x, stampedeBlocks), "setblock " + at + " " + one(x, stampedeBlocks),
		"difficulty " + []string{"peaceful", "easy", "normal", "hard"}[x.IntN(4)], "difficulty hard", fmt.Sprintf("time set %d", x.IntN(24000)), "weather " + []string{"clear", "rain", "thunder"}[x.IntN(3)],
		"ride " + "@e[type=!player,sort=random,limit=1] mount @e[type=!player,sort=random,limit=1]", "ride " + who + " mount @e[type=!player,sort=random,limit=1]",
		"execute as " + some + " run attribute @s scale base set " + []string{"0.1", "1", "16"}[x.IntN(3)], "execute as " + some + " run attribute @s follow_range base set 2000",
		"execute as " + some + " run damage @s 3 mob_attack by @e[sort=random,limit=1]", "damage " + who + " 1 mob_attack by @e[type=!player,sort=random,limit=1]", "effect give " + some + " " +
			[]string{"levitation", "invisibility", "infested", "oozing", "weaving", "wind_charged", "poison", "slowness", "jump_boost"}[x.IntN(9)] + " 10 3",
		"execute in " + level + " run tp " + who + " " + at, "tp " + who + " @e[type=!player,sort=random,limit=1]", fmt.Sprintf("tp %s %d 6 %d", who, x.IntN(900)-450, x.IntN(900)-450),
		"execute in " + level + " run tp " + some + " " + at, "gamemode " + []string{"survival", "creative", "spectator", "adventure"}[x.IntN(4)] + " " + who, "gamemode survival @a", "effect give " + who + " raid_omen 1", "effect give " + who + " bad_omen 100",
		"kill " + some, "kill " + who, "save-all", "execute as " + some + " at @s run setblock ~ ~ ~ " + []string{"water", "lava", "air", "powder_snow", "fire"}[x.IntN(5)], "tick rate " + []string{"20", "20", "5"}[x.IntN(3)],
		"gamerule mob_griefing " + strconv.FormatBool(x.IntN(3) > 0), "gamerule universal_anger " + strconv.FormatBool(x.IntN(2) > 0), "gamerule spawn_mobs " + strconv.FormatBool(x.IntN(2) > 0),
		"execute in " + level + " run fill 0 4 0 40 5 40 air", "execute in " + level + " run fill 20 3 20 34 3 34 " + []string{"water", "lava", "stone", "sand", "grass_block"}[x.IntN(5)],
		"data merge entity @e[type=!player,sort=random,limit=1] {Health:0f}", "data merge entity @e[type=!player,sort=random,limit=1] {NoAI:1b,Age:-1}", "data modify entity @e[type=!player,sort=random,limit=1] Motion set value [9.9d,9.9d,-9.9d]",
		"summon wither " + at, "execute in the_end run summon ender_dragon 8 20 8", "summon lightning_bolt " + at, "summon villager " + at + " {VillagerData:{profession:\"minecraft:farmer\",level:5,type:\"minecraft:plains\"}}",
	}
	if x.counts {
		if x.IntN(3) == 0 {
			return one(x, x.carriers(at))
		}
		for i := range lines {
			lines[i] = strings.ReplaceAll(lines[i], "creative", "survival")
		}
	}
	return one(x, lines)
}

func ints(id [16]byte) (list [4]int32) {
	for i, b := range id {
		list[i/4] = list[i/4]<<8 | int32(b)
	}
	return list
}

// loads brings a being out of a file that somebody has changed.
func (x *stampede) loads(l *land) {
	id := one(x, x.kinds)
	at := geom.Vec3{X: 1 + x.Float64()*38, Y: 5, Z: 1 + x.Float64()*38}
	c := x.spoils(nbt.NewCompound().Put("id", string(x.data().Entities[id].Key)).Put("Pos", nbt.NewList(nbt.Double, at.X, at.Y, at.Z)))
	if x.IntN(4) == 0 {
		c.Put("Passengers", nbt.NewList(nbt.CompoundKind, x.spoils(nbt.NewCompound().Put("id", x.kind()).Put("Pos", nbt.NewList(nbt.Double, at.X, at.Y, at.Z)))))
	}
	x.did("load %.300s", nbt.Format(c))
	if e, err := x.entities.Load(c); err == nil {
		_ = x.entities.Enter(e, l.level)
	}
}

// --- players ------------------------------------------------------------------------------------------------------------

// turn is what a player is about to do.
type turn struct {
	at       geom.Vec3
	there    []int32 // beings around it
	messages []in.Message
}

// takes gives a player something to use on those around it.
func (x *stampede) takes(c *client) (t turn) {
	p := x.sessions.ByName(c.name)
	if p == nil {
		return t
	}
	who := x.personOf(p.Body())
	l := x.entities.Level(who.body.Entity)
	if l == nil {
		return t
	}
	t.at = who.body.Body.Pos
	l.Ents.InBox(entity.Grow(who.body.Body.Box(), 4, 4, 4), func(e *entity.Entity) bool {
		if e != who.body.Entity {
			t.there = append(t.there, int32(e.ID))
		}
		return len(t.there) < 40
	})
	x.chaos.there = t.there
	for slot := range 9 {
		who.screen.Inv.Set(slot, x.stack())
	}
	if x.IntN(3) > 0 {
		who.body.Health = 20
	}
	use := func(id int32) in.Message {
		return in.Interact{Entity: id, Off: x.IntN(8) == 0, At: geom.Vec3{Y: x.Float64()}, Sneaking: x.IntN(5) == 0}
	}
	for range 6 {
		id := x.chaos.entity()
		t.messages = append(t.messages, in.HeldSlot{Slot: int16(x.IntN(9))}, use(id), use(id))
		if x.IntN(3) == 0 {
			t.messages = append(t.messages, in.Attack{Entity: id})
		}
	}
	if v := l.Ents.ByID(who.body.Vehicle); v != nil {
		at := v.Body.Pos
		t.messages = append(t.messages, in.Input{Flags: uint8(x.IntN(128))}, in.VehicleMove{Pos: geom.Vec3{X: at.X + x.Float64()/2, Y: at.Y, Z: at.Z + x.Float64()/2}, Rot: geom.Rot{Yaw: float32(x.IntN(360))}, OnGround: true},
			in.Command{Action: in.StartRidingJump, Data: x.Int32N(101)}, in.Command{Action: in.OpenVehicleInventory}, in.Use{Seq: 1})
	}
	return t
}

// audit looks for contradictions.
func (x *stampede) audit(round int) {
	seen, count := map[entity.UUID]string{}, map[key.Key]int{}
	for _, c := range x.players {
		if p := x.sessions.ByName(c.name); p != nil {
			if p.Body().Removed == entity.Alive && x.entities.Level(p.Body()) != p.Level() {
				x.Errorf("round %d: the session of %s is in %s, its body in %s", round, c.name, p.Level().Dim.Key, p.Body().Dim)
			}
		}
	}
	var rest []*entity.Entity
	for l := range x.all() {
		ents, wild := l.level.Ents.(*entity.Index), 0
		var list []*entity.Entity
		for e := range ents.All() {
			list = append(list, e)
			count[x.data().Entities[e.Type].Key]++
			name := fmt.Sprintf("%s %d in %s", x.data().Entities[e.Type].Key, e.ID, l.name)
			if other := seen[e.UUID]; other != "" {
				x.Errorf("round %d: %s has the UUID of %s", round, name, other)
			}
			seen[e.UUID] = name
			if e.Removed != entity.Alive || e.Dim != l.level.Dim.Key || ents.ByID(e.ID) != e {
				x.Errorf("round %d: %s says %s, %d", round, name, e.Dim, e.Removed)
			}
			if p, v := e.Body.Pos, e.Body.Vel; math.IsNaN(p.X+p.Y+p.Z+v.X+v.Y+v.Z) || math.IsInf(p.X+p.Y+p.Z, 0) {
				x.Errorf("round %d: %s is at %v, %v", round, name, p, v)
			}
			if v := ents.ByID(e.Vehicle); e.Vehicle != 0 && (v == nil || !slices.Contains(v.Riders, e.ID)) {
				x.Errorf("round %d: %s rides %d, which does not know it", round, name, e.Vehicle)
			}
			for i, id := range e.Riders {
				if o := ents.ByID(id); o == nil || o.Vehicle != e.ID || slices.Contains(e.Riders[:i], id) {
					x.Errorf("round %d: %s carries %v, but not %d, %+v", round, name, e.Riders, id, o)
				}
			}
			above := e
			for range 100 {
				if above = ents.ByID(above.Vehicle); above == nil {
					break
				}
			}
			if above != nil {
				x.Errorf("round %d: %s rides in a circle", round, name)
			}
		}
		for _, e := range list {
			if _, player := e.Logic.(*entities.Player); !player {
				if wild++; wild > mostWild {
					rest = append(rest, e)
				}
			}
		}
	}
	if x.counts && round%4 == 0 {
		x.tally(round)
	}
	for _, e := range rest { // only now, because the plugin hears of it
		if e.Removed == entity.Alive {
			x.entities.Vanish(e)
		}
	}
	if round%40 == 0 {
		x.Logf("round %d: %v", round, count)
	}
}

func (x *stampede) lives(rounds int) {
	x.Helper()
	defer func() {
		if x.Failed() {
			for i := range x.last {
				x.Log(x.last[(x.done+i)%len(x.last)])
			}
		}
	}()
	x.players = nil
	x.do(func() { x.sessions.Change(func(s *session.Settings) { s.Max = 2 * crowdSize }) })
	for i := range crowdSize {
		x.players = append(x.players, x.join(fmt.Sprint("P", i)))
	}
	y := x.crowd
	for round := range rounds {
		turns := make([]turn, len(x.players))
		x.do(func() {
			x.audit(round)
			for i, c := range x.players {
				turns[i] = x.takes(c)
			}
			for l := range x.all() {
				x.loads(l)
			}
			for range 2 {
				x.meddle()
			}
		})
		if x.Failed() {
			return
		}
		for i, c := range x.players {
			y.at, y.there = turns[i].at, turns[i].there
			gone := !y.play(c)
			for _, m := range turns[i].messages {
				gone = gone || c.inbox.Push(m) != nil
			}
			if !gone && y.IntN(60) == 0 {
				x.run("kick " + c.name) // which the plugin may refuse
				x.do(func() { gone = x.sessions.ByName(c.name) == nil })
			}
			if gone {
				x.until(c.name+" to be gone", func() (off bool) { x.do(func() { off = x.sessions.ByName(c.name) == nil }); return off })
				x.players[i] = x.join(c.name)
			}
			x.Execute(y.order(c.name))
		}
		if round%30 == 5 { // a raid needs a village
			for _, line := range []string{"difficulty hard", "gamerule raids true", "setblock 9 4 9 bell", "setblock 9 4 11 white_bed[part=head]", "summon villager 8 4 8 {PersistenceRequired:1b}",
				"summon villager 10 4 8 {PersistenceRequired:1b}", "tp P0 8 4 10", "gamemode survival P0", "effect give P0 raid_omen 1 4"} {
				x.Execute(line)
			}
		}
		x.players[0].wait(1 + uint64(y.IntN(4)))
	}
}

// raids counts how often one began.
func (x *stampede) raids() (n int32) {
	for _, c := range x.players {
		x.do(func() {
			if p := x.sessions.ByName(c.name); p != nil {
				n += int32(x.statistic(x.personOf(p.Body()).body, custom, "minecraft:raid_trigger"))
			}
		})
	}
	return n
}

// TestStampede has every kind of being with players, operators and a plugin that get in the way of everything, then the same after a restart.
// GOPHER_STAMPEDE="5 400" does it with another seed and for longer.
func TestStampede(t *testing.T) {
	seed, rounds := uint64(3), 15 // first worlds close, then things are counted
	if s := os.Getenv("GOPHER_STAMPEDE"); s != "" {
		if _, err := fmt.Sscan(s, &seed, &rounds); err != nil {
			t.Fatal(err)
		}
	}
	inHaste(t, 4, func(t *testing.T, r *rig, _ *host) {
		worlds := &atlas{Levels: &r.disk.levels, d: r.disk, worlds: map[key.Key]*port.StoredWorld{}}
		for i := range uint64(2) {
			r.stop(server.ExitOK)
			worlds.open = map[key.Key]bool{}
			next, h := r.reopened(worlds)
			r = next
			x := newStampede(r, h, seed+i<<32)
			x.lives(rounds)
			if t.Failed() {
				return
			}
			for what, stack := range x.gone {
				t.Errorf("%s:\n%s", what, stack)
			}
			t.Logf("%d arenas, %d worlds were known, %d raids, %d emeralds at the end", x.opened, len(r.lands), x.raids(), len(x.where))
			if r.log.count("ERROR ") != 0 {
				t.Errorf("errors: %q", r.log.lines)
			}
		}
		r.stop(server.ExitOK)
	})
}

// reopened starts a server with the files of the last one that can make worlds and never sleeps.
func (r *rig) reopened(worlds *atlas) (*rig, *host) {
	if c := &r.disk.chunks; c.home != overworld {
		c.home, c.images, c.mobs = overworld, map[geom.ChunkPos]*world.Image{}, map[geom.ChunkPos][]*nbt.Compound{}
	}
	h := &host{own: "greet"}
	next := startWithHost(r.T, r.disk, h, func(o *Options) { o.Component, o.Statistics, o.Levels = r.opt.Component, true, worlds })
	next.neverSleeps()
	return next, h
}
