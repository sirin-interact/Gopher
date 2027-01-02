package entities

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestBows(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "bow", 1)
	equal(t, "without arrows", b.ShootBow(p, false, 30), false)
	p.Inventory.Set(12, b.stack("arrow", 2))
	equal(t, "barely drawn", b.ShootBow(p, false, 1), false)
	b.Look(p.Entity, geom.Rot{Yaw: 0, Pitch: 5})
	cow, m := b.put("cow", 0.5, 64, 6.5)
	m.Still = true
	equal(t, "shoots", b.ShootBow(p, false, 30), true)
	equal(t, "arrows that are left", p.Inventory.Get(12).Count, 1)
	b.until("the arrow hits the cow", 20, func() bool { return m.Health < 10 })
	if len(b.of("arrow")) != 0 || m.Health > 4 && !m.Dead() {
		t.Errorf("%v health after a full shot, arrows %d", m.Health, len(b.of("arrow")))
	}
	equal(t, "who did it", m.attacker, p.ID)
	b.exit(cow, entity.Discarded)
	b.ShootBow(p, false, 20)
	b.until("the arrow is stuck", 100, func() bool { return b.of("arrow")[0].Logic.(*Projectile).stuck })
	arrow := b.of("arrow")[0]
	equal(t, "shown", arrow.Meta[b.known.inGround], any(true))
	equal(t, "arrows that are left", p.Inventory.Get(12).Count, 0)
	b.pass(10)
	b.Move(p.Entity, Place{Level: b.level, Pos: arrow.Body.Pos})
	b.pass(1)
	equal(t, "picks it up", [2]any{alive(arrow), p.Inventory.Get(1).Count + p.Inventory.Get(0).Count}, [2]any{false, int32(2)})
}

// Measured with real bows in all versions.
func TestBowsWithMultishot(t *testing.T) {
	for _, v := range versions {
		t.Run(v, func(t *testing.T) {
			b, _ := newSpellLab(t, v)
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			// shoots returns to which side the arrows of a bow fly, in degrees, and who may pick them up.
			shoots := func(bow item.Stack) string {
				p.Inventory.Set(p.Held, bow)
				p.Inventory.Set(12, b.stack("arrow", 3))
				equal(t, "shoots", b.ShootBow(p, false, 30), true)
				var list []string
				for _, e := range b.of("arrow") {
					v := e.Body.Vel
					turn := math.Round(math.Atan2(v.X, v.Z)*18/math.Pi) * 10
					list = append(list, fmt.Sprint(turn+0, " ", e.Logic.(*Projectile).Pickup, " ", e.Logic.(*Projectile).Crit))
					b.exit(e, entity.Discarded)
				}
				return fmt.Sprint(strings.Join(list, ", "), "; arrows ", p.Inventory.Get(12).Count, ", wear ", b.env.Items.Damage(p.Inventory.Get(p.Held)))
			}
			equal(t, "a bow", shoots(b.stack("bow", 1)), "0 1 true; arrows 2, wear 1")
			three := b.spelled("bow", "multishot", 1)
			equal(t, "level 1", shoots(three), "0 1 true, 10 2 true, -10 2 true; arrows 2, wear 3")
			equal(t, "level 2", shoots(b.spelled("bow", "multishot", 2)), "0 1 true, 10 2 true, -10 2 true, 20 2 true, -20 2 true; arrows 2, wear 5")
			equal(t, "sounds", len(b.soundsOf("entity.arrow.shoot")), 3)
			old := b.env.Items.With(three, b.data.ID(components, "minecraft:damage"), b.env.Items.MaxDamage(three)-2)
			equal(t, "nearly broken", shoots(old), "0 1 true, 10 2 true; arrows 2, wear 0")
			equal(t, "the bow", p.Inventory.Get(p.Held).Count, 0)
			p.Abilities.Instabuild = true
			equal(t, "in creative", shoots(three), "0 2 true, 10 2 true, -10 2 true; arrows 3, wear 0")
		})
	}
}

// objector refuses some of the arrows of a bow, in the order in which they fly, and counts them.
type objector struct {
	Quiet
	refuses []int
	asked   int
	does    func()
}

func (x *objector) Bending(_, _ *entity.Entity, _ *BowShot) bool {
	if x.asked++; x.does != nil {
		x.does()
	}
	return !slices.Contains(x.refuses, x.asked)
}

