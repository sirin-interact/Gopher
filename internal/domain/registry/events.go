package registry

import "fmt"

// LevelEvent holds a number of the loaded version. Look it up by name, because versions differ.
type LevelEvent struct{ Number int32 }

// EntityEvent holds a number of the loaded version. Look it up by name, because versions differ.
type EntityEvent struct{ Number int8 }

// LevelEvent finds an event by the name of its constant in the newest version, and fails when the loaded one lacks it.
func (d *Data) LevelEvent(name string) (LevelEvent, error) {
	return event(d, d.LevelEvents, "level event", name)
}

// EntityEvent finds an event by the name of its constant in the newest version, and fails when the loaded one lacks it.
func (d *Data) EntityEvent(name string) (EntityEvent, error) {
	return event(d, d.EntityEvents, "entity event", name)
}

func event[T any](d *Data, events map[string]T, kind, name string) (T, error) {
	e, ok := events[name]
	if !ok {
		return e, fmt.Errorf("version %s has no %s %s", d.Version.Name, kind, name)
	}
	return e, nil
}
