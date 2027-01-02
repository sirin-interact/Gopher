package entities

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// critic writes down what players do, and forbids some of it.
type critic struct {
	Quiet
	heard   []string
	forbids map[string]bool
	ticks   int32 // instead of the usual ones, unless it is 0
	keeps   bool  // what would be used up
	home    func(*Homing)
}

func (c *critic) says(what, format string, args ...any) bool {
	c.heard = append(c.heard, what+fmt.Sprintf(format, args...))
	return !c.forbids[what]
}

func (c *critic) hears(t *testing.T, want ...string) {
	t.Helper()
	if !slices.Equal(c.heard, want) {
		t.Errorf("heard %q, want %q", c.heard, want)
	}
	c.heard = nil
}

func (c *critic) change(ticks *int32) {
	if c.ticks != 0 {
		*ticks = c.ticks
	}
}

func (c *critic) Attacking(_ *Player, _ *entity.Entity, can bool) bool {
	return c.says("attack", " %v", can) && can
}
func (c *critic) Resetting(_ *Player, _ *entity.Entity, force float32) bool {
	return c.says("reset", " %.1f", force)
}
func (c *critic) Throwing(_ *Player, _ *entity.Entity, x *Throw) bool {
	x.Uses = !c.keeps
	return c.says("throw", " %d", x.Item.Count)
}
func (c *critic) Readying(_ *Player, _, arrow item.Stack) bool {
	return c.says(fmt.Sprint("arrow ", arrow.Count), "")
}
func (c *critic) Loading(_ *entity.Entity, _ item.Stack, _ bool, uses *bool) bool {
	ok := c.says("load", " %v", *uses)
	*uses = !c.keeps
	return ok
}
func (c *critic) Letting(_ *Player, _ item.Stack, ticks int32) { c.says("let go", " after %d", ticks) }
func (c *critic) Cooling(_ *Player, st item.Stack, group key.Key, ticks *int32) bool {
	ok := c.says("pause", " of %s for %d with %d", group, *ticks, st.Count)
	c.change(ticks)
	return ok
}
func (c *critic) Disabling(_ *Player, _ *entity.Entity, ticks *int32) bool {
	return c.says("disable", " for %d", *ticks)
}
func (c *critic) Exchanging(_ *Player, held item.Stack, gear uint8, worn item.Stack) bool {
	return c.says("exchange", " %d for %d at %d", held.Count, worn.Count, gear)
}
func (c *critic) Homing(_ *Player, x *Homing) bool {
	ok := c.says("home", " by %s %v", x.Why, x.Tells)
	if c.home != nil {
		c.home(x)
	}
	return ok
}
func (c *critic) Dreaming(*Player) bool { return c.says("dream", "") }
func (c *critic) Sated(_ *Player, ticks int32) int32 {
	c.change(&ticks)
	return ticks
}

func newCritic(t *testing.T) (*lab, *critic, *Player, *testClient) {
	b, c := newMeadow(t, nil), &critic{forbids: map[string]bool{}}
	b.env.Listener = c
	p, client := b.join("Anna", 0.5, 64, 0.5)
	return b, c, p, client
}

func TestAskedBeforeHits(t *testing.T) {
	b, c, p, _ := newCritic(t)
	cow, m := b.put("cow", 1.5, 64, 0.5)
	m.Still = true
	b.pass(20)
	c.heard = nil
	c.forbids["attack"] = true
	health := m.Health
	equal(t, "a forbidden hit", b.Attack(p, cow), false)
	equal(t, "health", m.Health, health)
	c.hears(t, "attack true")
	c.forbids["attack"], c.forbids["reset"] = false, true
	equal(t, "a hit", b.Attack(p, cow), true)
	c.hears(t, "attack true", "reset 1.0")
	equal(t, "the pause stays over", b.Force(p), 1)
	c.forbids["reset"] = false
	m.pause = 0
	b.Attack(p, cow)
	if b.Force(p) >= 1 {
		t.Error("the next hit needs no pause")
	}
	c.heard = nil
	b.Throw(p, b.stack("stone", 1))
	b.Attack(p, b.of("item")[0])
	c.hears(t, "attack false")
}

