package entities

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/spin"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// farmLab runs a test on a meadow of every version.
func farmLab(t *testing.T, run func(t *testing.T, b *lab)) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) { run(t, newPackLab(t, v, &testSky{})) })
	}
}

// farmLand gives a lab a world of chunks with grass at the height of 64.
func (b *lab) farmLand(radius int32) world.Slots { return b.landOf("minecraft:overworld", 0, radius) }

// landOf is farmLand for any dimension.
func (b *lab) landOf(name key.Key, index int16, radius int32) world.Slots {
	b.t.Helper()
	arena, err := offheap.New[world.Class, world.Ref](64<<20, nil)
	if err != nil {
		b.t.Fatal(err)
	}
	b.t.Cleanup(func() { arena.Close() })
	states, err := world.NewStates(b.data)
	if err != nil {
		b.t.Fatal(err)
	}
	dim := &world.Dimension{Key: name, Type: b.data.ID("minecraft:dimension_type", name), MinY: -64, Sections: 24, SkyLight: name == "minecraft:overworld"}
	if err := dim.Bind(arena, states); err != nil {
		b.t.Fatal(err)
	}
	w := world.New(dim)
	for x := -radius; x < radius; x++ {
		for z := -radius; z < radius; z++ {
			if err := w.Add(dim.NewColumn(geom.ChunkPos{X: x, Z: z})); err != nil {
				b.t.Fatal(err)
			}
		}
	}
	b.level = &tick.Level{Index: index, Dim: dim, Blocks: w}
	b.AddLevel(b.level)
	b.landArrives()
	side := radius * 16
	b.place(-side, 63, -side, side-1, 63, side-1, "grass_block")
	b.light(64)
	return arena
}

// farmCrowd fills a meadow with everything that these animals care about, and makes all of them busy.
func (b *lab) farmCrowd(n int, side float64) {
	r := rand.New(rand.NewPCG(5, 5))
	at := func() geom.Vec3 {
		return geom.Vec3{X: (r.Float64()*2 - 1) * side, Y: 64, Z: (r.Float64()*2 - 1) * side}
	}
	for i := range 6 {
		p, _ := b.join(fmt.Sprint("Player", i), at().X, 64, at().Z)
		p.SetFlag(b.known.flags, flagSprinting, i%3 == 0)
		b.hold(p, []string{"carrot", "bamboo", "wheat"}[i%3], 1)
	}
	for range 20 {
		p := blockAt(at())
		b.place(p.X, 64, p.Z, p.X, 65, p.Z, "stone")
		p = blockAt(at())
		b.place(p.X, 63, p.Z, p.X, 63, p.Z, "farmland")
		b.place(p.X, 64, p.Z, p.X, 64, p.Z, "carrots[age=7]")
	}
	kinds := []string{
		"rabbit", "goat", "armadillo", "polar_bear", "panda", "sniffer", "mooshroom",
		"rabbit", "goat", "armadillo", "zombie", "spider", "fox", "wolf",
	}
	for i := range n {
		e := b.Spawn(b.level, b.Types.ID(key.MC(kinds[i%len(kinds)])), at(), Summoned)
		m := e.Logic.(*Mob)
		if m.Stays = true; i%5 == 0 {
			b.SetGrowth(e, -childhood)
		}
		switch x := m.Nature.(type) {
		case *Rabbit:
			if i%11 == 0 {
				e.Extra.Put(rabbitCoat, rabbitKiller)
				b.present(e, m)
			}
		case *Goat:
			x.leaps, x.rams = r.Int32N(200), r.Int32N(200)
		case *Sniffer:
			x.wait = r.Int32N(100)
		}
		if i%4 == 0 {
			b.DropItem(b.level, at(), geom.Vec3{}, b.stack("bamboo", 1), 0)
		}
	}
}

var addresses = regexp.MustCompile(`0x[0-9a-f]+`)

// TestFarmOnAnyNumberOfWorkers runs the same crowd in the real engine and compares everything about every being.
func TestFarmOnAnyNumberOfWorkers(t *testing.T) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			var want string
			for _, workers := range []int{1, 4} {
				b := newPackLab(t, v, &testSky{})
				slots := b.farmLand(3)
				pool := work.NewPool(workers)
				defer pool.Close()
				var skipped atomic.Int64
				now := func() time.Duration { return clock.Now() + time.Duration(skipped.Load()) }
				e := tick.New(tick.Options{
					Clock: tick.Clock{Now: now, Pause: func() { spin.Pause(1) }}, Pool: pool, Plugins: &fake.Plugins{}, Slots: slots,
					Online: func() int { return 1 }, Log: testLog{t},
				})
				e.AddLevel(b.level)
				b.Install(e, workers)
				b.farmCrowd(140, 30)
				b.habitats = nil
				done, busy, got := 0, map[string]bool{}, ""
				e.AddEnd(system{"count", func(*tick.Tick) {
					skipped.Add(int64(tick.Period))
					b.farmLooks(busy)
					if done++; done == 400 {
						got = b.hash()
						for _, e := range slices.SortedFunc(b.level.Ents.(*entity.Index).All(), func(x, y *entity.Entity) int { return int(x.ID - y.ID) }) {
							if m, ok := e.Logic.(*Mob); ok {
								got += fmt.Sprintf("\n%d %s", e.ID, addresses.ReplaceAllString(fmt.Sprintf("%+v", m.Nature), ""))
							}
						}
						e.Stop("done")
					}
				}})
				if err := e.Run(context.Background()); err != nil {
					t.Fatal(err)
				}
				if want == "" {
					want = got
				}
				equal(t, "the same on more workers", got == want, true)
				equal(t, "what they did", len(busy), 5)
			}
		})
	}
}

// farmLooks notes who does something of its own.
func (b *lab) farmLooks(busy map[string]bool) {
	for e := range b.level.Ents.(*entity.Index).All() {
		m, ok := e.Logic.(*Mob)
		if !ok {
			continue
		}
		switch x := m.Nature.(type) {
		case *Goat:
			busy["goat leaps"] = busy["goat leaps"] || x.phase == goatFlies
			busy["goat rams"] = busy["goat rams"] || x.phase == goatRuns
		case *Armadillo:
			busy["armadillo"] = busy["armadillo"] || x.rolled()
		case *Sniffer:
			busy["sniffer"] = busy["sniffer"] || x.state >= snifferSniffs
		case *PolarBear:
			busy["bear"] = busy["bear"] || x.rears
		}
	}
	for what, did := range busy {
		if !did {
			delete(busy, what)
		}
	}
}

func TestFarmDoesNotAllocate(t *testing.T) {
	b := newPackLab(t, versions[len(versions)-1], &testSky{})
	b.farmLand(3)
	b.farmCrowd(140, 30)
	b.habitats = nil
	m := motion{b.Entities}
	tk := &tick.Tick{Levels: []*tick.Level{b.level}}
	b.pass(400)
	var chunks []geom.ChunkPos
	for x := range int32(6) {
		for z := range int32(6) {
			chunks = append(chunks, geom.ChunkPos{X: x - 3, Z: z - 3})
		}
	}
	var intents []tick.Intent
	round := func() {
		intents = m.Compute(tk, 0, tick.RegionKey{}, chunks, intents[:0])
		for i := range intents {
			if in := &intents[i]; in.Kind == tick.MoveEntity && !b.applyMove(tk, b.level, in) {
				b.commitMove(tk, b.level, in)
			}
		}
		for e := range b.level.Ents.(*entity.Index).All() {
			if m, ok := e.Logic.(*Mob); ok {
				m.deeds = m.deeds[:0]
			}
		}
	}
	for range 200 {
		round()
	}
	if n := testing.AllocsPerRun(300, round); n != 0 {
		t.Errorf("%v allocations per tick", n)
	}
}

func (b *lab) farmHit(p *Player, e *entity.Entity, amount float32) bool {
	return b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, amount)
}

func (b *lab) farmHeard(name key.Key) (n int) {
	for _, m := range b.audience.near {
		if x, ok := m.(*out.Sound); ok && x.Name == name {
			n++
		}
	}
	return n
}

func (b *lab) farmShown(name string) (n int) {
	for _, m := range b.audience.watchers {
		if x, ok := m.(*out.EntityStatus); ok && x.Code == b.data.EntityEvents[name] {
			n++
		}
	}
	return n
}

// farmShare checks how many of so many tries came out in one way.
func farmShare(t *testing.T, what string, n, of int, want float64) {
	t.Helper()
	if got, slack := float64(n)/float64(of), 5*math.Sqrt(want*(1-want)/float64(of)); math.Abs(got-want) > slack {
		t.Errorf("%s: %.4f, want %.4f", what, got, want)
	}
}

func TestFarmOfEveryVersion(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 20.5, 64, 0.5)
		for name, sounds := range map[string][]string{
			"rabbit": nil, "goat": {"eat", "milk", "long_jump", "prepare_ram", "ram_impact"},
			"armadillo":  {"eat", "roll", "land", "peek", "unroll_start", "unroll_finish", "scute_drop", "brush", "hurt_reduced"},
			"polar_bear": {"warning", "ambient_baby"}, "mooshroom": nil,
			"panda":   {"eat", "bite", "pre_sneeze", "sneeze", "cant_breed", "aggressive_ambient", "worried_ambient"},
			"sniffer": {"eat", "scenting", "sniffing", "searching", "digging_stop", "happy", "drop_seed"},
		} {
			for _, young := range []bool{false, true} {
				e := b.Spawn(b.level, b.Types.ID(key.MC(name)), geom.Vec3{X: 1.5, Y: 64, Z: 1.5}, Summoned)
				m := e.Logic.(*Mob)
				if m.kind.diet != "" && len(m.kind.food) == 0 {
					t.Errorf("%s has no food", name)
				}
				if young {
					b.SetGrowth(e, -childhood)
				}
				for _, sound := range append([]string{"ambient", "hurt", "death"}, sounds...) {
					b.audience.near = nil
					b.call(e, sound)
					if x, ok := last[*out.Sound](b.audience.near); !ok || x.ID == registry.None {
						t.Errorf("no sound %s for %s: %v", sound, name, x)
					}
				}
				b.pass(30)
				b.again(e)
				m.pause = 0
				points := p.XP.Total
				_, before := b.things()
				b.farmHit(p, e, 1000)
				_, after := b.things()
				if got := after - before + p.XP.Total - points; young && got != 0 || !young && (got < 1 || got > 3) {
					t.Errorf("a %s, young: %v, gave %d points", name, young, got)
				}
			}
		}
	})
}

// farmPack returns some beings that appear together, side by side.
func (b *lab) farmPack(name string, why Reason, lot float64, size int) []*entity.Entity {
	pack := make([]*entity.Entity, size)
	for i := range pack {
		pack[i] = b.newMob(b.Types.ID(key.MC(name)), geom.Vec3{X: 0.5 + float64(i), Y: 64, Z: 0.5})
		b.finishOneOf(pack[i], b.level, why, lot)
	}
	return pack
}

func TestFarmBabies(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		const births = 5000
		for _, name := range []string{"goat", "armadillo", "mooshroom", "panda", "cow", "sheep", "chicken", "pig"} {
			for why, share := range map[Reason]float64{Naturally: 0.05, Summoned: 0} {
				babies := 0
				for i := range births {
					for n, e := range b.farmPack(name, why, float64(i)/births, 2) {
						if !e.Logic.(*Mob).Baby() {
							continue
						}
						if babies++; n == 0 {
							t.Fatalf("the first %s of a group is a baby", name)
						}
					}
				}
				farmShare(t, fmt.Sprint("babies of ", name, " ", why), babies, births, share)
			}
		}
		for name, grown := range map[string]int{"rabbit": 1, "polar_bear": 1, "fox": 2, "wolf": 8} {
			for _, why := range []Reason{Naturally, Summoned, Naturally} {
				for n, e := range b.farmPack(name, why, 0.5, 8) {
					equal(t, fmt.Sprintf("number %d of a group of %s is a baby", n, name), e.Logic.(*Mob).Baby(), n >= grown && why == Naturally)
				}
				b.farmPack(name, Naturally, 0.7, 1)
			}
			for range 5 {
				equal(t, "one that appears alone is a baby", b.farmPack(name, Naturally, alone, 1)[0].Logic.(*Mob).Baby(), false)
			}
		}
	})
}

// TestFarmVoices checks which sounds have the same pitch every time, and that clients make the quiet ones quiet by themselves.
func TestFarmVoices(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		type act func(s *Entities, e *entity.Entity, m *Mob, d *deed)
		cries := func(sound string) act {
			return func(s *Entities, e *entity.Entity, _ *Mob, _ *deed) { s.call(e, sound) }
		}
		for _, c := range []struct {
			kind, sound string
			do          act
			n           int
			old, young  float32 // pitch, or 0 for one that changes
		}{
			{"goat", "prepare_ram", goatWarns, 0, 0, 0},
			{"armadillo", "roll", armadilloTurns, int(armadilloRolling), 0, 0},
			{"armadillo", "land", armadilloTurns, int(armadilloScared), 1, 1},
			{"armadillo", "unroll_start", armadilloTurns, int(armadilloUnrolling), 1, 1},
			{"armadillo", "unroll_finish", armadilloTurns, int(armadilloIdle), 0, 0},
			{"panda", "pre_sneeze", pandaTickled, 0, 1, 1},
			{"panda", "sneeze", pandaBlasts, 0, 1, 1},
			{"panda", "cant_breed", pandaRefuses, 0, 1, 1},
			{"panda", "bite", func(s *Entities, e *entity.Entity, m *Mob, _ *deed) { pandaStops(s, e, m, nil) }, 0, 1, 1},
			{"panda", "hurt", cries("hurt"), 0, 0, 0},
			{"panda", "death", cries("death"), 0, 0, 0},
			{"rabbit", "ambient", cries("ambient"), 0, 0, 0},
			{"rabbit", "hurt", cries("hurt"), 0, 0, 0},
			{"rabbit", "death", cries("death"), 0, 0, 0},
			{"sniffer", "scenting", snifferTurns, int(snifferScents), 1, 1.3},
			{"sniffer", "sniffing", snifferTurns, int(snifferSniffs), 1, 1},
			{"sniffer", "digging_stop", snifferTurns, int(snifferRises), 1, 1},
			{"sniffer", "happy", snifferTurns, int(snifferHappy), 1, 1},
			{"sniffer", "drop_seed", snifferFinds, 0, 1, 1},
		} {
			for growth, pitch := range map[int32]float32{0: c.old, -childhood: c.young} {
				e, m := b.put(c.kind, 0.5, 64, 0.5)
				b.SetGrowth(e, growth)
				low, high := float32(9), float32(0)
				for range 20 {
					b.audience.near = nil
					c.do(b.Entities, e, m, &deed{n: float32(c.n)})
					x, ok := last[*out.Sound](b.audience.near)
					if !ok || x.Name != key.Key("minecraft:entity."+c.kind+"."+c.sound) || x.Volume != 1 {
						t.Fatalf("%s of a %s: %+v", c.sound, c.kind, x)
					}
					low, high = min(low, x.Pitch), max(high, x.Pitch)
				}
				usual := float32(1)
				if growth != 0 {
					usual = 1.5
				}
				if pitch > 0 && (low != pitch || high != pitch) || pitch == 0 && (low < usual-0.21 || high > usual+0.21 || low == high) {
					t.Errorf("%s of a %s with a growth of %d has pitches from %.2f to %.2f", c.sound, c.kind, growth, low, high)
				}
				b.exit(e, entity.Discarded)
			}
		}
	})
}

// TestFarmRoams leaves animals alone. Those with a brain go on walking about, and before 26.3 also those that never vanish.
func TestFarmRoams(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			kind         string
			stays, roams bool
		}{
			{"goat", false, true}, {"armadillo", false, true}, {"sniffer", false, true}, {"cow", false, false}, {"rabbit", false, false},
			{"polar_bear", false, false}, {"cow", true, b.data.Version.Data < staysRest}, {"goat", true, true},
		} {
			e, m := b.put(c.kind, 0.5, 64, 0.5)
			m.Stays = c.stays
			switch x := m.Nature.(type) {
			case *Goat:
				x.leaps, x.rams = farmNever, farmNever
			case *Sniffer:
				x.wait = farmNever
			}
			m.mind.idle = 100
			at, went := e.Body.Pos, false
			for range 3000 {
				b.pass(1)
				went = went || math.Hypot(e.Body.Pos.X-at.X, e.Body.Pos.Z-at.Z) > 1
			}
			equal(t, fmt.Sprintf("a %s walks about without players, persistent: %v", c.kind, c.stays), went, c.roams)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestFarmAgesJump changes the ages of animals, as plugins may, which must not keep them from anything.
func TestFarmAgesJump(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 24.5, 64, 0.5)
		for _, kind := range []string{"goat", "armadillo", "sniffer", "rabbit"} {
			e, m := b.put(kind, 0.5, 64, 0.5)
			switch x := m.Nature.(type) {
			case *Goat:
				x.leaps, x.rams = farmNever, farmNever
			case *Sniffer:
				x.wait = farmNever
			}
			for _, age := range []int32{100000, 1, math.MaxInt32 - 5000, 1} {
				b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: e.Body.Pos.X + 24, Y: 64, Z: e.Body.Pos.Z}}) // or a rabbit stays where it is
				b.until("a "+kind+" is on its way", 2000, func() bool { return m.mind.at < len(m.mind.way) })
				e.Age = age
				went := 0.0
				for range 2000 {
					was := e.Body.Pos
					b.pass(1)
					went += math.Hypot(e.Body.Pos.X-was.X, e.Body.Pos.Z-was.Z)
				}
				if went < 8 {
					t.Errorf("a %s of the age %d walks %.1f blocks", kind, age, went)
				}
			}
			if x, ok := m.Nature.(*Rabbit); ok && (x.raid < 1 || x.raid > 2*rabbitRaids) {
				t.Errorf("it looks for carrots in %d ticks", x.raid)
			}
			b.exit(e, entity.Discarded)
		}
		lazy, _, x := b.farmPanda(pandaLazy, pandaLazy, 0.5, 64, 0.5)
		lazy.Age = 100000
		b.until("it lies down", 5000, func() bool { return x.does == pandaLies })
		b.until("it gets up", 40000, func() bool { return x.does == pandaNothing })
		lazy.Age = 1
		b.until("it lies down again", 5000, func() bool { return x.does == pandaLies })
	})
}

