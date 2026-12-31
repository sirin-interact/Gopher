package entities

import (
	"fmt"
	"math"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// TestShulkerHitByBullets has places to go to all around it.
func TestShulkerHitByBullets(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.join("Anna", 40.5, 64, 40.5)
	for y := int32(54); y < 78; y += 3 {
		b.blocks.Fill(-9, y, -9, 9, y, 9, "stone")
	}
	h := &Hit{Source: Source{Direct: b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:shulker_bullet"), At: geom.Vec3{Y: 100}})}}
	// check compares what one hears and sees with where it was and where it is.
	check := func(e *entity.Entity) {
		for _, n := range b.audience.near {
			switch x := n.(type) {
			case *out.Sound:
				equal(t, string(x.Name)+" at", x.At, geom.Vec3{X: 0.5, Y: 64, Z: 0.5})
			case *out.WorldEvent:
				d := x.Data
				equal(t, "where the particles lead", geom.BlockPos{X: x.Pos.X + d>>16 - 8, Y: x.Pos.Y + d>>8&255 - 8, Z: x.Pos.Z + d&255 - 8}, blockAt(e.Body.Pos))
			}
		}
		equal(t, "sounds", b.heard("minecraft:entity.shulker.teleport"), 1)
	}
	for _, c := range []struct {
		health float32
		peek   int8
		still  bool
		// how often it leaves and leaves another one behind
		leaves, splits float64
	}{{15, 0, false, 0, 0}, {15, shulkerPeek, false, 1, 1}, {14, shulkerPeek, false, 1, 0.75}, {14, 0, false, 0.25, 0}, {14, shulkerPeek, true, 0, 0}} {
		const n = 600
		leaves, splits := 0.0, 0.0
		for range n {
			e, m := b.put("shulker", 0.5, 64, 0.5)
			m.Health, m.Still, m.Nature.(*Shulker).Peek = c.health, c.still, c.peek
			b.quiet()
			shulkerWounded(b.Entities, e, m, h)
			if e.Body.Pos != (geom.Vec3{X: 0.5, Y: 64, Z: 0.5}) {
				leaves += 1.0 / n
				check(e)
				equal(t, "it shuts its lid", m.Nature.(*Shulker).Peek, int8(0))
				near(t, "which does not cover it", m.Value(b.known.armor), 0)
			}
			for _, o := range b.of("shulker") {
				if o != e {
					splits += 1.0 / n
				}
				b.exit(o, entity.Discarded)
			}
		}
		if math.Abs(leaves-c.leaves) > 0.06 || math.Abs(splits-c.splits) > 0.06 {
			t.Errorf("with %+v it leaves %v and doubles %v of the time", c, leaves, splits)
		}
	}
	equal(t, "one hears its lid", b.heard("minecraft:entity.shulker.close"), 0)

	// One that has looked around closes once more after it has left.
	e, m := b.put("shulker", 0.5, 64, 0.5)
	m.Nature.(*Shulker).Peek = shulkerPeek
	b.quiet()
	equal(t, "a bullet hits", b.Hurt(e, h.Source, 4), true)
	var heard []key.Key
	for _, n := range b.audience.near {
		if x, ok := n.(*out.Sound); ok {
			heard = append(heard, x.Name)
		}
	}
	equal(t, "sounds of a hit", fmt.Sprint(heard), "[minecraft:entity.shulker.hurt minecraft:entity.shulker.teleport]")
	b.quiet()
	shulkerOpens(b.Entities, e, m, &deed{})
	equal(t, "one hears its lid afterwards", b.heard("minecraft:entity.shulker.close"), 1)
	near(t, "which covers it", m.Value(b.known.armor), shulkerArmor)
}

// TestShulkersMindOnlyWhatHurts has hits that come too soon after another one, as fast clicks and two bullets do.
func TestShulkersMindOnlyWhatHurts(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.join("Anna", 40.5, 64, 40.5)
	for y := int32(54); y < 78; y += 3 {
		b.blocks.Fill(-9, y, -9, 9, y, 9, "stone")
	}
	const n = 400
	at, left := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, 0
	for range n {
		e, m := b.put("shulker", at.X, at.Y, at.Z)
		m.Health = 14
		for i := range 8 {
			equal(t, "a hit hurts", b.Hurt(e, b.Damage("minecraft:generic"), 1), i == 0)
		}
		if e.Body.Pos != at {
			left++
		}
		b.exit(e, entity.Discarded)
	}
	if left < n/4-30 || left > n/4+30 {
		t.Errorf("%d of %d leave after 8 blows in one tick", left, n)
	}
	bullet := Source{Type: b.Damage("minecraft:mob_projectile").Type, Direct: b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:shulker_bullet"), At: geom.Vec3{Y: 100}})}
	e, m := b.put("shulker", at.X, at.Y, at.Z)
	m.Nature.(*Shulker).Peek = shulkerOpen
	equal(t, "a blow", b.Hurt(e, b.Damage("minecraft:generic"), 4), true)
	for range 20 {
		equal(t, "a bullet right after it", b.Hurt(e, bullet, 4), false)
	}
	equal(t, "where it is", e.Body.Pos, at)
	equal(t, "shulkers", len(b.of("shulker")), 1)
}

// sender takes those who teleport by themselves to another level, and remembers who doubles.
type sender struct {
	Quiet
	to      *tick.Level
	parent  *entity.Entity
	refuses bool
}

func (x *sender) Teleporting(_ *entity.Entity, to *Place, _ string) bool {
	to.Level = x.to
	return !x.refuses
}

func (x *sender) Doubling(e, _ *entity.Entity) bool {
	x.parent = e
	return true
}

func TestShulkersDoubleFromAnotherWorld(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.join("Anna", 40.5, 64, 40.5)
	for y := int32(54); y < 78; y += 3 {
		b.blocks.Fill(-9, y, -9, 9, y, 9, "stone")
	}
	x := &sender{to: b.addLevel("minecraft:the_end", 1)}
	b.env.Listener = x
	e, m := b.put("shulker", 0.5, 64, 0.5)
	m.Nature.(*Shulker).Peek = shulkerOpen
	bullet := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:shulker_bullet"), At: geom.Vec3{Y: 100}})
	b.Hurt(e, Source{Type: b.Damage("minecraft:mob_projectile").Type, Direct: bullet}, 4)
	if x.parent == nil || !alive(x.parent) || b.Level(x.parent) != x.to {
		t.Errorf("plugins hear of %v as the one that doubles", x.parent)
	}
	equal(t, "shulkers where it was", len(b.of("shulker")), 1)

	x.parent, x.refuses = nil, true
	e = b.of("shulker")[0]
	e.Logic.(*Mob).Nature.(*Shulker).Peek = shulkerOpen
	b.Hurt(e, Source{Type: b.Damage("minecraft:mob_projectile").Type, Direct: bullet}, 4)
	equal(t, "it stays when somebody objects", alive(e), true)
	equal(t, "shulkers when somebody objects", len(b.of("shulker")), 1)
	equal(t, "nobody doubles", x.parent == nil, true)
}

// TestShulkersForgetWhomTheyHunt has them leave in the middle of a hunt. They shut their lid and find the player again like new ones.
func TestShulkersForgetWhomTheyHunt(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	p, _ := b.join("Anna", 0.5, 64, 12.5)

	late := 0
	for range 40 {
		e, m := b.put("shulker", 0.5, 64, 0.5)
		x := m.Nature.(*Shulker)
		b.until("it opens", 60, func() bool { p.Health = 20; return x.Peek == shulkerOpen })
		b.pass(1)
		equal(t, "it can leave", b.shulkerLeaves(e, m, geom.BlockPos{X: 3, Y: 64}, geom.Down), e)
		equal(t, "its target", m.mind.target, 0)
		equal(t, "its lid", x.Peek, int8(0))
		b.quiet()
		b.pass(2) // it thinks about it in one of these
		if m.mind.target == 0 {
			late++
			equal(t, "one hears its lid", b.heard("minecraft:entity.shulker.close"), 1)
			b.until("it opens again", 100, func() bool { p.Health = 20; return x.Peek == shulkerOpen })
			equal(t, "its target then", m.mind.target, p.ID)
		}
		for _, name := range []string{"shulker", "shulker_bullet"} {
			for _, o := range b.of(name) {
				b.exit(o, entity.Discarded)
			}
		}
	}
	if late < 25 {
		t.Errorf("only %d of 40 forget the player for more than two ticks", late)
	}
}

// TestShulkersHoldOn has blows and plugins push one, and a dead one next to it.
func TestShulkersHoldOn(t *testing.T) {
	gunnerRange(t, func(t *testing.T, b *lab, _ *testSky, _ *testBlasts) {
		p, _ := b.join("Anna", 0.5, 64, 2.5)
		e, _ := b.put("shulker", 0.5, 64, 0.5)
		equal(t, "a blow", b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity, Direct: p.Entity}, 5), true)
		b.SetVelocity(e, geom.Vec3{Y: 1})
		equal(t, "its speed", e.Body.Vel, geom.Vec3{})
		at := geom.BlockPos{Y: 64}
		o, m := b.put("shulker", 0.5, 64, 0.5)
		equal(t, "room for another one", b.shulkerFits(b.rooms[0], b.rooms[0].space, o, at, geom.Down), false)
		m.Health = 0
		equal(t, "a dead one makes room", b.shulkerFits(b.rooms[0], b.rooms[0].space, e, at, geom.Down), true)
	})
}

// TestShulkerLooksAtPlayers has it shut its lid while it only looks at somebody close by, whom it does not forget.
func TestShulkerLooksAtPlayers(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	p, _ := b.join("Anna", 0.5, 64, 6.5)
	e, m := b.put("shulker", 0.5, 64, 0.5)
	x := m.Nature.(*Shulker)
	count := func(far float64) (pauses int) {
		b.until("it opens", 400, func() bool { p.Health = 20; return x.Peek == shulkerOpen })
		p.Body.Pos.Z = 0.5 + far
		shut := 0
		for range 3000 {
			p.Health = 20
			b.pass(1)
			for _, o := range b.of("shulker_bullet") {
				b.exit(o, entity.Discarded)
			}
			equal(t, "its target", m.mind.target, p.ID)
			if x.Peek == 0 {
				shut++
				continue
			}
			if shut > 0 {
				if pauses++; shut < 40 || shut > 80 {
					t.Errorf("it looks for %d ticks", shut)
				}
			}
			shut = 0
		}
		return pauses
	}
	if n := count(6); n < 8 || n > 30 {
		t.Errorf("it looks %d times", n)
	}
	b.until("it opens", 100, func() bool { p.Health = 20; return x.Peek == shulkerOpen })
	equal(t, "from afar", count(10), 0)
	equal(t, "where it is", blockAt(e.Body.Pos), geom.BlockPos{Y: 64})
}

// TestClosedShulkersAreSilent has open ones call, which wait longer than monsters do.
func TestClosedShulkersAreSilent(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.join("Anna", 0.5, 64, 10.5)
	_, m := b.put("shulker", 0.5, 64, 0.5)
	x := m.Nature.(*Shulker)
	m.Still = true
	for _, peek := range []int8{0, shulkerOpen} {
		x.Peek = peek
		b.quiet()
		b.pass(6000)
		if n := b.heard("minecraft:entity.shulker.ambient"); peek == 0 && n > 0 || peek > 0 && (n < 30 || n > 47) {
			t.Errorf("one hears it %d times with its lid at %d", n, peek)
		}
	}
}
