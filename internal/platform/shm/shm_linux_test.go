package shm

import (
	"os"
	"os/signal"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

func TestSignalsDoNotInterruptCreate(t *testing.T) {
	c := make(chan os.Signal, 1)
	signal.Notify(c, unix.SIGUSR1)
	defer signal.Stop(c)
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		for {
			select {
			case <-stop:
				return
			default:
				syscall.Kill(os.Getpid(), unix.SIGUSR1)
			}
		}
	}()
	for range 50 {
		r, err := Create("", size)
		if err != nil {
			t.Fatal(err)
		}
		if err := r.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestChildCannotShortenTheRegion(t *testing.T) {
	r, err := Create("", size)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err := unix.Ftruncate(int(r.Files()[0].Fd()), 0); err == nil {
		t.Fatal("the region was cut off")
	}
	r.Bytes()[size-1] = 1
}

func TestReserveTakesOnlyThatPart(t *testing.T) {
	r, err := Create("", size)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	taken := func() int {
		var st unix.Stat_t
		if err := unix.Fstat(int(r.Files()[0].Fd()), &st); err != nil {
			t.Fatal(err)
		}
		return int(st.Blocks) * 512
	}
	if n := taken(); n != 0 {
		t.Fatalf("a new region takes %d bytes", n)
	}
	for i := 1; i <= 2; i++ {
		if err := r.Reserve(size-i<<20, 1<<20); err != nil {
			t.Fatal(err)
		}
		if n := taken(); n != i<<20 {
			t.Fatalf("%d MiB are reserved, and the region takes %d bytes", i, n)
		}
	}
}