// TestFarmMeals feeds babies, which grow in steps of whole seconds.
func TestFarmMeals(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for kind, food := range map[string]string{"cow": "wheat", "axolotl": "tropical_fish_bucket", "dolphin": "cod", "nautilus": "pufferfish", "tadpole": "slime_ball"} {
			for growth, want := range map[int32]int32{-24000: -21600, -1999: -1819, -400: -360, -399: -379, -200: -180, -199: -199, -1: -1} {
				e, m := b.put(kind, 1.5, 64, 0.5)
				b.SetGrowth(e, growth)
				x, _ := m.Nature.(*Tadpole)
				if x != nil {
					x.Age = tadpoleGrown + growth
				}
				b.hold(p, food, 1)
				equal(t, "eats", b.Interact(p, e, Touch{}), true)
				got := m.Growth
				if x != nil {
					got = x.Age - tadpoleGrown
				}
				equal(t, fmt.Sprintf("growth of a %s after a meal at %d", kind, growth), got, want)
				equal(t, "it is eaten", p.Inventory.Get(p.Held).Item == b.stack(food, 1).Item, false)
				b.exit(e, entity.Discarded)
			}
		}
	})
}

// --- mooshrooms ---------------------------------------------------------------------------------------------------------

func TestMooshroomShears(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, color := range []string{mooshroomRed, mooshroomBrown} {
			e, m := b.put("mooshroom", 1.5, 64, 0.5)
			e.Extra.Put(mooshroomColor, color)
			e.Replace(b.known.customName, &text.Text{Value: "Berta"})
			b.SetHealth(e, 4)
			b.hold(p, "shears", 1)
			b.SetGrowth(e, -childhood)
			equal(t, "shears a baby", b.Interact(p, e, Touch{}), false)
			b.SetGrowth(e, 0)
			b.env.Listener = farmRefuses{}
			equal(t, "shears against a listener", b.Interact(p, e, Touch{}), false)
			equal(t, "is still there", alive(e) && !m.Dead(), true)
			b.env.Listener = Quiet{}
			other, _ := b.put("mooshroom", 1.5, 64, 0.5)
			before := len(b.dropped()) + len(b.of("cow"))
			b.env.Listener = farmRemoves{b: b}
			equal(t, "shears one that a listener removes", b.Interact(p, other, Touch{}), false)
			equal(t, "what is left of it", len(b.dropped())+len(b.of("cow")), before)
			b.env.Listener = Quiet{}
			equal(t, "shears", b.Interact(p, e, Touch{}), true)
			equal(t, "mushrooms", b.dropped()["minecraft:"+color+"_mushroom"], int32(5))
			equal(t, "mooshrooms", len(b.of("mooshroom")), 0)
			cows := b.of("cow")
			equal(t, "cows", len(cows), 1)
			name, _ := cows[0].Meta[b.known.customName].(*text.Text)
			equal(t, "name", name.Value, any("Berta"))
			equal(t, "health", cows[0].Logic.(*Mob).Health, float32(4))
			equal(t, "wear of the shears", b.env.Items.Damage(p.Inventory.Get(p.Held)), int32(1))
			b.exit(cows[0], entity.Discarded)
		}
	})
}

type farmRefuses struct{ Quiet }

func (farmRefuses) Shearing(*entity.Entity, *Shears) bool { return false }
func (farmRefuses) Hurting(*entity.Entity, *Hit) bool     { return false }

// farmAllows also lets hits through that would do nothing.
type farmAllows struct{ Quiet }

func (farmAllows) Hurting(_ *entity.Entity, h *Hit) bool {
	h.Refused = false
	return true
}

type farmRemoves struct {
	Quiet
	b *lab
}

func (l farmRemoves) Shearing(e *entity.Entity, _ *Shears) bool {
	l.b.exit(e, entity.Discarded)
	return true
}

func TestMooshroomStews(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		p.Food.Level = 10
		e, _ := b.put("mooshroom", 1.5, 64, 0.5)
		held := func() key.Key { return b.data.Items[p.Inventory.Get(p.Held).Item].Key }
		b.hold(p, "bowl", 1)
		equal(t, "fills", b.Interact(p, e, Touch{}), true)
		equal(t, "stew", held(), key.Key("minecraft:mushroom_stew"))
		b.hold(p, "bucket", 1)
		equal(t, "gives milk", b.Interact(p, e, Touch{}), true)
		equal(t, "milk", held(), key.Key("minecraft:milk_bucket"))
		b.hold(p, "poppy", 1)
		equal(t, "a red one eats flowers", b.Interact(p, e, Touch{}), false)
		e.Extra.Put(mooshroomColor, mooshroomBrown)
		for flower, meal := range mooshroomMeals {
			if b.data.ID(itemTypes, flower) == registry.None {
				continue
			}
			name := strings.TrimPrefix(string(flower), "minecraft:")
			b.hold(p, name, 2)
			equal(t, "eats", b.Interact(p, e, Touch{}), true)
			equal(t, "eats a second one", b.Interact(p, e, Touch{}), false)
			equal(t, "flowers", p.Inventory.Get(p.Held).Count, int32(1))
			saved := b.again(e)
			list, _ := saved.List(savedStew)
			equal(t, "saved effects", list.Len(), 1)
			b.hold(p, "bowl", 1)
			equal(t, "fills", b.Interact(p, e, Touch{}), true)
			equal(t, "stew", held(), key.Key("minecraft:suspicious_stew"))
			b.ClearEffects(p.Entity, ByOrder)
			b.digestMeal(p, p.Inventory.Get(p.Held))
			want := Effect{ID: b.data.ID(effectTypes, meal.effect), Ticks: meal.ticks}
			if b.WorksAtOnce(want.ID) {
				equal(t, "effects of "+name, len(p.Effects()), 0)
			} else if got := p.Effects(); len(got) != 1 || got[0].ID != want.ID || got[0].Ticks != want.Ticks {
				t.Errorf("%s gives %+v, want %+v", name, got, want)
			}
			b.hold(p, "bowl", 1)
			b.Interact(p, e, Touch{})
			equal(t, "the next stew", held(), key.Key("minecraft:mushroom_stew"))
		}
		b.SetMode(p, Creative)
		b.hold(p, "poppy", 1)
		b.Interact(p, e, Touch{})
		b.hold(p, "bowl", 1)
		b.Interact(p, e, Touch{})
		equal(t, "bowl of a creative player", held(), key.Key("minecraft:bowl"))
		b.SetGrowth(e, -childhood)
		b.hold(p, "bowl", 1)
		equal(t, "a baby fills bowls", b.Interact(p, e, Touch{}), false)
		b.SetMode(p, Survival)
		old := b.data.ID(itemTypes, "minecraft:golden_dandelion") == registry.None
		b.hold(p, "poppy", 1)
		equal(t, "a baby eats flowers", b.Interact(p, e, Touch{}), old)
		stew, _ := e.Extra.List(savedStew)
		equal(t, "a baby keeps its stew", stew.Len() > 0, old)
	})
}

// TestFarmAnswers feeds, shears and milks, and looks at what others hear and see of it.
func TestFarmAnswers(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		sounds := func(name key.Key) (all []*out.Sound) {
			for _, m := range b.audience.near {
				if x, ok := m.(*out.Sound); ok && x.Name == name {
					all = append(all, x)
				}
			}
			return all
		}
		dust := func(list []out.Message, name key.Key) (all []*out.Particles) {
			for _, m := range list {
				if x, ok := m.(*out.Particles); ok && x.Type == b.data.ID(particleTypes, name) {
					all = append(all, x)
				}
			}
			return all
		}
		shows := b.data.Version.Protocol >= thrivesOn // older clients do it by themselves
		want := map[bool]int{true: 1}
		for name, x := range map[string]struct {
			food  string
			times int
		}{"goat": {"wheat", 2}, "sniffer": {"torchflower_seeds", 2}, "armadillo": {"spider_eye", 1}} {
			e, m := b.put(name, 1.5, 64, 0.5)
			b.hold(p, x.food, 9)
			m.Still = true
			b.SetGrowth(e, -20000)
			b.audience.near = nil
			b.Interact(p, e, Touch{})
			heard := sounds(key.Key("minecraft:entity." + name + ".eat"))
			equal(t, "bites of a "+name, len(heard), x.times)
			for _, s := range heard {
				equal(t, "the sound goes with a "+name, s.Entity, map[bool]int32{true: int32(e.ID), false: -1}[x.times == 2])
			}
			b.pass(10)
			b.Interact(p, e, Touch{})
			b.pass(thrives + 10)
			equal(t, "particles of two meals of a "+name, len(dust(b.audience.near, "minecraft:happy_villager")), want[shows]*thrives/thrivesGap)
			b.exit(e, entity.Discarded)
		}
		if b.data.ID(itemTypes, "minecraft:golden_dandelion") != registry.None {
			e, m := b.put("cow", 1.5, 64, 0.5)
			m.Still = true
			b.SetGrowth(e, -20000)
			b.hold(p, "golden_dandelion", 2)
			for _, name := range []key.Key{"minecraft:pause_mob_growth", "minecraft:reset_mob_growth"} {
				b.audience.near = nil
				b.Interact(p, e, Touch{})
				b.pass(dandelionPause / 2)
				equal(t, "half of "+string(name), len(dust(b.audience.near, name)), want[shows]*10)
				b.pass(dandelionPause)
				equal(t, string(name), len(dust(b.audience.near, name)), want[shows]*20)
			}
			b.exit(e, entity.Discarded)
		}
		e, _ := b.put("mooshroom", 1.5, 64, 0.5)
		e.Extra.Put(mooshroomColor, mooshroomBrown)
		b.hold(p, "poppy", 2)
		b.audience.watchers = nil
		b.Interact(p, e, Touch{})
		b.Interact(p, e, Touch{})
		for name, count := range map[key.Key]int32{"minecraft:effect": 4, "minecraft:smoke": 2} {
			got := dust(b.audience.watchers, name)
			if equal(t, "answers with "+string(name), len(got), want[shows]); len(got) == 1 {
				if _, ok := got[0].Options.(*nbt.Compound); !ok {
					t.Errorf("no client can be told of %s without options", name)
				}
				equal(t, "how", [3]any{got[0].Spread, got[0].Speed, got[0].Count}, [3]any{[3]float32{0.5, 0, 0.5}, float32(0.2), count})
			}
		}
		b.hold(p, "bucket", 1)
		b.audience.near = nil
		b.Interact(p, e, Touch{})
		equal(t, "milks", len(sounds("minecraft:entity.cow.milk")), 1)
		equal(t, "whose client plays that itself", b.audience.except, p.Entity)
		b.hold(p, "shears", 1)
		b.Interact(p, e, Touch{})
		heard := sounds("minecraft:entity.mooshroom.shear")
		equal(t, "shears", len(heard), 1)
		equal(t, "who makes the sound, and where", [2]any{heard[0].Source, heard[0].Entity}, [2]any{sourcePlayers, int32(b.of("cow")[0].ID)})
		for _, o := range b.of("item") {
			speed := o.Body.Vel
			if near(t, "a mushroom starts at the top", o.Body.Pos.Y, 64+1.4); math.Abs(speed.Y-0.2) > 1e-6 || math.Abs(speed.X) > 0.1 || math.Abs(speed.Z) > 0.1 {
				t.Errorf("a mushroom flies with %v", speed)
			}
		}
	})
}

func TestMooshroomColors(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		const births = 20000
		red, _ := b.put("mooshroom", 1.5, 64, 0.5)
		brown, _ := b.put("mooshroom", 3.5, 64, 0.5)
		brown.Extra.Put(mooshroomColor, mooshroomBrown)
		count := func(x, y *entity.Entity, births int) (n int) {
			for range births {
				child := b.newMob(red.Type, geom.Vec3{})
				b.bears(child, x, y)
				if mooshroomColorOf(child) == mooshroomBrown {
					n++
				}
			}
			return n
		}
		farmShare(t, "brown children of red ones", count(red, red, 5*births), 5*births, 1.0/1024)
		farmShare(t, "brown children of brown ones", count(brown, brown, births), births, 1-1.0/1024)
		farmShare(t, "brown children of both", count(red, brown, births), births, 0.5)
	})
}

// farmGround reports whether a type may appear on some ground.
func (b *lab) farmGround(name, ground string) bool {
	b.blocks.Put(8, 63, 8, ground)
	w := &b.workers[0]
	w.s, w.room = b.Entities, b.rooms[0]
	b.look(b.rooms[0])
	return b.kinds[b.Types.ID(key.MC(name))].spawns(w, 1, geom.BlockPos{X: 8, Y: 64, Z: 8})
}

func TestFarmGrounds(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			name, ground string
			want         bool
		}{
			{"mooshroom", "mycelium", true}, {"mooshroom", "grass_block", false},
			{"rabbit", "grass_block", true}, {"rabbit", "sand", true}, {"rabbit", "stone", false},
			{"goat", "stone", true}, {"goat", "snow_block", true}, {"goat", "sand", false},
			{"armadillo", "grass_block", true}, {"armadillo", "red_sand", true}, {"armadillo", "stone", false},
			{"panda", "grass_block", true}, {"panda", "air", false}, {"polar_bear", "grass_block", true}, {"polar_bear", "ice", false},
		} {
			equal(t, c.name+" on "+c.ground, b.farmGround(c.name, c.ground), c.want)
		}
		b.farmLand(1)
		b.place(0, 63, 0, 15, 63, 15, "ice")
		c := b.level.Blocks.Column(geom.ChunkPos{})
		w := &b.workers[0]
		w.s, w.room = b.Entities, b.rooms[0]
		for biome, want := range map[key.Key]bool{"minecraft:frozen_ocean": true, "minecraft:snowy_plains": false} {
			for y := int32(0); y < 4; y++ {
				c.SetBiome(8, 60+4*y, 8, b.data.ID(biomes, biome))
			}
			equal(t, "polar bear on the ice of "+string(biome), b.kinds[b.Types.ID("minecraft:polar_bear")].spawns(w, 1, geom.BlockPos{X: 8, Y: 64, Z: 8}), want)
		}
	})
}

// --- rabbits ------------------------------------------------------------------------------------------------------------

func TestRabbitCoats(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		const births = 10000
		for biome, want := range map[key.Key]map[int32]float64{
			"minecraft:snowy_plains": {rabbitWhite: 0.8, rabbitSplotched: 0.2}, "minecraft:desert": {rabbitGold: 1},
			"minecraft:plains": {rabbitBrown: 0.5, rabbitSalt: 0.4, rabbitBlack: 0.1},
		} {
			got := map[int32]int{}
			for range births {
				got[b.rabbitCoatOf(b.data.ID(biomes, biome))]++
			}
			for coat := rabbitBrown; coat <= rabbitSalt; coat++ {
				farmShare(t, "coat in "+string(biome), got[coat], births, want[coat])
			}
		}
		white, _ := b.put("rabbit", 1.5, 64, 0.5)
		gold, _ := b.put("rabbit", 1.5, 64, 0.5)
		white.Extra.Put(rabbitCoat, rabbitWhite)
		gold.Extra.Put(rabbitCoat, rabbitGold)
		got := map[int32]int{}
		for range births {
			child := b.newMob(white.Type, geom.Vec3{})
			b.bears(child, white, gold)
			coat, _ := child.Extra.Int32(rabbitCoat)
			got[coat]++
		}
		farmShare(t, "children like the first", got[rabbitWhite], births, 0.475)
		farmShare(t, "children like the second", got[rabbitGold], births, 0.475)
		white.Extra.Put(rabbitCoat, rabbitKiller)
		killers := 0
		for range births {
			child := b.newMob(white.Type, geom.Vec3{})
			b.bears(child, white, gold)
			if coat, _ := child.Extra.Int32(rabbitCoat); coat == rabbitKiller {
				killers++
			}
		}
		farmShare(t, "children like a killer", killers, births, 0.475)
	})
}

func TestRabbitHops(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		p.Mode = Creative
		b.hold(p, "carrot", 1)
		e, _ := b.put("rabbit", 9.5, 64, 0.5)
		leaps, rest, least := 0, 0, 400
		for range 400 {
			ground := e.Body.OnGround
			if b.pass(1); ground && !e.Body.OnGround {
				if leaps++; leaps > 1 {
					least = min(least, rest)
				}
				rest = 0
			} else if ground {
				rest++
			}
		}
		equal(t, "ticks between two hops", least, rabbitRest)
		equal(t, "it came for the carrot", flat(e, p.Entity) < 3.5, true)
		equal(t, "events", b.farmShown("JUMP"), leaps)
		equal(t, "sounds", b.farmHeard("minecraft:entity.rabbit.jump"), leaps)
		if leaps < 4 {
			t.Errorf("only %d hops", leaps)
		}
	})
}

func TestRabbitGetsAbout(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		p.Mode = Creative
		b.hold(p, "carrot", 1)
		b.blocks.Fill(4, 64, -48, 4, 64, 48, "stone")
		b.blocks.Fill(6, 64, -4, 6, 70, 40, "stone")
		e, m := b.put("rabbit", 9.5, 64, 0.5)
		b.until("it is over the steps and around the wall", 900, func() bool { return flat(e, p.Entity) < 3 })
		equal(t, "health", m.Health, float32(3))
	})
}

func TestRabbitLeavesPonds(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 14.5)
		b.shorePond(-4, -4, 4, 4, 2)
		e, _ := b.put("rabbit", 0.5, 63, 0.5)
		b.until("it is ashore", 1500, func() bool { return e.Body.OnGround && e.Body.Pos.Y >= 64 })
	})
}

func TestRabbitFlees(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 0.5)
		e, _ := b.put("rabbit", 7.5, 64, 0.5)
		b.until("it is away", 300, func() bool { return math.Hypot(e.Body.Pos.X-0.5, e.Body.Pos.Z-0.5) > 9 })
		for name, far := range map[string]float64{"wolf": 38.5, "zombie": 33.5} {
			for _, killer := range []bool{false, true} {
				foe, x := b.put(name, far, 64, 0.5)
				x.Still = true
				e, m := b.put("rabbit", 30.5, 64, 0.5)
				if killer {
					e.Extra.Put(rabbitCoat, rabbitKiller)
					b.present(e, m)
				}
				feared, hunted := false, false
				for range 40 {
					b.pass(1)
					feared, hunted = feared || m.mind.feared == foe.ID, hunted || m.mind.target == foe.ID
				}
				equal(t, fmt.Sprint("fears and hunts a ", name, ", killer: ", killer), [2]bool{feared, hunted}, [2]bool{!killer, killer && name == "wolf"})
				b.exit(e, entity.Discarded)
				b.exit(foe, entity.Discarded)
			}
		}
	})
}

