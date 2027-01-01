package entities

import (
	"errors"
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestWhatMobsPickUp offers things to beings that already have something. Each line was seen on the official server.
func TestWhatMobsPickUp(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.env.Spells = undeadBinds{}
		spells := func(name string, all ...string) item.Stack {
			list := nbt.NewCompound()
			for _, x := range all {
				list.Put("minecraft:"+x, int32(1))
			}
			return b.with(b.stack(name, 1), "minecraft:enchantments", list)
		}
		worn := func(name string, damage int32) item.Stack { return b.env.Items.WithDamage(b.stack(name, 1), damage) }
		named := func(name string) item.Stack { return b.with(b.stack(name, 1), "minecraft:custom_name", "X") }
		one := func(name string) item.Stack {
			if name == "" {
				return item.Stack{}
			}
			return b.stack(name, 1)
		}
		const nowhere = uint8(255)
		for _, x := range []struct {
			mob        string
			slot       uint8 // of what it has
			has, finds item.Stack
			to         uint8
		}{
			{"zombie", MainHand, one(""), one("dirt"), MainHand}, {"zombie", MainHand, one(""), one("glow_ink_sac"), nowhere}, {"zombie", MainHand, one(""), one("egg"), MainHand},
			{"zombie", MainHand, one("dirt"), one("stick"), nowhere}, {"zombie", MainHand, one("dirt"), one("wooden_sword"), MainHand},
			{"zombie", MainHand, one("iron_shovel"), one("iron_sword"), MainHand}, {"zombie", MainHand, one("iron_sword"), one("iron_shovel"), nowhere},
			{"zombie", MainHand, one("iron_sword"), one("iron_spear"), nowhere}, {"zombie", MainHand, one("iron_spear"), one("iron_sword"), MainHand},
			{"zombie", MainHand, one("iron_sword"), one("bow"), nowhere}, {"zombie", MainHand, one("iron_sword"), one("iron_axe"), MainHand},
			{"zombie", MainHand, one("diamond_sword"), one("mace"), nowhere}, {"zombie", MainHand, one("iron_sword"), one("trident"), MainHand},
			{"zombie", MainHand, one("golden_sword"), one("wooden_sword"), nowhere}, {"zombie", MainHand, one("wooden_sword"), one("golden_sword"), nowhere},
			{"zombie", MainHand, one("iron_sword"), spells("iron_sword", "sharpness"), MainHand}, {"zombie", MainHand, spells("iron_sword", "sharpness"), spells("iron_sword", "smite"), nowhere},
			{"zombie", MainHand, spells("iron_sword", "sharpness"), spells("iron_sword", "unbreaking", "looting"), MainHand},
			{"zombie", MainHand, worn("iron_sword", 50), one("iron_sword"), MainHand}, {"zombie", MainHand, worn("iron_sword", 50), worn("iron_sword", 40), MainHand},
			{"zombie", MainHand, worn("iron_sword", 40), worn("iron_sword", 50), nowhere}, {"zombie", MainHand, one("iron_sword"), named("iron_sword"), MainHand},
			{"zombie", MainHand, one("iron_sword"), one("iron_sword"), nowhere},
			{"zombie", Head, one("iron_helmet"), one("diamond_helmet"), Head}, {"zombie", Head, one("iron_helmet"), one("chainmail_helmet"), MainHand},
			{"zombie", Head, one("iron_helmet"), one("zombie_head"), MainHand}, {"zombie", Head, one("turtle_helmet"), one("iron_helmet"), MainHand},
			{"zombie", Head, one("iron_helmet"), spells("iron_helmet", "protection"), Head}, {"zombie", Head, spells("iron_helmet", "binding_curse"), one("diamond_helmet"), MainHand},
			{"zombie", Head, one(""), one("zombie_head"), Head}, {"zombie", Head, one(""), one("carved_pumpkin"), Head},
			{"zombie", Chest, one("leather_chestplate"), one("elytra"), MainHand}, {"zombie", Chest, one("elytra"), one("leather_chestplate"), Chest}, {"zombie", Chest, one(""), one("elytra"), Chest},
			{"zombie", Chest, one("diamond_chestplate"), one("netherite_chestplate"), Chest}, {"zombie", Feet, one("chainmail_boots"), one("iron_boots"), Feet},
			{"zombie", Feet, one("leather_boots"), one("golden_boots"), MainHand}, {"zombie", Legs, one("golden_leggings"), one("copper_leggings"), MainHand},
			{"zombie", OffHand, one(""), one("shield"), OffHand}, {"zombie", OffHand, one("stick"), one("shield"), nowhere},
			{"zombie", MainHand, one(""), one("saddle"), nowhere}, {"zombie", MainHand, one(""), one("wolf_armor"), nowhere},
			{"skeleton", MainHand, one("bow"), one("diamond_sword"), nowhere}, {"skeleton", MainHand, one("stone_sword"), one("bow"), MainHand}, {"stray", MainHand, one("stone_sword"), one("bow"), MainHand},
			{"skeleton", MainHand, one("bow"), spells("bow", "power"), MainHand}, {"skeleton", MainHand, one("bow"), one("crossbow"), nowhere}, {"skeleton", MainHand, one(""), one("dirt"), MainHand},
			{"skeleton", MainHand, one("bow"), one("arrow"), nowhere}, {"wither_skeleton", MainHand, one("stone_sword"), one("bow"), nowhere}, {"wither_skeleton", MainHand, one("stone_sword"), one("iron_sword"), MainHand},
			{"wither_skeleton", MainHand, one(""), one("bow"), nowhere}, {"wither_skeleton", MainHand, one(""), one("crossbow"), nowhere},
			{"drowned", MainHand, one("trident"), one("diamond_sword"), nowhere}, {"drowned", MainHand, one("diamond_sword"), one("trident"), MainHand}, {"drowned", MainHand, one("fishing_rod"), one("dirt"), nowhere},
			{"drowned", MainHand, one(""), one("iron_spear"), nowhere}, {"stray", MainHand, one("dirt"), one("iron_spear"), nowhere}, {"wither_skeleton", MainHand, one(""), one("iron_spear"), nowhere},
			{"husk", MainHand, one(""), one("iron_spear"), MainHand}, {"skeleton", MainHand, one(""), one("glow_ink_sac"), MainHand},
			{"zombie_villager", MainHand, one(""), one("glow_ink_sac"), nowhere}, {"zombified_piglin", MainHand, one(""), one("glow_ink_sac"), MainHand},
			{"zombie", Head, one(""), one("chainmail_helmet"), Head}, {"zombie", MainHand, one("dirt"), one("nautilus_shell"), nowhere}, {"wither_skeleton", MainHand, one("bow"), one("stone_sword"), MainHand},
			{"zombified_piglin", MainHand, one("golden_sword"), one("golden_spear"), nowhere}, {"zombified_piglin", MainHand, one("golden_sword"), one("gold_ingot"), nowhere},
			{"zombified_piglin", MainHand, one("golden_sword"), one("iron_sword"), MainHand},
			{"cow", Head, one("leather_helmet"), one("iron_helmet"), Head}, {"cow", Head, one("iron_helmet"), one("leather_helmet"), MainHand}, {"cow", MainHand, one("stick"), one("bow"), nowhere},
			{"cow", MainHand, one(""), one("glow_ink_sac"), MainHand}, {"vindicator", MainHand, one(""), one("iron_spear"), MainHand}, {"cow", MainHand, one(""), one("saddle"), nowhere},
			{"cow", MainHand, one(""), one("white_carpet"), nowhere}, {"cow", MainHand, one(""), one("iron_horse_armor"), nowhere}, {"ghast", MainHand, one(""), one("white_harness"), nowhere},
			{"pig", MainHand, one(""), one("saddle"), Saddle}, {"strider", MainHand, one(""), one("saddle"), Saddle}, {"horse", MainHand, one(""), one("saddle"), Saddle}, {"horse", Saddle, one("saddle"), one("saddle"), nowhere},
			{"skeleton_horse", MainHand, one(""), one("saddle"), Saddle}, {"llama", MainHand, one(""), one("saddle"), nowhere}, {"happy_ghast", MainHand, one(""), one("saddle"), nowhere},
			{"horse", MainHand, one(""), one("iron_horse_armor"), BodyArmor}, {"horse", BodyArmor, one("iron_horse_armor"), one("diamond_horse_armor"), BodyArmor},
			{"horse", BodyArmor, one("diamond_horse_armor"), one("iron_horse_armor"), MainHand}, {"zombie_horse", MainHand, one(""), one("iron_horse_armor"), BodyArmor},
			{"skeleton_horse", MainHand, one(""), one("iron_horse_armor"), nowhere}, {"llama", MainHand, one(""), one("white_carpet"), BodyArmor}, {"llama", BodyArmor, one("white_carpet"), one("red_carpet"), MainHand},
			{"happy_ghast", MainHand, one(""), one("white_harness"), BodyArmor}, {"wolf", MainHand, one(""), one("wolf_armor"), BodyArmor},
			{"nautilus", MainHand, one(""), one("saddle"), nowhere}, {"nautilus", MainHand, one(""), one("iron_nautilus_armor"), nowhere},
		} {
			e, m := b.put(x.mob, 0.5, 64, 0.5)
			e.Extra.PutBool(mayGather, true)
			m.Gear[x.slot] = x.has
			slot, ok := b.gearPlace(e, m, x.finds)
			if !ok {
				slot = nowhere
			}
			if slot != x.to {
				t.Errorf("a %s with %s in place %d takes %s to %d, want %d", x.mob, b.nameOf(x.has), x.slot, b.nameOf(x.finds), slot, x.to)
			}
			e.Extra.PutBool(mayGather, false)
			_, ok = b.gearPlace(e, m, x.finds)
			equal(t, "one that picks nothing up", ok, false)
			b.exit(e, entity.Discarded)
		}
	})
}

