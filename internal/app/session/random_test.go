package session

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// screen applies what a client gets and complains about players that appear before they are on the list, or the other way round.
type screen struct {
	*client
	listed   map[[16]byte]bool
	entities map[int32]bool
}

func (s *screen) clear() { s.listed, s.entities = map[[16]byte]bool{}, map[int32]bool{} }

func (s *screen) update() {
	s.Helper()
	for _, m := range s.read() {
		s.take(m)
	}
}

func (s *screen) known(id int32, m out.Message) {
	s.Helper()
	if id != int32(s.Body().ID) && !s.entities[id] {
		s.Errorf("%s got %T for the unknown entity %d", s.Login(), m, id)
	}
}

func (s *screen) take(m out.Message) {
	s.Helper()
	switch m := m.(type) {
	case *out.Login:
		s.clear()
	case *out.Respawn:
		s.entities = map[int32]bool{}
	case *out.PlayerInfo:
		for _, e := range m.Entries {
			if m.Mask&tabAdd != 0 {
				s.listed[e.ID] = true
			} else if !s.listed[e.ID] {
				s.Errorf("%s got an update for somebody who is not on the list", s.Login())
			}
		}
	case *out.PlayerInfoRemove:
		for _, id := range m.IDs {
			if !s.listed[id] {
				s.Errorf("%s has to remove somebody who is not on the list", s.Login())
			}
			delete(s.listed, id)
		}
	case *out.PlayerChat:
		if !s.listed[m.Sender] {
			s.Errorf("%s got a message from somebody who is not on the list", s.Login())
		}
	case *out.Bundle:
		for _, part := range m.Items {
			s.take(part)
		}
	case *out.AddEntity:
		if s.entities[m.ID] || !s.listed[m.UUID] {
			s.Errorf("%s got the entity %d, there already: %v, on the list: %v", s.Login(), m.ID, s.entities[m.ID], s.listed[m.UUID])
		}
		s.entities[m.ID] = true
	case *out.RemoveEntities:
		for _, id := range m.IDs {
			s.known(id, m)
			delete(s.entities, id)
		}
	case *out.EntityMove:
		s.known(m.ID, m)
	case *out.EntitySync:
		s.known(m.ID, m)
	case *out.EntityHead:
		s.known(m.ID, m)
	case *out.EntityData:
		s.known(m.ID, m)
	}
}

func hostile(r *rand.Rand) float64 {
	values := [...]float64{0, 8, 64, -1e300, 1e300, 3e7, -3e7, math.MaxInt32, math.MinInt64, math.NaN(), math.Inf(1), 0.1}
	return values[r.IntN(len(values))]
}

