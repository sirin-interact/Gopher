package entities

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestZombiesHunt(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	z, m := b.put("zombie", 14.5, 64, 0.5)
	b.until("it hunts", 100, func() bool { return m.mind.target == p.ID })
	b.blocks.Fill(7, 64, -5, 7, 66, 5, "stone")
	b.until("the zombie hits", 20000, func() bool {
		if flat(z, p.Entity) > 24 { // it has not seen her and strolls away
			b.setPlace(z, geom.Vec3{X: 14.5, Y: 64, Z: 0.5}, geom.Rot{})
			b.Stay(z)
		}
		return p.Health < 20
	})
	near(t, "damage", float64(20-p.Health), 3)
	equal(t, "raised arms right after a hit", z.Flag(b.known.mobFlags, mobAngry), false)
	if d := flat(z, p.Entity); d > 2 {
		t.Errorf("it hits from %.1f blocks away", d)
	}
	hit, _ := last[*out.Hurt](b.audience.watchers)
	equal(t, "cause", hit.Cause, int32(z.ID))
	health := p.Health
	b.pass(hurtPause/2 - 1)
	if p.Health < health {
		t.Error("it hits in the pause")
	}
	b.pass(30)
	if p.Health >= health {
		t.Error("it hits only once")
	}
	b.SetMode(p, Creative)
	b.pass(10)
	equal(t, "target in creative mode", m.mind.target, entity.ID(0))
	equal(t, "raised arms without a target", z.Flag(b.known.mobFlags, mobAngry), false)
	b.SetMode(p, Survival)
	b.rules.difficulty = peaceful
	b.pass(10)
	equal(t, "in a peaceful world", alive(z), false)
}

func TestZombiesHelpEachOther(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.blocks.Fill(3, 64, -20, 3, 67, 20, "stone")
	a, am := b.put("zombie", 5.5, 64, 0.5)
	_, bm := b.put("zombie", 9.5, 64, 3.5)
	_, cm := b.put("cow", 9.5, 64, -3.5)
	b.pass(20)
	equal(t, "targets behind a wall", [2]entity.ID{am.mind.target, bm.mind.target}, [2]entity.ID{})
	b.Hurt(a, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 1)
	b.pass(4)
	equal(t, "targets after a hit", [3]entity.ID{am.mind.target, bm.mind.target, cm.mind.target}, [3]entity.ID{p.ID, p.ID, 0})
}

func TestSunlight(t *testing.T) {
	sky := &testSky{}
	b := newMeadow(t, func(e *Env) { e.Sky = sky })
	b.sunlight()
	z, m := b.put("zombie", 0.5, 64, 0.5)
	h, hm := b.put("skeleton", 4.5, 64, 0.5)
	hm.Gear[Head] = b.stack("iron_chestplate", 1)
	c, _ := b.put("cow", 8.5, 64, 0.5)
	m.Still, hm.Still = true, true
	sky.day, sky.darkness = 18000, night
	b.pass(200)
	equal(t, "burn at night", [3]bool{m.Fire > 0, hm.Fire > 0, c.Logic.(*Mob).Fire > 0}, [3]bool{})
	sky.day, sky.darkness, sky.raining = 6000, 0, true
	b.pass(200)
	equal(t, "burns in the rain", m.Fire > 0, false)
	sky.raining = false
	b.until("the zombie dies in the sun", 1000, func() bool { return !alive(z) })
	equal(t, "others", [2]bool{alive(h), alive(c)}, [2]bool{true, true})
}

// TestSunByItsLight: rain only takes light away where none falls.
func TestSunByItsLight(t *testing.T) {
	for light, want := range map[uint8]float64{15: 1. / 25, 13: 0.0146, 12: 0.00667, 11: 0} {
		if got := sunburn(light); math.Abs(got-want) > 0.0005 {
			t.Errorf("a chance of %v in a light of %d, want %v", got, light, want)
		}
	}
	b := newMeadow(t, func(e *Env) { e.Sky = &testSky{day: 6000, raining: true, darkness: 3} })
	b.sunlight()
	was := b.data.Reg[biomes].Values
	defer func() { b.data.Reg[biomes].Values = was }()
	for _, wet := range []bool{false, true} {
		b.data.Reg[biomes].Values = []*nbt.Compound{biteBiome(wet, 2)}
		burn := 0
		for range 40 {
			e, m := b.put("zombie", 0.5, 64, 0.5)
			m.Still = true
			for i := 0; i < 300 && m.Fire <= 0; i++ {
				b.pass(1)
			}
			if m.Fire > 0 {
				burn++
			}
			b.exit(e, entity.Discarded)
		}
		if dry := !wet; dry != (burn > 20) || wet && burn > 0 {
			t.Errorf("%d of 40 burn, rain falls: %v", burn, wet)
		}
	}
}