func TestHitsOnInteractions(t *testing.T) { hitsInteractions(t, newMeadow(t, nil)) }

func TestHitsOnInteractionsOfEveryVersion(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) { hitsInteractions(t, newPackLab(t, version, &testSky{})) })
	}
}

// Only with response set does a hit make a sound and begin the pause before the next one.
func hitsInteractions(t *testing.T, b *lab) {
	c := &critic{}
	b.env.Listener = c
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	for _, x := range []struct {
		response int8
		sounds   int
		heard    []string
	}{{0, 0, []string{"attack true"}}, {1, 1, []string{"attack true", "reset 1.0"}}} {
		e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:interaction").Put("Pos", doubles(geom.Vec3{X: 1.5, Y: 64, Z: 0.5})).Put("response", x.response))
		if err == nil {
			err = b.Enter(e, b.level)
		}
		if err != nil {
			t.Fatal(err)
		}
		b.pass(20)
		c.heard, b.audience.near = nil, nil
		equal(t, "a hit", b.Attack(p, e), true)
		equal(t, "sounds of a punch", len(b.soundsOf("entity.player.attack.nodamage")), x.sounds)
		equal(t, "sounds", len(b.sounds()), x.sounds)
		c.hears(t, x.heard...)
		_, noted := b.Save(e).Compound("attack")
		equal(t, "the hit is noted", noted, true)
		b.Vanish(e)
	}
}

func TestAskedBeforeThrows(t *testing.T) {
	b, c, p, _ := newCritic(t)
	b.hold(p, "snowball", 4)
	c.forbids["throw"] = true
	equal(t, "a forbidden throw", b.UseItem(p, false), false)
	equal(t, "flying", len(b.of("snowball")), 0)
	c.forbids["throw"], c.keeps = false, true
	equal(t, "a throw for nothing", b.UseItem(p, false), true)
	equal(t, "left", p.Inventory.Get(p.Held).Count, 4)
	c.keeps = false
	b.UseItem(p, false)
	equal(t, "left", p.Inventory.Get(p.Held).Count, 3)
	equal(t, "flying", len(b.of("snowball")), 2)
	c.hears(t, "throw 4", "throw 4", "throw 4")

	b.hold(p, "trident", 1)
	b.UseItem(p, false)
	b.pass(12)
	c.keeps = true
	b.Release(p)
	equal(t, "trident", p.Inventory.Get(p.Held).Count, 1)
	equal(t, "who may pick up the copy", b.of("trident")[0].Logic.(*Projectile).Pickup, CreativeOnly)
	c.hears(t, "let go after 12", "throw 1")
}

func TestAskedAboutArrows(t *testing.T) {
	b, c, p, _ := newCritic(t)
	b.hold(p, "bow", 1)
	p.Inventory.Set(3, b.stack("arrow", 1))
	p.Inventory.Set(5, b.stack("arrow", 7))
	c.forbids["arrow 1"] = true
	equal(t, "draws", b.UseItem(p, false), true)
	b.pass(25)
	c.heard = nil
	b.Release(p)
	c.hears(t, "let go after 25", "arrow 1", "arrow 7")
	equal(t, "the first stack", p.Inventory.Get(3).Count, 1)
	equal(t, "the second stack", p.Inventory.Get(5).Count, 6)
	c.forbids["arrow 6"] = true
	equal(t, "draws without an arrow", b.UseItem(p, false), false)

	c.forbids = map[string]bool{"load": true}
	b.hold(p, "crossbow", 1)
	b.UseItem(p, false)
	b.pass(25)
	equal(t, "loaded in spite of it", b.loaded(p.Inventory.Get(p.Held)), false)
	b.StopUsing(p)
	c.forbids["load"], c.keeps = false, true
	b.UseItem(p, false)
	b.pass(26)
	equal(t, "loaded", b.loaded(p.Inventory.Get(p.Held)), true)
	equal(t, "arrows", p.Inventory.Get(3).Count, 1)
}

