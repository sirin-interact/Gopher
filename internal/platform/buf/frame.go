package buf

import "sync"

var classes = [...]int{256, 1 << 10, 2 << 10, 4 << 10, 6 << 10, 8 << 10, 12 << 10, 16 << 10, 24 << 10, 32 << 10, 64 << 10, 128 << 10, 256 << 10, 1 << 20}

var pools [len(classes)]sync.Pool

// Get returns an empty frame with room for n bytes and one reference. Append to B, do not cut off its start.
func Get(n int) *Frame {
	for i, size := range classes {
		if n > size {
			continue
		}
		f, _ := pools[i].Get().(*Frame)
		if f == nil {
			f = &Frame{B: make([]byte, 0, size), Size: uint8(i + 1)}
		}
		f.Refs.Store(1)
		return f
	}
	f := &Frame{B: make([]byte, 0, n)}
	f.Refs.Store(1)
	return f
}

// Retain adds n references.
func (f *Frame) Retain(n int32) {
	if f.Refs.Add(n) <= n {
		panic("buf: frame retained after its release")
	}
}

// Release drops one reference. The frame must not be used after the last one is gone.
func (f *Frame) Release() {
	switch left := f.Refs.Add(-1); {
	case left < 0:
		panic("buf: frame released too often")
	case left == 0 && f.Size != 0 && cap(f.B) == classes[f.Size-1]:
		if f.B = f.B[:0]; f.Made.Load() != nil {
			f.Made.Store(nil)
		}
		pools[f.Size-1].Put(f)
	}
}
