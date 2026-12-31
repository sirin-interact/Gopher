package encounters

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestCreateAndGone(t *testing.T) {
	eachVersion(t, func(b *lab) {
		b.ears.refuse = only("Spawning cow")
		if e := b.s.create(b.land, being("minecraft:cow", at(0, 64, 0), 0), "RAID"); e != nil || b.ears.count("Spawning cow RAID") != 1 {
			b.t.Errorf("%v appears after %v", e, b.ears.calls)
		}
		if e := b.s.create(b.land, being("minecraft:unicorn", at(0, 64, 0), 0), "RAID"); e != nil || len(b.warnings) != 1 {
			b.t.Errorf("%v appears, warnings: %v", e, b.warnings)
		}
		b.ears.refuse = nil
		vanishes := func(_ string, e *entity.Entity, _ any) { e.Removed = entity.Discarded }
		b.ears.meddle = vanishes
		if e := b.s.create(b.land, being("minecraft:cow", at(0, 64, 0), 0), "RAID"); e != nil {
			b.t.Error("something that a plugin has removed is there")
		}
		b.ears.meddle = nil

		ravager := b.s.create(b.land, being("minecraft:ravager", at(0.5, 64, 0.5), 90), "RAID")
		rider := b.s.create(b.land, being("minecraft:pillager", at(0.5, 64, 0.5), 90), "RAID")
		if ravager.Body.Rot.Yaw != 90 || !b.ents.Ride(rider, ravager) {
			b.t.Fatalf("a rider at %v", ravager.Body.Rot)
		}
		cart := b.summon("minecart", at(3.5, 64, 0.5), "")
		if !b.ents.Ride(ravager, cart) {
			b.t.Fatal("no ride for a ravager")
		}
		b.ents.Erase(ravager, entities.Erased)
		if rider.Vehicle != 0 || len(cart.Riders) != 0 || b.s.here(b.land, ravager) || !b.s.here(b.land, rider) {
			b.t.Errorf("the rider sits on %d, in the cart are %v", rider.Vehicle, cart.Riders)
		}
		b.pass(1)
	})
}

func TestMovesStayInLandThatRuns(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e := b.summon("wither", at(8, 80, 8), "{NoAI:1b}")
		b.inactive[geom.ChunkPos{X: 1}] = true
		for _, c := range []struct {
			to    geom.Vec3
			moves bool
		}{{at(15, 90, 8), true}, {at(16, 90, 8), false}, {at(-3, 90, 8), true}, {at(8, 90, labSize*16+17), false}} {
			was, body := e.Body.Pos, e.Body
			body.Pos = c.to
			moved := b.s.move(b.land, e, body)
			want := c.to
			if !c.moves {
				want = was
			}
			if moved != c.moves || e.Body.Pos != want || e.Next.Pos != want {
				b.t.Errorf("to %v: %t, now it is at %v and %v", c.to, moved, e.Body.Pos, e.Next.Pos)
			}
			b.pass(1)
		}
	})
}

func TestNearAndPeople(t *testing.T) {
	eachVersion(t, func(b *lab) {
		r := rand.New(rand.NewPCG(5, 6))
		spot := func() geom.Vec3 { return at(r.Float64()*80-40, 64, r.Float64()*80-40) }
		for range 40 {
			b.summon("armor_stand", spot(), "")
		}
		for _, name := range []string{"Anna", "Bert", "Cora", "Dora", "Emil"} {
			b.join(name, spot())
		}
		b.people["Bert"].Mode = entities.Spectator
		b.hit(nil, b.people["Cora"].Entity, 1000)
		b.carry(b.people["Dora"], b.in(nether), at(0, 64, 0))
		b.pass(1)
		for range 50 {
			middle, reach := spot(), r.Float64()*40
			var want []*entity.Entity
			for _, e := range b.all("armor_stand") {
				if apart(e.Body.Pos, middle) <= reach {
					want = append(want, e)
				}
			}
			got := b.s.near(b.land, middle, reach, func(e *entity.Entity) bool { return e.Type == b.types.ID("minecraft:armor_stand") })
			for i, e := range got {
				if !slices.Contains(want, e) || i > 0 && apart(got[i-1].Body.Pos, middle) > apart(e.Body.Pos, middle) {
					b.t.Fatalf("%d is at the wrong place", i)
				}
			}
			var names []string
			for _, p := range b.s.people(b.land, middle, reach) {
				names = append(names, p.Name)
			}
			anna, emil := apart(b.people["Anna"].Body.Pos, middle), apart(b.people["Emil"].Body.Pos, middle)
			var there []string
			if anna <= reach {
				there = append(there, "Anna")
			}
			if emil <= reach {
				there = append(there, "Emil")
			}
			if emil < anna {
				slices.Reverse(there)
			}
			if len(got) != len(want) || !slices.Equal(names, there) {
				b.t.Fatalf("%d of %d stands, %v instead of %v", len(got), len(want), names, there)
			}
			watched := min(anna, emil, apart(b.people["Bert"].Body.Pos, middle), apart(b.people["Cora"].Body.Pos, middle)) <= reach
			if b.s.watched(b.land, middle, reach) != watched {
				b.t.Fatalf("watched: %t", !watched)
			}
		}
	})
}

