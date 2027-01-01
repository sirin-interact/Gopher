package bind

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// Hoppers work where chunks come and go.
func TestHoppersAtTheEdgeOfTheLand(t *testing.T) {
	scripts := map[string]func(*manor){}
	for seed := range uint64(8) {
		scripts[fmt.Sprint(seed)] = func(m *manor) {
			l, r := m.lands[0], rand.New(rand.NewPCG(seed, 2))
			for x := int32(-36); x < 36; x++ {
				m.put(l, p3(x, 2, 0), "hopper[facing=east]")
				m.put(l, p3(x, 1, 5), "rail[shape=east_west]")
			}
			m.put(l, p3(36, 2, 0), "chest")
			for x := int32(-36); x < 0; x++ {
				if x%4 == 0 {
					m.inside(l, p3(x, 2, 0)).Set(0, m.thing("diamond", 20))
				}
			}
			for x := range 6 {
				m.put(l, p3(int32(x*8-20), 2, 5), "chest")
				m.inside(l, p3(int32(x*8-20), 2, 5)).Set(3, m.thing("flint", 64))
				m.summon(l, geom.Vec3{X: float64(x*8 - 24), Y: 1.1, Z: 5.5}, `{id:"minecraft:hopper_minecart",Motion:[0.3d,0.0d,0.0d]}`)
			}
			for range 400 {
				c := geom.ChunkPos{X: int32(r.IntN(6)) - 3, Z: 0}
				if m.away[manorSpot{0, c}] == nil {
					if r.IntN(3) == 0 {
						m.unload(l, c)
					}
				} else {
					m.load(l, c)
				}
				m.pass(1)
			}
			m.is("edges")
		}
	}
	inManor(t, scripts)
}

// Hoppers on both sides of the line between two regions, which work at the same time, share what lies and stands there.
func TestRegionsShareWhatIsBetween(t *testing.T) {
	scripts := map[string]func(*manor){}
	for _, at := range []int32{0, 16, -32} {
		scripts[fmt.Sprint(at)] = func(m *manor) {
			l := m.lands[0]
			x := float64(at)
			for z := int32(0); z < 3; z++ { // three rows: things on the ground, chests between, carts
				m.put(l, p3(at-1, 0, z), "hopper[facing=west]")
				m.put(l, p3(at, 0, z), "hopper[facing=east]")
				m.put(l, p3(at-2, 0, z), "barrel")
				m.put(l, p3(at+1, 0, z), "barrel")
			}
			m.put(l, p3(at-1, 1, 1), "chest[facing=north,type=right]")
			m.put(l, p3(at, 1, 1), "chest[facing=north,type=left]")
			m.put(l, p3(at-2, 1, 1), "hopper[facing=east]")
			m.put(l, p3(at+1, 1, 1), "hopper[facing=west]")
			m.put(l, p3(at-1, 2, 1), "hopper[facing=down]")
			m.put(l, p3(at, 2, 1), "hopper[facing=down]")
			for i := range 5 {
				m.inside(l, p3(at-2, 1, 1)).Set(i, m.thing("flint", 9))
				m.inside(l, p3(at+1, 1, 1)).Set(i, m.thing("flint", 9))
				m.inside(l, p3(at-1, 1, 1)).Set(i, m.thing("clock", 9))
				m.inside(l, p3(at, 1, 1)).Set(i, m.thing("compass", 9))
			}
			for i := range 30 {
				m.ents.DropItem(l, geom.Vec3{X: x + float64(i%3-1)*0.1, Y: 1.2, Z: 0.5}, geom.Vec3{X: float64(i%5-2) * 0.05}, m.thing("diamond", 1+int32(i%3)), 0)
				if i%6 == 0 {
					m.summon(l, geom.Vec3{X: x + float64(i%4-2)*0.3, Y: 1.1, Z: 0.5}, `{id:"minecraft:hopper_minecart"}`)
				}
				m.pass(i % 4)
			}
			m.pass(200)
		}
	}
	inManor(t, scripts)
}