func TestListenersRefuseArrowsOfAVolley(t *testing.T) {
	b, _ := newSpellLab(t, versions[len(versions)-1])
	x := &objector{}
	b.env.Listener = x
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	for _, c := range []struct {
		name                string
		refuses             []int
		does                func()
		asked, flew, arrows int32
		wear                int32
	}{
		{name: "nobody objects", asked: 3, flew: 3, arrows: 2, wear: 3},
		{name: "the one in the middle", refuses: []int{1}, asked: 1, arrows: 3},
		{name: "one at the side", refuses: []int{2}, asked: 3, flew: 2, arrows: 2, wear: 2},
		{name: "the bow is taken away", does: func() { p.Inventory.Set(p.Held, item.Stack{}) }, asked: 3, flew: 3, arrows: 2},
		{name: "the player dies", does: func() { p.Health = 0 }, asked: 1, arrows: 3},
	} {
		p.Inventory.Set(p.Held, b.spelled("bow", "multishot", 1))
		p.Inventory.Set(12, b.stack("arrow", 3))
		x.refuses, x.does, x.asked = c.refuses, c.does, 0
		equal(t, c.name+": shoots", b.ShootBow(p, false, 30), c.flew > 0)
		flew := b.of("arrow")
		got := [4]int32{int32(x.asked), int32(len(flew)), p.Inventory.Get(12).Count, b.env.Items.Damage(p.Inventory.Get(p.Held))}
		equal(t, c.name+": asked, arrows that fly, arrows left, wear", got, [4]int32{c.asked, c.flew, c.arrows, c.wear})
		for _, e := range flew {
			b.exit(e, entity.Discarded)
		}
	}
}

// Blocks such as pointed dripstone break only when a trident is fast, so they have to see its speed before the block stopped it.
func TestBlocksSeeHowFastTheyAreHit(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		feels := &bobberFeels{asks: registry.None}
		b.SetFeeling(feels)
		b.blocks.Fill(3, 64, -1, 3, 66, 1, "stone")
		e := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:trident"), At: geom.Vec3{X: 0.5, Y: 65.5, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 1})
		b.until("it hits the wall", 10, func() bool { return len(feels.at) > 0 })
		if v := feels.speed.X; v < 0.9 || v > 1.1 || e.Body.Vel != (geom.Vec3{}) {
			t.Errorf("it came with %v and goes on with %v", v, e.Body.Vel)
		}
	})
}

// Measured with real bows, tridents and snowballs, with the shots of a skeleton and with shots of nobody, in front of pots.
func TestWhoseShotsBreakPots(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		strict, mobs := b.data.Version.Data >= version263, b.data.Version.Data != version263
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		skeleton, _ := b.put("skeleton", 20.5, 64, 0.5)
		world := Survival
		b.env.NewMode = func() Mode { return world }
		shot := func(kind string, by *entity.Entity) *entity.Entity {
			return b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(kind)), At: geom.Vec3{X: 0.5, Y: 70, Z: 8.5}, Way: geom.Vec3{X: 1}, Force: 1, By: by, Item: b.stack("arrow", 1)})
		}
		for _, c := range []struct {
			kind        string
			by          *entity.Entity
			mode, world Mode
			may, want   bool
		}{
			{"arrow", p.Entity, Survival, Survival, false, true}, {"arrow", p.Entity, Creative, Adventure, false, true},
			{"arrow", p.Entity, Adventure, Survival, false, !strict}, {"arrow", p.Entity, Adventure, Survival, true, true},
			{"trident", p.Entity, Adventure, Survival, true, true}, {"snowball", p.Entity, Adventure, Survival, true, !strict},
			{"arrow", nil, Survival, Survival, false, true}, {"arrow", nil, Survival, Adventure, true, !strict},
			{"arrow", skeleton, Survival, Adventure, false, mobs},
		} {
			p.Mode, world = c.mode, c.world
			e := shot(c.kind, c.by)
			if got := b.Smashes(e, func(item.Stack) bool { return c.may }); got != c.want {
				t.Errorf("%s in mode %d and a world with %d, can_break %v: %v", c.kind, c.mode, c.world, c.may, got)
			}
			b.Erase(e, Erased)
		}
		b.rules.off["minecraft:mob_griefing"] = true
		if e := shot("arrow", skeleton); b.Smashes(e, func(item.Stack) bool { return true }) {
			t.Error("a skeleton breaks things although mobs may not")
		}
	})
}

// Whatever has shot an arrow, its player hears whom it has killed.
func TestArrowsTellWhomTheyKill(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	var told []feat.Feat
	b.env.Feats = func(by *entity.Entity, f feat.Feat) {
		if by == p.Entity && f.Kind == "minecraft:killed_by_arrow" {
			told = append(told, f)
		}
	}
	for i, weapon := range []item.Stack{b.stack("bow", 1), {}} {
		cow, m := b.put("cow", 0.5, 64, 6.5)
		m.Still, m.Health = true, 1
		b.Shoot(b.level, Shot{Kind: b.known.arrow, By: p.Entity, Weapon: weapon, At: geom.Vec3{X: 0.5, Y: 64.8, Z: 2}, Way: geom.Vec3{Z: 1}, Force: 2})
		b.until("the cow dies", 20, m.Dead)
		if len(told) != i+1 || len(told[i].Victims) != 1 || told[i].Victims[0] != cow || *told[i].Number != 1 {
			t.Fatalf("shot %d: told %+v", i, told)
		}
		b.exit(cow, entity.Killed)
	}
}

