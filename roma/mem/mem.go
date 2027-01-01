// Package mem has the space of 4 GiB in which all Java objects and stacks of a VM live.
package mem

import "unsafe"

// Size of a space in bytes.
const Size = 1 << 32

// Space is reserved as a whole and never moves. Only what has been committed may be touched.
type Space struct {
	base unsafe.Pointer
}

// Base is the address of offset 0.
func (s *Space) Base() unsafe.Pointer { return s.base }