func TestAskedAboutPauses(t *testing.T) {
	b, c, p, _ := newCritic(t)
	b.hold(p, "ender_pearl", 5)
	c.forbids["pause"] = true
	b.UseItem(p, false)
	equal(t, "another pearl at once", b.UseItem(p, false), true)
	c.forbids["pause"], c.ticks = false, 3
	c.heard = nil
	b.UseItem(p, false)
	c.hears(t, "throw 3", "pause of minecraft:ender_pearl for 20 with 3")
	equal(t, "pause", p.Cooldown("minecraft:ender_pearl"), 3)
	b.SetCooldown(p, "a:b", 50)
	c.hears(t, "pause of a:b for 50 with 0")
	b.SetCooldown(p, "a:b", 0)
	c.hears(t)
	equal(t, "no pause", p.Cooldown("a:b"), 0)
}

func TestAskedBeforeShieldsBreak(t *testing.T) {
	b, c, p, _ := newCritic(t)
	p.Inventory.Set(inventorySlots[OffHand], b.stack("shield", 1))
	b.Look(p.Entity, geom.Rot{})
	z, m := b.put("zombie", 0.5, 64, 2)
	m.Still, m.Gear[MainHand] = true, b.stack("iron_axe", 1)
	b.UseItem(p, true)
	b.pass(6)
	c.heard = nil
	c.forbids["disable"] = true
	b.Hurt(p.Entity, Source{Type: b.Damage(mobAttack).Type, By: z}, 4)
	equal(t, "still blocks", p.Blocking(), true)
	c.forbids["disable"] = false
	p.pause = 0
	b.Hurt(p.Entity, Source{Type: b.Damage(mobAttack).Type, By: z}, 4)
	equal(t, "blocks", p.Blocking(), false)
	c.hears(t, "disable for 100", "disable for 100", "pause of minecraft:shield for 100 with 1")
}

func TestAskedBeforeGearChanges(t *testing.T) {
	b, c, p, _ := newCritic(t)
	b.hold(p, "leather_boots", 1)
	c.forbids["exchange"] = true
	equal(t, "puts boots on", b.UseItem(p, false), false)
	equal(t, "boots", p.Inventory.Get(inventorySlots[Feet]), item.Stack{})
	c.hears(t, "exchange 1 for 0 at 2")
}

func TestAskedAboutHomes(t *testing.T) {
	b, c, p, client := newCritic(t)
	bed := Home{Spot: Spot{Dim: "minecraft:overworld", Pos: geom.BlockPos{X: 4, Y: 64}}}
	c.forbids["home"] = true
	equal(t, "a forbidden home", b.SetHome(p, &bed, HomeByBed), false)
	equal(t, "home", p.Home, nil)
	c.forbids["home"] = false
	client.got = nil
	b.SetHome(p, &bed, HomeByBed)
	b.SetHome(p, &bed, HomeByBed)
	c.hears(t, "home by BED true", "home by BED true", "home by BED false")
	equal(t, "messages", len(client.got), 1)
	turned := bed
	turned.Rot.Yaw = 90
	b.SetHome(p, &turned, HomeByBed)
	c.hears(t, "home by BED false")
	other := Home{Spot: Spot{Dim: "minecraft:overworld", Pos: geom.BlockPos{X: 9}}, Forced: true}
	c.home = func(x *Homing) {
		note := text.Plain("welcome")
		x.To, x.Tells, x.Note = &other, true, &note
	}
	b.SetHome(p, &bed, HomeByCommand)
	equal(t, "home", *p.Home, other)
	equal(t, "messages", len(client.got), 2)
	c.home = nil
	b.SetHome(p, nil, HomeIsGone)
	equal(t, "no home", p.Home, nil)
	c.hears(t, "home by COMMAND false", "home by PLAYER_RESPAWN false")
	b.SetHome(p, nil, HomeIsGone)
	c.hears(t)
	b.SetHome(p, nil, HomeByPlugin)
	c.hears(t, "home by PLUGIN false")
}

func TestAskedBeforeDreams(t *testing.T) {
	b, c, p, _ := newCritic(t)
	bed := Bed{Head: geom.BlockPos{Y: 64}, Foot: geom.BlockPos{Y: 64, Z: 1}, Way: geom.North}
	for _, forbidden := range []bool{true, false} {
		c.forbids["dream"] = forbidden
		equal(t, "sleeps", b.GoToBed(p, bed, Sleeps), Sleeps)
		b.pass(DeeplyAfter - 1)
		c.hears(t)
		b.pass(20)
		c.hears(t, "dream")
		equal(t, "sleeps deeply", p.Slept() >= DeeplyAfter, !forbidden)
		b.WakeUp(p)
	}
}

