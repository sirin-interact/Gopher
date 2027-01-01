package tick

// Spare keeps temporary arguments of synchronous callbacks on the tick goroutine.
// Each nested call gets its own argument, even when a plugin triggers the same event again.
type Spare[T any] struct{ free []*T }

// Take returns a zeroed argument. The caller must give it back after reading the answer.
func (s *Spare[T]) Take() *T {
	if n := len(s.free); n > 0 {
		e := s.free[n-1]
		s.free = s.free[:n-1]
		return e
	}
	return new(T)
}

// Give releases any references held by the argument and keeps it for the next call.
func (s *Spare[T]) Give(e *T) {
	var empty T
	*e = empty
	s.free = append(s.free, e)
}
