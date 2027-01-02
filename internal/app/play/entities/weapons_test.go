package entities

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// testSpells enchants everything with a custom name in the same way.
type testSpells struct{ noSpells }

func (testSpells) Change(q loot.Quantity, slot string, st item.Stack, v float32, _ *loot.Context) float32 {
	if st.Patch == nil || q == loot.Protection && slot == "mainhand" {
		return v
	}
	switch q {
	case loot.DamageDealt:
		return v + 3
	case loot.Knockback:
		return v + 2
	case loot.Protection:
		return v + 10
	case loot.Ammunition:
		return 0
	}
	return v
}

func (testSpells) After(dst []loot.Deed, by loot.Side, _ string, st item.Stack, _ *loot.Context) []loot.Deed {
	if st.Patch != nil && by == loot.Attacker {
		dst = append(dst, loot.Deed{Kind: loot.Ignites, To: loot.Victim, Amount: 4})
	}
	return dst
}

func (testSpells) Launched(dst []loot.Deed, _ item.Stack, _ *loot.Context) []loot.Deed {
	return append(dst, loot.Deed{Kind: loot.Ignites, Amount: 5})
}

// enchanted gives an item what testSpells wants to see.
func (b *lab) enchanted(name string) item.Stack {
	return b.env.Items.With(b.stack(name, 1), b.data.ID(components, "minecraft:custom_name"), "Sting")
}

func (b *lab) used() (n int32) {
	n, *b.env.Items.(testItems).used = *b.env.Items.(testItems).used, 0
	return n
}

func TestEnchantedWeapons(t *testing.T) {
	b := newMeadow(t, func(e *Env) { e.Spells = testSpells{} })
	b.mindless("horse")
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	b.Look(p.Entity, geom.Rot{Yaw: 180})
	e, m := b.put("horse", 0.5, 64, 0.5)
	_, n := b.put("horse", 1.9, 64, 0.5)
	m.Still, n.Still = true, true
	p.Inventory.Set(p.Held, b.enchanted("iron_sword"))
	p.wear(b.Entities)
	p.swung = 100
	b.Attack(p, e)
	equal(t, "health of the victim and its neighbour", [2]float32{m.Health, n.Health}, [2]float32{53 - 1 - 3, 53 - 1 - 3})
	equal(t, "burns", m.Fire > 0, true)
	if v := e.Body.Vel; v.Z > -0.6 {
		t.Errorf("pushed with %v", v)
	}
	equal(t, "uses of the sword", b.used(), 1)

	z, y := b.put("zombie", 0.5, 64, 4.5)
	b.dress(z, &y.Living, func(slot uint8) item.Stack {
		if slot == MainHand {
			return b.enchanted("iron_shovel")
		}
		return item.Stack{}
	})
	b.until("the zombie hits", 200, func() bool { return p.Health < 20 })
	near(t, "damage of its shovel", float64(20-p.Health), 3+3)
	b.exit(z, entity.Discarded)

	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 20.5}})
	p.Inventory.Set(p.Held, b.enchanted("bow"))
	p.Inventory.Set(5, b.stack("arrow", 3))
	b.used()
	equal(t, "shoots", b.ShootBow(p, false, 40), true)
	arrow := b.of("arrow")[0].Logic.(*Projectile)
	equal(t, "arrow", [4]any{arrow.Damage, arrow.Pickup, arrow.Fire, p.Inventory.Get(5).Count}, [4]any{2.0, CreativeOnly, int32(100), int32(3)})
	equal(t, "uses of the bow", b.used(), 1)
	b.hold(p, "stone", 1)
	p.Inventory.Set(inventorySlots[OffHand], b.stack("bow", 1))
	equal(t, "shoots with the other hand", b.ShootBow(p, true, 40), true)
}

func TestArrowsPush(t *testing.T) {
	b := newMeadow(t, func(e *Env) { e.Spells = testSpells{} })
	p, c := b.join("Anna", 0.5, 64, 9.5)
	q, _ := b.join("Bela", 4.5, 64, 9.5)
	shoot := func(z float64) {
		b.Shoot(b.level, Shot{Kind: b.known.arrow, By: p.Entity, At: geom.Vec3{X: 0.5, Y: 65, Z: z}, Way: geom.Vec3{X: 1}, Force: 2, Weapon: b.enchanted("bow")})
		b.pass(5)
	}
	shoot(9.5)
	equal(t, "Bela is hurt", q.Health < 20, true)
	if x, ok := last[*out.Event](c.got); !ok || x.Code != eventArrowHit {
		t.Error("Anna does not hear that she hit Bela")
	}
	cow, _ := b.put("cow", 4.5, 64, 0.5)
	shoot(0.5)
	if cow.Body.Pos.X < 5.5 {
		t.Errorf("the arrow pushed the cow to %v", cow.Body.Pos)
	}
}

