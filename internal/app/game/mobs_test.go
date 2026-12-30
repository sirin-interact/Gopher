package game

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// set puts a block near the middle of the world.
func (r *rig) set(p geom.BlockPos, what string) {
	r.Helper()
	r.must(fmt.Sprintf("setblock %d %d %d minecraft:%s", p.X, p.Y, p.Z, what))
}

// summon calls a being, or returns nil in versions without it.
func (r *rig) summon(name key.Key, at geom.Vec3, data string) *entity.Entity {
	r.Helper()
	if r.data.ID("minecraft:entity_type", name) == registry.None {
		return nil
	}
	before := r.of(name)
	r.must(fmt.Sprintf("summon %s %g %g %g %s", name, at.X, at.Y, at.Z, data))
	for _, e := range r.of(name) {
		if len(before) == 0 || e.ID > before[len(before)-1].ID {
			return e
		}
	}
	r.Fatalf("%s does not appear", name)
	return nil
}

func use(p geom.BlockPos) in.UseOn {
	return in.UseOn{Pos: p, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}}
}

// chops breaks something made of wood.
func (c *client) chops(at geom.BlockPos) {
	c.r.Helper()
	c.r.hold(c.person(), 0, "minecraft:diamond_axe", 1)
	c.push(in.Dig{Action: in.StartDig, Pos: at, Face: geom.Up})
	c.wait(30)
	c.push(in.Dig{Action: in.FinishDig, Pos: at, Face: geom.Up})
	c.r.until("the end of a block", func() bool { return c.r.block(at) == registry.State(0) })
}

func TestMountsOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a, b := r.join("Alice"), r.join("Bob")
		alice, bob := a.person(), b.person()
		at := plusX(a.at(), 1.5)
		donkey := r.summon("minecraft:donkey", at, "{Tame:1b,ChestedHorse:1b,NoAI:1b,PersistenceRequired:1b}")
		body := entities.LivingOf(donkey)
		a.push(in.Interact{Entity: int32(donkey.ID)})
		a.settle()
		a.push(in.Command{Action: in.OpenVehicleInventory})
		a.settle()
		if m := last[*out.MountScreen](a); m.Columns != 5 || m.Mount != int32(donkey.ID) {
			t.Fatalf("Alice sees %+v", m)
		}
		r.do(func() { // what plugins know of the window
			id, err := h.core.EntityInventory(int32(donkey.ID), 0)
			view, _ := h.core.ViewInfo(int32(alice.body.ID))
			who, _ := h.core.InvViewers(id)
			if err != nil || view.Top != id || !slices.Equal(who, []int32{int32(alice.body.ID)}) {
				t.Errorf("inventory %d (%v) is not that of the window, %d, which %v see", id, err, view.Top, who)
			}
			last := alice.screen.Window().Slots[2+14]
			if _ = h.core.InvSet(id, 2+14, item.Stack{Item: itemOf(r.data, "minecraft:diamond"), Count: 1}); last.Get().Count != 1 {
				t.Error("Alice does not see what a plugin puts into the bag")
			}
			_ = h.core.InvSet(id, 2+14, item.Stack{})
		})
		r.must("tp Bob Alice")
		b.confirm()
		b.look(0, 0)
		b.wait(3) // Bob's client has to know the donkey
		r.do(func() {
			id, _ := h.core.EntityInventory(int32(donkey.ID), 0)
			if view, err := h.core.ViewOpen(int32(bob.body.ID), id, text.Plain("Bags")); view <= 0 || err != nil {
				t.Errorf("a plugin opens the bags of a donkey as window %d: %v", view, err)
			}
			if view, _ := h.core.ViewInfo(int32(bob.body.ID)); view.Top != id {
				t.Errorf("Bob sees inventory %d in place of %d", view.Top, id)
			}
		})
		b.settle()
		if m := last[*out.MountScreen](b); m.Columns != 5 || m.Mount != int32(donkey.ID) {
			t.Errorf("Bob sees %+v", m)
		}
		b.push(in.Interact{Entity: int32(donkey.ID), Sneaking: true})
		b.settle()
		click := func(c *client, p *person, slot int, mode in.ClickMode) {
			t.Helper()
			var id int32
			r.do(func() {
				w := p.screen.Window()
				if id = w.ID(); slot < 0 {
					slot += len(w.Slots)
				}
			})
			c.push(in.Click{Container: id, Slot: int16(slot), Mode: mode})
			c.settle()
		}
		r.hold(alice, 0, "minecraft:saddle", 1)
		r.hold(alice, 1, "minecraft:stone", 40)
		r.hold(alice, 2, "minecraft:iron_horse_armor", 1)
		click(a, alice, -9, in.QuickMove)
		click(a, alice, -8, in.QuickMove)
		click(a, alice, -7, in.QuickMove)
		r.do(func() {
			if body.Gear[entities.Saddle].Item != itemOf(r.data, "minecraft:saddle") || body.Gear[entities.BodyArmor].Count != 0 {
				t.Errorf("the donkey wears %+v", body.Gear)
			}
		})
		// Both take the stones, and only one gets them.
		click(b, bob, 2, in.QuickMove)
		click(a, alice, 2, in.QuickMove)
		r.do(func() {
			mine, others := 0, 0
			for i := range 36 {
				if st := alice.screen.Inv.Get(i); st.Item == itemOf(r.data, "minecraft:stone") {
					mine += int(st.Count)
				}
				if st := bob.screen.Inv.Get(i); st.Item == itemOf(r.data, "minecraft:stone") {
					others += int(st.Count)
				}
			}
			if mine != 0 || others != 40 {
				t.Errorf("Alice has %d stones, Bob %d", mine, others)
			}
			r.entities.Kill(donkey)
		})
		a.settle()
		r.do(func() {
			if alice.screen.Window().ID() != 0 || bob.screen.Window().ID() != 0 {
				t.Error("the window of a dead donkey stays open")
			}
		})

		horse := r.summon("minecraft:horse", at, `{Tame:1b,PersistenceRequired:1b,equipment:{saddle:{id:"minecraft:saddle",count:1}}}`)
		r.until("a ride", func() (rides bool) {
			a.push(in.Interact{Entity: int32(horse.ID)})
			a.settle()
			r.do(func() { rides = alice.body.Vehicle == horse.ID })
			return rides
		})
		leap := r.data.ID("minecraft:sound_event", "minecraft:entity.horse.jump")
		r.until("a leap of the horse", func() bool {
			a.push(in.Command{Action: in.StartRidingJump, Data: 100})
			a.settle()
			return has(a, func(m *out.Sound) bool { return m.ID == leap })
		})
	})
}

func TestBirthsOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		at := block.At(plusX(a.at(), 3))
		r.do(func() {
			if !(others{r.Game}).Hatch(r.main().level, "minecraft:turtle", geom.Vec3{X: float64(at.X) + 0.3, Y: float64(at.Y), Z: float64(at.Z) + 0.3}, "EGG") {
				t.Error("no turtle hatches")
			}
		})
		turtle := r.of("minecraft:turtle")[0]
		r.do(func() {
			if x := turtle.Logic.(*entities.Mob).Nature.(*entities.Turtle); x.Home != at {
				t.Errorf("the home of the turtle is %v, not %v", x.Home, at)
			}
		})
		if r.data.ID("minecraft:entity_type", "minecraft:copper_golem") != registry.None {
			at.Z += 2
			for i, side := range [...]geom.Face{geom.Up, geom.Down, geom.West} {
				at.Z += 3
				at.Y = int32(a.at().Y) + 1
				r.set(at, [...]string{"waxed_weathered_copper", "copper_block", "exposed_copper"}[i])
				r.set(block.Next(at, side), "carved_pumpkin[facing=north]")
				list := r.of("minecraft:copper_golem")
				if len(list) != 1 {
					t.Fatalf("%d copper golems with the head at side %d", len(list), side)
				}
				r.do(func() {
					if x := list[0].Logic.(*entities.Mob).Nature.(*entities.CopperGolem); int(x.Weather) != [...]int{2, 0, 1}[i] {
						t.Errorf("golem %d is as old as %d", i, x.Weather)
					}
					r.entities.Vanish(list[0])
				})
			}
		}
		who := a.person()
		r.hold(who, 0, "minecraft:cod_bucket", 1)
		a.look(0, 60)
		a.push(in.Use{})
		a.settle()
		if n := len(r.of("minecraft:cod")); n != 1 {
			t.Errorf("%d cods left the bucket", n)
		}
	})
}

func TestGuardedChestsOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		who := a.person()
		targets := hear[event.EntityTarget](h, nil)
		angry := func() bool {
			for _, e := range *targets {
				if e.Target == int32(who.body.ID) {
					*targets = nil
					return true
				}
			}
			return false
		}
		r.hold(who, inventory.Head, "minecraft:golden_helmet", 1)
		chest := block.At(plusX(a.at(), 2))
		r.set(chest, "chest")
		r.summon("minecraft:cat", geom.Vec3{X: float64(chest.X) + 0.5, Y: float64(chest.Y) + 0.875, Z: float64(chest.Z) + 0.5}, "{Sitting:1b,Owner:[I;1,2,3,4],PersistenceRequired:1b}")
		opened := func() (open bool) {
			a.push(use(chest))
			a.settle()
			r.do(func() { open = who.screen.Window().ID() != 0 })
			return open
		}
		a.wait(5)
		if opened() {
			t.Error("a chest opens below a cat")
		}
		r.must("kill @e[type=minecraft:cat]")

		at := a.at()
		piglin := r.summon("minecraft:piglin", geom.Vec3{X: at.X, Y: at.Y, Z: at.Z + 5}, "{IsImmuneToZombification:1b,PersistenceRequired:1b}")
		a.wait(20)
		if angry() {
			t.Fatal("a piglin does not mind the gold")
		}
		if !opened() {
			t.Fatal("the chest does not open")
		}
		r.until("the anger of a piglin", func() (yes bool) {
			r.do(func() { yes = angry() })
			return yes
		})
		r.do(func() { r.entities.Kill(piglin) })
		r.summon("minecraft:piglin", geom.Vec3{X: at.X, Y: at.Y, Z: at.Z + 5}, "{IsImmuneToZombification:1b,PersistenceRequired:1b}")
		a.wait(20)
		r.do(func() { *targets, who.body.Health = nil, 20 })
		a.chops(chest)
		r.until("the anger of another piglin", func() (yes bool) {
			r.do(func() { yes = angry() })
			return yes
		})
	})
}

func TestHivesOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		at := a.at()
		hive := block.At(geom.Vec3{X: at.X + 4, Y: at.Y + 1, Z: at.Z})
		r.must("time set noon")
		r.set(hive, `beehive[facing=west]{bees:[{entity_data:{id:"minecraft:bee",HasNectar:1b},min_ticks_in_hive:5,ticks_in_hive:0}]}`)
		r.until("a bee", func() bool { return len(r.of("minecraft:bee")) == 1 })
		if honey, _ := r.blockName(hive, "honey_level"); honey == "0" {
			t.Error("the bee left no honey")
		}
		r.must("kill @e[type=minecraft:bee]")
		r.until("no bees", func() bool { return len(r.of("minecraft:bee")) == 0 })
		r.summon("minecraft:bee", geom.Vec3{X: at.X + 2, Y: at.Y + 1.2, Z: at.Z}, fmt.Sprintf("{HasNectar:1b,hive_pos:[I;%d,%d,%d]}", hive.X, hive.Y, hive.Z))
		r.until("the way home", func() bool { return len(r.of("minecraft:bee")) == 0 })
		a.chops(hive)
		r.until("an angry bee", func() (angry bool) {
			for _, e := range r.of("minecraft:bee") {
				r.do(func() { angry = e.Logic.(*entities.Mob).Nature.(*entities.Bee).At == a.personHere().body.UUID })
			}
			return angry
		})
		r.must("kill @e[type=!minecraft:player]")
		r.must("gamemode creative Alice")
		r.set(hive, `beehive[honey_level=3]{bees:[{entity_data:{id:"minecraft:bee",HasNectar:1b},min_ticks_in_hive:5000,ticks_in_hive:7}]}`)
		a.push(in.Dig{Action: in.StartDig, Pos: hive, Face: geom.Up})
		r.until("a hive to pick up", func() bool { return len(r.of("minecraft:item")) == 1 })
		if said := r.run("data get entity @e[type=item,limit=1] Item"); !strings.Contains(said, "min_ticks_in_hive: 5000") || !strings.Contains(said, `honey_level: "3"`) {
			t.Errorf("the hive lost something: %s", said)
		}
	})
}

func TestCopperChestsOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		if r.data.ID("minecraft:entity_type", "minecraft:copper_golem") == registry.None {
			t.Skip("no copper golems")
		}
		a := r.join("Alice")
		from := block.At(plusX(a.at(), 3))
		to := block.At(plusX(a.at(), 7))
		r.set(from, `copper_chest{Items:[{Slot:0b,id:"minecraft:dirt",count:5}]}`)
		r.set(to, "chest")
		r.summon("minecraft:copper_golem", plusX(a.at(), 5), "{PersistenceRequired:1b}")
		r.until("the work of a golem", func() (done bool) {
			r.do(func() {
				for _, v := range r.blocks.Inventories(r.main().level, to, true) {
					done = done || v.Get(0).Count == 5
				}
			})
			return done
		})
	})
}

