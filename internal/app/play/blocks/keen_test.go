package blocks

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestKeenBeingsHear(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sculkScene(t, d)
		cow := s.crowd.add("cow", geom.Vec3{X: 4.5, Y: 1, Z: 0.5})
		if s.b.Listens(s.l.Level) {
			t.Fatal("somebody listens")
		}
		keen := s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 1, Z: 0.5})
		s.crowd.keen = []*entity.Entity{keen}
		near := map[geom.ChunkPos]bool{}
		if all := s.b.Within(s.l.Level, func(p geom.ChunkPos) { near[p] = true }); all || len(near) != 9 || !s.b.Listens(s.l.Level) {
			t.Errorf("noises matter in %d chunks", len(near))
		}
		for _, c := range []struct {
			what  string
			event noise.Event
			at    int32
			by    being
			on    string
			does  func()
			want  bool
		}{
			{"a step", noise.Step, 4, cow, "", nil, true},
			{"its own step", noise.Step, 0, keen, "", nil, false},
			{"a door", noise.BlockOpen, 4, nil, "", nil, true},
			{"what is too far away", noise.BlockOpen, 16, nil, "", nil, false},
			{"the shriek of a shrieker", noise.Shriek, 4, nil, "", nil, d.Tagged(gameEvents, "minecraft:warden_can_listen", s.b.noises[noise.Shriek])},
			{"what is no vibration for it", noise.UseStart, 4, nil, "", nil, false},
			{"a step on wool", noise.Step, 4, cow, "white_wool", nil, false},
			{"somebody who sneaks", noise.Step, 4, cow, "", func() { s.crowd.sneaks = true }, false},
			{"a door that somebody opens who sneaks", noise.BlockOpen, 4, cow, "", nil, true},
			{"what is behind wool", noise.BlockOpen, 4, nil, "", func() { s.fill(p3(2, 1, -2), p3(2, 4, 2), "white_wool") }, false},
		} {
			if c.does != nil {
				c.does()
			}
			s.crowd.heard = nil
			if s.hears(c.event, p3(c.at, 1, 0), c.by, c.on); (len(s.crowd.heard) == 1) != c.want {
				t.Errorf("hears %s: %v", c.what, !c.want)
			}
		}
	})
}