func TestSkeletonsShoot(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	s, m := b.put("skeleton", 12.5, 64, 0.5)
	m.Gear[MainHand] = b.stack("bow", 1)
	b.until("it draws its bow", 100, func() bool { return s.Flag(b.known.living, usesItem) })
	equal(t, "ticks to draw the bow", b.until("an arrow", 200, func() bool { return len(b.of("arrow")) > 0 }), bowDrawn)
	equal(t, "raised arms and drawn bow after the shot", [2]bool{s.Flag(b.known.mobFlags, mobAngry), s.Flag(b.known.living, usesItem)}, [2]bool{true, false})
	arrow := b.of("arrow")[0]
	equal(t, "shooter", b.Data(arrow), int32(s.ID))
	b.until("the arrow hits", 600, func() bool { return p.Health < 20 })
	hit, _ := last[*out.Hurt](b.audience.watchers)
	equal(t, "cause", hit.Cause, int32(s.ID))
	if n, _ := p.Meta[b.known.arrows].(int32); n < 1 {
		t.Error("no arrow sticks in the player")
	}
	if d := flat(s, p.Entity); d < 3 {
		t.Errorf("the skeleton came as close as %.1f blocks", d)
	}
	m.Gear[MainHand] = item.Stack{}
	b.SetHealth(p.Entity, 20)
	p.pause = 0
	b.until("without a bow it uses its hands", 600, func() bool { return p.Health < 20 && flat(s, p.Entity) < 2 })
}

// testBlasts remembers explosions.
type testBlasts struct{ list []float32 }

func (x *testBlasts) Explode(_ *tick.Level, b Blast) {
	if b.Push == 0 {
		x.list = append(x.list, b.Power)
	}
}

func TestCreepers(t *testing.T) {
	blasts := &testBlasts{}
	b := newMeadow(t, func(e *Env) { e.Blasts = blasts })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("creeper", 8.5, 64, 0.5)
	x := m.Nature.(*Creeper)
	b.until("it hisses", 300, func() bool { return x.Swell > 0 })
	equal(t, "swells", e.Meta[b.known.swelling], any(int32(1)))
	b.pass(10)
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: -10, Y: 64, Z: 0.5}})
	b.pass(25)
	equal(t, "calms down when the player gets away", [2]any{alive(e), x.Swell < 10}, [2]any{true, true})
	b.until("it explodes", 600, func() bool { return !alive(e) })
	b.hold(p, "flint_and_steel", 1)
	at := p.Body.Pos
	e, m = b.put("creeper", at.X+2, 64, at.Z)
	m.Nature.(*Creeper).Charge = true
	b.SetMode(p, Creative)
	equal(t, "lights it", b.Interact(p, e, Touch{}), true)
	b.until("the lit one explodes", 40, func() bool { return !alive(e) })
	if len(blasts.list) != 2 || blasts.list[0] != 3 || blasts.list[1] != 6 {
		t.Errorf("explosions %v", blasts.list)
	}
}

