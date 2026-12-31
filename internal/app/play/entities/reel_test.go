package entities

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// reelLoot gives stones and remembers for whom.
type reelLoot struct {
	*testLoot
	stacks int
	x      loot.Context
}

func (l *reelLoot) Roll(dst []item.Stack, table key.Key, x *loot.Context) ([]item.Stack, error) {
	l.seen, l.x = append(l.seen, table), *x
	for range l.stacks {
		dst = append(dst, l.b.stack("stone", 1))
	}
	return dst, nil
}

func (b *lab) reelStones(stacks int) *reelLoot {
	l := &reelLoot{testLoot: &testLoot{b: b}, stacks: stacks}
	b.env.Loot = l
	return l
}

// reelAudience notes for which bobbers the clients pull in what hangs on them, as long as they know them.
type reelAudience struct {
	*testAudience
	pulls []*entity.Entity
}

func (a *reelAudience) Watchers(e *entity.Entity, m out.Message) {
	if x, ok := m.(*out.EntityStatus); ok && x.Code.Number == 31 && x.ID == int32(e.ID) && alive(e) {
		a.pulls = append(a.pulls, e)
	}
	a.testAudience.Watchers(e, m)
}

// reelCases are the things that a bobber can be taken in with. get returns what hangs on it.
var reelCases = []struct {
	name  string
	get   func(b *lab, e *entity.Entity, h *Bobber) *entity.Entity
	state FishState
	wear  int32
}{
	{"nothing", func(*lab, *entity.Entity, *Bobber) *entity.Entity { return nil }, ReelIn, 0},
	{"fish", func(_ *lab, _ *entity.Entity, h *Bobber) *entity.Entity {
		h.phase, h.left = biting, 40
		return nil
	}, CaughtFish, 1},
	{"ground", func(b *lab, e *entity.Entity, h *Bobber) *entity.Entity {
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64.2, Z: -4.5}})
		b.SetVelocity(e, geom.Vec3{})
		b.until("the bobber lies on the ground", 20, func() bool { return e.Body.OnGround })
		return nil
	}, InGround, 2},
	{"item", func(b *lab, _ *entity.Entity, h *Bobber) *entity.Entity {
		o := b.DropItem(b.level, geom.Vec3{X: 0.5, Y: 64, Z: -5.5}, geom.Vec3{}, b.stack("stone", 1), 1000)
		h.on = o.ID
		return o
	}, CaughtEntity, 3},
	{"cow", func(b *lab, _ *entity.Entity, h *Bobber) *entity.Entity {
		o, _ := b.put("cow", 0.5, 64, -5.5)
		h.on = o.ID
		return o
	}, CaughtEntity, 5},
	{"item on the ground", func(b *lab, e *entity.Entity, h *Bobber) *entity.Entity {
		o := b.DropItem(b.level, geom.Vec3{X: 0.5, Y: 64, Z: -5.5}, geom.Vec3{}, b.stack("stone", 1), 1000)
		h.on, e.Body.OnGround = o.ID, true
		b.pass(3)
		return o
	}, CaughtEntity, 2},
	{"cow, on the ground", func(b *lab, e *entity.Entity, h *Bobber) *entity.Entity {
		o, _ := b.put("cow", 0.5, 64, -5.5)
		h.on, e.Body.OnGround = o.ID, true
		b.pass(3)
		return o
	}, CaughtEntity, 2},
}

