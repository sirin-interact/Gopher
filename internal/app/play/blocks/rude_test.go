package blocks

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

// rude is a listener that does something in the middle of what it is asked about. do gets the name of the method, the place and who is at work.
type rude struct {
	wants   Frequent
	do      func(what string, at Place, by *entity.Entity)
	asked   func(what string, by *entity.Entity) // about everybody, also in the middle of do
	act     string                               // what began it
	refuses bool
	busy    bool
}

func (x *rude) hears(what string, at Place, by *entity.Entity) bool {
	if by != nil && x.asked != nil {
		x.asked(what, by)
	}
	if x.busy {
		return true
	}
	if x.do == nil {
		return !x.refuses
	}
	x.busy = true
	x.do(what, at, by)
	x.busy = false
	return !x.refuses
}

func (x *rude) player(what string, at Place, p Player) bool {
	if p == nil {
		return x.hears(what, at, nil)
	}
	return x.hears(what, at, p.Body())
}

func (x *rude) Wants() Frequent                         { return x.wants }
func (x *rude) Updating(at Place, _ geom.BlockPos) bool { return x.hears("Updating", at, nil) }
func (x *rude) Noising(l *tick.Level, _ registry.ID, at geom.Vec3, by *entity.Entity, _ *int32) bool {
	return x.hears("Noising", Place{Level: l, Pos: block.At(at)}, by)
}
func (x *rude) Hearing(at Place, _ registry.ID, by *entity.Entity) bool {
	return x.hears("Hearing", at, by)
}
func (x *rude) Blooming(at Place, _ *int32) bool { return x.hears("Blooming", at, nil) }
func (x *rude) Refilling(at Place, by *entity.Entity, _ bool) bool {
	return x.hears("Refilling", at, by)
}
func (x *rude) Powering(at Place, _ int, _ *int) { x.hears("Powering", at, nil) }
func (x *rude) Damaging(p Player, at Place, _ geom.Face, _ *bool) bool {
	return x.player("Damaging", at, p)
}
func (x *rude) Breaking(p Player, b *Break) bool { return x.player("Breaking", b.Place, p) }
func (x *rude) Placing(p Player, at Place, _ registry.State, _ []Change, _ geom.BlockPos, _ bool) bool {
	return x.player("Placing", at, p)
}
func (x *rude) Using(p Player, at Place, _ *Click) (bool, bool) {
	ok := x.player("Using", at, p)
	return ok, ok
}
func (x *rude) Filling(p Player, at Place, _ geom.BlockPos, _ geom.Face, _, _ bool, _ *item.Stack) bool {
	return x.player("Filling", at, p)
}
func (x *rude) Writing(p Player, at Place, _ bool, _ *[4]text.Text) bool {
	return x.player("Writing", at, p)
}
func (x *rude) Becoming(at Place, _ registry.State, _ Reason, _ geom.BlockPos) bool {
	return x.hears("Becoming", at, nil)
}
func (x *rude) Forming(at Place, _ registry.State, by *entity.Entity) bool {
	return x.hears("Forming", at, by)
}
func (x *rude) Flowing(at Place, to geom.BlockPos, _ geom.Face) bool {
	at.Pos = to
	return x.hears("Flowing", at, nil)
}
func (x *rude) Decaying(at Place) bool                 { return x.hears("Decaying", at, nil) }
func (x *rude) Burning(at Place, _ geom.BlockPos) bool { return x.hears("Burning", at, nil) }
func (x *rude) Igniting(at Place, _ Spark, by *entity.Entity, _ geom.BlockPos) bool {
	return x.hears("Igniting", at, by)
}
func (x *rude) Growing(g *Growth) bool { return x.hears("Growing", g.Place, nil) }
func (x *rude) Fertilizing(p Player, at Place, _ *[]Change) bool {
	return x.player("Fertilizing", at, p)
}
func (x *rude) Moving(at Place, _ geom.Face, _ bool, _ []geom.BlockPos) bool {
	return x.hears("Moving", at, nil)
}
func (x *rude) Exploding(b *Blast) bool {
	return x.hears("Exploding", Place{Level: b.Level, Pos: block.At(b.At)}, b.Source)
}
func (x *rude) Priming(e *entity.Entity, _ *float32, _ *bool) bool {
	return x.hears("Priming", Place{Pos: block.At(e.Body.Pos)}, e)
}
func (x *rude) Touching(e *entity.Entity, at Place, _ registry.State) bool {
	return x.hears("Touching", at, e)
}
func (x *rude) Triggering(e *entity.Entity, at Place) bool { return x.hears("Triggering", at, e) }
func (x *rude) Dispensing(at Place, onto *entity.Entity, _ *item.Stack, _ *geom.Vec3) bool {
	return x.hears("Dispensing", at, onto)
}
func (x *rude) Cooking(at Place, _ item.Stack, _ *item.Stack, _ key.Key) bool {
	return x.hears("Cooking", at, nil)
}
func (x *rude) Transferring(from, to Place, _ *item.Stack, pull bool) bool {
	if pull {
		from = to
	}
	return x.hears("Transferring", from, nil)
}
func (x *rude) Searching(at Place, _ *Place, _, _ bool) ([]Inventory, bool) {
	x.hears("Searching", at, nil)
	return nil, false
}
func (x *rude) Offering(from, _ Place, _ bool, _ *uint64) { x.hears("Offering", from, nil) }
func (x *rude) Advancing(at, _ Place, _ int, _, _ item.Stack) bool {
	return x.hears("Advancing", at, nil)
}
func (x *rude) Lifted(at Place, e *entity.Entity, _ geom.Vec3, _ float64) { x.hears("Lifted", at, e) }
func (x *rude) Collecting(at Place, e *entity.Entity) bool                { return x.hears("Collecting", at, e) }
func (x *rude) Wearing(p Player, _ bool, _, points int32) int32 {
	x.player("Wearing", Place{Pos: Nowhere}, p)
	return points
}
func (x *rude) Signing(p Player, at Place, _ bool, _ string) bool { return x.player("Signing", at, p) }
func (x *rude) Pouring(at Place, _ *registry.State, _ Pour, by *entity.Entity) bool {
	return x.hears("Pouring", at, by)
}
func (x *rude) Ringing(at Place, _ geom.Face, by *entity.Entity) bool {
	return x.hears("Ringing", at, by)
}
func (x *rude) Blessing(at Place, e *entity.Entity, _ *Blessing) bool {
	return x.hears("Blessing", at, e)
}
func (x *rude) Opening(l *tick.Level, by *entity.Entity, _ Doorway, _ *[]Change) bool {
	return x.hears("Opening", Place{Level: l, Pos: Nowhere}, by)
}
func (x *rude) Storing(p Player, at Place, _ *item.Stack) bool { return x.player("Storing", at, p) }
func (x *rude) Harvesting(p Player, at Place, _ bool, _ *[]item.Stack) bool {
	return x.player("Harvesting", at, p)
}
func (x *rude) Shearing(p Player, at Place, _ item.Stack, _ bool, _ *[]item.Stack) bool {
	return x.player("Shearing", at, p)
}
func (x *rude) Potting(p Player, at Place, _ item.Stack, _ bool) bool {
	return x.player("Potting", at, p)
}
func (x *rude) Crafting(at Place, _ key.Key, _ *item.Stack) bool {
	return x.hears("Crafting", at, nil)
}
func (x *rude) Working(at Place) Worker {
	x.hears("Working", at, nil)
	return nil
}

