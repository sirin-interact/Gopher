package bind

import (
	"maps"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// has reports whether the version knows a block.
func (s *shop) has(name string) bool { return s.d.ID("minecraft:block", key.MC(name)) >= 0 }

// within counts an item in a stack, also inside of a box.
func (s *shop) within(x item.Stack, name string) (n int32) {
	if x.Empty() {
		return 0
	}
	if x.Item == s.d.ID("minecraft:item", key.MC(name)) {
		n = x.Count
	}
	parts, _ := s.goods.Items.Encode(x).Compound("components")
	list, _ := parts.List("minecraft:container")
	if list == nil {
		return n
	}
	for _, c := range list.Items {
		one, _ := c.(*nbt.Compound).Compound("item")
		id, _ := one.String("id")
		count, ok := one.Int32("count")
		if !ok {
			count = 1
		}
		if id == "minecraft:"+name {
			n += count * x.Count
		}
	}
	return n
}

// about counts an item on the ground, in the pockets of the player and in the blocks at some places.
func (s *shop) about(name string, places ...geom.BlockPos) (ground, all int32) {
	for e := range s.items() {
		ground += s.within(s.hands.Beings.Stack(e), name)
	}
	all = ground
	for _, x := range s.own.All() {
		all += s.within(x, name)
	}
	for _, p := range places {
		e := s.entity(p)
		if e == nil {
			continue
		}
		if d, ok := e.Data.(*blocks.Storage); ok {
			for i := range d.Inventory.Len() {
				all += s.within(d.Inventory.Get(i), name)
			}
			continue
		}
		list, _ := s.blocks.EntityData(s.level, p).List("Items")
		if list == nil {
			continue
		}
		for _, x := range list.Items {
			if id, _ := x.(*nbt.Compound).String("id"); id == "minecraft:"+name {
				all++
			}
		}
	}
	return ground, all
}

// forbids lets a plugin say that nothing falls out of the block at a place.
func (s *shop) forbids(p geom.BlockPos) {
	s.bus.On(event.KindBlockBreak, func(e event.Event) {
		if x := e.(*event.BlockBreak); x.Block == p {
			x.Drops = false
		}
	})
}

// A plugin that lets nothing fall out of one block may break others meanwhile, which drop what they drop.
func TestOnlyTheForbiddenBlockIsBarren(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		east, other := block.Next(at, geom.East), geom.BlockPos{X: 1, Y: 1, Z: 5}
		nether, below := s.raise("minecraft:the_nether", 1)
		var act func()
		s.forbids(at)
		s.bus.On(event.KindBlockPhysics, func(event.Event) {
			if do := act; do != nil && s.name(at) == "minecraft:air" {
				act = nil
				do()
			}
		})
		s.tick()
		for what, do := range map[string]func(){
			"a plugin breaks":        func() { s.blocks.BreakAt(s.level, other, false, nil) },
			"a command breaks":       func() { s.blocks.Break(s.level, other) },
			"a player breaks":        func() { s.blocks.Mine(s.me, other) },
			"an explosion breaks":    func() { s.blocks.Explode(s.level, blocks.Explosion{At: block.Middle(other), Power: 1}) },
			"a plugin takes support": func() { s.blocks.Set(s.level, geom.BlockPos{X: 1, Y: 0, Z: 7}, block.Air, true) },
			"another world": func() {
				s.blocks.Place(nether, other, command.Block{State: s.state("chest")}, false)
				e := below.Column(other.Chunk()).Entity(other)
				if e == nil {
					t.Fatal("no chest in the other world")
				}
				e.Data.(*blocks.Storage).Inventory.Set(0, item.Stack{Item: s.d.ID("minecraft:item", "minecraft:emerald"), Count: 5})
				s.blocks.BreakAt(nether, other, false, nil)
			},
		} {
			s.put(east, "comparator[facing=west]")
			s.put(at, "chest")
			s.fill(at, 0, "stone", 7)
			s.put(other, "chest")
			s.fill(other, 0, "emerald", 5)
			s.put(geom.BlockPos{X: 1, Y: 0, Z: 7}, "stone")
			s.put(geom.BlockPos{X: 1, Y: 1, Z: 7}, "rail")
			act = do
			if !s.blocks.Mine(s.me, at) || act != nil {
				t.Fatalf("%s: the plugin did not act", what)
			}
			got := s.lying()
			if what == "another world" {
				got = map[string]int32{}
				for e := range nether.Ents.(*entity.Index).All() {
					if x := s.hands.Beings.Stack(e); !x.Empty() {
						got[strings.TrimPrefix(string(s.d.Items[x.Item].Key), "minecraft:")] += x.Count
					}
				}
			}
			if what == "a plugin takes support" {
				if got["rail"] != 1 && s.d.Version.Name != "test" {
					t.Errorf("%s: %v lies there", what, got)
				}
			} else if got["emerald"] != 5 {
				t.Errorf("%s: %v lies there", what, got)
			}
			if got["stone"] != 0 {
				t.Errorf("%s: %v lies there although a plugin has forbidden it", what, got)
			}
			s.clean()
			s.put(other, "air")
		}
	})
}

