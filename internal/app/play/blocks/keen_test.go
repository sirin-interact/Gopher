package blocks

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/noise"
	"github.com/sirin-interact/gopher/internal/app/tick"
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
			{"a door 16 blocks away", noise.BlockOpen, 16, nil, "", nil, true},
			{"what is too far away", noise.BlockOpen, 17, nil, "", nil, false},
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

// farOff counts how often somebody asks what a being is like.
type farOff struct {
	*crowd
	asked int
}

func (f *farOff) Describe(e *entity.Entity) Being {
	f.asked++
	return f.crowd.Describe(e)
}

// TestKeenBeingsHearNothingFromFarAway goes so far that the square of the way is more than an int32 holds.
func TestKeenBeingsHearNothingFromFarAway(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sculkScene(t, d)
		far := &farOff{crowd: s.crowd}
		s.b.env.Beings = far
		for _, at := range []geom.Vec3{{X: 50000.5, Y: 1, Z: 0.5}, {X: -65535.5, Y: 1, Z: 0.5}, {X: 0.5, Y: 1, Z: 50000.5}, {X: 1000000.5, Y: 1, Z: 0.5}, {X: 40000.5, Y: 1, Z: 40000.5}} {
			s.crowd.keen = []*entity.Entity{s.crowd.add("cow", at)}
			if s.hears(noise.BlockOpen, p3(0, 1, 0), nil, ""); len(s.crowd.heard) > 0 {
				t.Errorf("a door is heard at %v", at)
				s.crowd.heard = nil
			}
		}
		if far.asked > 0 {
			t.Errorf("%d beings far away are looked at closely", far.asked)
		}
	})
}

// TestFallingBlocksAreHeard when they land.
func TestFallingBlocksAreHeard(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sculkScene(t, d)
		s.crowd.keen = []*entity.Entity{s.crowd.add("cow", geom.Vec3{X: 4.5, Y: 1, Z: 0.5})}
		s.b.Track(s.l.Level, s.crowd.Spawn(nil, s.b.known.falling, geom.Vec3{X: 0.5, Y: 4, Z: 0.5}, geom.Vec3{}, &Falling{State: s.state("sand"), Ticks: 1}))
		if s.run(4); len(s.crowd.heard) > 0 {
			t.Errorf("hears %v before it lands", s.crowd.heard)
		}
		if s.run(20); !slices.Contains(s.crowd.heard, s.b.noises[noise.HitGround]) {
			t.Errorf("hears %v", s.crowd.heard)
		}
	})
}

// landing is a listener that does something when a falling block comes down.
type landing struct {
	Quiet
	event registry.ID
	does  func(e *entity.Entity)
}

func (*landing) Wants() Frequent { return Noises }

func (x *landing) Noising(_ *tick.Level, what registry.ID, _ geom.Vec3, by *entity.Entity, _ *int32) bool {
	if what == x.event && by != nil {
		x.does(by)
	}
	return true
}

// TestListenersMayTakeLandingBlocks and put something else there, without the block being there twice.
func TestListenersMayTakeLandingBlocks(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct {
			what  string
			takes bool
			puts  string
			want  string
			drops int
		}{{"nothing", false, "", "sand", 0}, {"take it", true, "", "air", 0}, {"take it and put stone there", true, "stone", "stone", 0}, {"put stone there", false, "stone", "stone", 1}} {
			s := sculkScene(t, d)
			lands, times := p3(0, 1, 0), 0
			s.b.env.Listener = &landing{event: s.b.noises[noise.HitGround], does: func(e *entity.Entity) {
				if times++; c.puts != "" {
					s.raw(lands, c.puts)
				}
				if c.takes {
					s.crowd.Erase(e, "")
				}
			}}
			s.b.Track(s.l.Level, s.crowd.Spawn(nil, s.b.known.falling, geom.Vec3{X: 0.5, Y: 4, Z: 0.5}, geom.Vec3{}, &Falling{State: s.state("sand"), Ticks: 1}))
			s.run(30)
			if s.expect(lands, c.want); times != 1 || s.crowd.popped != c.drops || len(s.l.bodies) != 0 {
				t.Errorf("listeners %s: asked %d times, %d things lie there, %d blocks fall", c.what, times, s.crowd.popped, len(s.l.bodies))
			}
		}
	})
}