func TestRabbitStaysOnLedges(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 20.5, 64, 0.5)
		b.blocks.Fill(-6, 64, -6, 6, 73, 6, "stone")
		for range 5 { // one that flees may well fall
			e, _ := b.put("rabbit", 3.5, 74, 0.5)
			for range 400 {
				if b.pass(1); e.Body.Pos.Y < 73.9 {
					t.Fatalf("it hops down at %v", e.Body.Pos)
				}
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestRabbitSnowAndFalls(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 20.5, 64, 0.5)
		b.blocks.Fill(-6, 60, -6, 6, 63, 6, "powder_snow")
		e, _ := b.put("rabbit", 0.5, 64, 0.5)
		for range 100 {
			if b.pass(1); e.Body.Pos.Y < 63.9 && math.Abs(e.Body.Pos.X) < 6 && math.Abs(e.Body.Pos.Z) < 6 {
				t.Fatalf("it sinks to %.2f", e.Body.Pos.Y)
			}
		}
		for high, left := range map[float64]float32{3.9: 3, 5.9: 1, 6.1: 0} {
			_, m := b.put("rabbit", -20.5, 64+high, 0.5)
			b.pass(60)
			equal(t, fmt.Sprintf("health after a fall of %.1f blocks", high), m.Health, left)
		}
	})
}

func TestRabbitEatsCarrots(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.farmLand(2)
		b.place(-8, 63, 6, 8, 63, 6, "farmland")
		b.place(-8, 64, 6, 8, 64, 6, "carrots[age=7]")
		b.join("Anna", 20.5, 64, -20.5)
		e, m := b.put("rabbit", 0.5, 64, 0.5)
		x := m.Nature.(*Rabbit)
		eaten := func() (n int) {
			for x := int32(-8); x <= 8; x++ {
				if at, _ := b.level.Blocks.Get(geom.BlockPos{X: x, Y: 64, Z: 6}); at == b.state("carrots[age=6]") {
					n++
				}
			}
			return n
		}
		b.rules.off["minecraft:mob_griefing"] = true
		b.pass(800)
		equal(t, "carrots without griefing", eaten(), 0)
		b.rules.off["minecraft:mob_griefing"] = false
		x.Fed = farmNever
		b.pass(800)
		equal(t, "carrots of a full one", eaten(), 0)
		x.Fed = 0
		b.audience.near = nil
		b.until("it has eaten", 40000, func() bool {
			if x.raid == rabbitRaids+1 {
				b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 6.2}})
			}
			return eaten() == 1
		})
		equal(t, "it is full", x.Fed, int32(40))
		shown, _ := last[*out.WorldEvent](b.audience.near)
		equal(t, "the carrots that are shown to break", shown.Data, int32(b.state("carrots[age=7]")))
		b.exit(e, entity.Discarded)

		// One that is not at the carrots yet only goes there, every 200 to 400 ticks.
		for range 5 {
			e, m := b.put("rabbit", 0.5, 64, 0.5)
			x, had, last := m.Nature.(*Rabbit), eaten(), int32(0)
			for range 1200 {
				raid := x.raid
				if b.pass(1); raid > 0 && x.raid == 0 {
					if gap := e.Age - last; gap < rabbitRaids || gap > 2*rabbitRaids+20 {
						t.Errorf("it looks for carrots after %d ticks", gap)
					}
					last = e.Age
					if at := e.Body.Pos; math.Abs(at.X) < 8 && math.Abs(at.Z-6.5) > 3 && math.Abs(at.Z-6.5) < 12 {
						equal(t, "way to the carrots", [2]any{m.mind.pace, eaten()}, [2]any{rabbitEats, had})
					}
				}
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestKillerSprings has a killer close to somebody that it has no way to.
func TestKillerSprings(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.decide(func(set *Settings) { set.Pushes = 0 })
		p, _ := b.join("Anna", 3.5, 64, 0.5)
		e, m := b.put("rabbit", 0.5, 64, 0.5)
		e.Extra.Put(rabbitCoat, rabbitKiller)
		b.present(e, m)
		b.SetTarget(e, p.Entity, AtPlayer)
		b.until("it fights", 200, func() bool { return e.Flag(b.known.mobFlags, mobAngry) && e.Body.OnGround })
		b.pass(20)
		var gaps []int
		landed, jumps := 0, 0
		for i := range 400 {
			b.SetHealth(p.Entity, 20)
			b.SetTarget(e, p.Entity, AtPlayer)
			m.mind.want.pace, b.audience.near = rabbitHunts, nil
			ground := e.Body.OnGround
			switch b.pass(1); {
			case ground && !e.Body.OnGround:
				if landed > 0 {
					gaps = append(gaps, i-landed)
				}
				jumps++
				equal(t, "sounds of a hop at its prey", len(b.soundsOf("entity.rabbit.jump")), 2)
				if to := p.Body.Pos.X - e.Body.Pos.X; math.Abs(to) > 0.5 && to*e.Body.Vel.X <= 0 {
					t.Errorf("it hops away from its prey, from %v with %v", e.Body.Pos, e.Body.Vel)
				}
			case !ground && e.Body.OnGround:
				landed = i
			}
		}
		if jumps < 15 || slices.Min(gaps) != rabbitRest+1 || slices.Max(gaps) != rabbitRest+1 {
			t.Errorf("%d hops, ticks on the ground before them: %v", jumps, gaps)
		}
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 12.5, Y: 64, Z: 0.5}})
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
		b.SetTarget(e, p.Entity, AtPlayer)
		b.audience.near = nil
		b.until("it hops at somebody farther away", 100, func() bool { return len(b.soundsOf("entity.rabbit.jump")) > 0 })
		equal(t, "sounds of that hop", len(b.soundsOf("entity.rabbit.jump")), 1)
	})
}

func TestRabbitKiller(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.put("rabbit", 8.5, 64, 0.5)
		e.Extra.Put(rabbitCoat, rabbitKiller)
		b.present(e, m)
		equal(t, "armor", m.Value(b.known.armor), 8.0)
		b.until("the player is hurt", 600, func() bool { return p.Health < 20 })
		equal(t, "health", p.Health, float32(12))
		equal(t, "sound", b.farmHeard("minecraft:entity.rabbit.attack"), 1)
		white, _ := b.put("rabbit", 20.5, 64, 0.5)
		for o, source := range map[*entity.Entity]uint8{e: sourceHostile, white: sourceNeutral} {
			b.audience.near = nil
			b.call(o, "hurt")
			rabbitJumps(b.Entities, o, nil, nil)
			for _, sound := range b.audience.near {
				x := sound.(*out.Sound)
				equal(t, "source and volume of "+string(x.Name), [2]any{x.Source, x.Volume}, [2]any{source, float32(1)})
			}
		}
		saved := b.again(e)
		coat, _ := saved.Int32(rabbitCoat)
		equal(t, "saved coat", coat, rabbitKiller)
		again, err := b.Load(saved)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "damage after loading", again.Logic.(*Mob).Value(b.known.attackDamage), 8.0)
		called := func(e *entity.Entity) string {
			name, _ := e.Meta[b.known.customName].(*text.Text)
			if name == nil {
				return ""
			}
			return nbt.Format(name.Value)
		}
		equal(t, "name", strings.Contains(called(e), "entity.minecraft.killer_bunny") && called(again) == called(e), true)
		again, err = b.Load(saved.Put("CustomName", "Bob"))
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "name of its own", called(again), `"Bob"`)
	})
}

// --- goats --------------------------------------------------------------------------------------------------------------

func TestGoatBirths(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		const births = 10000
		kind := b.Types.ID("minecraft:goat")
		babies, loud, left, right := 0, 0, 0, 0
		has := func(e *entity.Entity, name string) bool { on, _ := e.Extra.Bool(name); return on }
		for i := range births {
			e := b.farmPack("goat", Naturally, float64(i)/births, 2)[1]
			if e.Logic.(*Mob).Baby() {
				babies++
			} else if !has(e, goatLeft) {
				left++
			} else if !has(e, goatRight) {
				right++
			}
			if has(e, goatScreams) {
				loud++
			}
		}
		farmShare(t, "babies", babies, births, 0.05)
		farmShare(t, "screaming ones", loud, births, 0.02)
		farmShare(t, "without the left horn", left, births, 0.95*0.05)
		farmShare(t, "without the right horn", right, births, 0.95*0.05)
		parents := [2]*entity.Entity{b.newMob(kind, geom.Vec3{}), b.newMob(kind, geom.Vec3{})}
		for n, want := range goatLouder {
			for i, e := range parents {
				e.Extra.PutBool(goatScreams, i < n)
			}
			loud := 0
			for range births {
				child := b.newMob(kind, geom.Vec3{})
				if b.bears(child, parents[0], parents[1]); has(child, goatScreams) {
					loud++
				}
			}
			farmShare(t, "screaming children", loud, births, want)
		}
		// Before 26.1 kids get their horns when they grow up.
		horned := b.data.Version.Protocol >= 775
		child := b.newMob(kind, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
		b.SetGrowth(child, -2)
		b.bears(child, parents[0], parents[1])
		b.present(child, child.Logic.(*Mob))
		b.enter(child, b.level)
		horn := b.Types.Of(child.Type, "Goat", "DATA_HAS_LEFT_HORN")
		equal(t, "whether the horn of a kid is shown", child.Meta[horn] != any(false), horned)
		equal(t, "horns of a kid", [2]bool{has(child, goatLeft), has(child, goatRight)}, [2]bool{horned, horned})
		b.join("Anna", 8.5, 64, 0.5)
		b.until("it grows up", 10, func() bool { return !child.Logic.(*Mob).Baby() })
		equal(t, "horns of one that has grown up", [2]bool{has(child, goatLeft), has(child, goatRight)}, [2]bool{true, true})
		equal(t, "whether its horn is shown", child.Meta[horn] != any(false), true)
	})
}

// TestGoatsChooseEachOther has pairs of goats that fall in love at the same time: the one that sees the other first brings the child.
func TestGoatsChooseEachOther(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		first := 0
		for range 40 {
			pair := [2]*entity.Entity{}
			for i := range pair {
				e, m, _ := b.farmGoat(0.5+2*float64(i), 64, 0.5, farmNever, farmNever)
				b.pass(b.rand.IntN(brainLooks))
				pair[i], m.Love = e, 600
			}
			b.until("one chooses", brainLooks+2, func() bool { return pair[0].Logic.(*Mob).mind.brain.bears != 0 })
			asks := [2]bool{pair[0].Logic.(*Mob).mind.brain.asks, pair[1].Logic.(*Mob).mind.brain.asks}
			if asks[0] == asks[1] {
				t.Errorf("who brings the child: %v", asks)
			}
			if asks[0] {
				first++
			}
			equal(t, "the same time for both", pair[0].Logic.(*Mob).mind.brain.bears, pair[1].Logic.(*Mob).mind.brain.bears)
			for _, e := range pair {
				b.exit(e, entity.Discarded)
			}
		}
		if first == 0 || first == 40 {
			t.Errorf("the first goat chooses in %d of 40 pairs", first)
		}
	})
}

// TestBrainPartners looks at neighbors that came one after the other: each has its own time to look around, partners stand
// apart when the child comes, and stay there for a while.
func TestBrainPartners(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		apart, first, times := 0.0, 0, map[int32]bool{}
		const tries = 24
		for range tries {
			pair := [2]*entity.Entity{}
			for i := range pair {
				e, m, _ := b.farmGoat(0.5+6*float64(i), 64, 0.5, farmNever, farmNever)
				pair[i], m.Love = e, 600
			}
			times[((&thought{e: pair[1]}).brainTurn()-(&thought{e: pair[0]}).brainTurn()+brainLooks)%brainLooks] = true
			x := &pair[0].Logic.(*Mob).mind.brain
			b.until("one chooses", brainLooks+2, func() bool { return x.bears != 0 })
			if x.asks {
				first++
			}
			b.until("a child", brainCourts+brainCourtsUp+2, func() bool { return len(b.of("goat")) == 3 })
			at := [2]geom.Vec3{pair[0].Body.Pos, pair[1].Body.Pos}
			apart += math.Sqrt(between(at[0], at[1])) / tries
			b.pass(3)
			for i, e := range pair {
				if far := between(e.Body.Pos, at[i]); far > 0.02 { // it may still come to rest
					t.Errorf("a parent walks on at once: %v", math.Sqrt(far))
				}
			}
			for _, e := range b.of("goat") {
				b.exit(e, entity.Discarded)
			}
		}
		if apart < 2 || apart > 2.9 {
			t.Errorf("partners stand %.2f blocks apart", apart)
		}
		if first < tries/6 || first > tries*5/6 || len(times) < 4 {
			t.Errorf("the first one chooses in %d of %d pairs, with %d differences of the time", first, tries, len(times))
		}
	})
}

func TestGoatMilk(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for name, loud := range map[key.Key]bool{"minecraft:entity.goat.milk": false, "minecraft:entity.goat.screaming.milk": true} {
			e, m := b.put("goat", 1.5, 64, 0.5)
			e.Extra.PutBool(goatScreams, loud)
			b.present(e, m)
			b.hold(p, "bucket", 1)
			b.SetGrowth(e, -childhood)
			equal(t, "milks a baby", b.Interact(p, e, Touch{}), false)
			b.SetGrowth(e, 0)
			equal(t, "milks", b.Interact(p, e, Touch{}), true)
			equal(t, "milk", b.data.Items[p.Inventory.Get(p.Held).Item].Key, key.Key("minecraft:milk_bucket"))
			equal(t, "sound", b.farmHeard(name), 1)
		}
	})
}

// farmGoat puts a goat somewhere that waits as long as the test wants it to.
func (b *lab) farmGoat(x, y, z float64, leaps, rams int32) (*entity.Entity, *Mob, *Goat) {
	e, m := b.put("goat", x, y, z)
	g := m.Nature.(*Goat)
	g.leaps, g.rams = leaps, rams
	return e, m, g
}

const farmNever = 1 << 30

func TestGoatLeapsOntoLedges(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 20.5, 64, 0.5)
		b.blocks.Fill(3, 64, -20, 8, 68, 20, "stone")
		b.blocks.Fill(-8, 64, -20, -3, 68, 20, "stone")
		e, m, g := b.farmGoat(0.5, 64, 0.5, 0, farmNever)
		flew, poses := 0, false
		pose := b.Types.Pose("long_jumping")
		b.until("it is on a ledge", 4000, func() bool {
			if g.leaps = min(g.leaps, 1); e.Body.Pose == pose {
				flew++
				shown, _ := e.Meta[b.known.pose].(uint8)
				poses = shown == pose
			}
			return e.Body.OnGround && e.Body.Pos.Y == 69
		})
		b.until("it stands up", 3, func() bool { return g.phase == goatIdle })
		if slides := math.Hypot(e.Body.Vel.X, e.Body.Vel.Z); slides == 0 || slides > 0.1 {
			t.Errorf("it slides on with %v", slides)
		}
		b.pass(4)
		equal(t, "it flew", flew > 5 && poses, true)
		equal(t, "pose on the ledge", e.Body.Pose, b.known.standing)
		equal(t, "health", m.Health, float32(10))
		equal(t, "sound", b.farmHeard("minecraft:entity.goat.long_jump") > 0, true)
	})
}

// TestGoatLeapsOverSnow has a strip of powder snow that goats do not walk over.
func TestGoatLeapsOverSnow(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 30.5, 64, 0.5)
		b.place(2, 63, -20, 3, 63, 20, "powder_snow")
		e, _, _ := b.farmGoat(0.5, 64, 0.5, 0, farmNever)
		b.until("it is on the other side", 80, func() bool { return e.Body.OnGround && e.Body.Pos.X > 4 })
		equal(t, "sound", b.farmHeard("minecraft:entity.goat.long_jump"), 1)
	})
}

func TestGoatDoesNotLeapOffHoney(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 20.5, 64, 0.5)
		b.blocks.Fill(3, 64, -20, 8, 68, 20, "stone")
		e, m, g := b.farmGoat(0.5, 64, 0.5, 0, farmNever)
		m.kind = m.kind.like(m.kind.voice)
		m.kind.goals = []goal{goatLeaps(4)}
		b.blocks.Fill(-20, 63, -20, 20, 63, 20, "honey_block")
		for range 3000 {
			g.leaps = 0
			if b.pass(1); g.phase != goatIdle {
				t.Fatal("it leaps off honey")
			}
		}
		equal(t, "it stands on honey", e.Body.OnGround, true)
		b.blocks.Fill(-20, 63, -20, 20, 63, 20, "grass_block")
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
		b.until("it leaps off grass", 3000, func() bool { g.leaps = 0; return g.phase == goatCrouches })
	})
}

func TestGoatStaysAboveDeepDrops(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 20.5, 64, 0.5)
		b.blocks.Fill(-3, 64, -3, 3, 69, 3, "stone")
		e, _, g := b.farmGoat(0.5, 70, 0.5, 0, farmNever)
		for range 3000 {
			if b.pass(1); g.leaps > 1 {
				g.leaps = 1
			}
			if e.Body.Pos.Y < 69.9 {
				t.Fatalf("it left at %v", e.Body.Pos)
			}
		}
	})
}

func TestGoatWithoutGravity(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 20.5, 64, 0.5)
		_, m, g := b.farmGoat(0.5, 64, 0.5, farmNever, farmNever)
		b.pass(3)
		for _, gravity := range []float64{0.0001, 0, -0.05} {
			m.SetBase(b.known.gravity, gravity)
			g.leaps = 0
			b.pass(3)
			equal(t, "phase", g.phase, goatIdle)
		}
	})
}

func TestGoatRams(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.rules.difficulty = peaceful
		for _, young := range []bool{false, true} {
			cow, m := b.put("cow", 6.5, 64, 0.5)
			m.Dull = true
			e, x, g := b.farmGoat(0.5, 64, 0.5, farmNever, 0)
			least, most, hurt := 13.0, 14.5, float32(goatHurt)
			if young {
				b.SetGrowth(e, -childhood)
				least, most, hurt = 5.7, 6.3, goatHurtYoung
			}
			p, _ := b.join("Anna", -20.5, 64, 0.5)
			at := cow.Body.Pos
			b.until("it hits", 200, func() bool { return m.Health < 10 })
			equal(t, "damage", 10-m.Health, hurt)
			g.rams = farmNever
			b.pass(60)
			if far := math.Hypot(cow.Body.Pos.X-at.X, cow.Body.Pos.Z-at.Z); far < least || far > most {
				t.Errorf("young: %v, thrown %.1f blocks far", young, far)
			}
			// It runs from the block at -1, and away from the corner of that is a bit to the side.
			if side := (cow.Body.Pos.Z - at.Z) / (cow.Body.Pos.X - at.X); side < 0.03 || side > 0.07 {
				t.Errorf("young: %v, thrown to the side by %.3f of the way", young, side)
			}
			equal(t, "health of the goat", x.Health, float32(10))
			equal(t, "events", [2]bool{b.farmShown("START_RAM") > 0, b.farmShown("END_RAM") > 0}, [2]bool{true, true})
			for _, o := range []*entity.Entity{cow, e} {
				b.exit(o, entity.Discarded)
			}
			b.Leave(p)
		}
	})
}

