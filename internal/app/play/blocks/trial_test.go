package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// prizes gives two books for every loot table.
type prizes struct {
	spoils
	asked []key.Key
}

func (p *prizes) Roll(_ *tick.Level, dst []item.Stack, table key.Key, _ *Broken) []item.Stack {
	p.asked = append(p.asked, table)
	book := one(p.d.ID("minecraft:item", "minecraft:book"))
	return append(dst, book, book)
}

func trialScene(t *testing.T, d *registry.Data) (*scene, *prizes) {
	loot := &prizes{spoils: spoils{d}}
	s := sceneOf(t, d, "minecraft:overworld", func(e *Env) { e.Spoils = loot }).floor()
	s.rules["minecraft:spawner_blocks_work"] = 1
	return s, loot
}

func TestVaults(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, loot := trialScene(t, d)
		at := p3(0, 1, 2)
		s.put(at, "vault[facing=north]")
		p := s.player()
		p.stand(0.5, 1, 20, 0, 0)
		s.run(2 * vaultLooks)
		s.expect(at, "vault[vault_state=inactive]")
		p.stand(0.5, 1, 0.5, 0, 0)
		s.run(vaultLooks + 1)
		s.expect(at, "vault[vault_state=active]")
		if loot.asked[0] != vaultReward {
			t.Errorf("the vault shows something of %s", loot.asked[0])
		}
		p.hold("apple", 1)
		p.click(at, geom.North)
		s.expect(at, "vault[vault_state=active]")
		p.hold("trial_key", 2)
		p.click(at, geom.North)
		s.expect(at, "vault[vault_state=unlocking]")
		s.run(vaultUnlocks + 1)
		s.expect(at, "vault[vault_state=ejecting]")
		s.b.SetEntityData(s.l.Level, at, s.b.EntityData(s.l.Level, at)) // as after a restart
		s.run(3*vaultLooks + 3)
		if s.crowd.dropped["book"] != 2 || p.holds() != "1 trial_key" {
			t.Errorf("the vault gives %v, %s is left", s.crowd.dropped, p.holds())
		}
		s.run(5 * vaultLooks)
		s.expect(at, "vault[vault_state=inactive]")
	})
}

func TestTrialSpawners(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, loot := trialScene(t, d)
		at := p3(0, 1, 8)
		s.put(at, "trial_spawner")
		s.run(100)
		s.expect(at, "trial_spawner[trial_spawner_state=inactive]")
		config := any("minecraft:trial_chamber/melee/zombie/normal")
		if d.Version.Name == "test" {
			config = nbt.NewCompound().Put("simultaneous_mobs", 3.0).Put("spawn_potentials", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("weight", int32(1)).Put("data", caged("minecraft:zombie"))))
		}
		s.b.SetEntityData(s.l.Level, at, nbt.NewCompound().Put("normal_config", config).Put("target_cooldown_length", int32(400)))
		s.run(2 * trialLooks)
		s.expect(at, "trial_spawner[trial_spawner_state=waiting_for_players]")
		p := s.player()
		s.run(2 * trialLooks)
		s.expect(at, "trial_spawner[trial_spawner_state=active]")
		mobs := func() (list []*entity.Entity) {
			for e := range s.crowd.store.All() {
				if d.Entities[e.Type].Key == "minecraft:cow" {
					list = append(list, e)
				}
			}
			return list
		}
		s.run(400)
		if n := len(mobs()); n != 3 || s.crowd.hatched[0] != "minecraft:zombie" {
			t.Fatalf("%d mobs at once: %v", n, s.crowd.hatched)
		}
		s.b.SetEntityData(s.l.Level, at, s.b.EntityData(s.l.Level, at))
		for range 2 {
			for _, e := range mobs() {
				s.crowd.Remove(nil, e)
			}
			for range 300 {
				before := s.crowd.dropped["book"]
				if s.run(1); s.crowd.dropped["book"] != before { // as after a restart, which must not begin the rewards again
					s.b.SetEntityData(s.l.Level, at, s.b.EntityData(s.l.Level, at))
				}
			}
		}
		if n := len(s.crowd.hatched); n != 6 {
			t.Errorf("%d mobs altogether", n)
		}
		if s.crowd.dropped["book"] != 2 {
			t.Errorf("the spawner gives %v of %v", s.crowd.dropped, loot.asked)
		}
		s.expect(at, "trial_spawner[trial_spawner_state=cooldown]")
		p.stand(0.5, 1, -30, 0, 0)
		s.run(400)
		s.expect(at, "trial_spawner[trial_spawner_state=waiting_for_players]")

		// Somebody with a bad omen makes it harder, even while it rests or fights.
		p.stand(0.5, 1, 0.5, 0, 0)
		s.run(100)
		s.expect(at, "trial_spawner[trial_spawner_state=active]")
		s.crowd.omen = true
		s.run(trialLooks)
		if now, _ := s.l.Blocks.Get(at); !s.b.table.Is(now, block.Ominous) || len(mobs()) != 0 {
			t.Errorf("the trial is not ominous, or has %d old mobs", len(mobs()))
		}
		n := len(s.crowd.hatched)
		s.run(200)
		if s.expect(at, "trial_spawner[trial_spawner_state=active,ominous=true]"); len(s.crowd.hatched) == n {
			t.Error("the ominous trial has no mobs")
		}
		for range mostOmens {
			e := s.crowd.add("ominous_item_spawner", geom.Vec3{X: 40.5, Y: 5, Z: 40.5})
			e.Extra = nbt.NewCompound().Put(savedOmen, int64(1<<40)) // decoration, which leaves room for those of trials
			s.b.Track(s.l.Level, e)
		}
		books, hung := s.crowd.dropped["book"], s.crowd.hung
		if s.run(2 * omenEvery); s.crowd.hung == hung || s.crowd.dropped["book"] == books {
			t.Errorf("%d items hang above the trial, %d have fallen", s.crowd.hung-hung, s.crowd.dropped["book"]-books)
		}
	})
}
