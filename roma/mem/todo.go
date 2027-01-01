package mem

func Reserve() (*Space, error)               { panic("not written") }
func (s *Space) Commit(from, n uint32) error { return nil }
func (s *Space) Close() error                { return nil }