func TestStuckArrows(t *testing.T) {
	b := newMeadow(t, nil)
	b.blocks.Put(5, 64, 0, "stone")
	shoot := func() *entity.Entity {
		e := b.Shoot(b.level, Shot{Kind: b.known.arrow, At: geom.Vec3{X: 0.5, Y: 64.6, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 2})
		b.pass(10)
		if !e.Logic.(*Projectile).stuck {
			t.Fatalf("the arrow is not stuck but at %v", e.Body.Pos)
		}
		return e
	}
	e := shoot()
	saved := b.Save(e)
	second, err := b.Load(saved.Clone())
	if err != nil {
		t.Fatal(err)
	}
	if again := b.Save(second); !nbt.Equal(again, saved) {
		t.Errorf("saved\n%s\nand again\n%s", nbt.Format(saved), nbt.Format(again))
	}
	at := e.Body.Pos
	b.pass(100)
	equal(t, "stays", e.Body.Pos, at)
	b.blocks.Put(5, 64, 0, "air")
	b.until("it falls down", 60, func() bool { return e.Logic.(*Projectile).stuck && e.Body.Pos.Y < 64.2 })
	b.pass(arrowLife)
	equal(t, "after a minute", alive(e), false)
	cow, m := b.put("cow", 3.5, 64, 0.5)
	m.Still, m.Invulnerable = true, true
	shot := b.Shoot(b.level, Shot{Kind: b.known.arrow, At: geom.Vec3{X: 0.5, Y: 64.6, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 2})
	b.pass(10)
	if !alive(shot) || shot.Body.Pos.X > 3.1 || !alive(cow) {
		t.Errorf("an arrow that hurts nobody is at %v", shot.Body.Pos)
	}
}

// Measured: a stuck arrow that somebody moves waits for a tick and falls, if nothing is beside its new place.
func TestMovedArrowsComeLoose(t *testing.T) {
	for _, kind := range []string{"arrow", "trident"} {
		b := newMeadow(t, nil)
		e := b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(kind)), At: geom.Vec3{X: 0.5, Y: 66, Z: 0.5}, Way: geom.Vec3{Y: -1}, Force: 1})
		x := e.Logic.(*Projectile)
		b.until("it is stuck", 20, func() bool { return x.stuck })
		b.pass(2)
		floor := e.Body.Pos.Y
		b.Move(e, Place{Level: b.level, Pos: plus(e.Body.Pos, geom.Vec3{X: 2})})
		b.pass(20)
		equal(t, "aside it stays", x.stuck && e.Body.Pos.Y == floor, true)
		b.Move(e, Place{Level: b.level, Pos: plus(e.Body.Pos, geom.Vec3{Y: 3})})
		for i, want := range []float64{3, 3, 2.95, 2.8505, 2.702} {
			b.pass(1)
			near(t, fmt.Sprint("height after ", i+1), math.Round((e.Body.Pos.Y-floor)*1e4)/1e4, want)
		}
		b.until("it is down", 40, func() bool { return x.stuck })
		near(t, "where it was", e.Body.Pos.Y, floor)
		b.pass(2)
		b.blocks.Put(2, 63, 0, "air")
		b.pass(2)
		equal(t, "without the block it waits for a tick, too", !x.stuck && e.Body.Pos.Y == floor, true)
		b.pass(1)
		equal(t, "and falls", e.Body.Pos.Y < floor, true)
		b.blocks.Put(2, 63, 0, "stone")
		b.until("it sticks again", 5, func() bool { return x.stuck })
		lid := geom.AABB{Min: geom.Vec3{X: 2, Y: 64, Z: 0}, Max: geom.Vec3{X: 3, Y: 64.5, Z: 1}}
		r := b.roomOf(e)
		r.ents.Lids = []geom.AABB{lid}
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 2.5, Y: 64.52, Z: 0.5}})
		b.pass(20)
		equal(t, "on a lid", x.stuck && e.Body.Pos.Y == 64.52, true)
		b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 2.5, Y: 65, Z: 0.5}})
		b.pass(20)
		equal(t, "falls into a lid", x.stuck && e.Body.Pos.Y > floor && e.Body.Pos.Y < 64.5, true)
		r.ents.Lids = nil
		b.pass(20)
		near(t, "when the box is shut", e.Body.Pos.Y, floor)
	}
}

