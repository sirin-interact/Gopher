package bind

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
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

func eachShop(t *testing.T, f func(*testing.T, *shop), change ...func(*blocks.Env)) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" {
			t.Skip("needs a real version")
		}
		f(t, openShop(t, d, change...))
	})
}

func openShop(t *testing.T, d *registry.Data, change ...func(*blocks.Env)) *shop {
	t.Helper()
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
	return newShop(t, goods, change...)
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

func (s *shop) clickSide(p geom.BlockPos, side geom.Face) {
	s.blocks.UseOn(s.me, &in.UseOn{Pos: p, Face: side, Cursor: [3]float32{0.5, 0.5, 0.5}})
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

// A conduit goes on with the same monster until that is dead, and only then finds another one.
func TestConduitsKill(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		for x := int32(-2); x <= 2; x++ {
			for y := int32(-2); y <= 2; y++ {
				for z := int32(-2); z <= 2; z++ {
					is := "water"
					if x == 0 && max(y, -y, z, -z) == 2 || y == 0 && max(x, -x, z, -z) == 2 || z == 0 && max(x, -x, y, -y) == 2 {
						is = "prismarine"
					}
					s.blocks.Set(s.level, geom.BlockPos{X: 8 + x, Y: 4 + y, Z: 8 + z}, s.state(is), false)
				}
			}
		}
		s.blocks.Set(s.level, geom.BlockPos{X: 8, Y: 4, Z: 8}, s.state("conduit[waterlogged=true]"), false)
		var beings [2]*entity.Entity
		for i := range beings {
			beings[i] = s.ents.Spawn(s.level, s.d.ID("minecraft:entity_type", "minecraft:drowned"), geom.Vec3{X: 9.5, Y: 4, Z: 7.5 + 2*float64(i)}, entities.Summoned)
			entities.LivingOf(beings[i]).Shock = -1 // nobody counts the ticks between two blows here
		}
		health := func(i int) float32 { return entities.LivingOf(beings[i]).Health }
		for range 81 {
			s.tick()
		}
		if health(0) > health(1) {
			beings[0], beings[1] = beings[1], beings[0]
		}
		if hurt, whole := health(0), health(1); hurt != whole-8 {
			t.Fatalf("after two blows they have %v and %v", hurt, whole)
		}
		whole := health(1)
		for range 120 {
			s.tick()
		}
		if health(0) != 0 || health(1) != whole {
			t.Fatalf("after five blows they have %v and %v", health(0), health(1))
		}
		for range 120 {
			s.tick()
		}
		if health(1) >= whole {
			t.Error("the other one is never hurt")
		}
	})
}

// Plugins hear of a second block only where one comes.
func TestPluginsHearOfSecondHalves(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		var more int
		s.bus.On(event.KindBlockPlace, func(e event.Event) { more = len(e.(*event.BlockPlace).More) })
		floor, at := geom.BlockPos{Z: 2}, geom.BlockPos{Y: 1, Z: 2}
		for name, want := range map[string]int{"dried_ghast": 0, "oak_sign": 0, "pale_moss_carpet": 0, "oak_door": 1, "sunflower": 1, "red_bed": 1} {
			s.put(floor, "dirt")
			more = -1
			s.hold(name)
			if s.click(floor); more != want || s.name(at) != "minecraft:"+name {
				t.Errorf("%s: %s with %d more blocks, not %d", name, s.name(at), more, want)
			}
			for _, p := range []geom.BlockPos{at, {Y: 2, Z: 2}, {Y: 1, Z: 3}} {
				s.put(p, "air")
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
		for what, c := range map[string]struct {
			replace func()
			taken   int32
		}{
			"new data": {func() { s.blocks.SetEntityData(s.level, at, s.blocks.EntityData(s.level, at)) }, 5}, // of the same box
			"no items": {func() { s.blocks.SetEntityData(s.level, at, nbt.NewCompound()) }, 0},
			"a new box": {func() {
				s.blocks.BreakAt(s.level, at, true, nil)
				s.put(at, "shulker_box")
			}, 0},
			"a new block": {func() { s.put(at, "stone"); s.put(at, "shulker_box") }, 0},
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
			c.replace()
			take()
			if n := s.carried("diamond"); n != c.taken || s.held(at, 0) != 0 {
				t.Errorf("after %s the old window gives %d diamonds, the box holds %d, %v lies there", what, n, s.held(at, 0), s.lying())
			}
			s.screen.Sync()
		}
	})
}

