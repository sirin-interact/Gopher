package bind

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/recipe"
)

// partings are the ways in which a player is taken away from a window.
var partings = map[string]func(r *resident, window func()) *resident{
	"closes": func(r *resident, _ func()) *resident {
		r.screen.Closed(in.CloseContainer{Container: r.screen.Window().ID()})
		return r
	},
	"leaves": func(r *resident, _ func()) *resident { m, name := r.m, r.Name; return m.back(name, r.quit()) },
	"dies":   func(r *resident, _ func()) *resident { r.m.ents.Die(r.Entity); return r },
	"dies keeping all": func(r *resident, _ func()) *resident {
		r.m.rules["minecraft:keep_inventory"] = 1
		r.m.ents.Die(r.Entity)
		r.m.rules["minecraft:keep_inventory"] = 0
		r.m.pass(2)
		r.m.ents.Respawn(r.Player, entities.Place{Level: r.m.lands[0], Pos: porch})
		return r
	},
	"opens it again": func(r *resident, window func()) *resident { window(); return r },
	"changes world":  func(r *resident, _ func()) *resident { r.m.goes(r.Entity, r.m.lands[1], porch); return r },
	"goes far away": func(r *resident, _ func()) *resident {
		r.m.goes(r.Entity, r.land(), geom.Vec3{X: 30.5, Y: 1, Z: 0.5})
		return r
	},
	"throws and leaves": func(r *resident, _ func()) *resident {
		r.screen.DropHeld(true)
		r.screen.DropHeld(true)
		m, name := r.m, r.Name
		return m.back(name, r.quit())
	},
}

// windowsOf are all windows with slots, and things that fit into them.
var windowsOf = map[string][]string{
	"chest": {"diamond"}, "trapped_chest": {"diamond"}, "barrel": {"diamond"}, "ender_chest": {"diamond"}, "shulker_box": {"diamond"}, "dispenser": {"diamond"}, "dropper": {"diamond"},
	"hopper": {"diamond"}, "furnace": {"diamond", "stick"}, "brewing_stand": {"potion", "potion", "potion", "nether_wart"}, "crafting_table": {"stick", "flint", "feather"},
	"anvil": {"iron_sword", "iron_sword"}, "enchanting_table": {"iron_sword", "lapis_lazuli"}, "grindstone": {"iron_sword", "iron_sword"}, "loom": {"white_banner", "red_dye"},
	"smithing_table": {"netherite_upgrade_smithing_template", "diamond_sword", "netherite_ingot"}, "stonecutter": {"stone"}, "cartography_table": {"filled_map", "paper"},
	"crafter": {"stick", "flint", "feather"}, "beacon": {"diamond"},
}

var extras = map[string][]string{"filled_map": {`"minecraft:map_id":1`}}

// What is in a window and at the mouse pointer stays somewhere, whatever takes the player away and however full its pockets are.
func TestNothingIsLostWithAWindow(t *testing.T) {
	scripts := map[string]func(m *manor){}
	for name, fits := range windowsOf {
		scripts[name] = func(m *manor) {
			l, at := m.lands[0], geom.BlockPos{X: 2, Y: 1, Z: 1}
			for _, how := range slices.Sorted(maps.Keys(partings)) {
				m.blocks.BreakAt(l, at, true, nil)
				m.put(l, at, name)
				r := m.join("Anna "+how, l, porch)
				r.fills(at, fits)
				r = partings[how](r, func() { r.uses(at) })
				m.pass(3)
				r.quit()
				m.is(how)
			}
		}
	}
	inManor(t, scripts)
}

// fills opens a window, puts one of each thing into it, fills all pockets and keeps a stack at the mouse pointer.
func (r *resident) fills(at geom.BlockPos, fits []string) {
	m := r.m
	m.t.Helper()
	if r.uses(at); r.opened == nil {
		m.t.Fatal("no window")
	}
	w, free := r.screen.Window(), 0
	for i, what := range fits {
		r.gives(i, m.thing(what, min(m.most(what), 16), extras[what]...))
		r.left(r.slotOf(i))
		for w.Slots[free].Output != nil {
			free++
		}
		r.clickSlot(free, 1, in.Pickup) // one of them goes into the window
		if w.Slots[free].Get().Empty() {
			m.t.Fatalf("%s does not go into the window", what)
		}
		free++
		r.left(r.slotOf(i))
	}
	for i := range r.inv.Len() {
		if r.inv.Get(i).Empty() {
			r.gives(i, m.thing("blaze_rod", 64))
		}
	}
	r.left(r.slotOf(3))
	r.gives(3, m.thing("blaze_rod", 64))
	if w.Carried.Empty() {
		m.t.Fatal("nothing at the mouse pointer")
	}
}