func TestBurningZombiesKindle(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.rules.difficulty = hard
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, x := range []struct {
			kind string
			held item.Stack
			want bool
		}{
			{"zombie", item.Stack{}, true}, {"husk", item.Stack{}, true}, {"zombie_villager", item.Stack{}, true}, {"drowned", item.Stack{}, true},
			{"zombie", b.stack("iron_sword", 1), false}, {"drowned", b.stack("iron_sword", 1), false},
		} {
			e, m := b.put(x.kind, 1.5, 64, 0.5)
			m.Gear[MainHand], m.Fire = x.held, 1000
			p.Fire = 0
			for range 200 {
				b.SetHealth(p.Entity, 20)
				p.pause = 0
				hits(b.Entities, e, m, &deed{other: p.ID})
			}
			equal(t, x.kind+" with "+string(b.data.Items[x.held.Item].Key)+" kindles", p.Fire > 0, x.want)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestBurningMobsLookForWater(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Fill(3, 63, -3, 4, 63, 3, "water")
	_, m := b.put("cow", 0.5, 64, 0.5)
	m.SetBase(b.known.maxHealth, 1000)
	m.Health = 1000
	b.Ignite(b.of("cow")[0], 4000)
	b.until("the water puts it out", 400, func() bool { return m.Fire <= 0 })
}

func TestSkeletonsLeaveTheSun(t *testing.T) {
	sky := &testSky{}
	b := newMeadow(t, func(e *Env) { e.Sky = sky })
	b.sunlight()
	b.blocks.Fill(4, 67, -6, 12, 67, 6, "stone")
	b.soil(20)
	b.sunlight()
	e, m := b.put("skeleton", 0.5, 64, 0.5)
	m.Stays = true
	m.SetBase(b.known.maxHealth, 1000)
	m.Health = 1000
	b.until("it finds shade", 2000, func() bool { return e.Body.Pos.X > 4.5 })
}

// TestSkeletonsStayInTheShade has the first nine blocks of a chunk in the shade, with beings that could reach somebody in the open.
func TestSkeletonsStayInTheShade(t *testing.T) {
	var half world.Levels
	for i := range 4096 {
		if half.Set(i, 15); i&15 <= 8 {
			half.Set(i, 10)
		}
	}
	for _, version := range versions {
		sky := &testSky{}
		b := newPackLab(t, version, sky)
		b.join("Anna", 1.5, 64, 30.5)
		c := b.blocks.Column(geom.ChunkPos{})
		for i := range c.Sec {
			if err := c.SetLevels(world.Sky, i, &half); err != nil {
				t.Fatal(err)
			}
		}
		for _, c := range []struct {
			kind, head string
			day, goes  bool
		}{
			{"skeleton", "", true, false}, {"stray", "", true, false}, {"bogged", "", true, false}, {"parched", "", true, false}, {"wither_skeleton", "", true, false},
			{"skeleton", "", false, true}, {"wither_skeleton", "", false, true}, {"skeleton", "iron_helmet", true, true},
		} {
			if sky.day, sky.darkness = 6000, 0; !c.day {
				sky.day, sky.darkness = 18000, night
			}
			o, x := b.put("iron_golem", 14.5, 64, 0.5)
			x.Still = true
			e, m := b.put(c.kind, 4.5, 64, 0.5)
			if m.Gear[MainHand] = b.stack("iron_sword", 1); c.head != "" {
				m.Gear[Head] = b.stack(c.head, 1)
			}
			far := 0.0
			for range 300 {
				b.pass(1)
				far = max(far, e.Body.Pos.X)
			}
			if goes := far > 9.5; goes != c.goes || far < 8 {
				t.Errorf("%s: a %s with %q on its head, by day %v: comes as far as %.2f", version, c.kind, c.head, c.day, far)
			}
			b.exit(e, entity.Discarded)
			b.exit(o, entity.Discarded)
		}
	}
}

func TestEndermenJump(t *testing.T) {
	sky := &testSky{}
	b := newMeadow(t, func(e *Env) { e.Sky = sky })
	b.sunlight()
	e, m := b.put("enderman", 0.5, 64, 0.5)
	m.Stays, m.Still = true, false
	e.Age = 600
	from := e.Body.Pos
	b.until("it leaves the day", 1000, func() bool { return flat(e, &entity.Entity{Body: entity.Body{Pos: from}}) > 4 })
	sky.darkness = night
	p, _ := b.join("Anna", 40.5, 64, 0.5)
	b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: -10.5, Y: 64, Z: 0.5}})
	m.mind.target = p.ID
	b.Look(p.Entity, geom.Rot{Yaw: -90})
	b.until("it jumps closer", 200, func() bool { m.mind.target = p.ID; return e.Body.Pos.X > -4 })
}

