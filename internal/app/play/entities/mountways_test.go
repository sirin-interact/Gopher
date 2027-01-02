package entities

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// TestWaysOffAMount builds west and east of a mount that looks to the south, so that its right side is in the west.
func TestWaysOffAMount(t *testing.T) {
	const far, camel = (1.3964844 + 0.6) / 2, (1.7 + 0.6) / 2
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 20.5)
		for _, c := range []struct {
			mob        string
			left       bool
			west, east string // blocks from the ground on
			x, y       float64
		}{
			{"horse", false, "", "", -far, 64}, {"horse", true, "", "", far, 64}, {"camel", false, "", "", -camel, 64}, {"camel", true, "", "", camel, 64}, {"llama", true, "", "", (0.9 + 0.6) / 2, 64},
			{"horse", false, "stone stone stone stone", "", far, 64}, {"horse", true, "", "stone stone stone stone", -far, 64}, {"horse", false, "stone stone stone stone", "stone stone stone stone", 0, 64},
			{"horse", false, "stone", "", -far, 65}, {"horse", false, "stone_slab", "", -far, 64.5}, {"horse", false, "stone stone", "", -far, 66}, {"horse", false, "stone stone stone", "", far, 64},
			{"camel", false, "stone stone stone", "", -camel, 67},
			{"horse", false, "air stone stone stone", "", -far, 64}, {"horse", false, "stone_slab stone stone stone", "", far, 64},
		} {
			for side, list := range []string{c.west, c.east} {
				x := int32(side*2-1) * 2
				b.blocks.Fill(min(x, x/2), 64, -2, max(x, x/2), 68, 2, "air")
				for i, name := range strings.Fields(list) {
					b.blocks.Fill(min(x, x/2), 64+int32(i), -2, max(x, x/2), 64+int32(i), 2, name)
				}
			}
			e, _ := b.tamely(c.mob, 0.5, 0.5)
			p.Entity.Set(b.known.mainHand, uint8(1-switched(c.left)))
			b.Mount(p.Entity, e)
			b.Dismount(p.Entity)
			at, what := p.Body.Pos, fmt.Sprintf("off a %s, left %v, west %q, east %q", c.mob, c.left, c.west, c.east)
			if math.Abs(at.X-0.5-c.x) > 1e-3 || math.Abs(at.Y-c.y) > 1e-6 || math.Abs(at.Z-0.5) > 1e-3 {
				t.Errorf("%s: %v, want %.3f %.3f", what, at, c.x+0.5, c.y)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestCamelsAreTame(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, name := range []string{"camel", "camel_husk"} {
			e := b.Spawn(b.level, b.Types.ID(key.MC(name)), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Hatched)
			slot := b.Types.Of(e.Type, "AbstractHorse", "DATA_ID_FLAGS")
			tame, _ := b.Save(e).Bool("Tame")
			bits, _ := e.Meta[slot].(int8)
			equal(t, name+" is tame in its file, and does not look so", [2]bool{tame, bits&steedTamed != 0}, [2]bool{true, false})
		}
	})
}

// TestYoungCamelHusks loads some that say they are young, which only the oldest version knows.
func TestYoungCamelHusks(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.loadIllager("camel_husk", geom.Vec3{X: 1.5, Y: 64, Z: 0.5}, "Age", int32(-childhood))
		old := b.data.Version.Name == "1.21.11"
		equal(t, "is young", m.Baby(), old)
		b.offers(p, e, "", 0, false)
		equal(t, "carries a player", p.Vehicle == e.ID, !old)
	})
}

func TestMountsWithoutWill(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.tamely("horse", 1.5, 0.5)
		m.Still = true
		b.Mount(p.Entity, e)
		b.pass(3)
		equal(t, "a horse without a will obeys", b.ride(p, 0.1, 0, 0), true)
		b.Dismount(p.Entity)
		pig, x := b.tamely("pig", 1.5, 0.5)
		x.Still = true
		b.Mount(p.Entity, pig)
		b.hold(p, "carrot_on_a_stick", 1)
		equal(t, "a pig without a will runs", b.urge(p, p.Held, p.Inventory.Get(p.Held)), true)
		b.hold(p, "carrot_on_a_stick", 1)
		over := x.dash.over
		for range 5 {
			b.ride(p, 0.05, 0, 0)
			b.pass(1)
		}
		equal(t, "ticks of its dash that are over", x.dash.over-over, 5)
	})
}

