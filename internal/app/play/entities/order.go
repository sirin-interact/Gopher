package entities

import (
	"github.com/sirin-interact/gopher/internal/app/play/machine"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	orderClass = "MinecartCommandBlock"
	orderPause = 4 // ticks between two runs over activator rails
)

// orderOf reads the command of a minecart. One that is not the same as before has not worked yet.
func orderOf(c *nbt.Compound, before string) *machine.Machine {
	m := machine.Read(c)
	if m.Command != before {
		m.Successes = 0
	}
	return &m
}

func (s *Entities) orderSlots(e *entity.Entity) (command, output entity.Slot) {
	return s.Types.Of(e.Type, orderClass, "DATA_ID_COMMAND_NAME"), s.Types.Of(e.Type, orderClass, "DATA_ID_LAST_OUTPUT")
}

// showOrder tells the clients what the editor of a minecart shows.
func (s *Entities) showOrder(e *entity.Entity, x *Cart) {
	command, output := s.orderSlots(e)
	e.Set(command, x.order.Command)
	said := text.Plain("")
	if x.order.Output != nil {
		said = *x.order.Output
	}
	e.Replace(output, said)
}

// readOrder takes over what plugins have changed of what clients see.
func (s *Entities) readOrder(e *entity.Entity, x *Cart) {
	command, output := s.orderSlots(e)
	x.order.Command, _ = e.Meta[command].(string)
	x.order.Output = nil
	if said, ok := e.Meta[output].(text.Text); ok && said.Value != "" && x.order.Tracks {
		x.order.Output = &said
	}
}

// OrderIn returns how often the command of the first minecart inside of a box has worked the last time.
func (s *Entities) OrderIn(l *tick.Level, in geom.AABB) (successes int32, ok bool) {
	r := s.rooms[l.Index]
	if !r.has(s.classes[orderClass]) {
		return 0, false
	}
	r.ents.InBox(in, func(e *entity.Entity) bool {
		if x, is := e.Logic.(*Cart); is && x.order != nil && alive(e) {
			successes, ok = x.order.Successes, true
		}
		return !ok
	})
	return successes, ok
}

func (s *Entities) runOrder(l *tick.Level, e *entity.Entity, x *Cart) {
	r := s.env.Machines
	if !s.rule(l, "minecraft:command_blocks_work") {
		r = nil
	}
	s.readOrder(e, x)
	x.order.Name, _ = e.Meta[s.known.customName].(*text.Text)
	at := e.Body.Pos
	x.order.Run(r, machine.Place{Level: l, Pos: at, Rot: geom.Rot{Yaw: e.Body.Rot.Yaw, Pitch: e.Body.Rot.Pitch}, Block: blockAt(at), Cart: e}, int64(s.clock))
	if alive(e) {
		s.showOrder(e, x)
	}
}

// Order changes the command of a minecart. It reports false when e has none.
func (s *Entities) Order(e *entity.Entity, command string, tracks bool) bool {
	x, ok := entityLogic[*Cart](e)
	if !ok || x.order == nil {
		return false
	}
	s.readOrder(e, x)
	x.order.SetCommand(command)
	x.order.Track(tracks)
	s.showOrder(e, x)
	return true
}
