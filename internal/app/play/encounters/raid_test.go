package encounters

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// raidHere begins a raid on a village in the middle of the land, where Anna cannot be hurt.
func raidHere(b *lab, level int32) (*entities.Player, *raid) {
	b.t.Helper()
	for _, e := range b.village(0, 64, 0) {
		entities.LivingOf(e).Invulnerable = true
	}
	p := b.people["Anna"]
	if p == nil {
		p = b.join("Anna", at(6.5, 64, 6.5))
	}
	p.Mode, p.Abilities.Invulnerable = entities.Creative, true
	b.s.beginRaid(b.land, p, pos(0, 64, 0), level)
	return p, raidNow(b)
}

// raidNow returns the raid that goes on.
func raidNow(b *lab) *raid {
	b.t.Helper()
	if n := len(b.land.raids.list); n != 1 {
		b.t.Fatalf("%d raids", n)
	}
	return b.land.raids.list[0]
}

// raidMembers returns the living beings of all raids of a land.
func raidMembers(l *land) (list []*entity.Entity) {
	for e := range l.ents.All() {
		if _, _, ok := raidOf(e); ok && !entities.LivingOf(e).Dead() {
			list = append(list, e)
		}
	}
	slices.SortFunc(list, func(x, y *entity.Entity) int { return int(x.ID - y.ID) })
	return list
}

func raidKills(b *lab, by *entities.Player, list []*entity.Entity) {
	for _, e := range list {
		b.hit(by, e, 10000)
	}
}

func raidTitle(x *out.BossBar) string { return nbt.Format(x.Title.Value) }

// raidWaits lets the server go on until a wave has come.
func raidWaits(b *lab, n int32) *raid {
	b.t.Helper()
	b.until(fmt.Sprint("wave ", n), raidPause+45, func() bool { return raidNow(b).spawned >= n && len(raidMembers(b.land)) > 0 })
	return raidNow(b)
}

func raidHonors(b *lab) int { return b.ears.count("Afflicting player") }

// TestRaidFromStartToVictory plays whole raids, all but the first with short breaks. What appears has to be in the table.
func TestRaidFromStartToVictory(t *testing.T) {
	eachVersion(t, func(b *lab) {
		last := int32(0)
		for difficulty := easy; difficulty <= hard; difficulty++ {
			for level := int32(1); level <= 2; level++ {
				b.difficulty = difficulty
				for _, e := range b.all("villager") {
					b.ents.Erase(e, entities.Erased)
				}
				b.ears.calls, b.stats = nil, map[string]int{}
				p, r := raidHere(b, level)
				b.ents.ClearEffects(p.Entity, entities.ByUnknown)
				if r.id <= last {
					b.t.Errorf("raid %d comes after raid %d", r.id, last)
				}
				last = r.id
				waves := raidGroups[difficulty] + level - 1
				for n := int32(1); n <= waves; n++ {
					b.ears.calls = nil
					if difficulty > easy || level > 1 {
						r.cooldown = 10
					}
					if raidWaits(b, n); r.spawned != n || !r.started || len(b.bars(p)) != 1 || b.bars(p)[0].Value != 1 {
						b.t.Fatalf("wave %d of %d: %+v", n, waves, r)
					}
					row := raidTable[difficulty][n-1]
					for kind, name := range []string{"pillager", "vindicator", "evoker", "witch", "ravager"} {
						spare := int32(0)
						for i, rider := range raidRiders(difficulty, int(n)) {
							if i < b.ears.count("Spawning ravager RAID") && strings.HasSuffix(string(rider), name) {
								spare++
							}
						}
						if got := int32(b.ears.count("Spawning "+name+" RAID")) - spare; got < row[kind][0] || got > row[kind][1] {
							b.t.Errorf("difficulty %d, wave %d has %d of %s", difficulty, n, got, name)
						}
					}
					list := raidMembers(b.land)
					raidKills(b, p, list[1:])
					b.pass(1)
					raidKills(b, p, list[:1])
				}
				calm := b.until("victory", raidCalm+1, func() bool { return r.status == raidWon })
				if calm < raidCalm-1 || r.after != 0 || p.Effect(b.s.known.hero) != level || raidHonors(b) != 1 || b.stats["Anna minecraft:raid_trigger"] != 1 {
					b.t.Errorf("a hero of level %d after a raid of level %d: %v", p.Effect(b.s.known.hero), level, b.stats)
				}
				if b.pass(1); !strings.Contains(raidTitle(b.bars(p)[0]), "victory") || b.bars(p)[0].Value != 0 {
					b.t.Errorf("the bar says %+v", b.bars(p)[0])
				}
				if difficulty > easy || level > 1 {
					r.after = raidCheers - 10
				}
				b.until("the end of the raid", raidCheers, func() bool { return len(b.land.raids.list) == 0 })
				if len(b.bars(p)) != 0 || b.holds != 0 || raidHonors(b) != 1 {
					b.t.Errorf("%d bars and %d arenas are left", len(b.bars(p)), b.holds)
				}
				if list, _ := b.s.saveRaids(b.land).List("raids"); list == nil || list.Len() != 0 {
					b.t.Error("the raid is still in the file")
				}
			}
		}
	})
}

