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
	".Tame.tamed", ".Tame.shown", "Fox.Trusted", "Fox.shown", "Pet.voice", "Pig.voice", "Goat.screams", "Rabbit.killer", "IronGolem.cracks", "DeadPiglin.older",
	"SulfurCube.size", "SulfurCube.block", "SulfurCube.trait", "Mob.wild", "Mob.shaded", "Mob.InPeace",
	// It is the same for all of a kind, or nobody saves it in such a state.
	"Steed.ever", "Steed.Tame.Sits", "Turning.soaks", "Turning.Wet", "Turning.Sinks", "Vindicator.tame", "Sniffer.found",
	// The test data do not know the game events.
	"Warden.heard", "Warden.coming",
	// Attributes, effects and gear have tests of their own.
	"Living.Attributes", "Living.Absorption", "Living.Gear", "Living.ailments", "Living.listed", "Living.charms", "Living.dressed", "Living.immune",
	// It is reckoned anew.
	"Living.scaled", "Living.fitted", "Mob.eyes", "Mob.powers", "Mob.rest", "Mob.awake", "Mob.work",
	// It lasts only as long as something that goes on right now, and ends with that.
	"Living.keepsFall", "Living.felt", "Mob.limb", "Mob.deeds",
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
			if about.Anonymous && f.Kind() == reflect.Pointer {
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

// unsettled gives a mob, or its nature, a state in which everything differs from that of a new one, and writes its data.
func (b *lab) unsettled(e *entity.Entity, of func(*Mob) any) {
	b.t.Helper()
	v := reflect.ValueOf(of(e.Logic.(*Mob))).Elem()
	eachField(v, v.Type().Name(), unsettles)
	before := fieldsOf(of(e.Logic.(*Mob)))
	after := fieldsOf(of(b.rewrites(e)))
	for _, path := range slices.Sorted(maps.Keys(before)) {
		if !reflect.DeepEqual(after[path], before[path]) {
			b.t.Errorf("%s is %v after its data were written, not %v", path, after[path], before[path])
		}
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
		b.unsettled(e, func(m *Mob) any { return m.Nature })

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
	b.unsettled(e, func(m *Mob) any { return m })
}
