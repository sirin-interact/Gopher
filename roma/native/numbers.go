package native

import "sync"

// open directories and lists of mounts, which Java code knows by a number
type handles struct {
	sync.Mutex
	m    map[int64]any
	next int64
}

func (h *handles) add(v any) int64 {
	h.Lock()
	defer h.Unlock()
	if h.m == nil {
		h.m = map[int64]any{}
	}
	h.next++
	h.m[h.next] = v
	return h.next
}

func (h *handles) get(n int64) any {
	h.Lock()
	defer h.Unlock()
	return h.m[n]
}

func (h *handles) drop(n int64) any {
	h.Lock()
	defer h.Unlock()
	v := h.m[n]
	delete(h.m, n)
	return v
}