func TestRaidBar(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p, r := raidHere(b, 1)
		far := b.join("Bert", at(100, 64, 0))
		b.until("bar", 25, func() bool { return len(b.bars(p)) == 1 })
		bar, last := b.bars(p)[0], float32(-1)
		for ; r.spawned == 0; b.pass(1) {
			if bar.Value <= last && r.cooldown > 0 || bar.Color != 2 || bar.Style != 2 || bar.Flags != 0 {
				b.t.Fatalf("%d ticks before a wave: %+v after %v", r.cooldown, bar, last)
			}
			last = bar.Value
		}
		if last < 0.99 || bar.Value != 1 || len(b.bars(far)) != 0 {
			b.t.Errorf("the bar goes from %v to %v", last, bar.Value)
		}
		list := raidMembers(b.land)
		b.hit(p, list[0], 6)
		b.pass(1)
		var health, total float32
		for _, e := range list {
			health += entities.LivingOf(e).Health
			total += float32(entities.LivingOf(e).Value(b.data.ID("minecraft:attribute", "minecraft:max_health")))
		}
		if low := bar.Value; low != health/total || low >= 1 || r.total != total {
			b.t.Errorf("the bar shows %v instead of %v of %v", low, health, total)
		} else if b.ents.Heal(list[0], 6, entities.Peaceful); entities.LivingOf(list[0]).Health != 24 {
			b.t.Error("nothing heals")
		} else if b.pass(2); bar.Value != low {
			b.t.Errorf("the bar rises from %v to %v", low, bar.Value)
		}
		for n := len(list); n > 1; n-- {
			if has := strings.Contains(raidTitle(bar), "raiders_remaining"); has != (n < 3) || has && !strings.Contains(raidTitle(bar), fmt.Sprintf("%q", fmt.Sprint(n))) {
				b.t.Errorf("%d are left, the bar says %s", n, raidTitle(bar))
			}
			raidKills(b, p, list[n-1:n])
			b.pass(1)
		}
		b.carry(p, b.land, at(111, 64, 0))
		ticks := r.ticks
		if b.pass(41); len(b.bars(p)) != 0 || r.ticks != ticks+41 {
			b.t.Errorf("%d bars far away, where the raid runs for %d ticks", len(b.bars(p)), r.ticks-ticks)
		}
	})
}

func TestRaidIsLostWithTheVillage(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p, r := raidHere(b, 2)
		raidWaits(b, 1)
		raidKills(b, p, raidMembers(b.land)[:1])
		left := len(raidMembers(b.land))
		r.after = raidCalm - 1 // some raiders came back at the last moment
		for _, e := range b.all("villager") {
			b.ents.Erase(e, entities.Erased)
		}
		if b.until("loss", 21, func() bool { return r.status == raidLost }); r.after != 1 {
			b.t.Errorf("%d ticks after the loss", r.after)
		}
		cheers := func(want bool) {
			b.t.Helper()
			if list := raidMembers(b.land); want && len(list) != left {
				b.t.Errorf("%d raiders instead of %d", len(list), left)
			}
			for _, name := range []string{"pillager", "vindicator"} {
				for _, e := range b.all(name) {
					if x := entities.RaiderOf(e); x.Cheers != want && !entities.LivingOf(e).Dead() {
						b.t.Errorf("a %s cheers: %t", name, x.Cheers)
					}
				}
			}
		}
		if cheers(true); !strings.Contains(raidTitle(b.bars(p)[0]), "defeat") || b.bars(p)[0].Value != 0 {
			b.t.Errorf("the bar says %+v", b.bars(p)[0])
		}
		heroes := len(r.heroes)
		if raidKills(b, b.join("Bert", at(5, 64, 5)), raidMembers(b.land)[:1]); len(r.heroes) != heroes {
			b.t.Error("a hero after the loss")
		}
		b.people["Bert"].Mode, b.people["Bert"].Abilities.Invulnerable = entities.Creative, true
		left--
		b.pass(200)
		b.restart()
		b.pass(20)
		cheers(true)
		b.until("the end", raidCheers-200, func() bool { return len(b.land.raids.list) == 0 })
		cheers(false)
		if len(raidMembers(b.land)) != 0 || len(b.bars(b.people["Anna"])) != 0 || raidHonors(b) != 0 {
			b.t.Errorf("%d raiders are left, %d heroes", len(raidMembers(b.land)), raidHonors(b))
		}
		for _, e := range b.all("pillager") {
			if c := b.ents.Save(e); c.Has("RaidId") || c.Has("Wave") || e.Logic.(*entities.Mob).Stays {
				b.t.Errorf("a pillager after the raid: %s", nbt.Format(c))
			}
		}
	})
}