func TestReelingIn(t *testing.T) {
	for _, version := range ponds {
		for _, c := range reelCases {
			for _, off := range []bool{false, true} {
				for _, mode := range []Mode{Survival, Creative} {
					t.Run(version+" "+c.name, func(t *testing.T) {
						b, x, p, _ := pond(t, version)
						b.SetMode(p, mode)
						p.Inventory.Set(p.slot(true), p.Inventory.Get(p.Held))
						b.UseItem(p, off)
						b.pass(3)
						e, h := b.bobber(p)
						got, rod := c.get(b, e, h), p.Inventory.Get(p.slot(off))
						x.catch, b.audience.near = nil, nil
						equal(t, "reels in", b.UseItem(p, off), true)
						equal(t, "the bobber", e.Removed, entity.Discarded)
						if len(x.catch) != 1 {
							t.Fatalf("asked about %+v", x.catch)
						}
						asked := x.catch[0]
						if c.state == CaughtFish {
							if asked.XP < 1 || asked.XP > 6 {
								t.Errorf("%d points", asked.XP)
							}
							items, points := b.things()
							equal(t, "stacks", len(b.of("item")), 1)
							equal(t, "the stack", items[b.data.Items[asked.Got.Logic.(*Item).Stack.Item].Key] > 0, true)
							equal(t, "orbs", len(b.of("experience_orb")), 1)
							equal(t, "points", points, asked.XP)
							got, asked.XP = asked.Got, 0
						}
						equal(t, "question", asked, Catch{State: c.state, Hook: e, Got: got, Rod: rod, Off: off})
						wear := c.wear
						if mode == Creative {
							wear = 0
						}
						equal(t, "wear", b.env.Items.Damage(p.Inventory.Get(p.slot(off))), wear)
						equal(t, "wear of the other rod", b.env.Items.Damage(p.Inventory.Get(p.slot(!off))), 0)
						if m, _ := last[*out.Sound](b.audience.near); m == nil || m.Name != "minecraft:entity.fishing_bobber.retrieve" || m.At != p.Body.Pos || m.ID == registry.None && version != "" || m.Pitch < 0.33 || m.Pitch > 0.51 {
							t.Errorf("sounds like %+v", m)
						}
					})
				}
			}
		}
	}
}

// TestHalfOfTheReelsAreFromTheGround: on the official server the saved OnGround of a bobber that lies changes in every tick, too.
func TestHalfOfTheReelsAreFromTheGround(t *testing.T) {
	b, x, p, _ := pond(t, "")
	b.UseItem(p, false)
	b.pass(3)
	e, h := b.bobber(p)
	reelCases[2].get(b, e, h)
	x.no[InGround], x.no[ReelIn] = true, true
	for i := range 12 {
		x.states = nil
		equal(t, "reels in", b.UseItem(p, false), false)
		equal(t, fmt.Sprintf("states %d ticks later", i), fmt.Sprint(x.states), fmt.Sprint([]FishState{[...]FishState{InGround, ReelIn}[i%2]}))
		b.pass(1)
	}
}

func TestReelTakesTheBestFirst(t *testing.T) {
	b, x, p, h := bitten(t, "")
	e, _ := b.bobber(p)
	cow, _ := b.put("cow", 0.5, 64, -5.5)
	h.on, e.Body.OnGround = cow.ID, true
	x.no, x.states = map[FishState]bool{CaughtEntity: true, CaughtFish: true, InGround: true, ReelIn: true}, nil
	for _, next := range []func(){func() { h.on = 0 }, func() { h.phase = waiting }, func() { e.Body.OnGround = false }, func() {}} {
		equal(t, "reels in", b.reel(p, e, h, false), false)
		next()
	}
	equal(t, "questions", slices.Equal(x.states, []FishState{CaughtEntity, CaughtFish, InGround, ReelIn}), true)
}

func TestRefusedReels(t *testing.T) {
	for _, version := range ponds {
		for _, c := range reelCases {
			t.Run(version+" "+c.name, func(t *testing.T) {
				b, x, p, _ := pond(t, version)
				b.UseItem(p, false)
				b.pass(3)
				e, h := b.bobber(p)
				got := c.get(b, e, h)
				fish, on, had := h.nibble, h.on, len(b.of("item"))
				var speed geom.Vec3
				if got != nil {
					speed = got.Body.Vel
				}
				b.audience.near, b.audience.watchers, x.no[c.state] = nil, nil, true
				equal(t, "reels in", b.UseItem(p, false), false)
				equal(t, "the bobber is there", alive(e), true)
				equal(t, "its fish", h.nibble, fish)
				equal(t, "what hangs on it", h.on, on)
				equal(t, "wear", b.env.Items.Damage(p.Inventory.Get(p.Held)), 0)
				equal(t, "items", len(b.of("item")), had)
				equal(t, "orbs", len(b.of("experience_orb")), 0)
				equal(t, "messages", len(b.audience.near)+len(b.audience.watchers), 0)
				if got != nil {
					equal(t, "speed", got.Body.Vel, speed)
				}
				x.no[c.state] = false
				equal(t, "reels in once more", b.UseItem(p, false), true)
				equal(t, "wear", b.env.Items.Damage(p.Inventory.Get(p.Held)), c.wear)
			})
		}
	}
}

