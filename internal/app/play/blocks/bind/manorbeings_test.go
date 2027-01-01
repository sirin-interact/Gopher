package bind

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const merchant = `{id:"minecraft:villager",NoAI:1b,VillagerData:{profession:"minecraft:farmer",level:2,type:"minecraft:plains"},Offers:{Recipes:[{buy:{id:"minecraft:emerald",count:1},sell:{id:"minecraft:cookie",count:1},maxUses:3,uses:0,rewardExp:0b}]}}`

// A villager that goes away while somebody trades keeps count of what it has sold.
func TestTradesEndWithTheVillager(t *testing.T) {
	scripts := map[string]func(*manor){}
	for what, do := range map[string]func(m *manor, e *entity.Entity){
		"is unloaded": func(m *manor, e *entity.Entity) {
			c := block.At(e.Body.Pos).Chunk()
			m.unload(m.lands[0], c)
			m.load(m.lands[0], c)
		},
		"goes through a portal": func(m *manor, e *entity.Entity) { m.goes(m.goes(e, m.lands[1], e.Body.Pos), m.lands[0], e.Body.Pos) },
		"stays":                 func(*manor, *entity.Entity) {},
	} {
		scripts[what] = func(m *manor) {
			l := m.lands[0]
			e := m.summon(l, geom.Vec3{X: 1.5, Y: 1, Z: 1.5}, merchant)
			r := m.join("Anna", l, porch)
			r.gives(0, m.thing("emerald", 64))
			for range 6 {
				e = m.all(l, "villager")[0]
				if !r.touches(e) {
					m.t.Fatal("no trade")
				}
				if r.screen.Window().ID() == 0 {
					break
				}
				r.left(r.slotOf(0))
				r.left(0)
				r.shift(2)
				do(m, e)
				for i := range len(r.screen.Window().Slots) {
					r.shift(i)
				}
				m.pass(2)
				r.screen.Close(container.ByPlayer)
				if r.inv.Get(0).Empty() {
					for i := range 36 {
						if st := r.inv.Get(i); !st.Empty() && m.nameOfItem(st) == "emerald" {
							r.inv.Set(0, r.inv.Take(i, 64))
						}
					}
				}
			}
			// The offer itself has one of each.
			if sold, paid := m.kind("cookie")-1, 64-(m.kind("emerald")-1); sold != 3 || paid != 3 {
				m.t.Errorf("%d cookies for %d emeralds", sold, paid)
			}
			m.want[1] = 61
		}
	}
	inManor(t, scripts)
}

// Whoever restocks, changes or dies while somebody has paid gives the price back or the goods, not both.
func TestOffersThatChangeWhilePaid(t *testing.T) {
	scripts := map[string]func(*manor){}
	for how, do := range map[string]func(m *manor, e *entity.Entity){
		"restocks": func(m *manor, e *entity.Entity) {
			for i := range m.ents.Trader(e).Offers {
				m.ents.Trader(e).Offers[i].Uses = 0
			}
		},
		"sells out": func(m *manor, e *entity.Entity) {
			for i := range m.ents.Trader(e).Offers {
				m.ents.Trader(e).Offers[i].Uses = 3
			}
		},
		"has no offers": func(m *manor, e *entity.Entity) { m.ents.Trader(e).Offers = nil },
		"dies":          func(m *manor, e *entity.Entity) { m.ents.Die(e) },
		"is removed":    func(m *manor, e *entity.Entity) { m.ents.Dismiss(e) },
	} {
		for _, late := range []bool{false, true} {
			scripts[fmt.Sprint(how, late)] = func(m *manor) {
				l := m.lands[0]
				e := m.summon(l, geom.Vec3{X: 1.5, Y: 1, Z: 1.5}, merchant)
				r := m.join("Anna", l, porch)
				r.gives(0, m.stack(`{id:"minecraft:emerald",count:10}`))
				r.touches(e)
				r.left(r.slotOf(0))
				r.left(0)
				if late {
					r.left(2)
				}
				do(m, e)
				r.left(2)
				r.shift(2)
				m.pass(2)
				r.shift(2)
				r.screen.Close(container.ByPlayer)
				m.pass(2)
				cookies, emeralds := m.kind("cookie"), m.kind("emerald")
				if list := m.all(l, "villager"); len(list) == 1 && m.ents.Trader(list[0]) != nil && len(m.ents.Trader(list[0]).Offers) > 0 { // one of each is the offer
					cookies, emeralds = cookies-1, emeralds-1
				}
				if cookies+emeralds != 10 {
					m.t.Errorf("%d cookies and %d emeralds", cookies, emeralds)
				}
			}
		}
	}
	inManor(t, scripts)
}