func (b *lab) state(name string) registry.State {
	s, err := b.data.ParseState(name)
	if err != nil {
		b.t.Fatal(err)
	}
	return s
}

func TestCarriedBlocks(t *testing.T) {
	b := newMeadow(t, nil)
	rail := b.state("rail[shape=east_west]")
	for _, version := range []int32{shortStates - 1, shortStates} {
		b.data.Version.Data = version
		for _, state := range []registry.State{rail, b.data.BlockOf(rail).Default, b.state("dirt")} {
			e, m := b.put("enderman", 0.5, 64, 0.5)
			m.Nature.(*Enderman).Carries = state
			again, err := b.Load(b.Save(e))
			if err != nil {
				t.Fatal(err)
			}
			equal(t, "carried block", again.Logic.(*Mob).Nature.(*Enderman).Carries, state)
		}
	}
	e, m := b.put("enderman", 0.5, 64, 0.5)
	x := m.Nature.(*Enderman)
	for _, saved := range []string{"minecraft:dirt", "test:nothing"} {
		e.Extra.Put("carriedBlockState", saved)
		x.Carries = 0
		x.load(b.Entities, e, e.Extra)
		if again, _ := b.Save(e).Get("carriedBlockState"); again == nil {
			t.Errorf("%s is lost", saved)
		}
	}
	e.Extra.Put("carriedBlockState", "minecraft:dirt")
	if _, ok := b.Save(e).Get("carriedBlockState"); ok {
		t.Error("an enderman still has the block it put down")
	}
	equal(t, "unknown block", b.readState("test:nothing"), registry.State(0))
	equal(t, "no block", b.readState(int8(3)), registry.State(0))
}

func TestFurnaceCarts(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Fill(-40, 64, 0, 40, 64, 0, "rail[shape=east_west]")
	cart := b.launch("furnace_minecart", 0.5, 64.0625, 0.5)
	x := cart.Logic.(*Cart)
	x.Fuel, x.Push = 100, geom.Vec3{X: 0.05}
	saved := b.Save(cart)
	b.pass(60)
	fast := cart.Body.Vel.X
	if cart.Body.Pos.X < 5 || fast < 0.1 {
		t.Errorf("the cart is at %v with %v", cart.Body.Pos, cart.Body.Vel)
	}
	b.pass(120)
	if v := cart.Body.Vel.X; v > fast/4 {
		t.Errorf("without fuel it still rolls with %v", v)
	}
	again, err := b.Load(saved)
	if err != nil {
		t.Fatal(err)
	}
	loaded := again.Logic.(*Cart)
	if loaded.Fuel != 100 || math.Abs(loaded.Push.X-0.05) > 1e-9 {
		t.Errorf("loaded with fuel %d and push %v", loaded.Fuel, loaded.Push)
	}
}