// TestGoatRamsWithLittleRoom has a cow at the end of a corridor in which a goat can go back only so far.
func TestGoatRamsWithLittleRoom(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.rules.difficulty = peaceful
		b.join("Anna", 20.5, 64, 0.5)
		for _, c := range []struct{ room, runUp int32 }{{3, 0}, {4, 4}, {5, 5}, {6, 6}, {7, 7}, {9, 7}} {
			b.blocks.Fill(-1, 64, -1, 12, 66, 1, "stone")
			b.blocks.Fill(0, 64, 0, c.room, 66, 0, "air")
			cow, m := b.put("cow", 0.5, 64, 0.5)
			m.Dull = true
			goat, _, g := b.farmGoat(2.5, 64, 0.5, farmNever, 0)
			from := int32(0)
			for range 400 {
				b.pass(1)
				if g.phase == goatLowers && from == 0 {
					from = blockAt(goat.Body.Pos).X - blockAt(cow.Body.Pos).X
				}
			}
			equal(t, fmt.Sprintf("blocks of its run with %d free", c.room), from, c.runUp)
			b.exit(cow, entity.Discarded)
			b.exit(goat, entity.Discarded)
		}
	})
}

// TestGoatRamsStands has goats run into armor stands, which fly away and do not break.
func TestGoatRamsStands(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 30.5)
		stand, x := b.stand(t, geom.Vec3{X: 7.5, Y: 64, Z: 0.5})
		_, _, g := b.farmGoat(0.5, 64, 0.5, farmNever, 0)
		b.until("it hits the stand", 200, func() bool { return stand.Body.Pos.X > 8 })
		g.rams = farmNever
		b.pass(80)
		if far := stand.Body.Pos.X - 7.5; far < 12.5 || far > 13.1 {
			t.Errorf("the stand flew %.1f blocks far", far)
		}
		equal(t, "health of the stand", x.Health, float32(20))
		b.exit(stand, entity.Discarded)
		goat, m, _ := b.farmGoat(20.5, 64, 0.5, farmNever, farmNever)
		m.Still = true
		hidden := []any{"Invisible", int8(1)}
		for what, c := range map[string]struct {
			more   []any
			griefs bool
			judge  Listener
			flies  bool
		}{
			"plain": {nil, true, Quiet{}, true}, "small": {[]any{"Small", int8(1)}, true, Quiet{}, true}, "without griefing": {nil, false, Quiet{}, false},
			"invulnerable": {[]any{"Invulnerable", int8(1)}, true, Quiet{}, false}, "marker": {[]any{"Marker", int8(1)}, true, Quiet{}, false},
			"hidden": {hidden, true, Quiet{}, false}, "hidden and allowed": {hidden, true, farmAllows{}, true}, "refused": {nil, true, farmRefuses{}, false},
		} {
			b.rules.off["minecraft:mob_griefing"], b.env.Listener = !c.griefs, c.judge
			stand, _ := b.stand(t, geom.Vec3{X: 7.5, Y: 64, Z: 0.5}, c.more...)
			goatButts(b.Entities, goat, m, &deed{other: stand.ID, at: geom.Vec3{X: 1}})
			b.pass(3)
			equal(t, "a stand flies, "+what, stand.Body.Pos.X > 7.5, c.flies)
			b.exit(stand, entity.Discarded)
		}
	})
}

// TestFarmFightsGoOn has pandas fight somebody whom no way leads to, and somebody who has gone far away.
func TestFarmFightsGoOn(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.place(8, 64, 0, 8, 65, 0, "stone")
		p, _ := b.join("Anna", 8.5, 66, 0.5)
		e, m, _ := b.farmPanda(pandaAggressive, pandaAggressive, 0.5, 64, 0.5)
		friend, _, _ := b.farmPanda(pandaAggressive, pandaNormal, 0.5, 64, -14.5)
		b.farmHit(p, e, 1)
		equal(t, "it calls", friend.Logic.(*Mob).mind.target, p.ID)
		b.until("it begins", 24, func() bool { return e.Flag(b.known.mobFlags, mobAngry) })
		b.until("it comes as close as it can", 200, func() bool { return e.Body.Pos.X > 6 })
		b.exit(e, entity.Discarded)
		other := friend.Logic.(*Mob)
		friend.Body.Pos, other.Still = geom.Vec3{X: 0.5, Y: 64, Z: -14.5}, true
		b.pass(4)
		other.Still = false
		b.pass(4)
		equal(t, "a friend goes on although it is far away", other.mind.target, p.ID)
		b.SetMode(p, Creative)
		b.pass(4)
		equal(t, "it forgets whom it cannot hunt", other.mind.target, entity.ID(0))
		equal(t, "nobody is there to fight", m.Dead(), false)
	})
}

// TestFarmStaggers hurts an animal by nobody, which throws it somewhere.
func TestFarmStaggers(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 20.5, 64, 0.5)
		east := 0
		for range 40 {
			e, m := b.put("cow", 0.5, 64, 0.5)
			m.Dull = true
			b.pass(2)
			b.Hurt(e, Source{Type: b.Damage("minecraft:mob_attack").Type}, 1)
			b.pass(1)
			if v := e.Body.Pos; math.Abs(math.Hypot(v.X-0.5, v.Z-0.5)-hitPush) > 0.01 {
				t.Errorf("it is thrown to %v", v)
			}
			if e.Body.Pos.X > 0.5 {
				east++
			}
			b.exit(e, entity.Discarded)
		}
		if east < 5 || east > 35 {
			t.Errorf("%d of 40 fly to the same side", east)
		}
	})
}

// TestRabbitShunsRound puts a wolf closer than its reach along both axes, but not on the straight way.
func TestRabbitShunsRound(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		for side, flees := range map[float64]bool{4: true, 8.5: false} {
			e, m := b.put("rabbit", 0.5, 64, 0.5)
			wolf, w := b.put("wolf", 0.5+side, 64, 0.5+side)
			w.Still = true
			fled := false
			for range 60 {
				b.pass(1)
				fled = fled || m.mind.feared == wolf.ID
				if !fled {
					edit(e, func(x *entity.Body) { x.Pos = geom.Vec3{X: 0.5, Y: 64, Z: 0.5} })
				}
			}
			equal(t, fmt.Sprintf("flees from a wolf %v blocks away to both sides", side), fled, flees)
			b.exit(e, entity.Discarded)
			b.exit(wolf, entity.Discarded)
		}
	})
}

// TestRabbitsSetOutAtOnce puts a wolf beside them. Of 160 official rabbits 152 were on the run after 13 ticks.
func TestRabbitsSetOutAtOnce(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		const rabbits = 40
		off := 0
		for range rabbits {
			e, m := b.put("rabbit", 0.5, 64, 0.5)
			wolf, w := b.put("wolf", 4.5, 64, 0.5)
			w.Still = true
			if b.pass(13); m.mind.feared == wolf.ID {
				off++
			}
			b.exit(e, entity.Discarded)
			b.exit(wolf, entity.Discarded)
		}
		if off < rabbits*4/5 {
			t.Errorf("%d of %d rabbits run from a wolf", off, rabbits)
		}
	})
}

// TestGoatBeginsStanding lets goats walk about between ledges: none gets ready for a leap on its way.
func TestGoatBeginsStanding(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		for x := int32(-6); x <= 6; x += 3 {
			b.place(x, 64, 4, x, 65, 4, "stone")
		}
		ready := 0
		for range 20 {
			e, m, g := b.farmGoat(0.5, 64, 0.5, farmNever, farmNever)
			b.until("it walks", 600, func() bool { return len(m.mind.way) > 0 && m.mind.pace == 1 })
			g.leaps = 0
			for range 40 {
				way := len(m.mind.way) - int(m.mind.at)
				b.pass(1)
				if g.phase == goatCrouches {
					if ready++; way > 1 {
						t.Errorf("it gets ready with %d steps left", way)
					}
					break
				}
			}
			b.exit(e, entity.Discarded)
		}
		if ready == 0 {
			t.Error("no goat gets ready")
		}
	})
}

// TestGoatRunsFree has goats run at a cow over slabs, not over fences, and hit another one that gets in their way.
func TestGoatRunsFree(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 30.5)
		cow, m := b.put("cow", 6.5, 64, 0.5)
		m.Still = true
		for _, ring := range []string{"oak_fence", "stone_slab"} {
			b.place(3, 64, -3, 9, 64, 3, ring)
			b.place(4, 64, -2, 8, 64, 2, "air")
			e, _, g := b.farmGoat(0.5, 64, 0.5, farmNever, 0)
			ran := false
			for range 160 {
				b.pass(1)
				if ran = ran || g.phase == goatRuns; ran {
					break
				}
			}
			if equal(t, "it runs over "+ring, ran, ring == "stone_slab"); ran {
				d := geom.Rot{Yaw: e.Body.Rot.Yaw}.Direction()
				other, x := b.put("cow", e.Body.Pos.X+d.X/2, 64, e.Body.Pos.Z+d.Z/2)
				x.Dull = true
				equal(t, "ticks until it hits the first in its way", b.until("it hits", 20, func() bool { return x.Health < 10 }), 2)
				b.exit(other, entity.Discarded)
			}
			b.exit(e, entity.Discarded)
		}
		equal(t, "health of the first cow", cow.Logic.(*Mob).Health, float32(10))
	})
}

// TestGoatStaysInItsPen puts somebody behind a fence. A goat that finds no way to where it could run from goes on with its stroll.
func TestGoatStaysInItsPen(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		b.place(-4, 64, -4, 4, 64, 4, "oak_fence")
		b.place(-3, 64, -3, 3, 64, 3, "air")
		_, x := b.put("cow", 12.5, 64, 0.5)
		x.Still = true
		_, m, g := b.farmGoat(0.5, 64, 0.5, farmNever, 0)
		walks := 0
		for range 600 {
			was, on, left := slices.Clone(m.mind.way), m.mind.at, g.rams
			if b.pass(1); g.phase != goatIdle || m.mind.pace == goatHurries {
				t.Fatalf("it sets out in phase %d at a pace of %v", g.phase, m.mind.pace)
			}
			if tried := left <= 0 && g.rams > 0; tried && on+1 < len(was) {
				walks++
				equal(t, "it stays on its way after it has looked for a victim", slices.Equal(m.mind.way, was), true)
			}
			g.rams = min(g.rams, 20)
		}
		if walks == 0 {
			t.Error("it has never looked for a victim on its way")
		}
	})
}

// TestHurtKidsComeBack: on the official servers a kid or a calf of a camel that something has hurt runs, walks back to a grown one, and
// runs again.
func TestHurtKidsComeBack(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, name := range []string{"goat", "camel", "armadillo", "sniffer"} {
			back, blow := name != "sniffer", key.Key("minecraft:player_attack")
			if name == "armadillo" {
				blow = "minecraft:hot_floor" // it rolls up where somebody hits it
			}
			mother, m := b.put(name, 9.5, 64, 0.5)
			m.Still = true
			comes := 0
			for range 6 {
				e, m := b.put(name, 0.5, 64, 0.5)
				b.SetGrowth(e, -childhood)
				b.Hurt(e, b.Damage(blow), 1)
				for range 90 {
					if b.pass(1); between(m.mind.goal, mother.Body.Pos) < 0.01 && m.mind.brain.fears > 0 {
						comes++
						break
					}
				}
				b.exit(e, entity.Discarded)
			}
			if back != (comes >= 5) || !back && comes > 0 {
				t.Errorf("%d of 6 young ones of a %s come back", comes, name)
			}
			b.exit(mother, entity.Discarded)
		}
	})
}

func TestGoatPicksItsVictims(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 6.5, 64, 0.5)
		e, m, g := b.farmGoat(0.5, 64, 0.5, farmNever, 0)
		m.kind = m.kind.like(m.kind.voice)
		m.kind.goals = []goal{goatRams(4)}
		b.put("goat", 0.5, 64, 7.5)
		rams := func(ticks int) (did bool) {
			for range ticks {
				g.rams = 0
				b.pass(1)
				did = did || g.phase != goatIdle
			}
			g.phase, m.mind.goals = goatIdle, 0
			b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
			b.pass(2)
			return did
		}
		p.Mode, p.Abilities.Invulnerable = Creative, true
		equal(t, "rams a creative player", rams(60), false)
		p.Mode, p.Abilities.Invulnerable = Survival, false
		b.rules.difficulty = peaceful
		equal(t, "rams in peace", rams(60), false)
		b.rules.difficulty = normal
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 20.5, Y: 64, Z: 0.5}})
		ghast, _ := b.put("ghast", 6.5, 64, 0.5)
		ghast.Logic.(*Mob).Still = true
		equal(t, "rams a ghast", rams(60), false)
		b.exit(ghast, entity.Discarded)
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 6.5, Y: 64, Z: 0.5}})
		b.blocks.Fill(3, 60, -20, 3, 63, 20, "air")
		equal(t, "rams across a ditch", rams(60), false)
		b.blocks.Fill(3, 63, -20, 3, 63, 20, "grass_block")
		b.until("it lowers its head", 40, func() bool { g.rams = 0; return g.phase == goatLowers })
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 6.5, Y: 64, Z: 2.5}})
		b.until("it gives up on one that moved", brainLooks+1, func() bool { return g.phase != goatLowers })
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 6.5, Y: 64, Z: 0.5}})
		equal(t, "leads it", b.Lead(e, p.Entity), true)
		equal(t, "rams on a lead", rams(60), false)
		b.Lead(e, nil)
		way := 0.1
		walks := false
		for i := range 60 {
			if i%20 == 0 {
				way = -way
			}
			b.Walk(p, geom.Vec3{X: 6.5, Y: 64, Z: p.Body.Pos.Z + way}, true)
			g.rams = 0
			b.pass(1)
			walks = walks || g.phase == goatRuns
		}
		equal(t, "rams a walking player", walks, false)
		b.pass(2)
		equal(t, "rams one that stands", rams(60), true)
	})
}

func TestGoatRests(t *testing.T) {
	d := dice(7)
	for _, c := range []struct {
		loud        bool
		least, most int32
	}{{false, 600, 6000}, {true, 100, 300}} {
		x, low, high := Goat{screams: c.loud}, c.most, c.least
		for range 50000 {
			n := x.goatRest(&d)
			low, high = min(low, n), max(high, n)
		}
		equal(t, "ticks between two runs", [2]int32{low, high}, [2]int32{c.least, c.most})
	}
}

func TestGoatVictimsBearIt(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		goat, x, _ := b.farmGoat(0.5, 64, 0.5, farmNever, farmNever)
		x.Still = true
		cub, _ := b.put("polar_bear", 4.5, 64, 4.5)
		b.SetGrowth(cub, -childhood)
		friend, y := b.put("polar_bear", 6.5, 64, 0.5)
		for name, bears := range map[string]bool{"polar_bear": true, "hoglin": false} {
			e, m := b.put(name, 1.5, 64, 0.5)
			goatButts(b.Entities, goat, x, &deed{other: e.ID, at: geom.Vec3{X: 1}})
			equal(t, name+" bears it", m.attacker == 0, bears)
			b.pass(6)
			equal(t, "whom a "+name+" and a bear hunt", [2]bool{m.mind.target == goat.ID && bears, y.mind.target == goat.ID}, [2]bool{})
			b.exit(e, entity.Discarded)
		}
		b.exit(friend, entity.Discarded)
		johnny, y := b.put("vindicator", -8.5, 64, 4.5)
		y.Nature.(*Vindicator).Johnny = true
		goatButts(b.Entities, goat, x, &deed{other: johnny.ID, at: geom.Vec3{X: 1}})
		b.until("Johnny hunts the goat", 100, func() bool { return y.mind.target == goat.ID })
	})
}

// TestNobodyAvengesARam hurts those whom others defend.
func TestNobodyAvengesARam(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, c := range []struct {
			name string
			put  func() (victim, friend *entity.Entity)
		}{
			{"a trader with a llama", func() (*entity.Entity, *entity.Entity) {
				trader, x := b.put("wandering_trader", 5.5, 64, 0.5)
				x.Still = true
				llama, _ := b.put("trader_llama", 6.5, 64, 2.5)
				b.Lead(llama, trader)
				return trader, llama
			}},
			{"a player with a wolf", func() (*entity.Entity, *entity.Entity) {
				wolf, _, _ := b.own(p, "wolf", 0.5, -2.5)
				return p.Entity, wolf
			}},
			{"a bee", func() (*entity.Entity, *entity.Entity) {
				bee, _ := b.put("bee", 5.5, 64, 0.5)
				friend, _ := b.put("bee", 5.5, 64, 2.5)
				return bee, friend
			}},
			{"a wolf", func() (*entity.Entity, *entity.Entity) {
				wolf, _ := b.put("wolf", 5.5, 64, 0.5)
				friend, _ := b.put("wolf", 5.5, 64, 2.5)
				return wolf, friend
			}},
		} {
			for _, kind := range [...]key.Key{goatButt, mobAttack} {
				angry := kind == mobAttack
				victim, friend := c.put()
				goat, m := b.put("goat", 2.5, 64, 0.5)
				m.Still = true
				b.pass(2 * hurtPause)
				b.Hurt(victim, Source{Type: b.Damage(kind).Type, By: goat}, 1)
				equal(t, c.name+" blames it for "+string(kind), LivingOf(victim).Attacker() == goat.ID, angry)
				hunts := false
				for n := 0; n < 60 && !hunts; n++ {
					b.pass(1)
					x := beeOf(friend)
					hunts = TargetOf(friend) == goat.ID || x != nil && x.foe == goat.ID
				}
				equal(t, "a friend of "+c.name+" hunts it for "+string(kind), hunts, angry)
				b.exit(friend, entity.Discarded)
				b.exit(goat, entity.Discarded)
				if victim != p.Entity {
					b.exit(victim, entity.Discarded)
				}
				b.pass(blameTicks + 1)
			}
		}
		goat, m := b.put("goat", 2.5, 64, 0.5)
		b.Hurt(goat, Source{Type: b.Damage(goatButt).Type, By: p.Entity}, 1)
		equal(t, "whom a goat blames", m.Attacker(), 0)
		equal(t, "a player gets the credit", m.ByPlayer(goat), true)
	})
}

