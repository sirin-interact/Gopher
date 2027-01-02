package entities

import (
	"fmt"
	"math"
	"reflect"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// newSpellLab is a meadow where the enchantments of a version work.
func newSpellLab(t *testing.T, version string) (*lab, *bang) {
	b := newPackLab(t, version, &testSky{})
	tables := b.env.Loot.(*loot.Tables)
	tables.Server = pace{nil, b}
	spells, err := tables.Spells()
	if err != nil {
		t.Fatal(err)
	}
	blasts := &bang{lab: b}
	b.env.Spells, b.env.Blasts, b.env.Ground = spells, blasts, &testGround{b: b}
	return b, blasts
}

// pace knows how fast everybody is, and nothing else.
type pace struct {
	loot.Server
	*lab
}

func (x pace) About(e *entity.Entity) loot.Entity { return x.lab.About(e) }
func (x pace) Speed(e *entity.Entity) (geom.Vec3, float64) {
	if l := LivingOf(e); l != nil {
		return x.flow(e), l.Fallen
	}
	return e.Body.Vel, 0
}

func (b *lab) spelled(name, spell string, level int32) item.Stack {
	b.t.Helper()
	return b.spelledWith(name, map[string]int32{spell: level})
}

func (b *lab) spelledWith(name string, spells map[string]int32) item.Stack {
	b.t.Helper()
	table, err := enchant.Load(b.env.Items.(*item.Catalog))
	if err != nil {
		b.t.Fatal(err)
	}
	var list []enchant.Level
	for spell, level := range spells {
		id := b.data.ID(enchant.Registry, key.MC(spell))
		if id == registry.None {
			b.t.Fatalf("no enchantment %s", spell)
		}
		list = append(list, enchant.Level{ID: id, Level: level})
	}
	return table.With(b.stack(name, 1), list)
}

func (b *lab) blockAt(x, y, z int32) key.Key {
	s, _ := b.blocks.Get(geom.BlockPos{X: x, Y: y, Z: z})
	return b.data.BlockOf(s).Key
}

func TestBootsThatWorkByThemselves(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			feet := inventorySlots[Feet]
			p.Inventory.Set(feet, b.spelled("iron_boots", "frost_walker", 2))
			b.blocks.Fill(1, 63, -8, 20, 63, 8, "water")
			b.pass(1)
			if got := b.blockAt(3, 63, 0); got != "minecraft:frosted_ice" {
				t.Errorf("the water is %s", got)
			}
			equal(t, "water far away", b.blockAt(4, 63, 0), key.Key("minecraft:water"))
			b.Hurt(p.Entity, b.Damage(hotFloor), 1)
			equal(t, "health on magma", p.Health, float32(20))

			plain := p.Value(b.known.speed)
			b.blocks.Fill(-8, 63, -1, -1, 63, 1, "soul_sand")
			boots := b.spelled("iron_boots", "soul_speed", 3)
			p.Inventory.Set(feet, boots)
			b.Move(p.Entity, at(b, -3.5, 64, 0.5))
			p.Body.OnGround, p.Next.OnGround = true, true
			b.pass(2)
			near(t, "speed on soul sand", p.Value(b.known.speed), plain+0.0405+2*0.0105)
			b.Move(p.Entity, at(b, -20.5, 64, 0.5))
			p.Body.OnGround, p.Next.OnGround = true, true
			b.pass(1)
			near(t, "speed on grass", p.Value(b.known.speed), plain)
			b.Move(p.Entity, at(b, -3.5, 64, 0.5))
			b.pass(1)
			p.Inventory.Set(feet, item.Stack{})
			b.pass(1)
			near(t, "speed without boots", p.Value(b.known.speed), plain)

			p.Inventory.Set(inventorySlots[Chest], b.spelled("iron_chestplate", "fire_protection", 4))
			b.pass(1)
			b.Ignite(p.Entity, 100)
			equal(t, "ticks in flames", p.Fire, int32(40))
		})
	}
}

// groundedSpells count how often the boots of a mob ask, and how often it stands on the ground then.
type groundedSpells struct {
	noSpells
	all, ground *int
}

func (groundedSpells) Lives(slot string, _ item.Stack) (moves, ticks bool) {
	return slot == "feet", false
}

func (x groundedSpells) Moved(dst []loot.Deed, _ string, _ item.Stack, c *loot.Context, _ []loot.Active) ([]loot.Deed, []loot.Active) {
	*x.all++
	if c.This.Flag("is_on_ground") {
		*x.ground++
	}
	return dst, nil
}