func TestColorsOfLambs(t *testing.T) {
	b := newMeadow(t, nil)
	names := b.data.Enums["DyeColor"]
	color := func(name string) uint8 {
		for i, n := range names {
			if n == name {
				return uint8(i)
			}
		}
		t.Fatalf("no color %s", name)
		return 0
	}
	one, _ := b.put("sheep", 0.5, 64, 0.5)
	two, _ := b.put("sheep", 1.5, 64, 0.5)
	child, _ := b.put("sheep", 2.5, 64, 0.5)
	paint := func(e *entity.Entity, name string) { e.Logic.(*Mob).Nature.(*Sheep).Color = color(name) }
	for _, c := range [][3]string{{"RED", "YELLOW", "ORANGE"}, {"YELLOW", "RED", "ORANGE"}, {"WHITE", "WHITE", "WHITE"}, {"BLACK", "WHITE", "GRAY"}} {
		paint(one, c[0])
		paint(two, c[1])
		b.inherit(child, one, two)
		equal(t, c[0]+" and "+c[1], names[child.Logic.(*Mob).Nature.(*Sheep).Color], c[2])
	}
	paint(one, "RED")
	paint(two, "BLACK")
	got := map[string]bool{}
	for range 50 {
		b.inherit(child, one, two)
		got[names[child.Logic.(*Mob).Nature.(*Sheep).Color]] = true
	}
	equal(t, "colors that do not mix", [3]any{len(got), got["RED"], got["BLACK"]}, [3]any{2, true, true})
	for x := range uint8(17) { // the last one is none
		for y := range uint8(17) {
			want, mixes := uint8(0), false
			for _, m := range [][3]string{
				{"RED", "YELLOW", "ORANGE"}, {"BLUE", "WHITE", "LIGHT_BLUE"}, {"BLUE", "GREEN", "CYAN"}, {"BLACK", "WHITE", "GRAY"}, {"GRAY", "WHITE", "LIGHT_GRAY"},
				{"GREEN", "WHITE", "LIME"}, {"RED", "WHITE", "PINK"}, {"PURPLE", "PINK", "MAGENTA"}, {"RED", "BLUE", "PURPLE"},
			} {
				if max(x, y) < 16 && (m[0] == names[x] && m[1] == names[y] || m[0] == names[y] && m[1] == names[x]) {
					want, mixes = color(m[2]), true
				}
			}
			if got, ok := b.mixedDye(x, y); got != want || ok != mixes {
				t.Errorf("colors %d and %d make %d, %v, want %d, %v", x, y, got, ok, want, mixes)
			}
		}
	}
}

// testGround refuses to change the first blocks that mobs want to change.
type testGround struct {
	b        *lab
	refused  int
	measured []geom.BlockPos
}

func (g *testGround) Measured(_ *tick.Level, at geom.BlockPos) { g.measured = append(g.measured, at) }

func (g *testGround) Change(l *tick.Level, at geom.BlockPos, to registry.State) bool {
	if g.refused > 0 {
		g.refused--
		return false
	}
	_, ok := l.Blocks.Set(at, to)
	return ok
}

func TestLambsEatGrass(t *testing.T) {
	ground := &testGround{refused: 3}
	b := newMeadow(t, func(e *Env) { e.Ground = ground })
	b.blocks.Fill(-48, 64, -48, 48, 64, 48, "short_grass")
	_, m := b.put("sheep", 0.5, 64, 0.5)
	m.Growth = -200000
	b.until("the lamb eats and grows", 60000, func() bool { return m.Growth > -200000+grassMeal*perSecond })
	equal(t, "refused", ground.refused, 0)
}

func TestSlimesDeepBelow(t *testing.T) {
	b := newMeadow(t, nil)
	b.SetWorldSeed(b.level, 12345)
	b.pass(1)
	w := &b.workers[0]
	w.enter(b.Entities, b.rooms[0])
	var d dice
	appear := func(slimy bool, y int32) (n int) {
		for range 1000 {
			p := geom.ChunkPos{X: int32(d.below(400)), Z: int32(d.below(400))}
			if slimyAt(p) == slimy && w.slimes(&d, geom.BlockPos{X: p.X * 16, Y: y, Z: p.Z * 16}) {
				n++
			}
		}
		return n
	}
	if n := appear(true, 20); n < 3 || n > 30 {
		t.Errorf("%d slimes in a thousand attempts, want about ten", n)
	}
	equal(t, "in other chunks", appear(false, 20), 0)
	equal(t, "too high", appear(true, 60), 0)
	b.rules.difficulty = peaceful
	b.pass(1)
	equal(t, "in peace", appear(true, 20), 0)
}

func slimyAt(p geom.ChunkPos) bool { return slimy(12345, slimeSalt, p.X, p.Z) }

