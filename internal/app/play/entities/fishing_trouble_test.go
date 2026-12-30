package entities

import (
	"context"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// Questions about a bobber that every projectile asks, next to the states of a catch.
const (
	troubleLaunched FishState = Lured + 1 + iota
	troubleMeets
	troubleLands
	troubles
)

// troubleMaker hears of all these questions in one place.
type troubleMaker struct {
	*hears
	p *Player
}

func (x troubleMaker) Launching(e, _ *entity.Entity) bool {
	return x.Fishing(x.p, &Catch{State: troubleLaunched, Hook: e})
}

func (x troubleMaker) Striking(e *entity.Entity, h *Impact) bool {
	if h.Entity != nil {
		return x.Fishing(x.p, &Catch{State: troubleMeets, Hook: e, Got: h.Entity})
	}
	return x.Fishing(x.p, &Catch{State: troubleLands, Hook: e})
}

// troubleAt lets a player fish until it is asked about a state.
func troubleAt(b *lab, p *Player, state FishState) {
	switch state {
	case CaughtEntity, troubleMeets:
		b.put("cow", 0.5, 64, 3.5)
		fallthrough
	case InGround, troubleLands:
		b.blocks.Fill(-20, 60, 2, 20, 63, 40, "stone")
	}
	b.UseItem(p, false)
	e, h := b.bobber(p)
	switch state {
	case Casting, troubleLaunched:
		return
	case troubleMeets, troubleLands:
		b.pass(30)
		return
	case CaughtEntity:
		b.until("it hangs on the cow", 30, func() bool { return h.on != 0 })
	case InGround:
		b.until("it lies on the ground", 30, func() bool { return e.Body.OnGround })
	default:
		b.until("it is in the water", 60, func() bool { return h.swims })
		h.phase, h.left = map[FishState]phase{CaughtFish: biting, FailedAttempt: biting, Bite: coming}[state], 1
	}
	if state >= Bite || state == FailedAttempt {
		b.pass(1)
	} else {
		b.UseItem(p, false)
	}
}

// troubleCount counts items, points and bobbers in both levels.
func troubleCount(b *lab) (items, hooks [2]int32, points int32) {
	for i, r := range b.rooms {
		if r == nil {
			continue
		}
		for e := range r.ents.All() {
			switch l := e.Logic.(type) {
			case *Item:
				items[i] += l.Stack.Count
			case *Orb:
				points += l.Value * l.Count
			case *Bobber:
				hooks[i]++
			}
		}
	}
	return items, hooks, points
}

// TestTroubleWithListeners lets a listener do everything it can in the middle of every question, and refuse or agree afterwards.
func TestTroubleWithListeners(t *testing.T) {
	away := func(b *lab) Place { return Place{Level: b.rooms[1].Level, Pos: geom.Vec3{Y: 70}} }
	remove := func(b *lab, e *entity.Entity) {
		switch {
		case e == nil:
		case b.roomOf(e).ents.ByID(e.ID) == e:
			b.exit(e, entity.Discarded)
		default:
			e.Removed = entity.Discarded // it is in no level yet
		}
	}
	rewrite := func(b *lab, e *entity.Entity) {
		if e == nil {
			return
		}
		if err := b.Rewrite(e, b.Save(e).Put("BukkitValues", "x")); err != nil {
			b.t.Error(err)
		}
	}
	here, there, none := [2]int32{1, 0}, [2]int32{0, 1}, [2]int32{}
	for name, c := range map[string]struct {
		do    func(b *lab, p *Player, c *Catch)
		items [2]int32 // that an accepted fish leaves, here and in the other level
		pays  bool     // the fish is worth experience
		holds bool     // the bobber is still on the line
	}{
		"nothing":            {func(*lab, *Player, *Catch) {}, here, true, true},
		"removes the bobber": {func(b *lab, _ *Player, c *Catch) { remove(b, c.Hook) }, none, false, false},
		"removes the catch":  {func(b *lab, _ *Player, c *Catch) { remove(b, c.Got) }, none, true, true},
		"moves the bobber":   {func(b *lab, _ *Player, c *Catch) { b.Move(c.Hook, away(b)) }, none, false, false},
		"moves the catch": {func(b *lab, _ *Player, c *Catch) {
			if c.Got != nil {
				b.Move(c.Got, away(b))
			}
		}, there, true, true},
		"moves the player": {func(b *lab, p *Player, _ *Catch) { b.Move(p.Entity, away(b)) }, none, false, false},
		"moves the player far away": {func(b *lab, p *Player, _ *Catch) {
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 90, Y: 70}})
		}, here, true, false},
		"kicks the player":          {func(b *lab, p *Player, _ *Catch) { b.Leave(p) }, none, false, false},
		"kills the player":          {func(b *lab, p *Player, _ *Catch) { b.Kill(p.Entity) }, none, false, false},
		"makes it a spectator":      {func(b *lab, p *Player, _ *Catch) { b.SetMode(p, Spectator) }, here, true, false},
		"empties the hand":          {func(_ *lab, p *Player, _ *Catch) { p.Inventory.Set(p.Held, item.Stack{}) }, here, true, false},
		"puts stones into the hand": {func(b *lab, p *Player, _ *Catch) { b.hold(p, "stone", 3) }, here, true, false},
		"wants less than no points": {func(_ *lab, _ *Player, c *Catch) { c.XP = -4 }, here, false, true},
		"rewrites the bobber":       {func(b *lab, _ *Player, c *Catch) { rewrite(b, c.Hook) }, here, true, true},
		"rewrites the catch":        {func(b *lab, _ *Player, c *Catch) { rewrite(b, c.Got) }, here, true, true},
		"unloads the chunk":         {func(b *lab, _ *Player, c *Catch) { b.UnloadChunk(b.level, entity.ChunkAt(c.Hook.Body.Pos)) }, none, false, false},
		"removes the level": {func(b *lab, p *Player, c *Catch) {
			b.Move(p.Entity, away(b))
			b.UnloadChunk(b.level, entity.ChunkAt(c.Hook.Body.Pos))
			b.RemoveLevel(b.level)
		}, none, false, false},
	} {
		run := func(version string, state FishState, refuse bool) {
			if name == "unloads the chunk" && (state == Casting || state == troubleLaunched) {
				return // the bobber is in none
			}
			t.Run(fmt.Sprintf("%s %s in %d, refused %v", version, name, state, refuse), func(t *testing.T) {
				b, x, p, _ := pond(t, version)
				b.env.Listener = troubleMaker{x, p}
				b.addLevel("minecraft:the_nether", 1)
				b.rules.off["keep"] = true
				x.no[state] = refuse
				var held [allSlots]item.Stack
				did := 0
				x.do = func(p *Player, got *Catch) {
					if got.State != state || did > 0 {
						return
					}
					did++
					c.do(b, p, got)
					for i := range held {
						held[i] = p.Inventory.Get(i)
					}
				}
				troubleAt(b, p, state)
				equal(t, "deeds", did, 1)

				want, pays, stays := none, false, c.holds
				switch state {
				case Casting, troubleLaunched:
					stays = stays && !refuse
				case CaughtFish:
					if want, pays = c.items, c.pays && !refuse; refuse {
						want[0] = 0 // what a listener has taken away is its own
					}
					fallthrough
				case CaughtEntity, InGround, ReelIn:
					stays = stays && refuse
				}
				items, _, points := troubleCount(b)
				equal(t, "items", items, want)
				if pays != (points != 0) || points < 0 || points > 6 {
					t.Errorf("%d points", points)
				}
				for i, was := range held {
					if now := p.Inventory.Get(i); now.Item != was.Item || now.Count != was.Count {
						t.Errorf("slot %d has %v, not %v", i, now, was)
					}
				}

				b.pass(2)
				_, hooks, _ := troubleCount(b)
				if want = none; stays {
					want = here
				}
				equal(t, "bobbers", hooks, want)
				if b.rooms[0] != nil {
					b.check(0)
				}
			})
		}
		for state := range troubles {
			run("", state, false)
			run("", state, true)
		}
		for _, version := range versions {
			run(version, CaughtFish, false)
		}
	}
}