func TestReelNeedsConsentToEveryStack(t *testing.T) {
	b, x, p, h := bitten(t, "")
	b.reelStones(3)
	x.catch = nil
	x.do = func(*Player, *Catch) { x.no[CaughtFish] = len(x.catch) == 2 }
	equal(t, "reels in", b.UseItem(p, false), false)
	items, points := b.things()
	equal(t, "things", len(items)+int(points), 0)
	equal(t, "wear", b.used(), 0)
	equal(t, "the fish is there", h.phase, biting)
}

func TestReelBreaksRods(t *testing.T) {
	const lasts = 64
	for _, version := range ponds {
		for _, c := range reelCases {
			if c.wear == 0 {
				continue
			}
			t.Run(version+" "+c.name, func(t *testing.T) {
				for _, left := range []int32{1, c.wear, c.wear + 1} {
					b, _, p, _ := pond(t, version)
					if items, ok := b.env.Items.(testItems); ok {
						items.most = lasts
						b.env.Items = items
					}
					rod := p.Inventory.Get(p.Held)
					equal(t, "uses of a rod", b.env.Items.MaxDamage(rod), lasts)
					p.Inventory.Set(p.Held, b.env.Items.WithDamage(rod, lasts-left))
					b.UseItem(p, false)
					e, h := b.bobber(p)
					b.pass(3)
					c.get(b, e, h)
					equal(t, "reels in", b.UseItem(p, false), true)
					equal(t, "the bobber is there", alive(e), false)
					status, _ := last[*out.EntityStatus](b.audience.watchers)
					broke, err := b.data.EntityEvent(breakings[MainHand])
					if err != nil {
						t.Fatal(err)
					}
					equal(t, "the hand is empty", p.Inventory.Get(p.Held) == item.Stack{}, left <= c.wear)
					equal(t, "clients see it break", status != nil && status.Code == broke && status.ID == int32(p.ID), left <= c.wear)
					equal(t, "catches", len(b.of("experience_orb")) == 1, c.state == CaughtFish)
				}
			})
		}
	}
}

// TestReelWearsLessWithUnbreaking expects a quarter of the wear from the third level.
func TestReelWearsLessWithUnbreaking(t *testing.T) {
	const rounds = 500
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _, p, _ := pond(t, version)
			rod, worn := b.rod("unbreaking", 3), int32(0)
			for range rounds {
				b.pass(1)
				p.Inventory.Set(p.Held, rod)
				b.UseItem(p, false)
				e, _ := b.bobber(p)
				e.Body.OnGround = true
				b.UseItem(p, false)
				worn += b.env.Items.Damage(p.Inventory.Get(p.Held))
			}
			if share := float64(worn) / (rounds * groundWear); math.Abs(share-0.25) > 0.07 {
				t.Errorf("%.3f of the wear", share)
			}
		})
	}
}