// TestRaidGoesOnWithoutTheMiddle has villagers that ran away from their beds.
func TestRaidGoesOnWithoutTheMiddle(t *testing.T) {
	eachVersion(t, func(b *lab) {
		_, r := raidHere(b, 1)
		raidWaits(b, 1)
		for _, c := range []struct {
			away float64
			want string
		}{{65, ongoing}, {110, ongoing}, {114, raidLost}} {
			for _, e := range b.all("villager") {
				b.ents.Move(e, entities.Place{Level: b.land.Level, Pos: at(c.away, 64, 0.5)})
			}
			if b.pass(raidLook + 2); r.status != c.want {
				b.t.Errorf("villagers %v blocks away: %s", c.away, r.status)
			}
		}
	})
}

func TestRaidersGoFromHouseToHouse(t *testing.T) {
	eachVersion(t, func(b *lab) {
		_, r := raidHere(b, 1)
		e := b.summon("pillager", at(40, 64, 0.5), fmt.Sprintf("{NoAI:1b,RaidId:%d,Wave:1}", r.id))
		goes := func(what string, x float64, so func(goal geom.BlockPos) bool) {
			b.t.Helper()
			b.ents.Move(e, entities.Place{Level: b.land.Level, Pos: at(x, 64, 0.5)})
			for range 3 {
				b.pass(raidLook)
				if goal := *entities.RaiderOf(e).Goal; !so(goal) {
					b.t.Errorf("%s: it goes to %v", what, goal)
				}
			}
		}
		homes := func(goal geom.BlockPos) bool {
			return slices.ContainsFunc(b.all("villager"), func(v *entity.Entity) bool { return under(v) == goal })
		}
		goes("far away", 40, func(goal geom.BlockPos) bool { return goal == r.center })
		goes("at the center", 5, homes)
		last := *entities.RaiderOf(e).Goal
		goes("on its way", 40, func(goal geom.BlockPos) bool { return goal == last })
		b.restart()
		e = b.all("pillager")[0]
		goes("after a restart", 40, func(goal geom.BlockPos) bool { return goal == r.center })
	})
}

// TestRaidOnAVillage lets raiders and villagers do what they want, with ten open houses around a bell.
func TestRaidOnAVillage(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 4.5))
		p.Mode, p.Abilities.Invulnerable = entities.Creative, true
		b.set(0, 64, 0, "bell")
		for i := range 10 {
			sin, cos := math.Sincos(float64(i) * math.Pi / 5)
			x, z := int32(math.Round(30*sin)), int32(math.Round(30*cos))
			b.fill(x-2, 64, z-2, x+2, 67, z+2, "oak_planks")
			b.fill(x-1, 64, z-1, x+1, 66, z+1, "air")
			b.fill(x, 64, z-2, x, 65, z-2, "air")
			b.set(x+1, 64, z, "red_bed[facing=north,part=head]")
			b.set(x+1, 64, z+1, "red_bed[facing=north,part=foot]")
		}
		for _, c := range []struct {
			kill int // ticks from one to the next
			want string
		}{{0, raidLost}, {40, raidWon}} {
			for i := range 10 {
				sin, cos := math.Sincos(float64(i) * math.Pi / 5)
				b.summon("villager", at(math.Round(30*sin)+0.5, 64, math.Round(30*cos)+0.5), "{PersistenceRequired:1b}")
			}
			b.s.beginRaid(b.land, p, pos(0, 64, 0), 1)
			r := raidNow(b)
			for tick := 1; tick <= 20000 && r.status == ongoing; tick++ {
				b.pass(1)
				if list := raidMembers(b.land); c.kill > 0 && tick%c.kill == 0 && len(list) > 0 {
					raidKills(b, p, list[:1])
				}
			}
			if left := len(b.s.villagersOf(b.land, r)); r.status != c.want || (left == 0) != (c.want == raidLost) || (p.Effect(b.s.known.hero) > 0) != (c.want == raidWon) {
				b.t.Errorf("a kill every %d ticks: %s in wave %d after %d ticks, %d villagers, %d raiders, hero %d", c.kill, r.status, r.spawned, r.ticks, left, len(r.alive), p.Effect(b.s.known.hero))
			}
			b.until("the end", 2*raidCheers, func() bool { return len(b.land.raids.list) == 0 })
		}
	})
}

