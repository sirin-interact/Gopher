package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

type judge struct {
	Quiet
	b     *lab
	p     *Player
	force float32
}

func (j *judge) Hurting(*entity.Entity, *Hit) bool {
	j.force = j.b.Force(j.p)
	return true
}

func TestListenersKnowTheStrengthOfAHit(t *testing.T) {
	j := &judge{}
	b := newMeadow(t, func(e *Env) { e.Listener = j })
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	j.b, j.p = b, p
	e, _ := b.put("cow", 0.5, 64, 0.5)
	p.swung = 2
	b.Attack(p, e)
	equal(t, "strength while it lands", j.force, float32(0.5))
	equal(t, "strength of the next hit", b.Force(p), float32(0.1))
}

func TestLooksOnFire(t *testing.T) {
	b := newMeadow(t, nil)
	cow, m := b.put("cow", 0.5, 64, 0.5)
	m.Still = true
	b.SetAlight(cow, true)
	cow.Extra = nbt.NewCompound().PutBool("HasVisualFire", true)
	b.pass(3)
	equal(t, "looks on fire", cow.Flag(b.known.flags, flagBurning), true)
	equal(t, "health", m.Health, float32(10))
	again, err := b.Load(b.Save(cow))
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "looks on fire after a restart", again.Flag(b.known.flags, flagBurning), true)
	b.SetAlight(cow, false)
	b.pass(1)
	equal(t, "looks on fire at the end", cow.Flag(b.known.flags, flagBurning), false)
}

func TestNothingAppearsBecauseOfTheUnnoticed(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	q, _ := b.join("Bela", 5.5, 64, 0.5)
	q.Unnoticed = true
	var z zone
	var by whereabouts
	by.follow([]*Player{p, q})
	z.gather([]*Player{p, q}, &by)
	equal(t, "players that count", len(z.feet), 1)
}

func TestStewOfAMooshroom(t *testing.T) {
	b := newPackLab(t, versions[len(versions)-1], &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:mooshroom").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5})).Put("Type", "brown").
		Put("stew_effects", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "minecraft:blindness").Put("duration", int32(100)))))
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Enter(e, b.level); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"minecraft:suspicious_stew", "minecraft:mushroom_stew"} {
		b.hold(p, "bowl", 1)
		b.Interact(p, e, Touch{})
		got := p.Inventory.Get(p.Held)
		equal(t, "a bowl becomes", string(b.data.Items[got.Item].Key), want)
		equal(t, "it is changed", got.Patch != nil, want == "minecraft:suspicious_stew")
	}
}
