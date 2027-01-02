package entities

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"maps"
	"math/rand/v2"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// zooMob reports whether beings of a type should have a mind. Dragons and withers are fights of their own.
func zooMob(info *registry.EntityType) bool {
	return info.Is("Mob") && info.Class != "EnderDragon" && info.Class != "WitherBoss"
}

// zoo is a meadow at night with a pond and a pool of lava, where every mob of a version can live.
type zoo struct {
	*lab
	now int64 // age of the world
}

var pondAt, poolAt, lawnAt = geom.Vec3{X: -31.5, Y: 57, Z: -31.5}, geom.Vec3{X: 32.5, Y: 63, Z: 32.5}, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}

func newZoo(t *testing.T, version string) *zoo {
	z := &zoo{lab: newPackLab(t, version, &testSky{darkness: night})}
	z.env.Clock = func(*tick.Level) int64 { return z.now }
	for i := range z.blocks.Column(geom.ChunkPos{}).Sec { // one chunk stands for all
		z.blocks.Column(geom.ChunkPos{}).Sec[i].Biome = uint16(z.data.ID(biomes, "minecraft:plains"))
	}
	z.blocks.Fill(-41, 49, -41, -23, 63, -23, "stone")
	z.blocks.Fill(-40, 50, -40, -24, 63, -24, "water")
	z.blocks.Fill(23, 61, 23, 41, 63, 41, "stone")
	z.blocks.Fill(24, 62, 24, 40, 63, 40, "lava")
	return z
}

// zooInventory tells items apart that are not quite the same.
type zooInventory struct{ testInventory }

func (v *zooInventory) Give(st item.Stack, _ int) item.Stack {
	for _, empty := range [...]bool{false, true} {
		for i := range v.slots[:mainSlots] {
			have := &v.slots[i]
			if (have.Count <= 0) != empty || !empty && !item.Same(*have, st) {
				continue
			}
			if n := min(v.s.env.Items.StackSize(st)-have.Count, st.Count); n > 0 {
				*have, st.Count = st.WithCount(max(have.Count, 0)+n), st.Count-n
			}
		}
	}
	return st
}

// join adds a player with a client of its own.
func (z *zoo) join(name string, x, y, z0 float64) (*Player, *testClient) {
	p, c := z.NewPlayer(z.newUUID(), name, &zooInventory{testInventory{s: z.Entities}}, Survival), &testClient{}
	p.Client = c
	z.Join(p, Place{Level: z.level, Pos: geom.Vec3{X: x, Y: y, Z: z0}})
	return p, c
}

// minds returns the types that have a mind.
func (z *zoo) minds() (list []registry.ID) {
	for i := range z.data.Entities {
		if z.kinds[i] != nil && zooMob(&z.data.Entities[i]) {
			list = append(list, registry.ID(i))
		}
	}
	return list
}

func (z *zoo) name(kind registry.ID) string {
	return strings.TrimPrefix(string(z.data.Entities[kind].Key), "minecraft:")
}

func (z *zoo) swimmer(kind registry.ID) bool {
	return z.data.Entities[kind].Placement == "in_water" || z.data.Tagged(entityTypes, "minecraft:aquatic", kind)
}

// home returns a place in the element of a type.
func (z *zoo) home(kind registry.ID) geom.Vec3 {
	switch {
	case z.data.Entities[kind].Placement == "in_lava":
		return poolAt
	case z.swimmer(kind):
		return pondAt
	}
	return lawnAt
}

// live lets time pass. Players do not die of it.
func (z *zoo) live(ticks int) {
	for range ticks {
		z.now++
		z.pass(1)
		for _, p := range z.players {
			z.SetHealth(p.Entity, 20)
		}
	}
}

// clear removes everything but the players.
func (z *zoo) clear() {
	for range 2 { // the second time what fell out of the others
		for _, e := range z.all() {
			if !isPlayer(e) && alive(e) {
				z.exit(e, entity.Discarded)
			}
		}
	}
}

const mostGoals = 32 // bits of the lists of running goals

// zooBound are classes that go only where a lead pulls them.
var zooBound = []string{"Squid", "GlowSquid", "SulfurCube", "Allay", "HappyGhast"}

func TestEveryMobHasAMind(t *testing.T) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			z := newZoo(t, v)
			for i := range z.data.Entities {
				info := &z.data.Entities[i]
				if !zooMob(info) {
					continue
				}
				if z.kinds[i] == nil {
					t.Errorf("%s of class %s has no mind", info.Key, info.Class)
					continue
				}
				z.examine(t, registry.ID(i))
			}
		})
	}
}