// Stacks that lie together become one, and nothing of them goes.
func TestHeapsAddUp(t *testing.T) {
	inManor(t, map[string]func(*manor){"heap": func(m *manor) {
		r := rand.New(rand.NewPCG(1, 1))
		for _, l := range m.lands[:2] {
			st := m.thing("flint", 1)
			m.want[int32(len(m.names))] = 0
			for range 300 {
				n := int32(1 + r.IntN(20))
				m.want[int32(len(m.names))] += int64(n)
				m.ents.DropItem(l, geom.Vec3{X: r.Float64()*3 - 1.5, Y: 1.2, Z: r.Float64()*3 - 1.5}, geom.Vec3{X: r.Float64()*0.2 - 0.1, Z: r.Float64()*0.2 - 0.1}, st.WithCount(n), 0)
				m.pass(r.IntN(2))
			}
			m.put(l, p3(0, 1, 0), "nether_portal[axis=x]")
			m.put(l, p3(-1, 1, 0), "nether_portal[axis=x]")
		}
		m.pass(200)
	}})
}

// Large stacks of a pack do not grow when they meet small ones.
func TestLargeStacksAddUp(t *testing.T) {
	inManor(t, map[string]func(*manor){"": func(m *manor) {
		l := m.lands[0]
		m.put(l, p3(1, 1, 1), "hopper[facing=down]")
		m.put(l, p3(1, 0, 1), "chest")
		m.put(l, p3(1, 2, 1), "chest")
		r := m.join("Anna", l, porch)
		big := func(name string, n int32) {
			m.inside(l, p3(1, 2, 1)).Set(int(n)%27, m.thing(name, n, `"minecraft:max_stack_size":99`))
		}
		big("flint", 99)
		big("clock", 90)
		big("iron_sword", 7)
		for i, n := range []int32{99, 64, 1} {
			r.gives(i, m.thing("compass", n, `"minecraft:max_stack_size":99`))
		}
		for i := range 40 {
			r.uses(p3(1, 2, 1))
			r.shift(i)
			r.left(i % 27)
			r.shift((i * 7) % 60)
			r.clickSlot(i%27, int8(i%9), 2)
			r.left((i * 5) % 27)
			m.ents.DropItem(l, geom.Vec3{X: 1.5, Y: 3, Z: 1.5}, geom.Vec3{}, m.thing("bone", 50, `"minecraft:max_stack_size":99`), 0)
			m.pass(3)
		}
	}})
}

// Boxes and bundles that are destroyed on the ground leave what is in them once, whatever hits them at the same time.
func TestBoxesOnTheGround(t *testing.T) {
	scripts := map[string]func(*manor){}
	for _, name := range []string{"shulker_box", "bundle"} {
		for what, do := range map[string]func(m *manor, e *entity.Entity){
			"lava":   func(m *manor, e *entity.Entity) { m.blocks.Set(m.lands[0], p3(4, 1, 4), m.state("lava"), false) },
			"cactus": func(m *manor, e *entity.Entity) { m.blocks.Set(m.lands[0], p3(4, 1, 4), m.state("cactus"), false) },
			"two blows": func(m *manor, e *entity.Entity) {
				m.ents.Hurt(e, m.ents.Damage("minecraft:explosion"), 20)
				m.ents.Hurt(e, m.ents.Damage("minecraft:explosion"), 20)
			},
			"in a portal": func(m *manor, e *entity.Entity) {
				m.leaves = append(m.leaves, func() { m.goes(e, m.lands[1], e.Body.Pos) })
				m.ents.Hurt(e, m.ents.Damage("minecraft:explosion"), 20)
			},
		} {
			scripts[name+" "+what] = func(m *manor) {
				inner, more := m.thing("netherite_ingot", 40), ""
				if name == "bundle" {
					more = `"minecraft:bundle_contents":[` + m.saved(inner) + `]`
				} else {
					more = `"minecraft:container":[{slot:3,item:` + m.saved(inner) + `}]`
				}
				st := m.stack(fmt.Sprintf(`{id:"minecraft:%s",count:1,components:{%s}}`, name, more))
				e := m.ents.DropItem(m.lands[0], geom.Vec3{X: 4.5, Y: 1.2, Z: 4.5}, geom.Vec3{}, st, 0)
				m.pass(1)
				do(m, e)
				m.pass(30)
				if left := len(m.all(m.lands[0], "item")) + len(m.all(m.lands[1], "item")); left == 0 {
					m.t.Error("nothing is left")
				}
			}
		}
	}
	inManor(t, scripts)
}

