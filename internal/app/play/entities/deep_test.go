package entities

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const deepMidnight = 18000

// inTheDeep runs a test in every version, at night.
func inTheDeep(t *testing.T, test func(t *testing.T, b *lab, sky *testSky)) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			sky := &testSky{darkness: night, day: deepMidnight}
			test(t, newPackLab(t, version, sky), sky)
		})
	}
}

// warden puts up one that does not sniff.
func (b *lab) warden(x, z float64) (*entity.Entity, *Mob, *Warden) {
	e, m := b.put("warden", x, 64, z)
	own := m.Nature.(*Warden)
	own.sniffed, own.waits = math.MaxInt32, math.MaxInt32
	return e, m, own
}

// deepPen builds walls around a place that keep a warden in and let vibrations through.
func (b *lab) deepPen(x, z int32) {
	b.blocks.Fill(x-2, 64, z-2, x+2, 68, z+2, "stone")
	b.blocks.Fill(x-1, 64, z-1, x+1, 67, z+1, "air")
}

// deepHeard returns how often a sound was played, and how loud.
func (b *lab) deepHeard(name string) (n int, volume float32) {
	for _, m := range b.audience.near {
		if x, ok := m.(*out.Sound); ok && x.Name == key.MC(name) {
			if n++; x.ID == registry.None {
				b.t.Errorf("there is no sound %s", name)
			}
			volume = x.Volume
		}
	}
	return n, volume
}

// deepPitches reports whether a sound had several pitches, none below 0.8 or above 1.2.
func (b *lab) deepPitches(name string) bool {
	low, high := float32(2), float32(0)
	for _, m := range b.audience.near {
		if x, ok := m.(*out.Sound); ok && x.Name == key.MC(name) {
			low, high = min(low, x.Pitch), max(high, x.Pitch)
		}
	}
	return low >= 0.8 && low < 1 && high > 1 && high <= 1.2
}

// deepShowed returns how often clients were shown an event of an entity.
func (b *lab) deepShowed(name string) (n int) {
	for _, m := range b.audience.watchers {
		if x, ok := m.(*out.EntityStatus); ok && x.Code == b.data.EntityEvents[name] {
			n++
		}
	}
	return n
}

func (b *lab) deepParticles(name string) (n int) {
	for _, m := range b.audience.near {
		if x, ok := m.(*out.Particles); ok && x.Type == b.data.ID("minecraft:particle_type", key.MC(name)) {
			n++
		}
	}
	return n
}

// deepEncodes checks that clients can be told of everything that has happened.
func (b *lab) deepEncodes() {
	b.t.Helper()
	c, err := codec.New(codec.Config{Table: codec.NewTable(), Data: b.data, Packets: b.data.Packets})
	if err != nil {
		b.t.Fatal(err)
	}
	for _, m := range slices.Concat(b.audience.near, b.audience.watchers) {
		if _, err := c.Append(nil, m); err != nil {
			b.t.Errorf("%T: %v", m, err)
		}
	}
}

func (b *lab) deepShown(e *entity.Entity, class, field string) any {
	return e.Meta[b.Types.Slot(class, field)]
}

// deepStrong gives a player more health than anything here can take.
func (b *lab) deepStrong(p *Player) {
	p.SetBase(b.known.maxHealth, 1024)
	b.SetHealth(p.Entity, 1024)
}

// hearingGround lets wardens hear noises as sculk does.
type hearingGround struct {
	struckGround
	b *lab
}

func (g *hearingGround) Listens(l *tick.Level) bool                 { return len(g.b.Keen(l)) > 0 }
func (*hearingGround) Within(*tick.Level, func(geom.ChunkPos)) bool { return true }
func (g *hearingGround) Strike(l *tick.Level, _ geom.BlockPos, _ geom.Face, at geom.Vec3, by *entity.Entity) {
	g.Noise(l, noise.Land, at, by, 0)
}
func (g *hearingGround) Noise(l *tick.Level, what noise.Event, at geom.Vec3, by *entity.Entity, _ registry.State) {
	id := noise.Table(g.b.data)[what]
	if !g.b.data.Tagged("minecraft:game_event", "minecraft:warden_can_listen", id) || by != nil && by.Flag(g.b.known.flags, flagSneaking) {
		return
	}
	for _, e := range g.b.Keen(l) {
		if e != by && between(e.Body.Pos, at) < 15*15 {
			g.b.Hear(e, id, at, by)
		}
	}
}

// inTheLoud runs a test in every version where wardens hear.
func inTheLoud(t *testing.T, test func(t *testing.T, b *lab)) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		b.SetFeeling(&hearingGround{b: b})
		test(t, b)
	})
}

// opens is the noise of a door.
func (b *lab) opens(x float64, by *entity.Entity) {
	b.feeling.Noise(b.level, noise.BlockOpen, geom.Vec3{X: x, Y: 64, Z: 0.5}, by, 0)
}

func TestKeenFollowsWardensWithinATick(t *testing.T) {
	inTheLoud(t, func(t *testing.T, b *lab) {
		first, _, _ := b.warden(0.5, 0.5)
		if !slices.Equal(b.Keen(b.level), []*entity.Entity{first}) {
			t.Fatal("the first warden is missing")
		}
		b.Dismiss(first)
		second, _, x := b.warden(1.5, 0.5)
		b.opens(2.5, nil)
		if !x.heard.on || !slices.Equal(b.Keen(b.level), []*entity.Entity{second}) {
			t.Fatal("the new warden missed a noise after the other left")
		}
		b.Dismiss(second)
		equal(t, "after the last warden left", len(b.Keen(b.level)), 0)
	})
}

func TestWardenHearsSteps(t *testing.T) {
	inTheLoud(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 3.5, 64, 0.5)
		walk := func(m *Mob) int32 {
			x := m.Nature.(*Warden)
			x.Grudges, x.coming, x.heard, x.dulled = nil, vibration{}, vibration{}, 0
			for i := range 40 {
				b.Walk(p, geom.Vec3{X: p.Body.Pos.X, Y: p.Body.Pos.Y, Z: float64(i) / 20}, true)
				b.pass(1)
			}
			b.pass(5)
			return x.top()
		}
		b.deepPen(0, 0)
		_, m, _ := b.warden(0.5, 0.5)
		p.SetFlag(b.known.flags, flagSneaking, true)
		equal(t, "anger at somebody who sneaks", walk(m), 0)
		p.SetFlag(b.known.flags, flagSneaking, false)
		b.audience.near = nil
		if got := walk(m); got < 33 || got > 35 {
			t.Errorf("anger at somebody who walks: %d", got)
		}
		equal(t, "what one sees", b.deepShowed("TENDRILS_SHIVER") > 0 && b.deepParticles("vibration") > 0, true)
		_, volume := b.deepHeard("entity.warden.tendril_clicks")
		equal(t, "volume", volume, 5)
		b.deepEncodes()
		b.SetMode(p, Creative)
		equal(t, "in creative mode", walk(m), 0)
	})
}

func TestWardenHearsHits(t *testing.T) {
	inTheLoud(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 14.5, 64, 0.5)
		b.deepPen(0, 0)
		b.deepPen(6, 0)
		_, _, x := b.warden(0.5, 0.5)
		cow, still := b.put("cow", 6.5, 64, 0.5)
		still.Still = true
		b.pass(1)
		for _, src := range []Source{{Type: b.Damage(playerAttack).Type, By: p.Entity}, b.Damage(Fall)} {
			x.Grudges, x.dulled = nil, 0
			b.Hurt(cow, src, 1)
			b.until("it hears that", 40, func() bool { return x.top() > 0 })
			equal(t, "anger at the victim", x.anger(cow.UUID) > 0, true)
			equal(t, "anger at the attacker", x.anger(p.UUID), 0)
			b.pass(vibrationPause)
		}
		x.Grudges, x.dulled = nil, 0
		b.Kill(cow)
		b.pass(deathLasts - 1)
		equal(t, "anger at the dead", x.top(), 0)
	})
}

func TestWardenHearsTheClosest(t *testing.T) {
	inTheLoud(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 9.5, 64, 0.5)
		q, _ := b.join("Berta", 4.5, 64, 0.5)
		b.deepPen(0, 0)
		_, _, x := b.warden(0.5, 0.5)
		for _, one := range []*Player{p, q, p} {
			b.opens(one.Body.Pos.X, one.Entity)
		}
		b.until("it hears one of them", 20, func() bool { return x.top() > 0 })
		equal(t, "anger", [2]bool{x.anger(p.UUID) > 0, x.anger(q.UUID) > 0}, [2]bool{false, true})
	})
}

func TestWardenHearsSwimmers(t *testing.T) {
	inTheLoud(t, func(t *testing.T, b *lab) {
		b.deepPen(0, 0)
		b.blocks.Fill(4, 62, -4, 9, 62, 4, "stone")
		b.blocks.Fill(4, 63, -4, 9, 66, 4, "water")
		_, _, x := b.warden(0.5, 0.5)
		p, _ := b.join("Anna", 6.5, 65, 0.5)
		swims := func(y float64) int32 {
			x.Grudges, x.coming, x.heard, x.dulled = nil, vibration{}, vibration{}, 0
			for i := range 40 {
				b.Walk(p, geom.Vec3{X: 6.5, Y: y, Z: float64(i) / 20}, false)
				b.pass(1)
			}
			return x.anger(p.UUID)
		}
		equal(t, "anger at who swims", swims(65) > 0, true)
		swims(68)
		equal(t, "anger at who flies", swims(68), 0)
	})
}

func TestWardenHearsWhatOthersTell(t *testing.T) {
	inTheLoud(t, func(t *testing.T, b *lab) {
		_, m, x := b.warden(0.5, 0.5)
		m.Still = true
		b.opens(4.5, nil)
		equal(t, "without a will", x.heard.on, false)
		m.Still = false
		stand := b.deepStand(4.5, 0.5)
		other, _, _ := b.warden(8.5, 0.5)
		for _, c := range []struct {
			what  string
			event noise.Event
			by    *entity.Entity
			want  bool
		}{
			{"a door", noise.BlockOpen, nil, true}, {"nothing that it listens to", noise.UseStart, nil, false},
			{"an armor stand", noise.BlockOpen, stand, false}, {"its own kind", noise.BlockOpen, other, false},
		} {
			x.heard = vibration{}
			b.feeling.Noise(b.level, c.event, geom.Vec3{X: 4.5, Y: 64, Z: 0.5}, c.by, 0)
			equal(t, c.what, x.heard.on, c.want)
		}
		x.heard = vibration{}
		b.exit(other, entity.Discarded)
		x.calm = 100
		b.opens(10.5, nil)
		n := b.until("it arrives", 40, func() bool { return b.deepShowed("TENDRILS_SHIVER") > 0 })
		near(t, "ticks for ten blocks", float64(n), 10/vibrationSpeed)
		b.opens(10.5, nil)
		equal(t, "another one within two seconds", x.heard.on, false)
		equal(t, "calm", x.calm, wardenCalm)
	})
}

func (b *lab) deepStand(x, z float64) *entity.Entity {
	b.t.Helper()
	e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:armor_stand").Put("Pos", doubles(geom.Vec3{X: x, Y: 64, Z: z})))
	if err != nil {
		b.t.Fatal(err)
	}
	if err := b.Enter(e, b.level); err != nil {
		b.t.Fatal(err)
	}
	return e
}