// examine looks for gaps in what a type is told to do.
func (z *zoo) examine(t *testing.T, kind registry.ID) {
	name, info, k := z.name(kind), &z.data.Entities[kind], z.kinds[kind]
	for what, list := range map[string][]goal{"goals": k.goals, "hunts": k.hunts} {
		if len(list) > mostGoals {
			t.Errorf("%s has %d %s", name, len(list), what)
		}
	}
	if k.diet != "" && len(k.food) == 0 {
		t.Errorf("%s eats %s, which is nothing", name, k.diet)
	}
	if k.roams == swims && k.airs == nil && !k.gills {
		t.Errorf("%s swims and drowns", name)
	}
	if k.rides != nil {
		if _, ok := natureOf(k).(steed); !ok || k.rides.holds == nil || k.rides.pace == nil && !info.Is("Llama") { // which nobody steers
			t.Errorf("%s has reins that lead nowhere", name)
		}
	}
	if bound := slices.Contains(zooBound, info.Class); z.canLead(kind) && bound != (k.heels < 0) {
		t.Errorf("%s follows whoever holds its lead: %v", name, bound)
	}
	z.listen(t, kind)
	if len(k.hunts) > 0 {
		z.chases(t, kind)
	}
}

func natureOf(k *species) nature {
	if k.nature == nil {
		return nil
	}
	return k.nature()
}

// listen checks that the game knows all sounds of a type.
func (z *zoo) listen(t *testing.T, kind registry.ID) {
	name := z.name(kind)
	e, m := z.put(name, 0.5, 64, 0.5)
	for _, young := range []bool{false, true} {
		if young && z.babies[kind] == entity.NoSlot {
			break
		}
		if young {
			z.SetGrowth(e, -childhood)
		}
		for _, sound := range []string{"hurt", "death", "ambient"} {
			if sound == "ambient" && (z.kinds[kind].calls == 0 || name == "creaking" || name == "turtle" && young) { // a creaking only calls while it hunts
				continue
			}
			m.ground.Supported = true // turtles only call on the ground
			if x, ok := m.Nature.(*Shulker); ok {
				x.Peek = shulkerPeek // and shulkers when they are open
			}
			z.audience.near = nil
			z.call(e, sound)
			if x, ok := last[*out.Sound](z.audience.near); !ok || x.ID == registry.None {
				t.Errorf("%s, baby: %v: there is no sound for %s", name, m.Baby(), sound)
			}
		}
	}
	z.clear()
}

// chases checks that a being hunts whom somebody else has chosen for it, until that is no longer possible.
func (z *zoo) chases(t *testing.T, kind registry.ID) {
	name, at := z.name(kind), z.home(kind)
	p, _ := z.join("Anna", at.X+5, at.Y, at.Z)
	e, _ := z.put(name, at.X, at.Y, at.Z)
	if !z.SetTarget(e, p.Entity, AimByPlugin) {
		t.Errorf("%s has nobody to hunt", name)
	}
	z.live(6)
	if alive(e) && TargetOf(e) != p.ID {
		t.Errorf("%s forgets whom it was told to hunt", name)
	}
	if name == "phantom" {
		z.live(6) // it only gives up when it dives
	}
	z.SetMode(p, Creative)
	z.live(6)
	if alive(e) && TargetOf(e) != 0 {
		t.Errorf("%s goes on hunting somebody it cannot hurt", name)
	}
	z.Leave(p)
	z.clear()
}

func TestMobsThatAppear(t *testing.T) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			z := newZoo(t, v)
			listed := map[key.Key]bool{}
			for _, biome := range z.data.Reg[biomes].Keys {
				for name := range z.inhabitants(biome) {
					listed[name] = true
				}
			}
			if len(listed) < 40 {
				t.Errorf("only %d types stand in the lists of the biomes", len(listed))
			}
			for name := range listed {
				kind := z.Types.ID(name)
				if kind == registry.None {
					t.Errorf("%s stands in a list, but is unknown", name)
					continue
				}
				info, k := &z.data.Entities[kind], z.kinds[kind]
				if k == nil && zooMob(info) || k != nil && k.lurks {
					t.Errorf("%s stands in a list, but never appears", name)
				}
			}
		})
	}
}