// What a being has in its hands is there once when it becomes another one, dies or goes while it does.
func TestBeingsThatChangeKeepWhatTheyHold(t *testing.T) {
	scripts := map[string]func(*manor){}
	for name, text := range map[string]string{
		"zombie drowns":             `{id:"minecraft:zombie",PersistenceRequired:1b,DrownedConversionTime:2,HandItems0,DROPS}`,
		"husk drowns":               `{id:"minecraft:husk",PersistenceRequired:1b,DrownedConversionTime:2,HandItems0,DROPS}`,
		"skeleton freezes":          `{id:"minecraft:skeleton",PersistenceRequired:1b,StrayConversionTime:2,HandItems0,DROPS}`,
		"piglin sickens":            `{id:"minecraft:piglin",PersistenceRequired:1b,TimeInOverworld:299,HandItems0,DROPS}`,
		"young piglin sickens":      `{id:"minecraft:piglin",IsBaby:1b,PersistenceRequired:1b,TimeInOverworld:299,HandItems0,DROPS}`,
		"copper golem rusts":        `{id:"minecraft:copper_golem",weather_state:"oxidized",next_weather_age:1L,HandItems0,DROPS}`,
		"zombie villager is healed": `{id:"minecraft:zombie_villager",PersistenceRequired:1b,ConversionTime:2,HandItems0,DROPS}`,
	} {
		for how, do := range map[string]func(m *manor, e *entity.Entity){
			"":                 func(*manor, *entity.Entity) {},
			" and dies":        func(m *manor, e *entity.Entity) { m.ents.Die(e) },
			" and travels":     func(m *manor, e *entity.Entity) { m.goes(e, m.lands[1], e.Body.Pos) },
			" and is unloaded": func(m *manor, e *entity.Entity) { m.unload(m.lands[0], block.At(e.Body.Pos).Chunk()) },
		} {
			for wait := range 5 {
				if how == "" && wait > 0 {
					continue
				}
				scripts[fmt.Sprintf("%s%s %d", name, how, wait)] = func(m *manor) {
					l := m.lands[0]
					x := text
					x = strings.ReplaceAll(x, "HandItems0", fmt.Sprintf(`equipment:{mainhand:%s,offhand:%s}`, m.saved(m.thing("iron_sword", 1)), m.saved(m.thing("golden_helmet", 1))))
					x = strings.ReplaceAll(x, "DROPS", `drop_chances:{mainhand:2.0f,offhand:2.0f}`)
					if strings.HasSuffix(name, "drowns") {
						for x := int32(0); x < 3; x++ {
							for y := int32(1); y < 4; y++ {
								for z := int32(0); z < 3; z++ {
									m.blocks.Set(l, p3(x, y, z), m.state("water"), false)
								}
							}
						}
					}
					if name == "skeleton freezes" {
						m.put(l, p3(1, 1, 1), "powder_snow")
						m.put(l, p3(1, 2, 1), "powder_snow")
					}
					e := m.summon(l, geom.Vec3{X: 1.5, Y: 1, Z: 1.5}, x)
					m.pass(wait)
					if e.Removed == entity.Alive {
						do(m, e)
					} else {
						for o := range l.Ents.(*entity.Index).All() {
							if _, mob := o.Logic.(*entities.Mob); mob {
								do(m, o)
								break
							}
						}
					}
					m.pass(20)
					if how == "" {
						m.until("it is another one", 5000, func() bool { return e.Removed != entity.Alive })
						m.pass(2)
					}
				}
			}
		}
	}
	inManor(t, scripts)
}