// most returns how many of an item fit into a slot.
func (m *manor) most(name string) int32 {
	return m.goods.Items.StackSize(item.Stack{Item: m.d.ID("minecraft:item", key.MC(name)), Count: 1})
}

// carriers are beings with a chest, and how a player looks into it.
var carriers = map[string]string{
	"donkey":          `{id:"minecraft:donkey",Tame:1b,ChestedHorse:1b,NoAI:1b}`,
	"llama":           `{id:"minecraft:llama",Tame:1b,ChestedHorse:1b,Strength:5,NoAI:1b}`,
	"chest boat":      `{id:"minecraft:oak_chest_boat"}`,
	"chest minecart":  `{id:"minecraft:chest_minecart"}`,
	"hopper minecart": `{id:"minecraft:hopper_minecart"}`,
}

// rummages opens what a being carries, and takes something out with the mouse.
func (r *resident) rummages(e *entity.Entity) {
	r.m.t.Helper()
	if !r.m.ents.Interact(r.Player, e, entities.Touch{Sneaks: true, At: geom.Vec3{Y: 0.5}}) || r.screen.Window().ID() == 0 {
		r.m.t.Fatal("no window")
	}
	for i, x := range r.screen.Window().Slots {
		if x.Inv != r.inv && !x.Get().Empty() {
			r.left(i)
			return
		}
	}
	r.m.t.Fatal("nothing in the window")
}

// What becomes of a chest on legs or wheels while two people have it open, and one of them holds something from it.
func TestChestsThatGoWhileTheyAreOpen(t *testing.T) {
	scripts := map[string]func(*manor){}
	for name, text := range carriers {
		for what, do := range map[string]func(m *manor, e *entity.Entity, a, b *resident){
			"dies": func(m *manor, e *entity.Entity, a, b *resident) { m.ends(e, b) },
			"dies in a portal": func(m *manor, e *entity.Entity, a, b *resident) {
				m.leaves = append(m.leaves, func() { m.goes(e, m.lands[1], e.Body.Pos) })
				m.ends(e, b)
			},
			"goes and dies": func(m *manor, e *entity.Entity, a, b *resident) {
				there := m.goes(e, m.lands[1], e.Body.Pos)
				m.ents.Die(e)
				if there.Logic != nil {
					m.ents.Die(there)
				}
			},
			"goes through a portal": func(m *manor, e *entity.Entity, a, b *resident) { m.goes(e, m.lands[1], e.Body.Pos) },
			"comes back": func(m *manor, e *entity.Entity, a, b *resident) {
				m.goes(m.goes(e, m.lands[1], e.Body.Pos), m.lands[0], e.Body.Pos)
			},
			"is unloaded": func(m *manor, e *entity.Entity, a, b *resident) { m.unload(m.lands[0], block.At(e.Body.Pos).Chunk()) },
			"is unloaded and back": func(m *manor, e *entity.Entity, a, b *resident) {
				c := block.At(e.Body.Pos).Chunk()
				m.unload(m.lands[0], c)
				m.load(m.lands[0], c)
			},
			"leaves with its rider": func(m *manor, e *entity.Entity, a, b *resident) { m.ents.Ride(b.Entity, e); b.quit() },
			"leaves and comes back": func(m *manor, e *entity.Entity, a, b *resident) {
				m.ents.Ride(b.Entity, e)
				m.back("Ben", b.quit())
			},
			"is blown up": func(m *manor, e *entity.Entity, a, b *resident) {
				m.Explode(m.lands[0], entities.Blast{At: geom.Vec3{X: e.Body.Pos.X, Y: 3.5, Z: e.Body.Pos.Z}, Power: 2, Spares: true})
			},
		} {
			scripts[name+" "+what] = func(m *manor) {
				l := m.lands[0]
				e := m.summon(l, geom.Vec3{X: 1.5, Y: 1, Z: 1.5}, text)
				a, b := m.join("Anna", l, porch), m.join("Ben", l, geom.Vec3{X: 2.5, Y: 1, Z: 0.5})
				m.pass(1)
				a.Invulnerable, b.Invulnerable = true, true
				hold := m.ents.Bag(e)
				if hold == nil {
					hold = m.ents.Cargo(e)
				}
				for i := range hold.Len() {
					hold.Set(i, m.thing("diamond", 64))
				}
				a.rummages(e)
				b.rummages(e)
				do(m, e, a, b)
				for _, r := range []*resident{a, b} { // whatever the window still seems to hold
					for i := range len(r.screen.Window().Slots) {
						r.shift(i)
					}
				}
				m.pass(4)
				a.screen.Click(in.Click{Container: a.screen.Window().ID(), Slot: -999, Mode: in.Pickup})
				m.pass(2)
			}
		}
	}
	inManor(t, scripts)
}