// A plugin breaks a block while another one is at work: what hangs on it still drops nothing, and everything drops something again afterwards.
func TestBarrenBreaksInsideOfChains(t *testing.T) {
	floor, wire, other := block.Next(at, geom.Down), geom.BlockPos{X: 1, Y: 1, Z: 6}, geom.BlockPos{X: 5, Y: 1, Z: 5}
	eachShop(t, func(t *testing.T, s *shop) {
		for n := 0; ; n++ {
			s = newShop(t, s.goods)
			s.forbids(floor)
			s.put(at, "rail")
			s.put(wire, "redstone_wire")
			s.put(other, "diamond_block")
			left := n
			s.bus.On(event.KindBlockPhysics, func(event.Event) {
				if left--; left == -1 {
					s.blocks.Mine(s.me, floor)
				}
			})
			s.tick()
			s.put(block.Next(wire, geom.East), "stone")
			if left >= 0 {
				if n < 5 {
					t.Errorf("only %d updates", n)
				}
				return
			}
			if got := s.lying(); s.name(at) != "minecraft:air" || len(got) != 0 {
				t.Errorf("after %d updates %v lies there and the rail is %s", n, got, s.name(at))
			}
			if s.blocks.Break(s.level, other); s.lying()["diamond_block"] != 1 {
				t.Errorf("after %d updates blocks drop nothing any more", n)
			}
		}
	})
}

// The items of a broken block are shown to plugins together. What breaks in another world meanwhile stays there.
func TestDropsStayInTheirWorld(t *testing.T) {
	east, other := block.Next(at, geom.East), geom.BlockPos{X: 1, Y: 1, Z: 5}
	eachShop(t, func(t *testing.T, s *shop) {
		nether, below := s.raise("minecraft:the_nether", 1)
		s.bus.On(event.KindBlockDrops, func(event.Event) {})
		acted := true
		s.bus.On(event.KindBlockPhysics, func(event.Event) {
			if !acted && s.name(at) == "minecraft:air" {
				acted = true
				below.Set(other, s.state("diamond_block"))
				s.blocks.BreakAt(nether, other, true, nil)
			}
		})
		s.tick()
		s.put(east, "comparator[facing=west]")
		s.put(at, "dirt")
		acted = false
		s.blocks.Mine(s.me, at)
		there := 0
		for e := range nether.Ents.(*entity.Index).All() {
			if !s.hands.Beings.Stack(e).Empty() {
				there++
			}
		}
		if got := s.lying(); !acted || got["dirt"] != 1 || len(got) != 1 || there != 1 {
			t.Errorf("%v lies in one world, %d items in the other", got, there)
		}
	}, func(e *blocks.Env) {
		x := e.Listener.(Events)
		x.Yields = func(_ *entity.Entity, _ blocks.Place, items []*entity.Entity) []*entity.Entity { return items }
		e.Listener = x
	})
}

// A plugin that hears of an item finds the block that gave it away gone or changed already. Otherwise it could have it twice.
func TestDropsComeLast(t *testing.T) {
	up, down, east, west := block.Next(at, geom.Up), block.Next(at, geom.Down), block.Next(at, geom.East), block.Next(at, geom.West)
	eachShop(t, func(t *testing.T, s *shop) {
		click := func(tool string) func() { return func() { s.hold(tool); s.clickSide(at, geom.North) } }
		full := func(tool string) func() {
			return func() {
				for i := range 36 {
					s.own.Set(i, item.Stack{Item: s.d.ID("minecraft:item", "minecraft:stone"), Count: 64})
				}
				s.me.SetHeld(false, item.Stack{Item: s.d.ID("minecraft:item", key.MC(tool)), Count: 2})
				s.clickSide(at, geom.North)
			}
		}
		push := func() {
			s.put(west, "piston[facing=east]")
			s.put(block.Next(west, geom.West), "redstone_block")
			s.ticks(4)
		}
		for what, c := range map[string]struct {
			kind string
			do   func()
			stay bool // the block stays, so the plugin breaks it
		}{
			"a piston and a box":          {"shulker_box", push, false},
			"a piston and a pot":          {"decorated_pot", push, false},
			"a piston and a pumpkin":      {"pumpkin", push, false},
			"a rail without support":      {"rail", func() { s.put(down, "air") }, false},
			"water and a torch":           {"torch", func() { s.put(east, "water"); s.ticks(10) }, false},
			"a sponge and kelp":           {"kelp", func() { s.put(east, "sponge") }, false},
			"a bush":                      {"sweet_berry_bush[age=3]", click(""), true},
			"a vine":                      {"cave_vines[berries=true]", click(""), true},
			"a composter":                 {"composter[level=8]", click(""), true},
			"a hive and shears":           {"beehive[honey_level=5]", click("shears"), true},
			"a hive and full pockets":     {"beehive[honey_level=5]", full("glass_bottle"), true},
			"a cake with a candle":        {"candle_cake", func() { s.ents.Players()[0].Food.Level = 5; click("")() }, true},
			"a dispenser beside a hive":   {"beehive[honey_level=5]", func() { s.dispense(west, "shears", 1) }, true},
			"a brush and sand":            {"suspicious_sand", func() { s.brush() }, true},
			"a cauldron and full pockets": {"water_cauldron[level=3]", full("glass_bottle"), true},
		} {
			var counts [2]map[string]int32
			for i, meddles := range []bool{false, true} {
				s = newShop(t, s.goods)
				switch c.kind {
				case "sweet_berry_bush[age=3]":
					s.put(down, "grass_block")
				case "cave_vines[berries=true]":
					s.put(up, "stone")
				}
				s.put(at, c.kind)
				if c.kind == "shulker_box" {
					s.fill(at, 0, "emerald", 3)
				}
				kind, acted := s.name(at), false
				s.born = func(item.Stack) {
					if acted || !meddles {
						return
					}
					acted = true
					if c.stay || s.name(at) == kind {
						s.blocks.BreakAt(s.level, at, !c.stay, nil)
					}
				}
				c.do()
				if meddles && !acted {
					t.Errorf("%s: nothing falls down", what)
				}
				if counts[i] = s.lying(); c.kind == "shulker_box" {
					counts[i]["emerald"], _ = s.about("emerald")
				}
				if meddles && c.stay && s.name(at) != "minecraft:air" {
					t.Errorf("%s: %s is back after it was broken", what, s.name(at))
				}
			}
			if !c.stay && !maps.Equal(counts[0], counts[1]) {
				t.Errorf("%s: a plugin makes %v of %v", what, counts[1], counts[0])
			}
		}
	})
}

