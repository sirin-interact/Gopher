package mem

import (
	"testing"
	"unsafe"
)

func TestSpace(t *testing.T) {
	a, err := Reserve()
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := Reserve()
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	const at, size = 3 << 30, 256 << 10
	for _, s := range []*Space{a, b} {
		for range 3 {
			if err := s.Commit(at, size); err != nil {
				t.Fatal(err)
			}
			m := unsafe.Slice((*byte)(unsafe.Add(s.Base(), at)), size)
			for i := range m {
				if m[i] != 0 {
					t.Fatalf("byte %d is %d", i, m[i])
				}
				m[i] = 7
			}
			if err := s.Decommit(at, size); err != nil {
				t.Fatal(err)
			}
		}
	}
}
