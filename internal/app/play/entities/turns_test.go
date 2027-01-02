package entities

import (
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// turnPlayers is the system as the engine runs it.
func (s *Entities) turnPlayers(tk *tick.Tick) {
	x := turns{s}
	for i := range x.Items(tk) {
		x.Ahead(tk, 0, i)
	}
	x.Run(tk)
}

// tickPlayers is turnPlayers, but it also checks that nothing gets lost when a worker takes a player.
func (s *Entities) tickPlayers(tk *tick.Tick) {
	x := turns{s}
	x.Items(tk)
	for i, p := range s.turn {
		if s.left[i] = everything; !alive(p.Entity) {
			continue
		}
		if s.left[i] = s.idlesLikeAll(p); s.left[i] == 0 {
			quietTurns++
		} else if s.left[i] != everything {
			sharedTurns++
		}
	}
	x.Run(tk)
}

// turnAlone is turnPlayers without the workers.
func (s *Entities) turnAlone(tk *tick.Tick) {
	x := turns{s}
	x.Items(tk)
	for i := range s.left {
		s.left[i] = everything
	}
	x.Run(tk)
}

// turnShoulders is the system as the engine runs it. It checks that nobody is left out to whom something happens.
func (s *Entities) turnShoulders() {
	x := perches{s}
	for i := range x.Items(nil) {
		x.Ahead(nil, 0, i)
	}
	for i, p := range s.turn {
		if !s.quiet[i] || !alive(p.Entity) {
			continue
		}
		dirt, wait := p.MetaDirt, p.StingerCooldown
		p.MetaDirt = 0
		if s.tickShoulders(p) || p.MetaDirt != 0 || p.StingerCooldown != wait {
			panic("something happens on shoulders that seemed to be bare")
		}
		p.MetaDirt = dirt
	}
	x.Run(nil)
}

var quietTurns, sharedTurns int

// idlesLikeAll is idles. What a worker does alone is compared with tickPlayer, and it must do nothing when it leaves everything.
func (s *Entities) idlesLikeAll(p *Player) leftovers {
	e, r, w := p.Entity, s.roomOf(p.Entity), &s.workers[0]
	w.enter(s, r)
	player, body, meta := *p, *e, slices.Clone(e.Meta)
	client, _ := p.Client.(*testClient)
	left := s.idles(w.space, r, p)
	if left != 0 && left != everything {
		return left
	}
	quietPlayer, quietBody, quietMeta := *p, *e, slices.Clone(e.Meta)
	if left == 0 {
		*p, *e = player, body
		copy(e.Meta, meta)
		heard := 0
		if client != nil {
			heard = len(client.got)
		}
		s.tickPlayer(r, p)
		if client != nil && len(client.got) != heard {
			panic("a quiet player gets messages")
		}
	}
	if !reflect.DeepEqual(quietPlayer, *p) || !reflect.DeepEqual(quietBody, *e) || !reflect.DeepEqual(quietMeta, e.Meta) {
		panic("a quiet turn does not do the same as every other")
	}
	return left
}

// TestSharedTurns plays the same once with and once without workers, which must not make a difference to anybody.
func TestSharedTurns(t *testing.T) {
	play := func(workless bool) (lines []string) {
		b := newLab(t, nil)
		b.workless = workless
		r := rand.New(rand.NewPCG(5, 5))
		var clients []*testClient
		for i := range 6 {
			p, c := b.join(fmt.Sprint(i), 0.5+float64(i%3), 64, 0.5+float64(i/3))
			p.Food.Saturation = float32(i)
			clients = append(clients, c)
		}
		for range 10 {
			b.Spawn(b.level, b.Types.ID("minecraft:cow"), geom.Vec3{X: r.Float64() * 5, Y: 64, Z: r.Float64() * 5}, Summoned)
		}
		for range 400 {
			p := b.players[r.IntN(len(b.players))]
			switch r.IntN(12) {
			case 0:
				b.Hurt(p.Entity, b.Damage(cactus), r.Float32()*4)
			case 1:
				p.Food.Exhaustion += r.Float32() * 8
			case 2:
				p.Food.Level, p.Food.Saturation = r.Int32N(fullFood+1), r.Float32()*5
			case 3:
				b.AddLevels(p, r.Int32N(3)-1)
			case 4:
				b.SetHealth(p.Entity, 20)
			case 5:
				p.sway.vel = geom.Vec3{X: r.Float64() - 0.5, Z: r.Float64() - 0.5}
			case 6, 7, 8:
				b.Walk(p, plus(p.Body.Pos, geom.Vec3{X: r.Float64()*0.4 - 0.2, Z: r.Float64()*0.4 - 0.2}), true)
			}
			b.pass(1)
			line := ""
			for i, p := range b.players {
				line += fmt.Sprint(p.Name, p.Age, p.Health, p.Food, p.sway, p.Body, p.XP, p.pace, p.stride, len(clients[i].got), " ")
			}
			for _, e := range b.of("cow") {
				line += fmt.Sprint(e.ID, e.Body, " ")
			}
			lines = append(lines, line)
		}
		return lines
	}
	quietTurns, sharedTurns = 0, 0
	got, want := play(false), play(true)
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("tick %d:\n%s\nwithout workers:\n%s", i, got[i], want[i])
		}
	}
	if quietTurns < 1000 || sharedTurns < 100 {
		t.Errorf("workers did %d turns alone and a part of %d others", quietTurns, sharedTurns)
	}
}