func (s *shop) dataOf(p geom.BlockPos) (*blocks.Storage, bool) {
	if e := s.entity(p); e != nil {
		d, ok := e.Data.(*blocks.Storage)
		return d, ok
	}
	return nil, false
}

// dispense lets a dispenser at p that looks to the east use an item.
func (s *shop) dispense(p geom.BlockPos, name string, n int32) {
	s.put(p, "dispenser[facing=east]")
	s.fill(p, 0, name, n)
	s.put(block.Next(p, geom.Up), "redstone_block")
	s.put(block.Next(p, geom.North), "stone")
	s.ticks(6)
}

func (s *shop) brush() {
	s.entity(at).Extra = nbt.NewCompound().Put("LootTable", "minecraft:chests/igloo_chest")
	for range 200 {
		if s.blocks.Brush(s.level, at, geom.North, s.me.Body(), item.Stack{}) {
			return
		}
		s.world.Time++
	}
	s.t.Error("the sand keeps what is inside")
}

// A plugin that hears of what falls out of a broken block puts the same block there again, with something in it.
func TestReplacedWhileItsContentFalls(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		for _, kind := range fullKinds {
			if !s.has(kind.block) {
				continue
			}
			for how, breaks := range s.breakers() {
				if strings.HasSuffix(kind.block, "shulker_box") && how == "without loot" { // it takes along what it holds
					continue
				}
				s.put(at, "air")
				s.put(block.Next(at, geom.Down), "bedrock")
				s.clean()
				s.own.Clear()
				s.put(at, kind.block)
				s.stuff(kind)
				put := false
				s.born = func(x item.Stack) {
					if !put && s.name(at) == "minecraft:air" {
						put = true
						s.put(at, kind.block)
						s.stuff(kind)
					}
				}
				breaks()
				s.born = nil
				if !put {
					t.Errorf("%s: %s leaves nothing", how, kind.block)
					continue
				}
				if e := s.entity(at); e == nil || s.name(at) != "minecraft:"+kind.block {
					t.Errorf("%s: %s is there without its data", how, s.name(at))
				}
				if ground, all := s.about(kind.item, at); ground != 1 || all != 2 {
					t.Errorf("%s: of 2 %s of a %s are %d left, %d on the ground", how, kind.item, kind.block, all, ground)
				}
			}
		}
	})
}

type fullKind struct {
	block, item string
	slot        int
}

var fullKinds = []fullKind{
	{"chest", "emerald", 3}, {"trapped_chest", "emerald", 3}, {"barrel", "emerald", 26}, {"shulker_box", "emerald", 5}, {"red_shulker_box", "emerald", 5}, {"furnace", "emerald", 0},
	{"blast_furnace", "emerald", 2}, {"smoker", "emerald", 1}, {"hopper", "emerald", 4}, {"dispenser", "emerald", 8}, {"dropper", "emerald", 0}, {"brewing_stand", "emerald", 3},
	{"crafter", "emerald", 7}, {"jukebox", "music_disc_13", 0}, {"lectern", "written_book", 0}, {"decorated_pot", "emerald", 0}, {"chiseled_bookshelf", "book", 2}, {"oak_shelf", "emerald", 1},
	{"campfire", "emerald", 2}, {"copper_chest", "emerald", 1},
}

