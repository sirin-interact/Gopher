package encounters

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// raidSpan is the least and the most raiders of a kind in a wave.
type raidSpan [2]int32

// raidTable has pillagers, vindicators, evokers, witches and ravagers of each wave. The last row is the extra wave.
var raidTable = map[uint8][][5]raidSpan{
	easy: {
		{{4, 5}, {0, 1}},
		{{3, 4}, {2, 3}},
		{{3, 4}, {0, 1}, {}, {}, {1, 1}},
		{{3, 4}, {0, 1}, {}, {}, {1, 1}},
	},
	normal: {
		{{4, 5}, {0, 1}},
		{{3, 4}, {2, 3}},
		{{3, 4}, {0, 1}, {}, {0, 1}, {1, 1}},
		{{4, 5}, {1, 2}, {}, {3, 3}},
		{{4, 5}, {4, 5}, {1, 1}, {0, 1}, {1, 1}},
		{{4, 5}, {4, 5}, {1, 1}, {0, 1}, {1, 2}},
	},
	hard: {
		{{4, 6}, {0, 2}},
		{{3, 5}, {2, 4}},
		{{3, 5}, {0, 2}, {}, {0, 1}, {1, 1}},
		{{4, 6}, {1, 3}, {}, {3, 3}},
		{{4, 6}, {4, 6}, {1, 1}, {0, 1}, {1, 1}},
		{{4, 6}, {2, 4}, {1, 1}, {0, 1}},
		{{2, 4}, {5, 7}, {2, 2}, {1, 2}, {2, 2}},
		{{2, 4}, {5, 7}, {2, 2}, {1, 2}, {2, 3}},
	},
}

func raidRiders(difficulty uint8, n int) []key.Key {
	switch {
	case difficulty > easy && n == 5:
		return []key.Key{raidPillager}
	case difficulty == hard && n == 7:
		return []key.Key{raidEvoker, raidVindicator}
	case difficulty == hard && n == 8:
		return []key.Key{raidEvoker, raidVindicator, raidVindicator}
	}
	return nil
}

// TestRaidWaves draws many waves of each kind. All of them stay inside of the table, and reach both of its ends.
func TestRaidWaves(t *testing.T) {
	s := &Service{rand: rand.New(rand.NewPCG(1, 2))}
	for difficulty, rows := range raidTable {
		groups := raidGroups[difficulty]
		if int(groups) != len(rows)-1 {
			t.Fatalf("%d waves at difficulty %d", groups, difficulty)
		}
		for i, row := range rows {
			var least, most [5]int32
			for try := range 500 {
				w := s.nextWave(difficulty, groups, int32(i+1))
				got := [5]int32{w.pillagers, w.vindicators, w.evokers, w.witches, w.ravagers}
				for kind, n := range got {
					if try == 0 || n < least[kind] {
						least[kind] = n
					}
					most[kind] = max(most[kind], n)
				}
				want := raidRiders(difficulty, i+1)
				if riders := w.riders[:min(len(w.riders), int(w.ravagers))]; !slices.Equal(riders, want[:min(len(want), int(w.ravagers))]) {
					t.Fatalf("difficulty %d, wave %d: %v ride on %d ravagers", difficulty, i+1, riders, w.ravagers)
				}
			}
			for kind, span := range row {
				if least[kind] != span[0] || most[kind] != span[1] {
					t.Errorf("difficulty %d, wave %d, kind %d: %d to %d instead of %v", difficulty, i+1, kind, least[kind], most[kind], span)
				}
			}
		}
	}
	for _, x := range [][2]int32{{0, 0}, {-3, 5}, {3, -1}, {90, 77}, {2, 2147483647}} { // whatever a file says
		s.nextWave(normal, x[0], x[1])
	}
}

