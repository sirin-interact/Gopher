package plugapi

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/play/machine"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Operator is a command block or its minecart while it runs a command.
type Operator interface {
	cmds.Sender
	Source() *cmds.Source
	Place() machine.Place
}

// machinist remembers how often the command has worked.
type machinist struct {
	Operator
	core   bool       // a command of the core has run
	worked int32      // so often it did what it should
	late   *text.Text // see guests.answer
}

func (m *machinist) run(c *cmds.Commands, line string, outside func(string) (bool, error)) (ok bool) {
	src := m.Source()
	m.core, m.worked, src.Tally, src.Outside = true, 0, &m.worked, outside
	_, ok = c.Run(src, line)
	return ok
}

// OperatorRun lets the plugins and the commands of the core run a line for a command block. It returns how often that worked.
func (a *API) OperatorRun(who Operator, line string) int32 {
	m := &machinist{Operator: who}
	var id int32
	if cart := who.Place().Cart; cart != nil {
		id = idOf(cart)
		a.guests.enterAs(id, m)
		defer a.guests.leave(id)
	} else {
		id = a.guests.enterBlock(m)
	}
	known, err := a.opt.Host().Command(id, line)
	if err != nil { // the commands of the game go on without plugins
		m.run(a.game.Commands, line, nil)
		return m.worked
	}
	switch {
	case !known:
		a.unknown(id, line, who.Send)
		return 0
	case m.core:
		return m.worked
	}
	return 1
}

// SignRun lets a player run the command of a sign. It returns what the core has to run with the rights of the sign, or nothing.
func (a *API) SignRun(p *entities.Player, at geom.BlockPos, front bool, line string) string {
	left, err := a.opt.Host().SignCommand(idOf(p.Entity), at, front, line)
	switch {
	case err != nil: // the commands of the game go on without plugins
		return line
	case left == nil:
		return ""
	}
	return *left
}

// SenderBlock tells which block sends a command.
func (o ops) SenderBlock(sender int32) (*SenderBlock, error) {
	m, ok := o.api.guests.find(sender).(*machinist)
	if !ok || m.Place().Cart != nil {
		return nil, nil
	}
	at := m.Place()
	return &SenderBlock{W: int32(at.Level.Index), Block: at.Block, Name: m.Name()}, nil
}

// TickPace tells how time passes.
func (o ops) TickPace() (Pace, error) {
	if o.api.game.Pace == nil {
		return Pace{Rate: float32(tick.UsualRate)}, nil
	}
	p := o.api.game.Pace.Pace()
	return Pace{Rate: float32(p.Rate), Frozen: p.Frozen, Steps: int32(p.Steps), Sprint: int32(p.Sprint)}, nil
}

// TickChange lets time pass in another way.
func (o ops) TickChange(what uint8, v float32) (bool, error) {
	p := o.api.game.Pace
	if p == nil {
		return false, nil
	}
	switch PaceChange(what) {
	case PaceChangeRate:
		if !(v >= tick.SlowRate && v <= tick.FastRate) {
			return false, fmt.Errorf("%w: a tick rate of %v", ErrArgument, v)
		}
		p.SetRate(float64(v))
		return true, nil
	case PaceChangeFrozen:
		p.Freeze(v != 0)
		return true, nil
	case PaceChangeStep:
		return p.Step(int(v)), nil
	case PaceChangeStopStep:
		return p.StopStep(), nil
	case PaceChangeSprint:
		return p.Sprint(int(v)), nil
	case PaceChangeStopSprint:
		return p.StopSprint(), nil
	}
	return false, fmt.Errorf("%w: a change of the kind %d", ErrArgument, what)
}