func TestReelExperience(t *testing.T) {
	give := func(points int32) func(*Catch) { return func(c *Catch) { c.XP = points } }
	for name, c := range map[string]struct {
		change func(*Catch)
		near   int32 // points of an orb that is there
		reach  float64
		orbs   int // 0 for any number
	}{
		"one orb for every stack":     {nil, 0, 0, 3},
		"next to another":             {nil, 50, 0, 4},
		"a listener gives more":       {give(40), 0, 0, 3},
		"a listener gives nothing":    {give(0), 50, 0, 1},
		"a listener takes":            {give(-4), 50, 0, 1},
		"flowing together":            {nil, 50, 3, 1},
		"nothing to flow together":    {give(-4), 50, 3, 1},
		"more than fits into one orb": {give(40), mostInOrb - 10, 3, 2},
		"a fortune":                   {give(100_000), 0, 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			b, x, p, _ := bitten(t, "")
			b.reelStones(3)
			b.rooms[0].set.MergeOrbs = c.reach
			if c.near > 0 {
				b.enter(b.newOrb(plus(p.Body.Pos, geom.Vec3{X: 1}), c.near), b.level)
			}
			want := c.near
			x.do = func(_ *Player, got *Catch) {
				if c.change != nil {
					c.change(got)
				}
				want += max(got.XP, 0)
			}
			equal(t, "reels in", b.UseItem(p, false), true)
			items, points := b.things()
			equal(t, "stones", items["minecraft:stone"], 3)
			equal(t, "points", points, want)
			orbs := b.of("experience_orb")
			if c.orbs > 0 {
				equal(t, "orbs", len(orbs), c.orbs)
			}
			for _, e := range orbs {
				saved, _ := b.Save(e).Int32("Value")
				equal(t, "saved points", saved, e.Logic.(*Orb).Value)
			}
		})
	}
}

// TestReelKeepsAHugeFortune asks for more points than fit next to those that flow together with them.
func TestReelKeepsAHugeFortune(t *testing.T) {
	b, x, p, _ := bitten(t, "")
	b.rooms[0].set.MergeOrbs = 3
	b.enter(b.newOrb(p.Body.Pos, 50), b.level)
	x.do = func(_ *Player, c *Catch) { c.XP = math.MaxInt32 }
	equal(t, "reels in", b.UseItem(p, false), true)
	_, points := b.things()
	equal(t, "points", points, math.MaxInt32-mostInOrb+50)
}

func TestReelRollsOneToSixPoints(t *testing.T) {
	b, x, p, h := bitten(t, "")
	e, _ := b.bobber(p)
	x.no[CaughtFish], x.catch = true, nil
	for range 600 {
		b.reel(p, e, h, false)
	}
	seen := map[int32]int{}
	for _, c := range x.catch {
		seen[c.XP]++
	}
	for points := int32(1); points <= 6; points++ {
		if seen[points] < 60 {
			t.Errorf("%d times %d points", seen[points], points)
		}
	}
	equal(t, "different amounts", len(seen), 6)
}

// TestReelAsksForLoot checks what the loot table hears.
func TestReelAsksForLoot(t *testing.T) {
	for _, version := range ponds {
		b, _, p, h := bitten(t, version)
		l, e, rod, want := b.reelStones(1), b.level.Ents.ByID(p.line.hook), p.Inventory.Get(p.Held), float32(3)
		if luck := b.data.ID("minecraft:attribute", "minecraft:luck"); luck != registry.None {
			p.SetBase(luck, -2)
			want = 1
		} else if version != "" {
			t.Error(version, "has no luck")
		}
		h.luck, h.open = 3, true
		equal(t, version+": reels in", b.UseItem(p, false), true)
		equal(t, version+": tables", slices.Equal(l.seen, []key.Key{"minecraft:gameplay/fishing"}), true)
		equal(t, version+": luck", l.x.Luck, want)
		equal(t, version+": tool", l.x.Tool, rod)
		equal(t, version+": place", l.x.At, blockAt(e.Body.Pos))
		equal(t, version+": type", l.x.This.Type(), e.Type)
		equal(t, version+": open water", l.x.This.Detail("fishing_hook", "in_open_water"), any(true))
	}
}

func TestReelWithoutLoot(t *testing.T) {
	b, x, p, _ := bitten(t, "")
	b.reelStones(0)
	equal(t, "reels in", b.UseItem(p, false), true)
	equal(t, "last question", x.states[len(x.states)-1], ReelIn)
	items, points := b.things()
	equal(t, "things", len(items)+int(points), 0)
	equal(t, "wear", b.used(), 0)
}