// TestCreepersAndWhoIsGone: the fuse burns for who has lit it, also in creative. Who dies puts it out since 26.1, whoever else is close.
func TestCreepersAndWhoIsGone(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		blasts := &testBlasts{}
		b.env.Blasts = blasts
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		to := func(x float64) Place { return Place{Level: b.level, Pos: geom.Vec3{X: x, Y: 64, Z: 0.5}} }
		dies := func() { b.Hurt(p.Entity, b.Damage(Killed), 1000) }
		back := func(x float64) func() { return func() { dies(); b.pass(1); b.Respawn(p, to(x)) } }
		blind := b.data.Version.Data <= creeperBlind
		for _, c := range []struct {
			what   string
			goes   func()
			cow    bool // that it hunts by then
			bursts bool
		}{
			{"nothing", func() {}, false, true},
			{"creative", func() { b.SetMode(p, Creative) }, false, true}, {"spectator", func() { b.SetMode(p, Spectator) }, false, true},
			{"death", dies, false, blind}, {"a death without a body", func() { dies(); b.exit(p.Entity, entity.Killed) }, false, blind},
			{"a return to somewhere else", back(40.5), false, false}, {"a return to a place 4 blocks away", back(-1.5), false, blind},
			{"a way", func() { b.Move(p.Entity, to(40.5)) }, false, false}, {"a way from a cow", func() { b.Move(p.Entity, to(40.5)) }, true, false},
			{"a death beside a cow", dies, true, blind}, {"a cow", func() {}, true, true},
		} {
			if p.Dead() {
				b.Respawn(p, to(0.5))
			}
			b.Move(p.Entity, to(0.5))
			b.SetMode(p, Survival)
			b.SetHealth(p.Entity, 20)
			blasts.list = nil
			e, m := b.put("creeper", 2.5, 64, 0.5)
			m.SetBase(b.known.speed, 0)
			b.until("it hisses", 100, func() bool { return m.Nature.(*Creeper).Swell > 5 })
			if c.cow {
				cow, own := b.put("cow", 4.5, 64, 0.5)
				own.Still = true
				b.aimAt(m, cow)
			}
			c.goes()
			b.pass(70)
			equal(t, "explosions after "+c.what, len(blasts.list) > 0, c.bursts)
			for _, o := range append(b.of("creeper"), b.of("cow")...) {
				b.exit(o, entity.Discarded)
			}
			if alive(e) {
				t.Errorf("%s: it is still there", c.what)
			}
		}
	})
}

func TestSpiders(t *testing.T) {
	sky := &testSky{darkness: night}
	b := newMeadow(t, func(e *Env) { e.Sky = sky })
	b.sunlight()
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.blocks.Fill(5, 64, -48, 5, 67, 48, "stone")
	e, m := b.put("spider", 7.5, 64, 0.5)
	b.aimAt(m, p.Entity)
	b.until("it climbs over the wall and bites", 600, func() bool { return p.Health < 20 })
	if e.Body.Pos.X > 4 {
		t.Errorf("bites from %v", e.Body.Pos)
	}
	sky.darkness = 0
	b.until("it loses interest in the light", 2000, func() bool { return m.mind.target == 0 })
	b.SetHealth(p.Entity, 20)
	b.pass(200)
	equal(t, "health in the light", p.Health, float32(20))
}

// aimAt makes a mob hunt somebody it may not see yet.
func (b *lab) aimAt(m *Mob, o *entity.Entity) {
	m.mind.target = o.ID
	m.mind.hunts |= 1
}

func TestSlimes(t *testing.T) {
	tables := &testLoot{}
	b := newMeadow(t, func(e *Env) { e.Loot = tables })
	tables.b = b
	p, _ := b.join("Anna", 8.5, 64, 0.5)
	e, m := b.put("slime", 0.5, 64, 0.5)
	x := m.Nature.(*Slime)
	x.become(b.Entities, e, 4)
	b.SetHealth(e, 16)
	equal(t, "size", e.Body.Size, entity.Size{Width: 2.08, Height: 2.08})
	equal(t, "health", [2]float64{float64(m.Health), m.Value(b.known.maxHealth)}, [2]float64{16, 16})
	b.until("it hurts", 600, func() bool { return p.Health < 20 })
	near(t, "damage", float64(20-p.Health), 4)
	b.SetMode(p, Creative)
	b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: p.Entity}, 100)
	equal(t, "size in the table", tables.last.size, any(int32(4)))
	if _, points := b.things(); points != 4 {
		t.Errorf("%d points for a big slime", points)
	}
	equal(t, "ticks until it divides", b.until("it divides", 40, func() bool { return !alive(e) }), 20)
	small := b.of("slime")
	if len(small) < 2 || len(small) > 4 {
		t.Fatalf("%d slimes after the big one died", len(small))
	}
	for _, o := range small {
		n := o.Logic.(*Mob)
		equal(t, "small one", [2]float64{float64(n.Nature.(*Slime).Size), float64(n.Health)}, [2]float64{2, 4})
	}
}