func TestGoatPrefersWheat(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 7.5, 64, 0.5)
		e, _, g := b.farmGoat(0.5, 64, 0.5, farmNever, 0)
		b.until("it lowers its head", 60, func() bool { return g.phase == goatLowers })
		b.hold(p, "wheat", 1)
		b.until("it stops", brainLooks+1, func() bool { return g.phase == goatIdle })
		b.pass(1)
		equal(t, "ends", b.farmShown("END_RAM"), 1)
		b.until("it comes", 200, func() bool { return flat(e, p.Entity) < 3 })
		equal(t, "health", p.Health, float32(20))
		saved := b.again(e)
		equal(t, "saved pauses", [2]int32{number(farmMemory(saved, goatRammed), "value", 0), number(farmMemory(saved, goatLeapt), "value", 0)}, [2]int32{g.rams - 1, g.leaps - 1})
		equal(t, "pauses after loading", [2]int32{goatRecalls(saved, goatRammed), goatRecalls(saved, goatLeapt)}, [2]int32{g.rams, g.leaps})
	})
}

func TestGoatHorns(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			ground      string
			young, loud bool
			most        int32
		}{{"stone", false, false, 2}, {"stone", false, true, 2}, {"stone", true, false, 0}, {"white_wool", false, false, 0}} {
			ground, most := c.ground, c.most
			b.blocks.Fill(5, 64, -3, 5, 67, 4, ground)
			e, m, g := b.farmGoat(0.5, 64, 0.5, farmNever, farmNever)
			if g.screams = c.loud; c.young {
				b.SetGrowth(e, -childhood)
			}
			m.kind = m.kind.like(m.kind.voice)
			m.kind.goals = []goal{goatRams(4)}
			b.join("Anna", 20.5, 64, 0.5)
			had := b.dropped()["minecraft:goat_horn"]
			for range 3 {
				b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
				b.pass(2)
				g.phase, g.left, g.way, g.to = goatRuns, goatTires, geom.Vec3{X: 1}, geom.Vec3{X: 12.5, Y: 64, Z: 0.5}
				m.mind.goals = 1
				b.until("it is over", 100, func() bool { return g.phase == goatIdle })
				b.pass(2)
				g.rams = farmNever
			}
			equal(t, "horns after three runs into "+ground, b.dropped()["minecraft:goat_horn"]-had, most)
			tunes := map[any]bool{}
			for _, o := range slices.Collect(b.rooms[0].ents.All()) {
				if it, ok := o.Logic.(*Item); ok && b.isItem(it.Stack, "minecraft:goat_horn") {
					tune, _ := b.component(it.Stack, goatInstrument)
					tunes[tune] = true
					b.exit(o, entity.Discarded)
				}
			}
			if most > 0 {
				left, _ := e.Extra.Bool(goatLeft)
				right, _ := e.Extra.Bool(goatRight)
				equal(t, "horns left", left || right, false)
				equal(t, "shown horns", e.Meta[b.Types.Of(e.Type, "Goat", "DATA_HAS_LEFT_HORN")], any(false))
				equal(t, "tunes", len(tunes), 1)
				for tune := range tunes {
					name, _ := tune.(string)
					equal(t, "tune of a screaming one", b.data.Tagged(goatInstrument, "minecraft:screaming_goat_horns", b.data.ID(goatInstrument, key.Key(name))), c.loud)
				}
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// --- armadillos ---------------------------------------------------------------------------------------------------------

func TestArmadilloFears(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 5.5, 64, 0.5)
		p.Mode, p.Abilities.Invulnerable = Creative, true
		e, m := b.put("armadillo", 0.5, 64, 0.5)
		x := m.Nature.(*Armadillo)
		slot := b.Types.Of(e.Type, "Armadillo", "ARMADILLO_STATE")
		b.pass(40)
		equal(t, "state next to a walking player", x.State, armadilloIdle)
		run := func(on bool) { p.SetFlag(b.known.flags, flagSprinting, on) }
		run(true)
		b.until("it rolls up", brainLooks+1, func() bool { return x.State != armadilloIdle })
		b.until("it is a ball", armadilloRolls+2, func() bool { return x.State == armadilloScared })
		at := e.Body.Pos
		equal(t, "shown state", e.Meta[slot], any(uint8(armadilloScared)))
		equal(t, "mild", m.harmless(), true)
		first := armadilloRolls + b.until("it looks out", armadilloPeeks+armadilloPeeksMore, func() bool { return b.farmShown("ARMADILLO_PEEK") > 0 })
		if first < armadilloPeeks {
			t.Errorf("it looks out after %d ticks", first)
		}
		equal(t, "it stays", e.Body.Pos, at)
		for sound, heard := range map[key.Key]bool{"roll": true, "land": true, "peek": false} {
			equal(t, "sound "+string(sound), b.farmHeard("minecraft:entity.armadillo."+sound) > 0, heard)
		}
		b.again(e)
		run(false)
		if n := b.until("it unrolls", 100, func() bool { return x.State == armadilloUnrolling }); n > armadilloSafe || n <= armadilloSafe-armadilloWatches {
			t.Errorf("it unrolls after %d ticks", n)
		}
		landed := b.farmHeard("minecraft:entity.armadillo.land")
		run(true)
		b.until("it is frightened while it unrolls", brainLooks+1, func() bool { return x.State == armadilloScared })
		equal(t, "it lands without having rolled", b.farmHeard("minecraft:entity.armadillo.land"), landed)
		run(false)
		b.until("it unrolls again", armadilloSafe+1, func() bool { return x.State == armadilloUnrolling })
		b.until("it is idle", armadilloUnrolls+2, func() bool { return x.State == armadilloIdle })
		saved, _ := b.again(e).String("state")
		equal(t, "saved state", saved, "idle")
		equal(t, "mild", m.harmless(), false)
		b.put("zombie", 5.5, 64, 3.5)
		b.rules.difficulty = normal
		b.until("it fears the undead", brainLooks+1, func() bool { return x.State != armadilloIdle })
	})
}

func TestArmadilloShell(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 3.5, 64, 0.5)
		e, m := b.put("armadillo", 0.5, 64, 0.5)
		x := m.Nature.(*Armadillo)
		b.pass(2)
		edit(e, func(b *entity.Body) { b.Vel = geom.Vec3{X: 0.1, Y: -0.0784} })
		b.farmHit(p, e, 1)
		equal(t, "state after a blow", x.State, armadilloRolling)
		equal(t, "speed after a blow", e.Body.Vel, geom.Vec3{X: -float64(float32(0.4)), Y: 0.4})
		b.pass(20)
		equal(t, "it does not run", x.State, armadilloScared)
		was := m.Health
		b.farmHit(p, e, 7)
		equal(t, "damage of 7", was-m.Health, float32(3))
		equal(t, "sounds of both blows", b.farmHeard("minecraft:entity.armadillo.hurt_reduced"), 2)
		for _, why := range []key.Key{"minecraft:out_of_world", Killed} {
			b.pass(20)
			b.SetHealth(e, 12)
			b.Hurt(e, b.Damage(why), 7)
			equal(t, "damage of 7 by "+string(why), 12-m.Health, float32(3))
		}
		b.pass(20)
		b.Hurt(e, b.Damage(Killed), 1000)
		equal(t, "killed", m.Dead(), true)
	})
}

// TestArmadilloWithoutWill hits those that could not open again, and one that dies of it.
func TestArmadilloWithoutWill(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		cow, x := b.put("cow", 4.5, 64, 0.5)
		x.Still = true
		blow := Source{Type: b.Damage("minecraft:mob_attack").Type, By: cow}
		for what, does := range map[string]func(*Mob){
			"without AI": func(m *Mob) { m.Still = true }, "that is not aware": func(m *Mob) { m.Dull = true }, "that dies": func(m *Mob) { m.Health = 1 },
		} {
			e, m := b.put("armadillo", 0.5, 64, 0.5)
			b.pass(2)
			does(m)
			b.Hurt(e, blow, 1)
			b.pass(15)
			equal(t, "state of one "+what, m.Nature.(*Armadillo).State, armadilloIdle)
			if !m.Dead() {
				b.Hurt(e, blow, 5)
				equal(t, "health of one "+what, m.Health, float32(6))
			}
			b.exit(e, entity.Discarded)
		}
		equal(t, "sounds of rolling", b.farmHeard("minecraft:entity.armadillo.roll"), 0)
	})
}

// TestArmadilloRemembersBlows has a cow hit one and stay close or far away. Close by it is a threat for longer.
func TestArmadilloRemembersBlows(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 60.5, 64, 0.5)
		for far, last := range map[float64]int{4: 151, 10: 51} {
			cow, x := b.put("cow", 0.5+far, 64, 0.5)
			x.Still = true
			for range armadilloWatches {
				e, m := b.put("armadillo", 0.5, 64, 0.5)
				b.pass(2)
				b.Hurt(e, Source{Type: b.Damage("minecraft:mob_attack").Type, By: cow}, 1)
				n := b.until("it opens", 200, func() bool { return m.Nature.(*Armadillo).State == armadilloUnrolling })
				if n > last || n < last-armadilloWatches {
					t.Errorf("from %v blocks away it opens after %d ticks, not %d", far, n, last)
				}
				b.exit(e, entity.Discarded)
			}
			b.exit(cow, entity.Discarded)
		}
	})
}

// TestArmadilloShutsAgain frightens one that opens: its time until it looks out begins anew.
func TestArmadilloShutsAgain(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		_, m := b.put("armadillo", 0.5, 64, 0.5)
		x := m.Nature.(*Armadillo)
		b.pass(4)
		x.State, x.Shut, x.left, x.peek, x.alarm = armadilloUnrolling, true, 20, 3, 20
		b.pass(1)
		equal(t, "state", x.State, armadilloScared)
		b.pass(10)
		equal(t, "it looks out", b.farmShown("ARMADILLO_PEEK"), 0)
		if x.peek < armadilloPeeks-12 {
			t.Errorf("it looks out in %d ticks", x.peek)
		}
	})
}

func TestArmadilloStaysIdle(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 5.5, 64, 0.5)
		p.Mode, p.Abilities.Invulnerable = Creative, true
		p.SetFlag(b.known.flags, flagSprinting, true)
		b.blocks.Fill(-6, 60, -6, 3, 66, 6, "water")
		e, m := b.put("armadillo", 0.5, 63, 0.5)
		x := m.Nature.(*Armadillo)
		for range 100 {
			if b.pass(1); x.State != armadilloIdle && m.fluids.Water > 0 {
				t.Fatal("it rolls up in water")
			}
		}
		b.exit(e, entity.Discarded)
		e, m = b.put("armadillo", 5.5, 64, 4.5)
		x = m.Nature.(*Armadillo)
		b.until("it rolls up", brainLooks+armadilloRolls, func() bool { return x.State == armadilloScared })
		b.afflict(e, "poison", 0, 100)
		b.pass(30)
		equal(t, "state when it is poisoned", x.State, armadilloScared)
		b.RemoveEffect(e, b.effect("poison"), ByOrder)
		b.Hurt(e, b.Damage("minecraft:hot_floor"), 3)
		equal(t, "state when it is burnt", x.State, armadilloIdle)
		turns := 0
		b.until("it panics", brainLooks+1, func() bool { return m.mind.brain.fears > 0 })
		for b.pass(1); m.mind.brain.fears > 0; b.pass(1) {
			if x.State != armadilloIdle {
				turns++
			}
		}
		equal(t, "ticks rolled up in a panic", turns, 0)
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 5.5, Y: 64, Z: 4.5}})
		b.until("it rolls up again", 60, func() bool { return x.State == armadilloScared })
		equal(t, "leads it", b.Lead(e, p.Entity), true)
		b.until("a lead opens it", 3, func() bool { return x.State == armadilloIdle })
		b.pass(20)
		equal(t, "state on a lead", x.State, armadilloIdle)
	})
}

func TestArmadilloOpens(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 3.5, 64, 0.5)
		p.SetFlag(b.known.flags, flagSprinting, true)
		for _, c := range []struct {
			what  string
			y     int32
			opens bool
		}{{"air", 64, false}, {"water", 64, true}, {"lava", 64, true}, {"cactus", 64, true}, {"fire", 64, true}} {
			e, m := b.put("armadillo", 0.5, 64, 0.5)
			m.SetBase(b.known.maxHealth, 100)
			b.SetHealth(e, 100)
			x := m.Nature.(*Armadillo)
			b.until("it is a ball", 40, func() bool { return x.State == armadilloScared })
			b.blocks.Put(0, c.y, 0, c.what)
			opened := false
			for range 5 {
				b.pass(1)
				opened = opened || x.State == armadilloIdle
			}
			equal(t, c.what+" opens it", opened, c.opens)
			b.blocks.Put(0, 63, 0, "grass_block")
			b.blocks.Put(0, 64, 0, "air")
			b.exit(e, entity.Discarded)
		}
	})
}

func TestArmadilloThreats(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 3.5, 64, 0.5)
		sprint := func() { p.SetFlag(b.known.flags, flagSprinting, true) }
		for _, c := range []struct {
			what  string
			do    func(e *entity.Entity, m *Mob)
			rolls bool
		}{
			{"nothing", func(*entity.Entity, *Mob) {}, false},
			{"a rider", func(*entity.Entity, *Mob) {
				horse, _ := b.put("horse", 3.5, 64, 0.5)
				horse.Logic.(*Mob).Still = true
				equal(t, "mounts", b.Mount(p.Entity, horse), true)
			}, true},
			{"a spectator", func(*entity.Entity, *Mob) { sprint(); p.Mode = Spectator }, false},
			{"somebody far above", func(*entity.Entity, *Mob) {
				sprint()
				b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 3.5, Y: 70, Z: 0.5}})
			}, false},
			{"a runner while it panics", func(_ *entity.Entity, m *Mob) { sprint(); m.mind.brain.fears = farmNever }, false},
			{"a runner while it is in love", func(_ *entity.Entity, m *Mob) { sprint(); m.Love = 600 }, true},
		} {
			e, m := b.put("armadillo", 0.5, 64, 0.5)
			c.do(e, m)
			rolled := false
			for range brainLooks + 1 {
				b.pass(1)
				rolled = rolled || m.Nature.(*Armadillo).State != armadilloIdle
			}
			equal(t, "it rolls up from "+c.what, rolled, c.rolls)
			if rolled {
				equal(t, "love of a ball", m.Love, int32(0))
				b.hold(p, "spider_eye", 1)
				equal(t, "a ball eats", b.Interact(p, e, Touch{}) || m.Love > 0, false)
			}
			b.Dismount(p.Entity)
			p.Mode = Survival
			p.SetFlag(b.known.flags, flagSprinting, false)
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 3.5, Y: 64, Z: 0.5}})
			b.exit(e, entity.Discarded)
		}
	})
}

func TestArmadilloScutes(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 1.5, 64, 0.5)
		e, m := b.put("armadillo", 0.5, 64, 0.5)
		scutes := func() int32 { return b.dropped()["minecraft:armadillo_scute"] }
		b.hold(p, "brush", 1)
		for n := range int32(2) {
			equal(t, "brushes", b.Interact(p, e, Touch{}), true)
			equal(t, "scutes", scutes(), n+1)
			equal(t, "wear", b.env.Items.Damage(p.Inventory.Get(p.Held)), armadilloBrush*(n+1))
		}
		b.SetGrowth(e, -childhood)
		equal(t, "brushes a baby", b.Interact(p, e, Touch{}), false)
		b.SetGrowth(e, 0)
		x := m.Nature.(*Armadillo)
		b.pass(1)
		if x.Scute < 5998 || x.Scute > 12000 {
			t.Errorf("a scute in %d ticks", x.Scute)
		}
		fresh := b.Spawn(b.level, e.Type, geom.Vec3{X: 5.5, Y: 64, Z: 5.5}, Summoned)
		if x := number(b.Save(fresh), "scute_time", 0); x < 6000 || x >= 12000 {
			t.Errorf("a new one saves %d ticks", x)
		}
		b.exit(fresh, entity.Discarded)
		x.Scute = 3
		saved := b.again(e)
		equal(t, "saved time", number(saved, "scute_time", 0), int32(3))
		b.pass(4)
		equal(t, "scutes after shedding", scutes(), int32(3))
		equal(t, "sound", b.farmHeard("minecraft:entity.armadillo.scute_drop"), 1)
		b.rules.off["minecraft:mob_drops"] = true
		x.Scute = 2
		b.pass(4)
		equal(t, "scutes when beings drop nothing", scutes(), int32(3))
		equal(t, "sound when beings drop nothing", b.farmHeard("minecraft:entity.armadillo.scute_drop"), 1)
		if x.Scute < 5990 {
			t.Errorf("the next scute in %d ticks", x.Scute)
		}
		b.SetGrowth(e, -childhood)
		x.Scute = 2
		b.pass(4)
		equal(t, "time of a baby", x.Scute, int32(2))
	})
}

func TestDispensersBrushArmadillos(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		brush := b.stack("brush", 1)
		equal(t, "a dispenser knows what to do", slices.Equal(b.data.Dispense[brush.Item].Kinds, []string{"brush_armadillo"}), true)
		uses := func(st item.Stack) (left item.Stack, ok bool) {
			return b.Dispense("brush_armadillo", Dispenser{Level: b.level, At: geom.BlockPos{Y: 64}, Way: geom.South, Item: st})
		}
		b.put("cow", 0.5, 64, 1.5)
		e, m := b.put("armadillo", 0.5, 64, 1.5)
		b.SetGrowth(e, -childhood)
		left, ok := uses(brush)
		equal(t, "brushes a baby and a cow", [2]any{ok, left}, [2]any{false, brush})
		b.SetGrowth(e, 0)
		for n, state := range []armadilloState{armadilloIdle, armadilloScared} {
			m.Nature.(*Armadillo).State = state
			left, ok = uses(brush)
			equal(t, "wear of the brush", [2]any{ok, b.env.Items.Damage(left)}, [2]any{true, int32(armadilloBrush)})
			equal(t, "scutes", b.dropped()["minecraft:armadillo_scute"], int32(n+1))
		}
		equal(t, "sounds", b.farmHeard("minecraft:entity.armadillo.brush"), 2)
		sound, _ := last[*out.Sound](b.audience.near)
		equal(t, "volume and pitch", [2]float32{sound.Volume, sound.Pitch}, [2]float32{1, 1})
		for damage, stays := range map[int32]bool{47: true, 48: false} {
			left, ok = uses(b.env.Items.WithDamage(brush, damage))
			equal(t, fmt.Sprint("a brush with a damage of ", damage, " lasts"), [2]bool{ok, left.Count > 0}, [2]bool{true, stays})
		}
	})
}

