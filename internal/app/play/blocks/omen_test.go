package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// fates gives a book and three apples for every loot table, and remembers the seeds.
type fates struct {
	spoils
	seed int64
}

func (f *fates) Roll(_ *tick.Level, dst []item.Stack, _ key.Key, b *Broken) []item.Stack {
	f.seed = b.Seed
	return append(dst, one(f.d.ID("minecraft:item", "minecraft:book")), one(f.d.ID("minecraft:item", "minecraft:apple")).WithCount(3))
}

func TestOmensDependOnTheRegion(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		fate := &fates{spoils: spoils{d}}
		s := sceneOf(t, d, "minecraft:overworld", func(e *Env) { e.Spoils = fate })
		seedAt := func(x, y, z int32) int64 {
			if st := s.l.omenAt(p3(x, y, z), 0, usualOmens); st.Count != 1 {
				t.Fatalf("%d items fall at once", st.Count)
			}
			return fate.seed
		}
		here := seedAt(0, 0, 0)
		if here == 0 || seedAt(29, 19, 29) != here {
			t.Error("two spawners in one region have different omens")
		}
		seen := map[int64]bool{here: true}
		for _, at := range []geom.BlockPos{p3(30, 0, 0), p3(-1, 0, 0), p3(0, 20, 0), p3(0, -1, 0), p3(0, 0, 30), p3(0, 0, -1)} {
			if x := seedAt(at.X, at.Y, at.Z); seen[x] {
				t.Errorf("the omens at %v are those of another region", at)
			} else {
				seen[x] = true
			}
		}
		if s.crowd.seed = 7; seen[seedAt(0, 0, 0)] {
			t.Error("the omens are the same in another world")
		}
		books := 0
		for range 400 {
			if st := s.l.omenAt(p3(0, 0, 0), 0, usualOmens); d.Items[st.Item].Key == "minecraft:book" {
				books++
			}
		}
		if books < 60 || books > 140 {
			t.Errorf("%d of 400 omens are the book next to 3 apples, want about 100", books)
		}
	})
}

func TestOmensNeedAPlayer(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, _ := trialScene(t, d)
		at := p3(0, 1, 0)
		s.put(at, "trial_spawner[trial_spawner_state=waiting_for_players]")
		config := nbt.NewCompound().Put("ticks_between_spawn", int32(5)).
			Put("spawn_potentials", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("weight", int32(1)).Put("data", caged("minecraft:zombie"))))
		s.b.SetEntityData(s.l.Level, at, nbt.NewCompound().Put("normal_config", config).Put("ominous_config", config).Put("required_player_range", int32(5)))
		p := s.player()
		p.stand(1.5, 1, 2.5, 0, 0)
		s.crowd.omen = true
		s.run(4 * trialLooks)
		if s.expect(at, "trial_spawner[trial_spawner_state=active,ominous=true]"); len(s.l.entity(at).Data.(*trial).mobs) == 0 {
			t.Fatal("the ominous trial has no mobs")
		}
		p.stand(30.5, 1, 0.5, 0, 0)
		hung := s.crowd.hung
		if s.run(2 * omenEvery); s.crowd.hung != hung {
			t.Error("something falls on the mobs while no player is near")
		}
		p.stand(1.5, 1, 2.5, 0, 0)
		if s.run(omenEvery); s.crowd.hung == hung {
			t.Error("nothing falls when the player is back")
		}
		if now, _ := s.l.Blocks.Get(at); !s.b.table.Is(now, block.Ominous) {
			t.Error("the trial is over")
		}
	})
}
