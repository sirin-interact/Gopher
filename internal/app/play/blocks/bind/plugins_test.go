package bind

import (
	"maps"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// write writes the data of a block anew, as plugins do that mark a block.
func (s *shop) write(p geom.BlockPos) {
	s.blocks.SetEntityData(s.level, p, s.blocks.EntityData(s.level, p).Put("PublicBukkitValues", parsed(s.t, `{"a:mark":1}`)))
}

// Plugins hold an inventory while they, or others, write the block.
func TestInventoriesStayWhenTheirBlockIsWritten(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		for name, first := range map[string]string{
			"chest": "emerald", "barrel": "emerald", "hopper": "emerald", "furnace": "emerald", "crafter": "emerald",
			"jukebox": "music_disc_13", "lectern": "written_book",
		} {
			s.put(at, name)
			held := s.storage(at)
			s.fill(at, 0, first, 1)
			s.write(at)
			if n := held.Get(0).Count; n != 1 || s.held(at, 0) != 1 {
				t.Errorf("who holds a %s has %d of one item, the block %d", name, n, s.held(at, 0))
			}
			held.Take(0, 1)
			if n := s.held(at, 0); n != 0 {
				t.Errorf("a %s still has %d items after they were taken out", name, n)
			}
			s.fill(at, 0, first, 1)
			s.write(at)
			if s.blocks.BreakAt(s.level, at, true, nil); !held.Get(0).Empty() || s.lying()[first] != 1 {
				t.Errorf("a broken %s holds %+v, and %v lies there", name, held.Get(0), s.lying())
			}
			s.clean()
		}
	})
}

// onlooker is a plugin that does something to a block while it is placed.
type onlooker struct {
	blocks.Listener
	look func() bool
}

func (x onlooker) Placing(p blocks.Player, at blocks.Place, old registry.State, more []blocks.Change, against geom.BlockPos, off bool) bool {
	return x.look() && x.Listener.Placing(p, at, old, more, against, off)
}

// TestPlacedBoxesHoldTheirItems: a plugin finds in the new box what the item brings, and nothing gets lost or doubled whatever it does there.
func TestPlacedBoxesHoldTheirItems(t *testing.T) {
	var look func() bool
	eachShop(t, func(t *testing.T, s *shop) {
		var held blocks.Inventory
		more := func() { held.Set(5, item.Stack{Item: s.d.ID("minecraft:item", "minecraft:emerald"), Count: 2}) }
		turn := func(property, to string) {
			now, _ := s.world.Get(at)
			next, _ := s.d.BlockOf(now).With(now, property, to)
			s.blocks.Set(s.level, at, next, true)
		}
		diamonds := map[string]int32{"diamond": 5}
		both := map[string]int32{"diamond": 5, "emerald": 2}
		for _, box := range []string{"chest", "barrel", "red_shulker_box"} {
			for what, c := range map[string]struct {
				do             func() bool
				inside, ground map[string]int32
				refused        bool
			}{
				"looks":            {func() bool { return true }, diamonds, nil, false},
				"adds":             {func() bool { more(); return true }, both, nil, false},
				"marks":            {func() bool { s.write(at); return true }, diamonds, nil, false},
				"adds and marks":   {func() bool { more(); s.write(at); return true }, both, nil, false},
				"turns":            {func() bool { turn("facing", "south"); return true }, diamonds, nil, false},
				"opens":            {func() bool { s.blocks.Opened(s.level, at); return true }, diamonds, nil, false},
				"empties":          {func() bool { held.Take(0, 64); return true }, map[string]int32{}, nil, false},
				"breaks":           {func() bool { return s.blocks.BreakAt(s.level, at, true, nil) }, nil, diamonds, false},
				"takes the item":   {func() bool { s.me.SetHeld(false, item.Stack{}); return true }, nil, nil, false},
				"refuses":          {func() bool { return false }, nil, nil, true},
				"adds and refuses": {func() bool { more(); s.write(at); return false }, nil, nil, true},
				"turns and refuses": {func() bool {
					turn("facing", "south")
					s.blocks.Opened(s.level, at)
					return false
				}, nil, nil, true},
			} {
				s.put(at, "air")
				s.clean()
				full := s.made(box, `"minecraft:container":[{slot:0,item:{id:"minecraft:diamond",count:5}}]`, 1)
				s.me.SetHeld(false, full)
				seen := map[string]int32{}
				look = func() bool {
					held, seen = s.storage(at), s.stored(at)
					return c.do()
				}
				s.click(block.Next(at, geom.Down))
				if !maps.Equal(seen, diamonds) {
					t.Errorf("a plugin that %s finds %v in the new %s", what, seen, box)
				}
				if now := s.me.Held(false); c.refused != item.Equal(now, full) || !c.refused && !now.Empty() {
					t.Errorf("%s, plugin %s: %+v is in the hand", box, what, now)
				}
				if got := s.stored(at); c.inside != nil && !maps.Equal(got, c.inside) || c.inside == nil && s.name(at) != "minecraft:air" {
					t.Errorf("%s, plugin %s: %v is in the %s", box, what, got, s.name(at))
				}
				lying := s.lying()
				delete(lying, box)
				for e := range s.items() {
					if item.Same(s.hands.Beings.Stack(e), full) { // a shulker box takes them along
						lying["diamond"] += 5
					}
				}
				if !maps.Equal(lying, c.ground) {
					t.Errorf("%s, plugin %s: %v lies there", box, what, lying)
				}
				if c.inside == nil && !held.Get(0).Empty() {
					t.Errorf("%s, plugin %s: the plugin still has %+v", box, what, held.Get(0))
				}
				if c.inside != nil && s.storage(at) != held {
					t.Errorf("%s, plugin %s: the plugin holds another inventory than the block", box, what)
				}
			}
		}
	}, func(e *blocks.Env) { e.Listener = onlooker{e.Listener, func() bool { return look() }} })
}