// inhabitants returns the types that the file of a biome names, also those that have no mind.
func (z *zoo) inhabitants(biome key.Key) map[key.Key]bool {
	z.t.Helper()
	space, path, _ := strings.Cut(string(biome), ":")
	raw, ok := z.data.Files("data/" + space + "/worldgen/biome/" + path + ".json")
	if !ok {
		z.t.Fatalf("no file of %s", biome)
	}
	var f spawnFile
	if err := json.Unmarshal(raw, &f); err != nil {
		z.t.Fatal(err)
	}
	groups := f.Spawners
	if own := f.Attributes[spawnsAttribute]; own != nil {
		var a spawnAttribute
		if err := json.Unmarshal(own, &a); err != nil {
			z.t.Fatal(err)
		}
		if a.Argument != nil {
			if err := json.Unmarshal(a.Argument, &a); err != nil {
				z.t.Fatal(err)
			}
		}
		groups = a.Groups
	}
	all := map[key.Key]bool{}
	for _, list := range groups {
		for _, x := range list {
			all[key.Full(x.Type)] = true
		}
	}
	return all
}

// zooGone are types that may be gone after a while, with the reason.
var zooGone = map[string]string{"creeper": "it has blown itself up"}

// plain returns a saved form whose items do not spell out what is usual, as those that players have just made may do.
func (z *zoo) plain(v any) any {
	switch v := v.(type) {
	case *nbt.List:
		l := nbt.NewList(v.Kind)
		for _, x := range v.Items {
			l.Append(z.plain(x))
		}
		return l
	case *nbt.Compound:
		if _, ok := v.Compound("components"); ok {
			if st, err := z.env.Items.Decode(v.Clone()); err == nil {
				slot, held := v.Get("Slot")
				if v = z.env.Items.Encode(st); held {
					v.Put("Slot", slot)
				}
			}
			return v
		}
		c := nbt.NewCompound()
		for name, x := range v.All() {
			c.Put(name, z.plain(x))
		}
		return c
	}
	return v
}

// file returns the saved form of an entity, and what it looks like. A body is of no age, and nobody dresses it any more.
func (z *zoo) file(e *entity.Entity) *nbt.Compound {
	if m, ok := e.Logic.(*Mob); ok {
		if x, ok := m.Nature.(*deadVillager); ok { // whose job clients hear of only once it has been loaded
			x.loose, x.settled = false, true
			x.show(z.Entities, e)
		}
	}
	c := z.plain(z.Save(e)).(*nbt.Compound)
	if l := LivingOf(e); l != nil && l.Dead() {
		c.Delete("Age")
		return c
	}
	return c.Put("looks", z.looks(e))
}

// zooLasting are parts of the names of all fields that tell more of a being than what it does at the moment.
var zooLasting = regexp.MustCompile(`VARIANT|TYPE|COLOR|WOOL|SIZE|HORN|SCREAMING|STRENGTH|GENE|PUFF|ATTACH|PUMPKIN|SHEARED|WEATHER|CARRY|CHEST|BUCKET|FISH|HAS_EGG|HOME|POWERED|IGNITED|OWNER|TRUSTING|VILLAGER|IMMUNE|CONVER|BABY|LOCKED|NAME|SILENT|GRAVITY|HEALTH`)

func (z *zoo) looks(e *entity.Entity) string {
	seen := map[string]any{}
	for _, f := range z.data.Entities[e.Type].Fields {
		v := e.Meta[f.Index]
		if v == nil || !zooLasting.MatchString(f.Name) {
			continue
		}
		usual := reflect.ValueOf(v).IsZero()
		if strings.HasSuffix(f.Name, "_HORN") { // goats have both unless something else is said
			usual = v == true
		}
		if f.Name == "DATA_HEALTH_ID" { // clients begin with 1
			usual = v == float32(1)
		}
		if !usual {
			seen[f.Name] = v
		}
	}
	text, err := json.Marshal(seen)
	if err != nil {
		z.t.Fatal(err)
	}
	return string(text)
}

// keeps saves and loads an entity over and over, and compares what comes out.
func (z *zoo) keeps(t *testing.T, e *entity.Entity) {
	t.Helper()
	was := z.file(e)
	for n := range 2 {
		fresh, err := z.Load(was.Clone())
		if err != nil {
			t.Fatal(err)
		}
		now := z.file(fresh)
		if !nbt.Equal(was, now) {
			t.Errorf("%s changes when it is saved for the %d. time:\n%s\n%s", z.name(e.Type), n+2, nbt.Format(was), nbt.Format(now))
		}
		was = now
	}
}

func TestZooIsKept(t *testing.T) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			z := newZoo(t, v)
			p, _ := z.join("Anna", 0, 64, 0)
			for _, kind := range z.minds() {
				name, at := z.name(kind), z.home(kind)
				z.Move(p.Entity, Place{Level: z.level, Pos: plus(at, geom.Vec3{X: 5})})
				e := z.Spawn(z.level, kind, at, Summoned)
				if e == nil {
					t.Fatalf("no %s", name)
				}
				m := e.Logic.(*Mob)
				z.SetMode(p, Creative)
				z.live(100)
				if most := float32(m.Value(z.known.maxHealth)); !alive(e) || m.Health != most {
					t.Errorf("%s with %v of %v health is not well where it lives, alive: %v", name, m.Health, most, alive(e))
				}
				z.keeps(t, e)
				z.SetMode(p, Survival)
				z.live(100)
				if alive(e) {
					z.keeps(t, e)
				} else if zooGone[name] == "" {
					t.Errorf("%s is gone", name)
				}
				z.clear()
			}
			z.check(0)
		})
	}
}