// TestRaidStops goes through all that ends a raid without a winner, before the first wave and in it.
func TestRaidStops(t *testing.T) {
	ends := map[string]func(b *lab, r *raid){
		"rule":     func(b *lab, r *raid) { b.rules["minecraft:raids"] = 0 },
		"peaceful": func(b *lab, r *raid) { b.difficulty = peaceful },
		"time":     func(b *lab, r *raid) { r.ticks = raidLasts - 1 },
		"file":     func(b *lab, r *raid) { r.status = "forgotten" },
	}
	for name, end := range ends {
		t.Run(name, func(t *testing.T) {
			eachVersion(t, func(b *lab) {
				for _, started := range []bool{false, true} {
					b.rules["minecraft:raids"], b.difficulty = 1, normal
					p, r := raidHere(b, 1)
					b.until("bar", 25, func() bool { return len(b.bars(p)) == 1 })
					var cow *entity.Entity
					if started {
						r.groups, r.spawned, r.cooldown = 5, 4, 1
						raidWaits(b, 5)
						cow = b.summon("cow", at(9, 64, 9), "")
						beast := b.all("ravager")[0]
						b.ents.Unseat(b.land.ents.ByID(beast.Riders[0]))
						b.ents.Ride(cow, beast)
					}
					end(b, r)
					if b.pass(2); len(b.land.raids.list) != 0 || len(b.bars(p)) != 0 || b.holds != 0 || raidHonors(b) != 0 || len(raidMembers(b.land)) != 0 {
						b.t.Errorf("started: %t, %d raids, %d bars, %d raiders are left", started, len(b.land.raids.list), len(b.bars(p)), len(raidMembers(b.land)))
					}
					if left := len(b.all("pillager")) + len(b.all("ravager")); started && (left == 0) != (name == "peaceful") {
						b.t.Errorf("%d are still there", left)
					}
					if name == "peaceful" && started && (cow.Vehicle != 0 || !b.s.here(b.land, cow)) {
						b.t.Errorf("a cow rides on %d, which is gone", cow.Vehicle)
					}
				}
			})
		})
	}
	t.Run("village", func(t *testing.T) {
		eachVersion(t, func(b *lab) {
			_, r := raidHere(b, 1)
			for _, e := range b.all("villager") {
				b.ents.Erase(e, entities.Erased)
			}
			b.pass(21)
			if len(b.land.raids.list) != 0 || r.status != raidStopped {
				b.t.Errorf("a raid without a village: %+v", r)
			}
		})
	})
}

// TestRaidWavesAreCounted changes the difficulty before the first wave, which counts, and after it.
func TestRaidWavesAreCounted(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.difficulty = hard
		_, r := raidHere(b, 2)
		b.until("the raid runs", 25, func() bool { return r.waves() == 8 })
		b.difficulty = easy
		raidWaits(b, 1)
		b.difficulty = hard
		if b.pass(5); r.waves() != 4 {
			b.t.Errorf("%d waves", r.waves())
		}
	})
}

// TestRaidRefused lets plugins object to some raiders, and then to all of them.
func TestRaidRefused(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.difficulty = easy
		b.ears.refuse = only("Spawning pillager")
		p, r := raidHere(b, 1)
		b.until("wave 1", raidPause+25, func() bool { return r.spawned == 1 })
		b.pass(1)
		if r.total != 0 || len(r.alive) != 0 || len(b.bars(p)) != 1 {
			b.t.Errorf("a wave of nobody: %+v", r)
		}
		raidWaits(b, 2)
		list := raidMembers(b.land)
		if want := float32(len(b.all("vindicator")) * 24); r.total != want || len(list) != len(b.all("vindicator")) || len(b.all("pillager")) != 0 {
			b.t.Errorf("%d raiders with %v of %v health", len(list), r.total, want)
		}
		b.ears.refuse = only("Spawning")
		raidKills(b, nil, list)
		b.until("victory", raidPause+raidCalm+25, func() bool { return r.status == raidWon })
		if r.spawned != 3 || len(r.heroes) != 0 || raidHonors(b) != 0 {
			b.t.Errorf("without a fight: %+v", r)
		}
	})
}