func TestThrownThings(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.Look(p.Entity, geom.Rot{Yaw: 0, Pitch: -10})
	b.hold(p, "stone", 1)
	equal(t, "throws a stone", b.ThrowItem(p, false), false)
	b.hold(p, "snowball", 2)
	equal(t, "throws a snowball", b.ThrowItem(p, false), true)
	equal(t, "snowballs that are left", p.Inventory.Get(0).Count, 1)
	b.until("the snowball is gone", 100, func() bool { return len(b.of("snowball")) == 0 })
	b.hold(p, "ender_pearl", 1)
	b.ThrowItem(p, false)
	b.until("the pearl lands", 100, func() bool { return len(b.of("ender_pearl")) == 0 })
	if at := p.Body.Pos; at.Z < 8 || at.Y < 63.9 || at.Y > 66 || p.Health != 15 {
		t.Errorf("the pearl took Anna to %v with %v health", at, p.Health)
	}
	b.SetMode(p, Creative)
	b.hold(p, "egg", 1)
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: -40}})
	for range 200 {
		b.ThrowItem(p, false)
	}
	equal(t, "eggs that are left", p.Inventory.Get(0).Count, 1)
	b.until("all eggs are broken", 200, func() bool { return len(b.of("egg")) == 0 })
	if n := len(b.of("chicken")); n < 8 || n > 60 || !b.of("chicken")[0].Logic.(*Mob).Baby() {
		t.Errorf("%d chicks from 200 eggs", n)
	}
}

func TestArrowsThatPistonsPushComeLooseAtOnce(t *testing.T) {
	b := newMeadow(t, nil)
	e := b.Shoot(b.level, Shot{Kind: b.known.arrow, At: geom.Vec3{X: 0.5, Y: 66, Z: 0.5}, Way: geom.Vec3{Y: -1}, Force: 1})
	x := e.Logic.(*Projectile)
	b.until("it is stuck", 20, func() bool { return x.stuck })
	sp := b.shapes.Space(b.level.Blocks)
	sp.Beings = b.rooms[0].ents
	x.Budged(e, sp)
	equal(t, "on the floor it stays", x.stuck, true)
	e.Body.Pos.Y += 0.51
	e.Next.Pos = e.Body.Pos
	x.Budged(e, sp)
	equal(t, "pushed up it is loose", x.stuck, false)
	up := e.Body.Pos.Y
	b.pass(2)
	equal(t, "and falls without waiting", e.Body.Pos.Y < up, true)
}

func TestBurningArrows(t *testing.T) {
	b := newMeadow(t, nil)
	_, m := b.put("cow", 3.5, 64, 0.5)
	m.Still = true
	b.Shoot(b.level, Shot{Kind: b.known.arrow, At: geom.Vec3{X: 0.5, Y: 64.6, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 1, Fire: 100})
	b.pass(6)
	if m.Fire <= 0 {
		t.Error("the cow does not burn")
	}
	p, _ := b.join("Anna", 0.5, 64, 9.5)
	q, _ := b.join("Bela", 4.5, 64, 9.5)
	b.rules.off["minecraft:pvp"] = true
	b.Shoot(b.level, Shot{Kind: b.known.arrow, By: p.Entity, At: geom.Vec3{X: 0.5, Y: 65, Z: 9.5}, Way: geom.Vec3{X: 1}, Force: 2})
	b.pass(10)
	equal(t, "health without pvp", q.Health, float32(20))
	pierced := []*Mob{}
	for i := range 3 {
		_, m := b.put("cow", float64(i)*2+3.5, 64, -9.5)
		m.Still = true
		pierced = append(pierced, m)
	}
	b.Shoot(b.level, Shot{Kind: b.known.arrow, At: geom.Vec3{X: 0.5, Y: 64.8, Z: -9.5}, Way: geom.Vec3{X: 1}, Force: 2, Pierce: 1})
	b.pass(10)
	equal(t, "goes through one and hurts the next", [3]bool{pierced[0].Health < 10, pierced[1].Health < 10, pierced[2].Health < 10}, [3]bool{true, true, false})
}

// deaf is a listener that forbids what the tests here ask about.
type deaf struct{ Quiet }

func (deaf) Launching(_, _ *entity.Entity) bool           { return false }
func (deaf) Boarding(_, _ *entity.Entity) bool            { return false }
func (deaf) Priming(*entity.Entity, *float32, *bool) bool { return false }

func TestListenersForbidMore(t *testing.T) {
	blasts := &testBlasts{}
	b := newMeadow(t, func(e *Env) { e.Listener, e.Blasts = deaf{}, blasts })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "snowball", 1)
	equal(t, "throws", b.ThrowItem(p, false), false)
	equal(t, "snowballs that are left", p.Inventory.Get(0).Count, 1)
	left, ok := b.dispense("shoot_projectile", b.stack("arrow", 1))
	equal(t, "a dispenser, arrows left of two and flying", [3]any{ok, left, len(b.of("arrow"))}, [3]any{true, int32(1), 0})
	boat := b.launch("oak_boat", 0.5, 64, 3.5)
	equal(t, "gets in", b.Interact(p, boat, Touch{}), false)
	e, m := b.put("creeper", 3.5, 64, 0.5)
	m.Nature.(*Creeper).Lit = true
	b.pass(100)
	equal(t, "creeper", [2]any{alive(e), len(blasts.list)}, [2]any{true, 0})
}

