package cmds

// frame is one run of a function, or a line outside of all functions.
type frame struct {
	ended, ok bool
	result    int
}

func (f *frame) end(ok bool, result int) { f.ended, f.ok, f.result = true, ok, result }
