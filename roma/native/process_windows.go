package native

import (
	"errors"
	"fmt"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/sirin-interact/gopher/roma/vm"
)

// GetExitCodeProcess reports this while a process runs.
const stillActive = 259

// waitStep is how long one wait for a process lasts, so that an interrupt is noticed soon.
const waitStep = 50 * time.Millisecond

func registerProcess(m *vm.VM) {
	for n, f := range map[string]vm.Native{
		"java/lang/ProcessHandleImpl$Info.info0(J)V":                                               info,
		"java/lang/ProcessHandleImpl.destroy0(JJZ)Z":                                               destroy,
		"java/lang/ProcessHandleImpl.getProcessPids0(J[J[J[J)I":                                    processPids,
		"java/lang/ProcessHandleImpl.isAlive0(J)J":                                                 aliveAt,
		"java/lang/ProcessHandleImpl.parent0(JJ)J":                                                 parent,
		"java/lang/ProcessHandleImpl.waitForProcessExit0(JZ)I":                                     waitForExit,
		"java/lang/ProcessImpl.closeHandle(J)Z":                                                    closeProcessHandle,
		"java/lang/ProcessImpl.create(Ljava/lang/String;Ljava/lang/String;Ljava/lang/String;[JZ)J": createProcess,
		"java/lang/ProcessImpl.getExitCodeProcess(J)I":                                             exitCodeOf,
		"java/lang/ProcessImpl.getProcessId0(J)I":                                                  processIDOf,
		"java/lang/ProcessImpl.getStillActive()I":                                                  stillActiveCode,
		"java/lang/ProcessImpl.isProcessAlive(J)Z":                                                 alive,
		"java/lang/ProcessImpl.openForAtomicAppend(Ljava/lang/String;)J":                           openForAppend,
		"java/lang/ProcessImpl.terminateProcess(J)V":                                               terminate,
		"java/lang/ProcessImpl.waitForInterruptibly(J)V":                                           waitForInterruptibly,
		"java/lang/ProcessImpl.waitForTimeoutInterruptibly(JJ)V":                                   waitForTimeout,
	} {
		m.Register(n, f)
	}
}

// openProcess opens a process to look at it or to wait for it.
func openProcess(pid uint32, access uint32) windows.Handle {
	h, err := windows.OpenProcess(access, false, pid)
	if err != nil || h == 0 {
		return 0
	}
	return h
}

// takeInterrupt reports whether Java code interrupted the thread, and ends that.
func takeInterrupt(t *vm.Thread) bool {
	if t.Object == 0 {
		return false
	}
	o := t.VM.Well.ThreadInterrupted
	if t.VM.Byte(t.Object, o) == 0 {
		return false
	}
	t.VM.SetByte(t.Object, o, 0)
	t.ClearInterrupt()
	return true
}

func stillActiveCode(*vm.Thread, vm.Args) uint64 { return vm.Int(stillActive) }

func exitCodeOf(t *vm.Thread, a vm.Args) uint64 {
	var code uint32
	if err := windows.GetExitCodeProcess(windows.Handle(uint64(a.Long(0))), &code); err != nil {
		return failed(t, err)
	}
	return vm.Int(int32(code))
}

func processIDOf(t *vm.Thread, a vm.Args) uint64 {
	pid, err := windows.GetProcessId(windows.Handle(uint64(a.Long(0))))
	if err != nil {
		return failed(t, err)
	}
	return vm.Int(int32(pid))
}

func alive(t *vm.Thread, a vm.Args) uint64 {
	var code uint32
	return vm.Bool(windows.GetExitCodeProcess(windows.Handle(uint64(a.Long(0))), &code) == nil && code == stillActive)
}

func closeProcessHandle(t *vm.Thread, a vm.Args) uint64 {
	h := windows.Handle(uint64(a.Long(0)))
	if !valid(h) {
		return 0
	}
	if winCall(t, func() error { return windows.CloseHandle(h) }) != nil {
		return 0
	}
	return vm.Bool(true)
}

func aliveAt(t *vm.Thread, a vm.Args) uint64 {
	return vm.Long(startMillis(t, uint32(a.Long(0))))
}

// startMillis is the time a process started at, in milliseconds since the epoch, or -1 when it
// is not there any more.
func startMillis(t *vm.Thread, pid uint32) int64 {
	h := openProcess(pid, windows.PROCESS_QUERY_LIMITED_INFORMATION)
	if h == 0 {
		return -1
	}
	defer windows.CloseHandle(h)
	var ct, et, kt, ut windows.Filetime
	var code uint32
	if winCall(t, func() error { return windows.GetProcessTimes(h, &ct, &et, &kt, &ut) }) != nil || windows.GetExitCodeProcess(h, &code) == nil && code != stillActive {
		return -1
	}
	return filetimeToMillis(ct)
}

func parent(t *vm.Thread, a vm.Args) uint64 {
	pid, ok := parentIn(snapshot(t), uint32(a.Long(0)))
	if !ok {
		return 0
	}
	return vm.Long(int64(pid))
}

