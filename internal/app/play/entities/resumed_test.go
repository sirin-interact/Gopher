package entities

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unsafe"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// passing are the fields that a being may lose when somebody writes its data, by the end of their path. Everything else has to be saved or to stay.
var passing = []string{
	// The rest of the data says it, or what others see.
	".Tame.tamed", ".Tame.shown", "Fox.Trusted", "Fox.shown", "Pet.voice", "Pig.voice", "Goat.screams", "Rabbit.killer", "IronGolem.cracks", "DeadPiglin.older", "Piglin.goods", "Piglin.charms",
	"SulfurCube.size", "SulfurCube.young", "SulfurCube.fixed", "SulfurCube.block", "SulfurCube.trait", "Mob.wild", "Mob.shaded", "Mob.InPeace",
	// It is the same for all of a kind, or nobody saves it in such a state.
	"Steed.ever", "Steed.Tame.Sits", "Turning.soaks", "Turning.Wet", "Turning.Sinks", "Vindicator.tame", "Sniffer.found",
	// The test data do not know the game events.
	"Warden.heard", "Warden.coming",
	// Attributes, effects and gear have tests of their own.
	"Living.Attributes", "Living.Absorption", "Living.Gear", "Living.ailments", "Living.listed", "Living.charms", "Living.dressed", "Living.immune",
	// It is reckoned anew.
	"Living.scaled", "Living.fitted", "Mob.eyes", "Mob.powers", "Mob.rest", "Mob.awake", "Mob.work",
	// It has planned them as what it was.
	"Mob.deeds",
	// Of things: the item and the kind say it, and only files have the command, the spawner and the cargo of a cart.
	"Item.Stack", "Item.life", ".calm", "Item.speed", "itemMotion.speed", "Item.next.speed", "Projectile.Item", "Projectile.Weapon", "Projectile.loyalty", "Projectile.Drag", "Hull.Item", "Hull.cargo",
	"Cart.Seat", "Cart.burner", "Cart.lamp", "Cart.sucks", "Cart.drag", "Cart.order", "Cart.cage", "Cart.tuning", "Boat.Chest", "Boat.Raft", "Hanging.frame", "Knot.At",
	"Cloud.list", "Cloud.tint",
}

// eachField calls visit with everything in a value that is no struct.
func eachField(v reflect.Value, path string, visit func(path string, v reflect.Value)) {
	if slices.ContainsFunc(passing, func(end string) bool { return strings.HasSuffix(path, end) }) {
		return
	}
	switch kind := v.Kind(); {
	case kind == reflect.Struct:
		for i := range v.NumField() {
			about, f := v.Type().Field(i), v.Field(i)
			f = reflect.NewAt(f.Type(), unsafe.Pointer(f.UnsafeAddr())).Elem() // the one that is not exported cannot be changed
			if about.Anonymous && f.Kind() == reflect.Pointer && !f.IsNil() {
				f = f.Elem()
			}
			eachField(f, path+"."+about.Name, visit)
		}
	case kind == reflect.Array && v.Type().Elem().Kind() != reflect.Uint8:
		for i := range v.Len() {
			eachField(v.Index(i), fmt.Sprint(path, i), visit)
		}
	default:
		visit(path, v)
	}
}

// unsettles puts something else into a value. What is there by pointer stays as it is.
func unsettles(_ string, v reflect.Value) {
	switch v.Kind() {
	case reflect.Bool:
		v.SetBool(!v.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if n := v.Int(); n > 1 {
			v.SetInt(n - 1)
		} else {
			v.SetInt(n + 1)
		}
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		if n := v.Uint(); n > 1 {
			v.SetUint(n - 1)
		} else {
			v.SetUint(n + 1)
		}
	case reflect.Float32, reflect.Float64:
		if n := v.Float(); n > 1 {
			v.SetFloat(n - 1)
		} else {
			v.SetFloat(n + 1)
		}
	case reflect.String:
		if v.Len() == 0 {
			v.SetString("minecraft:something")
		}
	case reflect.Array:
		for i := range v.Len() {
			unsettles("", v.Index(i))
		}
	case reflect.Pointer:
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}
	case reflect.Slice:
		if v.Type().Elem().Kind() != reflect.Pointer {
			v.Set(reflect.MakeSlice(v.Type(), 1, 1))
			eachField(v.Index(0), "", unsettles)
		}
	case reflect.Map:
		name, about := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		eachField(name, "", unsettles)
		eachField(about, "", unsettles)
		v.Set(reflect.MakeMap(v.Type()))
		v.SetMapIndex(name, about)
	case reflect.Func:
		v.Set(reflect.MakeFunc(v.Type(), func([]reflect.Value) []reflect.Value { return nil }))
	}
}