// Neither the way nor a monster keeps players from a bed where a plugin puts them. Their client does not know that they are there.
func TestPluginsPutPlayersToBed(t *testing.T) {
	b, _, p, _ := newCritic(t)
	bed := Bed{Head: geom.BlockPos{X: 30, Y: 64}, Foot: geom.BlockPos{X: 30, Y: 64, Z: 1}, Way: geom.North}
	b.put("zombie", 31.5, 64, 2.5)
	equal(t, "goes to bed", b.GoToBed(p, bed, Sleeps), TooFar)
	p.Placed()
	equal(t, "is put to bed", b.PutToBed(p, bed), Sleeps)
	now, asleep := p.Asleep()
	equal(t, "sleeps", asleep && now == bed, true)
	equal(t, "is told where it is", p.Placed(), true)
	equal(t, "is put to bed again", b.PutToBed(p, bed), NoReason)
}

// A client that has not heard of the bed yet is sent back into it.
func TestSleepersStayInBed(t *testing.T) {
	b, _, p, _ := newCritic(t)
	b.GoToBed(p, Bed{Head: geom.BlockPos{Y: 64}, Foot: geom.BlockPos{Y: 64, Z: 1}, Way: geom.North}, Sleeps)
	at := Place{Level: b.Level(p.Entity), Pos: p.Body.Pos}
	b.Move(p.Entity, at)
	_, asleep := p.Asleep()
	equal(t, "sleeps on", asleep, true)
	at.Pos.X += 3
	b.Move(p.Entity, at)
	_, asleep = p.Asleep()
	equal(t, "sleeps somewhere else", asleep, false)
}

func TestAskedAboutOrbs(t *testing.T) {
	b, c, p, _ := newCritic(t)
	c.ticks = 40
	for range 3 {
		b.enter(b.newOrb(p.Body.Pos, 1), b.Level(p.Entity))
		b.enter(b.newOrb(p.Body.Pos, 3), b.Level(p.Entity))
	}
	b.pass(20)
	if got := p.XP.Total; got != 1 && got != 3 {
		t.Errorf("%d points in one pause", got)
	}
}

// tired counts what makes a player hungry.
type tired struct {
	Quiet
	points map[Effort]float32
	halves bool
	walks  float32
}

func (x *tired) Tiring(_ *Player, why Effort, points float32) float32 {
	x.points[why] += points
	switch {
	case why == Walking || why == Crouching:
		return x.walks
	case why == Jumping:
		return 0
	case x.halves:
		return points / 2
	}
	return points
}

func (x *tired) Tires() bool { return true }

// TestStrolls: workers must not ask plugins, so a way that costs something is left to the tick goroutine when one wants to hear of it.
func TestStrolls(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.pass(1)
	stroll := func(want bool) {
		t.Helper()
		from := p.Body.Pos
		to := geom.Vec3{X: from.X + 0.25, Y: from.Y, Z: from.Z}
		if ok, crosses := b.Stroll(p, to, geom.Rot{Yaw: 9}); ok != want || crosses || ok && p.Body.Pos != to || !ok && p.Body.Pos != from {
			t.Errorf("strolled %v from %v to %v, crosses %v", ok, from, p.Body.Pos, crosses)
		}
	}
	stroll(true)
	b.SetSprinting(p, true)
	before := p.Food.Exhaustion
	stroll(true)
	if spent := p.Food.Exhaustion - before; spent < 0.0249 || spent > 0.0251 {
		t.Errorf("a sprint costs %v", spent)
	}
	x := &tired{points: map[Effort]float32{}}
	b.env.Listener = x
	stroll(false)
	b.SetSprinting(p, false)
	stroll(false)
	if len(x.points) != 0 {
		t.Errorf("a worker has asked about %v", x.points)
	}
	b.env.Listener = Quiet{}
	stroll(true)
	to := geom.Vec3{X: p.Body.Pos.X + 16, Y: 64, Z: 0.5}
	if ok, crosses := b.Stroll(p, to, p.Body.Rot); !ok || !crosses {
		t.Errorf("into another chunk: %v, crosses %v", ok, crosses)
	}
	if b.Strolled(p); len(b.level.Ents.(interface {
		InChunk(geom.ChunkPos) []*entity.Entity
	}).InChunk(geom.ChunkPos{X: 1})) != 1 {
		t.Error("nobody is in the other chunk")
	}
}

