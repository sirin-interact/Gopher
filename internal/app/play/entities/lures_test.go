package entities

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

// decoy decides around whom beings appear.
type decoy struct {
	Quiet
	luring func(p *Player, reach *int32) bool
	asked  map[string]int
}

func (*decoy) Wants() Frequent { return Arrivals }

func (d *decoy) Luring(p *Player, reach *int32) bool {
	if d.asked == nil {
		d.asked = map[string]int{}
	}
	d.asked[p.Name]++
	return d.luring == nil || d.luring(p, reach)
}

// newNight is a dark plain full of monsters to come.
func newNight(t *testing.T, d *decoy) *lab {
	b := newWild(t, oldBiome, &testSky{darkness: night})
	b.env.Listener, b.Entities.hears = d, d.Wants()
	b.place(-192, 63, -192, 191, 63, 191, "stone")
	b.light(64)
	return b
}

// monstersAround counts the monsters within some chunks of a place, and all of them.
func (b *lab) monstersAround(at geom.Vec3, reach int32) (near, all int) {
	home := entity.ChunkAt(at)
	for _, e := range append(b.of("zombie"), b.of("spider")...) {
		c := entity.ChunkAt(e.Body.Pos)
		if all++; max(abs(c.X-home.X), abs(c.Z-home.Z)) <= reach {
			near++
		}
	}
	return near, all
}

func TestOthersDecideAroundWhomBeingsAppear(t *testing.T) {
	refused := map[string]bool{"Bela": true}
	d := &decoy{luring: func(p *Player, _ *int32) bool { return !refused[p.Name] }}
	b := newNight(t, d)
	p, _ := b.join("Anna", -170.5, 64, 0.5)
	q, _ := b.join("Bela", 170.5, 64, 0.5)
	b.appearFor(1600)
	near, all := b.monstersAround(p.Body.Pos, spawnReach)
	if _, n := b.crowds(p); near < 30 || n > 70+overfull || all != near {
		t.Errorf("%d monsters around the one who may have them, and %d in all", near, all)
	}
	c := b.level.Blocks.Column(entity.ChunkAt(q.Body.Pos))
	equal(t, "time that the other one spent there", c.Inhabited, 1600)

	refused["Anna"], refused["Bela"] = true, false
	for _, e := range append(b.of("zombie"), b.of("spider")...)[10:] { // the land is so small that it has room for 82 in all
		b.exit(e, entity.Discarded)
	}
	_, all = b.monstersAround(p.Body.Pos, spawnReach)
	b.appearFor(1600)
	_, more := b.monstersAround(p.Body.Pos, spawnReach)
	_, n := b.crowds(q)
	if near, _ := b.monstersAround(q.Body.Pos, spawnReach); near < 30 || n > 70+overfull || more != all+near {
		t.Errorf("%d monsters around the other one, and %d of %d in all", near, more, all)
	}
	for _, e := range append(b.of("zombie"), b.of("spider")...) {
		b.exit(e, entity.Discarded)
	}
	refused["Bela"] = true
	b.appearFor(400)
	_, all = b.monstersAround(p.Body.Pos, spawnReach)
	equal(t, "monsters when nobody may have them", all, 0)
}

// TestTheRefusedStillKeepBeingsAway looks at the place around somebody who stands next to a player for whom beings appear.
func TestTheRefusedStillKeepBeingsAway(t *testing.T) {
	b := newNight(t, &decoy{luring: func(p *Player, _ *int32) bool { return p.Name != "Bela" }})
	b.join("Anna", 0.5, 64, 0.5)
	q, _ := b.join("Bela", 50.5, 64, 0.5)
	b.appearFor(1600)
	near, all := b.monstersAround(geom.Vec3{X: 0.5, Z: 0.5}, spawnReach)
	if near < 30 || all != near {
		t.Errorf("%d monsters, %d of them in reach", all, near)
	}
	for _, e := range append(b.of("zombie"), b.of("spider")...) {
		if d := math.Sqrt(between(e.Body.Pos, q.Body.Pos)); d < leastFar {
			t.Errorf("a monster appeared %.1f blocks from the other one", d)
		}
	}
}

func TestSharedLimitsHeedWhoIsRefused(t *testing.T) {
	b := newNight(t, &decoy{luring: func(p *Player, _ *int32) bool { return p.Name != "Bela" }})
	b.rooms[0].set.Shared = true
	p, _ := b.join("Anna", -170.5, 64, 0.5)
	b.join("Bela", 170.5, 64, 0.5)
	b.appearFor(1600)
	if near, all := b.monstersAround(p.Body.Pos, spawnReach); near < 30 || all != near {
		t.Errorf("%d monsters around the one who may have them, and %d in all", near, all)
	}
}

// TestLimitsHoldWhenTheAnswerChanges has others far away, whose share of the common limit nobody uses.
func TestLimitsHoldWhenTheAnswerChanges(t *testing.T) {
	coin := rand.New(rand.NewPCG(1, 1))
	for _, x := range []struct {
		name  string
		usual int32
		reach func(tick int) int32
		most  int
	}{
		{"refused in even ticks", 8, func(tick int) int32 { return int32(tick % 2 * 8) }, 70 + overfull},
		{"refused in every fourth tick", 8, func(tick int) int32 { return int32(min(tick%4, 1) * 8) }, 70 + overfull},
		{"refused at random", 8, func(int) int32 { return coin.Int32N(2) * 8 }, 70 + overfull},
		// Whenever the reach is short, those further away do not count.
		{"further in odd ticks", 2, func(tick int) int32 { return int32(2 + tick%2*6) }, 2 * (70 + overfull)},
		{"further only when all are counted", 2, func(tick int) int32 { return int32(8 - min(tick%4, 1)*6) }, 70 + overfull},
	} {
		d := &decoy{}
		b := newNight(t, d)
		d.luring = func(p *Player, reach *int32) bool {
			if p.Name == "Anna" {
				*reach = x.reach(d.asked["Anna"] - 1)
			}
			return *reach > 0
		}
		set := Usual()
		set.SpawnReach = x.usual
		b.rooms[0].settle(b.Entities, set)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for i := range 5 {
			b.join(fmt.Sprint("Far", i), 5000*float64(i+1), 64, 0.5)
		}
		b.appearFor(3200)
		if near, all := b.monstersAround(p.Body.Pos, spawnReach); near < 30 || near > x.most || all != near {
			t.Errorf("%s: %d monsters around her, and %d in all", x.name, near, all)
		}
	}
}