func TestWardenGoesToTheNoise(t *testing.T) {
	inTheLoud(t, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 30.5)
		place, ends := geom.BlockPos{X: 7, Y: 64}, map[geom.BlockPos]int{}
		for range 24 {
			e, m, x := b.warden(0.5, 0.5)
			b.pass(1)
			b.opens(7.5, nil)
			b.until("it feels it", 20, func() bool { return x.wary > 0 })
			at := e.Body.Pos
			equal(t, "ticks until it sets out", b.until("it goes", 20, func() bool { return e.Body.Pos != at }), wardenSetsOut+1)
			b.pass(90)
			equal(t, "is still on its way", m.mind.way != nil && m.mind.at < len(m.mind.way), false)
			if end := blockAt(e.Body.Pos); touching(end, place) {
				ends[end]++
			} else {
				t.Errorf("it stays at %v, which is not next to %v", end, place)
			}
			equal(t, "is angry", x.top(), 0)
			b.exit(e, entity.Discarded)
		}
		equal(t, "goes to different blocks around it", len(ends) >= 3, true)
		equal(t, "goes to the very block often", ends[place] > 4, false)
		e, _, x := b.warden(0.5, 0.5)
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 67, Z: 0.5}})
		x.notices(geom.Vec3{X: 9.5, Y: 64, Z: 0.5})
		b.until("it is on its way after a fall", 60, func() bool { return e.Body.Pos.X > 4 })
	})
}

func TestWardenGetsAngry(t *testing.T) {
	inTheLoud(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 8.5, 64, 0.5)
		b.deepStrong(p)
		b.deepPen(0, 0)
		e, m, x := b.warden(0.5, 0.5)
		for i := range int32(3) {
			b.until("it can feel something", 60, func() bool { return !x.numb(e) })
			equal(t, "hunts", m.mind.target, 0)
			b.opens(p.Body.Pos.X, p.Entity)
			b.pass(1)
			b.until("it feels it", 20, func() bool { return !x.coming.on })
			if got, most := x.top(), (i+1)*35; got > most || got < most-2*i-3 {
				t.Errorf("anger after %d vibrations: %d", i+1, got)
			}
			calm, _ := b.deepHeard("entity.warden.listening")
			angry, _ := b.deepHeard("entity.warden.listening_angry")
			equal(t, "how it listens", [2]int{calm, angry}, [2]int{1, int(i)})
		}
		roars := b.Types.Pose("roaring")
		b.until("it roars", 40, func() bool { return e.Body.Pose == roars })
		equal(t, "target while it roars", m.mind.target, 0)
		if got := x.top(); got < 3*35+20-6 || got > 3*35+20 {
			t.Errorf("anger when it begins to roar: %d", got)
		}
		at := e.Body.Pos
		heard := func() bool { n, _ := b.deepHeard("entity.warden.roar"); return n > 0 }
		equal(t, "ticks until one hears it", b.until("one hears it", 40, heard), wardenRoarsLate)
		equal(t, "ticks of the roar", b.until("it is done", 100, func() bool { return e.Body.Pose != roars }), 85-wardenRoarsLate)
		equal(t, "target after the roar", m.mind.target, p.ID)
		_, volume := b.deepHeard("entity.warden.roar")
		equal(t, "volume", volume, 3)
		equal(t, "stays", between(e.Body.Pos, at) < 0.3*0.3, true)
		b.blocks.Fill(-2, 64, -2, 2, 68, 2, "air")
		b.until("it hits", 400, func() bool { return p.Health < 1024 })
		n, _ := b.deepHeard("entity.warden.roar")
		equal(t, "roars", n, 1)
		b.deepEncodes()
	})
}

// TestWardenHasNoTimeToRoar hits one from several distances, and shoots at it.
func TestWardenHasNoTimeToRoar(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		for _, c := range []struct {
			far   float64
			shot  bool
			roars bool
		}{{4, false, false}, {7, false, false}, {18, false, false}, {4, true, false}, {7, true, true}} {
			p, _ := b.join("Anna", 0.5+c.far, 64, 0.5)
			b.deepStrong(p)
			e, m, x := b.warden(0.5, 0.5)
			b.audience.near = nil
			src := Source{Type: b.Damage(playerAttack).Type, By: p.Entity}
			if c.shot {
				src.Direct = b.Shoot(b.level, Shot{Kind: b.known.arrow, By: p.Entity, At: geom.Vec3{X: 0.5, Y: 90, Z: 0.5}, Way: geom.Vec3{Y: 1}, Force: 0.1})
			}
			b.Hurt(e, src, 1)
			equal(t, "anger at once", x.top(), 100)
			what := fmt.Sprintf("hit from %v blocks away, by an arrow: %t", c.far, c.shot)
			equal(t, what+", hunts at once", b.until("it hunts", 100, func() bool { return m.mind.target == p.ID }) == 1, !c.roars)
			n, _ := b.deepHeard("entity.warden.roar")
			equal(t, what+", roars", n > 0, c.roars)
			b.exit(e, entity.Discarded)
			b.exit(p.Entity, entity.Quit)
		}
	})
}

// TestWardenShowsItsAnger once in a second, and from the first time that there is any.
func TestWardenShowsItsAnger(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 9.5, 64, 0.5)
		b.deepPen(0, 0)
		e, m, x := b.warden(0.5, 0.5)
		shown := func() any { return b.deepShown(e, "Warden", "CLIENT_ANGER_LEVEL") }
		b.pass(2 * perSecond)
		equal(t, "while it is calm", shown(), any(nil))
		b.wardenAngers(e, m, p.Entity, 50)
		equal(t, "at once", shown(), any(nil))
		equal(t, "ticks until clients hear of it", b.until("they do", perSecond+1, func() bool { return shown() != nil }), perSecond)
		equal(t, "with the next second", shown(), any(int32(49)))
		x.Grudges = nil
		b.pass(perSecond)
		equal(t, "when it is over", shown(), any(int32(0)))
	})
}

func TestWardenCounts(t *testing.T) {
	inTheLoud(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 8.5, 64, 0.5)
		_, m, x := b.warden(0.5, 0.5)
		b.deepPen(0, 0)
		arrow := b.Shoot(b.level, Shot{Kind: b.known.arrow, By: p.Entity, At: geom.Vec3{X: 6.5, Y: 80, Z: 0.5}, Way: geom.Vec3{Y: 1}, Force: 0.1})
		shot := func() int32 {
			before := x.anger(p.UUID)
			x.coming, x.heard, x.dulled = vibration{}, vibration{}, 0
			b.opens(6.5, arrow)
			b.pass(1)
			b.until("it hears that", 20, func() bool { return !x.coming.on })
			x.dulled = 1000
			return x.anger(p.UUID) - before
		}
		x.dulled = 1000
		for i, want := range []int32{10, 35} {
			if got := shot(); got > want || got < want-1 {
				t.Errorf("shot %d adds %d instead of %d", i, got, want)
			}
		}
		x.shooter = 0
		if got := shot(); got > 10 || got < 9 {
			t.Errorf("a shot after one of somebody else adds %d", got)
		}
		b.pass(100)
		if got := shot(); got > 10 || got < 9 {
			t.Errorf("a shot after five seconds adds %d", got)
		}
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 40.5, Y: 64, Z: 0.5}})
		if got := shot(); got > 0 {
			t.Errorf("a shot from far away adds %d", got)
		}
		for range 9 {
			b.wardenAngers(b.of("warden")[0], m, p.Entity, 100)
		}
		equal(t, "the most", x.top(), 150)
		b.pass(200)
		equal(t, "after ten seconds", x.top(), 140)
	})
}

func TestWardenHearsShots(t *testing.T) {
	inTheLoud(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 9.5, 64, 10.5)
		_, _, x := b.warden(0.5, 0.5)
		b.deepPen(0, 0)
		ball := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:snowball"), By: p.Entity, At: geom.Vec3{X: 9.5, Y: 65, Z: 9.5}, Way: geom.Vec3{Y: 0.7, Z: -0.7}, Force: 0.8})
		b.until("it hears the shot", 30, func() bool { return x.top() > 0 })
		equal(t, "anger", x.anger(p.UUID), wardenNoticed)
		near(t, "place of the shot", x.place.Z, 9.5-0.8*math.Sqrt(0.5)*float64(float32(0.99)))
		x.dulled = 0
		b.until("it breaks", 60, func() bool { return !alive(ball) })
		was := x.anger(p.UUID)
		b.until("it hears that", 60, func() bool { return between(x.place, ball.Body.Pos) < 4 })
		if got := x.anger(p.UUID) - was; got < wardenShot-1 || got > wardenShot {
			t.Errorf("gets angrier by %d when it lands", got)
		}
		equal(t, "height at which it broke", x.place.Y > 63.9, true)
	})
}

func TestWardenSmells(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 5.5, 64, 0.5)
		q, _ := b.join("Berta", 7.5, 64, 0.5)
		b.deepPen(0, 0)
		b.put("cow", 0.5, 70, 2.5)
		e, _, x := b.warden(0.5, 0.5)
		x.sniffed = 0
		sniffs := b.Types.Pose("sniffing")
		b.until("it sniffs", perSecond+1, func() bool { return e.Body.Pose == sniffs })
		_, volume := b.deepHeard("entity.warden.sniff")
		equal(t, "is heard at once", volume, 0)
		b.pass(1)
		_, volume = b.deepHeard("entity.warden.sniff")
		equal(t, "volume", volume, 5)
		equal(t, "ticks", b.until("it is done", 100, func() bool { return e.Body.Pose != sniffs }), 85)
		equal(t, "anger at the closest player", x.anger(p.UUID) > 33, true)
		equal(t, "anger at another one", x.anger(q.UUID), 0)
		equal(t, "beings it has noticed", len(x.Grudges), 1)
		equal(t, "goes there", x.place, p.Body.Pos)
		equal(t, "is curious", x.curious || e.Logic.(*Mob).mind.way != nil, true)
		if n := b.until("it sniffs again", 220, func() bool { return e.Body.Pose == sniffs }); n < 95 || n > 205 {
			t.Errorf("it sniffs again after %d ticks", n)
		}
	})
}

func TestWardenSeeksTheClosest(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		sniffs := b.Types.Pose("sniffing")
		p, _ := b.join("Anna", 26.5, 64, 0.5)
		b.deepPen(0, 0) // or it comes closer
		e, _, x := b.warden(0.5, 0.5)
		x.sniffed = 0
		for range 200 {
			b.settles(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			if b.pass(1); e.Body.Pose == sniffs {
				t.Fatal("it sniffs at nobody")
			}
		}
		b.exit(e, entity.Discarded)
		b.blocks.Fill(-2, 64, -2, 2, 68, 2, "air")
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 20.5, Y: 64, Z: 0.5}})
		b.SetMode(p, Creative)
		b.put("cow", 0.5, 64, -12.5)
		e, _, x = b.warden(0.5, 0.5)
		x.sniffed = 0
		b.until("it sniffs at the cow", perSecond+1, func() bool { return e.Body.Pose == sniffs })
		b.SetMode(p, Survival)
		b.until("it is done", 100, func() bool { return e.Body.Pose != sniffs })
		equal(t, "goes to the player", x.place, p.Body.Pos)
		equal(t, "is angry", x.top(), 0)
		n, _ := b.deepHeard("entity.warden.listening")
		equal(t, "has noticed anybody", n, 0)
		equal(t, "ticks until it digs itself in", x.calm > wardenCalm-5, true)
		was := e.Body.Pos.X
		b.pass(90)
		if far := e.Body.Pos.X - was; far < 8 || far > 9.5 {
			t.Errorf("it goes %v blocks in 90 ticks", far)
		}
		b.until("it sniffs again", 32, func() bool { return e.Body.Pose == sniffs })
		b.until("it is with her", 500, func() bool { return between(e.Body.Pos, p.Body.Pos) < 9 })
	})
}

func TestWardenFeelsTouches(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		_, _, x := b.warden(0.5, 0.5)
		b.deepPen(0, 0)
		b.pass(perSecond)
		if got := x.anger(p.UUID); got < 34 || got > 35 {
			t.Errorf("anger after a second: %d", got)
		}
	})
}

