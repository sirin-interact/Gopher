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
	s.rules["minecraft:spawner_blocks_work"], s.rules["minecraft:spawn_mobs"] = 1, 1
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
		if !p.swings() {
			t.Error("no arm moves with the key")
		}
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

func TestTrialSpawnersDressTheirMobs(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, _ := trialScene(t, d)
		at := p3(0, 1, 0)
		s.put(at, "trial_spawner[trial_spawner_state=waiting_for_players]")
		kit := caged("minecraft:zombie").Put("equipment", nbt.NewCompound().Put("loot_table", "minecraft:equipment/trial_chamber_melee"))
		s.b.SetEntityData(s.l.Level, at, nbt.NewCompound().Put("spawn_data", kit))
		s.player().stand(1.5, 1, 2.5, 0, 0)
		if s.run(4 * trialLooks); len(s.crowd.broods) == 0 || s.crowd.broods[0].Gear == nil {
			t.Errorf("a trial forgets what its zombie wears: %v", s.crowd.broods)
		}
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

// zombieTrial places a trial spawner for zombies.
func (s *scene) zombieTrial(at pos, state string, more func(*nbt.Compound)) {
	s.put(at, "trial_spawner[trial_spawner_state="+state+"]")
	config := nbt.NewCompound().Put("ticks_between_spawn", int32(5)).
		Put("spawn_potentials", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("weight", int32(1)).Put("data", caged("minecraft:zombie"))))
	saved := nbt.NewCompound().Put("normal_config", config).Put("ominous_config", config).Put("required_player_range", int32(5)).Put("spawn_data", caged("minecraft:zombie"))
	if more != nil {
		more(saved)
	}
	s.b.SetEntityData(s.l.Level, at, saved)
}

func (s *scene) trial(at pos) *trial { return s.l.entity(at).Data.(*trial) }

func TestTrialSpawnersSeePlayers(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, _ := trialScene(t, d)
		at := p3(0, 1, 0)
		s.zombieTrial(at, "waiting_for_players", nil)
		wall := func(name string) { s.fill(p3(-3, 1, 2), p3(3, 4, 2), name) }
		wall("stone")
		p := s.player()
		p.stand(0.5, 1, 4.5, 0, 0)
		s.crowd.omen = true
		waits := func(why string) {
			t.Helper()
			s.run(trialLooks)
			if s.expect(at, "trial_spawner[trial_spawner_state=waiting_for_players,ominous=false]"); t.Failed() {
				t.Fatal(why)
			}
		}
		waits("it sees through a wall")
		s.crowd.omen = false
		wall("air")
		p.stand(0.5, 1, 5.1, 0, 0)
		waits("a player 5 blocks away is too far for a range of 5")
		p.stand(0.5, 1, 4.9, 0, 0)
		s.run(trialLooks)
		s.expect(at, "trial_spawner[trial_spawner_state=active]")

		wall("stone")
		s.crowd.omen = true
		s.player().stand(1.5, 1, 4.5, 0, 0)
		s.run(trialLooks)
		if s.expect(at, "trial_spawner[trial_spawner_state=active,ominous=false]"); len(s.trial(at).guests) != 2 {
			t.Errorf("%d players take part, one of them behind a wall", len(s.trial(at).guests))
		}
		wall("air")
		s.run(trialLooks)
		s.expect(at, "trial_spawner[trial_spawner_state=active,ominous=true]")
	})
}

func TestTrialSpawnersPassOnTheirData(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, _ := trialScene(t, d)
		s.zombieTrial(p3(0, 1, 0), "waiting_for_players", nil)
		s.player().stand(1.5, 1, 2.5, 0, 0)
		if s.run(4 * trialLooks); len(s.crowd.broods) == 0 || s.crowd.broods[0].Rules != nil {
			t.Errorf("zombies of a trial have rules of their own: %v", s.crowd.broods)
		}
		s.crowd.broods = nil
		own := nbt.NewCompound().Put("block_light_limit", int32(7))
		s.zombieTrial(p3(0, 1, 0), "waiting_for_players", func(c *nbt.Compound) { c.Put("spawn_data", caged("minecraft:zombie").Put("custom_spawn_rules", own)) })
		s.run(4 * trialLooks)
		if len(s.crowd.broods) == 0 || s.crowd.broods[0].Rules == nil {
			t.Error("a trial forgets the rules of its zombie")
		}
	})
}

func TestTrialSpawnersStopByRules(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for rule, off := range map[key.Key]int32{"minecraft:spawn_mobs": 0, "minecraft:spawner_blocks_work": 0, "peaceful": 1} {
			s, _ := trialScene(t, d)
			fights, rests := p3(0, 1, 0), p3(3, 1, 0)
			s.zombieTrial(fights, "waiting_for_players", nil)
			s.zombieTrial(rests, "cooldown", func(c *nbt.Compound) { c.Put("cooldown_ends_at", int64(1<<40)) })
			s.player().stand(1.5, 1, 2.5, 0, 0)
			s.run(4 * trialLooks)
			x := s.trial(fights)
			if s.expect(fights, "trial_spawner[trial_spawner_state=active]"); x.spawned == 0 || len(x.mobs) == 0 {
				t.Fatal("the trial does not begin")
			}
			s.rules[rule], s.crowd.omen = off, true
			s.run(1)
			s.expect(fights, "trial_spawner[trial_spawner_state=waiting_for_players]")
			if len(x.guests) != 0 || x.spawned != 0 || x.next != 0 || len(x.mobs) == 0 {
				t.Errorf("%s: a trial that has to stop keeps %d players, %d and %d, or loses its %d mobs", rule, len(x.guests), x.spawned, x.next, len(x.mobs))
			}
			s.run(2 * trialLooks)
			s.expect(fights, "trial_spawner[trial_spawner_state=waiting_for_players,ominous=false]")
			s.expect(rests, "trial_spawner[trial_spawner_state=waiting_for_players,ominous=true]")
		}
	})
}

