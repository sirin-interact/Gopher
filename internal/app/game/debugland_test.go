package game

import (
	"context"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// TestDebugWorlds makes one and comes back to it.
func TestDebugWorlds(t *testing.T) {
	for _, protocol := range []int32{protocol26_1 - 1, protocol26_1, protocol26_4} {
		data := testData()
		data.Version.Protocol = protocol
		data.GameRules[data.ID(ruleRegistry, "minecraft:advance_weather")].Default = 1
		d := newDisk(data)
		if _, err := d.levels.Open(t.Context()); err != nil {
			t.Fatal(err)
		}
		generator := nbt.NewCompound().Put("generator", nbt.NewCompound().Put("type", debugLand))
		d.put(genSettings, nbt.NewCompound().Put("dimensions", nbt.NewCompound().Put(string(overworld), generator)))
		if err := d.levels.Close(); err != nil {
			t.Fatal(err)
		}
		terrain := func(o *Options) {
			o.Mode = uint8(entities.Survival)
			o.Terrain = fake.GeneratorFunc(func(_ context.Context, d *world.Dimension, p geom.ChunkPos) (*world.Column, []*nbt.Compound, error) {
				return d.NewColumn(p), nil, nil
			})
		}
		off := map[key.Key]bool{"minecraft:advance_weather": protocol >= protocol26_1, "minecraft:advance_time": protocol >= protocol26_4,
			"minecraft:spawn_wandering_traders": protocol >= protocol26_4, "minecraft:tnt_explodes": protocol >= protocol26_4, "minecraft:mob_drops": false}
		look := func(r *rig, mode entities.Mode, off map[key.Key]bool) {
			t.Helper()
			alice := r.join("Alice")
			if m := last[*out.Login](alice); !m.Spawn.Debug || m.Spawn.Flat || m.Spawn.Mode != int8(mode) {
				t.Errorf("%d: the client hears %+v", protocol, m.Spawn)
			}
			if at := last[*out.SpawnPoint](alice).Pos; at != (geom.BlockPos{Y: debugSpawn}) {
				t.Errorf("%d: the spawn is %v", protocol, at)
			}
			r.do(func() {
				if frozen := r.opt.Engine.Pace().Frozen; frozen != (protocol >= protocol26_4) {
					t.Errorf("%d: time is frozen: %v", protocol, frozen)
				}
				l := r.main().level
				for name, is := range off {
					if r.data.ID(ruleRegistry, name) >= 0 && (is == (rules{r.Game}).on(l, name)) {
						t.Errorf("%d: %s is on: %v", protocol, name, !is)
					}
				}
				at := geom.BlockPos{X: 8, Y: 5, Z: 8}
				r.blocks.Set(l, at, stateOf(r.data, "minecraft:stone"), true)
				if s, _ := l.Blocks.Get(at); (s != 0) != (protocol >= protocol26_4) {
					t.Errorf("%d: the block is %d", protocol, s)
				}
			})
		}
		r := start(t, d, terrain)
		look(r, entities.Spectator, off)
		r.run("gamerule advance_weather true")
		r.run("gamemode survival Alice")
		r.stop(server.ExitOK)
		off["minecraft:advance_weather"] = false
		look(start(t, d, terrain), entities.Survival, off)
	}
}