func (x *rude) Fitting(p Player, at Place, _, fits bool) bool {
	return x.player("Fitting", at, p) && fits
}
func (x *rude) Yielding(p Player, at Place, items []*entity.Entity) []*entity.Entity {
	x.player("Yielding", at, p)
	return items
}
func (x *rude) Aborting(p Player, at Place)              { x.player("Aborting", at, p) }
func (x *rude) Cracking(p Player, at Place, _ int8)      { x.player("Cracking", at, p) }
func (x *rude) Wrecking(at Place, _ *Wreck) bool         { return x.hears("Wrecking", at, nil) }
func (x *rude) Playing(at Place, _ *registry.State) bool { return x.hears("Playing", at, nil) }
func (x *rude) Ousting(at Place, _ geom.BlockPos, _ *[]item.Stack, _ *int32) {
	x.hears("Ousting", at, nil)
}
func (x *rude) Levelling(at Place, _ *registry.State) bool { return x.hears("Levelling", at, nil) }
func (x *rude) Soaking(at Place, _ *[]Change) bool         { return x.hears("Soaking", at, nil) }
func (x *rude) Lighting(at Place, _ Fuse, by *entity.Entity, _ geom.BlockPos) bool {
	return x.hears("Lighting", at, by)
}
func (x *rude) Grilling(at Place, _ item.Stack, _ key.Key, ticks int32) int32 {
	x.hears("Grilling", at, nil)
	return ticks
}
func (x *rude) Aiming(at Place, _ geom.Face, by *entity.Entity, _ *int) bool {
	return x.hears("Aiming", at, by)
}
func (x *rude) Composting(at Place, _ item.Stack, by *entity.Entity, _ *int32) bool {
	return x.hears("Composting", at, by)
}
func (x *rude) Shining(at Place, _ bool)                    { x.hears("Shining", at, nil) }
func (x *rude) Choosing(at Place, _ int, _ item.Stack) bool { return x.hears("Choosing", at, nil) }
func (x *rude) Missing(at Place) bool                       { return x.hears("Missing", at, nil) }
func (x *rude) Ejecting(at Place, p Player, _ key.Key, _ *[]item.Stack) bool {
	return x.player("Ejecting", at, p)
}
func (x *rude) Displaying(at Place, _ *item.Stack) bool  { return x.hears("Displaying", at, nil) }
func (x *rude) Entering(e *entity.Entity, at Place) bool { return x.hears("Entering", at, e) }
func (x *rude) Crossing(e *entity.Entity, at Place) bool { return x.hears("Crossing", at, e) }
func (x *rude) Bursting(p Player, at Place, _ bool) bool { return x.player("Bursting", at, p) }
func (x *rude) Turning(at Place, p Player, _ int) bool   { return x.player("Turning", at, p) }

// company is a crowd whose beings the same listener hears of. lost is told of everybody who gets something done to it and is not there any more.
type company struct {
	*crowd
	x    *rude
	lost func(what string, e *entity.Entity)
}

func (c company) on(l *tick.Level, what string, at pos, e *entity.Entity) bool {
	return c.x.hears(what, Place{Level: l, Pos: at}, e)
}

func (c company) meant(what string, e *entity.Entity) {
	if e != nil && c.lost != nil && !c.scene.l.has(e) {
		c.lost(what, e)
	}
}

func (c company) Spawn(l *tick.Level, kind registry.ID, at, speed geom.Vec3, logic any) *entity.Entity {
	e := c.crowd.Spawn(l, kind, at, speed, logic)
	c.on(l, "Spawn", block.At(at), e)
	return e
}
func (c company) Fall(at Place, kind registry.ID, to registry.State, logic any, leave func()) *entity.Entity {
	if !c.x.hears("Falling", at, nil) {
		return nil
	}
	leave()
	e := c.crowd.Spawn(at.Level, kind, at.Pos.Foot(), geom.Vec3{}, logic)
	if !c.on(at.Level, "Spawn", at.Pos, e) {
		c.crowd.Erase(e, "DESPAWN")
		return nil
	}
	return e
}
func (c company) Hatch(l *tick.Level, kind key.Key, at geom.Vec3, why string) bool {
	return c.crowd.Hatch(l, kind, at, why) && c.on(l, "Hatch", block.At(at), nil)
}
func (c company) Build(l *tick.Level, kind key.Key, at geom.Vec3, why string, of []geom.BlockPos) bool {
	return c.crowd.Build(l, kind, at, why, of) && c.on(l, "Build", of[c.scene.b.rand.IntN(len(of))], nil)
}
func (c company) Revive(l *tick.Level, at geom.Vec3, yaw float32, name any) bool {
	return c.crowd.Revive(l, at, yaw, name) && c.on(l, "Revive", block.At(at), nil)
}
func (c company) Release(at Place, b *Brood) Birth {
	birth := c.crowd.Release(at, b)
	c.x.hears("Release", at, b.Born)
	return birth
}
func (c company) LeaveHive(l *tick.Level, door geom.BlockPos, bee *nbt.Compound, angryAt *entity.Entity) bool {
	return c.crowd.LeaveHive(l, door, bee, angryAt) && c.on(l, "LeaveHive", door, nil)
}
func (c company) Pop(l *tick.Level, p geom.BlockPos, s item.Stack) {
	c.crowd.Pop(l, p, s)
	c.on(l, "Pop", p, nil)
}
func (c company) Throw(l *tick.Level, at, speed geom.Vec3, s item.Stack) {
	c.crowd.Throw(l, at, speed, s)
	c.on(l, "Throw", block.At(at), nil)
}
func (c company) Serve(l *tick.Level, at, speed geom.Vec3, s item.Stack) {
	c.crowd.Serve(l, at, speed, s)
	c.on(l, "Serve", block.At(at), nil)
}
func (c company) Hurt(e *entity.Entity, damage key.Key, amount float32, by, direct *entity.Entity) {
	c.meant("Hurt", e)
	c.crowd.Hurt(e, damage, amount, by, direct)
	c.on(c.scene.l.Level, "Hurt", block.At(e.Body.Pos), e)
}
func (c company) Blow(e *entity.Entity, damage key.Key, amount float32, by, direct *entity.Entity, from *geom.Vec3) bool {
	c.Hurt(e, damage, amount, by, direct)
	return true
}
func (c company) Afflict(e *entity.Entity, effect key.Key, level, ticks int32, ambient bool, cause string) {
	c.meant("Afflict", e)
	c.crowd.Afflict(e, effect, level, ticks, ambient, cause)
	c.on(c.scene.l.Level, "Afflict", Nowhere, e)
}
func (c company) Push(e *entity.Entity, v geom.Vec3) {
	c.meant("Push", e)
	c.crowd.Push(e, v)
}
func (c company) SetStack(l *tick.Level, e *entity.Entity, s item.Stack) {
	c.crowd.SetStack(l, e, s)
	c.on(l, "SetStack", block.At(e.Body.Pos), e)
}
func (c company) Lift(e *entity.Entity, up float64) {
	c.meant("Lift", e)
	c.crowd.Lift(e, up)
	c.on(c.scene.l.Level, "Lift", Nowhere, e)
}
func (c company) InPortal(e *entity.Entity, at Place) {
	c.meant("InPortal", e)
	c.crowd.InPortal(e, at)
}
func (c company) CreakingBreaks(e, by *entity.Entity) {
	c.crowd.CreakingBreaks(e, by)
	c.on(c.scene.l.Level, "CreakingBreaks", Nowhere, e)
}

// presents gives one stack more for everything that a block leaves.
type presents struct{ Spoils }

func (x presents) Drops(l *tick.Level, dst []item.Stack, b *Broken) []item.Stack {
	return append(x.Spoils.Drops(l, dst, b), item.Stack{Item: 1, Count: 1})
}

func (x presents) Roll(l *tick.Level, dst []item.Stack, table key.Key, b *Broken) []item.Stack {
	return append(dst, item.Stack{Item: 1, Count: 1})
}

// full gives loot, of which the listener hears.
type full struct {
	Goods
	x *rude
}

func (g full) Fill(at Place, table key.Key, seed int64, by *entity.Entity, into Inventory) {
	g.x.hears("Fill", at, by)
	g.Goods.Fill(at, table, seed, by, into)
}

// eater is a builder whose meals the listener hears of.
type eater struct {
	*builder
	x *rude
}

func (p eater) Feed(points int32, saturation float32) bool {
	return p.builder.Feed(points, saturation) && p.x.hears("Feed", Place{Level: p.level, Pos: Nowhere}, p.body)
}

func rudely(t testing.TB, d *registry.Data, change ...func(*Env)) (*scene, *rude) {
	x := &rude{wants: Updates | Currents | Works | Noises | Hearings | Yields | Insides | Levels | Transfers | Searches | Offers | Geysers}
	s := sceneOf(t, d, "minecraft:overworld", append(change, func(e *Env) {
		e.Listener, e.Beings, e.Spoils, e.Goods = x, company{crowd: e.Beings.(*crowd), x: x}, presents{e.Spoils}, full{e.Goods, x}
	})...).floor()
	s.b.hot = x.wants
	return s, x
}

// rock is what nothing in the game takes away.
const rock = "bedrock"