func TestRaidHeroes(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.difficulty = easy
		p, r := raidHere(b, 3)
		people := map[string]*entities.Player{"Anna": p}
		for _, name := range []string{"Bert", "Cora", "Dora", "Emil"} {
			people[name] = b.join(name, at(5, 64, 5))
			people[name].Mode, people[name].Abilities.Invulnerable = entities.Creative, true
		}
		r.groups, r.spawned, r.cooldown = 3, 3, 1
		raidWaits(b, 4)
		list := raidMembers(b.land)
		b.ears.refuse = only("Dying")
		raidKills(b, people["Emil"], list[:1])
		if len(r.heroes) != 0 {
			b.t.Error("somebody is a hero for a raider that lives")
		}
		b.ears.refuse = nil
		b.pass(20)
		b.hit(people["Bert"], list[0], 1)
		b.hit(nil, list[0], 10000)
		raidKills(b, people["Cora"], list[1:3])
		raidKills(b, people["Dora"], list[3:4])
		raidKills(b, nil, list[4:])
		if len(r.heroes) != 3 {
			b.t.Fatalf("%d heroes", len(r.heroes))
		}
		people["Cora"].Mode = entities.Spectator
		b.leave(people["Dora"])
		b.ears.meddle = func(call string, _ *entity.Entity, _ any) {
			if strings.HasPrefix(call, "Afflicting") {
				b.leave(people["Anna"])
			}
		}
		b.until("victory", raidCalm+1, func() bool { return r.status == raidWon })
		for name, want := range map[string]int32{"Anna": 0, "Bert": 3, "Cora": 0, "Emil": 0} {
			if got := people[name].Effect(b.s.known.hero); got != want {
				b.t.Errorf("%s is a hero of level %d", name, got)
			}
		}
	})
}

// TestRaidersLeave follows raiders that go too far away or into another land.
func TestRaidersLeave(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p, r := raidHere(b, 1)
		raidWaits(b, 1)
		list := raidMembers(b.land)
		b.ents.Move(list[0], entities.Place{Level: b.land.Level, Pos: at(111, 64, 0)})
		b.ents.Move(list[1], entities.Place{Level: b.land.Level, Pos: at(115, 64, 0)})
		if err := b.ents.Rewrite(list[2], b.ents.Save(list[2]).Put("CustomName", "Otto")); err != nil {
			b.t.Fatal(err)
		}
		b.ents.Move(list[2], entities.Place{Level: b.land.Level, Pos: at(115, 64, 5)})
		other := b.ents.Move(list[3], entities.Place{Level: b.in(nether).Level, Pos: at(0, 64, 0)})
		b.pass(21)
		look := func(e *entity.Entity, member, stays bool) {
			b.t.Helper()
			x, c := entities.RaiderOf(e), b.ents.Save(e)
			if (x.Raid != 0) != member || c.Has("RaidId") != member || c.Has("Wave") != member || x.Active != member || (x.Goal != nil) != member || e.Logic.(*entities.Mob).Stays != stays {
				b.t.Errorf("a raider at %v: %+v, saved as %s", e.Body.Pos, x, nbt.Format(c))
			}
		}
		look(list[0], true, true)
		look(list[1], false, false)
		look(list[2], false, true)
		look(other, false, false)
		if len(r.alive) != len(list)-3 {
			b.t.Errorf("%d of %d raiders are left", len(r.alive), len(list))
		}
		if raidKills(b, p, []*entity.Entity{list[1], other}); len(r.heroes) != 0 {
			b.t.Error("a hero for raiders that have left")
		}
		b.ents.Erase(list[0], entities.Erased)
		if b.pass(1); len(r.alive) != len(list)-4 {
			b.t.Error("somebody who is gone still counts")
		}
		b.restart()
		b.pass(21)
		if n := len(raidMembers(b.land)); n != len(list)-4 || len(raidNow(b).alive) != n {
			b.t.Errorf("%d raiders after a restart", n)
		}
	})
}

func TestRaidersJoin(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p, r := raidHere(b, 1)
		joins := b.summon("pillager", at(60, 64, 0), "{CanJoinRaid:1b,Patrolling:1b,patrol_target:[I;9000,64,0]}")
		stays := b.summon("pillager", at(0, 64, 60), "{}")
		far := b.summon("witch", at(99, 64, 0), "{CanJoinRaid:1b}")
		b.hit(nil, joins, 4)
		dead := b.summon("pillager", at(9, 64, 60), "{CanJoinRaid:1b}")
		b.until("the wave is close", raidPause+20, func() bool { return r.cooldown == 5 })
		b.hit(nil, dead, 100)
		b.until("wave", raidPause+25, func() bool { return r.spawned == 1 })
		if x := entities.RaiderOf(joins); x.Raid != r.id || x.Wave != 1 || *x.Goal != r.center || !slices.Contains(r.alive, joins) || !joins.Logic.(*entities.Mob).Stays {
			b.t.Errorf("a pillager close by: %+v", x)
		}
		if entities.RaiderOf(stays).Raid != 0 || entities.RaiderOf(far).Raid != 0 || entities.RaiderOf(dead).Raid != 0 {
			b.t.Error("everybody joins")
		}
		if b.pass(1); r.low >= 1 {
			b.t.Error("the wounded one counts in full")
		}
		if raidKills(b, p, []*entity.Entity{joins}); len(r.heroes) != 1 {
			b.t.Error("no hero")
		}
	})
}

