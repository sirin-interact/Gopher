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
	own.sniffed = math.MaxInt32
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
		near(t, "ticks for ten blocks", float64(n), 10/vibrationSpeed+1)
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
		e, _, x := b.warden(0.5, 0.5)
		b.opens(12.5, nil)
		b.until("it is there", 400, func() bool { return math.Abs(e.Body.Pos.X-12.5) < 2 })
		equal(t, "is angry", x.top(), 0)
		b.exit(e, entity.Discarded)
		e, _, x = b.warden(0.5, 0.5)
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 67, Z: 0.5}})
		x.place, x.curious = geom.Vec3{X: 9.5, Y: 64, Z: 0.5}, true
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
			b.until("it can feel something", 60, func() bool { return !x.numb() })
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
		equal(t, "target", m.mind.target, p.ID)
		_, volume := b.deepHeard("entity.warden.roar")
		equal(t, "volume", volume, 3)
		before := x.top()
		equal(t, "what clients see", b.deepShown(e, "Warden", "CLIENT_ANGER_LEVEL"), any(before))
		at := e.Body.Pos
		equal(t, "ticks of the roar", b.until("it is done", 100, func() bool { return e.Body.Pose != roars }), 84)
		equal(t, "moves", e.Body.Pos, at)
		if got := x.top(); got < before+20-6 || got > before+20 {
			t.Errorf("the anger grew from %d to %d", before, got)
		}
		b.blocks.Fill(-2, 64, -2, 2, 68, 2, "air")
		b.until("it hits", 400, func() bool { return p.Health < 1024 })
		n, _ := b.deepHeard("entity.warden.roar")
		equal(t, "roars", n, 1)
		b.deepEncodes()
	})
}

func TestWardenHasNoTimeToRoar(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		for _, c := range []struct {
			far   float64
			roars int
		}{{4, 0}, {7, 1}} {
			p, _ := b.join("Anna", 0.5+c.far, 64, 0.5)
			b.deepStrong(p)
			e, m, x := b.warden(0.5, 0.5)
			b.audience.near = nil
			b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
			equal(t, "anger at once", x.top(), 100)
			equal(t, "what clients see", b.deepShown(e, "Warden", "CLIENT_ANGER_LEVEL"), any(int32(100)))
			b.until("it hunts", 60, func() bool { return m.mind.target == p.ID })
			b.pass(10)
			n, _ := b.deepHeard("entity.warden.roar")
			equal(t, "roars", n, c.roars)
			b.exit(e, entity.Discarded)
			b.exit(p.Entity, entity.Quit)
		}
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
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 31.5, Y: 64, Z: 0.5}})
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
		equal(t, "anger", x.anger(p.UUID), 10)
		equal(t, "place of the shot", x.place, p.Body.Pos)
		x.dulled = 0
		b.until("it breaks", 60, func() bool { return !alive(ball) })
		b.until("it hears that", 60, func() bool { return between(x.place, ball.Body.Pos) < 4 })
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
		b.until("it sniffs", 6, func() bool { return e.Body.Pose == sniffs })
		_, volume := b.deepHeard("entity.warden.sniff")
		equal(t, "volume", volume, 3.75)
		equal(t, "ticks", b.until("it is done", 100, func() bool { return e.Body.Pose != sniffs }), 84)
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
		p.Health, x.booms = 1024, 60
		n := 1
		for !hit() {
			if n++; n > 200 {
				t.Fatal("it does not hit again")
			}
		}
		equal(t, "ticks between two blows", n, 36)
		equal(t, "a boom has to wait", x.booms > 90, true)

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
		x.adds(p.UUID, wardenFury)
		b.until("it hunts", 60, func() bool { return m.mind.target == p.ID })
		n := b.until("it breathes in", 400, func() bool { return b.deepShowed("SONIC_CHARGE") > 0 })
		if n < 199 || n > 210 {
			t.Errorf("it booms after %d ticks", n)
		}
		_, volume := b.deepHeard("entity.warden.sonic_charge")
		equal(t, "volume", volume, 3)
		equal(t, "ticks until the boom", b.until("it booms", 60, func() bool { return p.Health < 1024 }), 34)
		near(t, "damage", float64(1024-p.Health), 10)
		equal(t, "particles", b.deepParticles("sonic_boom") > 5, true)
		booms, _ := b.deepHeard("entity.warden.sonic_boom")
		equal(t, "booms", booms, 1)
		if x, ok := last[*out.EntityVelocity](c.got); !ok || x.Vel.X < sonicPush || x.Vel.Y < sonicLift {
			t.Errorf("it is pushed with %+v", x)
		}
		equal(t, "the armor stand", LivingOf(stand).Health > 0, true)
		b.deepEncodes()
		p.Health, b.audience.watchers = 1024, nil
		if n := b.until("it breathes in again", 300, func() bool { return b.deepShowed("SONIC_CHARGE") > 0 }); n < 99 {
			t.Errorf("it booms again after %d ticks", n)
		}
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 16.5, Y: 64, Z: 0.5}})
		b.pass(50)
		equal(t, "health out of reach", p.Health, 1024)
		equal(t, "still hunts", m.mind.target, p.ID)
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 26.5, Y: 64, Z: 0.5}})
		b.pass(4)
		equal(t, "target far away", m.mind.target, 0)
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
			{"15 blocks away", 15, 0, nil, false, false},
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
			v, _ := last[*out.EntityVelocity](client.got)
			equal(t, c.what+", is hurt", p.Health < 20, c.hurt)
			equal(t, c.what+", is pushed", v != nil && v.Vel.X > 1, c.pushed)
			b.exit(p.Entity, entity.Quit)
		}
	})
}

