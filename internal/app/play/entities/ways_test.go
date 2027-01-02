package entities

import (
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestOthersSendMobs(t *testing.T) {
	b := newMeadow(t, nil)
	b.join("Anna", 0.5, 64, 8.5)
	e, m := b.put("cow", 0.5, 64, 0.5)
	b.pass(2)
	b.Mute(e, 0, true) // or it goes elsewhere at times
	to := geom.Vec3{X: 9.5, Y: 64, Z: 0.5}
	if way, ok := b.FindWay(e, to, 0); !ok || !way.Reaches || way.Places[len(way.Places)-1] != (geom.BlockPos{X: 9, Y: 64}) {
		t.Errorf("the way is %+v", way)
	}
	if _, ok := b.WayOf(e); ok {
		t.Error("it goes a way that was only looked for")
	}
	equal(t, "goes", b.Send(e, to, 1, 0), true)
	b.pass(20)
	way, _ := b.WayOf(e)
	if b.Stay(e); way.Next == 0 || m.mind.at < len(m.mind.way) {
		t.Errorf("a cow that was sent away and stopped: %+v", way)
	}
	b.Send(e, to, 1, 0)
	b.until("it is there", 200, func() bool { return math.Hypot(e.Body.Pos.X-to.X, e.Body.Pos.Z-to.Z) < 1 })

	m.Still = true
	equal(t, "goes without a will", b.Send(e, geom.Vec3{Y: 64}, 1, 0), false)
	m.Still = false
	b.exit(e, entity.Discarded)
	equal(t, "goes when it is gone", b.Send(e, geom.Vec3{Y: 64}, 1, 0), false)
}

// TestOthersSendRiders sends a zombie away that steers a horse.
func TestOthersSendRiders(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{darkness: night})
	b.join("Anna", 0.5, 64, 8.5)
	e, v := b.jockey("zombie", "zombie_horse", 0.5, 0.5)
	b.pass(2)
	b.Mute(e, 0, true)
	b.Mute(v, 0, true)
	b.pass(2) // until what they do has ended
	to := geom.Vec3{X: 9.5, Y: 64, Z: 0.5}
	equal(t, "goes", b.Send(e, to, 1, 0), true)
	b.until("they are there", 200, func() bool { return math.Hypot(v.Body.Pos.X-to.X, v.Body.Pos.Z-to.Z) < 2 })
	equal(t, "still rides", e.Vehicle, v.ID)
}

func TestRulesOfPluginsHoldBackGoals(t *testing.T) {
	b := newMeadow(t, nil)
	b.join("Anna", 0.5, 64, 8.5)
	e, m := b.put("cow", 0.5, 64, 0.5)
	flees := func(want bool, what string) {
		t.Helper()
		b.Stay(e)
		m.pause = 0
		b.Hurt(e, b.Damage("minecraft:lava"), 0.1)
		at := e.Body.Pos
		b.pass(60)
		if far := math.Sqrt(between(e.Body.Pos, at)); far > 2 != want {
			t.Errorf("%s it runs %.1f blocks", what, far)
		}
	}
	flees(true, "without a rule")
	b.until("it calms down", 200, func() bool { return b.Ranks(e)[0] > 1 })
	b.Rule(e, [parts]int8{0, Unruled, Unruled, Unruled})
	flees(false, "while something more important uses its legs")
	b.Rule(e, [parts]int8{3, Unruled, Unruled, Unruled})
	flees(true, "while something less important uses its legs")
	b.Rule(e, [parts]int8{Unruled, Unruled, Unruled, Unruled})
	b.Mute(e, Walks, false)
	flees(false, "without goals for its legs")
}

func TestOthersKnowTheGoalsOfIronGolems(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	e, _ := b.put("iron_golem", 0.5, 64, 0.5)
	if !slices.ContainsFunc(b.Wishes(e), func(w Wish) bool { return w.Name == "golem_random_stroll_in_village" }) {
		t.Errorf("an iron golem has the goals %v", b.Wishes(e))
	}
}

func TestOthersTakeSingleGoals(t *testing.T) {
	b := newMeadow(t, nil)
	b.join("Anna", 0.5, 64, 8.5)
	e, m := b.put("cow", 0.5, 64, 0.5)
	names := func() (list []string) {
		for _, w := range b.Wishes(e) {
			if !w.Taken {
				list = append(list, w.Name)
			}
		}
		return list
	}
	all := names()
	if len(all) != len(m.kind.goals) || !slices.Contains(all, "panic") || !slices.Contains(all, "random_look_around") {
		t.Errorf("a cow has the goals %v", all)
	}
	equal(t, "goals with this name", b.Take(e, "panic", false, true), 1)
	b.Hurt(e, b.Damage("minecraft:lava"), 0.1)
	b.pass(4)
	if slices.Contains(names(), "panic") || b.Ranks(e)[0] == 1 {
		t.Error("it panics although nobody lets it")
	}
	b.Take(e, "panic", false, false)
	m.pause = 0
	b.Hurt(e, b.Damage("minecraft:lava"), 0.1)
	b.until("it panics again", 20, func() bool { return b.Ranks(e)[0] == 1 })
	b.Take(e, "", false, true)
	b.pass(2)
	equal(t, "goals that are left", len(names()), 0)
	b.Mute(e, 0, true)
	b.Take(e, "float", false, false)
	if !slices.Equal(names(), []string{"float"}) {
		t.Errorf("after it got one goal back it has %v", names())
	}

	slime, _ := b.put("slime", 5.5, 64, 0.5)
	b.pass(5)
	b.Take(slime, "", false, true)
	b.until("it has landed", 60, func() bool { return slime.Body.OnGround })
	b.pass(20)
	at := slime.Body.Pos
	b.pass(100)
	equal(t, "place of a slime without goals", slime.Body.Pos, at)
}