// TestWhenBootsOfMobsAsk has what a zombie did on the official 1.21.11 and 26.4.1, tick by tick.
func TestWhenBootsOfMobsAsk(t *testing.T) {
	all, ground := 0, 0
	b := newMeadow(t, func(e *Env) { e.Spells = groundedSpells{all: &all, ground: &ground} })
	e, m := b.put("zombie", 8.5, 64, 0.5)
	m.SetBase(b.known.speed, 0)
	b.equip(e, m, Feet, b.enchanted("iron_boots"))
	for _, c := range []struct {
		about string
		d     geom.Vec3
		want  [][2]int // calls so far after each tick, all of them and those on the ground
	}{
		{"born", geom.Vec3{}, [][2]int{{2, 0}, {2, 0}, {2, 0}}},
		{"in the same block", geom.Vec3{X: 0.3}, [][2]int{{2, 0}, {2, 0}, {2, 0}}},
		{"next block", geom.Vec3{X: 1}, [][2]int{{3, 1}, {3, 1}, {3, 1}}},
		{"a little up", geom.Vec3{Y: 0.4}, [][2]int{{3, 1}, {3, 1}, {3, 1}, {4, 2}, {4, 2}}},
		{"up", geom.Vec3{Y: 2}, [][2]int{{5, 3}, {5, 3}, {6, 3}, {6, 3}, {6, 3}, {6, 3}, {7, 3}, {8, 4}, {8, 4}}},
	} {
		b.Move(e, Place{Level: b.level, Pos: plus(e.Body.Pos, c.d)})
		b.SetVelocity(e, geom.Vec3{})
		for i, want := range c.want {
			b.pass(1)
			equal(t, fmt.Sprintf("%s, tick %d", c.about, i+1), [2]int{all, ground}, want)
		}
	}
	for _, c := range []struct {
		about string
		data  *nbt.Compound
		want  [2]int
	}{
		{"new data", b.Save(e).PutBool("Silent", true), [2]int{8, 4}},
		{"new data with other boots", b.Save(e).Put("equipment", nbt.NewCompound().Put("feet", b.env.Items.Encode(b.enchanted("leather_boots")))), [2]int{9, 5}},
	} {
		if err := b.Rewrite(e, c.data); err != nil {
			t.Fatal(err)
		}
		b.pass(2)
		equal(t, c.about, [2]int{all, ground}, c.want)
	}
}

// rewritingSpells let what is in the hand of a mob call a function where the mob goes, and its boots remember that they work.
type rewritingSpells struct {
	noSpells
	had *[]int // how much of the boots worked already, each time that they were asked
}

func (rewritingSpells) Lives(slot string, st item.Stack) (moves, ticks bool) {
	return st.Count > 0 && (slot == "mainhand" || slot == "feet"), false
}

func (x rewritingSpells) Moved(dst []loot.Deed, slot string, _ item.Stack, _ *loot.Context, active []loot.Active) ([]loot.Deed, []loot.Active) {
	if slot == "mainhand" {
		return append(dst, loot.Deed{Kind: loot.Calls, Name: "test:rewrites"}), nil
	}
	*x.had = append(*x.had, len(active))
	return dst, []loot.Active{{}}
}

// TestFunctionsThatRewriteWhoCallsThem has boots that go on working while a function of another thing gives their owner new data.
func TestFunctionsThatRewriteWhoCallsThem(t *testing.T) {
	var b *lab
	var had []int
	calls := func(e *entity.Entity) {
		if err := b.Rewrite(e, b.Save(e).PutBool("Silent", true)); err != nil {
			t.Fatal(err)
		}
	}
	b = newMeadow(t, func(e *Env) {
		e.Spells, e.Call = rewritingSpells{had: &had}, func(e *entity.Entity, _ key.Key) { calls(e) }
	})
	e, m := b.put("zombie", 8.5, 64, 0.5)
	m.SetBase(b.known.speed, 0)
	sword, boots := b.enchanted("iron_sword"), b.enchanted("iron_boots")
	b.equip(e, m, MainHand, sword)
	b.equip(e, m, Feet, boots)
	b.pass(3)
	equal(t, "asked as they come into the world", fmt.Sprint(had), "[0 1]")
	b.Move(e, Place{Level: b.level, Pos: plus(e.Body.Pos, geom.Vec3{X: 1})})
	b.pass(3)
	equal(t, "asked in the next block", fmt.Sprint(had), "[0 1 1]")

	calls = func(e *entity.Entity) {
		b.Move(e, Place{Level: b.level, Pos: plus(e.Body.Pos, geom.Vec3{Y: 3})})
		e.Body.OnGround = true
	}
	e.Body.OnGround = false
	enchants(b.Entities, e, m, &deed{at: plus(e.Body.Pos, geom.Vec3{X: 1})})
	equal(t, "on the ground that a function says", e.Body.OnGround, true)

	calls = func(*entity.Entity) {}
	b.equip(e, m, MainHand, item.Stack{})
	b.equip(e, m, Feet, item.Stack{})
	b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 20.5, Y: 64, Z: 0.5}})
	b.pass(2)
	had = nil
	if err := b.Rewrite(e, b.Save(e).Put("equipment", nbt.NewCompound().Put("feet", b.env.Items.Encode(boots)))); err != nil {
		t.Fatal(err)
	}
	b.pass(3)
	equal(t, "asked when data bring the first boots", fmt.Sprint(had), "[0]")
}

// TestFrostWalkersWithoutGriefing has what zombies did on the official servers of all five versions.
func TestFrostWalkersWithoutGriefing(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			b.blocks.Fill(-8, 63, -8, 8, 63, 8, "water")
			b.blocks.Put(0, 63, 0, "stone")
			freezes := func(e *entity.Entity) bool {
				b.pass(12)
				froze := b.blockAt(1, 63, 0) == "minecraft:frosted_ice"
				b.exit(e, entity.Discarded)
				b.blocks.Fill(1, 63, -8, 8, 63, 8, "water")
				return froze
			}
			for _, rule := range []bool{true, false} {
				b.rules.off["minecraft:mob_griefing"] = !rule
				e, m := b.put("zombie", 0.5, 65, 0.5)
				b.equip(e, m, Feet, b.spelled("iron_boots", "frost_walker", 2))
				equal(t, fmt.Sprintf("ice below a zombie with mob_griefing %v", rule), freezes(e), rule || !b.has("minecraft:frostbite"))
			}
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			p.Inventory.Set(inventorySlots[Feet], b.spelled("iron_boots", "frost_walker", 2))
			equal(t, "ice below a player without mob_griefing", freezes(p.Entity), true)
		})
	}
}

