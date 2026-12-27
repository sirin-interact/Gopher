// Package item holds item stacks and their components.
package item

import "github.com/sirin-interact/gopher/internal/domain/registry"

// Stack is a value. The empty stack is the zero value.
type Stack struct {
	Item  registry.ID
	Count int32
	Patch *Patch // nil when the stack has only default components
}

// Patch is immutable and shared between stacks. Change it by building a new one.
type Patch struct {
	Set     []Value // sorted by component id
	Removed []registry.ID
}

// Value keeps the persistent form of a component. The dynamic type of Data is one of the nbt value types, bool, Opaque or Unit.
// bool, int8, float32 and float64 stay distinct because the client's component hash depends on them.
type Value struct {
	Type registry.ID
	Data any
}

// Opaque is a component without a Go type: network bytes, sent back unchanged.
type Opaque []byte

type Unit struct{}