// TestRaidWaitsForItsLand takes land and players away. Then no time passes, and nobody is missed.
func TestRaidWaitsForItsLand(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p, r := raidHere(b, 1)
		raidWaits(b, 1)
		ways := map[string][2]func(){
			"chunk": {func() { b.inactive[geom.ChunkPos{X: 7, Z: -7}] = true }, func() { clear(b.inactive) }},
			"far":   {func() { b.carry(p, b.land, at(0, 64, 130)) }, func() { b.carry(p, b.land, at(6, 64, 6)) }},
			"other": {func() { b.carry(p, b.in(nether), at(0, 64, 0)) }, func() { b.carry(p, b.land, at(6, 64, 6)) }},
			"quit":  {func() { b.leave(p) }, func() { p = b.join("Anna", at(6, 64, 6)); p.Mode, p.Abilities.Invulnerable = entities.Creative, true }},
		}
		for name, way := range ways {
			way[0]()
			b.pass(20)
			ticks, cooldown, spawned, raiders := r.ticks, r.cooldown, r.spawned, len(raidMembers(b.land))
			hidden := []*nbt.Compound{}
			for _, e := range append(raidMembers(b.land), b.all("villager")...) { // as if their chunk were gone
				hidden = append(hidden, b.ents.Save(e))
				b.unload(e)
			}
			b.pass(100)
			if active, _ := r.save().Bool("active"); active || r.ticks != ticks || r.cooldown != cooldown || r.spawned != spawned || b.people["Anna"] != nil && len(b.bars(p)) != 0 || (b.holds == 0) != (name != "chunk") {
				b.t.Errorf("%s: the raid goes on: %+v", name, r)
			}
			for _, c := range hidden {
				if err := b.ents.Enter(must(b.ents.Load(c)), b.land.Level); err != nil {
					b.t.Fatal(err)
				}
			}
			way[1]()
			b.pass(21)
			if active, _ := r.save().Bool("active"); !active || r.ticks <= ticks || len(r.alive) != raiders || r.spawned != spawned || len(b.bars(p)) != 1 {
				b.t.Errorf("%s: %d of %d raiders after the break: %+v", name, len(r.alive), raiders, r)
			}
		}
	})
}

// TestRaidAtAnyTick stops the server again and again. Every wave comes once, and there is one reward.
func TestRaidAtAnyTick(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.difficulty, b.rules["minecraft:mob_drops"] = easy, 0
		chance := rand.New(rand.NewPCG(8, 9))
		starts, came := 0, map[int32][]string{}
		b.ears.meddle = func(call string, e *entity.Entity, _ any) {
			if strings.HasPrefix(call, "Spawning") && strings.HasSuffix(call, "RAID") {
				if now, n := fmt.Sprint(starts, " ", b.s.now), entities.RaiderOf(e).Wave; !slices.Contains(came[n], now) {
					came[n] = append(came[n], now)
				}
			}
		}
		raidHere(b, 2)
		for waited := 0; len(b.land.raids.list) > 0; waited++ {
			if waited > 200 {
				b.t.Fatalf("the raid does not end: %+v", raidNow(b))
			}
			b.pass(1 + chance.IntN(60))
			if list := raidMembers(b.land); len(list) > 0 && chance.IntN(3) > 0 {
				raidKills(b, b.people["Anna"], list[:1+chance.IntN(len(list))])
			}
			if chance.IntN(2) == 0 {
				starts++
				b.restart()
				if b.pass(20); len(b.land.raids.list) == 0 {
					break
				}
				r := raidNow(b)
				for _, e := range raidMembers(b.land) {
					if x := entities.RaiderOf(e); !x.Active || x.Goal == nil || !slices.Contains(r.alive, e) {
						b.t.Fatalf("a raider after a restart: %+v", x)
					}
				}
			}
		}
		for n := int32(1); n <= 4; n++ {
			if len(came[n]) != 1 {
				b.t.Errorf("wave %d comes at %v", n, came[n])
			}
		}
		if len(came) != 4 || starts < 5 || raidHonors(b) != 1 {
			b.t.Errorf("%d waves, %d restarts, %d rewards", len(came), starts, raidHonors(b))
		}
	})
}

