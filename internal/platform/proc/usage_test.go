package proc

import (
	"errors"
	"os"
	"runtime/debug"
	"testing"
	"time"
)

func TestUsageOfThisProcess(t *testing.T) {
	debug.FreeOSMemory() // or what earlier tests have left goes away in between
	before, err := UsageOf(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	const mib, busy = 1 << 20, 50 * time.Millisecond
	block := make([]byte, 64*mib)
	after := before
	for rounds := 0; rounds == 0 || after.CPU-before.CPU < busy && rounds < 100_000; rounds++ {
		for i := 0; i < len(block); i += 4096 {
			block[i]++
		}
		if after, err = UsageOf(os.Getpid()); err != nil {
			t.Fatal(err)
		}
	}
	if spent := after.CPU - before.CPU; spent < busy || spent > time.Hour {
		t.Errorf("%v of processor time for a long loop", spent)
	}
	if grown := after.Memory - before.Memory; grown < 32*mib || grown > 1024*mib {
		t.Errorf("%d bytes more, from %d to %d", grown, before.Memory, after.Memory)
	}
	block[0]++
}

func TestUsageOfAChild(t *testing.T) {
	// A started child can still be loading the executable and report no
	// private pages. Wait for it to reach TestMain before sampling it.
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	c := self("ready")
	c.Stdout = w
	p, err := Start(c)
	w.Close()
	if err != nil {
		t.Fatal(err)
	}
	defer wait(t, p)
	defer p.Kill()
	var ready [1]byte
	if _, err := r.Read(ready[:]); err != nil {
		t.Fatal(err)
	}
	if u, err := p.Usage(); errors.Is(err, errors.ErrUnsupported) {
		t.Skip("this system does not tell")
	} else if err != nil || u.Memory <= 0 || u.CPU < 0 {
		t.Errorf("%+v, %v", u, err)
	}
	if _, err := UsageOf(1 << 30); err == nil {
		t.Error("a process that does not exist uses something")
	}
}
