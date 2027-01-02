package entities

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// eachPacked runs f in every version with a pack that names other members of tags, such as "block/sand": "stone clay".
func eachPacked(t *testing.T, tags map[string]string, f func(t *testing.T, b *lab)) {
	everyVersion(t, func(t *testing.T, was *lab) {
		d := was.data
		all := maps.Clone(d.AllTags())
		for name, members := range tags {
			at := strings.LastIndex(name, "/")
			reg, list := key.MC(name[:at]), []registry.ID{}
			for _, m := range strings.Fields(members) {
				if id := d.ID(reg, key.MC(m)); id != registry.None {
					list = append(list, id)
				}
			}
			slices.Sort(list)
			of := maps.Clone(all[reg])
			if of == nil {
				of = map[key.Key][]registry.ID{}
			}
			of[key.MC(name[at+1:])] = list
			all[reg] = of
		}
		b := newLabWith(t, d.With(&registry.Fresh{Tags: all, File: d.Files, List: d.Dir}), nil)
		b.place(-12, 63, -12, 12, 63, 12, "stone")
		f(t, b)
	})
}

// Measured with falls of 11 blocks through one of them, 3 blocks above the ground.
func TestPacksChooseWhatEndsFalls(t *testing.T) {
	eachPacked(t, map[string]string{"block/fall_damage_resetting": "short_grass tripwire wither_rose"}, func(t *testing.T, b *lab) {
		for i, x := range []struct {
			block string
			hurt  bool
		}{{"fern", true}, {"short_grass", false}, {"vine", false}, {"tripwire", false}, {"wither_rose", false}} {
			at := int32(4*i - 8)
			b.place(at, 66, 0, at, 66, 0, x.block)
			e, m := b.put("husk", float64(at)+0.5, 74, 0.5)
			b.until("it lands", 400, func() bool { return e.Body.OnGround })
			b.pass(2)
			equal(t, "hurt by a fall through "+x.block, m.Health < 20, x.hurt)
		}
	})
}

// Measured with husks on the official servers and on Paper, which goes its own way in 26.4.1: blocks in the tag also end slow falls there.
// Some fall so fast that no tick ends inside of the block.
func TestWhatEndsDeepFalls(t *testing.T) {
	for _, pack := range []map[string]string{nil, {"block/fall_damage_resetting": "short_grass"}} {
		eachPacked(t, pack, func(t *testing.T, b *lab) {
			for i, x := range []struct {
				block        string
				high         float64
				lost, packed float32
			}{
				{"ladder", 1, 4, 4}, {"ladder", 25, 4, 4}, {"ladder", 40, 5, 45}, {"vine", 40, 5, 45},
				{"short_grass", 1, 6, 6}, {"short_grass", 6, 11, 11}, {"short_grass", 7, 12, 4}, {"short_grass", 40, 45, 5},
			} {
				at := int32(2*i - 8)
				b.place(at, 71, 0, at, 71, 0, x.block)
				e, m := b.put("husk", float64(at)+0.5, 72+x.high, 0.5)
				m.SetBase(b.known.maxHealth, 500)
				m.Health = 500
				b.until("it lands", 400, func() bool { return e.Body.OnGround })
				b.pass(2)
				if pack != nil {
					x.lost = x.packed
				}
				if pack != nil && x.block == "short_grass" && x.high < 7 && b.has("minecraft:frostbite") {
					x.lost = 4
				}
				equal(t, fmt.Sprintf("lost by a fall from %v above %s", x.high, x.block), 500-m.Health, x.lost)
				b.exit(e, entity.Discarded)
			}
		})
	}
}

// Measured: a trapdoor that ends falls by itself still belongs to the ladder below it.
func TestPacksLeaveTrapdoorsToLadders(t *testing.T) {
	eachPacked(t, map[string]string{"block/fall_damage_resetting": "oak_trapdoor"}, func(t *testing.T, b *lab) {
		b.blocks.Put(0, 80, 0, "oak_trapdoor[open=true,facing=north]")
		b.blocks.Put(0, 79, 0, "ladder[facing=north]")
		p, _ := b.join("Anna", 0.5, 81, 0.5)
		b.Walk(p, geom.Vec3{X: 0.5, Y: 80.5, Z: 0.5}, false)
		equal(t, "it falls from", b.fallsFrom(p.Entity, &p.Living), "ladder")
	})
}