// TestRaidAfterACrash starts with files that are older or newer than the beings.
func TestRaidAfterACrash(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.difficulty, b.rules["minecraft:mob_drops"] = easy, 0
		p, _ := raidHere(b, 1)
		before := b.save()
		raidWaits(b, 1)
		first := b.save()
		raidKills(b, p, raidMembers(b.land))
		raidWaits(b, 2)
		second := b.save()
		mixed := func(files, beings *disk) {
			b.ears.calls = nil
			b.boot(&disk{files: files.files, beings: beings.beings, people: beings.people})
		}
		look := func(what string, spawned int32, raiders int) {
			b.t.Helper()
			if r := raidNow(b); r.spawned != spawned || !r.started || len(r.alive) != raiders || b.ears.count("Spawning") != 0 {
				b.t.Errorf("%s: %d raiders in wave %d, and %d new ones", what, len(r.alive), r.spawned, b.ears.count("Spawning"))
			}
		}
		n := len(raidMembers(b.land))

		mixed(before, first)
		b.pass(60)
		look("a file older than the raiders", 1, len(raidMembers(b.land)))
		if r := raidNow(b); r.total < 4*24 || r.groups != 3 {
			b.t.Errorf("%v health in a wave of %d", r.total, r.groups)
		}

		mixed(first, second)
		b.pass(60)
		look("a file older than the wave", 2, n)

		mixed(second, before)
		b.pass(60)
		look("a wave that nobody has saved", 2, 0)
		raidWaits(b, 3)

		none := &disk{files: map[key.Key]map[key.Key]*nbt.Compound{}}
		mixed(none, second)
		raidKills(b, b.people["Anna"], raidMembers(b.land)[:1])
		b.pass(21)
		if len(raidMembers(b.land)) != 0 || len(b.all("vindicator")) == 0 || len(b.land.raids.list) != 0 {
			b.t.Errorf("%d raiders without a raid", len(raidMembers(b.land)))
		}

		mixed(second, second)
		b.pass(21)
		raidKills(b, b.people["Anna"], raidMembers(b.land))
		raidWaits(b, 3)
		raidKills(b, b.people["Anna"], raidMembers(b.land))
		last := b.save()
		b.until("victory", raidCalm+1, func() bool { return raidNow(b).status == raidWon })
		won := b.save()
		mixed(won, last) // raiders that were dead are there again
		b.pass(100)
		if raidHonors(b) != 0 || raidNow(b).status != raidWon {
			b.t.Errorf("%d more rewards", raidHonors(b))
		}
		b.until("the end", raidCheers, func() bool { return len(b.land.raids.list) == 0 })
	})
}

// TestRaidAmongPlugins kills, moves, changes and removes raiders in the middle of a wave.
func TestRaidAmongPlugins(t *testing.T) {
	eachVersion(t, func(b *lab) {
		chance := rand.New(rand.NewPCG(3, 5))
		p, r := raidHere(b, 2)
		done := 0
		b.ears.meddle = func(call string, _ *entity.Entity, _ any) {
			list := raidMembers(b.land)
			if len(list) == 0 || !strings.HasPrefix(call, "Spawning") && !strings.HasPrefix(call, "Boarding") {
				return
			}
			e := list[chance.IntN(len(list))]
			switch done++; chance.IntN(7) {
			case 0:
				b.hit(p, e, 10000)
			case 1:
				b.ents.Erase(e, entities.Erased)
			case 2:
				b.ents.Move(e, entities.Place{Level: b.in(nether).Level, Pos: at(0, 64, 0)})
			case 3:
				b.ents.Move(e, entities.Place{Level: b.land.Level, Pos: at(120, 64, 0)})
			case 4:
				c := b.ents.Save(e)
				c.Delete("RaidId")
				if err := b.ents.Rewrite(e, c); err != nil {
					b.t.Fatal(err)
				}
			}
		}
		b.ears.refuse = func(string) bool { return chance.IntN(5) == 0 }
		for i := 0; r.status == ongoing; i++ {
			if i > 100 {
				b.t.Fatalf("the raid does not end: %+v", r)
			}
			b.pass(40)
			raidKills(b, p, raidMembers(b.land))
		}
		if r.status != raidWon || r.spawned != 6 || done < 20 {
			b.t.Errorf("%s after %d waves, with %d changes", r.status, r.spawned, done)
		}
		b.ears.refuse, b.ears.meddle = nil, nil
		b.until("the end", raidCheers+1, func() bool { return len(b.land.raids.list) == 0 })
		b.pass(21)
		for l := range b.lands() {
			if n := len(raidMembers(l)); n != 0 {
				b.t.Errorf("%d raiders are left in %s", n, l.Dim.Key)
			}
		}
	})
}