func destroy(t *vm.Thread, a vm.Args) uint64 {
	h := openProcess(uint32(a.Long(0)), windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION)
	if h == 0 {
		return 0
	}
	defer windows.CloseHandle(h)
	return vm.Bool(winCall(t, func() error { return windows.TerminateProcess(h, 1) }) == nil)
}

func terminate(t *vm.Thread, a vm.Args) uint64 {
	h := windows.Handle(uint64(a.Long(0)))
	if !valid(h) {
		return 0
	}
	winCall(t, func() error { return windows.TerminateProcess(h, 1) })
	return 0
}

func info(t *vm.Thread, a vm.Args) uint64 {
	r, pid := a.Ref(0), uint32(a.Long(1))
	h := openProcess(pid, windows.PROCESS_QUERY_LIMITED_INFORMATION)
	if h == 0 { // the process is gone, the fields stay at their empty values
		return 0
	}
	defer windows.CloseHandle(h)
	m := t.VM
	o := m.ClassOf(r)
	buf := make([]uint16, windows.MAX_PATH)
	size := uint32(len(buf))
	if winCall(t, func() error { return windows.QueryFullProcessImageName(h, 0, &buf[0], &size) }) == nil {
		full := windows.UTF16ToString(buf[:size])
		m.SetRef(r, o.FindField("command", "Ljava/lang/String;").Offset, t.NewString(full))
	}
	var ct, et, kt, ut windows.Filetime
	if winCall(t, func() error { return windows.GetProcessTimes(h, &ct, &et, &kt, &ut) }) == nil {
		m.SetLong(r, o.FindField("startTime", "J").Offset, filetimeToMillis(ct))
		m.SetLong(r, o.FindField("totalTime", "J").Offset, cpuNanos(kt)+cpuNanos(ut))
	}
	return 0
}

// cpuNanos turns a FILETIME of processor time into nanoseconds.
func cpuNanos(f windows.Filetime) int64 {
	return (int64(f.HighDateTime)<<32 | int64(f.LowDateTime)) * 100
}

// waitProcess waits for a process in steps of waitStep so that an interrupt can stop it. It
// returns when the process has ended, when the time is up (until not zero), or with an
// InterruptedException pending.
func waitProcess(t *vm.Thread, h windows.Handle, until time.Time) {
	for {
		if takeInterrupt(t) {
			t.Throw("java/lang/InterruptedException", "")
			return
		}
		step := uint32(waitStep / time.Millisecond)
		if !until.IsZero() {
			rem := time.Until(until)
			if rem <= 0 {
				return
			}
			if ms := uint32(rem.Milliseconds() + 1); ms < step {
				step = ms
			}
		}
		var ev uint32
		if winCall(t, func() error {
			var err error
			ev, err = windows.WaitForSingleObject(h, step)
			return err
		}) != nil {
			return
		}
		if ev == windows.WAIT_OBJECT_0 {
			return
		}
	}
}

func waitForInterruptibly(t *vm.Thread, a vm.Args) uint64 {
	waitProcess(t, windows.Handle(uint64(a.Long(0))), time.Time{})
	return 0
}

func waitForTimeout(t *vm.Thread, a vm.Args) uint64 {
	waitProcess(t, windows.Handle(uint64(a.Long(0))), time.Now().Add(time.Duration(a.Long(2))*time.Millisecond))
	return 0
}

func waitForExit(t *vm.Thread, a vm.Args) uint64 {
	pid := uint32(a.Long(0))
	h := openProcess(pid, windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION)
	if h == 0 {
		return vm.Int(-2) // the reaper tries again and then gives up
	}
	defer windows.CloseHandle(h)
	waitProcess(t, h, time.Time{})
	if t.Exception() != 0 {
		return 0
	}
	var code uint32
	if windows.GetExitCodeProcess(h, &code) != nil {
		return vm.Int(-2)
	}
	return vm.Int(int32(code))
}