func TestThingsThatFly(t *testing.T) {
	anybody := func(e *entity.Entity) bool { return entities.LivingOf(e) != nil }
	eachVersion(t, func(b *lab) {
		b.fill(20, 64, 0, 20, 68, 0, "stone")
		cow := b.summon("cow", at(10.5, 64, 0.5), "{NoAI:1b}")
		owner := b.summon("ghast", at(0.5, 64, 0.5), "{NoAI:1b}")
		b.pass(1)
		start := func(from geom.Vec3) (*entity.Entity, *flight) {
			e := b.summon("dragon_fireball", from, "")
			e.Body.Vel = at(0.75, 0, 0)
			return e, &flight{age: 8}
		}
		fly := func(e *entity.Entity, f *flight) entities.Impact {
			for range 100 {
				if h, met := b.s.fly(b.land, e, f, owner, anybody); met {
					return h
				}
			}
			b.t.Fatalf("it is at %v and meets nothing", e.Body.Pos)
			return entities.Impact{}
		}
		e, f := start(at(0.5, 64.5, 0.5))
		half := float64(cow.Body.Size.Width) / 2
		for age, margin := range map[int32]float64{1: 0, 2: 0, 3: 0.05, 7: 0.25, 8: 0.3, 900: 0.3} {
			e, f = start(at(0.5, 64.5, 0.5))
			f.age = age
			if h := fly(e, f); h.Entity != cow || math.Abs(h.At.X-(10.5-half-margin)) > 1e-6 || e.Body.Pos != h.At || !f.away {
				b.t.Errorf("in tick %d it meets %+v and has left its owner: %t", age, h, f.away)
			}
		}
		f.struck = append(f.struck, cow.ID)
		if h := fly(e, f); h.Entity != nil || h.Block != pos(20, 64, 0) || h.Face != geom.West || e.Body.Pos.X != 20 {
			b.t.Errorf("after the cow it meets %+v", h)
		}
		back, g := start(at(0.5, 64.5, 0.5))
		for range 9 {
			b.s.fly(b.land, back, g, owner, func(*entity.Entity) bool { return false })
		}
		back.Body.Vel.X = -0.75
		if h := fly(back, g); h.Entity != owner {
			b.t.Errorf("on its way back it meets %+v", h)
		}
		inside, g := start(at(10.5, 64.5, 0.5))
		if h := fly(inside, g); h.Block != pos(20, 64, 0) {
			b.t.Errorf("from inside of a cow it meets %+v", h)
		}
		b.asleep = true
		still, g := start(at(3.5, 64.5, 0.5))
		if _, met := b.s.fly(b.land, still, g, owner, anybody); met || still.Body.Pos.X != 3.5 {
			b.t.Errorf("it flies to %v where nothing runs", still.Body.Pos)
		}
	})
}

