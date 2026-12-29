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

// machinist remembers whether the command has worked.
type machinist struct {
	Operator
	failed bool
	late   *text.Text // see guests.answer
}

// OperatorRun lets the plugins and the commands of the core run a line for a command block. It reports whether that worked.
func (a *API) OperatorRun(who Operator, line string) bool {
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
		_, ok := a.game.Commands.Run(who.Source(), line)
		return ok
	}
	if !known {
		a.unknown(id, line, who.Send)
	}
	return known && !m.failed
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
