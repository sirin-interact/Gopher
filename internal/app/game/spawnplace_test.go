package game

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// TestThingsFromTheEndComeToTheSpawnOfTheWorld: on top of everything there but leaves, and never beside it.
func TestThingsFromTheEndComeToTheSpawnOfTheWorld(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		r.join("Alice")
		r.must("gamerule respawn_radius 10")
		r.must("setworldspawn 20 4 20 90 10")
		r.must("fill 17 9 17 23 9 23 minecraft:stone")
		r.must("fill 17 12 17 23 12 23 minecraft:oak_leaves[persistent=true]")
		end := r.landNamed(theEnd)
		r.must("execute in minecraft:the_end run forceload add 0 0")
		r.until("land in the End", func() (there bool) {
			r.do(func() { there = end.level.Blocks.Column(geom.ChunkPos{}) != nil })
			return there
		})
		for _, kind := range []key.Key{"minecraft:cow", "minecraft:minecart", "minecraft:armor_stand"} {
			for range 3 {
				r.must("execute in minecraft:the_end run summon " + string(kind) + " 4.3 90 4.3 {NoGravity:1b}")
				r.until("something in the End", func() bool { return len(r.those(theEnd, kind)) > 0 })
				e := r.those(theEnd, kind)[0]
				r.do(func() {
					r.portals.by = map[entity.ID]*passage{e.ID: {}}
					r.throughEnd(e, r.otherSide(end.level, false), func() { t.Error("it stays") })
				})
				r.until("something from the End", func() bool { return len(r.those(overworld, kind)) > 0 })
				for _, e := range r.those(overworld, kind) {
					r.do(func() {
						if at := e.Body.Pos; at != (geom.Vec3{X: 20.5, Y: 10, Z: 20.5}) || e.Body.Rot != (geom.Rot{Yaw: 90, Pitch: 10}) {
							t.Errorf("%s comes to %v, looking at %v", kind, at, e.Body.Rot)
						}
						r.entities.Vanish(e)
					})
				}
			}
		}
		r.must("execute in minecraft:the_end run forceload add 16 16")
		r.until("more land in the End", func() (there bool) {
			r.do(func() { there = end.level.Blocks.Column(geom.ChunkPos{X: 1, Z: 1}) != nil })
			return there
		})
		r.must("execute in minecraft:the_end run setblock 20 150 20 minecraft:stone")
		r.must("execute in minecraft:the_end run setworldspawn 20 40 20")
		r.must("execute in minecraft:the_end run summon cow 4.3 90 4.3 {NoGravity:1b,NoAI:1b}")
		cow := r.those(theEnd, "minecraft:cow")[0]
		r.do(func() {
			r.portals.by = map[entity.ID]*passage{cow.ID: {}}
			r.throughEnd(cow, r.otherSide(end.level, false), func() { t.Error("it stays") })
		})
		at := geom.Vec3{}
		r.until("the cow at the spawn in the End", func() bool {
			r.do(func() { at = cow.Body.Pos })
			return at.X > 5
		})
		if at != (geom.Vec3{X: 20.5, Y: 151, Z: 20.5}) {
			t.Errorf("with the spawn in the End a cow comes to %v", at)
		}
	})
}

func TestTheWorldCanBeginInEveryDimension(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		r.join("Alice")
		r.must("gamerule respawn_radius 0")
		r.must("setworldspawn 3 4 5")
		own := map[key.Key]geom.BlockPos{overworld: {X: 3, Y: 4, Z: 5}, theNether: {X: 1, Y: 50, Z: 1}}
		r.do(func() { // as a plugin does
			spawns{r.Game}.SetWorldSpawn(r.landNamed(theNether).level, own[theNether], geom.Rot{})
		})
		for _, x := range []struct {
			in, at string
			want   geom.Vec3
		}{
			{"minecraft:the_nether", "20 40 20", geom.Vec3{X: 20.5, Y: 40, Z: 20.5}}, {"minecraft:the_end", "24 40 20", geom.Vec3{X: 24.5, Y: 40, Z: 20.5}},
			{"minecraft:overworld", "20 4 20", geom.Vec3{X: 20.5, Y: 4, Z: 20.5}},
		} {
			r.must("execute in " + x.in + " run forceload add 16 16 31 31")
			r.until("land in "+x.in, func() (there bool) {
				r.do(func() { there = r.landNamed(key.Key(x.in)).level.Blocks.Column(geom.ChunkPos{X: 1, Z: 1}) != nil })
				return there
			})
			if x.in != "minecraft:overworld" {
				r.must("execute in " + x.in + " run fill 16 39 16 31 39 31 minecraft:stone")
				r.must("execute in " + x.in + " run fill 16 40 16 31 45 31 minecraft:air")
			}
			r.must("execute in " + x.in + " run setworldspawn " + x.at + " 90 10")
			own[key.Key(x.in)] = geom.BlockPos{X: int32(x.want.X), Y: int32(x.want.Y), Z: int32(x.want.Z)}
			r.do(func() {
				for in, at := range own {
					if got, _ := (realm{r.Game}).Spawn(r.landNamed(in).level); got != at {
						t.Errorf("with the spawn in %s plugins see that of %s at %v, not at %v", x.in, in, got, at)
					}
				}
				if got := (realm{r.Game}).Haven(); got != r.landNamed(key.Key(x.in)).level {
					t.Errorf("with the spawn in %s plugins see that the dead come back in %s", x.in, got.Dim.Key)
				}
				to := r.start()
				if to.Level != r.landNamed(key.Key(x.in)).level || to.Pos != x.want || to.Rot != (geom.Rot{Yaw: 90, Pitch: 10}) {
					t.Errorf("with the spawn in %s one comes back at %+v", x.in, to)
				}
				if m := r.spawnMessage(r.main()); m.World != key.Key(x.in) {
					t.Errorf("compasses point into %s, not into %s", m.World, x.in)
				}
				if got := r.otherSide(r.landNamed(theEnd).level, false); got.level != to.Level {
					t.Errorf("the End leads to %s, not to %s", got.dim.Key, x.in)
				}
			})
		}
	})
}

