//go:build !arenaheap

package offheap

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/sirin-interact/gopher/internal/domain/world"
)

// held is how much memory the system has given to an arena.
func held(t *testing.T, a *testArena) int64 {
	t.Helper()
	f, _ := a.File()
	var st unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &st); err != nil {
		t.Fatal(err)
	}
	return st.Blocks * 512
}

// TestTheSystemGetsSharedMemoryBack asks the system itself while somebody else still has the memory mapped.
func TestTheSystemGetsSharedMemoryBack(t *testing.T) {
	const slabs = 20
	defer func(old func() bool) { hugeAlways = old }(hugeAlways)
	for _, huge := range []bool{false, true} {
		t.Run(fmt.Sprint("huge pages ", huge), func(t *testing.T) {
			hugeAlways = func() bool { return huge }
			a := newShared(t, slabs, 64<<20)
			b := seen(t, a)
			if n := held(t, a); n != 0 {
				t.Fatalf("an empty arena holds %d bytes", n)
			}
			for range 3 {
				var slots []world.Ref
				for s := a.Alloc(world.Slot16); s != 0; s = a.Alloc(world.Slot16) {
					clear(words(a, world.Slot16, s))
					slots = append(slots, s)
				}
				enlarged(a.memory)
				if n := held(t, a); n != slabs*SlabSize {
					t.Fatalf("a full arena holds %d bytes", n)
				}
				for _, s := range slots {
					if b[len(a.Front())+int(s)*unitSize] != 0 {
						t.Fatal("not what was written")
					}
					a.Free(s)
				}
				for range slabs / trimPerReclaim {
					a.Reclaim()
				}
				if n := held(t, a); n != SlabSize || a.Stats().Committed != SlabSize {
					t.Fatalf("an arena with one slab holds %d bytes, and %+v", n, a.Stats())
				}
			}
			if err := a.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// For a core dump the system would fill every hole, so none of it may be in there, whether it is in use or not.
func TestSharedMemoryStaysOutOfDumps(t *testing.T) {
	a := newShared(t, 4, SlabSize)
	a.Alloc(world.Slot16)
	about, err := os.ReadFile("/proc/self/smaps")
	if err != nil {
		t.Fatal(err)
	}
	found, inside := 0, false
	for line := range strings.Lines(string(about)) {
		switch {
		case strings.Contains(line, "gopher-worlds"):
			found, inside = found+1, true
		case inside && strings.HasPrefix(line, "VmFlags:"):
			inside = false
			if !slices.Contains(strings.Fields(line), "dd") {
				t.Errorf("part %d would be dumped: %s", found, line)
			}
		}
	}
	if found < 3 { // the front, the slab and what has no memory
		t.Errorf("the arena has only %d parts", found)
	}
}

// enlarged waits until the system has been asked for all huge pages.
func enlarged(memory any) {
	m := memory.(*shared)
	for {
		m.mu.Lock()
		asking := m.asking
		m.mu.Unlock()
		if !asking {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

// Where the system counts all memory in advance, private memory gives an error when none is left, and shared memory a crash.
func TestNoSharingWithoutOvercommit(t *testing.T) {
	defer func(old string, kernel func() string) { overcommit, release = old, kernel }(overcommit, release)
	overcommit = filepath.Join(t.TempDir(), "overcommit_memory")
	for _, x := range []struct{ kernel, mode, why string }{
		{"6.12.9", "0\n", ""}, {"6.12.9", "1\n", ""}, {"6.12.9", "2\n", "overcommit_memory=2"}, {"5.2.0", "0\n", ""}, {"", "0\n", ""},
		{"5.1.21", "0\n", "before Linux 5.2"}, {"4.18.0-553.el8_10.x86_64", "0\n", "before Linux 5.2"}, {"4.18.0", "1\n", ""}, {"4.18.0", "2\n", "overcommit_memory=2"},
	} {
		mode, shares := x.mode, x.why == ""
		release = func() string { return x.kernel }
		if err := os.WriteFile(overcommit, []byte(mode), 0o600); err != nil {
			t.Fatal(err)
		}
		a, err := NewShared[world.Class, world.Ref](SlabSize, 1, nil)
		switch {
		case shares && err != nil:
			t.Errorf("Linux %s, mode %q: %v", x.kernel, mode, err)
		case shares:
			if err = a.Close(); err != nil {
				t.Error(err)
			}
		case err == nil || !strings.Contains(err.Error(), x.why):
			t.Errorf("Linux %s, mode %q: the error is %v", x.kernel, mode, err)
		}
	}
}

// One slot is enough for a whole huge page, if the kernel knows how to make one.
func TestHugePagesCome(t *testing.T) {
	defer func(old func() bool) { hugeAlways = old }(hugeAlways)
	hugeAlways = func() bool { return true }
	a := newShared(t, 2, 0)
	s := a.Alloc(world.Slot2)
	if enlarged(a.memory); held(t, a) == SlabSize {
		return
	}
	slab := unsafe.Slice((*byte)(a.address(int(s)*unitSize/SlabSize)), SlabSize)
	slab[0] = 0
	if err := unix.Madvise(slab, unix.MADV_COLLAPSE); err != nil {
		t.Skipf("the kernel makes no huge pages: %v", err)
	}
	t.Error("the arena did not ask for a huge page")
}

// The system needs time to look for a huge page, so it is not asked for each slab when it has none.
func TestHugePagesArePaused(t *testing.T) {
	defer func(old func() bool) { hugeAlways = old }(hugeAlways)
	asked := 0
	hugeAlways = func() bool { asked++; return true }
	m := &shared{}
	if _, err := m.reserve(0, 2*SlabSize); err != nil {
		t.Fatal(err)
	}
	if err := m.commit(m.start, SlabSize); err != nil {
		t.Fatal(err)
	}
	// One byte further the kernel refuses, whatever it has.
	m.used(unsafe.Add(m.start, 1), m.start)
	if enlarged(m); m.pause.Load() != refusedFor {
		t.Fatalf("a pause of %d slabs after a refusal", m.pause.Load())
	}
	for range refusedFor {
		m.used(m.start, m.start)
	}
	if asked != 1 || m.pause.Load() != 0 {
		t.Errorf("asked %d times, %d slabs are left", asked, m.pause.Load())
	}
	m.used(m.start, m.start)
	if asked != 2 {
		t.Error("the system is never asked again")
	}
	enlarged(m)
	if err := m.close(); err != nil {
		t.Error(err)
	}
}
