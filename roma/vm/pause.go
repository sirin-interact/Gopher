package vm

import "runtime"

// pause gives another thread a chance to let a lock go.
func pause() { runtime.Gosched() }