// undeadBinds knows the curse that makes gear stick to its wearer.
type undeadBinds struct{ noSpells }

func (undeadBinds) Binds(st item.Stack) bool {
	if st.Patch == nil {
		return false
	}
	for _, c := range st.Patch.Set {
		if list, ok := c.Data.(*nbt.Compound); ok && list.Has("minecraft:binding_curse") {
			return true
		}
	}
	return false
}

func (b *lab) nameOf(st item.Stack) key.Key {
	if st.Count <= 0 {
		return "nothing"
	}
	return b.data.Items[st.Item].Key
}

func TestFrostbitesPreferIceBalls(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		e, m := b.put("frostbite", 0.5, 64, 0.5)
		e.Extra.PutBool(mayGather, true)
		m.kind.goals = nil
		b.rearm(e, m, MainHand, b.stack("iron_sword", 1))
		b.drop("ice_ball", 4, 0.5, 64, 0.5)
		b.pass(20)
		equal(t, "takes all of them", m.Gear[MainHand], b.stack("ice_ball", 4))
		b.drop("diamond_sword", 1, 0.5, 64, 0.5)
		b.pass(20)
		equal(t, "keeps them", m.Gear[MainHand], b.stack("ice_ball", 4))
	}, "frostbite")
}

func TestZombiesKeepWhatTheyFind(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		for _, name := range append(append([]string{}, zombieKinds...), skeletonKinds...) {
			if !b.has(key.MC(name)) {
				continue
			}
			e, m := b.put(name, 0.5, 64, 0.5)
			m.kind.goals = nil
			b.rearm(e, m, MainHand, item.Stack{})
			b.drop("dirt", 5, 0.5, 64, 0.5)
			b.drop("iron_helmet", 1, 0.5, 64, 0.5)
			b.pass(40)
			equal(t, name+": what one takes that may not", [2]int32{m.Gear[MainHand].Count, m.Gear[Head].Count}, [2]int32{})
			e.Extra.PutBool(mayGather, true)
			b.pass(40)
			equal(t, name+": holds and wears", [2]item.Stack{m.Gear[MainHand], m.Gear[Head]}, [2]item.Stack{b.stack("dirt", 5), b.stack("iron_helmet", 1)})
			chances, _ := e.Extra.Compound("drop_chances")
			equal(t, name+": drops it again and stays", decimal(chances, "head", 0) == float64(alwaysDropped) && m.Stays, true)
			b.exit(e, entity.Discarded)

			if e, _ = b.put(name, 0.5, 64, 0.5); !b.data.Entities[e.Type].Is("Zombie") {
				b.exit(e, entity.Discarded)
				continue
			}
			b.SetGrowth(e, forever)
			e.Extra.PutBool(mayGather, true)
			_, on := b.gearPlace(e, e.Logic.(*Mob), b.stack("brown_egg", 1))
			chicken, _ := b.put("chicken", 0.5, 64, 0.5)
			b.Seat(e, chicken)
			_, off := b.gearPlace(e, e.Logic.(*Mob), b.stack("brown_egg", 1))
			equal(t, name+": takes eggs, and on a chicken", [2]bool{on, off}, [2]bool{true, false})
			b.exit(e, entity.Discarded)
			b.exit(chicken, entity.Discarded)
		}
	})
}

