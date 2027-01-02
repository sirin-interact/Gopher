package vm

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// Dump writes what all threads do, in the form that tools for such dumps know.
func (vm *VM) Dump(out io.Writer) {
	var b strings.Builder
	version := ""
	for _, p := range vm.Options.Properties {
		if p[0] == "java.vm.version" {
			version = " (" + p[1] + ")"
		}
	}
	fmt.Fprintf(&b, "%s\nFull thread dump Roma%s:\n\n", time.Now().Format("2006-01-02 15:04:05"), version)
	vm.StopWorld(nil)
	n := 0
	vm.Threads(func(t *Thread) {
		n++
		t.dump(&b)
	})
	vm.StartWorld()
	s := vm.Heap.Stats()
	fmt.Fprintf(&b, "%d threads\n\nHeap: %d KiB in use, %d KiB alive at the last of %d collections, %d KiB at most\n\n", n, s.Used>>10, s.Live>>10, s.Cycles, s.Max>>10)
	io.WriteString(out, b.String())
}

// dump writes one thread while all stand still.
func (t *Thread) dump(b *strings.Builder) {
	vm := t.VM
	status, priority, id := int32(StatusRunnable), int32(5), int64(t.Number)
	if t.Object != 0 {
		if h := vm.Ref(t.Object, vm.Well.ThreadHolder); h != 0 {
			status, priority = vm.Int(h, vm.Well.HolderStatus), vm.Int(h, vm.Well.HolderPriority)
		}
		if f := vm.Well.Thread.FindField("tid", "J"); f != nil {
			id = vm.Long(t.Object, f.Offset)
		}
	}
	daemon := ""
	if t.Daemon {
		daemon = "daemon "
	}
	state := map[int32]string{
		StatusRunnable: "RUNNABLE", statusBlocked: "BLOCKED (on object monitor)", statusWaiting: "WAITING (on object monitor)", statusTimedWait: "TIMED_WAITING (on object monitor)",
		statusParked: "WAITING (parking)", statusTimedPark: "TIMED_WAITING (parking)", statusSleeping: "TIMED_WAITING (sleeping)", StatusTerminated: "TERMINATED",
	}[status]
	fmt.Fprintf(b, "%q #%d %sprio=%d tid=%d\n   java.lang.Thread.State: %s\n", t.Name(), id, daemon, priority, t.Number, state)
	var on Ref
	what := ""
	switch status {
	case statusBlocked:
		on, what = Ref(t.wants.Load()), "waiting to lock"
	case statusWaiting, statusTimedWait:
		on, what = Ref(t.wants.Load()), "waiting on"
	case statusParked, statusTimedPark:
		if f := vm.Well.Thread.FindField("parkBlocker", "Ljava/lang/Object;"); f != nil && t.Object != 0 {
			on, what = vm.Ref(t.Object, f.Offset), "parking to wait for"
		}
	}
	first := true
	t.Frames(func(m *Method, pc int32) bool {
		where := "Unknown Source"
		if m.Access&AccNative != 0 {
			where = "Native Method"
		} else if f := m.Class.File; f != nil && f.SourceFile() != "" {
			if where = f.SourceFile(); m.Line(pc) > 0 {
				where = fmt.Sprintf("%s:%d", where, m.Line(pc))
			}
		}
		if n := vm.ModuleName(m.Class); n != "" {
			where = n + "/" + where
		}
		fmt.Fprintf(b, "\tat %s.%s(%s)\n", m.Class.External(), m.Name, where)
		if first && on != 0 {
			owner := ""
			if o := vm.ownerOf(on); o != nil && o != t {
				owner = fmt.Sprintf(" owned by %q #%d", o.Name(), o.Number)
			}
			fmt.Fprintf(b, "\t- %s <0x%08x> (a %s)%s\n", what, uint32(on), vm.ClassOf(on).External(), owner)
		}
		first = false
		return true
	})
	b.WriteByte('\n')
}

// ownerOf is the thread that has the monitor of an object, or nil.
func (vm *VM) ownerOf(r Ref) *Thread {
	w := *vm.lockWord(r)
	if w&wordFat != 0 {
		return vm.monitorAt(w).owner.Load()
	}
	if w>>wordThread == 0 {
		return nil
	}
	vm.threads.Lock()
	defer vm.threads.Unlock()
	return vm.threads.all[w>>wordThread]
}
