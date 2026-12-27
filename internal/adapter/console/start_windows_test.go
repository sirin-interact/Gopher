package console

import (
	"os"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

const canHaveNoSize = false

func start(t *testing.T, mode string, columns int) *session {
	t.Helper()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	var in, keys, picture, out, terminal windows.Handle
	check(windows.CreatePipe(&in, &keys, nil, 0))
	check(windows.CreatePipe(&picture, &out, nil, 0))
	check(windows.CreatePseudoConsole(windows.Coord{X: int16(columns), Y: 30}, in, out, 0, &terminal))
	check(windows.CloseHandle(in))
	check(windows.CloseHandle(out))
	attributes, err := windows.NewProcThreadAttributeList(1)
	check(err)
	defer attributes.Delete()
	// Windows wants the handle itself where other attributes have a pointer to their value.
	check(attributes.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&terminal)), unsafe.Sizeof(terminal)))
	info := windows.StartupInfoEx{ProcThreadAttributeList: attributes.List()}
	info.Cb = uint32(unsafe.Sizeof(info))
	info.Flags = windows.STARTF_USESTDHANDLES // without them the child would inherit the pipes of the test
	command, err := windows.UTF16PtrFromString(windows.ComposeCommandLine([]string{os.Args[0]}))
	check(err)
	t.Setenv(childVariable, mode)
	var process windows.ProcessInformation
	check(windows.CreateProcess(nil, command, nil, nil, false, windows.EXTENDED_STARTUPINFO_PRESENT, nil, nil, &info.StartupInfo, &process))
	check(windows.CloseHandle(process.Thread))

	screen, input := os.NewFile(uintptr(picture), "screen"), os.NewFile(uintptr(keys), "keys")
	s := &session{t: t, in: input}
	s.stream(screen)
	s.wait = func() int {
		t.Helper()
		if event, err := windows.WaitForSingleObject(process.Process, 30_000); event != windows.WAIT_OBJECT_0 {
			t.Fatalf("the child does not end: %v", err)
		}
		var code uint32
		check(windows.GetExitCodeProcess(process.Process, &code))
		return int(code)
	}
	t.Cleanup(func() {
		_ = windows.TerminateProcess(process.Process, 1)
		_ = windows.CloseHandle(process.Process)
		go windows.ClosePseudoConsole(terminal)
		for range s.output {
		}
		_ = input.Close()
		_ = screen.Close()
	})
	return s
}