// TestNothingGoesOnWithBlocksThatChanged puts bedrock at the places that others hear of, which nothing may replace afterwards. Only a block that begins to fall takes along
// what has come into its place, as on Paper: see TestSandFallsAsPluginsWant.
func TestNothingGoesOnWithBlocksThatChanged(t *testing.T) {
	failed := map[string]string{}
	for seed := range uint64(60) {
		s, x := rudely(t, usualVersion(t), func(e *Env) { e.Chained = 2000 })
		r := dice(seed + 500)
		if seed%2 == 0 { // or most of what happens comes from the updates
			x.wants &^= Updates | Noises
		}
		rocks, here, left := map[pos]string{}, s.state(rock), 0
		x.do = func(what string, at Place, by *entity.Entity) {
			if what == "Exploding" { // which takes whatever is at its places by then
				clear(rocks)
				left = 0
			}
			if was := s.l.get(at.Pos); left > 0 && what != "Falling" && r.IntN(6) == 0 && was != here && s.l.inside(at.Pos) && s.l.loaded(at.Pos) {
				left--
				if s.b.Set(s.l.Level, at.Pos, here, r.IntN(2) == 0); s.l.get(at.Pos) == here {
					rocks[at.Pos] = what + " of " + calledIn(s, at.State) + " at " + calledIn(s, was)
				}
			}
		}
		s.random = true
		s.rules["minecraft:random_tick_speed"] = 100
		s.sky.rain = seed%4 < 2
		p := s.player()
		random := func() pos { return p3(r.Int32N(10)-5, r.Int32N(5), r.Int32N(10)-5) }
		for range 400 {
			left = 0
			at := random()
			if delete(rocks, at); r.IntN(3) == 0 || s.l.get(at) == here {
				s.b.Set(s.l.Level, at, registry.State(r.IntN(len(s.data.States))), true)
			}
			left = 3
			randomAct(s, p, x, r, at)
			s.run(1)
			for q, how := range rocks {
				if s.l.get(q) != here {
					delete(rocks, q)
					if why := how + " is " + s.name(q); failed[why] == "" {
						failed[why] = fmt.Sprintf("seed %d, %s", seed, x.act)
					}
				}
			}
		}
		s.b.StopDigging(p)
	}
	for _, why := range slices.Sorted(maps.Keys(failed)) {
		t.Errorf("%s (%s)", why, failed[why])
	}
}

// another adds a level of stone in which nobody is.
func (s *scene) another() *level {
	s.t.Helper()
	dim := &world.Dimension{Key: "test:other", Type: s.l.Dim.Type, MinY: s.l.Dim.MinY, Sections: s.l.Dim.Sections}
	states, err := world.NewStates(s.data)
	if err != nil {
		s.t.Fatal(err)
	}
	arena, err := offheap.New[world.Class, world.Ref](16<<20, nil)
	if err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() { arena.Close() })
	if err := dim.Bind(arena, states); err != nil {
		s.t.Fatal(err)
	}
	w := world.New(dim)
	for x := int32(-1); x < 1; x++ {
		for z := int32(-1); z < 1; z++ {
			c := dim.NewColumn(geom.ChunkPos{X: x, Z: z})
			c.Status = world.Full
			if err := w.Add(c); err != nil {
				s.t.Fatal(err)
			}
		}
	}
	l := &tick.Level{Index: 1, Dim: dim, Blocks: w, Ents: entity.NewIndex(dim.Key)}
	s.b.AddLevel(l, w)
	return s.b.of(l)
}

// send takes a being to another level, as a player goes there.
func (s *scene) send(e *entity.Entity, to *level) {
	s.crowd.store.Remove(e.ID, entity.ChangedWorld)
	to.Ents.Add(e)
}

// TestNobodyIsMeantWhoIsNotThere takes beings away, or to another level, while others hear of them.
func TestNobodyIsMeantWhoIsNotThere(t *testing.T) {
	failed := map[string]string{}
	for seed := range uint64(60) {
		s, x := rudely(t, usualVersion(t), func(e *Env) { e.Chained = 2000 })
		other, r := s.another(), dice(seed+900)
		ground := s.state("short_grass")
		for y := range int32(6) {
			for a := int32(-6); a < 6; a++ {
				for b := int32(-6); b < 6; b++ {
					other.world.Set(p3(a, y, b), ground)
				}
			}
		}
		if seed%2 == 0 {
			x.wants &^= Updates | Noises
		}
		p, last, left := s.player(), "", 0
		c := s.b.env.Beings.(company)
		c.lost = func(what string, e *entity.Entity) {
			if why := what + " of " + string(s.data.Entities[e.Type].Key) + " after " + last; failed[why] == "" {
				failed[why] = fmt.Sprintf("seed %d, %s", seed, x.act)
			}
		}
		x.asked = func(what string, e *entity.Entity) {
			switch what {
			case "Cracking", "Aborting", "Yielding", "Noising", "Hearing": // which end what somebody has begun
			default:
				c.meant("a word about "+what, e)
			}
		}
		s.b.env.Beings = c
		var herd []*entity.Entity
		x.do = func(what string, at Place, by *entity.Entity) {
			if left == 0 || r.IntN(4) > 0 {
				return
			}
			left--
			e := by
			if e == nil || r.IntN(2) == 0 {
				e = append(herd, p.body)[r.IntN(len(herd)+1)]
			}
			if !s.l.has(e) {
				return
			}
			if last = what; e == p.body {
				p.level = other.Level
			}
			if e.Type == s.b.known.player && r.IntN(3) > 0 || e == p.body {
				s.send(e, other)
			} else {
				s.crowd.store.Remove(e.ID, entity.Discarded)
			}
		}
		s.random = true
		s.rules["minecraft:random_tick_speed"] = 100
		random := func() pos { return p3(r.Int32N(10)-5, r.Int32N(5), r.Int32N(10)-5) }
		for range 300 {
			left = 0
			at := random()
			if r.IntN(3) == 0 {
				s.b.Set(s.l.Level, at, registry.State(r.IntN(len(s.data.States))), true)
			}
			herd = slices.DeleteFunc(herd, func(e *entity.Entity) bool { return !s.l.has(e) })
			for len(herd) < 8 {
				herd = append(herd, s.crowd.add([]string{"cow", "player", "minecart", "oak_boat"}[r.IntN(4)], block.Middle(random())))
			}
			if !s.l.has(p.body) {
				other.Ents.Remove(p.body.ID, entity.ChangedWorld)
				s.crowd.store.Add(p.body)
				p.level = s.l.Level
			}
			left, last = 2, ""
			randomAct(s, p, x, r, at)
			s.run(1)
			for a := int32(-6); a < 6; a++ {
				for y := range int32(6) {
					for b := int32(-6); b < 6; b++ {
						if q := p3(a, y, b); other.get(q) != ground {
							other.world.Set(q, ground)
							failed["another level after "+last+" "+strings.Fields(x.act)[0]] = fmt.Sprintf("seed %d, %s", seed, x.act)
						}
					}
				}
			}
		}
		s.b.StopDigging(p)
	}
	for _, why := range slices.Sorted(maps.Keys(failed)) {
		t.Errorf("%s (%s)", why, failed[why])
	}
}

func calledIn(s *scene, st state) string {
	return strings.TrimPrefix(string(s.data.BlockOf(st).Key), "minecraft:")
}

// randomAct lets a player or somebody else do something near a place.
func randomAct(s *scene, p *builder, x *rude, r *rand.Rand, at pos) {
	cursor := [3]float32{r.Float32(), r.Float32(), r.Float32()}
	switch r.IntN(7) {
	case 0, 1, 2:
		p.creative = r.IntN(4) == 0
		p.stand(float64(at.X)+0.5, float64(at.Y)+1, float64(at.Z)+0.5, r.Float32()*360, r.Float32()*180-90)
		p.hands[0] = item.Stack{Item: registry.ID(1 + r.IntN(len(s.data.Items)-1)), Count: 1 + r.Int32N(3)}
		if r.IntN(3) == 0 {
			p.hands[0] = item.Stack{}
		}
		x.act = "click with " + p.holds()
		s.b.UseOn(eater{p, x}, &in.UseOn{Pos: at, Face: geom.Face(r.IntN(6)), Cursor: cursor})
		if p.level == s.l.Level {
			s.b.Use(p, false)
		}
	case 3:
		p.creative, x.act = false, "dig"
		s.b.Dig(p, &in.Dig{Action: in.DigAction(r.IntN(3)), Pos: at, Face: geom.Face(r.IntN(6))})
	case 4:
		x.act = "explosion"
		s.b.Explode(s.l.Level, Explosion{At: block.Middle(at), Power: 1 + r.Float32()*2, Fire: r.IntN(2) == 0, Decay: true})
	case 5:
		x.act = "store"
		if d := s.l.storageAt(at); d != nil {
			d.Inventory.Set(r.IntN(d.Inventory.Len()), item.Stack{Item: registry.ID(1 + r.IntN(len(s.data.Items)-1)), Count: 3})
		}
	default:
		x.act = []string{"cow", "arrow", "minecart", "oak_boat", "trident"}[r.IntN(5)]
		e := s.crowd.add(x.act, block.Middle(at))
		e.Body.OnGround, s.crowd.burning = true, r.IntN(2) == 0
		s.b.Inside(s.l.Level, e)
		s.b.Step(s.l.Level, at, e)
		s.b.Land(s.l.Level, at, e, r.Float64()*10)
		s.b.Strike(s.l.Level, at, geom.Face(r.IntN(6)), block.Middle(at), e)
		s.crowd.Remove(s.l.Level, e)
	}
}

