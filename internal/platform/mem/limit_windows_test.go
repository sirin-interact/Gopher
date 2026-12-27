package mem

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestJobLimit(t *testing.T) {
	if os.Getenv("MEM_TEST_JOB") != "" {
		joinLimitedJob(t)
		limit, err := Detect()
		if err != nil || limit != (Limit{gib, "job object"}) {
			t.Fatalf("got %+v, %v", limit, err)
		}
		return
	}
	child := exec.Command(os.Args[0], "-test.run=^TestJobLimit$")
	child.Env = append(os.Environ(), "MEM_TEST_JOB=1")
	if out, err := child.CombinedOutput(); err != nil || !strings.Contains(string(out), "PASS") {
		t.Fatalf("%v\n%s", err, out)
	}
}

func joinLimitedJob(t *testing.T) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{JobMemoryLimit: gib}
	info.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_JOB_MEMORY
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		t.Fatal(err)
	}
	if err := windows.AssignProcessToJobObject(job, windows.CurrentProcess()); err != nil {
		t.Fatal(err)
	}
}