// reopen stops the server and starts it again, so that nothing is left but what was saved.
func (z *zoo) reopen() {
	z.t.Helper()
	var guests []guest
	for _, p := range slices.Clone(z.players) {
		guests = append(guests, z.leaves(p))
	}
	old, saved := z.Entities, map[int16][]*nbt.Compound{}
	for _, r := range old.rooms {
		var chunks []geom.ChunkPos
		for at := range r.ents.Chunks() {
			chunks = append(chunks, at)
		}
		slices.SortFunc(chunks, byPlace)
		for _, at := range chunks {
			saved[r.Index] = append(saved[r.Index], z.SaveChunk(r.Level, at)...)
		}
	}
	old.env.Seed++ // or the new ones get the names of the old ones
	fresh, err := New(old.env)
	if err != nil {
		z.t.Fatal(err)
	}
	fresh.workers, z.Entities = make([]worker, 1), fresh
	for _, r := range old.rooms {
		z.AddLevel(&tick.Level{Index: r.Index, Dim: r.Dim, Blocks: r.Blocks})
	}
	z.level = z.rooms[0].Level
	for _, r := range z.rooms {
		for _, c := range saved[r.Index] {
			e, err := z.Load(c.Clone())
			if err == nil {
				err = z.Enter(e, r.Level)
			}
			if err != nil {
				z.t.Errorf("%s does not come back: %v", nbt.Format(c), err)
			}
		}
	}
	for _, g := range guests {
		z.returns(g)
	}
}

// guest is a player who has left, maybe together with a mount.
type guest struct {
	*Player
	file *nbt.Compound
}

func (z *zoo) leaves(p *Player) guest {
	file := z.SavePlayer(p)
	z.TakeVehicle(p, file)
	z.Leave(p)
	return guest{p, file}
}

func (z *zoo) returns(g guest) {
	p := z.NewPlayer(g.UUID, g.Name, &zooInventory{testInventory{s: z.Entities}}, Survival)
	at := z.LoadPlayer(p, g.file.Clone())
	p.Client = g.Client
	if z.Join(p, at); p.mounted {
		z.remount(z.roomOf(p.Entity), p)
	}
}

// seated takes the places of riders out of a saved form: they get their seats anew. Who hurt somebody leaves before the rest is saved.
func seated(c *nbt.Compound, rides bool) *nbt.Compound {
	if rides {
		c.Delete("Pos")
	}
	c.Delete(savedHurtBy)
	c.Delete(savedHurtFor)
	list, _ := c.List(passengers)
	for rider := range compounds(list) {
		seated(rider, true)
	}
	return c
}

// files returns the saved forms of everything but the players.
func (z *zoo) files() map[entity.UUID]*nbt.Compound {
	all := map[entity.UUID]*nbt.Compound{}
	for _, r := range z.rooms {
		for e := range r.ents.All() {
			if !isPlayer(e) && !Fleeting(e) {
				all[e.UUID] = seated(z.file(e), e.Vehicle != 0)
			}
		}
	}
	return all
}

// restarts opens the server anew and checks that everybody is still there and the same.
func (z *zoo) restarts(when string) {
	z.t.Helper()
	was := z.files()
	z.reopen()
	now := z.files()
	for id, c := range was {
		name, _ := c.String("id")
		switch again := now[id]; {
		case again == nil:
			z.t.Errorf("%s: no %s after a restart", when, name)
		case !nbt.Equal(c, again):
			z.t.Errorf("%s: %s changes with a restart:\n%s\n%s", when, name, nbt.Format(c), nbt.Format(again))
		}
	}
	if len(now) != len(was) {
		z.t.Errorf("%s: %d beings and things, %d after a restart", when, len(was), len(now))
	}
}

