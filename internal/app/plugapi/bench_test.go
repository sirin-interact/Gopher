package plugapi

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// onTick measures on the tick goroutine, like everything the server thread of the plugin host asks for.
func onTick(b *testing.B, r *rig, f func()) {
	b.ReportAllocs()
	r.do(func() {
		for b.Loop() {
			f()
		}
	})
}

func BenchmarkOps(b *testing.B) {
	r := newRig(b)
	r.join("Steve")
	var (
		core  = r.api.Core()
		s     = r.sessions.ByName("Steve")
		id    = int32(s.Body().ID)
		stone = r.state("minecraft:stone")
		turn  int
	)
	for name, op := range map[string]func(){
		"block.get": func() { _, _ = core.BlockGet(0, geom.BlockPos{Y: -1}) },
		"block.set": func() {
			turn++
			_, _ = core.BlockSet(0, geom.BlockPos{Y: 3}, stone*registry.State(turn&1), false)
		},
		"entity.info": func() { _, _ = core.EntityInfo(id) },
		"entity.loc":  func() { _, _ = core.EntityLoc(id) },
	} {
		b.Run(name, func(b *testing.B) { onTick(b, r, op) })
	}
}

func BenchmarkEvents(b *testing.B) {
	r := newRig(b)
	r.join("Steve")
	s := r.sessions.ByName("Steve")
	place := session.Place{Level: r.levels[0], Pos: geom.Vec3{X: 9}}
	hit := entities.Hit{Source: r.entities.Damage("minecraft:cactus"), Amount: 1}
	report := func(b *testing.B) {
		crowd, beings := r.api.Sessions(), r.api.Beings()
		b.Run("move", func(b *testing.B) { onTick(b, r, func() { crowd.Moving(s, &place) }) })
		b.Run("damage", func(b *testing.B) { onTick(b, r, func() { beings.Hurting(s.Body(), &hit) }) })
	}
	b.Run("without listener", func(b *testing.B) {
		r.do(func() { r.api.bus = silentBus{} })
		report(b)
	})
	b.Run("empty handler", func(b *testing.B) {
		r.do(func() { r.api.bus = emptyHandlers{} })
		report(b)
	})
	r.do(func() { r.api.bus = r.host })
}

type silentBus struct{ emptyHandlers }

func (silentBus) Wants(event.Kind) bool { return false }
