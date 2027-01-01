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
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/entity/entitytest"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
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
	b.until(fmt.Sprint("wave ", n), 2*raidPause+45, func() bool { return raidNow(b).spawned >= n && len(raidMembers(b.land)) > 0 })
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
				b.ears.calls, b.deeds, b.stats = nil, nil, map[string]int{}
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
				if calm < raidCalm-1 || r.after != 0 || p.Effect(b.s.known.hero) != level || raidHonors(b) != 1 || b.stats["Anna minecraft:raid_trigger"] != 1 || !slices.Equal(b.deeds, []string{"Anna minecraft:voluntary_exile", "Anna minecraft:hero_of_the_village"}) {
					b.t.Errorf("a hero of level %d after a raid of level %d: %v, %v", p.Effect(b.s.known.hero), level, b.stats, b.deeds)
				}
				if b.pass(raidTells - 1); strings.Contains(raidTitle(b.bars(p)[0]), "victory") {
					b.t.Error("the bar tells of the victory before the heroes know")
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
				if b.s.saveRaids(b.land).Has("raids") {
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
		blow := func(e *entity.Entity, hurts float32) float32 {
			b.t.Helper()
			had := entities.LivingOf(e).Health
			if b.hit(p, e, hurts); entities.LivingOf(e).Health != had-hurts {
				b.t.Errorf("a blow of %v leaves %v of %v", hurts, entities.LivingOf(e).Health, had)
			}
			b.pass(1)
			return bar.Value
		}
		total := r.total
		if first := blow(list[0], 6); first != 1 || total != 24*float32(len(list)) {
			b.t.Errorf("the bar shows %v of %v after the first blow", first, total)
		}
		b.ents.Heal(list[0], 4, entities.Peaceful)
		b.pass(20)
		if second := blow(list[1], 1); second != (total-2)/total {
			b.t.Errorf("the bar shows %v of %v after the second blow", second, total)
		}
		if third := blow(list[2], 7); third != (total-3)/total {
			b.t.Errorf("the bar shows %v of %v after the third blow", third, total)
		}
		for n := len(list); n > 1; n-- {
			if has := strings.Contains(raidTitle(bar), "raiders_remaining"); has != (n < 3) || has && !strings.Contains(raidTitle(bar), fmt.Sprintf("%q", fmt.Sprint(n))) {
				b.t.Errorf("%d are left, the bar says %s", n, raidTitle(bar))
			}
			raidKills(b, p, list[n-1:n])
			b.pass(raidLook)
		}
		b.carry(p, b.land, at(131, 64, 0))
		b.leave(far)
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
		if b.pass(1); r.status != raidLost || r.after != 1 {
			b.t.Errorf("%s, %d ticks after the loss", r.status, r.after)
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
		value := b.bars(p)[0].Value
		if cheers(true); value <= 0 || value >= 1 || strings.Contains(raidTitle(b.bars(p)[0]), "defeat") {
			b.t.Errorf("the bar says %+v at once", b.bars(p)[0])
		}
		if b.pass(raidTells - 1); !strings.Contains(raidTitle(b.bars(p)[0]), "defeat") || b.bars(p)[0].Value != value {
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
			if c := b.ents.Save(e); c.Has("RaidId") || !c.Has("Wave") || e.Logic.(*entities.Mob).Stays {
				b.t.Errorf("a pillager after the raid: %s", nbt.Format(c))
			}
		}
	})
}