// TestMoreRaiders has the odds of the raiders that come on top of the table: nobody, one and two are equally likely at hard.
func TestMoreRaiders(t *testing.T) {
	s := &Service{rand: rand.New(rand.NewPCG(1, 2))}
	const tries = 30000
	for difficulty, want := range map[uint8][3]float64{easy: {0.75, 0.25}, normal: {0.5, 0.5}, hard: {1. / 3, 1. / 3, 1. / 3}} {
		var got [3]float64
		for range tries {
			got[s.moreRaiders(difficulty)] += 1. / tries
		}
		for n := range got {
			if math.Abs(got[n]-want[n]) > 0.02 {
				t.Errorf("difficulty %d: %d more in %.3f of the cases instead of %.3f", difficulty, n, got[n], want[n])
			}
		}
	}
}

func TestRaidersAreArmedAndRide(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.difficulty = hard
		_, r := raidHere(b, 2)
		r.spawned, r.groups, r.cooldown, r.started = 6, 7, 1, true
		refused := false
		b.ears.refuse = func(call string) bool {
			first := call == "Boarding vindicator" && !refused
			refused = refused || first
			return first
		}
		b.until("wave 7", 25, func() bool { return r.spawned == 7 })
		arms := map[string]string{"pillager": "minecraft:crossbow", "vindicator": "minecraft:iron_axe"}
		captains := 0
		for _, name := range []string{"pillager", "vindicator", "evoker", "witch", "ravager"} {
			if len(b.all(name)) == 0 {
				b.t.Errorf("no %s", name)
			}
			for _, e := range b.all(name) {
				c := b.ents.Save(e)
				worn, _ := c.Compound("equipment")
				hand, _ := worn.Compound("mainhand")
				if arm, _ := hand.String("id"); arm != arms[name] {
					b.t.Errorf("a %s holds %q", name, arm)
				}
				id, _ := c.Int32("RaidId")
				wave, _ := c.Int32("Wave")
				stays, _ := c.Bool("PersistenceRequired")
				if joins, _ := c.Bool("CanJoinRaid"); id != r.id || wave != 7 || !joins || stays {
					b.t.Errorf("a %s is saved as %s", name, nbt.Format(c))
				}
				leads, _ := c.Bool("PatrolLeader")
				marches, _ := c.Bool("Patrolling")
				head, _ := worn.Compound("head")
				chances, _ := c.Compound("drop_chances")
				surely, _ := chances.Float64("head")
				if is := e == r.alive[0]; leads != is || marches != is || (head != nil) != is || is && (name != "vindicator" || surely != 2) {
					b.t.Errorf("a %s that leads: %t, saved as %s", name, leads, nbt.Format(c))
				}
				if leads {
					captains++
				}
			}
		}
		if list := r.places(); len(list) != 1 || list[0].Y != 65 || captains != 1 {
			b.t.Errorf("a wave with %d captains appears at %v", captains, list)
		}
		var riders []string
		for _, beast := range b.all("ravager") {
			for _, id := range beast.Riders {
				riders = append(riders, string(b.types.Info(b.land.ents.ByID(id).Type).Key))
			}
		}
		if !slices.Equal(riders, []string{"minecraft:evoker"}) || !refused {
			b.t.Errorf("%v ride, a refusal: %t", riders, refused)
		}
	})
}

// TestRaidCaptain has plugins that object to some of the raiders. The first one who comes leads.
func TestRaidCaptain(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.difficulty = hard
		_, r := raidHere(b, 1)
		for wave, name := range map[int32]string{2: "vindicator", 3: "pillager", 4: "witch", 5: "evoker"} {
			b.ears.refuse = map[int32]func(string) bool{
				3: only("Spawning vindicator", "Spawning evoker"), 4: only("Spawning vindicator", "Spawning evoker", "Spawning pillager"), 5: only("Spawning vindicator"),
			}[wave]
			r.groups, r.spawned, r.cooldown = 7, wave-1, 1
			b.until("wave", raidLook+1, func() bool { return r.spawned == wave })
			for i, e := range r.alive {
				if entities.RaiderOf(e).Leads != (i == 0) || i == 0 && string(b.types.Info(e.Type).Key) != "minecraft:"+name {
					b.t.Errorf("raider %d of wave %d is a %s and leads: %t", i, wave, b.types.Info(e.Type).Key, entities.RaiderOf(e).Leads)
				}
			}
			b.pass(1)
			if x := entities.RaiderOf(r.alive[1]); !x.Led {
				b.t.Error("the others do not know of their captain")
			}
			raidKills(b, nil, r.alive[:1])
			b.pass(1)
			if x := entities.RaiderOf(r.alive[0]); x.Led {
				b.t.Error("the others wait for a dead captain")
			}
			for _, e := range raidMembers(b.land) {
				b.ents.Erase(e, entities.Erased)
			}
		}
	})
}