// Beings that share food, admire gold or carry something about have it once, also when they die, travel or go with their chunk in between.
func TestBeingsShareThings(t *testing.T) {
	scripts := map[string]func(*manor){}
	for what, kinds := range map[string][]string{
		"villagers": {`{id:"minecraft:villager",VillagerData:{profession:"minecraft:farmer",level:2,type:"minecraft:plains"}}`, `{id:"minecraft:villager"}`, `{id:"minecraft:villager"}`},
		"piglins":   {`{id:"minecraft:piglin",IsImmuneToZombification:1b}`, `{id:"minecraft:piglin",IsBaby:1b,IsImmuneToZombification:1b}`, `{id:"minecraft:piglin",IsImmuneToZombification:1b}`},
		"others":    {`{id:"minecraft:fox"}`, `{id:"minecraft:panda"}`, `{id:"minecraft:allay"}`, `{id:"minecraft:zombie",CanPickUpLoot:1b,IsImmuneToZombification:1b}`, `{id:"minecraft:raven"}`},
	} {
		for seed := range uint64(6) {
			scripts[fmt.Sprint(what, seed)] = func(m *manor) {
				l, r := m.lands[0], rand.New(rand.NewPCG(seed, 2))
				spot := func() geom.Vec3 { return geom.Vec3{X: r.Float64()*6 - 3, Y: 1, Z: r.Float64()*6 - 3} }
				for range 2 {
					for _, k := range kinds {
						if name, _, _ := strings.Cut(k[15:], `"`); m.d.ID("minecraft:entity_type", key.MC(name)) >= 0 {
							m.summon(l, spot(), k)
						}
					}
				}
				p := m.join("Anna", l, geom.Vec3{X: 20, Y: 1, Z: 20})
				p.Invulnerable = true
				for i := range 400 {
					if i%10 == 0 {
						name := map[string][]string{"villagers": {"wheat", "beetroot_seeds", "wheat_seeds", "bone_meal"}, "piglins": {"golden_sword", "golden_helmet", "golden_apple", "bell"}, "others": {"bone", "stick", "iron_sword", "iron_helmet"}}[what][r.IntN(4)]
						n := int32(1)
						if what == "villagers" {
							n += int32(r.IntN(30))
						}
						m.ents.DropItem(l, spot(), geom.Vec3{}, m.thing(name, n), 0)
					}
					list := slices.SortedFunc(l.Ents.(*entity.Index).All(), func(a, b *entity.Entity) int { return int(a.ID - b.ID) })
					if e := list[r.IntN(len(list))]; r.IntN(8) == 0 && !isPlayer(e) {
						switch _, mob := e.Logic.(*entities.Mob); r.IntN(5) {
						case 0:
							m.goes(m.goes(e, m.lands[1], spot()), l, spot())
						case 1:
							if mob && what != "villagers" {
								m.ents.Hurt(e, m.ents.Damage("minecraft:generic"), 1)
							}
						case 2:
							if c := block.At(e.Body.Pos).Chunk(); c != block.At(p.Body.Pos).Chunk() {
								m.unload(l, c)
								m.pass(1)
								m.load(l, c)
							}
						case 3:
							if mob && what != "villagers" && r.IntN(3) == 0 { // their food goes with them
								m.ents.Die(e)
							}
						}
					}
					m.pass(r.IntN(12))
				}
			}
		}
	}
	inManor(t, scripts)
}

