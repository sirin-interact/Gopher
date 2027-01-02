package vm

import "strings"

// Register names a function for a native method, such as java/lang/Object.hashCode()I. All have to be there before Java code runs.
func (vm *VM) Register(name string, f Native) {
	vm.natives[name] = f
	if name == "java/lang/System.arraycopy(Ljava/lang/Object;ILjava/lang/Object;II)V" {
		vm.copyArrays = f
	}
}

// HasNative reports whether a native method has a function.
func (vm *VM) HasNative(name string) bool { return vm.natives[name] != nil }

// bind finds the function of a native method, or throws UnsatisfiedLinkError. An abstract method throws AbstractMethodError.
func (t *Thread) bind(m *Method) *Native {
	if m.Conflict {
		t.Throw("java/lang/IncompatibleClassChangeError", "Conflicting default methods: "+m.signature(true))
		return nil
	}
	if m.Abstract() {
		t.Throw("java/lang/AbstractMethodError", "Receiver class does not define or inherit an implementation of the resolved method "+m.describe()+" of "+kind(m.Class)+" "+m.Class.External()+".")
		return nil
	}
	f := t.VM.natives[m.Class.Name+"."+m.Name+m.Desc]
	if f == nil {
		if !strings.HasSuffix(m.Desc, ")V") || m.Name != "registerNatives" && m.Name != "registerNativeLoops" && m.Name != "initNative" && !(strings.HasPrefix(m.Name, "init") && strings.HasSuffix(m.Name, "IDs")) {
			t.Throw("java/lang/UnsatisfiedLinkError", "'"+m.signature(true)+"'")
			return nil
		}
		f = func(*Thread, Args) uint64 { return 0 }
	}
	m.native.Store(&f)
	return &f
}

func kind(c *Class) string {
	if c.IsInterface() {
		return "interface"
	}
	return "abstract class"
}