// stuff puts one item into the block at at.
func (s *shop) stuff(k fullKind) {
	if _, ok := s.dataOf(at); ok {
		s.fill(at, k.slot, k.item, 1)
		return
	}
	one := nbt.NewCompound().Put("Slot", int8(k.slot)).Put("id", "minecraft:"+k.item).Put("count", int32(1))
	raw := []int32{1000, 1000, 1000, 1000} // for the whole test
	s.blocks.SetEntityData(s.level, at, nbt.NewCompound().Put("Items", nbt.NewList(nbt.CompoundKind, one)).Put("CookingTotalTimes", raw))
}

// breakers are the ways in which the block at at breaks.
func (s *shop) breakers() map[string]func() {
	return map[string]func(){
		"a player":     func() { s.blocks.Mine(s.me, at) },
		"a plugin":     func() { s.blocks.BreakAt(s.level, at, true, nil) },
		"without loot": func() { s.blocks.BreakAt(s.level, at, false, nil) },
		"a command":    func() { s.blocks.Break(s.level, at) },
		"an explosion": func() {
			s.blocks.Explode(s.level, blocks.Explosion{At: block.Middle(at), Power: 5})
		},
	}
}

// spills reports whether a block drops what it holds when a plugin puts another one in its place.
func (s *shop) spills(name string) bool {
	return s.d.Version.Protocol >= 776 && !strings.HasSuffix(name, "shulker_box")
}

// Whatever plugins do while a full block breaks, nothing is there twice, and nothing is lost but what a plugin has forbidden.
func TestPluginsMeddleWithFullBlocks(t *testing.T) {
	const own = 10
	eachShop(t, func(t *testing.T, s *shop) {
		east := block.Next(at, geom.East)
		barren, quiet := false, true
		s.bus.On(event.KindBlockBreak, func(e event.Event) { e.(*event.BlockBreak).Drops = !barren })
		var act func()
		hear := func() {
			if act == nil || quiet {
				return
			}
			quiet = true
			act()
			quiet = false
		}
		for _, kind := range []event.Kind{event.KindBlockPhysics, event.KindGameNoise} {
			s.bus.On(kind, func(event.Event) { hear() })
		}
		s.born = func(item.Stack) { hear() }
		s.tick()
		for _, kind := range fullKinds {
			if !s.has(kind.block) {
				continue
			}
			ways := s.breakers()
			ways["a player who gets nothing"] = ways["a player"]
			if s.spills(kind.block) {
				ways["air of a plugin"] = func() { s.blocks.SetByPlugin(s.level, at, s.state("air"), true) }
				ways["quiet air of a plugin"] = func() { s.blocks.SetByPlugin(s.level, at, s.state("air"), false) }
			}
			if strings.Contains(kind.block, "shulker") || kind.block == "decorated_pot" {
				ways["a piston"] = func() {
					s.put(block.Next(at, geom.West), "piston[facing=east]")
					s.put(block.Next(at, geom.North), "stone")
					s.put(block.Far(at, geom.West, 2), "redstone_block")
					s.ticks(3)
				}
			}
			for how, breaks := range ways {
				if strings.HasSuffix(kind.block, "shulker_box") && how == "without loot" { // it takes along what it holds
					continue
				}
				for what, meddle := range map[string]func(held blocks.Inventory){
					"nobody": func(blocks.Inventory) {},
					"empties": func(held blocks.Inventory) {
						for i := range held.Len() {
							s.own.Add(held.Take(i, 64), 9, 36)
						}
						if d, ok := s.dataOf(at); ok {
							for i := range d.Inventory.Len() {
								s.own.Add(d.Inventory.Take(i, 64), 9, 36)
							}
						}
					},
					"fills": func(held blocks.Inventory) {
						if kind.block == "campfire" { // which nobody can put something into from outside
							return
						}
						s.own.Add(held.Put(kind.slot, s.own.Take(9, 1)), 9, 36)
						if d, ok := s.dataOf(at); ok {
							s.own.Add(d.Inventory.Put(kind.slot, s.own.Take(9, 1)), 9, 36)
						}
					},
					"breaks": func(blocks.Inventory) { s.blocks.BreakAt(s.level, at, true, nil) },
					"replaces": func(blocks.Inventory) {
						if s.name(at) == "minecraft:air" && kind.block != "campfire" {
							s.put(at, kind.block)
							if d, ok := s.dataOf(at); ok {
								s.own.Add(d.Inventory.Put(kind.slot, s.own.Take(9, 1)), 9, 36)
							}
						}
					},
				} {
					act, quiet = nil, true
					for _, side := range []geom.Face{geom.North, geom.West, geom.East} {
						s.put(block.Next(at, side), "air")
					}
					s.put(block.Far(at, geom.West, 2), "air")
					s.put(at, "air")
					s.put(block.Next(at, geom.Down), "bedrock")
					s.clean()
					s.own.Clear()
					s.own.Set(9, item.Stack{Item: s.d.ID("minecraft:item", key.MC(kind.item)), Count: own})
					s.put(block.Next(east, geom.Down), "bedrock")
					s.put(east, "comparator[facing=west]")
					s.put(at, kind.block)
					s.stuff(kind)
					s.ticks(4)
					var held blocks.Inventory = s.goods.Inventory(9)
					if d, ok := s.dataOf(at); ok {
						held = d.Inventory
					}
					act, quiet, barren = func() { meddle(held) }, false, how == "a player who gets nothing"
					breaks()
					act = nil
					ground, all := s.about(kind.item, at)
					least := int32(own + 1)
					if barren {
						least = own
					}
					if all < least || all > own+1 || what == "nobody" && (all != least || barren && ground != 0) {
						t.Errorf("%s breaks a %s, %s: of %d %s there are %d, %d on the ground", how, kind.block, what, own+1, kind.item, all, ground)
					}
				}
			}
		}
	})
}