// TestEverythingAtRandom lets clients send whatever they like while plugins move, hide, kick and reconfigure players.
func TestEverythingAtRandom(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	r := newRig(t, func(o *Options) { o.Settings.Max, o.Settings.Autosave = 6, 7 })
	r.game.nether = r.addLevel("minecraft:the_nether")
	levels := r.tick.Levels
	var screens []*screen
	pos := func() geom.Vec3 {
		if random.IntN(6) == 0 {
			return geom.Vec3{X: (random.Float64() - 0.5) * 6e7, Y: 64, Z: (random.Float64() - 0.5) * 6e7}
		}
		return geom.Vec3{X: random.Float64()*160 - 80, Y: 64, Z: random.Float64()*160 - 80}
	}
	somebody := func(p *Player) *Player {
		if r.Online() == 0 {
			return p
		}
		return r.Service.players[random.IntN(r.Online())]
	}
	meddle := func(p *Player) {
		switch random.IntN(60) {
		case 0:
			p.Teleport(Place{Level: levels[random.IntN(2)], Pos: pos()}, "PLUGIN")
		case 1:
			p.Hide(somebody(p).Body())
		case 2, 3:
			p.Show(somebody(p).Body())
		case 4:
			p.Kick(text.Plain("no"))
		case 5:
			p.SetMode(uint8(random.IntN(4)))
		case 6:
			p.Respawn(Place{Level: levels[random.IntN(2)], Pos: pos()}, 0)
		case 7:
			p.SetTabName(&text.Text{Value: "x"})
		case 8:
			p.Reconfigure()
		}
	}
	r.plugin.joined = func(p *Player, _ *text.Text) { meddle(p); meddle(somebody(p)) }
	r.plugin.left = func(p *Player, _ *text.Text) { meddle(somebody(p)) }
	r.plugin.moving = func(p *Player, _ *Place) bool { meddle(p); return random.IntN(9) > 0 }
	r.plugin.changed = func(p *Player, _ *tick.Level) { meddle(p) }
	r.plugin.teleporting = func(p *Player, _ *Place, _ string) bool { meddle(p); return random.IntN(9) > 0 }
	message := func(c *screen) in.Message {
		at := c.pos()
		switch random.IntN(24) {
		case 0:
			return in.Move{Pos: geom.Vec3{X: hostile(random), Y: hostile(random), Z: hostile(random)}, HasPos: true}
		case 1:
			return in.TeleportDone{ID: int32(random.IntN(40)), Pos: geom.Vec3{X: hostile(random), Y: 64, Z: 8}}
		case 2:
			return in.Settings{ViewDistance: int8(random.IntN(256) - 128), ChatMode: uint8(random.IntN(5)), SkinParts: uint8(random.IntN(256))}
		case 3:
			return in.BatchDone{ChunksPerTick: float32(hostile(random))}
		case 4:
			return in.Chat{Text: "hello"}
		case 5:
			return in.Suggest{Line: "/x \xff"}
		case 6:
			return in.Use{Seq: random.Int32()}
		case 7:
			return in.VehicleMove{Pos: geom.Vec3{X: at.X}}
		case 8, 9, 10:
			return in.Loaded{}
		case 11, 12, 13:
			return in.TeleportDone{ID: c.walk.pending, Pos: at}
		default:
			return in.Move{Pos: geom.Vec3{X: at.X + random.Float64() - 0.5, Y: at.Y, Z: at.Z + random.Float64() - 0.5}, Rot: geom.Rot{Yaw: random.Float32() * 900}, HasPos: true, HasRot: true, OnGround: true}
		}
	}
	rounds := 20_000
	if raceEnabled || testing.Short() {
		rounds = 2_000
	}
	joins := 0
	for range rounds {
		if random.IntN(30) == 0 {
			a := r.attempt(fmt.Sprint("P", random.IntN(8)))
			if r.admit(a).OK && random.IntN(9) > 0 {
				if c, err := r.connect(context.Background(), a, in.Settings{ViewDistance: int8(random.IntN(6))}); err == nil {
					joins++
					screens = append(screens, &screen{client: c})
				}
			}
		}
		for _, s := range screens {
			for range random.IntN(4) {
				s.Push(message(s))
				s.Push(in.TickEnd{})
			}
			if random.IntN(300) == 0 {
				s.Closed(nil)
			}
		}
		if random.IntN(200) == 0 {
			r.Change(func(s *Settings) { s.View = int32(random.IntN(9)) })
		}
		r.step()
		for _, s := range screens {
			s.update()
		}
		screens = slices.DeleteFunc(screens, func(s *screen) bool {
			if s.Gone() && s.returns && s.link.Addr.IsValid() && random.IntN(2) == 0 {
				a := port.LoginAttempt{Profile: s.profile, Remote: s.link.Addr}
				if c, err := r.connect(context.Background(), a, in.Settings{ViewDistance: 3}); err == nil {
					*s = screen{client: c}
					return false
				}
			}
			return s.Gone()
		})
		for id, p := range r.byBody {
			if p.gone || p.body.ID != id || r.byID[p.profile.ID] != p || p.level.Ents.ByID(id) != p.body || r.game.levelOf(p.body) != p.level {
				t.Fatalf("%s is out of order", p.Login())
			}
		}
		if t.Failed() {
			t.FailNow()
		}
	}
	r.Disconnect(text.Plain("bye"))
	r.steps(2)
	r.passes.mu.Lock()
	clear(r.passes.list)
	r.passes.mu.Unlock()
	r.checkEmpty()
	t.Logf("%d joins", joins)
}
