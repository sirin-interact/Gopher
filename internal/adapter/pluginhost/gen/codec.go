// Package gen translates between bridge messages and the Go types of the IDL.
package gen

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/msg"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
)

//go:generate go run ../../../../tools/bridgegen -root ../../../..

// Thread is the thread class of an op.
type Thread uint8

const (
	Main Thread = iota
	Sync
	Free
)

type Op struct {
	Name   string
	Thread Thread
	Loads  bool
	Oneway bool

	run func(plugapi.Core, *msg.Reader, *msg.Writer) error
}

// Run decodes the arguments, calls core and writes the result to res.
func (o *Op) Run(core plugapi.Core, args *msg.Reader, res *msg.Writer) error {
	return o.run(core, args, res)
}

// FindOp returns nil for a number the IDL does not have.
func FindOp(number uint16) *Op {
	if int(number) >= len(ops) || ops[number].run == nil {
		return nil
	}
	return &ops[number]
}

type Event struct {
	Name  string
	Async bool

	write func(*msg.Writer, event.Event) bool
	read  func(*msg.Reader, event.Event) error
}

// FindEvent returns nil for a number the IDL does not have.
func FindEvent(k event.Kind) *Event {
	if int(k) >= len(events) || events[k].write == nil {
		return nil
	}
	return &events[k]
}

func (e *Event) Write(res *msg.Writer, ev event.Event) error {
	if !e.write(res, ev) {
		return fmt.Errorf("event %s has the unexpected type %T", e.Name, ev)
	}
	return nil
}

// ReadAnswer applies the fields a handler changed to ev.
func (e *Event) ReadAnswer(args *msg.Reader, ev event.Event) error { return e.read(args, ev) }

// CallName returns the name of a call or note, or an empty string.
func CallName(number uint16) string { return calls[number] }

// Transport carries calls and notes to the plugin host.
type Transport interface {
	Begin() *msg.Writer
	Call(number uint16) (*msg.Reader, error)
	End(answer *msg.Reader) error
	Note(number uint16) error
}

// Client implements plugapi.Host.
type Client struct{ T Transport }

func writeList[T any](res *msg.Writer, list []T, one func(*msg.Writer, T)) {
	res.U32(uint32(len(list)))
	for _, v := range list {
		one(res, v)
	}
}

func readList[T any](args *msg.Reader, size int, one func(*msg.Reader) T) []T {
	list := make([]T, args.Count(size))
	for i := range list {
		list[i] = one(args)
	}
	return list
}

func writeOpt[T any](res *msg.Writer, v *T, one func(*msg.Writer, T)) {
	res.Bool(v != nil)
	if v != nil {
		one(res, *v)
	}
}

func readOpt[T any](args *msg.Reader, one func(*msg.Reader) T) *T {
	if !args.Bool() {
		return nil
	}
	v := one(args)
	return &v
}

func writeOptNBT(res *msg.Writer, v any) {
	res.Bool(v != nil)
	if v != nil {
		res.NBT(v)
	}
}

func readOptNBT(args *msg.Reader) any {
	if !args.Bool() {
		return nil
	}
	return args.NBT()
}
