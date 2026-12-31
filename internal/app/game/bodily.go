package game

import (
	"time"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/clock"
)

// display shows something to players for a command.
type display struct{ *Game }

func (display) Show(p cmds.Player, m out.Message) { personIn(p).Send(m) }

func (d display) ShowAll(to []cmds.Player, m out.Message) {
	if len(to) == 1 {
		d.Show(to[0], m)
		return
	}
	f := d.publisher.Frame(m)
	if f == nil {
		return
	}
	defer f.Release()
	for _, p := range to {
		personIn(p).Queue(f)
	}
}

// bodily is what commands do to beings and their pockets.
type bodily struct{ *Game }

func (b bodily) Hurt(e *entity.Entity, damage registry.ID, amount float32, at *geom.Vec3, direct, by *entity.Entity) bool {
	return b.entities.Hurt(e, entities.Source{Type: damage, By: by, Direct: direct, At: at}, amount)
}

func (bodily) Attributes(e *entity.Entity) cmds.Attributes {
	if l := entities.LivingOf(e); l != nil {
		return &l.Attributes
	}
	return nil
}

func (b bodily) Ride(rider, vehicle *entity.Entity) bool { return b.entities.Ride(rider, vehicle) }
func (b bodily) Dismount(rider *entity.Entity) bool      { return b.entities.Dismount(rider) }

const (
	perSecond = 20
	pulses    = 15 * 60 // seconds that the rates look back
)

// pulse remembers when each second of the game began.
type pulse struct {
	began [pulses + 1]time.Duration
	n     int
}

func (p *pulse) beat(tick uint64) {
	if tick%perSecond == 0 {
		p.began[p.n%len(p.began)] = clock.Now()
		p.n++
	}
}

// rate returns the ticks per second over the last seconds of the game.
func (p *pulse) rate(seconds int) float64 {
	seconds = min(seconds, p.n-1, pulses)
	if seconds < 1 {
		return perSecond
	}
	last := p.n - 1
	took := p.began[last%len(p.began)] - p.began[(last-seconds)%len(p.began)]
	return min(float64(seconds*perSecond)/max(took.Seconds(), 1e-3), perSecond)
}

func (g *Game) rates() cmds.Rates {
	stats := g.opt.Engine.Stats()
	return cmds.Rates{TPS: [3]float64{g.pulse.rate(60), g.pulse.rate(5 * 60), g.pulse.rate(15 * 60)}, MSPT: stats.MSPT, Least: stats.Least, Most: stats.Most}
}