// TestTroubleWithImpatience uses the rod once more in the middle of every question.
func TestTroubleWithImpatience(t *testing.T) {
	for _, version := range ponds {
		for state := range troubles {
			t.Run(fmt.Sprint(version, " ", state), func(t *testing.T) {
				b, x, p, _ := pond(t, version)
				b.env.Listener = troubleMaker{x, p}
				asked := 0
				x.do = func(p *Player, c *Catch) {
					if c.State == state {
						asked++
						b.UseItem(p, false)
					}
				}
				troubleAt(b, p, state)
				if asked < 1 || asked > mostUses {
					t.Errorf("asked %d times", asked)
				}
				items, _, points := troubleCount(b)
				b.pass(1)
				_, hooks, _ := troubleCount(b)
				var caught, out int32
				switch state {
				case CaughtFish:
					caught = 1
				case Casting, troubleLaunched:
					out = 1
				}
				equal(t, "items", items[0], caught)
				if points < caught || points > 6*caught {
					t.Errorf("%d points", points)
				}
				equal(t, "bobbers", hooks[0], out)
			})
		}
	}
}

// troubleLoot gives three stacks at once.
type troubleLoot struct{ *testLoot }

func (l troubleLoot) Roll(dst []item.Stack, _ key.Key, _ *loot.Context) ([]item.Stack, error) {
	return append(dst, l.b.stack("stone", 1), l.b.stack("egg", 1), l.b.stack("stone", 1)), nil
}