func TestEndermen(t *testing.T) {
	sky := &testSky{darkness: night}
	b := newMeadow(t, func(e *Env) { e.Sky = sky })
	b.sunlight()
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("enderman", 0.5, 64, 10.5)
	m.Stays = true
	b.pass(100)
	equal(t, "left alone", m.mind.target, entity.ID(0))
	b.until("it gets angry", 200, func() bool {
		eyes := geom.Vec3{X: p.Body.Pos.X, Y: p.Body.Pos.Y + 1.62, Z: p.Body.Pos.Z}
		d := geom.Vec3{X: e.Body.Pos.X - eyes.X, Y: e.Body.Pos.Y + float64(m.eyes) - eyes.Y, Z: e.Body.Pos.Z - eyes.Z}
		b.Look(p.Entity, geom.Rot{Yaw: yawTo(d), Pitch: pitchTo(d)})
		return m.mind.target == p.ID
	})
	equal(t, "open mouth", e.Meta[b.known.creepy], any(true))
	b.Look(p.Entity, geom.Rot{Yaw: 180, Pitch: 90})
	b.until("it hits", 600, func() bool { return p.Health < 20 })
	if v := m.Value(b.known.speed); math.Abs(v-0.45) > 1e-6 {
		t.Errorf("speed while it hunts %v", v)
	}
	from := e.Body.Pos
	arrow := b.Shoot(b.level, Shot{Kind: b.known.arrow, At: geom.Vec3{X: from.X - 1, Y: from.Y + 1, Z: from.Z}, Way: geom.Vec3{X: 1}, Force: 2})
	health := m.Health
	b.pass(5)
	if m.Health != health || math.Hypot(e.Body.Pos.X-from.X, e.Body.Pos.Z-from.Z) < 1 || arrow == nil {
		t.Errorf("an arrow hit the enderman at %v, which was at %v", e.Body.Pos, from)
	}
	b.SetMode(p, Creative)
	x := m.Nature.(*Enderman)
	for i := range int32(24) {
		b.blocks.Fill(4*i-48, 64, -48, 4*i-48, 65, 48, "dirt")
	}
	back := func() {
		if between(e.Body.Pos, geom.Vec3{Y: 64}) > 20*20 { // farther away from her it soon stands still
			b.setPlace(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
			b.Stay(e)
		}
	}
	b.until("it takes a block", 60000, func() bool { back(); return x.Carries != 0 })
	equal(t, "shown", e.Meta[b.known.carried], any(x.Carries))
	b.until("it puts the block down", 120000, func() bool { back(); return x.Carries == 0 })
	b.blocks.Fill(-48, 64, -48, 48, 64, 48, "water")
	health = m.Health
	b.pass(60)
	if m.Health >= health {
		t.Error("water does not hurt it")
	}
}

func TestVillagersFlee(t *testing.T) {
	b := newMeadow(t, nil)
	v, _ := b.put("villager", 0.5, 64, 0.5)
	z, m := b.put("zombie", 5.5, 64, 0.5)
	m.Still = true
	b.until("the villager has run away from the zombie", 1200, func() bool { return flat(v, z) > zombieDread })
	b.Move(v, Place{Level: b.level, Pos: geom.Vec3{X: 5.5, Y: 64, Z: 4.5}})
	m.Still, v.Logic.(*Mob).Still = false, true
	b.until("the zombie hunts the villager", 1200, func() bool { return v.Logic.(*Mob).Health < 20 })
}

func TestAttack(t *testing.T) {
	b := newMeadow(t, nil)
	b.mindless("horse")
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	hitting := func(prepare func()) (float32, *entity.Entity, bool) {
		e, m := b.put("horse", 0.5, 64, 0.5)
		m.Growth = 0
		p.swung = 100
		p.Fallen, p.Body.OnGround = 0, true
		prepare()
		ok := b.Attack(p, e)
		hurt := float32(53) - m.Health
		b.exit(e, entity.Discarded)
		return hurt, e, ok
	}
	for _, c := range []struct {
		name    string
		prepare func()
		want    float64
	}{
		{"fist", func() {}, 1},
		{"in a hurry", func() { p.swung = 0 }, 0.2 + 0.1*0.1*0.8},
		{"from above", func() { p.Fallen, p.Body.OnGround = 0.5, false }, 1.5},
		{"from above in a hurry", func() { p.Fallen, p.Body.OnGround, p.swung = 0.5, false, 2 }, 0.2 + 0.5*0.5*0.8},
		{"stronger", func() { p.SetBase(b.known.attackDamage, 7) }, 7},
	} {
		got, _, ok := hitting(c.prepare)
		if near(t, c.name, float64(got), c.want); !ok {
			t.Errorf("%s: no hit", c.name)
		}
	}
	far, _ := b.put("cow", 0.5, 64, 12.5)
	equal(t, "far away", b.Attack(p, far), false)
	equal(t, "itself", b.Attack(p, p.Entity), false)
	p.Mode = Spectator
	equal(t, "as a spectator", b.Attack(p, far), false)
}

func TestSweepAndPush(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	b.Look(p.Entity, geom.Rot{Yaw: 180})
	e, m := b.put("cow", 0.5, 64, 0.5)
	_, n := b.put("cow", 1.6, 64, 0.5)
	m.Still, n.Still = true, true
	b.hold(p, "iron_sword", 1)
	p.swung = 100
	b.Attack(p, e)
	equal(t, "health of the victim and its neighbour", [2]float32{m.Health, n.Health}, [2]float32{9, 9})
	m.pause, n.pause, p.swung = 0, 0, 100
	b.SetVelocity(e, geom.Vec3{})
	b.SetSprinting(p, true)
	b.Attack(p, e)
	equal(t, "health after a hit while running", [2]float32{m.Health, n.Health}, [2]float32{8, 9})
	equal(t, "still runs", p.Flag(b.known.flags, flagSprinting), false)
	if v := e.Body.Vel; v.Z > -0.5 {
		t.Errorf("pushed with %v", v)
	}
	b.rules.off["minecraft:pvp"] = true
	q, _ := b.join("Bela", 0.5, 64, 3.5)
	p.swung = 100
	b.Attack(p, q.Entity)
	equal(t, "health without pvp", q.Health, float32(20))
}

func TestSpoils(t *testing.T) {
	tables := &testLoot{}
	b := newMeadow(t, func(e *Env) { e.Loot = tables })
	tables.b = b
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	kill := func(name string, by *entity.Entity, prepare func(*Mob)) (items map[key.Key]int32, points int32) {
		e, m := b.put(name, 0.5, 64, 0.5)
		prepare(m)
		b.Hurt(e, Source{Type: b.Damage(playerAttack).Type, By: by}, 1000)
		items, points = b.things()
		for _, o := range append(b.of("item"), b.of("experience_orb")...) {
			b.exit(o, entity.Discarded)
		}
		return items, points
	}
	nothing := func(*Mob) {}
	if items, points := kill("zombie", p.Entity, nothing); items["minecraft:stone"] != 1 || points != 5 || !tables.last.byPlayer {
		t.Errorf("a zombie leaves %v and %d points", items, points)
	}
	if items, points := kill("zombie", nil, nothing); items["minecraft:stone"] != 1 || points != 0 || tables.last.byPlayer {
		t.Errorf("a zombie nobody killed leaves %v and %d points", items, points)
	}
	if items, points := kill("cow", p.Entity, func(m *Mob) { m.Growth = -5 }); len(items) != 0 || points != 0 {
		t.Errorf("a calf leaves %v and %d points", items, points)
	}
	if _, points := kill("cow", p.Entity, func(m *Mob) { m.Fire = 5 }); points < 1 || points > 3 || !tables.last.fire {
		t.Errorf("a cow leaves %d points", points)
	}
	b.rules.off["minecraft:mob_drops"] = true
	if items, points := kill("zombie", p.Entity, nothing); len(items) != 0 || points != 0 {
		t.Errorf("without drops a zombie leaves %v and %d points", items, points)
	}
	delete(b.rules.off, "minecraft:mob_drops")
	swords := int32(0)
	for range 600 {
		items, _ := kill("zombie", p.Entity, func(m *Mob) { m.Gear[MainHand] = b.stack("iron_sword", 1) })
		swords += items["minecraft:iron_sword"]
	}
	if swords < 25 || swords > 80 {
		t.Errorf("%d of 600 zombies dropped their sword", swords)
	}
}

func TestVanishing(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Fill(-127, 63, -4, 127, 63, 4, "grass_block")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.SetMode(p, Creative)
	put := func(name string, x float64) *entity.Entity {
		e, m := b.put(name, x, 64, 0.5)
		m.Still = true
		return e
	}
	close, middle, kept, cow := put("zombie", 20.5), put("zombie", 60.5), put("zombie", 62.5), put("cow", 64.5)
	kept.Logic.(*Mob).Stays = true
	b.pass(boredAfter / hastyFor)
	equal(t, "after 200 ticks", [4]bool{alive(close), alive(middle), alive(kept), alive(cow)}, [4]bool{true, true, true, true})
	b.until("the one nobody is close to vanishes", 20000, func() bool { return !alive(middle) })
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: -120, Y: 64, Z: 0.5}})
	b.pass(5)
	equal(t, "far away", [3]bool{alive(close), alive(kept), alive(cow)}, [3]bool{false, true, true})
}