// A chunk with more text in it than a region file has room for at one place comes back whole.
func TestManyBooksComeBack(t *testing.T) {
	inManor(t, map[string]func(*manor){"": func(m *manor) {
		l, at, r := m.lands[0], p3(20, 1, 20), rand.New(rand.NewPCG(1, 1))
		m.put(l, at, "chest")
		for i := range 27 {
			pages := make([]string, 100)
			for n := range pages {
				page := make([]rune, 1000)
				for k := range page {
					page[k] = rune(0x4e00 + r.IntN(20000))
				}
				pages[n] = fmt.Sprintf(`{raw:"%s"}`, string(page))
			}
			m.inside(l, at).Set(i, m.thing("writable_book", 1, `"minecraft:writable_book_content":{pages:[`+strings.Join(pages, ",")+`]}`))
		}
		for range 2 {
			m.unload(l, at.Chunk())
			m.load(l, at.Chunk())
		}
		if m.inside(l, at).Get(26).Empty() {
			m.t.Error("the books are gone")
		}
	}})
}

// Ore that machines work on at the same time is worth the same before and after it.
func TestCraftersTakeWhatTheyUse(t *testing.T) {
	inManor(t, map[string]func(*manor){"two crafters": func(m *manor) {
		l := m.lands[0]
		// A hopper feeds the first crafter, which gives to the second one, which gives to a chest that a hopper empties into the first hopper's chest.
		m.put(l, p3(0, 3, 4), "chest")
		m.put(l, p3(0, 2, 4), "hopper[facing=down]")
		m.put(l, p3(0, 1, 4), "crafter[orientation=east_up]")
		m.put(l, p3(1, 1, 4), "crafter[orientation=east_up]")
		m.put(l, p3(2, 1, 4), "chest")
		m.put(l, p3(1, 2, 4), "hopper[facing=down]")
		m.put(l, p3(0, 0, 4), "hopper[facing=down]")
		a := m.join("Anna", l, geom.Vec3{X: 0.5, Y: 1, Z: 2.5})
		for i := range 20 {
			a.gives(i, m.stack(`{id:"minecraft:iron_nugget",count:64}`))
		}
		a.uses(p3(0, 1, 4))
		for i := range 9 {
			a.left(a.slotOf(i))
			a.left(i)
		}
		for i := range 60 {
			a.left(i % 9)
			m.put(l, p3(0, 1, 3), "redstone_block")
			m.put(l, p3(1, 1, 3), "redstone_block")
			if i%3 > 0 {
				a.left(i % 9)
			}
			m.pass(i % 5)
			if i%3 == 0 {
				a.left(i % 9)
			}
			m.put(l, p3(0, 1, 3), "air")
			m.put(l, p3(1, 1, 3), "air")
			m.pass(4)
			if i%7 == 0 {
				a.shift((i + 3) % 9)
				a.shift(a.slotOf(9 + i%11))
			}
			a.shift(45)
		}
		a.screen.Close(container.ByPlayer)
		m.pass(20)
		if n := m.kind("iron_nugget") + 9*m.kind("iron_ingot") + 81*m.kind("iron_block"); n != 20*64 {
			m.t.Errorf("of %d nuggets there are %d", 20*64, n)
		}
		if m.inside(l, p3(2, 1, 4)).Get(0).Empty() { // the second crafter makes nuggets again
			m.t.Error("nothing was made")
		}
	}})
}

