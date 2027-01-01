package entities

import (
	"fmt"
	"math"
	"slices"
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

// rocketOf returns a rocket with some stars.
func (b *lab) rocketOf(flight int8, stars int) item.Stack {
	list := nbt.NewList(nbt.CompoundKind)
	for range stars {
		list.Append(nbt.NewCompound().Put("shape", "star").Put("colors", []int32{255}))
	}
	c := nbt.NewCompound().Put("flight_duration", flight)
	if stars > 0 {
		c.Put("explosions", list)
	}
	return b.withPart(b.stack("firework_rocket", 1), rocketPart, c)
}

// bursts notes the rockets that explode and the players who are pulled along.
type bursts struct {
	Quiet
	bangs, pulls int
	refuses      bool
	keeps        bool
}

func (l *bursts) Blasting(*entity.Entity) bool { l.bangs++; return !l.refuses }
func (l *bursts) Boosting(_ *Player, _ *entity.Entity, _ item.Stack, _ bool, uses *bool) bool {
	l.pulls++
	*uses = !l.keeps
	return !l.refuses
}

func TestRocketsRise(t *testing.T) {
	heard := &bursts{}
	b := newMeadow(t, func(e *Env) { e.Listener = heard })
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	p.Inventory.Set(p.Held, b.rocketOf(1, 0).WithCount(2))
	equal(t, "starts", b.UseOn(p, false, geom.BlockPos{X: 4, Y: 63, Z: 4}, geom.Up, [3]float32{0.5, 1, 0.5}), true)
	equal(t, "rockets left", p.Inventory.Get(p.Held).Count, 1)
	e := b.of("firework_rocket")[0]
	near(t, "height at the start", e.Body.Pos.Y, 64.15)
	equal(t, "clients hear that nobody aimed it", e.Meta[b.Types.Slot(rocketClass, "DATA_SHOT_AT_ANGLE")], any(nil))
	b.pass(10)
	if list := b.soundsOf("entity.firework_rocket.launch"); len(list) != 1 || list[0].Source != sourceAmbient {
		t.Errorf("starts with the sounds %+v", list)
	}
	if e.Body.Pos.Y < 66 || math.Hypot(e.Body.Pos.X-4.5, e.Body.Pos.Z-4.5) > 1 {
		t.Errorf("after ten ticks it is at %v", e.Body.Pos)
	}
	again, err := b.Load(b.Save(e))
	if err != nil {
		t.Fatal(err)
	}
	was, now := e.Logic.(*Projectile), again.Logic.(*Projectile)
	equal(t, "saved life", [3]any{now.rocket.life, now.rocket.lasts, now.Item.Item}, [3]any{was.rocket.life, was.rocket.lasts, was.Item.Item})
	ticks := b.until("it explodes", 60, func() bool { return !alive(e) })
	if ticks += 10; ticks < 20 || ticks > 32 {
		t.Errorf("it flew for %d ticks", ticks)
	}
	equal(t, "explosions", heard.bangs, 1)
	if m, ok := last[*out.EntityStatus](b.audience.watchers); !ok || m.Code != b.known.fireworks {
		t.Errorf("clients hear of %+v", m)
	}
}

// Measured with rockets of commands, in all versions alike.
func TestRocketsGlideAndDrift(t *testing.T) {
	type box struct {
		x0, y0, z0, x1, y1, z1 int32
		name                   string
	}
	wall, roof := box{2, 64, -4, 2, 70, 4, "stone"}, box{-4, 67, -4, 4, 67, 4, "stone"}
	flow := []box{{-4, 64, -1, 4, 70, -1, "stone"}, {-4, 64, 1, 4, 70, 1, "stone"}}
	for i := range int32(7) {
		flow = append(flow, box{i - 3, 64, 0, i - 3, 70, 0, fmt.Sprintf("water[level=%d]", i+1)})
	}
	low, air := geom.Vec3{X: 0.5, Y: 64.5, Z: 0.5}, []box{{2, 64, -4, 2, 70, 4, "air"}}
	for _, c := range []struct {
		name      string
		build     []box
		later     []box // after ten ticks
		at, way   geom.Vec3
		aimed     int8
		stars     int
		ticks     int
		bang      bool
		to, speed geom.Vec3
	}{
		{"along a wall", []box{wall}, nil, low, geom.Vec3{X: 0.3, Y: 0.05, Z: 0.2}, 1, 0, 15, false, geom.Vec3{X: 1.375, Y: 0.75, Z: 3}, geom.Vec3{X: 0.3, Y: 0.05, Z: 0.2}},
		{"past the end of a wall", []box{wall}, nil, low, geom.Vec3{X: 0.3, Y: 0.05, Z: 0.2}, 1, 0, 30, false, geom.Vec3{X: 3.175, Y: 1.5, Z: 6}, geom.Vec3{X: 0.3, Y: 0.05, Z: 0.2}},
		{"once a wall is gone", []box{wall}, air, geom.Vec3{X: 0.5, Y: 65.5, Z: 0.5}, geom.Vec3{X: 0.5, Z: 0.1}, 1, 0, 11, false, geom.Vec3{X: 1.875, Z: 1.1}, geom.Vec3{X: 0.5, Z: 0.1}},
		{"no faster at a wall", []box{wall}, nil, geom.Vec3{X: 1.8, Y: 64.5, Z: 0.5}, geom.Vec3{X: 0.02, Y: 0.05, Z: 0.01}, 0, 0, 10, false, geom.Vec3{X: 0.075, Y: 2.7, Z: 0.14639}, geom.Vec3{X: 0.030417, Y: 0.45, Z: 0.015209}},
		{"faster below a roof", []box{roof}, nil, low, geom.Vec3{X: 0.01, Y: 0.05, Z: 0.02}, 0, 0, 15, false, geom.Vec3{X: 0.54717, Y: 2.25, Z: 1.0943}, geom.Vec3{X: 0.081371, Y: 0.65, Z: 0.16274}},
		{"with a star", []box{roof}, nil, low, geom.Vec3{X: 0.01, Y: 0.05, Z: 0.02}, 0, 1, 10, true, geom.Vec3{}, geom.Vec3{}},
		{"with flowing water", flow, nil, geom.Vec3{X: -0.5, Y: 64.1, Z: 0.5}, geom.Vec3{Y: 0.05}, 1, 0, 15, false, geom.Vec3{X: 1.68, Y: 0.75}, geom.Vec3{X: 0.21, Y: 0.05}},
		{"in a web", []box{{-1, 65, -1, 1, 67, 1, "cobweb"}}, nil, geom.Vec3{X: 0.5, Y: 64.1, Z: 0.5}, geom.Vec3{Y: 0.05}, 0, 0, 15, false, geom.Vec3{Y: 1.085}, geom.Vec3{Y: 0.65}},
	} {
		t.Run(c.name, func(t *testing.T) {
			everyVersion(t, func(t *testing.T, b *lab) {
				fill := func(list []box) {
					for _, x := range list {
						b.blocks.Fill(x.x0, x.y0, x.z0, x.x1, x.y1, x.z1, x.name)
					}
				}
				fill(c.build)
				e := b.load(t, "firework_rocket", c.at, "Motion", doubles(c.way), "LifeTime", int32(60), "ShotAtAngle", c.aimed, savedRocket, b.env.Items.Encode(b.rocketOf(1, c.stars)))
				for i := 1; i <= c.ticks && alive(e); i++ {
					if b.pass(1); i == 10 {
						fill(c.later)
					}
				}
				if equal(t, "has exploded", !alive(e), c.bang); c.bang {
					return
				}
				got, want := [2]geom.Vec3{minus(e.Body.Pos, c.at), e.Body.Vel}, [2]geom.Vec3{c.to, c.speed}
				for i, what := range []string{"way", "speed"} {
					near(t, what+" x", got[i].X, want[i].X)
					near(t, what+" y", got[i].Y, want[i].Y)
					near(t, what+" z", got[i].Z, want[i].Z)
				}
			})
		})
	}
}

// Measured: blocks on the way of a rocket notice it, and fire and snow change it.
func TestRocketsPassBlocks(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		feels := &pressing{}
		b.SetFeeling(feels)
		b.blocks.Put(1, 64, 0, "fire")
		e := b.alight(t, "firework_rocket", geom.Vec3{X: 0.5, Y: 64.3, Z: 0.5}, geom.Vec3{X: 0.3}, 0)
		equal(t, "fire", fmt.Sprint(b.fires(e, 8)), "[0 160 160 160 160 160 159 158]")
		if !slices.ContainsFunc(feels.at, func(p geom.BlockPos) bool { return p.X == 1 && p.Y == 64 }) {
			t.Errorf("blocks notice it at %v", feels.at)
		}
		b.blocks.Put(1, 64, 4, "powder_snow")
		equal(t, "fire in snow", b.fires(b.alight(t, "firework_rocket", geom.Vec3{X: 0.5, Y: 64.3, Z: 4.5}, geom.Vec3{X: 0.3}, 2000), 2)[1], 0)
		equal(t, "the snow", string(b.blockAt(1, 64, 4)), "minecraft:air")
	})
}