func TestArrowsCrossBorders(t *testing.T) {
	b, _ := newRealLab(t, 4)
	b.place(-64, 60, -64, 63, 63, 63, "stone")
	shoot := func(x, y float64, way geom.Vec3, force float32) *entity.Entity {
		e := b.Shoot(b.level, Shot{Kind: b.known.arrow, At: geom.Vec3{X: x, Y: y, Z: 0.5}, Way: way, Force: force})
		b.pass(1)
		return e
	}
	// Through four regions, with a cow on the border between two chunks of the last one.
	cow, m := b.put("cow", 48, 64, 0.5)
	m.Still = true
	arrow := shoot(-60.5, 65.2, geom.Vec3{X: 1, Y: 0.04}, 8)
	b.until("the arrow hits", 40, func() bool { return !alive(arrow) })
	equal(t, "arrows in the cow", cow.Meta[b.known.arrows], any(int32(1)))
	if m.Health >= 10 {
		t.Error("the cow is not hurt")
	}
	// Nothing flies out of the loaded world, however fast it is.
	for _, force := range []float32{1, 50} {
		arrow = shoot(30.5, 90, geom.Vec3{X: 1, Y: 0.1}, force)
		b.pass(60)
		equal(t, "is still there", alive(arrow), true)
		if x := arrow.Body.Pos.X; x >= 64 || x < 30 || b.level.Ents.InChunk(entity.ChunkAt(arrow.Body.Pos))[0] != arrow {
			t.Errorf("an arrow with a speed of %v got to %v", force, arrow.Body.Pos)
		}
	}
}

// TestWhoIsToBlameForShots: some shots without an owner are to blame themselves, and tridents hurt as always.
func TestWhoIsToBlameForShots(t *testing.T) {
	inUndeadLabs(t, "cow", func(t *testing.T, b *lab) {
		for i, x := range []struct {
			shot         string
			hurts        float32
			alone, shown bool
		}{{"arrow", 3, true, true}, {"trident", 8, true, true}, {"small_fireball", 5, true, true}, {"snowball", 0, false, true}, {"wither_skull", 5, false, false}} {
			cow, m := b.put("cow", float64(8*i)+0.5, 64, 0.5)
			m.Still = true
			ball := b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(x.shot)), At: geom.Vec3{X: cow.Body.Pos.X, Y: 65, Z: 3}, Way: geom.Vec3{Z: -1}, Force: 1.4})
			if err := b.Rewrite(ball, b.Save(ball).Put("damage", 2.0)); err != nil {
				t.Fatal(err)
			}
			health := m.Health
			b.until("the "+x.shot+" hits", 20, func() bool { return len(b.audience.hits(cow)) > 0 })
			hit, cause, direct := b.audience.hits(cow)[0], int32(-1), int32(-1)
			if x.alone {
				cause = int32(ball.ID)
			}
			if x.shown {
				direct = int32(ball.ID)
			}
			equal(t, "the "+x.shot, [3]any{health - m.Health, hit.Cause, hit.Direct}, [3]any{x.hurts, cause, direct})
		}
	})
}

// kidnapper takes who strikes away, and remembers who was healed.
type kidnapper struct {
	Quiet
	strikes func(*Hit)
	healed  int
}

func (a *kidnapper) Hurting(_ *entity.Entity, h *Hit) bool { a.strikes(h); return true }

func (a *kidnapper) Healing(*entity.Entity, *float32, Heal) bool { a.healed++; return true }

// TestSkullsHealOnlyWhoIsThere: a plugin that hears of the blow may have taken away who shot.
func TestSkullsHealOnlyWhoIsThere(t *testing.T) {
	for _, goes := range []bool{false, true} {
		a := &kidnapper{}
		b := newPackLab(t, "26.4.1", &testSky{})
		b.env.Listener = a
		a.strikes = func(h *Hit) {
			if goes {
				b.exit(h.By, entity.Discarded)
			}
		}
		shooter, m := b.put("zombie", 0.5, 64, 9.5)
		cow, prey := b.put("cow", 0.5, 64, 0.5)
		m.Still, prey.Still, m.Health, prey.Health = true, true, 5, 1
		b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:wither_skull"), By: shooter, At: geom.Vec3{X: 0.5, Y: 65, Z: 3}, Way: geom.Vec3{Z: -1}, Force: 1.4})
		b.until("the skull kills", 20, func() bool { return LivingOf(cow).Dead() })
		equal(t, fmt.Sprintf("healed when who shot goes: %t", goes), a.healed, map[bool]int{false: 1, true: 0}[goes])
	}
}