// TestRaidArms counts the enchanted weapons of many raiders by the level of the raid and by the wave.
func TestRaidArms(t *testing.T) {
	eachVersion(t, func(b *lab) {
		const tries = 2000
		for level, odds := range []float64{1: 0, 2: 0.1, 3: 0.25, 4: 0.5, 5: 0.75} {
			for wave, want := range map[int32][2]int32{1: {0, 1}, 3: {0, 1}, 4: {1, 1}, 5: {1, 1}, 6: {2, 2}, 8: {2, 2}} {
				if level == 0 {
					continue
				}
				r := newRaid(1, int32(level), pos(0, 64, 0))
				r.spawned = wave
				for i, name := range []key.Key{raidPillager, raidVindicator} {
					spell := []registry.ID{b.s.known.quickCharge, b.s.known.sharpness}[i]
					found := 0
					for range tries {
						st := b.s.raidArm(r, name)
						list := b.s.spells.On(st)
						if name == raidVindicator && st.Item != b.s.known.ironAxe || len(list) == 0 && name == raidPillager && !st.Empty() {
							b.t.Fatalf("a %s of a raid of level %d brings %+v", name, level, st)
						}
						if len(list) == 0 {
							continue
						}
						if found++; len(list) != 1 || list[0] != (enchant.Level{ID: spell, Level: want[i]}) {
							b.t.Fatalf("a %s in wave %d of a raid of level %d has %+v", name, wave, level, list)
						}
					}
					expected := odds * tries
					if want[i] == 0 {
						expected = 0
					}
					if math.Abs(float64(found)-expected) > expected/4 {
						b.t.Errorf("%d of %d %ss in wave %d of a raid of level %d are enchanted", found, tries, name, wave, level)
					}
				}
			}
		}
		if st := b.s.raidArm(newRaid(1, 5, pos(0, 64, 0)), raidWitch); !st.Empty() {
			b.t.Errorf("a witch brings %+v", st)
		}
		b.s.known.sharpness = registry.None
		if st := b.s.raidArm(newRaid(1, 5, pos(0, 64, 0)), raidVindicator); !st.Empty() {
			b.t.Errorf("without the enchantment a vindicator brings %+v", st)
		}
	})
}

// places returns the different places of the raiders that do not ride.
func (r *raid) places() (list []geom.Vec3) {
	for _, e := range r.alive {
		if e.Vehicle == 0 && !slices.Contains(list, e.Body.Pos) {
			list = append(list, e.Body.Pos)
		}
	}
	return list
}

