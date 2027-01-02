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
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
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
		spells, err := enchant.Load(b.s.env.Items)
		if err != nil {
			b.t.Fatal(err)
		}
		for level, odds := range []float64{1: 0, 2: 0.1, 3: 0.25, 4: 0.5, 5: 0.75} {
			for wave, want := range map[int32][2]int32{1: {0, 1}, 3: {0, 1}, 4: {1, 1}, 5: {1, 1}, 6: {2, 2}, 8: {2, 2}} {
				if level == 0 {
					continue
				}
				r := newRaid(1, int32(level), pos(0, 64, 0))
				r.spawned = wave
				for i, name := range []key.Key{raidPillager, raidVindicator} {
					spell := b.data.ID(enchant.Registry, []key.Key{"minecraft:quick_charge", "minecraft:sharpness"}[i])
					found := 0
					for range tries {
						st := b.s.raidArm(r, name, 1)
						list := spells.On(st)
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
		if st := b.s.raidArm(newRaid(1, 5, pos(0, 64, 0)), raidWitch, 1); !st.Empty() {
			b.t.Errorf("a witch brings %+v", st)
		}
	})
}

// TestRaidArmsOfDatapacks has a file for the axes of early waves, and a broken one for those of late waves.
func TestRaidArmsOfDatapacks(t *testing.T) {
	eachVersion(t, func(b *lab) {
		read := b.data.Files
		defer func() { b.data.Files = read }()
		b.data.Files = func(path string) ([]byte, bool) {
			switch path {
			case "data/minecraft/enchantment_provider/raid/vindicator.json":
				return []byte(`{"type":"minecraft:single","enchantment":"minecraft:efficiency","level":4}`), true
			case "data/minecraft/enchantment_provider/raid/vindicator_post_wave_5.json":
				return []byte(`{"type":"minecraft:single"}`), true
			}
			return read(path)
		}
		var warned []string
		env := b.s.env
		env.Warn = func(format string, args ...any) { warned = append(warned, fmt.Sprintf(format, args...)) }
		s, err := New(env)
		if err != nil {
			b.t.Fatal(err)
		}
		if len(warned) != 1 || !strings.Contains(warned[0], "raid/vindicator_post_wave_5") {
			b.t.Errorf("warnings %q", warned)
		}
		spells, err := enchant.Load(env.Items)
		if err != nil {
			b.t.Fatal(err)
		}
		for wave, want := range map[int32]int32{1: 4, 6: 0} {
			r, most := newRaid(1, 5, pos(0, 64, 0)), int32(0)
			r.spawned = wave
			for range 200 {
				for _, l := range spells.On(s.raidArm(r, raidVindicator, 0)) {
					if b.data.Reg[enchant.Registry].Key(l.ID) != "minecraft:efficiency" {
						b.t.Fatalf("wave %d brings %+v", wave, l)
					}
					most = l.Level
				}
			}
			if most != want {
				b.t.Errorf("axes of wave %d have level %d, want %d", wave, most, want)
			}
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
		b.fill(13, 64, 0, 13, 64+96, 0, "stone")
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
		for x, want := range map[int32]int32{0: 64, 1: 67, 2: 159, 3: 160, 4: 0, 5: 0, 6: 0, 7: 64, 8: 0, 9: 0, 10: 0, 11: 64, 12: 64, 13: 0, 80: 125, 81: 145, -1: 0, 16 * 9: 0} {
			at := b.s.raidSpot(b.land, r, x, 0)
			if (at != nil) != (want != 0) || at != nil && *at != pos(x, want, 0) {
				b.t.Errorf("at %d raiders stand at %v instead of %d", x, at, want)
			}
		}
		for y, want := range map[int32]bool{ground0 + 96: true, ground0 + 97: false} {
			if at := b.s.raidSpot(b.land, newRaid(1, 1, pos(0, y, 0)), 0, 0); (at != nil) != want {
				b.t.Errorf("raiders for a village at %d stand at %v", y, at)
			}
		}
	})
}

func TestRaidSites(t *testing.T) {
	eachVersion(t, func(b *lab) {
		r := newRaid(1, 1, pos(3, 64, -5))
		for _, x := range []struct {
			ticks, stride int32
			away          float64
		}{{0, -1, 7.7}, {20, -1, 0.66}, {40, 0, 6.38}, {119, 0, 27.5}, {120, 1, 34.54}, {200, 1, 62.7}, {220, 2, 69.74}, {299, 2, 90.86}, {300, 3, 97.9}} {
			r.cooldown = x.ticks
			strays := map[[2]int32]bool{}
			for range 400 {
				at := b.s.raidSite(b.land, r, 1)
				if at == nil {
					b.t.Fatal("no place in an empty land")
				}
				found := false
				for i := range int32(9) {
					dx, dz := float64(at.X-3-x.stride*(i%3)), float64(at.Z+5-x.stride*(i/3))
					least := math.Hypot(max(dx, -dx-1, 0), max(dz, -dz-1, 0))
					most := math.Hypot(max(dx+1, -dx), max(dz+1, -dz))
					if least <= x.away+1e-9 && x.away <= most+1e-9 {
						found, strays[[2]int32{i % 3, i / 3}] = true, true
					}
				}
				if !found || at.Y != 64 {
					b.t.Fatalf("%d ticks before a wave it is to come at %v", x.ticks, *at)
				}
			}
			if len(strays) != 9 {
				b.t.Errorf("%d ticks before a wave there are %d places around one", x.ticks, len(strays))
			}
		}
		r.cooldown = raidPause
		if b.s.awaitWave(b.land, r); r.site == nil || r.cooldown != raidPause-1 {
			b.t.Errorf("no search at the begin of the wait, %d ticks before a wave", r.cooldown)
		}
	})
}

// TestRaidWideVillages has houses that nobody can come between without entering the village.
func TestRaidWideVillages(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.village(0, 64, 0)
		build := func(rings ...int32) {
			for _, away := range rings {
				for i := range int32(24) {
					sin, cos := math.Sincos(float64(i) * math.Pi / 12)
					p := pos(int32(math.Round(float64(away)*sin)), 64, int32(math.Round(float64(away)*cos)))
					b.set(p.X, p.Y, p.Z, "composter")
					b.villager(at(0.5, 64, 3.5), p)
				}
			}
		}
		build(17, 34, 51)
		for range 30 {
			r := newRaid(1, 1, pos(0, 64, 0))
			if b.s.awaitWave(b.land, r); r.site == nil || b.s.inVillage(b.land, *r.site, 1) {
				b.t.Fatalf("a wave is to come to %v", r.site)
			}
		}
		build(68, 85, 102)
		for range 30 {
			r := newRaid(1, 1, pos(0, 64, 0))
			for r.site == nil && r.cooldown > 1 {
				b.s.awaitWave(b.land, r)
			}
			if r.site == nil || r.cooldown != 154 || !b.s.inVillage(b.land, *r.site, 1) {
				b.t.Fatalf("a wave is to come to %v, %d ticks before it is due", r.site, r.cooldown)
			}
		}
	})
}