func TestArmadilloAndSpiders(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		for _, rolled := range []bool{true, false} {
			e, m := b.put("armadillo", 0.5, 64, 0.5)
			m.Still = true
			m.Nature.(*Armadillo).Shut = rolled
			spider, x := b.put("spider", 2.5, 64, 0.5)
			fled := false
			for range 60 {
				b.pass(1)
				fled = fled || x.mind.feared == e.ID
			}
			equal(t, "a spider runs", fled, !rolled)
			b.exit(e, entity.Discarded)
			b.exit(spider, entity.Discarded)
		}
	})
}

// --- sniffers -----------------------------------------------------------------------------------------------------------

func TestSnifferDigs(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		e, m := b.put("sniffer", 0.5, 64, 0.5)
		x := m.Nature.(*Sniffer)
		found := func() (n int32) {
			for name, count := range b.dropped() {
				if name != "minecraft:torchflower_seeds" && name != "minecraft:pitcher_pod" {
					t.Fatalf("it found %s", name)
				}
				n += count
			}
			return n
		}
		slot := b.Types.Of(e.Type, "Sniffer", "DATA_STATE")
		states := []any{e.Meta[slot]}
		b.until("it is happy and done", 20000, func() bool {
			if now := e.Meta[slot]; now != states[len(states)-1] && now != any(uint8(snifferScents)) {
				states = append(states, now)
			}
			if now := len(states) - 1; states[now] == any(uint8(snifferIdles)) && !slices.Contains(states, any(uint8(snifferDigs))) {
				states = states[now:] // it has found no place to dig
				b.quiet()
			}
			return len(states) > 2 && states[len(states)-1] == any(uint8(snifferIdles))
		})
		want := []snifferState{snifferIdles, snifferSniffs, snifferLooksFor, snifferDigs, snifferRises, snifferHappy, snifferIdles}
		equal(t, "states", len(states), len(want))
		for i := range want {
			equal(t, "state", states[i], any(uint8(want[i])))
		}
		equal(t, "finds", found(), int32(1))
		equal(t, "sound of digging", b.farmShown("SNIFFER_DIGGING_SOUND"), 1)
		for sound, times := range map[key.Key]int{"sniffing": 1, "searching": 0, "drop_seed": 1, "digging_stop": 1, "happy": 1} {
			equal(t, "sound "+string(sound), b.farmHeard("minecraft:entity.sniffer."+sound), times)
		}
		saved := b.again(e)
		cooldown, _ := farmMemory(saved, snifferCooldown).Int64("ttl")
		equal(t, "saved pause", cooldown, int64(x.wait))
		left := x.wait
		if left < snifferPause-snifferBuried-20-snifferRising-100-snifferJoy || left > snifferPause {
			t.Errorf("a pause of %d ticks", left)
		}
		finds := func() int { return b.farmHeard("minecraft:entity.sniffer.drop_seed") }
		b.pass(int(left) - 1)
		equal(t, "finds during the pause", finds(), 1)
		equal(t, "searches during the pause", x.state > snifferScents, false)
		b.until("it finds something again", 20000, func() bool { return finds() == 2 })
	})
}

// TestSnifferScents has sniffers smell the air between two searches and as children, also while they walk.
func TestSnifferScents(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		for _, growth := range []int32{0, -snifferChildhood} {
			e, m := b.put("sniffer", 0.5, 64, 0.5)
			b.SetGrowth(e, growth)
			x := m.Nature.(*Sniffer)
			if growth == 0 {
				x.wait = farmNever
			}
			slot := b.Types.Of(e.Type, "Sniffer", "DATA_STATE")
			b.audience.near = nil
			scents, walks := 0, 0
			for range 9000 {
				was := e.Body.Pos
				if b.pass(1); x.state == snifferScents {
					equal(t, "shown state", e.Meta[slot], any(uint8(snifferScents)))
					scents++
					if e.Body.Pos != was {
						walks++
					}
				} else if x.state != snifferIdles {
					t.Fatal("it searches")
				}
			}
			if scents < 5000 || scents > 7000 || walks < 1000 {
				t.Errorf("growth %d: it scents in %d of 9000 ticks and walks in %d of them", growth, scents, walks)
			}
			if n := b.farmHeard("minecraft:entity.sniffer.scenting"); n < 80 || n > 125 {
				t.Errorf("growth %d: %d scents in 9000 ticks", growth, n)
			}
			b.exit(e, entity.Discarded)
		}
		e, m := b.put("sniffer", 0.5, 64, 0.5)
		x, flees := m.Nature.(*Sniffer), func() bool { return m.mind.brain.fears > 0 }
		x.wait = farmNever
		b.until("it scents", 2000, func() bool { return x.state == snifferScents })
		b.Hurt(e, b.Damage(playerAttack), 1)
		b.until("it flees", brainLooks+1, flees)
		for b.pass(2); flees(); b.pass(1) {
			equal(t, "state while it flees", x.state, snifferIdles)
		}
		b.exit(e, entity.Discarded)
		p, _ := b.join("Berta", 3.5, 64, 0.5)
		b.hold(p, "torchflower_seeds", 1)
		_, m = b.put("sniffer", 0.5, 64, 0.5)
		b.pass(brainLooks + 3)
		for range 400 {
			b.pass(1)
			equal(t, "state in front of food", m.Nature.(*Sniffer).state, snifferIdles)
		}
	})
}

func TestSnifferSearchesOnSteps(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		for x := int32(-30); x < 30; x += 6 {
			b.blocks.Fill(x, 64, -30, x+2, 64, 30, "grass_block")
		}
		digs := 0
		for range 10 {
			e, m := b.put("sniffer", 0.5, 65, 0.5)
			x, searched := m.Nature.(*Sniffer), false
			b.until("it has searched", 20000, func() bool {
				searched = searched || x.state == snifferLooksFor
				return searched && x.state != snifferLooksFor
			})
			if x.state == snifferDigs {
				digs++
			}
			b.exit(e, entity.Discarded)
		}
		if digs < 6 {
			t.Errorf("%d of 10 searches ended with digging", digs)
		}
	})
}

func TestSnifferFindsNothing(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 20.5, 64, 0.5)
		b.blocks.Fill(-48, 63, -48, 48, 63, 48, "stone")
		b.blocks.Fill(1, 63, 1, 6, 63, 6, "grass_block")
		e, m := b.put("sniffer", 0.5, 64, 0.5)
		x := m.Nature.(*Sniffer)
		for i := range int32(36) {
			x.dug = append(x.dug, Spot{e.Dim, geom.BlockPos{X: 1 + i%6, Y: 64, Z: 1 + i/6}})
		}
		for range 2 { // it has no rest from that
			b.until("it sniffs", 20000, func() bool { return x.state == snifferSniffs })
			b.until("it gives up", 90, func() bool { return x.state != snifferSniffs })
			equal(t, "goes on", x.state > snifferScents, false)
			equal(t, "pause", x.wait, int32(0))
		}
		b.until("it sniffs again", 20000, func() bool { return x.state == snifferSniffs })
		b.Move(p.Entity, Place{Level: b.level, Pos: plus(e.Body.Pos, geom.Vec3{X: 2})})
		equal(t, "leads it", b.Lead(e, p.Entity), true)
		b.until("a lead ends the search", 4, func() bool { return x.state <= snifferScents })
		b.Lead(e, nil)
		x.dug = nil
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
		b.until("it digs where it has not dug yet", 20000, func() bool {
			if between(e.Body.Pos, geom.Vec3{X: 4, Y: 64, Z: 4}) > 8*8 { // it has left the grass
				b.setPlace(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
			}
			if x.state == snifferIdles {
				x.wait = 0
			}
			return x.state == snifferDigs
		})
	})
}

func TestSnifferRemembers(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		e, m := b.put("sniffer", 0.5, 64, 0.5)
		x := m.Nature.(*Sniffer)
		var all []Spot
		for len(all) < snifferKnows+3 {
			b.until("it digs", 20000, func() bool {
				if x.state == snifferIdles {
					x.wait = 0
				}
				return x.state == snifferDigs
			})
			at := x.dug[len(x.dug)-1]
			for _, old := range all[max(len(all)-snifferKnows, 0):] {
				if at == old {
					t.Fatalf("it digs at %v again", at.Pos)
				}
			}
			all = append(all, at)
			b.until("it is done", 400, func() bool { return x.state != snifferDigs })
		}
		equal(t, "places", len(x.dug), snifferKnows)
		saved := b.again(e)
		list, _ := farmMemory(saved, snifferExplored).List("value")
		equal(t, "saved places", list.Len(), snifferKnows)
	})
}

func TestSnifferEggs(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 2.5, 64, 2.5)
		one, x := b.put("sniffer", 0.5, 64, 0.5)
		two, y := b.put("sniffer", 4.5, 64, 0.5)
		x.Nature.(*Sniffer).wait, y.Nature.(*Sniffer).wait = farmNever, farmNever
		b.hold(p, "torchflower_seeds", 4)
		equal(t, "feeds", [2]bool{b.Interact(p, one, Touch{}), b.Interact(p, two, Touch{})}, [2]bool{true, true})
		b.until("there is an egg", 600, func() bool { return b.dropped()["minecraft:sniffer_egg"] == 1 })
		b.pass(5)
		equal(t, "sniffers", len(b.of("sniffer")), 2)
		equal(t, "eggs", b.dropped()["minecraft:sniffer_egg"], int32(1))
		equal(t, "they rest", x.Growth > 0 && y.Growth > 0, true)
		equal(t, "sound", b.farmHeard("minecraft:block.sniffer_egg.plop"), 1)
		b.hold(p, "sniffer_spawn_egg", 1)
		equal(t, "hatches", b.Interact(p, one, Touch{}), true)
		for _, e := range b.of("sniffer") {
			if m := e.Logic.(*Mob); m.Baby() {
				if m.Growth > -snifferChildhood+10 {
					t.Errorf("a childhood of %d ticks", -m.Growth)
				}
				b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 9.5, Y: 64, Z: 0.5}})
				b.pass(300)
				equal(t, "a baby searches", m.Nature.(*Sniffer).state > snifferScents, false)
				equal(t, "whom a baby follows", m.mind.parent, entity.ID(0))
				return
			}
		}
		t.Error("no baby")
	})
}

// --- polar bears --------------------------------------------------------------------------------------------------------

func TestBearGuardsItsCub(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 3.5, 64, 0.5)
		e, m := b.put("polar_bear", 0.5, 64, 0.5)
		b.pass(200)
		equal(t, "health next to a bear alone", p.Health, float32(20))
		equal(t, "whom it hunts", m.mind.target, entity.ID(0))
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
		cub, _ := b.put("polar_bear", 0.5, 64, 4.5)
		b.SetGrowth(cub, -childhood)
		b.rules.difficulty = peaceful
		b.pass(100)
		equal(t, "whom it hunts in peace", m.mind.target, entity.ID(0))
		b.rules.difficulty = normal
		slot, reared := b.Types.Of(e.Type, "PolarBear", "DATA_STANDING_ID"), 0
		b.until("it hits", 300, func() bool {
			if e.Meta[slot] == any(true) {
				reared++
			}
			return p.Health < 20
		})
		equal(t, "health", p.Health, float32(14))
		if reared < bearRises-2 {
			t.Errorf("it stood for %d ticks", reared)
		}
		equal(t, "sound", b.farmHeard("minecraft:entity.polar_bear.warning") > 0, true)
		b.pass(1)
		equal(t, "it stands after the hit", e.Meta[slot], any(false))
	})
}

func TestBearWarnsNowAndThen(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 2.5, 64, 0.5)
		e, _ := b.put("polar_bear", 0.5, 64, 0.5)
		hits := 0
		for range 400 {
			b.SetTarget(e, p.Entity, AtPlayer)
			if b.pass(1); p.Health < 20 {
				hits++
				b.SetHealth(p.Entity, 20)
			}
		}
		if warned := b.farmHeard("minecraft:entity.polar_bear.warning"); hits < 11 || warned < 5 || warned > 10 {
			t.Errorf("%d hits and %d warnings in 400 ticks", hits, warned)
		}
		equal(t, "breeds", b.Breed(e), false)
	})
}

func TestBearSeesNothingBehindWalls(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 5.5, 64, 0.5)
		b.blocks.Fill(3, 64, -10, 3, 70, 10, "stone")
		_, m := b.put("polar_bear", 0.5, 64, 0.5)
		m.kind = m.kind.like("polar_bear")
		m.kind.goals = nil
		cub, x := b.put("polar_bear", 0.5, 64, 4.5)
		b.SetGrowth(cub, -childhood)
		x.Still = true
		b.pass(100)
		equal(t, "whom it hunts through a wall", m.mind.target, entity.ID(0))
		b.blocks.Fill(3, 64, -10, 3, 70, 10, "air")
		b.until("it hunts", 400, func() bool { return m.mind.target == p.ID })
	})
}

func TestBearCallsOthers(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 2.5, 64, 0.5)
		hunts := func(e *entity.Entity) bool { return e.Logic.(*Mob).mind.target == p.ID }
		cub, _ := b.put("polar_bear", 0.5, 64, 0.5)
		b.SetGrowth(cub, -childhood)
		near, _ := b.put("polar_bear", 0.5, 64, 19.5)
		far, _ := b.put("polar_bear", 0.5, 64, -22.5)
		other, _ := b.put("polar_bear", 4.5, 64, 4.5)
		b.SetGrowth(other, -childhood)
		b.rules.difficulty = peaceful
		b.farmHit(p, cub, 1)
		equal(t, "they come in peace", hunts(near), false)
		b.rules.difficulty, p.Abilities.Invulnerable = normal, true
		b.farmHit(p, cub, 2)
		equal(t, "they come for somebody invulnerable", hunts(near), false)
		p.Abilities.Invulnerable = false
		b.farmHit(p, cub, 3)
		equal(t, "they come for a cub", [3]bool{hunts(near), hunts(far), hunts(other)}, [3]bool{true, false, false})
		b.pass(20)
		equal(t, "a cub strikes back", hunts(cub), false)
		equal(t, "a cub runs", cub.Logic.(*Mob).scared > cub.Age, true)
		for _, e := range []*entity.Entity{cub, near, far, other} {
			b.exit(e, entity.Discarded)
		}
		for _, young := range []bool{true, false} {
			dies, _ := b.put("polar_bear", 0.5, 64, 0.5)
			sees, _ := b.put("polar_bear", 0.5, 64, 9.5)
			small, _ := b.put("polar_bear", 0.5, 64, -5.5)
			b.SetGrowth(small, -childhood)
			if young {
				b.SetGrowth(dies, -childhood)
			}
			b.farmHit(p, dies, 1000)
			equal(t, "others come for one that is dead", hunts(sees), false)
			for _, e := range []*entity.Entity{dies, sees, small} {
				b.exit(e, entity.Discarded)
			}
		}
		for _, withCub := range []bool{false, true} {
			one, _ := b.put("polar_bear", 0.5, 64, 0.5)
			two, _ := b.put("polar_bear", 0.5, 64, 9.5)
			small, _ := b.put("polar_bear", 0.5, 64, -5.5)
			if withCub {
				b.SetGrowth(small, -childhood)
			}
			b.farmHit(p, one, 1)
			equal(t, "others come for a grown one", hunts(two), false)
			b.pass(2)
			equal(t, "it strikes back", hunts(one), true)
			for _, e := range []*entity.Entity{one, two, small} {
				b.exit(e, entity.Discarded)
			}
		}
	})
}

// TestBearGuardsCubs has a player and a cub at some places around a bear.
func TestBearGuardsCubs(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 40.5, 64, 0.5)
		for _, c := range []struct {
			sees, far, cub float64
			hunts          bool
		}{
			{20, 9.5, 3, true}, {20, 10.5, 3, false}, {40, 17, 3, true}, {40, 21.5, 3, false}, {20, 5, 8.5, true}, {20, 5, 9.5, false}, {20, 5, 0, false},
		} {
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5 + c.far, Y: 64, Z: 0.5}})
			e, m := b.put("polar_bear", 0.5, 64, 0.5)
			m.SetBase(b.known.followRange, c.sees)
			m.SetBase(b.known.speed, 0)
			all := []*entity.Entity{e}
			if c.cub > 0 {
				cub, x := b.put("polar_bear", 0.5, 64, 0.5+c.cub)
				b.SetGrowth(cub, -childhood)
				x.Still = true
				all = append(all, cub)
			}
			took, hunts := 0, false
			for ; took < 600 && !hunts; took++ {
				b.pass(1)
				hunts = m.mind.target == p.ID
			}
			equal(t, fmt.Sprintf("hunts a player %g blocks away with a cub %g blocks away when it sees %g far", c.far, c.cub, c.sees), hunts, c.hunts)
			for _, e := range all {
				b.exit(e, entity.Discarded)
			}
		}
	})
}

// TestBearsLookNowAndThen measures how long bears need to notice somebody close to a cub.
func TestBearsLookNowAndThen(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 5.5, 64, 0.5)
		cub, x := b.put("polar_bear", 0.5, 64, 3.5)
		b.SetGrowth(cub, -childhood)
		x.Still = true
		sum := 0
		for range 400 {
			e, m := b.put("polar_bear", 0.5, 64, 0.5)
			m.Modify(b.known.speed, out.Modifier{Key: "test:slow", Amount: -1, Op: 1}, false) // or it may leave the cub
			sum += b.until("it aims", 1000, func() bool { return m.mind.target == p.ID })
			b.exit(e, entity.Discarded)
		}
		if mean := float64(sum) / 400; mean < 17 || mean > 24 {
			t.Errorf("a bear aims after %.1f ticks", mean)
		}
	})
}