// Food on a campfire is there once, whoever puts it there and however the fire goes.
func TestCampfiresGiveFoodBack(t *testing.T) {
	scripts := map[string]func(*manor){}
	for how, do := range map[string]func(m *manor, at geom.BlockPos){
		"broken":   func(m *manor, at geom.BlockPos) { m.blocks.BreakAt(m.lands[0], at, true, nil) },
		"unloaded": func(m *manor, at geom.BlockPos) { m.unload(m.lands[0], at.Chunk()); m.load(m.lands[0], at.Chunk()) },
		"water":    func(m *manor, at geom.BlockPos) { m.put(m.lands[0], p3(1, 2, 1), "water") },
		"piston": func(m *manor, at geom.BlockPos) {
			m.put(m.lands[0], p3(0, 1, 1), "piston[facing=east]")
			m.put(m.lands[0], p3(-1, 1, 1), "redstone_block")
		},
		"done": func(m *manor, at geom.BlockPos) { m.pass(620) },
	} {
		scripts[how] = func(m *manor) {
			l, at := m.lands[0], p3(1, 1, 1)
			m.put(l, at, "campfire[lit=true]")
			for i := range 3 {
				m.join(fmt.Sprint("P", i), l, porch).gives(0, m.stack(`{id:"minecraft:beef",count:2}`))
			}
			for range 3 {
				for _, r := range m.people {
					r.uses(at)
				}
			}
			m.pass(3)
			do(m, at)
			m.pass(5)
			if n := m.kind("beef") + m.kind("cooked_beef"); n != 6 {
				m.t.Errorf("of 6 there are %d", n)
			}
		}
	}
	inManor(t, scripts)
}

// What a dispenser throws, puts on and sets up is no longer in it.
func TestDispensersGiveAway(t *testing.T) {
	scripts := map[string]func(*manor){}
	for _, name := range []string{"iron_helmet", "shield", "elytra", "armor_stand", "shulker_box", "oak_chest_boat", "chest_minecart", "trident", "iron_sword", "carved_pumpkin", "saddle", "item_frame"} {
		scripts[name] = func(m *manor) {
			l := m.lands[0]
			m.put(l, p3(1, 1, 1), "dispenser[facing=east]")
			m.put(l, p3(1, 1, 2), "dispenser[facing=north]")
			if name == "chest_minecart" {
				m.put(l, p3(2, 1, 1), "rail")
			}
			m.join("Anna", l, geom.Vec3{X: 2.5, Y: 1, Z: 1.5})
			m.summon(l, geom.Vec3{X: 2.5, Y: 1, Z: 1.5}, `{id:"minecraft:armor_stand"}`)
			m.summon(l, geom.Vec3{X: 2.5, Y: 1, Z: 1.5}, `{id:"minecraft:donkey",Tame:1b}`)
			for i := range 9 {
				m.inside(l, p3(1, 1, 1)).Set(i, m.stack(fmt.Sprintf(`{id:"minecraft:%s",count:1}`, name)))
			}
			for range 12 {
				m.put(l, p3(0, 1, 1), "redstone_block")
				m.pass(5)
				m.put(l, p3(0, 1, 1), "air")
				m.pass(3)
			}
			n := m.kind(name)
			for _, e := range []string{"armor_stand", "oak_chest_boat", "chest_minecart", "item_frame"} {
				if e == name {
					n += int64(len(m.all(l, e)))
				}
			}
			if name == "armor_stand" {
				n--
			}
			if name == "shulker_box" {
				for c := range int32(9) {
					if m.name(l, p3(c, 1, 1)) == name {
						n++
					}
				}
			}
			if n != 9 {
				m.t.Errorf("of 9 there are %d", n)
			}
		}
	}
	inManor(t, scripts)
}

