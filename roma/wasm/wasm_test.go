package wasm

import (
	"context"
	"testing"
	"unsafe"

	"github.com/sirin-interact/gopher/roma/mem"
	"github.com/sirin-interact/gopher/roma/wazero"
	"github.com/sirin-interact/gopher/roma/wazero/api"
	"github.com/sirin-interact/gopher/roma/wazero/experimental"
)

type space struct{ base unsafe.Pointer }

func (s space) Reallocate(n uint64) []byte { return unsafe.Slice((*byte)(s.base), n) }
func (s space) Free()                      {}

// TestAddresses reads through every kind of address: constants on both sides of 2 GiB, sums, and addresses of the process.
func TestAddresses(t *testing.T) {
	m, err := mem.Reserve()
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	places := []uint32{0x1000, 0x7ffff000, 0x80000000, 0x8182ad68, 0xfff00000}
	for i, a := range places {
		if err := m.Commit(a&^0xffff, 1<<16); err != nil {
			t.Fatal(err)
		}
		*(*uint32)(unsafe.Add(m.Base(), uintptr(a))) = uint32(i + 100)
	}
	ctx := experimental.WithMemoryAllocator(context.Background(), experimental.MemoryAllocatorFunc(func(_, _ uint64) experimental.LinearMemory { return space{m.Base()} }))
	r := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigCompiler().WithCoreFeatures(api.CoreFeaturesV2|experimental.CoreFeaturesThreads).WithMemoryLimitPages(1<<16))
	defer r.Close(ctx)
	mod := &Module{}
	mod.Memory("memory", 1<<16-1, 1<<16-1)
	typ := mod.Type([]byte{I32}, I32)
	for i, a := range places {
		ways := []func(c *Code){
			func(c *Code) { c.Int(int32(a)); c.Mem(I32Load, 0) },
			func(c *Code) { c.Int(0); c.Mem(I32Load, a) },
			func(c *Code) { c.Int(int32(a - 8)); c.Mem(I32Load, 8) },
			func(c *Code) { c.Int(int32(a)); c.Get(0); c.Op(I32Add); c.Mem(I32Load, 0) },
			func(c *Code) { c.Int(int32(a)); c.Atomic(AtomicI32Load, 0) },
			func(c *Code) { c.Long(int64(uintptr(m.Base())) + int64(a)); c.Mem(I32Load, 0) },
		}
		for k, f := range ways {
			c := NewCode(1)
			f(c)
			mod.Export(string(rune('a'+i))+string(rune('0'+k)), mod.Func(typ, c))
		}
	}
	x, err := r.InstantiateWithConfig(ctx, mod.Bytes(), wazero.NewModuleConfig())
	if err != nil {
		t.Fatal(err)
	}
	for i, a := range places {
		for k := range 6 {
			v, err := x.ExportedFunction(string(rune('a'+i))+string(rune('0'+k))).Call(ctx, 0)
			if err != nil || uint32(v[0]) != uint32(i+100) {
				t.Errorf("way %d to %#x: got %v, %v", k, a, v, err)
			}
		}
	}
}
