//go:build (linux || darwin) && !arenaheap

package offheap

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/sirin-interact/gopher/internal/domain/world"
)

func TestMain(m *testing.M) {
	if size := os.Getenv("OFFHEAP_TEST_CHILD"); size != "" {
		if err := reader(size); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// TestSharedMemoryIsNoDifferent runs the other tests once more.
func TestSharedMemoryIsNoDifferent(t *testing.T) {
	shareAll = true
	defer func() { shareAll = false }()
	for name, test := range map[string]func(*testing.T){
		"limit": TestLimitIsChecked, "overlap": TestSlotsDoNotOverlap, "freed": TestFreedSlotKeepsItsDataUntilReclaim, "full": TestFullArena,
		"idle": TestIdleSlabsHelpAFullArena, "steps": TestEmptySlabsGoBackInSteps, "wrong": TestWrongFreePanics, "model": TestRandomUseAgainstModel,
		"reclaiming": TestAllocWhileReclaiming, "allocations": TestSlotsDoNotAllocate, "faults": TestMissingMemoryFaults, "largest": TestLargestArena,
	} {
		if raceEnabled && name == "allocations" {
			continue
		}
		t.Run(name, test)
	}
}

func newShared(t testing.TB, slabs, front int64) *testArena {
	t.Helper()
	a, err := NewShared[world.Class, world.Ref](slabs*SlabSize, front, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Close(); err != nil {
			t.Error(err)
		}
	})
	return a
}

// seen is the memory of an arena as another process has it.
func seen(t testing.TB, a *testArena) []byte {
	t.Helper()
	f, size := a.File()
	b, err := unix.Mmap(int(f.Fd()), 0, int(size), unix.PROT_READ, unix.MAP_SHARED)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := unix.Munmap(b); err != nil {
			t.Error(err)
		}
	})
	return b
}

func TestFrontIsChecked(t *testing.T) {
	for _, front := range []int64{-1, MaxFront + 1} {
		if _, err := NewShared[world.Class, world.Ref](SlabSize, front, nil); err == nil {
			t.Errorf("a front of %d bytes was accepted", front)
		}
	}
	for front, want := range map[int64]int{0: 0, 1: SlabSize, SlabSize: SlabSize, SlabSize + 1: 2 * SlabSize} {
		b := newShared(t, 1, front).Front()
		if len(b) != want || !bytes.Equal(b, make([]byte, want)) {
			t.Errorf("%d bytes in front became %d, or are not zero", front, len(b))
		}
	}
	if f, _ := newArena(t, 1).File(); f != nil {
		t.Error("private memory has a file")
	}
}

// reader is the other process.
func reader(text string) error {
	size, err := strconv.Atoi(text)
	if err != nil {
		return err
	}
	const fd = 3
	b, err := unix.Mmap(fd, 0, size, unix.PROT_READ, unix.MAP_SHARED)
	if err != nil {
		return err
	}
	if string(b[5:10]) != "front" {
		return fmt.Errorf("the front has %q", b[5:10])
	}
	if at := 2*SlabSize + SlabSize; string(b[at:at+4]) != "slot" {
		return fmt.Errorf("the slot has %q", b[at:at+4])
	}
	_ = b[len(b)-1]
	if _, err := unix.Mmap(fd, 0, SlabSize, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED); err == nil {
		return errors.New("it could be mapped for writing")
	}
	if err := unix.Mprotect(b[:SlabSize], unix.PROT_READ|unix.PROT_WRITE); err == nil {
		return errors.New("the mapping could be made writable")
	}
	if _, err := unix.Pwrite(fd, []byte("x"), 0); err == nil {
		return errors.New("the file could be written to")
	}
	if err := unix.Ftruncate(fd, 0); err == nil {
		return errors.New("the file could be made shorter")
	}
	return nil
}

func TestAnotherProcessCanOnlyRead(t *testing.T) {
	a := newShared(t, 4, SlabSize+1)
	copy(a.Front()[5:], "front")
	copy(unsafe.Slice((*byte)(unsafe.Pointer(at(a, a.Alloc(world.Slot16)))), 4), "slot")
	f, size := a.File()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe)
	cmd.Env = append(os.Environ(), fmt.Sprint("OFFHEAP_TEST_CHILD=", size))
	cmd.ExtraFiles = []*os.File{f}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if string(a.Front()[5:10]) != "front" {
		t.Fatal("the other process has changed the front")
	}
}

// TestReadersNeverFault looks at every page after the arena has given its memory back, and again when it has taken it back.
func TestReadersNeverFault(t *testing.T) {
	a := newShared(t, 6, 1)
	b := seen(t, a)
	look := func() (sum int) {
		for i := 0; i < len(b); i += 4096 {
			sum += int(b[i])
		}
		return sum + int(b[len(b)-1])
	}
	for range 3 {
		var slots []world.Ref
		for s := a.Alloc(world.Slot16); s != 0; s = a.Alloc(world.Slot16) {
			for i := range words(a, world.Slot16, s) {
				words(a, world.Slot16, s)[i] = uint64(s)
			}
			slots = append(slots, s)
		}
		if want := 6 * SlabSize / int(slotSizes[world.Slot16]); len(slots) != want {
			t.Fatalf("%d slots, not %d", len(slots), want)
		}
		for _, s := range slots {
			for _, i := range []uintptr{0, slotSizes[world.Slot16] - 8} {
				if got := *(*uint64)(unsafe.Pointer(&b[len(a.Front())+int(uintptr(s)*unitSize+i)])); got != uint64(s) {
					t.Fatalf("slot %#x looks like %#x from outside", s, got)
				}
			}
			a.Free(s)
		}
		look()
		for range 3 {
			a.Reclaim()
			look()
		}
		if n := a.Stats().Committed; n > SlabSize {
			t.Fatalf("%d bytes are left", n)
		}
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	look()
}