// A piston that pulls away what a frame hangs on drops the frame and its picture once.
func TestFramesLoseTheirWallOnce(t *testing.T) {
	scripts := map[string]func(*manor){}
	for _, kind := range []string{"item_frame", "glow_item_frame", "painting"} {
		for wait := range 4 {
			scripts[fmt.Sprint(kind, wait)] = func(m *manor) {
				l := m.lands[0]
				m.put(l, p3(1, 1, 4), "sticky_piston[facing=north]")
				m.put(l, p3(1, 1, 5), "redstone_block")
				m.put(l, p3(1, 1, 2), "stone")
				m.pass(6)
				text := fmt.Sprintf(`{id:"minecraft:%s",Facing:2b,facing:2b,block_pos:[I;1,1,1],variant:"minecraft:kebab"`, kind)
				if kind != "painting" {
					text += fmt.Sprintf(`,Item:%s`, m.saved(m.thing("diamond", 1)))
				}
				e := m.summon(l, geom.Vec3{X: 1.5, Y: 1.5, Z: 1.97}, text+"}")
				r := m.join("Anna", l, porch)
				m.put(l, p3(1, 1, 5), "air")
				m.pass(wait)
				m.ents.Attack(r.Player, e)
				m.put(l, p3(1, 1, 5), "redstone_block")
				m.pass(2)
				m.ents.Attack(r.Player, e)
				m.pass(120)
				if n := m.kind(kind) + int64(len(m.all(l, kind))); n != 1 {
					m.t.Errorf("there are %d", n)
				}
			}
		}
	}
	inManor(t, scripts)
}

// Whatever somebody builds and however it goes again, one item does not become two.
func TestNothingThatIsBuiltLeavesTwo(t *testing.T) {
	scripts := map[string]func(*manor){}
	for _, cause := range []string{"by hand", "by the other half", "by many hands", "without its ground", "by a piston", "by two pistons", "by a piston from below", "by a piston that takes its ground", "by slime that takes it along", "by stone that comes beside it", "by stone that comes above it", "by water", "by a blast", "with its chunk"} {
		scripts[cause] = func(m *manor) { m.builds(cause) }
	}
	inManor(t, scripts)
}