// TestRaidFollowsTheVillage takes the beds around the center away, and then the last one.
func TestRaidFollowsTheVillage(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.difficulty = easy
		p := b.join("Anna", at(6.5, 67, 6.5))
		p.Mode, p.Abilities.Invulnerable = entities.Creative, true
		for _, started := range []bool{false, true} {
			var beds []geom.BlockPos
			for _, x := range []int32{-6, -3, 0, 3, 40} {
				beds = append(beds, pos(x, 67, 3))
				b.set(x, 67, 3, "red_bed[part=head]")
				entities.LivingOf(b.villager(at(90.5, 64, 0.5), beds[len(beds)-1])).Invulnerable = true // it does not matter where they are
			}
			b.s.beginRaid(b.land, p, pos(0, 67, 0), 1)
			r := raidNow(b)
			if started {
				raidWaits(b, 1)
				b.until("they all have a goal", 1, func() bool { return *entities.RaiderOf(r.alive[0]).Goal == pos(6, 67, 3) })
			}
			b.until("the raid holds its land", raidLook, func() bool { return b.holds == 1 })
			for _, x := range []int32{-6, -3, 0} {
				b.set(x, 67, 3, "air")
			}
			if b.pass(1); r.center != pos(6, 67, 3) || r.status != ongoing {
				b.t.Errorf("with a bed close by the center is at %v", r.center)
			}
			b.set(3, 67, 3, "air")
			ticks := r.ticks
			if b.pass(1); r.center != pos(24, 72, 8) || r.status != ongoing || r.ticks != ticks+1 || b.holds != 1 || r.arena.at != (geom.ChunkPos{X: 1}) {
				b.t.Errorf("the center is at %v, that of the land at %v", r.center, r.arena.at)
			}
			if started && *entities.RaiderOf(r.alive[0]).Goal != r.center {
				b.t.Errorf("a raider still goes to %v", *entities.RaiderOf(r.alive[0]).Goal)
			}
			b.pass(raidLook + 1)
			b.set(40, 67, 3, "air")
			if b.pass(1); r.status != map[bool]string{false: raidStopped, true: raidLost}[started] {
				b.t.Errorf("without any bed: %s, started: %t", r.status, started)
			}
			b.until("the end", raidCheers, func() bool { return len(b.land.raids.list) == 0 })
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
			var all []*entity.Entity
			for i := range 10 {
				sin, cos := math.Sincos(float64(i) * math.Pi / 5)
				all = append(all, b.summon("villager", at(math.Round(30*sin)+0.5, 64, math.Round(30*cos)+0.5), "{PersistenceRequired:1b}"))
			}
			b.until("beds for all", 2000, func() bool {
				return !slices.ContainsFunc(all, func(e *entity.Entity) bool { return !entities.LivingOf(e).Dead() && entities.ClaimsOf(e)[0].Dim == "" })
			})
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

// TestRaidersThatPluginsKeep ends a raid in a peaceful world, which takes all of them away but the one that a plugin keeps.
func TestRaidersThatPluginsKeep(t *testing.T) {
	eachVersion(t, func(b *lab) {
		raidHere(b, 1)
		list := slices.Clone(raidWaits(b, 1).alive)
		entities.SetInPeace(list[0], entity.Never)
		b.difficulty = peaceful
		b.pass(2)
		for i, e := range list {
			if b.s.here(b.land, e) != (i == 0) {
				b.t.Errorf("raider %d of %d is there: %t", i, len(list), i != 0)
			}
		}
		if n := len(raidMembers(b.land)); n != 0 {
			b.t.Errorf("%d are still in a raid", n)
		}
	})
}

// TestRaidWavesAreCounted changes the difficulty of a raid that has begun, which has as many waves as before.
func TestRaidWavesAreCounted(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.difficulty = hard
		_, r := raidHere(b, 2)
		b.difficulty = easy
		raidWaits(b, 1)
		if b.pass(5); r.waves() != 8 {
			b.t.Errorf("%d waves", r.waves())
		}
	})
}

// TestRaidRefused lets plugins object to some raiders, and then to all of them.
func TestRaidRefused(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.difficulty = easy
		p, r := raidHere(b, 1)
		b.ears.refuse = only("Spawning")
		b.until("wave 1", raidPause+25, func() bool { return r.spawned == 1 })
		b.pass(1)
		if r.total != 0 || len(r.alive) != 0 || len(b.bars(p)) != 1 {
			b.t.Errorf("a wave of nobody: %+v", r)
		}
		b.ears.refuse = only("Spawning pillager")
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

// TestRaidHeroes makes heroes of those who strike the last blow and are in the same world at the end, also on the death screen.
func TestRaidHeroes(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.difficulty = easy
		p, r := raidHere(b, 3)
		people := map[string]*entities.Player{"Anna": p}
		for _, name := range []string{"Bert", "Cora", "Dora", "Emil", "Fred"} {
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
		b.hit(people["Emil"], list[0], 1)
		b.hit(nil, list[0], 10000)
		raidKills(b, people["Bert"], list[1:2])
		raidKills(b, people["Cora"], list[2:3])
		raidKills(b, people["Dora"], list[3:4])
		raidKills(b, nil, list[4:])
		if len(r.heroes) != 3 {
			b.t.Fatalf("%d heroes", len(r.heroes))
		}
		r.heroes = append(r.heroes, people["Fred"].UUID) // of an earlier wave
		b.carry(people["Bert"], b.land, at(200, 64, 0))
		b.carry(people["Fred"], b.in(nether), at(0, 64, 0))
		people["Cora"].Mode = entities.Spectator
		b.leave(people["Dora"])
		gina := b.join("Gina", at(5, 64, 5))
		people["Gina"], r.heroes = gina, append(r.heroes, gina.UUID)
		b.ents.Kill(gina.Entity)
		j := &judge{}
		b.s.herald = j
		b.ears.meddle = func(call string, _ *entity.Entity, _ any) {
			if strings.HasPrefix(call, "Afflicting") {
				b.leave(people["Anna"])
			}
		}
		b.until("victory", raidCalm+1, func() bool { return r.status == raidWon })
		for name, want := range map[string]int32{"Anna": 0, "Bert": 3, "Cora": 0, "Emil": 0, "Fred": 0, "Gina": 0} {
			if got := people[name].Effect(b.s.known.hero); got != want {
				b.t.Errorf("%s is a hero of level %d", name, got)
			}
		}
		if !gina.Dead() || b.s.here(b.land, gina.Entity) {
			b.t.Error("the body of Gina is still there")
		}
		if !slices.Equal(j.heroes, []*entities.Player{people["Bert"], gina}) {
			b.t.Errorf("plugins hear of %d heroes", len(j.heroes))
		}
		for name := range people {
			won := name == "Bert" || name == "Gina"
			if n := b.stats[name+" minecraft:raid_win"]; (n == 1) != won || slices.Contains(b.deeds, name+" minecraft:hero_of_the_village") != won {
				b.t.Errorf("%s has won %d raids, deeds %v", name, n, b.deeds)
			}
		}
	})
}

