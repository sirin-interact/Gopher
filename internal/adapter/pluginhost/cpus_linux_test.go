package pluginhost

import (
	"os"
	"strconv"
	"testing"

	"golang.org/x/sys/unix"
)

// limitCPUs narrows this process and the children it starts to n of the CPUs it may use.
func limitCPUs(t *testing.T, n int) (restore func()) {
	var own, some unix.CPUSet
	if err := unix.SchedGetaffinity(0, &own); err != nil {
		t.Fatal(err)
	}
	for cpu := 0; some.Count() < min(n, own.Count()); cpu++ {
		if own.IsSet(cpu) {
			some.Set(cpu)
		}
	}
	set := func(s *unix.CPUSet) {
		threads, _ := os.ReadDir("/proc/self/task")
		for _, e := range threads {
			if id, err := strconv.Atoi(e.Name()); err == nil {
				unix.SchedSetaffinity(id, s)
			}
		}
	}
	set(&some)
	return func() { set(&own) }
}
