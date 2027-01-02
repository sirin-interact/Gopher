package experimental

// CodeKey is the key of a func(code []byte) in the context of CompileModule, which gets the machine code of the module.
type CodeKey struct{}

// DropSpares forgets the memory that the compiler keeps for the next module. It is for the time after many modules.
var DropSpares func()
