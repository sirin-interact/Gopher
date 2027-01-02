package entities

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestRewrite(t *testing.T) {
	b := newLab(t, nil)
	e := b.DropItem(b.level, geom.Vec3{X: 1.5, Y: 90, Z: 1.5}, geom.Vec3{}, b.stack("stone", 3), 10)
	id := e.UUID
	c := b.Save(e).Put("PickupDelay", int16(99)).Put("Tags", nbt.NewList(nbt.String, "a")).PutBool("Glowing", true)
	saved, _ := c.Compound("Item")
	c.Put("Item", saved.Clone().Put("count", int32(7)))
	if err := b.Rewrite(e, c); err != nil {
		t.Fatal(err)
	}
	it := e.Logic.(*Item)
	equal(t, "count", it.Stack.Count, 7)
	equal(t, "delay", it.Delay, 99)
	equal(t, "tags", len(e.Tags), 1)
	equal(t, "identity", e.UUID, id)
	equal(t, "glow", e.Flag(b.known.flags, flagGlowing), true)
	equal(t, "entity in the level", b.level.Ents.ByUUID(id), e)
	b.pass(1)
	if e.Body.Pos.Y >= 90 {
		t.Error("the item does not fall any more")
	}
	if err := b.Rewrite(e, nbt.NewCompound().Put("id", "minecraft:cow").Put("Pos", doubles(geom.Vec3{}))); err == nil {
		t.Error("an item turned into a cow")
	}
	if err := b.Rewrite(e, nbt.NewCompound()); err == nil {
		t.Error("an entity without a type")
	}
}

func TestFireAndFall(t *testing.T) {
	b := newLab(t, nil)
	p, _ := b.join("A", 1.5, 90, 1.5)
	thing := b.DropItem(b.level, geom.Vec3{X: 1.5, Y: 90, Z: 1.5}, geom.Vec3{}, b.stack("stone", 3), 10)
	orb := b.newOrb(geom.Vec3{X: 1.5, Y: 90, Z: 1.5}, 3)
	for _, e := range []struct {
		name string
		ok   bool
	}{{"player", true}, {"item", true}, {"orb", true}, {"nothing", false}} {
		who := p.Entity
		switch e.name {
		case "item":
			who = thing
		case "orb":
			who = orb
		case "nothing":
			who = b.Types.New(b.NewID(), b.newUUID(), 0)
		}
		equal(t, e.name+" can burn", SetFire(who, 40), e.ok)
		equal(t, e.name+" can fall", SetFallen(who, 2.5), e.ok)
		if e.ok {
			equal(t, e.name+" burns", Fire(who), 40)
			equal(t, e.name+" fell", Fallen(who), 2.5)
		}
	}
}

func TestModifiersCanBeRead(t *testing.T) {
	b := newLab(t, nil)
	p, _ := b.join("A", 1.5, 90, 1.5)
	m := out.Modifier{Key: "a:b", Amount: 2}
	p.Modify(b.known.armor, m, false)
	if list := p.Modifiers(b.known.armor); len(list) != 1 || list[0] != m {
		t.Errorf("modifiers %+v", list)
	}
	equal(t, "without modifiers", len(p.Modifiers(b.known.oxygen)), 0)
	p.SetPause(-3)
	equal(t, "pause", p.Pause(), 0)
	p.Kept().Put("mod:key", int32(1))
	if v, _ := b.SavePlayer(p).Int32("mod:key"); v != 1 {
		t.Error("a key of somebody else is not saved")
	}
}

// TestDescribeLockedAges asks a grown cow whether its age stands still, which it can in the versions with golden dandelions.
func TestDescribeLockedAges(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		e, _ := b.put("cow", 0.5, 64, 0.5)
		v, told := b.Describe(e).Get("AgeLocked")
		if want := b.data.ID(itemTypes, "minecraft:golden_dandelion") != registry.None; told != want || want && !nbt.Equal(v, int8(0)) {
			t.Errorf("AgeLocked is %v", v)
		}
	})
}

// TestDescribe asks for what datapacks ask for, although no file needs it.
func TestDescribe(t *testing.T) {
	b := newLab(t, nil)
	cow := b.cow(1.5, 64, 1.5)
	zombie, _ := b.put("zombie", 4.5, 64, 1.5)
	thing := b.drop("stone", 3, 1.5, 90, 1.5)
	has := func(e *entity.Entity, want string) {
		t.Helper()
		x, err := nbt.Parse(want)
		if err != nil {
			t.Fatal(err)
		}
		c := b.Describe(e)
		for name, v := range x.(*nbt.Compound).All() {
			if got, _ := c.Get(name); !nbt.Equal(got, v) {
				t.Errorf("%s: %s is %v, want %v", b.Types.Info(e.Type).Key, name, got, v)
			}
		}
	}
	has(cow, `{Air:300s,Fire:0s,HurtTime:0s,DeathTime:0s,Age:0,InLove:0,AbsorptionAmount:0f,PersistenceRequired:0b,Invulnerable:0b,PortalCooldown:0,Brain:{memories:{}}}`)
	has(zombie, `{Air:300s,CanBreakDoors:0b,IsBaby:0b,CanPickUpLoot:0b,LeftHanded:0b}`)
	has(thing, `{Air:300s,Invulnerable:0b,Fire:0s}`)
	b.Hurt(cow, b.Damage("minecraft:magic"), 1)
	has(cow, `{HurtTime:10s}`)
	b.pass(1)
	has(cow, `{HurtTime:9s}`)
	b.pass(12)
	has(cow, `{HurtTime:0s}`)
	if b.Save(cow).Has("InLove") {
		t.Error("the file has more than it needs")
	}
}

// What a file or a command says wrongly about a being, as the official server reads it.
func TestOddData(t *testing.T) {
	b := newLab(t, nil)
	e := b.cow(1.5, 90, 1.5)
	c := b.Save(e).Put("Air", int32(70000)).Put("Fire", int64(1<<32+100)).Put("CustomName", nbt.NewCompound().Put("color", "red")).Put("Tags", nbt.NewList(nbt.String, "cow", "more", "more"))
	if err := b.Rewrite(e, c); err != nil {
		t.Fatal(err)
	}
	saved := b.Save(e)
	air, _ := saved.Int32("Air")
	fire, _ := saved.Int32("Fire")
	equal(t, "air", air, 4464)
	equal(t, "fire", fire, 100)
	equal(t, "tags", strings.Join(e.Tags, " "), "cow more")
	equal(t, "a name that is no text", saved.Has("CustomName"), false)
	for name, want := range map[string]string{`{text:"Bob"}`: `"Bob"`, `{text:"Bob",color:"red"}`: `{text:"Bob",color:"red"}`, `{selector:"@s"}`: `{selector:"@s"}`, `["",{selector:"@s"}]`: `{text:"",extra:[{selector:"@s"}]}`} {
		v, _ := nbt.Parse(name)
		if err := b.Rewrite(e, b.Save(e).Put("CustomName", v).PutBool("Silent", false)); err != nil {
			t.Fatal(err)
		}
		saved = b.Save(e)
		got, _ := saved.Get("CustomName")
		equal(t, name, nbt.Format(got), want)
		equal(t, "a switch that is off", saved.Has("Silent"), false)
	}
	if err := b.Rewrite(e, b.Save(e).Put("TicksFrozen", int32(0)).PutBool("HasVisualFire", false)); err != nil {
		t.Fatal(err)
	}
	saved = b.Save(e)
	equal(t, "neither cold nor on fire", saved.Has("TicksFrozen") || saved.Has("HasVisualFire"), false)
}