// TestWardenRunsUp lets one run to somebody 20 blocks away. It starts after a moment, and its first blow takes some of its speed.
func TestWardenRunsUp(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 20.5, 64, 0.5)
		b.deepStrong(p)
		e, _, _ := b.warden(0.5, 0.5)
		b.pass(30)
		b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
		equal(t, "ticks until it moves", b.until("it moves", 60, func() bool { return e.Body.Pos.X > 0.5 }), closesInAfter+1)
		equal(t, "ticks until it hits", b.until("it hits", 100, func() bool { return p.Health < 1024 }), 66)
		near(t, "place of the blow", math.Round(e.Body.Pos.X*1000), 19220)
		b.pass(10)
		near(t, "place", math.Round(e.Body.Pos.X*1000), 19485)
	})
}

func TestWardenHits(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, c := b.join("Anna", 1.5, 64, 0.5)
		b.deepStrong(p)
		e, m, x := b.warden(0.5, 0.5)
		b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
		hit := func() bool { was := p.Health; b.pass(1); p.Health, was = 1024, was-p.Health; return was > 0 }
		b.until("it hits", 60, func() bool { return m.mind.target == p.ID && p.Health < 1024 })
		near(t, "damage", float64(1024-p.Health), 30)
		_, volume := b.deepHeard("entity.warden.attack_impact")
		equal(t, "volume", volume, 10)
		equal(t, "what one sees", b.deepShowed("START_ATTACKING"), 1)
		p.Health = 1024
		n := 1
		for !hit() {
			if n++; n > 200 {
				t.Fatal("it does not hit again")
			}
		}
		equal(t, "ticks between two blows", n, 19)
		equal(t, "ticks that a boom has to wait", x.booms, sonicPause)

		p.Inventory.Set(inventorySlots[OffHand], b.stack("shield", 1))
		equal(t, "raises its shield", b.UseItem(p, true), true)
		b.until("the shield holds nothing any more", 80, func() bool {
			b.Look(p.Entity, geom.Rot{Yaw: yawTo(geom.Vec3{X: e.Body.Pos.X - p.Body.Pos.X, Z: e.Body.Pos.Z - p.Body.Pos.Z})})
			if p.using.what == idle {
				return true
			}
			p.Health = 1024
			return false
		})
		equal(t, "health behind the shield", p.Health, 1024)
		if x, ok := last[*out.Cooldown](c.got); !ok || x.Ticks != 100 {
			t.Errorf("the client hears of %+v", x)
		}
		breaks, _ := b.deepHeard("item.shield.break")
		equal(t, "shields that break", breaks, 1)
		b.deepEncodes()
	})
}

// deepTruce lets nobody be hurt.
type deepTruce struct{ Quiet }

func (deepTruce) Hurting(*entity.Entity, *Hit) bool { return false }

func TestWardenWhoMayNotHit(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		b.env.Listener = deepTruce{}
		p, _ := b.join("Anna", 1.9, 64, 0.5)
		b.Look(p.Entity, geom.Rot{Yaw: 90})
		p.Inventory.Set(inventorySlots[OffHand], b.stack("shield", 1))
		_, _, x := b.warden(0.5, 0.5)
		b.UseItem(p, true)
		b.pass(5) // until it protects
		x.adds(p.UUID, wardenFury)
		b.until("it hits", 200, func() bool { return b.deepShowed("START_ATTACKING") > 0 })
		equal(t, "still holds its shield", p.Blocking(), true)
	})
}

func TestWardenBooms(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		b.deepPen(0, 0)
		p, c := b.join("Anna", 9.5, 64, 0.5)
		stand := b.deepStand(5.5, 0.5)
		b.deepStrong(p)
		p.SetBase(b.known.armor, 20)
		e, m, x := b.warden(0.5, 0.5)
		b.pass(2)
		x.adds(p.UUID, wardenFury)
		b.until("it roars", 100, func() bool { return e.Body.Pose == b.Types.Pose("roaring") })
		equal(t, "ticks from the roar to the breath", b.until("it breathes in", 400, func() bool { return b.deepShowed("SONIC_CHARGE") > 0 }), 286)
		equal(t, "hunts", m.mind.target, p.ID)
		_, volume := b.deepHeard("entity.warden.sonic_charge")
		equal(t, "volume", volume, 3)
		equal(t, "ticks until the boom", b.until("it booms", 60, func() bool { return p.Health < 1024 }), 35)
		near(t, "damage", float64(1024-p.Health), 10)
		equal(t, "particles", b.deepParticles("sonic_boom") > 5, true)
		booms, _ := b.deepHeard("entity.warden.sonic_boom")
		equal(t, "booms", booms, 1)
		ahead, up := sonicPush, 0.36 // the ways up and down count, too
		if b.data.Version.Data <= version263 {
			ahead, up = ahead*0.6*0.91, (up-0.08)*0.98
		}
		if x, ok := last[*out.EntityVelocity](c.got); !ok || x.Vel.X < ahead || x.Vel.Y < up || x.Vel.Y > up+0.01 {
			t.Errorf("it is pushed with %+v", x)
		}
		equal(t, "the armor stand", LivingOf(stand).Health > 0, true)
		b.deepEncodes()
		p.Health, b.audience.watchers = 1024, nil
		equal(t, "ticks from boom to breath", b.until("it breathes in again", 300, func() bool { return b.deepShowed("SONIC_CHARGE") > 0 }), 102-35)
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 16.5, Y: 64, Z: 0.5}})
		b.pass(50)
		equal(t, "health out of reach", p.Health, 1024)
		equal(t, "still hunts", m.mind.target, p.ID)
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 60.5, Y: 64, Z: 0.5}})
		b.pass(40)
		equal(t, "hunts somebody far away", m.mind.target, p.ID)
		equal(t, "is alive", alive(e), true)
	})
}

// deepPush refuses pushes.
type deepPush struct{ Quiet }

func (deepPush) Shoving(_, _ *entity.Entity, _ Shove, _ float64, push geom.Vec3) (geom.Vec3, bool) {
	return push, false
}

func TestWardenBoomsAtSomebody(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		e, m, _ := b.warden(0.5, 0.5)
		for _, c := range []struct {
			what         string
			x, y         float64
			change       func(p *Player)
			hurt, pushed bool
		}{
			{"close by", 5, 0, nil, true, true},
			{"14 blocks away", 14, 0, nil, true, true},
			{"15 blocks away", 15, 0, nil, true, true},
			{"a little farther away", 15.01, 0, nil, false, false},
			{"20 blocks above", 5, 20, nil, true, true},
			{"21 blocks above", 5, 21, nil, false, false},
			{"in creative mode", 5, 0, func(p *Player) { b.SetMode(p, Creative) }, false, false},
			{"steady", 5, 0, func(p *Player) { p.SetBase(b.known.steadiness, 1) }, true, false},
			{"protected", 5, 0, func(*Player) { b.env.Listener = deepPush{} }, true, false},
		} {
			b.env.Listener = Quiet{}
			p, client := b.join("Anna", 0.5+c.x, 64+c.y, 0.5)
			if c.change != nil {
				c.change(p)
			}
			client.got = nil
			sonicBooms(b.Entities, e, m, &deed{other: p.ID})
			b.tickPlayer(b.roomOf(p.Entity), p)
			v, _ := last[*out.EntityVelocity](client.got)
			equal(t, c.what+", is hurt", p.Health < 20, c.hurt)
			equal(t, c.what+", is pushed", v != nil && v.Vel.X > 1, c.pushed)
			b.exit(p.Entity, entity.Quit)
		}
	})
}

func TestWardenBoomsAfterABlow(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 1.5, 64, 0.5)
		b.deepStrong(p)
		b.deepPen(0, 0)
		e, _, _ := b.warden(0.5, 0.5)
		b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
		b.until("it hits", 60, func() bool { return p.Health < 1024 })
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 9.5, Y: 64, Z: 0.5}})
		// beings make up their minds in every second tick
		if n := b.until("it breathes in", 200, func() bool { return b.deepShowed("SONIC_CHARGE") > 0 }); n != 41 && n != 42 {
			t.Errorf("it breathes in %d ticks after the blow", n)
		}
	})
}

func TestWardenRestsAfterABoom(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 10.5, 64, 0.5)
		b.deepStrong(p)
		e, m, x := b.warden(0.5, 0.5)
		x.adds(p.UUID, wardenFury)
		b.until("it hunts", 120, func() bool { return m.mind.target == p.ID })
		x.booms = 0
		b.until("it booms", 100, func() bool { return p.Health < 1024 })
		at := e.Body.Pos
		b.pass(sonicRest - 1)
		equal(t, "place", e.Body.Pos, at)
		b.pass(10)
		equal(t, "walks again", e.Body.Pos != at, true)
	})
}

func TestWardenDigsItselfIn(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 30.5, 64, 0.5)
		b.deepPen(0, 0)
		b.deepPen(0, 20)
		e, m, x := b.warden(0.5, 0.5)
		b.deepPen(0, -20)
		named, _, _ := b.warden(0.5, 20.5)
		named.Replace(b.known.customName, &text.Text{Value: "Bob"})
		kept, lasts, _ := b.warden(0.5, -19.5)
		lasts.Stays = true
		digs := b.Types.Pose("digging")
		b.pass(600)
		b.wardenAngers(e, m, p.Entity, 1)
		if n := b.until("it digs", 1300, func() bool { return e.Body.Pose == digs }); n < 1199 || n > 1203 {
			t.Errorf("it digs after %d ticks", n)
		}
		_, volume := b.deepHeard("entity.warden.dig")
		equal(t, "volume", volume, 5)
		equal(t, "is hurt while it digs", b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 5), false)
		b.Hear(e, registry.None, geom.Vec3{X: 5.5, Y: 64, Z: 0.5}, nil)
		equal(t, "hears while it digs", x.heard.on, false)
		near(t, "ticks until it is gone", float64(b.until("it is gone", 200, func() bool { return !alive(e) })), 101)
		b.pass(200)
		equal(t, "one with a name", alive(named), false)
		equal(t, "one that never vanishes", alive(kept) && kept.Body.Pose == b.known.standing, true)
	})
}

func TestWardenDigsItselfOut(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 8.5, 64, 0.5)
		e := b.Spawn(b.level, b.Types.ID("minecraft:warden"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Naturally)
		equal(t, "pose", e.Body.Pose, b.Types.Pose("emerging"))
		b.pass(1)
		n, _ := b.deepHeard("entity.warden.emerge")
		equal(t, "sounds in its first tick", n, 0)
		b.pass(1)
		_, volume := b.deepHeard("entity.warden.emerge")
		equal(t, "volume", volume, 5)
		equal(t, "is hurt", b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 5), false)
		n = b.until("it is out", 200, func() bool { return e.Body.Pose != b.Types.Pose("emerging") })
		near(t, "ticks", float64(n), wardenEmerging)
		q, _ := b.join("Berta", 0.5, 64, 9.5)
		equal(t, "is hurt afterwards", b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 5), true)
		again := b.Spawn(b.level, b.Types.ID("minecraft:warden"), geom.Vec3{X: 0.5, Y: 64, Z: 9.5}, Naturally)
		b.pass(2 * perSecond)
		equal(t, "feels a touch on its way", again.Logic.(*Mob).Nature.(*Warden).anger(q.UUID), 0)
		b.Kill(again)
		equal(t, "dies by a command", again.Logic.(*Mob).Dead(), true)

		saved := b.Save(e)
		brain, _ := nbt.Parse(`{memories:{"minecraft:is_emerging":{value:{},ttl:134L}}}`)
		saved.Put("Brain", brain)
		b.exit(e, entity.Discarded)
		loaded, err := b.Load(saved)
		if err != nil {
			t.Fatal(err)
		}
		b.audience.near = nil
		b.enter(loaded, b.level)
		b.pass(1)
		n, _ = b.deepHeard("entity.warden.emerge")
		equal(t, "sounds of one out of a file in its first tick", n, 1)
	})
}