func TestBearFights(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.decide(func(set *Settings) { set.Pushes = 0 })
		p, _ := b.join("Anna", 6.5, 64, 0.5)
		e, m := b.put("polar_bear", 0.5, 64, 0.5)
		b.pass(4)
		b.SetTarget(e, p.Entity, AtPlayer)
		b.until("it sets out", 21, func() bool { return m.mind.pace == bearRuns })
		equal(t, "it is shown to fight", e.Flag(b.known.mobFlags, mobAngry), true)
		b.audience.near = nil
		b.until("it hits", 100, func() bool { return p.Health < 20 })
		stands := 0
		for range 400 {
			at := e.Body.Pos
			b.pass(1)
			if e.Body.Pos == at {
				stands++
			}
			b.SetHealth(p.Entity, 20)
		}
		if stands < 250 {
			t.Errorf("it stands for %d of 400 ticks next to its prey", stands)
		}
		for _, sent := range b.audience.near {
			if _, ok := sent.(*out.Animation); ok {
				t.Fatal("it swings its arm")
			}
		}
	})
}

// TestBearHitsAtOnce: one that begins beside its prey hits in the same tick, one that has to get there 20 ticks after it is close.
func TestBearHitsAtOnce(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.pass(1)
		for _, far := range []float64{1.8, 9} {
			p, _ := b.join("Anna", 0.5+far, 64, 0.5)
			e, _ := b.put("polar_bear", 0.5, 64, 0.5)
			b.SetTarget(e, p.Entity, AtPlayer)
			begins, close, hits := 0, 0, 0
			for n := 1; hits == 0 && n < 200; n++ {
				b.pass(1)
				if begins == 0 && e.Flag(b.known.mobFlags, mobAngry) {
					begins = n
				}
				if front := bearFront + float64(p.Body.Size.Width); close == 0 && between(p.Body.Pos, e.Body.Pos) <= front*front {
					close = n
				}
				if p.Health < 20 {
					hits = n
				}
			}
			if far < bearFront {
				equal(t, "it hits as it begins", hits, begins)
			} else if n := hits - close; n < 19 || n > 21 {
				t.Errorf("it hits %d ticks after it is close", n)
			}
			b.exit(e, entity.Discarded)
			b.Leave(p)
		}
	})
}

// TestBearGetsReady keeps a bear at a distance from its prey: only from close by it rises.
func TestBearGetsReady(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		for far, rises := range map[float64]bool{3.5: true, 3.7: false} {
			p, _ := b.join("Anna", 0.5+far, 64, 0.5)
			e, m := b.put("polar_bear", 0.5, 64, 0.5)
			b.SetTarget(e, p.Entity, AtPlayer)
			rose := false
			for range 60 {
				edit(e, func(x *entity.Body) { x.Pos = geom.Vec3{X: 0.5, Y: 64, Z: 0.5} })
				b.pass(1)
				rose = rose || m.Nature.(*PolarBear).rears
			}
			equal(t, fmt.Sprintf("it rises %v blocks away", far), rose, rises)
			equal(t, "health", p.Health, float32(20))
			b.exit(e, entity.Discarded)
			b.Leave(p)
		}
	})
}

func TestBearPanics(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 40.5, 64, 0.5)
		for cause, flees := range map[key.Key]bool{"minecraft:cactus": true, "minecraft:lightning_bolt": true, playerAttack: false} {
			e, m := b.put("polar_bear", 0.5, 64, 0.5)
			b.Hurt(e, Source{Type: b.Damage(cause).Type, By: p.Entity}, 1)
			fled := false
			for range 20 {
				b.pass(1)
				fled = fled || m.mind.pace == 2
			}
			equal(t, "it flees from "+string(cause), fled, flees)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestBearHuntsFoxes(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		e, m := b.put("polar_bear", 0.5, 64, 0.5)
		fox, x := b.put("fox", 6.5, 64, 0.5)
		x.Still = true
		b.until("it hunts the fox", 600, func() bool { return m.mind.target == fox.ID })
		m.mind.target = 0
		b.SetGrowth(e, -childhood)
		hunts := false
		for range 600 {
			b.pass(1)
			hunts = hunts || m.mind.target == fox.ID
		}
		equal(t, "a baby hunts", hunts, b.locks[e.Type] == entity.NoSlot)
	})
}

func TestBearStaysAngry(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		now := int64(1000)
		b.env.Clock = func(*tick.Level) int64 { return now }
		p, _ := b.join("Anna", 6.5, 64, 0.5)
		e, _ := b.put("polar_bear", 0.5, 64, 0.5)
		b.farmHit(p, e, 1)
		b.pass(2)
		saved := b.again(e)
		b.exit(e, entity.Discarded)
		for wait, angry := range map[int64]bool{10: true, rage + rageMore + 10: false} {
			now = 1000 + wait
			fresh, err := b.Load(saved.Clone())
			if err != nil {
				t.Fatal(err)
			}
			if err := b.Enter(fresh, b.level); err != nil {
				t.Fatal(err)
			}
			b.pass(6)
			equal(t, "it hunts whom it hated", fresh.Logic.(*Mob).mind.target == p.ID, angry)
			equal(t, "it is angry", fresh.Logic.(*Mob).Nature.(*PolarBear).Until != calm, angry)
			b.exit(fresh, entity.Discarded)
		}
	})
}

// TestBearsFume sets a bear on a fox and has a player hit another one, and looks how long they are angry.
func TestBearsFume(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		b := newPackLab(t, v, &testSky{})
		now := int64(1000)
		b.env.Clock = func(*tick.Level) int64 { return now }
		p, _ := b.join("Anna", 40.5, 64, 0.5)
		for _, who := range []string{"fox", "player"} {
			e, m := b.put("polar_bear", 0.5, 64, 0.5)
			foe := p.Entity
			if who == "fox" {
				o, x := b.put("fox", 6.5, 64, 0.5)
				foe, x.Still = o, true
			} else {
				b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 6.5, Y: 64, Z: 0.5}})
				b.farmHit(p, e, 1)
			}
			b.until("it hunts the "+who, 600, func() bool { return m.mind.target == foe.ID })
			b.pass(2)
			x, ends := m.Nature.(*PolarBear), map[int64]bool{}
			equal(t, "angry at the "+who, x.At, foe.UUID)
			for range 40 {
				now++
				b.pass(1)
				if ends[x.Until] = true; x.Until < now+rage || x.Until > now+rage+rageMore {
					t.Errorf("angry at the %s for %d ticks", who, x.Until-now)
				}
			}
			if len(ends) < 30 {
				t.Errorf("the end of the anger at the %s moves %d times", who, len(ends))
			}
			if who == "player" {
				b.SetMode(p, Creative)
				b.pass(3)
				equal(t, "angry at one in creative", x.raging(now), v == "1.21.11")
			} else {
				b.exit(foe, entity.Discarded)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestBearsForgiveTheDead(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 3.5, 64, 0.5)
		for _, forgives := range []bool{true, false} {
			b.rules.off["minecraft:forgive_dead_players"] = !forgives
			e, m := b.put("polar_bear", 0.5, 64, 0.5)
			b.farmHit(p, e, 1)
			b.until("it is angry", 10, func() bool { return m.mind.target == p.ID })
			b.Hurt(p.Entity, b.Damage(Killed), 1000)
			b.pass(5)
			equal(t, "it hates a dead player", m.Nature.(*PolarBear).Until != calm, !forgives)
			b.Respawn(p, Place{Level: b.level, Pos: geom.Vec3{X: 6.5, Y: 64, Z: 0.5}})
			b.pass(40)
			equal(t, "it hunts one who is back", m.mind.target == p.ID, !forgives)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestBearSwims compares with the way of a bear that sets out for a player: it moves .0061 blocks at first and .247 in the 86th tick.
func TestBearSwims(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 18.5, 64, 0.5)
		b.blocks.Fill(-10, 60, -4, 17, 63, 4, "water")
		e, m := b.put("polar_bear", 0.5, 63, 0.5)
		edit(e, func(b *entity.Body) { b.Vel.X = -0.4 })
		b.pass(4)
		if v := e.Body.Vel.X; v > -0.36 || v < -0.38 {
			t.Errorf("it still drifts with %.3f", v)
		}
		edit(e, func(b *entity.Body) { b.Vel = geom.Vec3{} })
		b.SetTarget(e, p.Entity, AtPlayer)
		b.until("it sets out", 60, func() bool { return e.Body.Vel.X > 0 })
		b.pass(84)
		at := e.Body.Pos
		b.pass(1)
		if pace := e.Body.Pos.X - at.X; pace < 0.235 || pace > 0.26 || m.fluids.Water <= 0 {
			t.Errorf("it swims %.3f blocks in a tick", pace)
		}
	})
}

// --- pandas -------------------------------------------------------------------------------------------------------------

// farmPanda puts a panda with the given genes somewhere.
func (b *lab) farmPanda(first, second string, x, y, z float64) (*entity.Entity, *Mob, *Panda) {
	e, m := b.put("panda", x, y, z)
	e.Extra.Put(pandaMain, first).Put(pandaHidden, second)
	b.pandaGrows(e, m)
	b.present(e, m)
	return e, m, m.Nature.(*Panda)
}

// pandaShares are how often each gene appears, of 16.
var pandaShares = [...]struct {
	name  string
	share int
}{{pandaNormal, 5}, {pandaWeak, 5}, {pandaBrown, 2}, {pandaAggressive, 1}, {pandaLazy, 1}, {pandaWorried, 1}, {pandaPlayful, 1}}

func TestPandaGenes(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		const births = 20000
		got := map[string]int{}
		for range births {
			e := b.newMob(b.Types.ID("minecraft:panda"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			b.finish(e, b.level, Summoned)
			gene, _ := e.Extra.String(pandaMain)
			got[gene]++
			gene, _ = e.Extra.String(pandaHidden)
			got[gene]++
		}
		for _, g := range pandaShares {
			farmShare(t, g.name, got[g.name], 2*births, float64(g.share)/16)
		}
		for _, first := range genes {
			for _, second := range genes {
				want := first
				if first != second && (first == pandaWeak || first == pandaBrown) {
					want = pandaNormal
				}
				e, m, x := b.farmPanda(first, second, 0.5, 64, 0.5)
				equal(t, first+" and "+second, x.gene, want)
				health, speed := 20.0, m.plain(b.known.speed)
				if want == pandaWeak {
					health = 10
				} else if want == pandaLazy {
					speed = pandaLazySpeed
				}
				equal(t, "health of "+want, m.Value(b.known.maxHealth), health)
				equal(t, "speed of "+want, m.Value(b.known.speed), speed)
				b.exit(e, entity.Discarded)
			}
		}
		e, m, _ := b.farmPanda(pandaWeak, pandaWeak, 0.5, 64, 0.5)
		m.SetBase(b.known.maxHealth, 40)
		b.SetHealth(e, 40)
		b.present(e, m)
		equal(t, "health that somebody else has set", m.Health, float32(40))
		loaded, err := b.Load(b.again(e))
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "the same after loading", loaded.Logic.(*Mob).Health, float32(40))
		b.exit(e, entity.Discarded)
		one, _, _ := b.farmPanda(pandaAggressive, pandaAggressive, 0.5, 64, 0.5)
		two, _, _ := b.farmPanda(pandaAggressive, pandaAggressive, 2.5, 64, 0.5)
		mild, weak := 0, 0
		for range births {
			child := b.newMob(one.Type, geom.Vec3{})
			b.bears(child, one, two)
			if gene, _ := child.Extra.String(pandaMain); gene != pandaAggressive {
				mild++
			}
		}
		farmShare(t, "changed genes", mild, births, 1.0/32*15/16)
		three, _, _ := b.farmPanda(pandaWeak, pandaWeak, 4.5, 64, 0.5)
		for range births {
			child := b.newMob(one.Type, geom.Vec3{})
			b.bears(child, one, three)
			if gene, _ := child.Extra.String(pandaMain); gene == pandaWeak {
				weak++
			}
		}
		farmShare(t, "main genes of one parent", weak, births, 0.5*31/32+1.0/32*5/16)
	})
}

func TestPandaStrikesBack(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		for gene, again := range map[string]bool{pandaNormal: false, pandaAggressive: true} {
			p, _ := b.join("Anna", 1.5, 64, 0.5)
			e, m, _ := b.farmPanda(gene, gene, 0.5, 64, 0.5)
			friend, _, _ := b.farmPanda(pandaAggressive, pandaNormal, 0.5, 64, 6.5)
			calm, _, _ := b.farmPanda(pandaNormal, pandaNormal, 0.5, 64, -6.5)
			young, _, _ := b.farmPanda(pandaAggressive, pandaNormal, 6.5, 64, 0.5)
			b.SetGrowth(young, -childhood)
			hunts := func(e *entity.Entity) bool { return e.Logic.(*Mob).mind.target == p.ID }
			b.audience.near = nil
			b.farmHit(p, e, 1)
			equal(t, "friends of a "+gene+" one", [3]bool{hunts(friend), hunts(young), hunts(calm)}, [3]bool{true, false, false})
			b.farmHit(p, young, 1)
			b.pass(4)
			equal(t, "a baby strikes back", hunts(young), false)
			for _, e := range []*entity.Entity{friend, calm, young} {
				b.exit(e, entity.Discarded)
			}
			b.until("it bites", 200, func() bool { return p.Health < 20 })
			equal(t, "health", p.Health, float32(14))
			for range 200 {
				b.SetHealth(p.Entity, 20)
				b.pass(1)
			}
			equal(t, "a "+gene+" one bites again", b.farmHeard("minecraft:entity.panda.bite") > 1, again)
			equal(t, "a "+gene+" one goes on hunting", m.mind.target != 0, again)
			b.exit(e, entity.Discarded)
			b.Leave(p)
		}
	})
}

// TestWorriedPandaStrikesBack hits worried pandas that flee at first, because they only look every 20 ticks whether they can fight.
func TestWorriedPandaStrikesBack(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		for i := range 6 {
			p, _ := b.join("Anna", 6.5, 64, 0.5)
			e, _, _ := b.farmPanda(pandaWorried, pandaWorried, 0.5, 64, 0.5)
			b.pass(4)
			b.farmHit(p, e, 1)
			if n := b.until("it bites", 300, func() bool { return p.Health < 20 }); n < 75 || n > 140 {
				t.Errorf("panda %d bit after %d ticks", i, n)
			}
			b.exit(e, entity.Discarded)
			b.Leave(p)
		}
	})
}

// TestPandaNeedsBamboo has two pandas in love with a single bamboo somewhere around them.
func TestPandaNeedsBamboo(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		for _, c := range []struct {
			what   string
			at     geom.BlockPos
			bears  bool
			shakes int // how many of them have none
		}{
			{"bamboo", geom.BlockPos{X: -7, Y: 64, Z: 7}, true, 1}, {"bamboo", geom.BlockPos{X: 7, Y: 66, Z: 0}, true, 0},
			{"bamboo", geom.BlockPos{X: -8, Y: 64, Z: 0}, false, 2}, {"bamboo", geom.BlockPos{X: 3, Y: 67, Z: 0}, false, 2},
			{"bamboo", geom.BlockPos{X: 3, Y: 63, Z: 0}, false, 2}, {"bamboo_sapling", geom.BlockPos{X: 3, Y: 64, Z: 0}, false, 2},
		} {
			was := b.blocks.Fill
			was(c.at.X, c.at.Y, c.at.Z, c.at.X, c.at.Y, c.at.Z, c.what)
			b.audience.near = nil
			for i := range 2 {
				_, m, _ := b.farmPanda(pandaNormal, pandaNormal, 0.5+1.5*float64(i), 64, 0.5)
				m.SetBase(b.known.speed, 0)
				m.Love = 600
			}
			slot, counts := b.Types.Of(b.Types.ID("minecraft:panda"), "Panda", "UNHAPPY_COUNTER"), map[int32]int{}
			for range 200 {
				b.pass(1)
				for _, e := range b.of("panda") {
					n, _ := e.Meta[slot].(int32)
					counts[n]++
				}
			}
			equal(t, fmt.Sprintf("a baby with %s at %v", c.what, c.at), len(b.of("panda")) == 3, c.bears)
			for n := int32(1); n < pandaShakes; n++ {
				equal(t, fmt.Sprintf("ticks in which %d is shown with %s at %v", n, c.what, c.at), counts[n], c.shakes)
			}
			equal(t, "complaints", b.farmHeard("minecraft:entity.panda.cant_breed"), 2*c.shakes)
			for _, e := range b.of("panda") {
				b.exit(e, entity.Discarded)
			}
			below := "air"
			if c.at.Y < 64 {
				below = "grass_block"
			}
			was(c.at.X, c.at.Y, c.at.Z, c.at.X, c.at.Y, c.at.Z, below)
		}
	})
}

// TestPandasSetOut has a pair in love drop onto the ground: both set out as soon as they stand.
func TestPandasSetOut(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		b.place(0, 64, 2, 0, 64, 2, "bamboo")
		e, m, _ := b.farmPanda(pandaNormal, pandaNormal, -2, 64, 0.5)
		_, n, _ := b.farmPanda(pandaNormal, pandaNormal, 3, 64, 0.5)
		m.Love, n.Love = 600, 600
		b.until("it is on its way", 8, func() bool { return e.Body.Pos.X > -1.99 })
	})
}

func TestPandaSneezes(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		b.blocks.Fill(-10, 64, -10, 10, 66, -10, "stone")
		b.blocks.Fill(-10, 64, 10, 10, 66, 10, "stone")
		b.blocks.Fill(-10, 64, -9, -10, 66, 9, "stone")
		b.blocks.Fill(10, 64, -9, 10, 66, 9, "stone")
		e, m, x := b.farmPanda(pandaWeak, pandaWeak, 0.5, 64, 0.5)
		old, _, _ := b.farmPanda(pandaNormal, pandaNormal, 5.5, 64, 0.5)
		b.SetGrowth(e, -farmNever)
		x.sneeze = pandaTickles - 1
		b.pass(1)
		b.pass(1)
		equal(t, "sound", b.farmHeard("minecraft:entity.panda.sneeze"), 1)
		jumped := false
		for range 6 {
			b.pass(1)
			jumped = jumped || old.Body.Pos.Y > 64.3
		}
		equal(t, "the grown one jumps", jumped, true)
		b.exit(old, entity.Discarded)
		began, flagged := func() int { return b.farmHeard("minecraft:entity.panda.pre_sneeze") }, 0
		slot, counter := b.Types.Of(e.Type, "Panda", "DATA_ID_FLAGS"), b.Types.Of(e.Type, "Panda", "SNEEZE_COUNTER")
		x.sneeze, b.audience.near = 0, nil
		for range farmSneezes {
			b.pass(1)
			bits, _ := e.Meta[slot].(int8)
			if n, _ := e.Meta[counter].(int32); bits&pandaSneezes != 0 && n > 0 {
				flagged++
			}
		}
		farmShare(t, "sneezes", began(), farmSneezes, 1.0/(500+pandaTickles))
		if want := began() * pandaTickles; flagged < want-pandaTickles || flagged > want {
			t.Errorf("shown in %d ticks, want %d", flagged, want)
		}
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
		b.SetGrowth(e, 0)
		b.audience.near = nil
		b.pass(5000)
		equal(t, "sneezes of a grown one", began(), 0)
		equal(t, "health", m.Health, float32(10))
	})
}

