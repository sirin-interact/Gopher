//go:build amd64 || arm64

package vm

// guard is where Go writes stackPreempt when it wants the goroutine that calls this to stop. Compiled loops look there, and it is how the VM
// stops them as well: Go takes the mark for one of its own, and lets another goroutine run.
//
//go:noescape
func guard() *uintptr
