package feature

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// ErrUnsupported is what every error about something wraps that this package does not know, such as a new type of feature.
var ErrUnsupported = errors.New("not supported")

// object reads the fields of a JSON object one after the other. The first mistake stays, so that one look at end is enough.
type object struct {
	fields map[string]json.RawMessage
	kind   string // the type without minecraft:
	err    error
}

// open reads an object whose type is in the field named by key, such as type or predicate_type. The key may be "" for objects without one.
func open(raw json.RawMessage, key string) *object {
	o := &object{}
	if err := json.Unmarshal(raw, &o.fields); err != nil || o.fields == nil {
		o.fail(fmt.Errorf("%.60s is no object", raw))
		return o
	}
	if key != "" {
		o.kind = strings.TrimPrefix(o.text(key), "minecraft:")
	}
	return o
}

func (o *object) fail(err error) {
	if o.err == nil && err != nil {
		o.err = err
	}
}

func (o *object) has(name string) bool { _, ok := o.fields[name]; return ok }

// raw takes a field. A missing one is a mistake.
func (o *object) raw(name string) json.RawMessage {
	v, ok := o.fields[name]
	if !ok {
		o.fail(fmt.Errorf("%s has no %s", o.kind, name))
		return json.RawMessage("null")
	}
	delete(o.fields, name)
	return v
}

func take[T any](o *object, name string, usual []T) (v T) {
	if len(usual) > 0 && !o.has(name) {
		return usual[0]
	}
	if raw := o.raw(name); o.err == nil {
		if err := json.Unmarshal(raw, &v); err != nil {
			o.fail(fmt.Errorf("%s: %s: %w", o.kind, name, err))
		}
	}
	return v
}

// The methods below take a field of one form. A value after the name stands for a missing field.

func (o *object) integer(name string, usual ...int32) int32 {
	v := take(o, name, usual)
	o.within(name, v, v, largest)
	return v
}

// largest is the largest number that a file may ask for. Those of the game have at most 2032, and what a datapack wants beyond is left to others, as it
// could take all memory or never end.
const largest = 4096

// within refuses a range of numbers that goes beyond most in either direction.
func (o *object) within(name string, low, high, most int32) {
	if low < -most || high > most {
		o.fail(fmt.Errorf("%s: %s from %d to %d is too much: %w", o.kind, name, low, high, ErrUnsupported))
	}
}

// size takes a number of blocks that a feature goes through one after the other.
func (o *object) size(name string, usual ...int32) int32 {
	v := take(o, name, usual)
	o.sized(name, v, v)
	return v
}

// sizes does the same for random numbers.
func (o *object) sizes(name string, usual ...int32) ints {
	v := o.ints(name, usual...)
	if v != nil {
		low, high := v.span()
		o.sized(name, low, high)
	}
	return v
}

func (o *object) sized(name string, low, high int32) {
	if o.within(name, low, high, largestSize); low < 0 {
		o.fail(fmt.Errorf("%s: %s from %d: %w", o.kind, name, low, ErrUnsupported))
	}
}

// largestSize is the largest size of a feature.
const largestSize = 64

func (o *object) number(name string, usual ...float64) float64 { return take(o, name, usual) }

func (o *object) flag(name string, usual ...bool) bool { return take(o, name, usual) }

func (o *object) text(name string, usual ...string) string { return take(o, name, usual) }

func (o *object) place(name string, usual ...[3]int32) [3]int32 { return take(o, name, usual) }

func (o *object) list(name string) []json.RawMessage { return take[[]json.RawMessage](o, name, nil) }

// oneOrMore takes a list, or a single thing that stands for a list of one.
func (o *object) oneOrMore(name string) []json.RawMessage {
	raw := o.raw(name)
	if text := bytes.TrimSpace(raw); len(text) > 0 && (text[0] == '{' || text[0] == '"') {
		return []json.RawMessage{raw}
	}
	var all []json.RawMessage
	if err := json.Unmarshal(raw, &all); err != nil {
		o.fail(fmt.Errorf("%s: %s: %w", o.kind, name, err))
	}
	return all
}

// names takes a field that is one name or a list of them. A tag begins with #.
func (o *object) names(name string) []string {
	raw := o.raw(name)
	if o.err != nil {
		return nil
	}
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return []string{one}
	}
	var all []string
	if err := json.Unmarshal(raw, &all); err != nil {
		o.fail(fmt.Errorf("%s: %s: %w", o.kind, name, err))
	}
	return all
}

// end returns the first mistake. Fields that nobody took are one.
func (o *object) end() error {
	if o.err == nil && len(o.fields) > 0 {
		var left []string
		for n := range o.fields {
			left = append(left, n)
		}
		slices.Sort(left)
		return fmt.Errorf("%w: %s with %s", ErrUnsupported, o.kind, strings.Join(left, ", "))
	}
	return o.err
}

// unknown is the mistake of a type that this package does not have.
func (o *object) unknown(what string) error {
	if o.err != nil {
		return o.err
	}
	return fmt.Errorf("%w: the %s %q", ErrUnsupported, what, o.kind)
}