// TestRaidHeroOnTheDeathScreen wins a raid after the body of a hero is gone. It needs no version pack.
func TestRaidHeroOnTheDeathScreen(t *testing.T) {
	d, b := entitytest.New(), &lab{t: t}
	ents := must(entities.New(entities.Env{Data: d, Rules: b, Audience: crowd{b}}))
	level := &tick.Level{Dim: &world.Dimension{Key: overworld, Type: d.ID("minecraft:dimension_type", overworld), MinY: -64, Sections: 24}, Blocks: entitytest.NewBlocks(d, 8)}
	ents.AddLevel(level)
	p := ents.NewPlayer(entity.UUID{1}, "Anna", inventory.New(nil, inventory.PlayerSize), entities.Survival)
	ents.Join(p, entities.Place{Level: level, Pos: at(5, 64, 5)})
	l := &land{Level: level, ents: level.Ents.(*entity.Index)}
	p.Health = 0
	l.ents.Remove(p.ID, entity.Killed) // as a second after the death
	var won []string
	j := &judge{}
	s := &Service{herald: j, env: Env{
		Entities: func() *entities.Entities { return ents },
		Count:    func(p *entities.Player, name key.Key) { won = append(won, p.Name+" "+string(name)) },
		Feats:    func(_ *entity.Entity, f feat.Feat) { won = append(won, string(f.Kind)) },
	}}
	r := newRaid(1, 1, pos(0, 64, 0))
	r.heroes = []entity.UUID{p.UUID}
	s.winRaid(l, r)
	if !slices.Equal(j.heroes, []*entities.Player{p}) || !slices.Equal(won, []string{"Anna minecraft:raid_win", "minecraft:hero_of_the_village"}) {
		t.Errorf("%d heroes, who have won %v", len(j.heroes), won)
	}
}

// TestRaidersLeave follows raiders that go too far away or into another land.
func TestRaidersLeave(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p, r := raidHere(b, 1)
		raidWaits(b, 1)
		list := raidMembers(b.land)
		b.ents.Move(list[0], entities.Place{Level: b.land.Level, Pos: at(-111, 64, 0)}) // too far from the others to call them back
		b.ents.Move(list[1], entities.Place{Level: b.land.Level, Pos: at(119, 64, 0)})
		if err := b.ents.Rewrite(list[2], b.ents.Save(list[2]).Put("CustomName", "Otto")); err != nil {
			b.t.Fatal(err)
		}
		b.ents.Move(list[2], entities.Place{Level: b.land.Level, Pos: at(119, 64, 5)})
		other := b.ents.Move(list[3], entities.Place{Level: b.in(nether).Level, Pos: at(0, 64, 0)})
		b.pass(21)
		look := func(e *entity.Entity, member bool) {
			b.t.Helper()
			x, c := entities.RaiderOf(e), b.ents.Save(e)
			if (x.Raid != 0) != member || c.Has("RaidId") != member || !c.Has("Wave") || x.Active != member || (x.Goal != nil) != member || e.Logic.(*entities.Mob).Stays {
				b.t.Errorf("a raider at %v: %+v, saved as %s", e.Body.Pos, x, nbt.Format(c))
			}
		}
		look(list[0], true)
		look(list[1], false)
		look(list[2], false)
		look(other, false)
		if len(r.alive) != len(list)-3 {
			b.t.Errorf("%d of %d raiders are left", len(r.alive), len(list))
		}
		if want := 24 * float32(len(list)-3); r.total != want {
			b.t.Errorf("the health of the wave is %v instead of %v without those who have left", r.total, want)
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

// TestRaidBarComesAndGoes takes a player to a raid and away again between two looks at who sees its bar.
func TestRaidBarComesAndGoes(t *testing.T) {
	eachVersion(t, func(b *lab) {
		_, r := raidHere(b, 1)
		p := b.join("Bert", at(100, 64, 0))
		for _, x := range []float64{50, 100} {
			b.until("the tick after a look", raidLook+1, func() bool { return r.ticks%raidLook == 1 })
			b.carry(p, b.land, at(x, 64, 0))
			before := len(b.bars(p))
			if b.pass(raidLook - 2); len(b.bars(p)) != before {
				b.t.Errorf("the bar changes for somebody at %v blocks before the next look", x)
			}
			if b.pass(1); len(b.bars(p)) != 1-before {
				b.t.Errorf("%d bars for somebody at %v blocks after a look", len(b.bars(p)), x)
			}
		}
	})
}

// TestRaidersWhoLeaveVanish has two raiders far from the only player. The one that has left its raid goes away like any monster.
func TestRaidersWhoLeaveVanish(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p, r := raidHere(b, 1)
		fights := func(x, z float64) *entity.Entity {
			return b.summon("pillager", at(x, 64, z), fmt.Sprintf("{NoAI:1b,CanJoinRaid:1b,RaidId:%d,Wave:1}", r.id))
		}
		stays, leaves := fights(100, 0), fights(0, -119)
		b.until("one leaves", 3*raidLook, func() bool { return len(r.alive) == 1 && entities.RaiderOf(leaves).Raid == 0 })
		b.carry(p, b.land, at(-120, 64, 0))
		if b.pass(5); stays.Removed != entity.Alive || leaves.Removed == entity.Alive {
			b.t.Errorf("the one in the raid is there: %t, the other one: %t", stays.Removed == entity.Alive, leaves.Removed == entity.Alive)
		}
	})
}