// Measured with cushions whose whole height is inside of blocks.
func TestPacksChooseWhereCushionsLie(t *testing.T) {
	eachPacked(t, map[string]string{"block/causes_suffocation": "gold_block"}, func(t *testing.T, b *lab) {
		if b.data.ID(entityTypes, "minecraft:cushion") == registry.None {
			t.Skip("no cushions")
		}
		for block, lies := range map[string]bool{"stone": true, "gold_block": false} {
			b.place(0, 64, 0, 0, 65, 0, block)
			e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:cushion").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5})))
			if err == nil {
				err = b.Enter(e, b.level)
			}
			if err != nil {
				t.Fatal(err)
			}
			b.pass(230)
			if equal(t, "one in "+block+" stays", alive(e), lies); alive(e) {
				b.Vanish(e)
			}
		}
	})
}

// Measured: what the tag names suffocates only when it does so by itself, too.
func TestPacksChooseWhatSuffocates(t *testing.T) {
	eachPacked(t, map[string]string{"block/causes_suffocation": "gold_block glass"}, func(t *testing.T, b *lab) {
		for i, x := range []struct {
			block string
			hurt  bool
		}{{"stone", b.data.Version.Data < version263}, {"gold_block", true}, {"glass", false}} {
			at := int32(4*i - 8)
			b.place(at, 64, 0, at, 66, 0, x.block)
			_, m := b.put("husk", float64(at)+0.5, 64.1, 0.5)
			m.Still = true
			b.pass(20)
			equal(t, "hurt inside of "+x.block, m.Health < 20, x.hurt)
		}
	})
}

func TestPacksChooseWhoWalksOnSnow(t *testing.T) {
	eachPacked(t, map[string]string{"entity_type/powder_snow_walkable_mobs": "pig armor_stand"}, func(t *testing.T, b *lab) {
		b.place(-3, 64, -3, 3, 65, 3, "powder_snow")
		for kind, treads := range map[string]bool{"pig": true, "rabbit": false, "fox": false, "silverfish": false, "endermite": false} {
			e, _ := b.put(kind, 0.5, 67, 0.5)
			b.pass(25)
			equal(t, kind+" stays on top", e.Body.Pos.Y > 65.9, treads)
			b.exit(e, entity.Discarded)
		}
		e, _ := b.stand(t, geom.Vec3{X: 0.5, Y: 67, Z: 0.5})
		b.pass(25)
		equal(t, "a stand stays on top", e.Body.Pos.Y > 65.9, true)
	})
}

func TestPacksChooseWhatAllaysHear(t *testing.T) {
	for _, pack := range []map[string]string{nil, {"game_event/allay_can_listen": "lightning_strike"}} {
		eachPacked(t, pack, func(t *testing.T, b *lab) {
			_, m := b.put("allay", 0.5, 64, 0.5)
			b.place(3, 64, 0, 3, 64, 0, "note_block")
			b.HearNote(b.level, geom.BlockPos{X: 3, Y: 64})
			b.pass(10)
			equal(t, "it heeds a note block", m.Nature.(*Allay).Heeds > 0, pack == nil)
		})
	}
}

// Measured: a dye that is not in the tag does nothing, and what is no dye stays one in it.
func TestPacksChooseWhatColoursSheep(t *testing.T) {
	eachPacked(t, map[string]string{"item/sheep_wool_dyes": "blue_dye stick"}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		e, _ := b.put("sheep", 0.5, 64, 0.5)
		for _, x := range []struct {
			item  string
			taken bool
		}{{"stick", false}, {"blue_dye", true}, {"red_dye", !b.has("minecraft:frostbite")}} {
			b.hold(p, x.item, 5)
			b.Interact(p, e, Touch{})
			equal(t, x.item+" is taken", p.Inventory.Get(p.Held).Count == 4, x.taken)
		}
	})
}