func fieldsOf(x any) map[string]any {
	all := map[string]any{}
	v := reflect.ValueOf(x).Elem()
	eachField(v, v.Type().Name(), func(path string, v reflect.Value) {
		if all[path] = v.Interface(); v.Kind() == reflect.Func {
			all[path] = !v.IsNil()
		}
	})
	return all
}

// unsettled gives somebody, or a part of him, a state in which everything but some fields differs from that of a new one, and writes his data.
func (b *lab) unsettled(e *entity.Entity, of func() any, but ...string) {
	b.t.Helper()
	v, was := reflect.ValueOf(of()).Elem(), e.Logic
	eachField(v, v.Type().Name(), func(path string, v reflect.Value) {
		if !slices.ContainsFunc(but, func(name string) bool { return strings.Contains(path+".", "."+name+".") }) {
			unsettles(path, v)
		}
	})
	before := fieldsOf(of())
	if err := b.Rewrite(e, b.Save(e)); err != nil {
		b.t.Fatal(err)
	}
	after := fieldsOf(of())
	for _, path := range slices.Sorted(maps.Keys(before)) {
		if !reflect.DeepEqual(after[path], before[path]) {
			b.t.Errorf("%s is %v after its data were written, not %v", path, after[path], before[path])
		}
	}
	if e.Logic != was {
		b.t.Error("whoever is busy with it has the old one")
	}
}

// bare is the saved form without what Rewrite leaves alone.
func bare(c *nbt.Compound) *nbt.Compound {
	for _, name := range []string{"UUID", "Pos", "Motion", "Rotation", "OnGround", savedAge} {
		c.Delete(name)
	}
	return c
}

// TestNaturesGoOnWithNewData writes the data of a being of every kind, first as they are and then those of a new one. Whoever finds a field of theirs
// here adds it to save, if files have it, and to rereads.
func TestNaturesGoOnWithNewData(t *testing.T) {
	b := newMeadow(t, func(e *Env) { e.Clock = func(*tick.Level) int64 { return 1000 } })
	zombie := b.Types.ID("minecraft:zombie")
	for name, kind := range map[key.Key]string{"minecraft:drowned": "zombie", "minecraft:frostbite": "zombie", "minecraft:stray": "skeleton"} { // or nobody turns into them
		b.data.Reg[entityTypes].ByKey[name] = b.Types.ID(key.MC(kind))
	}
	e, m := b.put("zombie", 0.5, 64, 0.5)
	x := turningOf(m)
	x.Wet, x.Sinks, x.Turns = 5, 6, 7
	x = turningOf(b.rewrites(e))
	equal(t, "what turns a zombie", [3]int32{x.Wet, x.Sinks, x.Turns}, [3]int32{5, 6, 7})
	b.exit(e, entity.Discarded)

	all, _ := b.allKinds()
	for _, class := range slices.Sorted(maps.Keys(all)) {
		if all[class].nature == nil {
			continue
		}
		switch all[class].nature().(type) {
		case *Villager, *Trader, *deadVillager: // take over part by part
			continue
		}
		kind := zombie // for those that the test data lack
		for i := range b.data.Entities {
			if b.data.Entities[i].Class == class {
				kind = registry.ID(i)
			}
		}
		b.kinds[kind] = all[class]
		name := strings.TrimPrefix(string(b.data.Entities[kind].Key), "minecraft:")
		e, _ := b.put(name, 0.5, 64, 0.5)
		b.unsettled(e, func() any { return e.Logic.(*Mob).Nature })

		o, _ := b.put(name, 4.5, 64, 0.5)
		c := b.Save(o)
		read, err := b.revive(c.Clone())
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Rewrite(e, c.Clone()); err != nil {
			t.Fatal(err)
		}
		if got, want := bare(b.Save(e)), bare(b.Save(read)); !nbt.Equal(got, want) {
			t.Errorf("%s has %s with the data of a new one, which are %s", class, nbt.Sorted(got), nbt.Sorted(want))
		}
		b.exit(e, entity.Discarded)
		b.exit(o, entity.Discarded)
	}
}