func TestRaidersWithoutARaid(t *testing.T) {
	eachVersion(t, func(b *lab) {
		var list []*entity.Entity
		for i, name := range []string{"pillager", "witch", "evoker", "illusioner", "vindicator", "ravager"} {
			e := b.summon(name, at(float64(3*i), 64, 0), "{RaidId:99,Wave:2,NoAI:1b}")
			if x := entities.RaiderOf(e); x == nil || x.Raid != 99 {
				b.t.Fatalf("%s did not load its raid", name)
			}
			list = append(list, e)
		}
		b.unload(list[0])
		b.s.musterRaiders(b.land)
		for i, e := range list {
			want := int32(0)
			if i == 0 {
				want = 99 // the unloaded raider was not part of the muster
			}
			if id := entities.RaiderOf(e).Raid; id != want {
				b.t.Errorf("raider %d has raid %d, want %d", i, id, want)
			}
		}
	})
}

// TestRaidersJoin has beings close by, who hold the time until the next wave up as long as they live.
func TestRaidersJoin(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p, r := raidHere(b, 1)
		b.until("the raid runs", raidLook, func() bool { return r.arena.ready })
		b.until("the look is over", raidLook, func() bool { return b.s.now%raidLook == 1 })
		joins := b.summon("pillager", at(60, 64, 0), "{NoAI:1b,CanJoinRaid:1b,Patrolling:1b,patrol_target:[I;9000,64,0],Health:12f}")
		others := []*entity.Entity{
			b.summon("pillager", at(0, 64, 60), "{NoAI:1b}"),
			b.summon("witch", at(98, 64, 0), "{NoAI:1b,CanJoinRaid:1b}"),
			b.summon("pillager", at(9, 64, 60), "{NoAI:1b,CanJoinRaid:1b}"),
		}
		b.hit(nil, others[2], 100)
		b.pass(raidLook)
		if x := entities.RaiderOf(joins); x.Raid != r.id || x.Wave != 0 || *x.Goal != r.center || !slices.Contains(r.alive, joins) || r.total != 12 || b.bars(p)[0].Value != 1 {
			b.t.Errorf("a pillager close by: %+v in %+v", x, r)
		}
		for _, e := range others {
			if entities.RaiderOf(e).Raid != 0 {
				b.t.Errorf("a being at %v joins", e.Body.Pos)
			}
		}
		rests := r.cooldown
		if b.pass(100); r.cooldown != rests || r.spawned != 0 {
			b.t.Errorf("%d ticks until the first wave, and %d a while ago", r.cooldown, rests)
		}
		if raidKills(b, p, []*entity.Entity{joins}); len(r.heroes) != 1 {
			b.t.Error("no hero")
		}
		if b.pass(1); r.cooldown != rests-1 {
			b.t.Errorf("%d ticks until the first wave instead of %d", r.cooldown, rests-1)
		}
		raidWaits(b, 1)
		total := r.total
		late := b.summon("evoker", at(40, 64, 0), "{NoAI:1b,CanJoinRaid:1b}")
		if b.pass(raidLook); entities.RaiderOf(late).Wave != 1 || r.total != total+24 {
			b.t.Errorf("one who comes later: %+v, %v health and %v before", entities.RaiderOf(late), r.total, total)
		}
	})
}

// restless tells whether raiders give up when they are alone for too long, which they do since 26.3.
func restless(b *lab) bool { return b.data.Version.Data >= 5023 }

