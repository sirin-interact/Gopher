package frontend

import (
	"github.com/sirin-interact/gopher/roma/wazero/internal/engine/wazevo/ssa"
	"github.com/sirin-interact/gopher/roma/wazero/internal/wasm"
)

func FunctionIndexToFuncRef(idx wasm.Index) ssa.FuncRef {
	return ssa.FuncRef(idx)
}