func TestLeadsOfRiders(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for name, gets := range map[string]func(e, v *entity.Entity) bool{"Mount": b.Mount, "Seat": b.Seat} {
			for _, drops := range []bool{true, false} {
				b.rules.off["minecraft:entity_drops"] = !drops // which does not matter here
				v, _ := b.put("horse", 3.5, 64, 0.5)
				e, _ := b.put("cow", 1.5, 64, 0.5)
				b.Lead(v, p.Entity)
				b.Lead(e, p.Entity)
				before := b.dropped()["minecraft:lead"]
				equal(t, name+": rides", gets(e, v), true)
				equal(t, name+": who holds the rider", b.HolderOf(e), nil)
				equal(t, name+": who holds its mount", b.HolderOf(v), p.Entity)
				equal(t, name+": leads on the ground", b.dropped()["minecraft:lead"]-before, 1)
				equal(t, name+": can be tied", b.Lead(e, p.Entity), true)
				equal(t, name+": rides on a lead", e.Vehicle, 0)
				b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 30.5, Y: 64, Z: 0.5}})
				b.pass(1)
				equal(t, name+": leads on the ground after a tear", b.dropped()["minecraft:lead"]-before, 2)
				b.exit(e, entity.Discarded)
				b.exit(v, entity.Discarded)
			}
		}
		v, _ := b.loadIllager("horse", geom.Vec3{X: 3.5, Y: 64, Z: 0.5}, "Passengers", nbt.NewList(nbt.CompoundKind,
			nbt.NewCompound().Put("id", "minecraft:cow").Put(savedLead, nbt.NewCompound().Put("UUID", uuidInts(p.Entity.UUID)))))
		b.pass(2)
		equal(t, "rides although its file knows a lead", len(v.Riders), 0)
		equal(t, "who holds it", b.HolderOf(b.of("cow")[0]), p.Entity)
	})
}

// clamp keeps riders in their seats and on their leads.
type clamp struct{ Quiet }

func (clamp) Leaving(_, _ *entity.Entity) bool                           { return false }
func (clamp) Untying(*entity.Entity, *Player, Untying, bool, *bool) bool { return false }

func TestLeadsOfRidersThatStay(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.blocks.Put(2, 64, 2, "oak_fence")
		for _, tied := range []bool{false, true} {
			b.env.Listener = Quiet{}
			v, _ := b.put("horse", 3.5, 64, 0.5)
			e, _ := b.put("cow", 1.5, 64, 0.5)
			holder := (*entity.Entity)(nil)
			if tied {
				b.Lead(e, p.Entity)
				b.Tie(p, geom.BlockPos{X: 2, Y: 64, Z: 2}, false)
				holder = b.HolderOf(e)
			}
			b.env.Listener = clamp{}
			equal(t, "rides on its lead", b.Mount(e, v) && b.HolderOf(e) == holder, true)
			b.audience.watchers = nil
			equal(t, "leads in the hand", b.offers(p, e, "lead", 1, false), 1)
			equal(t, "rides, holder", [2]any{e.Vehicle, b.HolderOf(e)}, [2]any{v.ID, holder})
			equal(t, "leads on the ground", b.dropped()["minecraft:lead"], 0)
			x, _ := last[*out.Leash](b.audience.watchers)
			want := out.Leash{ID: int32(e.ID)}
			if tied {
				want.Holder = int32(holder.ID)
			}
			equal(t, "clients learn the truth", x != nil && *x == want, true)
			b.exit(e, entity.Discarded)
			b.exit(v, entity.Discarded)
		}
	})
}

// Measured one tick after the other: spit ends where nothing that it touches is air.
func TestEndsOfSpit(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			block string
			high  float64
			flies bool
		}{
			{"air", 0.4, true}, {"cave_air", 0.4, true}, {"lava", 0.4, false}, {"water", 0.4, false}, {"short_grass", 0.4, false}, {"torch", 0.4, false},
			{"sugar_cane", 0.4, false}, {"oak_sign", 0.4, false}, {"cobweb", 0.4, false}, {"light", 0.4, false}, {"lava", 0.9, true}, {"cobweb", 0.9, true},
		} {
			b.blocks.Fill(-1, 64, -1, 1, 64, 1, c.block)
			e := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:llama_spit"), At: geom.Vec3{X: 0.5, Y: 64 + c.high, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 0.001})
			b.pass(2)
			equal(t, fmt.Sprintf("spit %.1f above the ground flies on through %s", c.high, c.block), alive(e), c.flies)
			if alive(e) {
				b.exit(e, entity.Discarded)
			}
		}
	})
}

func TestTimesOfDashes(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m := b.tamely("pig", 0.5, 0.5)
		b.Mount(p.Entity, e)
		least, most := int32(math.MaxInt32), int32(0)
		for range 2000 {
			m.dash = dash{}
			if b.hold(p, "carrot_on_a_stick", 1); !b.urge(p, p.Held, p.Inventory.Get(p.Held)) {
				t.Fatal("the pig does not run")
			}
			least, most = min(least, m.dash.lasts), max(most, m.dash.lasts)
		}
		want := int32(980)
		if b.has("minecraft:frostbite") {
			want = 700
		}
		if least < 140 || least > 150 || most > want || most < want-10 {
			t.Errorf("dashes last from %d to %d ticks, want 140 to %d", least, most, want)
		}
	})
}

