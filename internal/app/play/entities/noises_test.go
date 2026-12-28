package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// listeningGround hears everything, or nothing.
type listeningGround struct {
	struckGround
	deaf  bool
	takes bool
	heard []noise.Event
	died  []int32
}

func (g *listeningGround) Noise(_ *tick.Level, what noise.Event, _ geom.Vec3, _ *entity.Entity, _ registry.State) {
	g.heard = append(g.heard, what)
}
func (g *listeningGround) Listens(*tick.Level) bool { return !g.deaf }
func (g *listeningGround) Within(_ *tick.Level, f func(geom.ChunkPos)) bool {
	f(geom.ChunkPos{})
	return false
}
func (g *listeningGround) Dies(_ *tick.Level, _ geom.Vec3, points int32) bool {
	g.died = append(g.died, points)
	return g.takes
}

func TestBeingsMakeNoise(t *testing.T) {
	b := newMeadow(t, nil)
	ground := &listeningGround{}
	b.SetFeeling(ground)
	p, _ := b.join("Anna", 2.5, 64, 2.5)
	b.pass(2)
	walk := func(blocks float64) {
		for range int(blocks / 0.25) {
			edit(p.Entity, func(b *entity.Body) { b.Pos.X += 0.25 })
			b.pass(1)
		}
	}
	ground.heard = nil
	walk(10)
	if n := len(ground.heard); n < 5 || n > 7 || slices.ContainsFunc(ground.heard, func(e noise.Event) bool { return e != noise.Step }) {
		t.Errorf("10 blocks make the noises %v", ground.heard)
	}
	ground.heard, ground.deaf = nil, true
	edit(p.Entity, func(b *entity.Body) { b.Pos.X = 2.5 })
	if walk(10); len(ground.heard) != 0 {
		t.Error("it makes noises that nobody hears")
	}
	ground.deaf = false
	edit(p.Entity, func(b *entity.Body) { b.Pos.X = 2.5 })
	b.pass(2)
	ground.heard = nil
	edit(p.Entity, func(b *entity.Body) { b.OnGround, b.Pos.Y = false, 65 })
	b.pass(1)
	edit(p.Entity, func(b *entity.Body) { b.Pos.Y = 64.2 })
	b.pass(1)
	edit(p.Entity, func(b *entity.Body) { b.OnGround, b.Pos.Y = true, 64 })
	if b.pass(1); !slices.Contains(ground.heard, noise.HitGround) {
		t.Errorf("a fall makes the noises %v", ground.heard)
	}
	cow := b.Spawn(b.level, b.Types.ID("minecraft:cow"), geom.Vec3{X: 5.5, Y: 64, Z: 5.5}, Summoned)
	ground.heard = nil
	b.Hurt(cow, Source{Type: b.Damage(anything).Type}, 1)
	if !slices.Equal(ground.heard, []noise.Event{noise.Hurt}) {
		t.Errorf("a hit makes the noises %v", ground.heard)
	}
	ground.takes = true
	b.Hurt(cow, Source{Type: b.Damage(anything).Type, By: p.Entity}, 1000)
	if ground.heard[len(ground.heard)-1] != noise.Die || len(ground.died) != 1 || ground.died[0] < 1 {
		t.Errorf("it dies with the noises %v and the experience %v", ground.heard, ground.died)
	}
	if len(b.byClass("ExperienceOrb")) != 0 {
		t.Error("the experience is there twice")
	}
}

func TestShriekersCountTheirWarnings(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			at := geom.BlockPos{X: 0, Y: 64, Z: 0}
			anna, _ := b.join("Anna", 2.5, 64, 2.5)
			bert, _ := b.join("Bert", 8.5, 64, 2.5)
			far, _ := b.join("Carl", 30.5, 64, 2.5)
			if level, ok := b.Warn(b.level, at, anna.Entity); !ok || level != 1 {
				t.Fatalf("the first warning is %d, %v", level, ok)
			}
			if _, ok := b.Warn(b.level, at, bert.Entity); ok {
				t.Error("it warns twice at once")
			}
			for want := int32(2); want <= 5; want++ {
				b.pass(dreadPause)
				if level, ok := b.Warn(b.level, at, bert.Entity); !ok || level != min(want, mostDread) {
					t.Errorf("the next warning is %d, %v, want %d", level, ok, want)
				}
			}
			if anna.dread.level != mostDread || far.dread.level != 0 {
				t.Errorf("Anna was warned %d times, Carl %d times", anna.dread.level, far.dread.level)
			}
			saved := b.SavePlayer(anna)
			if c, _ := saved.Compound(savedDread); number(c, "warning_level", 0) != mostDread {
				t.Errorf("it saves %s", nbt.Format(saved))
			}
			b.Darken(b.level, at, mostDread)
			if anna.Effect(b.data.ID(effectTypes, darkness)) == 0 {
				t.Error("it does not get dark")
			}
			if len(b.byClass("Warden")) != 0 {
				t.Error("a warden without a will of its own stands around")
			}
		})
	}
}
