package vm

// What is still to be written. Each part takes its functions out of this file and puts them where the comment says.

// gc.go

// makeRoom collects what is dead when there was no room for size bytes. False when that is of no use.
func (vm *VM) makeRoom(t *Thread, size uint32) bool { return false }
