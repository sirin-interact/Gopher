package entities

import (
	"encoding/binary"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// newPackLab is a meadow with everything of a real version.
func newPackLab(t *testing.T, version string, sky *testSky) *lab {
	d := loadPack(t, version)
	items, err := item.NewCatalog(d)
	if err != nil {
		t.Fatal(err)
	}
	enchantments, err := enchant.Load(items)
	if err != nil {
		t.Fatal(err)
	}
	book, err := recipe.Load(items, enchantments)
	if err != nil {
		t.Fatal(err)
	}
	c, err := codec.New(codec.Config{Table: codec.NewTable(), Data: d, Packets: d.Packets})
	if err != nil {
		t.Fatal(err)
	}
	b := newLabWith(t, d, func(e *Env) {
		e.Stores = packStores{&testStores{}, items}
		e.Component = c.Component
		e.Items, e.Loot, e.Sky, e.Shops = items, loot.New(book), sky, &testShop{}
		e.Warn = func(err error) { t.Error(err) }
	})
	b.blocks.Fill(-48, 63, -48, 48, 63, 48, "grass_block")
	b.sunlight()
	return b
}

// quiet forgets what others have heard and seen so far.
func (b *lab) quiet() { b.audience.near, b.audience.watchers = nil, nil }

// heard counts the sounds with a name since quiet, and checks that the version knows all of them.
func (b *lab) heard(name key.Key) (n int) {
	b.t.Helper()
	for _, m := range b.audience.near {
		if x, ok := m.(*out.Sound); ok {
			if x.ID == registry.None {
				b.t.Errorf("no sound %s", x.Name)
			}
			if x.Name == name {
				n++
			}
		}
	}
	return n
}

// shown counts the events of a name that others have seen since quiet.
func (b *lab) shown(name string) (n int) {
	code, ok := b.data.EntityEvents[name]
	if !ok {
		b.t.Fatalf("no event %s", name)
	}
	for _, m := range b.audience.watchers {
		if x, ok := m.(*out.EntityStatus); ok && x.Code == code {
			n++
		}
	}
	return n
}

var versions = []string{"1.21.11", "26.1.2", "26.2", "26.3", "26.4.1"}

func TestMobsOfEveryVersion(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{darkness: night})
			p, _ := b.join("Anna", 20.5, 64, 0.5)
			for _, name := range []string{"cow", "pig", "sheep", "chicken", "zombie", "skeleton", "creeper", "spider", "slime", "enderman", "villager"} {
				kind := b.Types.ID(key.MC(name))
				if b.kinds[kind] == nil {
					t.Fatalf("no behaviour for %s of class %s", name, b.data.Entities[kind].Class)
				}
				e := b.Spawn(b.level, kind, geom.Vec3{X: 1.5, Y: 64, Z: 1.5}, Summoned)
				m := e.Logic.(*Mob)
				if m.kind.diet != "" && len(m.kind.food) == 0 {
					t.Errorf("%s has no food", name)
				}
				for _, sound := range []string{"hurt", "death"} {
					b.audience.near = nil
					b.call(e, sound)
					if x, ok := last[*out.Sound](b.audience.near); !ok || x.ID == registry.None {
						t.Errorf("no sound %s for %s: %v", sound, name, x)
					}
				}
				saved := b.Save(e)
				again, err := b.Load(saved.Clone())
				if err != nil {
					t.Fatal(err)
				}
				if third := b.Save(again); !nbt.Equal(third, saved) {
					t.Errorf("%s changes when it is saved twice:\n%s\n%s", name, nbt.Format(saved), nbt.Format(third))
				}
				b.pass(5)
				m.pause = 0
				b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1000)
			}
			items, points := b.things()
			if items["minecraft:beef"] < 1 || items["minecraft:porkchop"] < 1 || items["minecraft:mutton"] < 1 || items["minecraft:chicken"] != 1 || points < 25 {
				t.Errorf("the dead left %v and %d points", items, points)
			}
		})
	}
}