// Several people want the same being in a bucket, or the same thing that it wears.
func TestTwoHandsForOneBeing(t *testing.T) {
	scripts := map[string]func(*manor){}
	for _, x := range []struct{ being, hand, gives string }{
		{`{id:"minecraft:cod"}`, "water_bucket", "cod_bucket"}, {`{id:"minecraft:axolotl"}`, "water_bucket", "axolotl_bucket"}, {`{id:"minecraft:tadpole"}`, "water_bucket", "tadpole_bucket"},
		{`{id:"minecraft:pig",equipment:{saddle:{id:"minecraft:saddle",count:1}}}`, "shears", "saddle"}, {`{id:"minecraft:snow_golem",Pumpkin:1b}`, "shears", "carved_pumpkin"},
		{`{id:"minecraft:horse",Tame:1b,equipment:{body:{id:"minecraft:iron_horse_armor",count:1},saddle:{id:"minecraft:saddle",count:1}}}`, "shears", "iron_horse_armor"},
		{`{id:"minecraft:happy_ghast",NoAI:1b,equipment:{body:{id:"minecraft:red_harness",count:1}}}`, "shears", "red_harness"}, {`{id:"minecraft:oak_boat"}`, "", "oak_boat"},
		{`{id:"minecraft:end_crystal"}`, "", ""}, {`{id:"minecraft:painting",facing:2b,variant:"minecraft:kebab",block_pos:[I;1,1,1]}`, "", "painting"},
		{`{id:"minecraft:arrow",pickup:1b,item:{id:"minecraft:arrow",count:1}}`, "", "arrow"},
	} {
		for _, how := range []string{"touch", "hit", "both"} {
			scripts[x.being+" "+how] = func(m *manor) {
				l := m.lands[0]
				m.put(l, p3(1, 1, 2), "stone")
				e := m.summon(l, geom.Vec3{X: 1.5, Y: 1.2, Z: 1.5}, x.being)
				for i := range 3 {
					r := m.join(fmt.Sprint("P", i), l, porch)
					if x.hand != "" {
						r.gives(0, m.stack(fmt.Sprintf(`{id:"minecraft:%s",count:1}`, x.hand)))
					}
				}
				for range 2 {
					for _, r := range m.people {
						if how != "hit" {
							m.ents.Interact(r.Player, e, entities.Touch{Sneaks: true, At: geom.Vec3{Y: 0.4}})
							m.ents.Interact(r.Player, e, entities.Touch{At: geom.Vec3{Y: 0.4}})
						}
						if how != "touch" {
							for range 6 {
								m.ents.Attack(r.Player, e)
							}
						}
					}
					m.ents.Hurt(e, m.ents.Damage("minecraft:explosion"), 50)
				}
				m.pass(4)
				if n := m.kind(x.gives); x.gives != "" && n > 1 {
					m.t.Errorf("there are %d %s", n, x.gives)
				}
			}
		}
	}
	inManor(t, scripts)
}

// What flies comes down once.
func TestShotsAndThrowsComeBackOnce(t *testing.T) {
	scripts := map[string]func(*manor){}
	for what, do := range map[string]func(m *manor, r *resident){
		"stays":   func(*manor, *resident) {},
		"swaps":   func(_ *manor, r *resident) { r.screen.SwapHands() },
		"drops":   func(_ *manor, r *resident) { r.screen.DropHeld(true) },
		"dies":    func(m *manor, r *resident) { m.ents.Die(r.Entity) },
		"leaves":  func(m *manor, r *resident) { m.back(r.Name, r.quit()) },
		"is gone": func(m *manor, r *resident) { r.quit() },
		"travels": func(m *manor, r *resident) { m.goes(r.Entity, m.lands[1], porch) },
		"is full": func(m *manor, r *resident) {
			for i := range inventory.PlayerSize {
				if r.inv.Get(i).Empty() {
					r.gives(i, m.thing("blaze_rod", 64))
				}
			}
		},
	} {
		for name, more := range map[string]string{"trident": "", "loyal trident": `"minecraft:enchantments":{"minecraft:loyalty":3}`, "bow": "", "crossbow": ""} {
			for _, when := range []string{"before", "after"} {
				scripts[fmt.Sprintf("%s %s %s", name, what, when)] = func(m *manor) {
					r := m.join("Anna", m.lands[0], porch)
					r.Body.Rot = geom.Rot{Pitch: -80}
					kind, extra := name, []string{}
					if more != "" {
						kind, extra = "trident", []string{more}
					}
					r.gives(0, m.thing(kind, 1, extra...))
					if name == "bow" || name == "crossbow" {
						r.gives(9, m.thing("arrow", 1))
					}
					r.usesAir(false)
					m.pass(30)
					if when == "before" {
						do(m, r)
					}
					if len(m.people) > 0 {
						m.ents.Release(m.people[0].Player)
						m.people[0].usesAir(false)
					}
					if when == "after" {
						do(m, r)
					}
					m.pass(120)
				}
			}
		}
	}
	inManor(t, scripts)
}

