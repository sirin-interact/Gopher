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
		for depth := range 2_000 {
			result := make(chan int64)
			go func() { result <- atDepth(depth, jobLimit) }()
			if got := <-result; got != gib {
				t.Fatalf("%d bytes at a stack depth of %d", got, depth)
			}
		}
		return
	}
	child := exec.Command(os.Args[0], "-test.run=^TestJobLimit$")
	child.Env = append(os.Environ(), "MEM_TEST_JOB=1")
	if out, err := child.CombinedOutput(); err != nil || !strings.Contains(string(out), "PASS") {
		t.Fatalf("%v\n%s", err, out)
	}
}

// atDepth moves the point at which the stack of a new goroutine has to grow.
//
//go:noinline
func atDepth(depth int, f func() int64) int64 {
	if depth == 0 {
		return f()
	}
	return atDepth(depth-1, f)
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