func TestFightsBetweenMobs(t *testing.T) {
	b := newMeadow(t, nil)
	b.join("Anna", 40.5, 64, 40.5)
	z, _ := b.put("zombie", 0.5, 64, 0.5)
	s, sm := b.put("skeleton", 4.5, 64, 0.5)
	b.Hurt(s, Source{Type: b.Damage(mobAttack).Type, By: z}, 1)
	b.pass(6)
	equal(t, "target of the skeleton", sm.mind.target, z.ID)
	b.until("it hits back", 300, func() bool { return LivingOf(z).Health < 20 })
	equal(t, "kind of damage", LivingOf(z).attacker, s.ID)
}

// Commands know who hurt a being for 100 ticks. Some kinds of damage make nobody angry and leave no trace of whoever did it.
func TestAttackers(t *testing.T) {
	b := newMeadow(t, nil)
	b.data.Tags[damageTypes]["minecraft:no_anger"] = []registry.ID{b.Damage("minecraft:magic").Type}
	p, _ := b.join("Anna", 40.5, 64, 40.5)
	z, m := b.put("zombie", 0.5, 64, 0.5)
	pig, _ := b.put("pig", 0.5, 64, 9.5)
	m.Stays = true
	by := func(kind key.Key, who *entity.Entity) *entity.Entity {
		m.pause = 0
		b.Hurt(z, Source{Type: b.Damage(kind).Type, By: who}, 0.5)
		return b.AttackerOf(z)
	}
	if by(mobAttack, nil) != nil || by("minecraft:magic", pig) != nil {
		t.Error("nobody has attacked it yet")
	}
	b.pass(6)
	equal(t, "target of a zombie that is not angry", m.mind.target, 0)
	by(mobAttack, pig)
	b.Hurt(z, Source{Type: b.Damage("minecraft:magic").Type, By: p.Entity}, 1)
	b.pass(2)
	equal(t, "target of a zombie that a pig has just hurt", m.mind.target, pig.ID)
	m.mind.target = 0
	equal(t, "a player", by(playerAttack, p.Entity), p.Entity)
	equal(t, "another mob after that", by(mobAttack, pig), pig)
	equal(t, "damage without anger", by("minecraft:magic", p.Entity), pig)
	equal(t, "damage by nobody", by("minecraft:cactus", nil), pig)
	if err := b.Rewrite(z, b.Save(z)); err != nil {
		t.Fatal(err)
	}
	b.pass(100)
	equal(t, "after 5 seconds", b.AttackerOf(z), pig)
	b.pass(1)
	if b.AttackerOf(z) != nil {
		t.Error("it does not forget")
	}
	m = z.Logic.(*Mob)
	equal(t, "itself", by(mobAttack, z), z)
	by(mobAttack, pig)
	away := Place{Level: b.addLevel("minecraft:the_nether", 1), Pos: geom.Vec3{Y: 70}}
	pig = b.Move(pig, away)
	equal(t, "somebody in another dimension", b.AttackerOf(z), pig)
	z = b.Move(z, away)
	equal(t, "in another dimension itself", b.AttackerOf(z), pig)
	bodyOf(pig).DeadFor = 1
	if b.AttackerOf(z) != nil {
		t.Error("it knows somebody who is falling over")
	}
	bodyOf(pig).DeadFor = 0
	if b.exit(pig, entity.Killed); b.AttackerOf(z) != nil {
		t.Error("it knows somebody who is gone")
	}
}