// Each half of a chest may leave the world with its chunk and come back while somebody looks into both.
func TestWindowsOfChestsInTwoChunks(t *testing.T) {
	east, west := geom.BlockPos{X: 0, Y: 1, Z: 2}, geom.BlockPos{X: -1, Y: 1, Z: 2}
	eachShop(t, func(t *testing.T, s *shop) {
		for _, x := range []struct {
			what string
			goes func()
		}{
			{"the half beside the one clicked on came back", func() { s.reload(west.Chunk()) }},
			{"the half clicked on came back", func() { s.reload(east.Chunk()) }},
			{"both came back", func() { s.reload(west.Chunk()); s.reload(east.Chunk()) }},
			{"the half beside the one clicked on left", func() { s.world.Remove(west.Chunk()) }},
		} {
			s.clean()
			s.own.Clear()
			for p, half := range map[geom.BlockPos]string{west: "left", east: "right"} {
				s.put(p, "air")
				s.put(p, "chest[facing=north,type="+half+"]")
				s.fill(p, 0, "diamond", 5)
			}
			s.click(east)
			if n := len(s.screen.Window().Slots); n != 54+36 {
				t.Fatalf("a window with %d slots", n)
			}
			x.goes()
			for _, slot := range []int16{0, 27} {
				s.screen.Click(in.Click{Container: s.screen.Window().ID(), Slot: slot, Mode: in.QuickMove})
			}
			if n := s.carried("diamond"); n != 0 {
				t.Errorf("after %s the old window gives %d diamonds", x.what, n)
			}
			if s.screen.Sync(); s.screen.Window().Kind != "" {
				t.Errorf("after %s the window stays open", x.what)
			}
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

// These are the answers of the official server, but for what older worlds of Gopher have and for a pot that says nothing.
func TestBlocksKeepWhatIsInside(t *testing.T) {
	const (
		anyVersion = iota
		before26_3
		since26_3
	)
	eachShop(t, func(t *testing.T, s *shop) {
		for _, x := range []struct {
			block, data string
			when        int
			want        []string // items as they are saved
		}{
			{"player_head", `{custom_name:"Box",note_block_sound:"minecraft:entity.cow.ambient",profile:{name:"Al",id:[I;1,2,3,4]}}`, anyVersion,
				[]string{`{id:"minecraft:player_head",components:{"minecraft:custom_name":"Box","minecraft:note_block_sound":"minecraft:entity.cow.ambient","minecraft:profile":{name:"Al",id:[I;1,2,3,4]}}}`}},
			{"player_wall_head", `{profile:"Al",note_block_sound:"block.stone.break"}`, anyVersion,
				[]string{`{id:"minecraft:player_head",components:{"minecraft:note_block_sound":"minecraft:block.stone.break","minecraft:profile":{name:"Al"}}}`}},
			{"skeleton_skull", `{custom_name:"Box",note_block_sound:"minecraft:entity.cow.ambient"}`, anyVersion, []string{`{id:"minecraft:skeleton_skull",components:{"minecraft:custom_name":"Box"}}`}},
			{"dragon_head", `{CustomName:"Old"}`, anyVersion, []string{`{id:"minecraft:dragon_head",components:{"minecraft:custom_name":"Old"}}`}},
			{"zombie_head", `{components:{"minecraft:custom_name":"Box"}}`, anyVersion, []string{`{id:"minecraft:zombie_head"}`}},
			{"chest", `{components:{"minecraft:custom_name":"A"}}`, anyVersion, []string{`{id:"minecraft:chest"}`}},
			{"chest", `{CustomName:"B",components:{"minecraft:custom_name":"A"}}`, anyVersion, []string{`{id:"minecraft:chest",components:{"minecraft:custom_name":"B"}}`}},
			{"shulker_box", `{components:{"minecraft:custom_name":"A","minecraft:lock":{items:"minecraft:stick"}}}`, anyVersion, []string{`{id:"minecraft:shulker_box",components:{"minecraft:lock":{items:"minecraft:stick"}}}`}},
			{"copper_golem_statue", `{components:{"minecraft:custom_name":"Box","minecraft:lore":["x"]}}`, anyVersion, []string{`{id:"minecraft:copper_golem_statue",components:{"minecraft:custom_name":"Box"}}`}},
			{"copper_golem_statue", `{CustomName:"Old"}`, anyVersion, []string{`{id:"minecraft:copper_golem_statue",components:{"minecraft:custom_name":"Old"}}`}},
			{"copper_golem_statue[copper_golem_pose=star]", `{}`, anyVersion, []string{`{id:"minecraft:copper_golem_statue",components:{"minecraft:block_state":{copper_golem_pose:"star"}}}`}},

			{"decorated_pot", `{}`, before26_3, []string{`{id:"minecraft:decorated_pot"}`}},
			{"decorated_pot[cracked=true]", `{}`, before26_3, []string{`{id:"minecraft:brick",count:4}`}},
			{"decorated_pot", `{}`, since26_3, []string{`{id:"minecraft:decorated_pot",components:{"minecraft:pot_decorations":{}}}`}},
			{"decorated_pot[cracked=true]", `{}`, since26_3, nil},
			{"decorated_pot", `{sherds:["minecraft:angler_pottery_sherd"]}`, before26_3,
				[]string{`{id:"minecraft:decorated_pot",components:{"minecraft:pot_decorations":["minecraft:angler_pottery_sherd","minecraft:brick","minecraft:brick","minecraft:brick"]}}`}},
			{"decorated_pot", `{sherds:{back:"minecraft:angler_pottery_sherd"}}`, before26_3, []string{`{id:"minecraft:decorated_pot"}`}},
			{"decorated_pot[cracked=true]", `{sherds:["minecraft:angler_pottery_sherd","minecraft:brick","minecraft:skull_pottery_sherd","minecraft:stone"]}`, before26_3,
				[]string{`{id:"minecraft:angler_pottery_sherd"}`, `{id:"minecraft:brick"}`, `{id:"minecraft:skull_pottery_sherd"}`, `{id:"minecraft:stone"}`}},
			{"decorated_pot", `{sherds:{back:"minecraft:angler_pottery_sherd",front:{id:"minecraft:skull_pottery_sherd",components:{"minecraft:custom_name":"Skull"}}}}`, since26_3,
				[]string{`{id:"minecraft:decorated_pot",components:{"minecraft:pot_decorations":{back:{id:"minecraft:angler_pottery_sherd"},front:{id:"minecraft:skull_pottery_sherd",components:{"minecraft:custom_name":"Skull"}}}}}`}},
			{"decorated_pot", `{sherds:{back:"minecraft:brick",left:"minecraft:brick",right:"minecraft:brick",front:"minecraft:brick"}}`, since26_3, []string{`{id:"minecraft:decorated_pot"}`}},
			{"decorated_pot", `{sherds:{}}`, since26_3, []string{`{id:"minecraft:decorated_pot",components:{"minecraft:pot_decorations":{}}}`}},
			{"decorated_pot[cracked=true]", `{sherds:{back:"minecraft:angler_pottery_sherd",left:"minecraft:archer_pottery_sherd",right:"minecraft:skull_pottery_sherd",front:"minecraft:heart_pottery_sherd"}}`, since26_3,
				[]string{`{id:"minecraft:archer_pottery_sherd"}`, `{id:"minecraft:angler_pottery_sherd"}`, `{id:"minecraft:heart_pottery_sherd"}`, `{id:"minecraft:skull_pottery_sherd"}`}},
			{"decorated_pot[cracked=true]", `{sherds:{front:{id:"minecraft:skull_pottery_sherd",components:{"minecraft:custom_name":"Skull"}}}}`, since26_3,
				[]string{`{id:"minecraft:skull_pottery_sherd",components:{"minecraft:custom_name":"Skull"}}`}},
			{"decorated_pot[cracked=true]", `{sherds:["minecraft:angler_pottery_sherd"]}`, since26_3, // as older worlds have it
				[]string{`{id:"minecraft:brick"}`, `{id:"minecraft:angler_pottery_sherd"}`, `{id:"minecraft:brick",count:2}`}},
		} {
			if names := s.d.Version.Protocol >= 777; x.when == before26_3 && names || x.when == since26_3 && !names {
				continue
			}
			s.put(at, "air")
			s.put(at, x.block)
			data, err := nbt.Parse(x.data)
			if err != nil {
				t.Fatal(err)
			}
			s.world.Column(at.Chunk()).Entity(at).Extra = data.(*nbt.Compound)
			var got []item.Stack
			for _, st := range s.goods.Drops(s.level, nil, &blocks.Broken{Pos: at, State: s.state(x.block), Entity: s.world.Column(at.Chunk()).Entity(at)}) {
				if n := len(got); n > 0 && item.Same(got[n-1], st) {
					got[n-1].Count += st.Count
					continue
				}
				got = append(got, st)
			}
			if len(got) != len(x.want) {
				t.Errorf("%s%s leaves %d stacks, want %d", x.block, x.data, len(got), len(x.want))
				continue
			}
			for i, text := range x.want {
				if want := s.saved(text); !item.Same(got[i], want) || got[i].Count != want.Count {
					t.Errorf("%s%s leaves %s, want %s", x.block, x.data, nbt.Format(s.goods.Items.Encode(got[i])), text)
				}
			}
		}
	})
}

func (s *shop) saved(text string) item.Stack {
	s.t.Helper()
	v, err := nbt.Parse(text)
	if err != nil {
		s.t.Fatal(err)
	}
	st, err := s.goods.Items.Decode(v.(*nbt.Compound))
	if err != nil {
		s.t.Fatal(err)
	}
	return st
}

// What an item brings along is where the block entity has it, so other servers find it and it comes back when the block breaks.
func TestNamesTravelWithTheItem(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		for text, want := range map[string]string{
			`{id:"minecraft:player_head",components:{"minecraft:custom_name":"Box","minecraft:note_block_sound":"minecraft:entity.cow.ambient","minecraft:profile":{name:"Al"}}}`: `{custom_name:"Box",note_block_sound:"minecraft:entity.cow.ambient",profile:{name:"Al"}}`,
			`{id:"minecraft:creeper_head",components:{"minecraft:custom_name":"Box"}}`:                                                                                            `{custom_name:"Box"}`,
			`{id:"minecraft:barrel",components:{"minecraft:custom_name":"Box"}}`:                                                                                                  `{CustomName:"Box"}`,
			`{id:"minecraft:copper_golem_statue",components:{"minecraft:custom_name":"Box"}}`:                                                                                     `{components:{"minecraft:custom_name":"Box"}}`,
			`{id:"minecraft:jukebox",components:{"minecraft:custom_name":"Box"}}`:                                                                                                 `{components:{"minecraft:custom_name":"Box"}}`,
		} {
			s.put(at, "air")
			s.me.SetHeld(false, s.saved(text))
			s.click(block.Next(at, geom.Down))
			data, _ := nbt.Parse(want)
			now := s.blocks.EntityData(s.level, at)
			for name, v := range data.(*nbt.Compound).All() {
				if got, _ := now.Get(name); !nbt.Equal(got, v) {
					t.Errorf("%s becomes %s, want %s", text, nbt.Format(now), want)
				}
			}
			if picked := s.goods.Pick(s.blocks, s.level, at, true); !item.Same(picked, s.saved(text)) {
				t.Errorf("%s is picked as %s", text, nbt.Format(s.goods.Items.Encode(picked)))
			}
		}
	})
}

// A head that is placed keeps the sound that its item has, and a note block below plays it.
func TestPlacedHeadsHaveTheirSound(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		s.put(at, "air")
		s.me.SetHeld(false, s.saved(`{id:"minecraft:player_head",components:{"minecraft:note_block_sound":"minecraft:entity.cow.ambient"}}`))
		s.click(block.Next(at, geom.Down))
		s.put(block.Next(at, geom.Down), "note_block[instrument=custom_head]")
		s.hall.near = nil
		s.put(block.Next(block.Next(at, geom.Down), geom.East), "redstone_block")
		s.ticks(3)
		played := 0
		for _, m := range s.hall.near {
			if m, ok := m.(out.Sound); ok && m.ID == s.d.ID("minecraft:sound_event", "minecraft:entity.cow.ambient") {
				played++
			}
		}
		if played != 1 {
			t.Errorf("the cow was heard %d times", played)
		}
	})
}