// The loot of a chest is made when it breaks. A plugin that hears of it puts another chest there.
func TestReplacedWhileItsLootIsMade(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		s.put(at, "chest")
		s.blocks.SetEntityData(s.level, at, nbt.NewCompound().Put("LootTable", "minecraft:chests/igloo_chest").Put("LootTableSeed", int64(5)))
		s.goods.Found = func(_ blocks.Place, _ *entity.Entity, _ key.Key, _ float32, list []item.Stack) []item.Stack {
			if s.name(at) == "minecraft:air" {
				s.put(at, "chest")
				s.fill(at, 0, "emerald", 40)
			}
			return []item.Stack{{Item: s.d.ID("minecraft:item", "minecraft:music_disc_13"), Count: 1}}
		}
		s.blocks.BreakAt(s.level, at, false, nil)
		if got := s.lying(); got["music_disc_13"] != 1 || got["emerald"]+s.held(at, 0) != 40 {
			t.Errorf("%v lies there, the new chest holds %d of 40", got, s.held(at, 0))
		}
	})
}

// A box that is broken as soon as it stands there has its content already.
func TestPlacedBoxesAreFullAtOnce(t *testing.T) {
	down, east, west := block.Next(at, geom.Down), block.Next(at, geom.East), block.Next(at, geom.West)
	eachShop(t, func(t *testing.T, s *shop) {
		full := s.made("red_shulker_box", `"minecraft:container":[{slot:0,item:{id:"minecraft:emerald",count:5}}]`, 1)
		broken := false
		breaks := func(event.Event) {
			if !broken && s.name(at) == "minecraft:red_shulker_box" {
				broken = s.blocks.BreakAt(s.level, at, true, nil)
			}
		}
		for who, place := range map[string]func(){
			"a player": func() { s.me.SetHeld(false, full); s.click(down) },
			"a dispenser": func() {
				s.put(west, "dispenser[facing=east]")
				d, _ := s.dataOf(west)
				d.Inventory.Set(0, full)
				s.put(block.Next(west, geom.Up), "redstone_block")
				s.put(block.Next(west, geom.North), "stone")
				s.ticks(6)
			},
			"a falling box": func() {
				in := nbt.NewCompound().Put("Slot", int8(0)).Put("id", "minecraft:emerald").Put("count", int32(5))
				s.load(nbt.NewCompound().Put("id", "minecraft:falling_block").Put("Pos", nbt.NewList(nbt.Double, 1.5, 3.0, 2.5)).Put("Time", int32(1)).
					Put("BlockState", nbt.NewCompound().Put("Name", "minecraft:red_shulker_box")).
					Put("TileEntityData", nbt.NewCompound().Put("Items", nbt.NewList(nbt.CompoundKind, in))))
				s.ticks(20)
			},
		} {
			s = newShop(t, s.goods)
			s.bus.On(event.KindBlockPhysics, breaks)
			s.tick()
			s.put(east, "redstone_wire")
			broken = false
			place()
			if n, _ := s.about("emerald"); !broken || n != 5 {
				t.Errorf("%s: %d of 5 emeralds are left, broken %t", who, n, broken)
			}
		}
	})
}

// A plugin that forbids a move has no say in what is thrown instead.
func TestForbiddenMovesThrowWhatWasMade(t *testing.T) {
	east, west := block.Next(at, geom.East), block.Next(at, geom.West)
	eachWorkshop(t, func(t *testing.T, s *shop) {
		s.bus.On(event.KindInventoryMoveItem, func(e event.Event) {
			x := e.(*event.InventoryMoveItem)
			x.It, x.Cancelled = item.Stack{}, true
		})
		s.tick()
		s.put(at, "crafter[orientation=east_up]")
		s.put(east, "chest")
		s.fill(at, 0, "oak_log", 1)
		s.put(west, "redstone_block")
		s.ticks(5)
		if got := s.lying(); got["oak_planks"] != 4 || len(s.stored(east)) != 0 || len(s.stored(at)) != 0 {
			t.Errorf("%v lies there, the chest holds %v", got, s.stored(east))
		}
	})
}

