package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func withEffects(t testing.TB) (*entity.Entity, registry.ID) {
	t.Helper()
	d := testData()
	items, err := item.NewCatalog(d)
	if err != nil {
		t.Fatal(err)
	}
	beings, err := entities.New(entities.Env{Data: d, Items: items})
	if err != nil {
		t.Fatal(err)
	}
	p := beings.NewPlayer(entity.UUID{1}, "Alice", inventory.New(items, inventory.PlayerSize), entities.Survival)
	beings.LoadPlayer(p, nbt.NewCompound().Put("active_effects", nbt.NewList(nbt.CompoundKind,
		nbt.NewCompound().Put("id", "minecraft:poison").Put("duration", int32(15)),
		nbt.NewCompound().Put("id", "minecraft:glowing").Put("duration", int32(15)),
		nbt.NewCompound().Put("id", "minecraft:levitation").Put("duration", int32(15)),
		nbt.NewCompound().Put("id", "minecraft:slow_falling").Put("duration", int32(15)),
		nbt.NewCompound().Put("id", "minecraft:speed").Put("amplifier", int32(3)).Put("duration", int32(-1)).Put("ambient", int8(1)).Put("show_particles", int8(0)),
	)))
	if len(p.Effects()) != 5 {
		t.Fatal("player did not load all five effects")
	}
	return p.Entity, d.ID("minecraft:mob_effect", "minecraft:speed")
}

func TestReadingAnEffectDoesNotAllocate(t *testing.T) {
	p, id := withEffects(t)
	var f facts
	if level, ticks, ambient, visible, ok := f.Effect(p, id); !ok || level != 3 || ticks != entities.Endless || !ambient || visible {
		t.Fatalf("speed = %d %d %t %t %t", level, ticks, ambient, visible, ok)
	}
	for _, e := range []*entity.Entity{p, {}, nil} {
		if level, ticks, ambient, visible, ok := f.Effect(e, registry.None); ok || level != 0 || ticks != 0 || ambient || visible {
			t.Error("absent effect has a value")
		}
	}
	if n := testing.AllocsPerRun(100, func() {
		f.Effect(p, id)
		f.Effect(p, registry.None)
	}); n != 0 {
		t.Errorf("%v allocations for a hit and a miss", n)
	}
}

func BenchmarkEffectOfBeing(b *testing.B) {
	p, id := withEffects(b)
	var f facts
	b.ReportAllocs()
	for b.Loop() {
		f.Effect(p, id)
		f.Effect(p, registry.None)
	}
}
