package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// TestThingsKnowWhereTheyCameFrom has things that are no beings. On Paper plugins hear where each of them has come into the world, also after it has moved and after a restart.
func TestThingsKnowWhereTheyCameFrom(t *testing.T) {
	b := newMeadow(t, nil)
	at := geom.Vec3{X: 0.5, Y: 70, Z: 0.5}
	it := b.DropItem(b.level, at, geom.Vec3{X: 0.2}, b.stack("stone", 1), 0)
	b.pass(5)
	if from, ok := OriginOf(it); !ok || from != at || it.Body.Pos == at {
		t.Errorf("the item comes from %v, %v and is at %v", from, ok, it.Body.Pos)
	}
	saved := b.Save(it)
	if from, _ := vector(saved, savedOrigin); from != at {
		t.Errorf("its saved form says %v", from)
	}
	b.exit(it, entity.Discarded)
	again, err := b.Load(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Enter(again, b.level); err != nil {
		t.Fatal(err)
	}
	if from, _ := vector(b.Save(again), savedOrigin); from != at {
		t.Errorf("after a restart it says %v", from)
	}

	// What an older version has saved does not say it, and nobody makes it up.
	b.exit(again, entity.Discarded)
	saved.Delete(savedOrigin)
	old, err := b.Load(saved)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Enter(old, b.level); err != nil {
		t.Fatal(err)
	}
	if from, ok := OriginOf(old); ok || b.Save(old).Has(savedOrigin) {
		t.Errorf("an old item says %v", from)
	}

	// A command says where something comes into the world now.
	saved.Delete("UUID")
	e, err := b.Load(saved.Put("Pos", doubles(at)))
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := b.Introduce(e, b.level, Summoned); !ok || err != nil {
		t.Fatal(ok, err)
	}
	if from, ok := OriginOf(e); !ok || from != at {
		t.Errorf("what was summoned comes from %v, %v", from, ok)
	}
}