func TestRocketsHurt(t *testing.T) {
	b := newMeadow(t, nil)
	near, m := b.put("cow", 0.5, 64, 0.5)
	hidden, n := b.put("cow", 4.5, 64, 0.5)
	m.Still, n.Still = true, true
	b.blocks.Fill(3, 64, -1, 3, 67, 2, "stone")
	e := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:firework_rocket"), Item: b.rocketOf(0, 2), At: geom.Vec3{X: 0.5, Y: 66.5, Z: 0.5}, Way: geom.Vec3{Y: -1}, Force: 0.1})
	b.until("it explodes", 40, func() bool { return !alive(e) })
	if LivingOf(near).Health > 5 || LivingOf(hidden).Health != 10 {
		t.Errorf("health %v below the rocket, %v behind a wall", LivingOf(near).Health, LivingOf(hidden).Health)
	}
}

func TestRocketsPullGliders(t *testing.T) {
	heard := &bursts{keeps: true}
	b := newMeadow(t, func(e *Env) { e.Listener = heard })
	p, _ := b.join("Anna", 0.5, 100, 2.5)
	p.Body.OnGround, p.Next.OnGround = false, false
	p.Inventory.Set(p.Held, b.rocketOf(1, 0).WithCount(3))
	equal(t, "without wings", b.UseItem(p, false), false)
	p.Inventory.Set(inventorySlots[Chest], b.stack("elytra", 1))
	p.wear(b.Entities)
	if !b.SetGliding(p, true) {
		t.Fatal("does not glide")
	}
	equal(t, "boost", b.UseItem(p, false), true)
	equal(t, "a plugin keeps the rocket", p.Inventory.Get(p.Held).Count, 3)
	heard.keeps = false
	b.UseItem(p, false)
	equal(t, "rockets", p.Inventory.Get(p.Held).Count, 2)
	heard.refuses = true
	equal(t, "a refused boost", b.UseItem(p, false), false)
	equal(t, "rockets after it", p.Inventory.Get(p.Held).Count, 2)
	list := b.of("firework_rocket")
	if len(list) != 2 || list[0].Meta[b.Types.Slot(rocketClass, "DATA_ATTACHED_TO_TARGET")] != int32(p.ID) {
		t.Fatalf("%d rockets fly", len(list))
	}
	if err := b.Rewrite(list[0], b.Save(list[0]).Put("Life", int32(3))); err != nil {
		t.Fatal(err)
	}
	b.Walk(p, geom.Vec3{X: 5.5, Y: 100, Z: 2.5}, false)
	b.pass(2)
	near(t, "the rocket follows", list[0].Body.Pos.X, 5.5)
	b.until("they are gone", 60, func() bool { return len(b.of("firework_rocket")) == 0 })
	equal(t, "health", p.Health, float32(20))
}