func TestAnimalsOfEveryVersion(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			p, _ := b.join("Anna", 0.5, 64, 1.5)
			sheep, _ := b.put("sheep", 0.5, 64, 0.5)
			b.hold(p, "blue_dye", 1)
			equal(t, "dyes", b.Interact(p, sheep, Touch{}), true)
			b.hold(p, "shears", 1)
			equal(t, "shears", b.Interact(p, sheep, Touch{}), true)
			if items, _ := b.things(); items["minecraft:blue_wool"] < 1 || items["minecraft:blue_wool"] > 3 {
				t.Errorf("sheared %v", items)
			}
			hen, m := b.put("chicken", 3.5, 64, 0.5)
			b.pickBreed(hen.Type, registry.None, b.level, geom.BlockPos{}, hen.Extra)
			m.Nature.(*Chicken).Egg = 1
			b.pass(3)
			if items, _ := b.things(); items["minecraft:egg"]+items["minecraft:brown_egg"]+items["minecraft:blue_egg"] != 1 {
				t.Errorf("laid %v by %s", items, nbt.Format(hen.Extra))
			}
			plain := b.load(t, "chicken", geom.Vec3{X: -3.5, Y: 64, Z: 0.5})
			if laid := b.roll(plain, eggsTable, Occasion{}); len(laid) != 1 || laid[0].Item != b.stack("egg", 1).Item {
				t.Errorf("a chicken of no kind laid %v", laid)
			}
			for biome, want := range map[key.Key]string{"minecraft:plains": "minecraft:temperate", "minecraft:snowy_plains": "minecraft:cold", "minecraft:desert": "minecraft:warm"} {
				c := nbt.NewCompound()
				b.pickBreed(b.Types.ID("minecraft:cow"), b.data.ID(biomes, biome), b.level, geom.BlockPos{}, c)
				if got, _ := c.String("variant"); got != want {
					t.Errorf("a cow in %s is %s", biome, got)
				}
			}
			v, x := b.put("villager", -5.5, 64, 0.5)
			b.SetJob(v, b.data.ID(professions, "minecraft:farmer"), 1)
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: -5.5, Y: 64, Z: 1.5}})
			b.hold(p, "stone", 1)
			equal(t, "trades", b.Interact(p, v, Touch{}), true)
			for level := int32(2); level <= mostLevels; level++ {
				villager := x.Nature.(*Villager)
				villager.customer, villager.wait, villager.learns, villager.Trader.XP = 0, 1, true, levelXP[level-2]
				b.pass(2)
				if villager.Trader.Level != level || len(villager.Trader.Offers) < int(level)*2-1 {
					t.Errorf("level %d with %d offers, want %d", villager.Trader.Level, len(villager.Trader.Offers), level)
				}
			}
			saves := []*nbt.Compound{b.Save(v)}
			for range 2 {
				again, err := b.Load(saves[len(saves)-1].Clone())
				if err != nil {
					t.Fatal(err)
				}
				saves = append(saves, b.Save(again))
			}
			// The first save may spell out values that are the default of a component.
			if !nbt.Equal(saves[1], saves[2]) {
				t.Errorf("the villager changes when it is saved again:\n%s\n%s", nbt.Format(saves[1]), nbt.Format(saves[2]))
			}
			offers := first(first(saves[0].Compound("Offers")).List("Recipes"))
			equal(t, "saved offers", len(first(first(saves[2].Compound("Offers")).List("Recipes")).Items), len(offers.Items))
			saves[0].Put("Offers", first(saves[2].Compound("Offers")))
			if !nbt.Equal(saves[0], saves[2]) {
				t.Errorf("saved villager: %s, want %s", nbt.Format(saves[0]), nbt.Format(saves[2]))
			}
			for name, job := range workplaces {
				if got := b.jobAt(b.book.Kind(b.data.Blocks[b.data.ID(blocks, name)].Default)); got == registry.None || b.data.Reg[professions].Key(got) != job {
					t.Errorf("%s does not make a %s", name, job)
				}
			}
		})
	}
}