func at(b *lab, x, y, z float64) Place {
	return Place{Level: b.level, Pos: geom.Vec3{X: x, Y: y, Z: z}}
}

func TestLungeAndWindBurst(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, blasts := newSpellLab(t, version)
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			b.Look(p.Entity, geom.Rot{Yaw: -90, Pitch: 30})
			p.Inventory.Set(p.Held, b.spelled("iron_spear", "lunge", 2))
			b.pass(1)
			p.swung = 100
			equal(t, "stabs", b.Stab(p), true)
			near(t, "speed ahead", p.Body.Vel.X, 0.916*0.8660254)
			near(t, "speed up", p.Body.Vel.Y, 0)
			p.swung, p.Food.Level = 100, 6
			b.SetVelocity(p.Entity, geom.Vec3{})
			b.Stab(p)
			near(t, "speed ahead of the hungry", p.Body.Vel.X, 0)

			e, _ := b.put("cow", 2.5, 64, 0.5)
			p.Inventory.Set(p.Held, b.spelled("mace", "wind_burst", 3))
			b.pass(1)
			p.swung, p.Fallen, p.Body.OnGround = 100, 5, false
			equal(t, "smashes", b.Attack(p, e), true)
			equal(t, "the rest of its fall", p.Fallen, 0.0)
			if len(blasts.list) != 1 || blasts.list[0].Push != 2.2 || blasts.list[0].Power != 3.5 || !blasts.list[0].Works || blasts.list[0].Source != nil {
				t.Errorf("bursts %+v", blasts.list)
			}
		})
	}
}

func TestExplosionsOfEnchantments(t *testing.T) {
	b, blasts := newSpellLab(t, "26.4.1")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, _ := b.put("cow", 2.5, 64, 0.5)
	bursts := func(about loot.Blast) Blast {
		about.Radius, about.Damage = 2, registry.None
		b.enact(b.roomOf(e), e, &deedOf{Deed: loot.Deed{Kind: loot.Explodes, Blast: &about}, owner: p.Entity})
		return blasts.list[len(blasts.list)-1]
	}
	if x := bursts(loot.Blast{Push: 0}); x.Push == 0 || !x.Spares {
		t.Errorf("one that neither pushes nor hurts is %+v", x)
	}
	const mobs = "minecraft:mob_explosion_drop_decay"
	if x := bursts(loot.Blast{Push: 1, Breaks: mobs}); x.Spares || x.Decay != mobs {
		t.Errorf("one like that of a mob is %+v", x)
	}
	b.rules.off["minecraft:mob_griefing"] = true
	if x := bursts(loot.Blast{Push: 1, Breaks: mobs}); !x.Spares {
		t.Errorf("one like that of a mob without mob_griefing is %+v", x)
	}
	if x := bursts(loot.Blast{Push: 1, Breaks: "minecraft:tnt_explosion_drop_decay"}); x.Spares {
		t.Errorf("one like that of TNT is %+v", x)
	}
}

// fertile are blocks on which everything stands from a height on.
type fertile struct {
	Feeling
	from int32
}

func (f fertile) Stands(_ *tick.Level, at geom.BlockPos, _ registry.State) bool {
	return at.Y >= f.from
}

// Official servers fill one layer with a height of 1 or more, and one more underneath for each step below that.
func TestBlocksPutByEnchantments(t *testing.T) {
	b, _ := newSpellLab(t, "26.4.1")
	d := b.data
	sword := b.spelled("iron_sword", "sharpness", 1)
	e, _ := b.put("cow", 0.5, 80, 0.5)
	was := d.Files
	t.Cleanup(func() { d.Files = was })
	puts := func(effect string) (layers []int32) {
		t.Helper()
		d.Files = func(path string) ([]byte, bool) {
			if path == "data/minecraft/enchantment/sharpness.json" {
				return []byte(`{"slots":["any"],"effects":{"minecraft:tick":[{"effect":` + effect + `}]}}`), true
			}
			return was(path)
		}
		spells, err := b.env.Loot.(*loot.Tables).Spells()
		if err != nil {
			t.Fatal(err)
		}
		b.blocks.Fill(-2, 70, -2, 2, 90, 2, "air")
		for _, deed := range spells.Ticked(nil, "mainhand", sword, b.context(e, Occasion{})) {
			b.enact(b.roomOf(e), e, &deedOf{Deed: deed, owner: e})
		}
		gold, _ := d.ParseState("gold_block")
		for y := int32(70); y <= 90; y++ {
			if s, _ := b.level.Blocks.Get(geom.BlockPos{Y: y}); s == gold {
				layers = append(layers, y)
			}
		}
		return layers
	}
	disk := func(height int, predicate string) string {
		return fmt.Sprintf(`{"type":"replace_disk","offset":[0,-1,0],"radius":1,"height":%d,"block_state":{"id":"gold_block"},"predicate":%s}`, height, predicate)
	}
	for height, want := range map[int][]int32{3: {79}, 1: {79}, 0: {78, 79}, -2: {76, 77, 78, 79}} {
		if got := puts(disk(height, `{"type":"true"}`)); !reflect.DeepEqual(got, want) {
			t.Errorf("the height %d fills %v, want %v", height, got, want)
		}
	}
	b.feeling = fertile{b.feeling, 78}
	equal(t, "where it stands", fmt.Sprint(puts(disk(-2, `{"type":"would_survive","state":{"id":"poppy"}}`))), "[78 79]")
	sea := int32(63)
	b.env.Sea = func(*tick.Level) int32 { return sea }
	for _, c := range []struct {
		sea  int32
		low  string
		want string
	}{{63, `"above_bottom":142`, "[78 79]"}, {63, `"relative_to_sea_level":16`, "[79]"}, {flatSea, `"above_bottom":78`, "[78 79]"}, {flatSea, `"relative_to_sea_level":142`, "[79]"}} {
		sea = c.sea
		equal(t, c.low, fmt.Sprint(puts(disk(-2, `{"type":"height_range","min_inclusive":{`+c.low+`},"max_inclusive":{"absolute":100}}`))), c.want)
	}
}

