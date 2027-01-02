package platform

import (
	"math/rand/v2"
	"testing"
	"unsafe"
)

func TestArena(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	a := arena{off: codes.off}
	if a.off {
		t.Skip("code has mappings of its own here")
	}
	var l [][]byte
	check := func(b []byte, v byte) {
		for _, x := range b {
			if x != v {
				t.Fatal("two pieces share memory")
			}
		}
	}
	for i := range 20000 {
		if len(l) < 300 || r.IntN(2) == 0 && len(l) < 3000 {
			b := a.alloc(1 + r.IntN(1+r.IntN(20000)))
			if uintptr(unsafe.Pointer(&b[0]))%arenaAlign != 0 || !a.has(b) {
				t.Fatal("a bad address")
			}
			for k := range b {
				b[k] = byte(len(b))
			}
			l = append(l, b)
			continue
		}
		k := r.IntN(len(l))
		check(l[k], byte(len(l[k])))
		if a.release(l[k]); i%1000 == 0 {
			for _, b := range l[:k] {
				check(b, byte(len(b)))
			}
		}
		l[k] = l[len(l)-1]
		l = l[:len(l)-1]
	}
	for _, b := range l {
		a.release(b)
	}
	sum := uintptr(0)
	for _, f := range a.free {
		sum += f.size
	}
	if len(a.chunks) > 20 || sum == 0 || sum > uintptr(len(a.chunks))*arenaChunk {
		t.Fatal(len(a.chunks), "chunks,", sum, "bytes free")
	}
	if a.alloc(arenaMost+1) != nil || a.release(make([]byte, 10)) {
		t.Fatal("something else belongs to it")
	}
}