func TestLlamasTakeAfterTheirParents(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	a, m := b.put("llama", 0.5, 64, 0.5)
	child, x := b.put("llama", 1.5, 64, 0.5)
	for id, v := range map[registry.ID]float64{b.known.speed: horseSpeed.most, b.known.jumpStrength: horseJump.most} {
		m.SetBase(id, v)
		llamaBears(b.Entities, child, a, a)
		if got := x.Base(id); got < v*0.8 || got > v {
			t.Errorf("a child has %v, its parents %v", got, v)
		}
	}
}

func TestVoicesOfCamels(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 5.5)
		volume := func(name string) float32 {
			x, _ := last[*out.Sound](b.audience.near)
			if x == nil || x.Name != key.MC(name) || x.ID == registry.None {
				t.Fatalf("others hear %+v, want %s", x, name)
			}
			return x.Volume
		}
		for _, name := range []string{"camel", "camel_husk"} {
			e, m := b.put(name, 0.5, 64, 0.5)
			b.quiet()
			camelLiesDown(b.Entities, e, m, nil)
			equal(t, name+" sits down", volume("entity."+name+".sit"), 0.8)
			camelGetsUp(b.Entities, e, m, nil)
			equal(t, name+" gets up", volume("entity."+name+".stand"), 0.8)
			b.call(e, "ambient")
			equal(t, name+" is there", volume("entity."+name+".ambient"), 0.8)
			camelLiesDown(b.Entities, e, m, nil)
			b.quiet()
			b.Hurt(e, b.Damage(Fall), 1)
			equal(t, name+" stands after a hit", m.Nature.(*Camel).Since > 0, true)
			equal(t, name+" is heard getting up", b.heard(key.MC("entity."+name+".stand")), 0)
			b.exit(e, entity.Discarded)
		}
		e, m := b.put("zombie_horse", 0.5, 64, 0.5)
		b.quiet()
		b.steedRages(e, m)
		equal(t, "a zombie horse is angry", volume("entity.zombie_horse.angry"), 0.8)
	})
}

func TestZombieHorsesAppearBelowRoofs(t *testing.T) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			b := newPackLab(t, v, &testSky{darkness: night})
			b.pass(1)
			w, at := &b.workers[0], geom.BlockPos{X: 8, Y: 64, Z: 8}
			w.enter(b.Entities, b.rooms[0])
			comes := func(name string) (n int) {
				for i := range 500 {
					d := dice(i)
					if w.suits(&d, b.Types.ID(key.MC(name)), at, 30*30) {
						n++
					}
				}
				return n
			}
			equal(t, "horses and husks below the sky", [2]bool{comes("zombie_horse") > 0, comes("husk") > 0}, [2]bool{true, true})
			c := b.level.Blocks.Column(at.Chunk())
			if err := c.SetLevels(world.Sky, int(at.Y-c.Dim.MinY)>>4+1, world.Uniform(false)); err != nil {
				t.Fatal(err)
			}
			equal(t, "horses and husks below a roof", [2]bool{comes("zombie_horse") > 0, comes("husk") > 0}, [2]bool{true, false})
		})
	}
}

// TestLlamasRunFromBlows: on the official servers they run after every hit that makes others run, and not after a fall.
func TestLlamasRunFromBlows(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, name := range []string{"llama", "trader_llama"} {
			for damage, runs := range map[key.Key]bool{"player_attack": true, "arrow": true, "magic": true, "cactus": true, "fall": false} {
				e, m := b.put(name, 0.5, 64, 0.5)
				b.pass(3)
				b.Hurt(e, b.Damage("minecraft:"+damage), 1)
				ran := false
				for range 30 {
					b.pass(1)
					ran = ran || m.mind.pace > 1 && len(m.mind.way) > 0
				}
				equal(t, fmt.Sprintf("a %s runs from %s", name, damage), ran, runs)
				b.exit(e, entity.Discarded)
			}
		}
	})
}

// TestLlamasSpitOrRun: on the official servers a wild llama that somebody hits stands and spits after 40 ticks, and that of a trader runs first.
func TestLlamasSpitOrRun(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, name := range []string{"llama", "trader_llama"} {
			foe := b.load(t, "cow", geom.Vec3{X: 7, Y: 64, Z: 0.5}, "NoAI", int8(1))
			e, m := b.put(name, 0.5, 64, 0.5)
			b.pass(3)
			b.Hurt(e, Source{Type: b.Damage(mobAttack).Type, By: foe}, 1)
			ran := false
			after := b.until(name+" spits", 160, func() bool {
				ran = ran || m.mind.pace == 2 && len(m.mind.way) > 0
				return len(b.of("llama_spit")) > 0
			})
			equal(t, name+" runs", ran, name == "trader_llama")
			equal(t, name+" spits soon", after < 45, name == "llama")
			for _, o := range append(b.of("llama_spit"), e, foe) {
				b.exit(o, entity.Discarded)
			}
		}
	})
}