func TestSmashes(t *testing.T) {
	for _, version := range ends {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			q, _ := b.join("Bela", 3.5, 64, 0.5)
			flying, _ := b.join("Cleo", 2.0, 64, 2.5)
			b.SetMode(flying, Creative)
			flying.Abilities.Flying = true
			far, _ := b.put("cow", 8.5, 64, 0.5)
			e, _ := b.put("cow", 2.0, 64, 0.5)
			b.hold(p, "mace", 1)
			b.pass(5)
			b.audience.near = nil
			p.swung, p.Fallen, p.Body.OnGround = 100, 8, false
			equal(t, "smashes", b.Attack(p, e), true)
			if v := q.Body.Vel; v.X < 1 || v.Y < 0.5 {
				t.Errorf("Bela flies with %v", v)
			}
			equal(t, "a cow far away", far.Body.Vel.X, 0.0)
			equal(t, "the push of Cleo, who flies", flying.Body.Vel, geom.Vec3{})
			heavy := false
			for _, m := range b.audience.near {
				x, ok := m.(*out.Sound)
				heavy = heavy || ok && x.Name == "minecraft:item.mace.smash_ground_heavy"
			}
			equal(t, "a heavy sound", heavy, true)
			equal(t, "the sound of a critical hit", b.heard("minecraft:entity.player.attack.crit"), 1)
			equal(t, "the way up stops", p.Body.Vel.Y, smashStops)
		})
	}
}

func TestRiptideHurts(t *testing.T) {
	for _, version := range ends {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			_, m := b.put("zombie", 3.0, 64, 0.5)
			m.Still = true
			b.Look(p.Entity, geom.Rot{Yaw: -90})
			b.blocks.Fill(-1, 64, -1, 1, 65, 1, "water")
			p.Inventory.Set(p.Held, b.spelled("trident", "riptide", 3))
			b.pass(1)
			equal(t, "aims", b.UseItem(p, false), true)
			b.pass(12)
			b.Release(p)
			near(t, "speed", p.Body.Vel.X, 3)
			equal(t, "spins", p.Flag(b.known.living, spinsFlag), true)
			before := m.Health
			b.Walk(p, geom.Vec3{X: 2.2, Y: 64, Z: 0.5}, true)
			b.pass(1)
			equal(t, "pose", p.Body.Pose, b.known.spinning)
			b.Walk(p, geom.Vec3{X: 2.9, Y: 64, Z: 0.5}, true)
			b.pass(2)
			if m.Health >= before {
				t.Errorf("the zombie has %v of %v", m.Health, before)
			}
			equal(t, "spins after the hit", p.Flag(b.known.living, spinsFlag), false)
		})
	}
}

// Measured in 1.21.11, 26.1.2 and 26.4.1: clients launch their player themselves, and from the ground it is not faster than in the air.
func TestClientsLaunchThemselves(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			p, c := b.join("Anna", 0.5, 64, 0.5)
			b.blocks.Fill(-1, 64, -1, 1, 65, 1, "water")
			b.Look(p.Entity, geom.Rot{Pitch: -45})
			p.Inventory.Set(p.Held, b.spelled("trident", "riptide", 2))
			b.pass(1)
			p.Body.OnGround, p.Next.OnGround = true, true
			b.UseItem(p, false)
			b.pass(12)
			c.got = nil
			b.Release(p)
			near(t, "speed up", p.Body.Vel.Y, 2.25*math.Sqrt2/2)
			near(t, "speed ahead", p.Body.Vel.Z, 2.25*math.Sqrt2/2)
			b.pass(1)
			if m, told := last[*out.EntityVelocity](c.got); told {
				t.Errorf("the client hears of the speed %v", m.Vel)
			}
		})
	}
}