// A loyal trident and what lies about change the world while their owner does.
func TestTridentsFollowOnce(t *testing.T) {
	scripts := map[string]func(*manor){}
	for first := range 8 {
		for back := range 3 {
			scripts[fmt.Sprint(first, back)] = func(m *manor) {
				r := m.join("Anna", m.lands[0], porch)
				r.gives(0, m.thing("trident", 1, `"minecraft:enchantments":{"minecraft:loyalty":3}`))
				r.Body.Rot = geom.Rot{Pitch: -20}
				r.usesAir(false)
				m.pass(12)
				m.ents.Release(r.Player)
				m.pass(first * 3)
				for _, e := range m.all(m.lands[0], "trident") {
					m.goes(e, m.lands[1], e.Body.Pos)
				}
				m.pass(back)
				m.goes(r.Entity, m.lands[1], porch)
				m.pass(back * 4)
				m.goes(r.Entity, m.lands[0], porch)
				m.pass(60)
			}
		}
	}
	inManor(t, scripts)
}

// A rod pulls things out of the reach of others.
func TestRodsPullThings(t *testing.T) {
	inManor(t, map[string]func(*manor){"pull": func(m *manor) {
		l := m.lands[0]
		m.put(l, p3(0, 0, 4), "hopper[facing=down]")
		a, b := m.join("Anna", l, porch), m.join("Ben", l, geom.Vec3{X: 0.5, Y: 1, Z: 5.5})
		a.gives(0, m.stack(`{id:"minecraft:fishing_rod",count:1}`))
		for i := range 20 {
			a.Body.Rot = geom.Rot{Pitch: 20}
			m.ents.DropItem(l, geom.Vec3{X: 0.5, Y: 1, Z: 4.2}, geom.Vec3{}, m.thing("diamond", 2), int32(i%15))
			a.usesAir(false)
			m.pass(3 + i%9)
			a.usesAir(false)
			if i%5 == 0 {
				m.goes(b.Entity, m.lands[1-b.land().Index], porch)
			}
			m.pass(i % 4)
		}
	}})
}

// A totem saves once.
func TestTotemsSaveOnce(t *testing.T) {
	inManor(t, map[string]func(*manor){"": func(m *manor) {
		r := m.join("Anna", m.lands[0], porch)
		r.gives(0, m.stack(`{id:"minecraft:totem_of_undying",count:1}`)).gives(40, m.stack(`{id:"minecraft:totem_of_undying",count:1}`))
		for left := int64(1); left >= 0; left-- {
			r.screen.SwapHands()
			m.ents.Hurt(r.Entity, m.ents.Damage("minecraft:magic"), 1000)
			r.screen.SwapHands()
			if n := m.kind("totem_of_undying"); n != left || r.Dead() {
				m.t.Errorf("%d left, dead %t", n, r.Dead())
			}
			m.pass(25)
		}
		m.ents.Hurt(r.Entity, m.ents.Damage("minecraft:magic"), 1000)
		if !r.Dead() {
			m.t.Error("lives without one")
		}
	}})
}

// What dies with a player is there once, whatever the rule says by the time it comes back.
func TestKeepInventoryInBetween(t *testing.T) {
	scripts := map[string]func(*manor){}
	for _, died := range []int32{0, 1} {
		for _, back := range []int32{0, 1} {
			for _, leaves := range []bool{false, true} {
				scripts[fmt.Sprintf("%d then %d, leaves %t", died, back, leaves)] = func(m *manor) {
					r := m.join("Anna", m.lands[0], porch)
					for i := range 41 {
						r.gives(i, m.thing("diamond", 64))
					}
					m.rules["minecraft:keep_inventory"] = died
					m.ents.Die(r.Entity)
					m.pass(3)
					m.rules["minecraft:keep_inventory"] = back
					if leaves {
						r = m.back("Anna", r.quit())
						m.pass(3)
					}
					m.ents.Respawn(r.Player, entities.Place{Level: m.lands[0], Pos: porch})
					m.pass(3)
				}
			}
		}
	}
	inManor(t, scripts)
}