const farmSneezes = 40000 // ticks

func TestPandaSneezesSlime(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		e, m, _ := b.farmPanda(pandaNormal, pandaNormal, 0.5, 64, 0.5)
		for _, off := range []bool{true, false} {
			b.rules.off["minecraft:mob_drops"] = off
			for range 7000 {
				pandaBlasts(b.Entities, e, m, nil)
			}
			equal(t, "slime of 7000 sneezes", b.dropped()["minecraft:slime_ball"] > 0, !off)
		}
	})
}

func TestPandaEats(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 40.5, 64, 0.5)
		for _, gene := range []string{pandaNormal, pandaWorried} {
			e, m, x := b.farmPanda(gene, gene, 0.5, 64, 0.5)
			it := b.DropItem(b.level, geom.Vec3{X: 3.5, Y: 64, Z: 0.5}, geom.Vec3{}, b.stack("bamboo", 2), 0)
			if gene == pandaWorried {
				b.Move(e, Place{Level: b.level, Pos: it.Body.Pos})
				b.pass(400)
				equal(t, "it leaves the food", alive(it), true)
				b.exit(e, entity.Discarded)
				b.exit(it, entity.Discarded)
				continue
			}
			b.until("it sits", 5000, func() bool { return x.does == pandaEats })
			equal(t, "it holds", m.Gear[MainHand].Count, int32(2))
			equal(t, "all is taken", alive(it), false)
			b.until("it eats", 6000, func() bool { return x.eats > 0 }) // it may get up before and rest for up to 160 seconds
			at := e.Body.Pos
			b.pass(10)
			bits, _ := e.Meta[b.Types.Of(e.Type, "Panda", "DATA_ID_FLAGS")].(int8)
			count, _ := e.Meta[b.Types.Of(e.Type, "Panda", "EAT_COUNTER")].(int32)
			equal(t, "it is shown", [2]any{bits & int8(pandaEats), count}, [2]any{int8(pandaEats), int32(12)})
			equal(t, "bites", b.farmHeard("minecraft:entity.panda.eat"), 2)
			b.again(e)
			equal(t, "it stays", e.Body.Pos, at)
			meals, dropped, held := map[bool]int{}, 0, true
			for was := x.eats; meals[true] < 3; was = x.eats {
				if b.pass(1); m.Gear[MainHand].Count == 0 && !held {
					b.equip(e, m, MainHand, b.stack("bamboo", 2))
				}
				if has := m.Gear[MainHand].Count > 0; was > 0 && x.eats == 0 && x.does == pandaEats || held && !has && was > 0 {
					if was <= pandaMeal || x.does != pandaEats { // it got up and let go of the rest
						dropped++
					} else if meals[!has]++; has != (was <= pandaFull) {
						t.Errorf("after %d ticks of a meal it holds something: %v", was, has)
					}
				}
				if held = m.Gear[MainHand].Count > 0; x.does != pandaEats {
					x.rests = 0
				}
				for _, o := range b.of("item") {
					b.exit(o, entity.Discarded)
				}
			}
			x.rests, x.does = 0, pandaNothing
			b.equip(e, m, MainHand, b.stack("bamboo", 2))
			b.until("it sits again", 10, func() bool { return x.does == pandaEats })
			b.until("it gets up", 20000, func() bool { return x.does != pandaEats })
			if rests := x.rests; rests > 3200 || rests < 0 {
				t.Errorf("it rests for %d ticks", rests)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestPandaIsFed gives bamboo to a panda that cannot fall in love.
func TestPandaIsFed(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 2.5, 64, 0.5)
		for growth, love := range map[int32]int32{0: 600, 6000: 0} {
			e, m, x := b.farmPanda(pandaNormal, pandaNormal, 0.5, 64, 0.5)
			b.SetGrowth(e, growth)
			b.pass(2)
			m.Love = love
			b.hold(p, "bamboo", 3)
			equal(t, "takes it", b.Interact(p, e, Touch{}), true)
			equal(t, "bamboo left", p.Inventory.Get(p.Held).Count, int32(2))
			equal(t, "in its paw", m.Gear[MainHand].Count, int32(1))
			equal(t, "stays for that", m.Stays, false)
			equal(t, "it sits and eats", x.sits && x.eats == 1, true)
			x.rests = farmNever
			b.audience.near = nil
			b.pass(5)
			equal(t, "bites", b.farmHeard("minecraft:entity.panda.eat"), 1)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestPandaKeepsTheRest counts how many still have their bamboo after a meal: only a long one uses it up.
func TestPandaKeepsTheRest(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 2.5, 64, 0.5)
		const meals = 60
		kept := 0
		for range meals {
			e, m, x := b.farmPanda(pandaNormal, pandaNormal, 0.5, 64, 0.5)
			b.pass(2)
			m.Love = 600
			b.hold(p, "bamboo", 1)
			b.Interact(p, e, Touch{})
			x.rests = farmNever
			b.until("it is done", 600, func() bool { return x.eats == 0 })
			if b.pass(1); m.Gear[MainHand].Count > 0 {
				kept++
			}
			b.exit(e, entity.Discarded)
		}
		if kept < meals*2/5 || kept > meals*17/20 {
			t.Errorf("%d of %d keep their bamboo", kept, meals)
		}
	})
}

func TestPandaMoods(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 40.5, 64, 0.5)
		lazy, _, x := b.farmPanda(pandaLazy, pandaNormal, 0.5, 64, 0.5)
		b.until("it lies down", 5000, func() bool { return x.does == pandaLies })
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: lazy.Body.Pos.X + 4, Y: 64, Z: lazy.Body.Pos.Z}})
		b.hold(p, "bamboo", 1)
		at := lazy.Body.Pos
		b.pass(100)
		if x.does == pandaLies {
			equal(t, "it lies there", lazy.Body.Pos, at)
		}
		bits, _ := lazy.Meta[b.Types.Of(lazy.Type, "Panda", "DATA_ID_FLAGS")].(int8)
		equal(t, "shown", uint8(bits)&uint8(pandaLies) != 0, true)
		b.hold(p, "stone", 1)
		for range 20 {
			b.until("it gets up", 40000, func() bool { return x.does == pandaNothing })
			if n := b.until("it lies down again", 20000, func() bool { return x.does == pandaLies }); n < pandaNapGap {
				t.Errorf("it lies down after %d ticks", n)
			}
		}
		horse, _ := b.put("horse", lazy.Body.Pos.X+1, 64, lazy.Body.Pos.Z)
		equal(t, "mounts", b.Mount(lazy, horse), true)
		b.until("it gets up on a mount", 4, func() bool { return x.does == pandaNothing })
		b.exit(horse, entity.Discarded)
		b.exit(lazy, entity.Discarded)
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 40.5, Y: 64, Z: 0.5}})

		playful, m, x := b.farmPanda(pandaPlayful, pandaNormal, 0.5, 64, 0.5)
		b.until("it rolls", 4000, func() bool { return x.does == pandaRolls })
		at = playful.Body.Pos
		b.until("it is done", pandaRollTime+4, func() bool { return x.does == pandaNothing })
		if math.Hypot(playful.Body.Pos.X-at.X, playful.Body.Pos.Z-at.Z) < 0.5 {
			t.Errorf("it rolled from %v to %v", at, playful.Body.Pos)
		}
		equal(t, "health", m.Health, float32(20))
		b.exit(playful, entity.Discarded)

		b.rules.difficulty = normal
		worried, _, _ := b.farmPanda(pandaWorried, pandaNormal, 0.5, 64, 0.5)
		zombie, z := b.put("zombie", 3, 64, 0.5)
		z.Still = true
		b.until("it is away from the zombie", 600, func() bool { return flat(worried, zombie) > 6 })
		b.Move(worried, Place{Level: b.level, Pos: geom.Vec3{X: 30.5, Y: 64, Z: 0.5}})
		b.env.Sky = farmStorm{&testSky{raining: true}}
		b.pass(6)
		at = worried.Body.Pos
		b.pass(200)
		equal(t, "it stays in a storm", worried.Body.Pos, at)
		b.env.Sky = &testSky{}
		b.until("it moves again", 1000, func() bool { return worried.Body.Pos != at })
	})
}

type farmStorm struct{ *testSky }

func (farmStorm) Thundering(*tick.Level) bool { return true }

// --- golden dandelions --------------------------------------------------------------------------------------------------

func TestDandelions(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		tried := 0
		for i := range b.data.Entities {
			info, kind := &b.data.Entities[i], registry.ID(i)
			if !info.Is("AgeableMob") || b.kinds[i] == nil {
				continue
			}
			e := b.newMob(kind, geom.Vec3{X: 1.5, Y: 64, Z: 0.5})
			b.enter(e, b.level)
			m := e.Logic.(*Mob)
			m.Still = true
			b.SetGrowth(e, -100)
			if b.data.ID(itemTypes, "minecraft:golden_dandelion") == registry.None {
				b.hold(p, "dandelion", 1)
				b.staysYoung(&click{p: p, e: e, m: m, slot: p.Held, st: p.Inventory.Get(p.Held)})
				equal(t, "growth", m.Growth, int32(-100))
				b.exit(e, entity.Discarded)
				continue
			}
			b.hold(p, "golden_dandelion", 3)
			if b.data.Tagged(entityTypes, "minecraft:cannot_be_age_locked", kind) {
				b.Interact(p, e, Touch{})
				equal(t, string(info.Key)+" is locked", b.locked(e), false)
				b.exit(e, entity.Discarded)
				continue
			}
			tried++
			use := func(left int32, on bool) {
				equal(t, "uses it on "+string(info.Key), b.Interact(p, e, Touch{}), true)
				equal(t, "dandelions", p.Inventory.Get(p.Held).Count, left)
				equal(t, string(info.Key)+" is locked", b.locked(e), on)
				saved, _ := b.Save(e).Bool(dandelionLock)
				equal(t, "saved lock", saved, on)
			}
			b.audience.near = nil
			use(2, true)
			use(2, true) // too early
			want := int32(-childhood)
			if info.Is("Sniffer") {
				want = -snifferChildhood
			}
			equal(t, "growth of "+string(info.Key), m.Growth, want)
			equal(t, "sounds", b.farmHeard("minecraft:item.golden_dandelion.use"), 1)
			sound, _ := last[*out.Sound](b.audience.near)
			equal(t, "source and place", [2]any{sound.Source, sound.At}, [2]any{sourcePlayers, geom.Vec3{X: 1.5, Y: 64.5, Z: 0.5}})
			equal(t, "it stays", m.Stays, true)
			m.Still = false
			b.pass(dandelionPause + 1)
			if alive(e) && m.Growth != want {
				t.Errorf("%s has grown to %d", info.Key, m.Growth)
			}
			b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 1.5, Y: 64, Z: 0.5}})
			m.Still = true
			use(1, false)
			equal(t, "sounds", b.farmHeard("minecraft:item.golden_dandelion.unuse"), 1)
			m.Still = false
			b.pass(3)
			equal(t, string(info.Key)+" grows again", m.Growth > want, true)
			b.SetGrowth(e, 0)
			b.pass(dandelionPause)
			b.Interact(p, e, Touch{})
			equal(t, "a grown one is locked", b.locked(e), false)
			for _, o := range b.of(strings.TrimPrefix(string(info.Key), "minecraft:")) {
				b.exit(o, entity.Discarded)
			}
		}
		if tried == 0 && b.data.ID(itemTypes, "minecraft:golden_dandelion") != registry.None {
			t.Error("nobody was tried")
		}
	})
}

func TestChickensOfJockeys(t *testing.T) {
	farmLab(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 264, 0.5)
		for ridden, points := range map[bool][2]int32{false: {1, 3}, true: {10, 10}} {
			e, m := b.put("chicken", 0.5, 64, 0.5)
			m.Nature.(*Chicken).Ridden = ridden
			b.pass(2 * watchEvery)
			equal(t, fmt.Sprintf("a chicken far away vanishes (jockey %v)", ridden), alive(e), !ridden)
			b.exit(e, entity.Discarded)
			e, m = b.put("chicken", 4.5, 64, 0.5)
			m.Nature.(*Chicken).Ridden = ridden
			var d Death
			if b.leave(e, m, Source{}, &d); d.worth < points[0] || d.worth > points[1] {
				t.Errorf("a chicken is worth %d, want %v (jockey %v)", d.worth, points, ridden)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

// TestMemoriesAreWrittenAsBefore compares the bytes of what allays and frogs remember with those that they wrote by themselves.
func TestMemoriesAreWrittenAsBefore(t *testing.T) {
	const name = frogCarries
	writes := func(c *nbt.Compound, v any) {
		brain, _ := c.Compound("Brain")
		all, _ := brain.Compound("memories")
		if v == nil {
			if all.Has(name) {
				all.Delete(name)
			}
			return
		}
		if brain == nil {
			brain = nbt.NewCompound()
			c.Put("Brain", brain)
		}
		if all == nil {
			all = nbt.NewCompound()
			brain.Put("memories", all)
		}
		all.Put(name, nbt.NewCompound().Put("value", v))
	}
	with := func(memories any) *nbt.Compound {
		return nbt.NewCompound().Put("Age", int32(1)).Put("Brain", nbt.NewCompound().Put("other", int8(1)).Put("memories", memories)).Put("Health", float32(3))
	}
	for what, saved := range map[string]*nbt.Compound{
		"nothing": nbt.NewCompound(), "no brain": nbt.NewCompound().Put("Age", int32(1)), "a broken brain": nbt.NewCompound().Put("Brain", int8(1)).Put("Age", int32(1)),
		"an empty brain": nbt.NewCompound().Put("Brain", nbt.NewCompound()).Put("Age", int32(1)), "broken memories": with(int8(1)), "no memories": with(nbt.NewCompound()),
		"another": with(nbt.NewCompound().Put("else", int8(1))), "it and another": with(nbt.NewCompound().Put(name, nbt.NewCompound().Put("value", int8(2)).Put("ttl", int64(3))).Put("else", int8(1))),
		"something broken": with(nbt.NewCompound().Put(name, int8(1)).Put("else", int8(1))),
	} {
		is := func(who string, got, want *nbt.Compound) {
			t.Helper()
			equal(t, who+" with "+what, string(nbt.EncodeNetwork(nil, got)), string(nbt.EncodeNetwork(nil, want)))
		}
		for _, v := range []any{nil, int32(5), nbt.NewCompound()} {
			got, want := nbt.Clone(saved).(*nbt.Compound), nbt.Clone(saved).(*nbt.Compound)
			allayRecalls(got, name, v)
			writes(want, v)
			is(fmt.Sprint("an allay that writes ", v), got, want)
		}
		brain, _ := saved.Compound("Brain")
		all, _ := brain.Compound("memories")
		x := Frog{}
		x.load(nil, nil, saved)
		equal(t, "a frog reads "+what, x.Pregnant, all.Has(name))
		for _, carries := range []bool{false, true} {
			got, want := nbt.Clone(saved).(*nbt.Compound), nbt.Clone(saved).(*nbt.Compound)
			if x.Pregnant = carries; carries != all.Has(name) {
				var v any
				if carries {
					v = nbt.NewCompound()
				}
				writes(want, v)
			}
			x.save(nil, got)
			is(fmt.Sprint("a frog, pregnant: ", carries, ","), got, want)
		}
	}
}

// TestWhenTheChildComes: on the official servers a child comes 60 ticks after the choice or as soon as both are closer than three blocks after
// that, and those who need more than 120 ticks begin anew.
func TestWhenTheChildComes(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, x := range []struct {
			kind        string
			far         float64
			least, most int
		}{{"turtle", 4, 57, 60}, {"turtle", 5, 97, 101}, {"turtle", 6, 177, 180}, {"turtle", 6.5, 177, 180}, {"cow", 5, 57, 60}} {
			e, m := b.put(x.kind, 0.5, 64, 0.5)
			o, y := b.put(x.kind, 0.5+x.far, 64, 0.5)
			m.Love, y.Love = inLove, inLove
			after := b.until("the child comes", 400, func() bool { return m.Growth > 0 && y.Growth > 0 })
			if after < x.least || after > x.most {
				t.Errorf("%ss %v blocks apart have their child after %d ticks", x.kind, x.far, after)
			}
			for _, e := range append(b.of(x.kind), e, o) {
				b.exit(e, entity.Discarded)
			}
		}
	})
}

// TestOneInLoveIsEnough: on the official servers the child still comes when one of the two loses its love on the way, but not when both do.
// Hoglins, goats and nautiluses need the love of both.
func TestOneInLoveIsEnough(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.shorePond(-4, 16, 6, 24, 3)
		for kind, enough := range map[string]bool{"cow": true, "chicken": true, "bee": true, "strider": true, "hoglin": false, "goat": false, "nautilus": false} {
			at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
			if kind == "nautilus" {
				at = geom.Vec3{X: 0.5, Y: 62, Z: 20.5}
			}
			for who := range 4 {
				e, m := b.put(kind, at.X, at.Y, at.Z)
				o, x := b.put(kind, at.X+2, at.Y, at.Z)
				if kind == "hoglin" {
					m.Nature.(*Hoglin).Immune, x.Nature.(*Hoglin).Immune = true, true
				}
				m.Love, x.Love = inLove, inLove
				b.pass(30)
				if who&1 != 0 {
					b.Hurt(e, b.Damage("minecraft:starve"), 1)
				}
				if who&2 != 0 {
					b.Hurt(o, b.Damage("minecraft:starve"), 1)
				}
				b.pass(150)
				equal(t, fmt.Sprintf("a young %s, case %d", kind, who), m.Growth > 0, who == 0 || who != 3 && enough)
				for _, e := range b.of(kind) {
					b.exit(e, entity.Discarded)
				}
			}
		}
	})
}

// TestBeesInLoveStayTogether: on the official server two of them stay within about a block from tick 6 on.
func TestBeesInLoveStayTogether(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		e, m := b.put("bee", 0.5, 64, 0.5)
		o, x := b.put("bee", 2.5, 64, 0.5)
		m.Love, x.Love = inLove, inLove
		b.pass(5)
		for i := range 52 {
			if b.pass(1); flat(e, o) > 3 {
				t.Fatalf("they are %.2f blocks apart after %d ticks", flat(e, o), i+6)
			}
		}
	})
}
