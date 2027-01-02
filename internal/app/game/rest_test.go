package game

import (
	"slices"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

func TestEmptyServerPauses(t *testing.T) {
	r := start(t, newDisk(testData()), func(o *Options) { o.PauseAfter = 1 })
	paused := func() (on bool) { r.do(func() { on = r.rest.paused }); return on }
	tock := func() (now int64) { r.do(func() { now = r.levels.info.GameTime }); return now }
	r.until("a pause", paused)
	before, seen := tock(), r.opt.Engine.Progress()
	r.until("a few ticks", func() bool { return r.opt.Engine.Progress() > seen+500 })
	if now := tock(); now != before {
		t.Errorf("the time went on from %d to %d", before, now)
	}
	if r.log.count("Server empty for 1 seconds, pausing") != 1 {
		t.Error("the log does not tell")
	}
	r.join("Alice")
	r.until("time that goes on", func() bool { return !paused() && tock() > before+2 })
}

// TestPauseSavesNothingAfterSaveOff: the owner may be copying the worlds when the last player leaves.
func TestPauseSavesNothingAfterSaveOff(t *testing.T) {
	for _, off := range []bool{false, true} {
		r := start(t, newDisk(testData()), nil)
		r.do(func() {
			saver{r.Game}.SetAutoSave(!off)
			r.rest.after = 1
		})
		paused, saves := false, false
		r.until("a pause", func() bool {
			r.do(func() { paused, saves = r.rest.paused, r.saves.begun > 0 })
			return paused
		})
		if saves == off {
			t.Errorf("save-off %v, but saved at the pause %v", off, saves)
		}
	}
}

func TestDeathsOfNamedBeings(t *testing.T) {
	r := start(t, newDisk(testData()), func(o *Options) { o.Obituaries = Obituaries{Named: true} })
	r.join("Alice")
	r.run(`execute at Alice run summon minecraft:cow ~ ~ ~ {CustomName:"Rex",Tags:["x"]}`)
	r.run(`execute at Alice run summon minecraft:cow ~ ~ ~ {Tags:["x"]}`)
	r.run("kill @e[tag=x]")
	r.until("the obituary", func() bool { return r.log.count("Named entity ") == 1 && r.log.count("['Rex'/") == 1 })
}

// The official server writes down the deaths of villagers, but not of those that are zombies already.
func TestDeathsOfVillagers(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		r.do(func() { r.opt.Obituaries = Obituaries{Villagers: true} })
		r.join("Alice")
		r.run("execute at Alice run summon minecraft:zombie_villager ~ ~ ~ {NoAI:1b}")
		r.run("execute at Alice run summon minecraft:villager ~ ~ ~ {NoAI:1b}")
		r.run("kill @e[type=minecraft:zombie_villager]")
		r.run("kill @e[type=minecraft:villager]")
		r.until("the obituary", func() bool { return r.log.count("Villager Villager['Villager'/") == 1 })
		if n := r.log.count("Villager ZombieVillager"); n != 0 {
			t.Errorf("%d lines about a zombie", n)
		}
	})
}

func TestFallingBlocksDoubleInAnEndPortalWhenTheOwnerWantsIt(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		r.join("Alice")
		r.must("setworldspawn 0 4 0")
		const place = "4 8 4"
		for _, wanted := range []bool{false, true} {
			r.do(func() { r.opt.DoublingPortals = wanted })
			r.must("setblock " + place + " minecraft:end_portal")
			r.must("setblock 4 4 4 minecraft:air")
			r.must(`summon minecraft:falling_block 4.5 9.5 4.5 {BlockState:{Name:"minecraft:sand"},Time:1}`)
			there := 0
			r.until("sand in the End", func() bool {
				r.do(func() {
					there = 0
					for l := range r.all() {
						if l.dim.Key == theEnd && l.level != nil {
							population{r.Game}.Each(l.level, func(e *entity.Entity) bool {
								if r.data.Entities[e.Type].Key == "minecraft:falling_block" {
									there++
								}
								return true
							})
							if s, _ := l.level.Blocks.Get(geom.BlockPos{X: 100, Y: 49}); s == stateOf(r.data, "minecraft:sand") { // the land runs, so it may lie there already
								there++
							}
						}
					}
				})
				return there > 0
			})
			landed := func() bool { return r.block(geom.BlockPos{X: 4, Y: 4, Z: 4}) == stateOf(r.data, "minecraft:sand") }
			if wanted {
				r.until("sand here too", landed)
			} else if landed() {
				t.Error("sand is doubled")
			}
			r.run("kill @e[type=minecraft:falling_block]")
			r.run("execute in minecraft:the_end run kill @e[type=minecraft:falling_block]")
			r.run("execute in minecraft:the_end run setblock 100 49 0 minecraft:air")
			r.until("an empty End", func() bool {
				left := 0
				r.do(func() {
					for l := range r.all() {
						if l.level != nil {
							population{r.Game}.Each(l.level, func(e *entity.Entity) bool {
								if r.data.Entities[e.Type].Key == "minecraft:falling_block" {
									left++
								}
								return true
							})
						}
					}
				})
				return left == 0
			})
		}
	})
}

func TestWorldsWithoutPlayersRest(t *testing.T) {
	r := start(t, newDisk(testData()), func(o *Options) {
		o.World = func(dim key.Key, _ string) World {
			w := usualWorld()
			w.RestsAlone = dim == theNether
			return w
		}
	})
	rests := func() (list []key.Key) {
		r.do(func() {
			for l := range r.all() {
				if l.rests {
					list = append(list, l.dim.Key)
				}
			}
		})
		return list
	}
	r.until("rest in the nether", func() bool { return slices.Equal(rests(), []key.Key{theNether}) })
	r.join("Alice")
	r.run("execute in minecraft:the_nether run tp Alice 0 70 0")
	r.until("life in the nether", func() bool { return len(rests()) == 0 })
}

// Worlds of plugins are like one of the usual dimensions, but they have settings of their own.
func TestNewSettingsReachEveryWorld(t *testing.T) {
	r, _ := startWithAtlas(t)
	l := r.create(arena(stoneFloor))
	r.do(func() {
		next := r.opt
		next.World = func(dim key.Key, name string) World {
			w := usualWorld()
			if w.Linger = 1; dim == "minecraft:arena" && name == "Arena" {
				w.Linger = 2
			}
			return w
		}
		before := r.opt
		r.Reconfigure(&before, &next, false)
		if main, own := r.main().settings.Linger, r.land(l).settings.Linger; main != 1 || own != 2 {
			t.Errorf("the first world has %d, the arena %d", main, own)
		}
	})
}

// TestSettingsThatCommandsHaveChanged has the owner put back in the files what commands have changed there since they were read.
func TestSettingsThatCommandsHaveChanged(t *testing.T) {
	r := start(t, newDisk(testData()), func(o *Options) { o.Sessions.Whitelist, o.Sessions.IdleTimeout, o.Enforced = true, time.Hour, true })
	r.do(func() {
		owner := r.opt
		for _, noted := range []bool{false, true} {
			k := keeper{r.Game}
			k.SetWhitelist(false)
			k.SetIdleTimeout(5)
			r.enforce(false)
			before, now := owner, owner
			r.Reconfigure(&before, &now, noted)
			on, enforced := k.Whitelisted()
			if idle := r.sessions.Settings().IdleTimeout; on != noted || enforced != noted || (idle == time.Hour) != noted {
				t.Errorf("with all changes in the files %t: whitelist %t, enforced %t, %v until somebody has to go", noted, on, enforced, idle)
			}
		}
	})
}