func TestWardenOutOfTheGround(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		e, _, x := b.warden(0.5, 0.5)
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 74, Z: 0.5}})
		x.calm = 0
		b.pass(6)
		equal(t, "pose in the air", e.Body.Pose, b.known.standing)
		b.exit(e, entity.Discarded)
		b.blocks.Fill(-4, 64, -4, 4, 68, 4, "water")
		e, _, x = b.warden(0.5, 0.5)
		b.pass(10)
		x.calm = 0
		b.pass(6)
		equal(t, "stays in the water", alive(e), false)
		n, volume := b.deepHeard("entity.warden.agitated")
		equal(t, "cries out", fmt.Sprint(n, volume), "1 5")
	})
}

// deepDoses hears why effects change.
type deepDoses struct {
	Quiet
	why []Dose
}

func (x *deepDoses) Afflicting(_ *entity.Entity, _, _ Effect, a Affliction, yields bool) (replaces, ok bool) {
	x.why = append(x.why, a.Why)
	return yields, true
}

func TestWardenSparesItsTeam(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		b.deepPen(0, 0)
		e, _, _ := b.warden(0.5, 0.5)
		p, _ := b.join("Anna", 9.5, 64, 0.5)
		q, _ := b.join("Berta", 9.5, 64, 2.5)
		r, _ := b.join("Clara", 9.5, 64, 4.5)
		teams := map[entity.ID]string{e.ID: "deep", p.ID: "deep", q.ID: "light"}
		b.env.Team = func(e *entity.Entity) string { return teams[e.ID] }
		b.until("it is dark", 121, func() bool { return q.Effect(b.effect("darkness")) > 0 })
		equal(t, "dark for one without a team", r.Effect(b.effect("darkness")) > 0, true)
		equal(t, "dark for its own team", p.Effect(b.effect("darkness")) > 0, false)
	})
}

func TestWardenIsLowInTheGround(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		e := b.Spawn(b.level, b.Types.ID("minecraft:warden"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Naturally)
		near(t, "height on its way out", float64(e.Body.Size.Height), 1)
		b.pass(5)
		near(t, "height a little later", float64(e.Body.Size.Height), 1)
		b.pass(wardenEmerging + 1)
		near(t, "height when it is out", float64(e.Body.Size.Height), 2.9)
		e.Logic.(*Mob).Nature.(*Warden).calm = 0
		b.until("it digs, once it is where it goes", 500, func() bool { return e.Body.Pose == b.Types.Pose("digging") })
		near(t, "height on its way in", float64(e.Body.Size.Height), 1)
	})
}

func TestWardenIsCalledByCommand(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		b.join("Anna", 30.5, 64, 0.5)
		b.deepPen(0, 0)
		digs := b.Types.Pose("digging")
		for _, c := range []struct {
			what, data string
			after      int // ticks until it digs, 0: later than others
		}{
			{"nothing else", `{}`, 1}, {"an effect", `{active_effects:[{id:"minecraft:speed",duration:100}]}`, 1}, {"silence", `{Silent:1b}`, 1},
			{"a memory", `{Brain:{memories:{"minecraft:dig_cooldown":{value:{},ttl:50L}}}}`, 51},
		} {
			data, err := nbt.Parse(c.data)
			if err != nil {
				t.Fatal(err)
			}
			at := data.(*nbt.Compound)
			e, err := b.Load(at.Put("id", "minecraft:warden").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5})))
			if err != nil {
				t.Fatal(err)
			}
			b.enter(e, b.level)
			e.Logic.(*Mob).Nature.(*Warden).waits = math.MaxInt32 // it does not dig while it walks
			for range 60 {
				if b.pass(1); e.Body.Pose == digs {
					break
				}
			}
			if after := int(e.Age); c.after == 0 && e.Body.Pose == digs || c.after > 0 && (after < c.after || after > c.after+3) {
				t.Errorf("one with %s is in pose %d after %d ticks", c.what, e.Body.Pose, after)
			}
			b.exit(e, entity.Discarded)
		}
	})
}

func TestWardenRemembersWhatItHears(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 12.5, 64, 0.5)
		b.deepPen(0, 0)
		e, _, x := b.warden(0.5, 0.5)
		x.sniffed, x.calm = 70, 900
		listener := func(e *entity.Entity) string { l, _ := b.Save(e).Compound("listener"); return nbt.Format(l) }
		equal(t, "while it is silent", listener(e), "{selector:{tick:-1L},event_delay:0}")
		b.Hear(e, b.data.ID(gameEvents, "minecraft:block_open"), geom.Vec3{X: 10.5, Y: 64, Z: 0.5}, p.Entity)
		b.pass(4)
		who := nbt.Format(uuidInts(p.UUID))
		want := fmt.Sprintf(`{selector:{tick:-1L},event_delay:%d,event:{distance:10.299332f,game_event:"minecraft:block_open",pos:[10.5d,64.0d,0.5d],source:%s}}`, x.coming.ticks, who)
		equal(t, "while a noise is on its way", listener(e), want)
		saved := b.Save(e)
		brain, _ := saved.Compound("Brain")
		equal(t, "what it remembers", nbt.Format(brain), fmt.Sprintf(`{memories:{"minecraft:dig_cooldown":{value:{},ttl:%dL},"minecraft:sniff_cooldown":{value:{},ttl:%dL}}}`, x.calm, x.sniffed))
		again, err := b.Load(saved.Clone())
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "is the same afterwards", nbt.Equal(b.Save(again), saved), true)
		b.exit(e, entity.Discarded)
		b.enter(again, b.level)
		own := again.Logic.(*Mob).Nature.(*Warden)
		b.until("it feels it", 12, func() bool { return own.anger(p.UUID) > 0 })
		equal(t, "place of the noise", own.place, geom.Vec3{X: 10.5, Y: 64, Z: 0.5})

		own.coming, own.dulled = vibration{}, 0
		arrow := b.Shoot(b.level, Shot{Kind: b.known.arrow, By: p.Entity, At: geom.Vec3{X: 6.5, Y: 80, Z: 0.5}, Way: geom.Vec3{Y: 1}, Force: 0.1})
		b.Hear(again, b.data.ID(gameEvents, "minecraft:projectile_land"), geom.Vec3{X: 6.5, Y: 64, Z: 0.5}, arrow)
		listening, _ := b.Save(again).Compound("listener")
		equal(t, "is on its way already", listening.Has("event"), false)
		selector, _ := listening.Compound("selector")
		event, _ := selector.Compound("event")
		by, _ := event.Get("source")
		owner, _ := event.Get("projectile_owner")
		equal(t, "a projectile and whose it is", fmt.Sprint(by, owner), fmt.Sprint(uuidInts(arrow.UUID), uuidInts(p.UUID)))
	})
}

// TestWardenShowsItsFirstNoiseTwice: clients may have missed what was on its way to one that was saved.
func TestWardenShowsItsFirstNoiseTwice(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 12.5, 64, 0.5)
		e, _, _ := b.warden(0.5, 0.5)
		saved := b.Save(e)
		b.exit(e, entity.Discarded)
		again, err := b.Load(saved)
		if err != nil {
			t.Fatal(err)
		}
		b.enter(again, b.level)
		for i, want := range []int{2, 3, 4} {
			b.Hear(again, b.data.ID(gameEvents, "minecraft:block_open"), geom.Vec3{X: 6.5, Y: 64, Z: 0.5}, p.Entity)
			b.pass(1)
			equal(t, fmt.Sprint("particles after noise ", i), b.deepParticles("vibration"), want)
			b.pass(60)
		}
		b.exit(again, entity.Discarded)
		was := b.deepParticles("vibration")
		saved.Delete("listener")
		if again, err = b.Load(saved); err != nil {
			t.Fatal(err)
		}
		b.enter(again, b.level)
		b.Hear(again, b.data.ID(gameEvents, "minecraft:block_open"), geom.Vec3{X: 6.5, Y: 64, Z: 0.5}, p.Entity)
		b.pass(1)
		equal(t, "particles of one that a command summons", b.deepParticles("vibration")-was, 1)
	})
}

func TestWardenForgetsUnknownNoises(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		for _, c := range []struct {
			event string
			hears bool
		}{{"minecraft:block_open", true}, {"block_open", true}, {"other:whisper", false}, {"", false}} {
			one := nbt.NewCompound().Put("distance", float32(3)).Put("game_event", c.event).Put("pos", doubles(geom.Vec3{X: 3.5, Y: 64, Z: 0.5}))
			e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:warden").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5})).
				Put("listener", nbt.NewCompound().Put("event_delay", int32(3)).Put("event", one)))
			if err != nil {
				t.Fatal(err)
			}
			listener, _ := b.Save(e).Compound("listener")
			equal(t, "remembers "+c.event, listener.Has("event"), c.hears)
		}
	})
}

// TestWardenGoesThroughHazards lets one hunt somebody at the end of a lane, with a way around that is longer.
func TestWardenGoesThroughHazards(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 14.5, 64, 0.5)
		b.deepStrong(p)
		for _, c := range []struct {
			block string
			y     int32
		}{{"magma_block", 63}, {"fire", 64}, {"campfire[lit=true]", 64}, {"rail", 64}, {"sweet_berry_bush", 64}, {"powder_snow", 64}, {"lava", 64}, {"water", 64}} {
			b.blocks.Fill(-2, 63, -9, 18, 63, 9, "stone")
			b.blocks.Fill(-2, 64, -9, 18, 67, 9, "air")
			for _, z := range []int32{-2, 2} {
				b.blocks.Fill(-2, 64, z, 16, 66, z, "stone")
				b.blocks.Fill(1, 64, z, 3, 66, z, "air")
				b.blocks.Fill(11, 64, z, 13, 66, z, "air")
			}
			b.blocks.Fill(6, c.y, -1, 7, c.y, 1, c.block)
			e, _, x := b.warden(0.5, 0.5)
			x.adds(p.UUID, wardenFury)
			aside := 0.0
			b.until("it comes through "+c.block, 400, func() bool {
				aside = max(aside, math.Abs(e.Body.Pos.Z-0.5))
				return e.Body.Pos.X > 11
			})
			equal(t, c.block+", takes the way around", aside > 2, false)
			b.exit(e, entity.Discarded)
		}
	})
}

// TestWardenStaysBeforeCactus lets one hunt somebody behind a cactus, over which it does not climb.
func TestWardenStaysBeforeCactus(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 14.5, 64, 0.5)
		b.deepStrong(p)
		b.blocks.Fill(-2, 64, -1, 18, 66, -1, "stone")
		b.blocks.Fill(-2, 64, 1, 18, 66, 1, "stone")
		b.blocks.Put(6, 63, 0, "sand")
		b.blocks.Put(6, 64, 0, "cactus")
		e, m, x := b.warden(0.5, 0.5)
		x.adds(p.UUID, wardenFury)
		b.until("it is at the cactus", 400, func() bool { return e.Body.Pos.X > 5.6 })
		full, most := m.Health, 0.0
		for range 100 {
			b.pass(1)
			most = max(most, e.Body.Pos.Y)
		}
		near(t, "place", e.Body.Pos.X, 5.6125)
		equal(t, "height", most, 64)
		equal(t, "is hurt", m.Health < full, true)
	})
}

func TestWardenBringsDarkness(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		hears := &deepDoses{}
		b.env.Listener = hears
		b.deepPen(0, 0)
		p, _ := b.join("Anna", 19.5, 64, 0.5)
		q, _ := b.join("Berta", 22.5, 64, 0.5)
		b.warden(0.5, 0.5)
		c, _ := b.join("Clara", 9.5, 64, 0.5)
		b.SetMode(c, Creative)
		b.until("it is dark", 121, func() bool { return p.Effect(b.effect("darkness")) > 0 })
		x, _ := p.effect(b.effect("darkness"))
		equal(t, "ticks", x.Ticks > 258 && x.Ticks <= 260, true)
		equal(t, "flags", x.Flags, 0)
		equal(t, "why", slices.Equal(hears.why, []Dose{"WARDEN"}), true)
		equal(t, "farther away", q.Effect(b.effect("darkness")), 0)
		equal(t, "in creative mode", c.Effect(b.effect("darkness")), 0)
		b.pass(100)
		b.until("it goes on", 21, func() bool { x, _ := p.effect(b.effect("darkness")); return x.Ticks > 250 })
	})
}