// TestWalksAreAskedAbout: plugins hear of ways that cost nothing, and may let them cost something.
func TestWalksAreAskedAbout(t *testing.T) {
	b := newMeadow(t, nil)
	x := &tired{points: map[Effort]float32{}, walks: 0.5}
	b.env.Listener = x
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.pass(1)
	for _, c := range []struct {
		why    Effort
		ground bool
		way    float64
		heard  int
	}{{Walking, true, 0.25, 1}, {Walking, true, 0.004, 0}, {Walking, false, 0.25, 0}, {Crouching, true, 0.25, 1}, {Crouching, false, 0.25, 0}} {
		b.SetSneaking(p, c.why == Crouching)
		p.Body.OnGround, p.Food.Exhaustion = c.ground, 0
		clear(x.points)
		p.tread(b.Entities, geom.Vec3{X: c.way})
		_, heard := x.points[c.why]
		if heard != (c.heard > 0) || len(x.points) != c.heard || p.Food.Exhaustion != 0.5*float32(c.heard) {
			t.Errorf("%+v: heard %v, exhaustion %v", c, x.points, p.Food.Exhaustion)
		}
	}
}

func TestAskedAboutEfforts(t *testing.T) {
	b := newMeadow(t, nil)
	x := &tired{points: map[Effort]float32{}}
	b.env.Listener = x
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.pass(1)
	p.jump(b.Entities)
	equal(t, "a forbidden effort", p.Food.Exhaustion, 0)
	b.SetSprinting(p, true)
	p.jump(b.Entities)
	equal(t, "exhaustion", p.Food.Exhaustion, sprintJumpCost)
	x.halves = true
	b.Tire(p, 1, Mining)
	equal(t, "half of it", p.Food.Exhaustion, sprintJumpCost+0.5)
	if x.points[Jumping] != jumpCost || x.points[SprintJumps] != sprintJumpCost || x.points[Mining] != 1 {
		t.Errorf("heard of %v", x.points)
	}
	if n := testing.AllocsPerRun(100, func() { b.Tire(p, 0.01, Sprinting) }); n != 0 {
		t.Errorf("an effort allocates %v times", n)
	}
}

// dines notes what a player eats while its food level changes, and what that gives.
type dines struct {
	Quiet
	b     *lab
	meals []string
}

func (x *dines) FoodChanging(p *Player, level *int32) bool {
	name := "nothing"
	if p.Meal.Count > 0 {
		name = string(x.b.data.Items[p.Meal.Item].Key)
	}
	x.meals = append(x.meals, fmt.Sprintf("%d %s to %d", p.Meal.Count, name, *level))
	return true
}

// As on Paper: the item has all that are in the hand, and the level may be more than the player can have.
func TestMealsAreKnown(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.place(-8, 63, -8, 8, 63, 8, "stone")
		x := &dines{b: b}
		b.env.Listener = x
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		eat := func(name string, count int32) {
			b.hold(p, name, count)
			b.UseItem(p, false)
			b.until("a meal", 60, func() bool { return p.Inventory.Get(p.Held).Count < count })
		}
		p.Food.Level = 5
		eat("bread", 3)
		b.Feed(p, 2, 0.4) // a slice of a cake
		p.Food.Level = 19
		eat("bread", 2)
		eat("golden_apple", 1)
		if want := []string{"3 minecraft:bread to 10", "0 nothing to 12", "2 minecraft:bread to 24", "1 minecraft:golden_apple to 24"}; !slices.Equal(x.meals, want) {
			t.Errorf("ate %q, want %q", x.meals, want)
		}
		equal(t, "food", p.Food.Level, int32(20))
	})
}