// A hive that nobody has lived in goes onto the stack of those that were just made.
func TestEmptyHivesStack(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		silk := s.saved(`{id:"minecraft:diamond_axe",components:{"minecraft:enchantments":{"minecraft:silk_touch":1}}}`)
		for name, same := range map[string]bool{"beehive": true, "beehive[honey_level=5]": false} {
			s.put(at, "air")
			s.put(at, name)
			got := s.goods.Drops(s.level, nil, &blocks.Broken{Pos: at, State: s.state(name), Tool: silk, Entity: s.world.Column(at.Chunk()).Entity(at)})
			if len(got) != 1 || item.Same(got[0], s.saved(`{id:"minecraft:beehive"}`)) != same {
				t.Errorf("%s leaves %v", name, got)
			}
		}
	})
}

// What a broken container held comes out of one place for each stack, in pieces.
func TestContentsFallOut(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		type pile struct {
			at     geom.Vec3
			pieces int
		}
		var places [3][]float64
		for range 40 {
			s.put(at, "chest")
			s.fill(at, 0, "stone", 64)
			s.fill(at, 5, "dirt", 7)
			s.blocks.BreakAt(s.level, at, false, nil)
			piles := map[string]pile{}
			for e := range s.items() {
				st, x := s.hands.Beings.Stack(e), e.Body.Pos
				name := strings.TrimPrefix(string(s.d.Items[st.Item].Key), "minecraft:")
				if old, ok := piles[name]; ok && old.at != x {
					t.Fatalf("%s falls out at %v and %v", name, old.at, x)
				}
				piles[name] = pile{x, piles[name].pieces + 1}
				if v := e.Body.Vel; name == "stone" && st.Count > 30 || math.Abs(v.X) > 0.115 || math.Abs(v.Z) > 0.115 || math.Abs(v.Y-0.2) > 0.115 {
					t.Fatalf("%d %s fly with %v", st.Count, name, v)
				}
				places[0], places[1], places[2] = append(places[0], x.X-float64(at.X)), append(places[1], x.Y-float64(at.Y)), append(places[2], x.Z-float64(at.Z))
			}
			if n := piles["stone"].pieces; n < 3 || n > 7 || piles["dirt"].pieces != 1 {
				t.Fatalf("a chest leaves %v", piles)
			}
			if got := s.lying(); got["stone"] != 64 || got["dirt"] != 7 {
				t.Fatalf("a chest leaves %v", got)
			}
			s.clean()
		}
		for i, want := range [3][2]float64{{0.125, 0.875}, {0, 0.75}, {0.125, 0.875}} {
			if low, high := slices.Min(places[i]), slices.Max(places[i]); low < want[0] || high > want[1] || high-low < 0.4 {
				t.Errorf("stacks fall out between %v and %v on axis %d", low, high, i)
			}
		}
	})
}