// TestRaidersTakeOthersAlong has free raiders who are too far away to join a raid that others at its edge belong to.
func TestRaidersTakeOthersAlong(t *testing.T) {
	eachVersion(t, func(b *lab) {
		raidHere(b, 1)
		still, rooted := "NoAI:1b", `attributes:[{id:"minecraft:movement_speed",base:0d}]`
		free := func(x, z float64) *entity.Entity {
			return b.summon("vindicator", at(x, 64, z), "{CanJoinRaid:1b,"+still+"}")
		}
		older := free(98.5, 0.5)
		for _, x := range []struct{ at, more string }{{"east", rooted}, {"south", still}, {"west", rooted}} {
			way := map[string]geom.Vec3{"east": at(88.5, 64, 0.5), "south": at(0.5, 64, 88.5), "west": at(-88.5, 64, 0.5)}[x.at]
			b.summon("vindicator", way, "{CanJoinRaid:1b,PersistenceRequired:1b,"+x.more+"}")
		}
		b.pass(2*raidLook + 1)
		if n := len(raidMembers(b.land)); n != 4 {
			b.t.Fatalf("%d raiders", n)
		}
		near, idle, far := free(102.5, 0.5), free(0.5, 99.5), free(-106.5, 0.5)
		b.pass(2 * raidLook)
		for what, x := range map[string]struct {
			e    *entity.Entity
			want bool
		}{"10 blocks from a younger raider": {older, true}, "14 blocks from a raider": {near, true}, "11 blocks from one without a will": {idle, false}, "18 blocks from a raider": {far, false}} {
			if joins := entities.RaiderOf(x.e).Raid != 0; joins != x.want {
				b.t.Errorf("somebody %s joins: %t", what, joins)
			}
		}
	})
}

// TestRaidersComeBack has a raider just outside of its raid, which one at its edge calls back again and again until it has walked in.
func TestRaidersComeBack(t *testing.T) {
	eachVersion(t, func(b *lab) {
		_, r := raidHere(b, 1)
		b.pass(2)
		post := func(name string, x float64, more string) *entity.Entity {
			return b.summon(name, at(x, 64, 0), fmt.Sprintf("{CanJoinRaid:1b,PersistenceRequired:1b,RaidId:%d%s}", r.id, more))
		}
		post("evoker", 109, `,attributes:[{id:"minecraft:movement_speed",base:0d}]`)
		e := post("vindicator", 114, "")
		left := false
		b.until("it is back", 1000, func() bool {
			left = left || entities.RaiderOf(e).Raid == 0
			return e.Body.Pos.X < 100
		})
		if b.pass(1); !left || entities.RaiderOf(e).Raid != r.id || r.total != 48 {
			b.t.Errorf("it has left: %t, belongs to %d, the health of all is %v", left, entities.RaiderOf(e).Raid, r.total)
		}
	})
}

// TestRaidersWhoAreAlone gives up those far from the village and from players, who then take part in no raid any more.
func TestRaidersWhoAreAlone(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.difficulty = easy
		p, r := raidHere(b, 1)
		b.carry(p, b.land, at(0.5, 64, 60.5))
		waits := func(x, z float64, more string) *entity.Entity {
			return b.summon("pillager", at(x, 64, z), fmt.Sprintf("{%s,CanJoinRaid:1b,PersistenceRequired:1b,RaidId:%d,Wave:1}", more, r.id))
		}
		still := `NoAI:1b`
		home, seen, alone := waits(8.5, 8.5, still), waits(25.5, 60.5, still), waits(60.5, 0.5, still)
		stuck := waits(60.5, -20.5, `Health:24f,attributes:[{id:"minecraft:movement_speed",base:0d}]`)
		b.until("the raid runs", raidLook, func() bool { return len(r.alive) == 4 })
		for _, c := range []struct {
			e     *entity.Entity
			after int
		}{{stuck, 1400}, {alone, 1800}} { // whoever has no will of its own is alone more slowly
			for int(r.ticks) < c.after+raidLook && entities.RaiderOf(c.e).Raid != 0 {
				b.pass(1)
			}
			if left := entities.RaiderOf(c.e).Raid == 0; left != restless(b) || left && int(r.ticks) < c.after-raidLook {
				b.t.Errorf("it leaves: %t, after %d ticks", left, r.ticks)
			}
		}
		want := 4
		if restless(b) {
			want = 2
		}
		if b.pass(1); len(r.alive) != want || entities.RaiderOf(home).Raid != r.id || entities.RaiderOf(seen).Raid != r.id || r.spawned != 1 {
			b.t.Errorf("%d raiders are left in wave %d", len(r.alive), r.spawned)
		}
		if b.pass(2 * raidLook); (entities.RaiderOf(alone).Raid == 0) != restless(b) {
			b.t.Error("it joins again")
		}
	})
}