// TestRaidsSideBySide has two raids in one village, of which the older one ends first.
func TestRaidsSideBySide(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p, old := raidHere(b, 1)
		b.s.beginRaid(b.land, p, pos(9, 64, 9), 1)
		young := b.land.raids.list[1]
		b.until("both waves", raidPause+25, func() bool { return old.spawned == 1 && young.spawned == 1 })
		b.pass(2) // no look in the next tick
		n, m := len(old.alive), len(young.alive)
		if n+m != len(raidMembers(b.land)) || len(b.bars(p)) != 2 {
			b.t.Errorf("%d and %d raiders of %d, %d bars", n, m, len(raidMembers(b.land)), len(b.bars(p)))
		}
		e := old.alive[0]
		if err := b.ents.Rewrite(e, b.ents.Save(e).Put("RaidId", young.id)); err != nil {
			b.t.Fatal(err)
		}
		if b.pass(1); len(old.alive) != n-1 {
			b.t.Errorf("%d raiders after one has changed sides", len(old.alive))
		}
		if b.pass(20); len(old.alive) != n-1 || len(young.alive) != m+1 {
			b.t.Errorf("%d and %d raiders after one has changed sides", len(old.alive), len(young.alive))
		}
		old.ticks = raidLasts - 1
		if b.pass(1); raidNow(b) != young || len(raidMembers(b.land)) != m+1 || len(b.bars(p)) != 1 || b.holds != 1 {
			b.t.Errorf("after the first raid: %d raiders, %d bars, %d arenas", len(raidMembers(b.land)), len(b.bars(p)), b.holds)
		}
	})
}

func TestRaidNear(t *testing.T) {
	near := newRaid(1, 1, pos(50, 64, 0))
	over := newRaid(3, 1, pos(1, 64, 0))
	over.status = raidWon
	l := &land{raids: raids{list: []*raid{newRaid(2, 1, pos(-60, 64, 0)), near, over}}}
	for x, want := range map[int32]int32{0: 1, -10: 2, 140: 1, 145: 1, 146: 0, -155: 2, -156: 0} {
		if r := new(Service).raidNear(l, pos(x, 64, 0)); (r != nil) != (want != 0) || r != nil && r.id != want {
			t.Errorf("at %d raid %+v instead of %d", x, r, want)
		}
	}
}

func TestRaidFile(t *testing.T) {
	const file = `{raids:[{id:4,started:1b,active:0b,ticks_active:812L,raid_omen_level:3,groups_spawned:2,cooldown_ticks:120,post_raid_ticks:7,total_health:96.5f,
		group_count:5,status:"ongoing",center:[I;12,70,-9],heroes_of_the_village:[[I;1,2,3,-4],[I;5,6,7,8]],"some:more":{a:1b}}],next_id:9,tick:4711,DataVersion:1}`
	eachVersion(t, func(b *lab) {
		read := func(text string) *raids {
			b.land.raids = raids{}
			b.s.loadRaids(b.land, must(nbt.Parse(text)).(*nbt.Compound))
			return &b.land.raids
		}
		read(file)
		if got := b.s.saveRaids(b.land); !nbt.Equal(got, must(nbt.Parse(file))) {
			b.t.Errorf("a file comes back as %s", nbt.Format(got))
		}
		if b.s.saveRaids(b.land).Put("DataVersion", int32(9)); !nbt.Equal(b.s.saveRaids(b.land), must(nbt.Parse(file))) {
			b.t.Error("the file is no copy")
		}
		if b.pass(3); b.land.raids.time != 4714 {
			b.t.Errorf("the clock is at %d", b.land.raids.time)
		}

		x := read(`{raids:[{id:0,center:[I;1,2,3]},{id:3,center:[I;4,5,6],raid_omen_level:99,cooldown_ticks:-5,total_health:-1f},{id:3,center:[I;7,8,9],cooldown_ticks:9999},{id:5},{id:6,center:"here"}],next_id:-2}`)
		ids := map[int32]bool{0: true}
		for _, r := range x.list {
			if ids[r.id] || r.id >= x.next || r.level < 1 || r.level > 5 || r.cooldown < 1 || r.cooldown > raidPause || r.status != ongoing || !(r.total >= 0) {
				b.t.Errorf("read %+v, the next one is %d", r, x.next)
			}
			ids[r.id] = true
		}
		if len(x.list) != 3 || x.list[1].id != 3 {
			b.t.Errorf("%d raids", len(x.list))
		}
		for _, strange := range []string{`{}`, `{raids:7,next_id:"x"}`, `{raids:[1,2]}`} {
			if x := read(strange); len(x.list) != 0 || x.next != 1 || b.s.saveRaids(b.land) == nil {
				b.t.Errorf("%s is read as %+v", strange, x)
			}
		}
		b.land.raids = raids{}
		if b.s.loadRaids(b.land, nil); b.s.saveRaids(b.land) != nil {
			b.t.Error("a file without any raid")
		}
	})
}

// TestRaidWithoutAnId gives a raid an id, because 0 means none for raiders.
func TestRaidWithoutAnId(t *testing.T) {
	eachVersion(t, func(b *lab) {
		raidHere(b, 1)
		from := b.save()
		list, _ := from.files[overworld][raidsFile].List("raids")
		list.Items[0].(*nbt.Compound).Put("id", int32(0)).Put("cooldown_ticks", int32(1))
		b.boot(from)
		if r := raidWaits(b, 1); r.id < 1 || len(r.alive) == 0 {
			b.t.Errorf("a raid with id %d", r.id)
		}
	})
}