// TestZooRestarts stops the server while all kinds are fed, hit, on a lead and dying.
func TestZooRestarts(t *testing.T) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			z := newZoo(t, v)
			p, _ := z.join("Anna", 0, 64, 0)
			for i, kind := range z.minds() {
				at := z.home(kind)
				if at == lawnAt {
					at = geom.Vec3{X: float64(i%9)*4 - 16, Y: 64, Z: float64(i/9)*4 - 16}
				}
				e := z.Spawn(z.level, kind, at, Summoned)
				e.Logic.(*Mob).Stays = true
				z.Move(p.Entity, Place{Level: z.level, Pos: plus(at, geom.Vec3{X: 1})})
				z.hold(p, "bread", 1)
				if food := z.kinds[kind].food; len(food) > 0 {
					p.Inventory.Set(p.Held, item.Stack{Item: food[0], Count: 3})
				}
				z.Interact(p, e, Touch{})
				switch i % 3 {
				case 0:
					z.Hurt(e, Source{Type: z.Damage(playerAttack).Type, By: p.Entity}, 0.5)
				case 1:
					z.hold(p, "lead", 1)
					z.Interact(p, e, Touch{})
				}
			}
			z.restarts("fed and hit")
			for range 3 {
				z.live(33)
				z.restarts("a while later")
			}
			z.blocks.Fill(24, 62, 24, 40, 63, 40, "air") // lava would burn what the dead leave
			for _, e := range z.all() {
				switch m := e.Logic.(type) {
				case *Mob:
					if !m.Dead() {
						m.pause = 0
						z.Hurt(e, Source{Type: z.Damage(playerAttack).Type, By: z.players[0].Entity}, 10000)
					}
				case *Projectile:
					z.Vanish(e) // it could hit a slime that a dead one leaves
				}
			}
			z.Leave(z.players[0]) // so that nobody picks up what the dead leave
			z.lab.pass(7)
			things := func() (map[key.Key]int32, int32) {
				items, points := z.things()
				items["minecraft:lead"] += int32(len(z.rooms[0].tied)) // some fall down only once their bodies are gone
				return items, points
			}
			items, points := things()
			z.restarts("dying")
			z.lab.pass(deathLasts)
			for _, e := range z.all() {
				if m, ok := e.Logic.(*Mob); ok && m.DeadFor > 0 {
					t.Errorf("%s is still dying", z.name(e.Type))
				}
			}
			if again, more := things(); !maps.Equal(items, again) || points != more {
				t.Errorf("the dead left %v and %d points, after a restart %v and %d", items, points, again, more)
			}
		})
	}
}

// zooStates are what beings of a class may be in the middle of, in the words of minecraft.wiki/w/Entity_format.
var zooStates = map[string]string{
	"TamableAnimal":        `{Owner:[I;1,2,3,4],Sitting:1b}`,
	"AbstractHorse":        `{Owner:[I;1,2,3,4],Tame:1b,Bred:1b,Temper:30,EatingHaystack:1b}`,
	"AbstractChestedHorse": `{ChestedHorse:1b,Items:[{id:"minecraft:stone",count:2,Slot:1b}]}`,
	"AbstractPiglin":       `{IsImmuneToZombification:1b,TimeInOverworld:40}`,
	"SpellcasterIllager":   `{SpellTicks:15}`,
	"Allay":                `{DuplicationCooldown:70L,Inventory:[{id:"minecraft:stone",count:2}]}`,
	"Armadillo":            `{state:"scared",scute_time:50}`,
	"Axolotl":              `{Variant:3}`,
	"Bee":                  `{HasNectar:1b,HasStung:1b,TicksSincePollination:7,CannotEnterHiveTicks:8,CropsGrownSincePollination:9,flower_pos:[I;1,64,3],hive_pos:[I;4,64,5]}`,
	"Camel":                `{LastPoseTick:-20L}`,
	"Cat":                  `{CollarColor:3b}`,
	"CopperGolem":          `{weather_state:"weathered"}`,
	"Creeper":              `{ignited:1b,Fuse:20s}`,
	"Dolphin":              `{GotFish:1b,Moistness:900}`,
	"Endermite":            `{Lifetime:300}`,
	"Fox":                  `{Sleeping:1b,Sitting:1b,Crouching:1b}`,
	"Ghast":                `{ExplosionPower:3b}`,
	"GlowSquid":            `{DarkTicksRemaining:40}`,
	"HappyGhast":           `{still_timeout:9}`,
	"Hoglin":               `{IsImmuneToZombification:1b,TimeInOverworld:40,CannotBeHunted:1b}`,
	"Husk":                 `{InWaterTime:60,DrownedConversionTime:70}`,
	"IronGolem":            `{PlayerCreated:1b}`,
	"Ocelot":               `{Trusting:1b}`,
	"Phantom":              `{size:4}`,
	"Piglin":               `{CannotHunt:1b,Inventory:[{id:"minecraft:stone",count:2}]}`,
	"Pufferfish":           `{PuffState:2}`,
	"Rabbit":               `{MoreCarrotTicks:30}`,
	"Ravager":              `{AttackTick:4,StunTick:5,RoarTick:6}`,
	"Sheep":                `{Color:4b,Sheared:1b}`,
	"Shulker":              `{AttachFace:3b,Color:5b,Peek:30b}`,
	"SnowGolem":            `{Pumpkin:0b}`,
	"SulfurCube":           `{from_bucket:1b}`,
	"Tadpole":              `{Age:300}`,
	"TraderLlama":          `{DespawnDelay:600}`,
	"Turtle":               `{has_egg:1b,home_pos:[I;1,64,3]}`,
	"Vex":                  `{life_ticks:70,bound_pos:[I;1,64,3]}`,
	"Vindicator":           `{Johnny:1b}`,
	"WanderingTrader":      `{DespawnDelay:600}`,
	"Wolf":                 `{CollarColor:3b}`,
	"ZombieVillager":       `{ConversionTime:90,ConversionPlayer:[I;1,2,3,4]}`,
}