// once has a listener do something the first time it hears of what.
func (x *rude) once(what string, do func()) {
	x.do = func(now string, _ Place, _ *entity.Entity) {
		if now == what {
			x.do = nil
			do()
		}
	}
}

// TestBlockIsAnotherOneByNow lets a listener put bedrock in the place of a block just before that would be replaced.
func TestBlockIsAnotherOneByNow(t *testing.T) { eachVersion(t, blockIsAnotherOne) }

func blockIsAnotherOne(t *testing.T, d *registry.Data) {
	at := p3(0, 3, 0)
	beside, below, above := block.Next(at, geom.West), block.Next(at, geom.Down), block.Next(at, geom.Up)
	reacts := func(s *scene) { s.b.Notify(s.l.Level, beside, block.Air) }
	chorus := func(roof string, refuses bool) func(*scene, *builder, *rude) {
		return func(s *scene, _ *builder, x *rude) {
			s.fill(p3(-3, 1, -3), p3(3, 2, 3), "air")
			s.raw(below, "end_stone")
			s.raw(block.Next(above, geom.Up), roof)
			x.refuses = refuses
			for i := 0; i < 100 && x.do != nil; i++ {
				s.raw(at, "chorus_flower")
				randomChorus(s.l, at, s.l.get(at))
			}
		}
	}
	for name, c := range map[string]struct {
		block, when string
		act         func(s *scene, p *builder, x *rude)
	}{
		"TNT with a signal": {"tnt", "Spawn", func(s *scene, _ *builder, _ *rude) { s.raw(beside, "redstone_block"); reacts(s) }},
		"TNT and flint":     {"tnt", "Spawn", func(_ *scene, p *builder, _ *rude) { p.hold("flint_and_steel", 1); p.click(at, geom.Up) }},
		"cake": {"cake", "Feed", func(s *scene, p *builder, x *rude) {
			s.b.UseOn(eater{p, x}, &in.UseOn{Pos: at, Face: geom.Up, Cursor: [3]float32{0.5, 0.5, 0.5}})
		}},
		"cake with a candle": {"candle_cake", "Feed", func(s *scene, p *builder, x *rude) {
			s.b.UseOn(eater{p, x}, &in.UseOn{Pos: at, Face: geom.Up, Cursor: [3]float32{0.5, 0.2, 0.5}})
			if len(s.crowd.dropped) > 0 {
				s.t.Errorf("a cake that has gone drops %v", s.crowd.dropped)
			}
		}},
		"cake that loses its candle": {"candle_cake", "Pop", func(s *scene, p *builder, _ *rude) { p.clickAt(at, geom.North, 0.5, 0.2, 0) }},
		"note block":                 {"note_block", "Noising", func(s *scene, _ *builder, _ *rude) { s.raw(beside, "redstone_block"); reacts(s) }},
		"berries":                    {"sweet_berry_bush[age=3]", "Pop", func(_ *scene, p *builder, _ *rude) { p.click(at, geom.North) }},
		"berries of a vine":          {"cave_vines[berries=true]", "Pop", func(_ *scene, p *builder, _ *rude) { p.click(at, geom.North) }},
		"leaves":                     {"oak_leaves[distance=7]", "Pop", func(s *scene, _ *builder, _ *rude) { randomLeaves(s.l, at, s.l.get(at)) }},
		"rail without ground":        {"rail", "Pop", func(s *scene, _ *builder, _ *rude) { s.raw(below, "air"); reacts(s) }},
		"hive without honey":         {"bee_nest[honey_level=5]", "Pop", func(_ *scene, p *builder, _ *rude) { p.hold("shears", 1); p.click(at, geom.North) }},
		"hive and a dispenser":       {"bee_nest[honey_level=5]", "Pop", func(s *scene, _ *builder, _ *rude) { s.l.combs(at, item.Stack{}) }},
		"sugar cane":                 {"sugar_cane[age=15]", "Becoming", func(s *scene, _ *builder, _ *rude) { randomCane(s.l, at, s.l.get(at)) }},
		"cactus":                     {"cactus[age=15]", "Becoming", func(s *scene, _ *builder, _ *rude) { randomCactus(s.l, at, s.l.get(at)) }},
		"chorus that rises":          {"chorus_flower", "Becoming", chorus("air", false)},
		"chorus that spreads":        {"chorus_flower", "Becoming", chorus("stone", false)},
		"chorus that dies":           {"chorus_flower", "Becoming", chorus("stone", true)},
		"dripstone that grows": {"air", "Updating", func(s *scene, _ *builder, _ *rude) {
			s.raw(above, "pointed_dripstone[vertical_direction=down]")
			s.l.lengthen(above, geom.Down, s.l.get(above))
		}},
		"torch in water": {"torch", "Ousting", func(s *scene, _ *builder, _ *rude) {
			s.put(beside, "water")
			s.run(12)
		}},
		"torch before a piston": {"torch", "Ousting", func(s *scene, _ *builder, _ *rude) {
			s.put(beside, "piston[facing=east]")
			s.put(block.Next(beside, geom.West), "redstone_block")
			s.run(5)
		}},
		"piston below a stone and a torch": {"piston[facing=up]", "Ousting", func(s *scene, _ *builder, _ *rude) {
			s.raw(above, "stone")
			s.raw(block.Next(above, geom.Up), "torch")
			s.put(beside, "redstone_block")
			s.run(5)
			s.expect(above, "stone")
		}},
		"gold between a piston and a torch": {"gold_block", "Ousting", func(s *scene, _ *builder, _ *rude) {
			s.raw(block.Next(at, geom.East), "torch")
			s.put(beside, "piston[facing=east]")
			s.put(block.Next(beside, geom.West), "redstone_block")
			s.run(5)
		}},
		"suspicious sand": {"suspicious_sand", "Throw", func(s *scene, p *builder, _ *rude) {
			s.l.ensureEntity(at, s.l.get(at))
			s.l.dataAt(at).(*dusty).content.Set(0, s.item("stone", 1))
			for range brushStrokes * brushPause {
				s.b.Brush(s.l.Level, at, geom.Up, p.body, item.Stack{})
				s.run(1)
			}
		}},
		"suspicious sand that falls": {"suspicious_sand[dusted=2]", "Updating", func(s *scene, _ *builder, _ *rude) {
			s.raw(below, "air")
			s.l.ensureEntity(at, s.l.get(at))
			tickBrushable(s.l, at, s.l.get(at))
		}},
		"string that an arrow flies through": {"tripwire[attached=true]", "Triggering", func(s *scene, _ *builder, _ *rude) {
			arrow := s.crowd.add("arrow", geom.Vec3{X: float64(at.X) + 3, Y: float64(at.Y) + 0.1, Z: float64(at.Z) + 0.5})
			s.b.Through(s.l.Level, arrow, geom.Vec3{X: float64(at.X) - 2, Y: float64(at.Y) + 0.1, Z: float64(at.Z) + 0.5}, arrow.Body.Pos)
		}},
		"ore that somebody lights": {"redstone_ore", "Touching", func(s *scene, _ *builder, _ *rude) {
			s.b.Step(s.l.Level, at, s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 4, Z: 0.5}))
		}},
		"leaf that an arrow hits": {"big_dripleaf", "Touching", func(s *scene, _ *builder, _ *rude) {
			struckDripleaf(s.l, at, s.l.get(at), s.crowd.add("arrow", geom.Vec3{X: 0.5, Y: 4, Z: 0.5}), geom.Up, geom.Vec3{})
		}},
		"torch in a bucket of water": {"torch", "Wrecking", func(s *scene, p *builder, _ *rude) { s.l.pourInto(at, s.state("water"), 0, p, nil) }},
		"button":                     {"oak_button[powered=true,face=floor]", "Powering", func(s *scene, _ *builder, _ *rude) { tickButton(s.l, at, s.l.get(at)) }},
		"hook that is free":          {"tripwire_hook[attached=true,powered=true,facing=east]", "Powering", func(s *scene, _ *builder, _ *rude) { tickHook(s.l, at, s.l.get(at)) }},
		"sensor that hears":          {"sculk_sensor", "Powering", func(s *scene, _ *builder, _ *rude) { s.l.activate(at, s.l.get(at), 5, 1, nil) }},
		"sensor that calms down":     {"sculk_sensor[sculk_sensor_phase=active,power=5]", "Powering", func(s *scene, _ *builder, _ *rude) { tickSensor(s.l, at, s.l.get(at)) }},
		"ore that goes out":          {"redstone_ore[lit=true]", "Becoming", func(s *scene, _ *builder, _ *rude) { randomOre(s.l, at, s.l.get(at)) }},
		"ice that cracks": {"brittle_ice", "Becoming", func(s *scene, _ *builder, _ *rude) {
			s.l.crack(at, s.l.get(at), s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 4, Z: 0.5}))
		}},
		"heart of a creaking": {"creaking_heart", "CreakingBreaks", func(s *scene, _ *builder, _ *rude) {
			s.ownHeart(at)
			s.b.Explode(s.l.Level, Explosion{At: block.Middle(block.Next(at, geom.Up)), Power: 4})
		}},
		"catalyst":                     {"sculk_catalyst", "Blooming", func(s *scene, _ *builder, _ *rude) { s.b.Dies(s.l.Level, block.Middle(at), 5) }},
		"statue that comes to life":    {"copper_golem_statue", "Revive", func(_ *scene, p *builder, _ *rude) { p.hold("iron_axe", 1); p.click(at, geom.Up) }},
		"water that a sponge soaks up": {"water", "Updating", func(s *scene, _ *builder, _ *rude) { s.put(beside, "sponge") }},
		"plant that a sponge soaks up": {"seagrass", "Pop", func(s *scene, _ *builder, _ *rude) { s.put(beside, "sponge") }},
	} {
		t.Run(name, func(t *testing.T) {
			lacks(t, d, c.block)
			s, x := rudely(t, d)
			s.fill(p3(-12, 1, -12), p3(12, 2, 12), "stone")
			s.raw(below, "sand")
			s.b.Set(s.l.Level, at, s.state(c.block), false)
			p := s.player()
			p.stand(0.5, 3, 1.8, 180, 30)
			heard := false
			x.once(c.when, func() {
				heard = true
				s.b.Set(s.l.Level, at, s.state(rock), false)
			})
			c.act(s, p, x)
			if !heard && d.Version.Name == "test" {
				t.Skip("it does not have all that is needed")
			}
			s.expect(at, rock)
			if len(s.l.bodies) > 0 && s.l.bodies[0].Removed == entity.Alive {
				t.Error("the block is there twice")
			}
			if !heard {
				t.Error("nobody has asked")
			}
		})
	}
}

