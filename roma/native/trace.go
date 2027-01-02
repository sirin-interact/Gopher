package native

import (
	"strings"

	"github.com/sirin-interact/gopher/roma/vm"
)

// place in a method, as stack traces keep it.
type place struct {
	m  *vm.Method
	pc int32
}

const maxTrace = 1024

func registerTrace(m *vm.VM) {
	m.Register("java/lang/Throwable.fillInStackTrace(I)Ljava/lang/Throwable;", fillInStackTrace)
	m.Register("java/lang/StackTraceElement.initStackTraceElements([Ljava/lang/StackTraceElement;Ljava/lang/Object;I)V", func(t *vm.Thread, a vm.Args) uint64 {
		if a.Ref(0) == 0 || a.Ref(1) == 0 {
			t.Throw("java/lang/NullPointerException", "")
			return 0
		}
		l := unpack(t.VM, a.Ref(1))
		for i := 0; i < t.VM.Length(a.Ref(0)) && i < len(l); i++ {
			if !fillElement(t, t.VM.Elem(a.Ref(0), i), l[i]) {
				return 0
			}
		}
		return 0
	})
}

// fillInStackTrace keeps where each frame is, without those that only make the exception.
func fillInStackTrace(t *vm.Thread, a vm.Args) uint64 {
	m, e := t.VM, a.Ref(0)
	c := m.ClassOf(e)
	var l []int64
	making := true
	t.Frames(func(k *vm.Method, pc int32) bool {
		if making && (k.Name == "fillInStackTrace" || k.Name == "<init>" && c.Is(k.Class)) {
			return true
		}
		making = false
		if !k.IsHidden() {
			l = append(l, int64(k.ID)|int64(pc)<<32)
		}
		return len(l) < maxTrace
	})
	b := t.NewArray(m.Well.Arrays['J'], len(l))
	if b == 0 {
		t.Catch() // the exception matters more than its trace
		return uint64(e)
	}
	copy(m.Longs(b), l)
	m.SetRef(e, m.Well.ThrowableBacktrace, b)
	m.SetInt(e, m.Well.ThrowableDepth, int32(len(l)))
	m.SetRef(e, m.Well.ThrowableTrace, m.NoTrace(t)) // the library fills it when somebody asks
	return uint64(e)
}

func unpack(m *vm.VM, b vm.Ref) []place {
	s := m.Longs(b)
	l := make([]place, len(s))
	for i, v := range s {
		l[i] = place{m.Method(uint32(v)), int32(v >> 32)}
	}
	return l
}

// traceOf returns where a thread is. Others have to stand still for that.
func traceOf(t *vm.Thread, o vm.Ref) []place {
	var l []place
	add := func(m *vm.Method, pc int32) bool {
		if !m.IsHidden() {
			l = append(l, place{m, pc})
		}
		return len(l) < maxTrace
	}
	if o == t.Object {
		t.Frames(add)
		return l
	}
	t.VM.StopWorld(t)
	t.VM.WithThread(o, func(k *vm.Thread) { k.Frames(add) })
	t.VM.StartWorld()
	return l
}

// elements makes the StackTraceElement[] for places, null for none.
func elements(t *vm.Thread, l []place) vm.Ref {
	if len(l) == 0 {
		return 0
	}
	c := t.VM.Well.StackTraceElement
	r := t.NewArray(t.VM.ArrayOf(c), len(l))
	if r == 0 {
		return 0
	}
	for i, p := range l {
		e := t.New(c)
		if e == 0 || !fillElement(t, e, p) {
			return 0
		}
		t.VM.SetElem(r, i, e)
	}
	return r
}

func fillElement(t *vm.Thread, e vm.Ref, p place) bool {
	m, c := t.VM, p.m.Class
	set := func(field, text string) bool {
		if text == "" {
			return true
		}
		s := t.Intern(text)
		m.SetRef(e, m.Well.StackTraceElement.FindField(field, "Ljava/lang/String;").Offset, s)
		return s != 0
	}
	k := m.Well.StackTraceElement
	m.SetRef(e, k.FindField("declaringClassObject", "Ljava/lang/Class;").Offset, c.Mirror)
	line := int32(p.m.Line(p.pc))
	if p.m.IsNative() {
		line = -2
	} else if line == 0 {
		line = -1
	}
	m.SetInt(e, k.FindField("lineNumber", "I").Offset, line)
	module := m.ModuleName(c)
	version := ""
	if module != "" {
		version = m.ModuleVersion(c)
	}
	file := ""
	if c.File != nil {
		file = c.File.SourceFile()
	}
	return set("declaringClass", c.External()) && set("methodName", p.m.Name) && set("fileName", file) &&
		set("moduleName", module) && set("moduleVersion", version) && set("classLoaderName", loaderName(m, c))
}

// loaderName is the name that a class loader was given.
func loaderName(m *vm.VM, c *vm.Class) string {
	if c.Loader.Object == 0 {
		return ""
	}
	if f := m.Well.ClassLoader.FindField("name", "Ljava/lang/String;"); f != nil {
		if s := m.Ref(c.Loader.Object, f.Offset); s != 0 {
			return strings.Clone(m.Text(s))
		}
	}
	return ""
}
