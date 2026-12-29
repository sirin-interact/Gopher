package bind

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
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
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// shop is a game with the items, loot tables and windows of a real version and one player.
type shop struct {
	*game
	goods  *Goods
	me     blocks.Player
	own    *inventory.Inventory
	screen *container.Screen
}

func eachShop(t *testing.T, f func(*testing.T, *shop)) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" {
			t.Skip("needs a real version")
		}
		table, err := block.New(d)
		if err != nil {
			t.Fatal(err)
		}
		types, err := entity.NewTypes(d)
		if err != nil {
			t.Fatal(err)
		}
		goods, err := NewGoods(table, types, quietLog{t}, 1)
		if err != nil {
			t.Fatal(err)
		}
		f(t, newShop(t, goods))
	})
}

func newShop(t *testing.T, goods *Goods, change ...func(*blocks.Env)) *shop {
	change = append(change, func(e *blocks.Env) { e.Items, e.Goods, e.Spoils = goods, goods, goods })
	s := &shop{game: newGame(t, goods.table.Data, change...), goods: goods}
	p := s.join(geom.Vec3{X: 0.5, Y: 1, Z: 0.5})
	s.own = inventory.New(goods.Items, inventory.PlayerSize)
	p.Inventory, p.Entity.Body.OnGround = s.own, true
	s.me = s.hands.Of(p)
	s.screen = container.NewScreen(goods.Book, &guest{s.hall}, s.own, nil)
	s.screens(s.screen)
	s.hands.Windows.(*Screens).Unlocks = goods.Unlocks
	return s
}

func (s *shop) hold(name string) {
	if name == "" {
		s.me.SetHeld(false, item.Stack{})
		return
	}
	s.me.SetHeld(false, item.Stack{Item: s.d.ID("minecraft:item", key.MC(name)), Count: 1})
}

func (s *shop) click(p geom.BlockPos) {
	s.blocks.UseOn(s.me, &in.UseOn{Pos: p, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}})
}

// dig breaks a block the way a player does and returns how many ticks that took.
func (s *shop) dig(p geom.BlockPos) int {
	b := &in.Dig{Action: in.StartDig, Pos: p, Face: geom.Up}
	was := s.name(p)
	s.blocks.Dig(s.me, b)
	b.Action = in.FinishDig
	for n := range 6000 {
		if s.name(p) != was {
			return n
		}
		s.tick()
		s.blocks.Dig(s.me, b)
	}
	s.t.Fatalf("%s does not break", was)
	return 0
}

// lying counts the items on the ground.
func (s *shop) lying() map[string]int32 {
	got := map[string]int32{}
	for e := range s.items() {
		st := s.hands.Beings.Stack(e)
		got[strings.TrimPrefix(string(s.d.Items[st.Item].Key), "minecraft:")] += st.Count
	}
	return got
}

func (s *shop) clean() {
	for e := range s.items() {
		s.level.Ents.Remove(e.ID, entity.Discarded)
	}
}

func (s *shop) carried(name string) (n int32) {
	for _, st := range s.own.All() {
		if st.Item == s.d.ID("minecraft:item", key.MC(name)) {
			n += st.Count
		}
	}
	return n
}

var at = geom.BlockPos{X: 1, Y: 1, Z: 2}

func TestTallPlantsDropOnce(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		for _, c := range []struct {
			tool, block, want string
			n                 int32
		}{
			{"shears", "tall_grass", "short_grass", 2}, {"shears", "large_fern", "fern", 2}, {"", "sunflower", "sunflower", 1}, {"", "rose_bush", "rose_bush", 1},
			{"", "oak_door", "oak_door", 1},
		} {
			for half, p := range map[string]geom.BlockPos{"lower": at, "upper": block.Next(at, geom.Up)} {
				s.clean()
				s.blocks.Set(s.level, block.Next(at, geom.Down), s.state("grass_block"), false)
				s.blocks.Set(s.level, at, s.state(c.block+"[half=lower]"), false)
				s.blocks.Set(s.level, block.Next(at, geom.Up), s.state(c.block+"[half=upper]"), false)
				s.hold(c.tool)
				s.dig(p)
				if got := s.lying(); len(got) != 1 || got[c.want] != c.n {
					t.Errorf("the %s half of %s leaves %v, want %d %s", half, c.block, got, c.n, c.want)
				}
				if s.name(at) != "minecraft:air" || s.name(block.Next(at, geom.Up)) != "minecraft:air" {
					t.Errorf("%s and %s are left of %s", s.name(at), s.name(block.Next(at, geom.Up)), c.block)
				}
			}
		}
	})
}

func TestPluginsColorSigns(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		s.bus.On(event.KindSignChange, func(e event.Event) {
			e.(*event.SignChange).Lines[0] = text.Text{Value: nbt.NewCompound().Put("text", "[Buy]").Put("color", "dark_blue")}
		})
		s.hold("oak_sign")
		s.click(block.Next(at, geom.Down))
		s.blocks.Write(s.me, &in.SignText{Pos: at, Front: true, Lines: [4]string{"[buy]", "64", "", ""}})
		front, _ := s.blocks.EntityData(s.level, at).Compound("front_text")
		lines, _ := front.List("messages")
		if lines.Len() != 4 {
			t.Fatalf("%d lines", lines.Len())
		}
		first, _ := lines.Items[0].(*nbt.Compound)
		second, _ := lines.Items[1].(*nbt.Compound)
		if color, _ := first.String("color"); color != "dark_blue" {
			t.Errorf("the first line is %v", lines.Items[0])
		}
		if word, _ := second.String("text"); word != "64" {
			t.Errorf("the second line is %v", lines.Items[1])
		}
	})
}