func TestRaidKeepsAPlace(t *testing.T) {
	eachVersion(t, func(b *lab) {
		_, r := raidHere(b, 1)
		b.until("the raid runs", 25, func() bool { return r.ticks > 0 })
		site := pos(25, 64, 0)
		r.site, r.cooldown = &site, 10
		if b.pass(6); r.site != &site {
			b.t.Error("the search goes on with a place at hand")
		}
		b.set(25, 63, 0, "glass")
		if b.until("wave", 11, func() bool { return r.spawned == 1 }); r.site != nil {
			b.t.Error("the next wave comes to the same place")
		}
		if list := r.places(); len(list) != 1 || list[0].X != 25.5 || list[0].Z != 0.5 {
			b.t.Errorf("after somebody has built there the wave comes to %v", list)
		}
		asleep := pos(-40, 64, 0)
		b.inactive[asleep.Chunk()] = true
		other := newRaid(9, 1, pos(0, 64, 0))
		other.site, other.cooldown = &asleep, 101
		if b.s.awaitWave(b.land, other); other.site != nil {
			b.t.Errorf("a wave is to come where nothing runs, at %v", other.site)
		}
	})
}

// TestRaidLastTry has land where a wave that is due needs many tries.
func TestRaidLastTry(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.fill(-12, 63, -12, 12, 63, 12, "glass")
		b.fill(4, 63, -4, 8, 63, 4, "stone")
		b.ears.refuse = only("Spawning")
		r := newRaid(1, 1, pos(0, 64, 0))
		for range 20 {
			r.cooldown, r.site = 0, nil
			if b.s.awaitWave(b.land, r); r.status != ongoing {
				b.t.Fatalf("no place after %d waves", r.spawned)
			}
		}
	})
}

