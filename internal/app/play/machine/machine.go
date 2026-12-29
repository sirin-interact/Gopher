// Package machine holds the commands in blocks and minecarts.
package machine

import (
	"time"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Machine is a command that a block or minecart keeps.
type Machine struct {
	Command   string
	Name      *text.Text // nil for the usual one
	Successes int32      // of the last run
	Tracks    bool       // it keeps what the command says
	Output    *text.Text // the last thing the command said, nil for nothing

	once bool  // it runs only once in a tick
	last int64 // game time of the last run
}

// Place is where a machine stands.
type Place struct {
	Level *tick.Level
	Pos   geom.Vec3
	Rot   geom.Rot
	Block geom.BlockPos
	Cart  *entity.Entity // nil for a block
}

// Runner carries out commands.
type Runner interface {
	// Run returns how often the command of a machine has worked.
	Run(m *Machine, at Place) int32
}

const never = -1

// New returns a machine without a command.
func New(tracks bool) Machine { return Machine{Tracks: tracks, once: true, last: never} }

// Read reads the saved form.
func Read(c *nbt.Compound) Machine {
	m := New(true)
	m.Command, _ = c.String("Command")
	m.Successes, _ = c.Int32("SuccessCount")
	if v, ok := c.Get("CustomName"); ok {
		m.Name = &text.Text{Value: v}
	}
	if on, ok := c.Bool("TrackOutput"); ok {
		m.Tracks = on
	}
	if v, ok := c.Get("LastOutput"); ok && m.Tracks {
		m.Output = &text.Text{Value: v}
	}
	if on, ok := c.Bool("UpdateLastExecution"); ok {
		m.once = on
	}
	if at, ok := c.Int64("LastExecution"); ok && m.once {
		m.last = at
	}
	return m
}

// Save writes everything but the name, which a minecart keeps like all entities.
func (m *Machine) Save(into *nbt.Compound) {
	into.Put("Command", m.Command).Put("SuccessCount", m.Successes).PutBool("TrackOutput", m.Tracks).PutBool("UpdateLastExecution", m.once)
	into.Delete("LastOutput")
	into.Delete("LastExecution")
	if m.Tracks && m.Output != nil {
		into.Put("LastOutput", m.Output.Value)
	}
	if m.once && m.last != never {
		into.Put("LastExecution", m.last)
	}
}

// SetCommand gives the machine another command.
func (m *Machine) SetCommand(line string) { m.Command, m.Successes = line, 0 }

// Track says whether the machine keeps what the command says.
func (m *Machine) Track(on bool) {
	if m.Tracks = on; !on {
		m.Output = nil
	}
}

// Run runs the command at a game time. It reports false when it has done so in this tick already. r is nil while commands in
// machines are switched off.
func (m *Machine) Run(r Runner, at Place, now int64) bool {
	if m.once && m.last == now {
		return false
	}
	m.Successes = 0
	if m.last = never; m.once {
		m.last = now
	}
	if m.Command != "" && r != nil {
		m.Output = nil
		m.Successes = r.Run(m, at)
	}
	return true
}

// Say keeps something that the command says.
func (m *Machine) Say(t text.Text) {
	if m.Tracks {
		m.Output = &text.Text{Value: nbt.NewCompound().Put("text", time.Now().Format("[15:04:05] ")).Put("extra", nbt.NewList(nbt.CompoundKind, whole(t)))}
	}
}

// whole returns a text as a compound, because a list has room for one kind of values only.
func whole(t text.Text) *nbt.Compound {
	if c, ok := t.Value.(*nbt.Compound); ok {
		return c
	}
	if list, ok := t.Value.(*nbt.List); ok {
		return nbt.NewCompound().Put("text", "").Put("extra", list)
	}
	plain, _ := t.Value.(string)
	return nbt.NewCompound().Put("text", plain)
}
