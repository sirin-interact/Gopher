package vm

import (
	"strings"

	op "github.com/sirin-interact/gopher/roma/opcode"
)

// What a method has in a local that it will never read again is garbage. A real JVM keeps it nevertheless while the method is interpreted, and
// there are programs that hold something only in this way. So do we, until there is no memory left otherwise. Compiled code tells the collector
// what it still needs, here and there.

// dead returns the locals of a frame of the interpreter that are not read any more, a bit for each.
func (f *Frame) dead() uint64 {
	if f.M == nil || f.Code == nil || f.M.Locals == 0 || f.M.Locals > 64 {
		return 0
	}
	return deadLocals(f.M, f.Code, f.PC)
}

// deadLocals finds the locals that nothing reads before it is written, from a word on where a frame stands. Whether that instruction runs
// again, has run or goes on behind a call is not known here, so all of it counts. What is not understood is alive.
func deadLocals(m *Method, c *Code, pc int32) uint64 {
	if strings.HasPrefix(m.Name, "<cl") { // the code of a static initialiser goes away
		return 0
	}
	insts, err := op.Scan(m.Info.Bytecode())
	if err != nil || len(insts) != len(c.Words) {
		return 0
	}
	n := int32(len(insts))
	live := make([]uint64, n+1) // before each instruction
	f := flow{insts: insts}
	next := func(i int32, t func(int32)) {
		in := &insts[i]
		switch {
		case in.IsBranch():
			t(int32(op.Find(insts, in.A)))
		case in.IsSwitch():
			s := &c.Switches[c.Words[i]>>32]
			t(s.Default)
			for _, k := range s.Targets {
				t(k)
			}
			return
		}
		if !ends(in.Op) {
			t(i + 1)
		}
	}
	for changed := true; changed; {
		changed = false
		for i := n - 1; i >= 0; i-- {
			if o := insts[i].Op; o == op.Jsr || o == op.JsrW || o == op.Ret {
				return 0
			}
			v := uint64(0)
			next(i, func(k int32) { v |= live[k] })
			reads := uint64(0)
			f.touches(i, func(k int, store bool) {
				if store {
					v &^= 1 << k
				} else {
					reads |= 1 << k
				}
			})
			v |= reads
			for _, h := range c.Handlers {
				if h.Start <= i && i < h.End {
					v |= live[h.Target]
				}
			}
			if v != live[i] {
				live[i], changed = v, true
			}
		}
	}
	all := live[pc+1]
	if pc >= 0 {
		all |= live[pc]
		next(pc, func(k int32) { all |= live[k] })
	}
	return ^all & (1<<m.Locals - 1)
}