func TestWardenRestsAfterABoom(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 10.5, 64, 0.5)
		b.deepStrong(p)
		e, m, x := b.warden(0.5, 0.5)
		x.adds(p.UUID, wardenFury)
		b.until("it hunts", 60, func() bool { return m.mind.target == p.ID })
		x.booms, x.busy[wardenRoars] = 0, 0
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
		near(t, "ticks until it is gone", float64(b.until("it is gone", 200, func() bool { return !alive(e) })), wardenDigging-1)
		b.pass(200)
		equal(t, "one with a name", alive(named) && named.Body.Pose == b.known.standing, true)
		equal(t, "one that never vanishes", alive(kept) && kept.Body.Pose == b.known.standing, true)
	})
}

func TestWardenDigsItselfOut(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 8.5, 64, 0.5)
		e := b.Spawn(b.level, b.Types.ID("minecraft:warden"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Naturally)
		equal(t, "pose", e.Body.Pose, b.Types.Pose("emerging"))
		b.pass(2)
		_, volume := b.deepHeard("entity.warden.emerge")
		equal(t, "volume", volume, 5)
		equal(t, "is hurt", b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 5), false)
		n := b.until("it is out", 200, func() bool { return e.Body.Pose != b.Types.Pose("emerging") })
		near(t, "ticks", float64(n), wardenEmerging-1)
		q, _ := b.join("Berta", 0.5, 64, 9.5)
		equal(t, "is hurt afterwards", b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 5), true)
		again := b.Spawn(b.level, b.Types.ID("minecraft:warden"), geom.Vec3{X: 0.5, Y: 64, Z: 9.5}, Naturally)
		b.pass(2 * perSecond)
		equal(t, "feels a touch on its way", again.Logic.(*Mob).Nature.(*Warden).anger(q.UUID), 0)
		b.Kill(again)
		equal(t, "dies by a command", again.Logic.(*Mob).Dead(), true)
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
		equal(t, "smells the cow", b.roomOf(e).wardenSmelled(e) == cow, true)
		b.Move(cow, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 84.5, Z: 0.5}})
		equal(t, "smells it far above", b.roomOf(e).wardenSmelled(e) == nil, true)
		b.Kill(cow)
		equal(t, "a dead cow", wardenMinds(e, cow), false)

		k := e.Logic.(*Mob).kind
		for _, c := range []struct {
			points int32
			busy   int
			want   key.Key
		}{{0, -1, "ambient"}, {39, -1, "ambient"}, {40, -1, "agitated"}, {80, -1, "angry"}, {80, wardenRoars, ""}, {0, wardenSniffs, ""}} {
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
		equal(t, "what clients see", b.deepShown(e, "Warden", "CLIENT_ANGER_LEVEL"), any(int32(77)))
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
		b.until("it sniffs", 6, func() bool { return e.Body.Pose == b.Types.Pose("sniffing") })
		x.adds(p.UUID, wardenFury)
		x.sniffed = math.MaxInt32
		for range 200 {
			b.pass(1)
			equal(t, "target", m.mind.target, 0)
			if e.Body.Pose == b.Types.Pose("roaring") {
				t.Fatal("it roars at nobody")
			}
		}
		equal(t, "pose", e.Body.Pose, b.known.standing)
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
	if own.awake = true; heart != nil {
		b.blocks.Put(heart.X, heart.Y, heart.Z, "creaking_heart[creaking_heart_state=awake]")
		own.binds(b.Entities, m, *heart)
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
			wall  bool
			wears string
			moves bool
		}{
			{what: "looks at it"}, {what: "looks past it", turn: 59}, {what: "looks away", turn: 61, moves: true},
			{what: "a wall between", wall: true, moves: true}, {what: "in creative mode", mode: Creative, moves: true}, {what: "an adventurer", mode: Adventure},
			{what: "a spectator", mode: Spectator, moves: true}, {what: "a pumpkin", wears: "carved_pumpkin", moves: true}, {what: "a helmet", wears: "iron_chestplate"},
		} {
			b.SetMode(p, c.mode)
			if p.Inventory.Set(inventorySlots[Head], b.stack("air", 0)); c.wears != "" {
				p.Inventory.Set(inventorySlots[Head], b.stack(c.wears, 1))
			}
			p.wear(b.Entities)
			b.Look(p.Entity, geom.Rot{Yaw: c.turn})
			block := "air"
			if c.wall {
				block = "stone"
			}
			b.blocks.Fill(-40, 64, 4, 40, 67, 4, block)
			e, m, _ := b.creaking(0.5, 8.5, nil)
			if c.mode != Creative && c.mode != Spectator {
				m.hunt(p.Entity)
			} else {
				m.mind.want = steering{to: geom.Vec3{X: 5, Y: 64, Z: 8.5}, pace: 1, hopping: true}
			}
			was := e.Body
			b.pass(40)
			moved := between(e.Body.Pos, was.Pos) > 0
			equal(t, c.what+", moves", moved, c.moves)
			if !c.moves {
				equal(t, c.what+", turns", e.Body.Rot == was.Rot && e.Body.HeadYaw == was.HeadYaw, true)
			}
			equal(t, c.what+", can move", b.deepShown(e, "Creaking", "CAN_MOVE"), any(c.moves))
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
		}{{"ambient", true, "minecraft:entity.creaking.ambient"}, {"ambient", false, ""}, {"hurt", false, "minecraft:entity.hostile.hurt"}, {"death", false, "minecraft:entity.creaking.death"}} {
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
		b.pass(2)
		equal(t, "wakes by the second one", x.awake, true)
		b.env.Listener = deepPeace{}
		for _, q := range b.Players() {
			b.Look(q.Entity, geom.Rot{Yaw: 180})
		}
		b.pass(3 * creakingBored)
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
		equal(t, "is held from afar", x.stiff, true)
		b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 4.5}})
		b.pass(2)
		equal(t, "wakes", b.deepShown(e, "Creaking", "IS_ACTIVE"), any(true))
		b.Look(p.Entity, geom.Rot{Yaw: 180})
		b.until("it hunts", 60, func() bool { return m.mind.target == p.ID })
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
		equal(t, "sap", b.deepParticles("trail"), 1)
		b.pass(80)
		b.Hurt(e, hit, 100)
		equal(t, "shakes again at once", b.deepShowed("SHAKE"), 1)
		b.pass(20)
		b.Hurt(e, b.Damage("minecraft:magic"), 100)
		equal(t, "shakes without anybody", b.deepShowed("SHAKE"), 1)
		wolf, w := b.put("wolf", 0.5, 64, 9.5)
		b.Hurt(e, Source{Type: hit.Type, By: wolf}, 100)
		equal(t, "shakes by a wild wolf", b.deepShowed("SHAKE"), 1)
		w.Nature = &testDog{Tame{Owner: p.UUID}}
		b.Hurt(e, Source{Type: hit.Type, By: wolf}, 100)
		b.exit(wolf, entity.Discarded)
		equal(t, "shakes by a tame one after five seconds", b.deepShowed("SHAKE"), 2)
		equal(t, "hearts that bleed", slices.Equal(bleeds.hearts, []geom.BlockPos{*heart, *heart}), true)
		n, _ := b.deepHeard("block.creaking_heart.hurt")
		equal(t, "sounds of the heart", n, 2)
		b.deepEncodes()
		b.Kill(e)
		equal(t, "dies by a command", m.Dead(), true)

		_, m, _ = b.creaking(0.5, 3.5, nil)
		for _, harmless := range []key.Key{cactus, berryBush, inLava, onFire, "minecraft:freeze"} {
			b.Hurt(b.of("creaking")[1], b.Damage(harmless), 5)
			equal(t, "dies by "+string(harmless), m.Dead(), false)
		}
		b.Hurt(b.of("creaking")[1], hit, 1)
		equal(t, "dies without a heart", m.Dead(), true)
		equal(t, "experience", m.kind.worth, 0)
	})
}

