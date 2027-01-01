package heap

// Cache has the free cells that one thread has taken. The zero value is ready.
type Cache struct{}

func New(space any, o Options) *Heap                   { panic("not written") }
func (h *Heap) SetLayout(class uint32, l *Layout)      {}
func (h *Heap) Layout(class uint32) *Layout            { return nil }
func (h *Heap) Alloc(c *Cache, class, size uint32) Ref { return 0 }
func (h *Heap) Flush(c *Cache)                         {}

// Pre records a reference that is about to be overwritten while marking is on.
func (h *Heap) Pre(r Ref) {
	if r != 0 {
		panic("not written")
	}
}