// createProcess starts the child. The command line is in slot 0, the block of the environment and the directory may be null. The handles in
// the array of slot 3 are what the child gets, -1 where a pipe is wanted. Then our end of the pipe comes back in the array, and -1 where
// there is none.
func createProcess(t *vm.Thread, a vm.Args) uint64 {
	arr, merge := a.Ref(3), a.Bool(4)
	if a.Ref(0) == 0 || arr == 0 {
		t.Throw("java/lang/NullPointerException", "")
		return 0
	}
	block := func(r vm.Ref) []uint16 { // a text that may have zeros inside
		if r == 0 {
			return nil
		}
		return append(utf16.Encode([]rune(t.VM.Text(r))), 0, 0)
	}
	command, env, dir := block(a.Ref(0)), block(a.Ref(1)), block(a.Ref(2))
	var given, ours, child [3]windows.Handle
	for i, h := range t.VM.Longs(arr)[:3] {
		given[i], ours[i] = windows.Handle(uint64(h)), windows.InvalidHandle
	}
	var pi windows.ProcessInformation
	err := winCall(t, func() error {
		self := windows.CurrentProcess()
		var made []windows.Handle // what only the child needs
		defer func() {
			for _, h := range made {
				windows.CloseHandle(h)
			}
		}()
		for i := range child {
			if i == 2 && merge {
				child[i] = child[1]
				continue
			}
			if given[i] != windows.InvalidHandle {
				if err := windows.DuplicateHandle(self, given[i], self, &child[i], 0, true, windows.DUPLICATE_SAME_ACCESS); err != nil {
					return err
				}
				made = append(made, child[i])
				continue
			}
			var read, write windows.Handle
			if err := windows.CreatePipe(&read, &write, nil, 0); err != nil {
				return err
			}
			if child[i], ours[i] = write, read; i == 0 {
				child[i], ours[i] = read, write
			}
			made = append(made, child[i])
			if err := windows.SetHandleInformation(child[i], windows.HANDLE_FLAG_INHERIT, windows.HANDLE_FLAG_INHERIT); err != nil {
				return err
			}
		}
		list, err := windows.NewProcThreadAttributeList(1)
		if err != nil {
			return err
		}
		defer list.Delete()
		if err := list.Update(windows.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&made[0]), uintptr(len(made))*unsafe.Sizeof(made[0])); err != nil {
			return err
		}
		si := windows.StartupInfoEx{ProcThreadAttributeList: list.List()}
		si.Cb, si.Flags = uint32(unsafe.Sizeof(si)), windows.STARTF_USESTDHANDLES
		si.StdInput, si.StdOutput, si.StdErr = child[0], child[1], child[2]
		flags := uint32(windows.CREATE_UNICODE_ENVIRONMENT | windows.EXTENDED_STARTUPINFO_PRESENT)
		if w, _, _ := kernel32.NewProc("GetConsoleWindow").Call(); w == 0 {
			flags |= windows.CREATE_NO_WINDOW
		}
		return windows.CreateProcess(nil, &command[0], nil, nil, true, flags, unsafe.SliceData(env), unsafe.SliceData(dir), &si.StartupInfo, &pi)
	})
	if err != nil {
		for _, h := range ours {
			if h != windows.InvalidHandle {
				windows.CloseHandle(h)
			}
		}
		n := windows.Errno(0)
		errors.As(err, &n)
		t.Throw("java/io/IOException", fmt.Sprintf("CreateProcess error=%d, %s", n, reason(err)))
		return 0
	}
	windows.CloseHandle(pi.Thread)
	for i, h := range ours {
		t.VM.Longs(arr)[i] = int64(h)
	}
	return vm.Long(int64(pi.Process))
}

// proc is one process of the system in a snapshot.
type proc struct{ pid, ppid uint32 }

// snapshot lists all processes of the system with their parents.
func snapshot(t *vm.Thread) []proc {
	var list []proc
	winCall(t, func() error {
		snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
		if err != nil {
			return err
		}
		defer windows.CloseHandle(snap)
		var e windows.ProcessEntry32
		e.Size = uint32(unsafe.Sizeof(e))
		if err := windows.Process32First(snap, &e); err != nil {
			return err
		}
		for {
			list = append(list, proc{e.ProcessID, e.ParentProcessID})
			if err := windows.Process32Next(snap, &e); err != nil {
				return nil
			}
		}
	})
	return list
}

// processPids fills the arrays of the call: the children of a process, or all processes for 0, with their parents and the times at which they
// have begun. It returns how many there are, also when the arrays are too short.
func processPids(t *vm.Thread, a vm.Args) uint64 {
	target, n := uint32(a.Long(0)), 0
	for _, p := range snapshot(t) {
		if target != 0 && p.ppid != target || p.pid == 0 {
			continue
		}
		for i, v := range []func() int64{func() int64 { return int64(p.pid) }, func() int64 { return int64(p.ppid) }, func() int64 { return startMillis(t, p.pid) }} {
			if r := a.Ref(2 + i); r != 0 && n < t.VM.Length(r) {
				x := v() // which may wait, so the object is looked at afterwards
				t.VM.Longs(r)[n] = x
			}
		}
		n++
	}
	return vm.Int(int32(n))
}

// parentIn returns the parent of a pid in a list of processes.
func parentIn(list []proc, pid uint32) (uint32, bool) {
	for _, p := range list {
		if p.pid == pid {
			return p.ppid, p.ppid != pid
		}
	}
	return 0, false
}

func openForAppend(t *vm.Thread, a vm.Args) uint64 {
	if a.Ref(0) == 0 {
		t.Throw("java/lang/NullPointerException", "")
		return 0
	}
	h, err := create(t, t.VM.Text(a.Ref(0)), windows.FILE_GENERIC_WRITE&^windows.FILE_WRITE_DATA, // so that each write goes to the end
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, windows.OPEN_ALWAYS, 0)
	if err != nil {
		return failed(t, err)
	}
	return vm.Long(int64(h))
}
