package plugapi

import (
	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/play/machine"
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

// SenderBlock tells which block sends a command.
func (o ops) SenderBlock(sender int32) (*SenderBlock, error) {
	m, ok := o.api.guests.find(sender).(*machinist)
	if !ok || m.Place().Cart != nil {
		return nil, nil
	}
	at := m.Place()
	return &SenderBlock{W: int32(at.Level.Index), Block: at.Block, Name: m.Name()}, nil
}