func TestBlasts(t *testing.T) {
	eachVersion(t, func(b *lab) {
		e := b.summon("wither", at(0.5, 64, 0.5), "{NoAI:1b}")
		var yields []float32
		b.ears.meddle = func(call string, _ *entity.Entity, about any) {
			switch x := about.(type) {
			case primed:
				*x.power = 2
			case *blocks.Blast:
				yields = append(yields, x.Yield)
			}
		}
		for _, decays := range []int32{0, 1} {
			b.rules["minecraft:mob_explosion_drop_decay"] = decays
			if !b.s.blast(b.land, blocks.Explosion{At: at(0.5, 64, 0.5), Power: 7, Source: e}) {
				b.t.Error("no explosion")
			}
		}
		if !slices.Equal(yields, []float32{1, 0.5}) {
			b.t.Errorf("yields %v", yields)
		}
		b.ears.calls, b.ears.refuse = nil, only("Priming")
		if b.s.blast(b.land, blocks.Explosion{At: at(0.5, 64, 0.5), Power: 7, Source: e}) || b.ears.count("Exploding") > 0 {
			b.t.Errorf("an explosion that nobody wants: %v", b.ears.calls)
		}
	})
}

func TestWhatIsSent(t *testing.T) {
	eachVersion(t, func(b *lab) {
		here := at(-3.5, 70.2, 9)
		for _, global := range []int32{1, 0} {
			b.rules["minecraft:global_sound_events"] = global
			b.news = nil
			b.s.everywhere(b.land, here, b.s.known.dragonDies)
			list := b.events(b.s.known.dragonDies)
			if len(list) != 1 || list[0].everyone != (global == 1) || list[0].message.(*out.WorldEvent).Global != (global == 1) || list[0].message.(*out.WorldEvent).Pos != pos(-4, 70, 9) {
				b.t.Errorf("with the rule at %d: %+v", global, list)
			}
		}
		b.s.play(b.land, here, "minecraft:entity.wither.death", 5, 1)
		list := b.sounds("entity.wither.death")
		if len(list) != 1 || list[0].distance != 80 {
			b.t.Fatalf("heard %+v", list)
		}
		if m := list[0].message.(*out.Sound); m.ID != b.data.ID("minecraft:sound_event", "minecraft:entity.wither.death") || m.Entity != -1 || m.At != here || m.Source != hostile {
			b.t.Errorf("a sound %+v", m)
		}
	})
}

func TestSmallHelpers(t *testing.T) {
	r := rand.New(rand.NewPCG(8, 9))
	for range 1000 {
		var id entity.UUID
		for i := range id {
			id[i] = byte(r.Uint32())
		}
		if again, ok := entity.ReadUUID(id.Ints()); !ok || again != id {
			t.Fatalf("%x becomes %x", id, again)
		}
		from, to, most := r.Float32()*720-360, r.Float32()*720-360, r.Float32()*30
		got := turned(from, to, most)
		left := func(a, b float32) float64 { return math.Abs(math.Remainder(float64(b-a), 360)) }
		if left(from, got) > float64(most)+1e-3 || math.Abs(left(from, to)-min(left(from, to), float64(most))-left(got, to)) > 1e-3 {
			t.Fatalf("from %v to %v by %v: %v", from, to, most, got)
		}
		v := geom.Vec3{X: r.Float64() - 0.5, Z: r.Float64() - 0.5}
		sin, cos := math.Sincos(float64(yawOf(v)) * math.Pi / 180)
		if ahead := (geom.Vec3{X: -sin, Z: cos}); apart(ahead, v.Times(1/length(v))) > 1e-6 {
			t.Fatalf("%v looks to %v", v, ahead)
		}
	}
	for _, bad := range []any{nil, "x", []int32{1, 2, 3}, []int64{1, 2, 3, 4}, nbt.NewList(nbt.Int, int32(1))} {
		if _, ok := entity.ReadUUID(bad); ok {
			t.Errorf("%v is an id", bad)
		}
	}
	m := &entities.Mob{Parts: []geom.AABB{{Min: at(0, 0, 0), Max: at(1, 1, 1)}, {Min: at(4, 0, 0), Max: at(5, 1, 1)}}}
	for x, want := range map[float64]struct {
		part     int
		distance float64
	}{0.5: {0, 0}, 2: {0, 1}, 3: {1, 1}, 7: {1, 2}} {
		if part, d := closestPart(&entity.Entity{Logic: m}, at(x, 0.5, 0.5)); part != want.part || d != want.distance {
			t.Errorf("at %v part %d is %v away", x, part, d)
		}
	}
	if part, _ := closestPart(&entity.Entity{}, at(0, 0, 0)); part != -1 {
		t.Errorf("a thing has part %d", part)
	}
	if (set{true}).has(-1) || (set{true}).has(1) || !(set{true}).has(0) {
		t.Error("the wrong members of a set")
	}
}