func TestRaidSpots(t *testing.T) {
	eachVersion(t, func(b *lab) {
		r := newRaid(1, 1, pos(0, 64, 0))
		b.fill(1, 64, 0, 1, 66, 0, "stone")
		b.fill(2, 64, 0, 2, 64+94, 0, "stone")
		b.fill(3, 64, 0, 3, 64+95, 0, "stone")
		b.set(4, 63, 0, "glass")
		b.set(5, 64, 0, "water")
		b.set(6, 67, 0, "oak_leaves[persistent=true]")
		b.set(7, 64, 0, "short_grass")
		b.fill(8, -64, 0, 8, 63, 0, "air")
		b.set(9, 64, 0, "scaffolding")
		b.set(10, 64, 0, "oak_leaves[persistent=true]")
		b.set(11, 64, 0, "white_carpet")
		b.set(12, 64, 0, "snow[layers=1]")
		b.fill(80, 64, 0, 80, 64+60, 0, "stone")
		b.fill(81, 64, 0, 81, 64+80, 0, "stone")
		b.inactive[geom.ChunkPos{X: -1}] = true
		for x, want := range map[int32]int32{0: 64, 1: 67, 2: 159, 3: 0, 4: 0, 5: 0, 6: 0, 7: 64, 8: 0, 9: 0, 10: 0, 11: 64, 12: 64, 80: 125, 81: 0, -1: 0, 16 * 9: 0} {
			at := b.s.raidSpot(b.land, r, x, 0)
			if (at != nil) != (want != 0) || at != nil && *at != pos(x, want, 0) {
				b.t.Errorf("at %d raiders stand at %v instead of %d", x, at, want)
			}
		}
		for y, want := range map[int32]bool{ground0 + 95: true, ground0 + 96: false} {
			if at := b.s.raidSpot(b.land, newRaid(1, 1, pos(0, y, 0)), 0, 0); (at != nil) != want {
				b.t.Errorf("raiders for a village at %d stand at %v", y, at)
			}
		}
	})
}

func TestRaidSites(t *testing.T) {
	eachVersion(t, func(b *lab) {
		r := newRaid(1, 1, pos(3, 64, -5))
		for i := range 400 {
			r.cooldown = []int32{0, 50, 150, 299}[i%4]
			least, most := []float64{0, 20, 34, 71.7}[i%4], []float64{20, 32.7, 58, 95.7}[i%4]
			at := b.s.raidSite(b.land, r, 1)
			if at == nil {
				b.t.Fatal("no place in an empty land")
			}
			away := apart(geom.Vec3{X: float64(at.X), Z: float64(at.Z)}, geom.Vec3{X: 3, Z: -5})
			if away < least-1 || away > most+1 || at.Y != 64 {
				b.t.Fatalf("%d ticks before a wave it is to come at %v, %.1f away", r.cooldown, *at, away)
			}
		}
		for r.cooldown = raidPause; r.site == nil; {
			b.s.awaitWave(b.land, r)
		}
		if r.cooldown != raidPause-raidSearch {
			b.t.Errorf("a search %d ticks before a wave", r.cooldown)
		}
		b.village(3, 64, -5)
		b.land.claims = claims{}
		r.cooldown = 50
		for range 300 {
			if at := b.s.raidSite(b.land, r, raidTries); at != nil && b.s.inVillage(b.land, *at, 1) {
				b.t.Fatalf("a wave is to come into the village, at %v", *at)
			}
		}
	})
}

// TestRaidOutsideOfWideVillages has houses that nobody can come between without entering the village.
func TestRaidOutsideOfWideVillages(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.village(0, 64, 0)
		for _, away := range []int32{17, 34, 51} {
			for i := range int32(16) {
				sin, cos := math.Sincos(float64(i) * math.Pi / 8)
				p := pos(int32(math.Round(float64(away)*sin)), 64, int32(math.Round(float64(away)*cos)))
				b.set(p.X, p.Y, p.Z, "composter")
				b.villager(at(0.5, 64, 3.5), p)
			}
		}
		for range 30 {
			r := newRaid(1, 1, pos(0, 64, 0))
			for r.site == nil && r.cooldown > 1 {
				b.s.awaitWave(b.land, r)
			}
			if r.site == nil || b.s.inVillage(b.land, *r.site, 1) {
				b.t.Fatalf("a wave is to come to %v, %d ticks before it is due", r.site, r.cooldown)
			}
		}
	})
}

