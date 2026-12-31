package proc

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// contain puts this process into a job that kills every member when its last handle closes, which is when this process ends.
var contain = sync.OnceValue(func() error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return fmt.Errorf("create job: %w", err)
	}
	var info windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | windows.JOB_OBJECT_LIMIT_BREAKAWAY_OK
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	if err != nil {
		return errors.Join(fmt.Errorf("limit job: %w", err), windows.CloseHandle(job))
	}
	if err := windows.AssignProcessToJobObject(job, windows.CurrentProcess()); err != nil {
		return errors.Join(fmt.Errorf("join job: %w", err), windows.CloseHandle(job))
	}
	return nil
})

func attributes() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW}
}

// Privileged reports whether this process may do anything to the machine.
func Privileged() bool { return windows.GetCurrentProcessToken().IsElevated() }

// MayWrite never finds anything, because Windows decides when the file is opened.
func MayWrite(string) error { return nil }

// Leave starts a program that goes on when this process ends.
func Leave(path string, args ...string) error {
	cmd := exec.Command(path, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_BREAKAWAY_FROM_JOB}
	err := cmd.Start()
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) { // somebody else has put this process into a job
		err = exec.Command(path, args...).Start()
	}
	return err
}

func watch(int) (func(), error)  { return func() {}, nil }
func launch(cmd *exec.Cmd) error { return cmd.Start() }
func adjust(int, int) error      { return nil }
func forget(int)                 {}

const killedCode = 1 // that os.Process.Kill gives

func exitOf(s *os.ProcessState) Exit { return Exit{Code: s.ExitCode()} }

// Reap collects orphans when this process is pid 1 of a container. Only Linux needs it.
func Reap(context.Context) {}