func TestRocketsBreakLeads(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 100, 2.5)
		q, _ := b.join("Bela", 2.5, 64, 2.5)
		p.Body.OnGround, p.Next.OnGround = false, false
		mine, m := b.put("cow", 0.5, 99, 0.5)
		other, n := b.put("cow", 2.5, 64, 0.5)
		m.Still, n.Still = true, true
		b.Lead(mine, p.Entity)
		b.Lead(other, q.Entity)
		p.Inventory.Set(p.Held, b.rocketOf(1, 0))
		p.Inventory.Set(inventorySlots[Chest], b.stack("elytra", 1))
		p.wear(b.Entities)
		b.SetGliding(p, true)
		equal(t, "leads before", [2]bool{b.HolderOf(mine) != nil, b.HolderOf(other) != nil}, [2]bool{true, true})
		equal(t, "boost", b.UseItem(p, false), true)
		equal(t, "leads after it", [2]bool{b.HolderOf(mine) != nil, b.HolderOf(other) != nil}, [2]bool{false, true})
		equal(t, "leads on the ground", b.dropped()["minecraft:lead"], 1)
		equal(t, "sounds", len(b.soundsOf("item.lead.break")), 1)
	})
}

func TestCrossbowsShootRockets(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "crossbow", 1)
	equal(t, "without anything to shoot", b.UseItem(p, false), false)
	p.Inventory.Set(inventorySlots[OffHand], b.rocketOf(1, 1))
	equal(t, "draws", b.UseItem(p, false), true)
	b.pass(26)
	b.Release(p)
	equal(t, "rockets left", p.Inventory.Get(inventorySlots[OffHand]).Count, 0)
	b.UseItem(p, false)
	list := b.of("firework_rocket")
	if len(list) != 1 || !list[0].Logic.(*Projectile).rocket.aimed {
		t.Fatalf("%d rockets fly", len(list))
	}
	slot := b.Types.Slot(rocketClass, "DATA_SHOT_AT_ANGLE")
	equal(t, "clients hear that it was aimed", list[0].Meta[slot], any(true))
	b.pass(3)
	if at := list[0].Body.Pos; at.Z < 4 || math.Abs(at.Y-65.52) > 0.3 {
		t.Errorf("the rocket is at %v", at)
	}
}