// TestShotsBounce shoots at a cow that takes no harm, which sends the shots back with a tenth of their speed.
func TestShotsBounce(t *testing.T) {
	b := newMeadow(t, nil)
	cow, m := b.put("cow", 3.5, 64, 0.5)
	m.Still, m.Invulnerable = true, true
	for _, c := range []struct {
		kind, item string
		side       float64
	}{{"arrow", "arrow", 0.1}, {"trident", "trident", 0.01}} {
		e := b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(c.kind)), Item: b.stack(c.item, 1), At: geom.Vec3{X: 2.4, Y: 64.9, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 1})
		e.Body.Vel, e.Body.Rot = geom.Vec3{X: 1, Y: 0.05, Z: 0.1}, geom.Rot{Yaw: 84}
		b.pass(1)
		v := e.Body.Vel
		near(t, c.kind+" to the side", v.X, -c.side*0.99)
		near(t, c.kind+" to the other side", v.Z, -c.side*0.1*0.99)
		near(t, c.kind+" down", v.Y, -0.1*0.05*0.99-0.05)
		if turned := math.Abs(float64(between180(e.Body.Rot.Yaw - 84))); turned < 165 {
			t.Errorf("%s has turned by %v degrees", c.kind, turned)
		}
		b.exit(e, entity.Discarded)
	}
	equal(t, "health", LivingOf(cow).Health, 10)
}

// TestShotsTurn compares how shots turn that fly by themselves.
func TestShotsTurn(t *testing.T) {
	b := newMeadow(t, nil)
	for _, kind := range []string{"small_fireball", "fireball"} {
		e := b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(kind)), At: geom.Vec3{X: 0.5, Y: 80, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 1})
		if e == nil {
			t.Fatalf("no %s", kind)
		}
		e.Body.Vel, e.Body.Rot, e.Body.HeadYaw = geom.Vec3{X: 0.2, Y: 0.05, Z: 0.1}, geom.Rot{}, 0
		b.pass(1)
		if r := e.Body.Rot; math.Abs(float64(r.Yaw)-23.313) > 0.01 || math.Abs(float64(r.Pitch)+2.521) > 0.01 || e.Body.HeadYaw != 0 {
			t.Errorf("%s looks to %v, its head to %v", kind, r, e.Body.HeadYaw)
		}
		b.exit(e, entity.Discarded)
	}
}

// TestStillMobsKeepTheirSpeed gives one without a will of its own a speed, which it neither uses nor loses.
func TestStillMobsKeepTheirSpeed(t *testing.T) {
	b := newMeadow(t, nil)
	for _, y := range []float64{64, 70} {
		e, m := b.put("pig", 0.5, y, 0.5)
		m.Still = true
		at, v := e.Body.Pos, geom.Vec3{X: 0.3, Y: 0.2, Z: 0.1}
		e.Body.Vel = v
		b.pass(20)
		equal(t, "speed", e.Body.Vel, v)
		equal(t, "place", e.Body.Pos, at)
	}
}

// TestStillMobsArePushed puts two without a will of their own into each other: they get faster and faster, whether somebody
// listens or not, and go on with that speed once they have a will again.
func TestStillMobsArePushed(t *testing.T) {
	push := math.Sqrt(0.3) * 0.1
	for _, c := range []struct {
		wants  Frequent
		refuse bool
		pushes float64 // in 20 ticks
	}{{0, false, 20}, {Clashes, false, 20}, {Clashes, true, 0}} {
		b := newMeadow(t, nil)
		b.env.Listener = &ranger{wants: c.wants, refuse: c.refuse}
		b.Entities.hears = c.wants
		pig, m := b.put("pig", 0.5, 64, 0.5)
		cow, n := b.put("cow", 0.8, 64, 0.5)
		m.Still, n.Still = true, true
		b.pass(20)
		near(t, "speed of the pig", pig.Body.Vel.X, -c.pushes*push)
		near(t, "speed of the cow", cow.Body.Vel.X, c.pushes*push)
		near(t, "place of the pig", pig.Body.Pos.X, 0.5)
		m.Still = false
		b.pass(1)
		near(t, "way of the pig", pig.Body.Pos.X-0.5, -c.pushes*push)
	}
}

// TestOwnersSetHowManyPush asks for the push of a being that is moved from elsewhere.
func TestOwnersSetHowManyPush(t *testing.T) {
	b := newMeadow(t, nil)
	b.put("cow", 0.8, 64, 0.5)
	b.put("cow", 0.8, 64, 0.5)
	e, _ := b.put("pig", 0.5, 64, 0.5)
	for most, want := range []float64{0, 1, 2, 2} {
		b.decide(func(set *Settings) { set.Pushes = int32(most) })
		near(t, "push", b.Jostle(e, &e.Body).X, -want*math.Sqrt(0.3)*0.1)
	}
}

// echo lets a bottle go off once more while somebody hears that it breaks.
type echo struct {
	Quiet
	b     *lab
	heard int
}

func (x *echo) Splashing(e *entity.Entity, _ []Splash) bool {
	x.heard++
	equal(x.b.t, "goes off twice", x.b.GoOff(e), false)
	return true
}