// TestZooKeepsStates takes everything out of beings that their file has said, so that they have to know it by themselves.
func TestZooKeepsStates(t *testing.T) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			z := newZoo(t, v)
			for _, kind := range z.minds() {
				told, info := nbt.NewCompound(), &z.data.Entities[kind]
				for _, class := range info.Classes {
					if text, ok := zooStates[class]; ok {
						state, err := nbt.Parse(text)
						if err != nil {
							t.Fatalf("%s: %v", class, err)
						}
						for name, v := range state.(*nbt.Compound).All() {
							told.Put(name, v)
						}
					}
				}
				e, err := z.Load(told.Clone().Put("id", z.name(kind)).Put("Pos", doubles(z.home(kind))))
				if err != nil {
					t.Fatal(err)
				}
				z.keeps(t, e)
				z.Bag(e)
				for name := range told.All() {
					if name != savedChested { // the only place where it is
						e.Extra.Delete(name)
					}
				}
				saved, kept := z.Save(e), nbt.NewCompound()
				for name := range told.All() {
					if v, ok := saved.Get(name); ok {
						kept.Put(name, v)
					}
				}
				if !nbt.Equal(kept, told) {
					t.Errorf("%s keeps %s of %s", z.name(kind), nbt.Format(kept), nbt.Format(told))
				}
			}
		})
	}
}

// cell is a small room full of something, with a floor and a roof.
func (z *zoo) cell(content string) geom.Vec3 {
	z.blocks.Fill(0, 64, 0, 2, 67, 2, "stone")
	z.blocks.Fill(1, 64, 1, 1, 66, 1, content)
	return geom.Vec3{X: 1.5, Y: 64, Z: 1.5}
}

// TestZooRestartsWhileTurning stops the server while a being turns into another one, which happens once and on time.
func TestZooRestartsWhileTurning(t *testing.T) {
	const left = 60 // ticks
	rows := []struct {
		mob, key string
		n        int32
		in, into string
		shows    string // type whose mind tells that this is possible
	}{
		{"zombie", "DrownedConversionTime", left, "water", "drowned", "husk"},
		{"husk", "DrownedConversionTime", left, "water", "zombie", "husk"},
		{"skeleton", "StrayConversionTime", left, "powder_snow", "stray", "stray"},
		{"zombie", "FrostbiteConversionTime", left, "powder_snow", "frostbite", "frostbite"},
		{"zombie_villager", "ConversionTime", left, "air", "villager", "zombie_villager"},
		{"piglin", "TimeInOverworld", 300 - left, "air", "zombified_piglin", "piglin"},
		{"piglin_brute", "TimeInOverworld", 300 - left, "air", "zombified_piglin", "piglin_brute"},
		{"hoglin", "TimeInOverworld", 300 - left, "air", "zoglin", "hoglin"},
		{"tadpole", "Age", 24000 - left, "water", "frog", "tadpole"},
	}
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			z := newZoo(t, v)
			for _, x := range rows {
				if kind := z.Types.ID(key.MC(x.shows)); kind == registry.None || z.kinds[kind] == nil {
					continue // nobody knows how
				}
				hat, bag := nbt.NewCompound().Put("id", "minecraft:iron_helmet").Put("count", int32(1)), nbt.NewList(nbt.CompoundKind)
				bag.Append(nbt.NewCompound().Put("id", "minecraft:stone").Put("count", int32(1)))
				e, err := z.Load(nbt.NewCompound().Put("id", x.mob).Put("Pos", doubles(z.cell(x.in))).Put("CustomName", "Bob").PutBool("PersistenceRequired", true).Put(x.key, x.n).
					Put("equipment", nbt.NewCompound().Put("head", hat)).Put("drop_chances", nbt.NewCompound().Put("head", alwaysDropped)).Put("Inventory", bag))
				if err != nil {
					t.Fatal(err)
				}
				if err := z.Enter(e, z.level); err != nil {
					t.Fatal(err)
				}
				n, _, _ := z.bagOf(e)
				carries := n > 0
				z.live(left / 3)
				z.restarts(x.mob + " in the middle")
				took := left / 3
				for ; took < left+3 && (len(z.of(x.into)) == 0 || len(z.of(x.mob)) > 0); took++ {
					z.live(1)
				}
				if list := z.of(x.into); len(list) != 1 || len(z.of(x.mob)) > 0 || took < left-3 {
					t.Errorf("%s turns into %d of %s after %d ticks, want one after %d", x.mob, len(list), x.into, took, left)
					z.clear()
					continue
				}
				z.restarts(x.into + " afterwards")
				saved, hats := z.Save(z.of(x.into)[0]), z.dropped()["minecraft:iron_helmet"]
				if worn, _ := first(saved.Compound("equipment")).Compound("head"); nbt.Equal(worn, hat) {
					hats++
				}
				if name, _ := saved.String("CustomName"); name != "Bob" || hats != 1 {
					t.Errorf("%d helmets are left of one, and %s", hats, nbt.Format(saved))
				}
				if fell := z.dropped()["minecraft:stone"] == 1; fell != carries {
					t.Errorf("%s has a bag: %v, and what was in it lies there: %v", x.mob, carries, fell)
				}
				z.clear()
			}
		})
	}
}