// Whoever takes the items for himself leaves the experience.
func TestExperienceIsNoItem(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		s.forbids(at)
		s.put(at, "coal_ore")
		s.bus.On(event.KindBlockBreak, func(e event.Event) { e.(*event.BlockBreak).XP = 3 })
		s.hold("diamond_pickaxe")
		s.blocks.Mine(s.me, at)
		orbs := 0
		for e := range s.level.Ents.(*entity.Index).All() {
			if s.d.Entities[e.Type].Key == "minecraft:experience_orb" {
				orbs++
			}
		}
		if got := s.lying(); len(got) != 0 || orbs == 0 {
			t.Errorf("%v lies there and %d orbs", got, orbs)
		}
	})
}

// A plugin takes the record out, or breaks the jukebox, as soon as it feels the change.
func TestSongsOfRecordsThatAreGone(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		for what, do := range map[string]func(){
			"taken":  func() { d, _ := s.dataOf(at); s.own.Add(d.Inventory.Take(0, 1), 9, 36) },
			"broken": func() { s.blocks.BreakAt(s.level, at, false, nil) },
		} {
			for heard, kind := range map[string]event.Kind{"noise": event.KindGameNoise, "physics": event.KindBlockPhysics} {
				s = newShop(t, s.goods)
				done := false
				s.bus.On(kind, func(event.Event) {
					if d, ok := s.dataOf(at); ok && !done && !d.Inventory.Get(0).Empty() {
						done = true
						do()
					}
				})
				s.tick()
				s.put(block.Next(at, geom.East), "comparator[facing=west]")
				s.put(at, "jukebox")
				s.hall.near = nil
				s.hold("music_disc_13")
				s.click(at)
				s.ticks(3)
				if !done && s.d.Version.Name != "test" {
					t.Errorf("%s at a %s: nothing was heard", what, heard)
				}
				if s.playsFor(at) != s.blocks.Plays(s.level, at) {
					t.Errorf("%s at a %s: clients hear a song: %t", what, heard, s.playsFor(at))
				}
				if _, n := s.about("music_disc_13", at); n != 1 {
					t.Errorf("%s at a %s: %d discs", what, heard, n)
				}
				if s.name(at) == "minecraft:jukebox" {
					s.shows(at, "has_record", strconv.FormatBool(!done))
				}
			}
		}
	})
}

// playsFor tells whether clients hear a song at a place.
func (s *shop) playsFor(p geom.BlockPos) (on bool) {
	for _, m := range s.hall.near {
		if m, ok := m.(out.WorldEvent); ok && m.Pos == p {
			switch m.Code {
			case s.d.LevelEvents["SOUND_PLAY_JUKEBOX_SONG"]:
				on = true
			case s.d.LevelEvents["SOUND_STOP_JUKEBOX_SONG"]:
				on = false
			}
		}
	}
	return on
}

// A plugin changes the slots of a crafter while it works.
func TestCrafterIsRearrangedWhileItCrafts(t *testing.T) {
	up, east, west := block.Next(at, geom.Up), block.Next(at, geom.East), block.Next(at, geom.West)
	eachWorkshop(t, func(t *testing.T, s *shop) {
		for what, act := range map[string]func(v blocks.Inventory){
			"takes": func(v blocks.Inventory) { s.own.Add(v.Take(1, 64), 9, 36) },
			"swaps": func(v blocks.Inventory) { a, b := v.Take(0, 64), v.Take(1, 64); v.Set(0, b); v.Set(1, a) },
			"adds":  func(v blocks.Inventory) { s.own.Add(v.Put(4, s.own.Take(9, 1)), 9, 36) },
			"moves": func(v blocks.Inventory) { x := v.Take(1, 64); s.own.Add(v.Put(8, x), 9, 36) },
			"data":  func(blocks.Inventory) { s.blocks.SetEntityData(s.level, at, s.blocks.EntityData(s.level, at)) },
		} {
			for _, kind := range []event.Kind{event.KindBlockPhysics, event.KindInventoryMoveItem, event.KindCrafterCraft} {
				s = newShop(t, s.goods)
				s.own.Clear()
				s.own.Set(9, item.Stack{Item: s.d.ID("minecraft:item", "minecraft:chest"), Count: 3})
				s.put(block.Next(up, geom.Down), "crafter[orientation=east_up]")
				s.put(east, "chest")
				s.put(up, "comparator[facing=south]")
				s.put(block.Next(at, geom.South), "comparator[facing=north]")
				s.fill(at, 0, "chest", 2)
				s.fill(at, 1, "tripwire_hook", 2)
				s.ticks(4)
				busy, times := false, 0
				s.bus.On(kind, func(event.Event) {
					if d, ok := s.dataOf(at); ok && !busy && times < 3 && (kind != event.KindBlockPhysics || d.Inventory.Get(0).Count != 2) {
						busy, times = true, times+1
						act(d.Inventory)
						busy = false
					}
				})
				s.tick()
				s.put(west, "redstone_block")
				s.ticks(8)
				var sum [3]int32
				for i, name := range []string{"chest", "tripwire_hook", "trapped_chest"} {
					_, sum[i] = s.about(name, at, east)
				}
				if sum[0]+sum[2] != 5 || sum[1]+sum[2] != 2 {
					t.Errorf("a plugin %s at event %d: %d chests, %d hooks and %d trapped chests", what, kind, sum[0], sum[1], sum[2])
				}
			}
		}
	})
}