// lacks skips a test that needs blocks or items a version does not have.
func lacks(t *testing.T, d *registry.Data, names ...string) {
	t.Helper()
	for _, name := range names {
		name, _, _ = strings.Cut(name, "[")
		if d.ID("minecraft:block", key.MC(name)) == registry.None {
			t.Skip("without " + name)
		}
	}
}

// ownHeart gives the heart at a place a creaking.
func (s *scene) ownHeart(at pos) {
	s.l.ensureEntity(at, s.l.get(at))
	s.l.dataAt(at).(*heart).creaking = s.crowd.add("cow", geom.Vec3{X: 20, Y: 1, Z: 20}).UUID
}

func TestHalvesLeaveWhatIsInTheirWay(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for name, second := range map[string]pos{"oak_door": p3(0, 2, 0), "white_bed": p3(0, 1, -1), "sunflower": p3(0, 2, 0)} {
			if d.ID("minecraft:block", key.MC(name)) == registry.None {
				continue
			}
			s, x := rudely(t, d)
			s.raw(p3(0, 0, 0), "grass_block")
			p := s.player()
			p.stand(0.5, 1, 2.5, 180, 40)
			p.hold(name, 1)
			x.once("Updating", func() { s.b.Set(s.l.Level, second, s.state(rock), false) })
			p.click(p3(0, 0, 0), geom.Up)
			if s.expect(second, rock); s.name(p3(0, 1, 0)) != name {
				t.Errorf("%s: %s is there", name, s.text(p3(0, 1, 0)))
			}
		}
	})
}

// TestFireInAFrameThatChanged: who refuses a portal may take the fire away.
func TestFireInAFrameThatChanged(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, x := rudely(t, d)
		for i := int32(-1); i <= 2; i++ {
			for y := range int32(5) {
				if i == -1 || i == 2 || y == 0 || y == 4 {
					s.raw(p3(i, y, 0), "obsidian")
				}
			}
		}
		at := p3(0, 2, 0) // where no fire could stay
		x.refuses = true
		x.once("Opening", func() { s.b.Set(s.l.Level, at, s.state(rock), false) })
		s.b.Set(s.l.Level, at, s.state("fire"), true)
		s.expect(at, rock)
	})
}

func TestPlayerIsInAnotherLevelByNow(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		at := p3(0, 0, 0)
		atOnce := func(s *scene, p *builder, _ *rude) {
			p.digging.Efficiency, p.digging.Speed = 0, 1000
			s.b.Dig(p, &in.Dig{Pos: at, Face: geom.Up})
		}
		after := func(ticks int32, what in.DigAction) func(*scene, *builder, *rude) {
			return func(s *scene, p *builder, _ *rude) {
				s.b.diggers[p.body.ID] = &digger{player: p, level: s.l, at: at, state: s.l.get(at), ticks: ticks, stage: 3}
				s.b.Dig(p, &in.Dig{Action: what, Pos: at, Face: geom.Up})
			}
		}
		for name, c := range map[string]struct {
			block, when string
			act         func(s *scene, p *builder, x *rude)
		}{
			"digs at once":      {"grass_block", "Damaging", atOnce},
			"digs a note block": {"note_block", "Damaging", atOnce},
			"makes a sound":     {"note_block", "Noising", atOnce},
			"begins again":      {"grass_block", "Cracking", after(0, in.StartDig)},
			"gives up":          {"grass_block", "Cracking", after(0, in.AbortDig)},
			"is ready":          {"grass_block", "Cracking", after(1000, in.FinishDig)},
			"goes to bed":       {"white_bed[part=head,facing=north]", "Using", func(_ *scene, p *builder, _ *rude) { p.click(at, geom.Up) }},
			"is not hungry": {"cake", "Feed", func(s *scene, p *builder, x *rude) {
				p.hold("stone", 1)
				s.b.UseOn(eater{p, x}, &in.UseOn{Pos: at, Face: geom.Up, Cursor: [3]float32{0.5, 0.5, 0.5}})
			}},
		} {
			s, x := rudely(t, d)
			other := s.another()
			for _, l := range []*level{s.l, other} {
				l.world.Set(at, s.state(c.block))
				l.world.Set(p3(0, 0, 1), s.state("white_bed[part=foot,facing=north]"))
			}
			p := s.player()
			x.once(c.when, func() {
				s.send(p.body, other)
				p.level, x.refuses = other.Level, name == "is not hungry"
				x.do = func(what string, _ Place, _ *entity.Entity) {
					t.Errorf("%s: a word about %s although the player has gone", name, what)
				}
			})
			c.act(s, p, x)
			if !other.has(p.body) && c.when == "Noising" && d.Version.Name == "test" {
				continue // nobody hears it there
			}
			if s.l.get(at) != s.state(c.block) || other.get(at) != s.state(c.block) {
				t.Errorf("%s: a block has gone although the player had", name)
			}
			if len(p.slept) > 0 || len(s.b.diggers) > 0 || !other.has(p.body) {
				t.Errorf("%s: slept at %v, %d dig", name, p.slept, len(s.b.diggers))
			}
		}
	})
}

// TestDiggerWhoLeaves is not kept.
func TestDiggerWhoLeaves(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, x := rudely(t, d)
		p := s.player()
		x.once("Damaging", func() { s.crowd.Remove(nil, p.body) })
		s.b.Dig(p, &in.Dig{Pos: p3(0, 0, 0), Face: geom.Up})
		if len(s.b.diggers) != 0 {
			t.Error("somebody digs who has gone")
		}
	})
}

