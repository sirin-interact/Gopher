package vm

import (
	"slices"
	"time"
)

// Much of what a server does comes back every few seconds and would never be called often enough to be compiled. But a tick that such work is a
// part of is a slow one. So when the program has started and nothing waits for the compiler, methods are compiled that are called regularly.

const (
	regularEvery = 2 * time.Second
	regularCalls = 3   // in that time
	regularMost  = 150 // methods at once
)

// regular is what the goroutine of jit.tick knows about them.
type regular struct {
	looked   time.Time
	compiled int64   // methods until then
	calls    []int32 // of each method when it was looked at, and below 0 when it was regular then
}

func (j *jit) lookForRegular() {
	r := &j.regular
	n := j.Compiled.Load()
	starting := n-r.compiled > regularMost+50 // it has more important things to compile
	r.looked, r.compiled = time.Now(), n
	j.mu.Lock()
	waiting := len(j.queue)
	j.mu.Unlock()
	if waiting > 0 || starting || !j.on {
		return
	}
	all := *j.vm.methods.Load()
	r.calls = append(r.calls, make([]int32, len(all)-len(r.calls))...)
	type found struct {
		m *Method
		n int32
	}
	var l []found
	for i, m := range all {
		if m == nil || m.calls == 0 || m.slot.Load() != 0 {
			continue
		}
		c, before := m.code.Load(), r.calls[i]
		n := m.calls - max(before, -before)
		switch {
		case c == nil || before == 0 || n < regularCalls:
			r.calls[i] = m.calls
		case before > 0: // from now on it is noted who receives its calls
			c.watch()
			r.calls[i] = -m.calls
		default:
			l = append(l, found{m, n})
			r.calls[i] = -m.calls
		}
	}
	slices.SortFunc(l, func(a, b found) int { return int(b.n - a.n) })
	for _, f := range l[:min(len(l), regularMost)] {
		j.want(f.m, -1)
	}
}