func TestNothingHappensToMostPlayers(t *testing.T) {
	b := newLab(t, nil)
	p, _ := b.join("Alice", 0.5, 64, 0.5)
	b.pass(5)
	quiet := func(what string, want bool, before func()) {
		t.Helper()
		b.pass(3)
		quietTurns = 0
		if before != nil {
			before()
		}
		if b.pass(1); quietTurns == 1 != want {
			t.Errorf("%s: %d quiet turns", what, quietTurns)
		}
	}
	quiet("a player that stands", true, nil)
	quiet("a walk", true, func() { b.Walk(p, plus(p.Body.Pos, geom.Vec3{X: 0.2, Z: 0.1}), true) })
	quiet("another item in the hand", false, func() { p.Held++ })
	quiet("sneaking", false, func() { b.SetSneaking(p, true) })
	quiet("sneaking on", true, nil)
	quiet("getting up", false, func() { b.SetSneaking(p, false) })
	quiet("a wound", false, func() { b.Hurt(p.Entity, b.Damage(cactus), 3) })
	quiet("a wound that heals later", true, nil)
	p.Food.Saturation = 5
	quiet("tired after a good meal", true, func() { p.Food.Exhaustion = hungerStep + 0.5 })
	equal(t, "food after that", [2]float32{p.Food.Exhaustion, p.Food.Saturation}, [2]float32{0.5, 4})
	p.Food.Saturation = 1
	quiet("tired and hungry", false, func() { p.Food.Exhaustion = hungerStep + 0.5 })
	p.Food = fed
	quiet("a push that nobody else feels", true, func() { p.sway.vel = geom.Vec3{X: 0.2} })
	if x := p.sway.vel.X; x <= 0 || x >= 0.2 {
		t.Errorf("the push goes on with %v", x)
	}
	cow := b.Spawn(b.level, b.Types.ID("minecraft:cow"), plus(p.Body.Pos, geom.Vec3{X: 0.9}), Summoned)
	bodyOf(cow).Still = true
	quiet("a push towards a cow", false, func() { p.sway.vel = geom.Vec3{X: 0.4} })
	b.exit(cow, entity.Discarded)
	quiet("a thing at its feet", false, func() {
		b.pass(400)
		b.DropItem(b.level, p.Body.Pos, geom.Vec3{}, b.stack("stone", 1), 0)
	})
	quiet("water", false, func() {
		at := blockAt(p.Body.Pos)
		b.blocks.Put(at.X, at.Y, at.Z, "water")
	})
}