// Measured with tame nautiluses and wild ones, and with pufferfish and bread.
func TestPacksChooseWhatTamesNautiluses(t *testing.T) {
	for _, pack := range []map[string]string{nil, {"item/nautilus_taming_items": "bread cod_bucket"}} {
		eachPacked(t, pack, func(t *testing.T, b *lab) {
			p, _ := b.join("Anna", 0.5, 64, 2.5)
			for item, taken := range map[string]bool{"bread": pack != nil, "pufferfish": pack == nil, "cod": false} {
				e, m := b.put("nautilus", 0.5, 64, 0.5)
				m.Still = true
				b.hold(p, item, 5)
				b.Interact(p, e, Touch{})
				equal(t, item+" is taken", p.Inventory.Get(p.Held).Count == 4, taken)
				b.exit(e, entity.Discarded)
			}
			e, _ := b.put("nautilus", 0.5, 64, 0.5)
			b.hold(p, "cod_bucket", 1)
			b.Interact(p, e, Touch{})
			left := map[bool]key.Key{true: "minecraft:water_bucket", false: "minecraft:cod_bucket"}[pack != nil]
			equal(t, "what is left of a bucket", p.Inventory.Get(p.Held).Item, b.data.ID(itemTypes, left))
		})
	}
}

// Measured: spears throw everybody off who is not in the tag, and before 26.3 also interactions, but only those that respond.
func TestPacksChooseWhoStaysOnItsMount(t *testing.T) {
	for _, pack := range []map[string]string{nil, {"entity_type/cannot_be_dismounted_by_item_usage": "husk"}} {
		eachPacked(t, pack, func(t *testing.T, b *lab) {
			p, _ := b.join("Anna", 0.5, 64, 3.5)
			b.Look(p.Entity, geom.Rot{Yaw: 180})
			spear := b.with(b.stack("stick", 1), "minecraft:piercing_weapon", nbt.NewCompound().Put("deals_knockback", int8(0)).Put("dismounts", int8(1)))
			for _, kind := range []string{"husk", "zombie", "interaction", "silent interaction"} {
				pig, _ := b.put("pig", 0.5, 64, 0.5)
				name, silent := strings.CutPrefix(kind, "silent ")
				e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:"+name).Put("Pos", doubles(pig.Body.Pos)).PutBool("response", !silent))
				if err == nil {
					err = b.Enter(e, b.level)
				}
				if err != nil {
					t.Fatal(err)
				}
				equal(t, kind+" gets on", b.Mount(e, pig), true)
				stays := silent || b.data.Version.Data >= version263 && kind == map[bool]string{true: "interaction", false: "husk"}[pack == nil]
				p.Inventory.Set(p.Held, spear)
				p.swung = 100
				equal(t, "stabs", b.Stab(p), true)
				equal(t, kind+" stays", e.Vehicle == pig.ID, stays)
				_, noted := e.Extra.Compound("attack")
				equal(t, kind+" notes the blow", noted, name == "interaction")
				b.exit(e, entity.Discarded)
				b.exit(pig, entity.Discarded)
			}
		})
	}
}

// Measured with zombies that charge at somebody who sits beside an interaction.
func TestPacksChooseWhomMobsThrowOff(t *testing.T) {
	for _, pack := range []map[string]string{nil, {"entity_type/cannot_be_dismounted_by_item_usage": "villager"}} {
		eachPacked(t, pack, func(t *testing.T, b *lab) {
			free := nbt.NewCompound().Put("max_duration_ticks", int32(2000))
			spear := b.with(b.stack("iron_spear", 1), "minecraft:kinetic_weapon", nbt.NewCompound().Put("damage_conditions", free).Put("dismount_conditions", free))
			for _, kind := range []string{"villager", "interaction"} {
				pig, _ := b.put("pig", 0.5, 64, 2.2)
				o, err := b.Load(nbt.NewCompound().Put("id", "minecraft:"+kind).Put("Pos", doubles(pig.Body.Pos)))
				if err == nil {
					err = b.Enter(o, b.level)
				}
				if err != nil {
					t.Fatal(err)
				}
				equal(t, kind+" gets on", b.Mount(o, pig), true)
				e, m := b.put("zombie", 0.5, 64, 0.5)
				m.Gear[MainHand] = spear
				lanceHits(b.Entities, e, m, &deed{n: 5})
				stays := b.data.Version.Data >= version263 && kind == map[bool]string{true: "interaction", false: "villager"}[pack == nil]
				equal(t, kind+" stays", o.Vehicle == pig.ID, stays)
				for _, x := range []*entity.Entity{o, pig, e} {
					b.exit(x, entity.Discarded)
				}
			}
		})
	}
}

