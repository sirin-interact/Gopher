package cmds

import "github.com/sirin-interact/gopher/internal/domain/key"

// frame is one run of a function, or a line outside of all functions.
type frame struct {
	ended, ok bool
	result    int
	times     int     // it has returned, more than once when many sources did in one line
	level     int     // how far in it is in a trace
	name      key.Key // of the function
	asker     *Source // is told what the function returns, may be nil
	told      bool
	wants     []func(ok bool, result int)
}

func (f *frame) end(ok bool, result int) { f.ended, f.ok, f.result = true, ok, result }

// inside is the level of a function that a line in f calls. The server itself has no frame.
func (f *frame) inside() int {
	if f == nil {
		return 1
	}
	return f.level + 1
}

// returns ends f for good and tells what it returns.
func (c *Commands) returns(f *frame, ok bool, result int) {
	f.end(ok, result)
	f.times++
	c.tellReturn(f)
}

func (c *Commands) tellReturn(f *frame) {
	f.told = true
	if f.asker != nil {
		c.report(f.asker, "commands.function.result", f.name, f.result)
	}
}