func TestNothingIsLostInAnyVersion(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) { newPackLab(t, version, &testSky{darkness: night}).loseNothing() })
	}
}

func TestHabitatsOfEveryVersion(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{darkness: night})
			in := func(biome, group, name string) (weight int32) {
				h := &b.habitats[b.data.ID(biomes, key.MC(biome))]
				for i, c := range b.data.Categories {
					if c.Name != group {
						continue
					}
					for _, x := range h.spawns[i] {
						if x.kind == b.Types.ID(key.MC(name)) {
							weight += x.weight
						}
					}
				}
				return weight
			}
			equal(t, "spiders, cows and slimes of the plains", [3]int32{in("plains", "monster", "spider"), in("plains", "creature", "cow"), in("plains", "monster", "slime")}, [3]int32{100, 8, 100})
			equal(t, "endermen of the end", in("the_end", "monster", "enderman"), int32(10))
			forest := &b.habitats[b.data.ID(biomes, "minecraft:warped_forest")]
			equal(t, "cost of endermen", forest.costs[b.Types.ID("minecraft:enderman")], spawnCost{1, 0.12})
			overworld, nether := b.gloomOf(b.data.ID("minecraft:dimension_type", "minecraft:overworld")), b.gloomOf(b.data.ID("minecraft:dimension_type", "minecraft:the_nether"))
			equal(t, "darkness", [2]gloom{overworld, nether}, [2]gloom{{0, 7, 0}, {7, 7, 15}})
		})
	}
}