func TestReelHeedsListeners(t *testing.T) {
	for name, c := range map[string]struct {
		do     func(b *lab, p *Player, c *Catch)
		stones int32
		wear   int32
	}{
		"more stones": {func(b *lab, _ *Player, c *Catch) { b.SetStack(c.Got, b.stack("stone", 5)) }, 5, 1},
		"no stones":   {func(b *lab, _ *Player, c *Catch) { b.SetStack(c.Got, item.Stack{}) }, 0, 1},
		"other tool":  {func(b *lab, p *Player, _ *Catch) { p.Inventory.Set(p.Held, b.stack("iron_shovel", 1)) }, 1, 0},
	} {
		b, x, p, _ := bitten(t, "")
		x.do = func(p *Player, got *Catch) { c.do(b, p, got) }
		equal(t, name+": reels in", b.UseItem(p, false), true)
		items, _ := b.things()
		equal(t, name+": stones", items["minecraft:stone"], c.stones)
		equal(t, name+": is there", len(b.of("item")) == 1, c.stones > 0)
		equal(t, name+": wear", b.used(), c.wear)
	}
}

// reelMover sends a player away as soon as its rod wears off.
type reelMover struct {
	*hears
	move func()
}

func (x reelMover) Wearing(_ *Player, _ item.Stack, _ uint8, _, points int32) int32 {
	x.move()
	return points
}

func TestReelBeforeAJourney(t *testing.T) {
	b, x, p, _ := bitten(t, "")
	from, away := p.Body.Pos, Place{Level: b.addLevel("minecraft:the_nether", 1), Pos: geom.Vec3{Y: 70}}
	b.env.Listener = reelMover{x, func() { b.Move(p.Entity, away) }}
	equal(t, "reels in", b.UseItem(p, false), true)
	m, _ := last[*out.Sound](b.audience.near)
	equal(t, "name of the sound", m.Name, "minecraft:entity.fishing_bobber.retrieve")
	equal(t, "place of the sound", m.At, from)
	items, points := b.things()
	equal(t, "stones left behind", items["minecraft:stone"], 1)
	if points < 1 || points > 6 {
		t.Errorf("%d points left behind", points)
	}
	for e := range b.rooms[1].ents.All() {
		equal(t, "is in the other level", e, p.Entity)
	}
}

// TestCatchesFlyAsMeasured: bobbers of the official server that lay so far from the feet of their player, how the catch left them, and for how
// many ticks it was there.
func TestCatchesFlyAsMeasured(t *testing.T) {
	for _, c := range []struct {
		far, up, speed, lift float64
		ticks                int
	}{
		{3, 0.4857259606370974, 0.3, 0.18803596170728404, 6},
		{9, 0.4507322004233387, 0.9, 0.2852235672373187, 10},
		{20, 0.4804379397965235, 2, 0.4058662722729542, 11},
		{6, 5.481808895323574, 0.6, 0.7762458512740141, 9},
		{6, 15.477284051365679, 0.6, 1.87366914080574, 10},
		{30, 0.476504968491831, 3, 0.48585617673520864, 11},
	} {
		b, x, p, _ := pond(t, "")
		b.reelStones(1)
		var got geom.Vec3
		x.do = func(_ *Player, c *Catch) {
			if c.State == CaughtFish {
				got = c.Got.Body.Vel
			}
		}
		place := geom.Vec3{X: 0.5, Y: 64 + math.Floor(c.up), Z: 3.5}
		stay := func() {
			b.setPlace(p.Entity, place, geom.Rot{})
			b.level.Ents.(*entity.Index).Moved(p.Entity)
		}
		stay()
		b.UseItem(p, false)
		e, h := b.bobber(p)
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: place.Y - c.up, Z: 3.5 + c.far}})
		h.phase, h.left = biting, 40
		b.UseItem(p, false)
		near(t, "speed aside", got.X, 0)
		near(t, "speed ahead", got.Z, -c.speed)
		near(t, "speed upwards", got.Y, c.lift)
		ticks := 0
		for ; ticks <= 20 && len(b.of("item")) > 0; ticks++ {
			stay()
			b.pass(1)
		}
		if ticks != c.ticks {
			t.Errorf("from %v away and %.2f below it takes %d ticks, want %d", c.far, c.up, ticks, c.ticks)
		}
	}
}

