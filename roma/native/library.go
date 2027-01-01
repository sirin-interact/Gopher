package native

import (
	"strings"

	"github.com/sirin-interact/gopher/roma/vm"
)

// libraries are native libraries that exist in Go, by a part of the names of their files. The code for the processor in such a file is never
// used.
var libraries = map[string]func(m *vm.VM){}

// AddLibrary makes System.load accept files with a name and register natives in place of what they have. It is for init.
func AddLibrary(name string, register func(m *vm.VM)) { libraries[name] = register }

func useLibrary(m *vm.VM, file string) bool {
	for name, register := range libraries {
		if strings.Contains(file, name) {
			register(m)
			return true
		}
	}
	return false
}