// ends kills a being or breaks a vehicle.
func (m *manor) ends(e *entity.Entity, by *resident) {
	if _, ok := e.Logic.(*entities.Mob); ok {
		m.ents.Die(e)
		return
	}
	for range 30 {
		if e.Removed != entity.Alive {
			return
		}
		m.ents.Attack(by.Player, e)
	}
	m.t.Error("it does not break")
}

// A thing that several want to have at the same time goes to one of them.
func TestManyHandsForOneThing(t *testing.T) {
	inManor(t, map[string]func(*manor){
		"on the ground": func(m *manor) {
			l := m.lands[0]
			m.put(l, p3(1, 1, 1), "hopper[facing=down]")
			for i := range 4 {
				m.join(fmt.Sprint("P", i), l, geom.Vec3{X: 1.5, Y: 1.7, Z: 1.5})
			}
			m.summon(l, geom.Vec3{X: 1.5, Y: 1.7, Z: 1.5}, `{id:"minecraft:hopper_minecart"}`)
			for _, x := range inmates {
				m.summon(l, geom.Vec3{X: 1.5, Y: 1.7, Z: 1.5}, x)
			}
			for range 30 {
				for range 4 {
					m.ents.DropItem(l, geom.Vec3{X: 1.5, Y: 1.9, Z: 1.5}, geom.Vec3{}, m.thing("iron_sword", 1), 0)
					m.ents.DropItem(l, geom.Vec3{X: 1.5, Y: 1.9, Z: 1.5}, geom.Vec3{}, m.thing("flint", 17), 0)
				}
				m.pass(3)
			}
		},
		"in a frame": func(m *manor) {
			l := m.lands[0]
			m.put(l, p3(1, 1, 3), "stone")
			a, b := m.join("Anna", l, porch), m.join("Ben", l, porch)
			for i := range 9 {
				f := m.summon(l, geom.Vec3{X: 1.5, Y: 1.5, Z: 2.97}, `{id:"minecraft:item_frame",Facing:2b,block_pos:[I;1,1,2]}`)
				a.gives(20+i, m.thing("diamond", 3))
				a.inv.Set(0, a.inv.Take(20+i, 3))
				a.touches(f)
				b.touches(f)
				m.pass(1)
				m.ents.Attack(a.Player, f)
				m.ents.Attack(b.Player, f)
				m.put(l, p3(1, 1, 3), "air")
				m.pass(3)
				a.inv.Set(30, a.inv.Take(0, 64))
				m.ents.Throw(a.Player, a.inv.Take(30, 64))
				m.put(l, p3(1, 1, 3), "stone")
			}
		},
		"on a stand": func(m *manor) {
			l := m.lands[0]
			e := m.summon(l, geom.Vec3{X: 1.5, Y: 1, Z: 1.5}, `{id:"minecraft:armor_stand",ShowArms:1b}`)
			a, b := m.join("Anna", l, porch), m.join("Ben", l, porch)
			a.gives(0, m.thing("iron_helmet", 1))
			b.gives(0, m.thing("golden_helmet", 1)).gives(1, m.thing("iron_sword", 1))
			for i := range 24 {
				for _, r := range []*resident{a, b} {
					m.ents.Select(r.Player, i%3)
					m.ents.Interact(r.Player, e, entities.Touch{At: geom.Vec3{Y: float64(i%4) * 0.55}})
				}
				m.pass(i % 2)
			}
			for range 4 {
				m.ents.Attack(a.Player, e)
				m.ents.Attack(b.Player, e)
			}
		},
		"in a jukebox, a pot and a shelf of books": func(m *manor) {
			l := m.lands[0]
			a, b := m.join("Anna", l, porch), m.join("Ben", l, porch)
			places := map[string]geom.BlockPos{"jukebox": p3(1, 1, 1), "decorated_pot": p3(2, 1, 1), "chiseled_bookshelf[facing=north]": p3(0, 1, 2), "lectern[facing=north]": p3(-1, 1, 1), "composter": p3(-1, 1, 2)}
			for name, at := range places {
				m.put(l, at, name)
				m.put(l, block.Next(at, geom.Down), "hopper[facing=down]")
			}
			for i, x := range []string{"music_disc_13", "flint", "written_book", "written_book"} {
				a.gives(i, m.thing(x, 1))
				b.gives(i, m.thing(x, 1))
			}
			for i := range 200 {
				for _, r := range []*resident{a, b} {
					m.ents.Select(r.Player, i/3%5)
					for _, at := range places {
						r.clicks(at, geom.North)
					}
				}
				if m.pass(i % 3); i%50 == 49 {
					for name, at := range places {
						m.blocks.BreakAt(l, at, true, a.Entity)
						m.blocks.BreakAt(l, at, true, b.Entity)
						m.pass(1)
						m.put(l, at, name)
					}
				}
			}
		},
	})
}