// A plugin takes a bottle as soon as the first one is brewed.
func TestBottlesAreBrewedTogether(t *testing.T) {
	east := block.Next(at, geom.East)
	eachShop(t, func(t *testing.T, s *shop) {
		water := s.made("potion", `"minecraft:potion_contents":{potion:"minecraft:water"}`, 1)
		for what, act := range map[string]func(blocks.Inventory){
			"takes":  func(v blocks.Inventory) { s.own.Add(v.Take(1, 1), 9, 36); s.own.Add(v.Take(2, 1), 9, 36) },
			"breaks": func(blocks.Inventory) { s.blocks.BreakAt(s.level, at, false, nil) },
			"swaps": func(v blocks.Inventory) {
				s.own.Add(v.Take(2, 1), 9, 36)
				v.Put(2, item.Stack{Item: s.d.ID("minecraft:item", "minecraft:glass_bottle"), Count: 1})
			},
		} {
			s = newShop(t, s.goods)
			s.put(at, "brewing_stand")
			s.put(east, "comparator[facing=west]")
			d, _ := s.dataOf(at)
			for i := range 3 {
				d.Inventory.Set(i, water)
			}
			s.fill(at, 3, "nether_wart", 1)
			s.fill(at, 4, "blaze_powder", 1)
			s.ticks(395)
			acted := false
			s.bus.On(event.KindBlockPhysics, func(event.Event) {
				if d, ok := s.dataOf(at); ok && !acted && (!item.Equal(d.Inventory.Get(0), water) || d.Inventory.Get(3).Empty()) {
					acted = true
					act(d.Inventory)
				}
			})
			s.ticks(20)
			_, potions := s.about("potion", at)
			_, bottles := s.about("glass_bottle", at)
			want := int32(0)
			if what == "swaps" {
				want = 1
			}
			if !acted || potions != 3 || bottles != want {
				t.Errorf("a plugin %s: %d of 3 potions and %d of %d empty bottles are there, acted %t", what, potions, bottles, want, acted)
			}
		}
	})
}

// A plugin changes a campfire in the moment in which food is put on it.
func TestFoodOnChangedCampfires(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		for what, act := range map[string]func(){
			"writes the same data": func() { s.blocks.SetEntityData(s.level, at, s.blocks.EntityData(s.level, at)) },
			"breaks it":            func() { s.blocks.BreakAt(s.level, at, false, nil) },
			"replaces it":          func() { s.put(at, "air"); s.put(at, "campfire") },
		} {
			s = newShop(t, s.goods)
			s.bus.On(event.KindWorkBegins, func(event.Event) { act() })
			s.put(at, "campfire")
			s.hold("beef")
			s.click(at)
			if _, n := s.about("beef", at); n != 1 {
				t.Errorf("a plugin %s: %d of 1 beef", what, n)
			}
		}
	})
}

// A plugin that hears how a piston breaks a box takes something out of it, or breaks it himself.
func TestOustedBoxesFallOnce(t *testing.T) {
	west := block.Next(at, geom.West)
	eachShop(t, func(t *testing.T, s *shop) {
		for what, act := range map[string]func(){
			"empties": func() { d, _ := s.dataOf(at); s.own.Add(d.Inventory.Take(0, 64), 9, 36) },
			"breaks":  func() { s.blocks.BreakAt(s.level, at, true, nil) },
			"nothing": func() {},
		} {
			s = newShop(t, s.goods)
			acted := false
			s.bus.On(event.KindBlockOusted, func(event.Event) { acted = true; act() })
			s.put(at, "shulker_box")
			s.fill(at, 0, "emerald", 3)
			s.put(west, "piston[facing=east]")
			s.put(block.Next(west, geom.West), "redstone_block")
			s.ticks(4)
			_, n := s.about("emerald", at)
			_, boxes := s.about("shulker_box")
			if !acted || n != 3 || boxes != 1 {
				t.Errorf("a plugin %s: %d of 3 emeralds and %d boxes, acted %t", what, n, boxes, acted)
			}
		}
	})
}

// A plugin that breaks a block with a tool gets what that gives, whatever others do meanwhile.
func TestBrokenWithAToolOnce(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		for what, act := range map[string]func(*event.BlockDestroyed){
			"wants drops": func(e *event.BlockDestroyed) { e.Drops = true },
			"empties":     func(*event.BlockDestroyed) { d, _ := s.dataOf(at); s.own.Add(d.Inventory.Take(0, 64), 9, 36) },
		} {
			s = newShop(t, s.goods)
			s.bus.On(event.KindBlockDestroyed, func(e event.Event) { act(e.(*event.BlockDestroyed)) })
			s.put(at, "shulker_box")
			s.fill(at, 0, "emerald", 3)
			s.blocks.BreakWith(s.level, at, item.Stack{}, true)
			_, n := s.about("emerald", at)
			_, boxes := s.about("shulker_box")
			if n != 3 || boxes != 1 {
				t.Errorf("a plugin %s: %d of 3 emeralds and %d boxes", what, n, boxes)
			}
		}
	})
}