func TestOthersLeadMobsByHand(t *testing.T) {
	b := newMeadow(t, nil)
	b.join("Anna", 0.5, 64, 8.5)
	e, m := b.put("cow", 0.5, 64, 0.5)
	b.Mute(e, 0, true)
	b.pass(2)
	way := Way{Places: []geom.BlockPos{{Y: 64}, {X: 1, Y: 64}, {X: 2, Y: 64, Z: 1}, {X: 3, Y: 64, Z: 1}}}
	to := geom.Vec3{X: 3.5, Y: 64, Z: 1.5}
	equal(t, "follows", b.Follow(e, way, to, 1), true)
	equal(t, "walks", b.Walks(e), true)
	b.Hurry(e, 1.5)
	equal(t, "pace", m.mind.pace, 1.5)
	b.until("it is there", 100, func() bool { return !b.Walks(e) })
	if far := between(e.Body.Pos, to); far > 1 {
		t.Errorf("it ends at %v", e.Body.Pos)
	}
	equal(t, "follows nothing", b.Follow(e, Way{}, to, 1), false)
	equal(t, "follows from beyond the end", b.Follow(e, Way{Places: way.Places, Next: 4}, to, 1), false)
	equal(t, "follows for ever", b.Follow(e, Way{Places: make([]geom.BlockPos, longestWay+1)}, to, 1), false)

	from := e.Body.Pos
	for range 10 {
		b.Head(e, geom.Vec3{X: 3.5, Y: 64, Z: 9.5}, 1)
		b.pass(1)
	}
	if e.Body.Pos.Z-from.Z < 0.5 {
		t.Errorf("it went from %v to %v", from, e.Body.Pos)
	}
	b.pass(5)
	b.Head(e, geom.Vec3{X: 3.5, Y: 64, Z: 90.5}, 1)
	at := e.Body.Pos
	back := Way{Places: []geom.BlockPos{blockAt(at), {X: blockAt(at).X, Y: 64, Z: blockAt(at).Z - 3}}}
	b.Follow(e, back, geom.Vec3{X: at.X, Y: 64, Z: at.Z - 3}, 1)
	b.pass(20)
	if e.Body.Pos.Z >= at.Z {
		t.Errorf("a way that comes later does not count: from %v to %v", at, e.Body.Pos)
	}
	b.Stay(e)
	b.Gaze(e, geom.Vec3{X: e.Body.Pos.X - 10, Y: 65, Z: e.Body.Pos.Z}, 180, headLift)
	b.pass(1)
	if yaw := between180(e.Body.HeadYaw - 90); yaw > 1 || yaw < -1 {
		t.Errorf("it looks to %v", e.Body.HeadYaw)
	}
	b.pass(20)
	b.Hop(e)
	b.pass(1)
	if e.Body.Vel.Y <= 0 {
		t.Error("it does not jump")
	}
}

// TestHeadsTurnAsPluginsSay lets a head go to a place behind and above it at a speed and within a limit.
func TestHeadsTurnAsPluginsSay(t *testing.T) {
	b, _ := newSpellLab(t, "26.4.1")
	b.join("Anna", 0.5, 64, 8.5)
	e, _ := b.put("cow", 0.5, 64, 0.5)
	b.Mute(e, 0, true)
	b.pass(2)
	e.Body.Rot, e.Body.HeadYaw = geom.Rot{}, 0
	to := geom.Vec3{X: -2.5, Y: 90, Z: 0.5}
	for i := range 4 {
		b.Gaze(e, to, 7, 15)
		b.pass(1)
		equal(t, "yaw and pitch", [2]float32{e.Body.HeadYaw, e.Body.Rot.Pitch}, [2]float32{7 * float32(i+1), -15})
	}
	for _, most := range []float32{0, -5} {
		b.Gaze(e, to, most, most)
		b.pass(1)
		equal(t, "neither turns nor lifts it", [2]float32{e.Body.HeadYaw, e.Body.Rot.Pitch}, [2]float32{28, 0})
	}
	b.Gaze(e, to, 180, 90)
	b.pass(1)
	if yaw, pitch := e.Body.HeadYaw, e.Body.Rot.Pitch; yaw != 90 || pitch > -80 {
		t.Errorf("without a limit it looks to %v, %v", yaw, pitch)
	}

	e, _ = b.put("dolphin", 0.5, 64, 0.5)
	b.Mute(e, 0, true)
	b.pass(2)
	e.Body.Rot.Pitch = 0
	for i := range 4 {
		b.Gaze(e, to, 7, 15)
		b.pass(1)
		equal(t, "pitch of a dolphin", e.Body.Rot.Pitch, -15*float32(i+1))
	}

	e, _ = b.put("wither", 0.5, 64, 0.5)
	for range 3 {
		b.Gaze(e, to, 7, 15)
		b.pass(1)
	}
	equal(t, "yaw and pitch of one that never thinks", [2]float32{e.Body.HeadYaw, e.Body.Rot.Pitch}, [2]float32{21, -15})
}