// TestTroubleWithManyFish does something when the second of three stacks is asked about.
func TestTroubleWithManyFish(t *testing.T) {
	for name, c := range map[string]struct {
		do     func(b *lab, x *hears, p *Player)
		caught int32
		stays  bool
	}{
		"nothing": {func(*lab, *hears, *Player) {}, 3, false},
		"refuses": {func(_ *lab, x *hears, _ *Player) { x.no[CaughtFish] = true }, 0, true},
		"kicks":   {func(b *lab, _ *hears, p *Player) { b.Leave(p) }, 0, false},
	} {
		b, x, p, h := bitten(t, "")
		b.env.Loot = troubleLoot{b.env.Loot.(*testLoot)}
		x.states = nil
		x.do = func(p *Player, _ *Catch) {
			if len(x.states) == 2 {
				c.do(b, x, p)
			}
		}
		b.UseItem(p, false)
		items, _, points := troubleCount(b)
		equal(t, name+": items", items[0], c.caught)
		if points < c.caught || points > 6*c.caught {
			t.Errorf("%s: %d points", name, points)
		}
		equal(t, name+": the fish still bites", h.phase == biting, true)
		b.pass(1)
		equal(t, name+": bobbers", len(b.of("fishing_bobber")) == 1, c.stays)
	}
}

// troubleLog is quiet, because a clock that runs by itself makes the engine complain about lost ticks.
type troubleLog struct{ testLog }

func (troubleLog) Infof(string, ...any) {}
func (troubleLog) Warnf(string, ...any) {}

// TestTroubleOnAnyNumberOfWorkers lets a crowd fish in the real engine and compares everything.
func TestTroubleOnAnyNumberOfWorkers(t *testing.T) {
	counts := []int{1, 2, 4, 8}
	got := make([]string, len(counts))
	t.Run("group", func(t *testing.T) {
		for i, n := range counts {
			t.Run(fmt.Sprint(n), func(t *testing.T) {
				t.Parallel()
				got[i] = troubleScene(t, n, 700)
			})
		}
	})
	for i, n := range counts {
		if got[i] != got[0] {
			t.Errorf("%d workers: %s, one worker: %s", n, got[i], got[0])
		}
	}
}

func troubleScene(t *testing.T, workers, ticks int) (hash string) {
	b, slots := newRealLab(t, 4)
	b.place(-64, 58, -64, 63, 58, 63, "stone")
	b.place(-64, 59, -64, 40, 62, 63, "water")
	b.place(41, 59, -64, 63, 62, 63, "stone")
	x := &hears{}
	b.env.Loot, b.env.Listener = &testLoot{b: b}, x
	pool := work.NewPool(workers)
	defer pool.Close()
	var now atomic.Int64
	e := tick.New(tick.Options{
		Clock: tick.Clock{Now: func() time.Duration { return time.Duration(now.Add(int64(30 * time.Millisecond))) }, Pause: func() {}},
		Pool:  pool, Plugins: &fake.Plugins{}, Slots: slots, Online: func() int { return 0 }, Log: troubleLog{testLog{t}},
	})
	e.AddLevel(b.level)
	b.Install(e, workers)
	r := rand.New(rand.NewPCG(3, 3))
	at := func() geom.Vec3 { return geom.Vec3{X: r.Float64()*100 - 50, Y: 63, Z: r.Float64()*100 - 50} }
	var fishers []*Player
	for i := range 40 {
		feet := at()
		under := blockAt(feet)
		b.place(under.X, 62, under.Z, under.X, 62, under.Z, "stone")
		p, _ := b.join(fmt.Sprint("P", i), feet.X, feet.Y, feet.Z)
		b.hold(p, "fishing_rod", 1)
		b.Look(p.Entity, geom.Rot{Yaw: r.Float32() * 360, Pitch: r.Float32()*40 - 20})
		fishers = append(fishers, p)
	}
	for range 60 {
		b.Spawn(b.level, b.Types.ID("minecraft:cow"), at(), Summoned)
	}
	done := 0
	e.AddEnd(system{"fishers", func(*tick.Tick) {
		done++
		for i, p := range fishers {
			e, h := b.bobber(p)
			// Some let the fish go, and some cannot wait for it.
			if h == nil || h.phase == biting && i%4 > 0 || h.on != 0 && (done+i)%20 == 0 || e.Age > 60 && e.Body.OnGround || i%4 == 1 && done%90 == 0 {
				b.UseItem(p, false)
			}
		}
		if done < ticks {
			return
		}
		about := fnv.New64a()
		for _, p := range fishers {
			fmt.Fprint(about, b.env.Items.Damage(p.Inventory.Get(p.Held)))
			p.Inventory.Set(p.Held, item.Stack{}) // hash would see where the wear is kept
			if e, h := b.bobber(p); h != nil {
				fmt.Fprint(about, e.ID, h.on, h.swims, h.met, h.nibble, e.Meta)
			}
		}
		for _, c := range x.catch {
			fmt.Fprint(about, c.State, c.Hook.ID, c.XP)
		}
		hash = fmt.Sprintf("%s, %x", b.hash(), about.Sum64())
		e.Stop("done")
	}})
	if err := e.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	seen := map[FishState]int{}
	for _, c := range x.catch {
		seen[c.State]++
	}
	for state := range troubleLaunched {
		if seen[state] == 0 {
			t.Errorf("nobody comes to state %d", state)
		}
	}
	return hash
}