func TestReelPulls(t *testing.T) {
	put := func(name string) func(*lab) *entity.Entity {
		return func(b *lab) *entity.Entity {
			e, _ := b.put(name, 0.5, 64, -5.5)
			return e
		}
	}
	launch := func(name string) func(*lab) *entity.Entity {
		return func(b *lab) *entity.Entity { return b.launch(name, 0.5, 64, -5.5) }
	}
	for _, version := range ponds {
		for name, c := range map[string]struct {
			get   func(*lab) *entity.Entity
			moves bool
		}{
			"cow":      {put("cow"), true},
			"boat":     {launch("oak_boat"), true},
			"minecart": {launch("minecart"), true},
			"shulker":  {put("shulker"), false},
			"item": {func(b *lab) *entity.Entity {
				return b.DropItem(b.level, geom.Vec3{X: 0.5, Y: 64, Z: -5.5}, geom.Vec3{}, b.stack("stone", 1), 1000)
			}, true},
			"rider": {func(b *lab) *entity.Entity {
				e, _ := b.put("cow", 0.5, 64, -5.5)
				b.Seat(e, b.launch("minecart", 0.5, 64, -5.5))
				equal(t, "rides", e.Vehicle != 0, true)
				return e
			}, false},
		} {
			t.Run(version+" "+name, func(t *testing.T) {
				b, _, p, _ := pond(t, version)
				heard := &reelAudience{testAudience: b.audience}
				b.env.Audience = heard
				if name == "shulker" && b.Types.ID("minecraft:shulker") == registry.None {
					t.Skip("not in the made-up version")
				}
				o := c.get(b)
				b.UseItem(p, false)
				e, h := b.bobber(p)
				h.on = o.ID
				b.pass(2)
				from, away := o.Body.Vel, flat(o, p.Entity)
				equal(t, "reels in", b.UseItem(p, false), true)
				equal(t, "clients that hear of it", slices.Equal(heard.pulls, []*entity.Entity{e}), true)
				want := from
				if c.moves {
					to := p.Body.Pos
					want = plus(from, geom.Vec3{X: (to.X - e.Body.Pos.X) / 10, Y: (to.Y - e.Body.Pos.Y) / 10, Z: (to.Z - e.Body.Pos.Z) / 10})
				}
				if between(o.Body.Vel, want) > 1e-12 {
					t.Errorf("is pulled with %v, want %v", o.Body.Vel, want)
				}
				if b.pass(5); c.moves && flat(o, p.Entity) > away-0.3 {
					t.Errorf("gets from %v to %v blocks away", away, flat(o, p.Entity))
				}
			})
		}
	}
}

// TestReelPullsPlayers leaves the work to the client of the one who hangs on the hook.
func TestReelPullsPlayers(t *testing.T) {
	for _, version := range ponds {
		b, x, p, _ := pond(t, version)
		heard := &reelAudience{testAudience: b.audience}
		b.env.Audience = heard
		q, c := b.join("Bob", 0.5, 64, -5.5)
		b.UseItem(p, false)
		e, h := b.bobber(p)
		h.on = q.ID
		b.pass(1)
		was := q.Body.Vel
		c.got = nil
		equal(t, version+": reels in", b.UseItem(p, false), true)
		equal(t, version+": question", x.catch[len(x.catch)-1].Got, q.Entity)
		equal(t, version+": clients that hear of it", slices.Equal(heard.pulls, []*entity.Entity{e}), true)
		equal(t, version+": speed", q.Body.Vel, was)
		equal(t, version+": velocity packets", count[*out.EntityVelocity](c.got), 0)
	}
}