// TestPluginsKnowHowBodiesStand has what plugins are told of a cow that looks behind itself.
func TestPluginsKnowHowBodiesStand(t *testing.T) {
	b, _ := newSpellLab(t, "26.4.1")
	b.join("Anna", 0.5, 64, 8.5)
	e, _ := b.put("cow", 0.5, 64, 0.5)
	b.Mute(e, 0, true)
	b.Look(e, geom.Rot{})
	for range 20 {
		b.Gaze(e, geom.Vec3{X: -2.5, Y: 65, Z: 0.5}, 30, 40)
		b.pass(1)
	}
	if yaw := BodyYaw(e); e.Body.HeadYaw != 90 || yaw < 15 || yaw > 90 {
		t.Errorf("its head is turned to %v and its body to %v", e.Body.HeadYaw, yaw)
	}
	b.TurnBody(e, -20)
	equal(t, "turned by somebody else", [2]float32{BodyYaw(e), e.Body.HeadYaw}, [2]float32{-20, 90})
}

// TestOthersLeadMobsForLong: each way that others give a being has its own time, however long it has been led before.
func TestOthersLeadMobsForLong(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 8.5)
		e, _ := b.put("cow", 0.5, 64, 0.5)
		b.Mute(e, 0, true)
		b.pass(2)
		for n := range 40 {
			x := int32(n+1) % 2 * 3
			b.Follow(e, Way{Places: []geom.BlockPos{{X: x, Y: 64}}}, geom.Vec3{X: float64(x) + 0.5, Y: 64, Z: 0.5}, 1)
			b.until("it is there", 150, func() bool { return !b.Walks(e) })
			if far := math.Abs(e.Body.Pos.X - float64(x) - 0.5); far > 0.5 {
				t.Fatalf("way %d ends %v blocks from its end", n, far)
			}
		}
	})
}

func TestOthersLetMobsAttack(t *testing.T) {
	petLabs(t, testSky{}, testOthersLetMobsAttack)
}

func testOthersLetMobsAttack(t *testing.T, b *lab) {
	p, _ := b.join("Anna", 8.5, 64, 0.5)
	p.Mode = Creative
	for mob, shot := range map[string]key.Key{"skeleton": "minecraft:arrow", "witch": "minecraft:splash_potion", "snow_golem": "minecraft:snowball", "llama": "minecraft:llama_spit"} {
		e, _ := b.put(mob, 0.5, 64, 0.5)
		equal(t, mob+" shoots", b.Fires(e, p.Entity, 1), true)
		if kind := b.Types.ID(shot); kind != registry.None && b.roomOf(p.Entity).ents.Count(kind) == 0 {
			t.Errorf("nothing leaves a %s", mob)
		}
		b.exit(e, entity.Discarded)
	}
	cow, _ := b.put("cow", 0.5, 64, 0.5)
	equal(t, "a cow shoots", b.Fires(cow, p.Entity, 1), false)
	equal(t, "a cow rams", b.Rams(cow, p.Entity), false)
	equal(t, "a cow is a bullet", b.AimBullet(cow, p.Entity), false)

	goat, m := b.put("goat", 0.5, 64, 6.5)
	pig, _ := b.put("pig", 0.5, 64, 12.5)
	pig.Logic.(*Mob).Still = true
	m.Nature.(*Goat).rams = 1 << 20
	equal(t, "a goat rams", b.Rams(goat, pig), true)
	whole := pig.Logic.(*Mob).Health
	b.until("it has hit", 200, func() bool { return pig.Logic.(*Mob).Health < whole })

	shulker, _ := b.put("shulker", 20.5, 64, 0.5)
	shot := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:shulker_bullet"), By: shulker, At: geom.Vec3{X: 20.5, Y: 66, Z: 0.5}, Way: geom.Vec3{Y: 1}, Force: shulkerBulletSpeed})
	equal(t, "aims", b.AimBullet(shot, pig), true)
	equal(t, "target", b.BulletTarget(shot), pig)
	b.AimBullet(shot, nil)
	if o := b.BulletTarget(shot); o != nil || shot.Extra.Has("Target") {
		t.Errorf("a bullet without a target follows %v", o)
	}
}