// Measured with players in minecarts who got in before and while they drew.
func TestRiptideOfRiders(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			b.blocks.Fill(-1, 64, -1, 1, 66, 1, "water")
			for i, late := range []bool{false, true} {
				cart := b.lay(t, "minecart", 0.5, 64, 0.5)
				p.Inventory.Set(p.Held, b.spelled("trident", "riptide", 2))
				ride := func(now bool) {
					if now && !b.Mount(p.Entity, cart) {
						t.Fatal("does not get in")
					}
				}
				ride(!late)
				b.pass(1)
				equal(t, "aims", b.UseItem(p, false), true)
				b.pass(6)
				ride(late)
				b.pass(6)
				b.Release(p)
				pulls := version == "1.21.11"
				equal(t, fmt.Sprint(i, " spins"), p.Flag(b.known.living, spinsFlag), pulls)
				equal(t, fmt.Sprint(i, " wear"), b.env.Items.Damage(p.Inventory.Get(p.Held)) > 0, pulls)
				equal(t, fmt.Sprint(i, " tridents that fly"), len(b.of("trident")), 0)
				b.Dismount(p.Entity)
				b.exit(cart, entity.Discarded)
				b.pass(spinLasts + 1)
			}
		})
	}
}

// After a smash the official servers spare a player falls to the height of the blow: for 40 ticks and on until it lands. In 1.21.11 any explosion
// takes that away at once, in later versions a wind burst does so with the next landing, and creepers do not.
func TestFallsAfterSmashes(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			old := version == "1.21.11"
			for _, x := range []struct {
				name        string
				by          key.Key // what explodes, or "" for nothing
				lands       bool    // before the jump
				wait, below int     // ticks until the jump, blocks that the ground is lower
				again       float64 // height of a second smash 30 ticks after the first, or 0
				want        float32
			}{
				{"at once", "", false, 0, 0, 0, 0}, {"later", "", true, 38, 0, 0, 0}, {"too late", "", true, 50, 0, 0, 4}, {"lower", "", false, 0, 5, 0, 3},
				{"after a burst", "burst", false, 0, 0, 0, map[bool]float32{true: 4}[old]}, {"lower after a burst", "burst", false, 0, 5, 0, map[bool]float32{true: 9, false: 3}[old]},
				{"after a burst and a landing", "burst", true, 10, 0, 0, 4}, {"after a creeper and a landing", "creeper", true, 10, 0, 0, map[bool]float32{true: 4}[old]},
				{"after a second smash", "", true, 25, 0, 66.2, 0}, {"too late after a second smash", "", true, 50, 0, 66.2, 4},
			} {
				b, _ := newSpellLab(t, version)
				b.rules.off["minecraft:natural_health_regeneration"] = true
				p, _ := b.join("Anna", 0.5, 70, 0.5)
				e, m := b.put("cow", 2.5, 64, 0.5)
				m.Still = true
				m.SetBase(b.known.maxHealth, 1000)
				m.Health = 1000
				b.hold(p, "mace", 1)
				b.pass(1)
				fly := func(from, to float64) {
					for y := from; y > to; y -= 0.5 {
						b.Walk(p, geom.Vec3{X: 0.5, Y: y, Z: 0.5}, false)
						b.pass(1)
					}
					b.Walk(p, geom.Vec3{X: 0.5, Y: to, Z: 0.5}, to == math.Floor(to))
				}
				fly(70, 65.2)
				p.swung = 100
				equal(t, x.name+": attacks", b.Attack(p, e), true)
				switch x.by {
				case "burst":
					b.BlownBy(p, nil)
				case "creeper":
					b.BlownBy(p, b.Types.New(1<<20, entity.UUID{1}, b.Types.ID("minecraft:creeper")))
				}
				if x.lands {
					fly(64.5, 64)
				}
				if x.again > 0 {
					b.pass(28)
					fly(70, x.again)
					p.swung = 100
					equal(t, x.name+": attacks again", b.Strike(p, e), true)
					fly(65.5, 64)
				}
				if b.pass(x.wait); x.lands { // clients tell where they are once a second, also when they stand
					b.Walk(p, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, true)
				}
				b.Walk(p, geom.Vec3{X: 0.5, Y: 71.6, Z: 0.5}, false)
				b.quiet()
				b.blocks.Put(0, int32(63-x.below), 0, "stone")
				fly(71.5, float64(64-x.below))
				dust := 0
				for _, m := range b.audience.near {
					if x, ok := m.(*out.Particles); ok && x.Type == b.data.ID(particleTypes, "minecraft:block") {
						dust++
					}
				}
				equal(t, x.name+": clouds of dust", dust, 1)
				equal(t, x.name+": lost", 20-p.Health, x.want)
			}
		})
	}
}