// A record comes out above its jukebox and a book in front of its lectern, also when the block breaks.
func TestRecordsAndBooksFallOut(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		s.put(at, "jukebox")
		s.fill(at, 0, "music_disc_13", 1)
		s.tick()
		s.blocks.BreakAt(s.level, at, false, nil)
		for e := range s.items() {
			if x := e.Body.Pos; math.Abs(x.Y-float64(at.Y)-1.01) > 1e-9 || math.Abs(x.X-float64(at.X)-0.5) > 0.35 || math.Abs(x.Z-float64(at.Z)-0.5) > 0.35 {
				t.Errorf("the record comes out at %v", x)
			}
		}
		if s.lying()["music_disc_13"] != 1 {
			t.Error("the record is gone")
		}
		s.clean()
		for facing, front := range map[string]geom.Vec3{"north": {Z: -0.25}, "south": {Z: 0.25}, "west": {X: -0.25}, "east": {X: 0.25}} {
			s.put(at, "lectern[facing="+facing+"]")
			s.holdBook(2)
			s.click(at)
			s.blocks.BreakAt(s.level, at, false, nil)
			for e := range s.items() {
				if x, want := e.Body.Pos, (geom.Vec3{X: float64(at.X) + 0.5 + front.X, Y: float64(at.Y) + 1, Z: float64(at.Z) + 0.5 + front.Z}); x != want {
					t.Errorf("%s: the book comes out at %v, not %v", facing, x, want)
				}
			}
			if s.lying()["written_book"] != 1 {
				t.Error("the book is gone")
			}
			s.clean()
		}
	})
}