// Everything goes to and fro through a portal, much of it at the same time, while people, beings and hoppers take it on both sides.
func TestNothingIsLostInPortals(t *testing.T) {
	scripts := map[string]func(*manor){}
	for seed := range uint64(4) {
		scripts[fmt.Sprint(seed)] = func(m *manor) {
			r := rand.New(rand.NewPCG(seed, 3))
			for _, l := range m.lands[:2] {
				for x := int32(-1); x <= 1; x++ {
					for y := int32(1); y <= 2; y++ {
						m.blocks.Set(l, p3(x, y, 0), m.state("nether_portal[axis=x]"), false)
					}
				}
				m.put(l, p3(1, 1, 1), "hopper[facing=down]")
				for z := int32(-5); z < 5; z++ {
					if z != 0 {
						m.blocks.Set(l, p3(-1, 1, z), m.state("rail"), false)
					}
				}
			}
			l := m.lands[0]
			a := m.join("Anna", l, porch)
			for i := range 9 {
				a.gives(i, m.thing("diamond", 64))
			}
			held := func() string { return m.saved(m.thing("iron_sword", 1)) }
			for _, x := range []string{
				`{id:"minecraft:allay",equipment:{mainhand:` + held() + `}}`, `{id:"minecraft:fox",equipment:{mainhand:` + held() + `},drop_chances:{mainhand:2.0f}}`,
				`{id:"minecraft:zombie",CanPickUpLoot:1b,PersistenceRequired:1b,equipment:{mainhand:` + held() + `},drop_chances:{mainhand:2.0f}}`,
				`{id:"minecraft:chest_minecart",Items:[{Slot:3b,` + held()[1:] + `]}`, `{id:"minecraft:hopper_minecart",Items:[{Slot:3b,` + held()[1:] + `]}`,
				`{id:"minecraft:oak_chest_boat",Items:[{Slot:3b,` + held()[1:] + `]}`, `{id:"minecraft:donkey",Tame:1b,ChestedHorse:1b,Items:[{Slot:3b,` + held()[1:] + `]}`,
				`{id:"minecraft:armor_stand",equipment:{head:` + held() + `}}`, `{id:"minecraft:trident",pickup:1b,item:` + m.saved(m.thing("trident", 1)) + `}`,
				`{id:"minecraft:pig",Passengers:[{id:"minecraft:piglin",IsImmuneToZombification:1b,PersistenceRequired:1b,equipment:{mainhand:` + held() + `},drop_chances:{mainhand:2.0f}}]}`,
			} {
				m.summon(l, geom.Vec3{X: r.Float64()*3 - 1, Y: 1, Z: 0.5}, x)
			}
			for range 150 {
				for range r.IntN(3) {
					a.screen.DropHeld(r.IntN(2) == 0)
					m.ents.Select(a.Player, r.IntN(9))
				}
				for _, l := range m.lands[:2] {
					list := slices.SortedFunc(l.Ents.(*entity.Index).All(), func(a, b *entity.Entity) int { return int(a.ID - b.ID) })
					for _, e := range list {
						if r.IntN(12) == 0 && e.Vehicle == 0 && e.Removed == entity.Alive {
							m.ents.Move(e, entities.Place{Level: l, Pos: geom.Vec3{X: r.Float64()*3 - 1, Y: 1, Z: 0.5}})
							if r.IntN(2) == 0 {
								delete(m.rests, e.ID)
							}
						}
					}
				}
				if r.IntN(20) == 0 {
					c := geom.ChunkPos{X: int32(-r.IntN(2)), Z: int32(-r.IntN(2))}
					if side := m.lands[1-a.land().Index]; m.away[manorSpot{side.Index, c}] == nil {
						m.unload(side, c)
					}
				}
				if m.pass(r.IntN(6)); r.IntN(4) == 0 {
					for x := int32(-1); x <= 0; x++ {
						for z := int32(-1); z <= 0; z++ {
							m.load(m.lands[0], geom.ChunkPos{X: x, Z: z})
							m.load(m.lands[1], geom.ChunkPos{X: x, Z: z})
						}
					}
				}
			}
		}
	}
	inManor(t, scripts)
}
