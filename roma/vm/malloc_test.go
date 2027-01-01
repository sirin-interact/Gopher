package vm

import (
	"math/rand/v2"
	"testing"
	"unsafe"

	"github.com/sirin-interact/gopher/roma/mem"
)

func TestMalloc(t *testing.T) {
	s, err := mem.Reserve()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	vm := &VM{Base: s.Base(), Space: s}
	r := rand.New(rand.NewPCG(1, 1))
	type piece struct {
		a uint32
		n int
		v byte
	}
	var l []piece
	for i := range 20000 {
		n := 1 + r.IntN(300)
		if i%50 == 0 {
			n = 1 + r.IntN(300<<10)
		}
		a := vm.Malloc(int64(n))
		if a == 0 || a%16 != 0 || vm.MallocSize(a) != uint64(n) {
			t.Fatalf("Malloc(%d) = %#x with size %d", n, a, vm.MallocSize(a))
		}
		b := unsafe.Slice((*byte)(vm.at(a)), n)
		for k := range b {
			b[k] = byte(i)
		}
		l = append(l, piece{a, n, byte(i)})
		if r.IntN(3) > 0 {
			k := r.IntN(len(l))
			p := l[k]
			for _, x := range unsafe.Slice((*byte)(vm.at(p.a)), p.n) {
				if x != p.v {
					t.Fatalf("piece %#x of %d bytes is damaged", p.a, p.n)
				}
			}
			vm.Free(p.a)
			l[k] = l[len(l)-1]
			l = l[:len(l)-1]
		}
	}
	if vm.Malloc(0) != 0 || vm.Malloc(-1) != 0 || vm.Malloc(1<<40) != 0 {
		t.Error("impossible sizes are accepted")
	}
}
