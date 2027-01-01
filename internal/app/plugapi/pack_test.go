package plugapi

import (
	"math"
	"reflect"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func loadPack(pack, bundle string) (*registry.Data, error) {
	return versionpack.Load(versionpack.Options{Pack: pack, Bundle: bundle})
}

// On Paper 1.21.11 and 26.4.1 fireballs that a plugin spawns fly the way that the place looks, and TNT hops.
func TestHowSpawnedThingsBegin(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		a := New(Options{Data: d})
		begin := func(name string, c *nbt.Compound) geom.Vec3 {
			a.sets(int32(d.ID("minecraft:entity_type", key.MC(name))), geom.Rot{Yaw: 90, Pitch: 30}, c)
			list, _ := c.List("Motion")
			if list.Len() != 3 {
				return geom.Vec3{}
			}
			return geom.Vec3{X: list.Items[0].(float64), Y: list.Items[1].(float64), Z: list.Items[2].(float64)}
		}
		for _, name := range []string{"fireball", "small_fireball", "dragon_fireball", "wither_skull", "wind_charge", "breeze_wind_charge"} {
			if v := begin(name, nbt.NewCompound()); math.Abs(v.X+0.866) > 0.001 || math.Abs(v.Y+0.5) > 0.001 || math.Abs(v.Z) > 0.001 {
				t.Errorf("a %s begins with %v", name, v)
			}
			if v := begin(name, nbt.NewCompound().Put("Motion", nbt.NewList(nbt.Double, 0.0, 1.0, 0.0))); v != (geom.Vec3{Y: 1}) {
				t.Errorf("a %s that has a speed begins with %v", name, v)
			}
		}
		if v := begin("tnt", nbt.NewCompound()); v.Y != 0.2 || math.Abs(math.Hypot(v.X, v.Z)-0.02) > 0.0001 {
			t.Errorf("TNT begins with %v", v)
		}
		for _, name := range []string{"cow", "arrow", "item_display"} {
			if v := begin(name, nbt.NewCompound()); v != (geom.Vec3{}) {
				t.Errorf("a %s begins with %v", name, v)
			}
		}
	})
}