// TestShotsGoOffInTheAir is for plugins that wait for no wall.
func TestShotsGoOffInTheAir(t *testing.T) {
	b := newMeadow(t, nil)
	log, ears := b.bursts(), &echo{b: b}
	b.env.Listener = ears
	_, m := b.put("cow", 0.5, 64, 0.5)
	m.Still = true
	shoot := func(name string, st item.Stack, way float64) *entity.Entity {
		return b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(name)), Item: st, At: geom.Vec3{X: 0.5, Y: 66, Z: 0.5}, Way: geom.Vec3{Y: way}, Force: 0.5})
	}
	potion := shoot("splash_potion", b.potion("splash_potion", "swiftness"), 1)
	equal(t, "a potion goes off", b.GoOff(potion), true)
	equal(t, "effects of the cow", len(m.Effects()), 1)
	equal(t, "the potion is there", alive(potion), false)
	equal(t, "a potion that is gone goes off", b.GoOff(potion), false)
	shoot("splash_potion", b.potion("splash_potion", "swiftness"), -1)
	b.until("one falls on the cow", 20, func() bool { return len(b.of("splash_potion")) == 0 })
	equal(t, "splashes", ears.heard, 2)

	equal(t, "a lingering one goes off", b.GoOff(shoot("lingering_potion", b.potion("lingering_potion", "swiftness"), 1)), true)
	equal(t, "clouds", len(b.of("area_effect_cloud")), 1)

	charge := shoot("wind_charge", item.Stack{}, 1)
	b.pass(1)
	equal(t, "a wind charge goes off", b.GoOff(charge), true)
	equal(t, "the wind charge is there", alive(charge), false)
	if len(log.list) != 1 || log.list[0].At != charge.Body.Pos || log.list[0].Power != gustPower {
		t.Errorf("it bursts at %v: %+v", charge.Body.Pos, log.list)
	}
	for _, name := range []string{"arrow", "snowball", "fireball"} {
		e := shoot(name, item.Stack{}, 1)
		equal(t, name+" goes off", b.GoOff(e), false)
		equal(t, name+" is there", alive(e), true)
	}
}

// chosen hears what projectiles hit, and may refuse it.
type chosen struct {
	Quiet
	met []*entity.Entity
	no  bool
}

func (x *chosen) Striking(_ *entity.Entity, h *Impact) bool {
	x.met = append(x.met, h.Entity)
	return !x.no
}

// TestShotsHitFromAfar lets projectiles hit somebody who is nowhere near them.
func TestShotsHitFromAfar(t *testing.T) {
	b, _, p, _ := pond(t, "")
	ears := &chosen{}
	b.env.Listener = ears
	cow, m := b.put("cow", 20.5, 64, 0.5)
	m.Still = true
	shoot := func(name string) *entity.Entity {
		e := b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(name)), At: geom.Vec3{X: 0.5, Y: 80, Z: 0.5}, Way: geom.Vec3{Y: 1}, Force: 2})
		m.pause = 0
		b.SetHealth(cow, 10)
		return e
	}
	for _, c := range []struct {
		name  string
		left  float32
		stays bool
	}{{"arrow", 6, false}, {"trident", 2, true}, {"snowball", 10, false}, {"firework_rocket", 10, false}} {
		e := shoot(c.name)
		ears.met, ears.no = nil, true
		equal(t, c.name+" is refused", b.Collide(e, cow), true)
		equal(t, c.name+": health after that", m.Health, 10)
		ears.no = false
		equal(t, c.name+" hits", b.Collide(e, cow), true)
		equal(t, c.name+": health", m.Health, c.left)
		equal(t, c.name+" is there", alive(e), c.stays)
		if len(ears.met) != 2 || ears.met[0] != cow || ears.met[1] != cow {
			t.Errorf("%s hits %v", c.name, ears.met)
		}
	}
	b.hold(p, "fishing_rod", 1)
	b.UseItem(p, false)
	hook, _ := b.bobber(p)
	equal(t, "a hook hits", b.Collide(hook, cow), true)
	x, _ := HookOf(hook)
	equal(t, "what hangs on it", x.On, cow.ID)

	arrow := shoot("arrow")
	equal(t, "an arrow hits itself", b.Collide(arrow, arrow), false)
	equal(t, "a cow hits an arrow", b.Collide(cow, arrow), false)
	at := geom.Vec3{X: 5.5, Y: 64, Z: 0.5}
	pearl := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:ender_pearl"), By: p.Entity, At: at, Way: geom.Vec3{Y: 1}, Force: 1})
	equal(t, "a pearl hits before it flies", b.Collide(pearl, cow), true)
	equal(t, "where its owner is then", p.Body.Pos, at)
	b.exit(cow, entity.Discarded)
	equal(t, "an arrow hits nobody", b.Collide(arrow, cow), false)
}

