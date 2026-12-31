package entities

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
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
	b.env.Feats = func(_ *entity.Entity, f feat.Feat) {
		if f.Kind == "minecraft:spear_mobs" {
			got = append(got, *f.Number)
		}
	}
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.hold(p, "iron_spear", 1)
	b.Look(p.Entity, geom.Rot{Pitch: 8})
	// run meets a horse of its own, or the last one again, at full speed.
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
}