func TestWardenObeysPlugins(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		b.deepPen(0, 0)
		e, m, x := b.warden(0.5, 0.5)
		cow, _ := b.put("cow", 6.5, 64, 0.5)
		other, _, _ := b.warden(10.5, 0.5)
		equal(t, "takes a target", b.SetTarget(e, cow, AimByPlugin), true)
		b.pass(20)
		equal(t, "target", m.mind.target, cow.ID)
		equal(t, "is angry at it", x.anger(cow.UUID) >= 80, true)
		x.calm = 1
		b.pass(1)
		equal(t, "calm while it hunts", x.calm, wardenCalm)
		x.Grudges = nil
		b.pass(2)
		equal(t, "target without any anger", m.mind.target, 0)
		b.SetTarget(other, e, AimByPlugin)
		b.pass(4)
		equal(t, "hunts its own kind", TargetOf(other), 0)
	})
}

func TestWardenMinds(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		e, _, x := b.warden(0.5, 0.5)
		other, _, _ := b.warden(20.5, 0.5)
		cow, m := b.put("cow", 0.5, 64, 6.5)
		p, _ := b.join("Anna", 5.5, 64, 0.5)
		for mode, want := range map[Mode]bool{Survival: true, Adventure: true, Creative: false, Spectator: false} {
			b.SetMode(p, mode)
			equal(t, fmt.Sprint("a player in mode ", mode), wardenMinds(e, p.Entity), want)
		}
		b.SetMode(p, Spectator)
		equal(t, "its own kind", wardenMinds(e, other), false)
		equal(t, "an armor stand", wardenMinds(e, b.deepStand(9.5, 9.5)), false)
		equal(t, "a cow", wardenMinds(e, cow), true)
		m.Invulnerable = true
		equal(t, "a cow that nothing hurts", wardenMinds(e, cow), false)
		m.Invulnerable = false
		equal(t, "knows of the cow", b.roomOf(e).wardenNearest(e) == cow, true)
		b.Move(cow, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 91.5, Z: 0.5}})
		equal(t, "knows of it far above", b.roomOf(e).wardenNearest(e) == nil, true)
		b.Kill(cow)
		equal(t, "a dead cow", wardenMinds(e, cow), false)

		k := e.Logic.(*Mob).kind
		for _, c := range []struct {
			points int32
			busy   int
			want   key.Key
		}{{0, -1, "ambient"}, {39, -1, "ambient"}, {40, -1, "agitated"}, {80, -1, "angry"}, {80, wardenRoars, ""}, {0, wardenDigs, ""}, {0, wardenSniffs, "ambient"}} {
			if x.Grudges, x.busy = nil, [len(wardenPoses)]int32{}; c.busy >= 0 {
				x.busy[c.busy] = 1
			}
			x.adds(p.UUID, c.points)
			want := c.want
			if want != "" {
				want = "minecraft:entity.warden." + want
			}
			got, _, _ := k.sound(e.Logic.(*Mob), "ambient")
			equal(t, fmt.Sprint("its voice at ", c.points), got, want)
		}
	})
}

func TestWardenPrefersPlayers(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 12.5, 64, 0.5)
		cow, _ := b.put("cow", 7.5, 64, 0.5)
		b.deepPen(0, 0)
		b.deepPen(7, 0)
		_, m, x := b.warden(0.5, 0.5)
		x.adds(cow.UUID, wardenFury)
		b.until("it hunts", 100, func() bool { return m.mind.target == cow.ID })
		x.adds(p.UUID, wardenAngry-1)
		b.pass(60)
		equal(t, "target", m.mind.target, cow.ID)
		x.adds(p.UUID, 40)
		b.until("it hunts the player", 100, func() bool { return m.mind.target == p.ID })
	})
}

func TestWardenForgetsWhoLeaves(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 9.5, 64, 0.5)
		q, _ := b.join("Berta", 9.5, 64, 0.5)
		b.deepPen(0, 0)
		_, _, x := b.warden(0.5, 0.5)
		x.adds(p.UUID, 50)
		x.adds(q.UUID, 50)
		b.Move(p.Entity, Place{Level: b.addLevel("minecraft:the_nether", 1), Pos: geom.Vec3{Y: 64}})
		b.exit(q.Entity, entity.Quit)
		b.pass(perSecond)
		equal(t, "anger at somebody in another level", x.anger(p.UUID), 0)
		equal(t, "anger at somebody who has quit", x.anger(q.UUID), 49)
	})
}

func TestWardenRemembers(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 8.5, 64, 0.5)
		odd := nbt.NewCompound().Put("uuid", "nobody").Put("anger", int32(7))
		c := nbt.NewCompound().Put("id", "minecraft:warden").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5})).
			Put("anger", nbt.NewCompound().Put("more", "x").Put("suspects", nbt.NewList(nbt.CompoundKind, odd, nbt.NewCompound().Put("uuid", uuidInts(p.UUID)).Put("anger", int32(77))))).
			Put("listener", nbt.NewCompound().Put("event_delay", int32(0)))
		e, err := b.Load(c)
		if err != nil {
			t.Fatal(err)
		}
		equal(t, "anger", e.Logic.(*Mob).Nature.(*Warden).anger(p.UUID), 77)
		equal(t, "what clients see", b.deepShown(e, "Warden", "CLIENT_ANGER_LEVEL"), any(nil))
		saved := b.Save(e)
		anger, _ := saved.Compound("anger")
		list, _ := anger.List("suspects")
		equal(t, "suspects", list.Len(), 2)
		equal(t, "the unknown", nbt.Equal(list.Items[1], odd) && anger.Has("more") && saved.Has("listener"), true)
		again, _ := b.Load(saved.Clone())
		equal(t, "is the same afterwards", nbt.Equal(b.Save(again), saved), true)
	})
}

func TestWardenGrudgesStaySorted(t *testing.T) {
	r, x := rand.New(rand.NewPCG(1, 2)), &Warden{}
	for range 2000 {
		x.adds(entity.UUID{0: byte(r.IntN(200)), 15: 1}, r.Int32N(60))
		if len(x.Grudges) > 32 || !slices.IsSortedFunc(x.Grudges, func(a, b wardenGrudge) int { return wardenByUUID(a, b.who) }) || x.top() > 150 {
			t.Fatalf("after some hits: %v", x.Grudges)
		}
	}
}

// deepPeace lets nobody be hunted.
type deepPeace struct{ Quiet }

func (deepPeace) Targeting(_ *entity.Entity, to **entity.Entity, _ Aim) bool { return *to == nil }

func TestWardenWhoMayNotHunt(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		b.env.Listener = deepPeace{}
		p, _ := b.join("Anna", 5.5, 64, 0.5)
		b.deepPen(0, 0)
		e, m, x := b.warden(0.5, 0.5)
		x.sniffed = 0
		b.until("it sniffs", perSecond+1, func() bool { return e.Body.Pose == b.Types.Pose("sniffing") })
		b.until("it is done", 100, func() bool { return e.Body.Pose == b.known.standing })
		x.sniffed = math.MaxInt32
		for range 400 {
			b.pass(1)
			x.adds(p.UUID, wardenFury)
			equal(t, "target", m.mind.target, 0)
		}
		equal(t, "pose", e.Body.Pose, b.known.standing)
		roars, _ := b.deepHeard("entity.warden.roar")
		equal(t, "roars", roars, 1)
	})
}

func TestDeepEndsWhateverIsRefused(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		x := &jealous{}
		b.env.Listener = x
		p, _ := b.join("Anna", 0.5, 64, 14.5)
		x.spare = p.ID
		var wardens []*Warden
		for i := range int32(20) {
			b.creaking(float64(i)-9.5, 1.5, &geom.BlockPos{X: i - 10, Y: 64})
			b.blocks.Put(i-10, 64, 0, "air")
			_, _, w := b.warden(float64(i)-9.5, -4.5)
			w.calm = 0
			wardens = append(wardens, w)
		}
		b.pass(4)
		for _, w := range wardens {
			w.adds(p.UUID, wardenFury)
		}
		x.heard = nil
		b.pass(max(creakingCrumbles, wardenDigging))
		equal(t, "targets that were asked for", len(x.heard), 0)
		equal(t, "beings that are left", len(b.of("creaking"))+len(b.of("warden")), 0)
	})
}

func TestDeepTakesNoSeat(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		for _, name := range []string{"warden", "creaking"} {
			e, _ := b.put(name, 0.5, 64, 0.5)
			boat := b.Launch(b.level, b.Types.ID("minecraft:oak_boat"), geom.Vec3{X: 0.9, Y: 64, Z: 0.5}, 0)
			for range 20 {
				b.pass(1)
				b.tickVehicles(nil)
			}
			equal(t, name+" rides", e.Vehicle, 0)
			b.exit(e, entity.Discarded)
			b.exit(boat, entity.Discarded)
		}
	})
}

// --- creakings ----------------------------------------------------------------------------------------------------------

// creaking puts up one that hunts already, with a heart at a place or without any.
func (b *lab) creaking(x, z float64, heart *geom.BlockPos) (*entity.Entity, *Mob, *Creaking) {
	b.t.Helper()
	e, m := b.put("creaking", x, 64, z)
	own := m.Nature.(*Creaking)
	for _, p := range b.Players() {
		own.knows = append(own.knows, p.ID)
	}
	if own.awake = true; heart != nil {
		b.blocks.Put(heart.X, heart.Y, heart.Z, "creaking_heart[creaking_heart_state=awake]")
		own.Home = heart
	}
	return e, m, own
}

func TestCreakingFreezes(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.deepStrong(p)
		for _, c := range []struct {
			what  string
			turn  float32 // of the look, away from it
			mode  Mode
			wall  string
			wears string
			moves bool
		}{
			{what: "looks at it"}, {what: "looks past it", turn: 59}, {what: "looks away", turn: 61, moves: true},
			{what: "a wall between", wall: "stone", moves: true}, {what: "a barrier", wall: "barrier", moves: true}, {what: "glass", wall: "glass"},
			{what: "a pane", wall: "glass_pane[east=true,west=true]"}, {what: "dark glass", wall: "tinted_glass"}, {what: "red glass", wall: "red_stained_glass"},
			{what: "bars", wall: "iron_bars[east=true,west=true]"}, {what: "a grate", wall: "copper_grate"}, {what: "powder snow", wall: "powder_snow"},
			{what: "in creative mode", mode: Creative, moves: true}, {what: "an adventurer", mode: Adventure},
			{what: "a spectator", mode: Spectator, moves: true}, {what: "a pumpkin", wears: "carved_pumpkin", moves: true}, {what: "a helmet", wears: "iron_chestplate"},
		} {
			b.SetMode(p, c.mode)
			if p.Inventory.Set(inventorySlots[Head], b.stack("air", 0)); c.wears != "" {
				p.Inventory.Set(inventorySlots[Head], b.stack(c.wears, 1))
			}
			p.wear(b.Entities)
			b.Look(p.Entity, geom.Rot{Yaw: c.turn})
			block := "air"
			if c.wall != "" {
				block = c.wall
			}
			b.blocks.Fill(-40, 64, 4, 40, 67, 4, block)
			e, m, _ := b.creaking(0.5, 8.5, nil)
			if c.mode != Creative && c.mode != Spectator {
				m.hunt(p.Entity)
			} else {
				m.mind.want = steering{to: geom.Vec3{X: 5, Y: 64, Z: 8.5}, pace: 1, hopping: true}
			}
			b.pass(2)
			was := e.Body
			b.pass(40)
			moved := between(e.Body.Pos, was.Pos) > 0
			equal(t, c.what+", moves", moved, c.moves)
			if !c.moves {
				equal(t, c.what+", turns", e.Body.Rot == was.Rot && e.Body.HeadYaw == was.HeadYaw, true)
			}
			equal(t, c.what+", can move", b.deepShown(e, "Creaking", "CAN_MOVE") == any(false), !c.moves)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestCreakingStopsAtOnce(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.Look(p.Entity, geom.Rot{Yaw: 180})
		e, m, x := b.creaking(0.5, 14.5, nil)
		m.hunt(p.Entity)
		b.until("it runs", 60, func() bool { return e.Body.Pos.Z < 13 })
		b.Look(p.Entity, geom.Rot{})
		b.pass(1)
		at := e.Body.Pos
		b.pass(5)
		equal(t, "place", e.Body.Pos, at)
		b.Kill(p.Entity)
		b.pass(2)
		equal(t, "held by the dead", x.stiff, false)
		for _, c := range []struct {
			sound string
			awake bool
			want  key.Key
		}{{"ambient", false, "minecraft:entity.creaking.ambient"}, {"ambient", true, ""}, {"hurt", false, "minecraft:entity.hostile.hurt"}, {"death", false, "minecraft:entity.creaking.death"}} {
			x.awake = c.awake
			got, _, _ := m.kind.sound(m, c.sound)
			equal(t, "its voice for "+c.sound, got, c.want)
		}
	})
}