func TestMobsGoOnWithNewData(t *testing.T) {
	b := newMeadow(t, nil)
	e, _ := b.put("cow", 0.5, 64, 0.5)
	b.unsettled(e, func() any { return e.Logic }, "hurtBy", "hurtAt", "hearsay") // which files name only as long as the other one is there
}

// TestThingsGoOnWithNewData is the same for what is no being. Whoever finds a field here adds it to save, if files have it, and to resumes.
func TestThingsGoOnWithNewData(t *testing.T) {
	arrows := []string{"Damage", "Crit", "Pickup", "Pierce", "Thud", "life", "shake", "stuck", "in", "held"}
	bullets, balls := []string{"turns", "wish", "side", "sided"}, []string{"Power", "Kindle", "Push"}
	but := func(lists ...[]string) []string { return slices.Concat(append(lists, []string{"rocket"})...) }
	logic := func(e *entity.Entity) any { return e.Logic }
	onEveryMeadow(t, func(t *testing.T, b *lab) {
		b.t = t
		for _, c := range []struct {
			name string
			of   func(e *entity.Entity) any
			but  []string
		}{
			{"item", logic, nil},
			{"experience_orb", logic, nil},
			{"arrow", logic, but(bullets, balls)},
			{"trident", logic, but(bullets, balls)},
			{"snowball", logic, but(arrows, bullets, balls)},
			{"fireball", logic, but(arrows, bullets, []string{"Kindle"})}, // which only plugins say
			{"shulker_bullet", logic, but(arrows, balls)},
			{"firework_rocket", logic, but(arrows, bullets, balls)},
			{"firework_rocket", func(e *entity.Entity) any { return e.Logic.(*Projectile).rocket }, nil},
			{"minecart", logic, []string{"Fuel", "Push", "halted", "bomb"}},
			{"hopper_minecart", logic, []string{"Fuel", "Push", "bomb"}},
			{"furnace_minecart", logic, []string{"halted", "bomb", "Push.Y"}},
			{"tnt_minecart", func(e *entity.Entity) any { return e.Logic.(*Cart).bomb }, nil},
			{"oak_boat", logic, nil},
			{"item_frame", logic, nil},
			{"painting", logic, []string{"Fixed", "Odds"}},
			{"leash_knot", logic, nil},
			{"cushion", logic, nil},
			{"area_effect_cloud", logic, nil},
			{"evoker_fangs", logic, nil},
			{"end_crystal", logic, nil},
			{"eye_of_ender", logic, nil},
			{"lightning_bolt", logic, nil},
		} {
			e := b.lay(t, c.name, 0.5, 64, 0.5)
			if e == nil || c.name == "hopper_minecart" && !e.Logic.(*Cart).sucks {
				continue
			}
			t.Run(c.name, func(t *testing.T) {
				b.t = t
				b.unsettled(e, func() any { return c.of(e) }, c.but...)
				o := b.lay(t, c.name, 4.5, 64, 0.5)
				fresh := b.Save(o)
				read, err := b.revive(fresh.Clone())
				if err != nil {
					t.Fatal(err)
				}
				if err := b.Rewrite(e, fresh); err != nil {
					t.Fatal(err)
				}
				got, want := bare(b.Save(e)), bare(b.Save(read))
				got.Delete("block_pos")
				want.Delete("block_pos")
				if !nbt.Equal(got, want) {
					t.Errorf("it has %s with the data of a new one, which are %s", nbt.Sorted(got), nbt.Sorted(want))
				}
				b.exit(o, entity.Discarded)
			})
			b.exit(e, entity.Discarded)
		}
	})
}