func TestRaidFindsAnotherPlace(t *testing.T) {
	eachVersion(t, func(b *lab) {
		_, r := raidHere(b, 1)
		b.until("the raid runs", 25, func() bool { return r.ticks > 0 })
		site := pos(25, 64, 0)
		r.site, r.cooldown = &site, 10
		if b.pass(6); r.site != &site {
			b.t.Error("the search goes on with a place at hand")
		}
		b.set(25, 64, 0, "glass")
		if b.until("wave", 11, func() bool { return r.spawned == 1 }); r.site != nil {
			b.t.Error("the next wave comes to the same place")
		}
		for _, at := range r.places() {
			if at.X == 25.5 && at.Z == 0.5 {
				b.t.Errorf("raiders appear in a block, at %v", at)
			}
		}
	})
}

// TestRaidLastTry has land where a wave that is due needs many tries.
func TestRaidLastTry(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.fill(-46, 63, -46, 46, 63, 46, "glass")
		b.fill(-1, 63, -1, 1, 63, 1, "stone")
		b.ears.refuse = only("Spawning")
		r := newRaid(1, 1, pos(0, 64, 0))
		for range 20 {
			r.cooldown, r.site = 1, nil
			if b.s.awaitWave(b.land, r); r.status != ongoing {
				b.t.Fatalf("no place after %d waves", r.spawned)
			}
		}
	})
}

func TestRaidWithoutAPlace(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.fill(-98, 63, -98, 98, 63, 98, "glass")
		p, r := raidHere(b, 1)
		b.until("the raid gives up", 25+raidPause, func() bool { return len(b.land.raids.list) == 0 })
		if r.spawned != 0 || r.status != raidStopped || len(b.bars(p)) != 0 || b.holds != 0 || b.ears.count("Afflicting") != 0 {
			b.t.Errorf("%d waves, %s, %d bars", r.spawned, r.status, len(b.bars(p)))
		}
	})
}

// raidEar is a client that remembers horns.
type raidEar struct {
	*client
	horns []out.Sound
}

func (c *raidEar) Send(m out.Message) {
	if x, ok := m.(*out.Sound); ok && x.Name == "minecraft:event.raid.horn" {
		c.horns = append(c.horns, *x)
	}
	c.client.Send(m)
}

func TestRaidHorns(t *testing.T) {
	eachVersion(t, func(b *lab) {
		_, r := raidHere(b, 1)
		ears := map[string]*raidEar{}
		for name, x := range map[string]float64{"Bert": 90, "Cora": 111, "Dora": 3} {
			p := b.join(name, at(x, 64, 0.5))
			p.Mode = entities.Creative
			ears[name] = &raidEar{client: p.Client.(*client)}
			p.Client = ears[name]
		}
		b.join("Emil", at(4, 64, 4)).Client = nil
		b.until("wave", 25+raidPause, func() bool { return r.spawned == 1 })
		wave := r.places()[0]
		for name, c := range ears {
			if name == "Cora" {
				if len(c.horns) != 0 {
					b.t.Error("somebody far away hears the horn")
				}
				continue
			}
			if len(c.horns) != 1 {
				b.t.Fatalf("%s hears %d horns", name, len(c.horns))
			}
			ear, horn := b.people[name].Body.Pos, c.horns[0].At
			far := apart(ear, wave)
			if d := apart(ear, horn); d > raidHornAway+1e-6 || far > raidHornAway && d < raidHornAway-1e-6 || apart(horn, wave) > max(far-raidHornAway, 0)+1e-6 {
				b.t.Errorf("%s at %v hears the wave at %v from %v", name, ear, wave, horn)
			}
		}
		dora, beside := ears["Dora"], at(5, 64, 0.5)
		if b.s.blowRaidHorn(b.land, r, beside); len(dora.horns) != 2 || dora.horns[1].At != beside {
			b.t.Errorf("horns next to a wave: %+v", dora.horns)
		}
		b.carry(b.people["Dora"], b.in(nether), beside) // in the middle of a tick
		if b.s.blowRaidHorn(b.land, r, beside); len(dora.horns) != 2 {
			b.t.Error("a horn in another land")
		}
	})
}
