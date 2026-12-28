package blocks

import (
	"github.com/sirin-interact/gopher/internal/app/play/machine"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// drive says when a command block runs its command, as clients number it.
type drive uint8

const (
	chained   drive = iota // after the block before it
	repeating              // in every tick
	impulse                // once when it gets power
)

var driveBlocks = [...]key.Key{chained: "chain_command_block", repeating: "repeating_command_block", impulse: "command_block"}

// commandData is what a command block knows.
type commandData struct {
	machine.Machine
	powered, always bool
	met             bool // the block behind it has worked
}

func newCommand(l *level, _ pos, s state) entityData {
	return &commandData{Machine: machine.New(true), always: l.b.driveOf(s) == chained}
}

func readCommand(_ *Blocks, saved *nbt.Compound) entityData {
	d := &commandData{Machine: machine.Read(saved)}
	d.powered, _ = saved.Bool("powered")
	d.always, _ = saved.Bool("auto")
	d.met, _ = saved.Bool("conditionMet")
	return d
}

func (d *commandData) Save(into *nbt.Compound) {
	d.Machine.Save(into)
	into.PutBool("powered", d.powered).PutBool("conditionMet", d.met).PutBool("auto", d.always)
}

func (b *Blocks) driveOf(s state) drive {
	id := b.table.Block(s)
	for i := range b.drives {
		if b.drives[i] == id {
			return drive(i)
		}
	}
	return impulse
}

func (l *level) commandAt(p pos) *commandData {
	if e := l.entity(p); e != nil {
		d, _ := e.Data.(*commandData)
		return d
	}
	return nil
}

// allows finds out whether the block behind a conditional one has worked.
func (l *level) allows(p pos, s state, d *commandData) bool {
	d.met = true
	if l.b.table.Is(s, block.Conditional) {
		behind := l.commandAt(block.Next(p, block.Opposite(l.b.table.Facing(s))))
		d.met = behind != nil && behind.Successes > 0
	}
	return d.met
}

func followCommand(l *level, p pos, s state, c *placing) {
	d := l.commandAt(p)
	if d == nil {
		return
	}
	if l.entity(p).Extra == nil { // the item has no command of its own
		d.Tracks = l.flag("minecraft:send_command_feedback")
	}
	l.powerCommand(p, s, d)
}

func updateCommand(l *level, p pos, s state, _ registry.ID, _ bool) {
	if d := l.commandAt(p); d != nil {
		l.powerCommand(p, s, d)
	}
}

func (l *level) powerCommand(p pos, s state, d *commandData) {
	on := l.powered(p)
	if on == d.powered {
		return
	}
	if d.powered = on; on && !d.always && l.b.driveOf(s) != chained {
		l.allows(p, s, d)
		l.schedule(p, s, 1)
	}
	l.touched(p)
}

func tickCommand(l *level, p pos, s state) {
	d := l.commandAt(p)
	if d == nil {
		return
	}
	how := l.b.driveOf(s)
	met := d.met
	if how == repeating {
		l.allows(p, s, d)
	}
	switch {
	case how == chained:
		return
	case met:
		l.command(p, s, d)
	case l.b.table.Is(s, block.Conditional):
		d.Successes = 0
	}
	if now := l.get(p); how == repeating && l.commandAt(p) == d && l.b.table.Block(now) == l.b.table.Block(s) && (d.powered || d.always) {
		l.schedule(p, now, 1)
	}
	l.touched(p)
}

// command runs a block and the chain that begins at its front.
func (l *level) command(p pos, s state, d *commandData) {
	if d.Command == "" {
		d.Successes = 0
	} else {
		d.Run(l.machines(), l.machineAt(p, s), l.world.Time)
	}
	most := l.rule("minecraft:max_command_sequence_length")
	way, left := l.b.table.Facing(s), most
	for ; left > 0; left-- {
		p = block.Next(p, way)
		s = l.get(p)
		d := l.commandAt(p)
		if d == nil || l.b.driveOf(s) != chained {
			return
		}
		if d.powered || d.always {
			if l.allows(p, s, d) {
				if !d.Run(l.machines(), l.machineAt(p, s), l.world.Time) {
					return
				}
				l.touched(p)
			} else if l.b.table.Is(s, block.Conditional) {
				d.Successes = 0
			}
		}
		way = l.b.table.Facing(s)
	}
	l.b.env.Log.Warnf("A chain of command blocks near %d %d %d is longer than %d blocks, the rest does not run", p.X, p.Y, p.Z, most)
}

// machines is nil while the game rule keeps commands in blocks from running.
func (l *level) machines() machine.Runner {
	if !l.flag("minecraft:command_blocks_work") {
		return nil
	}
	return l.b.env.Machines
}

func (l *level) machineAt(p pos, s state) machine.Place {
	at := block.Middle(p)
	return machine.Place{Level: l.Level, Pos: at, Block: p, Rot: geom.Rot{Yaw: yawOf(l.b.table.Facing(s))}}
}

// yawOf is where somebody looks who faces a side.
func yawOf(f face) float32 {
	switch f {
	case geom.West:
		return 90
	case geom.North:
		return 180
	case geom.East:
		return 270
	}
	return 0
}

func commandMeasure(l *level, p pos, _ state) int {
	if d := l.commandAt(p); d != nil {
		return int(min(max(d.Successes, 0), fullPower))
	}
	return 0
}

func useCommand(l *level, p pos, s state, c *Click) result {
	d := l.commandAt(p)
	if d == nil || !c.By.Builds(p, s) {
		return passed
	}
	c.By.Open(l.place(p, s), Window{Kind: CommandEditor})
	return done
}

// Order is what the editor of a command block asks for.
type Order struct {
	Pos                         geom.BlockPos
	Command                     string
	Mode                        uint8 // as clients number them
	Tracks, Conditional, Always bool
}

// Command changes a command block. It reports false when there is none.
func (b *Blocks) Command(l *tick.Level, o *Order) bool {
	lvl := b.of(l)
	d := lvl.commandAt(o.Pos)
	if d == nil || int(o.Mode) >= len(driveBlocks) || b.drives[o.Mode] == registry.None {
		return false
	}
	was := lvl.get(o.Pos)
	s := b.table.Put(b.table.Copy(was, b.table.Default(b.drives[o.Mode])), block.Conditional, o.Conditional)
	if s != was {
		lvl.set(o.Pos, s, 0)
		if lvl.get(o.Pos) != s {
			return false
		}
		if now := lvl.commandAt(o.Pos); now == nil {
			return false
		} else if now != d {
			*now = *d
			d = now
		}
	}
	d.SetCommand(o.Command)
	d.Track(o.Tracks)
	started := o.Always && !d.always && !d.powered
	d.always = o.Always
	if started || b.table.Block(was) != b.table.Block(s) && drive(o.Mode) == repeating && (d.powered || d.always) {
		lvl.startCommand(o.Pos, s, d)
	}
	lvl.touched(o.Pos)
	return true
}

// startCommand lets a block run in the next tick that does not wait for the one before it.
func (l *level) startCommand(p pos, s state, d *commandData) {
	if l.b.driveOf(s) != chained && !l.waits(p, s) {
		l.allows(p, s, d)
		l.schedule(p, s, 1)
	}
}

// CommandData returns what the editor of a command block shows, or nil without one.
func (b *Blocks) CommandData(l *tick.Level, at geom.BlockPos) (kind registry.ID, data *nbt.Compound) {
	lvl := b.of(l)
	if lvl.commandAt(at) == nil {
		return registry.None, nil
	}
	return lvl.entity(at).Type, visible(b.EntityData(l, at))
}

// useLight makes a light block brighter.
func useLight(l *level, p pos, s state, c *Click) result {
	if !c.By.Master() {
		return passed
	}
	l.set(p, l.b.table.With(s, block.Level, (l.b.table.Get(s, block.Level)+1)&15), 0)
	return done
}