// TestNearestOfManyPlayers compares what beings know of the players around their region with a look at all of them.
func TestNearestOfManyPlayers(t *testing.T) {
	b, _ := newPlain(t)
	r := rand.New(rand.NewPCG(8, 8))
	at := func() geom.Vec3 {
		return geom.Vec3{X: r.Float64()*(herdRegionsX*64-2) + 1, Y: 57 + r.Float64()*60, Z: r.Float64()*(herdRegionsZ*64-2) + 1}
	}
	var asked, close atomic.Int32
	k := animal("cow", 1, 1, 1, "")
	k.goals = nil
	k.act = func(t *thought) {
		for _, reach := range []float64{10, nearSight, 100} {
			var want, got []*Player
			for _, p := range t.w.room.players {
				if p.Mode != Spectator && !p.Dead() && between(p.Body.Pos, t.e.Body.Pos) <= reach*reach {
					want = append(want, p)
				}
			}
			for _, h := range t.w.humans(reach) {
				if p := t.w.room.players[h.who]; between(h.at, t.e.Body.Pos) <= reach*reach {
					got = append(got, p)
				}
			}
			if !slices.Equal(got, want) {
				b.t.Fatalf("%d players within %v blocks, want %d", len(got), reach, len(want))
			}
			close.Add(int32(len(want)))
		}
		var want *Player
		most := math.Inf(1)
		for _, p := range t.w.room.players {
			if d := between(p.Body.Pos, t.e.Body.Pos); d < most && p.Mode != Spectator && !p.Dead() {
				want, most = p, d
			}
		}
		if p, far := t.nearest(); p != want || math.Abs(far-most) > 1e-9 {
			b.t.Fatalf("the nearest player is %v away, want %v", math.Sqrt(far), math.Sqrt(most))
		}
		asked.Add(1)
	}
	b.teach("cow", k)
	for range 300 {
		b.Spawn(b.level, b.Types.ID("minecraft:cow"), at(), Summoned)
	}
	for i := range 60 {
		p, _ := b.join(fmt.Sprint("Player", i), 0, 0, 0)
		b.Move(p.Entity, Place{Level: b.level, Pos: at()})
		if i%10 == 0 {
			b.SetMode(p, Spectator)
		}
		if i%10 == 1 {
			b.SetHealth(p.Entity, 0)
		}
		if i%20 == 19 {
			b.pass(1)
		}
	}
	if asked.Load() < 500 || close.Load() == 0 {
		t.Errorf("only %d beings were asked, %d players were close", asked.Load(), close.Load())
	}
}