func TestFireballs(t *testing.T) {
	blasts := &testBlasts{}
	b := newMeadow(t, func(e *Env) { e.Blasts = blasts })
	cow, m := b.put("cow", 0.5, 64, 8.5)
	m.Still = true
	shoot := func(name string, at, way geom.Vec3) *entity.Entity {
		return b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(name)), At: at, Way: way, Force: 1})
	}
	ball := shoot("small_fireball", geom.Vec3{X: 0.5, Y: 65, Z: 0.5}, geom.Vec3{Z: 1})
	b.pass(1)
	first := ball.Body.Vel.Z
	b.pass(1)
	if ball.Body.Vel.Z <= first {
		t.Errorf("it does not get faster: %v, %v", first, ball.Body.Vel.Z)
	}
	b.until("it hits", 20, func() bool { return !alive(ball) })
	equal(t, "the cow", [2]any{m.Health, m.Fire > 0}, [2]any{float32(5), true})
	big := shoot("fireball", geom.Vec3{X: 5.5, Y: 65, Z: 0.5}, geom.Vec3{Z: 1})
	c := b.Save(big)
	power, _ := c.Int32("ExplosionPower")
	push, _ := c.Float64("acceleration_power")
	equal(t, "saved", [2]any{power, push}, [2]any{int32(1), 0.1})
	if err := b.Rewrite(big, c.Put("yield", float32(3)).Put("incendiary", int8(0))); err != nil {
		t.Fatal(err)
	}
	p, _ := b.join("Anna", 5.5, 64, 4.5)
	b.Look(p.Entity, geom.Rot{Yaw: 180})
	b.until("it comes", 20, func() bool { return big.Body.Pos.Z > 2 })
	equal(t, "goes back", b.Attack(p, big), true)
	b.blocks.Fill(3, 64, -6, 8, 68, -6, "stone")
	b.until("it explodes", 40, func() bool { return !alive(big) })
	equal(t, "power", [2]float32{float32(len(blasts.list)), blasts.list[0]}, [2]float32{1, 3})
	equal(t, "the player", p.Health, float32(20))
	_ = cow
}

type fireFeels struct {
	bobberFeels
	fires int
}

func (x *fireFeels) Kindle(*tick.Level, geom.BlockPos, *entity.Entity) { x.fires++ }

// TestWhoseFireballsKindle: the rule only binds those of mobs, as long as these are there.
func TestWhoseFireballsKindle(t *testing.T) {
	for _, off := range []bool{false, true} {
		for name, fires := range map[string]bool{"nobody": true, "player": true, "cow": !off, "a cow that is gone": true} {
			b := newMeadow(t, nil)
			feels := &fireFeels{}
			b.SetFeeling(feels)
			b.rules.off["minecraft:mob_griefing"] = off
			shot := Shot{Kind: b.Types.ID("minecraft:small_fireball"), At: geom.Vec3{X: 0.5, Y: 66, Z: 0.5}, Way: geom.Vec3{Y: -1}, Force: 1}
			switch name {
			case "nobody":
			case "player":
				p, _ := b.join("Anna", 5.5, 64, 0.5)
				shot.By = p.Entity
			default:
				shot.By = b.cow(5.5, 64, 0.5)
			}
			ball := b.Shoot(b.level, shot)
			if name == "a cow that is gone" {
				b.exit(shot.By, entity.Discarded)
			}
			b.until("it lands", 20, func() bool { return !alive(ball) })
			if feels.fires == 1 != fires {
				t.Errorf("with the rule off (%t) the fireball of %s lights %d fires", off, name, feels.fires)
			}
		}
	}
}

func TestDispensersShootEverything(t *testing.T) {
	b := newMeadow(t, nil)
	how := &registry.Dispense{Power: 1, Uncertainty: 1, Scale: 1}
	for name, kind := range map[string]string{"fire_charge": "small_fireball", "wind_charge": "wind_charge", "firework_rocket": "firework_rocket", "snowball": "snowball"} {
		left, ok := b.Dispense("shoot_projectile", Dispenser{Level: b.level, At: geom.BlockPos{Y: 70}, Way: geom.South, Item: b.stack(name, 2), How: how})
		if !ok || left.Count != 1 || len(b.of(kind)) != 1 {
			t.Errorf("a dispenser with %s: %v, %d left, %d fly", name, ok, left.Count, len(b.of(kind)))
		}
	}
	b.pass(200)
	for _, kind := range []string{"small_fireball", "firework_rocket", "snowball"} {
		if n := len(b.of(kind)); n != 0 && kind != "small_fireball" {
			t.Errorf("%d of %s still fly", n, kind)
		}
	}
}