// A plugin keeps a vault shut that somebody has opened with a key.
func TestRefusedVaultsTakeNoKey(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		s.put(at, "vault[vault_state=active]")
		s.bus.On(event.KindVaultTurns, func(e event.Event) { e.(*event.VaultTurns).Cancelled = true })
		s.hold("trial_key")
		s.click(at)
		s.ticks(200)
		if _, n := s.about("trial_key"); n != 1 && len(s.lying()) == 0 {
			t.Error("the key is gone and nothing has come for it")
		}
	})
}

// TestPluginsHearOfTheContent: whoever refuses what falls out of a chest, or hands it out, has all of it in the list.
func TestPluginsHearOfTheContent(t *testing.T) {
	var lets bool
	var listed map[string]int32
	eachShop(t, func(t *testing.T, s *shop) {
		s.bus.On(event.KindBlockDrops, func(event.Event) {})
		s.tick()
		for _, lets = range []bool{true, false} {
			s.clean()
			s.put(at, "chest")
			s.fill(at, 0, "emerald", 40)
			listed = map[string]int32{}
			s.blocks.Mine(s.me, at)
			want := map[string]int32{"chest": 1, "emerald": 40}
			if !maps.Equal(listed, want) {
				t.Errorf("a plugin hears of %v", listed)
			}
			if !lets {
				want = map[string]int32{}
			}
			if got := s.lying(); !maps.Equal(got, want) {
				t.Errorf("let: %v, %v lies there", lets, got)
			}
		}
	}, func(e *blocks.Env) {
		x := e.Listener.(Events)
		beings := e.Beings.(*Beings)
		x.Yields = func(_ *entity.Entity, _ blocks.Place, items []*entity.Entity) []*entity.Entity {
			for _, e := range items {
				x := beings.Stack(e)
				listed[strings.TrimPrefix(string(beings.data.Items[x.Item].Key), "minecraft:")] += x.Count
			}
			if !lets {
				return nil
			}
			return items
		}
		e.Listener = x
	})
}

// TestBrokenWithoutATool: a plugin that names no tool gets what the right one leaves, and one that names nothing in the hand does not.
func TestBrokenWithoutATool(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		for _, suits := range []bool{true, false} {
			s.clean()
			s.put(at, "stone")
			left := s.blocks.BreakWith(s.level, at, item.Stack{}, suits)
			if got := s.lying()["cobblestone"]; left != suits || (got == 1) != suits || s.name(at) != "minecraft:air" {
				t.Errorf("suits: %v, answer %v, %d cobblestone, %s is there", suits, left, got, s.name(at))
			}
		}
	})
}

// A plugin that refuses the lit TNT or the falling block takes away what it came from, as on Paper. A plugin that keeps the TNT from being lit, or puts
// something else in its place, leaves the player the fire charge.
func TestRefusedBodiesTakeTheirBlock(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		dispenser := block.Far(at, geom.East, 4)
		bodies := func() (n int) {
			for e := range s.level.Ents.(*entity.Index).All() {
				switch e.Logic.(type) {
				case *blocks.Primed, *blocks.Falling:
					n++
				}
			}
			return n
		}
		asked, meddle := 0, func() bool { return true }
		s.barred = func(e *entity.Entity) bool {
			switch e.Logic.(type) {
			case *blocks.Primed, *blocks.Falling:
				asked++
				return meddle()
			}
			return false
		}
		expect := func(what, name string, questions int) {
			t.Helper()
			if s.name(at) != "minecraft:"+name || asked != questions || bodies() != 0 {
				t.Errorf("%s: %s is there, a plugin was asked %d times, %d bodies", what, s.name(at), asked, bodies())
			}
			asked = 0
		}
		s.put(at, "tnt")
		s.put(block.Next(at, geom.East), "redstone_block")
		expect("a signal", "air", 1)
		s.put(block.Next(at, geom.East), "air")

		s.put(at, "tnt")
		s.hold("fire_charge")
		s.click(at)
		if expect("a fire charge", "air", 1); s.carried("fire_charge") != 0 {
			t.Error("the fire charge was not used up")
		}
		s.put(at, "tnt")
		s.hold("fire_charge")
		meddle = func() bool { s.put(at, "stone"); return false }
		s.click(at)
		if expect("a fire charge on TNT that becomes stone", "stone", 1); s.carried("fire_charge") != 1 {
			t.Error("the fire charge was used up for nothing")
		}
		meddle = func() bool { return true }

		s.put(block.Next(at, geom.Down), "stone")
		s.put(at, "sand")
		s.put(block.Next(at, geom.Down), "air")
		s.ticks(4)
		expect("sand", "air", 1)
		s.put(block.Next(at, geom.Down), "stone")

		s.dispense(dispenser, "tnt", 1)
		if asked != 1 || s.held(dispenser, 0) != 0 || bodies() != 0 {
			t.Errorf("a dispenser: asked %d times, %d TNT left, %d bodies", asked, s.held(dispenser, 0), bodies())
		}
	})
}