// builds puts everything that is a block somewhere, lets one thing happen to it, and counts what is left.
func (m *manor) builds(cause string) {
	l, at := m.lands[0], p3(8, 1, 8)
	up, west, down := block.Next(at, geom.Up), block.Next(at, geom.West), block.Next(at, geom.Down)
	r := m.join("Anna", l, geom.Vec3{X: 6.5, Y: 1, Z: 5.5})
	r.Invulnerable = true
	causes := map[string]func(){
		"by hand": func() { m.blocks.BreakAt(l, at, true, r.Entity) },
		"by the other half": func() {
			m.blocks.BreakAt(l, up, true, r.Entity)
			m.blocks.BreakAt(l, p3(8, 1, 9), true, r.Entity)
			m.blocks.BreakAt(l, p3(8, 1, 7), true, r.Entity)
		},
		"by many hands": func() {
			for _, p := range []geom.BlockPos{at, up, p3(8, 1, 9), at, up} {
				m.blocks.BreakAt(l, p, true, r.Entity)
			}
		},
		"without its ground": func() {
			for _, p := range []geom.BlockPos{down, p3(8, 1, 7), up} {
				m.blocks.Set(l, p, m.state("air"), true)
			}
		},
		"by a piston": func() {
			m.put(l, west, "piston[facing=east]")
			m.put(l, block.Next(west, geom.West), "redstone_block")
			m.pass(6)
		},
		"by two pistons": func() {
			m.put(l, west, "sticky_piston[facing=east]")
			m.put(l, block.Next(up, geom.West), "sticky_piston[facing=east]")
			for range 3 {
				m.put(l, block.Next(west, geom.West), "redstone_block")
				m.put(l, block.Next(block.Next(up, geom.West), geom.West), "redstone_block")
				m.pass(2)
				m.put(l, block.Next(west, geom.West), "air")
				m.put(l, block.Next(block.Next(up, geom.West), geom.West), "air")
				m.pass(4)
			}
		},
		"by a piston from below": func() {
			m.put(l, down, "piston[facing=up]")
			m.put(l, p3(7, 0, 8), "redstone_block")
			m.pass(6)
			m.put(l, p3(7, 0, 8), "stone")
			m.pass(4)
		},
		"by water":       func() { m.put(l, block.Next(up, geom.Up), "water"); m.put(l, p3(8, 1, 10), "water"); m.pass(40) },
		"by a blast":     func() { m.blocks.Explode(l, blocks.Explosion{At: block.Middle(at), Power: 4}) },
		"with its chunk": func() { m.unload(l, at.Chunk()); m.load(l, at.Chunk()); m.blocks.BreakAt(l, at, true, nil) },
	}
	pumps := func(piston geom.BlockPos) { // whose power comes from behind
		back := block.Next(piston, geom.West)
		m.put(l, piston, "sticky_piston[facing=east]")
		for range 3 {
			m.put(l, back, "redstone_block")
			m.pass(4)
			m.put(l, back, "air")
			m.pass(4)
		}
	}
	causes["by a piston that takes its ground"] = func() {
		m.put(l, p3(9, 0, 8), "air")
		pumps(p3(7, 0, 8))
	}
	causes["by slime that takes it along"] = func() {
		m.blocks.Set(l, down, m.state("slime_block"), false)
		m.put(l, p3(9, 0, 8), "air")
		pumps(p3(7, 0, 8))
	}
	causes["by stone that comes beside it"] = func() {
		m.put(l, p3(6, 1, 8), "stone")
		pumps(p3(5, 1, 8))
	}
	causes["by stone that comes above it"] = func() {
		m.put(l, p3(7, 2, 8), "stone")
		pumps(p3(6, 2, 8))
	}
	standing := func(name string) (n int) {
		for x := int32(3); x < 14; x++ {
			for y := range int32(5) {
				for z := int32(3); z < 14; z++ {
					if m.name(l, p3(x, y, z)) == name {
						n++
					}
				}
			}
		}
		return n
	}
	tidy := func() {
		for x := int32(3); x < 14; x++ {
			for y := int32(4); y >= 0; y-- {
				for z := int32(3); z < 14; z++ {
					s := "air"
					if y == 0 {
						s = "dirt"
					}
					m.blocks.Set(l, p3(x, y, z), m.state(s), false)
				}
			}
		}
		for _, e := range slices.Collect(l.Ents.(*entity.Index).All()) {
			if !isPlayer(e) {
				m.ents.Dismiss(e)
			}
		}
		m.pass(1)
		r.inv.Clear()
		m.ents.Move(r.Entity, entities.Place{Level: l, Pos: geom.Vec3{X: 6.5, Y: 1, Z: 5.5}})
	}
	ground := func(name string) func() {
		return func() { m.blocks.Set(l, down, m.state(name), false); r.uses(down) }
	}
	ways := []func(){
		ground("dirt"), ground("farmland"), ground("soul_sand"), ground("end_stone"), ground("jungle_log"),
		func() { m.blocks.Set(l, p3(8, 0, 9), m.state("water"), false); ground("sand")() },
		func() { m.blocks.Set(l, at, m.state("water"), false); ground("sand")() },
		func() { m.blocks.Set(l, p3(8, 1, 7), m.state("jungle_log"), false); r.clicks(p3(8, 1, 7), geom.South) },
		func() { m.blocks.Set(l, up, m.state("stone"), false); r.clicks(up, geom.Down) },
	}
	placed := 0
items:
	for i := range m.d.Items {
		full := m.d.Items[i].Key
		name := strings.TrimPrefix(string(full), "minecraft:")
		if m.d.ID("minecraft:block", full) < 0 && !strings.HasSuffix(name, "seeds") || name == "dirt" || name == "stone" {
			continue
		}
		for _, way := range ways {
			tidy()
			r.inv.Set(0, item.Stack{Item: m.d.ID("minecraft:item", full), Count: 1})
			way()
			built := m.name(l, at)
			if built == "air" || built == "water" || !r.inv.Get(0).Empty() {
				continue
			}
			placed++
			before := standing(built)
			causes[cause]()
			m.pass(3)
			if n := m.kind(name); n > 1 && !strings.HasSuffix(built, "_stem") { // which may give three seeds
				m.t.Errorf("there are %d %s", n, name)
			} else if after := standing(built); n == 1 && after >= before {
				m.t.Errorf("%s fell, and %d of %d %s still stand", name, after, before, built)
			}
			continue items
		}
	}
	if tidy(); placed < 900 {
		m.t.Errorf("only %d blocks can be built", placed)
	}
}