// TestNamesInEveryVersion looks up everything that the API finds by its name in the real versions.
func TestNamesInEveryVersion(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		items, err := item.NewCatalog(d)
		if err != nil {
			t.Fatal(err)
		}
		beings, err := entities.New(entities.Env{Data: d, Items: items})
		if err != nil {
			t.Fatal(err)
		}
		a := New(Options{Data: d})
		a.Attach(Game{Entities: beings, Items: items})
		k := a.known
		for name, slot := range map[string]entity.Slot{"flags": k.flags, "name": k.name, "nameShown": k.nameShown, "silent": k.silent, "noGravity": k.noGravity,
			"frozen": k.frozen, "orb": k.orb, "mainHand": k.mainHand} {
			if slot == entity.NoSlot {
				t.Errorf("no field for %s", name)
			}
		}
		if k.maxHealth == registry.None || k.speed == registry.None || k.sleeping == 0 {
			t.Error("no health, no speed or no sleep")
		}
		for block, menu := range map[key.Key]key.Key{"minecraft:dropper": "minecraft:generic_3x3", "minecraft:red_shulker_box": "minecraft:shulker_box",
			"minecraft:smoker": "minecraft:smoker", "minecraft:brewing_stand": "minecraft:brewing_stand", "minecraft:trapped_chest": ""} {
			if d.ID("minecraft:block", block) == registry.None {
				t.Errorf("no block %s", block)
			}
			if got := a.menuFor(kindOfBlock(block)); got != d.ID(menuRegistry, menu) {
				t.Errorf("a %s has the menu %d, not %s", block, got, menu)
			}
		}
		about := func(name string) kind { return k.kinds[beings.Types.ID(key.MC(name))] }
		if x := about("wolf"); !x.living || x.hand == entity.NoSlot || x.arrows == entity.NoSlot || x.stingers == entity.NoSlot || x.mob == entity.NoSlot ||
			x.tame == entity.NoSlot || x.baby == entity.NoSlot {
			t.Errorf("wolf %+v", x)
		}
		for _, name := range []string{"zombie", "piglin", "zoglin"} {
			if about(name).baby == entity.NoSlot {
				t.Errorf("a %s has no childhood", name)
			}
		}
		for _, name := range []string{"item", "item_frame", "snowball"} {
			if x := about(name); x.living || x.item == entity.NoSlot {
				t.Errorf("%s %+v", name, x)
			}
		}
		for _, name := range d.Reg[menuRegistry].Keys {
			if menus[name].slots == 0 {
				t.Errorf("nothing is known about the menu %s", name)
			}
		}
		for id, name := range d.Reg["minecraft:damage_type"].Keys {
			cause := a.causeOf(&entities.Source{Type: registry.ID(id)})
			if cause == customDamage && name != "minecraft:generic" {
				t.Errorf("damage by %s has no cause", name)
			}
			if contact := cause == "CONTACT"; (name == "minecraft:hot_floor" || name == "minecraft:campfire") && contact != (d.Version.Protocol >= callsContact) {
				t.Errorf("damage by %s has the cause %s", name, cause)
			}
		}
		for _, name := range []key.Key{"minecraft:explosion", "minecraft:player_explosion"} {
			for direct, want := range map[key.Key]string{"minecraft:tnt": "BLOCK_EXPLOSION", "minecraft:creeper": "ENTITY_EXPLOSION"} {
				if got := a.causeOf(&entities.Source{Type: d.ID("minecraft:damage_type", name), Direct: &entity.Entity{Type: beings.Types.ID(direct)}}); got != want {
					t.Errorf("%s by %s has the cause %s", name, direct, got)
				}
			}
		}
	})
}

// TestPluginsRemoveEveryRecipe does what clearing all recipes does, one after the other.
func TestPluginsRemoveEveryRecipe(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		items, err := item.NewCatalog(d)
		if err != nil {
			t.Fatal(err)
		}
		spells, err := enchant.Load(items)
		if err != nil {
			t.Fatal(err)
		}
		book, err := recipe.Load(items, spells)
		if err != nil {
			t.Fatal(err)
		}
		beings, err := entities.New(entities.Env{Data: d, Items: items})
		if err != nil {
			t.Fatal(err)
		}
		a := New(Options{Data: d})
		a.Attach(Game{Entities: beings, Items: items, Recipes: book})
		core, labels := a.Core(), recipe.Labels(d)
		sets, views := book.Sets(), book.Views(labels)
		for name := range labels {
			if !book.Has(name) {
				t.Errorf("no recipe %s", name)
			} else if err := core.RecipeRemove(string(name)); err != nil {
				t.Errorf("%s: %v", name, err)
			}
		}
		for name, inputs := range book.Sets() {
			if len(inputs) > 0 {
				t.Errorf("%d items are left in %s", len(inputs), name)
			}
		}
		for i := range d.Items {
			s := item.Stack{Item: registry.ID(i), Count: 1}
			for at := recipe.Furnace; at <= recipe.Campfire; at++ {
				if r := book.Cook(at, s); r != nil {
					t.Errorf("%s is still there", r.Name)
				}
			}
			if made, err := core.RecipeCraft([]item.Stack{s, {}, {}, {}}); err != nil || made.Recipe != "" {
				t.Errorf("%s is still there: %v", made.Recipe, err)
			}
		}
		if n := len(book.Views(labels)) + len(book.Cuttings()); n > 0 {
			t.Errorf("%d recipes are left", n)
		}
		if book.Restore(); !reflect.DeepEqual(book.Sets(), sets) || !reflect.DeepEqual(book.Views(labels), views) {
			t.Error("not all recipes came back")
		}
	})
}