// TestRefusedChestsLeaveTheOthersAlone: a chest that a plugin has turned joins the one beside it until it is refused.
func TestRefusedChestsLeaveTheOthersAlone(t *testing.T) {
	var look func() bool
	eachShop(t, func(t *testing.T, s *shop) {
		beside := block.Next(at, geom.East)
		s.blocks.Set(s.level, beside, s.state("chest[facing=north]"), false)
		look = func() bool {
			s.blocks.Set(s.level, at, s.state("chest[facing=north,type=left]"), true)
			s.shows(beside, "type", "right")
			return false
		}
		s.hold("chest")
		s.me.Body().Body.Rot.Yaw = 90
		s.clickSide(block.Next(at, geom.Down), geom.Up)
		if s.name(at) != "minecraft:air" || s.me.Held(false).Empty() {
			t.Errorf("%s is there, %+v in the hand", s.name(at), s.me.Held(false))
		}
		s.shows(beside, "type", "single")
	}, func(e *blocks.Env) { e.Listener = onlooker{e.Listener, func() bool { return look() }} })
}

// TestPlacedBlocksWorkAsUsual: what a plugin puts into a block while it is placed starts as if a player had put it there.
func TestPlacedBlocksWorkAsUsual(t *testing.T) {
	var look func() bool
	eachWorkshop(t, func(t *testing.T, s *shop) {
		s.put(at, "air")
		look = func() bool { s.fill(at, 0, "music_disc_13", 1); return true }
		s.hold("jukebox")
		s.click(block.Next(at, geom.Down))
		s.ticks(3)
		s.shows(at, "has_record", "true")
		if !s.blocks.Plays(s.level, at) {
			t.Error("the new jukebox is silent")
		}
		s.marksChunk()
		s.put(at, "air")
		look = func() bool { s.fill(at, 0, "sand", 1); s.fill(at, 1, "oak_log", 1); return true }
		s.hold("furnace")
		s.click(block.Next(at, geom.Down))
		if s.ticks(210); s.goods.Items.Name("minecraft:item", s.storage(at).Get(2).Item) != key.MC("glass") {
			t.Errorf("the new furnace makes %+v", s.storage(at).Get(2))
		}
	}, func(e *blocks.Env) { e.Listener = onlooker{e.Listener, func() bool { return look() }} })
}

// Until 26.1 what a block holds vanishes when a plugin puts another one in its place, and only who has its inventory still sees it. Since then it
// drops.
func TestPluginsReplaceFullBlocks(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		for _, kind := range fullKinds {
			if !s.has(kind.block) {
				continue
			}
			drops := int32(0)
			if s.spills(kind.block) {
				drops = 1
			}
			for _, to := range []string{"air", "stone", "barrel", "dispenser"} {
				if to == kind.block {
					continue
				}
				for _, physics := range []bool{true, false} {
					s.put(at, "air")
					s.clean()
					s.put(at, kind.block)
					s.stuff(kind)
					held, _ := s.dataOf(at)
					s.blocks.SetByPlugin(s.level, at, s.state(to), physics)
					if n := s.lying()[kind.item]; n != drops || s.name(at) != "minecraft:"+to {
						t.Errorf("a plugin puts %s in the place of a %s (physics %t): %d on the ground", to, kind.block, physics, n)
					}
					if held == nil { // campfires
						continue
					}
					v := held.Inventory.(*inventory.Inventory)
					if n := v.Seen(kind.slot).Count; n != 1-drops {
						t.Errorf("%d are left in the inventory of a %s that a plugin still has", n, kind.block)
					}
					if n := v.Get(kind.slot).Count; n != 0 || !v.Take(kind.slot, 1).Empty() || v.Put(kind.slot, item.Stack{Item: 1, Count: 1}).Count != 1 {
						t.Errorf("somebody else can still use the %s", kind.block)
					}
				}
			}
			s.put(at, kind.block)
			s.stuff(kind)
			s.clean()
			s.blocks.Set(s.level, at, s.state("air"), true) // as the server does itself
			if n := s.lying()[kind.item]; n != 0 {
				t.Errorf("%d of a %s that vanishes are on the ground", n, kind.block)
			}
		}
	})
}
