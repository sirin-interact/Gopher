// Package native has the native methods of the class library.
package native

import "github.com/sirin-interact/gopher/roma/vm"

// Register names all functions for a VM. It comes before any Java code.
func Register(m *vm.VM) {
	ofVM(m)
	registerObject(m)
	registerBase(m)
	registerThread(m)
	registerTrace(m)
	registerWalk(m)
	registerHandles(m)
	registerUnsafe(m)
	registerClass(m)
	registerReflect(m)
	registerIO(m)
	registerZip(m)
	registerNet(m)
	registerManagement(m)
	registerDesktop(m)
	registerRecorder(m)
}
