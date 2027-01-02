package entities

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestSpearsOfEveryVersion(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			p, _ := b.join("Anna", 0.5, 64, 0.5)
			if b.data.ID(itemTypes, "minecraft:iron_spear") == registry.None {
				t.Skip("the version has no spears")
			}
			one, m := b.put("cow", 0.5, 64, 3.5)
			two, n := b.put("cow", 0.5, 64, 4.6)
			beside, o := b.put("cow", 3.5, 64, 3.5)
			close, c := b.put("cow", 0.5, 64, 1.4)
			m.Still, n.Still, o.Still, c.Still = true, true, true, true
			b.hold(p, "iron_spear", 1)
			b.Look(p.Entity, geom.Rot{Pitch: 8})
			p.swung = 100
			equal(t, "stabs", b.Stab(p), true)
			if m.Health >= 10 || n.Health >= 10 || o.Health != 10 {
				t.Errorf("health %v and %v in the line, %v beside it", m.Health, n.Health, o.Health)
			}
			equal(t, "the one too close", c.Health, float32(10))
			equal(t, "stabs at once again", b.Stab(p), false)
			equal(t, "wears off", b.env.Items.Damage(p.Inventory.Get(p.Held)), 1)
			_, _, _, _ = one, two, beside, close
		})
	}
}

// The official 1.21.11 and 26.4.1 thrust at a husk from exactly these distances. Close by, the margin around it does not count.
func TestThrustsReach(t *testing.T) {
	for _, version := range []string{"1.21.11", "26.4.1"} {
		b := newPackLab(t, version, &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.hold(p, "iron_spear", 1)
		for _, c := range []struct {
			about      string
			mode       Mode
			yaw        float32
			aside      float64
			hits, lets []float64
		}{
			{"ahead", Survival, 0, 0, []float64{1.7001, 1.71, 2, 2.3, 2.5, 4.9}, []float64{1.4, 1.62, 1.69, 5, 5.2}},
			{"in creative mode", Creative, 0, 0, []float64{6.6, 6.9}, []float64{7, 7.2}},
			{"with a corner ahead", Survival, -45, 0, []float64{1.59, 1.72, 5.04, 5.09}, []float64{1.46, 1.56, 5.11, 5.15}},
			{"a little aside", Survival, 0, 0.4, []float64{2.5, 3.5}, []float64{1.6, 1.8, 2, 2.2}},
			{"at the edge", Survival, 0, 0.42, []float64{3.5}, nil}, {"beside it", Survival, 0, 0.43, nil, []float64{3.5}},
		} {
			b.SetMode(p, c.mode)
			b.Look(p.Entity, geom.Rot{Yaw: c.yaw})
			sin, cos := math.Sincos(float64(-c.yaw) * math.Pi / 180)
			for i, far := range slices.Concat(c.hits, c.lets) {
				husk, m := b.put("husk", 0.5+far*sin+c.aside, 64, 0.5+far*cos)
				m.Still, p.swung = true, 100
				was := m.Health
				equal(t, "stabs", b.Stab(p), true)
				equal(t, fmt.Sprintf("%s: %s hits at %v", version, c.about, far), m.Health < was, i < len(c.hits))
				b.exit(husk, entity.Discarded)
			}
		}
	}
}

// Measured on Paper: a push of 0.4 blocks per tick, unless the spear does without.
func TestThrustsPush(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, pushes := range []bool{true, false} {
			e, m := b.put("cow", 0.5, 64, 3.5)
			m.Still, p.swung = true, 100
			p.Inventory.Set(p.Held, b.with(b.stack("iron_spear", 1), "minecraft:piercing_weapon", nbt.NewCompound().PutBool("deals_knockback", pushes)))
			b.Look(p.Entity, geom.Rot{Pitch: 8})
			equal(t, "stabs", b.Stab(p), true)
			near(t, fmt.Sprintf("speed after a blow that pushes: %v", pushes), e.Body.Vel.Z, map[bool]float64{true: hitPush}[pushes])
			b.exit(e, entity.Discarded)
		}
	})
}

// Measured on Paper: whoever looks on hears both sounds of a blow that hits.
func TestThrustsSound(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.hold(p, "iron_spear", 1)
		b.Look(p.Entity, geom.Rot{Pitch: 8})
		for i, hits := range []int{0, 1} {
			if hits > 0 {
				_, m := b.put("cow", 0.5, 64, 3.5)
				m.Still = true
			}
			p.swung = 100
			equal(t, "stabs", b.Stab(p), true)
			equal(t, "sounds of blows", b.heard("minecraft:item.spear.attack"), i+1)
			equal(t, "sounds of hits", b.heard("minecraft:item.spear.hit"), hits)
		}
	})
}