func TestWardensOfEveryVersion(t *testing.T) {
	inHaste(t, 20, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		who, at := a.person(), block.At(plusX(a.at(), 2))
		r.set(at, "sculk_shrieker[can_summon=true]")
		r.until("a warden", func() bool {
			r.do(func() {
				who.body.Health = 20
				r.blocks.Step(r.main().level, at, who.body.Entity)
			})
			return len(r.of("minecraft:warden")) == 1
		})
		warden := r.of("minecraft:warden")[0]
		r.until("the suspicion of the warden", func() (hears bool) {
			r.set(at, "air")
			r.hold(who, 0, "minecraft:stone", 64)
			a.push(use(block.Next(at, geom.Down)))
			r.do(func() {
				who.body.Health = 20
				hears = len(warden.Logic.(*entities.Mob).Nature.(*entities.Warden).Grudges) > 0
			})
			return hears
		})
	})
}

func TestAllaysOfEveryVersion(t *testing.T) {
	inHaste(t, 20, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		box := block.At(plusX(a.at(), 3))
		allay := r.summon("minecraft:allay", plusX(a.at(), 2), "{PersistenceRequired:1b}")
		dances := func() (yes bool) {
			r.do(func() { yes, _ = allay.Meta[r.entities.Types.Of(allay.Type, "Allay", "DATA_DANCING")].(bool) })
			return yes
		}
		r.set(box, `jukebox[has_record=true]{RecordItem:{id:"minecraft:music_disc_13",count:1},ticks_since_song_started:1L}`)
		r.until("a dance", dances)
		r.set(box, "note_block")
		r.until("the end of a dance", func() bool { return !dances() })
		a.push(use(box))
		r.until("a note", func() (heard bool) {
			r.do(func() { heard = allay.Logic.(*entities.Mob).Nature.(*entities.Allay).Heeds > 0 })
			return heard
		})
	})
}

// TestPeaceOfEveryVersion summons every kind of being in a peaceful world, and in one that becomes peaceful.
func TestPeaceOfEveryVersion(t *testing.T) {
	inHaste(t, 1, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		at := plusX(a.at(), 6)
		r.must("gamerule max_entity_cramming 0")
		for _, difficulty := range []string{"peaceful", "normal"} {
			r.must("difficulty " + difficulty)
			came := map[key.Key]*entity.Entity{}
			r.do(func() {
				for i := range r.data.Entities {
					info := &r.data.Entities[i]
					if !info.Is("LivingEntity") || !info.Summon {
						continue
					}
					e, err := spawner{r.Game}.Summon(r.main().level, registry.ID(i), at, geom.Rot{}, nbt.NewCompound().PutBool("NoAI", true).PutBool("PersistenceRequired", true))
					if refused := errors.Is(err, cmds.ErrPeaceful); refused != (difficulty == "peaceful" && !info.Peaceful) || refused != (e == nil) {
						t.Errorf("%s in a world that is %s: %v", info.Key, difficulty, err)
					}
					if e != nil {
						came[info.Key] = e
					}
				}
			})
			r.must("difficulty peaceful")
			a.wait(2)
			r.do(func() {
				for name, e := range came {
					if stays := e.Removed == entity.Alive; stays != r.data.Entities[e.Type].Peaceful {
						t.Errorf("%s stays in peace: %t", name, stays)
					}
				}
			})
			if len(came) < 50 {
				t.Errorf("only %d came", len(came))
			}
		}
		if said := r.run("summon pillager ~ ~ ~ {NoAI:1b}"); !strings.Contains(said, "Monsters cannot be summoned in Peaceful difficulty") {
			t.Error(said)
		}
		r.summon("minecraft:cow", at, "{Passengers:[{id:zombie}]}")
		if a.wait(2); len(r.of("minecraft:zombie")) != 0 {
			t.Error("a zombie rides in a peaceful world")
		}
	})
}

func TestRest(t *testing.T) {
	r := start(t, newDisk(testData()), nil)
	a := r.join("Alice")
	who := a.person()
	a.wait(5)
	r.do(func() {
		w := r.wild()
		if w.Rested(who.body) <= 0 || w.Clock(r.main().level) <= 0 {
			t.Error("no time has passed")
		}
		r.entities.Kill(who.body.Entity)
		if n := w.Rested(who.body); n != 0 {
			t.Errorf("a dead player has not slept for %d ticks", n)
		}
	})
}