// TestLooksOnTheWire encodes what saved entities look like with the real codec, which refuses values of a wrong kind.
func TestLooksOnTheWire(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	c, err := codec.New(codec.Config{Table: codec.NewTable(), Data: b.data, Packets: b.data.Packets})
	if err != nil {
		t.Fatal(err)
	}
	pose := nbt.NewCompound()
	for _, part := range []string{"Head", "Body", "LeftArm", "RightArm", "LeftLeg", "RightLeg"} {
		pose.Put(part, nbt.NewList(nbt.Float, float32(1), float32(2), float32(3)))
	}
	values := map[string]any{
		"variant": "minecraft:temperate", "sound_variant": "minecraft:classic", "CollarColor": int8(3), "Variant": int32(1), "Strength": int32(3), "RabbitType": int32(4), "Type": "red", "type": "large",
		"MainGene": "lazy", "HiddenGene": "brown", "Color": int8(4), "Peek": int8(30), "AttachFace": int8(2), "size": int32(3), "Facing": int8(3), "facing": int8(1), "ItemRotation": int8(5),
		"Owner": []int32{1, 2, 3, 4}, "IsBaby": int8(1), "AgeLocked": int8(1), "IsScreamingGoat": int8(1), "HasLeftHorn": int8(0), "HasRightHorn": int8(0), "has_egg": int8(1), "sheared": int8(1),
		"ChestedHorse": int8(1), "Tame": int8(1), "Sitting": int8(1), "HasNectar": int8(1), "Pumpkin": int8(0), "Small": int8(1), "Invisible": int8(1), "TicksFrozen": int32(20), "Glowing": int8(1),
		"Item": nbt.NewCompound().Put("id", "minecraft:stone").Put("count", int32(1)), "VillagerData": nbt.NewCompound().Put("type", "minecraft:taiga").Put("profession", "minecraft:mason").Put("level", int32(2)),
		"Pose": pose, "ShowBottom": int8(0), "color": "red", "FromBucket": int8(1), "beam_target": []int32{1, 2, 3},
		"CustomName": "Berta", "Age": int32(-20), "powered": int8(1), "ignited": int8(1), "Size": int32(2), "carriedBlockState": "minecraft:dirt", "Sheared": int8(1),
		"anger_end_time": int64(700), "PuffState": int32(2), "Sleeping": int8(1), "GotFish": int8(1), "Moistness": int32(9), "DarkTicksRemaining": int32(8),
		"Trusting": int8(1), "state": "scared", "weather_state": "exposed", "PlayerCreated": int8(1), "BatFlags": int8(1), "IsImmuneToZombification": int8(1),
		"immovable": int8(1), "item": nbt.NewCompound().Put("id", "minecraft:stone").Put("count", int32(1)), "dangerous": int8(1), "profile": nbt.NewCompound().Put("name", "Alice"), "description": "sells hay", "custom_particle": nbt.NewCompound().Put("type", "minecraft:flame"),
		"Command": "say", "LastOutput": "done", "DragonPhase": int32(3), "Invul": int32(9),
		"DisplayState": "minecraft:dirt", "DisplayOffset": int32(3),
	}
	special := map[key.Key]map[string]any{
		"minecraft:cat": {"variant": "minecraft:tabby"}, "minecraft:wolf": {"variant": "minecraft:pale", "sound_variant": "minecraft:angry"}, "minecraft:painting": {"variant": "minecraft:kebab"},
	}
	shown := map[string]bool{}
	for i := range b.data.Entities {
		info := &b.data.Entities[i]
		saved := nbt.NewCompound().Put("id", string(info.Key)).Put("Pos", doubles(geom.Vec3{X: 1, Y: 70, Z: 1}))
		for name, v := range values {
			saved.Put(name, v)
		}
		for name, v := range special[info.Key] {
			saved.Put(name, v)
		}
		e, err := b.Load(saved)
		if err != nil {
			if registry.ID(i) != b.known.player {
				t.Errorf("%s: %v", info.Key, err)
			}
			continue
		}
		for _, l := range b.looks[e.Type] {
			if e.Meta[l.slot] != nil {
				shown[l.class+"."+l.field] = true
			}
		}
		m := out.EntityData{ID: 1, Type: e.Type}
		for slot, v := range e.Meta {
			if v != nil {
				m.Fields = append(m.Fields, out.Field{Index: uint8(slot), Value: v})
			}
		}
		if _, err := c.Append(nil, &m); err != nil {
			t.Errorf("%s: %v", info.Key, err)
		}
		if n := b.Data(e); math.Abs(float64(n)) > 10 {
			t.Errorf("%s comes with the number %d", info.Key, n)
		}
	}
	for _, l := range allLooks {
		if !shown[l.class+"."+l.field] {
			t.Errorf("%s.%s was never set", l.class, l.field)
		}
	}
}

// TestOrnamentsOfEveryVersion hangs up frames and every painting, and looks for all sounds they make.
func TestOrnamentsOfEveryVersion(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			b.blocks.Fill(-20, 64, -1, 20, 84, -1, "stone")
			p, _ := b.join("Anna", 0.5, 64, 1.5)
			b.SetMode(p, Creative)
			for i, name := range []string{"item_frame", "glow_item_frame", "painting", "armor_stand"} {
				b.audience.near = nil
				b.holdsNow(p, name, 1)
				on, side := geom.BlockPos{X: int32(4*i) - 2, Y: 65, Z: -1}, geom.South
				if name == "armor_stand" {
					on, side = geom.BlockPos{X: 2, Y: 63, Z: 3}, geom.Up
				}
				b.setPlace(p.Entity, geom.Vec3{X: float64(on.X), Y: 64, Z: 2.5}, geom.Rot{})
				if !b.UseOn(p, false, on, side, [3]float32{}) {
					t.Fatalf("no %s", name)
				}
				if x, ok := last[*out.Sound](b.audience.near); !ok || x.ID == registry.None {
					t.Errorf("no sound for %s: %v", name, x)
				}
			}
			for _, class := range []string{"GlowItemFrame", "Painting", "ArmorStand"} {
				b.again(b.must(class))
			}
			for _, sound := range []key.Key{"entity.item_frame.add_item", "entity.glow_item_frame.rotate_item", "entity.item_frame.remove_item", "entity.item_frame.break", "entity.painting.break",
				"entity.armor_stand.break", "item.lead.tied", "item.lead.untied", "item.lead.break", "item.shears.snip"} {
				if b.data.ID(sounds, "minecraft:"+sound) == registry.None {
					t.Errorf("no sound %s", sound)
				}
			}
			for i, size := range b.hangings.sizes {
				e := b.must("Painting")
				if !b.Rehang(e, geom.South, registry.ID(i), true) {
					t.Fatal("it does not change")
				}
				box := e.Body.Box()
				near(t, "width", box.Max.X-box.Min.X, size[0])
				near(t, "height", box.Max.Y-box.Min.Y, size[1])
				if blockAt(geom.Vec3{X: box.Min.X + 1e-6, Y: box.Min.Y + 1e-6}) != blockAt(geom.Vec3{X: box.Min.X + 0.5, Y: box.Min.Y + 0.5}) {
					t.Errorf("%v is between the blocks: %v", size, box)
				}
			}
		})
	}
}

