package feature

import (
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

func (o *object) integer(name string, usual ...int32) int32 { return take(o, name, usual) }

func (o *object) number(name string, usual ...float64) float64 { return take(o, name, usual) }

func (o *object) flag(name string, usual ...bool) bool { return take(o, name, usual) }

func (o *object) text(name string, usual ...string) string { return take(o, name, usual) }

func (o *object) place(name string, usual ...[3]int32) [3]int32 { return take(o, name, usual) }

func (o *object) list(name string) []json.RawMessage { return take[[]json.RawMessage](o, name, nil) }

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