func TestCreakingAmongPlayers(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		b.join("Anna", 0.5, 64, 0.5)
		p, _ := b.join("Berta", 0.5, 64, 12.5)
		_, m, x := b.creaking(0.5, 20.5, nil)
		x.awake = false
		b.env.Listener = deepPeace{}
		b.pass(2)
		equal(t, "wakes by the second one", x.awake, true)
		for _, q := range b.Players() {
			b.Look(q.Entity, geom.Rot{Yaw: 180})
		}
		b.pass(120)
		equal(t, "target", m.mind.target, 0)
		equal(t, "stays awake next to "+p.Name, x.awake, true)
	})
}

func TestCreakingWakes(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, m, x := b.creaking(0.5, 14.5, nil)
		x.awake = false
		b.blocks.Fill(-1, 64, 13, 1, 67, 15, "stone")
		b.blocks.Fill(0, 64, 13, 0, 67, 14, "air")
		b.pass(60)
		equal(t, "wakes from afar", x.awake, false)
		equal(t, "is held while it sleeps", x.stiff, false)
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 4.5}})
		b.pass(2)
		equal(t, "wakes", b.deepShown(e, "Creaking", "IS_ACTIVE"), any(true))
		equal(t, "hunts who has looked at it", m.mind.target, p.ID)
		b.Look(p.Entity, geom.Rot{Yaw: 180})
		at := e.Body.Pos
		equal(t, "ticks until it moves", b.until("it moves", 60, func() bool { return e.Body.Pos != at }), closesInAfter+1)
		b.exit(p.Entity, entity.Quit)
		b.until("it sleeps again", 200, func() bool { return !x.awake })
		for _, sound := range []string{"activate", "deactivate", "freeze", "unfreeze"} {
			n, _ := b.deepHeard("entity.creaking." + sound)
			equal(t, sound, n, 1)
		}
		b.deepEncodes()
	})
}

func TestCreakingHuntsInvisiblePlayers(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		p.SetFlag(b.known.flags, flagInvisible, true)
		_, m, x := b.creaking(0.5, 11.5, nil)
		x.awake = false
		b.pass(5)
		equal(t, "wakes", x.awake, true)
		b.Look(p.Entity, geom.Rot{Yaw: 180})
		b.until("it hunts", 60, func() bool { return m.mind.target == p.ID })
	})
}

func TestCreakingHits(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		for difficulty, want := range map[uint8]float64{easy: 2.5, normal: 3, hard: 4.5} {
			b.rules.difficulty = difficulty
			p, _ := b.join("Anna", 1.5, 64, 0.5)
			b.Look(p.Entity, geom.Rot{Yaw: 270})
			e, _, _ := b.creaking(0.5, 0.5, nil)
			b.audience.watchers = nil
			b.until("it hits", 100, func() bool { return p.Health < 20 })
			near(t, "damage", float64(20-p.Health), want)
			equal(t, "what one sees", b.deepShowed("START_ATTACKING"), 1)
			health := p.Health
			n := b.until("it hits again", 100, func() bool {
				b.Look(p.Entity, geom.Rot{Yaw: yawTo(geom.Vec3{X: p.Body.Pos.X - e.Body.Pos.X, Z: p.Body.Pos.Z - e.Body.Pos.Z})})
				return p.Health < health
			})
			equal(t, "ticks between two blows", n, creakingPause)
			b.exit(e, entity.Discarded)
			b.exit(p.Entity, entity.Quit)
		}
	})
}

func TestCreakingWithAHeart(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 6.5)
		hit := Source{Type: b.Damage(playerAttack).Type, By: p.Entity}
		heart := &geom.BlockPos{X: 6, Y: 64, Z: 0}
		e, m, _ := b.creaking(0.5, 0.5, heart)
		bleeds := &heartTeller{}
		b.feeling = bleeds
		b.Hurt(e, hit, 100)
		b.pass(2)
		equal(t, "lives", alive(e) && !m.Dead(), true)
		equal(t, "is pushed", e.Body.Vel.X, 0)
		equal(t, "shakes", b.deepShowed("SHAKE"), 1)
		b.pass(5)
		b.Hurt(e, hit, 100)
		equal(t, "shakes again at once", b.deepShowed("SHAKE"), 1)
		b.pass(1)
		b.Hurt(e, b.Damage("minecraft:magic"), 100)
		equal(t, "shakes without anybody", b.deepShowed("SHAKE"), 1)
		wolf, w := b.put("wolf", 0.5, 64, 9.5)
		b.Hurt(e, Source{Type: hit.Type, By: wolf}, 100)
		equal(t, "shakes by a wild wolf after 8 ticks", b.deepShowed("SHAKE"), 2)
		equal(t, "hearts that bleed", slices.Equal(bleeds.hearts, []geom.BlockPos{*heart}), true)
		b.pass(100)
		w.Nature = &testDog{Tame{Owner: p.UUID}}
		b.Hurt(e, Source{Type: hit.Type, By: wolf}, 100)
		b.exit(wolf, entity.Discarded)
		equal(t, "shakes by a tame one", b.deepShowed("SHAKE"), 3)
		equal(t, "hearts that bleed for it", slices.Equal(bleeds.hearts, []geom.BlockPos{*heart, *heart}), true)
		b.pass(100)
		arrow, _ := b.put("cow", 0.5, 64, 9.5)
		b.Hurt(e, Source{Type: hit.Type, Direct: arrow}, 100)
		equal(t, "shakes by an arrow of nobody", b.deepShowed("SHAKE"), 4)
		equal(t, "hearts that bleed for that", len(bleeds.hearts), 2)
		n, _ := b.deepHeard("entity.creaking.sway")
		equal(t, "sounds", n, 4)
		b.deepEncodes()
		b.Kill(e)
		equal(t, "dies by a command", m.Dead(), true)

		for _, by := range []Source{hit, b.Damage(cactus), b.Damage(berryBush), b.Damage(inLava), b.Damage(onFire), b.Damage("minecraft:freeze"), b.Damage("minecraft:magic")} {
			e, m, _ := b.creaking(0.5, 3.5, nil)
			b.Hurt(e, by, 1)
			equal(t, fmt.Sprint("dies without a heart by damage ", by.Type), m.Dead(), true)
			equal(t, "experience", m.kind.worth, 0)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestCreakingAmongHazards(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 20.5, 64, 0.5)
		b.Look(p.Entity, geom.Rot{Yaw: 270})
		heart := &geom.BlockPos{X: 6, Y: 64, Z: -9}
		crosses := func(block string, y int32, home *geom.BlockPos) (aside float64, ticks int) {
			b.blocks.Fill(4, y, -3, 6, y, 3, block)
			e, m, _ := b.creaking(0.5, 0.5, home)
			m.hunt(p.Entity)
			ticks = b.until("it is through", 200, func() bool {
				aside = max(aside, math.Abs(e.Body.Pos.Z-0.5))
				return e.Body.Pos.X > 9
			})
			equal(t, "lives", alive(e) && !m.Dead(), true)
			b.exit(e, entity.Discarded)
			b.blocks.Fill(4, y, -3, 6, y, 3, map[bool]string{true: "stone", false: "air"}[y < 64])
			return aside, ticks
		}
		_, free := crosses("air", 64, nil)
		for _, c := range []struct {
			block  string
			y      int32
			home   *geom.BlockPos
			around bool
		}{
			{"fire", 64, nil, true}, {"magma_block", 63, nil, true}, {"lava", 63, nil, true}, {"sweet_berry_bush[age=3]", 64, nil, true},
			{"fire", 64, heart, false}, {"magma_block", 63, heart, false}, {"lava", 63, heart, true}, {"sweet_berry_bush[age=3]", 64, heart, true},
		} {
			aside, ticks := crosses(c.block, c.y, c.home)
			equal(t, fmt.Sprintf("walks around %s with a heart (%t)", c.block, c.home != nil), aside > 2, c.around)
			if !c.around {
				equal(t, "ticks through "+c.block, ticks, free)
			}
		}
		b.blocks.Fill(4, 63, -3, 6, 63, 3, "powder_snow")
		e, m, _ := b.creaking(0.5, 0.5, nil)
		m.hunt(p.Entity)
		b.until("it sinks into powder snow", 60, func() bool { return e.Body.Pos.Y < 63.9 })
		b.exit(e, entity.Discarded)
		b.blocks.Fill(4, 63, -3, 6, 63, 3, "stone")
		b.blocks.Fill(2, 64, -3, 12, 64, 3, "cobweb")
		e, m, _ = b.creaking(4.5, 0.5, nil)
		m.hunt(p.Entity)
		b.until("it is on its way", 60, func() bool { return e.Body.Pos.X > 4.6 })
		b.pass(free)
		equal(t, "is held by cobwebs", e.Body.Pos.X < 7, true)
		b.Ignite(e, 100)
		b.pass(1)
		equal(t, "burns", m.Fire > 0, false)
		equal(t, "is kept far away", m.remains(e), false)
	})
}

// heartTeller are blocks that hear of the hits that a heart feels.
type heartTeller struct {
	struckGround
	hearts []geom.BlockPos
	others bool // they belong to somebody else
}

func (x *heartTeller) Beats(*tick.Level, geom.BlockPos, *entity.Entity) bool { return !x.others }
func (x *heartTeller) Bleed(_ *tick.Level, heart geom.BlockPos, _ *entity.Entity) {
	x.hearts = append(x.hearts, heart)
}

func TestCreakingHoldsOn(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		heart := &geom.BlockPos{X: 0, Y: 64, Z: 5}
		for _, c := range []struct {
			what  string
			does  func(e *entity.Entity, p *Player)
			ticks int
			night bool
			holds bool
		}{
			{"nothing", func(*entity.Entity, *Player) {}, 1, true, true},
			{"the day", func(*entity.Entity, *Player) {}, 1, false, false},
			{"the day, with a name tag", func(e *entity.Entity, _ *Player) { e.Logic.(*Mob).Stays = true }, 1, false, true},
			{"33 blocks", func(e *entity.Entity, _ *Player) {
				b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 33, Y: 64, Z: 5.5}})
			}, 1, true, true},
			{"35 blocks", func(e *entity.Entity, _ *Player) {
				b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 35.5, Y: 64, Z: 5.5}})
			}, 1, true, false},
			{"no home, since a plugin has given it to the heart", func(e *entity.Entity, _ *Player) { e.Logic.(*Mob).Nature.(*Creaking).Home = nil }, 1, true, true},
			{"no home by day", func(e *entity.Entity, _ *Player) { e.Logic.(*Mob).Nature.(*Creaking).Home = nil }, 1, false, false},
			{"a player in its place", func(e *entity.Entity, p *Player) {
				b.Move(p.Entity, Place{Level: b.level, Pos: e.Body.Pos, Rot: geom.Rot{Pitch: -90}})
			}, creakingSqueezed, true, true},
			{"a player in its place for longer", func(e *entity.Entity, p *Player) {
				b.Move(p.Entity, Place{Level: b.level, Pos: e.Body.Pos, Rot: geom.Rot{Pitch: -90}})
			}, creakingSqueezed + 1, true, false},
		} {
			p, _ := b.join("Anna", 20.5, 64, 20.5)
			b.deepStrong(p)
			e, _, _ := b.creaking(0.5, 0.5, heart)
			c.does(e, p)
			b.pass(c.ticks)
			equal(t, c.what+", holds", b.CreakingHolds(e, *heart, c.night), c.holds)
			equal(t, c.what+", is there", alive(e), true)
			b.exit(e, entity.Discarded)
			b.exit(p.Entity, entity.Quit)
		}
	})
}