// TestSearchesFindTheSame compares what beings find among items, points and players around them with a look at everybody.
func TestSearchesFindTheSame(t *testing.T) {
	b, _ := newPlain(t)
	r := rand.New(rand.NewPCG(8, 9))
	at := func() geom.Vec3 { // on 4x4 chunks, crowded ones and others
		x, z := r.Float64()*30+1, r.Float64()*60+1
		if r.IntN(4) == 0 {
			x += 32
		}
		return geom.Vec3{X: x, Y: 57 + r.Float64()*3, Z: z}
	}
	var items, orbs, witnesses, pulls, victims atomic.Int32
	k := animal("cow", 1, 1, 1, "")
	k.goals = nil
	k.act = func(t *thought) {
		around := func(box geom.AABB, fits func(o *entity.Entity) bool) (list []*entity.Entity) {
			t.w.room.ents.Around(box, func(o *entity.Entity) bool {
				if fits(o) {
					list = append(list, o)
				}
				return true
			})
			return list
		}
		for _, reach := range []float64{itemReach, 4, 16, 200} {
			box := entity.Grow(t.b.Box(), reach, reach/2, reach)
			want := around(box, func(o *entity.Entity) bool { _, ok := o.Logic.(*Item); return ok })
			var got []*entity.Entity
			t.w.items(box, func(o *entity.Entity, it *Item) bool {
				if o.Logic != it {
					b.t.Fatal("an item with the logic of another one")
				}
				got = append(got, o)
				return true
			})
			if items.Add(int32(len(want))); !slices.Equal(got, want) {
				b.t.Fatalf("%d items within %v blocks, want %d", len(got), reach, len(want))
			}
			most := len(want) / 2
			got = got[:0]
			if t.w.items(box, func(o *entity.Entity, _ *Item) bool { got = append(got, o); return len(got) < most }); most > 0 && !slices.Equal(got, want[:most]) {
				b.t.Fatal("a search does not end when it should")
			}
		}
		for _, e := range around(entity.Grow(t.b.Box(), 3, 3, 3), func(o *entity.Entity) bool { return o.Type == t.w.s.known.orb }) {
			o := e.Logic.(*Orb)
			near := around(entity.Grow(e.Body.Box(), orbMerge, orbMerge, orbMerge), func(x *entity.Entity) bool { _, ok := t.w.room.twins(e, o, x); return ok })
			if orbs.Add(1); t.w.twin(e, o) != (len(near) > 0) {
				b.t.Fatalf("an orb with %d others like it finds %v", len(near), len(near) == 0)
			}
		}
		var witness, puller entity.ID
		seen, pulled := netherSight*netherSight, orbReach*orbReach
		for _, p := range t.w.room.players {
			d := between(p.Body.Pos, t.b.Pos)
			if d < seen && p.Mode != Spectator && !p.Dead() && t.sees(p.Entity) {
				witness, seen = p.ID, d
			}
			if d < pulled && t.w.attracts(p.Entity) && !p.Dead() {
				puller, pulled = p.ID, d
			}
		}
		if id := t.netherWitness(netherSight); id != witness {
			b.t.Fatalf("player %d sees it, want %d", id, witness)
		}
		body, n := *t.b, orbMotion{}
		if t.w.follow(t.e, &body, &n); n.target != puller {
			b.t.Fatalf("player %d pulls an orb, want %d", n.target, puller)
		}
		witnesses.Add(int32(switched(witness != 0)))
		pulls.Add(int32(switched(puller != 0)))

		var victim *entity.Entity
		most := goatFar * goatFar
		compare := func(o *entity.Entity) bool {
			far := between(o.Body.Pos, t.b.Pos)
			if far <= most && !contains(b.classes["Goat"], o.Type) && !contains(b.classes["Ghast"], o.Type) && t.goatFair(o) != nil {
				victim, most = o, far
			}
			return true
		}
		t.w.room.ents.Around(entity.Grow(t.b.Box(), goatFar, goatFar, goatFar), compare)
		for _, p := range t.w.room.players {
			compare(p.Entity)
		}
		if victim != nil && !t.sees(victim) {
			victim = nil
		}
		if o := t.goatVictim(); o != victim {
			b.t.Fatal("a goat rams somebody else")
		} else if o != nil && isPlayer(o) {
			victims.Add(1)
		}
	}
	b.teach("cow", k)
	for i := range 40 {
		p, _ := b.join(fmt.Sprint("Player", i), 0, 0, 0)
		to := at()
		if i%4 == 3 { // around the region
			to.X += 60
		}
		b.Move(p.Entity, Place{Level: b.level, Pos: to})
		if i%8 == 0 {
			b.SetMode(p, Spectator)
		}
		if i%8 == 1 {
			b.SetHealth(p.Entity, 0)
		}
	}
	for i := range 90 {
		b.Spawn(b.level, b.Types.ID("minecraft:cow"), at(), Summoned)
		b.DropItem(b.level, at(), geom.Vec3{}, b.stack([]string{"stone", "egg"}[i%2], 1), 0)
		b.enter(b.newOrb(at(), orbSizes[7+i%2]), b.level)
	}
	b.pass(30)
	if items.Load() == 0 || orbs.Load() == 0 || witnesses.Load() == 0 || pulls.Load() == 0 || victims.Load() == 0 {
		t.Errorf("saw %d items, %d orbs, %d witnesses, %d who pull orbs and %d to ram", items.Load(), orbs.Load(), witnesses.Load(), pulls.Load(), victims.Load())
	}
}