// Without the setting of Paper a hopper does not pause because the container below is full.
func TestHoppersSeeRoomAtOnce(t *testing.T) {
	eachWorkshop(t, func(t *testing.T, s *shop) {
		up := block.Next(at, geom.Up)
		s.put(at, "dropper")
		for i := range 9 {
			s.fill(at, i, "stone", 64)
		}
		s.put(up, "hopper[facing=down]")
		s.fill(up, 0, "stone", 5)
		for wait := range 8 {
			s.ticks(10 + wait)
			s.fill(at, 4, "stone", 63)
			if s.tick(); s.held(at, 4) != 64 {
				t.Fatalf("after %d ticks the hopper does not see the room", wait)
			}
			s.fill(up, 0, "stone", 5)
		}
	}, func(e *blocks.Env) {
		e.Settings = func(*tick.Level) blocks.Settings {
			set := blocks.Usual()
			set.HopperWaits = false
			return set
		}
	})
}

// Measured: since 26.3 a pot of bricks says so when a hand puts it down, and older ones say nothing.
func TestHandsPutDownPotsOfBricks(t *testing.T) {
	eachShop(t, func(t *testing.T, s *shop) {
		s.lay(s.made("decorated_pot", "", 1))
		if got := s.goods.Drops(s.level, nil, &blocks.Broken{Pos: at, State: s.state("decorated_pot"), Entity: s.entity(at)}); len(got) != 1 || !item.Same(got[0], s.made("decorated_pot", "", 1)) {
			t.Errorf("a plain pot comes back as %v", got)
		}
		kind := s.d.ID("minecraft:block_entity_type", "minecraft:decorated_pot")
		data := s.goods.Imprint(s.made("decorated_pot", "", 1), kind, false)
		if s.d.Version.Protocol < 777 {
			if data != nil {
				t.Errorf("it brings %s", nbt.Format(data))
			}
			return
		}
		sides, _ := data.Compound("sherds")
		for _, side := range []string{"back", "left", "right", "front"} {
			if one, _ := sides.Compound(side); one == nil || !one.Has("id") {
				t.Errorf("no %s side in %s", side, nbt.Format(data))
			}
		}
	})
}
