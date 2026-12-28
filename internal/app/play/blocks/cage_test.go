package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func caged(kind string) *nbt.Compound {
	return nbt.NewCompound().Put("entity", nbt.NewCompound().Put("id", kind))
}

func TestSpawners(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		s.rules["minecraft:spawner_blocks_work"] = 1
		at := p3(0, 1, 0)
		s.put(at, "spawner")
		s.run(1000)
		if len(s.crowd.hatched) != 0 {
			t.Fatalf("an empty spawner lets out %v", s.crowd.hatched)
		}
		s.b.SetEntityData(s.l.Level, at, nbt.NewCompound().Put("SpawnData", caged("minecraft:zombie")).Put("Delay", int16(20)).Put("SpawnCount", int16(3)))
		s.run(20)
		if len(s.crowd.hatched) != 0 {
			t.Error("the spawner does not wait")
		}
		s.run(1)
		if len(s.crowd.hatched) != 3 || s.crowd.hatched[0] != "minecraft:zombie" {
			t.Errorf("the spawner lets out %v", s.crowd.hatched)
		}
		saved := s.b.EntityData(s.l.Level, at)
		if n, _ := saved.Int32("Delay"); n < 200 || n > 800 {
			t.Errorf("the next brood comes in %d ticks", n)
		}
		s.run(200)
		if len(s.crowd.hatched) != 3 {
			t.Error("the spawner does not rest")
		}
		s.rules["minecraft:spawner_blocks_work"] = 0
		s.run(2000)
		if len(s.crowd.hatched) != 3 {
			t.Error("the rule does not stop the spawner")
		}
		s.rules["minecraft:spawner_blocks_work"] = 1
		s.run(1000)
		if len(s.crowd.hatched) != 6 {
			t.Errorf("%d zombies, want no more than 6", len(s.crowd.hatched))
		}

		// A plugin that wants none does not have to say so in every tick.
		s.crowd.hatched, s.crowd.refuses = nil, true
		s.b.SetEntityData(s.l.Level, at, nbt.NewCompound().Put("SpawnData", caged("minecraft:zombie")).Put("Delay", int16(0)))
		s.run(100)
		if s.crowd.refuses = false; s.crowd.refused != 4 {
			t.Errorf("the spawner tries %d times", s.crowd.refused)
		}

		// One of several, by weight.
		list := &nbt.List{}
		list.Append(nbt.NewCompound().Put("weight", int32(1)).Put("data", caged("minecraft:cow")))
		s.crowd.hatched = nil
		s.b.SetEntityData(s.l.Level, at, nbt.NewCompound().Put("SpawnPotentials", list).Put("Delay", int16(-1)))
		s.run(900)
		if len(s.crowd.hatched) == 0 || s.crowd.hatched[0] != "minecraft:cow" {
			t.Errorf("the spawner lets out %v", s.crowd.hatched)
		}
		if d.ID("minecraft:item", "minecraft:pig_spawn_egg") == registry.None {
			return
		}
		p := s.player()
		p.stand(0.5, 1, -2, 0, 20)
		p.hold("pig_spawn_egg", 2)
		p.click(at, geom.North)
		data, _ := s.b.EntityData(s.l.Level, at).Compound("SpawnData")
		being, _ := data.Compound("entity")
		if id, _ := being.String("id"); id != "minecraft:pig" || p.holds() != "1 pig_spawn_egg" {
			t.Errorf("the egg makes it a spawner of %s, %s is left", id, p.holds())
		}
	})
}