// TestRaidersWhoWaitTooLong has many who have not been close to a player for a long time when a raid begins, since some vanish.
func TestRaidersWhoWaitTooLong(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 2.5))
		waits := func(z float64, more string) *entity.Entity {
			return b.summon("pillager", at(60.5, 64, z), "{NoAI:1b,CanJoinRaid:1b"+more+"}")
		}
		stays := waits(20.5, ",PersistenceRequired:1b")
		var old, late []*entity.Entity
		for i := range 40 {
			old = append(old, waits(float64(i%10)+0.5, ""))
		}
		b.pass(150)
		for i := range 40 {
			late = append(late, waits(float64(i%10)+0.5, ""))
		}
		b.pass(raidFresh*3/2 - 100)
		fresh := waits(12.5, "")
		b.village(0, 64, 0)
		b.s.beginRaid(b.land, p, pos(0, 64, 0), 1)
		b.until("one joins", 3*raidLook, func() bool { return entities.RaiderOf(fresh).Raid != 0 })
		if b.pass(raidLook); (entities.RaiderOf(stays).Raid == 0) != restless(b) {
			b.t.Errorf("one who never vanishes joins: %t", entities.RaiderOf(stays).Raid != 0)
		}
		left := 0
		for _, e := range old {
			if e.Removed != entity.Alive {
				continue
			}
			if left++; entities.RaiderOf(e).Raid != 0 {
				b.t.Fatalf("one joins who has been alone for %d ticks", entities.Alone(e))
			}
		}
		if left == 0 {
			b.t.Error("all of them have vanished")
		}
		late = slices.DeleteFunc(late, func(e *entity.Entity) bool { return e.Removed != entity.Alive })
		if len(late) == 0 || slices.ContainsFunc(late, func(e *entity.Entity) bool { return entities.RaiderOf(e).Raid == 0 }) {
			b.t.Errorf("not all of %d join who have been alone for less than %d ticks", len(late), raidFresh)
		}
	})
}

// TestRaidWithoutAWait lets the last raider of a wave leave, and then die.
func TestRaidWithoutAWait(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.difficulty = easy
		p, r := raidHere(b, 1)
		raidWaits(b, 1)
		list := raidMembers(b.land)
		raidKills(b, p, list[1:])
		if b.pass(5); r.cooldown != 0 || r.spawned != 1 {
			b.t.Errorf("%d ticks to wait with a raider", r.cooldown)
		}
		b.until("a look", raidLook, func() bool { return r.ticks%raidLook == 0 })
		stray := func(ticks int, x float64) {
			b.ents.Move(list[0], entities.Place{Level: b.land.Level, Pos: at(x, 64, 0)})
			b.pass(ticks)
		}
		if stray(raidLook-1, 115); r.spawned != 1 || len(r.alive) != 1 {
			b.t.Errorf("wave %d and %d raiders between two looks", r.spawned, len(r.alive))
		}
		if stray(raidLook, 60); r.spawned != 1 || len(r.alive) != 1 || entities.RaiderOf(list[0]).Raid != r.id {
			b.t.Errorf("wave %d and %d raiders after one was away between two looks", r.spawned, len(r.alive))
		}
		if stray(raidLook, 115); r.spawned != 2 || r.cooldown != 0 {
			b.t.Fatalf("wave %d after the last raider has left, %d ticks to wait", r.spawned, r.cooldown)
		}
		left := func() bool { return strings.Contains(raidTitle(b.bars(p)[0]), "raiders_remaining") }
		if had := left(); !had {
			b.t.Error("the bar no longer counts the one who has just left")
		}
		if b.pass(raidLook); left() {
			b.t.Error("the bar still counts one raider, a second after the next wave has come")
		}
		for _, at := range r.places() {
			if far := apart(at, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}); far > 12 {
				b.t.Errorf("the wave comes at %v", at)
			}
		}
		list = raidMembers(b.land)
		raidKills(b, p, list[1:])
		b.until("a look", raidLook, func() bool { return r.ticks%raidLook == 0 })
		other := b.ents.Move(list[0], entities.Place{Level: b.in(nether).Level, Pos: at(0, 64, 0)})
		if b.pass(raidLook - 1); r.spawned != 2 || len(r.alive) != 1 {
			b.t.Errorf("wave %d and %d raiders between two looks", r.spawned, len(r.alive))
		}
		if b.pass(1); r.spawned != 3 || r.cooldown != 0 || entities.RaiderOf(other).Raid != 0 {
			b.t.Errorf("wave %d after the last raider has gone to another land, %d ticks to wait", r.spawned, r.cooldown)
		}
		r.groups = 4
		raidKills(b, p, raidMembers(b.land))
		if b.pass(1); r.spawned != 3 || r.cooldown != raidRest-1 {
			b.t.Errorf("wave %d after the last raider has died, %d ticks to wait", r.spawned, r.cooldown)
		}
	})
}