func TestLooksAndSoundsOfEnchantments(t *testing.T) {
	b, blasts := newSpellLab(t, "26.4.1")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	husk, _ := b.put("husk", 2.5, 64, 0.5)
	acts := func(to *entity.Entity, d loot.Deed) []out.Message {
		b.quiet()
		b.enact(b.roomOf(to), to, &deedOf{Deed: d, owner: to})
		return b.audience.near
	}
	red := nbt.NewCompound().Put("color", int32(0xFF0000)).Put("scale", float32(2))
	for _, m := range acts(husk, loot.Deed{Kind: loot.Shows, Particle: &loot.Particle{Type: 3, Options: red}, Spray: &loot.Spray{Base: [3]float64{1, 2, 3}}}) {
		if x := m.(*out.Particles); x.Type != 3 || x.Options != any(red) || x.Spread != [3]float32{1, 2, 3} {
			t.Errorf("shows %+v", x)
		}
	}
	horn := loot.Deed{Kind: loot.Sounds, Sound: loot.Tone{Name: "my:horn", Range: 30}, Amount: 0.5, Pitch: 1}
	for e, source := range map[*entity.Entity]uint8{husk: sourceHostile, p.Entity: sourcePlayers} {
		if heard := acts(e, horn); len(heard) != 1 {
			t.Errorf("%d sounds", len(heard))
		} else if x := heard[0].(*out.Sound); x.ID != registry.None || x.Name != "my:horn" || x.Range != 30 || x.Source != source {
			t.Errorf("sounds like %+v, want the source %d", x, source)
		}
	}
	husk.Meta[b.known.silent] = true
	equal(t, "sounds of a silent one", len(acts(husk, horn)), 0)
	acts(husk, loot.Deed{Kind: loot.Explodes, Blast: &loot.Blast{Radius: 1, Damage: registry.None, Small: &loot.Particle{Type: 3, Options: red}, Sound: loot.Tone{Name: "my:horn"},
		Pieces: []loot.Piece{{Particle: loot.Particle{Type: 4}, Scaling: 0.5, Speed: 2, Weight: 3}}}})
	x, pieces := blasts.list[len(blasts.list)-1], []out.Piece{{Type: 4, Scaling: 0.5, Speed: 2, Weight: 3}}
	if x.Small.Type != 3 || x.Small.Options != any(red) || !reflect.DeepEqual(x.Small.Pieces, pieces) || *x.Sound != (out.Tone{Name: "my:horn"}) {
		t.Errorf("a small one looks like %+v and sounds like %+v", x.Small, x.Sound)
	}
	if x.Large.Type != registry.None || !reflect.DeepEqual(x.Large.Pieces, pieces) {
		t.Errorf("a large one without a particle looks like %+v", x.Large)
	}
	for _, c := range []struct {
		breaks       key.Key
		works, rule  bool
		fire, spares bool
		alone        bool
	}{
		{"", false, true, false, true, true},
		{"", true, true, true, true, false},
		{"minecraft:mob_explosion_drop_decay", false, true, true, false, false},
		{"minecraft:mob_explosion_drop_decay", false, false, true, true, false},
		{"minecraft:block_explosion_drop_decay", false, false, true, false, false},
	} {
		b.rules.off["minecraft:mob_griefing"] = !c.rule
		acts(husk, loot.Deed{Kind: loot.Explodes, Blast: &loot.Blast{Radius: 1, Damage: registry.None, Fire: true, Breaks: c.breaks, Works: c.works}})
		if x := blasts.list[len(blasts.list)-1]; x.Fire != c.fire || x.Spares != c.spares || x.Small.Alone != c.alone || x.Large.Alone != c.alone {
			t.Errorf("%q, works %t, rule %t: fire %t, spares %t, alone %t", c.breaks, c.works, c.rule, x.Fire, x.Spares, x.Small.Alone)
		}
	}
}

// spellWitness remembers who appears and why, and lets nobody in while it is shut.
type spellWitness struct {
	Quiet
	came []string
	shut bool
}

func (x *spellWitness) Spawning(_ *entity.Entity, _ *tick.Level, why Reason) bool {
	x.came = append(x.came, string(why))
	return !x.shut
}

func (x *spellWitness) Flashing(_ *entity.Entity, why Thunder) bool {
	x.came = append(x.came, "bolt "+string(why))
	return !x.shut
}

// On official servers they join the team of whom the enchantment works on, here a cow, and not of who has the item.
func TestBeingsSummonedByEnchantments(t *testing.T) {
	b, _ := newSpellLab(t, "26.4.1")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	cow, _ := b.put("cow", 2.5, 64, 0.5)
	x := &spellWitness{}
	b.env.Listener = x
	joined := 0
	b.env.Join = func(e, of *entity.Entity) {
		if e == nil || of != cow {
			t.Errorf("%v joins %v", e, of)
		}
		joined++
	}
	summons := func(name string, item string, joins bool) string {
		x.came = nil
		b.enact(b.roomOf(cow), cow, &deedOf{Deed: loot.Deed{Kind: loot.Summons, Entity: b.Types.ID(key.MC(name)), Joins: joins}, owner: p.Entity, st: b.stack(item, 1)})
		return fmt.Sprint(x.came, joined)
	}
	equal(t, "a pig", summons("pig", "stick", false), "[ENCHANTMENT] 0")
	equal(t, "a pig for the team", summons("pig", "stick", true), "[ENCHANTMENT] 1")
	equal(t, "lightning", summons("lightning_bolt", "stick", false), "[bolt ENCHANTMENT] 1")
	equal(t, "lightning of a trident", summons("lightning_bolt", "trident", false), "[bolt TRIDENT] 1")
	x.shut = true
	equal(t, "one that may not appear", summons("pig", "stick", true), "[ENCHANTMENT] 1")
}

