package vm

// intrinsic writes instructions in place of a call when the method is one that the compiler knows. The arguments begin at the operand base.
func (e *emitter) intrinsic(b *block, i int32, m *Method, base int) bool { return false }