func TestCreakingMindsNoThorns(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, _ *testSky) {
		p, _ := b.join("Anna", 20.5, 64, 0.5)
		b.Look(p.Entity, geom.Rot{Yaw: 270})
		var ticks [2]int
		for i, block := range []string{"air", "sweet_berry_bush[age=3]"} {
			b.blocks.Fill(2, 64, -3, 12, 64, 3, block)
			e, m, _ := b.creaking(0.5, 0.5, nil)
			m.hunt(p.Entity)
			b.until("it is among them", 60, func() bool { return e.Body.Pos.X > 5 })
			ticks[i] = b.until("it is through", 60, func() bool { return e.Body.Pos.X > 11 })
			equal(t, "walks around them", math.Abs(e.Body.Pos.Z-0.5) > 1, false)
			equal(t, "lives", alive(e) && !m.Dead(), true)
			b.exit(e, entity.Discarded)
		}
		equal(t, "ticks through bushes", ticks[1], ticks[0])
		b.blocks.Fill(2, 64, -3, 12, 64, 3, "cobweb")
		e, m, _ := b.creaking(4.5, 0.5, nil)
		m.hunt(p.Entity)
		b.until("it is on its way", 60, func() bool { return e.Body.Pos.X > 4.6 })
		b.pass(ticks[0])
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
}