func TestLootSubjects(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	pig, m := b.put("pig", 0.5, 64, 2.5)
	b.Mount(p.Entity, pig)
	about := b.About(p.Entity)
	equal(t, "vehicle", about.Vehicle().Type(), pig.Type)
	equal(t, "vehicle of a pig", b.About(pig).Vehicle() == nil, true)
	world, at, _ := about.(loot.Placed).Place()
	place, ok := world.(loot.Site)
	equal(t, "a world that knows more than blocks", ok, true)
	equal(t, "dimension", place.Dimension(), p.Dim)
	equal(t, "smoke", place.Smokey(blockAt(at)), false)
	equal(t, "place", at, p.Body.Pos)
	b.Dismount(p.Entity)
	flags := map[string]func(on bool){
		"is_on_fire":   func(on bool) { p.Fire = map[bool]int32{true: 9}[on] },
		"is_sneaking":  func(on bool) { b.SetSneaking(p, on) },
		"is_sprinting": func(on bool) { p.SetFlag(b.known.flags, flagSprinting, on) },
		"is_swimming":  func(on bool) { p.SetFlag(b.known.flags, flagSwimming, on) },
		"is_flying":    func(on bool) { p.Abilities.Flying = on },
		"is_on_ground": func(on bool) { p.Body.OnGround = on },
		"is_nonsense":  func(bool) {},
	}
	for name, set := range flags {
		for _, on := range []bool{true, false} {
			set(on)
			equal(t, name, about.Flag(name), on && name != "is_nonsense")
		}
	}
	m.Growth = -5
	equal(t, "a piglet", b.About(pig).Flag("is_baby"), true)
	b.hold(p, "stone", 2)
	equal(t, "hand", about.Equipment("mainhand"), b.stack("stone", 2))
	equal(t, "no hand", about.Equipment("tail"), item.Stack{})
	equal(t, "hand of an item", b.About(b.drop("stone", 1, 0, 70, 0)).Equipment("mainhand"), item.Stack{})
}