// Two people who do the same in the same tick get together what one of them would get.
func TestTwoHandsAtOnce(t *testing.T) {
	scripts := map[string]func(*manor){}
	for _, x := range []struct {
		block, hand, gives string
		most               int64
	}{
		{"water", "bucket", "water_bucket", 1}, {"lava", "bucket", "lava_bucket", 1}, {"powder_snow", "bucket", "powder_snow_bucket", 1}, {"water_cauldron[level=3]", "bucket", "water_bucket", 1},
		{"lava_cauldron", "bucket", "lava_bucket", 1}, {"powder_snow_cauldron[level=3]", "bucket", "powder_snow_bucket", 1}, {"water_cauldron[level=1]", "glass_bottle", "potion", 1},
		{"beehive[honey_level=5]", "glass_bottle", "honey_bottle", 1}, {"beehive[honey_level=5]", "shears", "honeycomb", 3}, {"potted_poppy", "", "poppy", 1}, {"composter[level=8]", "", "bone_meal", 1},
		{"sweet_berry_bush[age=3]", "", "sweet_berries", 3}, {"cave_vines[berries=true]", "", "glow_berries", 1}, {"pumpkin", "shears", "pumpkin_seeds", 4}, {"oak_sign", "", "", 0},
		{"chiseled_bookshelf[facing=north]", "", "", 0},
	} {
		for _, full := range []bool{false, true} {
			scripts[fmt.Sprintf("%s with %s, full %t", x.block, x.hand, full)] = func(m *manor) {
				l, at := m.lands[0], p3(1, 1, 1)
				if x.block[:4] == "cave" {
					m.put(l, p3(1, 2, 1), "stone")
				}
				if x.block[:4] == "swee" {
					m.put(l, p3(1, 0, 1), "dirt")
				}
				m.blocks.Set(l, at, m.state(x.block), false)
				for i := range 2 {
					r := m.join(fmt.Sprint("P", i), l, porch)
					r.Body.Rot = geom.Rot{Yaw: -45, Pitch: 55}
					if x.hand != "" {
						r.gives(0, m.stack(fmt.Sprintf(`{id:"minecraft:%s",count:1}`, x.hand)))
						if x.hand != "shears" {
							r.inv.Set(0, r.inv.Get(0).WithCount(5))
						}
					}
					for i := 1; full && i < 36; i++ {
						r.gives(i, m.thing("blaze_rod", 64))
					}
				}
				for range 2 {
					for _, r := range m.people {
						r.clicks(at, geom.North)
						r.usesAir(false)
					}
				}
				m.pass(3)
				if n := m.kind(x.gives); x.gives != "" && (n > x.most || n == 0) {
					m.t.Errorf("they have %d %s", n, x.gives)
				}
			}
		}
	}
	inManor(t, scripts)
}

