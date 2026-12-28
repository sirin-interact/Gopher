package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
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