// deaths counts who dies, and by whom.
type deaths struct {
	Quiet
	by []*entity.Entity
}

func (x *deaths) Dying(_ *entity.Entity, d *Death) bool {
	x.by = append(x.by, d.Source.By)
	return true
}

func TestCreakingFallsApart(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		heart := &geom.BlockPos{X: 0, Y: 64, Z: 5}
		p, _ := b.join("Anna", 20.5, 64, 20.5)
		dead := &deaths{}
		b.env.Listener = dead
		sounds := func(what string) (n int) {
			n, _ = b.deepHeard("entity.creaking." + what)
			return n
		}

		e, m, _ := b.creaking(0.5, 0.5, heart)
		b.CreakingBreaks(e, p.Entity)
		equal(t, "killed by who broke the heart", slices.Equal(dead.by, []*entity.Entity{p.Entity}), true)
		equal(t, "tears down", b.deepShown(e, "Creaking", "IS_TEARING_DOWN"), any(true))
		equal(t, "health", m.Health, 0)
		equal(t, "pose", e.Body.Pose, b.known.dying)
		equal(t, "twitches", sounds("twitch"), 1)
		equal(t, "dies aloud too early", sounds("death"), 0)
		b.pass(creakingCrumbles - 1)
		equal(t, "stands for a while", alive(e), true)
		b.pass(1)
		equal(t, "stands for longer", alive(e), false)
		equal(t, "falls", sounds("death"), 1)
		equal(t, "splinters", b.deepParticles("block_crumble"), 2)

		b.audience.near = nil
		e, _, _ = b.creaking(0.5, 0.5, heart)
		b.CreakingFalls(e)
		equal(t, "one that its heart lets go stays", alive(e), false)
		equal(t, "it falls", sounds("death"), 1)
		equal(t, "it twitches", sounds("twitch"), 0)
		counts := []int32{}
		for _, m := range b.audience.near {
			if x, ok := m.(*out.Particles); ok {
				counts = append(counts, x.Count)
				near(t, "width", float64(x.Spread[0]), 0.27)
				near(t, "height", float64(x.Spread[1]), 0.81)
			}
		}
		equal(t, "splinters of wood and of the heart", slices.Equal(counts, []int32{100, 10}), true)
		b.deepEncodes()

		for _, c := range []struct {
			what   string
			does   func()
			others bool
			dies   bool
		}{
			{"a heart", func() {}, false, false}, {"no heart", func() { b.blocks.Put(0, 64, 5, "air") }, false, true}, {"the heart of another one", func() {}, true, true},
			{"a heart far away that is not loaded", func() { heart = &geom.BlockPos{X: 150, Y: 64} }, false, true},
		} {
			e, m, own := b.creaking(0.5, 0.5, heart)
			b.feeling, b.audience.near = &heartTeller{others: c.others}, nil
			c.does()
			own.Home = heart
			b.pass(2)
			equal(t, c.what+", dies", m.Dead(), c.dies)
			b.pass(deathLasts)
			equal(t, c.what+", is there", alive(e), !c.dies)
			equal(t, c.what+", one hears it", sounds("death"), 0)
			b.exit(e, entity.Discarded)
		}
		equal(t, "deaths that somebody hears of", len(dead.by), 1)
		equal(t, "things that were dropped", len(b.dropped()), 0)
	})
}

// deepMercy lets nobody die.
type deepMercy struct {
	Quiet
	asked int
}

func (x *deepMercy) Dying(*entity.Entity, *Death) bool {
	x.asked++
	return false
}

func TestCreakingMayNotDie(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		heart := &geom.BlockPos{X: 0, Y: 64, Z: 5}
		p, _ := b.join("Anna", 20.5, 64, 20.5)
		mercy := &deepMercy{}
		b.env.Listener, b.feeling = mercy, &heartTeller{others: true}
		e, m, own := b.creaking(0.5, 0.5, heart)
		own.show(b.Entities, e)
		b.blocks.Put(heart.X, heart.Y, heart.Z, "air")
		b.CreakingBreaks(e, p.Entity)
		equal(t, "tears down", b.deepShown(e, "Creaking", "IS_TEARING_DOWN"), any(false))
		equal(t, "home that one sees", b.deepShown(e, "Creaking", "HOME_POS"), any((*geom.BlockPos)(nil)))
		equal(t, "home that is saved", b.Save(e).Has("home_pos"), false)
		b.pass(2 * creakingCrumbles)
		equal(t, "lives", alive(e) && !m.Dead(), true)
		equal(t, "health", m.Health, 1)
		equal(t, "questions", mercy.asked, 1)
		b.env.Listener = Quiet{}
		b.Hurt(e, b.Damage("minecraft:magic"), 1)
		equal(t, "dies as one without a heart", m.Dead(), true)
	})
}

func TestCreakingsDoNotSoundAlike(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		heart := &geom.BlockPos{X: 6, Y: 64, Z: 0}
		wolf, _ := b.put("wolf", 0.5, 64, 9.5)
		for range 20 {
			e, m, _ := b.creaking(0.5, 0.5, heart)
			b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: wolf}, 1)
			for _, on := range []float32{1, 0} {
				creakingStiffens(b.Entities, e, m, &deed{n: on})
				creakingWakes(b.Entities, e, m, &deed{n: on})
			}
			b.CreakingFalls(e)
		}
		for _, sound := range []string{"sway", "freeze", "unfreeze", "activate", "deactivate", "death"} {
			n, _ := b.deepHeard("entity.creaking." + sound)
			equal(t, sound, n, 20)
			equal(t, sound+", pitches between 0.8 and 1.2", b.deepPitches("entity.creaking."+sound), true)
		}
	})
}

func TestCreakingYieldsToStrongHits(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 6.5)
		heart := &geom.BlockPos{X: 6, Y: 64, Z: 0}
		for _, c := range []struct {
			what          string
			looks, breaks bool
			pushed        bool
		}{{"nobody looks at it", false, false, true}, {"somebody looks at it", true, false, b.data.Version.Data == creakingFling}, {"it falls apart", false, true, false}} {
			yaw := float32(0)
			if c.looks {
				yaw = 180
			}
			b.Look(p.Entity, geom.Rot{Yaw: yaw})
			e, m, _ := b.creaking(0.5, 4.5, heart)
			equal(t, "steadiness", m.Value(b.known.steadiness), 0)
			if c.breaks {
				b.CreakingBreaks(e, p.Entity)
			}
			b.pass(3)
			b.Look(p.Entity, geom.Rot{Yaw: 180})
			b.SetSprinting(p, true)
			p.swung = 100
			was := e.Body.Vel
			b.Attack(p, e)
			equal(t, "is pushed when "+c.what, e.Body.Vel != was, c.pushed)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestCreakingIsNotPushed(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 6.5)
		for _, c := range []struct {
			yaw   float32
			moves bool
		}{{180, false}, {0, true}} {
			b.Look(p.Entity, geom.Rot{Yaw: c.yaw})
			e, m, _ := b.creaking(0.5, 0.5, nil)
			m.mind.want = steering{}
			b.pass(3)
			cow, _ := b.put("cow", e.Body.Pos.X+0.4, 64, e.Body.Pos.Z)
			b.pass(1)
			equal(t, "is pushed", e.Body.Vel.X < 0, c.moves)
			b.exit(cow, entity.Discarded)
			b.exit(e, entity.Discarded)
		}
	})
}

// What a hit does besides its damage does not move a creaking either that somebody looks at.
func TestWatchedCreakingsAreNotThrown(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 6.5)
		for yaw, moves := range map[float32]bool{180: false, 0: true} {
			b.Look(p.Entity, geom.Rot{Yaw: yaw})
			e, m, _ := b.creaking(0.5, 0.5, nil)
			m.mind.want = steering{}
			b.pass(3)
			b.Fling(e, p.Entity, ShovedByHit, 1, geom.Vec3{X: 1, Y: 1})
			equal(t, "is thrown", e.Body.Vel.Y > 0.5, moves)
			b.exit(e, entity.Discarded)
		}
	})
}

// A creaking makes up its mind in every tick, but forgets nobody sooner than others do.
func TestCreakingsRememberAsLongAsOthers(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 0.5, 64, 8.5)
		b.Look(p.Entity, geom.Rot{Yaw: 0})
		e, m, x := b.creaking(0.5, 0.5, nil)
		x.awake = true
		b.SetTarget(e, p.Entity, AimByPlugin)
		b.pass(2)
		m.SetBase(b.known.speed, 0)
		b.blocks.Fill(-3, 64, 3, 3, 70, 3, "stone")
		b.blocks.Fill(-3, 64, -3, 3, 70, -3, "stone")
		b.blocks.Fill(-3, 64, -3, -3, 70, 3, "stone")
		b.blocks.Fill(3, 64, -3, 3, 70, 3, "stone")
		if n := b.until("it gives up", 100, func() bool { return m.mind.target == 0 }); n < 2*forgets-2 || n > 2*forgets+4 {
			t.Errorf("it gives up after %d ticks", n)
		}
	})
}

func TestCreakingStaysAtHome(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		heart := &geom.BlockPos{X: 0, Y: 64, Z: 0}
		p, _ := b.join("Anna", 40.5, 64, 0.5)
		b.Look(p.Entity, geom.Rot{Yaw: 270})
		e, m, _ := b.creaking(33.3, 0.5, heart)
		b.pass(200)
		equal(t, "distance", e.Body.Pos.X <= 32.6, true)
		equal(t, "target beyond the limit", m.mind.target, 0)
		equal(t, "is there", alive(e), true)
	})
}

// TestCreakingFarFromItsHeart sends one away as a plugin does. Nothing can hurt it as long as it has a heart.
func TestCreakingFarFromItsHeart(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		b.feeling = &heartTeller{}
		heart := &geom.BlockPos{X: 1000, Y: 64, Z: 1000}
		if _, loaded := b.level.Blocks.Get(*heart); loaded {
			t.Fatal("the heart is in a chunk that is there")
		}
		for x, lives := range map[int32]bool{5: true, 30: true, 40: false, 1000: false} {
			e, _, own := b.creaking(0.5, 0.5, nil)
			gone := &hollow{Blocks: b.level.Blocks, x: x}
			b.roomOf(e).Blocks, own.Home = gone, &geom.BlockPos{X: x, Y: 64, Z: 0}
			b.pass(40)
			if alive(e) != lives {
				t.Errorf("its heart is %d blocks away in a chunk that is not there: it lives %t", x, alive(e))
			}
			b.roomOf(e).Blocks = gone.Blocks
			if alive(e) {
				b.exit(e, entity.Discarded)
			}
		}
	})
}

// hollow is a level without the column of a place.
type hollow struct {
	world.Blocks
	x int32
}

func (h *hollow) Get(p geom.BlockPos) (registry.State, bool) {
	if p.X == h.x {
		return 0, false
	}
	return h.Blocks.Get(p)
}

// deepEmpty lets nobody appear.
type deepEmpty struct{ Quiet }

func (deepEmpty) Spawning(*entity.Entity, *tick.Level, Reason) bool { return false }