// TestZooRestartsWhileBartering stops the server while a piglin looks at gold. It pays for that, and only once.
func TestZooRestartsWhileBartering(t *testing.T) {
	for _, v := range versions {
		z := newZoo(t, v)
		if z.kinds[z.Types.ID("minecraft:piglin")] == nil {
			t.Skip("there are no piglins yet")
		}
		e := z.Spawn(z.level, z.Types.ID("minecraft:piglin"), z.cell("air"), Summoned)
		if err := z.Rewrite(e, z.Save(e).PutBool("IsImmuneToZombification", true).PutBool("IsBaby", false)); err != nil {
			t.Fatal(err)
		}
		z.DropItem(z.level, e.Body.Pos, geom.Vec3{}, z.stack("gold_ingot", 1), 0)
		z.until("it holds the gold", 100, func() bool { return len(z.all()) == 1 })
		z.live(20)
		z.restarts("in the middle")
		z.of("piglin")[0].Extra.PutBool("CanPickUpLoot", false) // or it may keep what it pays
		z.live(600)
		var paid []item.Stack
		for _, e := range z.all() {
			if it, ok := e.Logic.(*Item); ok {
				paid = append(paid, it.Stack)
			}
		}
		if len(paid) != 1 || z.isItem(paid[0], "minecraft:gold_ingot") {
			t.Errorf("%s: it has paid %v", v, paid)
		}
	}
}

// TestZooOnAnyNumberOfWorkers runs all kinds in the real engine and compares what they do and what is saved of them.
func TestZooOnAnyNumberOfWorkers(t *testing.T) {
	const ticks = 160
	type trace [ticks]map[string]uint64 // by type, what all of it are up to
	counts := []int{1, 2, 4, 8}
	traces := make([]*trace, len(counts))
	t.Run("group", func(t *testing.T) {
		for i, workers := range counts {
			t.Run(fmt.Sprint(workers), func(t *testing.T) {
				t.Parallel()
				z := newZooPark(t, zooLatest, geom.ChunkPos{X: 2, Z: 2}, false)
				z.populate(4*len(z.minds()), nil, "")
				for _, p := range z.players[8:] {
					z.Move(p.Entity, Place{Level: z.level, Pos: z.players[0].Body.Pos})
				}
				z.overrun()
				seen := &trace{}
				z.run(workers, ticks, func(n int) { seen[n-1] = z.trace(n%20 == 0) })
				if n := len(z.all()); n < 4*len(z.minds()) {
					t.Errorf("%d entities are left, that is no good scene", n)
				}
				traces[i] = seen
			})
		}
	})
	if slices.Contains(traces, nil) {
		return // without data, or it has failed already
	}
	for i, workers := range counts[1:] {
		for n := range ticks {
			var other []string
			for name, sum := range traces[0][n] {
				if traces[i+1][n][name] != sum {
					other = append(other, name)
				}
			}
			if slices.Sort(other); len(other) > 0 || len(traces[0][n]) != len(traces[i+1][n]) {
				t.Errorf("with %d workers it is different from tick %d on, which begins with %v", workers, n+1, other)
				break
			}
		}
	}
}