func (x *heartTeller) Bleed(_ *tick.Level, heart geom.BlockPos) { x.hearts = append(x.hearts, heart) }

func TestCreakingFallsApart(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, sky *testSky) {
		heart := &geom.BlockPos{X: 0, Y: 64, Z: 5}
		for _, c := range []struct {
			what  string
			does  func(e *entity.Entity, p *Player)
			after int // ticks before it begins
			stays bool
		}{
			{"nothing", func(*entity.Entity, *Player) {}, 0, true},
			{"a broken heart", func(*entity.Entity, *Player) { b.blocks.Put(0, 64, 5, "air") }, 0, false},
			{"a heart without logs", func(*entity.Entity, *Player) {
				b.blocks.Put(0, 64, 5, "creaking_heart[creaking_heart_state=uprooted]")
			}, 0, false},
			{"the day", func(*entity.Entity, *Player) { sky.day = 1000 }, 0, false},
			{"the day, with a name", func(e *entity.Entity, _ *Player) {
				sky.day = 1000
				e.Replace(b.known.customName, &text.Text{Value: "Bob"})
			}, 0, true},
			{"a heart that is not loaded", func(e *entity.Entity, _ *Player) {
				b.blocks.Fill(123, 63, -2, 127, 63, 2, "stone")
				b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 125.5, Y: 64, Z: 0.5}})
				e.Logic.(*Mob).Nature.(*Creaking).Home = &geom.BlockPos{X: 150, Y: 64}
			}, 0, true},
			{"33 blocks", func(e *entity.Entity, _ *Player) {
				b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 33, Y: 64, Z: 5.5}})
			}, 0, true},
			{"35 blocks", func(e *entity.Entity, _ *Player) {
				b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 35.5, Y: 64, Z: 5.5}})
			}, 0, false},
			{"a player in its place", func(e *entity.Entity, p *Player) {
				b.Move(p.Entity, Place{Level: b.level, Pos: e.Body.Pos, Rot: geom.Rot{Pitch: -90}})
			}, 100, false},
		} {
			sky.day = deepMidnight
			b.audience.near = nil
			p, _ := b.join("Anna", 20.5, 64, 20.5)
			b.deepStrong(p)
			e, m, _ := b.creaking(0.5, 0.5, heart)
			c.does(e, p)
			if c.after > 0 {
				b.pass(c.after - 1)
				equal(t, c.what+", too early", b.deepShown(e, "Creaking", "IS_TEARING_DOWN"), any(false))
			}
			b.pass(2)
			equal(t, c.what+", falls apart", b.deepShown(e, "Creaking", "IS_TEARING_DOWN"), any(!c.stays))
			b.audience.watchers = nil
			b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
			equal(t, c.what+", shakes", b.deepShowed("SHAKE") > 0, c.stays)
			b.pass(creakingCrumbles + 2)
			equal(t, c.what+", stays", alive(e), c.stays)
			if !c.stays {
				equal(t, c.what+", splinters", b.deepParticles("block_crumble"), 1)
				n, _ := b.deepHeard("entity.creaking.death")
				equal(t, c.what+", creaks", n, 1)
			}
			equal(t, c.what+", is kept far away", m.remains(e), true)
			b.deepEncodes()
			if alive(e) {
				b.exit(e, entity.Discarded)
			}
			b.exit(p.Entity, entity.Quit)
			equal(t, "things that were dropped", len(b.dropped()), 0)
		}
	})
}

// deepStorm is a sky with a thunderstorm.
type deepStorm struct{ *testSky }

func (deepStorm) Thundering(*tick.Level) bool { return true }

func TestCreakingHours(t *testing.T) {
	inTheDeep(t, func(t *testing.T, b *lab, sky *testSky) {
		r := b.rooms[0]
		for day, want := range map[int64]bool{0: false, 12599: false, 12600: true, 23399: true, 23400: false, 24000 + 18000: true} {
			sky.day = day
			equal(t, fmt.Sprint("awake at ", day), b.creakingHour(r), want)
		}
		sky.day = 1000
		b.env.Sky = deepStorm{sky}
		equal(t, "awake in a storm", b.creakingHour(r), true)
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
			again, err := b.Load(saved.Clone())
			if err != nil {
				t.Fatal(err)
			}
			equal(t, "saved home", *again.Logic.(*Mob).Nature.(*Creaking).Home, heart)
			equal(t, "is the same afterwards", nbt.Equal(b.Save(again), saved), true)
			b.exit(e, entity.Discarded)
		}
		n, _ := b.deepHeard("entity.creaking.spawn")
		equal(t, "sounds", n, 20)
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
