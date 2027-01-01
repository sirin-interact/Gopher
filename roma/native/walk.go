package native

import "github.com/sirin-interact/gopher/roma/vm"

// Bits of the mode of a StackWalker.
const (
	walkClassOnly  = 2
	walkWithHidden = 32
)

// walk is a StackWalker at work. The frames are taken at the beginning, because those below it do not change meanwhile.
type walk struct {
	frames []place
	next   int
}

func registerWalk(m *vm.VM) {
	const c = "java/lang/StackStreamFactory$AbstractStackWalker."
	m.Register("java/lang/StackStreamFactory.checkStackWalkModes()Z", func(*vm.Thread, vm.Args) uint64 { return 1 })
	m.Register(c+"callStackWalk(IILjdk/internal/vm/ContinuationScope;Ljdk/internal/vm/Continuation;II[Ljava/lang/Object;)Ljava/lang/Object;", callStackWalk)
	m.Register(c+"fetchStackFrames(IJIII[Ljava/lang/Object;)I", func(t *vm.Thread, a vm.Args) uint64 {
		w, _ := t.Walk(int(a.Long(2))).(*walk)
		if w == nil {
			t.Throw("java/lang/InternalError", "the stack walk has ended")
			return 0
		}
		return vm.Int(w.fill(t, a.Int(1), a.Int(5), a.Int(6), a.Ref(7)))
	})
	m.Register(c+"setContinuation(J[Ljava/lang/Object;Ljdk/internal/vm/Continuation;)V", unsupported)
	m.Register("java/lang/StackFrameInfo.expandStackFrameInfo()V", expandFrame)
	m.Register("java/lang/StackTraceElement.initStackTraceElement(Ljava/lang/StackTraceElement;Ljava/lang/StackFrameInfo;)V", func(t *vm.Thread, a vm.Args) uint64 {
		if p, ok := frameOf(t, a.Ref(1)); ok {
			fillElement(t, a.Ref(0), p)
		}
		return 0
	})
}

func callStackWalk(t *vm.Thread, a vm.Args) uint64 {
	w := &walk{}
	mode, skip := a.Int(1), a.Int(2)
	walker, self := true, true
	t.Frames(func(m *vm.Method, pc int32) bool {
		if self { // this method
			self = false
			return true
		}
		if walker {
			switch m.Class.Name {
			case "java/lang/StackWalker", "java/lang/StackStreamFactory$AbstractStackWalker":
				return true
			}
			if s := m.Class.Super; s != nil && (s.Name == "java/lang/StackStreamFactory$AbstractStackWalker" || s.Name == "java/lang/StackStreamFactory$StackFrameTraverser") {
				return true
			}
			walker = false
		}
		if mode&walkWithHidden == 0 && m.IsHidden() {
			return true
		}
		if skip > 0 {
			skip--
			return true
		}
		w.frames = append(w.frames, place{m, pc})
		return true
	})
	anchor := t.BeginWalk(w)
	defer t.EndWalk()
	n := w.fill(t, mode, a.Int(5), a.Int(6), a.Ref(7))
	if t.Exception() != 0 {
		return 0
	}
	k := t.VM.ClassOf(a.Ref(0)).FindMethod("doStackWalk", "(JIIII)Ljava/lang/Object;")
	return t.Invoke(k, uint64(a.Ref(0)), uint64(anchor), 0, 0, uint64(n), vm.Int(a.Int(6)), vm.Int(a.Int(6)+n))
}

// fill puts the next frames into the objects of a buffer and returns how many there were.
func (w *walk) fill(t *vm.Thread, mode, batch, at int32, buffer vm.Ref) int32 {
	n := int32(0)
	m := t.VM
	for n < batch && w.next < len(w.frames) && int(at+n) < m.Length(buffer) {
		p := w.frames[w.next]
		f := m.Elem(buffer, int(at+n))
		if f == 0 {
			t.Throw("java/lang/InternalError", "no object for a frame")
			return n
		}
		c := m.ClassOf(f)
		who := p.m.Class.Mirror
		if mode&walkClassOnly == 0 {
			if b := c.FindField("bci", "I"); b != nil {
				r := t.New(m.Well.ResolvedMethodName)
				if r == 0 {
					return n
				}
				m.SetRef(r, m.Well.ResolvedHolder, who)
				m.SetInt(r, m.Well.ResolvedTarget, int32(p.m.ID))
				who = r
				m.SetInt(f, b.Offset, p.m.Bytecode(p.pc))
			}
		}
		m.SetRef(f, c.FindField("classOrMemberName", "Ljava/lang/Object;").Offset, who)
		m.SetInt(f, c.FindField("flags", "I").Offset, p.m.MemberFlags()|m.Int(f, c.FindField("flags", "I").Offset)&^0xffffff)
		w.next++
		n++
	}
	return n
}

func frameOf(t *vm.Thread, f vm.Ref) (place, bool) {
	m := t.VM
	c := m.ClassOf(f)
	r := m.Ref(f, c.FindField("classOrMemberName", "Ljava/lang/Object;").Offset)
	if r == 0 || m.ClassOf(r) != m.Well.ResolvedMethodName {
		t.Throw("java/lang/InternalError", "a frame without method")
		return place{}, false
	}
	k := m.Method(uint32(m.Int(r, m.Well.ResolvedTarget)))
	return place{k, k.WordAt(m.Int(f, c.FindField("bci", "I").Offset))}, true
}

// expandFrame fills the name and the descriptor of the method.
func expandFrame(t *vm.Thread, a vm.Args) uint64 {
	p, ok := frameOf(t, a.Ref(0))
	if !ok {
		return 0
	}
	c := t.VM.ClassOf(a.Ref(0))
	for f, s := range map[string]string{"name": p.m.Name, "type": p.m.Desc} {
		r := t.Intern(s)
		if r == 0 {
			return 0
		}
		desc := "Ljava/lang/String;"
		if f == "type" {
			desc = "Ljava/lang/Object;"
		}
		t.VM.SetRef(a.Ref(0), c.FindField(f, desc).Offset, r)
	}
	return 0
}