// A window must not give away what the block does not hold any more.
func TestWindowsOfReplacedContainers(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		take := func() {
			w := s.screen.Window()
			s.screen.Click(in.Click{Container: w.ID(), Mode: in.QuickMove})
		}
		for what, replace := range map[string]func(){
			"new data": func() { s.blocks.SetEntityData(s.level, at, s.blocks.EntityData(s.level, at)) },
			"a new box": func() {
				s.blocks.BreakAt(s.level, at, true, nil)
				s.put(at, "shulker_box")
			},
			"a new block": func() { s.put(at, "stone"); s.put(at, "shulker_box") },
		} {
			s.clean()
			s.own.Clear()
			s.put(at, "air")
			s.put(at, "shulker_box")
			s.fill(at, 0, "diamond", 5)
			s.click(at)
			if s.screen.Window().Kind == "" {
				t.Fatal("no window")
			}
			replace()
			take()
			if n := s.carried("diamond"); n != 0 {
				t.Errorf("after %s the old window gives %d diamonds, the box holds %d, %v lies there", what, n, s.held(at, 0), s.lying())
			}
			s.screen.Sync()
		}
	})
}

func TestBoxesDoNotFitInBoxes(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		up := block.Next(at, geom.Up)
		s.put(at, "shulker_box")
		s.put(up, "hopper[facing=down]")
		s.fill(up, 0, "shulker_box", 1)
		s.fill(up, 1, "stone", 2)
		for range 30 {
			s.tick()
		}
		if n := s.held(at, 0); n != 2 || s.held(up, 0) != 1 {
			t.Errorf("the box holds %d things, the hopper %d box", n, s.held(up, 0))
		}
	})
}

func TestContentDropsWithoutDropsOfBlocks(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		s.rules["minecraft:block_drops"] = 0
		s.put(at, "chest")
		s.fill(at, 3, "diamond", 5)
		s.blocks.BreakAt(s.level, at, true, nil)
		if got := s.lying(); len(got) != 1 || got["diamond"] != 5 {
			t.Errorf("without drops of blocks a chest with 5 diamonds leaves %v", got)
		}
	})
}

// Whatever plugins and other versions keep in a block entity is still there when the chunk is saved.
func TestDataOfBlockEntitiesIsKept(t *testing.T) {
	const text = `{CustomName:"x",lock:{items:"minecraft:stick"},PublicBukkitValues:{"a:b":1},Command:"say hi",patterns:[{color:"red",pattern:"minecraft:cross"}],
		Items:[{Slot:0b,id:"minecraft:diamond",count:5,components:{"minecraft:custom_name":"y"}},{Slot:1b,id:"plugin:unknown",count:1}]}`
	eachShop(t, func(t *testing.T, s *shop) {
		for i := range s.d.Blocks {
			b := &s.d.Blocks[i]
			if b.Entity == registry.None {
				continue
			}
			s.put(at, "air")
			s.world.Set(at, b.Default)
			v, err := nbt.Parse(text)
			if err != nil {
				t.Fatal(err)
			}
			saved := v.(*nbt.Compound)
			c := s.world.Column(at.Chunk())
			c.PutEntity(&world.BlockEntity{Type: b.Entity, Pos: at, Extra: saved.Clone()})
			s.blocks.Attach(s.level, c)
			now := s.blocks.EntityData(s.level, at)
			for name, want := range saved.All() {
				if got, _ := now.Get(name); !nbt.Equal(want, got) {
					t.Errorf("%s of %s was %s and is %s", name, b.Key, nbt.Format(want), nbt.Format(got))
				}
			}
		}
	})
}

func TestCommandBlocksNeedPermission(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		p := s.ents.Players()[0]
		tries := func(want bool, what string) {
			t.Helper()
			s.put(at, "air")
			s.hold("command_block")
			s.click(block.Next(at, geom.Down))
			if placed := s.name(at) == "minecraft:command_block"; placed != want {
				t.Errorf("%s places a command block: %t", what, placed)
			}
			s.put(at, "command_block")
			s.blocks.Dig(s.me, &in.Dig{Action: in.StartDig, Pos: at, Face: geom.Up})
			if broken := s.name(at) == "minecraft:air"; broken != want {
				t.Errorf("%s breaks a command block: %t", what, broken)
			}
		}
		p.Mode = entities.Creative
		tries(false, "a player in creative mode")
		s.hands.Master = func(*entities.Player) bool { return true }
		tries(true, "an operator")
		p.Mode = entities.Survival
		tries(false, "an operator in survival mode")
	})
}

func TestToolsWearOutOnBlocksTheyChange(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		for _, c := range []struct {
			tool, from, to string
			left           int32 // of two items that stack
		}{
			{"iron_axe", "oak_log", "stripped_oak_log", 0}, {"iron_axe", "exposed_copper", "copper_block", 0}, {"iron_axe", "waxed_copper_block", "copper_block", 0},
			{"iron_shovel", "grass_block", "dirt_path", 0}, {"iron_hoe", "dirt", "farmland", 0}, {"honeycomb", "copper_block", "waxed_copper_block", 1},
		} {
			s.put(at, c.from)
			s.hold(c.tool)
			if c.left > 0 {
				s.me.SetHeld(false, s.me.Held(false).WithCount(c.left+1))
			}
			s.click(at)
			held := s.me.Held(false)
			if s.name(at) != "minecraft:"+c.to {
				t.Errorf("%s turns %s into %s", c.tool, c.from, s.name(at))
			}
			if c.left > 0 && held.Count != c.left || c.left == 0 && (held.Empty() || s.goods.Items.Damage(held) != 1) {
				t.Errorf("after %s on %s the hand holds %d with damage %d", c.tool, c.from, held.Count, s.goods.Items.Damage(held))
			}
		}
	})
}