// trace sums up where all entities are and what they think, and also their saved forms.
func (z *zooPark) trace(saved bool) map[string]uint64 {
	list, sums := z.all(), map[string]uint64{}
	slices.SortFunc(list, func(a, b *entity.Entity) int { return int(a.ID - b.ID) })
	for _, e := range list {
		h, name := fnv.New64a(), z.name(e.Type)
		fmt.Fprint(h, sums[name], e.ID, e.Body.Pos, e.Body.Vel, e.Body.Rot, e.Body.HeadYaw, e.Vehicle, e.Riders)
		if m, ok := e.Logic.(*Mob); ok {
			fmt.Fprint(h, m.Health, m.Fire, m.Air, m.Growth, m.Love, m.mind)
			for _, st := range m.Gear {
				fmt.Fprint(h, st.Item, st.Count)
			}
		}
		if saved && !isPlayer(e) {
			fmt.Fprint(h, nbt.Format(z.Save(e)))
		}
		sums[name] = h.Sum64()
	}
	return sums
}

func TestZooDoesNotAllocate(t *testing.T) {
	z := newZooPark(t, zooLatest, geom.ChunkPos{X: 2, Z: 2}, false)
	r := rand.New(rand.NewPCG(4, 4))
	p, _ := z.join("Anna", 0, 0, 0)
	m, tk := motion{z.Entities}, &tick.Tick{Levels: []*tick.Level{z.level}}
	var chunks []geom.ChunkPos
	for i := range int32(64) {
		chunks = append(chunks, geom.ChunkPos{X: i & 7, Z: i >> 3})
	}
	var intents []tick.Intent
	round := func() {
		z.now++
		intents = m.Compute(tk, 0, tick.RegionKey{}, chunks, intents[:0])
		for i := range intents {
			if in := &intents[i]; in.Kind == tick.MoveEntity && !z.applyMove(tk, z.level, in) {
				z.commitMove(tk, z.level, in)
			}
		}
		for e := range z.level.Ents.(*entity.Index).All() {
			if m, ok := e.Logic.(*Mob); ok {
				m.deeds = m.deeds[:0]
			}
		}
	}
	for _, kind := range z.minds() {
		var some []*entity.Entity
		for range 8 {
			some = append(some, z.settle(kind, z.spot(r, kind, geom.ChunkPos{})))
		}
		z.Move(p.Entity, Place{Level: z.level, Pos: plus(some[0].Body.Pos, geom.Vec3{X: 3})})
		z.live(20)
		for _, e := range some {
			if alive(e) {
				z.SetTarget(e, p.Entity, AimByPlugin)
			}
		}
		for range 150 {
			round()
		}
		allowed := 0.0
		if z.name(kind) == "dolphin" {
			allowed = float64(len(some)) // clients hear in each tick how much air it has left
		}
		if n := testing.AllocsPerRun(200, round); n > allowed {
			t.Errorf("%s: %v allocations per tick", z.name(kind), n)
		}
		z.clear()
	}

	z.overrun()
	x := spawning{z.Entities}
	var regions []tick.RegionKey
	appear := func() {
		tk.Number++
		regions, intents = x.Regions(tk, regions[:0]), intents[:0]
		for _, k := range regions {
			land := parkChunks(k)
			intents = x.Compute(tk, 0, k, land[:], intents)
		}
	}
	for range 200 {
		appear()
	}
	if n := testing.AllocsPerRun(200, appear); n != 0 {
		t.Errorf("%v allocations in a round of spawning", n)
	}
}

// TestZooHasLimits lets everything appear except for the categories that may have nobody.
func TestZooHasLimits(t *testing.T) {
	for first, sky := range []*testSky{{}, {darkness: night}} { // nobody that is wild by night, then nobody that is by day
		z := newZooPark(t, zooLatest, geom.ChunkPos{X: 4, Z: 4}, false)
		none := map[string]Group{}
		for i, c := range z.data.Categories {
			if i%2 == first {
				none[c.Name] = Group{Limit: 0, Every: 1, Stay: -1, Gone: -1}
			}
		}
		z.light(parkGround)
		z.env.Sky = sky
		decided(func(set *Settings) { set.Groups = none })(&z.env)
		z.rooms[0].settle(z.Entities, z.settingsOf(z.level))
		z.overrun()
		z.join("Anna", 128.5, 64, 128.5)
		z.appearFor(4000)
		came := map[string]int{}
		for _, e := range z.all() {
			if !isPlayer(e) {
				came[z.data.Categories[z.data.Entities[e.Type].Category].Name]++
			}
		}
		for name := range none {
			if came[name] > 0 {
				t.Errorf("%d of category %s, which may have none", came[name], name)
			}
		}
		if len(came) == 0 {
			t.Error("nothing appears at all")
		}
		t.Log(came)
	}
}