// Boxes that a piston breaks while people and hoppers take things out of them.
func TestBoxesThatBreakWhileTheyAreUsed(t *testing.T) {
	scripts := map[string]func(*manor){}
	for what, do := range map[string]func(m *manor, at geom.BlockPos){
		"piston": func(m *manor, at geom.BlockPos) {
			m.put(m.lands[0], p3(0, 1, 2), "piston[facing=east]")
			m.put(m.lands[0], p3(-1, 1, 2), "redstone_block")
		},
		"hand": func(m *manor, at geom.BlockPos) { m.blocks.BreakAt(m.lands[0], at, true, m.people[0].Entity) },
		"two hands": func(m *manor, at geom.BlockPos) {
			m.blocks.Mine(m.people[0].hand, at)
			m.blocks.Mine(m.people[1].hand, at)
		},
		"blast": func(m *manor, at geom.BlockPos) {
			m.Explode(m.lands[0], entities.Blast{At: geom.Vec3{X: 1.5, Y: 2.5, Z: 1.5}, Power: 3})
		},
		"chunk":   func(m *manor, at geom.BlockPos) { m.reload(m.lands[0], at.Chunk()) },
		"command": func(m *manor, at geom.BlockPos) { m.blocks.Break(m.lands[0], at) },
	} {
		for _, name := range []string{"shulker_box", "chest", "barrel", "hopper[facing=west]", "dropper", "crafter", "furnace", "brewing_stand", "trapped_chest", "copper_chest"} {
			for wait := range 9 {
				if name != "shulker_box" && wait != 1 && wait != 8 {
					continue
				}
				scripts[fmt.Sprintf("%s %s %d", name, what, wait)] = func(m *manor) {
					l, at := m.lands[0], p3(1, 1, 2)
					m.put(l, p3(1, 0, 2), "hopper[facing=east]")
					m.put(l, at, name)
					m.put(l, p3(1, 2, 2), "hopper[facing=down]")
					for i := range m.inside(l, at).Len() {
						m.inside(l, at).Set(i, m.thing("diamond", 3))
					}
					m.inside(l, p3(1, 2, 2)).Set(0, m.thing("flint", 20))
					a, b := m.join("Anna", l, geom.Vec3{X: 0.5, Y: 1, Z: -0.5}), m.join("Ben", l, geom.Vec3{X: 1.5, Y: 1, Z: -0.5})
					a.Invulnerable, b.Invulnerable = true, true
					a.uses(at)
					b.uses(at)
					m.pass(wait)
					a.left(0)
					b.shift(1)
					do(m, at)
					a.left(0)
					a.shift(2)
					b.shift(2)
					b.left(0)
					m.pass(1)
					a.shift(1)
					b.left(-999)
					m.pass(12)
					m.lossy = what == "blast" // which destroys things on the ground too
				}
			}
		}
	}
	inManor(t, scripts)
}

// Anvils that break while somebody works with them leave what was in them.
func TestAnvilsBreakWithSomethingInThem(t *testing.T) {
	inManor(t, map[string]func(*manor){"rename": func(m *manor) {
		l := m.lands[0]
		m.put(l, p3(1, 1, 1), "damaged_anvil")
		r := m.join("Anna", l, porch)
		r.gives(0, m.thing("iron_sword", 1))
		r.XP.Level = 1000
		for n := 0; m.name(l, p3(1, 1, 1)) == "damaged_anvil"; n++ {
			if n > 300 {
				m.t.Fatal("it does not break")
			}
			r.uses(p3(1, 1, 1))
			r.shift(r.slotOf(0))
			r.screen.Rename(in.Rename{Name: fmt.Sprint("x", n)})
			if n%2 == 0 {
				r.shift(2)
			} else {
				r.left(2)
			}
			r.left(0)
			r.screen.Close(container.ByPlayer)
			if at := slices.IndexFunc(r.inv.All(), func(st item.Stack) bool { return !st.Empty() }); at > 0 {
				r.inv.Set(0, r.inv.Take(at, 1))
			}
			if r.inv.Get(0).Empty() {
				m.t.Fatal("the sword is not back")
			}
		}
	}})
}