// TestNobodyIsMeantWhoHasGone: whoever is told of the first of two beings takes it or the other one away.
func TestNobodyIsMeantWhoHasGone(t *testing.T) {
	for _, away := range []struct {
		name        string
		self, level bool
	}{{"the other leaves", false, false}, {"the other goes to another level", false, true}, {"it leaves", true, false}, {"it goes to another level", true, true}} {
		t.Run(away.name, func(t *testing.T) {
			eachVersion(t, func(t *testing.T, d *registry.Data) { nobodyIsMeant(t, d, away.self, away.level) })
		})
	}
}

func nobodyIsMeant(t *testing.T, d *registry.Data, self, level bool) {
	shine := func(s *scene, _ *entity.Entity) {
		s.l.shine(p3(0, 0, 0), &beacon{levels: beaconLayers, primary: "minecraft:speed", secondary: "minecraft:regeneration", reach: -1})
	}
	for name, c := range map[string]struct {
		when string
		act  func(s *scene, first *entity.Entity)
	}{
		"beacon":           {"Blessing", shine},
		"effect of beacon": {"Afflict", shine},
		"blast": {"Hurt", func(s *scene, _ *entity.Entity) {
			s.b.Explode(s.l.Level, Explosion{At: geom.Vec3{X: 3, Y: 1.5, Z: 3}, Power: 4, Spares: true})
		}},
		"anvil": {"Hurt", func(s *scene, e *entity.Entity) { s.anvilOn(e.Body.Pos, 10); s.run(1) }},
		"plate": {"Triggering", func(s *scene, e *entity.Entity) {
			s.put(p3(0, 1, 0), "light_weighted_pressure_plate")
			s.l.weigh(p3(0, 1, 0), s.l.get(p3(0, 1, 0)))
		}},
		"geyser": {"Lifted", func(s *scene, _ *entity.Entity) { s.l.lift(p3(0, 0, 0), 1) }},
		"soil":   {"Lift", func(s *scene, e *entity.Entity) { e.Body.Pos.Y = 0.9; s.l.raise(p3(0, 0, 0), s.state("farmland")) }},
		"sulfur": {"Afflict", func(s *scene, _ *entity.Entity) { s.raw(p3(0, 1, 0), "water"); s.l.poison(p3(0, 1, 0)) }},
	} {
		s, x := rudely(t, d)
		pair := []*entity.Entity{s.player().body, s.player().body}
		for _, e := range pair {
			if name == "soil" {
				e.Body.Pos.Y = 0.9
			}
			if name == "plate" || name == "geyser" {
				e.Body.OnGround = true
			}
		}
		other := s.another()
		co := s.b.env.Beings.(company)
		co.lost = func(what string, _ *entity.Entity) { t.Errorf("%s: %s although it has gone", name, what) }
		s.b.env.Beings = co
		x.asked = func(what string, e *entity.Entity) { co.meant("a word about "+what, e) }
		var gone *entity.Entity
		var speed geom.Vec3
		x.do = func(what string, _ Place, by *entity.Entity) {
			if what != c.when || gone != nil {
				return
			}
			gone = pair[0]
			if (gone == by) != self {
				gone = pair[1]
			}
			if speed = gone.Body.Vel; level {
				s.send(gone, other)
			} else {
				s.crowd.Remove(nil, gone)
			}
		}
		if c.act(s, pair[0]); gone == nil {
			t.Errorf("%s: nobody has heard of it", name)
		} else if gone.Body.Vel != speed {
			t.Errorf("%s: it is pushed although it has gone", name)
		}
		want := 1
		if self { // who goes while listeners are asked about it has stepped on the plate all the same, as on Paper
			want = 2
		}
		if name == "plate" && s.power(p3(0, 1, 0)) != want {
			t.Errorf("a plate has power %d, want %d", s.power(p3(0, 1, 0)), want)
		}
	}
}

func (s *scene) anvilOn(at geom.Vec3, fallen float64) *entity.Entity {
	f := &Falling{State: s.state("anvil"), Hurts: 2, Most: 40, fallen: fallen, table: s.b.table}
	e := s.crowd.Spawn(s.l.Level, s.b.known.falling, at, geom.Vec3{}, f)
	s.l.bodies = append(s.l.bodies, e)
	return e
}

// TestVisitInsideOfAVisit: a listener that a beacon asks about somebody lets soil collapse below somebody else.
func TestVisitInsideOfAVisit(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, x := rudely(t, d)
		soil := p3(10, 0, 10)
		s.raw(soil, "farmland")
		s.raw(block.Next(soil, geom.Up), "stone")
		s.crowd.add("cow", geom.Vec3{X: 10.4, Y: 0.9375, Z: 10.5})
		cow := s.crowd.add("cow", geom.Vec3{X: 10.6, Y: 0.9375, Z: 10.5})
		s.player()
		s.player()
		s.l.shine(p3(0, 0, 0), &beacon{levels: 1, primary: "minecraft:speed", reach: -1}) // which makes room for the lists
		x.once("Blessing", func() { s.b.Order(s.l.Level, soil, "tick", nil) })
		blessed := 0
		x.asked = func(what string, e *entity.Entity) {
			if what == "Blessing" && e.Type == s.b.known.player {
				blessed++
			} else if what == "Blessing" {
				t.Error("a cow is blessed")
			}
		}
		if s.l.shine(p3(0, 0, 0), &beacon{levels: 1, primary: "minecraft:speed", reach: -1}); blessed != 2 || cow.Body.Pos.Y != 1 {
			t.Errorf("%d players got their effect, the cow is at %v", blessed, cow.Body.Pos)
		}
	})
}

// TestSentAwayByTheFirstBlock: whoever is sent away by one block does not feel the next one.
func TestSentAwayByTheFirstBlock(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct {
			when    string
			level   bool
			portals int // that it enters
		}{{"Crossing", false, 0}, {"Crossing", true, 0}, {"Entering", false, 1}, {"Entering", true, 0}} {
			s, x := rudely(t, d)
			other := s.another()
			for y := range int32(3) {
				s.raw(p3(0, 1+y, 0), "nether_portal[axis=x]")
			}
			e := s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1.2, Z: 0.5})
			x.once(c.when, func() {
				if c.level {
					s.send(e, other)
				} else {
					e.Body.Pos.X += 100
				}
				x.do = func(what string, _ Place, _ *entity.Entity) {
					t.Errorf("%s, another level %v: a word about %s although it has gone", c.when, c.level, what)
				}
			})
			if s.b.Inside(s.l.Level, e); s.crowd.portals != c.portals {
				t.Errorf("%s, another level %v: in %d portals", c.when, c.level, s.crowd.portals)
			}
		}
	})
}

// TestBodyThatIsSentAway: a portal takes a falling block out of the bubbles above it.
func TestBodyThatIsSentAway(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		lacks(t, d, "bubble_column")
		s, x := rudely(t, d)
		s.raw(p3(0, 1, 0), "nether_portal[axis=x]")
		s.raw(p3(0, 2, 0), "bubble_column[drag=false]")
		e := s.anvilOn(geom.Vec3{X: 0.5, Y: 1.5, Z: 0.5}, 0)
		x.once("Entering", func() { e.Body.Pos.X += 100 })
		if s.l.feel(e); x.do != nil || e.Body.Vel != (geom.Vec3{}) {
			t.Errorf("its speed is %v", e.Body.Vel)
		}
	})
}

// TestBeesLeaveOnce: whoever hears of the first bee breaks the hive, which lets the others out.
func TestBeesLeaveOnce(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		at := p3(0, 1, 0)
		for name, act := range map[string]func(s *scene){
			"fire": func(s *scene) { s.l.emptyHive(at, s.l.get(at), s.l.entity(at), nil) },
			"work": func(s *scene) { s.run(30) },
		} {
			if d.Version.Name == "test" {
				t.Skip("no tag says that bees live in hives")
			}
			s, x := rudely(t, d)
			s.sky.time = 6000
			s.put(at, "bee_nest[facing=north]")
			for range hiveRoom {
				s.enter(at, false, 20)
			}
			p := s.player()
			x.once("LeaveHive", func() { s.b.Mine(p, at) })
			if act(s); len(s.crowd.flown) != hiveRoom || s.name(at) != "air" {
				t.Errorf("%s: %d bees came out of a hive with %d, which is %s", name, len(s.crowd.flown), hiveRoom, s.name(at))
			}
		}
	})
}