// On official servers, 32 of each kind: all call at once but the slimes, all skeletons have a bow, and slimes come in all sizes.
func TestLooksOfThoseSummonedByEnchantments(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			summoned := func(name string) []*entity.Entity {
				b.quiet()
				for range 32 {
					b.enact(b.roomOf(p.Entity), p.Entity, &deedOf{Deed: loot.Deed{Kind: loot.Summons, Entity: b.Types.ID(key.MC(name))}, owner: p.Entity, st: b.stack("stick", 1)})
				}
				return b.of(name)
			}
			bows := 0
			for _, e := range summoned("skeleton") {
				if b.isItem(e.Logic.(*Mob).Gear[MainHand], "minecraft:bow") {
					bows++
				}
			}
			equal(t, "skeletons with a bow", bows, 32)
			equal(t, "calls of skeletons", b.heard("minecraft:entity.skeleton.ambient"), 32)
			sizes := map[int]int{}
			for _, e := range summoned("slime") {
				sizes[int(e.Logic.(*Mob).Nature.(*Slime).Size)]++
			}
			if len(sizes) != 3 {
				t.Errorf("slimes by size: %v", sizes)
			}
			voices := map[string]int{}
			for _, e := range summoned("cow") {
				voice, _ := e.Extra.String("sound_variant")
				voices[voice]++
			}
			if plain := b.heard("minecraft:entity.cow.ambient"); plain+b.heard("minecraft:entity.cow_moody.ambient") != 32 || (len(voices) == 2) != (plain < 32) {
				t.Errorf("%d cows call as usual, voices %v", plain, voices)
			}
		})
	}
}

// Measured with a stand, 0.5 blocks wide and 1.975 high, and 480 particles of each kind.
func TestWhereParticlesOfEnchantmentsAppear(t *testing.T) {
	b := newLab(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	wide, high := float64(p.Body.Size.Width), float64(p.Body.Size.Height)
	for _, x := range []struct {
		spray        loot.Spray
		low, highest [2]float64
	}{
		{loot.Spray{Inside: [2]bool{true, true}, Scale: [2]float64{1, 1}}, [2]float64{-wide / 2, 0}, [2]float64{wide / 2, high}},
		{loot.Spray{Inside: [2]bool{true, true}, Scale: [2]float64{3, 0.5}}, [2]float64{-1.5 * wide, high / 4}, [2]float64{1.5 * wide, high * 3 / 4}},
		{loot.Spray{Inside: [2]bool{true, true}, Scale: [2]float64{2, 2}, Offset: [2]float64{0.5, 0.25}}, [2]float64{0.5 - wide, 0.25 - high/2}, [2]float64{0.5 + wide, 0.25 + high*3/2}},
		{loot.Spray{Scale: [2]float64{3, 3}, Offset: [2]float64{0.5, 0.25}}, [2]float64{0.5, 0.25}, [2]float64{0.5, 0.25}},
	} {
		b.quiet()
		low, highest := [2]float64{9, 9}, [2]float64{-9, -9}
		for range 2000 {
			b.shower(b.roomOf(p.Entity), p.Entity, &loot.Particle{}, &x.spray)
		}
		for _, m := range b.audience.near {
			if m, ok := m.(*out.Particles); ok {
				for i, v := range [...]float64{m.At.X - p.Body.Pos.X, m.At.Y - p.Body.Pos.Y} {
					low[i], highest[i] = min(low[i], v), max(highest[i], v)
				}
			}
		}
		for i := range low {
			if off := max(math.Abs(low[i]-x.low[i]), math.Abs(highest[i]-x.highest[i])); off > 0.03*max(1, x.spray.Scale[i]) || low[i] < x.low[i]-1e-6 || highest[i] > x.highest[i]+1e-6 {
				t.Errorf("%+v: from %v to %v, want %v to %v", x.spray, low, highest, x.low, x.highest)
			}
		}
	}
}

// The numbers are those of the official 1.21.11 and 26.4.1 on normal difficulty.
func TestMobsWithMaces(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			for _, x := range []struct {
				name   string
				weapon item.Stack
				fallen float64
				want   float32
				smash  bool
				silent bool
			}{
				{"mace", b.stack("mace", 1), 0, 8, false, false}, {"mace", b.stack("mace", 1), 1.4, 8, false, false}, {"mace", b.stack("mace", 1), 4, 22, true, false}, {"mace", b.stack("mace", 1), 10, 32, true, false},
				{"mace", b.stack("mace", 1), 13.25, 35.25, true, false}, {"mace of a silent one", b.stack("mace", 1), 10, 32, true, true}, {"mace with Density", b.spelled("mace", "density", 5), 10, 57, true, false},
				{"sword", b.stack("iron_sword", 1), 10, 8, false, false}, {"mace that a shield stops", b.stack("mace", 1), 10, 0, false, false},
			} {
				p, _ := b.join("Anna", 0.5, 64, 0.5)
				if x.want == 0 {
					b.Look(p.Entity, geom.Rot{Yaw: -90})
					b.hold(p, "shield", 1)
					b.UseItem(p, false)
					b.pass(6)
				}
				p.SetBase(b.known.maxHealth, 100)
				p.Health = 100
				e, m := b.put("husk", 1.5, 65, 0.5)
				cow, by := b.put("cow", 0.5, 64, 2)
				m.Still, by.Still = true, true
				b.equip(e, m, MainHand, x.weapon)
				e.Meta[b.known.silent] = x.silent
				b.pass(1)
				b.quiet()
				m.Fallen, e.Body.Vel.Y = x.fallen, -0.5
				d := (&thought{w: &worker{s: b.Entities}, e: e, m: m, b: &e.Body}).swoops(deed{other: p.ID})
				hits(b.Entities, e, m, &d)
				about := fmt.Sprintf("%s after a fall of %v", x.name, x.fallen)
				near(t, about+": lost", float64(100-p.Health), float64(x.want))
				equal(t, about+": its speed", e.Body.Vel.Y, map[bool]float64{true: smashStops, false: -0.5}[x.smash])
				equal(t, about+": breaks its fall", m.cushion != nil, x.smash && version != "1.21.11")
				equal(t, about+": pushes others", cow.Body.Vel.Y > 0.5, x.smash)
				sound := key.Key("minecraft:item.mace.smash_ground")
				if x.fallen > deepSmash {
					sound += "_heavy"
				}
				equal(t, about+": "+string(sound), b.heard(sound) == 1, x.smash && (!x.silent || version != "26.4.1"))
				b.Leave(p)
				b.exit(e, entity.Discarded)
				b.exit(cow, entity.Discarded)
			}
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			p.SetBase(b.known.maxHealth, 100)
			p.Health = 100
			e, m := b.put("husk", 1.5, 78, 0.5)
			e.Age = int32(e.ID) & 1 // those that think in the other ticks are on the ground before they can hit
			b.equip(e, m, MainHand, b.stack("mace", 1))
			m.SetBase(b.known.maxHealth, 100)
			m.Health = 100
			b.until("it hits while it falls", 30, func() bool {
				if p.Health < 100 {
					return true
				}
				m.mind.target, m.mind.rest, m.mind.pursuit.looked = p.ID, 0, 0
				return false
			})
			near(t, "a fall of 13.25 costs", float64(100-p.Health), 35.2512)
			near(t, "it stands still in the air at", e.Body.Pos.Y, 64.7588)
			b.until("it lands", 20, func() bool { return e.Body.OnGround })
			b.pass(1)
			equal(t, "it is hurt when it lands", m.Health < 100, version == "1.21.11")
		})
	}
}

