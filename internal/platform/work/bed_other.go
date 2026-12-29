//go:build !linux

package work

import "time"

const (
	// Rising is how long before their work workers have to be woken.
	Rising = 300 * time.Microsecond
	// Patience is how long workers without work stay awake.
	Patience = 250 * time.Microsecond
)

func yield() {}

// bed is where one worker sleeps.
type bed struct{ woken chan struct{} }

func (b *bed) prepare() { b.woken = make(chan struct{}, 1) }
func (b *bed) sleep()   { <-b.woken }
func (b *bed) wake()    { b.woken <- struct{}{} }
func (b *bed) close()   {}