// TestBeesOfAHiveThatHasGone: whoever hears of the first bee puts another hive there. It gets no honey, and nobody else comes out.
func TestBeesOfAHiveThatHasGone(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" {
			t.Skip("no tag says that bees live in hives")
		}
		s, x := rudely(t, d)
		s.sky.time = 6000
		at := p3(0, 1, 0)
		s.put(at, "bee_nest[facing=north]")
		for range hiveRoom {
			s.enter(at, true, 20)
		}
		x.once("LeaveHive", func() {
			s.b.Set(s.l.Level, at, block.Air, false)
			s.b.Set(s.l.Level, at, s.state("bee_nest[facing=north]"), false)
		})
		s.run(30)
		if s.expect(at, "bee_nest[facing=north,honey_level=0]"); len(s.crowd.flown) != 1 {
			t.Errorf("%d bees came out", len(s.crowd.flown))
		}
	})
}

// TestLootIsNotForWhatComesNext: a listener that hears of the loot puts another container there.
func TestLootIsNotForWhatComesNext(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		at := p3(0, 1, 0)
		for name, act := range map[string]func(s *scene){
			"broken": func(s *scene) { s.b.Break(s.l.Level, at) },
			"asked":  func(s *scene) { s.b.Inventories(s.l.Level, at, true) },
			"hopper": func(s *scene) { s.run(1) },
		} {
			for _, now := range []string{"barrel", "air"} {
				s, x := rudely(t, d)
				s.put(at, "chest")
				if name == "hopper" {
					s.put(at, "hopper")
				}
				s.l.peek(at).table = "test:loot"
				x.once("Fill", func() {
					s.b.Set(s.l.Level, at, s.state(now), true)
					if d := s.l.peek(at); d != nil {
						d.Inventory.Set(3, s.item("stone", 5))
					}
				})
				act(s)
				d := s.l.peek(at)
				if s.expect(at, now); (d == nil) != (now == "air") || d != nil && (d.Inventory.Get(3).Count != 5 || !empty(d.Inventory.Get(0))) {
					t.Errorf("%s: the %s holds %+v", name, now, d)
				}
			}
		}
	})
}

// TestChestInPlaceOfAChest: the new one has a content of its own.
func TestChestInPlaceOfAChest(t *testing.T) {
	s, x := rudely(t, usualVersion(t))
	at := p3(0, 1, 0)
	s.put(at, "chest")
	s.l.peek(at).table = "test:loot"
	x.once("Fill", func() { s.b.Set(s.l.Level, at, s.state("chest"), true) })
	s.b.Break(s.l.Level, at)
	if s.expect(at, "chest"); s.l.peek(at) == nil {
		t.Error("the chest cannot hold anything")
	}
}

// TestTreeOverOneOfFour: a listener that hears of a big tree puts something else in the place of one of its saplings. Nobody pays for nothing.
func TestTreeOverOneOfFour(t *testing.T) {
	for _, when := range []string{"Growing", "Fertilizing"} {
		s, x := rudely(t, usualVersion(t), func(e *Env) { e.Flora = bush{} })
		places := []pos{p3(0, 1, 0), p3(1, 1, 0), p3(0, 1, 1), p3(1, 1, 1)}
		for _, p := range places {
			s.raw(p, "spruce_sapling")
		}
		p := s.player()
		p.hold("bone_meal", 2)
		x.once(when, func() {
			s.b.Set(s.l.Level, places[3], s.state(rock), false)
			x.do = func(what string, _ Place, _ *entity.Entity) {
				t.Errorf("%s: a word about %s of a tree that cannot grow", when, what)
			}
		})
		if r := s.l.growTree(places[0], places, s.l.get(places[0]), []key.Key{"minecraft:mega_spruce"}, feeder{p, &Click{By: p, Stack: p.Held(false)}}); r != refused {
			t.Errorf("%s: a tree grows out of three saplings", when)
		}
		s.expect(places[3], rock)
		if s.expect(places[0], "spruce_sapling"); p.holds() != "2 bone_meal" {
			t.Errorf("%s: %q is left", when, p.holds())
		}
	}
}

// TestCopperThatStaysOld: a listener puts the old block back as often as lightning makes it younger.
func TestCopperThatStaysOld(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, x := rudely(t, d)
		at, times := p3(0, 1, 0), 0
		s.raw(at, "oxidized_copper")
		x.do = func(what string, _ Place, _ *entity.Entity) {
			if times++; times > 10000 {
				t.Fatal("this never ends")
			}
			s.b.Set(s.l.Level, at, s.state("oxidized_copper"), false)
		}
		s.b.Discharge(s.l.Level, at, nil)
		s.expect(at, "oxidized_copper")
	})
}

// TestRefusedBlockLeavesNoData: a listener has written on a block that another one refuses, or whose player leaves.
func TestRefusedBlockLeavesNoData(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		at := p3(0, 1, 0)
		for _, refuses := range []bool{true, false} {
			s, x := rudely(t, d)
			p := s.player()
			p.stand(0.5, 1, 2.5, 180, 40)
			lacks(t, d, "player_head")
			p.hold("player_head", 1)
			x.once("Placing", func() {
				x.refuses = refuses
				if !s.b.Describe(s.l.Level, at, "PlayerHeadBlock", nil, func(c *nbt.Compound) { c.Put("custom_name", "x") }) {
					t.Error("nothing can be written on the head")
				}
				if !refuses {
					s.crowd.Remove(nil, p.body)
				}
			})
			p.click(p3(0, 0, 0), geom.Up)
			if s.expect(at, "air"); s.l.entity(at) != nil {
				t.Errorf("refused %v: the data of a head is left in the air", refuses)
			}
		}
	})
}

// TestSandFallsAsPluginsWant: whoever refuses what the block becomes keeps it there. It is gone when only the entity is refused, and falls whatever somebody puts into its
// place meanwhile. So Paper does (src/dra/paper/zz/DraFall.java of the lab).
func TestSandFallsAsPluginsWant(t *testing.T) {
	at := p3(0, 1, 0)
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		lacks(t, d, "sand", rock)
		for name, c := range map[string]struct {
			when    string
			refuses bool
			rock    bool // comes into its place
			stays   string
			falls   bool
		}{
			"nobody minds":        {"Falling", false, false, "air", true},
			"refused":             {"Falling", true, false, "sand", false},
			"refused the entity":  {"Spawn", true, false, "air", false},
			"rock at the start":   {"Falling", false, true, "air", true},
			"rock with the spawn": {"Spawn", false, true, rock, true},
		} {
			s, x := rudely(t, d)
			s.fill(p3(-2, 0, -2), p3(2, 3, 2), "air")
			s.raw(at, "sand")
			asked := 0
			x.do = func(what string, where Place, _ *entity.Entity) {
				x.refuses = false
				if what != "Falling" && what != "Spawn" {
					return
				}
				if asked++; what == c.when {
					if x.refuses = c.refuses; c.rock {
						s.b.Set(s.l.Level, at, s.state(rock), false)
					}
				}
				if want := map[string]string{"Falling": "sand", "Spawn": "air"}[what]; !c.rock && s.b.data.BlockOf(s.l.get(at)).Key != key.MC(want) || where.Pos != at {
					t.Errorf("%s, %s at %v: there is %s", name, what, where.Pos, s.b.data.BlockOf(s.l.get(at)).Key)
				}
			}
			tickFalling(s.l, at, s.l.get(at))
			x.do, x.refuses = nil, false
			s.expect(at, c.stays)
			if falls := len(s.l.bodies) == 1 && s.l.bodies[0].Removed == entity.Alive; falls != c.falls || asked == 0 {
				t.Errorf("%s: falls %t, %d questions", name, falls, asked)
			}
		}
	})
}