func TestOthersDecideHowFarAroundBeingsAppear(t *testing.T) {
	for _, x := range []struct {
		name               string
		usual, own         int32
		within, least, all int32 // chunks around the player, and monsters
	}{
		{"fewer", 8, 3, 4, 30, 70 + overfull}, // a group may stray into the next chunk
		{"more", 3, 8, 8, 50, 70 + overfull},
		{"far too many", 8, 127, 8, 50, 70 + overfull},
		{"none", 8, 0, 0, 0, 0},
		{"less than none", 8, -3, 0, 0, 0},
	} {
		b := newNight(t, &decoy{luring: func(_ *Player, reach *int32) bool {
			equal(t, x.name+": reach that is offered", *reach, x.usual)
			*reach = x.own
			return true
		}})
		set := Usual()
		set.SpawnReach = x.usual
		b.rooms[0].settle(b.Entities, set)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.appearFor(1600)
		near, all := b.monstersAround(p.Body.Pos, x.within)
		if near != all || all < int(x.least) || all > int(x.all) {
			t.Errorf("%s: %d monsters, %d of them within %d chunks", x.name, all, near, x.within)
		}
		if x.name == "more" {
			if inner, _ := b.monstersAround(p.Body.Pos, 4); inner == all {
				t.Errorf("%s: all %d monsters are close by", x.name, all)
			}
		}
		shares, _ := b.Shares(b.level)
		for _, share := range shares {
			if share.Name == "monster" {
				equal(t, x.name+": monsters that all may have", share.Limit, 70)
			}
		}
	}
}

func TestWhoIsAskedAboutBeingsToCome(t *testing.T) {
	d := &decoy{}
	b := newNight(t, d)
	b.join("Anna", 0.5, 64, 0.5)
	q, _ := b.join("Bela", 5.5, 64, 0.5)
	r := b.rooms[0]
	asked := func(what string, anna, bela int) {
		t.Helper()
		clear(d.asked)
		b.appearFor(10)
		equal(t, what, [2]int{d.asked["Anna"], d.asked["Bela"]}, [2]int{anna, bela})
	}
	asked("in every tick", 10, 10)
	q.Unnoticed = true
	asked("not about those who never count", 10, 0)
	q.Unnoticed, q.Mode = false, Spectator
	asked("not about spectators", 10, 0)
	q.Mode = Survival
	b.rules.off["minecraft:spawn_mobs"] = true
	asked("not where the rule forbids it", 0, 0)
	delete(b.rules.off, "minecraft:spawn_mobs")
	r.set.NoArrivals = true
	asked("not where the owner forbids it", 0, 0)
	r.set.NoArrivals = false
	for i := range r.every {
		r.every[i] = 0
	}
	asked("not while nothing looks for a place", 0, 0)
	for i := range r.every {
		r.every[i] = 1
	}
	d.luring = func(p *Player, _ *int32) bool {
		if p.Name == "Anna" {
			b.Leave(q)
		}
		return true
	}
	asked("not about somebody who has just left", 10, 0)
}

// TestZoneFollowsTheSettings changes the range while players are there, as a reload does.
func TestZoneFollowsTheSettings(t *testing.T) {
	b := newWild(t, oldBiome, &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	r := b.rooms[0]
	r.zone.move(r)
	for i, reach := range []int32{4, 8, 2, 6} {
		set := Usual()
		set.SpawnReach = reach
		r.settle(b.Entities, set)
		for range 2 {
			r.zone.move(r)
			home, side := entity.ChunkAt(p.Body.Pos), 2*reach+1
			equal(t, "chunks of the zone", len(r.zone.chunks), int(side*side))
			for c, n := range r.zone.chunks {
				if n != 1 || max(abs(c.X-home.X), abs(c.Z-home.Z)) > reach {
					t.Fatalf("chunk %v counts %d times with a range of %d around %v", c, n, reach, home)
				}
			}
			b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: float64(i)*40 - 60, Y: 64, Z: 0.5}})
		}
	}
}

func TestLuresOfEveryVersion(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			z := newZooPark(t, version, geom.ChunkPos{X: 2, Z: 2}, false)
			z.overrun()
			may := false
			d := &decoy{luring: func(*Player, *int32) bool { return may }}
			z.env.Listener, z.Entities.hears = d, d.Wants()
			z.join("Anna", 64.5, 64, 64.5)
			others := func() (n int) {
				for _, e := range z.all() {
					if !isPlayer(e) {
						n++
					}
				}
				return n
			}
			z.run(1, 40, func(int) {})
			equal(t, "times asked", d.asked["Anna"], 40)
			equal(t, "beings around somebody who may have none", others(), 0)
			may = true
			z.run(1, 40, func(int) {})
			if others() == 0 {
				t.Error("nothing appears around somebody who may have them")
			}
		})
	}
}