// TestRaidersWaitWithTheRaid stops a raid for longer than raiders put up with being alone.
func TestRaidersWaitWithTheRaid(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.difficulty = easy
		p, r := raidHere(b, 1)
		home := at(0.5, 64, 60.5)
		b.carry(p, b.land, home)
		e := b.summon("pillager", at(60.5, 64, 0.5), fmt.Sprintf("{NoAI:1b,PersistenceRequired:1b,RaidId:%d,Wave:1}", r.id))
		b.until("the raid runs", raidLook, func() bool { return len(r.alive) == 1 })
		b.inactive[geom.ChunkPos{X: 7, Z: -7}] = true
		b.carry(p, b.in(nether), home)
		b.pass(raidFresh*3/2 + 10)
		clear(b.inactive)
		b.carry(p, b.land, home)
		if b.pass(2 * raidLook); r.spawned != 1 || len(r.alive) != 1 || r.alive[0] != e || entities.RaiderOf(e).Raid != r.id {
			b.t.Errorf("%d raiders in wave %d after the break", len(r.alive), r.spawned)
		}
		if b.pass(raidDull * raidLook); (entities.RaiderOf(e).Raid == 0) != restless(b) {
			b.t.Errorf("it is in raid %d after a long time alone", entities.RaiderOf(e).Raid)
		}
	})
}

func TestRaidAlarmsTheVillage(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.difficulty = easy
		p, r := raidHere(b, 1)
		for i := range 10 {
			b.summon("villager", at(60.5, 64, float64(i)), "{PersistenceRequired:1b}")
		}
		for _, c := range []struct {
			what          string
			begin         func()
			sweat, cheers bool
		}{
			{"while it waits", func() { b.until("the raid runs", raidLook, func() bool { return r.ticks > 0 }) }, true, false},
			{"with raiders", func() {
				raidWaits(b, 1)
				for _, e := range raidMembers(b.land)[1:] {
					b.ents.Erase(e, entities.Erased)
				}
				if err := b.ents.Rewrite(r.alive[0], b.ents.Save(r.alive[0]).PutBool("NoAI", true)); err != nil {
					b.t.Fatal(err)
				}
			}, true, false},
			{"after the victory", func() {
				r.groups = 1
				raidKills(b, p, raidMembers(b.land))
				b.until("victory", 2*raidCalm, func() bool { return r.status == raidWon })
			}, false, true},
		} {
			c.begin()
			b.pass(raidLook + 2)
			b.news = nil
			b.pass(200)
			if sweat, cheers := b.shown("VILLAGER_SWEAT"), len(b.sounds("entity.villager.celebrate")); (sweat > 0) != c.sweat || (cheers > 0) != c.cheers {
				b.t.Errorf("%s villagers sweat %d times and cheer %d times", c.what, sweat, cheers)
			}
		}
	})
}

// TestVillagersWarnOfTheFirstWave has a raider who joins before it. Villagers go on running to the bell and away from it.
func TestVillagersWarnOfTheFirstWave(t *testing.T) {
	eachVersion(t, func(b *lab) {
		_, r := raidHere(b, 1)
		memory := fmt.Sprintf(`{value:{dimension:"%s",pos:[I;0,64,0]}}`, b.land.Dim.Key)
		e := b.summon("villager", at(20.5, 64, 0.5), `{PersistenceRequired:1b,Brain:{memories:{"minecraft:meeting_point":`+memory+`}}}`)
		b.summon("pillager", at(60.5, 64, 0.5), "{NoAI:1b,CanJoinRaid:1b,PersistenceRequired:1b}")
		b.pass(raidLook + 1)
		visits, near := 0, false
		for range 1000 {
			b.pass(1)
			was := near
			if near = apart(e.Body.Pos, at(0.5, 64, 0.5)) < 3; near && !was {
				visits++
			}
		}
		if len(r.alive) != 1 || r.spawned != 0 || visits < 2 {
			b.t.Errorf("%d visits to the bell with %d raiders in wave %d", visits, len(r.alive), r.spawned)
		}
	})
}

// TestRaidWaitsForItsLand takes land and players away. Then no time passes, and nobody is missed.
func TestRaidWaitsForItsLand(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p, r := raidHere(b, 1)
		raidWaits(b, 1)
		gone := func() { b.inactive[geom.ChunkPos{X: 7, Z: -7}] = true }
		ways := map[string][2]func(){
			"chunk": {gone, func() { clear(b.inactive) }},
			"far":   {func() { gone(); b.carry(p, b.land, at(0, 64, 180)) }, func() { clear(b.inactive); b.carry(p, b.land, at(6, 64, 6)) }},
			"other": {func() { gone(); b.carry(p, b.in(nether), at(0, 64, 0)) }, func() { clear(b.inactive); b.carry(p, b.land, at(6, 64, 6)) }},
			"quit": {func() { gone(); b.leave(p) }, func() {
				clear(b.inactive)
				p = b.join("Anna", at(6, 64, 6))
				p.Mode, p.Abilities.Invulnerable = entities.Creative, true
			}},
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

// TestRaidWithoutPlayers goes on where something else keeps the land, and stands still in the tick in which that ends.
func TestRaidWithoutPlayers(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.difficulty = easy
		p, r := raidHere(b, 1)
		b.pass(raidLook)
		b.carry(p, b.land, at(200, 64, 0))
		b.pass(raidLook)
		ticks := r.ticks
		if raidWaits(b, 1); r.ticks <= ticks || b.holds != 0 {
			b.t.Errorf("%d ticks later, with %d holds", r.ticks-ticks, b.holds)
		}
		r.spawned = r.groups
		raidKills(b, p, raidMembers(b.land))
		b.until("victory", raidCalm, func() bool { return r.status == raidWon })
		if p.Effect(b.s.known.hero) != 1 {
			b.t.Error("no hero far away")
		}
		b.until("the end", raidCheers, func() bool { return len(b.land.raids.list) == 0 })
		b.s.beginRaid(b.land, p, pos(0, 64, 0), 1)
		b.pass(raidLook + 5)
		r = raidNow(b)
		ticks = r.ticks
		b.inactive[geom.ChunkPos{X: 7, Z: -7}] = true
		if b.pass(1); r.ticks != ticks || r.arena.ready {
			b.t.Errorf("%d ticks go by without the land", r.ticks-ticks)
		}
	})
}

