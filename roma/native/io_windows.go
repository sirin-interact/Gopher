package native

import "github.com/sirin-interact/gopher/roma/vm"

// The files and sockets of Windows come with its own class library.
func registerIO(*vm.VM) {}