// The recipe book lays out what somebody has, and nothing more.
func TestRecipeBooksTakeWhatIsThere(t *testing.T) {
	inManor(t, map[string]func(*manor){"book": func(m *manor) {
		l := m.lands[0]
		m.put(l, p3(1, 1, 1), "crafting_table")
		r := m.join("Anna", l, porch)
		r.uses(p3(1, 1, 1))
		views := map[key.Key]*recipe.View{}
		for _, v := range m.goods.Book.Views(nil) {
			views[v.Name] = &v
		}
		rnd := rand.New(rand.NewPCG(1, 4))
		for i := range 36 {
			name := []string{"stick", "iron_ingot", "diamond", "flint", "feather"}[i%5]
			r.gives(i, m.thing(name, int32(1+rnd.IntN(64))))
		}
		for range 300 {
			v := views[key.MC([]string{"iron_sword", "iron_pickaxe", "diamond_hoe", "arrow", "iron_block", "ladder", "diamond_chestplate"}[rnd.IntN(7)])]
			if v == nil {
				m.t.Fatal("no such recipe")
			}
			r.screen.Fill(r.screen.Window().ID(), v, rnd.IntN(2) == 0)
			if n := 1 + rnd.IntN(45); rnd.IntN(3) == 0 {
				r.clickSlot(n, int8(rnd.IntN(2)), []in.ClickMode{in.Pickup, in.QuickMove, in.Throw}[rnd.IntN(3)])
			}
			if rnd.IntN(9) == 0 {
				r.screen.Close(container.ByPlayer)
				r.uses(p3(1, 1, 1))
			}
			if rnd.IntN(5) == 0 {
				m.pass(1)
			}
		}
	}})
}

// Nobody gets anything by asking for it in the wrong way.
func TestLiesOfClients(t *testing.T) {
	inManor(t, map[string]func(*manor){
		"creative slots in survival": func(m *manor) {
			r := m.join("Anna", m.lands[0], porch)
			r.gives(0, m.thing("diamond", 1))
			st := r.inv.Get(0)
			for _, n := range []int32{-5, 0, 1, 64, 1 << 30} {
				for _, slot := range []int16{-1, 0, 9, 36, 45, 46, 3000, -32768} {
					r.screen.Creative(in.CreativeSlot{Slot: slot, Item: st.WithCount(n)})
				}
			}
		},
		"strange clicks": func(m *manor) {
			l := m.lands[0]
			m.put(l, p3(1, 1, 1), "chest")
			r := m.join("Anna", l, porch)
			for i := range 9 {
				r.gives(i, m.thing("diamond", 64))
			}
			r.uses(p3(1, 1, 1))
			id := r.screen.Window().ID()
			for _, window := range []int32{id, id - 1, id + 1, 0, -1, 1 << 30} {
				for _, slot := range []int16{-32768, -999, -2, -1, 0, 1, 27, 54, 62, 63, 64, 32767} {
					for _, button := range []int8{-128, -1, 0, 1, 2, 3, 4, 5, 6, 8, 9, 10, 40, 41, 127} {
						for mode := in.Pickup; mode < in.PickupAll+3; mode++ {
							r.screen.Click(in.Click{Container: window, State: int32(button) * 100, Slot: slot, Button: button, Mode: mode})
						}
					}
				}
				m.pass(1)
			}
		},
	})
}

// Anvils of players in creative mode last forever.
func TestCreativePlayersWearNoAnvils(t *testing.T) {
	inManor(t, map[string]func(*manor){"rename": func(m *manor) {
		l := m.lands[0]
		m.put(l, p3(1, 1, 1), "anvil")
		r := m.join("Anna", l, porch)
		r.gives(0, m.thing("iron_sword", 1))
		m.ents.SetMode(r.Player, entities.Creative)
		for n := range 150 {
			r.uses(p3(1, 1, 1))
			r.shift(r.slotOf(0))
			r.screen.Rename(in.Rename{Name: fmt.Sprint("x", n)})
			r.left(2)
			r.left(r.slotOf(0))
			r.screen.Close(container.ByPlayer)
			if got := r.inv.Get(0); got.Empty() {
				m.t.Fatal("the sword is not back")
			}
		}
		if name := m.name(l, p3(1, 1, 1)); name != "anvil" {
			m.t.Errorf("it has become a %s", name)
		}
	}})
}