// TestPaintedLooksAreSaved changes what clients see of every type and looks for it after the entity was on the disk.
func TestPaintedLooksAreSaved(t *testing.T) {
	for _, version := range []string{versions[0], versions[len(versions)-1]} {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			b.env.Clock = func(*tick.Level) int64 { return 0 }
			stone := item.Stack{Item: b.data.ID(itemTypes, "minecraft:stone"), Count: 1}
			dirt := b.data.Blocks[b.data.ID(blocks, "minecraft:dirt")].Default
			// The values of a field, of which one is not the default.
			values := map[string][]any{
				"DATA_BABY_ID": {}, "DATA_WOOL_ID": {int8(5), int8(5 | 16)}, "DATA_VILLAGER_DATA": {[3]int32{1, 2, 3}}, "DATA_CARRY_STATE": {dirt, nil}, "DATA_ITEM": {stone},
				"DATA_CUSTOM_NAME": {}, "DATA_CLIENT_FLAGS": {int8(5)}, "DATA_PUMPKIN_ID": {int8(0)}, "DATA_COLOR_ID": {int8(3)}, "DATA_BEAM_TARGET": {&geom.BlockPos{X: 1, Y: 2, Z: 3}},
				"DATA_OWNERUUID_ID": {&entity.UUID{1, 2}}, "DATA_ID_CUSTOM_DISPLAY_BLOCK": {dirt}, "DATA_ID_COMMAND_NAME": {"say"}, "DATA_ID_LAST_OUTPUT": {text.Text{Value: "done"}},
				"DATA_ANGER_END_TIME": {int64(77)}, "DATA_ATTACH_FACE_ID": {geom.North}, "DATA_DIRECTION": {geom.North},
				"DATA_COLOR": {uint8(3)}, "DATA_PROFILE": {nbt.NewCompound().Put("name", "Alice")}, "DATA_DESCRIPTION": {&text.Text{Value: "sells hay"}}, "DATA_PARTICLE": {nbt.NewCompound().Put("type", "minecraft:flame")},
				"DATA_TYPE": {int32(0), int32(1)}, "DATA_TYPE_ID": {int32(1)}, "FROM_BUCKET": {true}, "PUFF_STATE": {int32(2), int32(1)},
			}
			seen := map[string]bool{}
			for i := range b.data.Entities {
				info := &b.data.Entities[i]
				if info.Is("HangingEntity") || info.Class == "ArmorStand" {
					continue
				}
				for _, l := range b.looks[i] {
					list, ok := values[l.field]
					if info.Class == "SulfurCube" && l.slot == b.known.size {
						list, ok = []any{int32(sulfurLarge), int32(sulfurSmall)}, true
					}
					if !ok {
						switch was := b.defaultOf(registry.ID(i), l.slot).(type) {
						case bool:
							list = []any{!was, was}
						case int8:
							bit, ok := map[string]int8{"Bee": 4, "AbstractHorse": 2, "Fox": 32}[l.class]
							if !ok {
								bit = 1
							}
							list = []any{bit}
						case int32:
							list = []any{int32(3), int32(1)}
						case uint8:
							list = []any{uint8(2)}
						case registry.ID:
							list = []any{registry.ID(1), registry.ID(0)}
						case [3]float32:
							list = []any{[3]float32{1, 2, 3}}
						default:
							t.Fatalf("no value for %s.%s", l.class, l.field)
						}
					}
					for _, x := range list {
						e, err := b.Load(nbt.NewCompound().Put("id", string(info.Key)).Put("Pos", doubles(geom.Vec3{X: 1, Y: 70, Z: 1})))
						if err != nil {
							t.Fatal(err)
						}
						b.Paint(e, l.slot, x)
						for _, how := range []string{"saved", "rewritten"} {
							again, err := b.Load(b.Save(e).Clone())
							if how == "rewritten" {
								err = b.Rewrite(e, b.Save(e).Put("Silent", int8(1)))
								again = e
							}
							if err != nil {
								t.Fatal(err)
							}
							if got := again.Meta[l.slot]; !reflect.DeepEqual(got, x) && !(got == nil && reflect.DeepEqual(b.defaultOf(registry.ID(i), l.slot), x)) {
								t.Errorf("%s of %s is %v after it was %s, not %v", l.field, info.Key, got, how, x)
							}
						}
					}
					seen[l.class+"."+l.field] = true
				}
			}
			for _, l := range allLooks {
				if name := l.class + "." + l.field; !seen[name] && version != versions[0] && !strings.Contains("HangingEntity ItemFrame Painting ArmorStand", l.class) {
					t.Errorf("no entity has %s", name)
				}
			}
		})
	}
}