func TestTrialSpawnersTakeTheirTime(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, _ := trialScene(t, d)
		at := p3(0, 1, 0)
		until := func(what string, ok func() bool) (ticks int) {
			t.Helper()
			for ; !ok(); ticks++ {
				if s.run(1); ticks > 300 {
					t.Fatalf("%s does not come", what)
				}
			}
			return ticks
		}
		state := func(which int) func() bool {
			return func() bool { return s.b.table.Get(s.l.get(at), block.TrialState) == which }
		}
		mobs := func(n int) func() bool { return func() bool { return len(s.crowd.hatched) == n } }
		config := func(pause int32) func(*nbt.Compound) {
			return func(c *nbt.Compound) {
				for _, name := range [...]string{"normal_config", "ominous_config"} {
					c.Put(name, nbt.NewCompound().Put("ticks_between_spawn", pause).Put("total_mobs", 2.0).Put("spawn_potentials", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("weight", int32(1)).Put("data", caged("minecraft:zombie")))))
				}
			}
		}
		s.player().stand(1.5, 1, 2.5, 0, 0)
		s.zombieTrial(at, "inactive", func(c *nbt.Compound) {
			config(7)(c)
			c.Put("next_mob_spawns_at", int64(1<<40)) // of the world it was copied from
		})
		if s.run(1); !state(block.TrialWaiting)() {
			t.Error("a new spawner does not wait at once")
		}
		until("the fight", state(block.TrialActive))
		equal := func(what string, got, want int) {
			t.Helper()
			if got != want {
				t.Errorf("%s: %d ticks, want %d", what, got, want)
			}
		}
		equal("until the first mob", until("a mob", mobs(1)), 40)
		equal("until the second", until("a mob", mobs(2)), 7)
		left := s.trial(at).mobs
		s.crowd.Remove(nil, s.l.Ents.ByUUID(left[0]))
		s.crowd.dead = s.l.Ents.ByUUID(left[1]) // which falls over
		equal("until it sees that its mobs are dead", until("the end", state(block.TrialEmptied)), 1)
		equal("until it opens", until("the reward", state(block.TrialRewards)), 40)
		equal("until the first reward", until("a book", func() bool { return s.crowd.dropped["book"] > 0 }), 20)
		equal("until it rests", until("the rest", state(block.TrialCooling)), 30)

		// Somebody with an omen wakes it up again.
		s.crowd.hatched, s.crowd.omen = nil, true
		until("the omen", state(block.TrialActive))
		equal("until the first mob after the rest", until("a mob", mobs(1)), 1)
		for pause, want := range map[int32]int{7: 40, 60: 60} {
			s.crowd.hatched = nil
			s.zombieTrial(at, "waiting_for_players", config(pause))
			until("the omen", state(block.TrialActive))
			if s.expect(at, "trial_spawner[ominous=true]"); t.Failed() {
				return
			}
			equal("until the first mob of an ominous trial", until("a mob", mobs(1)), want)
		}
		if saved := s.b.EntityData(s.l.Level, at); saved.Has("cooldown_ends_at") || !saved.Has("registered_players") {
			t.Errorf("it saves %s", nbt.Format(saved))
		}
	})
}

func TestTrialSpawnersWaitAfterADeath(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for why, leave := range map[string]func(*scene, *entity.Entity){
			"died":        func(s *scene, e *entity.Entity) { s.crowd.dead = e },
			"was removed": func(s *scene, e *entity.Entity) { s.crowd.Remove(nil, e) },
			"went away":   func(_ *scene, e *entity.Entity) { e.Body.Pos.Y += 70 },
		} {
			s, _ := trialScene(t, d)
			at := p3(0, 1, 0)
			s.zombieTrial(at, "waiting_for_players", nil)
			s.player().stand(1.5, 1, 2.5, 0, 0)
			if s.run(6 * trialLooks); len(s.crowd.hatched) != 2 {
				t.Fatalf("%d mobs at once", len(s.crowd.hatched))
			}
			leave(s, s.l.Ents.ByUUID(s.trial(at).mobs[0]))
			if s.run(5); len(s.crowd.hatched) != 2 {
				t.Errorf("the next mob comes at once when one %s", why)
			}
			if s.run(1); len(s.crowd.hatched) != 3 {
				t.Errorf("the next mob does not come 5 ticks after one %s", why)
			}
		}
	})
}

func TestTrialSpawnersLookInTurn(t *testing.T) {
	for _, c := range []struct {
		at   pos
		tick int64 // the first one from 80 on, as measured
	}{
		{p3(8, -58, 8), 82}, {p3(8, -57, 8), 81}, {p3(11, -58, 8), 90}, {p3(8, -58, 11), 94}, {p3(5, -54, 13), 90},
		{p3(8, 70, 8), 90}, {p3(8, 71, 8), 89}, {p3(11, 70, 8), 98}, {p3(8, 70, 11), 82}, {p3(5, 74, 13), 98},
		{p3(8, -59, -20), 87}, {p3(-12, -59, -20), 87}, {p3(5, -58, -30), 98}, {p3(-27, -57, 3), 81},
	} {
		if (c.tick+turn(c.at))%trialLooks != 0 {
			t.Errorf("a spawner at %v does not look in tick %d", c.at, c.tick)
		}
	}
}
