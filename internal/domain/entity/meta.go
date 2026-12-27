package entity

// Set changes a metadata field. Nil stands for its default. v must be comparable.
func (e *Entity) Set(s Slot, v any) {
	if int(s) < len(e.Meta) && e.Meta[s] != v {
		e.Replace(s, v)
	}
}

// Replace is Set for values that cannot be compared, such as lists.
func (e *Entity) Replace(s Slot, v any) {
	if int(s) < len(e.Meta) {
		e.Meta[s] = v
		e.MetaDirt |= 1 << s
	}
}

// SetInt and SetFloat allocate only when the value changes.
func (e *Entity) SetInt(s Slot, v int32) {
	if int(s) >= len(e.Meta) {
		return
	}
	if old, ok := e.Meta[s].(int32); !ok || old != v {
		e.Replace(s, v)
	}
}

func (e *Entity) SetFloat(s Slot, v float32) {
	if int(s) >= len(e.Meta) {
		return
	}
	if old, ok := e.Meta[s].(float32); !ok || old != v {
		e.Replace(s, v)
	}
}

// Flag returns one bit of a byte field.
func (e *Entity) Flag(s Slot, bit uint8) bool {
	if int(s) >= len(e.Meta) {
		return false
	}
	v, _ := e.Meta[s].(int8)
	return uint8(v)&bit != 0
}

func (e *Entity) SetFlag(s Slot, bit uint8, on bool) {
	if int(s) >= len(e.Meta) || e.Flag(s, bit) == on {
		return
	}
	v, _ := e.Meta[s].(int8)
	e.Replace(s, int8(uint8(v)^bit))
}