// defaultOf reads the simple values that a field has while nobody has changed it.
func (b *lab) defaultOf(kind registry.ID, slot entity.Slot) any {
	for _, f := range b.data.Entities[kind].Fields {
		if entity.Slot(f.Index) != slot {
			continue
		}
		switch name := b.data.Enums["EntityDataSerializer"][f.Serializer]; name {
		case "boolean":
			return f.Default[0] != 0
		case "byte":
			return int8(f.Default[0])
		case "int":
			n, _ := binary.Uvarint(f.Default)
			return int32(uint32(n))
		case "rotations":
			return [3]float32{}
		case "armadillo_state", "weathering_copper_state":
			return f.Default[0]
		default:
			if b.data.Reg[key.Key("minecraft:"+name)] != nil {
				return registry.ID(f.Default[0])
			}
		}
	}
	return nil
}

// TestVariety looks at many new beings of the kinds that differ, and brings some of each through the disk.
func TestVariety(t *testing.T) {
	for _, version := range []string{versions[0], versions[len(versions)-1]} {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			fresh := func(name string) (*entity.Entity, *Mob) {
				t.Helper()
				e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:"+name).Put("Pos", doubles(geom.Vec3{X: 1, Y: 64, Z: 1})))
				if err != nil {
					t.Fatal(err)
				}
				b.Vary(e, b.level, ByPlugin)
				return e, e.Logic.(*Mob)
			}
			for name, held := range map[string]string{"skeleton": "bow", "stray": "bow", "wither_skeleton": "stone_sword", "pillager": "crossbow", "vindicator": "iron_axe",
				"zombified_piglin": "golden_sword golden_spear", "piglin_brute": "golden_axe"} {
				_, m := fresh(name)
				if got := b.data.Items[m.Gear[MainHand].Item].Key; m.Gear[MainHand].Count != 1 || !strings.Contains(held, strings.TrimPrefix(string(got), "minecraft:")) {
					t.Errorf("a %s holds %s", name, got)
				}
			}
			for name, field := range map[string]string{"horse": "Variant", "llama": "Strength", "rabbit": "RabbitType", "axolotl": "Variant", "parrot": "Variant", "panda": "MainGene", "salmon": "type",
				"tropical_fish": "Variant", "cat": "variant", "magma_cube": "Size", "slime": "Size", "zombie_villager": "VillagerData", "sheep": "Color", "piglin": "equipment", "wolf": "sound_variant"} {
				kinds := map[string]bool{}
				for range 200 {
					e, m := fresh(name)
					saved := b.Save(e)
					if v, ok := saved.Get(field); ok {
						kinds[nbt.Format(v)] = true
					}
					again, err := b.Load(saved.Clone())
					if err != nil {
						t.Fatal(err)
					}
					if !nbt.Equal(b.Save(again), saved) {
						t.Fatalf("%s changes on the disk: %s, %s", name, nbt.Format(saved), nbt.Format(b.Save(again)))
					}
					if most := float32(m.Value(b.known.maxHealth)); m.Health != most {
						t.Fatalf("a new %s has %v of %v health", name, m.Health, most)
					}
				}
				if len(kinds) < 2 {
					t.Errorf("every %s is the same: %v", name, kinds)
				}
			}
			// What no file says stays when a plugin changes something else.
			fox, _ := b.put("fox", 1, 64, 1)
			b.Paint(fox, b.Types.Of(fox.Type, "Fox", "DATA_FLAGS_ID"), int8(32))
			b.Paint(fox, b.Types.Slot("LivingEntity", "DATA_ARROW_COUNT_ID"), int32(3))
			fox.SetFlag(b.known.flags, flagBurning, true)
			allay, _ := b.put("allay", 1, 64, 1)
			b.Paint(allay, b.Types.Of(allay.Type, "Allay", "DATA_DANCING"), true)
			for _, x := range []*entity.Entity{fox, allay} {
				if err := b.Rewrite(x, b.Save(x).Put("Silent", int8(1))); err != nil {
					t.Fatal(err)
				}
			}
			if fox.Meta[b.Types.Slot("LivingEntity", "DATA_ARROW_COUNT_ID")] != any(int32(3)) || !fox.Flag(b.known.flags, flagBurning) || allay.Meta[b.Types.Of(allay.Type, "Allay", "DATA_DANCING")] != any(true) {
				t.Errorf("a fox and an allay after a change: %v, %v", fox.Meta, allay.Meta)
			}
			e, m := fresh("magma_cube")
			b.Paint(e, b.known.size, int32(4))
			box := e.Body.Box()
			equal(t, "health of a large cube", m.Health, 16)
			if wide := box.Max.X - box.Min.X; wide < 1.9 {
				t.Errorf("a large cube is %v wide", wide)
			}
		})
	}
}

// workplaces are the blocks at which villagers work.
var workplaces = map[key.Key]key.Key{
	"minecraft:barrel": "minecraft:fisherman", "minecraft:blast_furnace": "minecraft:armorer", "minecraft:brewing_stand": "minecraft:cleric",
	"minecraft:cartography_table": "minecraft:cartographer", "minecraft:cauldron": "minecraft:leatherworker", "minecraft:water_cauldron": "minecraft:leatherworker",
	"minecraft:lava_cauldron": "minecraft:leatherworker", "minecraft:powder_snow_cauldron": "minecraft:leatherworker", "minecraft:composter": "minecraft:farmer",
	"minecraft:fletching_table": "minecraft:fletcher", "minecraft:grindstone": "minecraft:weaponsmith", "minecraft:lectern": "minecraft:librarian",
	"minecraft:loom": "minecraft:shepherd", "minecraft:smithing_table": "minecraft:toolsmith", "minecraft:smoker": "minecraft:butcher", "minecraft:stonecutter": "minecraft:mason",
}