func TestInteractionsGrow(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.hold(p, "iron_spear", 1)
		e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:interaction").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 3.5})))
		if err == nil {
			err = b.Enter(e, b.level)
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, high := range []float32{1, 2} {
			b.Show(e, b.Types.Slot("Interaction", "DATA_HEIGHT_ID"), high)
			equal(t, "size", e.Body.Size, entity.Size{Width: 1, Height: high})
			p.swung = 100
			equal(t, "stabs", b.Stab(p), true)
			_, noted := e.Extra.Compound("attack")
			equal(t, fmt.Sprintf("a spear at the height of the eyes reaches one of %v blocks", high), noted, high > 1)
		}
	})
}

// TestSpearsHitWithSpeed lets a player run at a cow.
func TestSpearsHitWithSpeed(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	cow, m := b.put("cow", 0.5, 64, 14.5)
	m.Still = true
	b.hold(p, "iron_spear", 1)
	b.Look(p.Entity, geom.Rot{Pitch: 8})
	equal(t, "holds it out", b.UseItem(p, false), true)
	b.pass(20)
	b.SetVelocity(cow, geom.Vec3{})
	equal(t, "far away", m.Health, float32(10))
	step := func(by float64) {
		b.Walk(p, geom.Vec3{X: 0.5, Y: 64, Z: p.Body.Pos.Z + by}, true)
		b.pass(1)
	}
	for p.Body.Pos.Z < 10.8 {
		step(0.1)
	}
	equal(t, "slowly", m.Health, float32(10))
	for range 20 {
		if step(0.35); m.Health < 10 {
			break
		}
	}
	if m.Health >= 10 {
		t.Errorf("a run at a cow does nothing, Anna is at %v", p.Body.Pos)
	}
}

// Everybody whom a spear touches while it is held out counts once, however long ago that was.
func TestSpearCountsWhomItTouches(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	var got []float64
	told := func(messages []out.Message) (statuses, sounds int) { // about hits
		for _, m := range messages {
			switch x := m.(type) {
			case *out.EntityStatus:
				if x.Code == b.data.EntityEvents["KINETIC_HIT"] {
					statuses++
				}
			case *out.Sound:
				if x.Name == "minecraft:item.spear.hit" {
					sounds++
				}
			}
		}
		return statuses, sounds
	}
	b.env.Feats = func(_ *entity.Entity, f feat.Feat) {
		if f.Kind == "minecraft:spear_mobs" {
			got = append(got, *f.Number)
		}
	}
	p, c := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "iron_spear", 1)
	b.Look(p.Entity, geom.Rot{Pitch: 8})
	marker, err := b.Load(nbt.NewCompound().Put("id", "minecraft:interaction").Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: -5})))
	if err == nil {
		err = b.Enter(marker, b.level)
	}
	if err != nil {
		t.Fatal(err)
	}
	// run meets a horse of its own, or the last one again, at full speed. An interaction at the same place does not count.
	var horse *entity.Entity
	run := func(another bool) {
		if another {
			if horse != nil {
				b.exit(horse, entity.Killed)
			}
			var m *Mob
			horse, m = b.put("horse", 0.5, 64, -5) // where nobody pushes it
			m.Still, m.Health = true, 1000
		}
		b.pass(12) // longer than the spear leaves anybody in peace
		n := len(got)
		for range 30 {
			b.Walk(p, geom.Vec3{X: 0.5, Y: 64, Z: p.Body.Pos.Z + 0.35}, true)
			horse.Body.Pos = geom.Vec3{X: 0.5, Y: 64, Z: p.Body.Pos.Z + 3}
			horse.Next.Pos = horse.Body.Pos
			b.level.Ents.(*entity.Index).Moved(horse)
			marker.Body.Pos, marker.Next.Pos = horse.Body.Pos, horse.Body.Pos
			b.level.Ents.(*entity.Index).Moved(marker)
			if b.pass(1); len(got) > n {
				return
			}
		}
		t.Fatalf("the spear hits nobody, Anna is at %v", p.Body.Pos)
	}
	b.UseItem(p, false)
	run(true)
	run(false)
	run(true)
	run(true)
	b.StopUsing(p)
	b.UseItem(p, false)
	run(true)
	equal(t, "touched", fmt.Sprint(got), "[1 1 2 3 1]")
	for who, messages := range map[string][]out.Message{"Anna": c.got, "others": b.audience.watchers} { // whose clients play the sound
		if statuses, sounds := told(messages); statuses != 5 || sounds != 0 {
			t.Errorf("%s: %d hits are shown, with %d sounds", who, statuses, sounds)
		}
	}
}