// TestAnybodyPicksThingsUp: all that is within reach at once, babies and those without a will of their own, too. Some never do it in this way.
func TestAnybodyPicksThingsUp(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		gear := []string{"iron_sword", "shield", "iron_boots", "iron_leggings", "iron_chestplate", "iron_helmet"}
		for _, x := range []struct {
			mob   string
			still bool
			age   int32
			takes int
		}{
			{"cow", false, 0, 6}, {"cow", true, 0, 6}, {"cow", false, -childhood, 6}, {"creeper", false, 0, 6}, {"iron_golem", false, 0, 6}, {"bat", false, 0, 6}, {"zombie", true, 0, 6},
			{"skeleton", false, 0, 6}, {"evoker", false, 0, 6}, {"villager", false, 0, 0}, {"pillager", false, 0, 0}, {"panda", false, 0, 0}, {"allay", false, 0, 0}, {"piglin_brute", false, 0, 0},
		} {
			e, m := b.put(x.mob, 0.5, 64, 0.5)
			if m.Still = x.still; x.age < 0 {
				b.SetGrowth(e, x.age)
			}
			m.Gear = [gearSlots]item.Stack{}
			for _, name := range gear {
				b.drop(name, 1, 0.5, 64, 0.5)
			}
			b.pass(1)
			equal(t, x.mob+": things that one takes that may not", m.Gear, [gearSlots]item.Stack{})
			e.Extra.PutBool(mayGather, true)
			b.pass(1)
			var got int
			for i, name := range gear {
				if m.Gear[[...]uint8{MainHand, OffHand, Feet, Legs, Chest, Head}[i]] == b.stack(name, 1) {
					got++
				}
			}
			equal(t, x.mob+": things that it takes", got, x.takes)
			for _, o := range b.of("item") {
				b.exit(o, entity.Discarded)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestWhoPutsOnSaddles offers them to those who take them only when they are tame or grown up.
func TestWhoPutsOnSaddles(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, x := range []struct {
			mob, more string
			value     any
			takes     bool
		}{
			{"donkey", "Tame", int8(0), false}, {"donkey", "Tame", int8(1), true}, {"mule", "Tame", int8(0), false}, {"mule", "Tame", int8(1), true}, {"horse", "Tame", int8(0), true},
			{"horse", "Age", int32(-childhood), true}, {"pig", "Age", int32(-childhood), false}, {"camel", "Tame", int8(0), true},
		} {
			e := b.load(t, x.mob, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, x.more, x.value, mayGather, int8(1))
			_, ok := b.gearPlace(e, e.Logic.(*Mob), b.stack("saddle", 1))
			equal(t, fmt.Sprint(x.mob, " with ", x.more, " ", x.value), ok, x.takes)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestThingsThatPluginsKeepFromMobs has things that are only on show, such as those of shops.
func TestThingsThatPluginsKeepFromMobs(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		for mob, thing := range map[string]string{"zombie": "diamond_sword", "skeleton": "bow", "piglin": "gold_ingot", "fox": "sweet_berries", "panda": "bamboo"} {
			e, m := b.put(mob, 0.5, 64, 0.5)
			m.kind.goals, m.Gear[MainHand] = nil, item.Stack{}
			e.Extra.PutBool(mayGather, true)
			o := b.drop(thing, 1, 0.5, 64, 0.5)
			o.Extra = nbt.NewCompound().PutBool("Paper.CanMobPickup", false)
			b.pass(3 * lookForItems)
			equal(t, mob+" leaves what is not for mobs", alive(o), true)
			o.Extra.PutBool("Paper.CanMobPickup", true)
			b.pass(3 * lookForItems)
			equal(t, mob+" leaves what it may take", alive(o), false)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestBrokenItemsAroundManyZombies lets zombies on several workers look at items whose components nobody can read.
func TestBrokenItemsAroundManyZombies(t *testing.T) {
	warned := map[string]int{}
	b := newMeadow(t, func(e *Env) {
		e.Component = func(registry.ID, []byte) (any, error) { return nil, errors.New("broken") }
		e.Warn = func(err error) { warned[err.Error()]++ }
	})
	for x := range int32(8) {
		for range 16 {
			at := float64(x*16 - 64 + 8)
			e, _ := b.put("zombie", at, 64, at)
			e.Extra.PutBool(mayGather, true)
			b.DropItem(b.level, geom.Vec3{X: at, Y: 64, Z: at}, geom.Vec3{},
				item.Stack{Item: b.stack("stone", 1).Item, Count: 1, Patch: &item.Patch{Set: []item.Value{{Type: b.partTypes[wornPart], Data: item.Opaque{1}}}}}, 0)
		}
	}
	b.passTogether(3*lookForItems, 8)
	equal(t, "warnings", warned["broken"] > 0, true)
}