// TestVariantsForLoot: conditions name what files have as numbers, and find it wherever a being keeps it.
func TestVariantsForLoot(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			cases := []struct{ kind, data, part, want string }{
				{"painting", `{variant:"minecraft:aztec",facing:2b}`, "painting/variant", "minecraft:aztec"}, {"painting", `{variant:"minecraft:aztec",facing:2b}`, "cushion/color", "<nil>"},
				{"parrot", "{Variant:4}", "parrot/variant", "gray"}, {"axolotl", "{Variant:4}", "axolotl/variant", "blue"}, {"axolotl", "{}", "axolotl/variant", "lucy"},
				{"horse", "{Variant:258}", "horse/variant", "chestnut"}, {"llama", "{Variant:3}", "llama/variant", "gray"}, {"rabbit", "{RabbitType:99}", "rabbit/variant", "evil"},
				{"fox", `{Type:"snow"}`, "fox/variant", "snow"}, {"mooshroom", `{Type:"brown"}`, "mooshroom/variant", "brown"}, {"tropical_fish", "{Variant:65536}", "tropical_fish/base_color", "orange"},
				{"cat", `{variant:"minecraft:tabby"}`, "cat/variant", "minecraft:tabby"}, {"cat", "{CollarColor:3b}", "cat/collar", "light_blue"}, {"sheep", "{Color:14b}", "sheep/color", "red"},
				{"frog", "{}", "frog/variant", "minecraft:temperate"}, {"wolf", `{variant:"minecraft:ashen"}`, "cat/variant", "<nil>"}, {"horse", "{Variant:2}", "llama/variant", "<nil>"},
			}
			for _, usual := range []string{"parrot red_blue", "rabbit brown", "mooshroom red", "horse white", "llama creamy", "cow minecraft:temperate", "pig minecraft:temperate", "cat minecraft:black", "wolf minecraft:pale"} {
				kind, look, _ := strings.Cut(usual, " ")
				cases = append(cases, struct{ kind, data, part, want string }{kind, "{}", kind + "/variant", look})
			}
			voice := "<nil>"
			if b.data.Version.Protocol >= protocol26_1 {
				voice = "minecraft:classic"
			}
			cases = append(cases, struct{ kind, data, part, want string }{"wolf", "{}", "wolf/sound_variant", "minecraft:classic"})
			for _, kind := range []string{"cow", "pig", "chicken", "cat"} {
				cases = append(cases, struct{ kind, data, part, want string }{kind, "{}", kind + "/sound_variant", voice})
			}
			cases = append(cases, []struct{ kind, data, part, want string }{
				{"parrot", "{Variant:9}", "parrot/variant", "gray"}, {"parrot", "{Variant:-1}", "parrot/variant", "red_blue"}, {"llama", "{Variant:7}", "llama/variant", "gray"},
				{"axolotl", "{Variant:9}", "axolotl/variant", "lucy"}, {"axolotl", "{Variant:257}", "axolotl/variant", "lucy"}, {"rabbit", "{RabbitType:9}", "rabbit/variant", "brown"},
				{"horse", "{Variant:9}", "horse/variant", "chestnut"}, {"trader_llama", "{Variant:3}", "llama/variant", "gray"}, {"zombie_villager", `{VillagerData:{type:"minecraft:desert"}}`, "villager/variant", "minecraft:desert"},
				{"sheep", "{Color:14b}", "shulker/color", "<nil>"}, {"shulker", "{Color:16b}", "shulker/color", "<nil>"}, {"shulker", "{Color:0b}", "shulker/color", "white"},
				{"pig", "{}", "custom_data", "{}"}, {"pig", "{data:{a:1}}", "custom_data", "{a:1}"}, {"armor_stand", "{}", "custom_data", "{}"}, {"area_effect_cloud", "{}", "potion_contents", "{}"}, {"pig", "{}", "potion_contents", "<nil>"},
				{"mannequin", "{}", "profile", "{}"}, {"mannequin", `{profile:"Eve"}`, "profile", `{name:"Eve"}`}, {"pig", "{}", "profile", "<nil>"},
			}...)
			if b.Types.ID("minecraft:sulfur_cube") != registry.None {
				cases = append(cases, []struct{ kind, data, part, want string }{{"sulfur_cube", "{}", "sulfur_cube_content", "<nil>"},
					{"sulfur_cube", `{equipment:{body:{id:"minecraft:stone",count:1}}}`, "sulfur_cube_content", `{id:"minecraft:stone",count:1}`}}...)
			}
			if b.Types.ID("minecraft:cushion") != registry.None {
				cases = append(cases, []struct{ kind, data, part, want string }{{"cushion", `{color:"red"}`, "cushion/color", "red"}, {"cushion", "{}", "cushion/color", "white"}}...)
			}
			for _, c := range cases {
				saved, err := nbt.Parse(c.data)
				if err != nil {
					t.Fatal(err)
				}
				e, err := b.Load(saved.(*nbt.Compound).Put("id", "minecraft:"+c.kind).Put("Pos", doubles(geom.Vec3{Y: 64})))
				if err != nil {
					t.Fatal(err)
				}
				got := b.About(e).Component(key.MC(c.part))
				if part, ok := got.(*nbt.Compound); ok {
					got = nbt.Format(part)
				}
				equal(t, c.kind+c.data+" "+c.part, fmt.Sprint(got), c.want)
			}
		})
	}
}

// TestNumbersOfVariantsAreSettled: what no variant has becomes the number of the one that counts for it, except for horses.
func TestNumbersOfVariantsAreSettled(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	for _, c := range []struct {
		kind, name string
		said, want int32
	}{
		{"parrot", "Variant", 9, 4}, {"parrot", "Variant", -1, 0}, {"parrot", "Variant", 3, 3}, {"llama", "Variant", 7, 3}, {"llama", "Variant", -3, 0}, {"trader_llama", "Variant", 7, 3},
		{"axolotl", "Variant", 9, 0}, {"axolotl", "Variant", 257, 0}, {"rabbit", "RabbitType", 9, 0}, {"rabbit", "RabbitType", -1, 0}, {"rabbit", "RabbitType", 99, 99}, {"horse", "Variant", 9, 9}, {"horse", "Variant", -1, -1},
	} {
		e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:"+c.kind).Put("Pos", doubles(geom.Vec3{Y: 64})).Put(c.name, c.said))
		if err != nil {
			t.Fatal(err)
		}
		got, _ := b.Describe(e).Int32(c.name)
		equal(t, fmt.Sprint(c.kind, " ", c.said), got, c.want)
	}
}

func (g *testGround) Form(l *tick.Level, at geom.BlockPos, to registry.State, _ *entity.Entity, _ key.Key) bool {
	return g.Change(l, at, to)
}
