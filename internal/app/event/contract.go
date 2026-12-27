// Package event defines what plugins and other listeners can observe or change. The event structs are generated
// from bridge/idl/bridge.idl into gen.go: one struct per event, fields marked mut are written back by handlers.
package event

import "context"

// Kind is the event number in the IDL. It is also the bit in the subscription bitmap.
type Kind uint16

type Event interface{ Kind() Kind }

// Cancellable events embed Cancel.
type Cancel struct{ Cancelled bool }

// Deny is what the bus calls when no handler can answer any more. Events with another kind of veto have their own Deny.
func (c *Cancel) Deny() { c.Cancelled = true }

// Bus is called by game code.
type Bus interface {
	// Wants is one atomic load. Call it before building an event that has no other user.
	Wants(Kind) bool
	// Fire runs all handlers and returns. Tick goroutine only, never inside a parallel phase.
	// The world may look different afterwards: look every column, section and entity up again.
	Fire(Event)
	// FireAsync is for all other goroutines. It fails when the plugin host is gone or the deadline passes.
	FireAsync(context.Context, Event) error
}
