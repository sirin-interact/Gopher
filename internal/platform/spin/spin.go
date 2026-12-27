// Package spin holds the processor hint for short busy waits.
package spin

// Pause executes n pause instructions. One takes roughly 10 to 50 ns, depending on the processor.
//
//go:noescape
func Pause(n uint32)
