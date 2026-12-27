// Package buf holds pooled, reference counted frames.
package buf

import "sync/atomic"

// Frame is an encoded, compressed, length-prefixed packet. It is immutable after publication and never encrypted in place.
type Frame struct {
	B    []byte
	Refs atomic.Int32
	Size uint8
}