// TestReelLoot compares shares with those of the tables. Rods do not count as treasure, because they are junk as well.
func TestReelLoot(t *testing.T) {
	const rounds = 20_000
	fish := []key.Key{"minecraft:cod", "minecraft:salmon", "minecraft:tropical_fish", "minecraft:pufferfish"}
	treasure := []key.Key{"minecraft:name_tag", "minecraft:saddle", "minecraft:nautilus_shell", "minecraft:enchanted_book", "minecraft:bow"}
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, x, p, _ := pond(t, version)
			got := map[key.Key]int{}
			x.no[CaughtFish] = true
			x.do = func(_ *Player, c *Catch) {
				if x.states, x.catch = x.states[:0], x.catch[:0]; c.State == CaughtFish {
					got[b.data.Items[c.Got.Logic.(*Item).Stack.Item].Key]++
				}
			}
			luck, column := b.data.ID("minecraft:attribute", "minecraft:luck"), b.blocks.Column(geom.ChunkPos{})
			plain, lucky := b.stack("fishing_rod", 1), b.rod("luck_of_the_sea", 3)
			for _, c := range []struct {
				name           string
				rod            item.Stack
				luck           float64 // of the player
				open           bool
				biome          key.Key
				fish, treasure float64
			}{
				{"closed water", plain, 0, false, "minecraft:plains", 85. / 95, 0},
				{"closed water with luck", lucky, 0, false, "minecraft:plains", 82. / 86, 0},
				{"open water", plain, 0, true, "minecraft:plains", 0.85, 0.05 * 5 / 6},
				{"open water with luck", lucky, 0, true, "minecraft:plains", 82. / 97, 11. / 97 * 5 / 6},
				{"open water for a lucky player", plain, 3, true, "minecraft:plains", 82. / 97, 11. / 97 * 5 / 6},
				{"open water in the jungle", plain, 0, true, "minecraft:jungle", 0.85, 0.05 * 5 / 6},
			} {
				b.pass(1)
				p.Inventory.Set(p.Held, c.rod)
				p.SetBase(luck, c.luck)
				for i := range column.Sec {
					column.Sec[i].Biome = uint16(b.data.ID(biomes, c.biome))
				}
				b.UseItem(p, false)
				e, h := b.bobber(p)
				h.phase, h.open = biting, c.open
				clear(got)
				for range rounds {
					b.reel(p, e, h, false)
				}
				share := func(of []key.Key) (n float64) {
					for _, k := range of {
						n += float64(got[k])
					}
					return n / rounds
				}
				if n := share(fish); math.Abs(n-c.fish) > 0.01 {
					t.Errorf("%s: %.4f fish, want %.4f", c.name, n, c.fish)
				}
				if n := share(treasure); math.Abs(n-c.treasure) > 0.01 || !c.open && n > 0 {
					t.Errorf("%s: %.4f treasure, want %.4f", c.name, n, c.treasure)
				}
				equal(t, c.name+": bamboo", got["minecraft:bamboo"] > 0, c.biome == "minecraft:jungle")
				b.exit(e, entity.Discarded)
			}
		})
	}
}

// TestReelWholeTrip waits for a real bite.
func TestReelWholeTrip(t *testing.T) {
	for _, version := range ponds {
		t.Run(version, func(t *testing.T) {
			b, x, p, _ := pond(t, version)
			b.UseItem(p, false)
			_, h := b.bobber(p)
			b.until("a fish bites", 1500, func() bool { return h.phase == biting })
			equal(t, "reels in", b.UseItem(p, false), true)
			catch := x.catch[len(x.catch)-1]
			equal(t, "state", catch.State, CaughtFish)
			st := catch.Got.Logic.(*Item).Stack
			b.until("fish and points arrive", 60, func() bool { return len(b.of("item"))+len(b.of("experience_orb")) == 0 })
			equal(t, "in the inventory", slices.ContainsFunc(p.Inventory.(*testInventory).slots[1:mainSlots], func(got item.Stack) bool { return got.Item == st.Item && got.Count == st.Count }), true)
			equal(t, "points", p.XP.Total, catch.XP)
			equal(t, "wear", b.env.Items.Damage(p.Inventory.Get(p.Held)), 1)
		})
	}
}
