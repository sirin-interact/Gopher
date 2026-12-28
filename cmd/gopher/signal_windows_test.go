package main

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

// Ctrl+Break reaches a group of processes, so that the test itself does not get it. Go reports it like Ctrl+C.
var signalNames = []string{"CTRL_BREAK"}

func apart(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
}

func send(p *os.Process, _ string) error {
	return windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(p.Pid))
}

// javasBelow returns the processes that run Java for a server.
func javasBelow(pid int) (found []int) {
	all, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(all)
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(all, &e); err == nil; err = windows.Process32Next(all, &e) {
		if int(e.ParentProcessID) == pid && windows.UTF16ToString(e.ExeFile[:]) == "java.exe" {
			found = append(found, int(e.ProcessID))
		}
	}
	return found
}

var memoryInfo = windows.NewLazySystemDLL("psapi.dll").NewProc("GetProcessMemoryInfo")

// memoryOf returns how much memory a process has in use, in MiB.
func memoryOf(pid int) int {
	p, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(p)
	counters := struct {
		size, faults uint32
		sizes        [8]uintptr // the second one is what the process has in use
	}{}
	counters.size = uint32(unsafe.Sizeof(counters))
	if ok, _, _ := memoryInfo.Call(uintptr(p), uintptr(unsafe.Pointer(&counters)), uintptr(counters.size)); ok == 0 {
		return 0
	}
	return int(counters.sizes[1] >> 20)
}

// consoleOf finds the window of a process that has a console for itself.
func consoleOf(pid int) (window windows.HWND) {
	visit := syscall.NewCallback(func(w windows.HWND, _ uintptr) uintptr {
		var owner uint32
		var class [32]uint16
		n, _ := windows.GetClassName(w, &class[0], int32(len(class)))
		_, _ = windows.GetWindowThreadProcessId(w, &owner)
		if int(owner) == pid && windows.UTF16ToString(class[:n]) == "ConsoleWindowClass" {
			window = w
			return 0
		}
		return 1
	})
	_ = windows.EnumWindows(visit, nil) // it calls the early end an error
	return window
}

// TestClosedConsole closes the window of the server. Windows ends the process five seconds later, whatever it does.
func TestClosedConsole(t *testing.T) {
	k := *endToEnd(t, newest())
	k.apart = func(cmd *exec.Cmd) {
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_CONSOLE, HideWindow: true}
	}
	dir := k.folder(t, "gamemode=creative\n")
	r := k.start(t, dir)
	alice := r.join(client.Options{Name: "Alice"})
	gone := beneath(alice.feet())
	gone.X += 2
	alice.must("dig", alice.Dig(soon(t), gone, geom.Up))
	window := consoleOf(r.cmd.Process.Pid)
	if window == 0 {
		t.Skip("the server has no console window here")
	}
	const wmClose = 0x10
	begun := time.Now()
	if ok, _, err := windows.NewLazySystemDLL("user32.dll").NewProc("PostMessageW").Call(uintptr(window), wmClose, 0, 0); ok == 0 {
		t.Fatal(err)
	}
	r.wantEnd(exitOK)
	if took := time.Since(begun); took > 4*time.Second {
		t.Errorf("saving took %v", took)
	}
	r.says("Everything is saved")
	r.clean()
	r = k.start(t, dir)
	r.join(client.Options{Name: "Alice"}).seesBlock(gone, "minecraft:air")
	r.stop()
}