// jealous hears of targets and refuses those it does not like.
type jealous struct {
	Quiet
	heard []string
	spare entity.ID
	other *entity.Entity
}

func (x *jealous) Targeting(_ *entity.Entity, to **entity.Entity, why Aim) bool {
	x.heard = append(x.heard, string(why))
	if *to != nil && x.other != nil {
		*to = x.other
	}
	return *to == nil || (*to).ID != x.spare
}

func TestTargetsAreAskedFor(t *testing.T) {
	x := &jealous{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	p, _ := b.join("Anna", 6.5, 64, 0.5)
	q, _ := b.join("Bela", 0.5, 64, 7.5)
	z, m := b.put("zombie", 0.5, 64, 0.5)
	m.Stays = true
	b.until("a target", 200, func() bool { return m.mind.target == p.ID })
	b.Hurt(z, Source{Type: b.Damage(playerAttack).Type, By: q.Entity}, 1)
	b.pass(3)
	equal(t, "target after a hit", m.mind.target, q.ID)
	equal(t, "heard", strings.Join(x.heard, " "), "CLOSEST_PLAYER TARGET_ATTACKED_ENTITY")
	b.SetMode(q, Creative)
	x.heard, x.spare = nil, p.ID
	b.pass(200)
	equal(t, "target that somebody protects", m.mind.target, 0)
	equal(t, "first news", x.heard[0], "TARGET_INVALID")

	cow, _ := b.put("cow", 0.5, 64, 3.5)
	x.other = cow
	b.until("another target", 200, func() bool { return m.mind.target == cow.ID })
	x.other = nil
	equal(t, "takes a target", b.SetTarget(z, nil, AimByPlugin), true)
	equal(t, "target", TargetOf(z), 0)
	equal(t, "a cow that hunts", b.SetTarget(cow, q.Entity, AimByPlugin), false)
}

// TestChasersLookForNewWays: on the official server one tick in twenty does so for a victim that stands still. Beings chase in every second tick.
func TestChasersLookForNewWays(t *testing.T) {
	b := newMeadow(t, nil)
	e, m := b.put("zombie", 0.5, 64, 0.5)
	o, _ := b.put("cow", 8.5, 64, 0.5)
	e.Body.OnGround = true
	const many = 4000
	anew := 0
	for range many {
		th := b.shoreThought(e)
		th.w.turns, m.mind.pursuit = 1, pursuit{}
		if th.chase(o, 1, 0); th.looked {
			anew++
		}
	}
	share(t, "new ways", anew, many, 0.1)
}

// TestHuntersSeeTheirVictims: nobody of the official server begins to hunt through a wall.
func TestHuntersSeeTheirVictims(t *testing.T) {
	inEveryPack(t, testSky{darkness: night}, func(t *testing.T, b *lab) {
		b.rules.difficulty = hard
		for _, x := range [][2]string{
			{"zombie", "villager"}, {"zombie", "iron_golem"}, {"skeleton", "iron_golem"}, {"spider", "iron_golem"}, {"enderman", "endermite"}, {"wither_skeleton", "piglin"},
			{"vindicator", "villager"}, {"evoker", "villager"}, {"pillager", "iron_golem"}, {"ravager", "villager"},
		} {
			for _, wall := range []string{"stone", "air"} {
				b.place(3, 64, -20, 3, 72, 20, wall)
				e, m := b.put(x[0], 0.5, 64, 0.5)
				o, n := b.put(x[1], 6.5, 64, 0.5)
				n.Still = true
				hunts := false
				for range 200 {
					b.setPlace(e, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, geom.Rot{})
					if b.pass(1); m.mind.target == o.ID {
						hunts = true
						break
					}
				}
				equal(t, x[0]+" hunts "+x[1]+" behind "+wall, hunts, wall == "air")
				b.exit(e, entity.Discarded)
				b.exit(o, entity.Discarded)
			}
		}
	})
}

// Hunters look as far up and down as to the sides.
func TestHuntersLookUp(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	b.join("Anna", 40.5, 64, 0.5)
	for hunter, victim := range map[string]string{"zombie": "villager", "husk": "villager", "drowned": "villager", "iron_golem": "zombie", "wolf": "sheep"} {
		e, m := b.put(hunter, 0.5, 64, 0.5)
		o, x := b.put(victim, 2.5, 78, 0.5)
		x.Still, o.Body.Pos.Y = true, 78
		b.until(hunter+" sees "+victim, 600, func() bool { return m.mind.target == o.ID })
		b.exit(e, entity.Discarded)
		b.exit(o, entity.Discarded)
	}
}

// The official 1.21.11 and 26.4.1 take exactly this from whoever stands beside the victim, here with a netherite sword.
func TestSweepsCarryEnchantments(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b, _ := newSpellLab(t, version)
			p, _ := b.join("Anna", 0.5, 64, 2.5)
			b.Look(p.Entity, geom.Rot{Yaw: 180})
			for _, x := range []struct {
				victim, neighbour string
				spells            map[string]int32
				first, second     float32
				burns             bool
			}{
				{"cow", "cow", nil, 8, 1, false}, {"cow", "cow", map[string]int32{"sharpness": 5}, 11, 4, false}, {"cow", "cow", map[string]int32{"sweeping_edge": 3}, 8, 7, false},
				{"cow", "cow", map[string]int32{"sharpness": 5, "sweeping_edge": 3}, 11, 10, false}, {"cow", "husk", map[string]int32{"smite": 5, "sweeping_edge": 3}, 8, 19.5, false},
				{"husk", "cow", map[string]int32{"smite": 5, "sweeping_edge": 3}, 20.5, 7, false}, {"cow", "cow", map[string]int32{"fire_aspect": 2}, 8, 1, true},
			} {
				p.Inventory.Set(p.Held, b.spelledWith("netherite_sword", x.spells))
				b.pass(1)
				var list [2]*Mob
				var who [2]*entity.Entity
				for i, kind := range [...]string{x.victim, x.neighbour} {
					e, m := b.put(kind, 0.5+float64(i), 64, 0.5)
					m.Still = true
					m.SetBase(b.known.maxHealth, 100)
					m.SetBase(b.data.ID("minecraft:attribute", "minecraft:armor"), 0)
					m.Health = 100
					list[i], who[i] = m, e
				}
				p.swung = 100
				b.quiet()
				equal(t, "attacks", b.Attack(p, who[0]), true)
				hearts := 0
				for _, m := range b.audience.near {
					if x, ok := m.(*out.Particles); ok && x.Type == b.data.ID(particleTypes, "minecraft:damage_indicator") {
						hearts++
					}
				}
				equal(t, "beings with hearts", hearts, 1)
				about := fmt.Sprint(x.victim, " beside ", x.neighbour, " with ", x.spells)
				near(t, about+": the victim loses", float64(100-list[0].Health), float64(x.first))
				near(t, about+": its neighbour loses", float64(100-list[1].Health), float64(x.second))
				equal(t, about+": the neighbour burns", list[1].Fire > 100, x.burns)
				for _, e := range who {
					b.exit(e, entity.Discarded)
				}
			}
		})
	}
}

// Nobody strikes back at who hits it in its very first tick.
func TestNewbornsDoNotStrikeBack(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 4.5, 64, 0.5)
	for _, name := range []string{"wolf", "polar_bear", "zombified_piglin", "iron_golem", "llama", "bee"} {
		for age := range 2 {
			e := b.Spawn(b.level, b.Types.ID(key.MC(name)), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Summoned)
			b.pass(age)
			b.Hurt(e, b.seaBlow(p.Entity), 1)
			aims := false
			for range 20 {
				p.Health = 20
				b.pass(1)
				aims = aims || e.Logic.(*Mob).mind.target == p.ID
			}
			equal(t, fmt.Sprintf("%s hit after %d ticks: strikes back", name, age), aims, age > 0)
			b.exit(e, entity.Discarded)
		}
	}
}
