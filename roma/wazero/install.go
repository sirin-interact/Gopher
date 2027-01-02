package wazero

import (
	"context"
	"errors"

	"github.com/sirin-interact/gopher/roma/wazero/api"
	"github.com/sirin-interact/gopher/roma/wazero/internal/wasm"
)

// Install compiles a module and puts its only function into a slot of the table. like is an instance of a module that imports the same things
// and has nothing of its own either, and the function runs as if it was a part of that one. The module is forgotten, the code stays for ever.
func Install(ctx context.Context, r Runtime, like api.Module, binary []byte, slot uint32) error {
	c, err := r.CompileModule(ctx, binary)
	if err != nil {
		return err
	}
	defer c.Close(ctx)
	m, t := c.(*compiledModule).module, like.(*wasm.ModuleInstance)
	if len(m.FunctionSection) != 1 || len(m.GlobalSection)+len(m.DataSection)+len(m.TableSection)+len(m.TagSection) != 0 || m.MemorySection != nil ||
		m.ImportFunctionCount != t.Source.ImportFunctionCount {
		return errors.New("the module is not like the other one")
	}
	return r.(*runtime).store.Engine.(interface {
		Install(m *wasm.Module, t *wasm.ModuleInstance, slot uint32) error
	}).Install(m, t, slot)
}