func TestPacksChooseWhatHurtsInSilence(t *testing.T) {
	eachPacked(t, map[string]string{"damage_type/no_hurt_sound": "cactus"}, func(t *testing.T, b *lab) {
		e, m := b.put("husk", 0.5, 64, 0.5)
		b.join("Anna", 0.5, 64, 3.5)
		for _, kind := range []key.Key{"minecraft:cactus", "minecraft:generic"} {
			m.pause = 0
			before := b.heard("minecraft:entity.husk.hurt")
			b.Hurt(e, b.Damage(kind), 1)
			equal(t, string(kind)+" is heard", b.heard("minecraft:entity.husk.hurt") > before, kind != "minecraft:cactus" || !b.has("minecraft:frostbite"))
		}
	})
}

// Measured in a field of torches with one free place beside the bed.
func TestPacksChooseWhereNobodyGetsUp(t *testing.T) {
	for _, pack := range []map[string]string{nil, {"block/invalid_spawn_inside": "torch"}} {
		eachPacked(t, pack, func(t *testing.T, b *lab) {
			b.place(-4, 64, -4, 5, 64, 4, "torch")
			b.place(-1, 64, 1, -1, 64, 1, "air")
			b.place(0, 64, 0, 1, 64, 0, "red_bed")
			at, _, ok := b.BesideBed(b.level.Index, Bed{Head: geom.BlockPos{X: 1, Y: 64}, Foot: geom.BlockPos{Y: 64}}, 0)
			equal(t, "there is a place", ok, true)
			equal(t, "it is the free one", blockAt(at) == geom.BlockPos{X: -1, Y: 64, Z: 1}, pack != nil)
		})
	}
}

// Measured with tame llamas: food keeps a player on the ground, also when it does nothing. What is no food is like a stick.
func TestPacksChooseWhoGetsOnALlama(t *testing.T) {
	eachPacked(t, map[string]string{"item/llama_food": "bread hay_block"}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		for item, rides := range map[string]bool{"wheat": true, "stick": true, "bread": false, "hay_block": false} {
			e, _ := b.tamely("llama", 0.5, 0.5)
			b.hold(p, item, 5)
			b.Interact(p, e, Touch{})
			equal(t, "a player with "+item+" gets on", p.Vehicle == e.ID, rides)
			b.Dismount(p.Entity)
			b.exit(e, entity.Discarded)
		}
	})
}

// Measured: what is no meal by itself does nothing in the tag either.
func TestPacksChooseWhatLlamasEat(t *testing.T) {
	for _, pack := range []map[string]string{nil, {"item/llama_food": "bread hay_block"}} {
		eachPacked(t, pack, func(t *testing.T, b *lab) {
			p, _ := b.join("Anna", 0.5, 64, 2.5)
			for item, taken := range map[string]bool{"bread": false, "wheat": pack == nil, "hay_block": true} {
				e, m := b.put("llama", 0.5, 64, 0.5)
				m.Health = 3
				b.hold(p, item, 5)
				b.Interact(p, e, Touch{})
				equal(t, item+" is taken", p.Inventory.Get(p.Held).Count == 4, taken)
				b.exit(e, entity.Discarded)
			}
		})
	}
}

// Measured with a wolf that dies by /damage fall: what is in the tag tells more of a fall than any other hit.
func TestPacksChooseWhatTellsOfFalls(t *testing.T) {
	for _, pack := range []map[string]string{nil, {"damage_type/always_most_significant_fall": "cactus"}} {
		eachPacked(t, pack, func(t *testing.T, b *lab) {
			tells := map[bool]key.Key{true: belowWorld, false: cactus}[pack == nil]
			for _, kind := range []key.Key{belowWorld, cactus, "minecraft:generic"} {
				for _, before := range []bool{false, true} {
					e, m := b.put("wolf", 0.5, 64, 0.5)
					if before {
						b.Hurt(e, b.Damage("minecraft:sting"), 1)
						m.pause = 0
					}
					b.Hurt(e, b.Damage(kind), 1)
					m.pause = 0
					b.Hurt(e, b.Damage(Fall), 100)
					want := "death.attack.fall"
					if kind == tells {
						want = map[bool]string{false: "death.fell.accident.generic", true: "death.fell.killer"}[before]
					}
					got, _ := b.deathMessage(e, &m.Living, b.Damage(Fall)).Value.(*nbt.Compound).String("translate")
					equal(t, fmt.Sprintf("%s, after another hit: %v", kind, before), got, want)
					b.exit(e, entity.Discarded)
				}
			}
		})
	}
}