// TestRaidTimes counts the ticks of a whole raid from the bar on. A wave dies 20 ticks after it has come.
func TestRaidTimes(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.difficulty = easy
		p, r := raidHere(b, 1)
		b.pass(1) // its omen ends
		var got []string
		bar, wave, hero := (*out.BossBar)(nil), int32(0), false
		note := func(what string, tick int) { got = append(got, fmt.Sprint(what, " ", tick)) }
		for tick := range 1700 {
			if tick == 319 || tick == 639 || tick == 959 {
				raidKills(b, p, raidMembers(b.land))
			}
			title := ""
			if bar != nil {
				title = raidTitle(bar)
			}
			b.pass(1)
			switch list := b.bars(p); {
			case bar == nil && len(list) == 1:
				note("bar", tick)
				bar, title = list[0], raidTitle(list[0])
			case bar != nil && len(list) == 0:
				note("gone", tick)
				bar = nil
			}
			if bar != nil && raidTitle(bar) != title && strings.Contains(raidTitle(bar), "victory") {
				note("title", tick)
			}
			if r.spawned != wave {
				wave = r.spawned
				note("wave", tick)
			}
			if now := p.Effect(b.s.known.hero) > 0; now != hero {
				hero = now
				note("hero", tick)
			}
		}
		if want := []string{"bar 0", "wave 299", "wave 619", "wave 939", "hero 998", "title 1018", "gone 1598"}; !slices.Equal(got, want) {
			b.t.Errorf("%v instead of %v", got, want)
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
		b.until("no look in the next ticks", raidLook, func() bool { return b.s.now%raidLook == 5 })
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
	for x, want := range map[int32]int32{0: 3, 26: 1, -30: 2, 140: 1, 145: 1, 146: 0, -155: 2, -156: 0} {
		if r := new(Service).raidNear(l, pos(x, 64, 0)); (r != nil) != (want != 0) || r != nil && r.id != want {
			t.Errorf("at %d raid %+v instead of %d", x, r, want)
		}
	}
}

func TestRaidIndex(t *testing.T) {
	s, l := new(Service), new(land)
	x := &l.raids
	dice := rand.New(rand.NewPCG(42, 11))
	spot := func() geom.BlockPos { return pos(dice.Int32N(1024)-512, dice.Int32N(96), dice.Int32N(1024)-512) }
	check := func() {
		t.Helper()
		for _, r := range x.list {
			if x.find(r.id) != r {
				t.Fatalf("lost raid %d", r.id)
			}
		}
		for range 64 {
			p := spot()
			var want *raid
			best := int32(raidReach * raidReach)
			for _, r := range x.list {
				dx, dy, dz := p.X-r.center.X, p.Y-r.center.Y, p.Z-r.center.Z
				if d := dx*dx + dy*dy + dz*dz; d < best {
					best, want = d, r
				}
			}
			if got := s.raidNear(l, p); got != want {
				t.Fatalf("near %v with %d raids: got %p, want %p", p, len(x.list), got, want)
			}
		}
	}
	for i := range int32(80) {
		x.add(newRaid(i+1, 1, spot()))
		check()
	}
	first, second := x.list[0], x.list[1]
	x.move(first, pos(128, 64, -1200))
	x.move(second, pos(126, 64, -1200))
	if s.raidNear(l, pos(127, 64, -1200)) != first {
		t.Error("two equally distant raids should stay in file order")
	}
	for len(x.list) > 0 {
		r := x.list[dice.IntN(len(x.list))]
		x.move(r, spot())
		check()
		x.remove(r)
		if x.find(r.id) != nil {
			t.Fatalf("kept raid %d", r.id)
		}
		check()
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
			if ids[r.id] || x.find(r.id) != r || r.id > x.next || r.level < 1 || r.level > 5 || r.cooldown < 0 || r.cooldown > raidPause || r.status != ongoing || !(r.total >= 0) {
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
		if b.s.loadRaids(b.land, nil); !nbt.Equal(b.s.saveRaids(b.land), must(nbt.Parse(`{next_id:1,tick:0}`))) {
			b.t.Errorf("the file of a new world is %s", nbt.Format(b.s.saveRaids(b.land)))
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
