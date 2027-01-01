package heap

// Cache has the free cells that one thread has taken. The zero value is ready.
type Cache struct{}

// Pre records a reference that is about to be overwritten while marking is on.
func (h *Heap) Pre(r Ref) {
	if r != 0 {
		panic("not written")
	}
}