// TestHelmetsInTheSun has enchanted helmets wear off as fast as others before 26.3.
func TestHelmetsInTheSun(t *testing.T) {
	for _, version := range versions {
		b, _ := newSpellLab(t, version)
		for _, kind := range []string{"zombie", "skeleton"} {
			e, m := b.put(kind, 0.5, 64, 0.5)
			for _, c := range []struct {
				helmet item.Stack
				helps  bool
			}{{b.stack("diamond_helmet", 1), false}, {b.spelled("diamond_helmet", "unbreaking", 3), true}} {
				worn := int32(0)
				for range 40 {
					m.Gear[Head] = c.helmet
					for range 100 {
						feelsTheSun(b.Entities, e, m, nil)
					}
					worn += b.env.Items.Damage(m.Gear[Head])
				}
				least, most := int32(1850), int32(2150)
				if c.helps && b.data.Version.Protocol >= 777 {
					least, most = 1250, 1550
				}
				if worn < least || worn > most {
					t.Errorf("%s, %s: %d points in 4000 ticks, want %d to %d", version, kind, worn, least, most)
				}
			}
		}
	}
}

// callingSpells are enchantments that count how often they hear that somebody has come to another block.
type callingSpells struct {
	noSpells
	calls map[string]int
}

func (callingSpells) Lives(_ string, st item.Stack) (moves, ticks bool) {
	return st.Patch != nil, false
}

func (x callingSpells) Moved(dst []loot.Deed, slot string, _ item.Stack, _ *loot.Context, _ []loot.Active) ([]loot.Deed, []loot.Active) {
	x.calls[slot]++
	return dst, nil
}

// TestHowOftenPlacesCount puts things on and off. The numbers were counted on the official servers.
func TestHowOftenPlacesCount(t *testing.T) {
	calls := map[string]int{}
	b := newMeadow(t, func(e *Env) { e.Spells = callingSpells{calls: calls} })
	counts := func(about string, feet, head int) {
		t.Helper()
		b.pass(1)
		b.pass(20)
		if calls["feet"] != feet || calls["head"] != head {
			t.Errorf("%s: %v, want %d for the feet and %d for the head", about, calls, feet, head)
		}
		clear(calls)
	}
	e, _ := b.stand(t, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
	b.Wear(e, Feet, b.enchanted("iron_boots"))
	b.Wear(e, Head, b.enchanted("leather_boots"))
	counts("new with both", 2, 2)
	b.Wear(e, Feet, b.enchanted("iron_boots"))
	counts("the same boots", 0, 0)
	b.Wear(e, Head, item.Stack{})
	counts("the helmet goes", 0, 0)
	b.Wear(e, Head, b.enchanted("leather_boots"))
	counts("the helmet comes", 0, 1)
	b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 1.5, Y: 64, Z: 0.5}})
	counts("another block", 1, 1)

	bare, _ := b.stand(t, geom.Vec3{X: 4.5, Y: 64, Z: 0.5})
	counts("bare feet", 0, 0)
	b.Wear(bare, Feet, b.enchanted("iron_boots"))
	counts("boots later", 1, 0)
	b.Wear(bare, Feet, item.Stack{})
	b.Move(bare, Place{Level: b.level, Pos: geom.Vec3{X: 6.5, Y: 65, Z: 0.5}}) // and falls
	counts("boots off and away", 0, 0)
	b.Wear(bare, Feet, b.enchanted("iron_boots"))
	counts("boots on elsewhere", 1, 0)
}