func TestCreakingOfAHeart(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		heart := geom.BlockPos{X: 4, Y: 64, Z: -3}
		b.blocks.Put(heart.X, heart.Y, heart.Z, "creaking_heart[creaking_heart_state=awake]")
		for range 20 {
			e := b.CreakingAt(b.level, heart)
			at := blockAt(e.Body.Pos)
			if at.Y != 64 && at.Y != 65 || max(at.X-heart.X, heart.X-at.X, at.Z-heart.Z, heart.Z-at.Z) > 16 {
				t.Errorf("it appears at %v", at)
			}
			equal(t, "home", *b.deepShown(e, "Creaking", "HOME_POS").(*geom.BlockPos), heart)
			saved := b.Save(e)
			why, _ := saved.String(savedReason)
			equal(t, "why it is there", why, "DEFAULT")
			again, err := b.Load(saved.Clone())
			if err != nil {
				t.Fatal(err)
			}
			equal(t, "saved home", *again.Logic.(*Mob).Nature.(*Creaking).Home, heart)
			equal(t, "is the same afterwards", nbt.Equal(b.Save(again), saved), true)
			b.exit(e, entity.Discarded)
		}
		for _, sound := range []string{"spawn", "ambient"} {
			n, _ := b.deepHeard("entity.creaking." + sound)
			equal(t, sound, n, 20)
			equal(t, sound+", pitches between 0.8 and 1.2", b.deepPitches("entity.creaking."+sound), true)
		}
		clouds := 0
		for _, m := range b.audience.watchers {
			if x, ok := m.(*out.EntityStatus); ok && x.Code == b.known.poof {
				clouds++
			}
		}
		equal(t, "clouds", clouds, 20)
		b.env.Listener = deepEmpty{}
		equal(t, "though nobody wants it", b.CreakingAt(b.level, heart) == nil, true)
		b.env.Listener = Quiet{}
		b.blocks.Fill(-14, 64, -21, 21, 75, 14, "water")
		equal(t, "in the water", b.CreakingAt(b.level, heart) == nil, true)
		b.blocks.Fill(-14, 64, -21, 21, 75, 14, "air")
		for _, ground := range []string{"oak_leaves", "air"} {
			b.blocks.Fill(-14, 63, -21, 21, 63, 14, ground)
			equal(t, "on "+ground, b.CreakingAt(b.level, heart) == nil, true)
		}
	})
}

// TestCreakingGround compares where creakings appear with what the official servers have shown.
func TestCreakingGround(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		heart := geom.BlockPos{X: 0, Y: 64, Z: 0}
		appears := func(ground, in, above, high string) bool {
			for i, block := range []string{ground, in, above, high} {
				b.blocks.Fill(-17, 63+int32(i), -17, 17, 63+int32(i), 17, block)
			}
			b.blocks.Fill(-17, 62, -17, 17, 62, 17, "air")
			e := b.CreakingAt(b.level, heart)
			if e != nil {
				b.exit(e, entity.Discarded)
			}
			return e != nil
		}
		for block, want := range map[string]bool{
			"stone": true, "glass": true, "ice": true, "stone_slab[type=top]": true, "scaffolding[distance=0]": true, "magma_block": true, "barrier": true,
			"oak_leaves": false, "stone_slab[type=bottom]": false, "farmland": false, "soul_sand": false, "mud": false, "dirt_path": false, "honey_block": false,
		} {
			equal(t, "on "+block, appears(block, "air", "air", "air"), want)
		}
		for block, want := range map[string]bool{
			"stone_button[face=floor]": true, "rail": true, "snow[layers=1]": true, "short_grass": true, "cobweb": true, "powder_snow": true, "fire": true, "torch": true,
			"white_carpet": false, "moss_carpet": false, "snow[layers=2]": false, "water": false, "lava": false, "oak_fence": false,
		} {
			equal(t, "in "+block, appears("stone", block, "air", "air"), want)
		}
		equal(t, "below water", appears("stone", "air", "water", "air"), false)
		equal(t, "far below water", appears("stone", "air", "air", "water"), false)
		equal(t, "without room for its head", appears("stone", "air", "air", "oak_fence"), false)
	})
}

// TestCreakingLooksIntoFiveColumns has room in one of 33 rows.
func TestCreakingLooksIntoFiveColumns(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night, day: deepMidnight})
	b.blocks.Fill(-17, 63, -17, 17, 63, 17, "air")
	b.blocks.Fill(3, 63, -17, 3, 63, 17, "stone")
	found := 0
	for range 3000 {
		if e := b.CreakingAt(b.level, geom.BlockPos{Y: 64}); e != nil {
			found++
			b.exit(e, entity.Discarded)
		}
	}
	if share := float64(found) / 3000; share < 0.12 || share > 0.17 { // 1 - (32/33)^5 = 0.143
		t.Errorf("it finds room in %v of all looks", share)
	}
}

// TestDeepOnAnyNumberOfWorkers lets several workers think at once and compares what becomes of the same scene.
func TestDeepOnAnyNumberOfWorkers(t *testing.T) {
	results := map[int]string{}
	for _, workers := range []int{1, 3, 8} {
		b := newPackLab(t, versions[len(versions)-1], &testSky{darkness: night, day: deepMidnight})
		b.workers = make([]worker, workers)
		r := rand.New(rand.NewPCG(3, 3))
		at := func() float64 { return r.Float64()*80 - 40 }
		for i := range 6 {
			p, _ := b.join(fmt.Sprint("Player", i), at(), 64, at())
			b.deepStrong(p)
		}
		for i := range 60 {
			b.put([]string{"warden", "creaking", "cow", "zombie"}[i%4], at(), 64, at())
		}
		for i := range 300 {
			for _, p := range b.Players() {
				b.Walk(p, plus(p.Body.Pos, geom.Vec3{X: r.Float64()*0.4 - 0.2, Z: r.Float64()*0.4 - 0.2}), true)
				b.Look(p.Entity, geom.Rot{Yaw: r.Float32() * 360})
			}
			if i%20 == 0 {
				p := b.Players()[r.IntN(6)]
				b.Shoot(b.level, Shot{Kind: b.known.arrow, By: p.Entity, At: plus(p.Body.Pos, geom.Vec3{Y: 1.5}), Way: geom.Vec3{X: at(), Y: 9, Z: at()}, Force: 1})
			}
			b.deepPassOn(workers)
		}
		results[workers] = b.hash()
		for _, e := range b.of("warden") {
			x := e.Logic.(*Mob).Nature.(*Warden)
			results[workers] += fmt.Sprint(x.Grudges, x.place, x.booms)
		}
		for _, e := range b.of("creaking") {
			x := e.Logic.(*Mob).Nature.(*Creaking)
			results[workers] += fmt.Sprint(x.awake, x.stiff)
		}
	}
	for n, got := range results {
		equal(t, fmt.Sprint("the same with ", n, " workers"), got == results[1], true)
	}
	if !strings.Contains(results[1], "[{[") {
		t.Error("no warden is angry, that is no good scene")
	}
}

// deepPassOn is pass with a tick whose regions are shared out among workers.
func (b *lab) deepPassOn(workers int) {
	m, tk := motion{b.Entities}, &tick.Tick{}
	regions := m.Regions(tk, nil)
	slices.SortFunc(regions, func(a, b tick.RegionKey) int { return cmp.Or(cmp.Compare(a.Z, b.Z), cmp.Compare(a.X, b.X)) })
	regions = slices.Compact(regions)
	intents := make([][]tick.Intent, len(regions))
	var next atomic.Int32
	var all sync.WaitGroup
	for w := range workers {
		all.Go(func() {
			for i := int(next.Add(1)) - 1; i < len(regions); i = int(next.Add(1)) - 1 {
				var chunks []geom.ChunkPos
				for j := range int32(16) {
					chunks = append(chunks, geom.ChunkPos{X: regions[i].X<<2 + j&3, Z: regions[i].Z<<2 + j>>2})
				}
				intents[i] = m.Compute(tk, w, regions[i], chunks, nil)
			}
		})
	}
	all.Wait()
	for _, list := range intents {
		for i := range list {
			if in := &list[i]; in.Kind == tick.MoveEntity && b.applyMove(tk, b.level, in) {
				in.Entity = 0
			}
		}
	}
	for _, list := range intents {
		for i := range list {
			b.commit(tk, b.level, &list[i])
		}
	}
	b.tickPlayers(tk)
	b.sweep(tk)
}

func TestDeepDoesNotAllocate(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 8.5, 64, 0.5)
		q, _ := b.join("Berta", 3.5, 64, 9.5)
		b.deepStrong(p)
		b.deepStrong(q)
		for i := range 6 {
			_, _, x := b.warden(float64(i*6-18), -10.5)
			x.adds(p.UUID, wardenFury)
			b.creaking(float64(i*6-18), 12.5, &geom.BlockPos{X: 0, Y: 64, Z: 20})
			b.put("cow", float64(i*3), 64, -14.5)
		}
		b.pass(100)
		m, tk := motion{b.Entities}, &tick.Tick{Levels: []*tick.Level{b.level}}
		var chunks []geom.ChunkPos
		for i := range int32(64) {
			chunks = append(chunks, geom.ChunkPos{X: i&7 - 4, Z: i>>3 - 4})
		}
		var intents []tick.Intent
		round := func() {
			intents = m.Compute(tk, 0, tick.RegionKey{}, chunks, intents[:0])
			for i := range intents {
				if in := &intents[i]; in.Kind == tick.MoveEntity && !b.applyMove(tk, b.level, in) {
					b.commitMove(tk, b.level, in)
				}
			}
			for e := range b.level.Ents.(*entity.Index).All() {
				if m, ok := e.Logic.(*Mob); ok {
					m.deeds = m.deeds[:0]
				}
			}
		}
		for range 200 {
			round()
		}
		equal(t, "allocations", testing.AllocsPerRun(300, round), 0.0)
	})
}

// TestWhoGetsOnTooSlowly has cows in webs, where they get on just as fast as they must until they have been on their way for too long, and on
// ice, where they do not.
func TestWhoGetsOnTooSlowly(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		for _, c := range []struct {
			name, floor string
			speed, from float64
			old, now    int // ticks that it walks
		}{{"in webs", "grass_block", 0.16, 0.5, 100, 546}, {"slowly in webs", "grass_block", 0.13, 0.5, 100, 671}, {"slower in webs", "grass_block", 0.1, 0.5, 100, 871}, {"on ice", "packed_ice", 0.3, 0.5, 100, 101}, {"on ice near the next block", "packed_ice", 0.3, 0.9, 100, 131}} {
			b.blocks.Fill(-1, 63, -1, 8, 63, 1, c.floor)
			b.blocks.Fill(-1, 64, -1, 8, 65, 1, "cobweb")
			k := animal("cow", 1, 1, 1, "")
			went := false
			k.goals = []goal{{rank: 1, uses: walks, begin: func(t *thought) bool {
				if went || !t.b.OnGround {
					return false
				}
				t.walk(geom.Vec3{X: 5.5, Y: 64, Z: 0.5}, 1, 0)
				went = t.walking()
				return went
			}, stay: walking}}
			b.teach("cow", k)
			e, m := b.put("cow", c.from, 64, 0.5)
			m.SetBase(b.known.speed, c.speed)
			b.until("it sets out", 100, func() bool { return e.Body.Pos.X > c.from })
			ticks := 1
			for was := math.Inf(-1); ticks < 2000 && e.Body.Pos.X-was > 1e-4; ticks++ {
				was = e.Body.Pos.X
				b.pass(1)
			}
			want := c.now
			if b.data.Version.Data <= version263 {
				want = c.old
			}
			if ticks--; ticks < want-1 || ticks > want+1 {
				t.Errorf("%s: it walks for %d ticks to %v, want %d", c.name, ticks, e.Body.Pos, want)
			}
			b.exit(e, entity.Discarded)
		}
	})
}