// TestPluginsChooseTheSpawnOfTheOverworld while the level begins in the Nether.
func TestPluginsChooseTheSpawnOfTheOverworld(t *testing.T) {
	d := newDisk(testData())
	r := start(t, d, nil)
	here, there := geom.BlockPos{X: 3, Y: 40, Z: -5}, geom.BlockPos{X: 9, Y: 41, Z: 7}
	check := func(r *rig, when string) {
		t.Helper()
		if at, _ := (realm{r.Game}).Spawn(r.main().level); at != here {
			t.Errorf("%s the spawn of the overworld is at %v", when, at)
		}
		if at, _ := (realm{r.Game}).Spawn(r.lands[1].level); at != there || r.start().Level != r.lands[1].level {
			t.Errorf("%s the spawn of the Nether is at %v, players begin at %+v", when, at, r.start())
		}
	}
	r.must("execute in minecraft:the_nether run setworldspawn 9 41 7")
	r.do(func() {
		spawns{r.Game}.SetWorldSpawn(r.main().level, here, geom.Rot{})
		check(r, "at once")
	})
	r.stop(server.ExitOK)
	r = start(t, d, nil)
	r.do(func() {
		check(r, "after a restart")
		r.main().begins = nil // as in a world of another server
		if at, _ := (realm{r.Game}).Spawn(r.main().level); at == there {
			t.Error("the overworld has the spawn of the Nether")
		}
	})
}

// TestPlayersBeginInTheOverworldWithoutTheNether: whoever closes the dimension with the spawn finds the old one.
func TestPlayersBeginInTheOverworldWithoutTheNether(t *testing.T) {
	d := newDisk(testData())
	check := func(r *rig, when string, in key.Key, want geom.BlockPos) {
		t.Helper()
		r.do(func() {
			l := r.spawnLand()
			if at, _ := r.spawnIn(l); l.dim.Key != in || at != want || r.start().Level != l.level {
				t.Errorf("%s players begin in %s at %v, not in %s at %v", when, l.dim.Key, at, in, want)
			}
		})
	}
	old, below, now := geom.BlockPos{X: 3, Y: 4, Z: 5}, geom.BlockPos{X: 9, Y: 41, Z: 7}, geom.BlockPos{X: 6, Y: 4, Z: 2}
	r := start(t, d, nil)
	r.must("setworldspawn 3 4 5")
	r.must("execute in minecraft:the_nether run setworldspawn 9 41 7")
	check(r, "after the command", theNether, below)
	r.stop(server.ExitOK)
	r = start(t, d, func(o *Options) { o.Closed = map[key.Key]bool{theNether: true} })
	check(r, "without the Nether", overworld, old)
	r.must("setworldspawn 6 4 2")
	check(r, "after another command", overworld, now)
	r.stop(server.ExitOK)
	r = start(t, d, nil)
	check(r, "with the Nether again", overworld, now)
}

// TestAdventurersBeginExactlyAtTheSpawn: while adventure is the mode of new players, nobody is spread.
func TestAdventurersBeginExactlyAtTheSpawn(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		r.join("Alice")
		r.must("gamerule respawn_radius 10")
		r.must("fill 15 9 15 25 9 25 minecraft:stone")
		r.must("setworldspawn 20 4 20")
		starts := func() (all map[geom.Vec3]bool) {
			all = map[geom.Vec3]bool{}
			r.do(func() {
				for range 40 {
					all[r.start().Pos] = true
				}
			})
			return all
		}
		if n := len(starts()); n < 5 {
			t.Errorf("players begin at %d places", n)
		}
		r.must("defaultgamemode adventure")
		if all := starts(); len(all) != 1 || !all[geom.Vec3{X: 20.5, Y: 4, Z: 20.5}] {
			t.Errorf("with adventure they begin at %v", all)
		}
		r.must("setworldspawn 20 6 20")
		if all := starts(); len(all) != 1 || !all[geom.Vec3{X: 20.5, Y: 4, Z: 20.5}] {
			t.Errorf("above the ground they begin at %v", all)
		}
		r.must("setworldspawn 20 9 20")
		if all := starts(); len(all) != 1 || !all[geom.Vec3{X: 20.5, Y: 10, Z: 20.5}] {
			t.Errorf("in stone they begin at %v", all)
		}
	})
}