func TestTridentsOfPluginsHurt(t *testing.T) {
	b := newMeadow(t, nil)
	cow, m := b.put("cow", 0.5, 64, 6.5)
	m.Still = true
	e := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:trident"), At: geom.Vec3{X: 0.5, Y: 64.8, Z: 0.5}, Way: geom.Vec3{Z: 1}, Force: 2})
	is := func(what string, e *entity.Entity, want float64) {
		t.Helper()
		if got, ok := TridentDamage(e); !ok || got != want {
			t.Errorf("%s: %v, %v, want %v", what, got, ok, want)
		}
	}
	is("at first", e, tridentDamage)
	equal(t, "its file names that", b.Save(e).Has(savedTrident), false)
	equal(t, "takes another one", SetTridentDamage(e, 3), true)
	saved, err := b.Load(b.Save(e))
	if err != nil {
		t.Fatal(err)
	}
	is("out of its file", saved, 3)
	if err := b.Rewrite(e, b.Save(e).Put("PierceLevel", int8(1))); err != nil {
		t.Fatal(err)
	}
	is("after something else has changed", e, 3)
	b.until("it hits", 20, func() bool { return m.Health < 10 })
	equal(t, "health", m.Health, 7)
	SetTridentDamage(e, tridentDamage)
	equal(t, "the usual one is in its file", b.Save(e).Has(savedTrident), false)
	equal(t, "nonsense", SetTridentDamage(e, math.NaN()), false)
	equal(t, "a cow takes one", SetTridentDamage(cow, 3), false)
	if _, ok := TridentDamage(cow); ok {
		t.Error("a cow has one")
	}
}

// TestArrowsHitWhoeverIsInFront compares with Paper in all versions. Only arrows look for somebody right in front of them first. What else flies misses
// those whose margin has just grown over it.
func TestArrowsHitWhoeverIsInFront(t *testing.T) {
	onEveryMeadow(t, func(t *testing.T, b *lab) {
		shoots := func(name string, pierce int8) *entity.Entity {
			e := b.Shoot(b.level, Shot{Kind: b.Types.ID(key.MC(name)), At: geom.Vec3{X: 0.5, Y: 64.4, Z: 0.5}, Way: geom.Vec3{X: 1}, Force: 1.5, Damage: 0.5, Pierce: pierce})
			e.Set(b.known.noGravity, true)
			return e
		}
		stands := func(x, z float64) (*entity.Entity, *Mob) {
			e, m := b.put("pig", 0.5+x, 64, 0.5+z)
			m.Still = true
			return e, m
		}
		for _, name := range []string{"arrow", "spectral_arrow", "trident", "snowball"} {
			if b.Types.ID(key.MC(name)) == registry.None {
				continue
			}
			missed := 0
			for i := range 100 {
				log := &targets{}
				b.env.Listener = log
				pig, _ := stands(2.5+float64(i)*0.05, 0)
				e := shoots(name, 0)
				b.pass(10)
				if len(log.hit) == 0 {
					missed++
				}
				b.exit(pig, entity.Discarded)
				if alive(e) {
					b.exit(e, entity.Discarded)
				}
			}
			if arrow := strings.HasSuffix(name, "arrow"); arrow != (missed == 0) {
				t.Errorf("%s misses %d of 100 pigs in front of it", name, missed)
			}
		}
		for _, c := range []struct {
			what         string
			near, direct float64 // the first one stands aside
			pierce       int8
			hit          []int
		}{
			{"somebody aside", 13, 15, 0, []int{0}}, {"somebody behind him in front of it", 13, 13.05, 0, []int{1}}, {"both", 13, 13.05, 1, []int{1, 0}},
		} {
			log := &targets{}
			b.env.Listener = log
			near, _ := stands(c.near, 0.55)
			direct, _ := stands(c.direct, -0.4)
			e := shoots("arrow", c.pierce)
			b.pass(12)
			var hit []int
			for _, o := range log.hit {
				hit = append(hit, slices.Index([]*entity.Entity{near, direct}, o))
			}
			equal(t, c.what, fmt.Sprint(hit), fmt.Sprint(c.hit))
			for _, e := range []*entity.Entity{near, direct, e} {
				if alive(e) {
					b.exit(e, entity.Discarded)
				}
			}
		}

		var pigs []*Mob
		for i := range 4 {
			_, m := stands(3+2*float64(i), 0)
			pigs = append(pigs, m)
		}
		log := &targets{}
		b.env.Listener = log
		e := shoots("arrow", 1)
		b.pass(3)
		equal(t, "flies on after the second one", alive(e), true)
		b.pass(10)
		equal(t, "is gone at the third one", alive(e), false)
		equal(t, "times that plugins hear of a hit", len(log.hit), 3)
		for i, m := range pigs {
			equal(t, fmt.Sprintf("pig %d is hurt", i+1), m.Health < 10, i < 2)
		}
	})
}

// targets are those that projectiles hit.
type targets struct {
	Quiet
	hit []*entity.Entity
}

func (x *targets) Striking(_ *entity.Entity, h *Impact) bool {
	if h.Entity != nil {
		x.hit = append(x.hit, h.Entity)
	}
	return true
}