// TestRaidFromAHighRoof has places that are so high that the raiders are too far from the village when they appear.
func TestRaidFromAHighRoof(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.fill(-107, 64+95, -107, 107, 64+95, 107, "stone")
		_, r := raidHere(b, 1)
		b.until("wave 1", 25+raidPause, func() bool { return r.spawned == 1 })
		for _, at := range r.places() {
			if far := apart(at, geom.Vec3{X: 0.5, Y: 64.5, Z: 0.5}); far <= raidLeash {
				b.t.Errorf("the first wave comes at %v, %.1f away", at, far)
			}
		}
		b.until("wave 2", raidLook+1, func() bool { return r.spawned == 2 })
		for _, at := range r.places() {
			if far := math.Hypot(at.X-0.5, at.Z-0.5); far > 12 || at.Y < 160 {
				b.t.Errorf("the second wave comes at %v", at)
			}
		}
		if b.pass(2 * raidLook); r.spawned != 2 || len(r.alive) == 0 {
			b.t.Errorf("%d waves and %d raiders above the village", r.spawned, len(r.alive))
		}
	})
}

func TestRaidWithoutAPlace(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.fill(-107, 63, -107, 107, 63, 107, "glass")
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
		for name, x := range map[string]float64{"Bert": 90, "Cora": 111, "Dora": 3, "Finn": -100} {
			p := b.join(name, at(x, 64, 0.5))
			p.Mode = entities.Creative
			ears[name] = &raidEar{client: p.Client.(*client)}
			p.Client = ears[name]
		}
		b.join("Emil", at(4, 64, 4)).Client = nil
		b.until("the raid runs", 25, func() bool { return r.ticks > 0 })
		site := pos(-40, 64, 0)
		r.site, r.cooldown = &site, 10
		b.until("wave", 11, func() bool { return r.spawned == 1 })
		horns := func(n int, want map[string]float64) {
			b.t.Helper()
			for name, c := range ears {
				x, hears := want[name]
				if !hears {
					if len(c.horns) >= n {
						b.t.Errorf("%s hears horn %d", name, n)
					}
				} else if len(c.horns) != n {
					b.t.Fatalf("%s hears %d horns instead of %d", name, len(c.horns), n)
				} else if horn := c.horns[n-1]; apart(horn.At, at(x, 64, 0.5)) > 1e-6 || horn.Volume != 64 || horn.Seed != ears["Bert"].horns[n-1].Seed {
					b.t.Errorf("%s hears %+v", name, horn)
				}
			}
		}
		horns(1, map[string]float64{"Bert": 77, "Dora": -10, "Finn": -87})
		b.s.blowRaidHorn(b.land, r, at(-37, 154, 0.5))
		horns(2, map[string]float64{"Bert": 77, "Dora": -10, "Finn": -87})
		b.s.blowRaidHorn(b.land, r, at(5, 64, 0.5))
		horns(3, map[string]float64{"Bert": 77, "Dora": 16})
		b.s.blowRaidHorn(b.land, r, at(3, 80, 0.5))
		horns(4, map[string]float64{"Bert": 77, "Dora": 3})
		b.carry(b.people["Dora"], b.in(nether), at(5, 64, 0.5)) // in the middle of a tick
		b.s.blowRaidHorn(b.land, r, at(5, 64, 0.5))
		horns(5, map[string]float64{"Bert": 77})
	})
}