func TestFallingBlockLandsOnce(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		at := p3(0, 1, 0)
		for name, c := range map[string]struct {
			state, when string
			do          func(s *scene, e *entity.Entity)
			want        string
			dropped     int32 // anvils
		}{
			"taken":      {"anvil", "Hurt", func(s *scene, e *entity.Entity) { s.crowd.Remove(nil, e) }, "air", 0},
			"sent away":  {"anvil", "Entering", func(_ *scene, e *entity.Entity) { e.Body.Pos = geom.Vec3{X: 5.5, Y: 30, Z: 5.5} }, "nether_portal", 0},
			"in the way": {"anvil", "Hurt", func(s *scene, _ *entity.Entity) { s.b.Set(s.l.Level, at, s.state(rock), false) }, rock, 1},
			"replaced": {"chest", "Updating", func(s *scene, _ *entity.Entity) {
				s.b.Set(s.l.Level, at, s.state("barrel"), false)
				s.l.peek(at).Inventory.Set(0, s.item("stone", 5))
			}, "barrel", 0},
		} {
			s, x := rudely(t, d)
			s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1, Z: 0.5})
			e := s.anvilOn(geom.Vec3{X: 0.5, Y: 1.01, Z: 0.5}, 5)
			f := e.Logic.(*Falling)
			if c.when == "Entering" {
				s.raw(at, "nether_portal[axis=x]")
			}
			if f.State = s.state(c.state); c.state == "chest" {
				f.Data = nbt.NewCompound().Put("CustomName", "x")
			}
			x.once(c.when, func() { c.do(s, e) })
			for range 5 {
				s.run(1)
			}
			if s.expect(at, c.want); s.crowd.dropped["anvil"]+s.crowd.dropped["chipped_anvil"] != c.dropped {
				t.Errorf("%s: dropped %v", name, s.crowd.dropped)
			}
			if d := s.l.peek(at); d != nil && d.Inventory.Get(0).Count != 5 {
				t.Errorf("%s: the content has gone: %+v", name, d)
			}
		}
	})
}

// TestAnotherToolDoesNotWearOff: a listener that hears of the use of shears puts another tool into the hand.
func TestAnotherToolDoesNotWearOff(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		lacks(t, d, "pumpkin")
		s, x := rudely(t, d)
		p, at := s.player(), p3(0, 1, 0)
		p.stand(0.5, 1, 2.5, 180, 40)
		s.raw(at, "pumpkin")
		p.hold("shears", 1)
		x.once("Shearing", func() { p.hold("diamond_pickaxe", 1) })
		if p.click(at, geom.South); s.worn != 0 || x.do != nil {
			t.Errorf("%s has lost %d points", p.holds(), s.worn)
		}
		s.expect(at, "carved_pumpkin")
	})
}

// TestItemIsInOnePlace: whoever hears of the first item in a hopper takes what lies above it.
func TestItemIsInOnePlace(t *testing.T) {
	s, x := rudely(t, usualVersion(t))
	at := p3(0, 1, 0)
	s.put(at, "hopper")
	s.put(block.Next(at, geom.East), "comparator[facing=west]")
	e := s.crowd.add("item", geom.Vec3{X: 0.5, Y: 2, Z: 0.5})
	e.Logic = &lying{s.item("stone", 3)}
	taken := int32(0)
	x.do = func(what string, _ Place, _ *entity.Entity) {
		if what == "Updating" && taken == 0 && s.l.peek(at).Inventory.Get(0).Count > 0 && s.l.has(e) {
			taken = s.crowd.Stack(e).Count
			s.crowd.Remove(nil, e)
		}
	}
	s.run(3)
	if in := s.l.peek(at).Inventory.Get(0).Count; taken == 0 || taken+in != 3 {
		t.Errorf("%d of three items were taken, and %d are in the hopper", taken, in)
	}
}

// TestHopperThatGoesWithTheItem: whoever hears that an item leaves the ground breaks the hopper that takes it.
func TestHopperThatGoesWithTheItem(t *testing.T) {
	s, x := rudely(t, usualVersion(t))
	at := p3(0, 1, 0)
	s.put(at, "hopper")
	s.crowd.add("item", geom.Vec3{X: 0.5, Y: 2, Z: 0.5}).Logic = &lying{s.item("sand", 1)}
	x.once("SetStack", func() { s.b.Set(s.l.Level, at, block.Air, false) })
	s.run(3)
	if s.expect(at, "air"); s.crowd.dropped["sand"] != 1 {
		t.Errorf("the hopper leaves %v", s.crowd.dropped)
	}
}

// TestLidOfAnotherBlock: a listener that hears a barrel open puts something else there.
func TestLidOfAnotherBlock(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" {
			t.Skip("nobody hears it there")
		}
		s, x := rudely(t, d)
		at := p3(0, 1, 0)
		s.put(at, "barrel")
		x.once("Noising", func() { s.b.Set(s.l.Level, at, s.state(rock), false) })
		s.b.Opened(s.l.Level, at)
		s.expect(at, rock)
	})
}

// TestGolemOfOtherBlocks: a listener that hears of a golem puts something else in the place of its body.
func TestGolemOfOtherBlocks(t *testing.T) {
	s, x := rudely(t, usualVersion(t))
	feet, chest, head := p3(0, 1, 0), p3(0, 2, 0), p3(0, 3, 0)
	s.raw(feet, "snow_block")
	s.raw(chest, "snow_block")
	x.once("Build", func() { s.b.Set(s.l.Level, chest, s.state(rock), false) })
	s.b.Set(s.l.Level, head, s.state("carved_pumpkin"), true)
	s.expect(feet, "air")
	s.expect(chest, rock)
	s.expect(head, "air")
}

// TestCopperGolemOfAnotherBlock: a listener that hears of the golem puts something else in the place of its chest.
func TestCopperGolemOfAnotherBlock(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		lacks(t, d, "copper_chest")
		s, x := rudely(t, d)
		chest, head := p3(0, 1, 0), p3(0, 2, 0)
		s.raw(chest, "copper_block")
		x.once("Build", func() { s.b.Set(s.l.Level, chest, s.state(rock), false) })
		s.b.Set(s.l.Level, head, s.state("carved_pumpkin"), true)
		s.expect(chest, rock)
		s.expect(head, "air")
	})
}

// TestCatalystTakesMoreMeanwhile: a listener that hears of the spreading of sculk kills somebody else beside the catalyst.
func TestCatalystTakesMoreMeanwhile(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		lacks(t, d, "sculk_catalyst")
		s, x := rudely(t, d)
		at := p3(0, 1, 0)
		s.put(at, "sculk_catalyst")
		c := s.l.dataAt(at).(*catalyst)
		x.once("Becoming", func() { s.b.Dies(s.l.Level, geom.Vec3{X: 3.5, Y: 1, Z: 0.5}, 7) })
		s.b.Dies(s.l.Level, geom.Vec3{X: 2.5, Y: 1, Z: 0.5}, 900)
		s.until(2000, "somebody to hear of it", func() bool { return x.do == nil })
		if last := c.charges[len(c.charges)-1]; last.points != 7 {
			t.Errorf("the last charge has %d points", last.points)
		}
	})
}

// TestWrittenBeaconsGoOnShining: a listener sets a beacon up as soon as it shines, as plugins do for another range.
func TestWrittenBeaconsGoOnShining(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s, x := rudely(t, d)
		at := p3(0, 2, 0)
		s.fill(p3(-1, 1, -1), p3(1, 1, 1), "iron_block")
		s.put(at, "beacon")
		s.player()
		begins := 0
		x.do = func(what string, _ Place, _ *entity.Entity) {
			if what == "Shining" {
				begins++
				s.b.SetEntityData(s.l.Level, at, s.b.EntityData(s.l.Level, at).Put("primary_effect", "minecraft:speed"))
			}
		}
		if s.run(beaconEvery); !slices.Equal(s.crowd.ailing, []key.Key{"minecraft:speed"}) {
			t.Errorf("at first the beacon gives %v", s.crowd.ailing)
		}
		if s.run(3 * beaconEvery); begins != 1 || s.l.beaconAt(at).levels != 1 {
			t.Errorf("the beacon has begun to shine %d times and has %d layers", begins, s.l.beaconAt(at).levels)
		}
	})
}

// TestBeaconThatWentOut: a listener that hears a beacon shine breaks it.
func TestBeaconThatWentOut(t *testing.T) {
	s, x := rudely(t, usualVersion(t))
	at := p3(0, 2, 0)
	s.fill(p3(-1, 1, -1), p3(1, 1, 1), "iron_block")
	s.put(at, "beacon")
	s.l.beaconAt(at).primary = "minecraft:speed"
	s.player()
	x.once("Shining", func() {
		s.b.Set(s.l.Level, at, block.Air, false)
		x.asked = func(what string, _ *entity.Entity) {
			if what == "Blessing" {
				t.Error("a beacon that is gone gives its effect")
			}
		}
	})
	s.run(beaconEvery)
	if x.do != nil {
		t.Error("the beacon does not shine")
	}
}