// The official 1.21.11 and 26.4.1 hit from exactly these distances, and with this damage to a husk, whose armor takes 1.6 percent.
func TestChargesReachAsFarAsTheyGo(t *testing.T) {
	for _, version := range []string{"1.21.11", "26.4.1"} {
		b := newPackLab(t, version, &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.SetMode(p, Creative)
		b.rules.off["minecraft:natural_health_regeneration"] = true
		type hit struct{ far, harm float32 }
		charge := func(weapon item.Stack, speed, apart float64, rides bool) (hits []hit) {
			b.StopUsing(p)
			b.Walk(p, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, false)
			b.pass(1)
			height := 64.0
			if rides { // whoever sits looks over a husk on the ground
				horse, _ := b.tamely("horse", 0.5, 0.5)
				defer b.exit(horse, entity.Discarded)
				equal(t, "rides", b.Mount(p.Entity, horse), true)
				height++
			}
			husk, m := b.put("husk", 0.5, height, 14.5+apart)
			defer b.exit(husk, entity.Discarded)
			m.Still = true
			m.SetBase(b.known.maxHealth, 1024)
			m.Health = 1024
			p.Inventory.Set(p.Held, weapon)
			b.Look(p.Entity, geom.Rot{})
			b.UseItem(p, false)
			b.pass(20)
			for p.Body.Pos.Z < 16 {
				was := m.Health
				if !rides {
					b.Walk(p, geom.Vec3{X: 0.5, Y: 64, Z: p.Body.Pos.Z + speed}, false)
				} else if !b.ride(p, 0, 0, speed) {
					t.Fatal("the horse is held back at", p.Body.Pos)
				}
				if b.pass(1); m.Health < was {
					hits = append(hits, hit{float32(math.Round((husk.Body.Pos.Z-p.Body.Pos.Z)*100) / 100), float32(math.Round(float64(was-m.Health)/0.984*100) / 100)})
				}
			}
			return hits
		}
		spear := b.stack("netherite_spear", 1)
		for _, c := range []struct {
			mode         Mode
			speed, apart float64
			want         string
		}{
			{Creative, 0.3, 0.4, "[{7.2 8} {4.2 8}]"}, {Creative, 0.3, 0.2, "[{7 8} {4 8}]"}, {Creative, 0.5, 0, "[{7 13} {2 13}]"}, {Creative, 0.5, 0.4, "[{7.4 13} {2.4 13}]"},
			{Survival, 0.3, 0.1, "[{5.1 8} {2.1 8}]"}, {Survival, 0.3, 0.2, "[{5.2 8} {2.2 8}]"}, {Survival, 0.5, 0, "[{5 13}]"}, {Survival, 0.5, 0.4, "[{5.4 13}]"},
		} {
			b.SetMode(p, c.mode)
			for _, rides := range []bool{false, true} {
				equal(t, fmt.Sprintf("%s: %+v, on a horse %v", version, c, rides), fmt.Sprint(charge(spear, c.speed, c.apart, rides)), c.want)
			}
		}
		b.SetMode(p, Creative)
		equal(t, "close by", fmt.Sprint(charge(spear, 0.55, 0.4, true), charge(spear, 0.55, 0.3, true)), "[{7.25 14} {1.75 14}] [{7.15 14}]")
		equal(t, "faster", fmt.Sprint(charge(spear, 1, 0, false), charge(spear, 1, 0.8, false)), "[{7 25}] [{7.8 25}]")
		equal(t, "wood", fmt.Sprint(charge(b.stack("wooden_spear", 1), 0.5, 0, false)), "[{7 7} {2 7}]")
		b.afflict(p.Entity, "strength", 1, 1000)
		equal(t, "strength", fmt.Sprint(charge(spear, 0.5, 0, false)), "[{7 13} {2 13}]")
		p.SetBase(b.known.attackDamage, 6)
		equal(t, "a higher base", fmt.Sprint(charge(spear, 0.5, 0, false)), "[{7 18} {2 18}]")
	}
}

// In the official 1.21.11 and 26.4.1 the ten ticks begin with the first tick in which somebody is in reach, also of a player who stands.
func TestSlowTouchesOfSpears(t *testing.T) {
	for _, stands := range []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9} {
		b := newPackLab(t, "26.4.1", &testSky{})
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.SetMode(p, Creative)
		b.hold(p, "netherite_spear", 1)
		b.Look(p.Entity, geom.Rot{})
		_, m := b.put("husk", 0.5, 64, 6.5)
		m.Still = true
		var touches []int32
		b.UseItem(p, false)
		for range 20 + stands {
			b.pass(1)
			if c := p.touched; touches == nil && len(c) > 0 {
				touches = append(touches, p.using.ticks)
			}
		}
		if touches == nil {
			t.Fatal("the husk is out of reach")
		}
		equal(t, "the first touch", touches[0], 9) // the delay is 8
		for range 14 {
			was := m.Health
			b.Walk(p, geom.Vec3{X: 0.5, Y: 64, Z: p.Body.Pos.Z + 0.3}, true)
			if b.pass(1); m.Health < was {
				touches = append(touches, p.using.ticks)
				break
			}
		}
		if len(touches) != 2 || (touches[1]-touches[0])%10 != 0 {
			t.Errorf("after %d more ticks: touched and hit at %v", stands, touches)
		}
	}
}
